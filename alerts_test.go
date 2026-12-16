package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAlertTransitions(t *testing.T) {
	a := os.Getenv("TEST_DB")
	if a == "" {
		t.Skip()
	}
	var e error
	db, e = sql.Open("pgx", a)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, e = db.Exec(strings.ReplaceAll(alertsSchema, "create table if not exists", "create temp table"))
	if e != nil {
		t.Fatal(e)
	}
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1); w.WriteHeader(503) }))
	defer srv.Close()
	c := AlertConfig{Recovery: true, Webhook: srv.URL}
	alertTransition("test", "probe", "test", "target", "failed", true, c)
	alertTransition("test", "probe", "test", "target", "failed", true, c)
	alertTransition("test", "probe", "test", "target", "recovered", false, c)
	var n int
	db.QueryRow("select count(*) from alert_events").Scan(&n)
	if n != 2 {
		t.Fatal(n)
	}
	deliverAlerts()
	if hits.Load() != 2 {
		t.Fatal(hits.Load())
	}
	var pending int
	db.QueryRow("select count(*) from alert_events where status='pending' and attempts=1").Scan(&pending)
	if pending != 2 {
		t.Fatal(pending)
	}
	db.Exec("update alert_events set attempts=4,next_try=now()")
	deliverAlerts()
	db.QueryRow("select count(*) from alert_events where status='failed'").Scan(&n)
	if n != 2 {
		t.Fatal(n)
	}
}
