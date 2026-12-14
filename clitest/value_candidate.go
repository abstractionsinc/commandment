package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// ValueCandidateLocator identifies one result-local value candidate in
// Inspection for clitest semantic expectation. Candidate IDs are result-local; the
// locator carries locator coordinates only. Its zero value is invalid.
type ValueCandidateLocator struct {
	_          [0]func()
	coordinate candidateCoordinate
}

// ValueCandidateByID returns a locator for the exact result-local ValueCandidateID in the
// Inspection being evaluated.
func ValueCandidateByID(id cli.ValueCandidateID) ValueCandidateLocator {
	coordinate := &candidateByID{
		id: id,
	}
	result := ValueCandidateLocator{
		coordinate: coordinate,
	}
	return result
}

// CandidateAt returns the candidate at index in the value's authoritative candidate order.
//
//nolint:modernize // explicit embedded keyed literal is required by Go 1.27.1; eliminating its type does not compile.
func (l ValueLocator) CandidateAt(index int) ValueCandidateLocator {
	coordinate := &candidateAt{
		candidatePosition: candidatePosition{
			value: l,
			index: index,
		},
	}
	result := ValueCandidateLocator{
		coordinate: coordinate,
	}
	return result
}

// CandidatesExactly returns an expectation that checks the located value has exactly the
// requested candidate records in authoritative public order.
func (l ValueLocator) CandidatesExactly(candidates ...ValueCandidateLocator) InspectionExpectation {
	candidates = slices.Clone(candidates)
	e := valueCandidates{
		value:      l,
		candidates: candidates,
	}
	return e
}

// InputText returns an Inspection expectation that the located candidate has raw input and that its text exactly equals
// expected.
// Mismatch reporting suppresses observed raw text when the candidate or input is sensitive/redacted.
func (l ValueCandidateLocator) InputText(expected string) InspectionExpectation {
	e := candidateInputText{
		candidate: l,
		text:      expected,
	}
	return e
}

// InputRedacted returns an Inspection expectation that the located candidate has raw input whose Redacted marker is
// true.
func (l ValueCandidateLocator) InputRedacted() InspectionExpectation {
	e := candidateInputRedacted{
		candidate: l,
	}
	return e
}

// Redacted returns an Inspection expectation that the located candidate has a canonical representation whose Redacted
// marker is true.
func (l ValueCandidateLocator) Redacted() InspectionExpectation {
	e := candidateRedacted{
		candidate: l,
	}
	return e
}

// DiagnosticsExactly returns an Inspection expectation that the diagnostics attached to the located subject are exactly
// expected in the subject's public DiagnosticIndexes order.
// This checks the returned attachment relationship; it does not reinterpret diagnostic identity from prose.
func (l ValueCandidateLocator) DiagnosticsExactly(expected ...DiagnosticLocator) InspectionExpectation {
	expected = slices.Clone(expected)
	expectation := candidateDiagnostics{
		locator:  l,
		expected: expected,
	}
	return expectation
}

// ElementAt returns the candidate element at index in its authoritative element order.
func (l ValueCandidateLocator) ElementAt(index int) ValueElementLocator {
	coordinate := &componentInElement{
		candidate: l,
		index:     index,
	}
	component := ValueComponentLocator{
		coordinate: coordinate,
	}
	locator := ValueElementLocator{
		ValueComponentLocator: component,
	}
	return locator
}

// EntryAt returns the candidate entry at index in its authoritative keyed-entry order.
func (l ValueCandidateLocator) EntryAt(index int) ValueEntryLocator {
	position := &entryPosition{
		candidate: l,
		index:     index,
	}
	result := ValueEntryLocator{
		position: position,
	}
	return result
}

// Disposition returns an expectation that checks the result-local candidate has the requested
// ValueCandidateDisposition.
func (l ValueCandidateLocator) Disposition(disposition cli.ValueCandidateDisposition) InspectionExpectation {
	e := candidateDisposition{
		candidate:   l,
		disposition: disposition,
	}
	return e
}

