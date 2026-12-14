package clitest

import (
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// RuleLocator identifies one Rule for clitest semantic expectation. Its zero value is
// invalid.
type RuleLocator struct {
	_        [0]func()
	owner    CommandLocator
	selector ruleSelector
}

// Rule returns a locator for the uniquely resolved rule classified by code under the located
// command; a code is not substituted for rule identity when several rules share it.
func (l CommandLocator) Rule(code cli.RuleCode) RuleLocator {
	selector := ruleByCode{
		code: code,
	}
	state := RuleLocator{
		owner:    l,
		selector: selector,
	}
	return state
}

// RuleAt returns a locator for the rule at index in the located command's authoritative public
// rule order.
func (l CommandLocator) RuleAt(index int) RuleLocator {
	selector := ruleByIndex{
		index: index,
	}
	state := RuleLocator{
		owner:    l,
		selector: selector,
	}
	return state
}

// RulesExactly returns an expectation that checks the located command's rules are exactly the
// supplied locators in authoritative public order. Exactness is not inferred from an incomplete
// observation.
func (l CommandLocator) RulesExactly(values ...RuleLocator) DeclarationExpectation {
	states := slices.Clone(values)
	expectation := commandRules{
		command: l,
		items:   states,
	}
	return expectation
}

// Activation returns a locator that follows the public activation relationship from the located
// Rule. The returned locator carries locator coordinates, not observed state.
func (l RuleLocator) Activation() ConditionExpressionLocator {
	state := &expressionFromRule{
		rule: l,
	}
	expression := ConditionExpressionLocator{
		coordinate: state,
	}
	return expression
}

// Pattern returns a reusable declaration expectation that checks the public pattern exposed by
// the located Rule.
func (l RuleLocator) Pattern(expected string) DeclarationExpectation {
	value := rulePattern{
		locator:  l,
		expected: expected,
	}
	return value
}

// Count returns a reusable declaration expectation that checks the count exposed by the located
// Rule.
func (l RuleLocator) Count(expected cli.CountRange) DeclarationExpectation {
	value := ruleCount{
		locator:  l,
		expected: expected,
	}
	return value
}

// OperandCount returns a reusable declaration expectation that checks the operand count exposed
// by the located Rule.
func (l RuleLocator) OperandCount(expected int) DeclarationExpectation {
	value := ruleOperandCount{
		locator:  l,
		expected: expected,
	}
	return value
}

// OperandAt returns a locator for the operand at the supplied public ordered index of the
// located Rule. It does not search for or silently choose a first match.
func (l RuleLocator) OperandAt(index int) ValueOperandLocator {
	state := &operandFromRule{
		rule:  l,
		index: index,
	}
	operand := ValueOperandLocator{
		coordinate: state,
	}
	return operand
}

// Exists returns an expectation that checks the located Rule exists in the relevant public
// declaration observation.
func (l RuleLocator) Exists() DeclarationExpectation {
	e := ruleExistence{
		locator:  l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located Rule is absent from a complete
// relevant public declaration domain; incomplete observation cannot manufacture absence.
func (l RuleLocator) DoesNotExist() DeclarationExpectation {
	e := ruleExistence{
		locator:  l,
		expected: false,
	}
	return e
}

// Kind returns an expectation that checks the Rule has the requested declared RuleKind.
func (l RuleLocator) Kind(v cli.RuleKind) DeclarationExpectation {
	value := ruleKind{
		locator:  l,
		expected: v,
	}
	return value
}

// Code returns an expectation that checks the Rule carries the requested RuleCode; the code is
// metadata, not Rule identity.
func (l RuleLocator) Code(v cli.RuleCode) DeclarationExpectation {
	value := ruleCode{
		locator:  l,
		expected: v,
	}
	return value
}

// Reachability returns an expectation that checks the Rule has the requested declared
// reachability.
func (l RuleLocator) Reachability(v cli.Reachability) DeclarationExpectation {
	value := ruleReachability{
		locator:  l,
		expected: v,
	}
	return value
}

// Outcome returns an expectation that checks the Rule's invocation-time EvaluationOutcome.
func (l RuleLocator) Outcome(outcome cli.EvaluationOutcome) InspectionExpectation {
	value := ruleOutcome{
		locator:  l,
		expected: outcome,
	}
	return value
}

// ActivationOutcome returns an expectation that checks the Rule's optional activation
// evaluation outcome.
func (l RuleLocator) ActivationOutcome(outcome cli.EvaluationOutcome) InspectionExpectation {
	value := ruleActivationOutcome{
		locator:  l,
		expected: outcome,
	}
	return value
}

// SubjectsExactly returns an expectation that checks the Rule declares exactly the requested
// value subjects in authoritative order.
func (l RuleLocator) SubjectsExactly(values ...ValueLocator) DeclarationExpectation {
	values = slices.Clone(values)
	e := ruleSubjects{
		rule:   l,
		values: values,
	}
	return e
}

// DependenciesExactly returns an expectation that checks the Rule declares exactly the
// requested value dependencies in authoritative order.
func (l RuleLocator) DependenciesExactly(values ...ValueLocator) DeclarationExpectation {
	values = slices.Clone(values)
	e := ruleDependencies{
		rule:   l,
		values: values,
	}
	return e
}

// Sensitive returns an expectation that checks the Rule is declared sensitive; expectation failures
// do not expose sensitive Rule data.
func (l RuleLocator) Sensitive() DeclarationExpectation {
	value := ruleSensitive{
		locator: l,
	}
	return value
}

type commandRules struct {
	command CommandLocator
	items   []RuleLocator
}

// Rule/advisory code and absolute index are mutually exclusive selectors under one command.
type ruleSelector interface{ ruleSelector() }

type (
	ruleByCode  struct{ code cli.RuleCode }
	ruleByIndex struct{ index int }
)

func (ruleByCode) ruleSelector()  {}
func (ruleByIndex) ruleSelector() {}

type ruleKind struct {
	locator  RuleLocator
	expected cli.RuleKind
}

type ruleCode struct {
	locator  RuleLocator
	expected cli.RuleCode
}

type ruleReachability struct {
	locator  RuleLocator
	expected cli.Reachability
}

type ruleSensitive struct{ locator RuleLocator }

type ruleSubjects struct {
	rule   RuleLocator
	values []ValueLocator
}

type ruleDependencies struct {
	rule   RuleLocator
	values []ValueLocator
}

type rulePattern struct {
	locator  RuleLocator
	expected string
}

type ruleCount struct {
	locator  RuleLocator
	expected cli.CountRange
}

type ruleOperandCount struct {
	locator  RuleLocator
	expected int
}

type ruleOutcome struct {
	locator  RuleLocator
	expected cli.EvaluationOutcome
}

type ruleActivationOutcome struct {
	locator  RuleLocator
	expected cli.EvaluationOutcome
}

func (l RuleLocator) label() evaluationField {
	switch c := l.selector.(type) {
	case ruleByCode:
		command := l.owner.label()
		rule := subjectNamed(subjectRule, string(c.code))
		return qualifySubject(command, rule)
	case ruleByIndex:
		command := l.owner.label()
		rule := subjectAt(subjectRule, c.index)
		return qualifySubject(command, rule)
	default:
		return subjectRule
	}
}

func (l RuleLocator) valid() bool {
	if !l.owner.valid() {
		return false
	}
	switch c := l.selector.(type) {
	case ruleByCode:
		return true
	case ruleByIndex:
		return c.index >= 0
	default:
		return false
	}
}

func (l RuleLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	subject := l.label()
	detail := observed(subjectRule, observationInvalidLocator)
	return subject, detail
}

func (l RuleLocator) inspectionMember(i cli.Inspection) resolution[policyRecord[cli.RuleInspection]] {
	subject := l.label()
	command := l.owner.inspectionRecord(i)
	if command.status != resolutionFound {
		return command.project(policyRecord[cli.RuleInspection]{}, subject)
	}
	codeAt := func(index int) cli.RuleCode {
		return command.value.Rules[index].Code
	}
	count := len(command.value.Rules)
	position := l.selectPosition(count, codeAt)
	position = effectivePosition(position, command.value.ID, i)
	return selectPolicyRecord(command.value.ID, position, subject, command.value.Rules)
}

func (l RuleLocator) inspection(i cli.Inspection) resolution[cli.RuleInspection] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.RuleInspection]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	r := l.inspectionMember(i)
	return r.project(r.value.record, r.subject)
}

func (l RuleLocator) schemaMember(s *cli.Schema) resolution[policyRecord[cli.RuleSchema]] {
	label := l.label()
	command := l.owner.schemaRecord(s)
	if command.status != resolutionFound {
		return command.project(policyRecord[cli.RuleSchema]{}, label)
	}
	codeAt := func(index int) cli.RuleCode {
		return command.value.Rules[index].Code
	}
	count := len(command.value.Rules)
	position := l.selectPosition(count, codeAt)
	return selectPolicyRecord(command.value.ID, position, label, command.value.Rules)
}

func (l RuleLocator) schema(s *cli.Schema) resolution[cli.RuleSchema] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.RuleSchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	r := l.schemaMember(s)
	return r.project(r.value.record, r.subject)
}

