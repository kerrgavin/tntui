package script

import (
	"errors"
	"fmt"
	"iter"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	rt "github.com/arnodel/golua/runtime"
)

// What goes in: nil, bool, int, int64, float64, string, []string, []any,
// map[string]any and *Object, each a copy, so scripts can't change the app's.
//
// What comes out: nil, bool, int64, float64, string and Table. Whole
// numbers are always int64: 6 / 2 is 3.

// Table is a Lua table a script passed to the app.
type Table struct {
	List    []any          // [1], [2], …
	Fields  map[string]any // the named ones
	Numbers map[int64]any  // other whole numbers: [5], without a [4]
}

// Object is something of the app's that scripts read and ask things of, such
// as the character. A field it doesn't have is an error rather than nil, so
// that c.armour doesn't go unnoticed, and setting one is an error too.
type Object struct {
	Name string // for messages: "c"
	// Get returns a field; it's asked each time. ErrNoField is for one it
	// doesn't have.
	Get func(field string) (any, error)
	// Methods are called with a colon: c:bonus("ac", 1).
	Methods map[string]Func
}

// ErrNoField is what an Object's Get returns for a field there isn't.
var ErrNoField = errors.New("no such field")

// Func is something of the app's that a script can call. Its error is the
// script's, on the line of the call.
type Func func(args []any) (any, error)

const (
	maxDepth  = 8        // tables in tables
	maxItems  = 2000     // in one value and all its tables
	maxString = 16 << 10 // bytes
	itemCost  = 5        // steps
	itemSize  = 64       // bytes
)

func (vm *VM) toLua(t *rt.Thread, v any) (rt.Value, error) {
	t.RequireCPU(itemCost)
	t.RequireMem(itemSize)
	switch v := v.(type) {
	case nil:
		return rt.NilValue, nil
	case bool:
		return rt.BoolValue(v), nil
	case int:
		return rt.IntValue(int64(v)), nil
	case int64:
		return rt.IntValue(v), nil
	case float64:
		return rt.FloatValue(v), nil
	case string:
		t.RequireBytes(len(v))
		return rt.StringValue(v), nil
	case []string:
		out := rt.NewTable()
		for i, s := range v {
			x, _ := vm.toLua(t, s)
			out.Set(rt.IntValue(int64(i+1)), x)
		}
		return rt.TableValue(out), nil
	case []any:
		out := rt.NewTable()
		for i, a := range v {
			x, err := vm.toLua(t, a)
			if err != nil {
				return rt.NilValue, err
			}
			out.Set(rt.IntValue(int64(i+1)), x)
		}
		return rt.TableValue(out), nil
	case map[string]any:
		out := rt.NewTable()
		// In order, as that's the order pairs gives them in.
		for _, k := range slices.Sorted(maps.Keys(v)) {
			x, err := vm.toLua(t, v[k])
			if err != nil {
				return rt.NilValue, err
			}
			out.Set(rt.StringValue(k), x)
		}
		return rt.TableValue(out), nil
	case *Object:
		return vm.object(t, v), nil
	}
	return rt.NilValue, fmt.Errorf("the app passed a %T, which scripts can't use", v)
}

func (vm *VM) object(t *rt.Thread, o *Object) rt.Value {
	self, meta := rt.NewTable(), rt.NewTable()
	methods := map[string]rt.Value{}
	set(meta, "__index", metamethod("__index", func(t *rt.Thread, args []rt.Value) (rt.Value, error) {
		name, ok := "", false
		if len(args) > 1 {
			name, ok = args[1].TryString()
		}
		if !ok {
			return rt.NilValue, errors.New(o.Name + " has only named fields")
		}
		if m, ok := methods[name]; ok {
			return m, nil
		}
		if f, ok := o.Methods[name]; ok {
			t.RequireMem(4 * itemSize)
			m := vm.method(o, self, name, f)
			methods[name] = m
			return m, nil
		}
		if o.Get != nil {
			v, err := o.Get(name)
			if err == nil {
				return vm.toLua(t, v)
			}
			if err != ErrNoField {
				return rt.NilValue, fmt.Errorf("%s.%s: %w", o.Name, short(name), err)
			}
		}
		return rt.NilValue, fmt.Errorf("%s has no %q", o.Name, short(name))
	}))
	set(meta, "__newindex", noSet(o.Name))
	set(meta, "__pairs", metamethod("__pairs", func(*rt.Thread, []rt.Value) (rt.Value, error) {
		return rt.NilValue, errors.New("pairs can't list what " + o.Name + " has")
	}))
	self.SetMetatable(meta)
	return rt.TableValue(self)
}

