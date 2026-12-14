package clitest

import (
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// AdvisoryLocator identifies one Advisory for clitest semantic expectation. Its zero
// value is invalid.
type AdvisoryLocator struct {
	_        [0]func()
	owner    CommandLocator
	selector advisorySelector
}

// Advisory returns a locator for the uniquely resolved advisory classified by code under the
// located command.
func (l CommandLocator) Advisory(code cli.AdvisoryCode) AdvisoryLocator {
	selector := advisoryByCode{
		code: code,
	}
	state := AdvisoryLocator{
		owner:    l,
		selector: selector,
	}
	return state
}

// AdvisoryAt returns a locator for the advisory at index in the located command's authoritative
// public advisory order.
func (l CommandLocator) AdvisoryAt(index int) AdvisoryLocator {
	selector := advisoryByIndex{
		index: index,
	}
	state := AdvisoryLocator{
		owner:    l,
		selector: selector,
	}
	return state
}

// AdvisoriesExactly returns an expectation that checks the located command's advisories are
// exactly the supplied locators in authoritative public order. Exactness is not inferred from an
// incomplete observation.
func (l CommandLocator) AdvisoriesExactly(values ...AdvisoryLocator) DeclarationExpectation {
	states := slices.Clone(values)
	expectation := commandAdvisories{
		command: l,
		items:   states,
	}
	return expectation
}

// Activation returns a locator that follows the public activation relationship from the located
// Advisory. The returned locator carries locator coordinates, not observed state.
func (l AdvisoryLocator) Activation() ConditionExpressionLocator {
	state := &expressionFromAdvisory{
		advisory: l,
	}
	expression := ConditionExpressionLocator{
		coordinate: state,
	}
	return expression
}

// Origin returns an expectation that checks the located advisory has the framework-established
// DeclarationOrigin expected.
func (l AdvisoryLocator) Origin(expected cli.DeclarationOrigin) DeclarationExpectation {
	value := advisoryOrigin{
		locator:  l,
		expected: expected,
	}
	return value
}

// Exists returns an expectation that checks the located Advisory exists in the relevant public
// declaration observation.
func (l AdvisoryLocator) Exists() DeclarationExpectation {
	e := advisoryExistence{
		locator:  l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located Advisory is absent from a
// complete relevant public declaration domain; incomplete observation cannot manufacture
// absence.
func (l AdvisoryLocator) DoesNotExist() DeclarationExpectation {
	e := advisoryExistence{
		locator:  l,
		expected: false,
	}
	return e
}

// Kind returns an expectation that checks the Advisory has the requested declared
// AdvisoryKind.
func (l AdvisoryLocator) Kind(v cli.AdvisoryKind) DeclarationExpectation {
	value := advisoryKind{
		locator:  l,
		expected: v,
	}
	return value
}

// Code returns an expectation that checks the Advisory carries the requested AdvisoryCode; the
// code is metadata, not Advisory identity.
func (l AdvisoryLocator) Code(v cli.AdvisoryCode) DeclarationExpectation {
	value := advisoryCode{
		locator:  l,
		expected: v,
	}
	return value
}

// Severity returns an expectation that checks the Advisory has the requested Notice severity.
func (l AdvisoryLocator) Severity(v cli.NoticeSeverity) DeclarationExpectation {
	value := advisorySeverity{
		locator:  l,
		expected: v,
	}
	return value
}

// Reachability returns an expectation that checks the Advisory has the requested declared
// reachability.
func (l AdvisoryLocator) Reachability(v cli.Reachability) DeclarationExpectation {
	value := advisoryReachability{
		locator:  l,
		expected: v,
	}
	return value
}

// Outcome returns an expectation that checks the Advisory's invocation-time outcome.
func (l AdvisoryLocator) Outcome(status cli.AdvisoryOutcome) InspectionExpectation {
	value := advisoryOutcome{
		locator:  l,
		expected: status,
	}
	return value
}

// ActivationOutcome returns an expectation that checks the Advisory's optional activation
// evaluation outcome.
func (l AdvisoryLocator) ActivationOutcome(outcome cli.EvaluationOutcome) InspectionExpectation {
	value := advisoryActivationOutcome{
		locator:  l,
		expected: outcome,
	}
	return value
}

// SubjectsExactly returns an expectation that checks the Advisory declares exactly the
// requested value subjects in authoritative order.
func (l AdvisoryLocator) SubjectsExactly(values ...ValueLocator) DeclarationExpectation {
	values = slices.Clone(values)
	e := advisorySubjects{
		advisory: l,
		values:   values,
	}
	return e
}

// DependenciesExactly returns an expectation that checks the Advisory declares exactly the
// requested value dependencies in authoritative order.
func (l AdvisoryLocator) DependenciesExactly(values ...ValueLocator) DeclarationExpectation {
	values = slices.Clone(values)
	e := advisoryDependencies{
		advisory: l,
		values:   values,
	}
	return e
}

type commandAdvisories struct {
	command CommandLocator
	items   []AdvisoryLocator
}

// Rule/advisory code and absolute index are mutually exclusive selectors under one command.
type advisorySelector interface{ advisorySelector() }

type (
	advisoryByCode  struct{ code cli.AdvisoryCode }
	advisoryByIndex struct{ index int }
)

func (advisoryByCode) advisorySelector()  {}
func (advisoryByIndex) advisorySelector() {}

type advisoryKind struct {
	locator  AdvisoryLocator
	expected cli.AdvisoryKind
}

type advisoryCode struct {
	locator  AdvisoryLocator
	expected cli.AdvisoryCode
}

type advisorySeverity struct {
	locator  AdvisoryLocator
	expected cli.NoticeSeverity
}

type advisoryReachability struct {
	locator  AdvisoryLocator
	expected cli.Reachability
}

type advisorySubjects struct {
	advisory AdvisoryLocator
	values   []ValueLocator
}

type advisoryDependencies struct {
	advisory AdvisoryLocator
	values   []ValueLocator
}

type advisoryOrigin struct {
	locator  AdvisoryLocator
	expected cli.DeclarationOrigin
}

type advisoryOutcome struct {
	locator  AdvisoryLocator
	expected cli.AdvisoryOutcome
}

type advisoryActivationOutcome struct {
	locator  AdvisoryLocator
	expected cli.EvaluationOutcome
}

func (l AdvisoryLocator) label() evaluationField {
	switch c := l.selector.(type) {
	case advisoryByCode:
		command := l.owner.label()
		advisory := subjectNamed(subjectAdvisory, string(c.code))
		return qualifySubject(command, advisory)
	case advisoryByIndex:
		command := l.owner.label()
		advisory := subjectAt(subjectAdvisory, c.index)
		return qualifySubject(command, advisory)
	default:
		return subjectAdvisory
	}
}

func (l AdvisoryLocator) valid() bool {
	if !l.owner.valid() {
		return false
	}
	switch c := l.selector.(type) {
	case advisoryByCode:
		return true
	case advisoryByIndex:
		return c.index >= 0
	default:
		return false
	}
}

func (l AdvisoryLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	subject := l.label()
	detail := observed(subjectAdvisory, observationInvalidLocator)
	return subject, detail
}

func (l AdvisoryLocator) inspectionMember(i cli.Inspection) resolution[policyRecord[cli.AdvisoryInspection]] {
	label := l.label()
	command := l.owner.inspectionRecord(i)
	if command.status != resolutionFound {
		return command.project(policyRecord[cli.AdvisoryInspection]{}, label)
	}
	codeAt := func(index int) cli.AdvisoryCode {
		return command.value.Advisories[index].Code
	}
	count := len(command.value.Advisories)
	position := l.selectPosition(count, codeAt)
	position = effectivePosition(position, command.value.ID, i)
	return selectPolicyRecord(command.value.ID, position, label, command.value.Advisories)
}

func (l AdvisoryLocator) inspection(i cli.Inspection) resolution[cli.AdvisoryInspection] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.AdvisoryInspection]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	r := l.inspectionMember(i)
	return r.project(r.value.record, r.subject)
}

func (l AdvisoryLocator) schemaMember(s *cli.Schema) resolution[policyRecord[cli.AdvisorySchema]] {
	label := l.label()
	command := l.owner.schemaRecord(s)
	if command.status != resolutionFound {
		return command.project(policyRecord[cli.AdvisorySchema]{}, label)
	}
	codeAt := func(index int) cli.AdvisoryCode {
		return command.value.Advisories[index].Code
	}
	count := len(command.value.Advisories)
	position := l.selectPosition(count, codeAt)
	return selectPolicyRecord(command.value.ID, position, label, command.value.Advisories)
}

func (l AdvisoryLocator) schema(s *cli.Schema) resolution[cli.AdvisorySchema] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.AdvisorySchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	r := l.schemaMember(s)
	return r.project(r.value.record, r.subject)
}

