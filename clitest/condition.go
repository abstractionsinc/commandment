package clitest

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/abstractionsinc/commandment/cli"
)

// ConditionExpressionLocator identifies one public condition-expression node reached through a
// declaration relationship. Its child and operand locators use public ordered coordinates; it
// carries locator coordinates rather than observed state, and its zero value is invalid.
type ConditionExpressionLocator struct {
	_          [0]func()
	coordinate expressionCoordinate
}

// ConditionLocator identifies one structural Condition for clitest semantic
// expectation. Its zero value is invalid.
type ConditionLocator struct {
	_          [0]func()
	coordinate *conditionCoordinate
}

// ConditionAt returns a locator for the condition at index in the located command's authoritative
// public condition order.
func (l CommandLocator) ConditionAt(index int) ConditionLocator {
	coordinate := &conditionCoordinate{
		command: l,
		index:   index,
	}
	state := ConditionLocator{
		coordinate: coordinate,
	}
	return state
}

// ConditionsExactly returns an expectation that checks the located command's conditions are
// exactly the supplied locators in authoritative public order. Exactness is not inferred from an
// incomplete observation.
func (l CommandLocator) ConditionsExactly(values ...ConditionLocator) DeclarationExpectation {
	states := slices.Clone(values)
	expectation := commandConditions{
		command: l,
		items:   states,
	}
	return expectation
}

// Expression returns a locator that follows the public expression relationship from the located
// condition. The returned locator carries locator coordinates, not observed state.
func (l ConditionLocator) Expression() ConditionExpressionLocator {
	state := &expressionFromCondition{
		condition: l,
	}
	expression := ConditionExpressionLocator{
		coordinate: state,
	}
	return expression
}

