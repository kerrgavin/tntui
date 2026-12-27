package script

import (
	"errors"
	"slices"

	"github.com/arnodel/golua/lib/base"
	"github.com/arnodel/golua/lib/mathlib"
	"github.com/arnodel/golua/lib/stringlib"
	"github.com/arnodel/golua/lib/tablelib"
	rt "github.com/arnodel/golua/runtime"
)

// What scripts can use of Lua's library. It's a list of what's in, so
// something new in golua stays out until it's added here. Left out:
//
//   - io, os, package, debug, require, dofile, load: files, and other code
//   - print, warn: there's nowhere for it to go
//   - coroutine: each is a goroutine, which could be left behind
//   - getmetatable, setmetatable, rawget and the like: they reach behind the
//     read-only tables
//   - collectgarbage: it slows down the whole app
//   - string.rep, dump, pack, unpack: memory and bytecode
var allowed = map[string][]string{
	"": {"assert", "error", "ipairs", "next", "pairs", "pcall", "select", "tonumber", "tostring", "type"},
	"math": {"abs", "acos", "asin", "atan", "ceil", "cos", "deg", "exp", "floor", "fmod", "huge", "log", "max",
		"maxinteger", "min", "mininteger", "modf", "pi", "rad", "sin", "sqrt", "tan", "tointeger", "type", "ult"},
	"string": {"byte", "char", "find", "format", "gmatch", "gsub", "len", "lower", "match", "reverse", "sub", "upper"},
	"table":  {"concat", "insert", "move", "pack", "remove", "sort", "unpack"},
}

// namespaces are the tables a script puts its hooks in, each with an "on"
// table for events: function character.on.long_rest(c, e).
var namespaces = []string{"character"}

// safe marks a function as keeping to the limits and off the disk.
const safe = rt.ComplyCpuSafe | rt.ComplyMemSafe | rt.ComplyTimeSafe | rt.ComplyIoSafe

// libs builds what every script starts with.
func (vm *VM) libs() *rt.Table {
	r := vm.rt
	base.LibLoader.Load(r) // into the global table, which no script sees
	out := pick(r.GlobalEnv(), allowed[""])

	math, _ := mathlib.LibLoader.Load(r)
	m := pick(math.AsTable(), allowed["math"])
	set(m, "random", function("random", vm.luaRandom))
	set(out, "math", readOnly(m, "math"))

	tables, _ := tablelib.LibLoader.Load(r)
	set(out, "table", readOnly(pick(tables.AsTable(), allowed["table"]), "table"))

	// Loading string also makes ("x"):upper() work, with the whole library
	// behind it: point that to the short one.
	str, _ := stringlib.LibLoader.Load(r)
	s := readOnly(pick(str.AsTable(), allowed["string"]), "string")
	set(out, "string", s)
	// Only that: text isn't added up like numbers ("2" + 1), which is more
	// often a mistake, and reads the number again each time.
	meta := rt.NewTable()
	set(meta, "__index", s)
	r.SetStringMeta(meta)
	return out
}

// newEnv is the global table for one run of a script.
func (vm *VM) newEnv() *rt.Table {
	env, meta := rt.NewTable(), rt.NewTable()
	set(meta, "__index", rt.TableValue(vm.base))
	env.SetMetatable(meta)
	for _, n := range namespaces {
		ns := rt.NewTable()
		set(ns, "on", rt.TableValue(rt.NewTable()))
		set(env, n, rt.TableValue(ns))
	}
	return env
}

// hooks lists the functions in a script's namespaces.
func hooks(env *rt.Table) ([]string, error) {
	var out []string
	var add func(t *rt.Table, prefix string, events bool) error
	add = func(t *rt.Table, prefix string, events bool) error {
		for k, v, ok := t.Next(rt.NilValue); ok && !k.IsNil(); k, v, ok = t.Next(k) {
			name, isName := k.TryString()
			if !isName {
				return errors.New(tidy(prefix) + " holds something without a name")
			}
			if sub, isTable := v.TryTable(); isTable && name == "on" && !events {
				if err := add(sub, prefix+".on", true); err != nil {
					return err
				}
				continue
			}
			if _, isFunc := v.TryClosure(); !isFunc {
				return errors.New(tidy(prefix+"."+name) + " isn't a function")
			}
			out = append(out, prefix+"."+name)
		}
		return nil
	}
	for _, n := range namespaces {
		t, ok := env.Get(rt.StringValue(n)).TryTable()
		if !ok {
			return nil, errors.New(n + " was replaced: add functions to it instead")
		}
		if err := add(t, n, false); err != nil {
			return nil, err
		}
	}
	slices.Sort(out)
	return out, nil
}

