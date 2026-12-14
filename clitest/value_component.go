package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// ValueComponentLocator identifies one structural value component in Inspection
// for clitest semantic expectation. Its zero value is invalid.
type ValueComponentLocator struct {
	_          [0]func()
	coordinate componentCoordinate
}

// ValueElementLocator identifies one sequence element through its
// value-component relationship for clitest semantic expectation. Its zero value is
// invalid.
type ValueElementLocator struct{ ValueComponentLocator }

// ValueEntryLocator identifies one keyed value entry in Inspection for clitest
// semantic expectation. Its zero value is invalid.
type ValueEntryLocator struct {
	_        [0]func()
	position *entryPosition
}

type entryPosition struct {
	candidate ValueCandidateLocator
	index     int
}

// ElementsExactly returns an expectation that checks the located value has exactly the
// requested resolved sequence elements in authoritative public order.
func (l ValueLocator) ElementsExactly(elements ...ValueElementLocator) InspectionExpectation {
	elements = slices.Clone(elements)
	e := valueElements{
		value:    l,
		elements: elements,
	}
	return e
}

// InputText returns an Inspection expectation that the located value component has raw input text exactly equal to
// expected.
// Mismatch reporting suppresses observed text when the component or input is sensitive/redacted.
func (l ValueComponentLocator) InputText(expected string) InspectionExpectation {
	e := componentInputText{
		component: l,
		text:      expected,
	}
	return e
}

// Text returns an expectation that checks the component has the exact unredacted text
// representation; secret mismatch data remains redacted.
func (l ValueComponentLocator) Text(text string) InspectionExpectation {
	e := componentText{
		component: l,
		text:      text,
	}
	return e
}

// Tokens returns an expectation that checks the component has exactly the requested unredacted
// token representation; secret mismatch data remains redacted.
func (l ValueComponentLocator) Tokens(tokens ...string) InspectionExpectation {
	tokens = slices.Clone(tokens)
	e := componentTokens{
		component: l,
		tokens:    tokens,
	}
	return e
}

// Redacted returns an expectation that checks the component representation is redacted,
// distinct from its sensitivity flag.
func (l ValueComponentLocator) Redacted() InspectionExpectation {
	e := componentRedacted{
		component: l,
	}
	return e
}

// DomainEntry returns an expectation that checks the component is related to the exact
// requested value-domain entry.
func (l ValueComponentLocator) DomainEntry(entry ValueDomainEntryLocator) InspectionExpectation {
	expectation := componentDomainEntry{
		component: l,
		entry:     entry,
	}
	return expectation
}

// OriginsExactly returns an expectation that checks the component's public input origins are
// exactly the requested origins in authoritative order.
func (l ValueComponentLocator) OriginsExactly(origins ...InputOriginLocator) InspectionExpectation {
	origins = slices.Clone(origins)
	e := componentOrigins{
		component: l,
		origins:   origins,
	}
	return e
}

// Sensitive returns an expectation that checks the component is sensitive; mismatch reporting
// preserves redaction.
func (l ValueComponentLocator) Sensitive() InspectionExpectation {
	e := componentSensitive{
		component: l,
	}
	return e
}

// Key follows the public relationship to the keyed entry's key component.
func (l ValueEntryLocator) Key() ValueComponentLocator {
	coordinate := &componentInEntryKey{
		entry: l,
	}
	result := ValueComponentLocator{
		coordinate: coordinate,
	}
	return result
}

// Value follows the public relationship to the keyed entry's value component.
func (l ValueEntryLocator) Value() ValueComponentLocator {
	coordinate := &componentInEntryValue{
		entry: l,
	}
	result := ValueComponentLocator{
		coordinate: coordinate,
	}
	return result
}

type componentCoordinate interface{ componentCoordinate() }

type componentInElement struct {
	candidate ValueCandidateLocator
	index     int
}