// Exists returns an expectation that checks the located Condition exists in the relevant
// public declaration observation.
func (l ConditionLocator) Exists() DeclarationExpectation {
	e := conditionExistence{
		locator:  l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located Condition is absent from a
// complete relevant public declaration domain; incomplete observation cannot manufacture
// absence.
func (l ConditionLocator) DoesNotExist() DeclarationExpectation {
	e := conditionExistence{
		locator:  l,
		expected: false,
	}
	return e
}

// Effect returns an expectation that checks the Condition has the requested declared effect.
func (l ConditionLocator) Effect(v cli.ConditionEffect) DeclarationExpectation {
	value := conditionEffect{
		locator:  l,
		expected: v,
	}
	return value
}

// Reachability returns an expectation that checks the Condition has the requested declared
// reachability.
func (l ConditionLocator) Reachability(v cli.Reachability) DeclarationExpectation {
	value := conditionReachability{
		locator:  l,
		expected: v,
	}
	return value
}

// Outcome returns an expectation that checks the Condition's invocation-time
// EvaluationOutcome.
func (l ConditionLocator) Outcome(outcome cli.EvaluationOutcome) InspectionExpectation {
	value := conditionOutcome{
		locator:  l,
		expected: outcome,
	}
	return value
}

// Target returns an expectation that checks the Condition targets the exact heterogeneous
// declaration identified by the supplied locator.
func (l ConditionLocator) Target(v DeclarationIdentityLocator) DeclarationExpectation {
	value := conditionTarget{
		locator:  l,
		expected: v,
	}
	return value
}

// Sensitive returns an expectation that checks the inspected Condition is sensitive; mismatch
// reporting preserves redaction.
func (l ConditionLocator) Sensitive() InspectionExpectation {
	value := conditionSensitive{
		locator: l,
	}
	return value
}

// ChildAt returns a locator for the child at the supplied public ordered index of the located
// condition expression. It does not search for or silently choose a first match.
func (l ConditionExpressionLocator) ChildAt(index int) ConditionExpressionLocator {
	state := &expressionChild{
		parent: l,
		index:  index,
	}
	expression := ConditionExpressionLocator{
		coordinate: state,
	}
	return expression
}

// OperandAt returns a locator for the operand at the supplied public ordered index of the
// located condition expression. It does not search for or silently choose a first match.
func (l ConditionExpressionLocator) OperandAt(index int) ValueOperandLocator {
	state := &operandFromExpression{
		expression: l,
		index:      index,
	}
	operand := ValueOperandLocator{
		coordinate: state,
	}
	return operand
}

// Exists returns a declaration expectation that checks the condition-expression relationship is
// present. Presence may be satisfied by truthful partial output when the subject is available.
func (l ConditionExpressionLocator) Exists() DeclarationExpectation {
	expectation := expressionExistence{
		locator:  l,
		expected: true,
	}
	return expectation
}

// DoesNotExist returns a declaration expectation that checks the condition-expression
// relationship is absent. Omission in a truncated or otherwise incomplete observation is not
// treated as expectation of absence.
func (l ConditionExpressionLocator) DoesNotExist() DeclarationExpectation {
	expectation := expressionExistence{
		locator:  l,
		expected: false,
	}
	return expectation
}

// Kind returns a reusable declaration expectation that checks the public kind exposed by the
// located condition expression.
func (l ConditionExpressionLocator) Kind(expected cli.ConditionExpressionKind) DeclarationExpectation {
	expectation := expressionKind{
		expression: l,
		kind:       expected,
	}
	return expectation
}

// Pattern returns a reusable declaration expectation that checks the public pattern exposed by
// the located condition expression.
func (l ConditionExpressionLocator) Pattern(expected string) DeclarationExpectation {
	expectation := expressionPattern{
		expression: l,
		pattern:    expected,
	}
	return expectation
}

// ProducerKindsExactly returns a reusable declaration expectation that checks the complete producer-kind
// list exactly in authoritative public order.
func (l ConditionExpressionLocator) ProducerKindsExactly(expected ...cli.ValueProducerKind) DeclarationExpectation {
	expected = slices.Clone(expected)
	expectation := expressionProducerKinds{
		expression: l,
		kinds:      expected,
	}
	return expectation
}

// ChildCount returns a reusable declaration expectation that checks the child count exposed by
// the located condition expression.
func (l ConditionExpressionLocator) ChildCount(expected int) DeclarationExpectation {
	expectation := expressionChildCount{
		expression: l,
		count:      expected,
	}
	return expectation
}

// OperandCount returns a reusable declaration expectation that checks the operand count exposed
// by the located condition expression.
func (l ConditionExpressionLocator) OperandCount(expected int) DeclarationExpectation {
	expectation := expressionOperandCount{
		expression: l,
		count:      expected,
	}
	return expectation
}

// Sensitive returns a reusable declaration expectation that checks the located condition
// expression is marked sensitive. Expectation failures preserve Commandment redaction boundaries.
func (l ConditionExpressionLocator) Sensitive() DeclarationExpectation {
	expectation := expressionSensitive{
		expression: l,
		sensitive:  true,
	}
	return expectation
}

// NotSensitive returns a reusable declaration expectation that checks the located condition
// expression is not marked sensitive.
func (l ConditionExpressionLocator) NotSensitive() DeclarationExpectation {
	expectation := expressionSensitive{
		expression: l,
	}
	return expectation
}

// Destination returns a declaration expectation that checks the expression's public destination
// relationship resolves to the same value identity as the expected ValueLocator; textual
// similarity is not substituted for identity.
func (l ConditionExpressionLocator) Destination(expected ValueLocator) DeclarationExpectation {
	expectation := expressionDestination{
		locator:     l,
		destination: expected,
	}
	return expectation
}

type expressionCoordinate interface {
	expressionCoordinate()
}

type expressionFromDefault struct {
	commandDefault CommandDefaultLocator
}

func (*expressionFromDefault) expressionCoordinate() {}

type expressionFromCondition struct {
	condition ConditionLocator
}

func (*expressionFromCondition) expressionCoordinate() {}

type expressionFromRule struct {
	rule RuleLocator
}

func (*expressionFromRule) expressionCoordinate() {}

type expressionFromAdvisory struct {
	advisory AdvisoryLocator
}

func (*expressionFromAdvisory) expressionCoordinate() {}

type expressionFromSuppression struct {
	noticeSuppression NoticeSuppressionLocator
}

func (*expressionFromSuppression) expressionCoordinate() {}

type expressionFromSignal struct {
	signalPolicy SignalPolicyLocator
}

func (*expressionFromSignal) expressionCoordinate() {}

type expressionChild struct {
	parent ConditionExpressionLocator
	index  int
}

func (*expressionChild) expressionCoordinate() {}

type expressionExistence struct {
	locator  ConditionExpressionLocator
	expected bool
}

type expressionDestination struct {
	locator     ConditionExpressionLocator
	destination ValueLocator
}

type commandConditions struct {
	command CommandLocator
	items   []ConditionLocator
}

type conditionCoordinate struct {
	command CommandLocator
	index   int
}

type conditionEffect struct {
	locator  ConditionLocator
	expected cli.ConditionEffect
}

type conditionReachability struct {
	locator  ConditionLocator
	expected cli.Reachability
}

type conditionTarget struct {
	locator  ConditionLocator
	expected DeclarationIdentityLocator
}

type conditionOutcome struct {
	locator  ConditionLocator
	expected cli.EvaluationOutcome
}

type conditionSensitive struct {
	locator ConditionLocator
}

func optionalExpression(r resolution[*cli.ConditionExpression]) resolution[cli.ConditionExpression] {
	if r.status != resolutionFound {
		return r.project(cli.ConditionExpression{}, r.subject)
	}
	if r.value == nil {
		absent := resolution[cli.ConditionExpression]{
			status:  resolutionAbsent,
			subject: r.subject,
			detail:  evaluationText("condition expression is absent"),
		}
		return absent
	}
	return r.project(*r.value, r.subject)
}

func (l ConditionExpressionLocator) label() evaluationField {
	switch c := l.coordinate.(type) {
	case *expressionFromDefault:
		parent := c.commandDefault.label()
		name := evaluationText("condition expression")
		return qualifySubject(parent, name)
	case *expressionFromCondition:
		parent := c.condition.label()
		name := evaluationText("condition expression")
		return qualifySubject(parent, name)
	case *expressionFromRule:
		parent := c.rule.label()
		name := evaluationText("activation")
		return qualifySubject(parent, name)
	case *expressionFromAdvisory:
		parent := c.advisory.label()
		name := evaluationText("activation")
		return qualifySubject(parent, name)
	case *expressionFromSuppression:
		parent := c.noticeSuppression.label()
		name := evaluationText("condition expression")
		return qualifySubject(parent, name)
	case *expressionFromSignal:
		parent := c.signalPolicy.label()
		name := evaluationText("activation")
		return qualifySubject(parent, name)
	case *expressionChild:
		parent := c.parent.label()
		child := subjectAt(subjectConditionChild, c.index)
		return qualifySubject(parent, child)
	default:
		return evaluationText("condition expression")
	}
}

func (l ConditionExpressionLocator) schema(s *cli.Schema) resolution[cli.ConditionExpression] {
	if l.coordinate == nil {
		subject := l.label()
		detail := observed(subjectLocator, observationInvalidLocator)
		r := resolution[cli.ConditionExpression]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	if !l.valid() {
		detail := observed(subjectCondition, observationInvalidLocator)
		r := resolution[cli.ConditionExpression]{
			subject: subjectCondition,
			detail:  detail,
		}
		return r
	}
	return l.schemaMember(s)
}

//nolint:dupl // Typed semantic-family code intentionally remains direct; generic callback or mode abstractions would recreate the rejected universal proof machinery.
func (l ConditionExpressionLocator) schemaMember(s *cli.Schema) resolution[cli.ConditionExpression] {
	subject := l.label()
	switch coordinate := l.coordinate.(type) {
	case *expressionFromDefault:
		parent := coordinate.commandDefault.schemaMember(s)
		expression := parent.project(parent.value.Condition, subject)
		return optionalExpression(expression)
	case *expressionFromCondition:
		parent := coordinate.condition.schemaMember(s)
		return parent.project(parent.value.record.Expression, subject)
	case *expressionFromRule:
		parent := coordinate.rule.schemaMember(s)
		expression := parent.project(parent.value.record.Activation, subject)
		return optionalExpression(expression)
	case *expressionFromAdvisory:
		parent := coordinate.advisory.schemaMember(s)
		expression := parent.project(parent.value.record.Activation, subject)
		return optionalExpression(expression)
	case *expressionFromSuppression:
		parent := coordinate.noticeSuppression.schemaMember(s)
		return parent.project(parent.value.record.Condition, subject)
	case *expressionFromSignal:
		parent := coordinate.signalPolicy.schemaMember(s)
		expression := parent.project(parent.value.Activation, subject)
		return optionalExpression(expression)
	case *expressionChild:
		parent := coordinate.parent.schemaMember(s)
		children := parent.project(parent.value.Children, subject)
		absent := observed(subjectConditionChild, observationAbsent)
		return selectAt(children, coordinate.index, absent)
	default:
		panic("clitest: invalid expression coordinate")
	}
}

func (l ConditionExpressionLocator) reference(ref cli.Reference) resolution[cli.ConditionExpression] {
	if l.coordinate == nil {
		subject := l.label()
		detail := observed(subjectLocator, observationInvalidLocator)
		r := resolution[cli.ConditionExpression]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	if !l.valid() {
		detail := observed(subjectCondition, observationInvalidLocator)
		r := resolution[cli.ConditionExpression]{
			subject: subjectCondition,
			detail:  detail,
		}
		return r
	}
	return l.referenceMember(ref)
}

//nolint:dupl // Typed semantic-family code intentionally remains direct; generic callback or mode abstractions would recreate the rejected universal proof machinery.
func (l ConditionExpressionLocator) referenceMember(ref cli.Reference) resolution[cli.ConditionExpression] {
	subject := l.label()
	switch coordinate := l.coordinate.(type) {
	case *expressionFromDefault:
		parent := coordinate.commandDefault.referenceMember(ref)
		expression := parent.project(parent.value.Condition, subject)
		return optionalExpression(expression)
	case *expressionFromCondition:
		parent := coordinate.condition.referenceMember(ref)
		return parent.project(parent.value.record.Expression, subject)
	case *expressionFromRule:
		parent := coordinate.rule.referenceMember(ref)
		expression := parent.project(parent.value.record.Activation, subject)
		return optionalExpression(expression)
	case *expressionFromAdvisory:
		parent := coordinate.advisory.referenceMember(ref)
		expression := parent.project(parent.value.record.Activation, subject)
		return optionalExpression(expression)
	case *expressionFromSuppression:
		parent := coordinate.noticeSuppression.referenceMember(ref)
		return parent.project(parent.value.record.Condition, subject)
	case *expressionFromSignal:
		parent := coordinate.signalPolicy.referenceMember(ref)
		expression := parent.project(parent.value.Activation, subject)
		return optionalExpression(expression)
	case *expressionChild:
		parent := coordinate.parent.referenceMember(ref)
		children := parent.project(parent.value.Children, subject)
		absent := observed(subjectConditionChild, observationAbsent)
		return selectAt(children, coordinate.index, absent)
	default:
		panic("clitest: invalid expression coordinate")
	}
}

func (l ConditionExpressionLocator) inspection(i cli.Inspection) resolution[cli.ConditionExpression] {
	if l.coordinate == nil {
		subject := l.label()
		detail := observed(subjectLocator, observationInvalidLocator)
		r := resolution[cli.ConditionExpression]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	if !l.valid() {
		detail := observed(subjectCondition, observationInvalidLocator)
		r := resolution[cli.ConditionExpression]{
			subject: subjectCondition,
			detail:  detail,
		}
		return r
	}
	return l.inspectionMember(i)
}

//nolint:dupl // Typed semantic-family code intentionally remains direct; generic callback or mode abstractions would recreate the rejected universal proof machinery.
func (l ConditionExpressionLocator) inspectionMember(i cli.Inspection) resolution[cli.ConditionExpression] {
	subject := l.label()
	switch coordinate := l.coordinate.(type) {
	case *expressionFromDefault:
		parent := coordinate.commandDefault.inspectionMember(i)
		expression := parent.project(parent.value.Condition, subject)
		return optionalExpression(expression)
	case *expressionFromCondition:
		parent := coordinate.condition.inspectionMember(i)
		return parent.project(parent.value.record.Expression, subject)
	case *expressionFromRule:
		parent := coordinate.rule.inspectionMember(i)
		expression := parent.project(parent.value.record.Activation, subject)
		return optionalExpression(expression)
	case *expressionFromAdvisory:
		parent := coordinate.advisory.inspectionMember(i)
		expression := parent.project(parent.value.record.Activation, subject)
		return optionalExpression(expression)
	case *expressionFromSuppression:
		parent := coordinate.noticeSuppression.inspectionMember(i)
		return parent.project(parent.value.record.Condition, subject)
	case *expressionFromSignal:
		parent := coordinate.signalPolicy.inspectionMember(i)
		expression := parent.project(parent.value.Activation, subject)
		return optionalExpression(expression)
	case *expressionChild:
		parent := coordinate.parent.inspectionMember(i)
		children := parent.project(parent.value.Children, subject)
		absent := observed(subjectConditionChild, observationAbsent)
		return selectAt(children, coordinate.index, absent)
	default:
		panic("clitest: invalid expression coordinate")
	}
}

func (l ConditionLocator) label() evaluationField {
	if l.coordinate == nil {
		return subjectCondition
	}
	command := l.coordinate.command.label()
	condition := subjectAt(subjectCondition, l.coordinate.index)
	return qualifySubject(command, condition)
}

func (l ConditionLocator) inspectionMember(i cli.Inspection) resolution[policyRecord[cli.ConditionInspection]] {
	subject := l.label()
	command := l.coordinate.command.inspectionRecord(i)
	if command.status != resolutionFound {
		return command.project(policyRecord[cli.ConditionInspection]{}, subject)
	}
	count := len(command.value.Conditions)
	position := selectPolicyIndex(l.coordinate.index, count, subjectCondition)
	position = effectivePosition(position, command.value.ID, i)
	return selectPolicyRecord(command.value.ID, position, subject, command.value.Conditions)
}

func (l ConditionLocator) inspection(i cli.Inspection) resolution[cli.ConditionInspection] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.ConditionInspection]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	r := l.inspectionMember(i)
	return r.project(r.value.record, r.subject)
}

func (l ConditionLocator) schemaMember(s *cli.Schema) resolution[policyRecord[cli.ConditionSchema]] {
	label := l.label()
	command := l.coordinate.command.schemaRecord(s)
	if command.status != resolutionFound {
		return command.project(policyRecord[cli.ConditionSchema]{}, label)
	}
	position := selectPolicyIndex(l.coordinate.index, len(command.value.Conditions), subjectCondition)
	return selectPolicyRecord(command.value.ID, position, label, command.value.Conditions)
}

func (l ConditionLocator) schema(s *cli.Schema) resolution[cli.ConditionSchema] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.ConditionSchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	r := l.schemaMember(s)
	return r.project(r.value.record, r.subject)
}

func (l ConditionLocator) referenceMember(ref cli.Reference) resolution[policyRecord[cli.ConditionSchema]] {
	label := l.label()
	command := l.coordinate.command.referenceRecord(ref)
	if command.status != resolutionFound {
		return command.project(policyRecord[cli.ConditionSchema]{}, label)
	}
	position := selectPolicyIndex(l.coordinate.index, len(command.value.Conditions), subjectCondition)
	return selectPolicyRecord(command.value.ID, position, label, command.value.Conditions)
}

func (l ConditionLocator) reference(ref cli.Reference) resolution[cli.ConditionSchema] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.ConditionSchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	r := l.referenceMember(ref)
	return r.project(r.value.record, r.subject)
}

func (expressionExistence) schemaExpectation()       {}
func (expressionExistence) referenceExpectation()    {}
func (expressionExistence) inspectionExpectation()   {}
func (expressionDestination) schemaExpectation()     {}
func (expressionDestination) referenceExpectation()  {}
func (expressionDestination) inspectionExpectation() {}

func (e expressionExistence) evaluate(r resolution[cli.ConditionExpression]) evaluationResult {
	subject := r.subject
	if e.expected {
		if r.status == resolutionFound {
			return provedResult
		}
		r.subject = subject
		expected := evaluationText("exists")
		return r.declarationFailure(expected)
	}
	switch r.status {
	case resolutionAbsent:
		return provedResult
	case resolutionFound:
		actual := evaluationText("present")
		return disprovedResult(subject, requirementAbsent, actual)
	case resolutionNotProvable:
		return notProvableResult(subject, requirementAbsent, r.detail)
	default:
		actual := evaluationText("invalid or ambiguous locator")
		return disprovedResult(subject, requirementAbsent, actual)
	}
}

// Destination is optional for the composition and command-selection operations.
// Resolve an independent target only when the expression publishes a destination.
func (e expressionDestination) subjectFailure(r resolution[cli.ConditionExpression]) (evaluationResult, bool) {
	name := evaluationText("destination")
	value := e.destination.safeLabel()
	requirement := property(name, value)
	if r.status != resolutionFound {
		outcome := r.declarationFailure(requirement)
		return outcome, true
	}
	if r.value.Destination != 0 {
		return evaluationResult{}, false
	}
	switch r.value.Kind {
	case cli.ConditionExpressionAll, cli.ConditionExpressionAny, cli.ConditionExpressionNot, cli.ConditionExpressionCommandSelected:
		actual := evaluationText("no value destination")
		outcome := disprovedResult(r.subject, requirement, actual)
		return outcome, true
	default:
		actual := evaluationText("expression destination is unavailable")
		outcome := notProvableResult(r.subject, requirement, actual)
		return outcome, true
	}
}

func compareDestination(r resolution[cli.ConditionExpression], expected resolution[cli.ValueID]) evaluationResult {
	subject := r.subject
	name := evaluationText("destination")
	expectedField := property(name, expected.subject)
	if expected.status != resolutionFound {
		expected.subject = subject
		return expected.failure(expectedField)
	}
	if r.value.Destination == expected.value {
		return provedResult
	}
	actual := evaluationText("destination has different value identity")
	return disprovedResult(subject, expectedField, actual)
}

func (e expressionExistence) evaluateSchema(s *cli.Schema) evaluationResult {
	resolved := e.locator.schema(s)
	return e.evaluate(resolved)
}

func (e expressionExistence) evaluateReference(r cli.Reference) evaluationResult {
	resolved := e.locator.reference(r)
	return e.evaluate(resolved)
}

func (e expressionExistence) evaluateInspection(i cli.Inspection) evaluationResult {
	resolved := e.locator.inspection(i)
	return e.evaluate(resolved)
}

func (e expressionExistence) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e expressionDestination) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.locator.schemaMember(s)
	if failure, failed := e.subjectFailure(r); failed {
		return failure
	}
	expected := e.destination.schemaID(s)
	expected.subject = e.destination.safeLabel()
	return compareDestination(r, expected)
}