func (l RuleLocator) referenceMember(ref cli.Reference) resolution[policyRecord[cli.RuleSchema]] {
	label := l.label()
	command := l.owner.referenceRecord(ref)
	if command.status != resolutionFound {
		return command.project(policyRecord[cli.RuleSchema]{}, label)
	}
	codeAt := func(index int) cli.RuleCode {
		return command.value.Rules[index].Code
	}
	count := len(command.value.Rules)
	position := l.selectPosition(count, codeAt)
	return selectPolicyRecord(command.value.ID, position, label, command.value.Rules)
}

func (l RuleLocator) reference(ref cli.Reference) resolution[cli.RuleSchema] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.RuleSchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	r := l.referenceMember(ref)
	return r.project(r.value.record, r.subject)
}

func (l RuleLocator) selectPosition(count int, codeAt func(int) cli.RuleCode) resolution[int] {
	switch selector := l.selector.(type) {
	case ruleByIndex:
		return selectPolicyIndex(selector.index, count, subjectRule)
	case ruleByCode:
		return selectPolicyCode(selector.code, count, codeAt, subjectRule, "matches rule-code indexes")
	default:
		panic("clitest: invalid admitted rule selector")
	}
}

func (commandRules) schemaExpectation() {}

func (commandRules) referenceExpectation() {}