type (
	componentInEntryKey   struct{ entry ValueEntryLocator }
	componentInEntryValue struct{ entry ValueEntryLocator }
)

func (*componentInElement) componentCoordinate()    {}
func (*componentInEntryKey) componentCoordinate()   {}
func (*componentInEntryValue) componentCoordinate() {}

type componentDomainEntry struct {
	component ValueComponentLocator
	entry     ValueDomainEntryLocator
}

type entryRecord struct {
	ref    cli.ValueEntryReference
	record cli.ValueEntryInspection
}

type elementRecord struct {
	ref    cli.ValueElementReference
	record cli.ValueComponentInspection
}

type entryAdmission uint8

const (
	entryInvalid entryAdmission = iota
	entryCandidateInvalid
	entryAdmitted
)

func (p *entryPosition) admission() entryAdmission {
	if p == nil {
		return entryInvalid
	}
	if p.candidate.coordinate == nil {
		return entryInvalid
	}
	if p.index < 0 {
		return entryInvalid
	}

	if !p.candidate.valid() {
		return entryCandidateInvalid
	}
	return entryAdmitted
}

func (l ValueEntryLocator) label() evaluationField {
	if l.position == nil {
		return evaluationText("value entry")
	}
	subject := l.position.candidate.label()
	text := fmt.Sprintf("entry at index %d", l.position.index)
	entry := evaluationText(text)
	return qualifySubject(subject, entry)
}

func (l ValueEntryLocator) invalid() (evaluationField, evaluationField) {
	if l.position.admission() == entryAdmitted {
		return nil, nil
	}
	subject := l.label()
	detail := evaluationText("invalid value-entry locator")
	return subject, detail
}

// inspection consumes a previously admitted Entry coordinate.
func (l ValueEntryLocator) inspection(i cli.Inspection) resolution[entryRecord] {
	subject := l.label()
	candidate := l.position.candidate.inspection(i)
	if candidate.status != resolutionFound {
		return candidate.project(entryRecord{}, subject)
	}
	index := l.position.index
	if index >= len(candidate.value.Entries) {
		detail := evaluationText("entry is absent")
		r := resolution[entryRecord]{
			status:  resolutionAbsent,
			subject: subject,
			detail:  detail,
		}
		return r
	}
	ref := cli.ValueEntryReference{
		Candidate: candidate.value.ID,
		Index:     index,
	}
	entry := entryRecord{
		ref:    ref,
		record: candidate.value.Entries[index],
	}
	r := resolution[entryRecord]{
		status:  resolutionFound,
		value:   entry,
		subject: subject,
	}
	return r
}

func (l ValueEntryLocator) inspectionReference(i cli.Inspection) resolution[cli.ValueEntryReference] {
	r := l.inspection(i)
	return r.identity(r.value.ref)
}

func (c *componentInElement) positioned() bool {
	return c != nil && c.candidate.coordinate != nil && c.index >= 0
}

func (c *componentInElement) label() evaluationField {
	subject := c.candidate.label()
	text := fmt.Sprintf("element at index %d", c.index)
	element := evaluationText(text)
	return qualifySubject(subject, element)
}

func (c *componentInElement) inspection(i cli.Inspection) resolution[elementRecord] {
	subject := c.label()
	candidate := c.candidate.inspection(i)
	if candidate.status != resolutionFound {
		return candidate.project(elementRecord{}, subject)
	}
	if c.index >= len(candidate.value.Elements) {
		detail := evaluationText("element is absent")
		r := resolution[elementRecord]{
			status:  resolutionAbsent,
			subject: subject,
			detail:  detail,
		}
		return r
	}
	ref := cli.ValueElementReference{
		Candidate: candidate.value.ID,
		Index:     c.index,
	}
	element := elementRecord{
		ref:    ref,
		record: candidate.value.Elements[c.index],
	}
	r := resolution[elementRecord]{
		status:  resolutionFound,
		value:   element,
		subject: subject,
	}
	return r
}