func (vm *VM) method(o *Object, self *rt.Table, name string, f Func) rt.Value {
	return function(name, func(t *rt.Thread, args []rt.Value) (rt.Value, error) {
		var first *rt.Table
		if len(args) > 0 {
			first, _ = args[0].TryTable()
		}
		if first != self {
			return rt.NilValue, fmt.Errorf("write %s:%s, with a colon", o.Name, name)
		}
		in := make([]any, 0, len(args)-1)
		for _, a := range args[1:] {
			v, err := export(t, a, 0, &exporting{vm: vm})
			if err != nil {
				return rt.NilValue, fmt.Errorf("%s:%s: %w", o.Name, name, err)
			}
			in = append(in, v)
		}
		out, err := f(in)
		if _, ok := rt.AsError(err); ok {
			return rt.NilValue, err // a Callback's
		}
		if err != nil {
			return rt.NilValue, fmt.Errorf("%s:%s: %w", o.Name, name, err)
		}
		return vm.toLua(t, out)
	})
}

// Callback is a function a script passed to one of the app's. It can be
// called only before that returns, within the limits of the script's call.
type Callback struct {
	vm *VM
	t  *rt.Thread
	f  rt.Value
}

// Call runs it. Return its error as it is: it knows its line.
func (c *Callback) Call(args ...any) (any, error) {
	in := make([]rt.Value, len(args))
	for i, a := range args {
		var err error
		if in[i], err = c.vm.toLua(c.t, a); err != nil {
			return nil, err
		}
	}
	out, err := rt.Call1(c.t, c.f, in...)
	if err != nil {
		return nil, err
	}
	return fromLua(c.t, out)
}

// fromLua copies a value out of Lua and checks it.
func fromLua(t *rt.Thread, v rt.Value) (any, error) { return export(t, v, 0, &exporting{}) }

// exporting is one value on its way out.
type exporting struct {
	items int
	vm    *VM // if it may have functions in it: see Callback
}

func export(t *rt.Thread, v rt.Value, depth int, to *exporting) (any, error) {
	t.RequireCPU(itemCost)
	t.RequireMem(itemSize)
	if to.items++; to.items > maxItems {
		return nil, fmt.Errorf("more than %d values", maxItems)
	}
	if v.IsNil() {
		return nil, nil
	}
	if b, ok := v.TryBool(); ok {
		return b, nil
	}
	if n, ok := v.TryInt(); ok {
		return n, nil
	}
	if f, ok := v.TryFloat(); ok {
		switch {
		case math.IsNaN(f) || math.IsInf(f, 0):
			return nil, errors.New("a number that's infinite or not a number")
		case f == math.Trunc(f) && math.Abs(f) < 1<<53:
			return int64(f), nil
		}
		return f, nil
	}
	if s, ok := v.TryString(); ok {
		return s, checkString(s)
	}
	if _, ok := v.TryClosure(); ok && to.vm != nil {
		return &Callback{to.vm, t, v}, nil
	}
	table, ok := v.TryTable()
	if !ok {
		return nil, fmt.Errorf("a %s can't be used here", v.TypeName())
	}
	if table.Metatable() != nil {
		return nil, errors.New("something of the app's can't be passed back")
	}
	if depth == maxDepth {
		return nil, fmt.Errorf("tables more than %d deep", maxDepth)
	}
	var out Table
	// The list ends at the first gap. Lua's own length can be at any of them.
	n := int64(0)
	for {
		v := table.Get(rt.IntValue(n + 1))
		if v.IsNil() {
			break
		}
		n++
		x, err := export(t, v, depth+1, to)
		if err != nil {
			return nil, err
		}
		out.List = append(out.List, x)
	}
	for k, x, ok := table.Next(rt.NilValue); ok && !k.IsNil(); k, x, ok = table.Next(k) {
		if i, isInt := k.TryInt(); isInt {
			if i >= 1 && i <= n {
				continue
			}
			y, err := export(t, x, depth+1, to)
			if err != nil {
				return nil, err
			}
			if out.Numbers == nil {
				out.Numbers = map[int64]any{}
			}
			out.Numbers[i] = y
			continue
		}
		name, isName := k.TryString()
		if !isName {
			return nil, errors.New("a table with keys that are neither names nor whole numbers")
		}
		if err := checkString(name); err != nil {
			return nil, err
		}
		y, err := export(t, x, depth+1, to)
		if err != nil {
			return nil, err
		}
		if out.Fields == nil {
			out.Fields = map[string]any{}
		}
		out.Fields[name] = y
	}
	return out, nil
}

// checkString keeps terminal codes, and what isn't text, off the screen and
// out of files.
func checkString(s string) error {
	if len(s) > maxString {
		return fmt.Errorf("text longer than %d KB", maxString>>10)
	}
	if !utf8.ValidString(s) {
		return errors.New("text that isn't UTF-8")
	}
	for _, r := range s {
		if unicode.IsControl(r) && r != '\n' {
			return errors.New("text with control characters")
		}
	}
	return nil
}

func short(s string) string { return tidy(s[:min(len(s), 40)]) }

func splitDots(s string) iter.Seq[string] { return strings.SplitSeq(s, ".") }
