//go:build windows

package main

import (
	_ "embed"
	goruntime "runtime"

	"github.com/energye/systray"
)

//go:embed assets/icon.ico
var trayIcon []byte

func startTray(onQuit func()) {
	go func() {
		goruntime.LockOSThread()
		systray.Run(func() {
			systray.SetIcon(trayIcon)
			systray.SetTitle("bot-agy")
			systray.SetTooltip("bot-agy — Antigravity CLI Telegram Bridge")

			mQuit := systray.AddMenuItem("退出 / Quit", "Stop bot-agy and exit")
			mQuit.Click(func() {
				if onQuit != nil {
					onQuit()
				}
			})
		}, func() {})
	}()
}

func stopTray() {
	systray.Quit()
}
