//go:build !unix && !windows

package soloist

import (
	"os"
	"os/exec"
)

func setProcAttr(cmd *exec.Cmd) {}

func interruptProcess(p *os.Process) error { return p.Signal(os.Interrupt) }

// processAlive cannot be determined portably here; assume not running.
func processAlive(pid int) bool { return false }
