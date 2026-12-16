package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

type AlertConfig struct {
	Enabled                                   bool
	Webhook                                   string
	SecondMinutes, ThirdMinutes, MergeSeconds int
	Channels                                  []Channel
	Probe, Agent, Recovery                    bool
	Failures, Successes, OfflineSeconds       int
}

const alertsSchema = `
create table if not exists alert_settings(id int primary key,config jsonb not null);
insert into alert_settings values(1,'{"Enabled":false,"Probe":true,"Agent":true,"Recovery":true,"Failures":3,"Successes":2,"OfflineSeconds":45}') on conflict do nothing;
create table if not exists alert_states(key text primary key,active boolean not null);
alter table alert_states add column if not exists notify_count int not null default 0;
alter table alert_states add column if not exists last_notify timestamptz;
create table if not exists alert_events(id bigserial primary key,kind text,node text,target text,message text,created timestamptz default now(),webhook text,status text default 'pending',attempts int default 0,next_try timestamptz default now());
alter table alert_events add column if not exists last_attempt timestamptz;
alter table alert_events add column if not exists last_error text not null default '';
alter table alert_events add column if not exists delivery_history jsonb not null default '[]';
`

func alertConfig() (AlertConfig, error) {
	var b []byte
	var c AlertConfig
	e := db.QueryRow("select config from alert_settings where id=1").Scan(&b)
	if e == nil {
		e = json.Unmarshal(b, &c)
	}
	return c, e
}
func alertSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		c, e := alertConfig()
		if e != nil {
			w.WriteHeader(500)
			return
		}
		json.NewEncoder(w).Encode(c)
		return
	}
	var c AlertConfig
	if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&c) != nil {
		w.WriteHeader(400)
		return
	}
	u, e := url.Parse(c.Webhook)
	if c.SecondMinutes < 0 || c.SecondMinutes > 10080 || c.ThirdMinutes < 0 || c.ThirdMinutes > 10080 || c.MergeSeconds < 0 || c.MergeSeconds > 300 || (c.ThirdMinutes > 0 && c.SecondMinutes == 0) || c.Failures < 1 || c.Failures > 20 || c.Successes < 1 || c.Successes > 20 || c.OfflineSeconds < 30 || c.OfflineSeconds > 3600 || (c.Webhook != "" && (e != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http")) {
		http.Error(w, "invalid settings", 400)
		return
	}
	for _, ch := range c.Channels {
		if ch.Enabled && !validChannel(ch) {
			http.Error(w, "invalid channel", 400)
			return
		}
	}
	b, _ := json.Marshal(c)
	if _, e = db.Exec("update alert_settings set config=$1 where id=1", b); e != nil {
		w.WriteHeader(500)
	}
}
func alertTransition(key, kind, node, target, msg string, active bool, c AlertConfig) {
	tx, e := db.Begin()
	if e != nil {
		return
	}
	defer tx.Rollback()
	if _, e = tx.Exec("insert into alert_states(key,active) values($1,false) on conflict do nothing", key); e != nil {
		return
	}

	var was bool
	var count int
	var last sql.NullTime
	if tx.QueryRow("select active,notify_count,last_notify from alert_states where key=$1 for update", key).Scan(&was, &count, &last) != nil {
		return
	}
	repeat := false
	if was == active {
		if !active {
			return
		}
		minutes := 0
		if count == 1 {
			minutes = c.SecondMinutes
		}
		if count == 2 {
			minutes = c.ThirdMinutes
		}
		if minutes <= 0 || !last.Valid || time.Since(last.Time) < time.Duration(minutes)*time.Minute {
			return
		}
		repeat = true
	}
	if active {
		if !was {
			count = 0
		}
		count++
	} else {
		count = 0
	}
	if _, e = tx.Exec("update alert_states set active=$2,notify_count=$3,last_notify=now() where key=$1", key, active, count); e != nil {
		return
	}
	if repeat {
		msg = fmt.Sprintf("第 %d 次持续异常提醒：%s", count, msg)
	}

	if active || c.Recovery {

		channels := []Channel{}
		for _, ch := range c.Channels {
			if ch.Enabled {
				channels = append(channels, ch)
			}
		}
		if len(channels) == 0 && c.Webhook != "" {
			channels = append(channels, Channel{Type: "webhook", URL: c.Webhook})
		}
		if len(channels) == 0 {
			channels = append(channels, Channel{})
		}
		for _, ch := range channels {
			status := "pending"
			destination := ""
			if ch.Type == "" {
				status = "recorded"
			} else {
				b, _ := json.Marshal(ch)
				destination = string(b)
			}
			if _, e = tx.Exec("insert into alert_events(kind,node,target,message,webhook,status) values($1,$2,$3,$4,$5,$6)", kind, node, target, msg, destination, status); e != nil {
				return
			}
		}

	}
	tx.Commit()
}
func alertTick() {
	c, e := alertConfig()
	if e != nil || !c.Enabled {
		return
	}
	for _, node := range registeredNodes() {
		var last sql.NullTime
		var paused, deleted bool
		db.QueryRow("select last_seen,paused,deleted from node_presence where node=$1", node).Scan(&last, &paused, &deleted)
		if paused || deleted || isMuted(node, "") {
			continue
		}
		offline := last.Valid && time.Since(last.Time) > time.Duration(c.OfflineSeconds)*time.Second
		if c.Agent && last.Valid {
			msg := node + " Agent 已恢复联系"
			if offline {
				msg = fmt.Sprintf("%s Agent 失联，最后联系 %s", node, last.Time.Format(time.RFC3339))
			}
			alertTransition("agent:"+node, "agent", node, "", msg, offline, c)
		}
		if offline || !c.Probe {
			continue
		}
		for _, t := range tasks(node) {
			if isMuted(node, t.Name) {
				continue
			}
			n := c.Failures
			if c.Successes > n {
				n = c.Successes
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			h, e := history(ctx, t, n)
			cancel()
			if e != nil || len(h) == 0 {
				continue
			}
			if time.Since(h[0].Ts) > time.Duration(2*t.Every+t.Timeout)*time.Second {
				continue
			}
			fails, success := 0, 0
			for _, v := range h {
				if !v.OK {
					fails++
				} else {
					break
				}
			}
			for _, v := range h {
				if v.OK {
					success++
				} else {
					break
				}
			}
			key := "probe:" + node + ":" + t.Name
			if fails >= c.Failures {
				alertTransition(key, "probe", node, t.Name, node+" → "+t.Name+" 探测异常："+h[0].Stage, true, c)
			}
			if success >= c.Successes {
				alertTransition(key, "probe", node, t.Name, node+" → "+t.Name+" 探测已恢复", false, c)
			}
		}
	}
}

func deliverAlerts() {
	c, _ := alertConfig()
	rows, e := db.Query("select id,webhook,message,node,kind,target from alert_events where status='pending' and next_try<=now() and created<=now()-$1*interval '1 second' order by id limit 100", c.MergeSeconds)
	if e != nil {
		return
	}
	type job struct {
		id                           int64
		url, msg, node, kind, target string
	}
	groups := map[string][]job{}
	order := []string{}
	for rows.Next() {
		var j job
		rows.Scan(&j.id, &j.url, &j.msg, &j.node, &j.kind, &j.target)
		key := fmt.Sprint(j.id)
		if c.MergeSeconds > 0 {
			key = j.url + "|" + j.node + "|" + j.kind
		}
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], j)
	}
	rows.Close()
	for _, key := range order {
		group := groups[key]
		unmuted := []job{}
		for _, j := range group {
			if isMuted(j.node, j.target) || nodePaused(j.node) {
				db.Exec("update alert_events set status='suppressed' where id=$1", j.id)
			} else {
				unmuted = append(unmuted, j)
			}
		}
		group = unmuted
		if len(group) == 0 {
			continue
		}
		var ch Channel
		if json.Unmarshal([]byte(group[0].url), &ch) != nil {
			ch = Channel{Type: "webhook", URL: group[0].url}
		}
		text := group[0].msg
		if len(group) > 1 {
			text = fmt.Sprintf("ProbePilot 合并通知 · %s · %d 项", group[0].node, len(group))
			for _, j := range group {
				text += "\n" + j.msg
			}
		}

		status := "sent"
		failure := ""
		if e := sendChannel(ch, text); e != nil {
			failure = e.Error()
			status = "pending"
		}
		for _, j := range group {
			db.Exec("update alert_events set attempts=attempts+1,status=case when $2='pending' and attempts>=4 then 'failed' else $2 end,next_try=now()+interval '30 seconds',last_attempt=now(),last_error=$3,delivery_history=delivery_history||jsonb_build_array(jsonb_build_object('Time',now(),'Success',$2='sent','Error',$3::text)) where id=$1", j.id, status, failure)
		}
	}
}
func alertLoop() {
	for {
		alertTick()
		deliverAlerts()
		time.Sleep(5 * time.Second)
	}
}
func alertRecords(w http.ResponseWriter, r *http.Request) {
	rows, e := db.Query("select id,kind,node,target,message,created,status,attempts,webhook,last_attempt,last_error,delivery_history,next_try from alert_events order by id desc limit 200")
	if e != nil {
		w.WriteHeader(500)
		return
	}
	defer rows.Close()
	out := []any{}
	for rows.Next() {
		var id int64
		var kind, node, target, msg, status, destination string
		var ts time.Time
		var tries int
		var last sql.NullTime
		var errorText string
		var detail json.RawMessage
		var next time.Time
		rows.Scan(&id, &kind, &node, &target, &msg, &ts, &status, &tries, &destination, &last, &errorText, &detail, &next)
		var channel Channel
		json.Unmarshal([]byte(destination), &channel)
		label := channel.Name
		if label == "" {
			label = channel.Type
		}
		out = append(out, map[string]any{"LastAttempt": last.Time, "LastError": errorText, "History": detail, "NextTry": next, "Channel": label, "ID": id, "Kind": kind, "Node": node, "Target": target, "Message": msg, "Time": ts, "Status": status, "Attempts": tries})
	}
	json.NewEncoder(w).Encode(out)
}
