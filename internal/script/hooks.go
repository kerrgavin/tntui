package script

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Events are what character.on can have a function for: what happens to a
// character in play. internal/character says what each comes with.
var Events = []string{"damage", "zero_hp", "heal", "short_rest", "long_rest", "dawn", "spend", "cast", "condition", "switch",
	"initiative", "level_up"}

// Hooks are the functions a script can define.
var Hooks = func() []string {
	out := []string{"character.choices", "character.scores", "character.sheet", "character.attack", "character.spell", "character.actions"}
	for _, e := range Events {
		out = append(out, "character.on."+e)
	}
	return out
}()

// CheckHooks is an error if the script defines something that's never called.
func (s *Script) CheckHooks() error {
	for _, h := range s.hooks {
		if !slices.Contains(Hooks, h) {
			return &Error{Script: s.name, Message: "there's no " + h + " to define: it's one of " + strings.Join(Hooks, ", ")}
		}
	}
	return nil
}

var checkers = sync.Pool{New: func() any { return New() }}

// Check reports what's wrong with a script before it's ever called.
func Check(source string) error {
	vm := checkers.Get().(*VM)
	defer checkers.Put(vm)
	vm.StartTurn()
	s, err := vm.Load("script", source)
	if err == nil {
		err = s.CheckHooks()
	}
	var e *Error
	if errors.As(err, &e) { // without a name: there's only the one
		if e.Line > 0 {
			return fmt.Errorf("line %d: %s", e.Line, e.Message)
		}
		return errors.New(e.Message)
	}
	return err
}
