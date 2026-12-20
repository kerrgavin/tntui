package model

import "strconv"

// Class features, subclass features and subclasses are not unique by
// name|source alone, so their Ref.Name is a composite in 5etools uid order
// (see DataUtil.class.unpackUid* in 5etools-src/js/utils.js). These
// constructors apply 5etools' defaulting rules so that refs built from tags
// and refs built from data compare equal by Key.

// ClassFeatureRef builds the ref of a class feature, e.g. Action Surge at
// Fighter|XPHB level 2. Defaults: classSource → PHB, source → classSource.
func ClassFeatureRef(name, className, classSource string, level int, source string) Ref {
	if classSource == "" {
		classSource = "PHB"
	}
	if source == "" {
		source = classSource
	}
	return Ref{
		Kind:   KindClassFeature,
		Name:   name + "|" + className + "|" + classSource + "|" + strconv.Itoa(level),
		Source: source,
	}
}

// SubclassFeatureRef builds the ref of a subclass feature. Defaults:
// classSource → PHB, subclassSource → PHB, source → subclassSource.
func SubclassFeatureRef(name, className, classSource, subclassShortName, subclassSource string, level int, source string) Ref {
	if classSource == "" {
		classSource = "PHB"
	}
	if subclassSource == "" {
		subclassSource = "PHB"
	}
	if source == "" {
		source = subclassSource
	}
	return Ref{
		Kind:   KindSubclassFeature,
		Name:   name + "|" + className + "|" + classSource + "|" + subclassShortName + "|" + subclassSource + "|" + strconv.Itoa(level),
		Source: source,
	}
}

// SubclassRef builds the ref of a subclass, identified by its short name and
// parent class. Defaults: classSource → PHB, source → PHB.
func SubclassRef(shortName, className, classSource, source string) Ref {
	if classSource == "" {
		classSource = "PHB"
	}
	if source == "" {
		source = "PHB"
	}
	return Ref{Kind: KindSubclass, Name: shortName + "|" + className + "|" + classSource, Source: source}
}

// DisplayName returns the human-readable name: Name up to the first pipe,
// which strips the composite parts of feature and subclass refs.
func (r Ref) DisplayName() string {
	for i := 0; i < len(r.Name); i++ {
		if r.Name[i] == '|' {
			return r.Name[:i]
		}
	}
	return r.Name
}