func (e expressionDestination) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.referenceMember(reference)
	if failure, failed := e.subjectFailure(r); failed {
		return failure
	}
	expected := e.destination.referenceID(reference)
	expected.subject = e.destination.safeLabel()
	return compareDestination(r, expected)
}

func (e expressionDestination) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.locator.inspectionMember(i)
	if failure, failed := e.subjectFailure(r); failed {
		return failure
	}
	expected := e.destination.inspectionID(i)
	expected.subject = e.destination.safeLabel()
	return compareDestination(r, expected)
}

func (commandConditions) schemaExpectation() {}

func (commandConditions) referenceExpectation() {}

func (commandConditions) inspectionExpectation() {}

func (e commandConditions) evaluateSchema(schema *cli.Schema) evaluationResult {
	command := e.command.schemaRecord(schema)
	if command.status != resolutionFound {
		requirement := evaluationText("conditions exactly")
		return command.failure(requirement)
	}
	name := evaluationText("conditions")
	label := qualifySubject(command.subject, name)
	resolve := func(locator ConditionLocator) resolution[policyPosition] {
		r := locator.schemaMember(schema)
		return r.identity(r.value.position)
	}
	return comparePolicyPositions(command.value.ID, len(command.value.Conditions), e.items, label, "conditions", resolve)
}

