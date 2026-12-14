package clitest

import (
	"fmt"

	"github.com/abstractionsinc/commandment/cli"
)

type helpDomainEntryKind struct {
	entry HelpPageValueDomainEntryLocator
	kind  cli.ValueDomainEntryKind
}

func (helpDomainEntryKind) helpPresentationExpectation() {}

func (e helpDomainEntryKind) invalid() (evaluationResult, bool) {
	expected := evaluationText("help value-domain entry property")
	return coordinateFailure(e.entry, expected)
}

func (e helpDomainEntryKind) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.entry.resolve(page)
	entry := r.value
	if r.status == resolutionFound && (entry.Kind == e.kind) {
		return provedResult
	}

	name := evaluationText("kind")
	wantText := fmt.Sprint(e.kind)
	want := evaluationText(wantText)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seenText := fmt.Sprint(entry.Kind)
	seen := evaluationText(seenText)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpDomainEntryName struct {
	entry HelpPageValueDomainEntryLocator
	text  string
}

func (helpDomainEntryName) helpPresentationExpectation() {}

func (e helpDomainEntryName) invalid() (evaluationResult, bool) {
	expected := evaluationText("help value-domain entry property")
	return coordinateFailure(e.entry, expected)
}

func (e helpDomainEntryName) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.entry.resolve(page)
	entry := r.value
	if r.status == resolutionFound && (entry.Name == e.text) {
		return provedResult
	}

	name := evaluationText("name")
	want := evaluationText(e.text)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seen := evaluationText(entry.Name)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpDomainEntryDescription struct {
	entry HelpPageValueDomainEntryLocator
	text  string
}

func (helpDomainEntryDescription) helpPresentationExpectation() {}

func (e helpDomainEntryDescription) invalid() (evaluationResult, bool) {
	expected := evaluationText("help value-domain entry property")
	return coordinateFailure(e.entry, expected)
}

func (e helpDomainEntryDescription) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.entry.resolve(page)
	entry := r.value
	if r.status == resolutionFound && (entry.Description == e.text) {
		return provedResult
	}

	name := evaluationText("description")
	want := evaluationText(e.text)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seen := evaluationText(entry.Description)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpDomainEntryLifecycle struct {
	entry     HelpPageValueDomainEntryLocator
	lifecycle cli.LifecycleState
}

func (helpDomainEntryLifecycle) helpPresentationExpectation() {}

func (e helpDomainEntryLifecycle) invalid() (evaluationResult, bool) {
	expected := evaluationText("help value-domain entry property")
	return coordinateFailure(e.entry, expected)
}

func (e helpDomainEntryLifecycle) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.entry.resolve(page)
	entry := r.value
	if r.status == resolutionFound && (entry.LifecycleState == e.lifecycle) {
		return provedResult
	}

	name := evaluationText("lifecycle")
	wantText := fmt.Sprint(e.lifecycle)
	want := evaluationText(wantText)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seenText := fmt.Sprint(entry.LifecycleState)
	seen := evaluationText(seenText)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpDomainEntryNoCanonical struct {
	entry HelpPageValueDomainEntryLocator
}

func (helpDomainEntryNoCanonical) helpPresentationExpectation() {}

func (e helpDomainEntryNoCanonical) invalid() (evaluationResult, bool) {
	expected := evaluationText("help value-domain entry property")
	return coordinateFailure(e.entry, expected)
}

func (e helpDomainEntryNoCanonical) requirement() evaluationField {
	return evaluationText("canonical absent")
}

func (e helpDomainEntryNoCanonical) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.entry.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	entry := r.value
	if entry.Canonical == 0 {
		return provedResult
	}
	want := evaluationText("canonical absent")
	actual := evaluationText("canonical relation is present")
	return disprovedResult(r.subject, want, actual)
}

type helpDomainEntryNotReplaced struct {
	entry HelpPageValueDomainEntryLocator
}

func (helpDomainEntryNotReplaced) helpPresentationExpectation() {}

func (e helpDomainEntryNotReplaced) invalid() (evaluationResult, bool) {
	expected := evaluationText("help value-domain entry property")
	return coordinateFailure(e.entry, expected)
}

func (e helpDomainEntryNotReplaced) requirement() evaluationField {
	return evaluationText("replacement absent")
}

func (e helpDomainEntryNotReplaced) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.entry.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	entry := r.value
	if entry.Replacement == 0 {
		return provedResult
	}
	want := evaluationText("replacement absent")
	actual := evaluationText("replacement relation is present")
	return disprovedResult(r.subject, want, actual)
}

