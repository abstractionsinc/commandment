package clitest

import (
	"fmt"
	"time"

	"github.com/abstractionsinc/commandment/cli"
)

type evaluationStatus uint8

const (
	evaluationStatusInvalid evaluationStatus = iota
	evaluationProved
	evaluationDisproved
	evaluationNotProvable
)

const (
	candidateLabel                         = "candidate"
	dependenciesLabel                      = "dependencies"
	environmentLabel                       = "environment"
	examplesLabel                          = "examples"
	commandGroupEntriesLabel               = "help command-group entry order"
	domainMatchesLabel                     = "matches value-domain indexes"
	advisoryMatchesLabel                   = "matches advisory-code indexes"
	semanticNameMatchesRuleCodeRecords     = "matches rule-code records"
	semanticNameMatchesAdvisoryCodeRecords = "matches advisory-code records"
	originIDsLabel                         = "origin IDs"
	blockedLabel                           = "blocked"
	noticeLabel                            = "notice"
)

type semanticSubject uint8

const (
	subjectInvalid semanticSubject = iota
	subjectArgumentForm
	subjectDelegation
	subjectDeclaration
	subjectValue
	subjectFlagSpelling
	subjectCommandDefault
	subjectCondition
	subjectRule
	subjectAdvisory
	subjectNoticeSuppression
	subjectSignalPolicy
	subjectConditionChild
	subjectValueOperand
	subjectValueOperandLiteral
	subjectFixedValue
	subjectKeyedEntry
	subjectRuleOperand
	subjectRuleOperandLiteral
	subjectSignalAction
	subjectActionEntry
	subjectCommandEntry
	subjectShortcutDefault
	subjectShortcutDefaultValue
	subjectValueDomainUse
	subjectTokenLanguage
	subjectCompletionParent
	subjectCommand
	subjectDiagnostic
	subjectSignalActionFailure
	subjectRepairSource
	subjectDiagnosticReport
	subjectDiagnosticSpanSource
	subjectDiagnosticSpan
	subjectInputSource
	subjectInputOrigin
	subjectHelpCommandGroup
	subjectLocator
	subjectStaticLiteral
	subjectHelpFlagGroup
	subjectArgumentTerm
	subjectValueDomainEntry
	subjectInspection
	subjectSignalEndpoint
	subjectRawInput
	subjectNotice
	subjectCommandProvider
	subjectStructuredFailureDetail
	subjectGrammarProfileSet
	subjectGrammarProfile
	subjectFlag
	subjectEnvironmentInput
	subjectValueDomain
	subjectParentCommand
	subjectChildCommand
	subjectFact
	subjectRelatedSignalEndpoint
	subjectOrigin
)

type semanticRequirement uint8

const (
	requirementInvalid semanticRequirement = iota
	requirementSensitive
	requirementAbsent
	requirementRequestedReplacement
	requirementNoCanonicalRepresentation
	requirementExactCanonicalTokens
	requirementExactOrigins
)

type observationCondition uint8

const (
	observationConditionInvalid observationCondition = iota
	observationAbsent
	observationInvalidLocator
	observationInvalidOrForeignLocator
	observationLocatorDoesNotIdentify
	observationTruncated
	observationNotDeclaration
	observationMustBeFlagOrArgumentTerm
	observationNoRuleFailure
	observationAbsentOrAmbiguous
	observationDifferent
	observationNoSignalEndpointRelation
	observationInvalidLocatorInExpectedCollection
)

type semanticObservation struct {
	subject   semanticSubject
	condition observationCondition
}

type evaluationField interface {
	evaluationField()
}

type evaluationText string

type quotedTextField string

type evaluationBool bool

type releaseLifecycleField cli.ReleaseLifecycle

type descriptionField cli.Description

type helpLabelsField cli.HelpLabels

type valueTypeField cli.ValueType

type countRangeField struct{ value cli.CountRange }

type stringsField []string

type cardinalityField struct {
	name  string
	count int
}

type expectedOrderField struct {
	name     string
	length   int
	mismatch *int
}

type observedOrderField struct {
	name     string
	length   int
	mismatch *int
}

type completionRangesField []cli.CompletionRange

type runesField []rune

type completionMessageField struct {
	index int
	value cli.CompletionMessage
}

type resolutionStatesField []cli.ResolutionState

type completionCursorField cli.CompletionCursor

type commandPathField []string

type commandIDField cli.CommandID