func (l AdvisoryLocator) referenceMember(ref cli.Reference) resolution[policyRecord[cli.AdvisoryReference]] {
	label := l.label()
	command := l.owner.referenceRecord(ref)
	if command.status != resolutionFound {
		return command.project(policyRecord[cli.AdvisoryReference]{}, label)
	}
	codeAt := func(index int) cli.AdvisoryCode {
		return command.value.Advisories[index].Code
	}
	count := len(command.value.Advisories)
	position := l.selectPosition(count, codeAt)
	return selectPolicyRecord(command.value.ID, position, label, command.value.Advisories)
}

func (l AdvisoryLocator) reference(ref cli.Reference) resolution[cli.AdvisoryReference] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.AdvisoryReference]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	r := l.referenceMember(ref)
	return r.project(r.value.record, r.subject)
}

func (l AdvisoryLocator) selectPosition(count int, codeAt func(int) cli.AdvisoryCode) resolution[int] {
	switch selector := l.selector.(type) {
	case advisoryByIndex:
		return selectPolicyIndex(selector.index, count, subjectAdvisory)
	case advisoryByCode:
		return selectPolicyCode(selector.code, count, codeAt, subjectAdvisory, advisoryMatchesLabel)
	default:
		panic("clitest: invalid admitted advisory selector")
	}
}

