// autoyes: approve coding-agent permission prompts (Claude Code, Codex) in
// herdr-core terminals, on this Mac or on any `hc machine`, without
// installing anything there.
//
// One loop, one path: something wakes us (an `hc events` line or a 5 s tick),
// we read config, list blocked agents and handle each one:
//
//  1. the agent reports blocked/permission, and the terminal is enabled
//  2. the bottom of the screen is an approve-once dialog with option 1 selected
//  3. the dialog (and the status message) pass the deny rules
//  4. after a quiet moment the same prompt and the same dialog are still there
//  5. Enter
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

const (
	tick     = 5 * time.Second
	quiet    = 3 * time.Second  // the dialog must stand still this long before Enter
	patience = 15 * time.Second // no recognizable dialog for this long: leave it to you
	hcLimit  = 15 * time.Second // per hc call; an unreachable machine must not hang us
)

type listed struct {
	Address string `json:"address"`
	Agent   string `json:"agent"`
	Status  string `json:"status"`
}

type terminal struct {
	Labels   map[string]string `json:"labels"`
	StatusMs int64             `json:"status_ms"`
	Status   *struct {
		App   string `json:"app"`
		State string `json:"state"`
		Kind  string `json:"kind"`
		Msg   string `json:"msg"`
	} `json:"status"`
}

// where names a terminal in the log: its address and its herdr session
// ("project / 1"), kept so the log still says who asked after it is gone.
type where struct{ addr, session string }

type pending struct {
	ms    int64
	since time.Time
}

type daemon struct {
	hc  string
	dir string

	mu      sync.Mutex
	busy    map[string]bool    // address -> being handled
	done    map[string]int64   // address -> status_ms already settled
	waiting map[string]pending // address -> prompt without a recognizable dialog yet
	cfgErr  string             // last config error logged, to log each once
}

func main() {
	home, _ := os.UserHomeDir()
	hcPath := flag.String("hc", "", "path to hc (default: PATH, then ~/.local/bin/hc)")
	dir := flag.String("dir", filepath.Join(home, ".config", "autoyes"), "config/log directory")
	flag.Parse()

	d := &daemon{hc: findHC(*hcPath, home), dir: *dir,
		busy: map[string]bool{}, done: map[string]int64{}, waiting: map[string]pending{}}
	if err := os.MkdirAll(d.dir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "autoyes:", err)
		os.Exit(1)
	}
	d.log("start", where{}, "", "hc="+d.hc)

	wake := make(chan struct{}, 1)
	go d.follow(wake)
	t := time.NewTicker(tick)
	for {
		d.heartbeat()
		d.scan()
		select {
		case <-wake:
		case <-t.C:
		}
	}
}

func findHC(flagged, home string) string {
	if flagged != "" {
		return flagged
	}
	if p, err := exec.LookPath("hc"); err == nil {
		return p
	}
	return filepath.Join(home, ".local", "bin", "hc")
}

// follow turns every `hc events` line into a wake-up. Content is ignored on
// purpose: scan() asks hc for the truth, so a missed or odd event costs at
// most one tick.
func (d *daemon) follow(wake chan<- struct{}) {
	for {
		cmd := exec.Command(d.hc, "events", "--json")
		out, err := cmd.StdoutPipe()
		if err == nil {
			err = cmd.Start()
		}
		if err == nil {
			sc := bufio.NewScanner(out)
			sc.Buffer(make([]byte, 1<<20), 16<<20)
			for sc.Scan() {
				select {
				case wake <- struct{}{}:
				default:
				}
			}
			err = cmd.Wait()
		}
		d.log("events", where{}, "", fmt.Sprintf("stream ended (%v), reconnecting", err))
		time.Sleep(3 * time.Second)
	}
}

func (d *daemon) scan() {
	cfg, ok := d.config()
	if !ok {
		return
	}
	var ls struct {
		Terminals []listed `json:"terminals"`
	}
	if err := d.hcJSON(&ls, "ls"); err != nil {
		d.log("error", where{}, "", "hc ls: "+err.Error())
		return
	}
	for _, t := range ls.Terminals {
		if _, ok := agents[t.Agent]; !ok || t.Status != "blocked" || !d.claim(t.Address) {
			continue
		}
		go func(addr string) {
			defer d.release(addr)
			d.handle(addr, cfg)
		}(t.Address)
	}
}

