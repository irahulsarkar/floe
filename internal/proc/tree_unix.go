//go:build !windows

// Package proc starts a process so that it can be ended together with everything it starts.
package proc

import (
	"os/exec"
	"sync"
	"syscall"
)

// Tree is a process group.
type Tree struct {
	mu   sync.Mutex
	pgid int
}

// Start starts cmd as the leader of a new process group.
func Start(cmd *exec.Cmd) (*Tree, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &Tree{pgid: cmd.Process.Pid}, nil
}

// Kill ends every process in the group.
func (t *Tree) Kill() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.pgid != 0 {
		_ = syscall.Kill(-t.pgid, syscall.SIGKILL)
	}
}

// Release is called once the process has been waited for; whatever it left running is ended.
func (t *Tree) Release() {
	t.Kill()
	t.mu.Lock()
	t.pgid = 0
	t.mu.Unlock()
}
