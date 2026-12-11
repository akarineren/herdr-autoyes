package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func mustJSON(t *testing.T, v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Screens as drawn by the real CLIs (Claude Code 2.1.333, Codex 0.172.0).
const claudeScreen = `● Creating the probe-dir directory
  ⎿  $ mkdir probe-dir
────────────────────────────────────────────────────────────
 Bash command
 Tip: auto mode handles these prompts for you — choose "switch to auto mode" below
 Create the probe-dir directory
╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌
 mkdir probe-dir
╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌
 Do you want to proceed?
 ❯ 1. Yes
   2. Yes, and always allow access to C:\work\demo from this project
   3. Yes, and switch to auto mode · auto mode handles these prompts for you
   4. No

 Esc to cancel · Tab to amend
`

const codexScreen = `› Run the shell command: mkdir from-codex
• Running mkdir from-codex

  Would you like to run the following command?

  Environment: local

  Reason: May I run ` + "`mkdir from-codex`" + ` in the read-only workspace?

  $ mkdir from-codex

› 1. Yes, proceed (y)
  2. Yes, and don't ask again for commands that start with ` + "`mkdir from-codex`" + ` (p)
  3. No, and tell Codex what to do differently (esc)

  Press enter to confirm or esc to cancel
`

const trustScreen = `  ❯ 1. Yes
  (an old line in the transcript)
 Accessing workspace:
 /home/me/demo
 Quick safety check: Is this a project you created or one you trust?
 Claude Code'll be able to read, edit, and execute files here.
 Security guide
 ❯ No, exit
   Yes, I trust this folder
 Enter to confirm · Esc to cancel
`

func TestDialog(t *testing.T) {
	claude, codex := agents["claude-code"], agents["codex"]

	dlg, whole := dialog(claude, claudeScreen)
	if dlg == "" || !whole || summary("approve Bash: mkdir probe-dir", dlg) != "approve Bash: mkdir probe-dir" {
		t.Errorf("claude dialog %q", dlg)
	}
	hooked := "PermissionRequest hook failed: exit 127 · approve Bash: mkdir probe-dir"
	if got := summary(hooked, dlg); got != hooked {
		t.Errorf("message with a prefix: %q", got)
	}
	dlg, _ = dialog(codex, codexScreen)
	if got := summary("", dlg); got != "mkdir from-codex" {
		t.Errorf("codex summary %q from %q", got, dlg)
	}

	// A message about another record must not stand in for the dialog shown.
	if got := summary("approve Bash: rm -rf x", dlg); got == "approve Bash: rm -rf x" {
		t.Error("summary trusted a message that is not on screen")
	}

	none := map[string]struct {
		rule   agentRule
		screen string
	}{
		"claude rule on codex screen": {claude, codexScreen},
		"codex rule on claude screen": {codex, claudeScreen},
		"folder trust":                {claude, trustScreen},
		"cursor on option 2": {claude, `────────────
 Bash command
 rm -rf x
 Do you want to proceed?
   1. Yes
 ❯ 2. Yes, and don't ask again
   3. No
`},
		"Yes-and variant selected": {claude, `────────────
 Edit file
 ❯ 1. Yes, and auto-accept edits
   2. No
`},
		"yes line in a diff above another dialog": {claude, `────────────
 Edit file deny_test.go
 + ❯ 1. Yes
 Do you want to make this edit?
   1. Yes
 ❯ 2. No
`},
		"yes line in transcript, dialog not drawn": {claude, " ❯ 1. Yes\n" + "line\nline\nline\nline\nline\nline\nline\nline\n❯ \n"},
		"nothing between top and options":          {claude, "────────────\n ❯ 1. Yes\n   2. No\n"},
		"empty screen":                             {claude, ""},
	}
	// Taller than the screen: the top line scrolled off.
	tall := " │ python3 - <<'EOF'\n │ EOF\n Contains brace with quote character\n Do you want to proceed?\n ❯ 1. Yes\n   2. No\n ↑ 13 more lines\n tab to amend · esc to cancel\n"
	if dlg, whole := dialog(claude, tall); whole || !strings.HasPrefix(dlg, "│ python3") {
		t.Errorf("tall dialog: %q whole=%v", dlg, whole)
	}

	for name, c := range none {
		if dlg, _ := dialog(c.rule, c.screen); dlg != "" {
			t.Errorf("%s: got dialog %q", name, dlg)
		}
	}
}
