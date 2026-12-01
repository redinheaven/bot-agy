# PROGRESS.md — 项目进展与改动日志

> 记录 `bot-agy` 每个阶段的推进状态、关键决策与代码变动。

---

## 阶段总览

- [x] **阶段 0：项目初始化与上游代码调研**（已完成）
- [x] **阶段 1：Google 官方政策合规核查与审计**（已完成）
- [x] **阶段 2：移除 CDP/GUI 并重构为 `agy` CLI 桥接**（已完成）
- [x] **阶段 3：`go build` 验证、逐行合规复核与文档收尾**（已完成，并在 Win10 Hyper-V 隔离环境中完成端到端实机联调）

---

## 变更记录

### 2026-12-02 — 升级 v0.3.0：支持图片与文件传入链路
- **图片与文档上传**（`internal/telegram/attachment.go`、`bot.go`）：
  - 支持 Telegram 发送图片（自动取最高清原图）和任意文档/文件，支持附带配文（`Caption`）或不带配文。
  - 复用代理友好 HTTP 客户端下载附件，强制文件名清洗（防目录穿越与非法字符）、20 MiB 大小上限，严格落盘至 `workspace_dir/.inbox/<timestamp>_<name>`。
  - 将工作区相对路径与用户配文拼接后交给 `agy` 原生读图/读文件能力处理，全程零违规（13 个 Go 文件合规扫描 0 命中）。
- **测试与发布**：新增 `TestSanitizeFilename` 与 `TestDownloadAttachmentAndPrompt` 离线单元测试，全量 `go vet` / `go test` 通过，更新 `README.md`（补充图片/文件用法及虚拟机 `--dangerously-skip-permissions` 提示），重新编译并发布 `v0.3.0` Release。

### 2026-12-01 — 升级 v0.2.0：支持多轮连续对话与 `/new` 清空上下文
- **多轮上下文**（`internal/runner`）：基于官方 `agy -c`（`--continue`）参数实现按工作目录自动续聊——首轮执行 `agy -p`，后续自动追加 `-c` 延续同一对话，并记录当前对话轮数。
- **清空上下文指令**（`internal/telegram`）：新增 `/new`（别名 `/clear`、`/reset`），一键清空对话状态让下一条消息开启全新对话；`/status` 同步展示当前对话轮数。
- **测试与发布**：新增 `TestRunnerMultiTurnAndReset` 单元测试并通过全量 `go vet` / `go test`，重新编译 `bot-agy.exe` 与 `bot-agy-tray.exe`，推送并发布 `v0.2.0` Release。

### 2026-12-01 — 重写小白向 README 并推送至 GitHub
- **重写 `README.md`**：按普通人视角重构为三大板块（这是什么与解决了什么问题、为什么不违反 Google 政策、基于实机踩坑经验的零基础 5 步保姆级教程）。
- **发布至 GitHub**：初始化 Git 仓库并推送公开仓库 `https://github.com/redinheaven/bot-agy`（`.gitignore` 已隔离 `config.json`、`upstream/` 与 `*.exe`），并发布 `v0.1.0` Release（附带 `bot-agy-windows-amd64.zip`、`bot-agy.exe`、`bot-agy-tray.exe`、`config.example.json`）。

### 2026-12-01 — Win10 Hyper-V 实机联调通过与无黑框托盘版交付
- **实机联调通过**：在本机 Win10 Hyper-V 隔离虚拟机中使用测试小号完成端到端验证：
  - `/status` 正常返回空闲状态与锁定目录 `C:\bot-agy\workspace`。
  - 真实 `agy -p` 链路执行成功并正常返回清洗后的纯文本结果，全程无需开启独立 Antigravity IDE 或终端窗口。
- **新增无黑框托盘版**：执行 `go build -ldflags "-H=windowsgui" -o bot-agy-tray.exe .` 编译产出 `bot-agy-tray.exe`，双击直接常驻右下角托盘，不再保留 PowerShell 窗口。
- **运维与使用经验沉淀**：
  - **获取数字 ID**：`allowed_chat_id` 必须是个人账号纯数字 ID（非 Bot ID / `@用户名`）；临时填 `1` 启动后发一句 `hi`，可直接从日志 `chat_id=...` 读取。
  - **调整模型与思考深度**：在虚拟机终端运行 `agy` 执行 `/model`、`/effort` 会写入 `~/.gemini/antigravity-cli/settings.json`，下一条消息立即生效且无需重启 Bot；如需固定覆盖，可在 `config.json` 的 `cli_args` 中追加 `--model`、`--effort`（`-p` 保持在末尾）。
  - **远程 Bot 专属规则**：在虚拟机锁定目录 `C:\bot-agy\workspace\AGENTS.md` 写入规则，每次 `agy -p` 启动会自动加载。