func (l ValueComponentLocator) label() evaluationField {
	switch c := l.coordinate.(type) {
	case *componentInElement:
		return c.label()
	case *componentInEntryKey:
		subject := c.entry.label()
		key := evaluationText("key")
		return qualifySubject(subject, key)
	case *componentInEntryValue:
		subject := c.entry.label()
		value := evaluationText("value")
		return qualifySubject(subject, value)
	default:
		return evaluationText("value component")
	}
}

func (l ValueComponentLocator) invalid() (evaluationField, evaluationField) {
	switch c := l.coordinate.(type) {
	case *componentInElement:
		if c.positioned() {
			return c.candidate.invalid()
		}
	case *componentInEntryKey:
		return c.entry.componentInvalid()
	case *componentInEntryValue:
		return c.entry.componentInvalid()
	case nil:
		detail := evaluationText("invalid value-component locator")
		return nil, detail
	}
	subject := evaluationText("value component")
	detail := evaluationText("invalid value-component locator")
	return subject, detail
}

// The entry's own invalidity and a key/value coordinate's inherited invalidity
// have distinct witnesses. Preserve the actual entry owner in either case.
func (l ValueEntryLocator) componentInvalid() (evaluationField, evaluationField) {
	switch l.position.admission() {
	case entryAdmitted:
		return nil, nil
	case entryCandidateInvalid:
		subject := l.label()
		detail := evaluationText("invalid value-candidate locator")
		return subject, detail
	default:
		subject := l.label()
		detail := evaluationText("invalid value-entry locator")
		return subject, detail
	}
}

// The seven property/relationship expectations admit the component first.
func (l ValueComponentLocator) inspection(i cli.Inspection) resolution[cli.ValueComponentInspection] {
	switch c := l.coordinate.(type) {
	case *componentInElement:
		r := c.inspection(i)
		return r.project(r.value.record, r.subject)
	case *componentInEntryKey:
		r := c.entry.inspection(i)
		key := evaluationText("key")
		subject := qualifySubject(r.subject, key)
		return r.project(r.value.record.Key, subject)
	case *componentInEntryValue:
		r := c.entry.inspection(i)
		value := evaluationText("value")
		subject := qualifySubject(r.subject, value)
		return r.project(r.value.record.Value, subject)
	default:
		panic("clitest: invalid admitted component coordinate")
	}
}

// An embedded component can be replaced by the caller. An element relationship
// admits only a component whose coordinate actually selects an element.
func (l ValueElementLocator) invalid() (evaluationField, evaluationField) {
	c, ok := l.coordinate.(*componentInElement)
	if !ok || !c.positioned() {
		label := l.label()
		subject := relationCoordinate(label)
		detail := evaluationText("invalid value-element locator")
		return subject, detail
	}
	return c.candidate.invalid()
}

func (l ValueElementLocator) inspectionReference(i cli.Inspection) resolution[cli.ValueElementReference] {
	c, ok := l.coordinate.(*componentInElement)
	if !ok {
		panic("clitest: invalid admitted element coordinate")
	}
	r := c.inspection(i)
	return r.identity(r.value.ref)
}

type componentInputText struct {
	component ValueComponentLocator
	text      string
}

func (componentInputText) inspectionExpectation() {}

func (e componentInputText) invalid() (evaluationResult, bool) {
	subject := e.component.label()
	expected := evaluationText("requested raw input text")
	missing := evaluationText("invalid value-component locator")
	return operandFailure(subject, expected, missing, e.component)
}

func (e componentInputText) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.component.inspection(i)
	expected := evaluationText("requested raw input text")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	return proveRawInputText(r.subject, e.text, r.value.Input, r.value.Sensitive)
}

type componentText struct {
	component ValueComponentLocator
	text      string
}

func (componentText) inspectionExpectation() {}

