package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Exercise LinkInfo against a real file made by Windows Script Host. Only the
// test creates a shortcut. The scanner never invokes the shell to read one.
func TestWindowsShortcut(t *testing.T) {
	p, _, _ := project(t, false)
	link := filepath.Join(p.Extra, "image.lnk")
	target := filepath.Join(p.From, "image.png")
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `
 $ErrorActionPreference = 'Stop'
 $shell = New-Object -ComObject WScript.Shell
 $link = $shell.CreateShortcut($env:MOVESAFE_TEST_LINK)
 $link.TargetPath = $env:MOVESAFE_TEST_TARGET
 $link.Save()`)
	cmd.Env = append(os.Environ(), "MOVESAFE_TEST_LINK="+link, "MOVESAFE_TEST_TARGET="+target)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("%v %s", e, out)
	}
	r := runScan(t, p)
	if len(r.Hits) != 1 || r.Hits[0].Kind != "shortcut" || !same(r.Hits[0].Path, target) || !same(r.Hits[0].Proposed, filepath.Join(p.To, "image.png")) || r.Hits[0].Fix {
		t.Fatalf("%+v", r)
	}
}
