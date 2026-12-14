package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// ArgumentTermLocator identifies one argument term for clitest semantic expectation.
// Its zero value is invalid.
type ArgumentTermLocator struct {
	_          [0]func()
	coordinate termCoordinate
}

// ArgumentTermByID returns a locator for the argument term with the exact public ArgumentTermID
// within the observation being evaluated.
func ArgumentTermByID(id cli.ArgumentTermID) ArgumentTermLocator {
	coordinate := termByID{
		id: id,
	}
	state := ArgumentTermLocator{
		coordinate: coordinate,
	}
	return state
}

func (ArgumentTermLocator) declarationIdentityLocator() {}

func (ArgumentTermLocator) diagnosticSubject() {}

func (ArgumentTermLocator) noticeSubject() {}

func (ArgumentTermLocator) tokenOwner() {}

func (ArgumentTermLocator) completionTargetSubject() {}

// Value returns a locator for the public value associated with the located argument term.
func (l ArgumentTermLocator) Value() ValueLocator {
	state := &valueOfArgumentTerm{
		argument: l,
	}
	result := ValueLocator{
		coordinate: state,
	}
	return result
}

// Exists returns an expectation that checks the located argument term exists. Positive existence
// may be satisfied by truthful partial output when the subject is present.
func (l ArgumentTermLocator) Exists() DeclarationExpectation {
	e := termExistence{
		locator:  l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located argument term does not exist; an
// incomplete observation cannot establish absence.
func (l ArgumentTermLocator) DoesNotExist() DeclarationExpectation {
	e := termExistence{
		locator:  l,
		expected: false,
	}
	return e
}

// Kind returns an expectation that checks the located argument term has the expected public kind.
func (l ArgumentTermLocator) Kind(v cli.ArgumentTermKind) DeclarationExpectation {
	value := termKind{
		locator:  l,
		expected: v,
	}
	return value
}

// Hidden returns an expectation that checks the located argument term is marked hidden by the
// public Commandment observation.
func (l ArgumentTermLocator) Hidden() DeclarationExpectation {
	value := termHidden{
		locator: l,
	}
	return value
}

// Sensitive returns an expectation that checks the located argument term is marked sensitive.
// Expectation failure preserves Commandment redaction and does not expose secret material.
func (l ArgumentTermLocator) Sensitive() DeclarationExpectation {
	value := termSensitive{
		locator: l,
	}
	return value
}

// Lifecycle returns an expectation that checks the located argument term has the expected
// effective lifecycle state; this is distinct from release-lifecycle metadata.
func (l ArgumentTermLocator) Lifecycle(v cli.LifecycleState) DeclarationExpectation {
	value := termLifecycle{
		locator:  l,
		expected: v,
	}
	return value
}

// ReplacedBy returns an expectation that checks the located argument term replacement points to
// the exact declaration identified by v, using public declaration identity rather than
// presentation text.
func (l ArgumentTermLocator) ReplacedBy(v DeclarationIdentityLocator) DeclarationExpectation {
	value := termReplacement{
		locator:  l,
		expected: v,
	}
	return value
}

// Available returns an expectation that checks the located argument term is available in the
// applicable public observation.
func (l ArgumentTermLocator) Available() EffectiveDeclarationExpectation {
	e := termAvailability{
		term:      l,
		available: true,
	}
	return e
}

// Unavailable returns an expectation that checks the located argument term is unavailable in the
// applicable public observation.
func (l ArgumentTermLocator) Unavailable() EffectiveDeclarationExpectation {
	e := termAvailability{
		term:      l,
		available: false,
	}
	return e
}

// Visible returns an expectation that checks the located argument term is visible in the
// applicable public observation.
func (l ArgumentTermLocator) Visible() EffectiveDeclarationExpectation {
	e := termVisibility{
		term:    l,
		visible: true,
	}
	return e
}

// NotVisible returns an expectation that checks the located argument term is not visible in the
// applicable public observation.
func (l ArgumentTermLocator) NotVisible() EffectiveDeclarationExpectation {
	e := termVisibility{
		term:    l,
		visible: false,
	}
	return e
}

// Present returns an expectation that checks the located argument term is present in the analyzed
// invocation, independently of whether its declaration merely exists.
func (l ArgumentTermLocator) Present() InspectionExpectation {
	value := termPresence{
		locator:  l,
		expected: true,
	}
	return value
}

// Absent returns an expectation that checks the located argument term is absent from the analyzed
// invocation; incomplete invocation evidence cannot be treated as fabricated absence.
func (l ArgumentTermLocator) Absent() InspectionExpectation {
	value := termPresence{
		locator:  l,
		expected: false,
	}
	return value
}

// HyphenValues returns a reusable declaration expectation that checks the public hyphen-value
// mode exposed by the located argument term.
func (l ArgumentTermLocator) HyphenValues(expected cli.HyphenValueMode) DeclarationExpectation {
	e := termHyphenValues{
		term: l,
		mode: expected,
	}
	return e
}

// Description returns a reusable declaration expectation that checks the public description
// exposed by the located argument term.
func (l ArgumentTermLocator) Description(expected string) DeclarationExpectation {
	e := termDescription{
		term: l,
		text: expected,
	}
	return e
}

// Minimal returns a reusable declaration expectation that checks the public minimal-form state
// exposed by the located argument term.
func (l ArgumentTermLocator) Minimal() DeclarationExpectation {
	e := termMinimal{
		term: l,
	}
	return e
}

// EndOfOptions returns a reusable declaration expectation that checks the public end-of-options
// state exposed by the located argument term.
func (l ArgumentTermLocator) EndOfOptions() DeclarationExpectation {
	e := termEndOfOptions{
		term: l,
	}
	return e
}

// SourceSensitive returns a reusable declaration expectation that checks the public
// source-sensitive state exposed by the located argument term.
func (l ArgumentTermLocator) SourceSensitive() DeclarationExpectation {
	e := termSourceSensitive{
		term: l,
	}
	return e
}

// HasTokenLanguage returns a reusable declaration expectation that checks the public
// token-language presence exposed by the located argument term.
func (l ArgumentTermLocator) HasTokenLanguage() DeclarationExpectation {
	e := termHasTokenLanguage{
		term: l,
	}
	return e
}

// TokenLanguageFragmentsExactly returns a reusable declaration expectation that checks the
// complete token-language fragment sequence exactly in authoritative public order.
func (l ArgumentTermLocator) TokenLanguageFragmentsExactly(expected ...string) DeclarationExpectation {
	fragments := slices.Clone(expected)
	e := termFragments{
		term:      l,
		fragments: fragments,
	}
	return e
}

// Completion returns a locator that follows the public completion relationship from the located
// argument term. The returned locator carries locator coordinates, not observed state.
func (l ArgumentTermLocator) Completion() CompletionDeclarationLocator {
	parent := completionOnTerm{
		term: l,
	}
	locator := CompletionDeclarationLocator{
		parent: parent,
	}
	return locator
}

// Origin returns an expectation that checks the located argument term has the
// framework-established DeclarationOrigin expected.
func (l ArgumentTermLocator) Origin(expected cli.DeclarationOrigin) DeclarationExpectation {
	e := termOrigin{
		term:   l,
		origin: expected,
	}
	return e
}

// ReleaseLifecycle returns an expectation that checks the located argument term has the exact
// public release-lifecycle metadata expected.
func (l ArgumentTermLocator) ReleaseLifecycle(expected cli.ReleaseLifecycle) DeclarationExpectation {
	e := termRelease{
		term:    l,
		release: expected,
	}
	return e
}

// NotReplaced returns an expectation that checks the located argument term has no public
// declaration-replacement relationship. Incomplete observation cannot manufacture replacement
// absence.
func (l ArgumentTermLocator) NotReplaced() DeclarationExpectation {
	e := termNoReplacement{
		term: l,
	}
	return e
}

// ReplacementPresentation returns an expectation that checks the located argument term replacement
// carries the expected public presentation text.
func (l ArgumentTermLocator) ReplacementPresentation(expected string) DeclarationExpectation {
	e := termReplacementPresentation{
		term:         l,
		presentation: expected,
	}
	return e
}

// ReplacementTargetDeprecatedDuringMigration returns an expectation that checks the located
// argument term replacement carries the expected migration-deprecation marker.
func (l ArgumentTermLocator) ReplacementTargetDeprecatedDuringMigration(expected bool) DeclarationExpectation {
	e := termMigration{
		term:       l,
		deprecated: expected,
	}
	return e
}

// A term uses one exact ID, a command-owned name/literal, or a form-owned
// name/literal/order coordinate. No coordinate can belong to two parents.
type termCoordinate interface{ termCoordinate() }

type (
	termByID        struct{ id cli.ArgumentTermID }
	termCommandName struct {
		command CommandLocator
		text    string
	}
	termCommandLiteral struct {
		command CommandLocator
		text    string
	}
	termFormName struct {
		form ArgumentFormLocator
		text string
	}
	termFormLiteral struct {
		form ArgumentFormLocator
		text string
	}
	termFormIndex struct {
		form  ArgumentFormLocator
		index int
	}
)

func (termByID) termCoordinate()           {}
func (termCommandName) termCoordinate()    {}
func (termCommandLiteral) termCoordinate() {}
func (termFormName) termCoordinate()       {}
func (termFormLiteral) termCoordinate()    {}
func (termFormIndex) termCoordinate()      {}

func (l ArgumentTermLocator) valid() bool {
	if l.coordinate == nil {
		return false
	}
	switch c := l.coordinate.(type) {
	case termByID:
		return c.id != 0
	case termCommandName:
		return c.command.valid()
	case termCommandLiteral:
		return c.command.valid()
	case termFormName:
		return c.form.valid()
	case termFormLiteral:
		return c.form.valid()
	case termFormIndex:
		return c.index >= 0 && c.form.valid()
	default:
		return false
	}
}

func (l ArgumentTermLocator) formOwner() ArgumentFormLocator {
	switch coordinate := l.coordinate.(type) {
	case termFormName:
		return coordinate.form
	case termFormLiteral:
		return coordinate.form
	case termFormIndex:
		return coordinate.form
	default:
		return ArgumentFormLocator{}
	}
}

func (l ArgumentTermLocator) commandOwner() CommandLocator {
	switch coordinate := l.coordinate.(type) {
	case termCommandName:
		return coordinate.command
	case termCommandLiteral:
		return coordinate.command
	default:
		return CommandLocator{}
	}
}

func (l ArgumentTermLocator) exactID() (cli.ArgumentTermID, bool) {
	c, ok := l.coordinate.(termByID)
	return c.id, ok
}

func (l ArgumentTermLocator) matcher() func(string, string) bool {
	switch c := l.coordinate.(type) {
	case termCommandName:
		return func(name, _ string) bool { return name == c.text }
	case termFormName:
		return func(name, _ string) bool { return name == c.text }
	case termCommandLiteral:
		return func(_, literal string) bool { return literal == c.text }
	case termFormLiteral:
		return func(_, literal string) bool { return literal == c.text }
	default:
		return nil
	}
}

type termKind struct {
	locator  ArgumentTermLocator
	expected cli.ArgumentTermKind
}

type (
	termHidden    struct{ locator ArgumentTermLocator }
	termSensitive struct{ locator ArgumentTermLocator }
	termLifecycle struct {
		locator  ArgumentTermLocator
		expected cli.LifecycleState
	}
)

type termReplacement struct {
	locator  ArgumentTermLocator
	expected DeclarationIdentityLocator
}

type termPresence struct {
	locator  ArgumentTermLocator
	expected bool
}

// The typed check owns only the payload relevant to this expectation.
type termHyphenValues struct {
	term ArgumentTermLocator
	mode cli.HyphenValueMode
}

type termDescription struct {
	term ArgumentTermLocator
	text string
}

type termMinimal struct {
	term ArgumentTermLocator
}

type termEndOfOptions struct {
	term ArgumentTermLocator
}

type termSourceSensitive struct {
	term ArgumentTermLocator
}

type termHasTokenLanguage struct {
	term ArgumentTermLocator
}

type termFragments struct {
	term      ArgumentTermLocator
	fragments []string
}

func (l ArgumentTermLocator) label() evaluationField {
	if l.coordinate == nil {
		return subjectArgumentTerm
	}
	switch coordinate := l.coordinate.(type) {
	case termByID:
		field := locatorIDField{
			noun:   subjectArgumentTerm,
			prefix: "argument term id",
			value:  uint64(coordinate.id),
		}
		return field
	case termCommandName:
		command := coordinate.command.label()
		name := evaluationText("argument")
		member := subjectNamed(name, coordinate.text)
		return qualifySubject(command, member)
	case termCommandLiteral:
		command := coordinate.command.label()
		name := evaluationText("literal argument")
		member := subjectNamed(name, coordinate.text)
		return qualifySubject(command, member)
	case termFormName:
		form := coordinate.form.label()
		name := evaluationText("argument")
		member := subjectNamed(name, coordinate.text)
		return qualifySubject(form, member)
	case termFormLiteral:
		form := coordinate.form.label()
		name := evaluationText("literal argument")
		member := subjectNamed(name, coordinate.text)
		return qualifySubject(form, member)
	case termFormIndex:
		form := coordinate.form.label()
		text := fmt.Sprintf("argument term %d", coordinate.index)
		name := evaluationText(text)
		return qualifySubject(form, name)
	default:
		return subjectArgumentTerm
	}
}

// A literal selector can contain protected text. Preserve its owner and role
// until a resolved declaration supplies a public presentation.
func (l ArgumentTermLocator) relationLabel() evaluationField {
	switch c := l.coordinate.(type) {
	case termCommandLiteral:
		parent := c.command.relationLabel()
		literal := evaluationText("literal argument")
		return qualifySubject(parent, literal)
	case termFormLiteral:
		label := c.form.label()
		parent := relationCoordinate(label)
		literal := evaluationText("literal argument")
		return qualifySubject(parent, literal)
	default:
		label := l.label()
		return relationCoordinate(label)
	}
}

func (termKind) schemaExpectation() {}

func (termKind) referenceExpectation() {}

func (termKind) inspectionExpectation() {}

func (e termKind) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.Kind, r.subject)
	return compareEnum(value, "kind", e.expected)
}

