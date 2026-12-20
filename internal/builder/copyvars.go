package builder

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/textutil"
)

// <$variable$> placeholders in template mods, resolved against the entity
// being built (DataUtil.generic.variableResolver). A placeholder is
// "<$mode__detail$>"; unknown modes are left as they are.

var variableRE = regexp.MustCompile(`<\$([^$]+)\$>`)

// resolveVariables replaces placeholders in every string of v.
func resolveVariables(v any, ent map[string]any) (any, error) {
	var firstErr error
	out := mapStrings(deepCopy(v), func(s string) string {
		return variableRE.ReplaceAllStringFunc(s, func(m string) string {
			mode, detail, _ := strings.Cut(variableRE.FindStringSubmatch(m)[1], "__")
			r, err := resolveVariable(mode, detail, ent)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				return m
			}
			return r
		})
	})
	return out, firstErr
}

var abilities = map[string]bool{"str": true, "dex": true, "con": true, "int": true, "wis": true, "cha": true}

func abilityMod(ent map[string]any, ability string) int {
	score, _ := jsNumber(ent[ability])
	return int(math.Floor((score - 10) / 2))
}

func resolveVariable(mode, detail string, ent map[string]any) (string, error) {
	needAbility := func() error {
		if !abilities[detail] {
			return fmt.Errorf("unknown ability score %q in <$%s__%s$>", detail, mode, detail)
		}
		return nil
	}
	switch mode {
	case "name":
		return stringOf(ent["name"]), nil
	case "short_name":
		return shortName(ent, false), nil
	case "title_short_name":
		return shortName(ent, true), nil
	case "dc", "spell_dc":
		if err := needAbility(); err != nil {
			return "", err
		}
		return strconv.Itoa(8 + abilityMod(ent, detail) + crToPB(ent["cr"])), nil
	case "to_hit":
		if err := needAbility(); err != nil {
			return "", err
		}
		total := crToPB(ent["cr"]) + abilityMod(ent, detail)
		if total >= 0 {
			return "+" + strconv.Itoa(total), nil
		}
		return strconv.Itoa(total), nil
	case "damage_mod":
		if err := needAbility(); err != nil {
			return "", err
		}
		switch total := abilityMod(ent, detail); {
		case total == 0:
			return "", nil
		case total > 0:
			return " + " + strconv.Itoa(total), nil
		default:
			return " - " + strconv.Itoa(-total), nil
		}
	case "damage_avg":
		expr := abilityWordRE.ReplaceAllStringFunc(detail, func(m string) string {
			return strconv.Itoa(abilityMod(ent, strings.ToLower(m)))
		})
		expr = sizeMultRE.ReplaceAllString(expr, strconv.Itoa(sizeMult(ent)))
		v, err := evalMath(cleanMath(expr))
		if err != nil {
			return "", fmt.Errorf("<$damage_avg__%s$>: %w", detail, err)
		}
		return formatNumber(math.Floor(v)), nil
	case "size_mult":
		mult := sizeMult(ent)
		if detail == "" {
			return strconv.Itoa(mult), nil
		}
		v, err := evalMath(strconv.Itoa(mult) + " * " + cleanMath(detail))
		if err != nil {
			return "", fmt.Errorf("<$size_mult__%s$>: %w", detail, err)
		}
		return formatNumber(math.Floor(v)), nil
	}
	// Unknown modes stay as written.
	if detail != "" {
		return "<$" + mode + "__" + detail + "$>", nil
	}
	return "<$" + mode + "$>", nil
}

var (
	abilityWordRE = regexp.MustCompile(`(?i)\b(?:str|dex|con|int|wis|cha)\b`)
	sizeMultRE    = regexp.MustCompile(`\bsize_mult\b`)
	cleanMathRE   = regexp.MustCompile(`[^-+/*0-9.,]+`)
)

func cleanMath(s string) string { return cleanMathRE.ReplaceAllString(s, "") }

func sizeMult(ent map[string]any) int {
	size := "M"
	if arr, ok := ent["size"].([]any); ok && len(arr) > 0 {
		size = stringOf(arr[0])
	}
	switch size {
	case "L":
		return 2
	case "H":
		return 3
	case "G":
		return 4
	}
	return 1
}

// ShortName mirrors Renderer.monster.getShortName: how a monster's text
// refers to it ("the goblin", "Strahd"), or with title set the
// sentence-start form ("The goblin").
func ShortName(ent map[string]any, title bool) string { return shortName(ent, title) }

func shortName(ent map[string]any, title bool) string {
	named := truthy(ent["isNamedCreature"])
	name := stringOf(ent["name"])
	prefix := ""
	if !named {
		prefix = "the "
		if title {
			prefix = "The "
		}
	}
	switch sn := ent["shortName"].(type) {
	case bool:
		if sn {
			return prefix + name
		}
	case string:
		if sn != "" {
			switch {
			case prefix == "" && title:
				return textutil.TitleCase(sn)
			case named:
				return prefix + sn
			default:
				return prefix + strings.ToLower(sn)
			}
		}
	}
	return body.DefaultShortName(name, named, title)
}

// --- arithmetic -----------------------------------------------------------------

// evalMath evaluates + - * / over decimal numbers, with unary signs, as
// JavaScript's eval would for the cleaned expressions used in variables.
func evalMath(s string) (float64, error) {
	p := &mathParser{s: s}
	v := p.expr()
	if p.err == nil && p.i < len(p.s) {
		p.err = fmt.Errorf("unexpected %q", p.s[p.i:])
	}
	return v, p.err
}

type mathParser struct {
	s   string
	i   int
	err error
}

func (p *mathParser) expr() float64 {
	v := p.term()
	for p.err == nil && p.i < len(p.s) && (p.s[p.i] == '+' || p.s[p.i] == '-') {
		op := p.s[p.i]
		p.i++
		if r := p.term(); op == '+' {
			v += r
		} else {
			v -= r
		}
	}
	return v
}

func (p *mathParser) term() float64 {
	v := p.unary()
	for p.err == nil && p.i < len(p.s) && (p.s[p.i] == '*' || p.s[p.i] == '/') {
		op := p.s[p.i]
		p.i++
		if r := p.unary(); op == '*' {
			v *= r
		} else {
			v /= r
		}
	}
	return v
}

func (p *mathParser) unary() float64 {
	if p.i < len(p.s) && (p.s[p.i] == '-' || p.s[p.i] == '+') {
		neg := p.s[p.i] == '-'
		p.i++
		v := p.unary()
		if neg {
			return -v
		}
		return v
	}
	start := p.i
	for p.i < len(p.s) && (p.s[p.i] == '.' || (p.s[p.i] >= '0' && p.s[p.i] <= '9')) {
		p.i++
	}
	v, err := strconv.ParseFloat(p.s[start:p.i], 64)
	if err != nil && p.err == nil {
		p.err = fmt.Errorf("bad number at %q", p.s[start:])
	}
	return v
}
