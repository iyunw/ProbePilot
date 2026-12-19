package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

const discoverySchema = "create table if not exists service_discovery(node text primary key,enabled boolean not null default false,services jsonb not null default '[]',error text not null default '',updated_at timestamptz);"

type LocalService struct {
	Address string
	Port    int
}

func discoveryEnabled(node string) bool {
	var enabled bool
	db.QueryRow("select enabled from service_discovery where node=$1", node).Scan(&enabled)
	return enabled
}
func localListeners() ([]LocalService, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var b []byte
	var err error
	if runtime.GOOS == "windows" {
		b, err = exec.CommandContext(ctx, "netstat", "-an", "-p", "tcp").Output()
	} else {
		b, err = exec.CommandContext(ctx, "ss", "-H", "-ltn").Output()
	}
	if err != nil {
		return nil, err
	}
	return parseListeners(string(b), runtime.GOOS == "windows"), nil
}
func parseListeners(text string, windows bool) []LocalService {
	out := []LocalService{}
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		var address string
		if windows {
			if len(f) < 4 || f[0] != "TCP" || f[3] != "LISTENING" {
				continue
			}
			address = f[1]
		} else {
			if len(f) < 4 || f[0] != "LISTEN" {
				continue
			}
			address = f[3]
		}
		i := strings.LastIndex(address, ":")
		if i < 0 {
			continue
		}
		port, e := strconv.Atoi(address[i+1:])
		if e != nil || port < 1 || port > 65535 {
			continue
		}
		host := strings.Trim(address[:i], "[]")
		if host == "*" {
			host = "0.0.0.0"
		}
		if net.ParseIP(host) == nil {
			continue
		}
		key := net.JoinHostPort(host, strconv.Itoa(port))
		if !seen[key] && len(out) < 1024 {
			out = append(out, LocalService{host, port})
			seen[key] = true
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Port == out[j].Port {
			return out[i].Address < out[j].Address
		}
		return out[i].Port < out[j].Port
	})
	return out
}
func discoveryReport(w http.ResponseWriter, r *http.Request) {
	node := r.Header.Get("Node")
	if !discoveryEnabled(node) {
		w.WriteHeader(204)
		return
	}
	var v struct {
		Services []LocalService
		Error    string
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 131072)).Decode(&v) != nil || len(v.Services) > 1024 || len(v.Error) > 100 {
		w.WriteHeader(400)
		return
	}
	for _, s := range v.Services {
		if net.ParseIP(s.Address) == nil || s.Port < 1 || s.Port > 65535 {
			w.WriteHeader(400)
			return
		}
	}
	b, _ := json.Marshal(v.Services)
	_, e := db.Exec("update service_discovery set services=$2,error=$3,updated_at=now() where node=$1 and enabled", node, b, v.Error)
	if e != nil {
		w.WriteHeader(500)
	}
}
func discoveryAPI(w http.ResponseWriter, r *http.Request) {
	node := r.URL.Query().Get("node")
	if node == "" || agentToken(node) == "" {
		http.Error(w, "unknown node", 400)
		return
	}
	if r.Method == "GET" {
		var enabled bool
		services := json.RawMessage("[]")
		var message string
		var updated any
		rows, e := db.Query("select enabled,services,error,updated_at from service_discovery where node=$1", node)
		if e != nil {
			w.WriteHeader(500)
			return
		}
		defer rows.Close()
		if rows.Next() {
			var stamp *time.Time
			rows.Scan(&enabled, &services, &message, &stamp)
			updated = stamp
		}
		json.NewEncoder(w).Encode(map[string]any{"Enabled": enabled, "Services": services, "Error": message, "Updated": updated})
		return
	}
	var v struct {
		Enabled  bool
		Create   bool
		Services []LocalService
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 131072)).Decode(&v) != nil {
		w.WriteHeader(400)
		return
	}
	if !v.Create {
		_, e := db.Exec("insert into service_discovery(node,enabled) values($1,$2) on conflict(node) do update set enabled=$2", node, v.Enabled)
		if e != nil {
			w.WriteHeader(500)
		}
		return
	}
	if len(v.Services) == 0 || len(v.Services) > 1024 {
		w.WriteHeader(400)
		return
	}
	var b []byte
	if db.QueryRow("select services from service_discovery where node=$1", node).Scan(&b) != nil {
		w.WriteHeader(400)
		return
	}
	var reported []LocalService
	json.Unmarshal(b, &reported)
	allowed := map[LocalService]bool{}
	for _, s := range reported {
		allowed[s] = true
	}
	configMu.Lock()
	defer configMu.Unlock()
	next := cfg
	next.Targets = append([]Task{}, cfg.Targets...)
	draft := append([]Task{}, draftWithoutLock()...)
	for _, s := range v.Services {
		if !allowed[s] {
			w.WriteHeader(400)
			return
		}
		host := s.Address
		if host == "0.0.0.0" {
			host = "127.0.0.1"
		}
		if host == "::" {
			host = "::1"
		}
		address := net.JoinHostPort(host, strconv.Itoa(s.Port))
		name := fmt.Sprintf("%s TCP %s", node, address)
		found := false
		for _, t := range next.Targets {
			if t.Name == name {
				if t.Kind != "tcp" || t.Address != address {
					http.Error(w, "target name conflict", 409)
					return
				}
				found = true
			}
		}
		if !found {
			next.Targets = append(next.Targets, Task{Name: name, Kind: "tcp", Address: address})
		}
		exists := false
		for _, t := range draft {
			if t.Node == node && t.Name == name {
				exists = true
			}
		}
		if !exists {
			draft = append(draft, Task{Node: node, Name: name, Kind: "tcp", Address: address, Every: 30, Timeout: 3})
		}
	}
	next.Draft = &draft
	if persistConfiguration(r.Context(), db, next) != nil {
		w.WriteHeader(500)
		return
	}
	cfg = next
	w.WriteHeader(204)
}
func draftWithoutLock() []Task {
	if cfg.Draft != nil {
		return *cfg.Draft
	}
	return cfg.Tasks
}