func (e termKind) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.Kind, r.subject)
	return compareEnum(value, "kind", e.expected)
}

func (e termKind) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.Kind, r.subject)
	return compareEnum(value, "kind", e.expected)
}

func (e termKind) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (termHidden) schemaExpectation() {}

func (termHidden) referenceExpectation() {}

func (termHidden) inspectionExpectation() {}

func (e termHidden) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("hidden")
	return r.boolValue(name, true, r.value.Hidden)
}

func (e termHidden) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("hidden")
	return r.boolValue(name, true, r.value.Hidden)
}

func (e termHidden) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("hidden")
	return r.boolValue(name, true, r.value.Hidden)
}

func (e termHidden) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (termSensitive) schemaExpectation() {}

func (termSensitive) referenceExpectation() {}

func (termSensitive) inspectionExpectation() {}

func (e termSensitive) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	return r.boolValue(requirementSensitive, true, r.value.Sensitive)
}

func (e termSensitive) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	return r.boolValue(requirementSensitive, true, r.value.Sensitive)
}

func (e termSensitive) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	return r.boolValue(requirementSensitive, true, r.value.Sensitive)
}

func (e termSensitive) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (termLifecycle) schemaExpectation() {}

func (termLifecycle) referenceExpectation() {}

func (termLifecycle) inspectionExpectation() {}

