package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

type ServerAddress struct {
	Name, URL string
	Default   bool
}

const serverAddressSchema = `create table if not exists server_addresses(id int primary key,entries jsonb not null);`

func serverAddresses(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		var b []byte
		if db.QueryRow("select entries from server_addresses where id=1").Scan(&b) != nil {
			b = []byte("[]")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
		return
	}
	var entries []ServerAddress
	if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&entries) != nil || len(entries) > 30 {
		w.WriteHeader(400)
		return
	}
	seen := map[string]bool{}
	defaults := 0
	for i := range entries {
		v := &entries[i]
		v.Name = strings.TrimSpace(v.Name)
		v.URL = strings.TrimRight(strings.TrimSpace(v.URL), "/")
		u, e := url.Parse(v.URL)
		if v.Name == "" || e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(v.URL, "'\"\r\n ") || seen[v.URL] {
			http.Error(w, "名称或地址无效，地址不能重复", 400)
			return
		}
		seen[v.URL] = true
		if v.Default {
			defaults++
		}
	}
	if len(entries) > 0 && defaults != 1 {
		http.Error(w, "请选择一个默认地址", 400)
		return
	}
	b, _ := json.Marshal(entries)
	if _, e := db.Exec("insert into server_addresses values(1,$1) on conflict(id) do update set entries=$1", b); e != nil {
		w.WriteHeader(500)
	}
}
