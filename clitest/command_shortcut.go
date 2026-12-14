package clitest

import (
	"strconv"

	"github.com/abstractionsinc/commandment/cli"
)

// CommandShortcutDefaultLocator identifies one public shortcut default on a command entry by
// its ordered index. It preserves the exposed typed-value or lexical-value relationships; the
// zero value is invalid.
type CommandShortcutDefaultLocator struct {
	entry CommandEntryLocator
	index int
}

// CommandShortcutValueLocator identifies the typed semantic value branch of one shortcut default.
// Presence is established by the shortcut default's nonzero destination; its zero value is invalid.
type CommandShortcutValueLocator struct {
	defaultLocator CommandShortcutDefaultLocator
}

// CommandShortcutValueSequenceLocator identifies the ordered sequence representation of one typed
// shortcut value. Its zero value is invalid.
type CommandShortcutValueSequenceLocator struct {
	value CommandShortcutValueLocator
}

// CommandShortcutValueKeyedLocator identifies the keyed representation of one typed shortcut
// value. Its zero value is invalid.
type CommandShortcutValueKeyedLocator struct {
	value CommandShortcutValueLocator
}

// CommandShortcutValueKeyedEntryLocator identifies one ordered keyed entry within a typed shortcut
// value. Its zero value is invalid.
type CommandShortcutValueKeyedEntryLocator struct {
	keyed CommandShortcutValueKeyedLocator
	index int
}

// ShortcutDefaultCount returns a reusable declaration expectation that checks the shortcut
// default count exposed by the located command entry.
func (l CommandEntryLocator) ShortcutDefaultCount(expected int) DeclarationExpectation {
	e := shortcutCount{
		entry: l,
		count: expected,
	}
	return e
}

// ShortcutDefaultAt returns a locator for the shortcut default at the supplied public ordered
// index of the located command entry. It does not search for or silently choose a first match.
func (l CommandEntryLocator) ShortcutDefaultAt(index int) CommandShortcutDefaultLocator {
	locator := CommandShortcutDefaultLocator{
		entry: l,
		index: index,
	}
	return locator
}

// Shortcut returns a locator for the uniquely resolved shortcut entry named name under the located
// command.
func (l CommandLocator) Shortcut(name string) CommandEntryLocator {
	coordinate := commandEntryByShortcut{
		command: l,
		name:    name,
	}
	state := CommandEntryLocator{
		coordinate: coordinate,
	}
	return state
}

// Destination returns a declaration expectation that checks the shortcut default's destination
// relationship resolves to the same public value identity as the expected locator.
func (l CommandShortcutDefaultLocator) Destination(expected ValueLocator) DeclarationExpectation {
	e := shortcutDestination{
		shortcut:    l,
		destination: expected,
	}
	return e
}

// Value returns a locator for the typed semantic value branch of the shortcut default.
// Lexical spelling defaults do not expose this branch.
func (l CommandShortcutDefaultLocator) Value() CommandShortcutValueLocator {
	value := CommandShortcutValueLocator{
		defaultLocator: l,
	}
	return value
}

// Sensitive returns an expectation that checks the typed shortcut value is marked sensitive.
func (l CommandShortcutValueLocator) Sensitive() DeclarationExpectation {
	e := shortcutSensitive{
		value: l,
	}
	return e
}

// Redacted returns an expectation that checks the typed shortcut value has a redacted canonical
// representation.
func (l CommandShortcutValueLocator) Redacted() DeclarationExpectation {
	e := shortcutRedacted{
		value: l,
	}
	return e
}

// NoRepresentation returns an expectation that checks the typed shortcut value is present but has
// no canonical detached representation.
func (l CommandShortcutValueLocator) NoRepresentation() DeclarationExpectation {
	e := shortcutNoRepresentation{
		value: l,
	}
	return e
}

// Scalar returns a locator for the typed shortcut value's scalar literal representation.
func (l CommandShortcutValueLocator) Scalar() DeclarationValueLiteralLocator {
	c := &literalFromShortcutScalar{
		CommandShortcutValueLocator: l,
	}
	literal := DeclarationValueLiteralLocator{
		coordinate: c,
	}
	return literal
}