func (e termLifecycle) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e termLifecycle) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e termLifecycle) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e termLifecycle) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (termReplacement) schemaExpectation() {}

func (termReplacement) referenceExpectation() {}

func (termReplacement) inspectionExpectation() {}

func (e termReplacement) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schemaRecord(schema)
	replacement := r.project(r.value.Replacement, r.subject)
	return schemaReplacement(replacement, e.expected, schema)
}

func (e termReplacement) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.referenceRecord(reference)
	replacement := r.project(r.value.Replacement, r.subject)
	return referenceReplacement(replacement, e.expected, reference)
}

func (e termReplacement) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionRecord(inspection)
	replacement := r.project(r.value.Replacement, r.subject)
	return inspectionReplacement(replacement, e.expected, inspection)
}

func (termPresence) inspectionExpectation() {}

func (e termPresence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	return invocationPresence(r, inspection, e.expected, r.value.Present)
}

func (e termPresence) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (termHyphenValues) schemaExpectation() {}

func (e termHyphenValues) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.term.schema(s)
	name := evaluationText("hyphen-values")
	value := r.project(r.value.HyphenValues, r.subject)
	return compareNamed(value, name, e.mode)
}

func (termHyphenValues) referenceExpectation() {}

func (e termHyphenValues) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.term.reference(ref)
	name := evaluationText("hyphen-values")
	value := r.project(r.value.HyphenValues, r.subject)
	return compareNamed(value, name, e.mode)
}