func (commandRules) inspectionExpectation() {}

func (e commandRules) evaluateSchema(schema *cli.Schema) evaluationResult {
	command := e.command.schemaRecord(schema)
	if command.status != resolutionFound {
		requirement := evaluationText("rules exactly")
		return command.failure(requirement)
	}
	name := evaluationText("rules")
	label := qualifySubject(command.subject, name)
	resolve := func(locator RuleLocator) resolution[policyPosition] {
		r := locator.schemaMember(schema)
		return r.identity(r.value.position)
	}
	return comparePolicyPositions(command.value.ID, len(command.value.Rules), e.items, label, "rules", resolve)
}

func (e commandRules) evaluateReference(reference cli.Reference) evaluationResult {
	command := e.command.referenceRecord(reference)
	if command.status != resolutionFound {
		requirement := evaluationText("rules exactly")
		return command.failure(requirement)
	}
	name := evaluationText("rules")
	label := qualifySubject(command.subject, name)
	resolve := func(locator RuleLocator) resolution[policyPosition] {
		r := locator.referenceMember(reference)
		return r.identity(r.value.position)
	}
	return comparePolicyPositions(command.value.ID, len(command.value.Rules), e.items, label, "rules", resolve)
}

func (e commandRules) evaluateInspection(inspection cli.Inspection) evaluationResult {
	c := e.command.localCollection(inspection, "rules")
	if failure, failed := c.failure(); failed {
		return failure
	}
	resolve := func(locator RuleLocator) resolution[policyPosition] {
		r := locator.inspectionMember(inspection)
		return r.identity(r.value.position)
	}
	count := len(c.command.value.Rules)
	label := c.subject()
	return comparePolicyPositions(c.command.value.ID, count, e.items, label, c.name, resolve)
}

func (e commandRules) invalid() (evaluationResult, bool) {
	return e.command.collectionFailure("rules", subjectRule, e.items)
}

func (ruleKind) schemaExpectation() {}

func (ruleKind) referenceExpectation() {}

func (ruleKind) inspectionExpectation() {}

func (e ruleKind) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.Kind, r.subject)
	return compareEnum(value, "kind", e.expected)
}

func (e ruleKind) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.Kind, r.subject)
	return compareEnum(value, "kind", e.expected)
}

func (e ruleKind) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.Kind, r.subject)
	return compareEnum(value, "kind", e.expected)
}

func (e ruleKind) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (ruleCode) schemaExpectation() {}

func (ruleCode) referenceExpectation() {}

func (ruleCode) inspectionExpectation() {}

func (e ruleCode) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	code := r.project(r.value.Code, r.subject)
	return compareCode(code, e.expected)
}

func (e ruleCode) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	code := r.project(r.value.Code, r.subject)
	return compareCode(code, e.expected)
}

