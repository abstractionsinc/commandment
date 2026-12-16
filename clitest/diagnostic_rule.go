package clitest

import (
	"fmt"
	"strconv"

	"github.com/abstractionsinc/commandment/cli"
)

// DiagnosticRuleOperandLocator identifies one Rule operand carried by a public Diagnostic's
// structured Rule failure. The index is report-local expectation structure, not a new semantic
// identity, and the zero value is invalid.
type DiagnosticRuleOperandLocator struct {
	diagnostic DiagnosticLocator
	index      int
}

// DiagnosticValueLiteralLocator identifies a public literal carried by a Diagnostic Rule
// operand. Text mismatch reporting preserves Commandment sensitivity and redaction boundaries;
// the zero value is invalid.
type DiagnosticValueLiteralLocator struct {
	diagnostic DiagnosticLocator
	operand    int
}

// RuleIdentityPresent returns an outcome expectation that checks the Diagnostic carries a
// nonzero structured Rule identity. The Rule's classification code is not substituted for that
// identity.
func (l DiagnosticLocator) RuleIdentityPresent() OutcomeExpectation {
	e := diagnosticProof[diagnosticRuleIDPresent]{
		diagnostic: l,
	}
	return e
}

// RuleKind returns a reusable outcome expectation that checks the public Rule kind exposed by
// the located Diagnostic.
func (l DiagnosticLocator) RuleKind(expected cli.RuleKind) OutcomeExpectation {
	e := diagnosticRuleKind{
		diagnostic: l,
		kind:       expected,
	}
	return e
}

// RuleOperandCount returns a reusable outcome expectation that checks the Rule operand count
// exposed by the located Diagnostic.
func (l DiagnosticLocator) RuleOperandCount(expected int) OutcomeExpectation {
	e := diagnosticRuleOperandCount{
		diagnostic: l,
		count:      expected,
	}
	return e
}

// RuleOperandAt returns a locator for the rule operand at the supplied public ordered index of
// the located Diagnostic. It does not search for or silently choose a first match.
func (l DiagnosticLocator) RuleOperandAt(index int) DiagnosticRuleOperandLocator {
	locator := DiagnosticRuleOperandLocator{
		diagnostic: l,
		index:      index,
	}
	return locator
}

// Rule refines the Diagnostic coordinate to the exact RuleCode relationship carried by the structured Diagnostic.
func (l DiagnosticLocator) Rule(code cli.RuleCode) DiagnosticLocator {
	if l.coordinate == nil {
		return DiagnosticLocator{}
	}
	l.ruleSet = true
	l.rule = code
	return l
}

// Violation returns an outcome expectation that the located Diagnostic has Rule failure detail with exactly kind as its
// ViolationKind.
func (l DiagnosticLocator) Violation(kind cli.ViolationKind) OutcomeExpectation {
	e := diagnosticViolation{
		diagnostic: l,
		kind:       kind,
	}
	return e
}

// Sensitive returns a reusable outcome expectation that checks the located Diagnostic Rule
// operand is marked sensitive. Expectation failures preserve Commandment redaction boundaries.
func (l DiagnosticRuleOperandLocator) Sensitive() OutcomeExpectation {
	e := diagnosticOperandSensitive{
		operand: l,
	}
	return e
}

// Literal returns a locator that follows the public literal relationship from the located
// Diagnostic Rule operand. The returned locator carries locator coordinates, not observed state.
func (l DiagnosticRuleOperandLocator) Literal() DiagnosticValueLiteralLocator {
	locator := DiagnosticValueLiteralLocator{
		diagnostic: l.diagnostic,
		operand:    l.index,
	}
	return locator
}

// NoLiteral returns a reusable outcome expectation that checks the located Diagnostic Rule
// operand explicitly has no literal.
func (l DiagnosticRuleOperandLocator) NoLiteral() OutcomeExpectation {
	e := diagnosticOperandNoLiteral{
		operand: l,
	}
	return e
}

// Type returns a reusable outcome expectation that checks the public type exposed by the
// located Diagnostic Rule literal.
func (l DiagnosticValueLiteralLocator) Type(expected cli.ValueType) OutcomeExpectation {
	e := diagnosticLiteralType{
		literal: l,
		kind:    expected,
	}
	return e
}

// Text returns an outcome expectation that checks the Diagnostic literal text when safely
// observable. A mismatch reports redacted context instead of revealing sensitive or redacted
// literal material.
func (l DiagnosticValueLiteralLocator) Text(expected string) OutcomeExpectation {
	e := diagnosticLiteralText{
		literal: l,
		text:    expected,
	}
	return e
}

