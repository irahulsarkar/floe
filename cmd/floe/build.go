package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	windowsFramework = "net10.0-windows10.0.26100" // real WinUI 3
	desktopFramework = "net10.0-desktop"           // the same XAML drawn by Uno's Skia renderer: Windows, macOS, Linux
)

// config is floe.json.
type config struct {
	Name    string `json:"name"`
	ID      string `json:"id"`
	Version string `json:"version"`
}

func loadConfig(dir string) (config, error) {
	var c config
	raw, err := os.ReadFile(filepath.Join(dir, "floe.json"))
	if err != nil {
		return c, errors.New("no floe.json here: run this inside an application made by `floe init`")
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return c, fmt.Errorf("floe.json: %w", err)
	}
	if !validName.MatchString(c.Name) {
		return c, fmt.Errorf("floe.json: name must be in PascalCase, got %q", c.Name)
	}
	return c, nil
}

func run(dir string, env []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
	cmd.Env = append(os.Environ(), env...)
	fmt.Println(">", name, strings.Join(args, " "))
	return cmd.Run()
}

func generate(dir string) error {
	c, err := loadConfig(dir)
	if err != nil {
		return err
	}
	out, err := filepath.Abs(filepath.Join(dir, "frontend", "Generated", "Backend.g.cs"))
	if err != nil {
		return err
	}
	return run(filepath.Join(dir, "backend"), []string{"FLOE_GENERATE=" + out, "FLOE_NAMESPACE=" + c.Name + ".Services"}, "go", "run", ".")
}

func cmdGenerate([]string) error { return generate(".") }

var targets = map[string][2]string{
	"win-x64": {"windows", "amd64"}, "win-arm64": {"windows", "arm64"},
	"linux-x64": {"linux", "amd64"}, "linux-arm64": {"linux", "arm64"},
	"osx-x64": {"darwin", "amd64"}, "osx-arm64": {"darwin", "arm64"},
}

func hostTarget() string {
	os := map[string]string{"windows": "win", "linux": "linux", "darwin": "osx"}[runtime.GOOS]
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[runtime.GOARCH]
	return os + "-" + arch
}

// buildBackend compiles the Go program into outDir for the target. Pure Go cross-compiles from any system.
func buildBackend(dir, target, outDir string, release bool, extra ...string) error {
	t := targets[target]
	name := "backend"
	if t[0] == "windows" {
		name += ".exe"
	}
	out, err := filepath.Abs(filepath.Join(outDir, name))
	if err != nil {
		return err
	}
	args := []string{"build", "-o", out}
	if release {
		args = append(args, "-trimpath", "-ldflags", "-s -w")
	}
	args = append(args, extra...)
	env := []string{"GOOS=" + t[0], "GOARCH=" + t[1]}
	if release {
		env = append(env, "CGO_ENABLED=0")
	}
	return run(filepath.Join(dir, "backend"), env, "go", append(args, ".")...)
}

func framework(target string, skia bool) string {
	if strings.HasPrefix(target, "win-") && !skia {
		return windowsFramework
	}
	return desktopFramework
}

func cmdBuild(args []string) error {
	flags := flag.NewFlagSet("build", flag.ContinueOnError)
	target := flags.String("target", hostTarget(), "what to build for")
	skia := flags.Bool("skia", false, "on Windows, use the cross-platform renderer instead of WinUI 3")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if _, ok := targets[*target]; !ok {
		return fmt.Errorf("unknown target %q", *target)
	}
	if strings.HasPrefix(*target, "win-") && !*skia && runtime.GOOS != "windows" {
		return errors.New("WinUI 3 can only be built on Windows: add -skia, or build on Windows")
	}
	c, err := loadConfig(".")
	if err != nil {
		return err
	}
	if err := generate("."); err != nil {
		return err
	}
	out, err := filepath.Abs(filepath.Join("dist", *target))
	if err != nil {
		return err
	}
	if err := os.RemoveAll(out); err != nil {
		return err
	}
	publish := out
	if strings.HasPrefix(*target, "osx-") {
		publish = filepath.Join(out, c.Name+".app", "Contents", "MacOS")
	}
	err = run("frontend", nil, "dotnet", "publish", c.Name+".csproj", "-c", "Release", "-f", framework(*target, *skia),
		"-r", *target, "--self-contained", "true", "-p:FloeSkipBackend=true", "-p:Version="+c.Version, "-o", publish)
	if err != nil {
		return err
	}
	if err := buildBackend(".", *target, filepath.Join(publish, "backend"), true); err != nil {
		return err
	}
	if strings.HasPrefix(*target, "osx-") {
		if err := writePlist(filepath.Join(out, c.Name+".app", "Contents", "Info.plist"), c); err != nil {
			return err
		}
	}
	fmt.Println("\nBuilt", out)
	if runtime.GOOS == "windows" && !strings.HasPrefix(*target, "win-") {
		fmt.Println("Windows cannot mark files executable: on the target run `chmod +x` on the program and on backend/backend (see docs/packaging.md).")
	}
	return nil
}

func writePlist(path string, c config) error {
	escape := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace
	return os.WriteFile(path, []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>`+escape(c.Name)+`</string>
  <key>CFBundleExecutable</key><string>`+escape(c.Name)+`</string>
  <key>CFBundleIdentifier</key><string>`+escape(c.ID)+`</string>
  <key>CFBundleShortVersionString</key><string>`+escape(c.Version)+`</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>NSHighResolutionCapable</key><true/>
</dict></plist>
`), 0o644)
}

func cmdDoctor([]string) error {
	ok := true
	check := func(label string, name string, args ...string) {
		out, err := exec.Command(name, args...).Output()
		if err != nil {
			ok = false
			fmt.Printf("  missing  %s\n", label)
			return
		}
		line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
		fmt.Printf("  ok       %-10s %s\n", label, line)
	}
	check("Go", "go", "version")
	check(".NET SDK", "dotnet", "--version")
	if dir, err := frameworkDir(); err != nil {
		ok = false
		fmt.Println("  missing  floe repository:", err)
	} else {
		fmt.Println("  ok       floe      ", dir)
	}
	if runtime.GOOS == "windows" {
		fmt.Println("\nThis computer can build WinUI 3 apps for Windows, and Skia apps for Windows, macOS and Linux.")
	} else {
		fmt.Println("\nThis computer can build Skia apps. WinUI 3 builds need Windows.")
	}
	if !ok {
		return errors.New("something is missing (see above)")
	}
	return nil
}
