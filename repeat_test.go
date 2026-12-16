package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRepeatAndMerge(t *testing.T) {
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
	if _, e = db.Exec(strings.ReplaceAll(alertsSchema, "create table if not exists", "create temp table")); e != nil {
		t.Fatal(e)
	}
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer srv.Close()
	c := AlertConfig{Webhook: srv.URL, Recovery: true, SecondMinutes: 1, ThirdMinutes: 2, MergeSeconds: 10}
	alertTransition("p", "probe", "test", "a", "fail", true, c)
	alertTransition("p", "probe", "test", "a", "fail", true, c)
	db.Exec("update alert_states set last_notify=now()-interval '61 seconds'")
	alertTransition("p", "probe", "test", "a", "fail", true, c)
	db.Exec("update alert_states set last_notify=now()-interval '121 seconds'")
	alertTransition("p", "probe", "test", "a", "fail", true, c)
	db.Exec("update alert_states set last_notify=now()-interval '1 day'")
	alertTransition("p", "probe", "test", "a", "fail", true, c)
	var n int
	db.QueryRow("select count(*) from alert_events").Scan(&n)
	if n != 3 {
		t.Fatal(n)
	}
	b, _ := json.Marshal(c)
	db.Exec("update alert_settings set config=$1", b)
	db.Exec("update alert_events set created=now()-interval '11 seconds'")
	deliverAlerts()
	if hits.Load() != 1 {
		t.Fatal("merge", hits.Load())
	}
	alertTransition("p", "probe", "test", "a", "recovered", false, c)
	alertTransition("p", "probe", "test", "a", "fail", true, c)
	db.QueryRow("select notify_count from alert_states where key='p'").Scan(&n)
	if n != 1 {
		t.Fatal("reset", n)
	}
}
