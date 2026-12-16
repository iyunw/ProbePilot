package main

import (
	"context"
	"encoding/json"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"strings"
)

const usersSchema = `create table if not exists app_users(username text primary key,password_hash text not null,role text not null check(role in ('admin','readonly')));`

type authInfo struct{ Name, Role string }
type authKey struct{}

func bootstrapAdmin(password string) error {
	var n int
	if e := db.QueryRow("select count(*) from app_users where role='admin'").Scan(&n); e != nil {
		return e
	}
	if n > 0 {
		return nil
	}
	hash, e := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if e != nil {
		return e
	}
	_, e = db.Exec("insert into app_users values('admin',$1,'admin') on conflict do nothing", string(hash))
	return e
}
func authenticate(name, password string) (authInfo, bool) {
	var hash, role string
	if db.QueryRow("select password_hash,role from app_users where username=$1", name).Scan(&hash, &role) != nil {
		return authInfo{}, false
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return authInfo{}, false
	}
	return authInfo{name, role}, true
}
func roleOf(r *http.Request) authInfo { v, _ := r.Context().Value(authKey{}).(authInfo); return v }
func canRead(role, path, method string) bool {
	if role == "admin" {
		return true
	}
	if path == "/logout" && method == "POST" {
		return true
	}
	return role == "readonly" && method == "GET" && (path == "/" || path == "/me" || path == "/state" || path == "/history" || path == "/history/search" || path == "/history/options")
}
func usersAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		rows, e := db.Query("select username,role from app_users order by role,username")
		if e != nil {
			w.WriteHeader(500)
			return
		}
		defer rows.Close()
		out := []any{}
		for rows.Next() {
			var name, role string
			rows.Scan(&name, &role)
			out = append(out, map[string]string{"Name": name, "Role": role})
		}
		json.NewEncoder(w).Encode(out)
		return
	}
	var v struct{ Name, Password, Action, CurrentPassword string }
	if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&v) != nil || strings.TrimSpace(v.Name) == "" || len(v.Name) > 64 {
		http.Error(w, "invalid account", 400)
		return
	}
	if v.Action == "delete" {
		_, e := db.Exec("delete from app_users where username=$1 and role='readonly'", v.Name)
		if e != nil {
			w.WriteHeader(500)
		}
		return
	}
	if len(v.Password) < 10 || len(v.Password) > 72 {
		http.Error(w, "密码至少 10 位，且不超过 72 字节", 400)
		return
	}
	hash, e := bcrypt.GenerateFromPassword([]byte(v.Password), bcrypt.DefaultCost)
	if e != nil {
		w.WriteHeader(500)
		return
	}
	if v.Action == "self" {
		if _, ok := authenticate(roleOf(r).Name, v.CurrentPassword); !ok {
			http.Error(w, "当前密码不正确", 400)
			return
		}
		_, e = db.Exec("update app_users set username=$1,password_hash=$2 where username=$3 and role='admin'", v.Name, string(hash), roleOf(r).Name)
	} else {
		var role string
		db.QueryRow("select role from app_users where username=$1", v.Name).Scan(&role)
		if role == "admin" {
			http.Error(w, "use self action", 400)
			return
		}
		_, e = db.Exec("insert into app_users values($1,$2,'readonly') on conflict(username) do update set password_hash=$2 where app_users.role='readonly'", v.Name, string(hash))
	}
	if e != nil {
		http.Error(w, "account save failed", 409)
		return
	}
	db.Exec("delete from web_sessions where username=$1 or username=$2", v.Name, roleOf(r).Name)
}
func authContext(r *http.Request, v authInfo) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), authKey{}, v))
}
func safeSamples(r *http.Request, h []Sample) []Sample {
	if roleOf(r).Role == "readonly" {
		for i := range h {
			if !h[i].OK {
				h[i].Stage = "探测异常（详细原因仅管理员可见）"
			}
		}
	}
	return h
}