func (termHyphenValues) inspectionExpectation() {}

func (e termHyphenValues) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.term.inspection(i)
	name := evaluationText("hyphen-values")
	value := r.project(r.value.HyphenValues, r.subject)
	return compareNamed(value, name, e.mode)
}

func (termHyphenValues) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (termDescription) schemaExpectation() {}

func (e termDescription) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.term.schema(s)
	name := evaluationText("description")
	value := r.project(r.value.Description, r.subject)
	return compareQuoted(value, name, e.text)
}

func (termDescription) referenceExpectation() {}

func (e termDescription) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.term.reference(ref)
	name := evaluationText("description")
	value := r.project(r.value.Description, r.subject)
	return compareQuoted(value, name, e.text)
}

func (termDescription) inspectionExpectation() {}

func (e termDescription) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.term.inspection(i)
	name := evaluationText("description")
	value := r.project(r.value.Description, r.subject)
	return compareQuoted(value, name, e.text)
}

func (termDescription) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (termMinimal) schemaExpectation() {}

func (e termMinimal) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.term.schema(s)
	expected := evaluationText("minimal")
	actual := r.value.Minimal
	return r.boolValue(expected, true, actual)
}

func (termMinimal) referenceExpectation() {}

func (e termMinimal) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.term.reference(ref)
	expected := evaluationText("minimal")
	actual := r.value.Minimal
	return r.boolValue(expected, true, actual)
}

