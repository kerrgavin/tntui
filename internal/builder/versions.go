package builder

import (
	"fmt"
	"regexp"
	"strings"

	"tntui/internal/model"
)

// Versions: an entity may list variants of itself in "_versions" (e.g. the
// summon spirits' "Battle Familiar (Brute)"), and a monster's "variant"
// boxes may be promoted to variants (e.g. "Balor (Summoner)"). Each variant is the entity
// plus the variant's own fields and "_mod", applied like a _copy that
// preserves everything. A variant can also be an "_abstract" pattern with
// "_implementations" that fill its {{placeholders}}.
// Reference: DataUtil.generic.getVersions and _getVersion in
// 5etools-src/js/utils.js.

// ExpandVersions adds an entity to s for every variant (inline _versions
// and promoted monster variant boxes), recording the parent in VersionOf.
// Run it after ResolveCopies.
func ExpandVersions(s *Store, templates Templates) []Problem {
	var problems []Problem
	var added []*RawEntity
	for _, parent := range s.All() {
		vers, _ := parent.Data["_versions"].([]any)
		if parent.Kind == model.KindMonster {
			vers = append(append([]any{}, vers...), monsterVariantVersions(parent.Data)...)
		}
		if len(vers) == 0 {
			continue
		}
		if _, raw := parent.Data["_copy"]; raw {
			problems = append(problems, Problem{Stage: "versions", Ref: parent.Ref(), Msg: "entity is unresolved; versions skipped"})
			continue
		}
		parentRef := parent.Ref()
		for _, v := range expandVersionList(vers) {
			e, err := buildVersion(parent, v, templates)
			if err != nil {
				problems = append(problems, Problem{Stage: "versions", Ref: parentRef, Msg: err.Error()})
				continue
			}
			e.VersionOf = &parentRef
			added = append(added, e)
		}
	}
	for _, e := range added {
		if !s.add(e) {
			problems = append(problems, Problem{Stage: "versions", Ref: e.Ref(), Msg: "version duplicates an existing entity; kept the first"})
		}
	}
	return problems
}