// Sequence returns a locator for the typed shortcut value's ordered sequence representation.
func (l CommandShortcutValueLocator) Sequence() CommandShortcutValueSequenceLocator {
	sequence := CommandShortcutValueSequenceLocator{
		value: l,
	}
	return sequence
}

// Keyed returns a locator for the typed shortcut value's ordered keyed representation.
func (l CommandShortcutValueLocator) Keyed() CommandShortcutValueKeyedLocator {
	keyed := CommandShortcutValueKeyedLocator{
		value: l,
	}
	return keyed
}

// ElementType returns an expectation that checks the sequence element type.
func (l CommandShortcutValueSequenceLocator) ElementType(expected cli.ValueType) DeclarationExpectation {
	e := shortcutElementType{
		sequence: l,
		kind:     expected,
	}
	return e
}

// ElementCount returns an expectation that checks the sequence element count.
func (l CommandShortcutValueSequenceLocator) ElementCount(expected int) DeclarationExpectation {
	e := shortcutElements{
		sequence: l,
		count:    expected,
	}
	return e
}

// ElementAt returns a literal locator for one sequence element by public order.
func (l CommandShortcutValueSequenceLocator) ElementAt(index int) DeclarationValueLiteralLocator {
	c := &literalFromShortcutSequence{
		CommandShortcutValueLocator: l.value,
		index:                       index,
	}
	literal := DeclarationValueLiteralLocator{
		coordinate: c,
	}
	return literal
}

// KeyType returns an expectation that checks the keyed representation's key type.
func (l CommandShortcutValueKeyedLocator) KeyType(expected cli.ValueType) DeclarationExpectation {
	e := shortcutKeyType{
		keyed: l,
		kind:  expected,
	}
	return e
}

// ValueType returns an expectation that checks the keyed representation's value type.
func (l CommandShortcutValueKeyedLocator) ValueType(expected cli.ValueType) DeclarationExpectation {
	e := shortcutValueType{
		keyed: l,
		kind:  expected,
	}
	return e
}

// EntryCount returns an expectation that checks the keyed entry count.
func (l CommandShortcutValueKeyedLocator) EntryCount(expected int) DeclarationExpectation {
	e := shortcutEntries{
		keyed: l,
		count: expected,
	}
	return e
}

// EntryAt returns a locator for one keyed entry by public order.
func (l CommandShortcutValueKeyedLocator) EntryAt(index int) CommandShortcutValueKeyedEntryLocator {
	entryLocator := CommandShortcutValueKeyedEntryLocator{
		keyed: l,
		index: index,
	}
	return entryLocator
}

// Key returns a literal locator for the entry key.
func (l CommandShortcutValueKeyedEntryLocator) Key() DeclarationValueLiteralLocator {
	c := &literalFromShortcutKey{
		CommandShortcutValueLocator: l.keyed.value,
		index:                       l.index,
	}
	literal := DeclarationValueLiteralLocator{
		coordinate: c,
	}
	return literal
}

// Value returns a literal locator for the entry value.
func (l CommandShortcutValueKeyedEntryLocator) Value() DeclarationValueLiteralLocator {
	c := &literalFromShortcutValue{
		CommandShortcutValueLocator: l.keyed.value,
		index:                       l.index,
	}
	literal := DeclarationValueLiteralLocator{
		coordinate: c,
	}
	return literal
}

// Spelling returns a reusable declaration expectation that checks the public spelling exposed
// by the located public subject.
func (l CommandShortcutDefaultLocator) Spelling(expected string) DeclarationExpectation {
	e := shortcutSpelling{
		shortcut: l,
		spelling: expected,
	}
	return e
}

// ValueCount returns a reusable declaration expectation that checks the lexical value count exposed
// by the located spelling-default branch.
func (l CommandShortcutDefaultLocator) ValueCount(expected int) DeclarationExpectation {
	e := shortcutValues{
		shortcut: l,
		count:    expected,
	}
	return e
}

// ValueAt returns a locator for the lexical value at the supplied public ordered index of the
// located spelling-default branch. It does not search for or silently choose a first match.
func (l CommandShortcutDefaultLocator) ValueAt(index int) DeclarationValueLiteralLocator {
	c := &literalFromShortcutLexical{
		CommandShortcutDefaultLocator: l,
		index:                         index,
	}
	literal := DeclarationValueLiteralLocator{
		coordinate: c,
	}
	return literal
}

