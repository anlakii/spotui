//go:build unix

package soloist

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// setProcAttr puts the daemon in its own process group so terminal
// signals aimed at spotui (e.g. ^C in cooked mode) don't kill playback
// before Stop can shut it down gracefully.
func setProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func interruptProcess(p *os.Process) error {
	return p.Signal(syscall.SIGTERM)
}

// processAlive uses signal 0; EPERM means the process exists but belongs
// to someone else.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