func (e ruleCode) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	code := r.project(r.value.Code, r.subject)
	return compareCode(code, e.expected)
}

func (e ruleCode) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (ruleReachability) schemaExpectation() {}

func (ruleReachability) referenceExpectation() {}

func (ruleReachability) inspectionExpectation() {}

func (e ruleReachability) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.Reachability, r.subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e ruleReachability) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.Reachability, r.subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e ruleReachability) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.Reachability, r.subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e ruleReachability) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (ruleSensitive) schemaExpectation() {}

func (ruleSensitive) referenceExpectation() {}

func (ruleSensitive) inspectionExpectation() {}

func (e ruleSensitive) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("sensitive")
	return r.boolValue(name, true, r.value.Sensitive)
}

func (e ruleSensitive) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("sensitive")
	return r.boolValue(name, true, r.value.Sensitive)
}

func (e ruleSensitive) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("sensitive")
	return r.boolValue(name, true, r.value.Sensitive)
}

func (e ruleSensitive) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (ruleSubjects) schemaExpectation() {}
func (e ruleSubjects) evaluateSchema(s *cli.Schema) evaluationResult {
	member := e.rule.schemaMember(s)
	r := member.project(member.value.record, member.subject)

	values := r.project(r.value.Subjects, r.subject)
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.schemaID(s)
	}
	return compareDeclaredValues(values, e.values, resolve, "subjects")
}

func (ruleSubjects) referenceExpectation() {}
func (e ruleSubjects) evaluateReference(ref cli.Reference) evaluationResult {
	member := e.rule.referenceMember(ref)
	r := member.project(member.value.record, member.subject)

	values := r.project(r.value.Subjects, r.subject)
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.referenceID(ref)
	}
	return compareDeclaredValues(values, e.values, resolve, "subjects")
}

func (ruleSubjects) inspectionExpectation() {}
func (e ruleSubjects) evaluateInspection(i cli.Inspection) evaluationResult {
	member := e.rule.inspectionMember(i)
	r := member.project(member.value.record, member.subject)

	values := r.project(r.value.Subjects, r.subject)
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.inspectionID(i)
	}
	return compareDeclaredValues(values, e.values, resolve, "subjects")
}

func (e ruleSubjects) invalid() (evaluationResult, bool) {
	subject := e.rule.label()
	requirement := evaluationText("exact subjects")
	missing := observed(subjectRule, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, e.rule); invalid {
		return outcome, true
	}
	missing = observed(subjectValue, observationInvalidLocator)
	return listFailure(subject, requirement, missing, e.values)
}

func (ruleDependencies) schemaExpectation() {}
func (e ruleDependencies) evaluateSchema(s *cli.Schema) evaluationResult {
	member := e.rule.schemaMember(s)
	r := member.project(member.value.record, member.subject)

	values := r.project(r.value.Dependencies, r.subject)
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.schemaID(s)
	}
	return compareDeclaredValues(values, e.values, resolve, "dependencies")
}

func (ruleDependencies) referenceExpectation() {}
func (e ruleDependencies) evaluateReference(ref cli.Reference) evaluationResult {
	member := e.rule.referenceMember(ref)
	r := member.project(member.value.record, member.subject)

	values := r.project(r.value.Dependencies, r.subject)
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.referenceID(ref)
	}
	return compareDeclaredValues(values, e.values, resolve, "dependencies")
}

func (ruleDependencies) inspectionExpectation() {}
func (e ruleDependencies) evaluateInspection(i cli.Inspection) evaluationResult {
	member := e.rule.inspectionMember(i)
	r := member.project(member.value.record, member.subject)

	values := r.project(r.value.Dependencies, r.subject)
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.inspectionID(i)
	}
	return compareDeclaredValues(values, e.values, resolve, "dependencies")
}

func (e ruleDependencies) invalid() (evaluationResult, bool) {
	subject := e.rule.label()
	requirement := evaluationText("exact dependencies")
	missing := observed(subjectRule, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, e.rule); invalid {
		return outcome, true
	}
	missing = observed(subjectValue, observationInvalidLocator)
	return listFailure(subject, requirement, missing, e.values)
}

func (rulePattern) schemaExpectation() {}

func (rulePattern) referenceExpectation() {}

func (rulePattern) inspectionExpectation() {}