func (commandAdvisories) schemaExpectation() {}

func (commandAdvisories) referenceExpectation() {}

func (commandAdvisories) inspectionExpectation() {}

func (e commandAdvisories) evaluateSchema(schema *cli.Schema) evaluationResult {
	command := e.command.schemaRecord(schema)
	if command.status != resolutionFound {
		requirement := evaluationText("advisories exactly")
		return command.failure(requirement)
	}
	name := evaluationText("advisories")
	label := qualifySubject(command.subject, name)
	resolve := func(locator AdvisoryLocator) resolution[policyPosition] {
		r := locator.schemaMember(schema)
		return r.identity(r.value.position)
	}
	return comparePolicyPositions(command.value.ID, len(command.value.Advisories), e.items, label, "advisories", resolve)
}

func (e commandAdvisories) evaluateReference(reference cli.Reference) evaluationResult {
	command := e.command.referenceRecord(reference)
	if command.status != resolutionFound {
		requirement := evaluationText("advisories exactly")
		return command.failure(requirement)
	}
	name := evaluationText("advisories")
	label := qualifySubject(command.subject, name)
	resolve := func(locator AdvisoryLocator) resolution[policyPosition] {
		r := locator.referenceMember(reference)
		return r.identity(r.value.position)
	}
	return comparePolicyPositions(command.value.ID, len(command.value.Advisories), e.items, label, "advisories", resolve)
}

func (e commandAdvisories) evaluateInspection(inspection cli.Inspection) evaluationResult {
	c := e.command.localCollection(inspection, "advisories")
	if failure, failed := c.failure(); failed {
		return failure
	}
	resolve := func(locator AdvisoryLocator) resolution[policyPosition] {
		r := locator.inspectionMember(inspection)
		return r.identity(r.value.position)
	}
	count := len(c.command.value.Advisories)
	label := c.subject()
	return comparePolicyPositions(c.command.value.ID, count, e.items, label, c.name, resolve)
}

func (e commandAdvisories) invalid() (evaluationResult, bool) {
	return e.command.collectionFailure("advisories", subjectAdvisory, e.items)
}

func (advisoryKind) schemaExpectation() {}

func (advisoryKind) referenceExpectation() {}

func (advisoryKind) inspectionExpectation() {}

func (e advisoryKind) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.Kind, r.subject)
	return compareEnum(value, "kind", e.expected)
}

func (e advisoryKind) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.Kind, r.subject)
	return compareEnum(value, "kind", e.expected)
}

func (e advisoryKind) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.Kind, r.subject)
	return compareEnum(value, "kind", e.expected)
}

func (e advisoryKind) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (advisoryCode) schemaExpectation() {}

func (advisoryCode) referenceExpectation() {}

func (advisoryCode) inspectionExpectation() {}

func (e advisoryCode) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	code := r.project(r.value.Code, r.subject)
	return compareCode(code, e.expected)
}

func (e advisoryCode) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	code := r.project(r.value.Code, r.subject)
	return compareCode(code, e.expected)
}

func (e advisoryCode) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	code := r.project(r.value.Code, r.subject)
	return compareCode(code, e.expected)
}

func (e advisoryCode) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (advisorySeverity) schemaExpectation() {}

func (advisorySeverity) referenceExpectation() {}

func (advisorySeverity) inspectionExpectation() {}

func (e advisorySeverity) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.Severity, r.subject)
	return compareEnum(value, "severity", e.expected)
}

func (e advisorySeverity) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.Severity, r.subject)
	return compareEnum(value, "severity", e.expected)
}

func (e advisorySeverity) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.Severity, r.subject)
	return compareEnum(value, "severity", e.expected)
}

func (e advisorySeverity) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (advisoryReachability) schemaExpectation() {}

func (advisoryReachability) referenceExpectation() {}

func (advisoryReachability) inspectionExpectation() {}

