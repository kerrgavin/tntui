// Package script runs the Lua that packs carry, in a sandbox. Scripts come
// from anyone's packs, so they're treated as hostile:
//
//   - They get a short list of functions (libs.go) and what the caller hands
//     them, nothing else: no files, network, clock, output or other scripts.
//   - Each call has limits on steps, memory and time. Going over them ends
//     the script and can't be caught by it.
//   - Each call starts afresh. Nothing a script sets is there the next time,
//     so the same call gives the same answer.
//   - What comes back is plain data (value.go), checked and of limited size.
//
// No other package may know which Lua engine this is.
package script

import (
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	rt "github.com/arnodel/golua/runtime"
)

// Limits are what one call may use.
type Limits struct {
	Steps  uint64 // roughly, the simple operations it runs
	Memory uint64 // bytes it asks for, whether or not it keeps them
	// Millis is a backstop for what golua doesn't count, such as a for loop
	// reading a number from a long text. A small hook takes microseconds, so
	// only those get near it, however slow the computer.
	Millis uint64
}

var (
	// callLimits stop a runaway script in well under a tenth of a second.
	callLimits = Limits{Steps: 500_000, Memory: 4 << 20, Millis: 100}
	// loadLimits are for compiling a script of up to MaxSource.
	loadLimits = Limits{Steps: 5_000_000, Memory: 64 << 20, Millis: 1000}
)

const (
	// MaxSource is the longest script, in bytes.
	MaxSource = 64 << 10
	// turnSteps is what all the calls between two StartTurns may use, so
	// many scripts that each stay within their limits can't add up to a
	// slow key press.
	turnSteps = 2_000_000
	// chunk is the name golua puts before the line in its messages.
	chunk = "script"
)

// VM runs scripts. It's for one goroutine at a time.
type VM struct {
	rt     *rt.Runtime
	base   *rt.Table // what every script starts with, read-only
	random *rand.Rand
	left   uint64 // steps left in this turn
}

// New returns a VM with nothing loaded.
func New() *VM {
	vm := &VM{}
	vm.reset()
	vm.StartTurn()
	return vm
}

func (vm *VM) reset() {
	vm.rt = rt.New(io.Discard)
	vm.rt.SetWarner(noWarner{})
	vm.base = vm.libs()
}

// StartTurn gives the scripts a new allowance: call it once for each thing
// the player does.
func (vm *VM) StartTurn() { vm.left = turnSteps }

// Script is one entry's script, compiled.
type Script struct {
	vm      *VM
	name    string
	main    *rt.Closure
	hooks   []string
	stopped *Error
}

// Error is what went wrong in a script, in words for its author.
type Error struct {
	Script  string // the name it was loaded with
	Line    int    // 0 if it isn't known
	Message string
	Limit   bool // it went over a limit
}

func (e *Error) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("%s, line %d: %s", e.Script, e.Line, e.Message)
	}
	return e.Script + ": " + e.Message
}

// Load compiles a script and runs it once, to see that it works and which
// hooks it has. The name is only for messages.
func (vm *VM) Load(name, source string) (*Script, error) {
	s := &Script{vm: vm, name: name}
	if len(source) > MaxSource {
		return nil, &Error{Script: name, Message: fmt.Sprintf("longer than %d KB", MaxSource>>10)}
	}
	err := vm.guard(loadLimits, func(t *rt.Thread) (err error) {
		s.main, err = vm.rt.CompileAndLoadLuaChunk(chunk, []byte(source), rt.NilValue)
		return err
	})
	if err != nil {
		return nil, s.explain(err)
	}
	err = vm.guard(callLimits, func(t *rt.Thread) error {
		env, err := s.start(t)
		if err != nil {
			return err
		}
		s.hooks, err = hooks(env)
		return err
	})
	if err != nil {
		return nil, s.explain(err)
	}
	return s, nil
}

// Hooks lists the functions the script defines for the app to call, sorted:
// "character.sheet", "character.on.long_rest".
func (s *Script) Hooks() []string { return s.hooks }

// Has reports whether the script defines a hook.
func (s *Script) Has(hook string) bool { return slices.Contains(s.hooks, hook) }

// Option changes one call.
type Option func(*VM)

// WithRandom lets the script use math.random, with numbers from r. Without
// it math.random is an error, as what's worked out again and again has to
// come out the same.
func WithRandom(r *rand.Rand) Option { return func(vm *VM) { vm.random = r } }