// A typed coordinate retains the difference between an opaque identity and
// public text or an ordinal. Its numeric value is for direct-subject display,
// never for comparing relationships.
type locatorIDField struct {
	noun   evaluationField
	prefix string
	value  uint64
}

func (locatorIDField) evaluationField() {}

// The relation owner explicitly selects the safe coordinate witness before
// giving it to the report writer. The writer has no proof or role decision.
func relationCoordinate(field evaluationField) evaluationField {
	switch f := field.(type) {
	case locatorIDField:
		return f.noun
	case commandIDField:
		return subjectCommand
	case qualifiedSubject:
		base := relationCoordinate(f.base)
		qualifier := relationCoordinate(f.qualifier)
		return qualifySubject(base, qualifier)
	case namedSubject:
		base := relationCoordinate(f.base)
		return subjectNamed(base, f.name)
	case indexedSubjectField:
		base := relationCoordinate(f.base)
		return subjectAt(base, f.index)
	case indexedRelationSubject:
		noun := relationCoordinate(f.noun)
		parent := relationCoordinate(f.parent)
		return indexedSubject(noun, f.index, parent)
	default:
		return field
	}
}

// Keep the validity diagnosis first. Add a coordinate only when it carries
// public path/name/ordinal detail beyond the already named invalid kind.
func operandDetail(subject, detail evaluationField) evaluationField {
	subject = relationCoordinate(subject)
	switch subject.(type) {
	case qualifiedSubject, namedSubject, indexedSubjectField, indexedRelationSubject, commandPathField:
		field := comparisonField{
			name:      detail,
			separator: "; expected coordinate: ",
			value:     subject,
		}
		return field
	default:
		return detail
	}
}

type inputSpanField cli.InputSpan

type completionSpanField cli.CompletionSpan

type signalSenderField cli.SignalSender

type timeField struct{ value time.Time }

type noticeMatchField cli.NoticeMatch

type semanticProperty struct {
	name  evaluationField
	value evaluationField
}

type qualifiedSubject struct {
	base      evaluationField
	qualifier evaluationField
}

type indexedRelationSubject struct {
	noun   evaluationField
	index  int
	parent evaluationField
}

type namedSubject struct {
	base evaluationField
	name string
}

type indexedSubjectField struct {
	base  evaluationField
	index int
}

type prefixedDetail struct {
	prefix string
	detail evaluationField
}

type comparisonField struct {
	name      evaluationField
	separator string
	value     evaluationField
}

// evaluationSummary retains the reportable prefix of failures and the verdict
// and count of all failures. A proved outcome needs no retained evidence.
type evaluationSummary struct {
	failures  []evaluationResult
	total     int
	disproved bool
}

type evaluationResult struct {
	status   evaluationStatus
	subject  evaluationField
	expected evaluationField
	observed evaluationField
}

type resolutionStatus uint8

const (
	resolutionInvalid resolutionStatus = iota
	resolutionFound
	resolutionAbsent
	resolutionNotProvable
	resolutionAmbiguous
)

type row[T any] struct {
	index  int
	record T
}

type resolution[T any] struct {
	status  resolutionStatus
	value   T
	subject evaluationField
	detail  evaluationField
}

// compareEnum compares a scalar enum with the established unqualified
// "name value" witness. The caller selects the actual semantic property.
func compareEnum[T comparable](r resolution[T], name string, expected T) evaluationResult {
	if r.status == resolutionFound && r.value == expected {
		return provedResult
	}
	text := fmt.Sprintf("%s %v", name, expected)
	want := evaluationText(text)
	if r.status != resolutionFound {
		return r.failure(want)
	}
	text = fmt.Sprintf("%s %v", name, r.value)
	seen := evaluationText(text)
	return disprovedResult(r.subject, want, seen)
}

// A raw Boolean observation can have a distinct authored requirement.
func (r resolution[T]) boolValue(expectedField evaluationField, expected, actual bool) evaluationResult {
	if r.status == resolutionFound && actual == expected {
		return provedResult
	}
	if r.status != resolutionFound {
		return r.failure(expectedField)
	}
	observed := evaluationBool(actual)
	return disprovedResult(r.subject, expectedField, observed)
}

func compareCode[T ~string](r resolution[T], code T) evaluationResult {
	if r.status == resolutionFound && r.value == code {
		return provedResult
	}
	name := evaluationText("code")
	expected := subjectNamed(name, string(code))
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	actual := subjectNamed(name, string(r.value))
	return disprovedResult(r.subject, expected, actual)
}

