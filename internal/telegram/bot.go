package telegram

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"bot-agy/internal/runner"
)

// Bot bridges a single authorized Telegram chat to the local CLI runner.
type Bot struct {
	token         string
	allowedChatID int64
	runner        *runner.Runner

	httpClient *http.Client
	api        *tgbotapi.BotAPI
	ctx        context.Context
	cancel     context.CancelFunc
	stopOnce   sync.Once
	wg         sync.WaitGroup
}

// New creates a new single-user Telegram bot bridge.
func New(token string, allowedChatID int64, r *runner.Runner) *Bot {
	ctx, cancel := context.WithCancel(context.Background())
	return &Bot{
		token:         token,
		allowedChatID: allowedChatID,
		runner:        r,
		ctx:           ctx,
		cancel:        cancel,
	}
}

// isAllowed enforces the single-user fail-closed whitelist.
// Unconfigured (0) or non-matching chat IDs are strictly rejected.
func (b *Bot) isAllowed(chatID int64) bool {
	return b.allowedChatID != 0 && chatID == b.allowedChatID
}

// Start connects to Telegram and begins long-polling for updates.
func (b *Bot) Start() error {
	if b.allowedChatID == 0 {
		return errors.New("refusing to start: allowed_chat_id is not configured")
	}

	httpClient := &http.Client{
		Timeout: 120 * time.Second,
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   60 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			TLSHandshakeTimeout:   60 * time.Second,
			ResponseHeaderTimeout: 60 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		},
	}

	b.httpClient = httpClient

	api, err := tgbotapi.NewBotAPIWithClient(b.token, tgbotapi.APIEndpoint, httpClient)
	if err != nil {
		return fmt.Errorf("connect telegram api: %w", err)
	}
	b.api = api
	log.Printf("[Telegram] Authorized as @%s (allowed_chat_id=%d)", api.Self.UserName, b.allowedChatID)

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60
	updates := api.GetUpdatesChan(u)

	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		for {
			select {
			case <-b.ctx.Done():
				return
			case update, ok := <-updates:
				if !ok {
					return
				}
				if update.Message == nil {
					continue
				}
				b.handleMessage(update.Message)
			}
		}
	}()

	return nil
}

// Stop shuts down polling and cancels any in-flight CLI task.
func (b *Bot) Stop() {
	b.stopOnce.Do(func() {
		b.cancel()
		b.runner.Cancel()
		if b.api != nil {
			b.api.StopReceivingUpdates()
		}
		b.wg.Wait()
	})
}

