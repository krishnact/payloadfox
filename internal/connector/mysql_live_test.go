package connector

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"
)

// TestMySQLLive round-trips a row through a real database. Runs only when
// MYSQL_TEST_DSN is set (local broker or CI service). The table is created
// and dropped by the test; production tables are managed by their owners.
func TestMySQLLive(t *testing.T) {
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN not set")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for _, stmt := range []string{
		`DROP TABLE IF EXISTS pf_live_sink`,
		`CREATE TABLE pf_live_sink (event_id VARCHAR(36) PRIMARY KEY, event_type VARCHAR(255) NOT NULL, received_at TIMESTAMP(3) DEFAULT CURRENT_TIMESTAMP(3), payload JSON NOT NULL)`,
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
	defer db.Exec(`DROP TABLE IF EXISTS pf_live_sink`)
	res := mysqlSender{}.Send(ctx, Config{
		Target: map[string]any{
			"dsn":   dsn,
			"table": "pf_live_sink",
		},
		Timeout:    10 * time.Second,
		EventID:    "evt_live",
		EventType:  "order.created",
		DeliveryID: "del_live",
	}, []byte(`{"order_id":"LIVE-1"}`))
	if !res.OK {
		t.Fatalf("send: %+v", res)
	}
	var typ, payload string
	err = db.QueryRowContext(ctx, `SELECT event_type, payload FROM pf_live_sink WHERE event_id = 'evt_live'`).Scan(&typ, &payload)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if typ != "order.created" || payload != `{"order_id": "LIVE-1"}` && payload != `{"order_id":"LIVE-1"}` {
		t.Errorf("row: %q %q", typ, payload)
	}
	// Idempotent redelivery must not duplicate or fail.
	res = mysqlSender{}.Send(ctx, Config{
		Target:    map[string]any{"dsn": dsn, "table": "pf_live_sink"},
		Timeout:   10 * time.Second,
		EventID:   "evt_live",
		EventType: "order.created",
	}, []byte(`{"order_id":"LIVE-1"}`))
	if !res.OK {
		t.Fatalf("redelivery: %+v", res)
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM pf_live_sink`).Scan(&n); err != nil || n != 1 {
		t.Errorf("duplicate rows: n=%d err=%v", n, err)
	}
}
