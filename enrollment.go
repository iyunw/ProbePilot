package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Identity struct{ Server, Node, Token string }

func randomToken() string {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func digest(s string) string { v := sha256.Sum256([]byte(s)); return hex.EncodeToString(v[:]) }

const enrollmentSchema = `
create table if not exists node_presence(node text primary key,last_seen timestamptz,deleted boolean not null default false);
alter table node_presence add column if not exists paused boolean not null default false;
create table if not exists enrollments(hash text primary key,node text not null,expires timestamptz not null,used boolean not null default false);
create table if not exists registered_agents(node text primary key,token text not null,last_seen timestamptz);
insert into node_presence(node,last_seen) select node,last_seen from registered_agents where last_seen is not null on conflict(node) do nothing;
insert into node_presence(node,last_seen) select node,max(ts) from samples group by node on conflict(node) do nothing;
`

func agentToken(node string) string {
	if db != nil {
		var deleted bool
		db.QueryRow("select deleted from node_presence where node=$1", node).Scan(&deleted)
		if deleted {
			return ""
		}
	}
	configMu.RLock()
	v := cfg.Agents[node]
	configMu.RUnlock()
	if v != "" {
		return v
	}

	v = ""
	if db != nil {
		db.QueryRow("select token from registered_agents where node=$1", node).Scan(&v)
	}
	return v
}
func registeredNodes() []string {
	out := []string{}
	for n := range cfg.Agents {
		out = append(out, n)
	}
	rows, e := db.Query("select node from registered_agents order by node")
	if e == nil {
		defer rows.Close()
		for rows.Next() {
			var n string
			rows.Scan(&n)
			out = append(out, n)
		}
	}
	return out
}
func createEnrollment(w http.ResponseWriter, r *http.Request) {
	var v struct{ Node string }
	if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&v) != nil || len(v.Node) < 1 || len(v.Node) > 64 || strings.ContainsAny(v.Node, "\r\n\t ") {
		http.Error(w, "invalid node", 400)
		return
	}
	if agentToken(v.Node) != "" {
		http.Error(w, "node already registered", 409)
		return
	}
	token := randomToken()
	expires := time.Now().Add(15 * time.Minute)
	if _, e := db.Exec("insert into enrollments(hash,node,expires) values($1,$2,$3)", digest(token), v.Node, expires); e != nil {
		http.Error(w, "save failed", 500)
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"Code": token, "Expires": expires})
}
func enroll(w http.ResponseWriter, r *http.Request) {
	var v struct{ Code string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&v) != nil || len(v.Code) != 64 {
		http.Error(w, "invalid code", 400)
		return
	}
	tx, e := db.BeginTx(r.Context(), nil)
	if e != nil {
		w.WriteHeader(500)
		return
	}
	defer tx.Rollback()
	var node string
	if tx.QueryRowContext(r.Context(), "update enrollments set used=true where hash=$1 and used=false and expires>now() returning node", digest(v.Code)).Scan(&node) != nil {
		http.Error(w, "code expired or used", 403)
		return
	}
	token := randomToken()
	if _, e = tx.Exec("delete from node_presence where node=$1", node); e != nil {
		w.WriteHeader(500)
		return
	}
	if _, e = tx.ExecContext(r.Context(), "insert into registered_agents(node,token,last_seen) values($1,$2,now())", node, token); e != nil {
		http.Error(w, "node already registered", 409)
		return
	}
	if tx.Commit() != nil {
		w.WriteHeader(500)
		return
	}
	json.NewEncoder(w).Encode(Identity{Node: node, Token: token})
}
func agentIdentity() Identity {
	f := flag.NewFlagSet("agent", flag.ExitOnError)
	server := f.String("server", os.Getenv("SERVER"), "Server URL")
	code := f.String("enroll", "", "one-time registration code")
	path := f.String("state", "agent-identity.json", "identity file")
	f.Parse(os.Args[2:])
	var id Identity
	if *code != "" {
		u, e := url.Parse(*server)
		if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			log.Fatal("invalid server")
		}
		if _, e = os.Stat(*path); e == nil {
			read(*path, &id)
			return id
		}
		if e = call("POST", strings.TrimRight(*server, "/")+"/enroll", "", "", map[string]string{"Code": *code}, &id); e != nil {
			log.Fatal("registration failed: ", e)
		}
		id.Server = strings.TrimRight(*server, "/")
		b, e := json.Marshal(id)
		check(e)
		file, e := os.OpenFile(*path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		check(e)
		_, e = file.Write(b)
		file.Close()
		check(e)
		log.Print("registered node ", id.Node)
	} else if b, e := os.ReadFile(*path); e == nil {
		check(json.Unmarshal(b, &id))
	} else {
		id = Identity{Server: *server, Node: os.Getenv("NODE"), Token: os.Getenv("TOKEN")}
	}
	if id.Server == "" || id.Node == "" || id.Token == "" {
		log.Fatal(fmt.Sprintf("run agent --server URL --enroll CODE --state %s", *path))
	}
	return id
}