func (b *Bot) handleMessage(msg *tgbotapi.Message) {
	// Strict fail-closed whitelist: silently drop any unauthorized chat.
	if !b.isAllowed(msg.Chat.ID) {
		log.Printf("[Telegram] Silently dropped message from unauthorized chat_id=%d", msg.Chat.ID)
		return
	}

	// Check for uploaded document or photo first.
	if fileID, fileName, ok := extractAttachment(msg); ok {
		if st := b.runner.Status(); st.Running {
			b.sendPlain(msg.Chat.ID, msg.MessageID,
				fmt.Sprintf("⚠️ 当前已有任务正在运行（已耗时 %s），请等待完成或发送 /cancel 终止。", st.Elapsed.Round(time.Second)))
			return
		}
		caption := strings.TrimSpace(msg.Caption)
		b.wg.Add(1)
		go func(chatID int64, replyToID int, fid, fname, capText string) {
			defer b.wg.Done()
			b.executeAttachment(chatID, replyToID, fid, fname, capText)
		}(msg.Chat.ID, msg.MessageID, fileID, fileName, caption)
		return
	}

	text := strings.TrimSpace(msg.Text)
	if text == "" {
		return
	}

	// Handle built-in control commands.
	if msg.IsCommand() {
		switch msg.Command() {
		case "start", "help":
			b.sendPlain(msg.Chat.ID, msg.MessageID, b.helpText())
			return
		case "status":
			b.sendPlain(msg.Chat.ID, msg.MessageID, b.statusText())
			return
		case "cancel":
			if b.runner.Cancel() {
				b.sendPlain(msg.Chat.ID, msg.MessageID, "🛑 已发送取消信号，正在终止当前任务...")
			} else {
				b.sendPlain(msg.Chat.ID, msg.MessageID, "ℹ️ 当前没有正在运行的任务。")
			}
			return
		case "new", "clear", "reset":
			if err := b.runner.ResetSession(); err != nil {
				b.sendPlain(msg.Chat.ID, msg.MessageID, "⚠️ 当前有任务正在运行，请先发 /cancel 终止后再清空上下文。")
			} else {
				b.sendPlain(msg.Chat.ID, msg.MessageID, "🧹 已清空上下文，下一条消息将开启全新对话。")
			}
			return
		}
	}

	// Fast check before spawning goroutine (authoritative lock is inside runner.Run).
	if st := b.runner.Status(); st.Running {
		b.sendPlain(msg.Chat.ID, msg.MessageID,
			fmt.Sprintf("⚠️ 当前已有任务正在运行（已耗时 %s），请等待完成或发送 /cancel 终止。", st.Elapsed.Round(time.Second)))
		return
	}

	b.wg.Add(1)
	go func(chatID int64, replyToID int, prompt string) {
		defer b.wg.Done()
		b.executePrompt(chatID, replyToID, prompt)
	}(msg.Chat.ID, msg.MessageID, text)
}

func extractAttachment(msg *tgbotapi.Message) (fileID string, fileName string, ok bool) {
	if msg.Document != nil {
		name := msg.Document.FileName
		if name == "" {
			name = "document.bin"
		}
		return msg.Document.FileID, name, true
	}
	if len(msg.Photo) > 0 {
		// Pick the highest-resolution photo variant (last element).
		best := msg.Photo[len(msg.Photo)-1]
		return best.FileID, "photo.jpg", true
	}
	return "", "", false
}

func (b *Bot) executeAttachment(chatID int64, replyToID int, fileID, fileName, caption string) {
	statusMsgID := b.sendPlain(chatID, replyToID, "⏳ 正在下载附件并交给本地执行...")

	fileURL, err := b.api.GetFileDirectURL(fileID)
	if err != nil {
		if statusMsgID != 0 {
			b.deleteMessage(chatID, statusMsgID)
		}
		b.sendPlain(chatID, replyToID, fmt.Sprintf("❌ 获取附件下载链接失败: %v", err))
		return
	}

	relPath, err := downloadAttachment(b.ctx, b.httpClient, fileURL, b.runner.WorkspaceDir(), fileName)
	if err != nil {
		if statusMsgID != 0 {
			b.deleteMessage(chatID, statusMsgID)
		}
		b.sendPlain(chatID, replyToID, fmt.Sprintf("❌ 下载附件失败: %v", err))
		return
	}

	prompt := buildAttachmentPrompt(relPath, caption)
	res, runErr := b.runner.Run(b.ctx, prompt)

	if statusMsgID != 0 {
		b.deleteMessage(chatID, statusMsgID)
	}

	if errors.Is(runErr, runner.ErrBusy) {
		b.sendPlain(chatID, replyToID, "⚠️ 当前已有任务正在运行，请等待完成或发送 /cancel 终止。")
		return
	}

	reply := fmt.Sprintf("📎 已保存附件：%s\n\n%s", relPath, formatResult(res, runErr))
	chunks := runner.ChunkText(reply, runner.TelegramMaxMessageRunes)
	for i, chunk := range chunks {
		replyID := 0
		if i == 0 {
			replyID = replyToID
		}
		b.sendPlain(chatID, replyID, chunk)
	}
}