func (termMinimal) inspectionExpectation() {}

func (e termMinimal) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.term.inspection(i)
	expected := evaluationText("minimal")
	actual := r.value.Minimal
	return r.boolValue(expected, true, actual)
}

func (termMinimal) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (termEndOfOptions) schemaExpectation() {}

func (e termEndOfOptions) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.term.schema(s)
	expected := evaluationText("end-of-options")
	actual := r.value.EndOfOptions
	return r.boolValue(expected, true, actual)
}

func (termEndOfOptions) referenceExpectation() {}

func (e termEndOfOptions) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.term.reference(ref)
	expected := evaluationText("end-of-options")
	actual := r.value.EndOfOptions
	return r.boolValue(expected, true, actual)
}

func (termEndOfOptions) inspectionExpectation() {}

func (e termEndOfOptions) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.term.inspection(i)
	expected := evaluationText("end-of-options")
	actual := r.value.EndOfOptions
	return r.boolValue(expected, true, actual)
}

func (termEndOfOptions) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (termSourceSensitive) schemaExpectation() {}

func (e termSourceSensitive) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.term.schema(s)
	expected := evaluationText("source-sensitive")
	actual := r.value.SourceSensitive
	return r.boolValue(expected, true, actual)
}

func (termSourceSensitive) referenceExpectation() {}

func (e termSourceSensitive) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.term.reference(ref)
	expected := evaluationText("source-sensitive")
	actual := r.value.SourceSensitive
	return r.boolValue(expected, true, actual)
}

func (termSourceSensitive) inspectionExpectation() {}

func (e termSourceSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.term.inspection(i)
	expected := evaluationText("source-sensitive")
	actual := r.value.SourceSensitive
	return r.boolValue(expected, true, actual)
}

func (termSourceSensitive) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (termHasTokenLanguage) schemaExpectation() {}

func (e termHasTokenLanguage) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.term.schema(s)
	expected := evaluationText("token-language-present")
	actual := r.value.TokenLanguage != nil
	return r.boolValue(expected, true, actual)
}

func (termHasTokenLanguage) referenceExpectation() {}

func (e termHasTokenLanguage) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.term.reference(ref)
	expected := evaluationText("token-language-present")
	actual := r.value.TokenLanguage != nil
	return r.boolValue(expected, true, actual)
}

func (termHasTokenLanguage) inspectionExpectation() {}

func (e termHasTokenLanguage) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.term.inspection(i)
	expected := evaluationText("token-language-present")
	actual := r.value.TokenLanguage != nil
	return r.boolValue(expected, true, actual)
}

func (termHasTokenLanguage) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (termFragments) schemaExpectation() {}

func (e termFragments) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.term.schema(s)
	expected := evaluationText("token language present with exact fragments in order")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	language := r.value.TokenLanguage
	if language == nil {
		detail := observed(subjectTokenLanguage, observationAbsent)
		return disprovedResult(r.subject, expected, detail)
	}
	return compareSequence(r.subject, "token-language fragments", e.fragments, language.Fragments)
}

func (termFragments) referenceExpectation() {}

func (e termFragments) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.term.reference(ref)
	expected := evaluationText("token language present with exact fragments in order")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	language := r.value.TokenLanguage
	if language == nil {
		detail := observed(subjectTokenLanguage, observationAbsent)
		return disprovedResult(r.subject, expected, detail)
	}
	return compareSequence(r.subject, "token-language fragments", e.fragments, language.Fragments)
}

func (termFragments) inspectionExpectation() {}

func (e termFragments) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.term.inspection(i)
	expected := evaluationText("token language present with exact fragments in order")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	language := r.value.TokenLanguage
	if language == nil {
		detail := observed(subjectTokenLanguage, observationAbsent)
		return disprovedResult(r.subject, expected, detail)
	}
	return compareSequence(r.subject, "token-language fragments", e.fragments, language.Fragments)
}

