// Command floe creates, generates, runs and packages floe applications. See docs/cli.md.
package main

import (
	"fmt"
	"os"
)

const usage = `floe: Go backends with native C# user interfaces

  floe init <Name> [-dir path]     create a new application
  floe generate                    write the C# client from the Go services
  floe dev [-skia] [-debug] [-trace]
                                   run, reloading as files change
  floe build [-target rid] [-skia]
                                   package into dist/<rid>
  floe doctor                      check what this computer can build

Targets: win-x64 win-arm64 linux-x64 linux-arm64 osx-x64 osx-arm64
`

func main() {
	if len(os.Args) < 2 {
		fmt.Print(usage)
		os.Exit(2)
	}
	commands := map[string]func([]string) error{
		"init": cmdInit, "generate": cmdGenerate, "dev": cmdDev, "build": cmdBuild, "doctor": cmdDoctor,
	}
	run, ok := commands[os.Args[1]]
	if !ok {
		fmt.Print(usage)
		os.Exit(2)
	}
	if err := run(os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "floe:", err)
		os.Exit(1)
	}
}
