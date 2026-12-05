// herdr-autoyes panel. The daemon does the work (approves Claude Code and
// Codex permission prompts through hc, also on other machines); this panel
// only edits what the daemon reads:
//   ~/.config/autoyes/config.json  default_on (the global switch), deny, lang
//   label autoyes=on|off           per terminal, kept only where it differs
//                                  from the global switch
// and shows the daemon's heartbeat and log.

import { View, div, svg } from "gpui-kit";
import { v_flex, h_flex, Switch } from "gpui-base";
import { exec, hc, home, readTextFile, writeTextFile, terminals, theme, run, checking, props, layout, closeOverlay } from "herdr";

const DIR = `${home()}/.config/autoyes`;
const CONFIG = `${DIR}/config.json`;
const APPS = ["claude-code", "codex"]; // what the daemon knows how to approve

const STRINGS = {
  // col: width of the log's action column, so every entry lines up.
  en: { col: 54, rules: "Blocklist", global: "All", agents: "Agents", log: "Log", none: "No Claude Code or Codex running", empty: "Nothing yet",
        approved: "Approved", held: "Held", skipped: "Skipped", error: "Error",
        down: "Daemon not running. Run install.sh from the herdr-autoyes repository." },
  zh: { col: 24, rules: "黑名单", global: "全局", agents: "Agent 终端", log: "记录", none: "没有运行中的 Claude Code / Codex", empty: "暂无",
        approved: "批准", held: "拦下", skipped: "跳过", error: "错误",
        down: "守护进程未运行。请在 herdr-autoyes 仓库里运行 install.sh。" },
  ja: { col: 50, rules: "ブロック", global: "すべて", agents: "エージェント", log: "履歴", none: "Claude Code / Codex は実行されていません", empty: "まだありません",
        approved: "承認", held: "保留", skipped: "スキップ", error: "エラー",
        down: "デーモンが動いていません。herdr-autoyes リポジトリの install.sh を実行してください。" },
};

// "zh-Hans-JP" -> "zh", "ja_JP.UTF-8" -> "ja", anything unknown -> "en".
function pick(tag) {
  const base = String(tag ?? "").toLowerCase().split(/[-_.]/)[0];
  return STRINGS[base] ? base : "en";
}

// The first language the person set: macOS's list, else the POSIX locale.
async function systemLanguage() {
  const mac = await exec("defaults", ["read", "-g", "AppleLanguages"]).catch(() => null);
  const first = mac?.code === 0 ? /"?([A-Za-z]{2,3}[-_A-Za-z]*)"?/.exec(mac.stdout.replace(/[()\s,]/g, " ").trim())?.[1] : null;
  if (first) return first;
  const env = await exec("sh", ["-c", 'echo "${LC_ALL:-${LC_MESSAGES:-$LANG}}"']).catch(() => null);
  return env?.stdout.trim() ?? "";
}

export default class AutoYes extends View {
  init(_props, cx) {
    this.cfg = null;
    this.cfgText = null;
    this.alive = null; // unknown until the first read
    this.log = [];
    this.system = "en";
    if (checking() || props()?.button) return;
    // Palette "Auto Yes" runs mod.open, which opens a fresh copy as an
    // overlay. A hidden block is unloaded and can't hear commands, so that
    // copy shows or hides the docked block and closes itself at once.
    if (props()?.overlay && blockOf(layout())) return this.toggle("layout.toggle");
    cx.spawn(async (cx) => { this.system = await systemLanguage(); cx.notify(); });
    cx.timer.every(2000, (cx) => this.refresh(cx));
    this.refresh(cx);
  }

  // Hide or toggle the docked block; an overlay copy also closes itself.
  toggle(cmd) {
    const id = blockOf(layout());
    if (id) run(cmd, { id });
    if (props()?.overlay) closeOverlay(props().overlay);
  }

  refresh(cx) {
    cx.spawn(async (cx) => {
      const [cfgText, state, log] = await Promise.all([
        readTextFile(CONFIG),
        readTextFile(`${DIR}/state.json`),
        readTextFile(`${DIR}/log.jsonl`),
      ]);
      this.cfgText = cfgText;
      this.cfg = parse(cfgText);
      this.alive = Date.now() - (parse(state)?.ts ?? 0) < 15000;
      this.log = (log ?? "").trim().split("\n").slice(-40).map(parse).filter(Boolean).reverse()
        .filter((e) => e.action !== "start" && e.action !== "events");
      cx.notify();
    });
  }