func compareRange(r resolution[cli.CountRange], name evaluationField, expected cli.CountRange) evaluationResult {
	if r.status == resolutionFound && r.value == expected {
		return provedResult
	}
	want := countRangeField{
		value: expected,
	}
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seen := countRangeField{
		value: r.value,
	}
	return propertyMismatch(r.subject, name, want, seen)
}

func compareQuoted(r resolution[string], name evaluationField, expected string) evaluationResult {
	if r.status == resolutionFound && r.value == expected {
		return provedResult
	}
	want := quotedTextField(expected)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seen := quotedTextField(r.value)
	return propertyMismatch(r.subject, name, want, seen)
}

// compareNamed compares public scalar properties whose witnesses use the
// common property field grammar and Go's ordinary value formatting.
func compareNamed[T comparable](r resolution[T], name evaluationField, expected T) evaluationResult {
	if r.status == resolutionFound && r.value == expected {
		return provedResult
	}
	text := fmt.Sprint(expected)
	want := evaluationText(text)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	text = fmt.Sprint(r.value)
	seen := evaluationText(text)
	return propertyMismatch(r.subject, name, want, seen)
}

// compareQualified compares the published scalar under its own subject,
// without qualifying the expected and observed fields a second time.
func compareQualified[T comparable](r resolution[T], name evaluationField, expected T) evaluationResult {
	if r.status == resolutionFound && r.value == expected {
		return provedResult
	}
	r.subject = qualifySubject(r.subject, name)
	text := fmt.Sprint(expected)
	want := evaluationText(text)
	if r.status != resolutionFound {
		return r.failure(want)
	}
	text = fmt.Sprint(r.value)
	seen := evaluationText(text)
	return disprovedResult(r.subject, want, seen)
}

func existenceRequirement(expected bool) evaluationField {
	text := fmt.Sprintf("exists=%t", expected)
	return evaluationText(text)
}

func (r resolution[T]) failure(expected evaluationField) evaluationResult {
	return r.status.failure(r.subject, expected, r.detail)
}

func (r resolution[T]) existence(expected bool) evaluationResult {
	requirement := existenceRequirement(expected)
	switch r.status {
	case resolutionFound:
		if expected {
			return provedResult
		}
		actual := evaluationText("exists=true")
		return disprovedResult(r.subject, requirement, actual)
	case resolutionAbsent:
		if !expected {
			return provedResult
		}
	case resolutionInvalid, resolutionNotProvable, resolutionAmbiguous:
	}
	return r.failure(requirement)
}

func observed(subject semanticSubject, condition observationCondition) semanticObservation {
	observation := semanticObservation{
		subject:   subject,
		condition: condition,
	}
	return observation
}

func emptyEvaluationField(field evaluationField) bool {
	if field == nil {
		return true
	}
	text, ok := field.(evaluationText)
	return ok && text == ""
}

func property(name, value evaluationField) semanticProperty {
	property := semanticProperty{
		name:  name,
		value: value,
	}
	return property
}

func qualifySubject(base, qualifier evaluationField) qualifiedSubject {
	subject := qualifiedSubject{
		base:      base,
		qualifier: qualifier,
	}
	return subject
}

func indexedSubject(noun evaluationField, index int, parent evaluationField) indexedRelationSubject {
	subject := indexedRelationSubject{
		noun:   noun,
		index:  index,
		parent: parent,
	}
	return subject
}

func subjectNamed(base evaluationField, name string) namedSubject {
	subject := namedSubject{
		base: base,
		name: name,
	}
	return subject
}

func subjectAt(base evaluationField, index int) indexedSubjectField {
	field := indexedSubjectField{
		base:  base,
		index: index,
	}
	return field
}

func withDetail(prefix string, detail evaluationField) prefixedDetail {
	result := prefixedDetail{
		prefix: prefix,
		detail: detail,
	}
	return result
}

func comparison(name, value evaluationField) comparisonField {
	field := comparisonField{
		name:      name,
		separator: " = ",
		value:     value,
	}
	return field
}

// provedResult is safe to share: evaluation results are immutable values, and
// success has no attached diagnostic payload or identity.
//
//nolint:gochecknoglobals // The package's one immutable success value is static semantic data.
var provedResult = evaluationResult{
	status: evaluationProved,
}

func disprovedResult(subject, expect, actual evaluationField) evaluationResult {
	result := evaluationResult{
		status:   evaluationDisproved,
		subject:  subject,
		expected: expect,
		observed: actual,
	}
	return result
}