func (e commandConditions) evaluateReference(reference cli.Reference) evaluationResult {
	command := e.command.referenceRecord(reference)
	if command.status != resolutionFound {
		requirement := evaluationText("conditions exactly")
		return command.failure(requirement)
	}
	name := evaluationText("conditions")
	label := qualifySubject(command.subject, name)
	resolve := func(locator ConditionLocator) resolution[policyPosition] {
		r := locator.referenceMember(reference)
		return r.identity(r.value.position)
	}
	return comparePolicyPositions(command.value.ID, len(command.value.Conditions), e.items, label, "conditions", resolve)
}

func (e commandConditions) evaluateInspection(inspection cli.Inspection) evaluationResult {
	c := e.command.localCollection(inspection, "conditions")
	if failure, failed := c.failure(); failed {
		return failure
	}
	resolve := func(locator ConditionLocator) resolution[policyPosition] {
		r := locator.inspectionMember(inspection)
		return r.identity(r.value.position)
	}
	count := len(c.command.value.Conditions)
	label := c.subject()
	return comparePolicyPositions(c.command.value.ID, count, e.items, label, c.name, resolve)
}

func (e commandConditions) invalid() (evaluationResult, bool) {
	return e.command.collectionFailure("conditions", subjectCondition, e.items)
}

