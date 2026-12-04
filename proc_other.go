//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// hideWindow puts the helper in its own process group so cancelling kills its children too
// (the packaged yt-dlp re-launches itself as a child process).
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}

// alert shows a desktop notification if notify-send exists (launched from the menu there is no terminal).
func alert(msg string) {
	if p, err := exec.LookPath("notify-send"); err == nil {
		exec.Command(p, "-i", "dialog-error", "Godownloader", msg).Run()
	}
}
