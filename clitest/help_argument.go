package clitest

import (
	"fmt"
	"strconv"

	"github.com/abstractionsinc/commandment/cli"
)

type helpTermKind struct {
	term HelpPageArgumentTermLocator
	kind cli.ArgumentTermKind
}

func (helpTermKind) helpPresentationExpectation() {}

func (e helpTermKind) invalid() (evaluationResult, bool) {
	expected := evaluationText("help argument-term identity")
	return coordinateFailure(e.term, expected)
}

func (e helpTermKind) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.term.resolve(page)
	term := r.value
	if r.status == resolutionFound && (term.Kind == e.kind) {
		return provedResult
	}

	name := evaluationText("kind")
	wantText := fmt.Sprint(e.kind)
	want := evaluationText(wantText)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seenText := fmt.Sprint(term.Kind)
	seen := evaluationText(seenText)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpTermType struct {
	term      HelpPageArgumentTermLocator
	valueType cli.ValueType
}

func (helpTermType) helpPresentationExpectation() {}

func (e helpTermType) invalid() (evaluationResult, bool) {
	expected := evaluationText("help argument-term identity")
	return coordinateFailure(e.term, expected)
}

func (e helpTermType) requirement() evaluationField {
	field := valueTypeField(e.valueType)
	name := evaluationText("type")
	return property(name, field)
}

func (e helpTermType) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.term.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	term := r.value
	if term.Type == e.valueType {
		return provedResult
	}
	field := valueTypeField(e.valueType)
	observedField := valueTypeField(term.Type)
	name := evaluationText("type")
	return propertyMismatch(r.subject, name, field, observedField)
}

type helpTermName struct {
	term HelpPageArgumentTermLocator
	text string
}

func (helpTermName) helpPresentationExpectation() {}

func (e helpTermName) invalid() (evaluationResult, bool) {
	expected := evaluationText("help argument-term text")
	return coordinateFailure(e.term, expected)
}

func (e helpTermName) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.term.resolve(page)
	term := r.value
	if r.status == resolutionFound && (term.Name == e.text) {
		return provedResult
	}

	name := evaluationText("name")
	want := evaluationText(e.text)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seen := evaluationText(term.Name)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpTermLiteral struct {
	term HelpPageArgumentTermLocator
	text string
}

func (helpTermLiteral) helpPresentationExpectation() {}

func (e helpTermLiteral) invalid() (evaluationResult, bool) {
	expected := evaluationText("help argument-term text")
	return coordinateFailure(e.term, expected)
}

func (e helpTermLiteral) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.term.resolve(page)
	term := r.value
	if r.status == resolutionFound && (term.Literal == e.text) {
		return provedResult
	}

	name := evaluationText("literal")
	want := evaluationText(e.text)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seen := evaluationText(term.Literal)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpTermCount struct {
	term       HelpPageArgumentTermLocator
	countRange cli.CountRange
}

func (helpTermCount) helpPresentationExpectation() {}

func (e helpTermCount) invalid() (evaluationResult, bool) {
	expected := evaluationText("help argument-term quantity")
	return coordinateFailure(e.term, expected)
}

func (e helpTermCount) requirement() evaluationField {
	field := countRangeField{
		value: e.countRange,
	}
	name := evaluationText("count")
	return property(name, field)
}

func (e helpTermCount) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.term.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	term := r.value
	if term.Count == e.countRange {
		return provedResult
	}
	field := countRangeField{
		value: e.countRange,
	}
	observedField := countRangeField{
		value: term.Count,
	}
	name := evaluationText("count")
	return propertyMismatch(r.subject, name, field, observedField)
}

type helpTermFragmentCount struct {
	term  HelpPageArgumentTermLocator
	count int
}

func (helpTermFragmentCount) helpPresentationExpectation() {}

func (e helpTermFragmentCount) invalid() (evaluationResult, bool) {
	expected := evaluationText("help argument-term quantity")
	return coordinateFailure(e.term, expected)
}

func (e helpTermFragmentCount) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.term.resolve(page)
	term := r.value
	var actual int
	if term.TokenLanguage != nil {
		actual = len(term.TokenLanguage.Fragments)
	}
	if r.status == resolutionFound && (actual == e.count) {
		return provedResult
	}

	name := evaluationText("token-language-fragment-count")
	wantText := strconv.Itoa(e.count)
	want := evaluationText(wantText)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seenText := strconv.Itoa(actual)
	seen := evaluationText(seenText)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpTermDomainEntryCount struct {
	term       HelpPageArgumentTermLocator
	domainKind cli.ValueDomainUseKind
	count      int
}