func (conditionEffect) schemaExpectation() {}

func (conditionEffect) referenceExpectation() {}

func (conditionEffect) inspectionExpectation() {}

func (e conditionEffect) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.Effect, r.subject)
	return compareEnum(value, "effect", e.expected)
}

func (e conditionEffect) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.Effect, r.subject)
	return compareEnum(value, "effect", e.expected)
}

func (e conditionEffect) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.Effect, r.subject)
	return compareEnum(value, "effect", e.expected)
}

func (e conditionEffect) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (conditionReachability) schemaExpectation() {}

func (conditionReachability) referenceExpectation() {}

func (conditionReachability) inspectionExpectation() {}

func (e conditionReachability) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.Reachability, r.subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e conditionReachability) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.Reachability, r.subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e conditionReachability) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.Reachability, r.subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e conditionReachability) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (conditionTarget) schemaExpectation() {}

func (conditionTarget) referenceExpectation() {}

func (conditionTarget) inspectionExpectation() {}

func (e conditionTarget) evaluateSchema(schema *cli.Schema) evaluationResult {
	member := e.locator.schemaMember(schema)
	r := member.project(member.value.record, member.subject)

	if r.status != resolutionFound {
		value := evaluationText("valid target declaration")
		requirement := operandRequirement(value, e.expected)
		return r.failure(requirement)
	}
	expected := schemaIdentity(e.expected, schema)
	if expected.status == resolutionFound && expected.value == r.value.Target {
		return provedResult
	}
	value := evaluationText("valid target declaration")
	requirement := operandRequirement(value, e.expected)
	if expected.status != resolutionFound {
		expected.subject = r.subject
		return expected.failure(requirement)
	}
	witness := schemaTargetWitness(r.value.Target, schema)
	return disprovedResult(r.subject, requirement, witness)
}

