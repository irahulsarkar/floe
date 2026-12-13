package floe

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"sync"

	"floe/internal/proc"
)

// Command describes a child process.
type Command struct {
	Path string
	Args []string
	Dir  string
	Env  []string // added to this process's environment
	// OnOutput receives each line the child writes, stream being "stdout" or "stderr".
	OnOutput func(stream, line string)
}

// Process is a child the application supervises. It and its own children are ended when the application ends.
type Process struct {
	PID  int
	tree *proc.Tree
	done chan struct{}
	err  error
}

// Start runs a child process.
func (a *App) Start(c Command) (*Process, error) {
	cmd := exec.Command(c.Path, c.Args...)
	cmd.Dir = c.Dir
	cmd.Env = append(os.Environ(), c.Env...)
	var readers sync.WaitGroup
	var pipes []struct {
		name string
		r    io.Reader
	}
	if c.OnOutput != nil {
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		stderr, err := cmd.StderrPipe()
		if err != nil {
			return nil, err
		}
		pipes = append(pipes, struct {
			name string
			r    io.Reader
		}{"stdout", stdout}, struct {
			name string
			r    io.Reader
		}{"stderr", stderr})
	}
	tree, err := proc.Start(cmd)
	if err != nil {
		return nil, err
	}
	p := &Process{PID: cmd.Process.Pid, tree: tree, done: make(chan struct{})}
	a.mu.Lock()
	if a.processes == nil {
		a.processes = map[*Process]struct{}{}
	}
	a.processes[p] = struct{}{}
	a.mu.Unlock()
	for _, pipe := range pipes {
		readers.Add(1)
		go func() {
			defer readers.Done()
			s := bufio.NewScanner(pipe.r)
			s.Buffer(nil, 1<<20)
			for s.Scan() {
				c.OnOutput(pipe.name, s.Text())
			}
			// A line too long to scan must not leave the child blocked on a full pipe.
			_, _ = io.Copy(io.Discard, pipe.r)
		}()
	}
	go func() {
		readers.Wait() // Wait closes the pipes
		p.err = cmd.Wait()
		tree.Release()
		a.mu.Lock()
		delete(a.processes, p)
		a.mu.Unlock()
		close(p.done)
	}()
	return p, nil
}

// Wait blocks until the process has ended.
func (p *Process) Wait() error { <-p.done; return p.err }

// Done is closed when the process has ended.
func (p *Process) Done() <-chan struct{} { return p.done }

// Stop ends the process and everything it started.
func (p *Process) Stop() { p.tree.Kill() }

func (a *App) stopProcesses() {
	a.mu.Lock()
	list := make([]*Process, 0, len(a.processes))
	for p := range a.processes {
		list = append(list, p)
	}
	a.mu.Unlock()
	for _, p := range list {
		p.Stop()
		<-p.done
	}
}
