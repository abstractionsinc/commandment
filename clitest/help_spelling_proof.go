package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// The same typed traversal owns equality and the first reportable difference.
// No caller-provided full structural field becomes a renderable failure field.
func proveHelpSpelling(subject evaluationField, name string, expected, actual cli.FlagSpelling) evaluationResult {
	if r := spellingFact(subject, name+" kind", expected.Kind, actual.Kind); r.status != evaluationProved {
		return r
	}
	if expected.Text != actual.Text {
		return publicTextMismatch(subject, name+" text", expected.Text, actual.Text)
	}
	if r := spellingFact(subject, name+" value-mode", expected.ValueMode, actual.ValueMode); r.status != evaluationProved {
		return r
	}
	if r := spellingFact(subject, name+" sensitive", expected.Sensitive, actual.Sensitive); r.status != evaluationProved {
		return r
	}
	for i := range max(len(expected.ValueForms), len(actual.ValueForms)) {
		path := fmt.Sprintf("%s value-form %d", name, i)
		if i == len(expected.ValueForms) {
			field := evaluationText(path)
			want := evaluationText("absent")
			seenText := fmt.Sprint(actual.ValueForms[i])
			seen := evaluationText(seenText)
			return propertyMismatch(subject, field, want, seen)
		}
		if i == len(actual.ValueForms) {
			field := evaluationText(path)
			wantText := fmt.Sprint(expected.ValueForms[i])
			want := evaluationText(wantText)
			seen := evaluationText("absent")
			return propertyMismatch(subject, field, want, seen)
		}
		if r := spellingFact(subject, path, expected.ValueForms[i], actual.ValueForms[i]); r.status != evaluationProved {
			return r
		}
	}
	protected := expected.Sensitive || actual.Sensitive
	if r := proveSpellingContribution(subject, name+" fixed-value", expected.FixedValue, actual.FixedValue, protected); r.status != evaluationProved {
		return r
	}
	return proveSpellingContribution(subject, name+" implicit-value", expected.ImplicitValue, actual.ImplicitValue, protected)
}

func spellingFact[T comparable](subject evaluationField, name string, expected, actual T) evaluationResult {
	if expected == actual {
		return provedResult
	}
	field := evaluationText(name)
	wantText := fmt.Sprint(expected)
	want := evaluationText(wantText)
	seenText := fmt.Sprint(actual)
	seen := evaluationText(seenText)
	return propertyMismatch(subject, field, want, seen)
}

func spellingPresence(subject evaluationField, name string, expected, actual bool) evaluationResult {
	if expected == actual {
		return provedResult
	}
	field := evaluationText(name + " present")
	want := evaluationBool(expected)
	seen := evaluationBool(actual)
	return propertyMismatch(subject, field, want, seen)
}

func spellingType(subject evaluationField, name string, expected, actual cli.ValueType) evaluationResult {
	if r := spellingFact(subject, name+" kind", expected.Kind, actual.Kind); r.status != evaluationProved {
		return r
	}
	if expected.Name != actual.Name {
		return publicTextMismatch(subject, name+" name", expected.Name, actual.Name)
	}
	return provedResult
}

func protectedSpellingDifference(subject evaluationField, name string) evaluationResult {
	field := evaluationText(name)
	want := evaluationText("requested protected or unavailable contribution")
	seen := evaluationText("different protected or unavailable contribution")
	return propertyMismatch(subject, field, want, seen)
}

func proveSpellingLiteral(subject evaluationField, name string, expected, actual cli.ValueLiteral, protected bool) evaluationResult {
	if expected == actual {
		return provedResult
	}
	if protected {
		return protectedSpellingDifference(subject, name)
	}
	if r := spellingType(subject, name+" type", expected.Type, actual.Type); r.status != evaluationProved {
		return r
	}
	if r := spellingFact(subject, name+" sensitive", expected.Sensitive, actual.Sensitive); r.status != evaluationProved {
		return r
	}
	if r := spellingFact(subject, name+" redacted", expected.Redacted, actual.Redacted); r.status != evaluationProved {
		return r
	}
	if expected.Sensitive || actual.Sensitive || expected.Redacted || actual.Redacted {
		return protectedSpellingDifference(subject, name)
	}
	return publicTextMismatch(subject, name+" text", expected.Text, actual.Text)
}

func literalProtected(v cli.ValueLiteral) bool { return v.Sensitive || v.Redacted }

func literalsProtected(v []cli.ValueLiteral) bool {
	return slices.ContainsFunc(v, literalProtected)
}

