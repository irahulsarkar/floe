package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"text/template"
)

//go:embed all:template
var templates embed.FS

// unoSDK is the Uno.Sdk version new applications use.
const unoSDK = "7.0.22"

var validName = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)

type scaffold struct {
	Name, Lower, UnoSDK, FloeFromBackend, FloeFromFrontend string
}

// frameworkDir finds the floe repository new applications refer to.
func frameworkDir() (string, error) {
	var tries []string
	if home := os.Getenv("FLOE_HOME"); home != "" {
		tries = append(tries, home)
	}
	if _, file, _, ok := runtime.Caller(0); ok {
		tries = append(tries, filepath.Join(filepath.Dir(file), "..", ".."))
	}
	for _, dir := range tries {
		if _, err := os.Stat(filepath.Join(dir, "dotnet", "Floe.Runtime", "Floe.Runtime.csproj")); err == nil {
			return filepath.Abs(dir)
		}
	}
	return "", errors.New("cannot find the floe repository: set FLOE_HOME to it")
}

func relative(from, to string) string {
	rel, err := filepath.Rel(from, to)
	if err != nil { // another drive
		return filepath.ToSlash(to)
	}
	return filepath.ToSlash(rel)
}

func cmdInit(args []string) error {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	dir := flags.String("dir", "", "where to create it (default ./<name>)")
	var name string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		name, args = args[0], args[1:]
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if !validName.MatchString(name) || name == "Floe" || name == "Backend" {
		return fmt.Errorf("give a name in PascalCase, such as Inventory (got %q)", name)
	}
	target := *dir
	if target == "" {
		target = name
	}
	target, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	if entries, err := os.ReadDir(target); err == nil && len(entries) > 0 {
		return fmt.Errorf("%s is not empty", target)
	}
	framework, err := frameworkDir()
	if err != nil {
		return err
	}
	data := scaffold{
		Name: name, Lower: strings.ToLower(name), UnoSDK: unoSDK,
		FloeFromBackend:  relative(filepath.Join(target, "backend"), framework),
		FloeFromFrontend: relative(filepath.Join(target, "frontend"), framework),
	}
	err = fs.WalkDir(templates, "template", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		source, err := templates.ReadFile(path)
		if err != nil {
			return err
		}
		out := strings.TrimSuffix(strings.TrimPrefix(path, "template/"), ".tmpl")
		out = strings.ReplaceAll(out, "APPNAME", name)
		out = filepath.Join(target, filepath.FromSlash(out))
		t, err := template.New(path).Delims("[[", "]]").Parse(string(source))
		if err != nil {
			return err
		}
		var b strings.Builder
		if err := t.Execute(&b, data); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		return os.WriteFile(out, []byte(b.String()), 0o644)
	})
	if err != nil {
		return err
	}
	if err := generate(target); err != nil {
		return err
	}
	fmt.Printf("Created %s\n\n  cd %s\n  floe dev\n", target, target)
	return nil
}