func (l CommandShortcutDefaultLocator) label() evaluationField {
	parent := l.entry.label()
	return indexedSubject(subjectShortcutDefault, l.index, parent)
}

func (l CommandShortcutDefaultLocator) invalidSubject() (semanticSubject, bool) {
	if l.index < 0 {
		return subjectShortcutDefault, true
	}
	if !l.entry.valid() {
		return subjectCommandEntry, true
	}
	return subjectInvalid, false
}

func (l CommandShortcutDefaultLocator) invalidDetail() evaluationField {
	subject, invalid := l.invalidSubject()
	if !invalid {
		return nil
	}
	return observed(subject, observationInvalidLocator)
}

func (l CommandShortcutDefaultLocator) schema(s *cli.Schema) resolution[cli.CommandShortcutDefaultSchema] {
	if detail := l.invalidDetail(); detail != nil {
		subject := l.label()
		r := resolution[cli.CommandShortcutDefaultSchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.schemaRecord(s)
}

func (l CommandShortcutDefaultLocator) schemaRecord(s *cli.Schema) resolution[cli.CommandShortcutDefaultSchema] {
	subject := l.label()
	entry := l.entry.schemaRecord(s)
	defaults := entry.project(entry.value.Defaults, subject)
	absent := observed(subjectShortcutDefault, observationAbsent)
	return selectAt(defaults, l.index, absent)
}

func (l CommandShortcutValueLocator) schema(s *cli.Schema) resolution[cli.ValueDefault] {
	shortcut := l.defaultLocator.schema(s)
	subject := evaluationText("shortcut typed value")
	if shortcut.status != resolutionFound {
		return shortcut.project(cli.ValueDefault{}, subject)
	}
	if shortcut.value.Destination == 0 {
		detail := evaluationText("typed shortcut value is absent")
		r := resolution[cli.ValueDefault]{
			status:  resolutionAbsent,
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return shortcut.project(shortcut.value.Value, subject)
}

func (l CommandShortcutDefaultLocator) reference(ref cli.Reference) resolution[cli.CommandShortcutDefaultReference] {
	if detail := l.invalidDetail(); detail != nil {
		subject := l.label()
		r := resolution[cli.CommandShortcutDefaultReference]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.referenceRecord(ref)
}

func (l CommandShortcutDefaultLocator) referenceRecord(ref cli.Reference) resolution[cli.CommandShortcutDefaultReference] {
	subject := l.label()
	entry := l.entry.referenceRecord(ref)
	defaults := entry.project(entry.value.Defaults, subject)
	absent := observed(subjectShortcutDefault, observationAbsent)
	return selectAt(defaults, l.index, absent)
}

func (l CommandShortcutValueLocator) reference(ref cli.Reference) resolution[cli.ValueDefault] {
	shortcut := l.defaultLocator.reference(ref)
	subject := evaluationText("shortcut typed value")
	if shortcut.status != resolutionFound {
		return shortcut.project(cli.ValueDefault{}, subject)
	}
	if shortcut.value.Destination == 0 {
		detail := evaluationText("typed shortcut value is absent")
		r := resolution[cli.ValueDefault]{
			status:  resolutionAbsent,
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return shortcut.project(shortcut.value.Value, subject)
}

func (l CommandShortcutDefaultLocator) inspection(i cli.Inspection) resolution[cli.CommandShortcutDefaultInspection] {
	if detail := l.invalidDetail(); detail != nil {
		subject := l.label()
		r := resolution[cli.CommandShortcutDefaultInspection]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.inspectionRecord(i)
}

func (l CommandShortcutDefaultLocator) inspectionRecord(i cli.Inspection) resolution[cli.CommandShortcutDefaultInspection] {
	subject := l.label()
	entry := l.entry.inspectionRecord(i)
	defaults := entry.project(entry.value.Defaults, subject)
	absent := observed(subjectShortcutDefault, observationAbsent)
	return selectAt(defaults, l.index, absent)
}

func (l CommandShortcutValueLocator) inspection(i cli.Inspection) resolution[cli.ValueDefault] {
	shortcut := l.defaultLocator.inspection(i)
	subject := evaluationText("shortcut typed value")
	if shortcut.status != resolutionFound {
		return shortcut.project(cli.ValueDefault{}, subject)
	}
	if shortcut.value.Destination == 0 {
		detail := evaluationText("typed shortcut value is absent")
		r := resolution[cli.ValueDefault]{
			status:  resolutionAbsent,
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return shortcut.project(shortcut.value.Value, subject)
}

func sequenceOf(r resolution[cli.ValueDefault]) resolution[cli.ValueSequenceLiteral] {
	subject := evaluationText("shortcut sequence")
	if r.status != resolutionFound {
		return r.project(cli.ValueSequenceLiteral{}, subject)
	}
	if r.value.Sequence == nil {
		result := resolution[cli.ValueSequenceLiteral]{
			status:  resolutionAbsent,
			subject: subject,
			detail:  evaluationText("shortcut sequence is absent"),
		}
		return result
	}
	return r.project(*r.value.Sequence, subject)
}

func keyedOf(r resolution[cli.ValueDefault]) resolution[cli.ValueKeyedLiteral] {
	subject := evaluationText("shortcut keyed value")
	if r.status != resolutionFound {
		return r.project(cli.ValueKeyedLiteral{}, subject)
	}
	if r.value.Keyed == nil {
		result := resolution[cli.ValueKeyedLiteral]{
			status:  resolutionAbsent,
			subject: subject,
			detail:  evaluationText("shortcut keyed value is absent"),
		}
		return result
	}
	return r.project(*r.value.Keyed, subject)
}

type shortcutCount struct {
	entry CommandEntryLocator
	count int
}

func (shortcutCount) schemaExpectation() {}

func (shortcutCount) referenceExpectation() {}

func (shortcutCount) inspectionExpectation() {}

func (e shortcutCount) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.entry.schema(s)
	subject := evaluationText("command entry")
	requirement := evaluationText("shortcut-default-count")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	actual := len(r.value.Defaults)
	if actual == e.count {
		return provedResult
	}
	expectedText := strconv.Itoa(e.count)
	observedText := strconv.Itoa(actual)
	expected := evaluationText(expectedText)
	observed := evaluationText(observedText)
	expectedField := property(requirement, expected)
	detail := property(requirement, observed)
	return disprovedResult(subject, expectedField, detail)
}

func (e shortcutCount) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.reference(ref)
	subject := evaluationText("command entry")
	requirement := evaluationText("shortcut-default-count")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	actual := len(r.value.Defaults)
	if actual == e.count {
		return provedResult
	}
	expectedText := strconv.Itoa(e.count)
	observedText := strconv.Itoa(actual)
	expected := evaluationText(expectedText)
	observed := evaluationText(observedText)
	expectedField := property(requirement, expected)
	detail := property(requirement, observed)
	return disprovedResult(subject, expectedField, detail)
}

func (e shortcutCount) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspection(i)
	subject := evaluationText("command entry")
	requirement := evaluationText("shortcut-default-count")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	actual := len(r.value.Defaults)
	if actual == e.count {
		return provedResult
	}
	expectedText := strconv.Itoa(e.count)
	observedText := strconv.Itoa(actual)
	expected := evaluationText(expectedText)
	observed := evaluationText(observedText)
	expectedField := property(requirement, expected)
	detail := property(requirement, observed)
	return disprovedResult(subject, expectedField, detail)
}

func (e shortcutCount) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

type shortcutDestination struct {
	shortcut    CommandShortcutDefaultLocator
	destination ValueLocator
}

func (shortcutDestination) schemaExpectation() {}

func (shortcutDestination) referenceExpectation() {}

func (shortcutDestination) inspectionExpectation() {}

func (e shortcutDestination) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.shortcut.schemaRecord(s)
	subject := r.subject
	requirement := evaluationText("destination")
	if r.status != resolutionFound {
		return r.declarationFailure(requirement)
	}
	id := e.destination.schemaID(s)
	expected := e.destination.safeLabel()
	expectedField := property(requirement, expected)
	if id.status != resolutionFound {
		id.subject = subject
		return id.failure(expectedField)
	}
	if r.value.Destination == id.value {
		return provedResult
	}
	actual := evaluationText("destination has different value identity")
	return disprovedResult(subject, expectedField, actual)
}

func (e shortcutDestination) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.shortcut.referenceRecord(ref)
	subject := r.subject
	requirement := evaluationText("destination")
	if r.status != resolutionFound {
		return r.declarationFailure(requirement)
	}
	id := e.destination.referenceID(ref)
	expected := e.destination.safeLabel()
	expectedField := property(requirement, expected)
	if id.status != resolutionFound {
		id.subject = subject
		return id.failure(expectedField)
	}
	if r.value.Destination == id.value {
		return provedResult
	}
	actual := evaluationText("destination has different value identity")
	return disprovedResult(subject, expectedField, actual)
}

func (e shortcutDestination) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.shortcut.inspectionRecord(i)
	subject := r.subject
	requirement := evaluationText("destination")
	if r.status != resolutionFound {
		return r.declarationFailure(requirement)
	}
	id := e.destination.inspectionID(i)
	expected := e.destination.safeLabel()
	expectedField := property(requirement, expected)
	if id.status != resolutionFound {
		id.subject = subject
		return id.failure(expectedField)
	}
	if r.value.Destination == id.value {
		return provedResult
	}
	actual := evaluationText("destination has different value identity")
	return disprovedResult(subject, expectedField, actual)
}

func (e shortcutDestination) invalid() (evaluationResult, bool) {
	subject := evaluationText("shortcut default")
	requirement := evaluationText("destination")
	if _, invalid := e.shortcut.invalidSubject(); invalid {
		detail := observed(subjectShortcutDefault, observationInvalidLocator)
		outcome := disprovedResult(subject, requirement, detail)
		return outcome, true
	}
	if !e.destination.valid() {
		detail := evaluationText("expected value locator is invalid")
		outcome := disprovedResult(subject, requirement, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

type shortcutSpelling struct {
	shortcut CommandShortcutDefaultLocator
	spelling string
}

func (shortcutSpelling) schemaExpectation() {}

func (shortcutSpelling) referenceExpectation() {}

func (shortcutSpelling) inspectionExpectation() {}

func (e shortcutSpelling) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.shortcut.schemaRecord(s)
	subject := evaluationText("shortcut default")
	requirement := evaluationText("spelling")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	actual := r.value.Spelling
	if actual == e.spelling {
		return provedResult
	}
	expected := evaluationText(e.spelling)
	observed := evaluationText(actual)
	expectedField := property(requirement, expected)
	detail := property(requirement, observed)
	return disprovedResult(subject, expectedField, detail)
}

func (e shortcutSpelling) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.shortcut.referenceRecord(ref)
	subject := evaluationText("shortcut default")
	requirement := evaluationText("spelling")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	actual := r.value.Spelling
	if actual == e.spelling {
		return provedResult
	}
	expected := evaluationText(e.spelling)
	observed := evaluationText(actual)
	expectedField := property(requirement, expected)
	detail := property(requirement, observed)
	return disprovedResult(subject, expectedField, detail)
}

func (e shortcutSpelling) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.shortcut.inspectionRecord(i)
	subject := evaluationText("shortcut default")
	requirement := evaluationText("spelling")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	actual := r.value.Spelling
	if actual == e.spelling {
		return provedResult
	}
	expected := evaluationText(e.spelling)
	observed := evaluationText(actual)
	expectedField := property(requirement, expected)
	detail := property(requirement, observed)
	return disprovedResult(subject, expectedField, detail)
}

func (e shortcutSpelling) invalid() (evaluationResult, bool) {
	if _, invalid := e.shortcut.invalidSubject(); invalid {
		subject := evaluationText("shortcut default")
		requirement := evaluationText("spelling")
		detail := observed(subjectShortcutDefault, observationInvalidLocator)
		outcome := disprovedResult(subject, requirement, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

type shortcutValues struct {
	shortcut CommandShortcutDefaultLocator
	count    int
}

func (shortcutValues) schemaExpectation() {}

func (shortcutValues) referenceExpectation() {}

func (shortcutValues) inspectionExpectation() {}

func (e shortcutValues) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.shortcut.schemaRecord(s)
	subject := evaluationText("shortcut default")
	requirement := evaluationText("value-count")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	actual := len(r.value.Values)
	if actual == e.count {
		return provedResult
	}
	expectedText := strconv.Itoa(e.count)
	observedText := strconv.Itoa(actual)
	expected := evaluationText(expectedText)
	observed := evaluationText(observedText)
	expectedField := property(requirement, expected)
	detail := property(requirement, observed)
	return disprovedResult(subject, expectedField, detail)
}

func (e shortcutValues) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.shortcut.referenceRecord(ref)
	subject := evaluationText("shortcut default")
	requirement := evaluationText("value-count")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	actual := len(r.value.Values)
	if actual == e.count {
		return provedResult
	}
	expectedText := strconv.Itoa(e.count)
	observedText := strconv.Itoa(actual)
	expected := evaluationText(expectedText)
	observed := evaluationText(observedText)
	expectedField := property(requirement, expected)
	detail := property(requirement, observed)
	return disprovedResult(subject, expectedField, detail)
}

func (e shortcutValues) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.shortcut.inspectionRecord(i)
	subject := evaluationText("shortcut default")
	requirement := evaluationText("value-count")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	actual := len(r.value.Values)
	if actual == e.count {
		return provedResult
	}
	expectedText := strconv.Itoa(e.count)
	observedText := strconv.Itoa(actual)
	expected := evaluationText(expectedText)
	observed := evaluationText(observedText)
	expectedField := property(requirement, expected)
	detail := property(requirement, observed)
	return disprovedResult(subject, expectedField, detail)
}

func (e shortcutValues) invalid() (evaluationResult, bool) {
	if _, invalid := e.shortcut.invalidSubject(); invalid {
		subject := evaluationText("shortcut default")
		requirement := evaluationText("value-count")
		detail := observed(subjectShortcutDefault, observationInvalidLocator)
		outcome := disprovedResult(subject, requirement, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

type shortcutSensitive struct {
	value CommandShortcutValueLocator
}

func (shortcutSensitive) schemaExpectation() {}

func (shortcutSensitive) referenceExpectation() {}

func (shortcutSensitive) inspectionExpectation() {}

func (e shortcutSensitive) evaluate(r resolution[cli.ValueDefault]) evaluationResult {
	subject := evaluationText("shortcut typed value")
	requirement := evaluationText("property")
	if r.status != resolutionFound {
		return r.declarationFailure(requirement)
	}
	actual := r.value.Sensitive
	if actual {
		return provedResult
	}
	name := requirementSensitive
	expected := evaluationBool(true)
	observed := evaluationBool(actual)
	expectedField := property(name, expected)
	detail := property(name, observed)
	return disprovedResult(subject, expectedField, detail)
}

func (e shortcutSensitive) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.value.schema(s)
	return e.evaluate(r)
}

func (e shortcutSensitive) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.value.reference(ref)
	return e.evaluate(r)
}

func (e shortcutSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.value.inspection(i)
	return e.evaluate(r)
}

func (e shortcutSensitive) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

type shortcutRedacted struct {
	value CommandShortcutValueLocator
}

func (shortcutRedacted) schemaExpectation() {}

func (shortcutRedacted) referenceExpectation() {}

func (shortcutRedacted) inspectionExpectation() {}

func (e shortcutRedacted) evaluate(r resolution[cli.ValueDefault]) evaluationResult {
	subject := evaluationText("shortcut typed value")
	requirement := evaluationText("property")
	if r.status != resolutionFound {
		return r.declarationFailure(requirement)
	}
	actual := r.value.Redacted
	if actual {
		return provedResult
	}
	name := evaluationText("redacted")
	expected := evaluationBool(true)
	observed := evaluationBool(actual)
	expectedField := property(name, expected)
	detail := property(name, observed)
	return disprovedResult(subject, expectedField, detail)
}

func (e shortcutRedacted) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.value.schema(s)
	return e.evaluate(r)
}

func (e shortcutRedacted) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.value.reference(ref)
	return e.evaluate(r)
}

func (e shortcutRedacted) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.value.inspection(i)
	return e.evaluate(r)
}

func (e shortcutRedacted) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

type shortcutNoRepresentation struct {
	value CommandShortcutValueLocator
}

func (shortcutNoRepresentation) schemaExpectation() {}

func (shortcutNoRepresentation) referenceExpectation() {}

func (shortcutNoRepresentation) inspectionExpectation() {}

func (e shortcutNoRepresentation) evaluate(r resolution[cli.ValueDefault]) evaluationResult {
	subject := evaluationText("shortcut typed value")
	requirement := evaluationText("property")
	if r.status != resolutionFound {
		return r.declarationFailure(requirement)
	}
	actual := r.value.HasRepresentation
	if !actual {
		return provedResult
	}
	name := evaluationText("has-representation")
	expected := evaluationBool(false)
	observed := evaluationBool(actual)
	expectedField := property(name, expected)
	detail := property(name, observed)
	return disprovedResult(subject, expectedField, detail)
}

func (e shortcutNoRepresentation) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.value.schema(s)
	return e.evaluate(r)
}

func (e shortcutNoRepresentation) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.value.reference(ref)
	return e.evaluate(r)
}

