package main

import (
	"regexp"
	"strings"
)

// One entry per supported agent (hc's `app`). Anything else is never touched.
//
// The screen is the only truth: the dialog we approve is the one drawn at the
// bottom, never what a status message says (that can describe another record,
// e.g. a subagent, or be a moment old).
//
//	yes: option 1 of the bottom options block, meaning "approve once".
//	     The "Yes, and ..." variants change modes or save rules; they stay with you.
//	top: the dialog's first line, searched upward from the options block.
//	key: what picks option 1. Claude Code takes its number wherever the cursor
//	     is, so option 1 need not be selected; Codex gets Enter, so it must be.
//
// A dialog with no cursor (❯/›) on any option does not have the keyboard:
// Claude Code does that while its input box holds a draft ("Send or clear
// your message to answer"), and a "1" pressed then is typed into the draft.
type agentRule struct {
	yes *regexp.Regexp
	top *regexp.Regexp
	key string
}

// An option line with the cursor on it.
var cursorOn = regexp.MustCompile(`^\s*[❯›]\s*\d+\.\s`)

var agents = map[string]agentRule{
	"claude-code": {
		yes: regexp.MustCompile(`^\s*(?:❯\s*)?1\.\s*Yes\s*$`),
		top: regexp.MustCompile(`^\s*─{8,}\s*$`),
		key: "1",
	},
	"codex": {
		yes: regexp.MustCompile(`^\s*›\s*1\.\s*Yes, proceed \(y\)\s*$`),
		top: regexp.MustCompile(`^\s*Would you like to\b`),
		key: "enter",
	},
}

// Option 1 of a numbered list, selected or not.
var optionOne = regexp.MustCompile(`^\s*(?:[❯›>]\s*)?1\.\s`)

// The options block of a live dialog sits in the last lines of the screen;
// a "1." further up is transcript (a diff, a log), not something to answer.
const optionsTail = 8

// dialog returns the text of the approval dialog at the bottom of the screen
// (whitespace folded), or "" unless option 1 there means "approve once" (and
// is selected, where the rule asks for that). A dialog taller than the screen has lost its top line: its
// text then starts at the top of the screen, and whole is false.
func dialog(rule agentRule, screen string) (text string, whole bool) {
	lines := nonEmpty(screen)
	i := lastMatch(lines, optionOne)
	if i < 0 || len(lines)-i > optionsTail || !rule.yes.MatchString(lines[i]) || lastMatch(lines[i:], cursorOn) < 0 {
		return "", false
	}
	j := lastMatch(lines[:i], rule.top) // -1: scrolled off
	return fold(strings.Join(lines[j+1:i], " ")), j >= 0
}

// summary is what the log shows: the status message when it is about this
// dialog, else the command line of the dialog, else the dialog.
func summary(msg, dlg string) string {
	if i := strings.LastIndex(msg, ": "); i >= 0 && strings.Contains(dlg, fold(msg[i+2:])) {
		return msg
	}
	if k := strings.LastIndex(dlg, "$ "); k >= 0 {
		return dlg[k+2:]
	}
	return dlg
}

func nonEmpty(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

func lastMatch(lines []string, re *regexp.Regexp) int {
	for i := len(lines) - 1; i >= 0; i-- {
		if re.MatchString(lines[i]) {
			return i
		}
	}
	return -1
}

var spaces = regexp.MustCompile(`\s+`)

func fold(s string) string { return strings.TrimSpace(spaces.ReplaceAllString(s, " ")) }

var (
	rule  = regexp.MustCompile(`^\s*─{8,}`)
	input = regexp.MustCompile(`^[\s\x{a0}]*❯[\s\x{a0}]*(.*?)[\s\x{a0}]*$`) // Claude Code puts a no-break space after ❯
	ones  = regexp.MustCompile(`^1+$`)
)

// stray counts the "1"s in Claude Code's input box when that is all it holds.
// hc sometimes delivers a key twice: the first "1" answers the dialog, the
// late one lands in the empty input box, and the next dialog then waits for
// that "draft" to be sent or cleared. The input box is the last ❯ line framed
// by two rules at the bottom of the screen.
func stray(screen string) int {
	lines := nonEmpty(screen)
	for k := len(lines) - 2; k >= 1 && len(lines)-k <= 5; k-- {
		m := input.FindStringSubmatch(lines[k])
		if m != nil && rule.MatchString(lines[k-1]) && rule.MatchString(lines[k+1]) {
			if ones.MatchString(m[1]) {
				return len(m[1])
			}
			return 0
		}
	}
	return 0
}