func (helpTermDomainEntryCount) helpPresentationExpectation() {}

func (e helpTermDomainEntryCount) invalid() (evaluationResult, bool) {
	expected := evaluationText("help argument-term quantity")
	return coordinateFailure(e.term, expected)
}

func (e helpTermDomainEntryCount) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.term.resolve(page)
	term := r.value
	actual := helpDomainEntryCount(term.ValueDomainUses, e.domainKind)
	if r.status == resolutionFound && (actual == e.count) {
		return provedResult
	}

	name := evaluationText("value-domain-entry-count")
	wantText := strconv.Itoa(e.count)
	want := evaluationText(wantText)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seenText := strconv.Itoa(actual)
	seen := evaluationText(seenText)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpTermHidden struct {
	term    HelpPageArgumentTermLocator
	boolean bool
}

func (helpTermHidden) helpPresentationExpectation() {}

func (e helpTermHidden) invalid() (evaluationResult, bool) {
	expected := evaluationText("help argument-term visibility")
	return coordinateFailure(e.term, expected)
}

func (e helpTermHidden) requirement() evaluationField {
	name := evaluationText("hidden")
	text := strconv.FormatBool(e.boolean)
	value := evaluationText(text)
	return property(name, value)
}

func (e helpTermHidden) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.term.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	term := r.value
	if term.Hidden == e.boolean {
		return provedResult
	}
	name := evaluationText("hidden")
	want := evaluationBool(e.boolean)
	seen := evaluationBool(term.Hidden)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpTermSensitive struct {
	term    HelpPageArgumentTermLocator
	boolean bool
}

func (helpTermSensitive) helpPresentationExpectation() {}

func (e helpTermSensitive) invalid() (evaluationResult, bool) {
	expected := evaluationText("help argument-term visibility")
	return coordinateFailure(e.term, expected)
}

func (e helpTermSensitive) requirement() evaluationField {
	text := strconv.FormatBool(e.boolean)
	value := evaluationText(text)
	return property(requirementSensitive, value)
}

func (e helpTermSensitive) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.term.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	term := r.value
	if term.Sensitive == e.boolean {
		return provedResult
	}
	name := evaluationText("sensitive")
	want := evaluationBool(e.boolean)
	seen := evaluationBool(term.Sensitive)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpFormExistence struct {
	form   HelpPageArgumentFormLocator
	exists bool
}

func (helpFormExistence) helpPresentationExpectation() {}

func (e helpFormExistence) invalid() (evaluationResult, bool) {
	expected := evaluationText("help argument-form property")
	return coordinateFailure(e.form, expected)
}

func (e helpFormExistence) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.form.resolve(page)
	return helpExistence(r, e.exists)
}

type helpFormCount struct {
	form  HelpPageArgumentFormLocator
	count int
}

func (helpFormCount) helpPresentationExpectation() {}

func (e helpFormCount) invalid() (evaluationResult, bool) {
	expected := evaluationText("help argument-form property")
	return coordinateFailure(e.form, expected)
}

func (e helpFormCount) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.form.resolve(page)
	form := r.value
	if r.status != resolutionFound {
		name := evaluationText("term-count")
		text := strconv.Itoa(e.count)
		field := evaluationText(text)
		expected := property(name, field)
		return r.failure(expected)
	}
	if len(form.Terms) == e.count {
		return provedResult
	}
	name := evaluationText("term-count")
	wantText := strconv.Itoa(e.count)
	want := evaluationText(wantText)
	seenText := strconv.Itoa(len(form.Terms))
	seen := evaluationText(seenText)
	return propertyMismatch(r.subject, name, want, seen)
}

// HelpPageArgumentFormLocator identifies an argument form by its position in HelpPage.ArgumentForms.
// The position is a presentation-order coordinate in the complete HelpPage, not an independently invented declaration
// identity.
// Its zero value is invalid.
type HelpPageArgumentFormLocator struct {
	_     [0]func()
	index int
	valid bool
}

// HelpPageArgumentTermLocator identifies an argument term by its position within a located, locale-selected Help
// argument form.
// It follows the HelpPage presentation relationship and exposes only facts already present on cli.HelpArgumentTerm.
// Its zero value is invalid.
type HelpPageArgumentTermLocator struct {
	_     [0]func()
	form  HelpPageArgumentFormLocator
	index int
}

