package main

import (
	"bytes"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"floe/internal/proc"
)

type devOptions struct {
	skia, debug, trace bool
}

// session is one `floe dev` run.
type session struct {
	devOptions
	config  config
	current string // the file that names the latest backend; the UI watches it
	builds  int
}

func cmdDev(args []string) error {
	var o devOptions
	flags := flag.NewFlagSet("dev", flag.ContinueOnError)
	flags.BoolVar(&o.skia, "skia", false, "on Windows, run the cross-platform renderer instead of WinUI 3")
	flags.BoolVar(&o.debug, "debug", false, "build the backend for a debugger (no optimisation)")
	flags.BoolVar(&o.trace, "trace", false, "log every message the backend receives")
	if err := flags.Parse(args); err != nil {
		return err
	}
	c, err := loadConfig(".")
	if err != nil {
		return err
	}
	work, err := filepath.Abs(filepath.Join(".floe", "dev"))
	if err != nil {
		return err
	}
	if err := os.RemoveAll(work); err != nil {
		return fmt.Errorf("%w (is another `floe dev` running?)", err)
	}
	if err := os.MkdirAll(work, 0o755); err != nil {
		return err
	}
	s := &session{devOptions: o, config: c, current: filepath.Join(work, "current")}
	return s.run()
}

// generated reads the bindings, to tell whether a change in Go also changed what the UI compiles against.
func (s *session) generated() []byte {
	var all []byte
	b, _ := os.ReadFile(filepath.Join("frontend", "Generated", "Backend.g.cs"))
	return append(all, b...)
}

func (s *session) buildBackend() error {
	s.builds++
	// A running program cannot be overwritten on Windows, so each build gets its own folder.
	out := filepath.Join(filepath.Dir(s.current), fmt.Sprint(s.builds))
	var extra []string
	if s.debug {
		extra = []string{"-gcflags=all=-N -l"}
	}
	if err := buildBackend(".", hostTarget(), out, false, extra...); err != nil {
		return err
	}
	name := "backend"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path, err := filepath.Abs(filepath.Join(out, name))
	if err != nil {
		return err
	}
	// Renamed into place so the UI never reads half a path.
	if err := os.WriteFile(s.current+".tmp", []byte(path), 0o644); err != nil {
		return err
	}
	return os.Rename(s.current+".tmp", s.current)
}

type app struct {
	tree *proc.Tree
	done chan error
}

func (s *session) launch() (*app, error) {
	env := []string{"FLOE_DEV_CURRENT=" + s.current}
	if s.trace {
		env = append(env, "FLOE_TRACE=1")
	}
	project := s.config.Name + ".csproj"
	target := framework(hostTarget(), s.skia)
	if err := run("frontend", nil, "dotnet", "build", project, "-f", target, "-p:FloeSkipBackend=true"); err != nil {
		return nil, err
	}
	cmd := exec.Command("dotnet", "run", "--no-build", "--project", project, "-f", target)
	cmd.Dir = "frontend"
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), env...)
	tree, err := proc.Start(cmd)
	if err != nil {
		return nil, err
	}
	a := &app{tree: tree, done: make(chan error, 1)}
	go func() {
		err := cmd.Wait()
		tree.Release()
		a.done <- err
	}()
	return a, nil
}

func (a *app) stop() {
	a.tree.Kill()
	<-a.done
}

func (s *session) run() error {
	if err := generate("."); err != nil {
		return err
	}
	if err := s.buildBackend(); err != nil {
		return err
	}
	backendSeen, uiSeen := snapshot("backend"), snapshot("frontend")
	running, err := s.launch()
	if err != nil {
		return err
	}
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)
	fmt.Println("\nWatching. Go changes swap the backend in the running window; UI changes restart it. Ctrl+C stops.")

	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	var done = running.done
	for {
		select {
		case <-interrupt:
			if done != nil {
				running.stop()
			}
			return nil
		case err := <-done:
			return err
		case <-tick.C:
		}
		backendNow, uiNow := snapshot("backend"), snapshot("frontend")
		backendChanged, uiChanged := backendNow != backendSeen, uiNow != uiSeen
		if !backendChanged && !uiChanged {
			continue
		}
		backendSeen, uiSeen = backendNow, uiNow
		if backendChanged {
			before := s.generated()
			// A mistake in the code leaves the running application as it is.
			if err := generate("."); err != nil {
				fmt.Println("floe:", err)
				continue
			}
			if err := s.buildBackend(); err != nil {
				fmt.Println("floe:", err)
				continue
			}
			if !bytes.Equal(before, s.generated()) {
				fmt.Println("floe: the services changed, restarting the UI")
				uiChanged = true
			} else if !uiChanged {
				fmt.Println("floe: backend reloaded")
			}
		}
		if uiChanged {
			if done != nil {
				running.stop()
				done = nil
			}
			next, err := s.launch()
			if err != nil {
				fmt.Println("floe:", err, "(fix it and save again)")
				continue
			}
			running, done = next, next.done
		}
	}
}

// snapshot changes whenever a source file under dir does.
func snapshot(dir string) string {
	var b strings.Builder
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case "bin", "obj", "Generated", ".vs":
				return fs.SkipDir
			}
			return nil
		}
		switch filepath.Ext(path) {
		case ".go", ".mod", ".cs", ".xaml", ".csproj", ".sql", ".html", ".json":
			if info, err := d.Info(); err == nil {
				fmt.Fprintln(&b, path, info.Size(), info.ModTime().UnixNano())
			}
		}
		return nil
	})
	return b.String()
}