// Contribution returns an expectation that checks the candidate has the requested declared
// contribution granularity; it is not inferred from Go container shape.
func (l ValueCandidateLocator) Contribution(contribution cli.ValueCandidateContribution) InspectionExpectation {
	e := candidateContribution{
		candidate:    l,
		contribution: contribution,
	}
	return e
}

// Sensitive returns an expectation that checks the candidate is sensitive; mismatch reporting
// redacts sensitive expected and observed candidate properties.
func (l ValueCandidateLocator) Sensitive() InspectionExpectation {
	e := candidateSensitive{
		candidate: l,
	}
	return e
}

// ProducedBy returns an expectation that checks the candidate was produced by the requested
// producer record.
func (l ValueCandidateLocator) ProducedBy(producer ValueProducerLocator) InspectionExpectation {
	value := candidateProducedBy{
		candidate: l,
		producer:  producer,
	}
	return value
}

// Declaration returns an expectation that checks the candidate carries the exact public
// declaration identity identified by the supplied heterogeneous declaration locator.
func (l ValueCandidateLocator) Declaration(declaration DeclarationIdentityLocator) InspectionExpectation {
	value := candidateDeclaration{
		candidate:   l,
		declaration: declaration,
	}
	return value
}

// OriginsExactly returns an expectation that checks the candidate's public input origins are
// exactly the requested origins in authoritative order.
func (l ValueCandidateLocator) OriginsExactly(origins ...InputOriginLocator) InspectionExpectation {
	origins = slices.Clone(origins)
	e := candidateOrigins{
		candidate: l,
		origins:   origins,
	}
	return e
}

// Suppression returns an expectation that checks the candidate carries the requested
// ValueCandidateSuppression.
func (l ValueCandidateLocator) Suppression(suppression cli.ValueCandidateSuppression) InspectionExpectation {
	e := candidateSuppression{
		candidate:   l,
		suppression: suppression,
	}
	return e
}

// Text returns an expectation that checks the candidate has the exact unredacted text
// representation; secret mismatch data remains redacted.
func (l ValueCandidateLocator) Text(text string) InspectionExpectation {
	e := candidateText{
		candidate: l,
		text:      text,
	}
	return e
}

// Tokens returns an expectation that checks the candidate has exactly the requested unredacted
// token representation; secret mismatch data remains redacted.
func (l ValueCandidateLocator) Tokens(tokens ...string) InspectionExpectation {
	tokens = slices.Clone(tokens)
	e := candidateTokens{
		candidate: l,
		tokens:    tokens,
	}
	return e
}

// DomainEntry returns an expectation that checks the candidate is related to the exact
// requested value-domain entry.
func (l ValueCandidateLocator) DomainEntry(entry ValueDomainEntryLocator) InspectionExpectation {
	value := candidateDomainEntry{
		candidate: l,
		entry:     entry,
	}
	return value
}

// SuppressedByExactly returns an expectation that checks the candidate's ordered SuppressedBy
// relationship contains exactly the requested result-local candidates.
func (l ValueCandidateLocator) SuppressedByExactly(candidates ...ValueCandidateLocator) InspectionExpectation {
	candidates = slices.Clone(candidates)
	e := candidateSuppressedBy{
		candidate:  l,
		candidates: candidates,
	}
	return e
}

// ConflictsWithExactly returns an expectation that checks the candidate's ordered conflict
// relationship contains exactly the requested result-local candidates.
func (l ValueCandidateLocator) ConflictsWithExactly(candidates ...ValueCandidateLocator) InspectionExpectation {
	candidates = slices.Clone(candidates)
	e := candidateConflictsWith{
		candidate:  l,
		candidates: candidates,
	}
	return e
}

