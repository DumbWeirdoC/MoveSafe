//go:build !windows

package main

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

func linked(i os.FileInfo) bool { return i.Mode()&os.ModeSymlink != 0 }
func pick() (string, error) {
	cmd := exec.Command("zenity", "--file-selection", "--directory")
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("osascript", "-e", "POSIX path of (choose folder)")
	}
	b, e := cmd.Output()
	return strings.TrimSpace(string(b)), e
}
func launch(url string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", url).Start()
	}
	return exec.Command("xdg-open", url).Start()
}
