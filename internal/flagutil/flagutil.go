// Package flagutil provides helpers around the standard flag package.
package flagutil

import (
	"flag"
	"strings"
)

// Parse parses flags defined on fs from args, allowing flags to appear before
// or after positional arguments. It returns the positional arguments.
// Arguments after "--" are always treated as positional.
func Parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var flagArgs, positional []string

	for i := 0; i < len(args); i++ {
		arg := args[i]

		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}

		if len(arg) < 2 || arg[0] != '-' {
			positional = append(positional, arg)
			continue
		}

		flagArgs = append(flagArgs, arg)

		name := arg[1:]
		if strings.HasPrefix(name, "-") {
			name = name[1:]
		}
		if strings.Contains(name, "=") {
			continue
		}

		f := fs.Lookup(name)
		if f == nil {
			// Leave unknown flags for fs.Parse to report.
			continue
		}

		if boolFlag, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && boolFlag.IsBoolFlag() {
			continue
		}

		if i+1 < len(args) {
			i++
			flagArgs = append(flagArgs, args[i])
		}
	}

	if err := fs.Parse(flagArgs); err != nil {
		return nil, err
	}

	return positional, nil
}