// ElementCount returns an expectation that checks the candidate publishes exactly the
// requested number of sequence-element contributions.
func (l ValueCandidateLocator) ElementCount(count int) InspectionExpectation {
	e := candidateElementCount{
		candidate: l,
		count:     count,
	}
	return e
}

// EntryCount returns an expectation that checks the candidate publishes exactly the requested
// number of keyed-entry contributions.
func (l ValueCandidateLocator) EntryCount(count int) InspectionExpectation {
	e := candidateEntryCount{
		candidate: l,
		count:     count,
	}
	return e
}

type candidateCoordinate interface{ candidateCoordinate() }

type candidateByID struct{ id cli.ValueCandidateID }

type candidatePosition struct {
	value ValueLocator
	index int
}

type (
	candidateAt   struct{ candidatePosition }
	contributorAt struct{ candidatePosition }
)

func (*candidateByID) candidateCoordinate() {}
func (*candidateAt) candidateCoordinate()   {}
func (*contributorAt) candidateCoordinate() {}

type candidateProducedBy struct {
	candidate ValueCandidateLocator
	producer  ValueProducerLocator
}

type candidateDeclaration struct {
	candidate   ValueCandidateLocator
	declaration DeclarationIdentityLocator
}

type candidateDomainEntry struct {
	candidate ValueCandidateLocator
	entry     ValueDomainEntryLocator
}

func (p candidatePosition) valid() bool {
	if p.index < 0 {
		return false
	}
	return p.value.valid()
}

func (l ValueCandidateLocator) label() evaluationField {
	switch c := l.coordinate.(type) {
	case *candidateByID:
		noun := evaluationText("value candidate")
		field := locatorIDField{
			noun:   noun,
			prefix: "value candidate",
			value:  uint64(c.id),
		}
		return field
	case *candidateAt:
		subject := c.value.label()
		text := fmt.Sprintf("candidate at index %d", c.index)
		coordinate := evaluationText(text)
		return qualifySubject(subject, coordinate)
	case *contributorAt:
		subject := c.value.label()
		text := fmt.Sprintf("contributor at index %d", c.index)
		coordinate := evaluationText(text)
		return qualifySubject(subject, coordinate)
	default:
		return evaluationText("value candidate")
	}
}

// inspectionID establishes the published identity without requiring candidate detail.
func (l ValueCandidateLocator) inspectionID(i cli.Inspection) resolution[cli.ValueCandidateID] {
	label := l.label()
	subject := relationCoordinate(label)
	var parent resolution[cli.ValueInspection]
	var ids []cli.ValueCandidateID
	var index int
	var name string
	switch c := l.coordinate.(type) {
	case *candidateByID:
		r := resolution[cli.ValueCandidateID]{
			status:  resolutionFound,
			value:   c.id,
			subject: subject,
		}
		return r
	case *candidateAt:
		parent = c.value.inspectionRecord(i)
		ids = parent.value.Candidates
		index = c.index
		name = candidateLabel
	case *contributorAt:
		parent = c.value.inspectionRecord(i)
		ids = parent.value.Contributors
		index = c.index
		name = "contributor"
	default:
		panic("clitest: invalid admitted candidate coordinate")
	}
	if parent.status != resolutionFound {
		return parent.project(cli.ValueCandidateID(0), subject)
	}
	if index < len(ids) {
		return parent.project(ids[index], subject)
	}
	if parent.value.State == cli.ResolutionStateUnknown {
		detail := evaluationText("value resolution is incomplete")
		r := resolution[cli.ValueCandidateID]{
			status:  resolutionNotProvable,
			subject: subject,
			detail:  detail,
		}
		return r
	}
	detail := evaluationText(name + " is absent")
	r := resolution[cli.ValueCandidateID]{
		status:  resolutionAbsent,
		subject: subject,
		detail:  detail,
	}
	return r
}

