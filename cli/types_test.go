package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestInt64Var verifies int64 flags parse, including values beyond int32.
func TestInt64Var(t *testing.T) {
	var v int64
	cmd := &Command{Usage: "i64", Run: func(ctx *Context, args []string) {}}
	cmd.Flags().Int64Var(&v, "n", 0, "int64 value")

	if err := Execute(context.Background(), cmd, []string{"-n", "9007199254740993"}); err != nil {
		t.Fatal(err)
	}
	if v != 9007199254740993 {
		t.Fatalf("expected 9007199254740993, got %d", v)
	}
}

// TestFloat64Var verifies float64 flags parse.
func TestFloat64Var(t *testing.T) {
	var v float64
	cmd := &Command{Usage: "f64", Run: func(ctx *Context, args []string) {}}
	cmd.Flags().Float64Var(&v, "f", 0, "float64 value")

	if err := Execute(context.Background(), cmd, []string{"-f", "3.14159"}); err != nil {
		t.Fatal(err)
	}
	if v != 3.14159 {
		t.Fatalf("expected 3.14159, got %v", v)
	}
}

// TestDurationVar verifies duration flags accept Go duration syntax.
func TestDurationVar(t *testing.T) {
	var v time.Duration
	cmd := &Command{Usage: "dur", Run: func(ctx *Context, args []string) {}}
	cmd.Flags().DurationVar(&v, "d", 0, "duration value")

	if err := Execute(context.Background(), cmd, []string{"-d", "90m"}); err != nil {
		t.Fatal(err)
	}
	if v != 90*time.Minute {
		t.Fatalf("expected 90m, got %v", v)
	}
}

// TestStringSliceVar verifies a repeatable string flag accumulates every
// occurrence, in order.
func TestStringSliceVar(t *testing.T) {
	var v []string
	cmd := &Command{Usage: "slices", Run: func(ctx *Context, args []string) {}}
	cmd.Flags().StringSliceVar(&v, "tag", nil, "repeatable tag")

	if err := Execute(context.Background(), cmd, []string{"--tag", "a", "--tag", "b", "--tag", "c"}); err != nil {
		t.Fatal(err)
	}
	if len(v) != 3 || v[0] != "a" || v[1] != "b" || v[2] != "c" {
		t.Fatalf("expected [a b c], got %v", v)
	}
}

// TestStringSliceVarCSV verifies the comma-splitting variant.
func TestStringSliceVarCSV(t *testing.T) {
	var v []string
	cmd := &Command{Usage: "csv", Run: func(ctx *Context, args []string) {}}
	cmd.Flags().StringSliceVarCSV(&v, "tag", nil, "comma-split repeatable tag")

	if err := Execute(context.Background(), cmd, []string{"--tag", "a,b", "--tag", "c"}); err != nil {
		t.Fatal(err)
	}
	if len(v) != 3 || v[0] != "a" || v[1] != "b" || v[2] != "c" {
		t.Fatalf("expected [a b c], got %v", v)
	}
}

// TestBytesVarBase64 verifies a bytes flag decodes base64.
func TestBytesVarBase64(t *testing.T) {
	var v []byte
	cmd := &Command{Usage: "bytes", Run: func(ctx *Context, args []string) {}}
	cmd.Flags().BytesVar(&v, "data", nil, "base64 or @path bytes")

	if err := Execute(context.Background(), cmd, []string{"--data", base64.StdEncoding.EncodeToString([]byte("abc"))}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(v, []byte("abc")) {
		t.Fatalf("expected abc, got %q", v)
	}
}

// TestBytesVarFile verifies a bytes flag reads from a file with the @path
// form.
func TestBytesVarFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "payload.bin")
	if err := os.WriteFile(path, []byte("file contents"), 0o600); err != nil {
		t.Fatal(err)
	}

	var v []byte
	cmd := &Command{Usage: "bytes", Run: func(ctx *Context, args []string) {}}
	cmd.Flags().BytesVar(&v, "data", nil, "base64 or @path bytes")

	if err := Execute(context.Background(), cmd, []string{"--data", "@" + path}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(v, []byte("file contents")) {
		t.Fatalf("expected file contents, got %q", v)
	}
}
