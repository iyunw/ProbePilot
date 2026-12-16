package main

import (
	"context"
	"database/sql"
	"fmt"
	_ "github.com/go-sql-driver/mysql"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func databaseKind(k string) bool {
	return k == "pg" || k == "redis" || k == "mysql" || k == "clickhouse" || k == "mongodb"
}
func expectedState(kind, expected string, ro bool) string {
	if expected == "readonly" && !ro {
		return kind + " expected readonly actual writable"
	}
	if expected == "writable" && ro {
		return kind + " expected writable actual readonly"
	}
	return ""
}
func mysqlProbe(ctx context.Context, t Target) string {
	d, e := sql.Open("mysql", t.Address)
	if e != nil {
		return "mysql config"
	}
	defer d.Close()
	d.SetMaxOpenConns(1)
	c, e := d.Conn(ctx)
	if e != nil {
		return "mysql connect"
	}
	defer c.Close()
	var ro, super, session int
	if t.Expected != "" || t.Mode == "readwrite" {
		if c.QueryRowContext(ctx, "select @@global.read_only,@@global.super_read_only,@@session.transaction_read_only").Scan(&ro, &super, &session) != nil {
			return "mysql state check"
		}
		readonly := ro != 0 || super != 0 || session != 0
		if stage := expectedState("mysql", t.Expected, readonly); stage != "" {
			return stage
		}
		if readonly && t.Mode == "readwrite" {
			return "mysql readonly"
		}
	}
	if t.Mode != "readwrite" {
		var n int
		if c.QueryRowContext(ctx, "select 1").Scan(&n) != nil || n != 1 {
			return "mysql read"
		}
		return "ok"
	}
	if _, e = c.ExecContext(ctx, "create table if not exists probepilot_probe_check(id varchar(100) primary key,value varchar(100) not null) ENGINE=InnoDB"); e != nil {
		return "mysql table setup"
	}
	tx, e := c.BeginTx(ctx, nil)
	if e != nil {
		return "mysql begin"
	}
	defer tx.Rollback()
	id := fmt.Sprint(time.Now().UnixNano())
	if _, e = tx.ExecContext(ctx, "insert into probepilot_probe_check(id,value) values(?,?)", id, id); e != nil {
		return "mysql write"
	}
	var value string
	if tx.QueryRowContext(ctx, "select value from probepilot_probe_check where id=?", id).Scan(&value) != nil || value != id {
		return "mysql read"
	}
	res, e := tx.ExecContext(ctx, "delete from probepilot_probe_check where id=?", id)
	if e != nil {
		return "mysql cleanup"
	}
	n, e := res.RowsAffected()
	if e != nil || n != 1 {
		return "mysql cleanup"
	}
	if tx.Commit() != nil {
		return "mysql commit"
	}
	return "ok"
}
func clickhouseProbe(ctx context.Context, t Target) string {
	u, e := url.Parse(t.Address)
	if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "clickhouse config"
	}
	query := func(ctx context.Context, q string) (string, error) {
		req, e := http.NewRequestWithContext(ctx, "POST", u.String(), strings.NewReader(q))
		if e != nil {
			return "", e
		}
		res, e := client.Do(req)
		if e != nil {
			return "", e
		}
		defer res.Body.Close()
		b, e := io.ReadAll(io.LimitReader(res.Body, 65536))
		if e != nil || res.StatusCode != 200 {
			return "", fmt.Errorf("query failed")
		}
		return strings.TrimSpace(string(b)), nil
	}
	if t.Expected != "" || t.Mode == "readwrite" {
		v, e := query(ctx, "SELECT value FROM system.settings WHERE name='readonly' FORMAT TabSeparated")
		if e != nil || v != "0" && v != "1" && v != "2" {
			return "clickhouse state check"
		}
		if stage := expectedState("clickhouse", t.Expected, v != "0"); stage != "" {
			return stage
		}
		if v != "0" && t.Mode == "readwrite" {
			return "clickhouse readonly"
		}
	}
	if t.Mode != "readwrite" {
		v, e := query(ctx, "SELECT 1 FORMAT TabSeparated")
		if e != nil || v != "1" {
			return "clickhouse read"
		}
		return "ok"
	}
	table := fmt.Sprintf("probepilot_check_%d", time.Now().UnixNano())
	if _, e = query(ctx, "CREATE TABLE "+table+" (value String) ENGINE=Memory"); e != nil {
		return "clickhouse table setup"
	}
	cleanup := func() error {
		cc, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, e := query(cc, "DROP TABLE IF EXISTS "+table)
		return e
	}
	id := fmt.Sprint(time.Now().UnixNano())
	if _, e = query(ctx, "INSERT INTO "+table+" VALUES ('"+id+"')"); e != nil {
		if cleanup() != nil {
			return "clickhouse cleanup"
		}
		return "clickhouse write"
	}
	v, e := query(ctx, "SELECT value FROM "+table+" FORMAT TabSeparated")
	if e != nil || v != id {
		if cleanup() != nil {
			return "clickhouse cleanup"
		}
		return "clickhouse read"
	}
	if cleanup() != nil {
		return "clickhouse cleanup"
	}
	return "ok"
}