// Sensitive returns a reusable outcome expectation that checks the located Diagnostic Rule
// literal is marked sensitive. Expectation failures preserve Commandment redaction boundaries.
func (l DiagnosticValueLiteralLocator) Sensitive() OutcomeExpectation {
	e := diagnosticLiteralSensitive{
		literal: l,
	}
	return e
}

// Redacted returns a reusable outcome expectation that checks the located Diagnostic Rule
// literal is marked redacted without exposing the protected representation.
func (l DiagnosticValueLiteralLocator) Redacted() OutcomeExpectation {
	e := diagnosticLiteralRedacted{
		literal: l,
	}
	return e
}

func ruleFailure(r resolution[row[cli.Diagnostic]]) resolution[cli.RuleFailure] {
	if r.status != resolutionFound {
		return r.project(cli.RuleFailure{}, r.subject)
	}
	value := r.value.record.Rule
	if value == nil {
		detail := observed(subjectDiagnostic, observationNoRuleFailure)
		result := resolution[cli.RuleFailure]{
			status:  resolutionAbsent,
			subject: r.subject,
			detail:  detail,
		}
		return result
	}
	return r.project(*value, r.subject)
}

type diagnosticRuleIDPresent struct{}

func (diagnosticRuleIDPresent) requirement() evaluationField {
	return evaluationText("nonzero rule identity")
}

func (e diagnosticRuleIDPresent) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := ruleFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	rule := payload.value
	if rule.RuleID != 0 {
		return provedResult
	}
	witness := evaluationText("rule identity is zero")
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticRuleKind struct {
	diagnostic DiagnosticLocator
	kind       cli.RuleKind
}

func (diagnosticRuleKind) inspectionExpectation() {}

func (diagnosticRuleKind) completionExpectation() {}

func (diagnosticRuleKind) diagnosticReportExpectation() {}

func (e diagnosticRuleKind) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticRuleKind) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticRuleKind) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticRuleKind) requirement() evaluationField {
	name := evaluationText("rule kind")
	text := fmt.Sprint(e.kind)
	value := evaluationText(text)
	return comparison(name, value)
}

func (e diagnosticRuleKind) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticRuleKind) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := ruleFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	rule := payload.value
	if rule.RuleKind == e.kind {
		return provedResult
	}
	text := fmt.Sprint(rule.RuleKind)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticRuleOperandCount struct {
	diagnostic DiagnosticLocator
	count      int
}

func (diagnosticRuleOperandCount) inspectionExpectation() {}

func (diagnosticRuleOperandCount) completionExpectation() {}

func (diagnosticRuleOperandCount) diagnosticReportExpectation() {}

func (e diagnosticRuleOperandCount) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticRuleOperandCount) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticRuleOperandCount) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticRuleOperandCount) requirement() evaluationField {
	name := evaluationText("rule operand count")
	text := strconv.Itoa(e.count)
	value := evaluationText(text)
	return comparison(name, value)
}

func (e diagnosticRuleOperandCount) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticRuleOperandCount) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := ruleFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	rule := payload.value
	if len(rule.Operands) == e.count {
		return provedResult
	}
	text := strconv.Itoa(len(rule.Operands))
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticViolation struct {
	diagnostic DiagnosticLocator
	kind       cli.ViolationKind
}

func (diagnosticViolation) inspectionExpectation() {}

func (diagnosticViolation) completionExpectation() {}

func (diagnosticViolation) diagnosticReportExpectation() {}

func (e diagnosticViolation) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticViolation) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticViolation) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticViolation) requirement() evaluationField {
	name := evaluationText("violation")
	text := fmt.Sprint(e.kind)
	value := evaluationText(text)
	return comparison(name, value)
}

func (e diagnosticViolation) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticViolation) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := ruleFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	rule := payload.value
	if rule.ViolationKind == e.kind {
		return provedResult
	}
	text := fmt.Sprint(rule.ViolationKind)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticOperandSensitive struct {
	operand DiagnosticRuleOperandLocator
}

func (diagnosticOperandSensitive) inspectionExpectation() {}

func (diagnosticOperandSensitive) completionExpectation() {}

func (diagnosticOperandSensitive) diagnosticReportExpectation() {}

func (e diagnosticOperandSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.operand.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticOperandSensitive) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.operand.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticOperandSensitive) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.operand.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticOperandSensitive) requirement() evaluationField {
	text := fmt.Sprintf("rule operand %d sensitive", e.operand.index)
	return evaluationText(text)
}

