package clitest

import (
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// NoticeSuppressionLocator identifies one Notice-suppression declaration for
// clitest semantic expectation. Its zero value is invalid.
type NoticeSuppressionLocator struct {
	_          [0]func()
	coordinate *noticeSuppressionCoordinate
}

// NoticeSuppressionAt returns a locator for the notice suppression at index in the located
// command's authoritative public suppression order.
func (l CommandLocator) NoticeSuppressionAt(index int) NoticeSuppressionLocator {
	coordinate := &noticeSuppressionCoordinate{
		command: l,
		index:   index,
	}
	state := NoticeSuppressionLocator{
		coordinate: coordinate,
	}
	return state
}

// NoticeSuppressionsExactly returns an expectation that checks the located command's notice
// suppressions are exactly the supplied locators in authoritative public order. Exactness is not
// inferred from an incomplete observation.
func (l CommandLocator) NoticeSuppressionsExactly(values ...NoticeSuppressionLocator) DeclarationExpectation {
	states := slices.Clone(values)
	expectation := commandNoticeSuppressions{
		command: l,
		items:   states,
	}
	return expectation
}

// ConditionExpression returns a reusable expectation that checks the public condition
// expression exposed by the located Notice suppression.
func (l NoticeSuppressionLocator) ConditionExpression() ConditionExpressionLocator {
	state := &expressionFromSuppression{
		noticeSuppression: l,
	}
	expression := ConditionExpressionLocator{
		coordinate: state,
	}
	return expression
}

// Origin returns an expectation that checks the located notice suppression has the
// framework-established DeclarationOrigin expected.
func (l NoticeSuppressionLocator) Origin(expected cli.DeclarationOrigin) DeclarationExpectation {
	value := noticeSuppressionOrigin{
		locator:  l,
		expected: expected,
	}
	return value
}

// Exists returns an expectation that checks the located Notice suppression exists in the
// relevant public declaration observation.
func (l NoticeSuppressionLocator) Exists() DeclarationExpectation {
	e := noticeSuppressionExistence{
		locator:  l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located Notice suppression is absent
// from a complete relevant public declaration domain; incomplete observation cannot
// manufacture absence.
func (l NoticeSuppressionLocator) DoesNotExist() DeclarationExpectation {
	e := noticeSuppressionExistence{
		locator:  l,
		expected: false,
	}
	return e
}

// Reachability returns an expectation that checks the Notice suppression has the requested
// declared reachability.
func (l NoticeSuppressionLocator) Reachability(v cli.Reachability) DeclarationExpectation {
	value := noticeSuppressionReachability{
		locator:  l,
		expected: v,
	}
	return value
}

// ConditionOutcome returns an expectation that checks the Notice suppression's invocation-time
// condition evaluation outcome.
func (l NoticeSuppressionLocator) ConditionOutcome(outcome cli.EvaluationOutcome) InspectionExpectation {
	value := noticeSuppressionConditionOutcome{
		locator:  l,
		expected: outcome,
	}
	return value
}

// Match returns an expectation that checks the Notice suppression has exactly the requested
// public NoticeMatch.
func (l NoticeSuppressionLocator) Match(v cli.NoticeMatch) DeclarationExpectation {
	value := noticeSuppressionMatch{
		locator:  l,
		expected: v,
	}
	return value
}

type commandNoticeSuppressions struct {
	command CommandLocator
	items   []NoticeSuppressionLocator
}

type noticeSuppressionCoordinate struct {
	command CommandLocator
	index   int
}

type noticeSuppressionReachability struct {
	locator  NoticeSuppressionLocator
	expected cli.Reachability
}

type noticeSuppressionMatch struct {
	locator  NoticeSuppressionLocator
	expected cli.NoticeMatch
}

type noticeSuppressionOrigin struct {
	locator  NoticeSuppressionLocator
	expected cli.DeclarationOrigin
}

type noticeSuppressionConditionOutcome struct {
	locator  NoticeSuppressionLocator
	expected cli.EvaluationOutcome
}

func (l NoticeSuppressionLocator) label() evaluationField {
	if l.coordinate == nil {
		return subjectNoticeSuppression
	}
	command := l.coordinate.command.label()
	suppression := subjectAt(subjectNoticeSuppression, l.coordinate.index)
	return qualifySubject(command, suppression)
}

func (l NoticeSuppressionLocator) inspectionMember(i cli.Inspection) resolution[policyRecord[cli.NoticeSuppressionInspection]] {
	label := l.label()
	command := l.coordinate.command.inspectionRecord(i)
	if command.status != resolutionFound {
		return command.project(policyRecord[cli.NoticeSuppressionInspection]{}, label)
	}
	position := selectPolicyIndex(l.coordinate.index, len(command.value.NoticeSuppressions), subjectNoticeSuppression)
	position = effectivePosition(position, command.value.ID, i)
	return selectPolicyRecord(command.value.ID, position, label, command.value.NoticeSuppressions)
}

func (l NoticeSuppressionLocator) inspection(i cli.Inspection) resolution[cli.NoticeSuppressionInspection] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.NoticeSuppressionInspection]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	r := l.inspectionMember(i)
	return r.project(r.value.record, r.subject)
}

func (l NoticeSuppressionLocator) schemaMember(s *cli.Schema) resolution[policyRecord[cli.NoticeSuppressionSchema]] {
	label := l.label()
	command := l.coordinate.command.schemaRecord(s)
	if command.status != resolutionFound {
		return command.project(policyRecord[cli.NoticeSuppressionSchema]{}, label)
	}
	position := selectPolicyIndex(l.coordinate.index, len(command.value.NoticeSuppressions), subjectNoticeSuppression)
	return selectPolicyRecord(command.value.ID, position, label, command.value.NoticeSuppressions)
}

func (l NoticeSuppressionLocator) schema(s *cli.Schema) resolution[cli.NoticeSuppressionSchema] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.NoticeSuppressionSchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	r := l.schemaMember(s)
	return r.project(r.value.record, r.subject)
}