type helpDomainEntryExistence struct {
	entry  HelpPageValueDomainEntryLocator
	exists bool
}

func (helpDomainEntryExistence) helpPresentationExpectation() {}

func (e helpDomainEntryExistence) invalid() (evaluationResult, bool) {
	expected := evaluationText("help value-domain entry property")
	return coordinateFailure(e.entry, expected)
}

func (e helpDomainEntryExistence) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.entry.resolve(page)
	return helpExistence(r, e.exists)
}

// HelpPageValueDomainEntryLocator identifies a locale-selected Help value-domain entry through exact name, an ordered
// term/flag domain-use relationship, or canonical/replacement relations.
// The locator follows HelpPage.ValueDomainEntries closure but does not treat closure-only entries as independently
// rendered rows or create a replacement model beyond the direct public relations.
// Its zero value is invalid.
type HelpPageValueDomainEntryLocator struct {
	_          [0]func()
	coordinate helpDomainEntryCoordinate
}

// HelpValueDomainEntry returns a value-domain-entry locator that requires one exact name match in the HelpPage
// value-domain-entry map.
func HelpValueDomainEntry(name string) HelpPageValueDomainEntryLocator {
	coordinate := helpDomainByName{
		name: name,
	}
	locator := HelpPageValueDomainEntryLocator{
		coordinate: coordinate,
	}
	return locator
}

// Exists returns a Help presentation expectation that the located help value-domain entry resolves to exactly one row;
// ambiguous selectors do not count as existence.
func (l HelpPageValueDomainEntryLocator) Exists() HelpPresentationExpectation {
	expectation := helpDomainEntryExistence{
		entry:  l,
		exists: true,
	}
	return expectation
}

// DoesNotExist returns a Help presentation expectation that the located help value-domain entry is absent; ambiguous or
// invalid selectors fail rather than checking absence.
func (l HelpPageValueDomainEntryLocator) DoesNotExist() HelpPresentationExpectation {
	expectation := helpDomainEntryExistence{
		entry:  l,
		exists: false,
	}
	return expectation
}

// Kind returns a Help presentation expectation that the located help value-domain entry has Kind exactly equal to
// expected.
func (l HelpPageValueDomainEntryLocator) Kind(expected cli.ValueDomainEntryKind) HelpPresentationExpectation {
	expectation := helpDomainEntryKind{
		entry: l,
		kind:  expected,
	}
	return expectation
}

// Name returns a Help presentation expectation that the located help value-domain entry has Name exactly equal to
// expected.
func (l HelpPageValueDomainEntryLocator) Name(expected string) HelpPresentationExpectation {
	expectation := helpDomainEntryName{
		entry: l,
		text:  expected,
	}
	return expectation
}

// Description returns a Help presentation expectation that the located help value-domain entry has Description exactly
// equal to expected.
func (l HelpPageValueDomainEntryLocator) Description(expected string) HelpPresentationExpectation {
	expectation := helpDomainEntryDescription{
		entry: l,
		text:  expected,
	}
	return expectation
}

// Lifecycle returns a Help presentation expectation that the located help value-domain entry has LifecycleState exactly
// equal to expected.
func (l HelpPageValueDomainEntryLocator) Lifecycle(expected cli.LifecycleState) HelpPresentationExpectation {
	expectation := helpDomainEntryLifecycle{
		entry:     l,
		lifecycle: expected,
	}
	return expectation
}

// Canonical returns a locator that follows the located Help value-domain entry's direct public Canonical relation.
func (l HelpPageValueDomainEntryLocator) Canonical() HelpPageValueDomainEntryLocator {
	coordinate := helpDomainCanonical{
		parent: l,
	}
	entry := HelpPageValueDomainEntryLocator{
		coordinate: coordinate,
	}
	return entry
}

// NoCanonical returns a Help presentation expectation that the located Help value-domain entry has no Canonical
// relation.
func (l HelpPageValueDomainEntryLocator) NoCanonical() HelpPresentationExpectation {
	expectation := helpDomainEntryNoCanonical{
		entry: l,
	}
	return expectation
}

// Replacement returns a locator that follows the located help value-domain entry's direct public Replacement relation.
// It does not chase beyond the direct replacement relation.
func (l HelpPageValueDomainEntryLocator) Replacement() HelpPageValueDomainEntryLocator {
	coordinate := helpDomainReplacement{
		parent: l,
	}
	entry := HelpPageValueDomainEntryLocator{
		coordinate: coordinate,
	}
	return entry
}

// NotReplaced returns a Help presentation expectation that the located help value-domain entry has no direct
// Replacement relation.
func (l HelpPageValueDomainEntryLocator) NotReplaced() HelpPresentationExpectation {
	expectation := helpDomainEntryNotReplaced{
		entry: l,
	}
	return expectation
}

func (l HelpPageValueDomainEntryLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectValueDomainEntry, observationInvalidLocator)
	return label, detail
}

func (l HelpPageValueDomainEntryLocator) valid() bool {
	switch c := l.coordinate.(type) {
	case helpDomainByName:
		return true
	case helpDomainFromTerm:
		if c.index < 0 {
			return false
		}
		if !validDomainUse(c.kind) {
			return false
		}

		return c.term.valid()
	case helpDomainFromFlag:
		if c.index < 0 {
			return false
		}
		if !validDomainUse(c.kind) {
			return false
		}

		return c.flag.valid()
	case helpDomainCanonical:
		return c.parent.valid()
	case helpDomainReplacement:
		return c.parent.valid()
	default:
		return false
	}
}

type helpDomainEntryCoordinate interface{ helpDomainEntryCoordinate() }

type (
	helpDomainByName   struct{ name string }
	helpDomainFromTerm struct {
		term  HelpPageArgumentTermLocator
		kind  cli.ValueDomainUseKind
		index int
	}
	helpDomainFromFlag struct {
		flag  HelpPageFlagLocator
		kind  cli.ValueDomainUseKind
		index int
	}
	helpDomainCanonical struct {
		parent HelpPageValueDomainEntryLocator
	}
	helpDomainReplacement struct {
		parent HelpPageValueDomainEntryLocator
	}
)

func (helpDomainByName) helpDomainEntryCoordinate()      {}
func (helpDomainFromTerm) helpDomainEntryCoordinate()    {}
func (helpDomainFromFlag) helpDomainEntryCoordinate()    {}
func (helpDomainCanonical) helpDomainEntryCoordinate()   {}
func (helpDomainReplacement) helpDomainEntryCoordinate() {}

// The relationship is selected by the already typed coordinate rather than
// transmitting its kind again as an unrelated positional mode.
type helpEntryRelation interface {
	relationParent() HelpPageValueDomainEntryLocator
	relatedID(entry cli.HelpValueDomainEntry) cli.ValueDomainEntryID
}

func (c helpDomainCanonical) relationParent() HelpPageValueDomainEntryLocator { return c.parent }

func (c helpDomainReplacement) relationParent() HelpPageValueDomainEntryLocator { return c.parent }

func (helpDomainCanonical) relatedID(entry cli.HelpValueDomainEntry) cli.ValueDomainEntryID {
	return entry.Canonical
}

func (helpDomainReplacement) relatedID(entry cli.HelpValueDomainEntry) cli.ValueDomainEntryID {
	return entry.Replacement
}

func helpDomainDetailsComplete(page cli.HelpPage) bool {
	completeUse := func(uses []cli.HelpValueDomainUse) bool {
		for _, use := range uses {
			for _, id := range use.Entries {
				if _, ok := page.ValueDomainEntries[id]; !ok {
					return false
				}
			}
		}
		return true
	}
	for _, group := range page.FlagGroups {
		for _, flag := range group.Flags {
			if !completeUse(flag.ValueDomainUses) {
				return false
			}
		}
	}
	for _, form := range page.ArgumentForms {
		for _, term := range form.Terms {
			if !completeUse(term.ValueDomainUses) {
				return false
			}
		}
	}
	for _, entry := range page.ValueDomainEntries {
		if entry.Canonical != 0 {
			if _, ok := page.ValueDomainEntries[entry.Canonical]; !ok {
				return false
			}
		}
		if entry.Replacement != 0 {
			if _, ok := page.ValueDomainEntries[entry.Replacement]; !ok {
				return false
			}
		}
	}
	return true
}

func helpDomainEntryCount(uses []cli.HelpValueDomainUse, kind cli.ValueDomainUseKind) int {
	var count int
	for _, use := range uses {
		if use.Kind == kind {
			count += len(use.Entries)
		}
	}
	return count
}

func helpDomainEntry(uses []cli.HelpValueDomainUse, kind cli.ValueDomainUseKind, index int, page cli.HelpPage, subject evaluationField) resolution[cli.HelpValueDomainEntry] {
	r := resolution[cli.HelpValueDomainEntry]{
		subject: subject,
	}
	for _, use := range uses {
		if use.Kind != kind {
			continue
		}
		if index >= len(use.Entries) {
			index -= len(use.Entries)
			continue
		}
		value, ok := page.ValueDomainEntries[use.Entries[index]]
		if !ok {
			r.status = resolutionNotProvable
			r.detail = evaluationText("ordered value-domain entry detail is missing")
			return r
		}
		r.value = value
		r.status = resolutionFound
		return r
	}
	r.status = resolutionAbsent
	r.detail = observed(subjectValueDomainEntry, observationAbsent)
	return r
}

