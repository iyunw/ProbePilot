package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
)

const configurationSchema = "create table if not exists application_config(id int primary key check(id=1),payload jsonb not null,updated_at timestamptz not null default now());"

type configExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func persistConfiguration(ctx context.Context, executor configExecutor, next Config) error {
	if d, ok := executor.(*sql.DB); ok && d == nil {
		return fmt.Errorf("configuration database unavailable")
	}
	b, e := json.Marshal(next)
	if e != nil {
		return e
	}
	_, e = executor.ExecContext(ctx, "insert into application_config(id,payload) values(1,$1) on conflict(id) do update set payload=$1,updated_at=now()", b)
	return e
}
func validateConfiguration(next *Config) error {
	if next.Agents == nil {
		next.Agents = map[string]string{}
	}
	if next.Targets == nil {
		seen := map[string]bool{}
		for _, t := range next.Tasks {
			if !seen[t.Name] {
				next.Targets = append(next.Targets, Task{Name: t.Name, Kind: t.Kind, Address: t.Address, Mode: t.Mode, Expected: t.Expected, HTTP: t.HTTP})
				seen[t.Name] = true
			}
		}
	}
	seen := map[[2]string]bool{}
	for _, t := range next.Tasks {
		k := [2]string{t.Node, t.Name}
		if seen[k] || t.Node == "" || t.Name == "" || t.Timeout < 1 || t.Every <= t.Timeout || t.Every > 86400 || (!databaseKind(t.Kind) && t.Kind != "ping" && t.Kind != "tcp" && t.Kind != "http") {
			return fmt.Errorf("invalid task configuration")
		}
		seen[k] = true
	}
	for _, token := range next.Agents {
		if len(token) < 24 {
			return fmt.Errorf("invalid static node token")
		}
	}
	return nil
}
func loadConfiguration(path string) error {
	tx, e := db.BeginTx(context.Background(), nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("select pg_advisory_xact_lock(729104)"); e != nil {
		return e
	}
	var b []byte
	var next Config
	e = tx.QueryRow("select payload from application_config where id=1").Scan(&b)
	if e == sql.ErrNoRows {
		b, e = os.ReadFile(path)
		if os.IsNotExist(e) {
			e = nil
			next = Config{Agents: map[string]string{}, Tasks: []Task{}, Targets: []Task{}}
		} else if e == nil {
			e = json.Unmarshal(b, &next)
		}
		if e != nil {
			return fmt.Errorf("legacy configuration import failed: %w", e)
		}
		if e = validateConfiguration(&next); e != nil {
			return e
		}
		if e = persistConfiguration(context.Background(), tx, next); e != nil {
			return e
		}
	} else if e != nil {
		return e
	} else {
		if e = json.Unmarshal(b, &next); e != nil {
			return e
		}
		if e = validateConfiguration(&next); e != nil {
			return e
		}
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	configMu.Lock()
	cfg = next
	configMu.Unlock()
	return nil
}