func (e shortcutNoRepresentation) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.value.inspection(i)
	return e.evaluate(r)
}

func (e shortcutNoRepresentation) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

type shortcutElementType struct {
	sequence CommandShortcutValueSequenceLocator
	kind     cli.ValueType
}

func (shortcutElementType) schemaExpectation() {}

func (shortcutElementType) referenceExpectation() {}

func (shortcutElementType) inspectionExpectation() {}

func (e shortcutElementType) evaluate(r resolution[cli.ValueSequenceLiteral]) evaluationResult {
	subject := evaluationText("shortcut sequence")
	requirement := evaluationText("property")
	if r.status != resolutionFound {
		return r.declarationFailure(requirement)
	}
	actual := r.value.ElementType
	if actual == e.kind {
		return provedResult
	}
	name := evaluationText("element-type")
	value := valueTypeField(e.kind)
	expectedField := property(name, value)
	payload := valueTypeField(actual)
	detail := property(name, payload)
	return disprovedResult(subject, expectedField, detail)
}

func (e shortcutElementType) evaluateSchema(s *cli.Schema) evaluationResult {
	value := e.sequence.value.schema(s)
	r := sequenceOf(value)
	return e.evaluate(r)
}

func (e shortcutElementType) evaluateReference(ref cli.Reference) evaluationResult {
	value := e.sequence.value.reference(ref)
	r := sequenceOf(value)
	return e.evaluate(r)
}

