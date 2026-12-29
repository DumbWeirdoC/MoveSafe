package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func linked(i os.FileInfo) bool {
	d, ok := i.Sys().(*syscall.Win32FileAttributeData)
	return !ok || d.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
func pick() (string, error) {
	exe := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.Command(exe, "-NoProfile", "-NonInteractive", "-STA", "-Command", `
 $ErrorActionPreference='Stop'
 Add-Type -AssemblyName System.Windows.Forms
 $dlg=New-Object Windows.Forms.FolderBrowserDialog
 $dlg.ShowNewFolderButton=$false
 $owner=New-Object Windows.Forms.Form
 $owner.TopMost=$true
 if($dlg.ShowDialog($owner) -eq 'OK'){
   [Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
   [Console]::Write($dlg.SelectedPath)
 }
 $owner.Dispose()
 $dlg.Dispose()`)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, e := cmd.Output()
	return strings.TrimSpace(string(b)), e
}
func launch(url string) error {
	return exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "rundll32.exe"), "url.dll,FileProtocolHandler", url).Start()
}
