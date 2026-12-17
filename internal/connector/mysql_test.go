package connector

import (
	"context"
	"errors"
	"testing"

	"github.com/go-sql-driver/mysql"
)

func TestQualifiedMySQLTable(t *testing.T) {
	q, err := qualifiedMySQLTable("payloadfox_sink")
	if err != nil || q != "`payloadfox_sink`" {
		t.Errorf("quoting: %q %v", q, err)
	}
	for _, bad := range []string{"", "a b", "a-b", "`t`", "t;x", "db.t"} {
		if _, err := qualifiedMySQLTable(bad); err == nil {
			t.Errorf("must reject %q", bad)
		}
	}
}

func TestPermanentMySQLError(t *testing.T) {
	for _, code := range []uint16{1146, 1054, 1049, 1064} {
		if !permanentMySQLError(&mysql.MySQLError{Number: code, Message: "x"}) {
			t.Errorf("code %d should be permanent", code)
		}
	}
	if permanentMySQLError(&mysql.MySQLError{Number: 2003, Message: "can't connect"}) {
		t.Error("connection failure must retry")
	}
	if permanentMySQLError(errors.New("timeout")) {
		t.Error("plain timeouts must retry")
	}
	if permanentMySQLError(nil) {
		t.Error("nil must not be permanent")
	}
	if permanentMySQLError(errors.New(`Table 'x.y' doesn't exist`)) {
		t.Log("string fallback works")
	} else {
		t.Error("string fallback should catch missing table")
	}
}

func TestMySQLValidation(t *testing.T) {
	s := mysqlSender{}
	if res := s.Send(context.Background(), Config{Target: map[string]any{}}, []byte(`{}`)); res.OK || res.Retry {
		t.Errorf("missing dsn must fail permanently: %+v", res)
	}
}
