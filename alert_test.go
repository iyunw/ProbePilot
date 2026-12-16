package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
)

func TestAlert(t *testing.T) {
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
	_, e = db.Exec("create temp table samples(id serial,node text,name text,ok boolean,ms bigint default 0,stage text default 'timeout',revision text default '',ts timestamptz default now());create temp table policy(id int,days int);insert into policy values(1,7)")
	if e != nil {
		t.Fatal(e)
	}
	var hits atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer s.Close()
	t.Setenv("WEBHOOK", s.URL)
	for i := 0; i < 5; i++ {
		_, e = db.Exec("insert into samples(node,name,ok) values('local','api',false)")
		if e != nil {
			t.Fatal(e)
		}
		alert(Task{Node: "local", Name: "api"})
		if i < 2 && hits.Load() != 0 {
			t.Fatal("premature")
		}
	}
	if hits.Load() != 1 {
		t.Fatal(hits.Load())
	}
}
