package main

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestUserPermissions(t *testing.T) {
	if canRead("readonly", "/admin/tasks", "GET") || canRead("readonly", "/tasks", "GET") || canRead("readonly", "/policy", "POST") || !canRead("readonly", "/state", "GET") {
		t.Fatal("permissions")
	}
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
	if _, e = db.Exec("create temp table app_users(username text primary key,password_hash text,role text)"); e != nil {
		t.Fatal(e)
	}
	if e = bootstrapAdmin("password-for-test"); e != nil {
		t.Fatal(e)
	}
	if _, ok := authenticate("admin", "wrong"); ok {
		t.Fatal("password")
	}
	if _, ok := authenticate("admin", "password-for-test"); !ok {
		t.Fatal("login")
	}
	v := map[string]string{"Name": "reader", "Password": "reader-test-password", "Action": "reader"}
	b, _ := json.Marshal(v)
	r := httptest.NewRequest("POST", "/admin/users", strings.NewReader(string(b)))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	usersAPI(w, authContext(r, authInfo{"admin", "admin"}))
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	id, ok := authenticate("reader", "reader-test-password")
	if !ok || id.Role != "readonly" {
		t.Fatal("reader")
	}
	r = authContext(httptest.NewRequest("GET", "/state", nil), id)
	samples := safeSamples(r, []Sample{{OK: false, Stage: "postgres://secret-password"}})
	if strings.Contains(samples[0].Stage, "password") {
		t.Fatal("leak")
	}
}
