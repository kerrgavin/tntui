package script

import (
	"errors"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	rt "github.com/arnodel/golua/runtime"
)

// Everything a script can reach by name. A change here is a change to what
// other people's packs can do: think it over.
func TestReach(t *testing.T) {
	const want = `assert character error ipairs math next pairs pcall select string table tonumber tostring type`
	var known []string
	for _, n := range strings.Fields(want + ` _G _VERSION arg bit32 collectgarbage coroutine debug dofile getfenv getmetatable
		global golib io load loadfile loadstring module newproxy os package print rawequal rawget rawlen rawset require
		runtime setfenv setmetatable unpack utf8 warn xpcall`) {
		if v, err := run(t, New(), `return `+n+` ~= nil`, nil); err == nil && v == true {
			known = append(known, n)
		}
	}
	if got := strings.Join(known, " "); got != want {
		t.Errorf("globals:\n got %s\nwant %s", got, want)
	}
	// And whatever else golua might add: the base table has only these.
	vm, all := New(), []string{"character"}
	for k, _, ok := vm.base.Next(nilValue); ok && !k.IsNil(); k, _, ok = vm.base.Next(k) {
		all = append(all, k.AsString())
	}
	slices.Sort(all)
	if got := strings.Join(all, " "); got != want {
		t.Errorf("the base table:\n got %s\nwant %s", got, want)
	}
	for _, x := range []string{`string.rep`, `string.dump`, `string.pack`, `("").rep`, `("").dump`, `math.randomseed`, `table.create`} {
		if v, err := run(t, New(), `return `+x, nil); v != nil || err != nil {
			t.Error(x, "is there:", v, err)
		}
	}
	for _, body := range []string{`string.upper = nil`, `math.pi = 3`, `table.insert(string, 1)`, `("").x = 1`,
		`table.insert(math, 1)`, `table.move({1}, 1, 1, 1, string)`} {
		if _, err := run(t, New(), body, nil); err == nil {
			t.Error("changed the library:", body)
		}
	}
}

// Bytecode can crash a Lua engine, and hides what a script does.
func TestNoBytecode(t *testing.T) {
	for _, src := range []string{"\x1bLua", "\x1bLuaT\x00\x19\x93\r\n", "\x00\x01\x02"} {
		if _, err := New().Load("Test", src); err == nil {
			t.Errorf("loaded %q", src)
		}
	}
}

var nilValue = rt.NilValue

var big = `local s = "xxxxxxxxxxxxxxxx" for i = 1, 15 do s = s .. s end ` // 512 KB

var hostile = map[string]string{
	"loop":              `while true do end`,
	"goto":              `::a:: goto a`,
	"caught loop":       `while true do pcall(function() while true do end end) end`,
	"doubling":          `local s = "x" while true do s = s .. s end`,
	"tables":            `local t = {} while true do t[#t + 1] = {} end`,
	"closures":          `local t = {} while true do t[#t + 1] = function() return t end end`,
	"recursion":         `local function f() return 1 + f() end return f()`,
	"tail calls":        `local function f() return f() end return f()`,
	"through pcall":     `local function f() pcall(f) end f() while true do end`,
	"through sort":      `local function f() table.sort({2, 1, 3}, function(a, b) f() return a < b end) end f() while true do end`,
	"through gsub":      `local function f() return (("x"):gsub("x", f)) end f() while true do end`,
	"slow pattern":      big + `return s:sub(1, 50000):find(("x?"):gsub(".+", "%0%0%0%0%0%0%0%0%0%0%0%0%0%0%0%0") .. "y")`,
	"slow match":        big + `return s:sub(1, 50000):match(".-.-.-.-y")`,
	"equal strings":     big + `local a, b = s .. "y", s .. "y" while true do if a ~= b then return end end`,
	"ordered strings":   big + `local a, b = s .. "y", s .. "y" while true do if a < b then return end end`,
	"numbers in text":   big + `while true do tonumber(s) end`,
	"numbers for text":  big + `while true do pcall(string.sub, "x", s) end`,
	"numbers in format": big + `while true do pcall(string.format, "%d", s) end`,
	"numbers in math":   big + `while true do pcall(math.floor, s) end`,
	"adding text":       big + `while true do pcall(function() return s + 1 end) end`,
	"for with text":     big + `while true do pcall(function() for i = s, 1 do end end) end`,
	"sorting text":      big + `local t = {} for i = 1, 20000 do t[i] = s end while true do table.sort(t) end`,
	"bits of text":      big + `while true do pcall(function() return s | 1 end) end`,
	"less than text":    big + `while true do pcall(function() return s < 1 end) end`,
	"length of text":    big + `while true do local n = #s end`,
	"text as keys":      big + `local t = {} while true do t[s] = 1 end`,
	"find in text":      big + `while true do s:find("y", 1, true) end`,
	"upper":             big + `while true do s:upper() end`,
	"long lists":        `local t = {} t[1 << 40] = 1 while true do table.insert(t, 1) end`,
	"huge unpack":       `return table.unpack({}, 1, 1e8)`,
	"huge concat":       `return table.concat({}, "", 1, 1e18)`,
	"huge move":         `table.move({}, 1, math.maxinteger - 1, 2) while true do end`,
	"huge format":       `while true do string.format("%99s%.99f", "x", 1e300) end`,
	"huge char":         `while true do string.char(table.unpack({1, 2, 3})) end`,
	"iterator":          `for i = 1, math.huge do end`,
	"never-ending for":  `for _ in function() return 1 end do end`,
	"to be closed":      `while true do local x <close> = nil end`,
}