func (e conditionTarget) evaluateReference(reference cli.Reference) evaluationResult {
	member := e.locator.referenceMember(reference)
	r := member.project(member.value.record, member.subject)

	if r.status != resolutionFound {
		value := evaluationText("valid target declaration")
		requirement := operandRequirement(value, e.expected)
		return r.failure(requirement)
	}
	expected := referenceIdentity(e.expected, reference)
	if expected.status == resolutionFound && expected.value == r.value.Target {
		return provedResult
	}
	value := evaluationText("valid target declaration")
	requirement := operandRequirement(value, e.expected)
	if expected.status != resolutionFound {
		expected.subject = r.subject
		return expected.failure(requirement)
	}
	witness := referenceTargetWitness(r.value.Target, reference)
	return disprovedResult(r.subject, requirement, witness)
}

func (e conditionTarget) evaluateInspection(inspection cli.Inspection) evaluationResult {
	member := e.locator.inspectionMember(inspection)
	r := member.project(member.value.record, member.subject)

	if r.status != resolutionFound {
		value := evaluationText("valid target declaration")
		requirement := operandRequirement(value, e.expected)
		return r.failure(requirement)
	}
	expected := inspectionIdentity(e.expected, inspection)
	if expected.status == resolutionFound && expected.value == r.value.Target {
		return provedResult
	}
	value := evaluationText("valid target declaration")
	requirement := inspectionDeclarationRequirement(value, e.expected, inspection)
	if expected.status != resolutionFound {
		expected.subject = r.subject
		return expected.failure(requirement)
	}
	witness := inspectionDeclarationWitness(r.value.Target, inspection)
	return disprovedResult(r.subject, requirement, witness)
}

func (conditionOutcome) inspectionExpectation() {}

func (e conditionOutcome) evaluateInspection(inspection cli.Inspection) evaluationResult {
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
		expected := evaluationText("redacted expected condition property")
		actual := evaluationText("redacted observed condition property")
		return disprovedResult(subject, expected, actual)
	}
	name := evaluationText("outcome")
	value := r.project(r.value.Outcome, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e conditionOutcome) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (conditionSensitive) inspectionExpectation() {}

func (e conditionSensitive) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	if r.status != resolutionFound {
		return r.failure(requirementSensitive)
	}
	if r.value.Sensitive {
		return provedResult
	}
	actual := evaluationText("sensitive=false")
	return disprovedResult(r.subject, requirementSensitive, actual)
}