func notProvableResult(subject, expect, actual evaluationField) evaluationResult {
	result := evaluationResult{
		status:   evaluationNotProvable,
		subject:  subject,
		expected: expect,
		observed: actual,
	}
	return result
}

func (s *evaluationSummary) add(outcome evaluationResult) {
	switch outcome.status {
	case evaluationProved:
		return
	case evaluationDisproved:
		s.disproved = true
	case evaluationNotProvable:
	default:
		panic("clitest: invalid evaluation status")
	}
	s.total++
	if len(s.failures) < reportMaxOutcomes {
		s.failures = append(s.failures, outcome)
	}
}

func (s *evaluationSummary) status() evaluationStatus {
	if s.disproved {
		return evaluationDisproved
	}
	if s.total != 0 {
		return evaluationNotProvable
	}
	return evaluationProved
}

func summarizeOutcomes(outcomes []evaluationResult) evaluationSummary {
	var summary evaluationSummary
	for _, outcome := range outcomes {
		summary.add(outcome)
	}
	return summary
}

func compareSequence[T comparable](subject evaluationField, name string, expected, observed []T) evaluationResult {
	for index := range min(len(expected), len(observed)) {
		if expected[index] != observed[index] {
			mismatch := new(index)
			return orderDifference(subject, name, len(expected), len(observed), mismatch)
		}
	}
	if len(expected) == len(observed) {
		return provedResult
	}
	return orderDifference(subject, name, len(expected), len(observed), nil)
}

// Callers must establish public disclosure authority before using this
// helper. A bounded byte witness distinguishes even a difference after a long
// equal prefix and escapes partial or invalid UTF-8 rather than emitting raw bytes.
func publicTextMismatch(subject evaluationField, name, expected, actual string) evaluationResult {
	const (
		wholeTextLimit = 96
		contextBytes   = 16
	)
	var index int
	for index < min(len(expected), len(actual)) && expected[index] == actual[index] {
		index++
	}
	field := func(text string) evaluationField {
		at := "end of text"
		if index < len(text) {
			at = fmt.Sprintf("byte=0x%02x", text[index])
		}
		start, end := 0, len(text)
		if len(text) > wholeTextLimit {
			start = max(0, index-contextBytes)
			end = min(len(text), index+contextBytes+1)
		}
		// Keep the raw bounded excerpt typed until the shared literal writer.
		prefix := fmt.Sprintf("length=%d; %s; bytes [%d:%d]=", len(text), at, start, end)
		excerpt := quotedTextField(text[start:end])
		return withDetail(prefix, excerpt)
	}
	text := fmt.Sprintf("%s first differing byte %d", name, index)
	label := evaluationText(text)
	want := field(expected)
	seen := field(actual)
	expectedField := property(label, want)
	actualField := property(label, seen)
	return disprovedResult(subject, expectedField, actualField)
}

func orderDifference(subject evaluationField, name string, expectedLength, observedLength int, mismatch *int) evaluationResult {
	expected := expectedOrderField{
		name:     name,
		length:   expectedLength,
		mismatch: mismatch,
	}
	observedName := name
	if limit := min(expectedLength, observedLength); mismatch == nil && limit > 0 {
		observedName = fmt.Sprintf("%s; common prefix length=%d", name, limit)
	}
	actual := observedOrderField{
		name:     observedName,
		length:   observedLength,
		mismatch: mismatch,
	}
	return disprovedResult(subject, expected, actual)
}

func nonempty(value, fallback evaluationField) evaluationField {
	if !emptyEvaluationField(value) {
		return value
	}
	return fallback
}

// retainedMatch accepts a positive retained match. A miss requires closure.
func retainedMatch[T any](first T, count int, subject, absentDetail, gap, ambiguousDetail evaluationField) resolution[T] {
	r := resolution[T]{
		subject: subject,
	}

	switch {
	case count == 1:
		r.status = resolutionFound
		r.value = first
	case count > 1:
		r.status = resolutionAmbiguous
		r.detail = ambiguousDetail
	case gap != nil:
		r.status = resolutionNotProvable
		r.detail = gap
	default:
		r.status = resolutionAbsent
		r.detail = absentDetail
	}

	return r
}

func (semanticSubject) evaluationField() {}

func (semanticRequirement) evaluationField() {}

func (semanticObservation) evaluationField() {}