// monsterVariantVersions mirrors DataUtil.monster._getAdditionalVersionsData:
// a monster "variant" box with a "_version" becomes a variant of the
// monster, its content appended to the property "addAs" names (the whole
// box) or "addHeadersAs" names (the box's named sub-entries).
func monsterVariantVersions(mon map[string]any) []any {
	var out []any
	variants, _ := mon["variant"].([]any)
	for _, v := range variants {
		vm, _ := v.(map[string]any)
		ver, ok := vm["_version"].(map[string]any)
		if !ok {
			continue
		}
		name := stringOf(ver["name"])
		if name == "" {
			name = stringOf(vm["name"])
		}
		source := firstNonEmpty(stringOf(ver["source"]), stringOf(vm["source"]), stringOf(mon["source"]))
		add := map[string]any{"name": name, "source": source, "variant": nil}
		cpy := deepCopy(vm).(map[string]any)
		switch {
		case stringOf(ver["addAs"]) != "":
			for _, k := range []string{"_version", "type", "source", "page"} {
				delete(cpy, k)
			}
			add["_mod"] = map[string]any{stringOf(ver["addAs"]): map[string]any{"mode": "appendArr", "items": cpy}}
		case stringOf(ver["addHeadersAs"]) != "":
			entries, _ := cpy["entries"].([]any)
			kept := []any{}
			for _, e := range entries {
				em, ok := e.(map[string]any)
				if ok && truthy(em["name"]) && truthy(em["entries"]) {
					delete(em, "type")
					delete(em, "source")
					kept = append(kept, em)
				}
			}
			add["_mod"] = map[string]any{stringOf(ver["addHeadersAs"]): map[string]any{"mode": "appendArr", "items": kept}}
		default:
			continue
		}
		out = append(out, add)
	}
	return out
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

var placeholderRE = regexp.MustCompile(`{{([^}]+)}}`)

// expandVersionList turns the raw "_versions" list into one copy-shaped
// object per variant (getVersions' _getVersions_template / _basic).
func expandVersionList(vers []any) []map[string]any {
	var out []map[string]any
	for _, v := range vers {
		ver, ok := v.(map[string]any)
		if !ok {
			continue
		}
		abstract, isAbstract := ver["_abstract"].(map[string]any)
		impls, _ := ver["_implementations"].([]any)
		if !isAbstract || len(impls) == 0 {
			cpy := deepCopy(ver).(map[string]any)
			toCopyShape(cpy)
			out = append(out, cpy)
			continue
		}
		for _, im := range impls {
			impl, _ := deepCopy(im).(map[string]any)
			tpl := deepCopy(abstract).(map[string]any)
			toCopyShape(tpl)
			if vars, ok := impl["_variables"].(map[string]any); ok {
				tpl = mapStrings(tpl, func(s string) string {
					return placeholderRE.ReplaceAllStringFunc(s, func(m string) string {
						return jsString(vars[placeholderRE.FindStringSubmatch(m)[1]])
					})
				}).(map[string]any)
				delete(impl, "_variables")
			}
			for k, x := range impl {
				tpl[k] = x
			}
			out = append(out, tpl)
		}
	}
	return out
}

// toCopyShape moves a variant's _mod and _preserve into a "_copy" object
// (_getVersions_mutExpandCopy). As in 5etools, "_templates" is referenced
// from _copy but also left on the variant, and a variant preserves every
// property unless it says otherwise.
func toCopyShape(v map[string]any) {
	c := map[string]any{"_preserve": map[string]any{"*": true}}
	if m, ok := v["_mod"]; ok {
		c["_mod"] = m
	}
	if t, ok := v["_templates"]; ok {
		c["_templates"] = t
	}
	if p, ok := v["_preserve"]; ok && truthy(p) {
		c["_preserve"] = p
	}
	delete(v, "_mod")
	delete(v, "_preserve")
	v["_copy"] = c
}

// buildVersion applies variant v to a copy of parent (_getVersion).
func buildVersion(parent *RawEntity, v map[string]any, templates Templates) (*RawEntity, error) {
	base := deepCopy(parent.Data).(map[string]any)
	for _, k := range []string{"_versions", "hasToken", "hasFluff", "hasFluffImages"} {
		delete(base, k)
	}
	// Source lists drop the variant's own source.
	for _, k := range []string{"additionalSources", "otherSources", "referenceSources"} {
		list, _ := base[k].([]any)
		var kept []any
		for _, el := range list {
			if m, ok := el.(map[string]any); !ok || !strictEqual(m["source"], v["source"]) {
				kept = append(kept, el)
			}
		}
		if len(kept) > 0 {
			base[k] = kept
		} else {
			delete(base, k)
		}
	}

	c, _ := v["_copy"].(map[string]any)
	if missing := unsupported(c); len(missing) > 0 {
		return nil, fmt.Errorf("version %v: unsupported _mod modes: %s", v["name"], strings.Join(missing, ", "))
	}
	if missing := templates.missing(parent.Kind, c); len(missing) > 0 {
		return nil, fmt.Errorf("version %v: templates not found: %s", v["name"], strings.Join(missing, ", "))
	}
	// 5etools only passes a per-kind preserve list for monsters; with
	// "_preserve": {"*": true} the lists don't matter anyway.
	errs := applyCopy(parent.Kind, base, v, templates)
	if len(errs) > 0 {
		return nil, fmt.Errorf("version %v: %v", v["name"], errs[0])
	}
	ref, err := RefOf(parent.Kind, v)
	if err != nil {
		return nil, fmt.Errorf("version: %w", err)
	}
	return &RawEntity{Kind: parent.Kind, Name: ref.Name, Source: ref.Source, File: parent.File, Data: v}, nil
}

// jsString mirrors String(v) for the values used as {{placeholder}}
// substitutions.
func jsString(v any) string {
	switch t := v.(type) {
	case nil:
		return "undefined"
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	}
	if n, ok := numberOf(v); ok {
		return formatNumber(n)
	}
	return fmt.Sprint(v)
}