func (e diagnosticOperandSensitive) invalid() (evaluationResult, bool) {
	if e.operand.index < 0 {
		text := fmt.Sprintf("rule operand %d", e.operand.index)
		subject := evaluationText(text)
		expected := evaluationText("nonnegative rule operand index")
		actual := observed(subjectRuleOperand, observationInvalidLocator)
		outcome := disprovedResult(subject, expected, actual)
		return outcome, true
	}
	if subject, detail := e.operand.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticOperandSensitive) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := diagnosticOperandRecord(r, e.operand.index)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	operand := payload.value
	if operand.Sensitive {
		return provedResult
	}
	text := fmt.Sprintf("sensitive=%t", operand.Sensitive)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticOperandNoLiteral struct {
	operand DiagnosticRuleOperandLocator
}

func (diagnosticOperandNoLiteral) inspectionExpectation() {}

func (diagnosticOperandNoLiteral) completionExpectation() {}

func (diagnosticOperandNoLiteral) diagnosticReportExpectation() {}

func (e diagnosticOperandNoLiteral) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.operand.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticOperandNoLiteral) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.operand.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticOperandNoLiteral) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.operand.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticOperandNoLiteral) requirement() evaluationField {
	text := fmt.Sprintf("rule operand %d literal absent", e.operand.index)
	return evaluationText(text)
}

func (e diagnosticOperandNoLiteral) invalid() (evaluationResult, bool) {
	if e.operand.index < 0 {
		text := fmt.Sprintf("rule operand %d", e.operand.index)
		subject := evaluationText(text)
		expected := evaluationText("nonnegative rule operand index")
		actual := observed(subjectRuleOperand, observationInvalidLocator)
		outcome := disprovedResult(subject, expected, actual)
		return outcome, true
	}
	if subject, detail := e.operand.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticOperandNoLiteral) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := diagnosticOperandRecord(r, e.operand.index)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	operand := payload.value
	if operand.Literal == nil {
		return provedResult
	}
	witness := evaluationText("literal is present")
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticLiteralType struct {
	literal DiagnosticValueLiteralLocator
	kind    cli.ValueType
}

func (diagnosticLiteralType) inspectionExpectation() {}

func (diagnosticLiteralType) completionExpectation() {}

func (diagnosticLiteralType) diagnosticReportExpectation() {}

func (e diagnosticLiteralType) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.literal.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticLiteralType) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.literal.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticLiteralType) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.literal.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticLiteralType) requirement() evaluationField {
	expectedType := valueTypeField(e.kind)
	name := evaluationText("type")
	expectedProperty := property(name, expectedType)
	text := fmt.Sprintf("rule operand %d literal", e.literal.operand)
	parent := evaluationText(text)
	expectedLiteral := qualifySubject(parent, expectedProperty)
	return expectedLiteral
}

func (e diagnosticLiteralType) invalid() (evaluationResult, bool) {
	if e.literal.operand < 0 {
		text := fmt.Sprintf("rule operand %d literal", e.literal.operand)
		subject := evaluationText(text)
		expected := evaluationText("nonnegative rule operand literal index")
		actual := observed(subjectRuleOperandLiteral, observationInvalidLocator)
		outcome := disprovedResult(subject, expected, actual)
		return outcome, true
	}
	if subject, detail := e.literal.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticLiteralType) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := diagnosticLiteralRecord(r, e.literal.operand)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	literal := payload.value
	field := valueTypeField(literal.Type)
	name := evaluationText("type")
	observed := property(name, field)
	if literal.Type == e.kind {
		return provedResult
	}
	witness := observed
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticLiteralText struct {
	literal DiagnosticValueLiteralLocator
	text    string
}

func (diagnosticLiteralText) inspectionExpectation() {}

func (diagnosticLiteralText) completionExpectation() {}

func (diagnosticLiteralText) diagnosticReportExpectation() {}

func (e diagnosticLiteralText) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.literal.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticLiteralText) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.literal.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticLiteralText) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.literal.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticLiteralText) requirement() evaluationField {
	text := fmt.Sprintf("rule operand %d literal text", e.literal.operand)
	return evaluationText(text)
}

func (e diagnosticLiteralText) invalid() (evaluationResult, bool) {
	if e.literal.operand < 0 {
		text := fmt.Sprintf("rule operand %d literal", e.literal.operand)
		subject := evaluationText(text)
		expected := evaluationText("nonnegative rule operand literal index")
		actual := observed(subjectRuleOperandLiteral, observationInvalidLocator)
		outcome := disprovedResult(subject, expected, actual)
		return outcome, true
	}
	if subject, detail := e.literal.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticLiteralText) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := diagnosticLiteralRecord(r, e.literal.operand)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	literal := payload.value
	if literal.Sensitive || literal.Redacted {
		witness := evaluationText("text=<redacted>")
		return disprovedResult(r.subject, expected, witness)
	}
	if literal.Text == e.text {
		return provedResult
	}
	name := evaluationText("text")
	value := quotedTextField(literal.Text)
	witness := property(name, value)
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticLiteralSensitive struct {
	literal DiagnosticValueLiteralLocator
}

