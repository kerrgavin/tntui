package script

import (
	"errors"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

// run calls character.sheet(c) with the body given.
func run(t *testing.T, vm *VM, body string, args []any, opts ...Option) (any, error) {
	t.Helper()
	s, err := vm.Load("Test", "function character.sheet(c)\n"+body+"\nend")
	if err != nil {
		return nil, err
	}
	return s.Call("character.sheet", args, opts...)
}

func TestValues(t *testing.T) {
	for _, c := range []struct {
		body string
		want any
	}{
		{`return`, nil},
		{`return true`, true},
		{`return 6 / 2`, int64(3)}, // whole numbers stay whole
		{`return 1.5`, 1.5},
		{`return "a" .. 1`, "a1"},
		{`return ("Shield"):lower()`, "shield"},
		{`return string.format("%d ft.", 30)`, "30 ft."},
		{`return {1, 2, name = "x", in_ = {true}}`, Table{
			List:   []any{int64(1), int64(2)},
			Fields: map[string]any{"name": "x", "in_": Table{List: []any{true}}},
		}},
		{`return {[5] = 1, [11] = 2}`, Table{Numbers: map[int64]any{5: int64(1), 11: int64(2)}}},
		{`return {[1] = 1, [3] = 2, [5] = 3, [7] = 4, [9] = 5}`, Table{List: []any{int64(1)},
			Numbers: map[int64]any{3: int64(2), 5: int64(3), 7: int64(4), 9: int64(5)}}},
		{`return c`, Table{List: []any{"a", int64(2)}}},
		{`local ok, e = pcall(function() error("no", 0) end) return e`, "no"},
		{`local t = {3, 1, 2} table.sort(t) return table.concat(t, ",")`, "1,2,3"},
	} {
		got, err := run(t, New(), c.body, []any{[]any{"a", 2}})
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %#v, %v; want %#v", c.body, got, err, c.want)
		}
	}
}

func TestHooks(t *testing.T) {
	vm := New()
	s, err := vm.Load("Test", `
		local function helper() return 1 end
		function character.sheet(c) return helper() end
		function character.on.long_rest(c, e) return e end`)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(s.Hooks(), " "); got != "character.on.long_rest character.sheet" {
		t.Error("hooks:", got)
	}
	if v, err := s.Call("character.on.long_rest", []any{nil, "e"}); v != "e" || err != nil {
		t.Error(v, err)
	}
	if _, err := s.Call("character.attack", nil); err == nil {
		t.Error("called a hook that isn't there")
	}
	for _, src := range []string{`character = nil`, `character.sheet = 1`, `character[1] = type`, `character.on = 1`} {
		if _, err := vm.Load("Test", src); err == nil {
			t.Error("loaded:", src)
		}
	}
	if s, err := vm.Load("Test", ``); err != nil || len(s.Hooks()) != 0 {
		t.Error("an empty script:", err)
	}
}

func TestObject(t *testing.T) {
	var asked []any
	c := &Object{
		Name: "c",
		Get: func(f string) (any, error) {
			v, ok := map[string]any{"level": 5, "armor": nil, "scores": map[string]any{"str": 16}}[f]
			if !ok {
				return nil, ErrNoField
			}
			return v, nil
		},
		Methods: map[string]Func{"bonus": func(args []any) (any, error) {
			if len(args) != 2 {
				return nil, errors.New("takes what and how much")
			}
			asked = append(asked, args...)
			return len(asked), nil
		}},
	}
	vm := New()
	got, err := run(t, vm, `if not c.armor then return c:bonus("ac", c.level + c.scores.str) end`, []any{c})
	if got != int64(2) || err != nil || !reflect.DeepEqual(asked, []any{"ac", int64(21)}) {
		t.Error(got, err, asked)
	}
	for body, want := range map[string]string{
		`return c.armour`:                  `Test: c has no "armour"`,
		`c.level = 20`:                     `Test: c.level can't be set`,
		`c.bonus("ac", 1)`:                 `Test, line 2: write c:bonus, with a colon`,
		"c:bonus('a', 1)\n\nc.x = 1":       `Test: c.x can't be set`, // not line 2
		"c:bonus('a', 1)\n\nlocal x = c.y": `Test: c has no "y"`,
		"c:bonus('a', 1)\n\nerror('no')":   `Test, line 4: no`,
		"\nc:bonus('ac')":                  `Test, line 3: c:bonus: takes what and how much`,
		`for k in pairs(c) do end`:         `Test: pairs can't list what c has`,
		`c:bonus("ac", print)`:             ``, // print is nil, so it's an ordinary call
		`c:bonus("ac", c)`:                 `Test, line 2: c:bonus: something of the app's can't be passed back`,
		`c:bonus("ac", type)`:              `Test, line 2: c:bonus: a function can't be used here`,
		`c:bonus("\27[2J", 1)`:             `Test, line 2: c:bonus: text with control characters`,
		`error("\27[2Jbad\nthings")`:       `Test, line 2: [2Jbad things`,
		`error({})`:                        `Test: error with a table in place of a message`,
		`return nothing.here`:              `Test, line 2: attempt to index a nil value`,
	} {
		_, err := run(t, vm, body, []any{c})
		if got := errText(err); !strings.HasPrefix(got, want) || (want == "") != (got == "") {
			t.Errorf("%s:\n got %s\nwant %s", body, got, want)
		}
	}
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestSyntaxError(t *testing.T) {
	_, err := New().Load("Lamplighter", "local x = 1\nif x then\nx = = 2\nend")
	var e *Error
	if !errors.As(err, &e) || e.Line != 3 || e.Limit {
		t.Errorf("%#v", err)
	}
}

// Each call starts afresh, so a sheet is the same however often it's worked
// out.
func TestNothingKept(t *testing.T) {
	vm := New()
	s, err := vm.Load("Test", `
		local n = 0
		function character.sheet(c)
			n = n + 1
			total = (total or 0) + 1
			character.x = (character.x or 0) + 1
			return n + total + character.x
		end`)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if v, err := s.Call("character.sheet", nil); v != int64(3) || err != nil {
			t.Fatal(v, err)
		}
	}
}