// HelpArgumentFormAt returns an argument-form locator for index in HelpPage.ArgumentForms presentation order.
func HelpArgumentFormAt(index int) HelpPageArgumentFormLocator {
	locator := HelpPageArgumentFormLocator{
		index: index,
		valid: true,
	}
	return locator
}

// Exists returns a Help presentation expectation that the located help argument form resolves to exactly one row;
// ambiguous selectors do not count as existence.
func (l HelpPageArgumentFormLocator) Exists() HelpPresentationExpectation {
	expectation := helpFormExistence{
		form:   l,
		exists: true,
	}
	return expectation
}

// DoesNotExist returns a Help presentation expectation that the located help argument form is absent; ambiguous or
// invalid selectors fail rather than checking absence.
func (l HelpPageArgumentFormLocator) DoesNotExist() HelpPresentationExpectation {
	expectation := helpFormExistence{
		form:   l,
		exists: false,
	}
	return expectation
}

// TermCount returns a Help presentation expectation that the located help argument form has exactly the expected number
// of terms.
func (l HelpPageArgumentFormLocator) TermCount(expected int) HelpPresentationExpectation {
	expectation := helpFormCount{
		form:  l,
		count: expected,
	}
	return expectation
}

// TermAt returns a locator for the term at index in the located help argument form's public presentation order.
func (l HelpPageArgumentFormLocator) TermAt(index int) HelpPageArgumentTermLocator {
	term := HelpPageArgumentTermLocator{
		form:  l,
		index: index,
	}
	return term
}

func (l HelpPageArgumentFormLocator) invalid() (evaluationField, evaluationField) {
	if l.positioned() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectArgumentForm, observationInvalidLocator)
	return label, detail
}

func (l HelpPageArgumentFormLocator) positioned() bool {
	return l.valid && l.index >= 0
}

// Exists returns a Help presentation expectation that the located help argument term resolves to exactly one row;
// ambiguous selectors do not count as existence.
func (l HelpPageArgumentTermLocator) Exists() HelpPresentationExpectation {
	expectation := helpTermExistence{
		locator: l,
		exists:  true,
	}
	return expectation
}

// DoesNotExist returns a Help presentation expectation that the located help argument term is absent; ambiguous or
// invalid selectors fail rather than checking absence.
func (l HelpPageArgumentTermLocator) DoesNotExist() HelpPresentationExpectation {
	expectation := helpTermExistence{
		locator: l,
		exists:  false,
	}
	return expectation
}

// Kind returns a Help presentation expectation that the located help argument term has Kind exactly equal to expected.
func (l HelpPageArgumentTermLocator) Kind(expected cli.ArgumentTermKind) HelpPresentationExpectation {
	expectation := helpTermKind{
		term: l,
		kind: expected,
	}
	return expectation
}

// Name returns a Help presentation expectation that the located help argument term has Name exactly equal to expected.
func (l HelpPageArgumentTermLocator) Name(expected string) HelpPresentationExpectation {
	expectation := helpTermName{
		term: l,
		text: expected,
	}
	return expectation
}

// Literal returns a Help presentation expectation that the located help argument term has Literal exactly equal to
// expected.
func (l HelpPageArgumentTermLocator) Literal(expected string) HelpPresentationExpectation {
	expectation := helpTermLiteral{
		term: l,
		text: expected,
	}
	return expectation
}

// Type returns a Help presentation expectation that the located help argument term has ValueType exactly equal to
// expected.
func (l HelpPageArgumentTermLocator) Type(expected cli.ValueType) HelpPresentationExpectation {
	expectation := helpTermType{
		term:      l,
		valueType: expected,
	}
	return expectation
}

// Count returns a Help presentation expectation that the located help argument term has Count exactly equal to
// expected.
func (l HelpPageArgumentTermLocator) Count(expected cli.CountRange) HelpPresentationExpectation {
	expectation := helpTermCount{
		term:       l,
		countRange: expected,
	}
	return expectation
}

// Hidden returns a Help presentation expectation that the located help argument term is hidden (Hidden is true).
func (l HelpPageArgumentTermLocator) Hidden() HelpPresentationExpectation {
	expectation := helpTermHidden{
		term:    l,
		boolean: true,
	}
	return expectation
}

// Visible returns a Help presentation expectation that the located help argument term is visible (Hidden is false).
func (l HelpPageArgumentTermLocator) Visible() HelpPresentationExpectation {
	expectation := helpTermHidden{
		term:    l,
		boolean: false,
	}
	return expectation
}

