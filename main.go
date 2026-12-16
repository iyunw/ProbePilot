package main

import (
	"context"
	"crypto/subtle"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	_ "github.com/jackc/pgx/v5/stdlib"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

//go:embed web/live.html
var ui []byte

type Task struct {
	Node, Name, Kind string
	Address          string
	Mode             string
	Expected         string
	HTTP             HTTPConfig
	Every, Timeout   int
}
type Result struct {
	Name                string
	OK                  bool
	MS                  int64
	Stage               string
	Execution, Revision string
	SampledAt           time.Time
}
type Config struct {
	Agents  map[string]string
	Tasks   []Task
	Targets []Task
	Draft   *[]Task
}

var configMu sync.RWMutex
var cfg Config
var db *sql.DB

const schema = `
create table if not exists samples(id bigserial primary key,node text, name text, ok boolean,ms bigint,stage text,ts timestamptz default now());
create index if not exists task_idx on samples(node,name,id desc);
create index if not exists time_idx on samples(ts);
create table if not exists policy(id int primary key, days int not null);
insert into policy values(1,7) on conflict do nothing;
`

func required(k string) string {
	v := os.Getenv(k)
	if v == "" {
		log.Fatal("missing ", k)
	}
	return v
}
func check(e error) {
	if e != nil {
		log.Fatal(e)
	}
}
func read(path string, v any) { b, e := os.ReadFile(path); check(e); check(json.Unmarshal(b, v)) }
func same(a, b string) bool   { return b != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
func main() {
	if len(os.Args) >= 2 && os.Args[1] == "agent" {
		agent()
		return
	}
	read("server.json", &cfg)
	if cfg.Targets == nil {
		seen := map[string]bool{}
		for _, t := range cfg.Tasks {
			if !seen[t.Name] {
				cfg.Targets = append(cfg.Targets, Task{Name: t.Name, Kind: t.Kind, Address: t.Address, Mode: t.Mode, Expected: t.Expected, HTTP: t.HTTP})
				seen[t.Name] = true
			}
		}
	}
	seen := map[[2]string]bool{}
	for _, t := range taskSnapshot() {
		k := [2]string{t.Node, t.Name}
		if (t.Mode != "" && t.Mode != "readonly" && t.Mode != "readwrite") || seen[k] || t.Name == "" || t.Timeout < 1 || t.Every <= t.Timeout || t.Every > 86400 || t.Kind != "ping" && t.Kind != "tcp" && t.Kind != "http" && t.Kind != "pg" && t.Kind != "redis" && t.Kind != "mysql" && t.Kind != "clickhouse" && t.Kind != "mongodb" {
			log.Fatal("invalid task ", t.Name)
		}
		seen[k] = true
	}
	for _, v := range cfg.Agents {
		if len(v) < 24 {
			log.Fatal("agent token too short")
		}
	}
	admin := required("ADMIN_PASSWORD")
	var e error
	db, e = sql.Open("pgx", required("DATABASE_URL"))
	check(e)
	db.SetMaxOpenConns(12)
	_, e = db.Exec(schema + enrollmentSchema + alertsSchema + usersSchema + upgradeSchema + serverAddressSchema + sessionSchema + reliabilitySchema)
	check(e)
	check(bootstrapAdmin(admin))
	go func() {
		for {
			clean()
			time.Sleep(time.Hour)
		}
	}()
	go alertLoop()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /history/search", historicalSearch)
	mux.HandleFunc("GET /history/options", historyOptions)
	mux.HandleFunc("GET /agent/sync", taskSync)
	mux.HandleFunc("POST /agent/ack", taskAck)
	mux.HandleFunc("GET /admin/maintenance", maintenanceAPI)
	mux.HandleFunc("POST /admin/maintenance", maintenanceAPI)
	mux.HandleFunc("POST /login", login)
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) { showLogin(w) })
	mux.HandleFunc("POST /logout", logout)
	mux.HandleFunc("GET /admin/server-addresses", serverAddresses)
	mux.HandleFunc("POST /admin/server-addresses", serverAddresses)
	mux.HandleFunc("POST /admin/nodes/upgrade", requestUpgrade)
	mux.HandleFunc("POST /agent/upgrade", upgradePoll)
	mux.HandleFunc("GET /agent/binary", upgradeBinary)
	mux.HandleFunc("GET /me", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(roleOf(r)) })
	mux.HandleFunc("GET /admin/users", usersAPI)
	mux.HandleFunc("POST /admin/users", usersAPI)
	mux.HandleFunc("GET /admin/alerts/settings", alertSettings)
	mux.HandleFunc("POST /admin/alerts/test", testChannel)
	mux.HandleFunc("POST /admin/alerts/settings", alertSettings)
	mux.HandleFunc("GET /admin/alerts/records", alertRecords)
	mux.HandleFunc("GET /admin/nodes", nodeStatus)
	mux.HandleFunc("POST /admin/nodes/toggle", toggleNode)
	mux.HandleFunc("POST /admin/nodes/delete", deleteNode)
	mux.HandleFunc("POST /enroll", enroll)
	mux.HandleFunc("GET /downloads/{name}", downloadAgent)
	mux.HandleFunc("POST /admin/enrollments", createEnrollment)
	mux.HandleFunc("POST /admin/tasks", updateTasks)
	mux.HandleFunc("POST /admin/drafts", saveDraft)
	mux.HandleFunc("POST /admin/targets", updateTargets)
	mux.HandleFunc("GET /admin/tasks", func(w http.ResponseWriter, r *http.Request) {
		nodes := registeredNodes()
		json.NewEncoder(w).Encode(map[string]any{"nodes": nodes, "tasks": draftSnapshot(), "targets": cfg.Targets})
	})
	mux.HandleFunc("GET /tasks", func(w http.ResponseWriter, r *http.Request) {
		db.Exec("insert into node_presence(node,last_seen) values($1,now()) on conflict(node) do update set last_seen=now()", r.Header.Get("Node"))
		if nodePaused(r.Header.Get("Node")) {
			json.NewEncoder(w).Encode([]Task{})
			return
		}
		json.NewEncoder(w).Encode(tasks(r.Header.Get("Node")))
	})
	mux.HandleFunc("POST /report", report)
	mux.HandleFunc("GET /state", state)
	mux.HandleFunc("GET /history", func(w http.ResponseWriter, r *http.Request) {
		out := []any{}
		for _, t := range taskSnapshot() {
			h, e := history(r.Context(), t, 10000)
			if e != nil {
				http.Error(w, "query failed", 500)
				return
			}
			out = append(out, map[string]any{"task": publicTask(t), "samples": safeSamples(r, h), "paused": nodePaused(t.Node)})
		}
		json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("POST /policy", func(w http.ResponseWriter, r *http.Request) {
		var d int
		if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 100)).Decode(&d) != nil || d < 1 || d > 36500 {
			w.WriteHeader(400)
			return
		}
		if _, e := db.Exec("update policy set days=$1 where id=1", d); e != nil {
			w.WriteHeader(500)
			return
		}
		go clean()
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(ui)
	})
	addr := os.Getenv("LISTEN")
	if addr == "" {
		addr = "127.0.0.1:8090"
	}
	log.Println("ProbePilot", addr)
	s := http.Server{Addr: addr, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.URL.Path == "/login" {
			mux.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/healthz" && r.Method == "GET" {
			w.Write([]byte("ok"))
			return
		}
		if r.URL.Path == "/enroll" || strings.HasPrefix(r.URL.Path, "/downloads/") {
			mux.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/agent/") || r.URL.Path == "/tasks" || r.URL.Path == "/report" {
			token := agentToken(r.Header.Get("Node"))
			if token == "" || !same(r.Header.Get("Authorization"), "Bearer "+token) {
				w.WriteHeader(401)
				return
			}
		} else {
			u, p, _ := r.BasicAuth()
			identity, ok := sessionIdentity(r)
			if !ok {
				if _, e := r.Cookie("probepilot_logged_out"); e != nil {
					identity, ok = authenticate(u, p)
				}
			}
			if !ok {
				if r.URL.Path == "/" {
					showLogin(w)
					return
				}
				w.WriteHeader(401)
				return
			}
			if !canRead(identity.Role, r.URL.Path, r.Method) {
				http.Error(w, "forbidden", 403)
				return
			}
			r = authContext(r, identity)
		}
		mux.ServeHTTP(w, r)
	})}
	check(s.ListenAndServe())
}
func tasks(node string) (out []Task) {
	for _, t := range taskSnapshot() {
		if t.Node == node {
			out = append(out, t)
		}
	}
	return
}

