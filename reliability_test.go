package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func reliabilityDB(t *testing.T) {
	t.Helper()
	a := os.Getenv("TEST_DB")
	if a == "" {
		t.Skip("TEST_DB required")
	}
	old, oldcfg := db, cfg
	var e error
	db, e = sql.Open("pgx", a)
	if e != nil {
		t.Fatal(e)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close(); db = old; cfg = oldcfg })
	_, e = db.Exec("create temp table samples(id bigserial primary key,node text,name text,ok boolean,ms bigint,stage text,ts timestamptz default now());create temp table policy(id int,days int);insert into policy values(1,7);create temp table node_presence(node text primary key,last_seen timestamptz,paused bool default false,deleted bool default false)")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec(strings.ReplaceAll(reliabilitySchema, "create table if not exists", "create temp table")); e != nil {
		t.Fatal(e)
	}
	cfg = Config{Agents: map[string]string{"test": "token"}, Tasks: []Task{{Node: "test", Name: "target", Kind: "tcp", Address: "127.0.0.1:80", Every: 10, Timeout: 2}}}
}
func TestIdempotentHistoricalIngestion(t *testing.T) {
	reliabilityDB(t)
	snap := desiredSnapshot("test")
	v := Result{Name: "target", OK: false, Stage: "timeout", Execution: "same-execution", Revision: snap.Revision, SampledAt: time.Now().Add(-time.Hour)}
	b, _ := json.Marshal(v)
	for i := 0; i < 2; i++ {
		r := httptest.NewRequest("POST", "/report", strings.NewReader(string(b)))
		r.Header.Set("Node", "test")
		w := httptest.NewRecorder()
		report(w, r)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	var n int
	db.QueryRow("select count(*) from samples").Scan(&n)
	if n != 1 {
		t.Fatal("duplicate", n)
	}
	var ts time.Time
	db.QueryRow("select ts from samples").Scan(&ts)
	if ts.Sub(v.SampledAt).Abs() > time.Millisecond {
		t.Fatal("timestamp changed")
	}
	// Old revision remains searchable but cannot replace current task state.
	db.Exec("insert into samples(node,name,ok,ms,stage,revision) values('test','target',true,1,'ok','obsolete')")
	h, e := history(context.Background(), cfg.Tasks[0], 60)
	if e != nil || len(h) != 1 {
		t.Fatal("stale revision visible", len(h), e)
	}
}
func TestHistoryPaginationAndMaintenance(t *testing.T) {
	reliabilityDB(t)
	_, e := db.Exec("insert into samples(node,name,ok,ms,stage,ts) select 'test','target',true,10,'ok',now()-i*interval '1 second' from generate_series(1,1100) i")
	if e != nil {
		t.Fatal(e)
	}
	from := time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)
	to := time.Now().UTC().Format(time.RFC3339)
	query := "/history/search?start=" + from + "&end=" + to
	w := httptest.NewRecorder()
	historicalSearch(w, httptest.NewRequest("GET", query, nil))
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var v struct {
		Items []struct {
			ID   int64
			Time time.Time
		}
		More  bool
		Total int
	}
	json.Unmarshal(w.Body.Bytes(), &v)
	if len(v.Items) != 500 || !v.More || v.Total != 1100 {
		t.Fatal(v)
	}
	last := v.Items[499]
	w = httptest.NewRecorder()
	historicalSearch(w, httptest.NewRequest("GET", query+"&before="+last.Time.UTC().Format(time.RFC3339Nano)+"&id="+fmt.Sprint(last.ID), nil))
	var next struct{ Items []struct{ ID int64 } }
	json.Unmarshal(w.Body.Bytes(), &next)
	if len(next.Items) != 500 || next.Items[0].ID == last.ID {
		t.Fatal("paging")
	}
	db.Exec("insert into maintenance(node,target,starts,ends) values('test','target',now()-interval '1 minute',now()+interval '30 minutes')")
	if !isMuted("test", "target") || isMuted("test", "other") {
		t.Fatal("maintenance scope")
	}
	db.Exec("update maintenance set ends=now()-interval '1 second',starts=now()-interval '1 minute'")
	if isMuted("test", "target") {
		t.Fatal("expired maintenance")
	}
}
