package db

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestApplyOptions(t *testing.T) {
	cfg, err := pgxpool.ParseConfig("postgres://u:p@localhost/x")
	if err != nil {
		t.Fatal(err)
	}
	applyOptions(cfg, Options{MaxConns: 10, MinConns: 20, StatementTimeout: 90 * time.Second, IdleInTxTimeout: 5 * time.Second})
	if cfg.MaxConns != 10 || cfg.MinConns != 10 {
		t.Fatalf("pool size: %d/%d", cfg.MinConns, cfg.MaxConns)
	}
	rp := cfg.ConnConfig.RuntimeParams
	if rp["statement_timeout"] != "90000" || rp["idle_in_transaction_session_timeout"] != "5000" {
		t.Fatalf("params: %v", rp)
	}
}

func TestApplyOptionsZeroKeepsDefaults(t *testing.T) {
	cfg, _ := pgxpool.ParseConfig("postgres://u:p@localhost/x")
	max := cfg.MaxConns
	applyOptions(cfg, Options{})
	if cfg.MaxConns != max {
		t.Fatal("max changed")
	}
	if _, ok := cfg.ConnConfig.RuntimeParams["statement_timeout"]; ok {
		t.Fatal("timeout set")
	}
}
