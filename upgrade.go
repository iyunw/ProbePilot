package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var releaseLabel = "development"

const upgradeSchema = `create table if not exists agent_upgrades(node text primary key,status text not null default '',platform text not null default '',version text not null default '');`

func artifact(platform string) (string, string, error) {
	if platform != "linux-amd64" && platform != "linux-arm64" && platform != "windows-amd64" {
		return "", "", fmt.Errorf("unsupported")
	}
	exe, e := os.Executable()
	if e != nil {
		return "", "", e
	}
	name := "probepilot-" + platform
	if strings.HasPrefix(platform, "windows") {
		name += ".exe"
	}
	p := filepath.Join(filepath.Dir(exe), "releases", name)
	f, e := os.Open(p)
	if e != nil {
		return "", "", e
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return "", "", e
	}
	return p, hex.EncodeToString(h.Sum(nil)), nil
}
func requestUpgrade(w http.ResponseWriter, r *http.Request) {
	var v struct{ Node string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&v) != nil || agentToken(v.Node) == "" {
		w.WriteHeader(400)
		return
	}
	var platform, current string
	if db.QueryRow("select platform,version from agent_upgrades where node=$1", v.Node).Scan(&platform, &current) != nil || platform == "" {
		http.Error(w, "Agent 版本不支持面板升级，请先手动更新一次", 409)
		return
	}
	if _, latest, e := artifact(platform); e == nil && latest == current {
		w.WriteHeader(204)
		return
	} else if e != nil {
		http.Error(w, "服务器缺少该平台发布包", 409)
		return
	}
	_, e := db.Exec("update agent_upgrades set status='pending' where node=$1", v.Node)
	if e != nil {
		w.WriteHeader(500)
	}
}
func upgradePoll(w http.ResponseWriter, r *http.Request) {
	node := r.Header.Get("Node")
	var v struct{ Platform, Version, Result string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&v) != nil {
		w.WriteHeader(400)
		return
	}
	var status string
	db.QueryRow("select status from agent_upgrades where node=$1", node).Scan(&status)
	if v.Result != "" {
		status = v.Result
		if status != "success" && status != "failed" {
			w.WriteHeader(400)
			return
		}
	}
	_, e := db.Exec("insert into agent_upgrades(node,status,platform,version) values($1,$2,$3,$4) on conflict(node) do update set status=$2,platform=$3,version=$4", node, status, v.Platform, v.Version)
	if e != nil {
		w.WriteHeader(500)
		return
	}
	if status != "pending" {
		json.NewEncoder(w).Encode(map[string]string{})
		return
	}
	_, hash, e := artifact(v.Platform)
	if e != nil {
		w.WriteHeader(409)
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"SHA256": hash, "Path": "/agent/binary?platform=" + v.Platform})
}
func upgradeBinary(w http.ResponseWriter, r *http.Request) {
	p, _, e := artifact(r.URL.Query().Get("platform"))
	if e != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, p)
}
func fileHash(path string) string {
	f, e := os.Open(path)
	if e != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil))
}
func checkUpgrade(id Identity) {
	exe, e := os.Executable()
	if e != nil {
		return
	}
	if releaseLabel == "" {
		return
	}
	platform := runtime.GOOS + "-" + runtime.GOARCH
	result := os.Getenv("PROBEPILOT_UPGRADE_RESULT")
	os.Unsetenv("PROBEPILOT_UPGRADE_RESULT")
	payload := map[string]string{"Platform": platform, "Version": fileHash(exe), "Result": result}
	var v struct{ SHA256, Path string }
	if call("POST", id.Server+"/agent/upgrade", id.Node, id.Token, payload, &v) != nil || v.SHA256 == "" {
		return
	}
	report := func(status string) {
		payload["Result"] = status
		call("POST", id.Server+"/agent/upgrade", id.Node, id.Token, payload, nil)
	}
	if v.SHA256 == payload["Version"] {
		report("success")
		return
	}
	u := id.Server + v.Path
	req, e := http.NewRequest("GET", u, nil)
	if e != nil {
		return
	}
	req.Header.Set("Node", id.Node)
	req.Header.Set("Authorization", "Bearer "+id.Token)
	httpClient := &http.Client{Timeout: 2 * time.Minute, CheckRedirect: client.CheckRedirect}
	res, e := httpClient.Do(req)
	if e != nil {
		report("failed")
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		report("failed")
		return
	}
	next := exe + ".next"
	if runtime.GOOS == "windows" {
		next = filepath.Join(filepath.Dir(exe), "probepilot-"+v.SHA256[:16]+".exe")
	}
	f, e := os.OpenFile(next, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0700)
	if e != nil {
		report("failed")
		return
	}
	_, e = io.Copy(f, io.LimitReader(res.Body, 128*1024*1024))
	f.Close()
	if e != nil || fileHash(next) != v.SHA256 {
		report("failed")
		return
	}
	os.Setenv("PROBEPILOT_UPGRADE_RESULT", "success")
	if e = activateUpgrade(exe, next); e != nil {
		os.Unsetenv("PROBEPILOT_UPGRADE_RESULT")
		report("failed")
		log.Print("upgrade activation failed")
	}
}