func (e shortcutElementType) evaluateInspection(i cli.Inspection) evaluationResult {
	value := e.sequence.value.inspection(i)
	r := sequenceOf(value)
	return e.evaluate(r)
}

func (e shortcutElementType) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

type shortcutElements struct {
	sequence CommandShortcutValueSequenceLocator
	count    int
}

func (shortcutElements) schemaExpectation() {}

func (shortcutElements) referenceExpectation() {}

func (shortcutElements) inspectionExpectation() {}

func (e shortcutElements) evaluate(r resolution[cli.ValueSequenceLiteral]) evaluationResult {
	subject := evaluationText("shortcut sequence")
	requirement := evaluationText("property")
	if r.status != resolutionFound {
		return r.declarationFailure(requirement)
	}
	actual := len(r.value.Elements)
	if actual == e.count {
		return provedResult
	}
	name := evaluationText("element-count")
	expectedText := strconv.Itoa(e.count)
	observedText := strconv.Itoa(actual)
	expected := evaluationText(expectedText)
	observed := evaluationText(observedText)
	expectedField := property(name, expected)
	detail := property(name, observed)
	return disprovedResult(subject, expectedField, detail)
}

func (e shortcutElements) evaluateSchema(s *cli.Schema) evaluationResult {
	value := e.sequence.value.schema(s)
	r := sequenceOf(value)
	return e.evaluate(r)
}

