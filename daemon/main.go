// autoyes: approve coding-agent permission prompts (Claude Code, Codex) in
// herdr-core terminals, on this Mac or on any `hc machine`, without
// installing anything there.
//
// One loop, one path: something wakes us (an `hc events` line or a 5 s tick),
// we read config, list blocked agents and handle each one:
//
//  1. the agent reports blocked/permission, and the terminal is enabled
//  2. the bottom of the screen is a dialog whose option 1 is approve-once
//  3. the dialog (and the status message) pass the deny rules
//  4. two reads `poll` apart show the same dialog for the same prompt
//  5. the key that picks option 1 (Claude Code: "1", Codex: Enter)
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
	"strings"
	"sync"
	"time"
)

const (
	tick     = 5 * time.Second
	poll     = 250 * time.Millisecond // a dialog must read the same twice this far apart
	patience = 15 * time.Second       // no recognizable dialog for this long: leave it to you
	hcLimit  = 15 * time.Second       // per hc call; an unreachable machine must not hang us
	strayAge = 2 * time.Minute        // a lone "1" in the input box this soon after ours is ours
	keyLimit = 90 * time.Second       // hc holds keys while a person types (draft_wait, 60 s by default)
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

type daemon struct {
	hc  string
	dir string

	mu     sync.Mutex
	busy   map[string]bool      // address -> being handled
	done   map[string]judged    // address -> the prompt last answered, held or skipped
	sent   map[string]time.Time // address -> when we last pressed "1" there
	cfgErr string               // last config error logged, to log each once
}

func main() {
	home, _ := os.UserHomeDir()
	hcPath := flag.String("hc", "", "path to hc (default: PATH, then ~/.local/bin/hc)")
	dir := flag.String("dir", filepath.Join(home, ".config", "autoyes"), "config/log directory")
	flag.Parse()

	d := &daemon{hc: findHC(*hcPath, home), dir: *dir,
		busy: map[string]bool{}, done: map[string]judged{}, sent: map[string]time.Time{}}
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

// handle watches one prompt until its dialog reads the same twice in a row,
// then holds or answers it. A prompt that is answered or replaced meanwhile is
// dropped: the next scan judges what is there now.
func (d *daemon) handle(addr string, cfg config) {
	t, rule, ok := d.prompt(addr)
	if !ok || !enabled(cfg, t.Labels) || d.judged(addr, judged{t.StatusMs, ""}) {
		return
	}
	at := where{addr, t.Labels["where"]}
	last := ""
	for start := time.Now(); time.Since(start) < patience; time.Sleep(poll) {
		if !d.still(addr, t.StatusMs) {
			return
		}
		screen, err := d.hcText("read", addr)
		if err != nil {
			continue
		}
		dlg, whole := dialog(rule, screen)
		if dlg == "" && d.unstray(at, screen) {
			continue // the dialog gets its cursor back
		}
		if dlg != "" && dlg == last {
			if d.judged(addr, judged{t.StatusMs, dlg}) {
				return // ours, still on screen
			}
			d.answer(at, cfg, rule.key, t.Status.Msg, dlg, whole, t.StatusMs)
			return
		}
		last = dlg
	}
	d.judge(addr, judged{t.StatusMs, ""})
	d.log("skipped", at, t.Status.Msg, "no approve-once dialog")
}

// answer holds a dialog the deny rules match, and presses key on any other.
// The key is pressed once and never again: hc queues a key while the person is
// typing in that terminal and delivers it later even if `hc keys` is killed,
// so a retry would press a second key on whatever comes next.
func (d *daemon) answer(at where, cfg config, key, msg, dlg string, whole bool, ms int64) {
	d.judge(at.addr, judged{ms, dlg})
	what := summary(msg, dlg)
	if r := deniedBy(cfg, dlg, msg); r != "" {
		d.log("held", at, what, r)
		return
	}
	if !whole && len(cfg.deny) > 0 {
		d.log("held", at, what, "dialog taller than the screen: the deny rules can't see all of it")
		return
	}
	start := time.Now()
	stop := make(chan struct{})
	seen := make(chan string, 1)
	go d.watchHold(at.addr, ms, stop, seen)
	if key == "1" {
		d.mu.Lock()
		d.sent[at.addr] = time.Now()
		d.mu.Unlock()
	}
	_, err := d.hcRun(keyLimit, "keys", at.addr, key)
	close(stop)
	held := <-seen
	if err != nil {
		d.log("error", at, what, "hc keys: "+err.Error()+"; the key may still arrive"+held)
		return
	}
	why := ""
	if waited := time.Since(start); waited > 2*time.Second {
		why = fmt.Sprintf("hc held the key %.0fs%s", waited.Seconds(), held)
	}
	d.log("approved", at, what, why)
	if key == "1" {
		time.Sleep(time.Second)
		if screen, err := d.hcText("read", at.addr); err == nil {
			d.unstray(at, screen)
		}
	}
}

// watchHold explains a long wait for the log. It checks every poll whether
// the prompt is still up, which tells a key that hc held back (the prompt
// stays up until hc keys returns) from hc keys returning late (the prompt was
// answered long before).
func (d *daemon) watchHold(addr string, ms int64, stop <-chan struct{}, seen chan<- string) {
	start := time.Now()
	for {
		select {
		case <-stop:
			seen <- "; prompt still up when hc keys returned"
			return
		case <-time.After(poll):
		}
		var t terminal
		if err := d.hcJSON(&t, "get", addr); err != nil {
			continue // unknown, not gone
		}
		if t.Status == nil || t.StatusMs != ms || t.Status.State != "blocked" {
			gone := time.Since(start)
			<-stop
			seen <- fmt.Sprintf("; prompt answered after %.1fs", gone.Seconds())
			return
		}
	}
}

// still is whether the terminal shows the same permission prompt.
func (d *daemon) still(addr string, ms int64) bool {
	t, _, ok := d.prompt(addr)
	return ok && t.StatusMs == ms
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

// unstray deletes "1"s from Claude Code's input box when we pressed "1" in
// that terminal lately: they are a key hc delivered twice (see stray).
func (d *daemon) unstray(at where, screen string) bool {
	d.mu.Lock()
	recent := time.Since(d.sent[at.addr]) < strayAge
	d.mu.Unlock()
	n := stray(screen)
	if !recent || n == 0 {
		return false
	}
	keys := []string{"keys", at.addr}
	for i := 0; i < n; i++ {
		keys = append(keys, "backspace")
	}
	_, err := d.hcRun(keyLimit, keys...)
	why := "hc delivered our key twice; deleted the extra"
	if err != nil {
		why += ": " + err.Error()
	}
	d.log("cleared", at, strings.Repeat("1", n), why)
	return err == nil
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

// judged names one prompt. status_ms alone is not enough: when Claude Code
// asks for several tools at once ("Read file 1 of 2"), hc may keep the same
// status_ms for the next dialog, which must not count as already answered.
type judged struct {
	ms  int64
	dlg string // "" for a prompt skipped as not approvable
}

func (d *daemon) judged(addr string, j judged) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.done[addr] == j
}

func (d *daemon) judge(addr string, j judged) {
	d.mu.Lock()
	d.done[addr] = j
	d.mu.Unlock()
}

// --- hc --------------------------------------------------------------------

func (d *daemon) hcText(args ...string) (string, error) {
	return d.hcRun(hcLimit, args...)
}

func (d *daemon) hcRun(limit time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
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