func (e conditionSensitive) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e conditionTarget) invalid() (evaluationResult, bool) {
	subject := e.locator.label()
	value := evaluationText("valid target declaration")
	requirement := operandRequirement(value, e.expected)
	missing := observed(subjectCondition, observationInvalidLocator)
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

func (e expressionDestination) invalid() (evaluationResult, bool) {
	subject := e.locator.label()
	name := evaluationText("destination")
	value := e.destination.safeLabel()
	requirement := property(name, value)
	missing := observed(subjectCondition, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, e.locator); invalid {
		return outcome, true
	}
	detail := observed(subjectValue, observationInvalidLocator)
	return operandFailure(subject, requirement, detail, e.destination)
}

func (l ConditionLocator) valid() bool {
	if l.coordinate == nil || l.coordinate.index < 0 {
		return false
	}
	return l.coordinate.command.valid()
}

func (l ConditionLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	subject := l.label()
	detail := observed(subjectCondition, observationInvalidLocator)
	return subject, detail
}

func (l ConditionExpressionLocator) valid() bool {
	switch c := l.coordinate.(type) {
	case *expressionFromDefault:
		return c != nil && c.commandDefault.valid()
	case *expressionFromCondition:
		return c != nil && c.condition.valid()
	case *expressionFromRule:
		return c != nil && c.rule.valid()
	case *expressionFromAdvisory:
		return c != nil && c.advisory.valid()
	case *expressionFromSuppression:
		return c != nil && c.noticeSuppression.valid()
	case *expressionFromSignal:
		return c != nil && c.signalPolicy.valid()
	case *expressionChild:
		return c != nil && c.index >= 0 && c.parent.valid()
	default:
		return false
	}
}

func (l ConditionExpressionLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	detail := observed(subjectCondition, observationInvalidLocator)
	return subjectCondition, detail
}

type conditionExistence struct {
	locator  ConditionLocator
	expected bool
}

func (conditionExistence) schemaExpectation() {}

func (conditionExistence) referenceExpectation() {}

func (conditionExistence) inspectionExpectation() {}

func (e conditionExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	member := e.locator.schemaMember(schema)
	r := member.project(member.value.record, member.subject)

	return r.existence(e.expected)
}

func (e conditionExistence) evaluateReference(reference cli.Reference) evaluationResult {
	member := e.locator.referenceMember(reference)
	r := member.project(member.value.record, member.subject)

	return r.existence(e.expected)
}

func (e conditionExistence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	member := e.locator.inspectionMember(inspection)
	r := member.project(member.value.record, member.subject)

	return r.existence(e.expected)
}

func (e conditionExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.locator, requirement)
}

type expressionKind struct {
	expression ConditionExpressionLocator
	kind       cli.ConditionExpressionKind
}

func (expressionKind) schemaExpectation() {}
func (e expressionKind) evaluateSchema(s *cli.Schema) evaluationResult {
	resolved := e.expression.schema(s)
	return e.evaluate(resolved)
}

func (expressionKind) referenceExpectation() {}
func (e expressionKind) evaluateReference(r cli.Reference) evaluationResult {
	resolved := e.expression.reference(r)
	return e.evaluate(resolved)
}

func (expressionKind) inspectionExpectation() {}
func (e expressionKind) evaluateInspection(i cli.Inspection) evaluationResult {
	resolved := e.expression.inspection(i)
	return e.evaluate(resolved)
}

func (e expressionKind) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e expressionKind) evaluate(r resolution[cli.ConditionExpression]) evaluationResult {
	name := evaluationText("kind")
	if r.status != resolutionFound {
		return r.declarationFailure(name)
	}
	actual := r.value.Kind
	if actual == e.kind {
		return provedResult
	}
	subject := evaluationText("condition expression")
	text := fmt.Sprint(e.kind)
	want := evaluationText(text)
	text = fmt.Sprint(actual)
	seen := evaluationText(text)
	return propertyMismatch(subject, name, want, seen)
}

type expressionPattern struct {
	expression ConditionExpressionLocator
	pattern    string
}

func (expressionPattern) schemaExpectation() {}
func (e expressionPattern) evaluateSchema(s *cli.Schema) evaluationResult {
	resolved := e.expression.schema(s)
	return e.evaluate(resolved)
}

func (expressionPattern) referenceExpectation() {}
func (e expressionPattern) evaluateReference(r cli.Reference) evaluationResult {
	resolved := e.expression.reference(r)
	return e.evaluate(resolved)
}

func (expressionPattern) inspectionExpectation() {}
func (e expressionPattern) evaluateInspection(i cli.Inspection) evaluationResult {
	resolved := e.expression.inspection(i)
	return e.evaluate(resolved)
}

func (e expressionPattern) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e expressionPattern) evaluate(r resolution[cli.ConditionExpression]) evaluationResult {
	name := evaluationText("pattern")
	if r.status != resolutionFound {
		return r.declarationFailure(name)
	}
	actual := r.value.Pattern
	if actual == e.pattern {
		return provedResult
	}
	subject := evaluationText("condition expression")
	want := evaluationText(e.pattern)
	seen := evaluationText(actual)
	return propertyMismatch(subject, name, want, seen)
}