func (e shortcutElements) evaluateReference(ref cli.Reference) evaluationResult {
	value := e.sequence.value.reference(ref)
	r := sequenceOf(value)
	return e.evaluate(r)
}

func (e shortcutElements) evaluateInspection(i cli.Inspection) evaluationResult {
	value := e.sequence.value.inspection(i)
	r := sequenceOf(value)
	return e.evaluate(r)
}

func (e shortcutElements) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

type shortcutKeyType struct {
	keyed CommandShortcutValueKeyedLocator
	kind  cli.ValueType
}

func (shortcutKeyType) schemaExpectation() {}

func (shortcutKeyType) referenceExpectation() {}

func (shortcutKeyType) inspectionExpectation() {}

func (e shortcutKeyType) evaluate(r resolution[cli.ValueKeyedLiteral]) evaluationResult {
	subject := evaluationText("shortcut keyed value")
	requirement := evaluationText("property")
	if r.status != resolutionFound {
		return r.declarationFailure(requirement)
	}
	actual := r.value.KeyType
	if actual == e.kind {
		return provedResult
	}
	name := evaluationText("key-type")
	value := valueTypeField(e.kind)
	expectedField := property(name, value)
	payload := valueTypeField(actual)
	detail := property(name, payload)
	return disprovedResult(subject, expectedField, detail)
}

