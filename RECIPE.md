# Auto Yes

Auto Yes (autoyes) auto-approves Claude Code and Codex permission prompts, so
a long agent run doesn't wait for you to press Enter hundreds of times. A panel
lists your agents, local or on remote SSH machines, each with an auto approve
switch, and a log of every prompt that was approved, held or skipped, and in
which session. A small daemon from the same repository does the confirming: it
presses Enter only on an approve-once dialog and leaves anything on its
blocklist (rm -rf, force push, sudo) for you to answer.

![Auto Yes](preview.png)

**What you see:** a 260px column docked on the right (`place: right`),
`theme().surface` background, padding 12px top and bottom, 14px left and right,
12.5px text.

- **Header row:** a 6px round dot (`theme().done`, or `theme().blocked` when
  the daemon is down), then "Auto Yes" in 14px semibold `foreground`. Right
  aligned: a **Blocklist** button (13px shield icon `mods/autoyes/shield.svg`
  plus 11px `muted` text, 22px tall, 6px radius, `raised` background on hover),
  the 11px `dim` word **All**, a switch, and a close button (13px
  `mods/autoyes/x.svg` in a 22px square, `dim`, `raised` on hover).
- **Switch:** a track 30×18px with radius 9, `done` when on and `raised` when
  off, and a 14px `foreground` knob at left 2px (off) or 14px (on). The knob
  slides in 140ms ease-out. The header and every agent row use this switch.
- **Daemon hint:** a line of 11px `blocked` text under the header, shown only
  when the daemon's heartbeat is missing.
- **Agents · N:** an 11px `dim` section title, then one row per live terminal
  whose agent reports `claude-code` or `codex`. Each row has a 6px dot in the
  theme color of its status, the session name (`labels.where`, e.g.
  "web / 2") in `foreground`, and the address in 10px `dim`. Codex rows read
  "codex · build-box/t9". The row's switch sits on the right. A blocked agent
  gets a second line with its request in 11px `blocked`.
- **Log:** an 11px `dim` section title, then the newest 40 entries, newest
  first. Each entry has two columns. The left column is the action word in a
  fixed width per language (en 54px, zh 24px, ja 50px), colored `done`
  (approved), `blocked` (held, error) or `working` (skipped). The right column
  has the session in `foreground` with the time (HH:MM:SS, `dim`) at the right
  edge, and the request below it in `muted`, with the leading "approve "
  removed.
- Agents and log share one scroll area under the fixed header.
- The panel is in English, Simplified Chinese or Japanese: `lang` in the config
  file, else macOS `AppleLanguages`, else `$LANG`.

**How it behaves:**

- **Status dots:** working, blocked, done and idle use the theme colors of the
  same names. Blocked also shows the request line.
- **Header switch (All):** writes `default_on` to
  `~/.config/autoyes/config.json`. On means every agent is approved unless its
  own switch says otherwise.
- **Row switch:** shows whether that agent is approved now. Flipping it to the
  same value as **All** removes the terminal label `autoyes` (`hc label <t>
  autoyes=`). Any other value sets `autoyes=on` or `autoyes=off`. The label
  lives on the terminal's own machine.
- **Clicks:** clicking a session name, in a row or in the log, runs
  `terminal.show`. **Blocklist** opens the config file in the default text
  editor (`open -t`).
- **Close and reopen:** the close button finds the panel's own block in
  `layout()` (the block whose `content.mod` is `autoyes`) and runs
  `layout.hide` on its id. A hidden block is unloaded, so it can't hear a
  `<mod>.<command>`; the palette entry **Auto Yes: show or hide panel** runs
  `mod.open` instead. That overlay copy runs `layout.toggle` on the block and
  closes itself (`closeOverlay(props().overlay)`) before drawing anything.
  With no docked block it stays open as an overlay, and its close button
  closes it.