// find returns the function for a hook, or nil.
func find(env *rt.Table, hook string) rt.Value {
	v := rt.TableValue(env)
	for name := range splitDots(hook) {
		t, ok := v.TryTable()
		if !ok {
			return rt.NilValue
		}
		v = t.Get(rt.StringValue(name))
	}
	if _, ok := v.TryClosure(); !ok {
		return rt.NilValue
	}
	return v
}

// uncharged are the functions that call others or do the same small work
// whatever they're given.
var uncharged = []string{"assert", "error", "ipairs", "next", "pairs", "pcall", "select", "type"}

// charge makes a library function cost steps for the text it's given. golua
// doesn't count reading a number from it, for one, which any function that
// takes a number does: tonumber on a long text, again and again, took a
// second and a gigabyte within the limits.
func charge(name string, f rt.Callable) rt.Value {
	g := rt.NewGoFunction(func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		for _, a := range c.Etc() {
			if s, ok := a.TryString(); ok {
				t.RequireCPU(uint64(len(s) / 8))
			}
		}
		next := f.Continuation(t, c.Next())
		t.Push(next, c.Etc()...)
		return next, nil
	}, name, 0, true)
	rt.SolemnlyDeclareCompliance(safe, g)
	return rt.FunctionValue(g)
}

func pick(from *rt.Table, names []string) *rt.Table {
	t := rt.NewTable()
	for _, n := range names {
		v := from.Get(rt.StringValue(n))
		if v.IsNil() {
			panic("script: golua has no " + n)
		}
		if f, ok := v.TryCallable(); ok && !slices.Contains(uncharged, n) {
			v = charge(n, f)
		}
		set(t, n, v)
	}
	return t
}

// readOnly is a table that shows what's in t, and can't be written to.
func readOnly(t *rt.Table, name string) rt.Value {
	proxy, meta := rt.NewTable(), rt.NewTable()
	set(meta, "__index", rt.TableValue(t))
	set(meta, "__newindex", noSet(name))
	proxy.SetMetatable(meta)
	return rt.TableValue(proxy)
}

// metamethod is a function Lua calls for a field that's read or set. golua
// would put the line of an earlier call on its errors, so they get none: they
// have to name the field instead.
func metamethod(name string, f func(*rt.Thread, []rt.Value) (rt.Value, error)) rt.Value {
	return function(name, func(t *rt.Thread, args []rt.Value) (rt.Value, error) {
		v, err := f(t, args)
		if err != nil {
			// Depth 0 marks it as having its place already, and adds none.
			err = rt.NewError(rt.StringValue(err.Error())).AddContext(nil, 0)
		}
		return v, err
	})
}

// noSet refuses to set a field.
func noSet(owner string) rt.Value {
	return metamethod("__newindex", func(_ *rt.Thread, args []rt.Value) (rt.Value, error) {
		field := "that"
		if len(args) > 1 {
			if s, ok := args[1].ToString(); ok {
				field = short(s)
			}
		}
		return rt.NilValue, errors.New(owner + "." + field + " can't be set")
	})
}

func set(t *rt.Table, name string, v rt.Value) { t.Set(rt.StringValue(name), v) }

// function makes a Go function scripts can call. Each call costs some
// steps on top of what it does.
func function(name string, f func(*rt.Thread, []rt.Value) (rt.Value, error)) rt.Value {
	g := rt.NewGoFunction(func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		t.RequireCPU(20)
		v, err := f(t, c.Etc())
		if err != nil {
			return nil, err
		}
		return c.PushingNext1(t.Runtime, v), nil
	}, name, 0, true)
	rt.SolemnlyDeclareCompliance(safe, g)
	return rt.FunctionValue(g)
}

// luaRandom is math.random, with the caller's numbers.
func (vm *VM) luaRandom(_ *rt.Thread, args []rt.Value) (rt.Value, error) {
	if vm.random == nil {
		return rt.NilValue, errors.New("math.random can't be used here: this is worked out again after every change")
	}
	low, high := int64(1), int64(0)
	var ok bool
	switch len(args) {
	case 0:
		return rt.FloatValue(vm.random.Float64()), nil
	case 1:
		high, ok = args[0].TryInt()
	case 2:
		if low, ok = args[0].TryInt(); ok {
			high, ok = args[1].TryInt()
		}
	}
	const most = 1 << 53
	if !ok || low > high || low < -most || high > most {
		return rt.NilValue, errors.New("math.random takes whole numbers, the lower first")
	}
	return rt.IntValue(low + vm.random.Int64N(high-low+1)), nil
}

type noWarner struct{}

func (noWarner) Warn(...string) {}
