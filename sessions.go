package main

import (
	"net/http"
	"time"
)

const sessionSchema = `create table if not exists web_sessions(hash text primary key,username text not null,expires timestamptz not null);`
const loginPage = `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>登录 · ProbePilot</title><style>*{box-sizing:border-box}body{margin:0;min-height:100vh;display:grid;place-items:center;background:#eef3fa;color:#1a3355;font:14px "Segoe UI","Microsoft YaHei",sans-serif}form{width:min(380px,92vw);padding:36px;background:white;border:1px solid #dfe7f2;border-radius:18px;box-shadow:0 18px 60px #19375712}h1{font-size:25px}p{color:#778ba5}label{display:block;margin-top:22px}input,button{width:100%;padding:12px;margin-top:8px;border-radius:8px;border:1px solid #dbe3ef;font:inherit}button{margin-top:28px;background:#2f68e4;color:white;border:0;cursor:pointer}</style><form method="post" action="/login"><svg width="42" height="42" viewBox="0 0 34 34"><rect width="34" height="34" rx="10" fill="#2967ea"/><path d="M4 18H11L15 8L20 26L24 15H30" stroke="white" stroke-width="2.5" fill="none"/></svg><h1>登录 ProbePilot</h1><p>网络与服务探测中心</p><label>用户名<input name="username" required autocomplete="username"></label><label>密码<input type="password" name="password" required autocomplete="current-password"></label><button>登录</button></form></html>`

func showLogin(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(loginPage))
}
func login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if r.ParseForm() != nil {
		w.WriteHeader(400)
		return
	}
	name, password := r.FormValue("username"), r.FormValue("password")
	if _, ok := authenticate(name, password); !ok {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(401)
		w.Write([]byte(loginPage + `<script>alert('用户名或密码错误')</script>`))
		return
	}
	token := randomToken()
	expires := time.Now().Add(12 * time.Hour)
	if _, e := db.Exec("insert into web_sessions values($1,$2,$3)", digest(token), name, expires); e != nil {
		w.WriteHeader(500)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "probepilot_session", Value: token, Path: "/", HttpOnly: true, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https", SameSite: http.SameSiteStrictMode, MaxAge: 43200})
	http.SetCookie(w, &http.Cookie{Name: "probepilot_logged_out", Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
func sessionIdentity(r *http.Request) (authInfo, bool) {
	cookie, e := r.Cookie("probepilot_session")
	if e != nil {
		return authInfo{}, false
	}
	var v authInfo
	e = db.QueryRow("select u.username,u.role from web_sessions s join app_users u on u.username=s.username where s.hash=$1 and s.expires>now()", digest(cookie.Value)).Scan(&v.Name, &v.Role)
	return v, e == nil
}
func logout(w http.ResponseWriter, r *http.Request) {
	if c, e := r.Cookie("probepilot_session"); e == nil {
		db.Exec("delete from web_sessions where hash=$1", digest(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: "probepilot_session", Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	http.SetCookie(w, &http.Cookie{Name: "probepilot_logged_out", Value: "1", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	w.WriteHeader(204)
}
