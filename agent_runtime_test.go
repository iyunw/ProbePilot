package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestReliableAgentHelper(t *testing.T) {
	if os.Getenv("PROBE_HELPER") != "1" {
		return
	}
	os.Args = []string{"probepilot", "agent", "--state", os.Getenv("PROBE_ID")}
	reliableAgent()
}
func TestAgentDiskReplayAndConcurrency(t *testing.T) {
	var online atomic.Bool
	var received atomic.Int32
	var active, maxActive atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := active.Add(1)
		defer active.Add(-1)
		for {
			old := maxActive.Load()
			if n <= old || maxActive.CompareAndSwap(old, n) {
				break
			}
		}
		time.Sleep(400 * time.Millisecond)
		w.WriteHeader(200)
	}))
	defer target.Close()
	jobs := []Task{}
	for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
		jobs = append(jobs, Task{Node: "test", Name: name, Kind: "http", Address: target.URL, Every: 2, Timeout: 1})
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/agent/sync":
			json.NewEncoder(w).Encode(Snapshot{Tasks: jobs, Revision: strings.Repeat("a", 64), Expires: time.Now().Add(time.Hour)})
		case "/report":
			if !online.Load() {
				w.WriteHeader(503)
				return
			}
			received.Add(1)
			w.WriteHeader(204)
		default:
			json.NewEncoder(w).Encode(map[string]any{})
		}
	}))
	defer server.Close()
	root := t.TempDir()
	identity := filepath.Join(root, "identity.json")
	atomicJSON(identity, Identity{Server: server.URL, Node: "test", Token: "test"})
	start := func() *exec.Cmd {
		cmd := exec.Command(os.Args[0], "-test.run=^TestReliableAgentHelper$")
		cmd.Env = append(os.Environ(), "PROBE_HELPER=1", "PROBE_ID="+identity, "AGENT_CONCURRENCY=2")
		if e := cmd.Start(); e != nil {
			t.Fatal(e)
		}
		return cmd
	}
	first := start()
	time.Sleep(3 * time.Second)
	first.Process.Kill()
	first.Wait()
	files, _ := filepath.Glob(identity + ".cache/queue/*.json")
	if len(files) == 0 {
		t.Fatal("offline queue not persisted")
	}
	if _, e := os.Stat(identity + ".cache/tasks.json"); e != nil {
		t.Fatal("snapshot not cached")
	}
	online.Store(true)
	second := start()
	defer func() { second.Process.Kill(); second.Wait() }()
	deadline := time.Now().Add(6 * time.Second)
	for received.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if received.Load() == 0 {
		t.Fatal("queue not replayed")
	}
	if maxActive.Load() > 2 {
		t.Fatal("concurrency exceeded", maxActive.Load())
	}
}