func downloadAgent(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name != "probepilot-linux-amd64" && name != "probepilot-linux-arm64" && name != "probepilot-windows-amd64.exe" {
		http.NotFound(w, r)
		return
	}
	exe, e := os.Executable()
	if e != nil {
		w.WriteHeader(500)
		return
	}
	http.ServeFile(w, r, filepath.Join(filepath.Dir(exe), "releases", name))
}

func nodeStatus(w http.ResponseWriter, r *http.Request) {
	out := []any{}
	for _, n := range registeredNodes() {
		var last sql.NullTime
		var deleted, paused bool
		db.QueryRow("select last_seen,deleted,paused from node_presence where node=$1", n).Scan(&last, &deleted, &paused)
		if deleted {
			continue
		}
		status := "未连接"
		var ts any
		if last.Valid {
			ts = last.Time
			status = "失联"
			if time.Since(last.Time) < 45*time.Second {
				status = "在线"
			}
		}
		var upgrade, version, platform string
		db.QueryRow("select status,version,platform from agent_upgrades where node=$1", n).Scan(&upgrade, &version, &platform)
		latest := ""
		available := false
		if platform != "" {
			_, hash, e := artifact(platform)
			if e == nil {
				latest = hash
				available = version != "" && version != hash
			}
		}

		var applied string
		var running, queued int
		var dropped, skipped int64
		var ack sql.NullTime
		db.QueryRow("select revision,ack_at,running,queued,dropped,skipped from agent_execution where node=$1", n).Scan(&applied, &ack, &running, &queued, &dropped, &skipped)
		desired := desiredSnapshot(n).Revision
		delivery := "待确认"
		if applied != "" {
			delivery = "待同步"
			if applied == desired {
				delivery = "已应用"
			}
		}
		if status == "失联" {
			delivery = "失联，待确认"
		}
		out = append(out, map[string]any{"DesiredRevision": desired, "AppliedRevision": applied, "Delivery": delivery, "Running": running, "Queued": queued, "Dropped": dropped, "Skipped": skipped, "AckAt": ack.Time, "Upgrade": upgrade, "LatestVersion": latest, "CanUpgrade": available, "Version": version, "Node": n, "Status": status, "LastSeen": ts, "Paused": paused})
	}
	json.NewEncoder(w).Encode(out)
}
func deleteNode(w http.ResponseWriter, r *http.Request) {
	var v struct{ Node string }
	if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&v) != nil || v.Node == "" {
		http.Error(w, "invalid node", 400)
		return
	}
	configMu.Lock()
	defer configMu.Unlock()
	next := cfg
	next.Agents = map[string]string{}
	for n, t := range cfg.Agents {
		if n != v.Node {
			next.Agents[n] = t
		}
	}
	filter := func(tasks []Task) []Task {
		out := []Task{}
		for _, t := range tasks {
			if t.Node != v.Node {
				out = append(out, t)
			}
		}
		return out
	}
	next.Tasks = filter(cfg.Tasks)
	if cfg.Draft != nil {
		d := filter(*cfg.Draft)
		next.Draft = &d
	}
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
	cfg = next
	tx, e := db.BeginTx(r.Context(), nil)
	if e != nil {
		w.WriteHeader(500)
		return
	}
	defer tx.Rollback()
	if _, e = tx.Exec("insert into node_presence(node,deleted) values($1,true) on conflict(node) do update set deleted=true", v.Node); e == nil {
		_, e = tx.Exec("delete from registered_agents where node=$1", v.Node)
	}
	if e == nil {
		_, e = tx.Exec("delete from enrollments where node=$1", v.Node)
	}
	if e == nil {
		e = tx.Commit()
	}
	if e != nil {
		w.WriteHeader(500)
		return
	}
	w.WriteHeader(204)
}

func nodePaused(node string) bool {
	var paused bool
	db.QueryRow("select paused from node_presence where node=$1", node).Scan(&paused)
	return paused
}
func toggleNode(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Node   string
		Paused bool
	}
	if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&v) != nil || agentToken(v.Node) == "" {
		http.Error(w, "invalid node", 400)
		return
	}
	_, e := db.Exec("insert into node_presence(node,paused) values($1,$2) on conflict(node) do update set paused=$2", v.Node, v.Paused)
	if e != nil {
		http.Error(w, "save failed", 500)
		return
	}
	w.WriteHeader(204)
}

func publicNodeStates() []any {
	out := []any{}
	for _, node := range registeredNodes() {
		var last sql.NullTime
		var paused, deleted bool
		db.QueryRow("select last_seen,paused,deleted from node_presence where node=$1", node).Scan(&last, &paused, &deleted)
		if deleted {
			continue
		}
		state := "unknown"
		if last.Valid {
			state = "offline"
			if time.Since(last.Time) < 45*time.Second {
				state = "online"
			}
		}
		out = append(out, map[string]any{"Node": node, "State": state, "Paused": paused})
	}
	return out
}