### 2026-12-01 — 完成阶段 2 & 阶段 3：重构落地、编译验证与二次合规复核
- **架构重构（阶段 2）**：
  - 彻底移除上游 Wails GUI、CDP (`9222`)、WebSocket、DOM 轮询、截图、TTS、Discord 与 SQLite 依赖。
  - 新增 `internal/config`：支持 `bot_token`（及 `BOT_AGY_TOKEN` 环境变量覆盖）、单一 `allowed_chat_id`（0 拒绝启动）、隔离 `workspace_dir`、`cli_command`（默认 `agy`）、`cli_args`（默认 `["-p"]`）与 `timeout_seconds`（默认 900s）。
  - 新增 `internal/runner`：通过 Go 标准库 `os/exec` 直接启动子进程（无 shell 拼接），严格锁定 `cmd.Dir`，`sync.Mutex` 保证同一时间仅 1 个手动任务，支持 `/cancel` 跨平台进程树终止（Windows `taskkill /F /T`、Unix `SIGKILL -pgid`），合并捕获 `stdout`/`stderr`（2 MiB 防 OOM 上限），正则剥离 ANSI 转义序列并按 4096 rune 换行优先安全分段。
  - 新增 `internal/telegram`：复用代理友好 HTTP 客户端，实现 fail-closed 单用户白名单（非本人静默丢弃），支持 `/help`、`/status`、`/cancel` 及异步任务回复。
  - 新增 `main.go`、`tray_windows.go` / `tray_other.go`、`config.example.json`：保留 `flock` 单实例锁与 Windows 系统托盘，支持 `-no-tray` 纯终端模式。
- **验证与二次合规复核（阶段 3）**：
  - `go vet ./...` 零告警；离线单元测试 `go test -v ./...` 全部通过（全程未调用真实 `agy` 与 Telegram）。
  - `go build -o bot-agy.exe .` 编译成功，产出独立可执行文件 `bot-agy.exe`。
  - 对全部 12 个 Go 源码文件执行逐行与关键词复核：零 OAuth/Token 读取、零 Header 伪造、零 CDP/9222、零多账号切换逻辑。
  - 补全 `README.md` 与 `AGENTS.md` 中的配置说明、合规边界与安全使用规范。

### 2026-12-01 — 完成阶段 1：官方政策合规核查
- **核查来源**：Google Antigravity Additional Terms of Service（`antigravity.google/terms`，特别是 Clause 6）与官方 FAQ（`antigravity.google/docs/faq`）。
- **核心结论**：
  - 禁止：提取/复用 Antigravity OAuth 凭据到第三方工具、将官方二进制改造成 Raw Model Proxy、多账号共享/池化/自动轮询、高并发无人值守刷量。
  - 允许：通过官方支持的接口运行**未修改的官方 `agy` 二进制**（包括 `agy -p` 无头模式或 `agy acp` 协议），由 Antigravity 自身运行完整 Agent Loop，外部仅作单人交互 UI 包装。
  - 风险提示：违约处置范围已收窄至 Antigravity / Gemini CLI 权限（不影响主 Google 账号），但个人订阅计划下仍须严格保持「单人人工触发、低频串行、不封装外部 Agent 循环」。
- **门禁状态**：已向用户输出《合规性核查清单》，等待确认后开始阶段 2 编码。

### 2026-12-01 — 初始化项目文档与拉取上游仓库
- **新增** `AGENTS.md`：明确项目目标、Google ToS Clause 6 合规红线、三阶段门禁、目录设计与编码规范。
- **新增** `README.md`：面向人类用户的通俗项目介绍与合规安全边界说明。
- **新增** `PROGRESS.md`：建立项目进展与改动记录。
- **拉取** 上游仓库 `wangjianjq/lazy-gravity-go` 至 `upstream/` 目录并完成代码结构调研：
  - 确认上游为 Wails v2 桌面程序，依赖 CDP (`9222`) + AutoAccept IPC + TTS + SQLite + Discord。
  - 发现上游白名单默认在空列表时放行所有用户（`telegram.go:142`），重构时必须改为**单一 `Allowed Chat ID` 且未配置时静默丢弃**。
  - 确定改造方向：剥离 Wails/CDP/TTS/Discord，保留 Telegram 长轮询 + `flock` 单实例锁 + 系统托盘 + 加密配置，新增 `os/exec` 调度器（目录锁定、Mutex 单任务、`/cancel`、ANSI 清洗、4096 分段）。