func (termFragments) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (l ArgumentTermLocator) schema(schema *cli.Schema) resolution[cli.ArgumentTermSchema] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.ArgumentTermSchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.schemaRecord(schema)
}

func (l ArgumentTermLocator) schemaRecord(schema *cli.Schema) resolution[cli.ArgumentTermSchema] {
	label := l.label()
	if schema == nil {
		detail := observed(subjectArgumentTerm, observationInvalidLocator)
		r := resolution[cli.ArgumentTermSchema]{
			subject: label,
			detail:  detail,
		}
		return r
	}
	if coordinate, ok := l.coordinate.(termByID); ok {
		return declaredRecord(schema.ArgumentTerms, coordinate.id, label, subjectArgumentTerm)
	}
	domain := l.schemaDomain(schema)
	if domain.status != resolutionFound {
		return domain.project(cli.ArgumentTermSchema{}, label)
	}
	selected := l.selectSchema(label, domain.value, schema)
	missing := evaluationText("argument-term relationship points to missing detail")
	return relatedRecord(schema.ArgumentTerms, selected, missing)
}

func (l ArgumentTermLocator) reference(reference cli.Reference) resolution[cli.ArgumentTermReference] {
	if invalidSubject, invalidDetail := l.invalid(); invalidDetail != nil {
		r := resolution[cli.ArgumentTermReference]{
			status:  resolutionInvalid,
			subject: invalidSubject,
			detail:  invalidDetail,
		}
		return r
	}
	return l.referenceRecord(reference)
}

func (l ArgumentTermLocator) referenceRecord(reference cli.Reference) resolution[cli.ArgumentTermReference] {
	label := l.label()
	if coordinate, ok := l.coordinate.(termByID); ok {
		return declaredRecord(reference.ArgumentTerms, coordinate.id, label, subjectArgumentTerm)
	}
	domain := l.referenceDomain(reference)
	if domain.status != resolutionFound {
		return domain.project(cli.ArgumentTermReference{}, label)
	}
	selected := l.selectReference(label, domain.value, reference)
	missing := evaluationText("argument-term relationship points to missing detail")
	return relatedRecord(reference.ArgumentTerms, selected, missing)
}

func (l ArgumentTermLocator) inspection(i cli.Inspection) resolution[cli.ArgumentTermInspection] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.ArgumentTermInspection]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.inspectionRecord(i)
}

func (l ArgumentTermLocator) inspectionRecord(i cli.Inspection) resolution[cli.ArgumentTermInspection] {
	var r resolution[cli.ArgumentTermInspection]
	label := l.label()
	if coordinate, ok := l.coordinate.(termByID); ok {
		value, ok := i.ArgumentTerms[coordinate.id]
		if ok {
			r = resolution[cli.ArgumentTermInspection]{
				status:  resolutionFound,
				value:   value,
				subject: label,
			}
			return r
		}
		if detail := catalogGap(i); detail != nil {
			r = resolution[cli.ArgumentTermInspection]{
				status:  resolutionNotProvable,
				subject: label,
				detail:  detail,
			}
			return r
		}
		detail := observed(subjectArgumentTerm, observationAbsent)
		r = resolution[cli.ArgumentTermInspection]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	}
	domain := l.inspectionDomain(i)
	if domain.status != resolutionFound {
		return domain.project(cli.ArgumentTermInspection{}, label)
	}
	selected := l.selectInspection(label, domain.value, i)
	missing := evaluationText("argument-term relationship points to missing detail")
	return relatedRecord(i.ArgumentTerms, selected, missing)
}

func (l ArgumentTermLocator) schemaDomain(schema *cli.Schema) resolution[[]cli.ArgumentTermID] {
	subject := l.label()
	owner := l.formOwner()
	if owner.coordinate != nil {
		form := owner.schemaRecord(schema)
		return form.project(form.value.Terms, subject)
	}
	parent := l.commandOwner()
	command := parent.schemaRecord(schema)
	forms := command.project(command.value.ArgumentForms, subject)
	var gap evaluationField
	selected := soleArgumentForm(forms, gap)
	missing := evaluationText("argument-form relationship points to missing detail")
	form := relatedRecord(schema.ArgumentForms, selected, missing)
	return form.project(form.value.Terms, subject)
}

