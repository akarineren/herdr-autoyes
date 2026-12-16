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
		"Yes-and variant selected": {claude, `────────────
 Edit file
 ❯ 1. Yes, and auto-accept edits
   2. No
`},
		"yes line in transcript, dialog not drawn": {claude, " ❯ 1. Yes\n" + "line\nline\nline\nline\nline\nline\nline\nline\n❯ \n"},
		"no cursor: input box holds a draft":       {claude, "────────────\n Bash command\n echo $(date)\n Command contains subexpressions $()\n Do you want to proceed?\n   1. Yes\n   2. No\n Send or clear your message to answer · ctrl+s to stash\n────────────\n❯ 11\n────────────\n  ⏵⏵ accept edits on (shift+tab to cycle)\n"},
		"nothing between top and options":          {claude, "────────────\n ❯ 1. Yes\n   2. No\n"},
		"empty screen":                             {claude, ""},
	}
	// Claude Code: "1" picks option 1 wherever the cursor is.
	moved := "────────────\n Bash command\n mkdir x\n Do you want to proceed?\n   1. Yes\n ❯ 2. Yes, and don't ask again\n   3. No\n"
	if dlg, _ := dialog(claude, moved); dlg == "" {
		t.Error("claude: cursor on option 2 should still be answered with 1")
	}
	// Codex gets Enter, so its option 1 must be selected.
	codexMoved := strings.Replace(strings.Replace(codexScreen, "› 1.", "  1.", 1), "  2.", "› 2.", 1)
	if dlg, _ := dialog(codex, codexMoved); dlg != "" {
		t.Errorf("codex: cursor off option 1 answered: %q", dlg)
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

func TestStray(t *testing.T) {
	box := func(in string) string {
		return ` PowerShell command
 Check ATOS IDs

 Do you want to proceed?
   1. Yes
   2. No

  Send or clear your message to answer · ctrl+s to stash

──────────────────────────────────────── 回答要約 ─
❯` + "\u00a0" + in + `
────────────────────────────────────────
  ⏵⏵ accept edits on (shift+tab to cycle)
`
	}
	for in, want := range map[string]int{"1": 1, "11": 2, "": 0, "12": 0, "1 more": 0, "hello": 0} {
		if got := stray(box(in)); got != want {
			t.Errorf("input %q: stray = %d, want %d", in, got, want)
		}
	}
	// a past message "1" in the transcript is not the input box
	old := "❯ 1\n\n● ok\n\n────────────\n❯ \n────────────\n  ? for shortcuts\n"
	if got := stray(old); got != 0 {
		t.Errorf("transcript line: stray = %d, want 0", got)
	}
	// a focused dialog has no input box
	if got := stray("────────────\n Do you want to proceed?\n ❯ 1. Yes\n   2. No\n esc to cancel\n"); got != 0 {
		t.Errorf("focused dialog: stray = %d, want 0", got)
	}
}