func (l NoticeSuppressionLocator) referenceMember(ref cli.Reference) resolution[policyRecord[cli.NoticeSuppressionSchema]] {
	label := l.label()
	command := l.coordinate.command.referenceRecord(ref)
	if command.status != resolutionFound {
		return command.project(policyRecord[cli.NoticeSuppressionSchema]{}, label)
	}
	position := selectPolicyIndex(l.coordinate.index, len(command.value.NoticeSuppressions), subjectNoticeSuppression)
	return selectPolicyRecord(command.value.ID, position, label, command.value.NoticeSuppressions)
}

func (l NoticeSuppressionLocator) reference(ref cli.Reference) resolution[cli.NoticeSuppressionSchema] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.NoticeSuppressionSchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	r := l.referenceMember(ref)
	return r.project(r.value.record, r.subject)
}

func (commandNoticeSuppressions) schemaExpectation() {}

func (commandNoticeSuppressions) referenceExpectation() {}

func (commandNoticeSuppressions) inspectionExpectation() {}

func (e commandNoticeSuppressions) evaluateSchema(schema *cli.Schema) evaluationResult {
	command := e.command.schemaRecord(schema)
	if command.status != resolutionFound {
		requirement := evaluationText("notice suppressions exactly")
		return command.failure(requirement)
	}
	name := evaluationText("notice suppressions")
	label := qualifySubject(command.subject, name)
	resolve := func(locator NoticeSuppressionLocator) resolution[policyPosition] {
		r := locator.schemaMember(schema)
		return r.identity(r.value.position)
	}
	return comparePolicyPositions(command.value.ID, len(command.value.NoticeSuppressions), e.items, label, "notice suppressions", resolve)
}

func (e commandNoticeSuppressions) evaluateReference(reference cli.Reference) evaluationResult {
	command := e.command.referenceRecord(reference)
	if command.status != resolutionFound {
		requirement := evaluationText("notice suppressions exactly")
		return command.failure(requirement)
	}
	name := evaluationText("notice suppressions")
	label := qualifySubject(command.subject, name)
	resolve := func(locator NoticeSuppressionLocator) resolution[policyPosition] {
		r := locator.referenceMember(reference)
		return r.identity(r.value.position)
	}
	return comparePolicyPositions(command.value.ID, len(command.value.NoticeSuppressions), e.items, label, "notice suppressions", resolve)
}

func (e commandNoticeSuppressions) evaluateInspection(inspection cli.Inspection) evaluationResult {
	c := e.command.localCollection(inspection, "notice suppressions")
	if failure, failed := c.failure(); failed {
		return failure
	}
	resolve := func(locator NoticeSuppressionLocator) resolution[policyPosition] {
		r := locator.inspectionMember(inspection)
		return r.identity(r.value.position)
	}
	count := len(c.command.value.NoticeSuppressions)
	label := c.subject()
	return comparePolicyPositions(c.command.value.ID, count, e.items, label, c.name, resolve)
}