func (l ValueCandidateLocator) inspection(i cli.Inspection) resolution[cli.ValueCandidateInspection] {
	id := l.inspectionID(i)
	subject := l.label()
	if id.status != resolutionFound {
		return id.project(cli.ValueCandidateInspection{}, subject)
	}
	candidate, ok := i.ValueCandidates[id.value]
	if ok {
		r := resolution[cli.ValueCandidateInspection]{
			status:  resolutionFound,
			subject: subject,
			value:   candidate,
		}
		return r
	}
	r := resolution[cli.ValueCandidateInspection]{
		subject: subject,
	}
	if !valuesSettled(i) {
		r.status = resolutionNotProvable
		r.detail = evaluationText("candidate details are unavailable from incomplete inspection")
		return r
	}
	if _, exact := l.coordinate.(*candidateByID); exact {
		r.status = resolutionAbsent
		r.detail = evaluationText("candidate is absent")
		return r
	}
	r.status = resolutionNotProvable
	r.detail = evaluationText("referenced candidate details are unavailable")
	return r
}

func (l ValueCandidateLocator) valid() bool {
	switch c := l.coordinate.(type) {
	case *candidateByID:
		return c.id != 0
	case *candidateAt:
		return c.valid()
	case *contributorAt:
		return c.valid()
	default:
		return false
	}
}

func (l ValueCandidateLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	detail := evaluationText("invalid value-candidate locator")
	if l.coordinate == nil {
		return nil, detail
	}
	subject := evaluationText("value candidate")
	return subject, detail
}

type candidateInputText struct {
	candidate ValueCandidateLocator
	text      string
}

func (candidateInputText) inspectionExpectation() {}

func (e candidateInputText) requirement() evaluationField {
	return evaluationText("requested raw input text")
}

func (e candidateInputText) invalid() (evaluationResult, bool) {
	subject := e.candidate.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-candidate locator")
	return operandFailure(subject, expected, missing, e.candidate)
}

func (e candidateInputText) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.candidate.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	return proveRawInputText(r.subject, e.text, r.value.Input, r.value.Sensitive)
}

type candidateInputRedacted struct {
	candidate ValueCandidateLocator
}

func (candidateInputRedacted) inspectionExpectation() {}

func (e candidateInputRedacted) requirement() evaluationField {
	return evaluationText("raw input redacted")
}

func (e candidateInputRedacted) invalid() (evaluationResult, bool) {
	subject := e.candidate.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-candidate locator")
	return operandFailure(subject, expected, missing, e.candidate)
}

func (e candidateInputRedacted) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.candidate.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Input == nil {
		actual := observed(subjectRawInput, observationAbsent)
		return disprovedResult(r.subject, expected, actual)
	}
	if r.value.Input.Redacted {
		return provedResult
	}
	text := fmt.Sprintf("raw input redacted=%t", r.value.Input.Redacted)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

type candidateRedacted struct {
	candidate ValueCandidateLocator
}

func (candidateRedacted) inspectionExpectation() {}

func (e candidateRedacted) requirement() evaluationField {
	return evaluationText("canonical representation redacted")
}

func (e candidateRedacted) invalid() (evaluationResult, bool) {
	subject := e.candidate.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-candidate locator")
	return operandFailure(subject, expected, missing, e.candidate)
}

func (e candidateRedacted) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.candidate.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Representation == nil {
		actual := evaluationText("canonical representation is absent")
		return disprovedResult(r.subject, expected, actual)
	}
	if r.value.Representation.Redacted {
		return provedResult
	}
	text := fmt.Sprintf("canonical representation redacted=%t", r.value.Representation.Redacted)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

type candidateDisposition struct {
	candidate   ValueCandidateLocator
	disposition cli.ValueCandidateDisposition
}

func (candidateDisposition) inspectionExpectation() {}

func (e candidateDisposition) requirement() evaluationField {
	text := fmt.Sprintf("disposition %v", e.disposition)
	return evaluationText(text)
}

func (e candidateDisposition) invalid() (evaluationResult, bool) {
	subject := e.candidate.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-candidate locator")
	return operandFailure(subject, expected, missing, e.candidate)
}