  // Writes against the text we last read, so a concurrent hand edit wins
  // and we simply pick it up on the next refresh.
  setConfig(cx, patch) {
    if (!this.cfg || props()?.demo) return;
    const text = JSON.stringify({ ...this.cfg, ...patch }, null, 2) + "\n";
    cx.spawn(async (cx) => {
      try { await writeTextFile(CONFIG, text, this.cfgText); } catch (_) { /* stale: refresh shows truth */ }
      this.refresh(cx);
    });
  }

  // A label only records where a terminal differs from the global switch;
  // switching it back to the global value removes the label.
  setTerminal(cx, address, on) {
    if (props()?.demo) return;
    const value = on === Boolean(this.cfg?.default_on) ? "" : on ? "on" : "off";
    cx.spawn(async (cx) => {
      await hc(["label", address, `autoyes=${value}`]);
      cx.notify();
    });
  }

  render(cx) {
    const t = theme();
    const p = props() ?? {};
    if (p.button) return button(t);
    const { cfg, alive, log, all } = p.demo ? demo() : { cfg: this.cfg ?? {}, alive: this.alive, log: this.log, all: terminals() };
    const L = STRINGS[pick(p.lang || cfg.lang || this.system)];
    const claude = all.filter((x) => x.state === "live" && APPS.includes(x.report?.app));
    const sessionOf = (e) => e.session || all.find((x) => x.address === e.terminal)?.labels?.where || e.terminal || "";
    // The one switch: Switch gives role, focus and on_change; the track and
    // the sliding knob are drawn here.
    const toggle = (id, on, onChange) =>
      Switch.new(id).checked(on).on_change(onChange).cursor_pointer()
        .w(30).h(18).flex_none().rounded(9).relative().bg(on ? t.done : t.raised)
        .child(div().absolute().top(2).left(on ? 14 : 2).size(14).rounded(7).bg(t.foreground)
          .transition("left", { duration: 140, easing: "ease-out" }));

    const rules = h_flex().id("rules").flex_none().gap(4).items_center().px(6).h(22).rounded(6).cursor_pointer()
      .text_size(11).text_color(t.muted).hover((s) => s.bg(t.raised).text_color(t.foreground))
      .on_click(() => exec("open", ["-t", CONFIG]))
      .child(svg("mods/autoyes/shield.svg").size(13)).child(L.rules);

    // Title row doubles as the global switch; the dot turns red if the daemon is gone.
    const header = h_flex().gap(8).items_center().pb(2)
      .child(div().size(6).rounded(3).bg(alive === false ? t.blocked : t.done))
      .child(div().flex_1().min_w(0).truncate().text_size(14).font_semibold().text_color(t.foreground).child("Auto Yes"))
      .child(rules)
      .child(div().flex_none().text_size(11).text_color(t.dim).child(L.global))
      .child(toggle("global", Boolean(cfg.default_on), (on, cx) => this.setConfig(cx, { default_on: on })))
      .child(div().id("close").flex_none().size(22).rounded(6).flex().items_center().justify_center().cursor_pointer()
        .text_color(t.dim).hover((s) => s.bg(t.raised).text_color(t.foreground))
        .on_click(() => this.toggle("layout.hide"))
        .child(svg("mods/autoyes/x.svg").size(13)));

    const row = (x) => {
      const mine = x.labels?.autoyes;
      const on = mine === "on" || (mine !== "off" && cfg.default_on);
      return v_flex().id(`r-${x.address}`).py(5)
        .child(h_flex().gap(8).items_center()
          .child(div().size(6).rounded(3).flex_none().bg(t[x.status] ?? t.dim))
          .child(h_flex().id(`w-${x.address}`).flex_1().min_w(0).gap(5).items_baseline().cursor_pointer()
            .on_click(() => run("terminal.show", { terminal: x.address }))
            .child(div().text_color(t.foreground).truncate().child(x.labels?.where ?? x.address))
            .child(div().flex_none().text_size(10).text_color(t.dim)
              .child(x.report?.app === "claude-code" ? x.address : `${x.report?.app} · ${x.address}`)))
          .child(toggle(`t-${x.address}`, on, (v, cx) => this.setTerminal(cx, x.address, v))))
        .when(x.status === "blocked", (el) =>
          el.child(div().pl(14).pt(2).text_size(11).text_color(t.blocked).truncate().child(x.report?.msg ?? "blocked")));
    };

    const color = { approved: t.done, held: t.blocked, skipped: t.working, error: t.blocked };
    // Who asked (the session, kept in the log even after the terminal is gone), then what.
    const entry = (e, i) => h_flex().id(`l-${i}`).gap(8).items_start().py(4).text_size(11)
      .child(div().flex_none().w(L.col).text_color(color[e.action] ?? t.dim).child(L[e.action] ?? e.action))
      .child(v_flex().flex_1().min_w(0)
        .child(h_flex().gap(8).items_center()
          .child(div().id(`ls-${i}`).flex_1().min_w(0).text_color(t.foreground).truncate().cursor_pointer()
            .on_click(() => e.terminal && run("terminal.show", { terminal: e.terminal })).child(sessionOf(e)))
          .child(div().flex_none().text_color(t.dim).child(clock(e.ts))))
        .child(div().pt(1).text_color(t.muted).truncate().child((e.msg || e.why || "").replace(/^.*?\bapprove /, ""))));

    const section = (title) => div().pt(12).pb(2).text_size(11).text_color(t.dim).child(title);

    return v_flex().id("autoyes").size_full().min_h(0).px(14).py(12).gap(4).bg(t.surface).text_size(12.5)
      .child(header)
      .when(alive === false, (el) => el.child(div().py(4).text_size(11).text_color(t.blocked).child(L.down)))
      .child(v_flex().id("body").flex_1().min_h(0).overflow_y_scrollbar().gap(4)
        .child(section(`${L.agents} · ${claude.length}`))
        .children(claude.length ? claude.map(row) : [div().text_color(t.dim).child(L.none)])
        .child(section(L.log))
        .children(log.length ? log.map(entry) : [div().text_color(t.dim).child(L.empty)]));
  }
}