func TestRandom(t *testing.T) {
	vm := New()
	if _, err := run(t, vm, `return math.random(6)`, nil); err == nil || !strings.Contains(err.Error(), "math.random can't be used here") {
		t.Error(err)
	}
	rolls := func() any {
		v, err := run(t, vm, `local t = {} for i = 1, 100 do t[i] = math.random(6) end return t`, nil,
			WithRandom(rand.New(rand.NewPCG(1, 2))))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	a := rolls()
	for _, x := range a.(Table).List {
		if n := x.(int64); n < 1 || n > 6 {
			t.Fatal("rolled", n)
		}
	}
	if !reflect.DeepEqual(a, rolls()) {
		t.Error("the same source gave other numbers")
	}
	if _, err := run(t, vm, `return math.random(6)`, nil); err == nil {
		t.Error("random was left on after a call")
	}
	if _, err := run(t, vm, `return math.random(math.mininteger, math.maxinteger)`, nil, WithRandom(rand.New(rand.NewPCG(1, 2)))); err == nil {
		t.Error("took a range that overflows")
	}
}

// A small hook: what the sheet pays for each script, each time.
func BenchmarkCall(b *testing.B) {
	vm := New()
	s, err := vm.Load("Test", `function character.sheet(c) if not c.armor then c:bonus("ac", 1) end end`)
	if err != nil {
		b.Fatal(err)
	}
	c := &Object{Name: "c", Get: func(string) (any, error) { return nil, nil },
		Methods: map[string]Func{"bonus": func([]any) (any, error) { return nil, nil }}}
	args := []any{c}
	for b.Loop() {
		vm.StartTurn()
		if _, err := s.Call("character.sheet", args); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLoad(b *testing.B) {
	vm := New()
	for b.Loop() {
		if _, err := vm.Load("Test", `function character.sheet(c) if not c.armor then c:bonus("ac", 1) end end`); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkNew(b *testing.B) {
	for b.Loop() {
		New()
	}
}

// A function passed to the app runs within the call's limits, and its
// errors are the script's own.
func TestCallback(t *testing.T) {
	run := func(body string) (any, error) {
		vm := New()
		s, err := vm.Load("x", "function character.sheet(c) return c:run(function(n) "+body+" end) end")
		if err != nil {
			t.Fatal(err)
		}
		vm.StartTurn()
		c := &Object{Name: "c", Methods: map[string]Func{"run": func(args []any) (any, error) {
			return args[0].(*Callback).Call(20)
		}}}
		return s.Call("character.sheet", []any{c})
	}
	if v, err := run("return n + 1"); err != nil || v != int64(21) {
		t.Errorf("%v, %v", v, err)
	}
	for body, want := range map[string]string{
		"\nerror('oh no')":                           "x, line 2: oh no",
		"while true do end":                          "ran for too long",
		"local s = 'x' while true do s = s .. s end": "memory",
		"return function() end":                      "can't be used here",
	} {
		if _, err := run(body); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", body, err, want)
		}
	}
}

func TestCheck(t *testing.T) {
	for src, want := range map[string]string{
		"":                                     "",
		"-- a comment":                         "",
		"function character.sheet(c) end":      "",
		"function character.on.dawn(c, e) end": "",
		"function character.sheet(c)\n  if":    "line 2: ",
		"function character.shet(c) end":       "there's no character.shet to define",
		"function character.on.noon(c) end":    "there's no character.on.noon to define",
	} {
		err := Check(src)
		if (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", src, err, want)
		}
	}
}
