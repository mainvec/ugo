package cli

import (
	"encoding/base64"
	"errors"
	"flag"
	"os"
	"strconv"
	"strings"
)

// FlagSet is a wrapper around flag.FlagSet
// It is used to add more functionality to the flag.FlagSet such as int32 support
type FlagSet struct {
	flag.FlagSet
}

// errParse is returned by Set if a flag's value fails to parse, such as with an invalid integer for Int.
// It then gets wrapped through failf to provide more information.
var errParse = errors.New("parse error")

// errRange is returned by Set if a flag's value is out of range.
// It then gets wrapped through failf to provide more information.
var errRange = errors.New("value out of range")

func numError(err error) error {
	ne, ok := err.(*strconv.NumError)
	if !ok {
		return err
	}
	if ne.Err == strconv.ErrSyntax {
		return errParse
	}
	if ne.Err == strconv.ErrRange {
		return errRange
	}
	return err
}

// -- int32 Value
type int32Value int32

func newInt32Value(val int32, p *int32) *int32Value {
	*p = val
	return (*int32Value)(p)
}

func (i *int32Value) Set(s string) error {
	v, err := strconv.ParseInt(s, 0, 32)
	if err != nil {
		err = numError(err)
	}
	*i = int32Value(v)
	return err
}

func (i *int32Value) Get() any { return int32(*i) }

func (i *int32Value) String() string { return strconv.FormatInt(int64(*i), 10) }

// Int32 defines a int32 flag with specified name, default value, and usage string.
// The return value is the address of an int32 variable that stores the value of the flag.
func (f *FlagSet) Int32Var(p *int32, name string, value int32, usage string) {
	f.Var(newInt32Value(value, p), name, usage)
}

// NOTE: CommandLine is a global variable, so we can't use it in the package
// // IntVar defines an int flag with specified name, default value, and usage string.
// // The argument p points to an int32 variable in which to store the value of the flag.
// func Int32Var(p *int32, name string, value int32, usage string) {
// 	flag.CommandLine.Var(newInt32Value(value, p), name, usage)
// }

// Int defines an int flag with specified name, default value, and usage string.
// The return value is the address of an int variable that stores the value of the flag.
func (f *FlagSet) Int32(name string, value int32, usage string) *int32 {
	p := new(int32)
	f.Int32Var(p, name, value, usage)
	return p
}

// -- string slice Value
type stringSliceValue struct {
	value   *[]string
	defval  []string
	changed bool
}

func newStringSliceValue(val []string, p *[]string) *stringSliceValue {
	*p = append([]string{}, val...)
	return &stringSliceValue{value: p, defval: append([]string{}, val...)}
}

func (s *stringSliceValue) Set(v string) error {
	if !s.changed {
		*s.value = []string{}
		s.changed = true
	}
	*s.value = append(*s.value, v)
	return nil
}

func (s *stringSliceValue) Reset() {
	*s.value = append([]string{}, s.defval...)
	s.changed = false
}

func (s *stringSliceValue) Get() any { return []string(*s.value) }

func (s *stringSliceValue) String() string {
	if s == nil || s.value == nil {
		return "[]"
	}
	return "[" + strings.Join(*s.value, ",") + "]"
}

// StringSliceVar defines a string flag with the specified name, default value,
// and usage string that accumulates every occurrence: `--tag a --tag b`
// yields [a b]. The argument p points to a []string in which to store the
// accumulated value.
func (f *FlagSet) StringSliceVar(p *[]string, name string, value []string, usage string) {
	f.Var(newStringSliceValue(value, p), name, usage)
}

// -- comma-splitting string slice Value
type stringSliceValueCSV struct {
	value   *[]string
	defval  []string
	changed bool
}

func newStringSliceValueCSV(val []string, p *[]string) *stringSliceValueCSV {
	*p = append([]string{}, val...)
	return &stringSliceValueCSV{value: p, defval: append([]string{}, val...)}
}

func (s *stringSliceValueCSV) Set(v string) error {
	if !s.changed {
		*s.value = []string{}
		s.changed = true
	}
	for _, part := range strings.Split(v, ",") {
		*s.value = append(*s.value, part)
	}
	return nil
}

func (s *stringSliceValueCSV) Reset() {
	*s.value = append([]string{}, s.defval...)
	s.changed = false
}

func (s *stringSliceValueCSV) Get() any { return []string(*s.value) }

func (s *stringSliceValueCSV) String() string {
	if s == nil || s.value == nil {
		return "[]"
	}
	return "[" + strings.Join(*s.value, ",") + "]"
}

// StringSliceVarCSV is like StringSliceVar but also splits each occurrence on
// commas: `--tag a,b --tag c` yields [a b c]. A value containing a literal
// comma cannot be represented with this flag type; use StringSliceVar instead.
func (f *FlagSet) StringSliceVarCSV(p *[]string, name string, value []string, usage string) {
	f.Var(newStringSliceValueCSV(value, p), name, usage)
}

// -- bytes Value
type bytesValue struct {
	value  *[]byte
	defval []byte
}

func newBytesValue(val []byte, p *[]byte) *bytesValue {
	*p = append([]byte{}, val...)
	return &bytesValue{value: p, defval: append([]byte{}, val...)}
}

func (b *bytesValue) Set(v string) error {
	// "@path" reads the raw file contents; otherwise the value is base64.
	if strings.HasPrefix(v, "@") {
		data, err := os.ReadFile(v[1:])
		if err != nil {
			return err
		}
		*b.value = data
		return nil
	}
	data, err := base64.StdEncoding.DecodeString(v)
	if err != nil {
		return err
	}
	*b.value = data
	return nil
}

func (b *bytesValue) Reset() { *b.value = append([]byte{}, b.defval...) }

func (b *bytesValue) Get() any { return []byte(*b.value) }

func (b *bytesValue) String() string {
	if b == nil || b.value == nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(*b.value)
}

// BytesVar defines a bytes flag with the specified name and usage string.
// The value is decoded from base64, or read from a file when prefixed with
// '@' (e.g. `@/path/to/payload.bin`). The argument p points to a []byte in
// which to store the decoded value.
//
// Note: the '@' prefix performs an arbitrary file read from the path supplied
// by the flag value. This is intended for interactive CLI use where the
// operator controls the path; do not feed untrusted input into this flag.
func (f *FlagSet) BytesVar(p *[]byte, name string, value []byte, usage string) {
	f.Var(newBytesValue(value, p), name, usage)
}

// NOTE: CommandLine is a global variable, so we can't use it in the package
// // Int defines an int flag with specified name, default value, and usage string.
// // The return value is the address of an int variable that stores the value of the flag.
// func Int32(name string, value int32, usage string) *int32 {
// 	return flag.CommandLine.Int(name, value, usage)
// }
