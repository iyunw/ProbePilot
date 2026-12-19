package main

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestListenerParsing(t *testing.T) {
	linux := "LISTEN 0 128 0.0.0.0:5432 0.0.0.0:*\nLISTEN 0 128 [::]:8090 [::]:*\nLISTEN 0 128 0.0.0.0:5432 *:*\nESTAB 0 0 127.0.0.1:12 *:*"
	got := parseListeners(linux, false)
	if len(got) != 2 || got[0].Port != 5432 || got[1].Address != "::" {
		t.Fatalf("unexpected %v", got)
	}
	got = parseListeners("TCP 127.0.0.1:80 0.0.0.0:0 LISTENING\nTCP [::]:443 [::]:0 LISTENING\nTCP 127.0.0.1:90 0.0.0.0:0 ESTABLISHED", true)
	if len(got) != 2 || got[1].Port != 443 {
		t.Fatalf("unexpected %v", got)
	}
}

func TestDiscoveryWorkflow(t *testing.T) {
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
	for _, q := range []string{"create temp table service_discovery(node text primary key,enabled boolean,services jsonb default '[]',error text default '',updated_at timestamptz)", "create temp table application_config(id int primary key,payload jsonb,updated_at timestamptz default now())"} {
		if _, e = db.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	cfg = Config{Agents: map[string]string{"node": strings.Repeat("x", 32)}}
	request := func(path, body string, report bool) int {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("Node", "node")
		w := httptest.NewRecorder()
		if report {
			discoveryReport(w, r)
		} else {
			discoveryAPI(w, r)
		}
		return w.Code
	}
	if code := request("/admin/discovery?node=node", `{"Enabled":true}`, false); code != 200 {
		t.Fatal(code)
	}
	if !discoveryEnabled("node") {
		t.Fatal("switch not persisted")
	}
	if code := request("/agent/discovery", `{"Services":[{"Address":"0.0.0.0","Port":5432}]}`, true); code != 200 {
		t.Fatal(code)
	}
	for i := 0; i < 2; i++ {
		if code := request("/admin/discovery?node=node", `{"Create":true,"Services":[{"Address":"0.0.0.0","Port":5432}]}`, false); code != 204 {
			t.Fatal(code)
		}
	}
	if len(cfg.Targets) != 1 || len(*cfg.Draft) != 1 || len(cfg.Tasks) != 0 || cfg.Targets[0].Address != "127.0.0.1:5432" {
		t.Fatal("creation or deduplication failed")
	}
	var b []byte
	if e = db.QueryRow("select payload from application_config where id=1").Scan(&b); e != nil {
		t.Fatal(e)
	}
	var restored Config
	if json.Unmarshal(b, &restored) != nil || len(*restored.Draft) != 1 {
		t.Fatal("PG persistence")
	}
	if code := request("/admin/discovery?node=node", `{"Create":true,"Services":[{"Address":"127.0.0.1","Port":22}]}`, false); code != 400 {
		t.Fatal("unreported listener accepted")
	}
}