const cutoff = "now()-(select days from policy where id=1)*interval '24 hours'"

func clean() {
	for {
		res, e := db.Exec("delete from samples where id in (select id from samples where ts < " + cutoff + " order by ts limit 5000)")
		if e != nil {
			log.Print("cleanup failed ", e)
			return
		}
		n, _ := res.RowsAffected()
		if n < 5000 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
func report(w http.ResponseWriter, r *http.Request) {
	node := r.Header.Get("Node")
	if nodePaused(node) {
		w.WriteHeader(204)
		return
	}
	var v Result
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&v) != nil || len(v.Stage) > 64 || v.MS < 0 {
		w.WriteHeader(400)
		return
	}
	if v.SampledAt.IsZero() {
		v.SampledAt = time.Now()
	}
	if v.SampledAt.After(time.Now().Add(5 * time.Minute)) {
		http.Error(w, "future sample", 400)
		return
	}
	var days int
	db.QueryRow("select days from policy where id=1").Scan(&days)
	if days > 0 && v.SampledAt.Before(time.Now().Add(-time.Duration(days)*24*time.Hour)) {
		w.WriteHeader(204)
		return
	}
	for _, t := range tasks(node) {
		if t.Name == v.Name {

			_, e := db.ExecContext(r.Context(), `insert into samples(node,name,ok,ms,stage,exec_id,revision,ts) values($1,$2,$3,$4,$5,$6,$7,$8) on conflict(node,exec_id) where exec_id<>'' do nothing`, node, v.Name, v.OK, v.MS, v.Stage, v.Execution, v.Revision, v.SampledAt)
			if e != nil {
				w.WriteHeader(500)
				return
			}

			return
		}
	}
	w.WriteHeader(204)
}

type Sample struct {
	OK    bool
	MS    int64
	Stage string
	Ts    time.Time
}

func history(ctx context.Context, t Task, n int) ([]Sample, error) {
	rows, e := db.QueryContext(ctx, "select ok,ms,stage,ts from samples where node=$1 and name=$2 and ts >= "+cutoff+" and (revision='' or revision=$4) order by ts desc,id desc limit $3", t.Node, t.Name, n, desiredSnapshot(t.Node).Revision)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Sample{}
	for rows.Next() {
		var v Sample
		if e = rows.Scan(&v.OK, &v.MS, &v.Stage, &v.Ts); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func state(w http.ResponseWriter, r *http.Request) {
	var days int
	if db.QueryRow("select days from policy where id=1").Scan(&days) != nil {
		w.WriteHeader(500)
		return
	}
	out := []any{}
	for _, t := range taskSnapshot() {
		h, e := history(r.Context(), t, 60)
		if e != nil {
			w.WriteHeader(500)
			return
		}
		out = append(out, map[string]any{"task": publicTask(t), "samples": safeSamples(r, h), "paused": nodePaused(t.Node)})
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"tasks": out, "days": days, "now": time.Now(), "nodes": publicNodeStates()})
}
func alert(t Task) {
	h, e := history(context.Background(), t, 4)
	if e != nil || len(h) < 3 {
		return
	}
	if !h[0].OK && !h[1].OK && !h[2].OK && (len(h) == 3 || h[3].OK) {
		msg := fmt.Sprintf("%s → %s: %s", t.Node, t.Name, h[0].Stage)
		if post(os.Getenv("WEBHOOK"), "", "", map[string]string{"text": msg}) != nil {
			log.Print("webhook failed")
		}
	}
}

func taskSnapshot() []Task {
	configMu.RLock()
	defer configMu.RUnlock()
	return append([]Task(nil), cfg.Tasks...)
}
func publicTask(t Task) Task { t.Address = ""; t.HTTP = HTTPConfig{}; return t }
func updateTasks(w http.ResponseWriter, r *http.Request) {
	var ts []Task
	if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1048576)).Decode(&ts) != nil {
		http.Error(w, "invalid JSON", 400)
		return
	}
	for i := range ts {
		found := false
		for _, target := range cfg.Targets {
			if target.Name == ts[i].Name {
				ts[i].Kind = target.Kind
				ts[i].Address = target.Address
				ts[i].Mode = target.Mode
				ts[i].Expected = target.Expected
				ts[i].HTTP = target.HTTP
				found = true
				break
			}
		}
		if !found {
			http.Error(w, "unknown target", 400)
			return
		}
	}
	seen := map[[2]string]bool{}
	for _, t := range ts {
		k := [2]string{t.Node, t.Name}
		if (t.Mode != "" && t.Mode != "readonly" && t.Mode != "readwrite") || seen[k] || t.Name == "" || t.Address == "" || agentToken(t.Node) == "" || t.Timeout < 1 || t.Every <= t.Timeout || t.Every > 86400 || (t.Kind != "ping" && t.Kind != "tcp" && t.Kind != "http" && t.Kind != "pg" && t.Kind != "redis" && t.Kind != "mysql" && t.Kind != "clickhouse" && t.Kind != "mongodb") {
			http.Error(w, "invalid task", 400)
			return
		}
		seen[k] = true
	}
	fullDraft := append([]Task{}, ts...)
	node := r.URL.Query().Get("node")
	if node != "" && agentToken(node) == "" {
		http.Error(w, "unknown node", 400)
		return
	}
	configMu.Lock()
	defer configMu.Unlock()
	if node != "" {
		active := []Task{}
		for _, t := range cfg.Tasks {
			if t.Node != node {
				active = append(active, t)
			}
		}
		for _, t := range ts {
			if t.Node == node {
				active = append(active, t)
			}
		}
		ts = active
	}

	b, e := json.MarshalIndent(Config{Agents: cfg.Agents, Tasks: ts, Targets: cfg.Targets, Draft: &fullDraft}, "", "  ")
	if e == nil {
		e = os.WriteFile("server.json.tmp", b, 0600)
	}
	if e == nil {
		e = os.Rename("server.json.tmp", "server.json")
	}
	if e != nil {
		http.Error(w, "save failed", 500)
		return
	}
	cfg.Tasks = ts
	cfg.Draft = &fullDraft
	w.WriteHeader(204)
}