// Call runs a hook and returns its first result. See value.go for what the
// arguments may be. A script that goes over its limits isn't run again: it
// returns the same error from then on.
func (s *Script) Call(hook string, args []any, opts ...Option) (any, error) {
	if s.stopped != nil {
		return nil, s.stopped
	}
	if !s.Has(hook) {
		return nil, &Error{Script: s.name, Message: "no function " + hook}
	}
	vm := s.vm
	limits, short := callLimits, false
	if vm.left < limits.Steps {
		limits.Steps, short = vm.left, true
	}
	if limits.Steps == 0 {
		return nil, &Error{Script: s.name, Message: "skipped, as the scripts before it took too long", Limit: true}
	}
	for _, o := range opts {
		o(vm)
	}
	defer func() { vm.random = nil }()

	var result any
	err := vm.guard(limits, func(t *rt.Thread) error {
		env, err := s.start(t)
		if err != nil {
			return err
		}
		f := find(env, hook)
		if f.IsNil() {
			return errors.New("no function " + hook + " this time")
		}
		in := make([]rt.Value, len(args))
		for i, a := range args {
			if in[i], err = vm.toLua(t, a); err != nil {
				return err
			}
		}
		out, err := rt.Call1(t, f, in...)
		if err != nil {
			return err
		}
		result, err = fromLua(t, out)
		return err
	})
	if err != nil {
		e := s.explain(err)
		if e.Limit && !short {
			s.stopped = e
		}
		return nil, e
	}
	return result, nil
}

// start runs the script's body in an environment of its own, which defines
// its hooks.
func (s *Script) start(t *rt.Thread) (*rt.Table, error) {
	env := s.vm.newEnv()
	if s.main.UpvalueCount > 0 { // else it uses no globals
		s.main.SetUpvalue(0, rt.TableValue(env))
	}
	_, err := rt.Call1(t, rt.FunctionValue(s.main))
	return env, err
}

// panicError is a Go panic in the engine: a bug in it a script has hit.
type panicError struct{ value any }

func (e panicError) Error() string { return fmt.Sprint("the Lua engine failed: ", e.value) }

// guard runs f within limits. Whatever happens in it comes back as an error.
func (vm *VM) guard(l Limits, f func(*rt.Thread) error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			// Its state can't be trusted now. Compiled scripts don't
			// depend on it.
			vm.reset()
			vm.left -= min(vm.left, l.Steps)
			err = panicError{p}
		}
	}()
	t := vm.rt.MainThread()
	ctx, err := t.CallContext(rt.RuntimeContextDef{
		HardLimits: rt.RuntimeResources{Cpu: l.Steps, Memory: l.Memory, Millis: l.Millis},
		// Only functions declared safe in every way can be called.
		RequiredFlags: safe,
	}, func() error { return f(t) })
	if l != loadLimits {
		used := ctx.UsedResources().Cpu
		if ctx.Status() == rt.StatusKilled {
			used = l.Steps
		}
		vm.left -= min(vm.left, used)
	}
	return err
}

// position is where golua says a syntax error is, which Line has already.
var position = regexp.MustCompile(`^\d+:\d+: `)

var lineRef = regexp.MustCompile(`^` + chunk + `:(\d+):(?:\d+:)? ?`)

// explain turns an error from golua into ours.
func (s *Script) explain(err error) *Error {
	e := &Error{Script: s.name}
	var limit rt.ContextTerminationError
	var crash panicError
	var syntax *rt.SyntaxError
	switch {
	case errors.As(err, &limit):
		e.Limit = true
		e.Message = "stopped: it ran for too long"
		if strings.HasPrefix(limit.Error(), "memory") {
			e.Message = "stopped: it used too much memory"
		}
		return e
	case errors.As(err, &crash):
		e.Limit = true // not to be run again
		e.Message = tidy(crash.Error())
		return e
	case errors.As(err, &syntax):
		e.Message = tidy(position.ReplaceAllString(syntax.Err.Error(), ""))
		if got := syntax.Err.Got; got != nil {
			e.Line = got.Line
		}
		return e
	}
	e.Message = err.Error()
	if le, ok := rt.AsError(err); ok {
		if msg, ok := le.Value().TryString(); ok {
			e.Message = msg
		} else {
			e.Message = "error with a " + le.Value().TypeName() + " in place of a message"
		}
	}
	if m := lineRef.FindStringSubmatch(e.Message); m != nil {
		e.Line, _ = strconv.Atoi(m[1])
		e.Message = e.Message[len(m[0]):]
	}
	e.Message = tidy(e.Message)
	return e
}

// tidy makes a message one line that's safe to show: a script picks the
// words of its errors, and could put terminal codes in them.
func tidy(s string) string {
	const most = 200
	s = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case !unicode.IsPrint(r):
			return -1
		}
		return r
	}, strings.ToValidUTF8(s[:min(len(s), 8*most)], ""))), " ")
	if r := []rune(s); len(r) > most {
		s = string(r[:most]) + "…"
	}
	return s
}