func (b *Bot) executePrompt(chatID int64, replyToID int, prompt string) {
	statusMsgID := b.sendPlain(chatID, replyToID, "⏳ 已收到指令，正在本地执行...")

	res, err := b.runner.Run(b.ctx, prompt)

	if statusMsgID != 0 {
		b.deleteMessage(chatID, statusMsgID)
	}

	if errors.Is(err, runner.ErrBusy) {
		b.sendPlain(chatID, replyToID, "⚠️ 当前已有任务正在运行，请等待完成或发送 /cancel 终止。")
		return
	}

	reply := formatResult(res, err)
	chunks := runner.ChunkText(reply, runner.TelegramMaxMessageRunes)
	for i, chunk := range chunks {
		replyID := 0
		if i == 0 {
			replyID = replyToID
		}
		b.sendPlain(chatID, replyID, chunk)
	}
}

func formatResult(res runner.Result, err error) string {
	var sb strings.Builder

	switch {
	case err != nil:
		sb.WriteString(fmt.Sprintf("❌ 执行失败: %v\n", err))
	case res.Cancelled:
		sb.WriteString(fmt.Sprintf("🛑 任务已取消（耗时 %s）\n", res.Duration.Round(time.Second)))
	case res.TimedOut:
		sb.WriteString(fmt.Sprintf("⏱️ 任务超时终止（耗时 %s）\n", res.Duration.Round(time.Second)))
	case res.ExitCode != 0:
		sb.WriteString(fmt.Sprintf("⚠️ 进程退出码: %d（耗时 %s）\n", res.ExitCode, res.Duration.Round(time.Second)))
	}

	body := strings.TrimSpace(res.Output)
	if body != "" {
		if sb.Len() > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(body)
	} else if sb.Len() == 0 {
		sb.WriteString(fmt.Sprintf("✅ 执行完成（无文本输出，耗时 %s）", res.Duration.Round(time.Second)))
	}

	if res.Truncated {
		sb.WriteString("\n\n[提示：输出超过 2 MiB 上限，已截断]")
	}

	return sb.String()
}

func (b *Bot) helpText() string {
	return fmt.Sprintf(
		"bot-agy — 本地 Antigravity CLI 远程桥接\n\n"+
			"直接发送文字、图片或文件即可连续多轮对话（锁定目录执行：%s）\n"+
			"• /new    — 清空上下文，开启全新对话（别名 /clear）\n"+
			"• /status — 查看当前状态、对话轮数与工作目录\n"+
			"• /cancel — 终止正在运行的任务\n"+
			"• /help   — 显示本帮助",
		b.runner.CommandSummary(),
	)
}

func (b *Bot) statusText() string {
	st := b.runner.Status()
	state := "空闲 (Idle)"
	if st.Running {
		state = fmt.Sprintf("运行中 (Running, %s)", st.Elapsed.Round(time.Second))
	}
	session := "全新对话（发送消息后自动进入多轮上下文）"
	if st.TurnCount > 0 {
		session = fmt.Sprintf("连续对话中（已聊 %d 轮，发 /new 可清空上下文）", st.TurnCount)
	}
	return fmt.Sprintf(
		"状态: %s\n对话: %s\n工作目录: %s\n命令: %s",
		state,
		session,
		b.runner.WorkspaceDir(),
		b.runner.CommandSummary(),
	)
}

func (b *Bot) sendPlain(chatID int64, replyToID int, text string) int {
	if b.api == nil || text == "" {
		return 0
	}
	m := tgbotapi.NewMessage(chatID, text)
	if replyToID != 0 {
		m.ReplyToMessageID = replyToID
	}
	sent, err := b.api.Send(m)
	if err != nil {
		log.Printf("[Telegram] Failed to send message: %v", err)
		return 0
	}
	return sent.MessageID
}

func (b *Bot) deleteMessage(chatID int64, messageID int) {
	if b.api == nil || messageID == 0 {
		return
	}
	if _, err := b.api.Request(tgbotapi.NewDeleteMessage(chatID, messageID)); err != nil {
		log.Printf("[Telegram] Failed to delete status message %d: %v", messageID, err)
	}
}
