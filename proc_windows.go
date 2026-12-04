package main

import (
	"os/exec"
	"strconv"
	"syscall"
	"unsafe"
)

// hideWindow stops each yt-dlp/ffmpeg run from flashing a console window (the app is a GUI program),
// and makes cancelling kill the whole process tree (the packaged yt-dlp re-launches itself as a child).
func hideWindow(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	cmd.Cancel = func() error {
		kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
		if err := kill.Run(); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}

// alert shows a message box: the GUI build has no console to print errors to.
func alert(msg string) {
	title, _ := syscall.UTF16PtrFromString("Godownloader")
	text, _ := syscall.UTF16PtrFromString(msg)
	const mbIconError = 0x10
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), mbIconError)
}