func (e componentText) invalid() (evaluationResult, bool) {
	subject := e.component.label()
	expected := evaluationText("requested canonical text")
	missing := evaluationText("invalid value-component locator")
	return operandFailure(subject, expected, missing, e.component)
}

func (e componentText) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.component.inspection(i)
	expected := evaluationText("requested canonical text")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	return proveCanonicalText(r.subject, e.text, r.value.Representation, r.value.Sensitive)
}

type componentTokens struct {
	component ValueComponentLocator
	tokens    []string
}

func (componentTokens) inspectionExpectation() {}

func (e componentTokens) invalid() (evaluationResult, bool) {
	subject := e.component.label()
	expected := requirementExactCanonicalTokens
	missing := evaluationText("invalid value-component locator")
	return operandFailure(subject, expected, missing, e.component)
}

func (e componentTokens) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.component.inspection(i)
	expected := requirementExactCanonicalTokens
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	return proveCanonicalTokens(r.subject, e.tokens, r.value.Representation, r.value.Sensitive)
}

type componentRedacted struct {
	component ValueComponentLocator
}

func (componentRedacted) inspectionExpectation() {}

func (e componentRedacted) invalid() (evaluationResult, bool) {
	subject := e.component.label()
	expected := evaluationText("redacted canonical representation")
	missing := evaluationText("invalid value-component locator")
	return operandFailure(subject, expected, missing, e.component)
}

func (e componentRedacted) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.component.inspection(i)
	expected := evaluationText("redacted canonical representation")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Representation == nil {
		return disprovedResult(r.subject, expected, requirementNoCanonicalRepresentation)
	}
	if r.value.Representation.Redacted {
		return provedResult
	}
	name := evaluationText("redacted")
	value := evaluationBool(false)
	actual := property(name, value)
	return disprovedResult(r.subject, expected, actual)
}

type componentOrigins struct {
	component ValueComponentLocator
	origins   []InputOriginLocator
}

func (componentOrigins) inspectionExpectation() {}

func (e componentOrigins) invalid() (evaluationResult, bool) {
	subject := e.component.label()
	expected := requirementExactOrigins
	missing := evaluationText("invalid value-component locator")
	if outcome, invalid := operandFailure(subject, expected, missing, e.component); invalid {
		return outcome, true
	}
	missing = evaluationText("invalid origin locator in expected collection")
	return originsInvalid(subject, expected, missing, e.origins)
}

func (e componentOrigins) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.component.inspection(i)
	expected := requirementExactOrigins
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	comparison := compareOrigins(r.value.Origins, e.origins, i)
	return comparison.compareAs(r.subject, expected, originIDsLabel)
}

type componentSensitive struct {
	component ValueComponentLocator
}

func (componentSensitive) inspectionExpectation() {}

func (e componentSensitive) invalid() (evaluationResult, bool) {
	subject := e.component.label()
	expected := requirementSensitive
	missing := evaluationText("invalid value-component locator")
	return operandFailure(subject, expected, missing, e.component)
}

func (e componentSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.component.inspection(i)
	expected := requirementSensitive
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Sensitive {
		return provedResult
	}
	name := evaluationText("sensitive")
	value := evaluationBool(false)
	actual := property(name, value)
	return disprovedResult(r.subject, expected, actual)
}

func (componentDomainEntry) inspectionExpectation() {}

func (e componentDomainEntry) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.component.inspection(i)
	match := domainMatch{
		id:        r.value.DomainEntry,
		sensitive: r.value.Sensitive,
	}
	actual := r.project(match, r.subject)
	return e.entry.match(actual, i)
}

func (e componentDomainEntry) invalid() (evaluationResult, bool) {
	subject := e.component.label()
	requirement := e.entry.relationRequirement()
	missing := evaluationText("invalid value-component locator")
	if outcome, invalid := operandFailure(subject, requirement, missing, e.component); invalid {
		return outcome, true
	}
	return e.entry.relationInvalid(subject, requirement)
}
