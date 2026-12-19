package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type AgentRuntime struct {
	mu               sync.Mutex
	snapshot         Snapshot
	running          map[string]bool
	dropped, skipped int64
}

func atomicJSON(path string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	f, e := os.OpenFile(path+".tmp", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(path+".tmp", path)
}
func cacheDir() string {
	path := "agent-identity.json"
	for i, arg := range os.Args {
		if arg == "--state" && i+1 < len(os.Args) {
			path = os.Args[i+1]
		}
		if strings.HasPrefix(arg, "--state=") {
			path = strings.TrimPrefix(arg, "--state=")
		}
	}
	return path + ".cache"
}
func reliableAgent() {
	id := agentIdentity()
	root := cacheDir()
	check(os.MkdirAll(filepath.Join(root, "queue"), 0700))
	state := &AgentRuntime{running: map[string]bool{}}
	var counters struct{ Dropped, Skipped int64 }
	if b, e := os.ReadFile(filepath.Join(root, "counters.json")); e == nil {
		json.Unmarshal(b, &counters)
		state.dropped = counters.Dropped
		state.skipped = counters.Skipped
	}
	if b, e := os.ReadFile(filepath.Join(root, "tasks.json")); e == nil {
		json.Unmarshal(b, &state.snapshot)
	}
	concurrency := 16
	if n, e := strconv.Atoi(os.Getenv("AGENT_CONCURRENCY")); e == nil && n >= 1 && n <= 256 {
		concurrency = n
	}
	semaphore := make(chan struct{}, concurrency)
	go func() {
		for {
			var snap Snapshot
			if call("GET", id.Server+"/agent/sync", id.Node, id.Token, nil, &snap) == nil && len(snap.Revision) == 64 {
				if e := atomicJSON(filepath.Join(root, "tasks.json"), snap); e == nil {
					state.mu.Lock()
					state.snapshot = snap
					state.mu.Unlock()
				} else {
					log.Print("task cache write failed")
				}
			}
			files, _ := filepath.Glob(filepath.Join(root, "queue", "*.json"))
			state.mu.Lock()
			ack := map[string]any{"Revision": state.snapshot.Revision, "Running": len(state.running), "Queued": len(files), "Dropped": state.dropped, "Skipped": state.skipped}
			state.mu.Unlock()
			atomicJSON(filepath.Join(root, "counters.json"), ack)
			post(id.Server+"/agent/ack", id.Node, id.Token, ack)
			if snap.Discovery {
				services, err := localListeners()
				message := ""
				if err != nil {
					message = "listener enumeration failed"
				}
				post(id.Server+"/agent/discovery", id.Node, id.Token, map[string]any{"Services": services, "Error": message})
			}
			time.Sleep(15 * time.Second)
		}
	}()
	go func() {
		for {
			files, _ := filepath.Glob(filepath.Join(root, "queue", "*.json"))
			for _, path := range files {
				b, e := os.ReadFile(path)
				if e != nil {
					continue
				}
				var v Result
				if json.Unmarshal(b, &v) != nil {
					log.Print("corrupt queued result")
					continue
				}
				if e := post(id.Server+"/report", id.Node, id.Token, v); e != nil {
					if e.Error() == "status 400" {
						state.mu.Lock()
						state.dropped++
						state.mu.Unlock()
						os.Remove(path)
						log.Print("invalid queued result discarded")
						continue
					}
					break
				}
				os.Remove(path)
			}
			time.Sleep(2 * time.Second)
		}
	}()
	next := map[string]time.Time{}
	lastUpgrade := time.Now()
	for {
		if time.Since(lastUpgrade) > time.Minute {
			state.mu.Lock()
			idle := len(state.running) == 0
			state.mu.Unlock()
			if idle {
				checkUpgrade(id)
				lastUpgrade = time.Now()
			}
		}
		state.mu.Lock()
		snap := state.snapshot
		state.mu.Unlock()
		if time.Now().Before(snap.Expires) {
			for _, t := range snap.Tasks {
				if time.Now().Before(next[t.Name]) {
					continue
				}
				next[t.Name] = time.Now().Add(time.Duration(t.Every) * time.Second)
				state.mu.Lock()
				busy := state.running[t.Name]
				state.mu.Unlock()
				if busy {
					state.mu.Lock()
					state.skipped++
					state.mu.Unlock()
					continue
				}
				select {
				case semaphore <- struct{}{}:
				default:
					state.mu.Lock()
					state.skipped++
					state.mu.Unlock()
					continue
				}
				state.mu.Lock()
				state.running[t.Name] = true
				state.mu.Unlock()
				go func(t Task, revision string) {
					defer func() { <-semaphore; state.mu.Lock(); delete(state.running, t.Name); state.mu.Unlock() }()
					start := time.Now()
					ctx, cancel := context.WithTimeout(context.Background(), time.Duration(t.Timeout)*time.Second)
					defer cancel()
					stage := probe(ctx, t.Kind, Target{Kind: t.Kind, Address: t.Address, Mode: t.Mode, Expected: t.Expected, HTTP: t.HTTP})
					v := Result{Name: t.Name, OK: stage == "ok", MS: time.Since(start).Milliseconds(), Stage: stage, Execution: randomToken(), Revision: revision, SampledAt: start.UTC()}
					state.mu.Lock()
					defer state.mu.Unlock()
					files, _ := filepath.Glob(filepath.Join(root, "queue", "*.json"))
					var size int64
					for _, p := range files {
						if f, e := os.Stat(p); e == nil {
							size += f.Size()
						}
					}
					if len(files) >= 10000 || size >= 100*1024*1024 {
						state.dropped++
						log.Print("result queue full")
						return
					}
					path := filepath.Join(root, "queue", fmt.Sprintf("%020d-%s.json", start.UnixNano(), v.Execution))
					if atomicJSON(path, v) != nil {
						state.dropped++
						log.Print("result queue write failed")
					}
				}(t, snap.Revision)
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
}