func (e advisoryReachability) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.Reachability, r.subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e advisoryReachability) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.Reachability, r.subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e advisoryReachability) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.Reachability, r.subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e advisoryReachability) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (advisorySubjects) schemaExpectation() {}
func (e advisorySubjects) evaluateSchema(s *cli.Schema) evaluationResult {
	member := e.advisory.schemaMember(s)
	r := member.project(member.value.record, member.subject)

	values := r.project(r.value.Subjects, r.subject)
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.schemaID(s)
	}
	return compareDeclaredValues(values, e.values, resolve, "subjects")
}

func (advisorySubjects) referenceExpectation() {}
func (e advisorySubjects) evaluateReference(ref cli.Reference) evaluationResult {
	member := e.advisory.referenceMember(ref)
	r := member.project(member.value.record, member.subject)

	values := r.project(r.value.Subjects, r.subject)
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.referenceID(ref)
	}
	return compareDeclaredValues(values, e.values, resolve, "subjects")
}

func (advisorySubjects) inspectionExpectation() {}
func (e advisorySubjects) evaluateInspection(i cli.Inspection) evaluationResult {
	member := e.advisory.inspectionMember(i)
	r := member.project(member.value.record, member.subject)

	values := r.project(r.value.Subjects, r.subject)
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.inspectionID(i)
	}
	return compareDeclaredValues(values, e.values, resolve, "subjects")
}

func (e advisorySubjects) invalid() (evaluationResult, bool) {
	subject := e.advisory.label()
	requirement := evaluationText("exact subjects")
	missing := observed(subjectAdvisory, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, e.advisory); invalid {
		return outcome, true
	}
	missing = observed(subjectValue, observationInvalidLocator)
	return listFailure(subject, requirement, missing, e.values)
}

func (advisoryDependencies) schemaExpectation() {}
func (e advisoryDependencies) evaluateSchema(s *cli.Schema) evaluationResult {
	member := e.advisory.schemaMember(s)
	r := member.project(member.value.record, member.subject)

	values := r.project(r.value.Dependencies, r.subject)
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.schemaID(s)
	}
	return compareDeclaredValues(values, e.values, resolve, "dependencies")
}

func (advisoryDependencies) referenceExpectation() {}
func (e advisoryDependencies) evaluateReference(ref cli.Reference) evaluationResult {
	member := e.advisory.referenceMember(ref)
	r := member.project(member.value.record, member.subject)

	values := r.project(r.value.Dependencies, r.subject)
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.referenceID(ref)
	}
	return compareDeclaredValues(values, e.values, resolve, "dependencies")
}

func (advisoryDependencies) inspectionExpectation() {}
func (e advisoryDependencies) evaluateInspection(i cli.Inspection) evaluationResult {
	member := e.advisory.inspectionMember(i)
	r := member.project(member.value.record, member.subject)

	values := r.project(r.value.Dependencies, r.subject)
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.inspectionID(i)
	}
	return compareDeclaredValues(values, e.values, resolve, "dependencies")
}

func (e advisoryDependencies) invalid() (evaluationResult, bool) {
	subject := e.advisory.label()
	requirement := evaluationText("exact dependencies")
	missing := observed(subjectAdvisory, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, e.advisory); invalid {
		return outcome, true
	}
	missing = observed(subjectValue, observationInvalidLocator)
	return listFailure(subject, requirement, missing, e.values)
}

func (advisoryOrigin) schemaExpectation() {}

func (advisoryOrigin) referenceExpectation() {}

func (advisoryOrigin) inspectionExpectation() {}

func (e advisoryOrigin) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("origin")
	value := r.project(r.value.Origin, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e advisoryOrigin) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("origin")
	value := r.project(r.value.Origin, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e advisoryOrigin) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("origin")
	value := r.project(r.value.Origin, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e advisoryOrigin) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (advisoryOutcome) inspectionExpectation() {}

func (e advisoryOutcome) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("status")
	value := r.project(r.value.Outcome, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e advisoryOutcome) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (advisoryActivationOutcome) inspectionExpectation() {}

func (e advisoryActivationOutcome) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("activation-outcome")
	value := r.project(r.value.ActivationOutcome, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e advisoryActivationOutcome) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

type advisoryExistence struct {
	locator  AdvisoryLocator
	expected bool
}

func (advisoryExistence) schemaExpectation() {}

func (advisoryExistence) referenceExpectation() {}

func (advisoryExistence) inspectionExpectation() {}

func (e advisoryExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	member := e.locator.schemaMember(schema)
	r := member.project(member.value.record, member.subject)

	return r.existence(e.expected)
}

func (e advisoryExistence) evaluateReference(reference cli.Reference) evaluationResult {
	member := e.locator.referenceMember(reference)
	r := member.project(member.value.record, member.subject)

	return r.existence(e.expected)
}

func (e advisoryExistence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	member := e.locator.inspectionMember(inspection)
	r := member.project(member.value.record, member.subject)

	return r.existence(e.expected)
}

func (e advisoryExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.locator, requirement)
}
