package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

type Target struct {
	Kind, Address, Mode, Expected string
	HTTP                          HTTPConfig
}

var client = &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func call(method, url, node, key string, in, out any) error {
	b, e := json.Marshal(in)
	if e != nil {
		return e
	}
	req, e := http.NewRequest(method, url, bytes.NewReader(b))
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Node", node)
	}
	res, e := client.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(res.Body).Decode(out)
	}
	return nil
}
func post(url, node, key string, in any) error { return call("POST", url, node, key, in, nil) }
func agent()                                   { reliableAgent() }
func probe(ctx context.Context, k string, t Target) string {
	a := t.Address
	if a == "" || t.Kind != k {
		return "config"
	}
	switch k {
	case "mongodb":
		return mongoProbe(ctx, t)
	case "mysql":
		return mysqlProbe(ctx, t)
	case "clickhouse":
		return clickhouseProbe(ctx, t)
	case "tcp":
		c, e := new(net.Dialer).DialContext(ctx, "tcp", a)
		if e != nil {
			return "connect"
		}
		c.Close()
	case "http":
		return httpProbe(ctx, t)
	case "pg":
		c, e := pgx.Connect(ctx, a)
		if e != nil {
			return "pg connect"
		}
		defer c.Close(context.Background())
		if t.Expected != "" {
			var ro bool
			if c.QueryRow(ctx, "select current_setting('transaction_read_only')::boolean or pg_is_in_recovery()").Scan(&ro) != nil {
				return "pg state check"
			}
			if t.Expected == "readonly" && !ro {
				return "pg expected readonly actual writable"
			}
			if t.Expected == "writable" && ro {
				return "pg expected writable actual readonly"
			}
		}
		if t.Mode == "readwrite" {
			var readonly string
			if c.QueryRow(ctx, "show transaction_read_only").Scan(&readonly) != nil {
				return "pg check readonly"
			}
			if readonly == "on" {
				return "pg readonly"
			}
			var exists bool
			if c.QueryRow(ctx, "select to_regclass('public.probepilot_probe_check') is not null").Scan(&exists) != nil {
				return "pg table check"
			}
			if !exists {
				if _, e = c.Exec(ctx, "create table if not exists public.probepilot_probe_check(id text primary key, value text not null)"); e != nil {
					return "pg table setup"
				}
			}
			tx, e := c.Begin(ctx)
			if e != nil {
				return "pg begin"
			}
			defer tx.Rollback(context.Background())
			id := fmt.Sprintf("%d-%d", time.Now().UnixNano(), c.PgConn().PID())
			if _, e = tx.Exec(ctx, "insert into public.probepilot_probe_check(id,value) values($1,$2)", id, id); e != nil {
				return "pg write"
			}
			var v string
			if tx.QueryRow(ctx, "select value from public.probepilot_probe_check where id=$1", id).Scan(&v) != nil || v != id {
				return "pg read"
			}
			tag, e := tx.Exec(ctx, "delete from public.probepilot_probe_check where id=$1", id)
			if e != nil || tag.RowsAffected() != 1 {
				return "pg cleanup"
			}

			if tx.Commit(ctx) != nil {
				return "pg commit"
			}
			return "ok"
		}
		var n int
		if c.QueryRow(ctx, "select 1").Scan(&n) != nil || n != 1 {
			return "query"
		}
	case "redis":
		opt, e := redis.ParseURL(a)
		if e != nil {
			return "config"
		}
		opt.ContextTimeoutEnabled = true
		opt.MaxRetries = -1
		c := redis.NewClient(opt)
		defer c.Close()
		if t.Expected != "" {
			info, e := c.Info(ctx, "replication").Result()
			if e != nil {
				return "redis state check"
			}
			fields := map[string]string{}
			for _, line := range strings.Split(info, "\n") {
				pair := strings.SplitN(strings.TrimSpace(line), ":", 2)
				if len(pair) == 2 {
					fields[pair[0]] = pair[1]
				}
			}
			role := fields["role"]
			ro := false
			if role == "slave" || role == "replica" {
				flag, ok := fields["slave_read_only"]
				if !ok || flag != "0" && flag != "1" {
					return "redis state check"
				}
				ro = flag == "1"
			} else if role != "master" {
				return "redis state check"
			}
			if stage := expectedState("redis", t.Expected, ro); stage != "" {
				return stage
			}
		}
		if t.Mode == "readwrite" {
			key := fmt.Sprintf("probepilot:check:%d", time.Now().UnixNano())
			if c.Set(ctx, key, key, 30*time.Second).Err() != nil {
				return "redis write"
			}
			cleanup := func() error {
				cc, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				return c.Del(cc, key).Err()
			}
			if c.Get(ctx, key).Val() != key {
				cleanup()
				return "redis read"
			}
			if cleanup() != nil {
				return "redis cleanup"
			}
			return "ok"
		}
		if c.Ping(ctx).Val() != "PONG" {
			return "redis ping"
		}
	case "ping":
		if net.ParseIP(a) == nil {
			return "config"
		}
		flag := "-c"
		if runtime.GOOS == "windows" {
			flag = "-n"
		}
		out, e := exec.CommandContext(ctx, "ping", flag, "1", a).Output()
		if e != nil || runtime.GOOS == "windows" && !bytes.Contains(bytes.ToUpper(out), []byte("TTL=")) && net.ParseIP(a).To4() != nil {
			return "icmp"
		}
	default:
		return "config"
	}
	return "ok"
}