func entriesProtected(v []cli.ValueKeyedEntry) bool {
	protected := func(entry cli.ValueKeyedEntry) bool {
		if literalProtected(entry.Key) {
			return true
		}
		hidden := literalProtected(entry.Value)
		return hidden
	}
	return slices.ContainsFunc(v, protected)
}

func proveSpellingContribution(subject evaluationField, name string, expected, actual *cli.ValueDefault, protected bool) evaluationResult {
	if r := spellingPresence(subject, name, expected != nil, actual != nil); r.status != evaluationProved {
		return r
	}
	if expected == nil {
		return provedResult
	}
	if r := spellingFact(subject, name+" sensitive", expected.Sensitive, actual.Sensitive); r.status != evaluationProved {
		return r
	}
	if r := spellingFact(subject, name+" redacted", expected.Redacted, actual.Redacted); r.status != evaluationProved {
		return r
	}
	if r := spellingFact(subject, name+" has-representation", expected.HasRepresentation, actual.HasRepresentation); r.status != evaluationProved {
		return r
	}
	// For an unavailable or protected carrier, type and shape are public only
	// where the actual contract authorizes them. Compare all actual branches
	// even in unusual caller-held DTOs; never normalize equality.
	protected = protected || expected.Sensitive || actual.Sensitive || expected.Redacted || actual.Redacted || !expected.HasRepresentation || !actual.HasRepresentation
	if r := spellingPresence(subject, name+" scalar", expected.Scalar != nil, actual.Scalar != nil); r.status != evaluationProved {
		return r
	}
	if expected.Scalar != nil {
		if r := proveSpellingLiteral(subject, name+" scalar", *expected.Scalar, *actual.Scalar, protected); r.status != evaluationProved {
			return r
		}
	}
	if r := proveSpellingSequence(subject, name+" sequence", expected.Sequence, actual.Sequence, protected); r.status != evaluationProved {
		return r
	}
	return proveSpellingKeyed(subject, name+" keyed", expected.Keyed, actual.Keyed, protected)
}

func proveSpellingSequence(subject evaluationField, name string, expected, actual *cli.ValueSequenceLiteral, protected bool) evaluationResult {
	if r := spellingPresence(subject, name, expected != nil, actual != nil); r.status != evaluationProved {
		return r
	}
	if expected == nil {
		return provedResult
	}
	if protected && expected.ElementType != actual.ElementType {
		return protectedSpellingDifference(subject, name)
	}
	if d := spellingType(subject, name+" element type", expected.ElementType, actual.ElementType); d.status != evaluationProved {
		return d
	}
	if len(expected.Elements) != len(actual.Elements) {
		hidden := protected
		if !hidden {
			hidden = literalsProtected(expected.Elements)
		}
		if !hidden {
			hidden = literalsProtected(actual.Elements)
		}
		if hidden {
			return protectedSpellingDifference(subject, name)
		}
		return spellingFact(subject, name+" count", len(expected.Elements), len(actual.Elements))
	}
	for i, element := range expected.Elements {
		if element == actual.Elements[i] {
			continue
		}
		hidden := protected
		if !hidden {
			hidden = literalsProtected(expected.Elements)
		}
		if !hidden {
			hidden = literalsProtected(actual.Elements)
		}
		path := name
		if !hidden {
			path = fmt.Sprintf("%s element %d", name, i)
		}
		if d := proveSpellingLiteral(subject, path, element, actual.Elements[i], hidden); d.status != evaluationProved {
			return d
		}
	}
	return provedResult
}

func proveSpellingKeyed(subject evaluationField, name string, expected, actual *cli.ValueKeyedLiteral, protected bool) evaluationResult {
	if r := spellingPresence(subject, name, expected != nil, actual != nil); r.status != evaluationProved {
		return r
	}
	if expected == nil {
		return provedResult
	}
	if protected && (expected.KeyType != actual.KeyType || expected.ValueType != actual.ValueType) {
		return protectedSpellingDifference(subject, name)
	}
	if d := spellingType(subject, name+" key type", expected.KeyType, actual.KeyType); d.status != evaluationProved {
		return d
	}
	if d := spellingType(subject, name+" value type", expected.ValueType, actual.ValueType); d.status != evaluationProved {
		return d
	}
	if len(expected.Entries) != len(actual.Entries) {
		hidden := protected
		if !hidden {
			hidden = entriesProtected(expected.Entries)
		}
		if !hidden {
			hidden = entriesProtected(actual.Entries)
		}
		if hidden {
			return protectedSpellingDifference(subject, name)
		}
		return spellingFact(subject, name+" count", len(expected.Entries), len(actual.Entries))
	}
	for i, entry := range expected.Entries {
		if entry == actual.Entries[i] {
			continue
		}
		hidden := protected
		if !hidden {
			hidden = entriesProtected(expected.Entries)
		}
		if !hidden {
			hidden = entriesProtected(actual.Entries)
		}
		path := name
		if !hidden {
			path = fmt.Sprintf("%s entry %d", name, i)
		}
		if d := proveSpellingLiteral(subject, path+" key", entry.Key, actual.Entries[i].Key, hidden); d.status != evaluationProved {
			return d
		}
		if d := proveSpellingLiteral(subject, path+" value", entry.Value, actual.Entries[i].Value, hidden); d.status != evaluationProved {
			return d
		}
	}
	return provedResult
}