type expressionProducerKinds struct {
	expression ConditionExpressionLocator
	kinds      []cli.ValueProducerKind
}

func (expressionProducerKinds) schemaExpectation() {}
func (e expressionProducerKinds) evaluateSchema(s *cli.Schema) evaluationResult {
	resolved := e.expression.schema(s)
	return e.evaluate(resolved)
}

func (expressionProducerKinds) referenceExpectation() {}
func (e expressionProducerKinds) evaluateReference(r cli.Reference) evaluationResult {
	resolved := e.expression.reference(r)
	return e.evaluate(resolved)
}

func (expressionProducerKinds) inspectionExpectation() {}
func (e expressionProducerKinds) evaluateInspection(i cli.Inspection) evaluationResult {
	resolved := e.expression.inspection(i)
	return e.evaluate(resolved)
}

func (e expressionProducerKinds) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e expressionProducerKinds) evaluate(r resolution[cli.ConditionExpression]) evaluationResult {
	name := evaluationText("producer kinds")
	if r.status != resolutionFound {
		return r.declarationFailure(name)
	}
	subject := evaluationText("condition expression")
	return compareSequence(subject, "producer kinds", e.kinds, r.value.ProducerKinds)
}

type expressionChildCount struct {
	expression ConditionExpressionLocator
	count      int
}

func (expressionChildCount) schemaExpectation() {}
func (e expressionChildCount) evaluateSchema(s *cli.Schema) evaluationResult {
	resolved := e.expression.schema(s)
	return e.evaluate(resolved)
}

func (expressionChildCount) referenceExpectation() {}
func (e expressionChildCount) evaluateReference(r cli.Reference) evaluationResult {
	resolved := e.expression.reference(r)
	return e.evaluate(resolved)
}

func (expressionChildCount) inspectionExpectation() {}
func (e expressionChildCount) evaluateInspection(i cli.Inspection) evaluationResult {
	resolved := e.expression.inspection(i)
	return e.evaluate(resolved)
}

func (e expressionChildCount) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e expressionChildCount) evaluate(r resolution[cli.ConditionExpression]) evaluationResult {
	name := evaluationText("child-count")
	if r.status != resolutionFound {
		return r.declarationFailure(name)
	}
	actual := len(r.value.Children)
	if actual == e.count {
		return provedResult
	}
	subject := evaluationText("condition expression")
	text := strconv.Itoa(e.count)
	want := evaluationText(text)
	text = strconv.Itoa(actual)
	seen := evaluationText(text)
	return propertyMismatch(subject, name, want, seen)
}

type expressionOperandCount struct {
	expression ConditionExpressionLocator
	count      int
}

func (expressionOperandCount) schemaExpectation() {}
func (e expressionOperandCount) evaluateSchema(s *cli.Schema) evaluationResult {
	resolved := e.expression.schema(s)
	return e.evaluate(resolved)
}

func (expressionOperandCount) referenceExpectation() {}
func (e expressionOperandCount) evaluateReference(r cli.Reference) evaluationResult {
	resolved := e.expression.reference(r)
	return e.evaluate(resolved)
}

func (expressionOperandCount) inspectionExpectation() {}
func (e expressionOperandCount) evaluateInspection(i cli.Inspection) evaluationResult {
	resolved := e.expression.inspection(i)
	return e.evaluate(resolved)
}

func (e expressionOperandCount) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e expressionOperandCount) evaluate(r resolution[cli.ConditionExpression]) evaluationResult {
	name := evaluationText("operand-count")
	if r.status != resolutionFound {
		return r.declarationFailure(name)
	}
	actual := len(r.value.Operands)
	if actual == e.count {
		return provedResult
	}
	subject := evaluationText("condition expression")
	text := strconv.Itoa(e.count)
	want := evaluationText(text)
	text = strconv.Itoa(actual)
	seen := evaluationText(text)
	return propertyMismatch(subject, name, want, seen)
}

type expressionSensitive struct {
	expression ConditionExpressionLocator
	sensitive  bool
}

func (expressionSensitive) schemaExpectation() {}
func (e expressionSensitive) evaluateSchema(s *cli.Schema) evaluationResult {
	resolved := e.expression.schema(s)
	return e.evaluate(resolved)
}

func (expressionSensitive) referenceExpectation() {}
func (e expressionSensitive) evaluateReference(r cli.Reference) evaluationResult {
	resolved := e.expression.reference(r)
	return e.evaluate(resolved)
}

func (expressionSensitive) inspectionExpectation() {}
func (e expressionSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	resolved := e.expression.inspection(i)
	return e.evaluate(resolved)
}

func (e expressionSensitive) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e expressionSensitive) evaluate(r resolution[cli.ConditionExpression]) evaluationResult {
	name := requirementSensitive
	if r.status != resolutionFound {
		return r.declarationFailure(name)
	}
	actual := r.value.Sensitive
	if actual == e.sensitive {
		return provedResult
	}
	subject := evaluationText("condition expression")
	want := evaluationBool(e.sensitive)
	seen := evaluationBool(actual)
	return propertyMismatch(subject, name, want, seen)
}