func updateTargets(w http.ResponseWriter, r *http.Request) {
	var targets []Task
	if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1048576)).Decode(&targets) != nil {
		http.Error(w, "invalid JSON", 400)
		return
	}
	for i := range targets {
		if !databaseKind(targets[i].Kind) {
			targets[i].Mode = ""
		}
	}
	seen := map[string]bool{}
	for _, t := range targets {
		if (t.Kind == "http" && !validHTTP(t.HTTP)) || (t.Expected != "" && t.Expected != "readonly" && t.Expected != "writable") || (!databaseKind(t.Kind) && t.Expected != "") || (t.Expected == "readonly" && t.Mode == "readwrite") || t.Name == "" || t.Address == "" || seen[t.Name] || (t.Mode != "" && t.Mode != "readonly" && t.Mode != "readwrite") || (t.Kind != "pg" && t.Kind != "redis" && t.Kind != "mysql" && t.Kind != "clickhouse" && t.Kind != "mongodb" && t.Kind != "http" && t.Kind != "tcp" && t.Kind != "ping") {
			http.Error(w, "invalid target", 400)
			return
		}
		seen[t.Name] = true
	}
	configMu.Lock()
	defer configMu.Unlock()
	next := append([]Task(nil), cfg.Tasks...)
	for i, t := range next {
		found := false
		for _, v := range targets {
			if t.Name == v.Name {
				next[i].Kind = v.Kind
				next[i].Address = v.Address
				next[i].Mode = v.Mode
				next[i].Expected = v.Expected
				next[i].HTTP = v.HTTP
				found = true
				break
			}
		}
		if !found {
			http.Error(w, "target is in use", 409)
			return
		}
	}
	b, e := json.MarshalIndent(Config{Agents: cfg.Agents, Tasks: next, Targets: targets, Draft: cfg.Draft}, "", "  ")
	if e == nil {
		e = os.WriteFile("server.json.tmp", b, 0600)
	}
	if e == nil {
		e = os.Rename("server.json.tmp", "server.json")
	}
	if e != nil {
		http.Error(w, "save failed", 500)
		return
	}
	cfg.Targets = targets
	cfg.Tasks = next
	w.WriteHeader(204)
}