func (l ArgumentTermLocator) referenceDomain(reference cli.Reference) resolution[[]cli.ArgumentTermID] {
	subject := l.label()
	owner := l.formOwner()
	if owner.coordinate != nil {
		form := owner.referenceRecord(reference)
		return form.project(form.value.Terms, subject)
	}
	parent := l.commandOwner()
	command := parent.referenceRecord(reference)
	forms := command.project(command.value.ArgumentForms, subject)
	var gap evaluationField
	selected := soleArgumentForm(forms, gap)
	missing := evaluationText("argument-form relationship points to missing detail")
	form := relatedRecord(reference.ArgumentForms, selected, missing)
	return form.project(form.value.Terms, subject)
}

func (l ArgumentTermLocator) inspectionDomain(inspection cli.Inspection) resolution[[]cli.ArgumentTermID] {
	subject := l.label()
	owner := l.formOwner()
	if owner.coordinate != nil {
		form := owner.inspectionRecord(inspection)
		return form.project(form.value.Terms, subject)
	}
	parent := l.commandOwner()
	command := parent.inspectionRecord(inspection)
	forms := command.project(command.value.ArgumentForms, subject)
	var gap evaluationField
	if !bodyRetained(command.value.ID, inspection) {
		gap = evaluationText("command argument-form domain is incomplete")
	}
	selected := soleArgumentForm(forms, gap)
	missing := evaluationText("argument-form relationship points to missing detail")
	form := relatedRecord(inspection.ArgumentForms, selected, missing)
	return form.project(form.value.Terms, subject)
}

func (l ArgumentTermLocator) selectSchema(subject evaluationField, ids []cli.ArgumentTermID, schema *cli.Schema) resolution[cli.ArgumentTermID] {
	lookup := func(id cli.ArgumentTermID) (string, string, bool) {
		term, ok := schema.ArgumentTerms[id]
		return term.Name, term.Literal, ok
	}
	return l.selectTerm(subject, ids, lookup)
}

func (l ArgumentTermLocator) selectReference(subject evaluationField, ids []cli.ArgumentTermID, reference cli.Reference) resolution[cli.ArgumentTermID] {
	lookup := func(id cli.ArgumentTermID) (string, string, bool) {
		term, ok := reference.ArgumentTerms[id]
		return term.Name, term.Literal, ok
	}
	return l.selectTerm(subject, ids, lookup)
}

func (l ArgumentTermLocator) selectInspection(subject evaluationField, ids []cli.ArgumentTermID, inspection cli.Inspection) resolution[cli.ArgumentTermID] {
	lookup := func(id cli.ArgumentTermID) (string, string, bool) {
		term, ok := inspection.ArgumentTerms[id]
		return term.Name, term.Literal, ok
	}
	return l.selectTerm(subject, ids, lookup)
}

func (helpTermExistence) helpPresentationExpectation() {}

func (e helpTermExistence) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.locator.resolve(page)
	return helpExistence(r, e.exists)
}

type termAvailability struct {
	term      ArgumentTermLocator
	available bool
}

func (termAvailability) referenceExpectation() {}

func (e termAvailability) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.term.referenceRecord(ref)
	actual := r.value.Available
	return r.boolean("available", e.available, actual)
}

func (termAvailability) inspectionExpectation() {}

func (e termAvailability) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.term.inspectionRecord(i)
	actual := r.value.Available
	return r.boolean("available", e.available, actual)
}

func (e termAvailability) invalid() (evaluationResult, bool) {
	requirement := booleanField("available", e.available)
	return coordinateFailure(e.term, requirement)
}

type termVisibility struct {
	term    ArgumentTermLocator
	visible bool
}

func (termVisibility) referenceExpectation() {}

func (e termVisibility) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.term.referenceRecord(ref)
	actual := r.value.Visible
	return r.boolean("visible", e.visible, actual)
}

func (termVisibility) inspectionExpectation() {}

func (e termVisibility) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.term.inspectionRecord(i)
	actual := r.value.Visible
	return r.boolean("visible", e.visible, actual)
}

func (e termVisibility) invalid() (evaluationResult, bool) {
	requirement := booleanField("visible", e.visible)
	return coordinateFailure(e.term, requirement)
}

func (l ArgumentTermLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.relationLabel()
	detail := observed(subjectArgumentTerm, observationInvalidLocator)
	return label, detail
}

func (e termReplacement) invalid() (evaluationResult, bool) {
	subject := e.locator.label()
	requirement := operandRequirement(requirementRequestedReplacement, e.expected)
	missing := observed(subjectArgumentTerm, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, e.locator); invalid {
		return outcome, true
	}
	if !validDeclaration(e.expected) {
		actual := observed(subjectDeclaration, observationLocatorDoesNotIdentify)
		outcome := disprovedResult(subject, requirement, actual)
		return outcome, true
	}
	return evaluationResult{}, false
}