func (evaluationText) evaluationField() {}

func (quotedTextField) evaluationField() {}

func (evaluationBool) evaluationField() {}

func (releaseLifecycleField) evaluationField() {}

func (descriptionField) evaluationField() {}

func (helpLabelsField) evaluationField() {}

func (valueTypeField) evaluationField() {}

func (countRangeField) evaluationField() {}

func (stringsField) evaluationField() {}

func (cardinalityField) evaluationField() {}

func (expectedOrderField) evaluationField() {}

func (observedOrderField) evaluationField() {}

func (completionRangesField) evaluationField() {}

func (runesField) evaluationField() {}

func (completionMessageField) evaluationField() {}

func (resolutionStatesField) evaluationField() {}

func (completionCursorField) evaluationField() {}

func (inputSpanField) evaluationField() {}

func (completionSpanField) evaluationField() {}

func (signalSenderField) evaluationField() {}

func (timeField) evaluationField() {}

func (semanticProperty) evaluationField() {}

func (qualifiedSubject) evaluationField() {}

func (indexedRelationSubject) evaluationField() {}

func (namedSubject) evaluationField() {}

func (indexedSubjectField) evaluationField() {}

func (prefixedDetail) evaluationField() {}

func (comparisonField) evaluationField() {}

func (*evaluationSummary) evaluationField() {}

func collectionClosureFailure(label evaluationField, name string, detail evaluationField) evaluationResult {
	expected := evaluationText("closed exact ordered " + name + " collection")
	return notProvableResult(label, expected, detail)
}

// relationshipDetailGap reports the first retained relationship whose record
// is unavailable. The semantic owner establishes the collection's authority.
func relationshipDetailGap[ID comparable, R any](actual []ID, records map[ID]R) evaluationField {
	for _, id := range actual {
		if _, ok := records[id]; !ok {
			text := fmt.Sprintf("relationship references missing detail %v", id)
			return evaluationText(text)
		}
	}
	return nil
}

// declaredRecord resolves exact membership in a closed static declaration catalog.
func declaredRecord[ID comparable, R any](records map[ID]R, id ID, subject evaluationField, kind semanticSubject) resolution[R] {
	value, found := records[id]
	r := resolution[R]{
		subject: subject,
	}
	if found {
		r.status = resolutionFound
		r.value = value
	} else {
		r.status = resolutionAbsent
		r.detail = observed(kind, observationAbsent)
	}
	return r
}

// ordinal establishes membership in an ordered relationship. A miss requires
// closure; the presence of a retained element does not.
func ordinal[ID any](ids []ID, index int, subject evaluationField, kind semanticSubject, gap evaluationField) resolution[ID] {
	r := resolution[ID]{
		subject: subject,
	}
	switch {
	case index < len(ids):
		r.status = resolutionFound
		r.value = ids[index]
	case gap == nil:
		r.status = resolutionAbsent
		r.detail = observed(kind, observationAbsent)
	default:
		r.status = resolutionNotProvable
		r.detail = gap
	}
	return r
}

// relatedRecord resolves detail required by an already published relationship.
func relatedRecord[ID comparable, R any](records map[ID]R, selected resolution[ID], missing evaluationField) resolution[R] {
	var zero R
	if selected.status != resolutionFound {
		return selected.project(zero, selected.subject)
	}
	value, found := records[selected.value]
	r := resolution[R]{
		subject: selected.subject,
	}
	if found {
		r.status = resolutionFound
		r.value = value
	} else {
		r.status = resolutionNotProvable
		r.detail = missing
	}
	return r
}

// identity projects a resolved record to the identity required for an
// ordered relation, preserving its resolution and role-safe coordinate.
func (r resolution[T]) identity[ID comparable](id ID) resolution[ID] {
	subject := relationCoordinate(r.subject)
	return r.project(id, subject)
}

func (r resolution[T]) project[V any](value V, subject evaluationField) resolution[V] {
	result := resolution[V]{
		status:  r.status,
		subject: subject,
		detail:  r.detail,
	}
	if r.status == resolutionFound {
		result.value = value
	}
	return result
}

// Retained record order requires observed detail before comparing admitted expected identities.
// The collection owner establishes actual authority before entering this operation.
func proveRetainedOrder[L authoredCoordinate, ID comparable, R any](label evaluationField, name string, actual []ID, records map[ID]R, locators []L, resolve func(L) resolution[ID]) evaluationResult {
	if detail := relationshipDetailGap(actual, records); detail != nil {
		return collectionClosureFailure(label, name, detail)
	}
	comparison := compareOrder(actual, locators, resolve)
	return comparison.result(label, name)
}

