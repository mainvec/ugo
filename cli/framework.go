package cli

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
)

// Initializer is a hook to allow units to customize the root Command.
type Initializer interface {
	InitializeCLI(root *Command)
}

type Preprocessor interface {
	PreprocessCLI(args []string) []string
}

// Runner is a unit that takes over the program entrypoint.
type Runner interface {
	Run(ctx context.Context) error
}

// Framework manages a root command, allowing Initializers
// to modify it, which by default runs a DefaultRunner.
type Framework struct {
	DefaultRunner Runner
	Initializers  []Initializer
	Preprocessors []Preprocessor
	Root          *Command
}

// Initialize sets up a Root command that simply runs the
// DefaultRunner, and also runs any Initializers.
func (f *Framework) Initialize() {
	f.Root = &Command{}
	for _, i := range f.Initializers {
		i.InitializeCLI(f.Root)
	}
}

// Run executes the root command with os.Args and STDIO.
func (f *Framework) Run(ctx context.Context) error {
	args := os.Args[1:]
	for _, p := range f.Preprocessors {
		args = p.PreprocessCLI(args)
	}
	return f.ExecuteWithIO(ctx, args, os.Stdout, os.Stderr)
}

// ExecuteWithIO executes the root command with the given arguments and output
// writers, bypassing os.Args and the process STDOUT/STDERR. Useful for tests
// and for embedding the framework in a host process.
func (f *Framework) ExecuteWithIO(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	return Execute(ContextWithIO(ctx, os.Stdin, stdout, stderr), f.Root, args)
}

// Execute takes a root Command plus arguments, finds the Command to run,
// parses flags, checks for expected arguments, and runs the Command.
// It also adds a version flag if the root Command has Version set.
func Execute(ctx context.Context, root *Command, args []string) error {
	var (
		stdout io.Writer = os.Stdout
		stderr io.Writer = os.Stderr
		ioctx  *Context
	)
	if c, ok := ctx.(*Context); ok {
		stdout = c
		stderr = c
		ioctx = c
	} else {
		ioctx = ContextWithIO(ctx, os.Stdin, stdout, stderr)
	}

	// The version flag is only honoured as the sole argument, so it is handled
	// before dispatch and never parsed. It is still registered on the root so
	// that help lists it.
	if root.Version != "" {
		if root.Flags().Lookup("v") == nil {
			root.Flags().Bool("v", false, "show version")
		}
		if len(args) == 1 && (args[0] == "-v" || args[0] == "--v") {
			fmt.Fprintln(stdout, root.Version)
			return nil
		}
	}

	// Traverse the argument stream flag-aware so that subcommand names can be
	// located wherever they appear relative to flags, then parse the remaining
	// stream with the found command's effective flag set (its own flags plus
	// inherited persistent flags).
	cmd, rest := findCommand(root, args)
	resetFlags(cmd)
	f := mergedFlags(cmd)
	if err := f.Parse(rest); err != nil {
		if err == flag.ErrHelp {
			return (&CommandHelp{cmd}).WriteHelp(stderr)
		}
		return err
	}

	if cmd.Args != nil {
		if err := cmd.Args(cmd, f.Args()); err != nil {
			return err
		}
	}

	if cmd.RunE != nil {
		return cmd.RunE(ioctx, f.Args())
	}
	if cmd.Run == nil {
		(&CommandHelp{cmd}).WriteHelp(stderr)
		return nil
	}

	cmd.Run(ioctx, f.Args())
	return nil
}