func (d *daemon) handle(addr string, cfg config) {
	t, rule, ok := d.prompt(addr)
	if !ok || !enabled(cfg, t.Labels) || d.settled(addr, t.StatusMs) {
		return
	}
	at := where{addr, t.Labels["where"]}
	dlg := d.dialog(addr, rule)
	if dlg == "" {
		d.notYet(at, t.StatusMs, t.Status.Msg) // not painted yet, or not an approve-once dialog
		return
	}
	what := summary(t.Status.Msg, dlg)
	if r := deniedBy(cfg, dlg, t.Status.Msg); r != "" {
		d.settle(addr, t.StatusMs)
		d.log("held", at, what, r)
		return
	}
	// hc presses keys only after its own quiet period; standing still first
	// means that wait is over at once, and Enter lands on the dialog we judged.
	time.Sleep(quiet)
	again, _, ok := d.prompt(addr)
	if !ok || again.StatusMs != t.StatusMs || d.dialog(addr, rule) != dlg {
		return // it moved: the next scan judges what is there now
	}
	if _, err := d.hcText("keys", addr, "enter"); err != nil {
		d.log("error", at, what, "hc keys: "+err.Error())
		return
	}
	d.settle(addr, t.StatusMs)
	d.log("approved", at, what, "")
}

// prompt is the terminal when it is a supported agent blocked on a permission.
func (d *daemon) prompt(addr string) (terminal, agentRule, bool) {
	var t terminal
	if err := d.hcJSON(&t, "get", addr); err != nil || t.Status == nil {
		return t, agentRule{}, false
	}
	rule, ok := agents[t.Status.App]
	return t, rule, ok && t.Status.State == "blocked" && t.Status.Kind == "permission"
}

func (d *daemon) dialog(addr string, rule agentRule) string {
	screen, err := d.hcText("read", addr)
	if err != nil {
		return ""
	}
	return dialog(rule, screen)
}

// --- bookkeeping -----------------------------------------------------------

func (d *daemon) claim(addr string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.busy[addr] {
		return false
	}
	d.busy[addr] = true
	return true
}

func (d *daemon) release(addr string) {
	d.mu.Lock()
	delete(d.busy, addr)
	d.mu.Unlock()
}

func (d *daemon) settled(addr string, ms int64) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.done[addr] == ms
}

func (d *daemon) settle(addr string, ms int64) {
	d.mu.Lock()
	d.done[addr] = ms
	delete(d.waiting, addr)
	d.mu.Unlock()
}

// notYet gives a prompt `patience` to show a recognizable dialog, then
// leaves it to the human.
func (d *daemon) notYet(at where, ms int64, msg string) {
	d.mu.Lock()
	p, ok := d.waiting[at.addr]
	if !ok || p.ms != ms {
		p = pending{ms, time.Now()}
		d.waiting[at.addr] = p
	}
	d.mu.Unlock()
	if time.Since(p.since) > patience {
		d.settle(at.addr, ms)
		d.log("skipped", at, msg, "no approve-once dialog with option 1 selected")
	}
}

// --- hc --------------------------------------------------------------------

func (d *daemon) hcText(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), hcLimit)
	defer cancel()
	out, err := exec.CommandContext(ctx, d.hc, args...).Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		err = fmt.Errorf("%v: %s", err, ee.Stderr)
	}
	return string(out), err
}

func (d *daemon) hcJSON(v any, args ...string) error {
	out, err := d.hcText(append(args, "--json")...)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(out), v)
}

// --- files -----------------------------------------------------------------

// config is ok=false when the file cannot be used: then nothing is approved.
func (d *daemon) config() (config, bool) {
	cfg, err := readConfig(filepath.Join(d.dir, "config.json"))
	msg := ""
	if err != nil {
		msg = "config.json unusable, nothing approved until fixed: " + err.Error()
	}
	d.mu.Lock()
	changed := msg != d.cfgErr
	d.cfgErr = msg
	d.mu.Unlock()
	if changed && msg != "" {
		d.log("error", where{}, "", msg)
	}
	return cfg, err == nil
}

func (d *daemon) heartbeat() {
	b, _ := json.Marshal(map[string]any{"pid": os.Getpid(), "ts": time.Now().UnixMilli()})
	_ = os.WriteFile(filepath.Join(d.dir, "state.json"), b, 0o644)
}

var logMu sync.Mutex

func (d *daemon) log(action string, at where, msg, why string) {
	b, _ := json.Marshal(map[string]any{
		"ts": time.Now().UnixMilli(), "action": action, "terminal": at.addr, "session": at.session,
		"msg": msg, "why": why,
	})
	logMu.Lock()
	defer logMu.Unlock()
	path := filepath.Join(d.dir, "log.jsonl")
	if fi, err := os.Stat(path); err == nil && fi.Size() > 256<<10 {
		_ = os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(b, '\n'))
}