- **Bar button:** with props `{ "button": true }` the mod draws only a 26px
  button (the shield, 15px, tooltip "Auto Yes"; `selected` background and
  `foreground` while the panel shows, else `chrome` and `dim` like "+", like the tab
  bar's Files and Changes buttons; it reads the block's `hidden` from
  `layout()`) centered in a `chrome` block with a bottom `border`, matching the
  tab bar. It sits right-aligned with 10px right padding, the tab bar's own. Put it in a 36px block beside `tabs` (both in a 42px row). It is
  always shown, so a click runs `layout.toggle` on the panel's block even
  while that is hidden. It doesn't poll or read files. `blockOf` skips
  blocks with `props.button`.
- **Refresh:** every 2s the panel rereads the config, the daemon heartbeat
  (`state.json`) and `log.jsonl`. The agent list is live through
  `terminals()`.
- **Daemon down:** when the heartbeat is older than 15s, the dot turns red and
  the hint line appears. Nothing is approved without the daemon.

**Built from:** `mods/autoyes/main.js` (one `View`), `mod.json` (`place:
right`, `size: 260`, a palette entry **Auto Yes: show or hide panel** that runs `mod.open`),
`shield.svg` and `x.svg`.

- From `herdr`: `layout()`, `run("layout.hide" | "layout.toggle")`,
  `closeOverlay`, `terminals()` (with `labels`, `status`, `report.app`,
  `report.msg`), `theme()`, `props()`, `run("terminal.show")`, `exec`, `hc`,
  `readTextFile`, `writeTextFile` (with the expected text, so a hand edit is
  never overwritten), `home()`, `checking()`.
- From `gpui-base`: `Switch` (for its role and `on_change`; the track and knob
  are plain `div`s), `h_flex`, `v_flex`. From `gpui-kit`: `div`, `svg`.
- Programs it runs: `hc label`, `open -t`, `defaults read -g AppleLanguages`,
  and `sh -c 'echo $LANG'`.
- Files outside its folder: it reads `~/.config/autoyes/config.json`,
  `state.json` and `log.jsonl`, and writes `config.json`.
- The daemon (`daemon/`, Go) and `install.sh` (launchd job
  `io.github.akarineren.herdr-autoyes`) come from the same repository and do
  all the approving.
- Props `{ "demo": true, "lang": "en" | "zh" | "ja" }` render built-in sample
  data, which is how `preview.png` was made. With `demo` set, the switches do
  nothing.

**Watch out:**

- The panel alone approves nothing. Run `install.sh` from
  https://github.com/akarineren/herdr-autoyes for the daemon. Without it, the
  panel shows the red dot and the hint.
- Tell the person before adding it: the panel runs programs (`hc`, `open`,
  `defaults`, `sh`) and reads and writes `~/.config/autoyes`. The daemon
  presses Enter in their agents' terminals.
- `Switch` ignores state styles such as `hover`, and `herdr-app check` warns
  about them. Style the element around the switch instead.
- Put the agents and the log in one scroll container. With two, the first
  takes all the height and the log collapses to nothing.
- `flex_shrink` takes a number.
- Session names come from the `where` label. Terminals started outside a Herdr
  space have none, so they show their address.

**Done when:**

- `herdr-app check ~/.config/herdr-app/mods/autoyes` passes.
- With the daemon running, the dot is blue and there is no hint. After
  `launchctl bootout gui/$(id -u)/io.github.akarineren.herdr-autoyes`, the dot
  turns red and the hint appears within about 15s.
- Flipping a row switch away from **All** shows `autoyes` in
  `hc get <t> --json` labels. Flipping it back removes the label.
- The close button hides the panel (`"hidden": true` for its block in
  `layouts/.state/<layout>.json`). The palette entry shows it again and
  leaves no overlay in `herdr-app status`. Running it again hides it.
- With the bar button in the layout, clicking it hides and shows the panel.
- Flipping **All** changes `default_on` in `~/.config/autoyes/config.json`.
- Opened with props `{ "demo": true, "lang": "ja" }`, the panel matches
  `docs/preview.ja.png`.