// Props { button: true }: a bar button that shows or hides the panel, for a
// small block next to the tabs. It is always shown, so it can reach the
// panel's block even while that is hidden.
// Lit while the panel shows, like the tab bar's Files and Changes buttons.
function button(t) {
  const panel = panelOf(layout());
  const on = Boolean(panel && !panel.hidden);
  // Right-aligned with the tab bar's 10px padding, so its gap to "+" is the
  // tab bar's own right padding and the edge spacing matches.
  return h_flex().size_full().items_center().justify_end().pr(10).bg(t.chrome).border_b(1).border_color(t.border)
    .child(div().id("toggle").size(26).flex().items_center().justify_center().rounded(6).cursor_pointer()
      .bg(on ? t.selected : t.chrome).text_color(on ? t.foreground : t.dim)
      .hover((s) => s.bg(t.hover).text_color(t.foreground)).tooltip("Auto Yes")
      .on_mouse_down("left", (_e, cx) => cx.stop_propagation())
      .on_click(() => panel && run("layout.toggle", { id: panel.id }))
      .child(svg("mods/autoyes/shield.svg").size(15)));
}

// Made-up data for screenshots: open the panel with props { demo: true, lang }.
function demo() {
  const at = (h, m, s) => new Date(2026, 0, 1, h, m, s).getTime();
  const agent = (address, where, status, app, extra = {}) =>
    ({ address, state: "live", status, labels: { where, ...extra.labels }, report: { app, msg: extra.msg } });
  return {
    cfg: { default_on: false },
    alive: true,
    all: [
      agent("t4", "api / 1", "working", "claude-code", { labels: { autoyes: "on" } }),
      agent("build-box/t7", "web / 2", "blocked", "claude-code", { msg: "approve Bash: git push --force origin main" }),
      agent("build-box/t9", "docs / 1", "idle", "codex", { labels: { autoyes: "on" } }),
      agent("t12", "mobile / 1", "done", "claude-code"),
    ],
    log: [
      { action: "held", terminal: "build-box/t7", session: "web / 2", ts: at(10, 42, 7), msg: "approve Bash: git push --force origin main" },
      { action: "approved", terminal: "t4", session: "api / 1", ts: at(10, 41, 52), msg: "approve Edit: src/server.ts" },
      { action: "approved", terminal: "build-box/t9", session: "docs / 1", ts: at(10, 40, 18), msg: "npm run build" },
      { action: "approved", terminal: "t4", session: "api / 1", ts: at(10, 39, 3), msg: "approve Bash: npm test" },
      { action: "skipped", terminal: "t12", session: "mobile / 1", ts: at(10, 35, 44), msg: "trust this folder" },
    ],
  };
}

// The layout block that shows the panel ({ id, hidden, ... }), or null.
function panelOf(node) {
  if (!node || typeof node !== "object") return null;
  if (node.content?.mod === "autoyes" && !node.content.props?.button) return node;
  for (const c of node.children ?? []) {
    const found = panelOf(c);
    if (found) return found;
  }
  return null;
}

function blockOf(node) {
  return panelOf(node)?.id ?? null;
}

function parse(text) {
  try { return text ? JSON.parse(text) : null; } catch (_) { return null; }
}

function clock(ms) {
  const d = new Date(ms);
  return [d.getHours(), d.getMinutes(), d.getSeconds()].map((n) => String(n).padStart(2, "0")).join(":");
}