func (e candidateDisposition) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.candidate.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Disposition == e.disposition {
		return provedResult
	}
	text := fmt.Sprintf("disposition %v", r.value.Disposition)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

type candidateContribution struct {
	candidate    ValueCandidateLocator
	contribution cli.ValueCandidateContribution
}

func (candidateContribution) inspectionExpectation() {}

func (e candidateContribution) requirement() evaluationField {
	text := fmt.Sprintf("contribution %v", e.contribution)
	return evaluationText(text)
}

func (e candidateContribution) invalid() (evaluationResult, bool) {
	subject := e.candidate.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-candidate locator")
	return operandFailure(subject, expected, missing, e.candidate)
}

func (e candidateContribution) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.candidate.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Contribution == e.contribution {
		return provedResult
	}
	text := fmt.Sprintf("contribution %v", r.value.Contribution)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

type candidateSensitive struct {
	candidate ValueCandidateLocator
}

func (candidateSensitive) inspectionExpectation() {}

func (e candidateSensitive) requirement() evaluationField {
	return requirementSensitive
}

func (e candidateSensitive) invalid() (evaluationResult, bool) {
	subject := e.candidate.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-candidate locator")
	return operandFailure(subject, expected, missing, e.candidate)
}

func (e candidateSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.candidate.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Sensitive {
		return provedResult
	}
	text := fmt.Sprintf("sensitive=%t", r.value.Sensitive)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

type candidateOrigins struct {
	candidate ValueCandidateLocator
	origins   []InputOriginLocator
}

func (candidateOrigins) inspectionExpectation() {}

func (e candidateOrigins) requirement() evaluationField {
	return requirementExactOrigins
}

func (e candidateOrigins) invalid() (evaluationResult, bool) {
	subject := e.candidate.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-candidate locator")
	if outcome, invalid := operandFailure(subject, expected, missing, e.candidate); invalid {
		return outcome, true
	}
	missing = evaluationText("invalid origin locator in expected collection")
	return originsInvalid(subject, expected, missing, e.origins)
}

func (e candidateOrigins) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.candidate.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	comparison := compareOrigins(r.value.Origins, e.origins, i)
	return comparison.compareAs(r.subject, expected, originIDsLabel)
}

type candidateSuppression struct {
	candidate   ValueCandidateLocator
	suppression cli.ValueCandidateSuppression
}

func (candidateSuppression) inspectionExpectation() {}

func (e candidateSuppression) requirement() evaluationField {
	text := fmt.Sprintf("suppression %v", e.suppression)
	return evaluationText(text)
}

func (e candidateSuppression) invalid() (evaluationResult, bool) {
	subject := e.candidate.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-candidate locator")
	return operandFailure(subject, expected, missing, e.candidate)
}

func (e candidateSuppression) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.candidate.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Suppression == e.suppression {
		return provedResult
	}
	text := fmt.Sprintf("suppression %v", r.value.Suppression)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

type candidateText struct {
	candidate ValueCandidateLocator
	text      string
}

func (candidateText) inspectionExpectation() {}

func (e candidateText) requirement() evaluationField {
	return evaluationText("requested canonical text")
}

func (e candidateText) invalid() (evaluationResult, bool) {
	subject := e.candidate.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-candidate locator")
	return operandFailure(subject, expected, missing, e.candidate)
}

func (e candidateText) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.candidate.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	return proveCanonicalText(r.subject, e.text, r.value.Representation, r.value.Sensitive)
}

type candidateTokens struct {
	candidate ValueCandidateLocator
	tokens    []string
}

func (candidateTokens) inspectionExpectation() {}

func (e candidateTokens) requirement() evaluationField {
	return requirementExactCanonicalTokens
}

func (e candidateTokens) invalid() (evaluationResult, bool) {
	subject := e.candidate.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-candidate locator")
	return operandFailure(subject, expected, missing, e.candidate)
}