func draftSnapshot() []Task {
	configMu.RLock()
	defer configMu.RUnlock()
	if cfg.Draft != nil {
		return append([]Task{}, (*cfg.Draft)...)
	}
	return append([]Task{}, cfg.Tasks...)
}
func saveDraft(w http.ResponseWriter, r *http.Request) {
	var ts []Task
	if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1048576)).Decode(&ts) != nil {
		http.Error(w, "invalid JSON", 400)
		return
	}
	seen := map[[2]string]bool{}
	for _, t := range ts {
		k := [2]string{t.Node, t.Name}
		if seen[k] || agentToken(t.Node) == "" || t.Name == "" || t.Every <= t.Timeout || t.Timeout < 1 || t.Every > 86400 {
			http.Error(w, "invalid task", 400)
			return
		}
		seen[k] = true
	}
	configMu.Lock()
	defer configMu.Unlock()
	for i := range ts {
		found := false
		for _, v := range cfg.Targets {
			if ts[i].Name == v.Name {
				ts[i].Kind = v.Kind
				ts[i].Address = v.Address
				ts[i].Mode = v.Mode
				ts[i].Expected = v.Expected
				ts[i].HTTP = v.HTTP
				found = true
				break
			}
		}
		if !found {
			http.Error(w, "unknown target", 400)
			return
		}
	}
	next := cfg
	next.Draft = &ts
	b, e := json.MarshalIndent(next, "", "  ")
	if e == nil {
		e = os.WriteFile("server.json.tmp", b, 0600)
	}
	if e == nil {
		e = os.Rename("server.json.tmp", "server.json")
	}
	if e != nil {
		http.Error(w, "save failed", 500)
		return
	}
	cfg.Draft = &ts
	w.WriteHeader(204)
}