func (e rulePattern) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("pattern")
	value := r.project(r.value.Pattern, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e rulePattern) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("pattern")
	value := r.project(r.value.Pattern, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e rulePattern) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("pattern")
	value := r.project(r.value.Pattern, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e rulePattern) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (ruleCount) schemaExpectation() {}

func (ruleCount) referenceExpectation() {}

func (ruleCount) inspectionExpectation() {}

func (e ruleCount) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	if r.status == resolutionFound && r.value.Count == e.expected {
		return provedResult
	}
	name := evaluationText("count")
	r.subject = qualifySubject(r.subject, name)
	want := countRangeField{
		value: e.expected,
	}
	if r.status != resolutionFound {
		return r.failure(want)
	}
	seen := countRangeField{
		value: r.value.Count,
	}
	return disprovedResult(r.subject, want, seen)
}

func (e ruleCount) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	if r.status == resolutionFound && r.value.Count == e.expected {
		return provedResult
	}
	name := evaluationText("count")
	r.subject = qualifySubject(r.subject, name)
	want := countRangeField{
		value: e.expected,
	}
	if r.status != resolutionFound {
		return r.failure(want)
	}
	seen := countRangeField{
		value: r.value.Count,
	}
	return disprovedResult(r.subject, want, seen)
}

func (e ruleCount) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	if r.status == resolutionFound && r.value.Count == e.expected {
		return provedResult
	}
	name := evaluationText("count")
	r.subject = qualifySubject(r.subject, name)
	want := countRangeField{
		value: e.expected,
	}
	if r.status != resolutionFound {
		return r.failure(want)
	}
	seen := countRangeField{
		value: r.value.Count,
	}
	return disprovedResult(r.subject, want, seen)
}

func (e ruleCount) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (ruleOperandCount) schemaExpectation() {}

func (ruleOperandCount) referenceExpectation() {}

func (ruleOperandCount) inspectionExpectation() {}

func (e ruleOperandCount) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("operand-count")
	count := len(r.value.Operands)
	value := r.project(count, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e ruleOperandCount) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("operand-count")
	count := len(r.value.Operands)
	value := r.project(count, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e ruleOperandCount) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("operand-count")
	count := len(r.value.Operands)
	value := r.project(count, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e ruleOperandCount) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (ruleOutcome) inspectionExpectation() {}

func (e ruleOutcome) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	if r.status != resolutionFound {
		name := evaluationText("outcome")
		value := r.project(r.value.Outcome, r.subject)
		return compareQualified(value, name, e.expected)
	}
	if r.value.Outcome == e.expected {
		return provedResult
	}
	if r.value.Sensitive {
		outcome := evaluationText("outcome")
		subject := qualifySubject(r.subject, outcome)
		expected := evaluationText("redacted expected rule property")
		actual := evaluationText("redacted observed rule property")
		return disprovedResult(subject, expected, actual)
	}
	name := evaluationText("outcome")
	value := r.project(r.value.Outcome, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e ruleOutcome) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (ruleActivationOutcome) inspectionExpectation() {}

func (e ruleActivationOutcome) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	if r.status != resolutionFound {
		name := evaluationText("activation-outcome")
		value := r.project(r.value.ActivationOutcome, r.subject)
		return compareQualified(value, name, e.expected)
	}
	if r.value.ActivationOutcome == e.expected {
		return provedResult
	}
	if r.value.Sensitive {
		member := evaluationText("activation-outcome")
		subject := qualifySubject(r.subject, member)
		expected := evaluationText("redacted expected rule property")
		actual := evaluationText("redacted observed rule property")
		return disprovedResult(subject, expected, actual)
	}
	name := evaluationText("activation-outcome")
	value := r.project(r.value.ActivationOutcome, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e ruleActivationOutcome) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

type ruleExistence struct {
	locator  RuleLocator
	expected bool
}

func (ruleExistence) schemaExpectation() {}

func (ruleExistence) referenceExpectation() {}

func (ruleExistence) inspectionExpectation() {}

func (e ruleExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	member := e.locator.schemaMember(schema)
	r := member.project(member.value.record, member.subject)

	return r.existence(e.expected)
}

func (e ruleExistence) evaluateReference(reference cli.Reference) evaluationResult {
	member := e.locator.referenceMember(reference)
	r := member.project(member.value.record, member.subject)

	return r.existence(e.expected)
}

func (e ruleExistence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	member := e.locator.inspectionMember(inspection)
	r := member.project(member.value.record, member.subject)

	return r.existence(e.expected)
}

func (e ruleExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.locator, requirement)
}