func (e shortcutKeyType) evaluateSchema(s *cli.Schema) evaluationResult {
	value := e.keyed.value.schema(s)
	r := keyedOf(value)
	return e.evaluate(r)
}

func (e shortcutKeyType) evaluateReference(ref cli.Reference) evaluationResult {
	value := e.keyed.value.reference(ref)
	r := keyedOf(value)
	return e.evaluate(r)
}

func (e shortcutKeyType) evaluateInspection(i cli.Inspection) evaluationResult {
	value := e.keyed.value.inspection(i)
	r := keyedOf(value)
	return e.evaluate(r)
}

func (e shortcutKeyType) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

type shortcutValueType struct {
	keyed CommandShortcutValueKeyedLocator
	kind  cli.ValueType
}

func (shortcutValueType) schemaExpectation() {}

func (shortcutValueType) referenceExpectation() {}

func (shortcutValueType) inspectionExpectation() {}

func (e shortcutValueType) evaluate(r resolution[cli.ValueKeyedLiteral]) evaluationResult {
	subject := evaluationText("shortcut keyed value")
	requirement := evaluationText("property")
	if r.status != resolutionFound {
		return r.declarationFailure(requirement)
	}
	actual := r.value.ValueType
	if actual == e.kind {
		return provedResult
	}
	name := evaluationText("value-type")
	value := valueTypeField(e.kind)
	expectedField := property(name, value)
	payload := valueTypeField(actual)
	detail := property(name, payload)
	return disprovedResult(subject, expectedField, detail)
}