// HelpPageFlagSpellingLocator identifies a Help flag-spelling node through exact spelling, ordered flag membership, or
// the public replacement relation.
// HelpPage.FlagSpellings is an identity map rather than an ordering source; ordered spelling traversal comes from a
// HelpFlag.FlagSpellings relationship.
// Its zero value is invalid.
type HelpPageFlagSpellingLocator struct {
	_          [0]func()
	coordinate helpFlagSpellingCoordinate
}

// HelpFlagSpelling returns a flag-spelling locator that requires one exact spelling-text match in the HelpPage spelling
// map.
func HelpFlagSpelling(spelling string) HelpPageFlagSpellingLocator {
	coordinate := helpFlagSpellingByText{
		text: spelling,
	}
	locator := HelpPageFlagSpellingLocator{
		coordinate: coordinate,
	}
	return locator
}

// Exists returns a Help presentation expectation that the located help flag spelling resolves to exactly one row;
// ambiguous selectors do not count as existence.
func (l HelpPageFlagSpellingLocator) Exists() HelpPresentationExpectation {
	expectation := helpFlagSpellingExistence{
		spelling: l,
		exists:   true,
	}
	return expectation
}

// DoesNotExist returns a Help presentation expectation that the located help flag spelling is absent; ambiguous or
// invalid selectors fail rather than checking absence.
func (l HelpPageFlagSpellingLocator) DoesNotExist() HelpPresentationExpectation {
	expectation := helpFlagSpellingExistence{
		spelling: l,
		exists:   false,
	}
	return expectation
}

// Spelling returns a Help presentation expectation that the located help flag spelling has exact public FlagSpelling
// value equal to expected.
func (l HelpPageFlagSpellingLocator) Spelling(expected cli.FlagSpelling) HelpPresentationExpectation {
	expected = snapshotFlagSpelling(expected)
	expectation := helpFlagSpellingValue{
		spelling: l,
		expected: expected,
	}
	return expectation
}

// Lifecycle returns a Help presentation expectation that the located help flag spelling has LifecycleState exactly
// equal to expected.
func (l HelpPageFlagSpellingLocator) Lifecycle(expected cli.LifecycleState) HelpPresentationExpectation {
	expectation := helpFlagSpellingLifecycle{
		spelling:  l,
		lifecycle: expected,
	}
	return expectation
}

// Replacement returns a locator that follows the located help flag spelling's direct public Replacement relation. It
// does not chase beyond the direct replacement relation.
func (l HelpPageFlagSpellingLocator) Replacement() HelpPageFlagSpellingLocator {
	coordinate := helpFlagSpellingReplacement{
		parent: l,
	}
	locator := HelpPageFlagSpellingLocator{
		coordinate: coordinate,
	}
	return locator
}

// NotReplaced returns a Help presentation expectation that the located help flag spelling has no direct Replacement
// relation.
func (l HelpPageFlagSpellingLocator) NotReplaced() HelpPresentationExpectation {
	expectation := helpFlagSpellingNotReplaced{
		spelling: l,
	}
	return expectation
}

func (l HelpPageFlagSpellingLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectFlagSpelling, observationInvalidLocator)
	return label, detail
}

func (l HelpPageFlagSpellingLocator) valid() bool {
	switch c := l.coordinate.(type) {
	case helpFlagSpellingByText:
		return true
	case helpFlagSpellingInFlag:
		if c.index < 0 {
			return false
		}
		return c.flag.valid()
	case helpFlagSpellingReplacement:
		return c.parent.valid()
	default:
		return false
	}
}

type helpFlagSpellingCoordinate interface{ helpFlagSpellingCoordinate() }

