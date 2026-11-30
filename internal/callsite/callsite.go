// Package callsite resolves program counters to file, line and function through
// a bounded, lock-free cache, so a log call site pays the symbol lookup once
// instead of on every record.
package callsite

import (
	"runtime"
	"sync/atomic"
)

// Info is one resolved call site. It is immutable once published, so a reader
// that loads it sees a consistent pc, file, line and function even while another
// goroutine replaces the slot.
type Info struct {
	File     string // base filename only, matching what the entry's Caller field carries
	Function string
	PC       uintptr
	Line     int
}

// tableSize bounds the cache: a call site whose slot is taken by another is
// simply re-resolved, which is what every record paid before the cache. Must be
// a power of two.
const (
	tableSize = 1 << 10
	tableBits = 10
)

var table [tableSize]atomic.Pointer[Info]

// slot picks the table index. A multiplicative hash spreads the low bits, which
// return addresses share more than they differ in.
func slot(pc uintptr) *atomic.Pointer[Info] {
	return &table[(uint64(pc)*0x9E3779B97F4A7C15)>>(64-tableBits)]
}

// Lookup returns the resolved call site for pc, a value from runtime.Callers or
// slog.Record.PC. It never returns nil, and never returns another pc's data: the
// pc is stored in the same immutable Info it is verified against. A hit does not
// allocate; a miss does, and replaces whatever shared the slot.
func Lookup(pc uintptr) *Info {
	s := slot(pc)
	if c := s.Load(); c != nil && c.PC == pc {
		return c
	}
	c := resolve(pc)
	s.Store(c)
	return c
}

// resolve expands pc exactly as runtime.Caller does (runtime.Caller is a
// single-pc Callers followed by CallersFrames), so file and line match it.
func resolve(pc uintptr) *Info {
	pcs := [1]uintptr{pc}
	fr, _ := runtime.CallersFrames(pcs[:]).Next()
	file := fr.File
	for i := len(file) - 1; i >= 0; i-- {
		if file[i] == '/' || file[i] == '\\' {
			file = file[i+1:]
			break
		}
	}
	return &Info{PC: pc, File: file, Line: fr.Line, Function: fr.Function}
}