func helpDomainRelation(relation helpEntryRelation, page cli.HelpPage, subject evaluationField) resolution[cli.HelpValueDomainEntry] {
	r := resolution[cli.HelpValueDomainEntry]{
		subject: subject,
	}
	parent := relation.relationParent()
	value := parent.resolve(page)
	if value.status != resolutionFound {
		return value.project(cli.HelpValueDomainEntry{}, subject)
	}
	id := relation.relatedID(value.value)
	if id == 0 {
		r.status = resolutionAbsent
		r.detail = evaluationText("related value-domain entry is absent")
		return r
	}
	related, ok := page.ValueDomainEntries[id]
	if !ok {
		r.status = resolutionNotProvable
		r.detail = evaluationText("related value-domain entry detail is missing")
		return r
	}
	r.value = related
	r.status = resolutionFound
	return r
}

func (l HelpPageValueDomainEntryLocator) resolve(page cli.HelpPage) resolution[cli.HelpValueDomainEntry] {
	subject := l.label()
	r := resolution[cli.HelpValueDomainEntry]{
		subject: subject,
	}
	switch coordinate := l.coordinate.(type) {
	case helpDomainCanonical:
		return helpDomainRelation(coordinate, page, subject)
	case helpDomainReplacement:
		return helpDomainRelation(coordinate, page, subject)
	case helpDomainFromTerm:
		termResult := coordinate.term.resolve(page)
		if termResult.status != resolutionFound {
			return termResult.project(cli.HelpValueDomainEntry{}, subject)
		}
		term := termResult.value
		return helpDomainEntry(term.ValueDomainUses, coordinate.kind, coordinate.index, page, subject)
	case helpDomainFromFlag:
		flagResult := coordinate.flag.resolve(page)
		if flagResult.status != resolutionFound {
			return flagResult.project(cli.HelpValueDomainEntry{}, subject)
		}
		flag := flagResult.value
		return helpDomainEntry(flag.ValueDomainUses, coordinate.kind, coordinate.index, page, subject)
	case helpDomainByName:
		var first cli.HelpValueDomainEntry
		var count int
		for _, value := range page.ValueDomainEntries {
			if value.Name == coordinate.name {
				if count == 0 {
					first = value
				}
				count++
			}
		}
		if count > 1 {
			r.status = resolutionAmbiguous
			text := fmt.Sprintf("value-domain name matches %d subjects", count)
			r.detail = evaluationText(text)
			return r
		}
		if !helpDomainDetailsComplete(page) {
			detail := evaluationText("value-domain lookup has missing detail")
			r.value = first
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
		r.detail = observed(subjectValueDomainEntry, observationAbsent)
		return r
	default:
		r.status = resolutionInvalid
		r.detail = evaluationText("value-domain-entry locator is invalid")
		return r
	}
}

func helpDomainUseEntryLabel(kind cli.ValueDomainUseKind, index int) evaluationField {
	var role string
	switch kind {
	case cli.ValueDomainUseDestination:
		role = "destination"
	case cli.ValueDomainUseSequenceElement:
		role = "sequence element"
	case cli.ValueDomainUseMapKey:
		role = "map key"
	case cli.ValueDomainUseMapValue:
		role = "map value"
	default:
		role = fmt.Sprintf("kind %d", kind)
	}
	label := evaluationText("help value-domain entry (" + role + ")")
	return subjectAt(label, index)
}

func (l HelpPageValueDomainEntryLocator) label() evaluationField {
	label := evaluationText("help value-domain entry")
	switch coordinate := l.coordinate.(type) {
	case helpDomainByName:
		return subjectNamed(label, coordinate.name)
	case helpDomainFromFlag:
		parent := coordinate.flag.label()
		entry := helpDomainUseEntryLabel(coordinate.kind, coordinate.index)
		return qualifySubject(parent, entry)
	case helpDomainFromTerm:
		parent := coordinate.term.label()
		entry := helpDomainUseEntryLabel(coordinate.kind, coordinate.index)
		return qualifySubject(parent, entry)
	case helpDomainCanonical:
		parent := coordinate.parent.label()
		entry := evaluationText("canonical")
		return qualifySubject(parent, entry)
	case helpDomainReplacement:
		parent := coordinate.parent.label()
		entry := evaluationText("replacement")
		return qualifySubject(parent, entry)
	default:
		return label
	}
}
