//go:build !windows

package main

func startTray(onQuit func()) {}

func stopTray() {}