// findCommand walks the argument stream from the root, skipping flags (and
// their values) so that subcommand names can be located wherever they appear
// relative to flags. It returns the deepest matching command and the remaining
// argument stream with the subcommand-name tokens removed, in original order,
// so a single parse with the found command's effective flag set handles flags
// given before or after the subcommand name. Flag values are skipped
// conservatively: an argument that does not start with '-' is treated as a
// flag value only when a preceding flag exists that is known not to be
// boolean.
//
// Note: the subsequent flag.Parse still follows stdlib semantics and stops at
// the first non-flag argument. That means flags must precede positional
// arguments: `root child pos1 --endpoint x` will leave endpoint empty and
// treat "--endpoint" and "x" as positionals.
func findCommand(root *Command, args []string) (*Command, []string) {
	cmd := root
	rest := make([]string, 0, len(args))
	// Preceding flag names encountered while walking; used to tell whether a
	// non-flag argument is a flag value (skip) or a subcommand name (match).
	var prevFlag *flag.Flag
	prevIsBool := false

	// Cache the effective flag set for the current command; rebuild only when
	// the command changes (descent into a subcommand).
	currentSet := mergedFlags(cmd)
	lookup := func(name string) *flag.Flag {
		return currentSet.Lookup(name)
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			// Everything after "--" is positional; no more subcommand names.
			rest = append(rest, args[i:]...)
			return cmd, rest
		case strings.HasPrefix(arg, "--"):
			name := arg[2:]
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				name = name[:eq]
			}
			if f := lookup(name); f != nil {
				prevFlag = f
				prevIsBool = isBoolFlag(f)
			} else {
				prevFlag = nil
			}
			rest = append(rest, arg)
		case strings.HasPrefix(arg, "-") && len(arg) > 1:
			name := arg[1:]
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				name = name[:eq]
			}
			if f := lookup(name); f != nil {
				prevFlag = f
				prevIsBool = isBoolFlag(f)
			} else {
				prevFlag = nil
			}
			rest = append(rest, arg)
		default:
			// Non-flag argument.
			if prevFlag != nil && !prevIsBool {
				// Value of the preceding flag; keep it in the stream.
				rest = append(rest, arg)
				prevFlag = nil
				continue
			}
			prevFlag = nil
			if sub := cmd.findSub(arg); sub != nil {
				cmd = sub
				currentSet = mergedFlags(cmd)
				continue
			}
			// First positional argument; nothing after it is a command name.
			rest = append(rest, args[i:]...)
			return cmd, rest
		}
	}
	return cmd, rest
}

// isBoolFlag reports whether f is a boolean flag (which takes no value, so the
// next argument can still be a subcommand name).
func isBoolFlag(f *flag.Flag) bool {
	bf, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && bf.IsBoolFlag()
}

// mergedFlags returns the effective flag set for a command: its own local
// flags, overlaid with its persistent flags and those of every ancestor.
// Flags declared closer to the command override same-named inherited ones.
func mergedFlags(cmd *Command) *FlagSet {
	merged := flag.NewFlagSet(cmd.Name(), flag.ContinueOnError)
	var null bytes.Buffer
	merged.SetOutput(&null)
	if cmd.flags != nil {
		cmd.flags.VisitAll(func(f *flag.Flag) {
			merged.Var(f.Value, f.Name, f.Usage)
		})
	}
	inherited := cmd.InheritedFlags()
	inherited.VisitAll(func(f *flag.Flag) {
		if merged.Lookup(f.Name) == nil {
			merged.Var(f.Value, f.Name, f.Usage)
		}
	})
	return &FlagSet{*merged}
}

// resetFlags restores every flag in scope for cmd to its default. The stdlib
// flag package never clears values, so without this a second Execute on the
// same command tree would observe what the first one parsed.
func resetFlags(cmd *Command) {
	if cmd.flags != nil {
		cmd.flags.VisitAll(resetFlag)
	}
	for c := cmd; c != nil; c = c.parent {
		if c.persistentFlags != nil {
			c.persistentFlags.VisitAll(resetFlag)
		}
	}
}

func resetFlag(f *flag.Flag) {
	// DefValue does not round-trip through Set for aggregate types, so those
	// restore themselves.
	if r, ok := f.Value.(interface{ Reset() }); ok {
		r.Reset()
		return
	}
	_ = f.Value.Set(f.DefValue)
}

// Export wraps a function as a command.
func Export(fn interface{}, use string) *Command {
	rv := reflect.ValueOf(fn)
	t := rv.Type()
	if t.Kind() != reflect.Func {
		panic("can only export funcs")
	}
	return &Command{
		Usage: use,
		Args:  ExactArgs(t.NumIn()),
		Run: func(ctx *Context, args []string) {
			var in []reflect.Value
			for n := 0; n < t.NumIn(); n++ {
				switch t.In(n).Kind() {
				case reflect.String:
					in = append(in, reflect.ValueOf(args[n]))
				case reflect.Int:
					arg, err := strconv.Atoi(args[n])
					if err != nil {
						panic(err)
					}
					in = append(in, reflect.ValueOf(arg))
				default:
					panic("argument kind not supported: " + t.In(n).Kind().String())
				}
			}
			rv.Call(in)
		},
	}
}