type (
	orderMismatch[ID comparable] struct {
		index    int
		resolved ID
	}

	orderFailure[ID comparable] struct {
		index   int
		operand resolution[ID]
	}

	// orderedComparison carries only the first difference and the first
	// unresolved expected locator. The caller owns the proof's presentation.
	orderedComparison[ID comparable] struct {
		expectedCount int
		actualCount   int
		mismatch      *orderMismatch[ID]
		unresolved    *orderFailure[ID]
	}
)

func (c orderedComparison[ID]) matches() bool {
	if c.unresolved != nil {
		return false
	}
	if c.mismatch != nil {
		return false
	}
	return c.expectedCount == c.actualCount
}

func (f orderFailure[ID]) result(subject, requirement evaluationField) evaluationResult {
	if !emptyEvaluationField(f.operand.subject) {
		requirement = qualifySubject(requirement, f.operand.subject)
	}
	prefix := fmt.Sprintf("item %d: ", f.index)
	detail := prefixedDetail{
		prefix: prefix,
		detail: f.operand.detail,
	}
	if f.operand.status == resolutionNotProvable {
		return notProvableResult(subject, requirement, detail)
	}
	return disprovedResult(subject, requirement, detail)
}

func (c orderedComparison[ID]) compareAs(subject, requirement evaluationField, name string) evaluationResult {
	if c.unresolved != nil {
		return c.unresolved.result(subject, requirement)
	}
	if c.matches() {
		return provedResult
	}
	return c.difference(subject, name)
}

func (c orderedComparison[ID]) result(subject evaluationField, name string) evaluationResult {
	if c.unresolved != nil {
		requirement := evaluationText("resolvable ordered " + name + " locators")
		return c.unresolved.result(subject, requirement)
	}
	if c.matches() {
		return provedResult
	}
	return c.difference(subject, name)
}

func (c orderedComparison[ID]) difference(subject evaluationField, name string) evaluationResult {
	var index *int
	if c.mismatch != nil {
		index = &c.mismatch.index
	}
	return orderDifference(subject, name, c.expectedCount, c.actualCount, index)
}

// The actual sequence can own explicit IDs or implicit ordinal identities.
// All independently authored coordinates must have passed admission before entry.
func compareAdmitted[L authoredCoordinate, ID comparable](count int, locators []L, resolve func(L) resolution[ID], at func(int) ID) orderedComparison[ID] {
	c := orderedComparison[ID]{
		expectedCount: len(locators),
		actualCount:   count,
	}
	for index, locator := range locators {
		r := resolve(locator)
		if r.status != resolutionFound {
			c.unresolved = &orderFailure[ID]{
				index:   index,
				operand: r,
			}
			return c
		}
		// Resolve every expected locator before reporting a collection mismatch.
		if c.mismatch != nil {
			continue
		}
		if index >= count {
			continue
		}
		id := at(index)
		if id != r.value {
			c.mismatch = &orderMismatch[ID]{
				index:    index,
				resolved: r.value,
			}
		}
	}
	return c
}

// compareOrder is the typed record-identity path for admitted expectations.
// Collection authority and required observed detail belong to the caller.
func compareOrder[L authoredCoordinate, ID comparable](actual []ID, locators []L, resolve func(L) resolution[ID]) orderedComparison[ID] {
	at := func(index int) ID {
		return actual[index]
	}
	return compareAdmitted(len(actual), locators, resolve, at)
}

func compareOrdinals[L authoredCoordinate](count int, locators []L, resolve func(L) resolution[int]) orderedComparison[int] {
	at := func(index int) int {
		return index
	}
	return compareAdmitted(count, locators, resolve, at)
}

// boolean compares the published state and renders both operands with the same
// property name. The expectation chooses the property; resolution owns failure.
func (r resolution[T]) boolean(name string, expected, actual bool) evaluationResult {
	if r.status == resolutionFound && actual == expected {
		return provedResult
	}
	requirement := booleanField(name, expected)
	if r.status != resolutionFound {
		return r.failure(requirement)
	}
	observed := booleanField(name, actual)
	return disprovedResult(r.subject, requirement, observed)
}

func booleanField(name string, value bool) evaluationField {
	text := fmt.Sprintf("%s=%t", name, value)
	return evaluationText(text)
}

