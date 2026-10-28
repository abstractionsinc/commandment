package clitest

import "github.com/abstractionsinc/commandment/cli"

// ValueOperandLocator identifies one public ValueOperand reached through a Rule or Condition
// expression's authoritative operand order. The relationship path is private locator state; the
// public semantic subject is the same ValueOperand in either case. Its zero value is invalid.
type ValueOperandLocator struct {
	_     [0]func()
	state *valueOperandLocatorState
}

// Sensitive returns a reusable declaration expectation that checks the located ValueOperand is
// marked sensitive. Expectation failures preserve Commandment redaction boundaries.
func (locator ValueOperandLocator) Sensitive() DeclarationExpectation {
	expectation := valueOperandSensitiveExpectation{
		locator: locator.state,
	}
	return expectation
}

// Literal returns a locator that follows the public literal relationship from the located
// ValueOperand. The operand remains present when this literal relationship is absent.
func (locator ValueOperandLocator) Literal() DeclarationValueLiteralLocator {
	state := &declarationValueLiteralLocatorState{
		mode:    declarationValueLiteralLocatorValueOperand,
		operand: locator.state,
	}
	declarationValueLiteralLocator := DeclarationValueLiteralLocator{
		state: state,
	}
	return declarationValueLiteralLocator
}

// NoLiteral returns a reusable declaration expectation that checks the located ValueOperand
// remains present but has no canonical detached literal.
func (locator ValueOperandLocator) NoLiteral() DeclarationExpectation {
	expectation := valueOperandNoLiteralExpectation{
		locator: locator.Literal().state,
	}
	return expectation
}

type valueOperandLocatorMode uint8

const (
	valueOperandLocatorInvalid valueOperandLocatorMode = iota
	valueOperandLocatorRule
	valueOperandLocatorCondition
)

type valueOperandLocatorState struct {
	mode valueOperandLocatorMode

	rule       *ruleLocatorState
	expression *conditionExpressionLocatorState
	index      int
}

type valueOperandSensitiveExpectation struct{ locator *valueOperandLocatorState }

type valueOperandNoLiteralExpectation struct {
	locator *declarationValueLiteralLocatorState
}

func valueOperandLocatorLabel(state *valueOperandLocatorState) evaluationField {
	if state == nil {
		return semanticSubjectValueOperand
	}
	switch state.mode {
	case valueOperandLocatorRule:
		return qualifySubject(ruleLocatorLabel(state.rule), subjectAt(semanticSubjectValueOperand, state.index))
	case valueOperandLocatorCondition:
		return qualifySubject(conditionExpressionLabel(state.expression), subjectAt(semanticSubjectValueOperand, state.index))
	default:
		return semanticSubjectValueOperand
	}
}

func valueOperandRecord(state *valueOperandLocatorState, status locatorResolutionStatus, detail evaluationField, operands []cli.ValueOperand) locatorResolution[cli.ValueOperand] {
	label := valueOperandLocatorLabel(state)
	if status != locatorResolutionFound {
		resolution := locatorResolution[cli.ValueOperand]{
			status:  status,
			subject: label,
			detail:  detail,
		}
		return resolution
	}
	if state.index < 0 {
		resolution := locatorResolution[cli.ValueOperand]{
			status:  locatorResolutionInvalid,
			subject: label,
			detail:  observed(semanticSubjectValueOperand, observationInvalidLocator),
		}
		return resolution
	}
	if state.index >= len(operands) {
		resolution := locatorResolution[cli.ValueOperand]{
			status:  locatorResolutionAbsent,
			subject: label,
			detail:  observed(semanticSubjectValueOperand, observationAbsent),
		}
		return resolution
	}
	resolution := locatorResolution[cli.ValueOperand]{
		status:  locatorResolutionFound,
		value:   operands[state.index],
		subject: label,
	}
	return resolution
}

func resolveSchemaValueOperandLocator(state *valueOperandLocatorState, schema *cli.Schema) locatorResolution[cli.ValueOperand] {
	if state == nil || state.mode == valueOperandLocatorInvalid {
		return valueOperandRecord(state, locatorResolutionInvalid, observed(semanticSubjectValueOperand, observationInvalidLocator), nil)
	}
	switch state.mode {
	case valueOperandLocatorRule:
		rule := resolveSchemaRuleLocator(state.rule, schema)
		return valueOperandRecord(state, rule.status, rule.detail, rule.value.Operands)
	case valueOperandLocatorCondition:
		expression := resolveSchemaConditionExpressionLocator(state.expression, schema)
		return valueOperandRecord(state, expression.status, expression.detail, expression.value.Operands)
	default:
		return valueOperandRecord(state, locatorResolutionInvalid, observed(semanticSubjectValueOperand, observationInvalidLocator), nil)
	}
}

