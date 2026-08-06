package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// TestRunEInHelp verifies that a RunE-only command appears in help output and
// its own help shows a usage line. Regression for help.Runnable checking only
// c.Run != nil.
func TestRunEInHelp(t *testing.T) {
	root := &Command{Usage: "root", Run: func(ctx *Context, args []string) {}}
	root.AddCommand(&Command{
		Usage: "child",
		Short: "does a thing",
		RunE:  func(ctx *Context, args []string) error { return nil },
	})

	// Root help should list the child under Available Commands.
	var buf bytes.Buffer
	if err := (&CommandHelp{root}).WriteHelp(&buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "child") {
		t.Fatalf("RunE-only child missing from root help:\n%s", buf.String())
	}

	// Child's own help should show a Usage line (Runnable).
	buf.Reset()
	child := root.commands[0]
	if err := (&CommandHelp{child}).WriteHelp(&buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "Usage:") {
		t.Fatalf("RunE-only child help missing Usage line:\n%s", buf.String())
	}
}

// TestPersistentFlagsInHelp verifies that persistent flags appear in the help
// of a child command that inherits them.
func TestPersistentFlagsInHelp(t *testing.T) {
	root := &Command{Usage: "root", Run: func(ctx *Context, args []string) {}}
	root.PersistentFlags().StringVar(new(string), "endpoint", "", "server endpoint")

	child := &Command{
		Usage: "child",
		Run:   func(ctx *Context, args []string) {},
	}
	root.AddCommand(child)

	var buf bytes.Buffer
	if err := (&CommandHelp{child}).WriteHelp(&buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "endpoint") {
		t.Fatalf("inherited persistent flag missing from child help:\n%s", buf.String())
	}
}

// TestStringSliceReplacesDefault verifies that passing a flag value replaces
// the default, not appends to it.
func TestStringSliceReplacesDefault(t *testing.T) {
	var tags []string
	cmd := &Command{Usage: "test", Run: func(ctx *Context, args []string) {}}
	cmd.Flags().StringSliceVar(&tags, "tag", []string{"default"}, "tags")

	ctx := context.Background()
	if err := Execute(ctx, cmd, []string{"--tag", "a"}); err != nil {
		t.Fatal(err)
	}
	if len(tags) != 1 || tags[0] != "a" {
		t.Fatalf("expected [a], got %v", tags)
	}

	// Second flag value still appends within one invocation.
	tags = nil
	if err := Execute(ctx, cmd, []string{"--tag", "a", "--tag", "b"}); err != nil {
		t.Fatal(err)
	}
	if len(tags) != 2 || tags[0] != "a" || tags[1] != "b" {
		t.Fatalf("expected [a b], got %v", tags)
	}
}

// TestStringSliceCSVReplacesDefault verifies the same for the CSV variant.
func TestStringSliceCSVReplacesDefault(t *testing.T) {
	var tags []string
	cmd := &Command{Usage: "test", Run: func(ctx *Context, args []string) {}}
	cmd.Flags().StringSliceVarCSV(&tags, "tag", []string{"default"}, "tags")

	ctx := context.Background()
	if err := Execute(ctx, cmd, []string{"--tag", "a,b"}); err != nil {
		t.Fatal(err)
	}
	if len(tags) != 2 || tags[0] != "a" || tags[1] != "b" {
		t.Fatalf("expected [a b], got %v", tags)
	}
}

// TestRepeatedExecuteVersion verifies that calling Execute multiple times on a
// root with Version set does not panic from re-registering the "v" flag.
func TestRepeatedExecuteVersion(t *testing.T) {
	root := &Command{
		Version: "1.0",
		Usage:   "root",
		Run:     func(ctx *Context, args []string) {},
	}

	var buf bytes.Buffer
	ctx := ContextWithIO(context.Background(), nil, &buf, nil)
	for i := 0; i < 3; i++ {
		buf.Reset()
		if err := Execute(ctx, root, []string{"-v"}); err != nil {
			t.Fatalf("execute %d failed: %v", i, err)
		}
		if buf.String() != "1.0\n" {
			t.Fatalf("execute %d: expected version output, got %q", i, buf.String())
		}
	}
}

