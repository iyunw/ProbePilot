package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSingleNodePublish(t *testing.T) {
	old, oldDB := cfg, db
	defer func() { cfg = old; db = oldDB }()
	db = nil
	t.Chdir(t.TempDir())
	cfg = Config{Agents: map[string]string{"a": "token", "b": "token"}, Targets: []Task{{Name: "target", Kind: "tcp", Address: "127.0.0.1:80"}}, Tasks: []Task{{Node: "a", Name: "target", Every: 10}, {Node: "b", Name: "target", Every: 20}}}
	ts := []Task{{Node: "a", Name: "target", Every: 30, Timeout: 2}, {Node: "b", Name: "target", Every: 40, Timeout: 2}}
	b, _ := json.Marshal(ts)
	r := httptest.NewRequest("POST", "/admin/tasks?node=a", strings.NewReader(string(b)))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	updateTasks(w, r)
	if w.Code != 204 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, v := range cfg.Tasks {
		if v.Node == "b" && v.Every != 20 {
			t.Fatal("other node modified")
		}
		if v.Node == "a" && v.Every != 30 {
			t.Fatal("selected node unchanged")
		}
	}
	if cfg.Draft == nil || (*cfg.Draft)[1].Every != 40 {
		t.Fatal("draft lost")
	}
}
