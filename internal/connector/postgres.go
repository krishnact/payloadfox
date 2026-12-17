package connector

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresSender writes deliveries as rows into a user-managed table with a
// fixed contract (PRD §5.14):
//
//	CREATE TABLE payloadfox_sink (
//	  event_id UUID PRIMARY KEY,
//	  event_type TEXT NOT NULL,
//	  received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
//	  payload JSONB NOT NULL
//	);
//
// target_config: {"conn":"postgres://user:pass@host:5432/db?sslmode=disable",
// "schema":"public","table":"payloadfox_sink"}. Identifiers are strictly
// validated (admin input still never reaches SQL unquoted).
type postgresSender struct{}

func init() { Register("postgres", postgresSender{}) }

var pgPools sync.Map // conn string -> *pgxpool.Pool

var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func qualifiedTable(schema, table string) (string, error) {
	if table == "" {
		return "", fmt.Errorf("postgres destination needs table")
	}
	if schema == "" {
		schema = "public"
	}
	if !identRe.MatchString(schema) || !identRe.MatchString(table) {
		return "", fmt.Errorf("invalid schema/table identifier")
	}
	return fmt.Sprintf(`"%s"."%s"`, schema, table), nil
}

func pgPoolFor(connStr string) (*pgxpool.Pool, error) {
	if connStr == "" {
		return nil, fmt.Errorf("postgres destination needs conn")
	}
	if p, ok := pgPools.Load(connStr); ok {
		return p.(*pgxpool.Pool), nil
	}
	cfg, err := pgxpool.ParseConfig(connStr)
	if err != nil {
		return nil, fmt.Errorf("bad conn string: %w", err)
	}
	cfg.MaxConns = 2
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		return nil, err
	}
	actual, loaded := pgPools.LoadOrStore(connStr, pool)
	if loaded {
		pool.Close()
		return actual.(*pgxpool.Pool), nil
	}
	return pool, nil
}

// permanentPG reports whether a Postgres error will never succeed on retry
// (missing table/column, bad SQL): those go straight to dead-letter instead
// of burning the retry budget.
func permanentPG(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, s := range []string{"does not exist", "undefined_table", "undefined_column", "42602", "42p01", "42703"} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

func (postgresSender) Send(ctx context.Context, cfg Config, body []byte) Result {
	schema, _ := cfg.Target["schema"].(string)
	table, _ := cfg.Target["table"].(string)
	qt, err := qualifiedTable(schema, table)
	if err != nil {
		return Result{ErrMsg: err.Error()}
	}
	connStr, _ := cfg.Target["conn"].(string)
	pool, err := pgPoolFor(connStr)
	if err != nil {
		return Result{ErrMsg: err.Error()}
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	qctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	_, err = pool.Exec(qctx, `INSERT INTO `+qt+` (event_id, event_type, payload) VALUES ($1::uuid, $2, $3::jsonb) ON CONFLICT (event_id) DO NOTHING`, cfg.EventID, cfg.EventType, string(body))
	if err != nil {
		if permanentPG(err) {
			return Result{ErrMsg: "postgres: " + err.Error()}
		}
		return Result{Retry: true, ErrMsg: "postgres: " + err.Error()}
	}
	return Result{OK: true}
}