// TestRepeatedExecuteWithSubcommand verifies repeated Execute with subcommands
// and persistent flags does not panic.
func TestRepeatedExecuteWithSubcommand(t *testing.T) {
	var endpoint string
	root := &Command{Usage: "root", Run: func(ctx *Context, args []string) {}}
	root.PersistentFlags().StringVar(&endpoint, "endpoint", "", "server endpoint")

	root.AddCommand(&Command{
		Usage: "child",
		RunE:  func(ctx *Context, args []string) error { return nil },
	})

	ctx := context.Background()
	for i := 0; i < 3; i++ {
		endpoint = ""
		if err := Execute(ctx, root, []string{"--endpoint", "x", "child"}); err != nil {
			t.Fatalf("execute %d failed: %v", i, err)
		}
		if endpoint != "x" {
			t.Fatalf("execute %d: endpoint not set, got %q", i, endpoint)
		}
	}
}

// TestFlagStopsAtPositional verifies that stdlib flag.Parse semantics are
// honoured: flags must precede positional arguments. This documents the
// behavioral caveat rather than fixing it.
func TestFlagStopsAtPositional(t *testing.T) {
	var verbose bool
	cmd := &Command{Usage: "test", Run: func(ctx *Context, args []string) {}}
	cmd.Flags().BoolVar(&verbose, "v", false, "verbose")

	ctx := context.Background()
	// --v before positional → parsed
	if err := Execute(ctx, cmd, []string{"--v", "pos1"}); err != nil {
		t.Fatal(err)
	}
	if !verbose {
		t.Fatal("flag before positional not parsed")
	}

	// Positional before --v → flag NOT parsed (stdlib stops at first non-flag)
	verbose = false
	_ = Execute(ctx, cmd, []string{"pos1", "--v"})
	if verbose {
		t.Fatal("flag after positional was incorrectly parsed; stdlib flag.Parse should stop at first non-flag arg")
	}
}

// Ensure isBoolFlag recognises stdlib bool flags.
func TestIsBoolFlag(t *testing.T) {
	var b bool
	cmd := &Command{Usage: "test", Run: func(ctx *Context, args []string) {}}
	cmd.Flags().BoolVar(&b, "v", false, "verbose")
	f := cmd.Flags().Lookup("v")
	if f == nil {
		t.Fatal("flag not found")
	}
	if !isBoolFlag(f) {
		t.Fatal("stdlib bool flag not recognised as bool")
	}
}

// TestVersionFlagOnlyAlone verifies -v is honoured only as the sole argument,
// is not reachable from a subcommand, and does not leak into a later call.
func TestVersionFlagOnlyAlone(t *testing.T) {
	var ran bool
	root := &Command{
		Usage:   "root",
		Version: "1.0",
		Run:     func(ctx *Context, args []string) { ran = true },
	}
	root.AddCommand(&Command{
		Usage: "child",
		RunE:  func(ctx *Context, args []string) error { return nil },
	})

	var buf bytes.Buffer
	ctx := ContextWithIO(context.Background(), nil, &buf, &buf)

	if err := Execute(ctx, root, []string{"-v"}); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "1.0\n" {
		t.Fatalf("expected version output, got %q", buf.String())
	}
	if ran {
		t.Fatal("command ran despite -v")
	}

	// A later invocation without -v must not print the version.
	buf.Reset()
	ran = false
	if err := Execute(ctx, root, []string{}); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "" {
		t.Fatalf("version leaked into later invocation: %q", buf.String())
	}
	if !ran {
		t.Fatal("command did not run")
	}

	// Accompanied by other arguments, -v is not a version request.
	buf.Reset()
	ran = false
	if err := Execute(ctx, root, []string{"-v", "extra"}); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "" {
		t.Fatalf("version printed for non-alone -v: %q", buf.String())
	}
	if !ran {
		t.Fatal("command did not run for non-alone -v")
	}

	// Not reachable from a subcommand.
	buf.Reset()
	if err := Execute(ctx, root, []string{"child", "-v"}); err == nil {
		t.Fatal("expected -v on a subcommand to be undefined")
	}
}

