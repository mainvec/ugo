package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
)

// TestPersistentFlags verifies U1: a flag declared on a parent command is
// inherited by nested child commands and parsed when the child is dispatched.
func TestPersistentFlags(t *testing.T) {
	var got string

	root := &Command{
		Usage: "root",
		Run:   func(ctx *Context, args []string) {},
	}
	root.PersistentFlags().StringVar(&got, "endpoint", "", "server endpoint")

	child := &Command{
		Usage: "child",
		Run: func(ctx *Context, args []string) {
			fmt.Fprint(ctx, got)
		},
	}
	root.AddCommand(child)

	// A persistent flag may be given after the subcommand...
	var buf bytes.Buffer
	ctx := ContextWithIO(context.Background(), nil, &buf, nil)
	if err := Execute(ctx, root, []string{"child", "--endpoint", "10.0.0.1:8080"}); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "10.0.0.1:8080" {
		t.Fatalf("child did not see inherited flag, got %q", buf.String())
	}

	// ...or before it.
	buf.Reset()
	if err := Execute(ctx, root, []string{"--endpoint", "10.0.0.1:8080", "child"}); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "10.0.0.1:8080" {
		t.Fatalf("child did not see inherited flag given before subcommand, got %q", buf.String())
	}
}

// TestPersistentFlagsNested verifies inheritance reaches deeper than one level.
func TestPersistentFlagsNested(t *testing.T) {
	var endpoint string

	root := &Command{Usage: "root", Run: func(ctx *Context, args []string) {}}
	root.PersistentFlags().StringVar(&endpoint, "endpoint", "", "server endpoint")

	group := &Command{Usage: "group", Run: func(ctx *Context, args []string) {}}
	leaf := &Command{
		Usage: "leaf",
		Run: func(ctx *Context, args []string) {
			fmt.Fprint(ctx, endpoint)
		},
	}
	group.AddCommand(leaf)
	root.AddCommand(group)

	var buf bytes.Buffer
	ctx := ContextWithIO(context.Background(), nil, &buf, nil)
	if err := Execute(ctx, root, []string{"group", "leaf", "--endpoint", "x"}); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "x" {
		t.Fatalf("deep child did not see inherited flag, got %q", buf.String())
	}
}

// TestPersistentFlagChildOverride verifies a child can declare a flag with
// the same name as an inherited one; the child's own declaration wins.
func TestPersistentFlagChildOverride(t *testing.T) {
	build := func() (*Command, func() string) {
		var (
			parentVal string
			childVal  string
		)
		root := &Command{Usage: "root", Run: func(ctx *Context, args []string) {}}
		root.PersistentFlags().StringVar(&parentVal, "name", "parent", "parent name")

		child := &Command{
			Usage: "child",
			Run: func(ctx *Context, args []string) {
				fmt.Fprintf(ctx, "%s/%s", parentVal, childVal)
			},
		}
		child.Flags().StringVar(&childVal, "name", "child-default", "child name")
		root.AddCommand(child)
		return root, func() string { return parentVal + "/" + childVal }
	}

	// Child's own flag is used.
	root, _ := build()
	var buf bytes.Buffer
	ctx := ContextWithIO(context.Background(), nil, &buf, nil)
	if err := Execute(ctx, root, []string{"child", "--name", "set-on-child"}); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "parent/set-on-child" {
		t.Fatalf("child override not honoured, got %q", buf.String())
	}

	// Unset, the child's default applies to the child's flag.
	root, _ = build()
	buf.Reset()
	if err := Execute(ctx, root, []string{"child"}); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "parent/child-default" {
		t.Fatalf("child default not honoured, got %q", buf.String())
	}
}

// TestRunErrorPropagation verifies U2: an error returned by Run surfaces from
// Execute instead of being swallowed.
func TestRunErrorPropagation(t *testing.T) {
	boom := errors.New("boom")
	cmd := &Command{
		Usage: "fail",
		RunE:  func(ctx *Context, args []string) error { return boom },
	}

	var buf bytes.Buffer
	errbuf := &bytes.Buffer{}
	ctx := ContextWithIO(context.Background(), nil, &buf, errbuf)
	err := Execute(ctx, cmd, []string{})
	if err != boom {
		t.Fatalf("expected boom, got %v", err)
	}
}

// TestRunErrorPropagationSubcommand verifies the error propagates when the
// failing command is a subcommand.
func TestRunErrorPropagationSubcommand(t *testing.T) {
	boom := errors.New("boom")
	root := &Command{Usage: "root", Run: func(ctx *Context, args []string) {}}
	root.AddCommand(&Command{
		Usage: "child",
		RunE:  func(ctx *Context, args []string) error { return boom },
	})

	var buf bytes.Buffer
	ctx := ContextWithIO(context.Background(), nil, &buf, nil)
	err := Execute(ctx, root, []string{"child"})
	if err != boom {
		t.Fatalf("expected boom, got %v", err)
	}
}

// TestRunDeprecatedStillWorks verifies the legacy Run field keeps working
// after RunE is introduced.
func TestRunDeprecatedStillWorks(t *testing.T) {
	cmd := &Command{
		Usage: "legacy",
		Run: func(ctx *Context, args []string) {
			fmt.Fprint(ctx, "ran")
		},
	}

	var buf bytes.Buffer
	ctx := ContextWithIO(context.Background(), nil, &buf, nil)
	if err := Execute(ctx, cmd, []string{}); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "ran" {
		t.Fatalf("legacy Run not executed, got %q", buf.String())
	}
}

// TestRunEWithStdio verifies the error path goes through the framework with
// real io wires.
func TestRunEWithStdio(t *testing.T) {
	boom := errors.New("boom")
	root := &Command{
		Usage: "root",
		RunE:  func(ctx *Context, args []string) error { return boom },
	}

	fw := &Framework{
		Root: root,
	}
	err := fw.ExecuteWithIO(context.Background(), []string{}, io.Discard, io.Discard)
	if err != boom {
		t.Fatalf("expected boom, got %v", err)
	}
}