type termExistence struct {
	locator  ArgumentTermLocator
	expected bool
}

func (termExistence) schemaExpectation() {}

func (termExistence) referenceExpectation() {}

func (termExistence) inspectionExpectation() {}

func (e termExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schemaRecord(schema)
	return r.existence(e.expected)
}

func (e termExistence) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.referenceRecord(reference)
	return r.existence(e.expected)
}

func (e termExistence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionRecord(inspection)
	return r.existence(e.expected)
}

func (e termExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.locator, requirement)
}

type termOrigin struct {
	term   ArgumentTermLocator
	origin cli.DeclarationOrigin
}

func (termOrigin) schemaExpectation()     {}
func (termOrigin) referenceExpectation()  {}
func (termOrigin) inspectionExpectation() {}

func (termOrigin) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e termOrigin) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.term.schema(s)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

func (e termOrigin) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.term.reference(ref)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

func (e termOrigin) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.term.inspection(i)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

type termRelease struct {
	term    ArgumentTermLocator
	release cli.ReleaseLifecycle
}

func (termRelease) schemaExpectation()     {}
func (termRelease) referenceExpectation()  {}
func (termRelease) inspectionExpectation() {}

func (termRelease) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e termRelease) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.term.schema(s)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

func (e termRelease) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.term.reference(ref)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

func (e termRelease) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.term.inspection(i)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

type termNoReplacement struct {
	term ArgumentTermLocator
}

func (termNoReplacement) schemaExpectation()     {}
func (termNoReplacement) referenceExpectation()  {}
func (termNoReplacement) inspectionExpectation() {}

func (termNoReplacement) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e termNoReplacement) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.term.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

func (e termNoReplacement) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.term.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

func (e termNoReplacement) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.term.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

type termReplacementPresentation struct {
	term         ArgumentTermLocator
	presentation string
}

func (termReplacementPresentation) schemaExpectation()     {}
func (termReplacementPresentation) referenceExpectation()  {}
func (termReplacementPresentation) inspectionExpectation() {}

func (termReplacementPresentation) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e termReplacementPresentation) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.term.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

func (e termReplacementPresentation) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.term.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

func (e termReplacementPresentation) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.term.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

type termMigration struct {
	term       ArgumentTermLocator
	deprecated bool
}

func (termMigration) schemaExpectation()     {}
func (termMigration) referenceExpectation()  {}
func (termMigration) inspectionExpectation() {}

func (termMigration) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e termMigration) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.term.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func (e termMigration) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.term.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func (e termMigration) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.term.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func soleArgumentForm(forms resolution[[]cli.ArgumentFormID], gap evaluationField) resolution[cli.ArgumentFormID] {
	r := forms.project(cli.ArgumentFormID(0), forms.subject)
	if r.status != resolutionFound {
		return r
	}
	switch len(forms.value) {
	case 0:
		if gap != nil {
			r.status = resolutionNotProvable
			r.detail = gap
		} else {
			r.status = resolutionAbsent
			r.detail = observed(subjectArgumentForm, observationAbsent)
		}
	case 1:
		r.value = forms.value[0]
	default:
		text := fmt.Sprintf("command has %d argument forms; select one explicitly", len(forms.value))
		r.status = resolutionAmbiguous
		r.detail = evaluationText(text)
	}
	return r
}

func (l ArgumentTermLocator) selectTerm(subject evaluationField, ids []cli.ArgumentTermID, lookup func(cli.ArgumentTermID) (string, string, bool)) resolution[cli.ArgumentTermID] {
	if c, ok := l.coordinate.(termFormIndex); ok {
		return ordinal(ids, c.index, subject, subjectArgumentTerm, nil)
	}
	matches := l.matcher()
	if matches == nil {
		detail := observed(subjectArgumentTerm, observationInvalidLocator)
		r := resolution[cli.ArgumentTermID]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	var first cli.ArgumentTermID
	var count int
	var gap evaluationField
	for _, id := range ids {
		name, literal, ok := lookup(id)
		if !ok {
			gap = evaluationText("argument-term lookup domain is incomplete")
			continue
		}
		if !matches(name, literal) {
			continue
		}
		if count == 0 {
			first = id
		}
		count++
	}
	absent := observed(subjectArgumentTerm, observationAbsent)
	ambiguous := cardinalityField{
		name:  termAmbiguityDetail,
		count: count,
	}
	return retainedMatch(first, count, subject, absent, gap, ambiguous)
}
