# herdr-autoyes

[English](README.md) | 简体中文 | [日本語](README.ja.md)

在 [Herdr](https://herdr.dev) 里自动确认 Claude Code 和 Codex 的权限提示。本机
和 Herdr 通过 SSH 连接的所有机器都能用，那些机器上什么都不用装。

可以按 agent 单独开启，也可以全部开启。它只会选"仅批准这一次"这个选项；
命中黑名单的请求（`rm -rf`、`git push --force`、`sudo` 等）一律留给你自己确认。

<img src="docs/preview.zh-CN.png" alt="Herdr 里的 Auto Yes 面板" width="260">

> [!CAUTION]
> 这个工具会替你确认权限提示。只在允许这样做的环境里使用：如果你的组织要求每个
> 操作都由人审核，就不要用它。黑名单只是尽力拦截，不是沙箱。

## 为什么需要它

Claude Code 和 Codex 自己也能跳过确认（允许规则、auto mode），但这些都要在每台
机器上、给每个 agent 单独配置。herdr-autoyes 适合这些配置不合适的情况：

- **长任务**：一个跑几个小时的任务，可能会在 `mkdir`、`npm test`、改文件这类
  常规操作上停下来几百次。你希望这些自动通过，有风险的留给你。
- **不方便配置的远端机器**：agent 跑在只能通过 SSH 访问的机器上，比如共用的、
  借来的或临时的机器。那边不需要安装或修改任何东西。
- **一个开关管很多 agent**：在一个面板里，用同一份黑名单，按 agent 开关自动
  确认，覆盖你所有的机器。

## 功能

- **远端机器零安装**：Herdr 的核心组件 `hc` 本来就能连到你的 SSH 机器，守护进程
  在你的 Mac 上运行，通过 `hc` 操作那些机器上的终端。已在 macOS、Windows、Debian
  上测试。
- **支持 Claude Code 和 Codex**：每种 agent 都有一条识别它对话框的规则，没有规则
  的 agent 一律不碰。
- **按 agent 开关**：一个全局开关，每个 agent 还能单独设置成和全局不同。设置以
  label 的形式保存在终端上，存在终端所在的那台机器里。
- **黑名单**：不区分大小写的正则表达式，命中的请求会留给你处理。
- **以屏幕为准**：只有屏幕最底部的对话框第 1 项是"仅批准这一次"、并且相隔 250 毫秒
  的两次读取结果相同时才会确认，一般在提示出现后半秒左右。Claude Code 按数字键 `1`，
  不管光标在哪都选第 1 项；Codex 按回车，所以第 1 项必须被选中。选项上没有光标
  时不按：输入框里有未发送的文字时，Claude Code 的确认框就是这样，此时按 `1` 只会
  把 "1" 打进输入框。只有一个例外：hc 偶尔会把按键送两次，所以守护进程按键后 2 分钟
  内，输入框里如果只有 `1`（或 `11`），就认定是自己多出来的那次，删掉它，确认框的
  光标随之恢复。信任目录、"Yes, and don't ask again"以及
  所有认不出的对话框都不会动。
- **面板和记录**：Herdr 面板里列出每个 agent 和它的开关，以及批准、拦下、跳过的
  记录和对应的会话。面板支持英文、简体中文和日文。

## 环境要求

- macOS，装有 [Herdr](https://herdr.dev) 桌面版（`herdr-app`）和 herdr-core
  （`hc`）0.1.21 或更新版本
- [Go](https://go.dev/dl/) 1.22 或更新版本，用来编译守护进程
- 远端机器：已添加到 Herdr（`hc machine add …`），不需要别的

## 安装

```sh
git clone https://github.com/akarineren/herdr-autoyes.git
cd herdr-autoyes
./install.sh
```

安装脚本做三件事：

1. 把守护进程编译到 `~/.local/bin/herdr-autoyes`
2. 把面板装到 `~/.config/herdr-app/mods/autoyes`
3. 用 launchd 启动守护进程，任务名 `io.github.akarineren.herdr-autoyes`

面板出现在 Herdr 窗口右侧。点标题栏的 × 可以关掉，在命令面板里搜
**Auto Yes: show or hide panel** 可以再打开。关掉只是隐藏面板，守护进程照常批准。
所有开关默认都是**关闭**的。

想在标签栏最右边放一个显示/隐藏按钮，就在你自己的布局文件
（`~/.config/herdr-app/layouts/<name>.json`，不能是自带布局，先用 `layout.clone`
复制一份）里，把 `tabs` 那个块换成：

```json
{ "id": "top-bar", "type": "row", "size": { "px": 42 }, "resizable": false, "children": [
  { "id": "tabs", "type": "block", "content": { "mod": "tabs" }, "size": { "weight": 1 }, "window_drag": true },
  { "id": "autoyes-button", "type": "block", "content": { "mod": "autoyes", "props": { "button": true } },
    "size": { "px": 36 }, "window_drag": true } ] }
```

Auto Yes 也收录在 [herdr.dev/mods](https://herdr.dev/mods)。从那里添加只会复制
面板，守护进程仍然要靠 `install.sh` 安装。守护进程没运行时，面板标题下会出现一行
红字提示。

更新：`git pull && ./install.sh`。卸载：`./install.sh uninstall`，卸载会保留
`~/.config/autoyes` 里的设置和记录。

## 使用

### 面板

- **全局**开关打开后，所有 agent 都会自动确认，除非它自己的开关另有设置。
- 每个 agent 的开关显示它当前是否会被自动确认。拨到和全局不同的位置就单独生效，
  拨回来就重新跟随全局。
- **黑名单**按钮打开 `~/.config/autoyes/config.json`。
- 点 agent 的名字，或者记录里的会话名，可以跳到对应终端。
- 标题下出现红字，说明守护进程没在运行。

### 命令行

```sh
hc label build-box/t7 autoyes=on    # 自动确认这个 agent
hc label build-box/t7 autoyes=off   # 永远不自动确认这个 agent
hc label build-box/t7 autoyes=      # 跟随全局开关
```

### 配置

`~/.config/autoyes/config.json` 在第一次运行时生成：

| 字段 | 含义 |
|---|---|
| `default_on` | 全局开关 |
| `deny` | 正则表达式（[Go 语法](https://pkg.go.dev/regexp/syntax)），不区分大小写，空白折叠后再匹配请求内容。命中的请求留给你处理。 |
| `lang` | 可选，面板语言：`en`、`zh` 或 `ja`。不设就跟随系统语言。 |

如果文件不是合法的 JSON，或者有任何一条规则不是合法的正则，那么在修好之前**什么都
不会批准**，记录里会写明原因。

默认黑名单会拦下：

- 递归或强制删除（`rm`、`Remove-Item`、`rmdir /s`、`find -delete`）
- 强制推送、删除远端分支，以及改写历史的 git 命令
- SQL 删表、部署和发布命令，以及 `terraform`、`kubectl`、`helm` 的变更操作
- `sudo` 一类提权命令，以及递归 `chmod`、`chown`
- 涉及 `.env`、SSH 密钥、secret、token、password 的请求
- `curl … | sh` 这类下载即执行的命令

完整列表见 [`daemon/rules.go`](daemon/rules.go) 里的 `defaultDeny`。

## 工作原理

1. `hc events` 只负责唤醒守护进程，另外每 5 秒兜底扫描一次。每次判断都重新执行
   `hc get` 和 `hc read`。
2. agent 上报 `blocked / permission`，并且这个终端开启了自动确认。
3. 屏幕最底部是对话框，第 1 项是"仅批准这一次"（Codex 还要求第 1 项被选中）。
4. 对话框内容和状态消息都没有命中黑名单。
5. 每 250 毫秒读一次屏幕，连续两次是同一个提示、同一个对话框，就通过 `hc keys` 按键：Claude Code 按 `1`，Codex 按回车。

判断以屏幕为准。状态消息有可能描述的是另一个请求（比如子 agent 的），所以它只
参与黑名单检查和记录显示。每个提示只处理一次；15 秒内都没出现可批准的对话框，
就记为跳过，留给你处理。

## 支持的 agent

| Agent | 仅批准这次的选项 | 按键 | 请求内容来自 | 测试版本 |
|---|---|---|---|---|
| Claude Code | `1. Yes`，选中与否都行 | `1` | 状态消息和对话框 | 2.1.340 |
| Codex | `› 1. Yes, proceed (y)`，须选中 | 回车 | 对话框（`$ 命令`） | 0.172.0 |

对话框由各个 agent 自己绘制，任何版本都可能改样子。认不出来的时候只会跳过，不会
批准。要支持新的 agent，在 [`daemon/dialog.go`](daemon/dialog.go) 的 `agents` 里
加一条规则，并在 `daemon/dialog_test.go` 里用真实屏幕加一个测试。

## 局限

- 守护进程依赖 launchd，所以只能在 macOS 上运行。远端机器可以是 herdr-core
  支持的任何系统。
- 黑名单只看得到对话框里显示的文字，看不到 agent 执行的脚本内部的命令。
- 对话框比屏幕还高时（命令很长），它的开头已经滚出屏幕，黑名单看不全。这时只要
  黑名单里有规则就拦下；黑名单为空则照常批准。
- 如果你手动确认提示的同一时刻守护进程也在动作，它的按键可能落到下一个提示上。
  按键前会再确认一次提示没变，所以这种情况很少见，但不能完全排除。
- 你在某个 agent 的终端里打字，或者鼠标在它上面移动、滚动时，herdr-core 会扣住
  守护进程的按键，等安静下来后再送出，最长 60 秒（那台机器上 herdr-core 的 `config.toml` 里的 `draft_wait`）。
  守护进程只按一次、从不重试，因为被扣住的按键即使 `hc keys` 被中止也会送出。

## 开发

```sh
cd daemon && go vet ./... && go test ./...
herdr-app check mods/autoyes
```

## 许可

[MIT](LICENSE)。盾牌图标是 [Lucide](https://lucide.dev) 的 `shield-x`（ISC 许可）。