// policyPosition is the owner-local identity of a retained member. It is
// never used to compare different policy families or artifact operations.
type policyPosition struct {
	command cli.CommandID
	index   int
}

func selectPolicyIndex(index, count int, kind semanticSubject) resolution[int] {
	if index >= count {
		detail := observed(kind, observationAbsent)
		r := resolution[int]{
			status: resolutionAbsent,
			detail: detail,
		}
		return r
	}
	r := resolution[int]{
		status: resolutionFound,
		value:  index,
	}
	return r
}

func selectPolicyCode[C comparable](code C, count int, codeAt func(int) C, kind semanticSubject, matchesName string) resolution[int] {
	var index int
	var matches int
	for i := range count {
		if codeAt(i) == code {
			index = i
			matches++
		}
	}
	if matches == 1 {
		r := resolution[int]{
			status: resolutionFound,
			value:  index,
		}
		return r
	}
	if matches > 1 {
		detail := cardinalityField{
			name:  matchesName,
			count: matches,
		}
		r := resolution[int]{
			status: resolutionAmbiguous,
			detail: detail,
		}
		return r
	}
	detail := observed(kind, observationAbsent)
	r := resolution[int]{
		status: resolutionAbsent,
		detail: detail,
	}
	return r
}

func policyBodyGap(owner cli.CommandID, inspection cli.Inspection) evaluationField {
	if !bodyRetained(owner, inspection) {
		return evaluationText("command is not an effective owner of the policy collection")
	}
	return nil
}

// effectivePosition preserves a retained member and qualifies an owner-local miss.
func effectivePosition(position resolution[int], owner cli.CommandID, inspection cli.Inspection) resolution[int] {
	if position.status == resolutionAbsent {
		if detail := policyBodyGap(owner, inspection); detail != nil {
			position.status = resolutionNotProvable
			position.detail = detail
		}
	}
	return position
}

type policyRecord[T any] struct {
	position policyPosition
	record   T
}

func selectPolicyRecord[T any](owner cli.CommandID, position resolution[int], subject evaluationField, members []T) resolution[policyRecord[T]] {
	if position.status != resolutionFound {
		return position.project(policyRecord[T]{}, subject)
	}
	id := policyPosition{
		command: owner,
		index:   position.value,
	}
	record := policyRecord[T]{
		position: id,
		record:   members[position.value],
	}
	return position.project(record, subject)
}

func comparePolicyPositions[L authoredCoordinate](owner cli.CommandID, count int, states []L, label evaluationField, name string, resolve func(L) resolution[policyPosition]) evaluationResult {
	at := func(index int) policyPosition {
		position := policyPosition{
			command: owner,
			index:   index,
		}
		return position
	}
	comparison := compareAdmitted(count, states, resolve, at)
	return comparison.result(label, name)
}

// failure preserves the distinction between a known failed
// coordinate and an incomplete observation. A found coordinate requires
// the caller's actual property or relationship proof.
func (s resolutionStatus) failure(subject, expected, detail evaluationField) evaluationResult {
	switch s {
	case resolutionNotProvable:
		return notProvableResult(subject, expected, detail)
	case resolutionAbsent, resolutionAmbiguous, resolutionInvalid:
		return disprovedResult(subject, expected, detail)
	case resolutionFound:
		panic("clitest: found locator passed to resolution failure")
	default:
		panic("clitest: invalid locator resolution status")
	}
}

func compareDescription(subject evaluationField, expected, actual cli.Description) evaluationResult {
	if actual.Short != expected.Short {
		name := evaluationText("short")
		subject := qualifySubject(subject, name)
		want := evaluationText(expected.Short)
		seen := evaluationText(actual.Short)
		return disprovedResult(subject, want, seen)
	}
	if actual.Long != expected.Long {
		name := evaluationText("long")
		subject := qualifySubject(subject, name)
		want := evaluationText(expected.Long)
		seen := evaluationText(actual.Long)
		return disprovedResult(subject, want, seen)
	}
	return provedResult
}

// selectAt selects an intrinsically admitted ordinal from an established collection.
func selectAt[T any](r resolution[[]T], index int, absent evaluationField) resolution[T] {
	var zero T
	if r.status != resolutionFound {
		return r.project(zero, r.subject)
	}
	if index >= len(r.value) {
		result := resolution[T]{
			status:  resolutionAbsent,
			subject: r.subject,
			detail:  absent,
		}
		return result
	}
	return r.project(r.value[index], r.subject)
}

