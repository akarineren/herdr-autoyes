# herdr-autoyes

English | [简体中文](README.zh-CN.md) | [日本語](README.ja.md)

Approve Claude Code and Codex permission prompts automatically in
[Herdr](https://herdr.dev), on your Mac and on every machine Herdr reaches
over SSH, with nothing installed on those machines.

You switch it on per agent (or for all of them). It picks only the plain
"approve once" option, and it leaves anything that matches your blocklist
(`rm -rf`, `git push --force`, `sudo`, …) for you to answer yourself.

<img src="preview.png" alt="The Auto Yes panel in Herdr" width="260">

> [!CAUTION]
> This tool answers permission prompts for you. Use it only where you are
> allowed to: if your organization requires a person to review each action,
> it is not for you. The blocklist is best effort, not a sandbox.

## Why

Claude Code and Codex can skip prompts on their own (allow rules, auto mode),
but that is configured per agent, per machine. herdr-autoyes is for when that
doesn't fit:

- **Long runs.** A multi-hour task can stop hundreds of times on routine
  prompts (`mkdir`, `npm test`, edits). You want those answered and the risky
  ones left for you.
- **Remote machines you don't configure.** The agent runs on a box you only
  reach over SSH: shared, borrowed or short-lived. Nothing is installed or
  changed there.
- **One switch for many agents.** Turn approval on or off per agent, across
  all your machines, from one panel, with one blocklist.

## Features

- **Remote machines, zero install.** Herdr's core (`hc`) already reaches your
  SSH machines. The daemon runs on your Mac and drives terminals there through
  it. Tested on macOS, Windows and Debian.
- **Claude Code and Codex.** Each agent has a small rule for its dialog. Agents
  without a rule are never touched.
- **Per-agent switch.** One switch for all agents, one per agent to differ from
  it. Each choice is stored as a label on the terminal, on its own machine.
- **Blocklist.** Case-insensitive regular expressions. A match is held for you.
- **Screen-checked.** It answers only when the bottom of the screen is a
  dialog whose option 1 is approve-once, and two reads 250 ms apart show the
  same dialog: about half a second after the prompt appears. In Claude Code it
  presses `1`, which picks option 1 wherever the cursor is; in Codex it
  presses Enter, so option 1 must be selected. A dialog with no cursor on any
  option is left alone: Claude Code shows it that way while its input box holds
  a draft, and a `1` would be typed into the draft. The one exception: hc
  sometimes delivers a key twice, so a lone `1` (or `11`) in the input box
  within two minutes of the daemon's own press is its key, and it deletes it,
  which gives the dialog its cursor back. Folder-trust
  prompts, "Yes, and don't ask again" and anything it does not recognize are
  left alone.
- **Panel and log.** A Herdr panel shows every agent with its switch and a log
  of what was approved, held or skipped, and for which session. The panel is
  in English, Simplified Chinese and Japanese.

## Requirements

- macOS with the [Herdr](https://herdr.dev) desktop app (`herdr-app`) and
  herdr-core (`hc`) 0.1.21 or newer
- [Go](https://go.dev/dl/) 1.22 or newer, to build the daemon
- Remote machines: added to Herdr (`hc machine add …`). Nothing else.

## Install

```sh
git clone https://github.com/akarineren/herdr-autoyes.git
cd herdr-autoyes
./install.sh
```

The installer does three things:

1. builds the daemon to `~/.local/bin/herdr-autoyes`
2. installs the panel to `~/.config/herdr-app/mods/autoyes`
3. starts the daemon under launchd as `io.github.akarineren.herdr-autoyes`

The panel shows up on the right of the Herdr window. Close it with the × in
its header; **Auto Yes: show or hide panel** in the command palette brings it
back. Closing it only hides it: the daemon keeps approving. Everything starts
**off**.

For a show/hide button at the right end of the tab bar, replace the `tabs`
block in your own layout (`~/.config/herdr-app/layouts/<name>.json`, not a
shipped one; clone it first with `layout.clone`) with:

```json
{ "id": "top-bar", "type": "row", "size": { "px": 42 }, "resizable": false, "children": [
  { "id": "tabs", "type": "block", "content": { "mod": "tabs" }, "size": { "weight": 1 }, "window_drag": true },
  { "id": "autoyes-button", "type": "block", "content": { "mod": "autoyes", "props": { "button": true } },
    "size": { "px": 36 }, "window_drag": true } ] }
```

Auto Yes is also listed at [herdr.dev/mods](https://herdr.dev/mods). Adding it
from there copies only the panel; the daemon still comes from `install.sh`.
Until it runs, the panel says so in red under the title.

Update with `git pull && ./install.sh`. Remove with `./install.sh uninstall`.
Uninstalling keeps your settings and log in `~/.config/autoyes`.

## Usage

### Panel

- **All** is the global switch. When it is on, every agent is approved unless
  its own switch says otherwise.
- Each agent's switch shows whether it is approved right now. Flip it to
  differ from **All**. Flip it back and it follows **All** again.
- **Blocklist** opens `~/.config/autoyes/config.json`.
- Click an agent, or the session in a log entry, to jump to its terminal.
- A red line under the title means the daemon is not running.

### From a shell

```sh
hc label build-box/t7 autoyes=on    # approve this agent
hc label build-box/t7 autoyes=off   # never approve this agent
hc label build-box/t7 autoyes=      # follow the global switch
```

### Configuration

`~/.config/autoyes/config.json` is created on first run:

```json
{
  "default_on": false,
  "deny": ["\\b(rm|Remove-Item|ri|del|erase|rd|rmdir)\\b[^|;&]*\\s--?\\w*[rf]", "…"],
  "lang": "en"
}
```

| Key | Meaning |
|---|---|
| `default_on` | The global switch. |
| `deny` | Regular expressions ([Go syntax](https://pkg.go.dev/regexp/syntax)), matched case-insensitively against the request with whitespace folded. A match holds the prompt for you. |
| `lang` | Optional panel language: `en`, `zh` or `ja`. Without it the panel follows the system language. |

If the file is not valid JSON, or one rule is not a valid regular expression,
**nothing is approved** until it is fixed. The log says why.

The default blocklist holds:

- recursive or forced deletes (`rm`, `Remove-Item`, `rmdir /s`, `find -delete`)
- force pushes, delete pushes and history-rewriting git commands
- SQL drops, deploys and publishes, and `terraform`, `kubectl` or `helm` changes
- `sudo` and friends, and recursive `chmod` or `chown`
- anything mentioning `.env`, SSH keys, secrets, tokens or passwords
- `curl … | sh`-style execution

The full list is `defaultDeny` in [`daemon/rules.go`](daemon/rules.go).

## How it works

```
your Mac                                          any machine (local or SSH)
┌───────────────────────────────┐               ┌──────────────────────────┐
│ herdr-autoyes daemon          │  hc events    │ claude / codex           │
│ 1. agent blocked/permission?  │ ◀──────────── │   reports its status     │
│ 2. enabled for this terminal? │  hc get/read  │   draws the dialog       │
│ 3. dialog at the bottom, with │ ◀──────────── │                          │
│    option 1 = approve once?   │               │                          │
│ 4. blocklist                  │               │                          │
│ 5. same again 250 ms later?   │  hc keys      │                          │
│ 6. "1" (Codex: Enter)         │ ────────────▶ │                          │
└───────────────────────────────┘               └──────────────────────────┘
          ▲ reads config, writes log
┌───────────────────────────────┐
│ Herdr panel (mod)             │  edits config.json and terminal labels
└───────────────────────────────┘
```

- `hc events` only wakes the daemon. Every decision is taken from a fresh
  `hc get` and `hc read`, with a 5-second scan as a fallback.
- The screen is the source of truth. The status message can describe another
  request, for example a subagent's, so the daemon only checks it against the
  blocklist and uses it for the log.
- Each prompt is handled once, keyed by its status timestamp. If no approvable
  dialog shows up within 15 seconds, the prompt is logged as skipped and left
  to you.
- Files: `~/.config/autoyes/config.json`, `log.jsonl` (rotated at 256 KB),
  `state.json` (heartbeat), `daemon.err`.

## Supported agents

| Agent | Approve-once option | Key | Request taken from | Tested with |
|---|---|---|---|---|
| Claude Code | `1. Yes`, selected or not | `1` | status message and dialog | 2.1.340 |
| Codex | `› 1. Yes, proceed (y)`, selected | Enter | dialog (`$ command`) | 0.172.0 |

Agents draw their own dialogs and can change them in any release. When a
dialog no longer matches, prompts are skipped, not approved. To add an agent,
add one entry to `agents` in [`daemon/dialog.go`](daemon/dialog.go) and a test
built from a real screen in `daemon/dialog_test.go`.

## Limitations

- The daemon runs only on macOS, because it runs under launchd. Remote machines
  can run any OS that herdr-core supports.
- The blocklist sees only the text the dialog shows. It does not inspect a
  command hidden inside a script that the agent runs.
- A dialog taller than the screen (a long command) has scrolled its top off.
  The blocklist can't see all of it, so such a dialog is held when the
  blocklist has any rules, and approved when it is empty.
- If you answer a prompt yourself at the moment the daemon acts, its key can
  reach the next prompt. The daemon checks the prompt again right before
  the key, which makes this unlikely, not impossible.
- While you type in an agent's terminal, or move or scroll the mouse over it,
  herdr-core holds the daemon's key press until it has been quiet, up to 60 seconds (`draft_wait` in herdr-core's
  `config.toml` on that machine). The daemon presses the key once and never
  retries, because a held key is delivered even if `hc keys` is stopped.

## Development

```sh
cd daemon && go vet ./... && go test ./...
herdr-app check mods/autoyes
```

## License

[MIT](LICENSE). The shield icon is `shield-x` from [Lucide](https://lucide.dev)
(ISC License).
