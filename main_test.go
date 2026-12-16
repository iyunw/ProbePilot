package main

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestHTTP(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer s.Close()
	if probe(context.Background(), "http", Target{Kind: "http", Address: s.URL}) != "http status 503" {
		t.Fatal("status")
	}
	if probe(context.Background(), "tcp", Target{Kind: "http", Address: s.URL}) != "config" {
		t.Fatal("type mismatch")
	}
}
func TestRetention(t *testing.T) {
	url := os.Getenv("TEST_DB")
	if url == "" {
		t.Skip()
	}
	var e error
	db, e = sql.Open("pgx", url)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, e = db.Exec("create temp table samples(id serial,ts timestamptz);create temp table policy(id int,days int);insert into policy values(1,7);insert into samples(ts) values(now()),(now()-interval '8 days')")
	if e != nil {
		t.Fatal(e)
	}
	clean()
	var n int
	if db.QueryRow("select count(*) from samples where id=1 or id=2").Scan(&n) != nil || n != 1 {
		t.Fatal(n)
	}
}
