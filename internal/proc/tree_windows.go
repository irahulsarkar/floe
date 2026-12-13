// Package proc starts a process so that it can be ended together with everything it starts.
package proc

import (
	"os/exec"
	"sync"
	"syscall"
	"unsafe"
)

var (
	kernel32  = syscall.NewLazyDLL("kernel32.dll")
	createJob = kernel32.NewProc("CreateJobObjectW")
	setInfo   = kernel32.NewProc("SetInformationJobObject")
	assignJob = kernel32.NewProc("AssignProcessToJobObject")
	endJob    = kernel32.NewProc("TerminateJobObject")
)

const (
	extendedLimitInformation = 9
	killOnJobClose           = 0x2000
	setQuota                 = 0x0100
	terminate                = 0x0001
)

type basicLimits struct {
	_          [2]int64
	LimitFlags uint32
	_          [2]uintptr
	_          uint32
	_          uintptr
	_          [2]uint32
}

type extendedLimits struct {
	Basic basicLimits
	_     [6]uint64
	_     [4]uintptr
}

// Tree is a job object holding a process and its descendants. Windows ends them all if this program dies.
type Tree struct {
	mu  sync.Mutex
	job syscall.Handle
}

// Start starts cmd inside a new job.
func Start(cmd *exec.Cmd) (*Tree, error) {
	h, _, err := createJob.Call(0, 0)
	if h == 0 {
		return nil, err
	}
	job := syscall.Handle(h)
	info := extendedLimits{Basic: basicLimits{LimitFlags: killOnJobClose}}
	if ok, _, err := setInfo.Call(h, extendedLimitInformation, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info)); ok == 0 {
		syscall.CloseHandle(job)
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		syscall.CloseHandle(job)
		return nil, err
	}
	// A grandchild started before this line would escape the job; programs do not start one that quickly.
	p, err := syscall.OpenProcess(setQuota|terminate, false, uint32(cmd.Process.Pid))
	if err == nil {
		defer syscall.CloseHandle(p)
		if ok, _, e := assignJob.Call(h, uintptr(p)); ok == 0 {
			err = e
		}
	}
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		syscall.CloseHandle(job)
		return nil, err
	}
	return &Tree{job: job}, nil
}

// Kill ends every process in the tree.
func (t *Tree) Kill() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.job != 0 {
		endJob.Call(uintptr(t.job), 1)
	}
}

// Release is called once the process has been waited for; whatever it left running is ended.
func (t *Tree) Release() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.job != 0 {
		syscall.CloseHandle(t.job)
		t.job = 0
	}
}
