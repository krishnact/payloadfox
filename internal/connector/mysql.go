package connector

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
)

// MySQLSender writes deliveries as rows into a user-managed table with a
// fixed contract (PRD §5.14):
//
//	CREATE TABLE payloadfox_sink (
//	  event_id VARCHAR(36) PRIMARY KEY,
//	  event_type VARCHAR(255) NOT NULL,
//	  received_at TIMESTAMP(3) DEFAULT CURRENT_TIMESTAMP(3),
//	  payload JSON NOT NULL
//	);
//
// target_config: {"dsn":"user:pass@tcp(127.0.0.1:3306)/db?parseTime=true",
// "table":"payloadfox_sink"}. Identifiers are strictly validated: no quoted
// user input ever reaches SQL unescaped.
type mysqlSender struct{}

func init() { Register("mysql", mysqlSender{}) }

var mysqlPools sync.Map // dsn string -> *sql.DB

func qualifiedMySQLTable(table string) (string, error) {
	if table == "" {
		return "", fmt.Errorf("mysql destination needs table")
	}
	if !identRe.MatchString(table) {
		return "", fmt.Errorf("invalid mysql table identifier")
	}
	return "`" + table + "`", nil
}

func mysqlPool(dsn string) (*sql.DB, error) {
	if dsn == "" {
		return nil, fmt.Errorf("mysql destination needs dsn")
	}
	if p, ok := mysqlPools.Load(dsn); ok {
		return p.(*sql.DB), nil
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(2)
	db.SetConnMaxLifetime(5 * time.Minute)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	actual, loaded := mysqlPools.LoadOrStore(dsn, db)
	if loaded {
		db.Close()
		return actual.(*sql.DB), nil
	}
	return db, nil
}

// permanentMySQLError reports whether retrying can never succeed: unknown
// table/column/database or unparseable SQL. Connection and transient failures
// stay retryable.
func permanentMySQLError(err error) bool {
	if err == nil {
		return false
	}
	var me *mysql.MySQLError
	if errors.As(err, &me) {
		switch me.Number {
		case 1146, // ER_NO_SUCH_TABLE
			1054, // ER_BAD_FIELD_ERROR
			1049, // ER_BAD_DB_ERROR
			1064: // ER_PARSE_ERROR
			return true
		}
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, s := range []string{"doesn't exist", "unknown column", "unknown database", "you have an error in your sql syntax"} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

func (mysqlSender) Send(ctx context.Context, cfg Config, body []byte) Result {
	dsn := firstString(cfg.Target["dsn"])
	if dsn == "" {
		return Result{ErrMsg: "mysql: destination needs dsn"}
	}
	table, err := qualifiedMySQLTable(firstString(cfg.Target["table"]))
	if err != nil {
		return Result{ErrMsg: "mysql: " + err.Error()}
	}
	pool, err := mysqlPool(dsn)
	if err != nil {
		return Result{Retry: true, ErrMsg: "mysql connect: " + err.Error()}
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	qctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	_, err = pool.ExecContext(qctx,
		"INSERT INTO "+table+" (event_id, event_type, payload) VALUES (?, ?, ?) "+
			"ON DUPLICATE KEY UPDATE payload = VALUES(payload), received_at = CURRENT_TIMESTAMP(3)",
		cfg.EventID, cfg.EventType, string(body))
	if err != nil {
		if permanentMySQLError(err) {
			return Result{ErrMsg: "mysql: " + err.Error()}
		}
		return Result{Retry: true, ErrMsg: "mysql: " + err.Error()}
	}
	return Result{OK: true}
}

func firstString(v any) string {
	s, _ := v.(string)
	return s
}
