package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

func historicalSearch(w http.ResponseWriter, r *http.Request) {
	start, e1 := time.Parse(time.RFC3339, r.URL.Query().Get("start"))
	end, e2 := time.Parse(time.RFC3339, r.URL.Query().Get("end"))
	if e1 != nil || e2 != nil || !end.After(start) {
		http.Error(w, "invalid range", 400)
		return
	}
	q := r.URL.Query()
	node, target, state := q.Get("node"), q.Get("target"), q.Get("status")
	if state != "" && state != "success" && state != "failure" {
		w.WriteHeader(400)
		return
	}
	var days int
	if db.QueryRow("select days from policy where id=1").Scan(&days) != nil {
		w.WriteHeader(500)
		return
	}
	cutoffTime := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	if start.Before(cutoffTime) {
		start = cutoffTime
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	where := "ts >= $1 and ts < $2 and ($3='' or node=$3) and ($4='' or name=$4) and ($5='' or ok=($5='success'))"
	args := []any{start, end, node, target, state}
	cursor := ""
	if q.Get("before") != "" {
		before, e := time.Parse(time.RFC3339Nano, q.Get("before"))
		id, e2 := strconv.ParseInt(q.Get("id"), 10, 64)
		if e != nil || e2 != nil {
			w.WriteHeader(400)
			return
		}
		cursor = " and (ts,id)<($6,$7)"
		args = append(args, before, id)
	}
	rows, e := db.QueryContext(ctx, "select id,node,name,ok,ms,stage,ts,revision from samples where "+where+cursor+" order by ts desc,id desc limit 501", args...)
	if e != nil {
		http.Error(w, "history query failed", 500)
		return
	}
	items := []map[string]any{}
	for rows.Next() {
		var id, ms int64
		var n, t, stage, revision string
		var ok bool
		var ts time.Time
		if rows.Scan(&id, &n, &t, &ok, &ms, &stage, &ts, &revision) != nil {
			rows.Close()
			w.WriteHeader(500)
			return
		}
		if roleOf(r).Role == "readonly" && !ok {
			stage = "探测异常"
		}
		items = append(items, map[string]any{"ID": id, "Node": n, "Target": t, "OK": ok, "MS": ms, "Stage": stage, "Time": ts, "Revision": revision})
	}
	err := rows.Err()
	rows.Close()
	if err != nil {
		w.WriteHeader(500)
		return
	}
	more := len(items) > 500
	if more {
		items = items[:500]
	}
	if q.Get("format") == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=probe-history.csv")
		cw := csv.NewWriter(w)
		cw.Write([]string{"time", "node", "target", "success", "ms", "stage", "revision"})
		safe := func(v any) string {
			s := fmt.Sprint(v)
			if len(s) > 0 && (s[0] == '=' || s[0] == '+' || s[0] == '-' || s[0] == '@') {
				s = "'" + s
			}
			return s
		}
		for _, v := range items {
			cw.Write([]string{safe(v["Time"]), safe(v["Node"]), safe(v["Target"]), safe(v["OK"]), safe(v["MS"]), safe(v["Stage"]), safe(v["Revision"])})
		}
		cw.Flush()
		return
	}
	var total, success int64
	var avg, max float64
	if e = db.QueryRowContext(ctx, "select count(*),count(*) filter(where ok),coalesce(avg(ms) filter(where ok),0),coalesce(max(ms) filter(where ok),0) from samples where "+where, start, end, node, target, state).Scan(&total, &success, &avg, &max); e != nil {
		http.Error(w, "history statistics failed", 500)
		return
	}
	bucket := int64(end.Sub(start).Seconds() / 300)
	if bucket < 1 {
		bucket = 1
	}
	trend := []any{}
	tr, e := db.QueryContext(ctx, "select floor(extract(epoch from ts)/$6)*$6,count(*),count(*) filter(where not ok),coalesce(avg(ms) filter(where ok),0) from samples where "+where+" group by 1 order by 1", start, end, node, target, state, bucket)
	if e != nil {
		http.Error(w, "trend query failed", 500)
		return
	}
	for tr.Next() {
		var epoch float64
		var n, f int64
		var a float64
		tr.Scan(&epoch, &n, &f, &a)
		trend = append(trend, map[string]any{"Time": time.Unix(int64(epoch), 0), "Count": n, "Failures": f, "AverageMS": a})
	}
	tr.Close()
	json.NewEncoder(w).Encode(map[string]any{"Items": items, "More": more, "Total": total, "Success": success, "AverageMS": avg, "MaxMS": max, "Trend": trend, "EffectiveStart": start, "End": end})
}
func historyOptions(w http.ResponseWriter, r *http.Request) {
	rows, e := db.Query("select distinct node,name from samples where ts >= " + cutoff + " order by node,name limit 5000")
	if e != nil {
		w.WriteHeader(500)
		return
	}
	defer rows.Close()
	out := []any{}
	for rows.Next() {
		var node, target string
		rows.Scan(&node, &target)
		out = append(out, map[string]string{"Node": node, "Target": target})
	}
	json.NewEncoder(w).Encode(out)
}
