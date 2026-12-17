package connector

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestQualifiedTable(t *testing.T) {
	q, err := qualifiedTable("", "payloadfox_sink")
	if err != nil || q != `"public"."payloadfox_sink"` {
		t.Errorf("default schema: %q %v", q, err)
	}
	if _, err := qualifiedTable("public", ""); err == nil {
		t.Error("empty table must fail")
	}
	for _, bad := range []string{"t;x", "t t", `"t"`, "t--", "s.t"} {
		if _, err := qualifiedTable("public", bad); err == nil {
			t.Errorf("injection %q must fail", bad)
		}
	}
}

func TestPermanentPG(t *testing.T) {
	mkErr := func(code, msg string) error {
		return &pgconn.PgError{Code: code, Message: msg}
	}
	permanent := []error{
		mkErr("42P01", `relation "x" does not exist`),
		mkErr("42703", `column "y" does not exist`),
		errors.New(`relation "x" does not exist`),
	}
	for _, err := range permanent {
		if !permanentPG(err) {
			t.Errorf("should be permanent: %v", err)
		}
	}
	if permanentPG(mkErr("08006", "connection failure")) {
		t.Error("connection failure must retry")
	}
	if permanentPG(nil) {
		t.Error("nil must not be permanent")
	}
	if permanentPG(errors.New("timeout")) {
		t.Error("timeout must retry")
	}
}
