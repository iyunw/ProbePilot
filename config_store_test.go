package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigurationMigration(t *testing.T) {
	address := os.Getenv("TEST_DB")
	if address == "" {
		t.Skip()
	}
	oldDB, oldcfg := db, cfg
	var e error
	db, e = sql.Open("pgx", address)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { db.Close(); db = oldDB; cfg = oldcfg }()
	db.SetMaxOpenConns(1)
	if _, e = db.Exec("create temp table application_config(id int primary key,payload jsonb,updated_at timestamptz default now())"); e != nil {
		t.Fatal(e)
	}
	draft := []Task{{Node: "node", Name: "target", Every: 30, Timeout: 3}}
	original := Config{Agents: map[string]string{"node": strings.Repeat("x", 32)}, Tasks: []Task{{Node: "node", Name: "target", Kind: "tcp", Address: "127.0.0.1:80", Every: 10, Timeout: 3}}, Draft: &draft}
	path := filepath.Join(t.TempDir(), "server.json")
	b, _ := json.Marshal(original)
	os.WriteFile(path, b, 0600)
	if e = loadConfiguration(path); e != nil {
		t.Fatal(e)
	}
	if cfg.Tasks[0].Every != 10 || (*cfg.Draft)[0].Every != 30 || len(cfg.Targets) != 1 {
		t.Fatal("migration")
	}
	next := cfg
	next.Targets = append([]Task(nil), cfg.Targets...)
	next.Targets[0].Address = "127.0.0.1:81"
	if e = persistConfiguration(context.Background(), db, next); e != nil {
		t.Fatal(e)
	}
	os.WriteFile(path, []byte("invalid old file"), 0600)
	if e = loadConfiguration(path); e != nil || cfg.Targets[0].Address != "127.0.0.1:81" {
		t.Fatal("PG not authoritative", e)
	}
	os.Remove(path)
	cfg = Config{}
	if e = loadConfiguration(path); e != nil || len(cfg.Tasks) != 1 {
		t.Fatal("restart without file", e)
	}
	old := cfg
	db.Exec("alter table application_config add constraint reject_write check(false) not valid")
	r := httptest.NewRequest("POST", "/admin/drafts", strings.NewReader("[]"))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	saveDraft(w, r)
	if w.Code != 500 || len(cfg.Tasks) != len(old.Tasks) || len(*cfg.Draft) != len(*old.Draft) {
		t.Fatal("failed write changed memory")
	}
}
func TestEmptyConfigurationBootstrap(t *testing.T) {
	address := os.Getenv("TEST_DB")
	if address == "" {
		t.Skip()
	}
	oldDB, oldcfg := db, cfg
	var e error
	db, e = sql.Open("pgx", address)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { db.Close(); db = oldDB; cfg = oldcfg }()
	db.SetMaxOpenConns(1)
	db.Exec("create temp table application_config(id int primary key,payload jsonb,updated_at timestamptz default now())")
	if e = loadConfiguration(filepath.Join(t.TempDir(), "missing.json")); e != nil {
		t.Fatal(e)
	}
	if len(cfg.Tasks) != 0 || len(cfg.Targets) != 0 {
		t.Fatal("not empty")
	}
}

func TestDeleteNodeConfigurationRollback(t *testing.T) {
	address := os.Getenv("TEST_DB")
	if address == "" {
		t.Skip()
	}
	oldDB, oldcfg := db, cfg
	var e error
	db, e = sql.Open("pgx", address)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { db.Close(); db = oldDB; cfg = oldcfg }()
	db.SetMaxOpenConns(1)
	for _, q := range []string{
		"create temp table application_config(id int primary key,payload jsonb,updated_at timestamptz default now())",
		"create temp table node_presence(node text primary key,deleted boolean)",
		"create temp table registered_agents(node text primary key)",
		"create temp table enrollments(node text)",
		"alter table registered_agents add constraint reject_delete check(false) not valid",
	} {
		if _, e = db.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	// A trigger failure after the configuration write must roll back the whole deletion.
	if _, e = db.Exec("create function pg_temp.reject_node_delete() returns trigger language plpgsql as 'begin raise exception ''test failure''; end'; create trigger reject_delete before delete on registered_agents for each row execute function pg_temp.reject_node_delete(); alter table registered_agents drop constraint reject_delete; insert into registered_agents values('node')"); e != nil {
		t.Fatal(e)
	}
	draft := []Task{{Node: "node", Name: "target", Every: 30, Timeout: 3}}
	cfg = Config{Agents: map[string]string{"node": strings.Repeat("x", 32)}, Tasks: []Task{{Node: "node", Name: "target", Kind: "tcp", Every: 10, Timeout: 3}}, Draft: &draft}
	if e = persistConfiguration(context.Background(), db, cfg); e != nil {
		t.Fatal(e)
	}
	request := func() int {
		r := httptest.NewRequest("POST", "/admin/nodes/delete", strings.NewReader(`{"Node":"node"}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		deleteNode(w, r)
		return w.Code
	}
	if code := request(); code != 500 || len(cfg.Tasks) != 1 {
		t.Fatalf("rollback status %d", code)
	}
	if e = loadConfiguration("missing.json"); e != nil || len(cfg.Tasks) != 1 {
		t.Fatal("database rollback", e)
	}
	if _, e = db.Exec("drop trigger reject_delete on registered_agents"); e != nil {
		t.Fatal(e)
	}
	if code := request(); code != 204 {
		t.Fatalf("delete status %d", code)
	}
	if e = loadConfiguration("missing.json"); e != nil || len(cfg.Tasks) != 0 || len(*cfg.Draft) != 0 || len(cfg.Agents) != 0 {
		t.Fatal("delete persistence", e)
	}
}
