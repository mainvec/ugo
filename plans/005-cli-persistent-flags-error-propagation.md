# #005: cli persistent flags, Run error propagation, additional flag types

**Type**: feat
**Module**: cli
**GitHub**: https://github.com/mainvec/ugo/issues/5
**Branch**: feat/5-cli-persistent-flags-error-propagation

## Problem / Goal

`github.com/mainvec/ugo/cli` cannot express the CLIs that mainvec/mvep plan 023 needs to
generate. Three gaps block Wave 1:

- **U1** No persistent/inherited flags, so a global `--endpoint` cannot coexist with nested
  subcommands.
- **U2** `Run` cannot return an error and `Execute` always returns `nil`, so a failing handler
  cannot produce a non-zero exit code.
- **U3** No `Int64Var`, `Float64Var`, `DurationVar`, `StringSliceVar`, or `BytesVar`, so the
  generator cannot cover every field type.

Ship all three in one minor release with a mechanical migration path for `Run`.

## Goals

- A flag declared on a parent command is readable by any descendant, whether it is passed
  before or after the subcommand name.
- An error returned by a command handler surfaces from `Execute` and `Framework.Run`.
- Flag coverage for int64, float64, duration, repeatable string slice, and bytes.
- Help output describes inherited flags and lists error-returning commands.

## Non-goals

- Replacing the stdlib `flag` parser. Flags still must precede positional arguments.
- Removing `Run`. It is deprecated but keeps working.
- Shorthand/long flag pairs (`-e` / `--endpoint`), flag groups, or required-flag enforcement.
- Any third-party dependency; the module remains standard-library only.

## Proposed Design

**Persistent flags.** `Command` gains a `persistentFlags` set exposed by `PersistentFlags()`.
`InheritedFlags()` merges a command's persistent flags with every ancestor's into a fresh set.
`mergedFlags` builds the effective set actually parsed: local flags first, then inherited ones,
so a child that redeclares a name shadows the inherited flag.

**Flag-aware dispatch.** Persistent flags are useless if the parser stops at the first flag, so
`Execute` replaces `Command.Find` with `findCommand`. It walks the argument stream skipping
flags and their values, locating subcommand names wherever they appear, and returns the deepest
command plus the stream with command-name tokens removed. A non-flag argument counts as a flag
value only when the preceding token is a known non-boolean flag. The result is parsed once with
the found command's effective set.

**Error propagation.** `Command` gains `RunE func(*Context, []string) error`, preferred over
`Run` when both are set. `Run` is marked deprecated rather than changed, so existing consumers
migrate mechanically.

**Flag types.** int64, float64, and duration come free from the embedded `flag.FlagSet`.
`StringSliceVar` accumulates each occurrence; `StringSliceVarCSV` also splits on commas.
`BytesVar` decodes base64, or reads a file when the value is `@path`.

**Deterministic execution.** `Framework.ExecuteWithIO` makes repeated in-process execution a
supported path, so `Execute` resets every in-scope flag to its default before parsing. Aggregate
values cannot round-trip through `Set(DefValue)`, so they retain their declared default and
expose `Reset()`. The version flag is handled as a standalone argument before dispatch, which
keeps it out of the parsed set entirely.

## Affected Modules

- `cli` — all behavior changes.

## Risks and Compatibility

- **`findCommand` replaces `Find` in dispatch.** A command name that collides with a flag value
  could in principle be consumed as a value. Mitigated by only treating a bare argument as a
  value after a known non-boolean flag. `Find` stays exported and deprecated.
- **Flag reset is observable.** Code that assigned a flag-backed variable directly between
  `Execute` calls now sees it overwritten. Repeated execution previously returned stale values,
  so this replaces silent corruption with defined behavior.
- **Version flag narrowed.** `-v` is now honored only as the sole argument. Previously it was
  parsed as a normal root flag; re-registering it also panicked on a second `Execute`.
- `Run` is untouched, so existing consumers compile and behave identically.

## Verification

- `go test ./... -count=1`, `go vet ./...`, `gofmt -l .`
- U1: parent declares a persistent flag, a nested child reads it, passed both before and after
  the subcommand name; a child redeclaring the name shadows it.
- U2: a `RunE` error surfaces from both `Execute` and `Framework.ExecuteWithIO`; `Run` still works.
- U3: parse tests per new flag type, including base64 and `@path` for bytes.
- Regressions: help stable across repeated renders, `-v` non-sticky and subcommand-inaccessible,
  flags reset between invocations.

## Rollout

Minor release. `Run` continues to work; consumers migrate to `RunE` at their own pace. mvep plan
023 Wave 1 can consume the tag once merged.

## Decision Log

- **`RunE` alongside `Run` rather than changing `Run`'s signature.** The issue allows a mildly
  breaking change, but an additive field keeps every existing consumer compiling.
- **`-v` only as a standalone argument.** Making it persistent would let it collide with
  subcommand flags; reading it back after parsing left it sticky across invocations. Handling it
  before dispatch removes the state entirely.
- **Reset flags instead of documenting single-use command trees.** `ExecuteWithIO` is advertised
  for tests and embedding, so repeated execution has to be correct.
- **`Reset()` interface over `Set(DefValue)`.** `DefValue` for a slice renders as `[a,b]`, which
  would parse back as one literal element.
