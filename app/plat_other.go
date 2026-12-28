//go:build !windows

package main

import (
	"net"
	"os/exec"
)

// Enough to run the tests on another system; the window itself is Windows only.
func hidden(c *exec.Cmd) *exec.Cmd { return c }
func openFile(p string)            { exec.Command("open", p).Start() }
func showFile(p string)            { exec.Command("open", "-R", p).Start() }
func ffmpegName() string           { return "ffmpeg" }
func markWeb(p string)             {}
func freeSpace(string) int64       { return -1 }
func marked(p string) bool         { return true }
func sameUser(a, b net.Addr) bool  { return true }
func systemProxy() string          { return "" }
func killTree(c *exec.Cmd) error   { return c.Process.Kill() }
func autostart() bool              { return false }
func setAutostart(on bool) error   { return nil }
func systemLang() string           { return "yue" }
func showWindow()                  { exec.Command("open", home()).Start() }
func showExisting(show bool) bool  { return false }
func fail(s string)                { println(s) }
func runWindow(show bool)          { <-app.quit }
