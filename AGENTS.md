# AGENTS.md — 项目规范与文件设计

本文件定义 `bot-agy` 项目的架构边界、合规红线、目录设计与开发协作规范。任何 Agent 或开发者在动手修改代码前必须先遵守本文件。

---

## 1. 项目目标

基于 `wangjianjq/lazy-gravity-go` 重构，打造一个轻量级 **Telegram Bot ↔ 本地 Antigravity CLI (`agy`)** 远程桥接工具：
- 彻底移除原项目的 Chrome DevTools Protocol (CDP `9222`)、WebSocket 注入、DOM 轮询、截图抓取和桌面窗口控制逻辑。
- 改为通过 Go 标准库 `os/exec` 直接调度本机未修改的官方 `agy` 二进制文件（默认无头单次模式 `agy -p`，或标准 `agy acp` 接口），由 Antigravity 自身运行完整 Agent Loop。
- Telegram 仅作为**单用户、人工触发**的远程输入/输出界面。

---

## 2. 合规红线（不可逾越）

本项目必须 100% 满足 Google Antigravity Additional Terms of Service（特别是 Clause 6）与官方 FAQ 要求：

1. **零凭据提取与零代理转发（Clause 6(a)/(b)）**
   - 严禁读取、解析、缓存或转发 `~/.config`、系统凭证库中的 Antigravity OAuth Token / Refresh Token。
   - 严禁伪造内部请求 Header 或将 `agy` 包装成 Raw Model Proxy 供外部 Agent 循环调用。
2. **仅调用未修改的官方二进制（Clause 6 合法接口）**
   - 必须通过 `os/exec` 调用本地原版未修改的官方 `agy` 可执行文件。
   - 仅使用官方支持的 CLI 入口（如 `agy -p` / `agy acp`）。
3. **单账号人工驱动（Clause 6(c)）**
   - 严禁多账号轮询（Account Rotation / Pooling）。
   - 仅允许配置单一 `Allowed Chat ID`；未配置或非白名单消息一律**静默丢弃**。
   - 仅限本人人工发消息触发，严禁内置无人值守的后台死循环自动刷任务。

---

## 3. 阶段门禁流程

1. **阶段 0（初始化）**：建立 `AGENTS.md`、`README.md`、`PROGRESS.md`，拉取上游参考仓库至 `upstream/` 并分析改造点。
2. **阶段 1（官方政策核查 — 写代码前强制门禁）**：联网核查最新 Google Antigravity Additional ToS（Clause 6）及官方 FAQ，输出《合规性核查清单》并经用户确认后，方可进入阶段 2。
3. **阶段 2（代码重构）**：移除 CDP/GUI 代码，实现 `os/exec` CLI 调度、目录隔离、互斥锁、`/cancel` 终止、ANSI 清洗与 4096 字符分段发送。
4. **阶段 3（二次合规复核与交付）**：`go build` 编译通过后，逐行自检所有新增/修改的 Go 源码，确认零违规并在 `README.md` 补全合规与使用说明。

---

## 4. 目录与文件设计

```text
bot-agy/
├── AGENTS.md                   # 本文件：项目规范、合规红线、文件设计
├── README.md                   # 面向人类用户的通俗说明与安全使用指南
├── PROGRESS.md                 # 每次进展、决策与改动记录
├── config.example.json         # 配置模板（复制为 config.json 后使用）
├── go.mod / go.sum             # Go 模块依赖（仅 telegram-bot-api、flock、systray）
├── main.go                     # 入口：参数解析、flock 单实例锁、信号与托盘生命周期
├── tray_windows.go / tray_other.go
├── assets/icon.ico             # Windows 系统托盘图标
├── internal/
│   ├── config/                 # 配置加载与强校验（单一 allowed_chat_id、目录校验）
│   ├── runner/                 # os/exec 调度器、目录锁定、Mutex、进程树终止、ANSI 清洗与 4096 分段
│   └── telegram/               # Telegram 长轮询桥接、严格单用户白名单、/status /cancel /help
└── upstream/                   # 上游 wangjianjq/lazy-gravity-go 只读参考克隆（已列入 .gitignore）
```

---

## 5. 编码与安全规范

- **工作目录锁定**：每次启动子进程时必须将 `cmd.Dir` 严格锁定到配置指定的隔离工作目录，禁止通过消息参数逃逸目录。
- **并发与取消控制**：使用 `sync.Mutex` 保证同一时间仅运行 1 个手动触发的 CLI 任务；维护当前子进程上下文（`context.WithCancel` / 进程组终止），支持 `/cancel` 随时中止。
- **配置字段预留**：配置文件保留 `bot_token`、单一 `allowed_chat_id`、隔离工作目录、`cli_command`（默认 `agy`）及默认参数（默认 `-p`）。
- **输出处理**：合并捕获 `stdout` / `stderr`，使用正则剥离 ANSI 转义序列（颜色、光标控制等），按 Telegram 单条消息 4096 字符上限安全分段发送。
- **变更留痕**：每次完成阶段性改动或关键决策后，必须同步更新 `PROGRESS.md`。