// Sensitive returns a Help presentation expectation that the located help argument term is marked sensitive (Sensitive
// is true).
// It checks the public presentation sensitivity marker and does not attempt to recover any suppressed sensitive value.
func (l HelpPageArgumentTermLocator) Sensitive() HelpPresentationExpectation {
	expectation := helpTermSensitive{
		term:    l,
		boolean: true,
	}
	return expectation
}

// NotSensitive returns a Help presentation expectation that the located help argument term is not marked sensitive
// (Sensitive is false).
// It tests the public marker only; absence of the marker is not a license to reinterpret unrelated value provenance.
func (l HelpPageArgumentTermLocator) NotSensitive() HelpPresentationExpectation {
	expectation := helpTermSensitive{
		term:    l,
		boolean: false,
	}
	return expectation
}

// TokenLanguageFragmentCount returns a Help presentation expectation that the located help argument term has exactly
// the expected number of token-language fragments.
func (l HelpPageArgumentTermLocator) TokenLanguageFragmentCount(expected int) HelpPresentationExpectation {
	expectation := helpTermFragmentCount{
		term:  l,
		count: expected,
	}
	return expectation
}

// ValueDomainEntryCount returns a Help presentation expectation for the number of value-domain entries referenced by
// all help argument term uses of kind, preserving each use's public entry order for related At selection.
func (l HelpPageArgumentTermLocator) ValueDomainEntryCount(kind cli.ValueDomainUseKind, expected int) HelpPresentationExpectation {
	expectation := helpTermDomainEntryCount{
		term:       l,
		domainKind: kind,
		count:      expected,
	}
	return expectation
}

// ValueDomainEntryAt returns a value-domain-entry locator for index among the located help argument term's public
// domain-use entries of kind, in their retained use order.
func (l HelpPageArgumentTermLocator) ValueDomainEntryAt(kind cli.ValueDomainUseKind, index int) HelpPageValueDomainEntryLocator {
	coordinate := helpDomainFromTerm{
		term:  l,
		kind:  kind,
		index: index,
	}
	entry := HelpPageValueDomainEntryLocator{
		coordinate: coordinate,
	}
	return entry
}

func (l HelpPageArgumentTermLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectArgumentTerm, observationInvalidLocator)
	return label, detail
}

func (l HelpPageArgumentTermLocator) valid() bool {
	if l.index < 0 {
		return false
	}
	return l.form.positioned()
}

type helpTermExistence struct {
	locator HelpPageArgumentTermLocator
	exists  bool
}

func (l HelpPageArgumentFormLocator) resolve(page cli.HelpPage) resolution[cli.HelpArgumentForm] {
	subject := l.label()
	r := resolution[cli.HelpArgumentForm]{
		subject: subject,
	}
	if l.index >= len(page.ArgumentForms) {
		r.status = resolutionAbsent
		r.detail = observed(subjectArgumentForm, observationAbsent)
		return r
	}
	r.value = page.ArgumentForms[l.index]
	r.status = resolutionFound
	return r
}

func (l HelpPageArgumentTermLocator) resolve(page cli.HelpPage) resolution[cli.HelpArgumentTerm] {
	subject := l.label()
	r := resolution[cli.HelpArgumentTerm]{
		subject: subject,
	}
	formResult := l.form.resolve(page)
	if formResult.status != resolutionFound {
		return formResult.project(cli.HelpArgumentTerm{}, subject)
	}
	form := formResult.value
	if l.index >= len(form.Terms) {
		r.status = resolutionAbsent
		r.detail = observed(subjectArgumentTerm, observationAbsent)
		return r
	}
	r.value = form.Terms[l.index]
	r.status = resolutionFound
	return r
}

func (l HelpPageArgumentFormLocator) label() evaluationField {
	label := evaluationText("help argument form")
	if l.valid {
		return subjectAt(label, l.index)
	}
	return label
}

func (l HelpPageArgumentTermLocator) label() evaluationField {
	label := evaluationText("help argument term")
	if l.form.valid {
		form := l.form.label()
		name := subjectAt(label, l.index)
		return qualifySubject(form, name)
	}
	return label
}

func (e helpTermExistence) invalid() (evaluationResult, bool) {
	want := fmt.Sprintf("exists=%t", e.exists)
	expected := evaluationText(want)
	return coordinateFailure(e.locator, expected)
}
