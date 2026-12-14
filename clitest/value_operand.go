package clitest

import "github.com/abstractionsinc/commandment/cli"

// ValueOperandLocator identifies one public ValueOperand reached through a Rule or Condition
// expression's authoritative operand order. The relationship path is private locator state; the
// public semantic subject is the same ValueOperand in either case. Its zero value is invalid.
type ValueOperandLocator struct {
	_          [0]func()
	coordinate operandCoordinate
}

// Sensitive returns a reusable declaration expectation that checks the located ValueOperand is
// marked sensitive. Expectation failures preserve Commandment redaction boundaries.
func (l ValueOperandLocator) Sensitive() DeclarationExpectation {
	expectation := operandSensitive{
		locator: l,
	}
	return expectation
}

// Literal returns a locator that follows the public literal relationship from the located
// ValueOperand. The operand remains present when this literal relationship is absent.
func (l ValueOperandLocator) Literal() DeclarationValueLiteralLocator {
	state := &literalFromOperand{
		operand: l,
	}
	locator := DeclarationValueLiteralLocator{
		coordinate: state,
	}
	return locator
}

// NoLiteral returns a reusable declaration expectation that checks the located ValueOperand
// remains present but has no canonical detached literal.
func (l ValueOperandLocator) NoLiteral() DeclarationExpectation {
	expectation := operandNoLiteral{
		locator: l,
	}
	return expectation
}

type operandCoordinate interface {
	operandCoordinate()
	valid() bool
	label() evaluationField
}

type operandFromRule struct {
	rule  RuleLocator
	index int
}

func (*operandFromRule) operandCoordinate() {}

func (v *operandFromRule) valid() bool {
	return v != nil && v.index >= 0 && v.rule.valid()
}

func (v *operandFromRule) label() evaluationField {
	subject := v.rule.label()
	operand := subjectAt(subjectValueOperand, v.index)
	return qualifySubject(subject, operand)
}

type operandFromExpression struct {
	expression ConditionExpressionLocator
	index      int
}

func (*operandFromExpression) operandCoordinate() {}

func (v *operandFromExpression) valid() bool {
	return v != nil && v.index >= 0 && v.expression.valid()
}

func (v *operandFromExpression) label() evaluationField {
	subject := v.expression.label()
	operand := subjectAt(subjectValueOperand, v.index)
	return qualifySubject(subject, operand)
}

type operandSensitive struct{ locator ValueOperandLocator }

type operandNoLiteral struct{ locator ValueOperandLocator }

func (l ValueOperandLocator) label() evaluationField {
	if l.coordinate == nil {
		return subjectValueOperand
	}
	return l.coordinate.label()
}

func (l ValueOperandLocator) schema(s *cli.Schema) resolution[cli.ValueOperand] {
	subject := l.label()
	if l.coordinate == nil || !l.coordinate.valid() {
		detail := observed(subjectValueOperand, observationInvalidLocator)
		r := resolution[cli.ValueOperand]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	absent := observed(subjectValueOperand, observationAbsent)
	switch c := l.coordinate.(type) {
	case *operandFromRule:
		parent := c.rule.schemaMember(s)
		operands := parent.project(parent.value.record.Operands, subject)
		return selectAt(operands, c.index, absent)
	case *operandFromExpression:
		parent := c.expression.schemaMember(s)
		operands := parent.project(parent.value.Operands, subject)
		return selectAt(operands, c.index, absent)
	default:
		panic("clitest: invalid admitted operand coordinate")
	}
}

func (l ValueOperandLocator) reference(ref cli.Reference) resolution[cli.ValueOperand] {
	subject := l.label()
	if l.coordinate == nil || !l.coordinate.valid() {
		detail := observed(subjectValueOperand, observationInvalidLocator)
		r := resolution[cli.ValueOperand]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	absent := observed(subjectValueOperand, observationAbsent)
	switch c := l.coordinate.(type) {
	case *operandFromRule:
		parent := c.rule.referenceMember(ref)
		operands := parent.project(parent.value.record.Operands, subject)
		return selectAt(operands, c.index, absent)
	case *operandFromExpression:
		parent := c.expression.referenceMember(ref)
		operands := parent.project(parent.value.Operands, subject)
		return selectAt(operands, c.index, absent)
	default:
		panic("clitest: invalid admitted operand coordinate")
	}
}

func (l ValueOperandLocator) inspection(i cli.Inspection) resolution[cli.ValueOperand] {
	subject := l.label()
	if l.coordinate == nil || !l.coordinate.valid() {
		detail := observed(subjectValueOperand, observationInvalidLocator)
		r := resolution[cli.ValueOperand]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	absent := observed(subjectValueOperand, observationAbsent)
	switch c := l.coordinate.(type) {
	case *operandFromRule:
		parent := c.rule.inspectionMember(i)
		operands := parent.project(parent.value.record.Operands, subject)
		return selectAt(operands, c.index, absent)
	case *operandFromExpression:
		parent := c.expression.inspectionMember(i)
		operands := parent.project(parent.value.Operands, subject)
		return selectAt(operands, c.index, absent)
	default:
		panic("clitest: invalid admitted operand coordinate")
	}
}

func operandLiteral(operand resolution[cli.ValueOperand], subject evaluationField) resolution[cli.ValueLiteral] {
	if operand.status != resolutionFound {
		return operand.project(cli.ValueLiteral{}, subject)
	}
	return resolveOptionalLiteral(subject, operand.value.Literal, subjectValueOperandLiteral)
}

func (operandSensitive) schemaExpectation()     {}
func (operandSensitive) referenceExpectation()  {}
func (operandSensitive) inspectionExpectation() {}
func (operandNoLiteral) schemaExpectation()     {}
func (operandNoLiteral) referenceExpectation()  {}
func (operandNoLiteral) inspectionExpectation() {}

func proveOperandSensitive(operand resolution[cli.ValueOperand]) evaluationResult {
	if operand.status != resolutionFound {
		operand.subject = subjectValueOperand
		return operand.failure(requirementSensitive)
	}
	if operand.value.Sensitive {
		return provedResult
	}
	expected := evaluationBool(true)
	actual := evaluationBool(false)
	return propertyMismatch(subjectValueOperand, requirementSensitive, expected, actual)
}

func (e operandSensitive) evaluateSchema(s *cli.Schema) evaluationResult {
	operand := e.locator.schema(s)
	return proveOperandSensitive(operand)
}

func (e operandSensitive) evaluateReference(ref cli.Reference) evaluationResult {
	operand := e.locator.reference(ref)
	return proveOperandSensitive(operand)
}

func (e operandSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	operand := e.locator.inspection(i)
	return proveOperandSensitive(operand)
}

func (e operandSensitive) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func proveNoOperandLiteral(operand resolution[cli.ValueOperand]) evaluationResult {
	expected := evaluationText("present operand without canonical literal")
	if operand.status != resolutionFound {
		return operand.failure(expected)
	}
	if operand.value.Literal == nil {
		return provedResult
	}
	actual := evaluationText("literal present")
	return disprovedResult(operand.subject, expected, actual)
}

func (e operandNoLiteral) evaluateSchema(s *cli.Schema) evaluationResult {
	operand := e.locator.schema(s)
	return proveNoOperandLiteral(operand)
}

func (e operandNoLiteral) evaluateReference(ref cli.Reference) evaluationResult {
	operand := e.locator.reference(ref)
	return proveNoOperandLiteral(operand)
}

func (e operandNoLiteral) evaluateInspection(i cli.Inspection) evaluationResult {
	operand := e.locator.inspection(i)
	return proveNoOperandLiteral(operand)
}

func (e operandNoLiteral) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}