func resolveReferenceValueOperandLocator(state *valueOperandLocatorState, reference cli.Reference) locatorResolution[cli.ValueOperand] {
	if state == nil || state.mode == valueOperandLocatorInvalid {
		return valueOperandRecord(state, locatorResolutionInvalid, observed(semanticSubjectValueOperand, observationInvalidLocator), nil)
	}
	switch state.mode {
	case valueOperandLocatorRule:
		rule := resolveReferenceRuleLocator(state.rule, reference)
		return valueOperandRecord(state, rule.status, rule.detail, rule.value.Operands)
	case valueOperandLocatorCondition:
		expression := resolveReferenceConditionExpressionLocator(state.expression, reference)
		return valueOperandRecord(state, expression.status, expression.detail, expression.value.Operands)
	default:
		return valueOperandRecord(state, locatorResolutionInvalid, observed(semanticSubjectValueOperand, observationInvalidLocator), nil)
	}
}

func resolveInspectionValueOperandLocator(state *valueOperandLocatorState, inspection cli.Inspection) locatorResolution[cli.ValueOperand] {
	if state == nil || state.mode == valueOperandLocatorInvalid {
		return valueOperandRecord(state, locatorResolutionInvalid, observed(semanticSubjectValueOperand, observationInvalidLocator), nil)
	}
	switch state.mode {
	case valueOperandLocatorRule:
		rule := resolveInspectionRuleLocator(state.rule, inspection)
		return valueOperandRecord(state, rule.status, rule.detail, rule.value.Operands)
	case valueOperandLocatorCondition:
		expression := resolveInspectionConditionExpressionLocator(state.expression, inspection)
		return valueOperandRecord(state, expression.status, expression.detail, expression.value.Operands)
	default:
		return valueOperandRecord(state, locatorResolutionInvalid, observed(semanticSubjectValueOperand, observationInvalidLocator), nil)
	}
}

func resolveValueOperandLiteral(state *declarationValueLiteralLocatorState, operand locatorResolution[cli.ValueOperand]) locatorResolution[cli.ValueLiteral] {
	label := declarationValueLiteralLabel(state)
	if operand.status != locatorResolutionFound {
		resolution := locatorResolution[cli.ValueLiteral]{
			status:  operand.status,
			subject: label,
			detail:  operand.detail,
		}
		return resolution
	}
	return resolveOptionalLiteral(label, operand.value.Literal, semanticSubjectValueOperandLiteral)
}

func (valueOperandSensitiveExpectation) schemaExpectation()     {}
func (valueOperandSensitiveExpectation) referenceExpectation()  {}
func (valueOperandSensitiveExpectation) inspectionExpectation() {}
func (valueOperandNoLiteralExpectation) schemaExpectation()     {}
func (valueOperandNoLiteralExpectation) referenceExpectation()  {}
func (valueOperandNoLiteralExpectation) inspectionExpectation() {}

func (expectation valueOperandSensitiveExpectation) evaluate(operand locatorResolution[cli.ValueOperand]) evaluationResult {
	if operand.status != locatorResolutionFound {
		return expectedRelationFailure(operand.status, semanticSubjectValueOperand, semanticRequirementSensitive, operand.detail)
	}
	return equalFieldResult(semanticSubjectValueOperand, semanticRequirementSensitive, evaluationBool(true), evaluationBool(operand.value.Sensitive), operand.value.Sensitive)
}

func (expectation valueOperandSensitiveExpectation) evaluateSchema(schema *cli.Schema) evaluationResult {
	return expectation.evaluate(resolveSchemaValueOperandLocator(expectation.locator, schema))
}

func (expectation valueOperandSensitiveExpectation) evaluateReference(reference cli.Reference, _ error) evaluationResult {
	return expectation.evaluate(resolveReferenceValueOperandLocator(expectation.locator, reference))
}

func (expectation valueOperandSensitiveExpectation) evaluateInspection(inspection cli.Inspection, _ error) evaluationResult {
	return expectation.evaluate(resolveInspectionValueOperandLocator(expectation.locator, inspection))
}

func (expectation valueOperandNoLiteralExpectation) evaluate(resolution locatorResolution[cli.ValueLiteral], truncated bool) evaluationResult {
	subject := semanticSubjectValueOperand
	expected := evaluationText("literal absent")
	switch resolution.status {
	case locatorResolutionAbsent:
		if truncated {
			return notProvableResult(subject, expected, observed(semanticSubjectInspection, observationTruncated))
		}
		return provedResult()
	case locatorResolutionFound:
		return disprovedResult(subject, expected, evaluationText("literal present"))
	case locatorResolutionNotProvable:
		return notProvableResult(subject, expected, resolution.detail)
	default:
		return disprovedResult(subject, expected, observed(semanticSubjectLocator, observationInvalidLocator))
	}
}

func (expectation valueOperandNoLiteralExpectation) evaluateSchema(schema *cli.Schema) evaluationResult {
	return expectation.evaluate(resolveSchemaDeclarationValueLiteralLocator(expectation.locator, schema), false)
}

func (expectation valueOperandNoLiteralExpectation) evaluateReference(reference cli.Reference, _ error) evaluationResult {
	return expectation.evaluate(resolveReferenceDeclarationValueLiteralLocator(expectation.locator, reference), false)
}

func (expectation valueOperandNoLiteralExpectation) evaluateInspection(inspection cli.Inspection, _ error) evaluationResult {
	return expectation.evaluate(resolveInspectionDeclarationValueLiteralLocator(expectation.locator, inspection), inspection.Truncated)
}
