package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"time"
)

const reliabilitySchema = "alter table samples add column if not exists exec_id text not null default '';alter table samples add column if not exists revision text not null default '';create unique index if not exists sample_execution on samples(node,exec_id) where exec_id<>'';create index if not exists sample_history on samples(ts desc,id desc);create table if not exists agent_execution(node text primary key,revision text,ack_at timestamptz,running int,queued int,dropped bigint,skipped bigint);create table if not exists maintenance(id bigserial primary key,node text not null default '',target text not null default '',starts timestamptz not null,ends timestamptz not null,reason text not null default '',check(ends>starts));"

type Snapshot struct {
	Discovery bool
	Tasks     []Task
	Revision  string
	Expires   time.Time
}

func desiredSnapshot(node string) Snapshot {
	ts := tasks(node)
	if nodePaused(node) {
		ts = []Task{}
	}
	sort.Slice(ts, func(i, j int) bool { return ts[i].Name < ts[j].Name })
	b, _ := json.Marshal(ts)
	h := sha256.Sum256(b)
	return Snapshot{Tasks: ts, Revision: hex.EncodeToString(h[:]), Expires: time.Now().Add(time.Hour), Discovery: discoveryEnabled(node)}
}
func taskSync(w http.ResponseWriter, r *http.Request) {
	node := r.Header.Get("Node")
	db.Exec("insert into node_presence(node,last_seen) values($1,now()) on conflict(node) do update set last_seen=now()", node)
	json.NewEncoder(w).Encode(desiredSnapshot(node))
}
func taskAck(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Revision         string
		Running, Queued  int
		Dropped, Skipped int64
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&v) != nil || len(v.Revision) != 64 || v.Running < 0 || v.Queued < 0 {
		w.WriteHeader(400)
		return
	}
	_, e := db.Exec("insert into agent_execution values($1,$2,now(),$3,$4,$5,$6) on conflict(node) do update set revision=$2,ack_at=now(),running=$3,queued=$4,dropped=$5,skipped=$6", r.Header.Get("Node"), v.Revision, v.Running, v.Queued, v.Dropped, v.Skipped)
	if e != nil {
		w.WriteHeader(500)
	}
}
func isMuted(node, target string) bool {
	var yes bool
	db.QueryRow("select exists(select 1 from maintenance where starts<=now() and ends>now() and (node='' or node=$1) and (target='' or target=$2))", node, target).Scan(&yes)
	return yes
}
func maintenanceAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		rows, e := db.Query("select id,node,target,starts,ends,reason from maintenance order by ends desc limit 200")
		if e != nil {
			w.WriteHeader(500)
			return
		}
		defer rows.Close()
		out := []any{}
		for rows.Next() {
			var id int64
			var node, target, reason string
			var start, end time.Time
			rows.Scan(&id, &node, &target, &start, &end, &reason)
			out = append(out, map[string]any{"ID": id, "Node": node, "Target": target, "Start": start, "End": end, "Reason": reason})
		}
		json.NewEncoder(w).Encode(out)
		return
	}
	var v struct {
		ID                   int64
		Node, Target, Reason string
		Start, End           time.Time
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&v) != nil {
		w.WriteHeader(400)
		return
	}
	if v.ID > 0 {
		_, e := db.Exec("delete from maintenance where id=$1", v.ID)
		if e != nil {
			w.WriteHeader(500)
		}
		return
	}
	if v.Start.IsZero() || !v.End.After(v.Start) || len(v.Reason) > 300 {
		w.WriteHeader(400)
		return
	}
	_, e := db.Exec("insert into maintenance(node,target,starts,ends,reason) values($1,$2,$3,$4,$5)", v.Node, v.Target, v.Start, v.End, v.Reason)
	if e != nil {
		w.WriteHeader(500)
	}
}