type (
	helpFlagSpellingByText struct{ text string }
	helpFlagSpellingInFlag struct {
		flag  HelpPageFlagLocator
		index int
	}
	helpFlagSpellingReplacement struct{ parent HelpPageFlagSpellingLocator }
)

func (helpFlagSpellingByText) helpFlagSpellingCoordinate()      {}
func (helpFlagSpellingInFlag) helpFlagSpellingCoordinate()      {}
func (helpFlagSpellingReplacement) helpFlagSpellingCoordinate() {}

func helpSpellingDetailsComplete(page cli.HelpPage) bool {
	for _, group := range page.FlagGroups {
		for _, flag := range group.Flags {
			for _, id := range ordinaryHelpSpellings(flag) {
				if _, ok := page.FlagSpellings[id]; !ok {
					return false
				}
			}
		}
	}
	// Every retained node is visited. Checking its direct replacement target
	// suffices to establish detail closure, without walking replacement chains.
	for _, spelling := range page.FlagSpellings {
		if spelling.Replacement != 0 {
			if _, ok := page.FlagSpellings[spelling.Replacement]; !ok {
				return false
			}
		}
	}
	return true
}

func (l HelpPageFlagSpellingLocator) resolve(page cli.HelpPage) resolution[cli.HelpFlagSpelling] {
	subject := l.label()
	r := resolution[cli.HelpFlagSpelling]{
		subject: subject,
	}
	switch coordinate := l.coordinate.(type) {
	case helpFlagSpellingReplacement:
		valueResult := coordinate.parent.resolve(page)
		if valueResult.status != resolutionFound {
			return valueResult.project(cli.HelpFlagSpelling{}, subject)
		}
		value := valueResult.value
		if value.Replacement == 0 {
			r.status = resolutionAbsent
			r.detail = evaluationText("replacement flag spelling is absent")
			return r
		}
		replacement, ok := page.FlagSpellings[value.Replacement]
		if !ok {
			r.status = resolutionNotProvable
			r.detail = evaluationText("replacement flag spelling detail is missing")
			return r
		}
		r.value = replacement
		r.status = resolutionFound
		return r
	case helpFlagSpellingInFlag:
		flagResult := coordinate.flag.resolve(page)
		if flagResult.status != resolutionFound {
			return flagResult.project(cli.HelpFlagSpelling{}, subject)
		}
		flag := flagResult.value
		spellings := ordinaryHelpSpellings(flag)
		if coordinate.index >= len(spellings) {
			r.status = resolutionAbsent
			r.detail = observed(subjectFlagSpelling, observationAbsent)
			return r
		}
		value, ok := page.FlagSpellings[spellings[coordinate.index]]
		if !ok {
			r.status = resolutionNotProvable
			r.detail = evaluationText("ordered flag spelling detail is missing")
			return r
		}
		r.value = value
		r.status = resolutionFound
		return r
	case helpFlagSpellingByText:
		var first cli.HelpFlagSpelling
		var count int
		for _, value := range page.FlagSpellings {
			if value.Spelling.Text == coordinate.text {
				if count == 0 {
					first = value
				}
				count++
			}
		}
		if count > 1 {
			r.status = resolutionAmbiguous
			text := fmt.Sprintf("flag spelling matches %d subjects", count)
			r.detail = evaluationText(text)
			return r
		}
		if !helpSpellingDetailsComplete(page) {
			detail := evaluationText("flag spelling lookup has missing spelling detail")
			if count == 1 {
				r.value = first
				r.status = resolutionNotProvable
				r.detail = detail
				return r
			}
			r.status = resolutionNotProvable
			r.detail = detail
			return r
		}
		if count == 1 {
			r.value = first
			r.status = resolutionFound
			return r
		}
		r.status = resolutionAbsent
		r.detail = observed(subjectFlagSpelling, observationAbsent)
		return r
	default:
		r.status = resolutionInvalid
		r.detail = evaluationText("flag spelling locator is invalid")
		return r
	}
}

func (l HelpPageFlagSpellingLocator) label() evaluationField {
	label := evaluationText("help flag spelling")
	switch coordinate := l.coordinate.(type) {
	case helpFlagSpellingByText:
		return subjectNamed(label, coordinate.text)
	case helpFlagSpellingInFlag:
		flag := coordinate.flag.label()
		name := subjectAt(label, coordinate.index)
		return qualifySubject(flag, name)
	case helpFlagSpellingReplacement:
		parent := coordinate.parent.label()
		replacement := evaluationText("replacement")
		return qualifySubject(parent, replacement)
	default:
		return label
	}
}