// Every one has to end soon, with an error, and leave the VM working.
func TestHostile(t *testing.T) {
	vm := New()
	good, err := vm.Load("Good", `function character.sheet(c) return ("ok"):upper() end`)
	if err != nil {
		t.Fatal(err)
	}
	before := runtime.NumGoroutine()
	for name, body := range hostile {
		var m0, m1 runtime.MemStats
		runtime.ReadMemStats(&m0)
		vm.StartTurn()
		s, err := vm.Load(name, "function character.sheet(c) "+body+"\nend")
		if err != nil {
			t.Error(name, "didn't load:", err)
			continue
		}
		start := time.Now()
		_, err = s.Call("character.sheet", nil)
		took := time.Since(start)
		runtime.ReadMemStats(&m1)
		used := (m1.TotalAlloc - m0.TotalAlloc) >> 20
		t.Logf("%-18s %8v %4d MB  %v", name, took.Round(time.Microsecond), used, err)
		if err == nil {
			t.Error(name, "wasn't stopped")
		}
		if took > 2*time.Second {
			t.Error(name, "took", took)
		}
		if used > 400 { // in all, not at once
			t.Error(name, "used", used, "MB")
		}
		var e *Error
		if errors.As(err, &e) && e.Limit {
			if _, again := s.Call("character.sheet", nil); again != err {
				t.Error(name, "was run again:", again)
			}
		}
		vm.StartTurn()
		if v, err := good.Call("character.sheet", nil); v != "OK" || err != nil {
			t.Fatalf("after %s, a good script gives %v, %v", name, v, err)
		}
	}
	if after := runtime.NumGoroutine(); after > before {
		t.Error("goroutines left behind:", after-before)
	}
}

// The same at the top of the file, where loading runs it, and source that's
// hard on the compiler.
func TestHostileSource(t *testing.T) {
	n := MaxSource / 2
	for name, src := range map[string]string{
		"loop":        `while true do end`,
		"too long":    strings.Repeat(" ", MaxSource+1),
		"parentheses": "x = " + strings.Repeat("(", n) + "1" + strings.Repeat(")", n-10),
		"tables":      "x = " + strings.Repeat("{", n) + strings.Repeat("}", n-10),
		"functions":   strings.Repeat("function f() ", n/13) + strings.Repeat("end ", n/13),
		"operators":   "x = " + strings.Repeat("- ", n-10) + "1",
		"unfinished":  "x = [==[" + strings.Repeat("a", n),
	} {
		start := time.Now()
		_, err := New().Load("Test", src)
		t.Logf("%-12s %8v %v", name, time.Since(start).Round(time.Microsecond), err)
		if err == nil {
			t.Error(name, "loaded")
		}
		if took := time.Since(start); took > 3*time.Second {
			t.Error(name, "took", took)
		}
	}
	// Long, but nothing wrong with it.
	for name, src := range map[string]string{
		"many lines":  strings.Repeat("x = 1\n", MaxSource/6),
		"many tables": "x = {" + strings.Repeat("{},", MaxSource/3-3) + "}",
		"one string":  "x = '" + strings.Repeat("a", MaxSource-6) + "'",
	} {
		start := time.Now()
		_, err := New().Load("Test", src)
		t.Logf("%-12s %8v %v", name, time.Since(start).Round(time.Microsecond), err)
		if took := time.Since(start); took > 3*time.Second {
			t.Error(name, "took", took)
		}
	}
}

// What a script gives back is limited too.
func TestHostileResults(t *testing.T) {
	for _, body := range []string{
		`local t = {} t.t = t return t`,
		`local t = {} for i = 1, 30 do t = {t, t} end return t`,
		`local t = {} for i = 1, 5000 do t[i] = i end return t`,
		`return {[1.5] = 1}`,
		`return {[true] = 1}`,
		`return 0/0`,
		`return math.huge`,
		`return "\255"`,
		`return "\27]52;c;aGk=\7"`,
		`return "\u{9b}2J"`,
		`return {["\27[2J"] = 1}`,
		`return type`,
		big + `return s`,
	} {
		if v, err := run(t, New(), body, nil); err == nil {
			t.Errorf("%s: gave %.60v", body, v)
		}
	}
}

// Many scripts, each within its limits, share one allowance.
func TestTurn(t *testing.T) {
	vm := New()
	s, err := vm.Load("Busy", `function character.sheet(c) for i = 1, 100000 do end end`)
	if err != nil {
		t.Fatal(err)
	}
	vm.StartTurn()
	calls := 0
	for ; calls < 1000; calls++ {
		if _, err = s.Call("character.sheet", nil); err != nil {
			break
		}
	}
	if calls < 2 || calls == 1000 {
		t.Fatal("stopped after", calls, "calls")
	}
	vm.StartTurn()
	if _, err := s.Call("character.sheet", nil); err != nil {
		t.Error("it was held against the script itself:", err)
	}
}

func FuzzScript(f *testing.F) {
	for _, body := range hostile {
		f.Add(body)
	}
	f.Add(`return {1, name = ("x"):upper(), c.level, c:bonus("ac", 1)}`)
	f.Add(`local t <const> = {} for k, v in pairs({a = 1}) do t[v] = k end goto x ::x:: return t[1]`)
	f.Fuzz(func(t *testing.T, body string) {
		vm := New()
		s, err := vm.Load("Fuzz", "function character.sheet(c) "+body+"\nend")
		if err != nil {
			return
		}
		c := &Object{Name: "c", Get: func(n string) (any, error) {
			if n != "level" {
				return nil, ErrNoField
			}
			return 5, nil
		},
			Methods: map[string]Func{"bonus": func(a []any) (any, error) { return len(a), nil }}}
		start := time.Now()
		_, err = s.Call("character.sheet", []any{c})
		if took := time.Since(start); took > 5*time.Second {
			t.Error("took", took)
		}
		if err != nil && strings.Contains(err.Error(), "engine failed") {
			t.Error(err)
		}
	})
}