- **Kept stdlib parse semantics.** Flags must precede positional arguments; a hand-rolled parser
  is out of scope. Documented on `findCommand` and covered by a test.

## Progress

- [x] T1: Persistent and inherited flags
- [x] T2: Flag-aware command traversal
- [x] T3: RunE error propagation
- [x] T4: Additional flag types
- [x] T5: Help output for inherited flags and RunE commands
- [x] T6: Deterministic repeated execution

## Tasks

### T1: Persistent and inherited flags

**Outcome**: `Command.PersistentFlags()` declares flags inherited by every descendant.
`Command.InheritedFlags()` merges a command's own persistent flags with all ancestors'.
`mergedFlags` overlays local flags so a child shadows an inherited name.

**Verification**: `TestPersistentFlags`, `TestPersistentFlagsNested`,
`TestPersistentFlagChildOverride`.

**Notes**: `InheritedFlags` returns a fresh set per call and copies `flag.Flag` values while
sharing the underlying `Value` pointers, so parsing the merged set writes through to the
variables registered on the original sets.

### T2: Flag-aware command traversal

**Outcome**: `findCommand` replaces `Command.Find` inside `Execute`, so a persistent flag may be
passed before or after the subcommand name. `Find` is deprecated but retained.

**Verification**: `TestPersistentFlags` covers both orders; `TestFlagStopsAtPositional` pins the
stdlib boundary.

**Notes**: A bare argument is treated as a flag value only when preceded by a known non-boolean
flag, so subcommand names are still matched after boolean flags. `--` ends command matching. The
effective flag set is cached and rebuilt only on descent. The subsequent `flag.Parse` still stops
at the first positional argument; this is documented on `findCommand` rather than worked around.

### T3: RunE error propagation

**Outcome**: `Command.RunE` returns an error that `Execute` propagates, taking precedence over
`Run` when both are set. `Framework.ExecuteWithIO` exposes the same path with injectable writers.

**Verification**: `TestRunErrorPropagation`, `TestRunErrorPropagationSubcommand`,
`TestRunDeprecatedStillWorks`, `TestRunEWithStdio`.

**Notes**: `Run` is marked deprecated rather than removed. `ExecuteWithIO` was added so tests and
embedding hosts can bypass `os.Args` and process stdio; it is what made T6 necessary.

### T4: Additional flag types

**Outcome**: int64, float64, and duration are inherited from the embedded `flag.FlagSet`.
`StringSliceVar` accumulates occurrences, `StringSliceVarCSV` also splits on commas, and
`BytesVar` accepts base64 or `@path`.

**Verification**: `TestInt64Var`, `TestFloat64Var`, `TestDurationVar`, `TestStringSliceVar`,
`TestStringSliceVarCSV`, `TestBytesVarBase64`, `TestBytesVarFile`,
`TestStringSliceReplacesDefault`, `TestStringSliceCSVReplacesDefault`.

**Notes**: Slice values track a `changed` flag so the first `Set` replaces the declared default
instead of appending to it, matching pflag. A CSV value cannot represent a literal comma; that is
documented and `StringSliceVar` is the escape hatch. `BytesVar`'s `@` prefix performs an
arbitrary file read from the flag value, documented as operator-controlled input only.

### T5: Help output for inherited flags and RunE commands

**Outcome**: Help renders `Flags:` and `Global Flags:` sections via `HasLocalFlags` /
`HasInheritedFlags` and `LocalFlagUsages` / `InheritedFlagUsages`. `Runnable()` recognises `RunE`.
`FlagUsages` is deprecated.

**Verification**: `TestRunEInHelp`, `TestPersistentFlagsInHelp`,
`TestHelpUsageSurvivesRepeatedRender`, `TestHelpShortBoolFlagInline`,
`TestHelpNoSpuriousSliceDefault`.

**Notes**: Three bugs surfaced while wiring this up. `Runnable()` checked only `Run != nil`, so a
`RunE`-only subcommand was omitted from `Available Commands` entirely. The renderer cleared
`f.Usage` as it went, so a second render silently dropped every local flag's description. The
short-bool-flag inline check measured the shared builder rather than the current flag, so it only
ever fired for the first flag; the builder is now per flag and indentation is a single 8-column
constant instead of tabs. Empty slices render as `[]` from a nil receiver so `isZeroValue` matches
and no spurious `(default [])` appears.

### T6: Deterministic repeated execution

**Outcome**: `Execute` resets every in-scope flag to its default before parsing, and the version
flag is honored only as the sole argument.

**Verification**: `TestFlagsResetBetweenExecutes`, `TestPersistentFlagsResetBetweenExecutes`,
`TestVersionFlagOnlyAlone`, `TestRepeatedExecuteVersion`, `TestRepeatedExecuteWithSubcommand`.

**Notes**: The stdlib `flag` package never clears values, so a second `Execute` on the same tree
observed whatever the first parsed — slice flags accumulated across runs and `-v` stayed latched.
`resetFlags` walks the command's own flags plus every ancestor's persistent flags; `resetFlag`
prefers a `Reset()` method and falls back to `Set(DefValue)`. Registering `-v` on each `Execute`
also panicked with `flag redefined: v`; it is now registered once for help and matched directly
against the argument list before dispatch, so it never enters the parsed set.
