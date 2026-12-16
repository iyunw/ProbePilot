package main

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestEnrollment(t *testing.T) {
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
	_, e = db.Exec("create temp table node_presence(node text primary key,deleted boolean default false);create temp table enrollments(hash text primary key,node text,expires timestamptz,used boolean default false);create temp table registered_agents(node text primary key,token text,last_seen timestamptz)")
	if e != nil {
		t.Fatal(e)
	}
	req := httptest.NewRequest("POST", "/admin/enrollments", strings.NewReader("{\"Node\":\"test-node\"}"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	createEnrollment(w, req)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var v struct{ Code string }
	json.Unmarshal(w.Body.Bytes(), &v)
	callEnroll := func(code string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		enroll(w, httptest.NewRequest("POST", "/enroll", strings.NewReader("{\"Code\":\""+code+"\"}")))
		return w
	}
	w = callEnroll(v.Code)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var id Identity
	json.Unmarshal(w.Body.Bytes(), &id)
	if agentToken("test-node") != id.Token || len(id.Token) != 64 {
		t.Fatal("identity")
	}
	if callEnroll(v.Code).Code != 403 {
		t.Fatal("reuse")
	}
	code := randomToken()
	db.Exec("insert into enrollments(hash,node,expires) values($1,'expired',now()-interval '1 minute')", digest(code))
	if callEnroll(code).Code != 403 {
		t.Fatal("expiry")
	}
}