func (e commandNoticeSuppressions) invalid() (evaluationResult, bool) {
	return e.command.collectionFailure("notice suppressions", subjectNoticeSuppression, e.items)
}

func (noticeSuppressionReachability) schemaExpectation() {}

func (noticeSuppressionReachability) referenceExpectation() {}

func (noticeSuppressionReachability) inspectionExpectation() {}

func (e noticeSuppressionReachability) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.Reachability, r.subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e noticeSuppressionReachability) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.Reachability, r.subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e noticeSuppressionReachability) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.Reachability, r.subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e noticeSuppressionReachability) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (noticeSuppressionMatch) schemaExpectation() {}

func (noticeSuppressionMatch) referenceExpectation() {}

func (noticeSuppressionMatch) inspectionExpectation() {}

func (e noticeSuppressionMatch) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	actual := r.value.Match
	if r.status == resolutionFound && actual == e.expected {
		return provedResult
	}
	name := evaluationText("match")
	field := noticeMatchField(e.expected)
	observedField := noticeMatchField(actual)
	if r.status != resolutionFound {
		requirement := property(name, field)
		return r.failure(requirement)
	}
	return propertyMismatch(r.subject, name, field, observedField)
}

func (e noticeSuppressionMatch) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	actual := r.value.Match
	if r.status == resolutionFound && actual == e.expected {
		return provedResult
	}
	name := evaluationText("match")
	field := noticeMatchField(e.expected)
	observedField := noticeMatchField(actual)
	if r.status != resolutionFound {
		requirement := property(name, field)
		return r.failure(requirement)
	}
	return propertyMismatch(r.subject, name, field, observedField)
}

func (e noticeSuppressionMatch) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	actual := r.value.Match
	if r.status == resolutionFound && actual == e.expected {
		return provedResult
	}
	name := evaluationText("match")
	field := noticeMatchField(e.expected)
	observedField := noticeMatchField(actual)
	if r.status != resolutionFound {
		requirement := property(name, field)
		return r.failure(requirement)
	}
	return propertyMismatch(r.subject, name, field, observedField)
}

func (e noticeSuppressionMatch) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (noticeSuppressionOrigin) schemaExpectation() {}

func (noticeSuppressionOrigin) referenceExpectation() {}

func (noticeSuppressionOrigin) inspectionExpectation() {}

func (e noticeSuppressionOrigin) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("origin")
	value := r.project(r.value.Origin, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e noticeSuppressionOrigin) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("origin")
	value := r.project(r.value.Origin, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e noticeSuppressionOrigin) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("origin")
	value := r.project(r.value.Origin, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e noticeSuppressionOrigin) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (noticeSuppressionConditionOutcome) inspectionExpectation() {}

func (e noticeSuppressionConditionOutcome) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("condition-outcome")
	value := r.project(r.value.ConditionOutcome, r.subject)
	return compareQualified(value, name, e.expected)
}

func (l NoticeSuppressionLocator) valid() bool {
	if l.coordinate == nil || l.coordinate.index < 0 {
		return false
	}
	return l.coordinate.command.valid()
}

func (l NoticeSuppressionLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	subject := l.label()
	detail := observed(subjectNoticeSuppression, observationInvalidLocator)
	return subject, detail
}

func (e noticeSuppressionConditionOutcome) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

type noticeSuppressionExistence struct {
	locator  NoticeSuppressionLocator
	expected bool
}

func (noticeSuppressionExistence) schemaExpectation() {}

func (noticeSuppressionExistence) referenceExpectation() {}

func (noticeSuppressionExistence) inspectionExpectation() {}

func (e noticeSuppressionExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	member := e.locator.schemaMember(schema)
	r := member.project(member.value.record, member.subject)

	return r.existence(e.expected)
}

func (e noticeSuppressionExistence) evaluateReference(reference cli.Reference) evaluationResult {
	member := e.locator.referenceMember(reference)
	r := member.project(member.value.record, member.subject)

	return r.existence(e.expected)
}

func (e noticeSuppressionExistence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	member := e.locator.inspectionMember(inspection)
	r := member.project(member.value.record, member.subject)

	return r.existence(e.expected)
}

func (e noticeSuppressionExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.locator, requirement)
}