func (diagnosticLiteralSensitive) inspectionExpectation() {}

func (diagnosticLiteralSensitive) completionExpectation() {}

func (diagnosticLiteralSensitive) diagnosticReportExpectation() {}

func (e diagnosticLiteralSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.literal.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticLiteralSensitive) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.literal.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticLiteralSensitive) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.literal.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticLiteralSensitive) requirement() evaluationField {
	text := fmt.Sprintf("rule operand %d literal sensitive", e.literal.operand)
	return evaluationText(text)
}

func (e diagnosticLiteralSensitive) invalid() (evaluationResult, bool) {
	if e.literal.operand < 0 {
		text := fmt.Sprintf("rule operand %d literal", e.literal.operand)
		subject := evaluationText(text)
		expected := evaluationText("nonnegative rule operand literal index")
		actual := observed(subjectRuleOperandLiteral, observationInvalidLocator)
		outcome := disprovedResult(subject, expected, actual)
		return outcome, true
	}
	if subject, detail := e.literal.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticLiteralSensitive) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := diagnosticLiteralRecord(r, e.literal.operand)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	literal := payload.value
	if literal.Sensitive {
		return provedResult
	}
	text := fmt.Sprintf("sensitive=%t", literal.Sensitive)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticLiteralRedacted struct {
	literal DiagnosticValueLiteralLocator
}

func (diagnosticLiteralRedacted) inspectionExpectation() {}

func (diagnosticLiteralRedacted) completionExpectation() {}

func (diagnosticLiteralRedacted) diagnosticReportExpectation() {}

func (e diagnosticLiteralRedacted) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.literal.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticLiteralRedacted) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.literal.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticLiteralRedacted) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.literal.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticLiteralRedacted) requirement() evaluationField {
	text := fmt.Sprintf("rule operand %d literal redacted", e.literal.operand)
	return evaluationText(text)
}

func (e diagnosticLiteralRedacted) invalid() (evaluationResult, bool) {
	if e.literal.operand < 0 {
		text := fmt.Sprintf("rule operand %d literal", e.literal.operand)
		subject := evaluationText(text)
		expected := evaluationText("nonnegative rule operand literal index")
		actual := observed(subjectRuleOperandLiteral, observationInvalidLocator)
		outcome := disprovedResult(subject, expected, actual)
		return outcome, true
	}
	if subject, detail := e.literal.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticLiteralRedacted) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := diagnosticLiteralRecord(r, e.literal.operand)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	literal := payload.value
	if literal.Redacted {
		return provedResult
	}
	text := fmt.Sprintf("redacted=%t", literal.Redacted)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

func diagnosticOperandRecord(r resolution[row[cli.Diagnostic]], index int) resolution[cli.ValueOperand] {
	if r.status != resolutionFound {
		return r.project(cli.ValueOperand{}, r.subject)
	}
	if index < 0 {
		detail := observed(subjectRuleOperand, observationInvalidLocator)
		result := resolution[cli.ValueOperand]{
			status:  resolutionInvalid,
			subject: r.subject,
			detail:  detail,
		}
		return result
	}
	rule := ruleFailure(r)
	if rule.status != resolutionFound {
		return rule.project(cli.ValueOperand{}, r.subject)
	}
	if index >= len(rule.value.Operands) {
		detail := observed(subjectRuleOperand, observationAbsent)
		result := resolution[cli.ValueOperand]{
			status:  resolutionAbsent,
			subject: r.subject,
			detail:  detail,
		}
		return result
	}
	operand := rule.value.Operands[index]
	return rule.project(operand, r.subject)
}

func diagnosticLiteralRecord(r resolution[row[cli.Diagnostic]], index int) resolution[cli.ValueLiteral] {
	operand := diagnosticOperandRecord(r, index)
	if operand.status != resolutionFound {
		return operand.project(cli.ValueLiteral{}, r.subject)
	}
	literal := operand.value.Literal
	if literal == nil {
		detail := observed(subjectRuleOperandLiteral, observationAbsent)
		result := resolution[cli.ValueLiteral]{
			status:  resolutionAbsent,
			subject: r.subject,
			detail:  detail,
		}
		return result
	}
	return operand.project(*literal, r.subject)
}