func (e candidateTokens) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.candidate.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	return proveCanonicalTokens(r.subject, e.tokens, r.value.Representation, r.value.Sensitive)
}

type candidateSuppressedBy struct {
	candidate  ValueCandidateLocator
	candidates []ValueCandidateLocator
}

func (candidateSuppressedBy) inspectionExpectation() {}

func (e candidateSuppressedBy) requirement() evaluationField {
	return evaluationText("exact suppressed by")
}

func (e candidateSuppressedBy) invalid() (evaluationResult, bool) {
	subject := e.candidate.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-candidate locator")
	if outcome, invalid := operandFailure(subject, expected, missing, e.candidate); invalid {
		return outcome, true
	}
	missing = evaluationText("invalid value-candidate locator")
	return listFailure(subject, expected, missing, e.candidates)
}

func (e candidateSuppressedBy) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.candidate.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	return compareCandidateOrder(r.subject, expected, "suppressed by", r.value.SuppressedBy, e.candidates, i)
}

type candidateConflictsWith struct {
	candidate  ValueCandidateLocator
	candidates []ValueCandidateLocator
}

func (candidateConflictsWith) inspectionExpectation() {}

func (e candidateConflictsWith) requirement() evaluationField {
	return evaluationText("exact conflicts with")
}

func (e candidateConflictsWith) invalid() (evaluationResult, bool) {
	subject := e.candidate.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-candidate locator")
	if outcome, invalid := operandFailure(subject, expected, missing, e.candidate); invalid {
		return outcome, true
	}
	missing = evaluationText("invalid value-candidate locator")
	return listFailure(subject, expected, missing, e.candidates)
}

func (e candidateConflictsWith) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.candidate.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	return compareCandidateOrder(r.subject, expected, "conflicts with", r.value.ConflictsWith, e.candidates, i)
}

type candidateElementCount struct {
	candidate ValueCandidateLocator
	count     int
}

func (candidateElementCount) inspectionExpectation() {}

func (e candidateElementCount) requirement() evaluationField {
	text := fmt.Sprintf("element count %d", e.count)
	return evaluationText(text)
}

func (e candidateElementCount) invalid() (evaluationResult, bool) {
	subject := e.candidate.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-candidate locator")
	return operandFailure(subject, expected, missing, e.candidate)
}

func (e candidateElementCount) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.candidate.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	count := len(r.value.Elements)
	if count == e.count {
		return provedResult
	}
	text := fmt.Sprintf("element count %d", count)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

type candidateEntryCount struct {
	candidate ValueCandidateLocator
	count     int
}

func (candidateEntryCount) inspectionExpectation() {}

func (e candidateEntryCount) requirement() evaluationField {
	text := fmt.Sprintf("entry count %d", e.count)
	return evaluationText(text)
}

func (e candidateEntryCount) invalid() (evaluationResult, bool) {
	subject := e.candidate.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-candidate locator")
	return operandFailure(subject, expected, missing, e.candidate)
}

func (e candidateEntryCount) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.candidate.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	count := len(r.value.Entries)
	if count == e.count {
		return provedResult
	}
	text := fmt.Sprintf("entry count %d", count)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

func compareCandidateOrder(subject, expected evaluationField, name string, ids []cli.ValueCandidateID, candidates []ValueCandidateLocator, i cli.Inspection) evaluationResult {
	resolve := func(l ValueCandidateLocator) resolution[cli.ValueCandidateID] {
		return l.inspectionID(i)
	}
	c := compareOrder(ids, candidates, resolve)
	return c.compareAs(subject, expected, name+" candidate IDs")
}

func (candidateProducedBy) inspectionExpectation() {}