// TestFlagsResetBetweenExecutes verifies Execute restores flags to their
// defaults, so repeated runs on one command tree see no stale values.
func TestFlagsResetBetweenExecutes(t *testing.T) {
	var (
		tags    []string
		csv     []string
		name    string
		verbose bool
	)
	cmd := &Command{Usage: "root", Run: func(ctx *Context, args []string) {}}
	cmd.Flags().StringSliceVar(&tags, "tag", []string{"def"}, "tags")
	cmd.Flags().StringSliceVarCSV(&csv, "csv", nil, "csv tags")
	cmd.Flags().StringVar(&name, "name", "anon", "name")
	cmd.Flags().BoolVar(&verbose, "verbose", false, "verbose")

	ctx := context.Background()
	args := []string{"--tag", "a", "--csv", "x,y", "--name", "bob", "--verbose"}
	if err := Execute(ctx, cmd, args); err != nil {
		t.Fatal(err)
	}
	if len(tags) != 1 || tags[0] != "a" {
		t.Fatalf("run1 tags = %v, want [a]", tags)
	}

	if err := Execute(ctx, cmd, []string{"--tag", "b"}); err != nil {
		t.Fatal(err)
	}
	if len(tags) != 1 || tags[0] != "b" {
		t.Fatalf("run2 tags = %v, want [b]", tags)
	}
	if len(csv) != 0 {
		t.Fatalf("run2 csv = %v, want empty", csv)
	}
	if name != "anon" {
		t.Fatalf("run2 name = %q, want anon", name)
	}
	if verbose {
		t.Fatal("run2 verbose still set from run1")
	}

	// Resetting restores the declared default rather than discarding it.
	if err := Execute(ctx, cmd, []string{}); err != nil {
		t.Fatal(err)
	}
	if len(tags) != 1 || tags[0] != "def" {
		t.Fatalf("run3 tags = %v, want [def]", tags)
	}
}

// TestPersistentFlagsResetBetweenExecutes verifies inherited flags are reset
// too, not just the dispatched command's own flags.
func TestPersistentFlagsResetBetweenExecutes(t *testing.T) {
	var endpoint string
	root := &Command{Usage: "root", Run: func(ctx *Context, args []string) {}}
	root.PersistentFlags().StringVar(&endpoint, "endpoint", "default", "endpoint")
	root.AddCommand(&Command{
		Usage: "child",
		RunE:  func(ctx *Context, args []string) error { return nil },
	})

	ctx := context.Background()
	if err := Execute(ctx, root, []string{"child", "--endpoint", "x"}); err != nil {
		t.Fatal(err)
	}
	if err := Execute(ctx, root, []string{"child"}); err != nil {
		t.Fatal(err)
	}
	if endpoint != "default" {
		t.Fatalf("endpoint = %q, want default", endpoint)
	}
}

// TestHelpUsageSurvivesRepeatedRender verifies rendering help twice does not
// wipe the usage strings of local flags.
func TestHelpUsageSurvivesRepeatedRender(t *testing.T) {
	root := &Command{Usage: "root", Run: func(ctx *Context, args []string) {}}
	root.Flags().StringVar(new(string), "config", "", "config path")
	root.PersistentFlags().StringVar(new(string), "endpoint", "", "server endpoint")

	var first, second bytes.Buffer
	if err := (&CommandHelp{root}).WriteHelp(&first); err != nil {
		t.Fatal(err)
	}
	if err := (&CommandHelp{root}).WriteHelp(&second); err != nil {
		t.Fatal(err)
	}
	if first.String() != second.String() {
		t.Fatalf("help unstable across renders:\nfirst:\n%s\nsecond:\n%s", first.String(), second.String())
	}
	if !strings.Contains(second.String(), "config path") {
		t.Fatalf("local flag usage wiped:\n%s", second.String())
	}
}

// TestHelpShortBoolFlagInline verifies a single-letter bool flag keeps its
// usage on the same line regardless of its position within the set.
func TestHelpShortBoolFlagInline(t *testing.T) {
	cmd := &Command{Usage: "root", Run: func(ctx *Context, args []string) {}}
	cmd.Flags().StringVar(new(string), "aaa", "", "sorts before d")
	cmd.Flags().BoolVar(new(bool), "d", false, "debug mode")

	out := (&CommandHelp{cmd}).LocalFlagUsages()
	if !strings.Contains(out, "  -d    debug mode") {
		t.Fatalf("short bool flag usage not inline:\n%q", out)
	}
	if !strings.Contains(out, "\n        sorts before d") {
		t.Fatalf("wrapped usage not indented to column 8:\n%q", out)
	}
}

// TestHelpNoSpuriousSliceDefault verifies an unset slice flag does not render
// a "(default [])" suffix.
func TestHelpNoSpuriousSliceDefault(t *testing.T) {
	cmd := &Command{Usage: "root", Run: func(ctx *Context, args []string) {}}
	cmd.Flags().StringSliceVar(new([]string), "tag", nil, "tags")

	out := (&CommandHelp{cmd}).LocalFlagUsages()
	if strings.Contains(out, "default") {
		t.Fatalf("spurious default rendered:\n%s", out)
	}
}