func (e shortcutValueType) evaluateSchema(s *cli.Schema) evaluationResult {
	value := e.keyed.value.schema(s)
	r := keyedOf(value)
	return e.evaluate(r)
}

func (e shortcutValueType) evaluateReference(ref cli.Reference) evaluationResult {
	value := e.keyed.value.reference(ref)
	r := keyedOf(value)
	return e.evaluate(r)
}

func (e shortcutValueType) evaluateInspection(i cli.Inspection) evaluationResult {
	value := e.keyed.value.inspection(i)
	r := keyedOf(value)
	return e.evaluate(r)
}

func (e shortcutValueType) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

type shortcutEntries struct {
	keyed CommandShortcutValueKeyedLocator
	count int
}

func (shortcutEntries) schemaExpectation() {}

func (shortcutEntries) referenceExpectation() {}

func (shortcutEntries) inspectionExpectation() {}

func (e shortcutEntries) evaluate(r resolution[cli.ValueKeyedLiteral]) evaluationResult {
	subject := evaluationText("shortcut keyed value")
	requirement := evaluationText("property")
	if r.status != resolutionFound {
		return r.declarationFailure(requirement)
	}
	actual := len(r.value.Entries)
	if actual == e.count {
		return provedResult
	}
	name := evaluationText("entry-count")
	expectedText := strconv.Itoa(e.count)
	observedText := strconv.Itoa(actual)
	expected := evaluationText(expectedText)
	observed := evaluationText(observedText)
	expectedField := property(name, expected)
	detail := property(name, observed)
	return disprovedResult(subject, expectedField, detail)
}

func (e shortcutEntries) evaluateSchema(s *cli.Schema) evaluationResult {
	value := e.keyed.value.schema(s)
	r := keyedOf(value)
	return e.evaluate(r)
}

func (e shortcutEntries) evaluateReference(ref cli.Reference) evaluationResult {
	value := e.keyed.value.reference(ref)
	r := keyedOf(value)
	return e.evaluate(r)
}

func (e shortcutEntries) evaluateInspection(i cli.Inspection) evaluationResult {
	value := e.keyed.value.inspection(i)
	r := keyedOf(value)
	return e.evaluate(r)
}

func (e shortcutEntries) invalid() (evaluationResult, bool) { return evaluationResult{}, false }