func (e candidateProducedBy) evaluateInspection(inspection cli.Inspection) evaluationResult {
	candidate := e.candidate.inspection(inspection)
	parent := evaluationText("produced by")
	name := e.producer.relationLabel()
	expected := qualifySubject(parent, name)
	if candidate.status != resolutionFound {
		return candidate.failure(expected)
	}
	producer := e.producer.inspection(inspection)
	if producer.status != resolutionFound {
		producer.subject = candidate.subject
		return producer.failure(expected)
	}
	if candidate.value.Destination == producer.value.ref.owner && candidate.value.ProducerIndex == producer.value.ref.index {
		return provedResult
	}
	seen := fmt.Sprintf("producer at index %d of candidate destination", candidate.value.ProducerIndex)
	actual := evaluationText(seen)
	return disprovedResult(candidate.subject, expected, actual)
}

func (candidateDeclaration) inspectionExpectation() {}

func (e candidateDeclaration) evaluateInspection(inspection cli.Inspection) evaluationResult {
	candidate := e.candidate.inspection(inspection)
	value := evaluationText("requested declaration identity")
	requirement := operandRequirement(value, e.declaration)
	if candidate.status != resolutionFound {
		return candidate.failure(requirement)
	}
	expected := inspectionIdentity(e.declaration, inspection)
	if expected.status != resolutionFound {
		expected.subject = candidate.subject
		expected.detail = declarationResolutionCause(expected.status)
		return expected.failure(requirement)
	}
	if candidate.value.Declaration == expected.value {
		return provedResult
	}
	if candidate.value.Sensitive {
		detail := evaluationText("redacted declaration mismatch")
		return disprovedResult(candidate.subject, requirement, detail)
	}
	witness := inspectionDeclarationWitness(expected.value, inspection)
	coordinate := relationCoordinate(witness)
	parent := evaluationText("requested declaration identity")
	requirement = qualifySubject(parent, coordinate)
	actual := inspectionDeclarationWitness(candidate.value.Declaration, inspection)
	return disprovedResult(candidate.subject, requirement, actual)
}

func (candidateDomainEntry) inspectionExpectation() {}

func (e candidateDomainEntry) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.candidate.inspection(i)
	match := domainMatch{
		id:        r.value.DomainEntry,
		sensitive: r.value.Sensitive,
	}
	actual := r.project(match, r.subject)
	return e.entry.match(actual, i)
}

func (e candidateDeclaration) invalid() (evaluationResult, bool) {
	subject := e.candidate.label()
	coordinate, label := declarationOperand(e.declaration)
	relation := relationCoordinate(label)
	base := evaluationText("requested declaration identity")
	requirement := qualifySubject(base, relation)
	missing := evaluationText("invalid value-candidate locator")
	if outcome, invalid := operandFailure(subject, requirement, missing, e.candidate); invalid {
		return outcome, true
	}
	if coordinate == nil {
		detail := observed(subjectDeclaration, observationLocatorDoesNotIdentify)
		result := disprovedResult(subject, requirement, detail)
		return result, true
	}
	if _, detail := coordinate.invalid(); detail != nil {
		result := disprovedResult(subject, requirement, detail)
		return result, true
	}
	return evaluationResult{}, false
}

func (e candidateProducedBy) invalid() (evaluationResult, bool) {
	subject := e.candidate.label()
	parent := evaluationText("produced by")
	name := e.producer.relationLabel()
	requirement := qualifySubject(parent, name)
	missing := evaluationText("invalid value-candidate locator")
	if outcome, invalid := operandFailure(subject, requirement, missing, e.candidate); invalid {
		return outcome, true
	}
	detail := evaluationText("invalid value-producer locator")
	return operandFailure(subject, requirement, detail, e.producer)
}

func (e candidateDomainEntry) invalid() (evaluationResult, bool) {
	subject := e.candidate.label()
	requirement := e.entry.relationRequirement()
	missing := evaluationText("invalid value-candidate locator")
	if outcome, invalid := operandFailure(subject, requirement, missing, e.candidate); invalid {
		return outcome, true
	}
	return e.entry.relationInvalid(subject, requirement)
}