func (r resolution[T]) declarationFailure(expected evaluationField) evaluationResult {
	fallback := evaluationText("declaration is absent")
	if r.status == resolutionNotProvable {
		fallback = evaluationText("observation is incomplete")
	}
	r.detail = nonempty(r.detail, fallback)
	return r.failure(expected)
}

func propertyMismatch(subject, name, expected, actual evaluationField) evaluationResult {
	want := property(name, expected)
	seen := property(name, actual)
	return disprovedResult(subject, want, seen)
}

func compareNamedBool(r resolution[bool], name evaluationField, expected bool) evaluationResult {
	if r.status == resolutionFound && r.value == expected {
		return provedResult
	}
	want := evaluationBool(expected)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seen := evaluationBool(r.value)
	return propertyMismatch(r.subject, name, want, seen)
}

func invocationPresence[T any](r resolution[T], inspection cli.Inspection, expected, present bool) evaluationResult {
	requirement := booleanField("present", expected)
	if r.status == resolutionFound && !present {
		if inspection.Status != cli.InspectionStatusReady && !allocationReached(inspection) {
			actual := evaluationText("invocation presence is not settled")
			return notProvableResult(r.subject, requirement, actual)
		}
	}
	return r.boolValue(requirement, expected, present)
}

// authoredCoordinate is the private intrinsic-validity contract shared by
// every concrete locator state. A coordinate must answer from authored data
// alone: no artifact, subject presence, relationship or collection completeness
// may influence the answer. invalid returns a non-nil detail exactly
// when the coordinate is malformed, together with the family-owned subject that
// makes the failure meaningful.
//
// The interface is private so the public closed marker vocabulary is unchanged.
// The typed comparison and admission operations constrain their locator
// operands to this contract. Each family owns its intrinsic validation.
type authoredCoordinate interface {
	invalid() (subject, detail evaluationField)
}

func invalidCoordinate(coordinate authoredCoordinate) (evaluationField, evaluationField) {
	if coordinate == nil {
		// A nil interface has no concrete family. The owning resolver reports
		// its exact family invalid witness, so validation defers to it rather
		// than inventing a generic subject.
		return nil, nil
	}
	return coordinate.invalid()
}

func coordinateFailure(coordinate authoredCoordinate, expected evaluationField) (evaluationResult, bool) {
	subject, detail := invalidCoordinate(coordinate)
	if detail == nil {
		return evaluationResult{}, false
	}
	outcome := disprovedResult(subject, expected, detail)
	return outcome, true
}

// authoredExpectation is the private pre-admission hook for expectations that
// own an ordered authored collection. It runs after operation/default-success/
// FailsWith admission and before any subject or collection evidence is read,
// so an absent outer subject cannot conceal a malformed expected operand.
type authoredExpectation interface {
	invalid() (evaluationResult, bool)
}

func intrinsicDetail(coordinate authoredCoordinate, missing evaluationField) evaluationField {
	if coordinate == nil {
		return missing
	}
	subject, detail := coordinate.invalid()
	if detail == nil {
		return nil
	}
	if !emptyEvaluationField(subject) {
		return operandDetail(subject, detail)
	}
	return detail
}

// The relation owns its subject and requirement even when the invalidity is
// in the other operand. A zero interface has no family; the caller supplies
// the missing-coordinate witness rather than letting observation hide it.
func operandFailure(subject, requirement, missing evaluationField, coordinate authoredCoordinate) (evaluationResult, bool) {
	if detail := intrinsicDetail(coordinate, missing); detail != nil {
		outcome := disprovedResult(subject, requirement, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

// Each collection owns the invalid witness for a missing interface state.
// Retain its typed slice: converting it to an interface slice loses the
// family of a zero locator and adds a second allocation to every evaluation.
func listFailure[C authoredCoordinate](label, expected, missing evaluationField, coordinates []C) (evaluationResult, bool) {
	for index, coordinate := range coordinates {
		if detail := intrinsicDetail(coordinate, missing); detail != nil {
			result := indexedFailure(label, expected, index, detail)
			return result, true
		}
	}
	return evaluationResult{}, false
}

func indexedFailure(subject, requirement evaluationField, index int, detail evaluationField) evaluationResult {
	prefix := fmt.Sprintf("item %d: ", index)
	actual := prefixedDetail{
		prefix: prefix,
		detail: detail,
	}
	return disprovedResult(subject, requirement, actual)
}
