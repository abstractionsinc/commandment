package clitest

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/abstractionsinc/commandment/cli"
)

// DiagnosticInputRejectionLocator identifies the structured input-rejection relationship on a
// public Diagnostic. It carries only the parent Diagnostic coordinate; the zero value is invalid.
type DiagnosticInputRejectionLocator struct{ diagnostic DiagnosticLocator }

// DiagnosticNoticeDeliveryFailureLocator identifies structured Notice-delivery failure detail
// on a public Diagnostic. It preserves the reported delivery index, phase, Notice code, and
// command path without reinterpreting the failed operation; the zero value is invalid.
type DiagnosticNoticeDeliveryFailureLocator struct{ diagnostic DiagnosticLocator }

// DiagnosticSubject is the closed set of semantic subjects that can identify a
// structured diagnostic expectation target.
type DiagnosticSubject interface{ diagnosticSubject() }

// DiagnosticLocator identifies one structured Diagnostic for clitest semantic
// expectation. Its zero value is invalid.
type DiagnosticLocator struct {
	_          [0]func()
	coordinate diagnosticCoordinate

	ruleSet     bool
	rule        cli.RuleCode
	advisorySet bool
	advisory    cli.AdvisoryCode
	subjectSet  bool
	subject     DiagnosticSubject
}

// DiagnosticInputGraphClosed returns a DiagnosticReport expectation that checks every
// Diagnostic, origin, span, repair, edit, and replacement-copy reference closes over the
// report-local Sources, Origins, and Repairs collections.
func DiagnosticInputGraphClosed() DiagnosticReportExpectation {
	return diagnosticInputGraphClosed{}
}

// RepairsExactly returns a DiagnosticReport expectation that checks the report-local Repairs
// collection has exactly the supplied locators in authoritative report order. Exactness requires
// complete diagnostic discovery. The expected locator list is captured as reusable expectation
// configuration, not as repair authority.
func RepairsExactly(expected ...RepairLocator) DiagnosticReportExpectation {
	expected = slices.Clone(expected)
	e := repairsExactly{
		repairs: expected,
	}
	return e
}

// DiagnosticsTruncated checks that structured diagnostics are truncated on an
// applicable Completion or Diagnostics observation.
func DiagnosticsTruncated() DiagnosticTruncationExpectation { return diagnosticsTruncated{} }

// DiagnosticsExactly checks the complete structured Diagnostic collection in
// authoritative Commandment order. Exactness is not inferred from a truncated
// diagnostic domain.
func DiagnosticsExactly(locators ...DiagnosticLocator) OutcomeExpectation {
	locators = slices.Clone(locators)
	expectation := diagnosticsExactly{
		locators: locators,
	}
	return expectation
}

// Diagnostic returns an expected coordinate for the unique structured Diagnostic with code. If multiple diagnostics
// share the code the coordinate is ambiguous; truncation prevents code-only uniqueness or absence from being assumed.
func Diagnostic(code cli.DiagnosticCode) DiagnosticLocator {
	l := DiagnosticLocator{
		coordinate: diagnosticByCode{
			code: code,
		},
	}
	return l
}

// DiagnosticAt returns an expected coordinate for the Diagnostic at index in DiagnosticReport.Diagnostics authoritative
// order.
func DiagnosticAt(index int) DiagnosticLocator {
	l := DiagnosticLocator{
		coordinate: diagnosticAt{
			index: index,
		},
	}
	return l
}

// NoticeDelivery returns a locator that follows the public notice delivery relationship from
// the located Diagnostic. The returned locator carries locator coordinates, not observed state.
func (l DiagnosticLocator) NoticeDelivery() DiagnosticNoticeDeliveryFailureLocator {
	locator := DiagnosticNoticeDeliveryFailureLocator{
		diagnostic: l,
	}
	return locator
}

// Rejection returns a locator that follows the public input-rejection relationship from the
// located Diagnostic. The returned locator carries coordinates, not observed state.
func (l DiagnosticLocator) Rejection() DiagnosticInputRejectionLocator {
	rejection := DiagnosticInputRejectionLocator{
		diagnostic: l,
	}
	return rejection
}

// Code returns a reusable outcome expectation that checks the parser-local rejection code.
func (l DiagnosticInputRejectionLocator) Code(expected cli.InputRejectionCode) OutcomeExpectation {
	e := rejectionCode{
		rejection: l,
		code:      expected,
	}
	return e
}

// ExpectedExactly checks the complete ordered expected-fragment collection. For a sensitive
// Diagnostic the content is deliberately unobservable, so exactness is not provable and failure
// reporting redacts both caller-expected and observed fragment material.
func (l DiagnosticInputRejectionLocator) ExpectedExactly(expected ...string) OutcomeExpectation {
	expected = slices.Clone(expected)
	e := rejectionFragments{
		rejection: l,
		fragments: expected,
	}
	return e
}

// SpansExactly checks the complete ordered public span collection carried by the rejection.
func (l DiagnosticInputRejectionLocator) SpansExactly(expected ...cli.InputSpan) OutcomeExpectation {
	expected = slices.Clone(expected)
	e := rejectionSpans{
		rejection: l,
		spans:     expected,
	}
	return e
}

// DoesNotExist checks that the located Diagnostic has no structured input-rejection relationship.
// It tests absence of the relationship, not absence of the Diagnostic itself.
func (l DiagnosticInputRejectionLocator) DoesNotExist() OutcomeExpectation {
	e := rejectionAbsent{
		rejection: l,
	}
	return e
}

// SpanSource returns an InputSourceLocator for the public source referenced by the located Diagnostic span.
func (l DiagnosticLocator) SpanSource() InputSourceLocator {
	state := &sourceInDiagnostic{
		diagnostic: l,
	}
	result := InputSourceLocator{
		coordinate: state,
	}
	return result
}

// SpanPositioned returns an outcome expectation that the located Diagnostic has a span whose start line and column are
// both positive.
func (l DiagnosticLocator) SpanPositioned() OutcomeExpectation {
	e := diagnosticSpanPositioned{
		diagnostic: l,
	}
	return e
}

// Reason returns an outcome expectation that the located Diagnostic Reason exactly equals reason.
func (l DiagnosticLocator) Reason(reason string) OutcomeExpectation {
	e := diagnosticReason{
		diagnostic: l,
		reason:     reason,
	}
	return e
}

// On refines a Diagnostic coordinate by the structured public subject identity carried by the diagnostic observation.
// It does not derive subject identity from localized or display text.
func (l DiagnosticLocator) On(subject DiagnosticSubject) DiagnosticLocator {
	if l.coordinate == nil {
		return DiagnosticLocator{}
	}
	l.subjectSet = true
	l.subject = subject
	return l
}

// RepairAt returns the repair at index in the located Diagnostic's ordered RepairIndexes relationship, preserving the
// repair identity carried by the same DiagnosticReport.
func (l DiagnosticLocator) RepairAt(index int) RepairLocator {
	state := &repairInDiagnostic{
		diagnostic: l,
		index:      index,
	}
	result := RepairLocator{
		coordinate: state,
	}
	return result
}

// Present returns an outcome expectation that the Diagnostic coordinate resolves in the structured diagnostic report.
func (l DiagnosticLocator) Present() OutcomeExpectation {
	e := diagnosticPresence{
		diagnostic: l,
	}
	return e
}

// Code returns an outcome expectation that the located Diagnostic carries exactly code.
func (l DiagnosticLocator) Code(code cli.DiagnosticCode) OutcomeExpectation {
	property := diagnosticCode{
		code: code,
	}
	e := diagnosticProof[diagnosticCode]{
		diagnostic: l,
		property:   property,
	}
	return e
}

// Absent returns an outcome expectation that the Diagnostic coordinate is absent from a complete DiagnosticReport. A
// truncated report cannot establish absence, and a code-only match in a truncated report cannot establish uniqueness.
func (l DiagnosticLocator) Absent() OutcomeExpectation {
	e := diagnosticAbsent{
		diagnostic: l,
	}
	return e
}

// Advisory refines the Diagnostic coordinate to the exact AdvisoryCode relationship carried by the structured
// Diagnostic.
func (l DiagnosticLocator) Advisory(code cli.AdvisoryCode) DiagnosticLocator {
	if l.coordinate == nil {
		return DiagnosticLocator{}
	}
	l.advisorySet = true
	l.advisory = code
	return l
}

// ProducerKind returns an outcome expectation that the located Diagnostic carries exactly the expected producer kind.
func (l DiagnosticLocator) ProducerKind(source cli.ValueProducerKind) OutcomeExpectation {
	e := diagnosticProducerKind{
		diagnostic: l,
		kind:       source,
	}
	return e
}

// Tier returns an outcome expectation that the located Diagnostic carries exactly tier as its resolution tier.
func (l DiagnosticLocator) Tier(tier cli.ResolutionTier) OutcomeExpectation {
	e := diagnosticTier{
		diagnostic: l,
		tier:       tier,
	}
	return e
}

// Disposition returns an outcome expectation that the located Diagnostic carries exactly disposition as its
// value-candidate disposition.
func (l DiagnosticLocator) Disposition(disposition cli.ValueCandidateDisposition) OutcomeExpectation {
	e := diagnosticDisposition{
		diagnostic:  l,
		disposition: disposition,
	}
	return e
}

// ExitCode returns an outcome expectation that the located Diagnostic carries exactly code as its structured exit-code
// fact.
func (l DiagnosticLocator) ExitCode(code int) OutcomeExpectation {
	e := diagnosticExitCode{
		diagnostic: l,
		code:       code,
	}
	return e
}

// Sensitive returns an outcome expectation that the structured Diagnostic is marked sensitive. Sensitivity remains a
// semantic fact of the Diagnostic; it is not inferred from message text.
func (l DiagnosticLocator) Sensitive() OutcomeExpectation {
	e := diagnosticSensitive{
		diagnostic: l,
	}
	return e
}

// InputRedacted returns an outcome expectation that the Diagnostic explicitly marks its input as redacted. It checks
// the structured redaction fact without attempting to reconstruct protected input.
func (l DiagnosticLocator) InputRedacted() OutcomeExpectation {
	e := diagnosticInputRedacted{
		diagnostic: l,
	}
	return e
}

// InputSource returns an outcome expectation that the Diagnostic's InputSource identity equals the structured input
// source selected by source in the same diagnostic report.
func (l DiagnosticLocator) InputSource(source InputSourceLocator) OutcomeExpectation {
	value := diagnosticInputSource{
		diagnostic: l,
		source:     source,
	}
	return value
}

// Span returns an outcome expectation that the Diagnostic carries a span and that it exactly equals span.
func (l DiagnosticLocator) Span(span cli.InputSpan) OutcomeExpectation {
	e := diagnosticSpan{
		diagnostic: l,
		span:       span,
	}
	return e
}

// ProviderOutput returns an outcome expectation that the Diagnostic carries exactly output as its structured
// command-provider output locator. Sensitive or redacted provider-output mismatches do not expose protected details.
func (l DiagnosticLocator) ProviderOutput(output cli.CommandProviderOutputLocator) OutcomeExpectation {
	e := diagnosticProviderOutput{
		diagnostic: l,
		output:     output,
	}
	return e
}

// OriginsExactly returns an outcome expectation that the Diagnostic's origin identities exactly equal origins in
// authoritative order. Expected origins are resolved only within the same diagnostic report.
func (l DiagnosticLocator) OriginsExactly(origins ...InputOriginLocator) OutcomeExpectation {
	origins = slices.Clone(origins)
	expectation := diagnosticOrigins{
		diagnostic: l,
		origins:    origins,
	}
	return expectation
}

// ReplacedBy returns an outcome expectation that the Diagnostic's structured Replacement.Target equals the expected
// declaration identity. Inspection resolves relative locators in its declaration catalog. Detached Diagnostic reports
// and Completion require an exact identity carried by replacement.
func (l DiagnosticLocator) ReplacedBy(replacement DeclarationIdentityLocator) OutcomeExpectation {
	value := diagnosticReplacement{
		diagnostic:  l,
		replacement: replacement,
	}
	return value
}

// RepairCount returns an outcome expectation that the Diagnostic carries exactly count repair relationships.
func (l DiagnosticLocator) RepairCount(count int) OutcomeExpectation {
	e := diagnosticRepairCount{
		diagnostic: l,
		count:      count,
	}
	return e
}

// NoticeDeliveryFailure returns an outcome expectation that the Diagnostic carries structured NoticeDelivery failure
// detail equal to failure, including exact CommandPath order.
func (l DiagnosticLocator) NoticeDeliveryFailure(failure cli.NoticeDeliveryFailure) OutcomeExpectation {
	failure.CommandPath = slices.Clone(failure.CommandPath)
	e := exactDelivery{
		diagnostic: l,
		failure:    failure,
	}
	return e
}

// Index returns a reusable outcome expectation that checks the public index exposed by the
// located Notice-delivery failure.
func (l DiagnosticNoticeDeliveryFailureLocator) Index(expected int) OutcomeExpectation {
	e := deliveryIndex{
		delivery: l,
		index:    expected,
	}
	return e
}

// Phase returns a reusable outcome expectation that checks the public phase exposed by the
// located Notice-delivery failure.
func (l DiagnosticNoticeDeliveryFailureLocator) Phase(expected cli.NoticePhase) OutcomeExpectation {
	e := deliveryPhase{
		delivery: l,
		phase:    expected,
	}
	return e
}

// Code returns a reusable outcome expectation that checks the public Notice code exposed by the
// located Notice-delivery failure.
func (l DiagnosticNoticeDeliveryFailureLocator) Code(expected cli.NoticeCode) OutcomeExpectation {
	e := deliveryCode{
		delivery: l,
		code:     expected,
	}
	return e
}

// CommandPathExactly returns a reusable outcome expectation that checks the complete command
// path exactly in authoritative public order.
func (l DiagnosticNoticeDeliveryFailureLocator) CommandPathExactly(expected ...string) OutcomeExpectation {
	expected = slices.Clone(expected)
	e := deliveryPath{
		delivery: l,
		path:     expected,
	}
	return e
}

type rejectionCode struct {
	rejection DiagnosticInputRejectionLocator
	code      cli.InputRejectionCode
}

func (rejectionCode) inspectionExpectation() {}

func (rejectionCode) completionExpectation() {}

func (rejectionCode) diagnosticReportExpectation() {}

func (e rejectionCode) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.rejection.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e rejectionCode) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.rejection.diagnostic.report(report)
	return e.evaluate(r)
}

func (e rejectionCode) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.rejection.diagnostic.report(report)
	return e.evaluate(r)
}

func (e rejectionCode) invalid() (evaluationResult, bool) {
	if subject, detail := e.rejection.diagnostic.invalid(); detail != nil {
		expected := evaluationText("diagnostic input-rejection property")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e rejectionCode) requirement() evaluationField {
	name := evaluationText("code")
	value := evaluationText(string(e.code))
	return comparison(name, value)
}

func (e rejectionCode) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	name := evaluationText("rejection")
	r.subject = qualifySubject(r.subject, name)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	d := r.value.record
	subject := r.subject
	if d.Rejection == nil {
		expected := e.requirement()
		actual := evaluationText("rejection is absent")
		return disprovedResult(subject, expected, actual)
	}
	if d.Rejection.Code == e.code {
		return provedResult
	}
	expected := e.requirement()
	code := evaluationText(string(d.Rejection.Code))
	name = evaluationText("code")
	actual := comparison(name, code)
	return disprovedResult(subject, expected, actual)
}

type rejectionFragments struct {
	rejection DiagnosticInputRejectionLocator
	fragments []string
}

func (rejectionFragments) inspectionExpectation() {}

func (rejectionFragments) completionExpectation() {}

func (rejectionFragments) diagnosticReportExpectation() {}

func (e rejectionFragments) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.rejection.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e rejectionFragments) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.rejection.diagnostic.report(report)
	return e.evaluate(r)
}

func (e rejectionFragments) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.rejection.diagnostic.report(report)
	return e.evaluate(r)
}

func (e rejectionFragments) invalid() (evaluationResult, bool) {
	if subject, detail := e.rejection.diagnostic.invalid(); detail != nil {
		expected := evaluationText("diagnostic input-rejection property")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e rejectionFragments) requirement() evaluationField {
	field := stringsField(e.fragments)
	name := evaluationText("expected fragments")
	return property(name, field)
}

func (e rejectionFragments) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	name := evaluationText("rejection")
	r.subject = qualifySubject(r.subject, name)
	if r.status != resolutionFound {
		expected := evaluationText("requested rejection fragments (identity not disclosed)")
		return r.failure(expected)
	}
	d := r.value.record
	subject := r.subject
	if d.Rejection == nil {
		expected := e.requirement()
		if d.Sensitive {
			expected = evaluationText("expected fragments = <redacted>")
		}
		actual := evaluationText("rejection is absent")
		return disprovedResult(subject, expected, actual)
	}
	if d.Sensitive {
		want := evaluationText("expected fragments = <redacted>")
		actual := evaluationText("observed expected fragments = <redacted>")
		return notProvableResult(subject, want, actual)
	}
	if slices.Equal(d.Rejection.Expected, e.fragments) {
		return provedResult
	}
	observedFragments := stringsField(d.Rejection.Expected)
	expected := e.requirement()
	name = evaluationText("expected fragments")
	actual := property(name, observedFragments)
	return disprovedResult(subject, expected, actual)
}

type rejectionSpans struct {
	rejection DiagnosticInputRejectionLocator
	spans     []cli.InputSpan
}

func (rejectionSpans) inspectionExpectation() {}

func (rejectionSpans) completionExpectation() {}

func (rejectionSpans) diagnosticReportExpectation() {}

func (e rejectionSpans) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.rejection.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e rejectionSpans) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.rejection.diagnostic.report(report)
	return e.evaluate(r)
}

func (e rejectionSpans) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.rejection.diagnostic.report(report)
	return e.evaluate(r)
}

func (e rejectionSpans) invalid() (evaluationResult, bool) {
	if subject, detail := e.rejection.diagnostic.invalid(); detail != nil {
		expected := evaluationText("diagnostic input-rejection property")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (rejectionSpans) requirement() evaluationField {
	return evaluationText("exact ordered rejection spans")
}

func (e rejectionSpans) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	name := evaluationText("rejection")
	r.subject = qualifySubject(r.subject, name)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	d := r.value.record
	subject := r.subject
	if d.Rejection == nil {
		expected := e.requirement()
		actual := evaluationText("rejection is absent")
		return disprovedResult(subject, expected, actual)
	}
	spans := d.Rejection.Spans
	if slices.Equal(spans, e.spans) {
		return provedResult
	}
	if len(spans) != len(e.spans) {
		expectedCount := cardinalityField{
			name:  "expected rejection spans",
			count: len(e.spans),
		}
		observedCount := cardinalityField{
			name:  "observed rejection spans",
			count: len(spans),
		}
		return disprovedResult(subject, expectedCount, observedCount)
	}
	for index, expectedSpan := range e.spans {
		observedSpan := spans[index]
		if expectedSpan == observedSpan {
			continue
		}
		noun := evaluationText("rejection span")
		spanSubject := subjectAt(noun, index)
		if expectedSpan.Source != observedSpan.Source {
			want := evaluationText("expected input source identity")
			actual := evaluationText("different input source identity")
			return disprovedResult(spanSubject, want, actual)
		}
		expectedField := inputSpanField(expectedSpan)
		observedField := inputSpanField(observedSpan)
		return disprovedResult(spanSubject, expectedField, observedField)
	}
	panic("clitest: unequal rejection spans have no differing element")
}

type rejectionAbsent struct {
	rejection DiagnosticInputRejectionLocator
}

func (rejectionAbsent) inspectionExpectation() {}

func (rejectionAbsent) completionExpectation() {}

func (rejectionAbsent) diagnosticReportExpectation() {}

func (e rejectionAbsent) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.rejection.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e rejectionAbsent) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.rejection.diagnostic.report(report)
	return e.evaluate(r)
}

func (e rejectionAbsent) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.rejection.diagnostic.report(report)
	return e.evaluate(r)
}

func (e rejectionAbsent) invalid() (evaluationResult, bool) {
	if subject, detail := e.rejection.diagnostic.invalid(); detail != nil {
		expected := evaluationText("diagnostic input-rejection property")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (rejectionAbsent) requirement() evaluationField {
	return requirementAbsent
}

func (e rejectionAbsent) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	name := evaluationText("rejection")
	r.subject = qualifySubject(r.subject, name)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	d := r.value.record
	subject := r.subject
	if d.Rejection == nil {
		return provedResult
	}
	actual := evaluationText("present")
	return disprovedResult(subject, requirementAbsent, actual)
}

type diagnosticInputGraphClosed struct{}

type repairsExactly struct {
	repairs []RepairLocator
}

func deliveryFailure(r resolution[row[cli.Diagnostic]]) resolution[cli.NoticeDeliveryFailure] {
	if r.status != resolutionFound {
		return r.project(cli.NoticeDeliveryFailure{}, r.subject)
	}
	value := r.value.record.NoticeDelivery
	if value == nil {
		result := resolution[cli.NoticeDeliveryFailure]{
			status:  resolutionAbsent,
			subject: r.subject,
			detail:  evaluationText("notice-delivery failure is absent"),
		}
		return result
	}
	return r.project(*value, r.subject)
}

// A single admitted diagnostic supports the same three artifact lookups.
// Properties with independent authored operands require separate admission.
type diagnosticProperty interface {
	diagnosticRuleIDPresent | diagnosticCode
	requirement() evaluationField
	evaluate(resolution[row[cli.Diagnostic]]) evaluationResult
}

type diagnosticProof[P diagnosticProperty] struct {
	property   P
	diagnostic DiagnosticLocator
}

func (diagnosticProof[P]) inspectionExpectation() {}

func (diagnosticProof[P]) completionExpectation() {}

func (diagnosticProof[P]) diagnosticReportExpectation() {}

func (e diagnosticProof[P]) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.property.evaluate(r)
}

func (e diagnosticProof[P]) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.property.evaluate(r)
}

func (e diagnosticProof[P]) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.property.evaluate(r)
}

func (e diagnosticProof[P]) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		expected := e.property.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

type diagnosticSpanPositioned struct {
	diagnostic DiagnosticLocator
}

func (diagnosticSpanPositioned) inspectionExpectation() {}

func (diagnosticSpanPositioned) completionExpectation() {}

func (diagnosticSpanPositioned) diagnosticReportExpectation() {}

func (e diagnosticSpanPositioned) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticSpanPositioned) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticSpanPositioned) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (diagnosticSpanPositioned) requirement() evaluationField {
	return evaluationText("positioned span")
}

func (e diagnosticSpanPositioned) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticSpanPositioned) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	diagnostic := r.value.record
	if diagnostic.Span == nil {
		witness := observed(subjectDiagnosticSpan, observationAbsent)
		return disprovedResult(r.subject, expected, witness)
	}
	if diagnostic.Span.Start.Line > 0 && diagnostic.Span.Start.Column > 0 {
		return provedResult
	}
	witness := evaluationText("diagnostic span has no positive line/column position")
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticCode struct {
	code cli.DiagnosticCode
}

func (e diagnosticCode) requirement() evaluationField {
	name := evaluationText("code")
	text := fmt.Sprint(e.code)
	code := evaluationText(text)
	return comparison(name, code)
}

func (e diagnosticCode) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	if r.status == resolutionFound && r.value.record.Code == e.code {
		return provedResult
	}
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	text := fmt.Sprint(r.value.record.Code)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticProducerKind struct {
	diagnostic DiagnosticLocator
	kind       cli.ValueProducerKind
}

func (diagnosticProducerKind) inspectionExpectation() {}

func (diagnosticProducerKind) completionExpectation() {}

func (diagnosticProducerKind) diagnosticReportExpectation() {}

func (e diagnosticProducerKind) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticProducerKind) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticProducerKind) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticProducerKind) requirement() evaluationField {
	kind := producerKindLabel(e.kind)
	return evaluationText("producer kind = " + kind)
}

func (e diagnosticProducerKind) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticProducerKind) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	diagnostic := r.value.record
	if diagnostic.ProducerKind == e.kind {
		return provedResult
	}
	kind := producerKindLabel(diagnostic.ProducerKind)
	witness := evaluationText(kind)
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticTier struct {
	diagnostic DiagnosticLocator
	tier       cli.ResolutionTier
}

func (diagnosticTier) inspectionExpectation() {}

func (diagnosticTier) completionExpectation() {}

func (diagnosticTier) diagnosticReportExpectation() {}

func (e diagnosticTier) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticTier) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticTier) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticTier) requirement() evaluationField {
	name := evaluationText("tier")
	text := fmt.Sprint(e.tier)
	value := evaluationText(text)
	return comparison(name, value)
}

func (e diagnosticTier) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticTier) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	diagnostic := r.value.record
	if diagnostic.Tier == e.tier {
		return provedResult
	}
	text := fmt.Sprint(diagnostic.Tier)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticDisposition struct {
	diagnostic  DiagnosticLocator
	disposition cli.ValueCandidateDisposition
}

func (diagnosticDisposition) inspectionExpectation() {}

func (diagnosticDisposition) completionExpectation() {}

func (diagnosticDisposition) diagnosticReportExpectation() {}

func (e diagnosticDisposition) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticDisposition) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticDisposition) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticDisposition) requirement() evaluationField {
	name := evaluationText("disposition")
	text := fmt.Sprint(e.disposition)
	value := evaluationText(text)
	return comparison(name, value)
}

func (e diagnosticDisposition) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticDisposition) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	diagnostic := r.value.record
	if diagnostic.Disposition == e.disposition {
		return provedResult
	}
	text := fmt.Sprint(diagnostic.Disposition)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticExitCode struct {
	diagnostic DiagnosticLocator
	code       int
}

func (diagnosticExitCode) inspectionExpectation() {}

func (diagnosticExitCode) completionExpectation() {}

func (diagnosticExitCode) diagnosticReportExpectation() {}

func (e diagnosticExitCode) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticExitCode) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticExitCode) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticExitCode) requirement() evaluationField {
	name := evaluationText("exit code")
	text := strconv.Itoa(e.code)
	value := evaluationText(text)
	return comparison(name, value)
}

func (e diagnosticExitCode) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticExitCode) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	diagnostic := r.value.record
	if diagnostic.ExitCode == e.code {
		return provedResult
	}
	text := strconv.Itoa(diagnostic.ExitCode)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticSensitive struct {
	diagnostic DiagnosticLocator
}

func (diagnosticSensitive) inspectionExpectation() {}

func (diagnosticSensitive) completionExpectation() {}

func (diagnosticSensitive) diagnosticReportExpectation() {}

func (e diagnosticSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticSensitive) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticSensitive) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (diagnosticSensitive) requirement() evaluationField {
	value := evaluationText("true")
	return comparison(requirementSensitive, value)
}

func (e diagnosticSensitive) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticSensitive) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	diagnostic := r.value.record
	if diagnostic.Sensitive {
		return provedResult
	}
	text := strconv.FormatBool(diagnostic.Sensitive)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticInputRedacted struct {
	diagnostic DiagnosticLocator
}

func (diagnosticInputRedacted) inspectionExpectation() {}

func (diagnosticInputRedacted) completionExpectation() {}

func (diagnosticInputRedacted) diagnosticReportExpectation() {}

func (e diagnosticInputRedacted) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticInputRedacted) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticInputRedacted) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (diagnosticInputRedacted) requirement() evaluationField {
	name := evaluationText("input redacted")
	value := evaluationText("true")
	return comparison(name, value)
}

func (e diagnosticInputRedacted) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticInputRedacted) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	diagnostic := r.value.record
	if diagnostic.InputRedacted {
		return provedResult
	}
	text := strconv.FormatBool(diagnostic.InputRedacted)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticSpan struct {
	diagnostic DiagnosticLocator
	span       cli.InputSpan
}

func (diagnosticSpan) inspectionExpectation() {}

func (diagnosticSpan) completionExpectation() {}

func (diagnosticSpan) diagnosticReportExpectation() {}

func (e diagnosticSpan) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticSpan) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticSpan) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticSpan) requirement() evaluationField {
	expectedSpan := inputSpanField(e.span)
	name := evaluationText("span")
	expected := property(name, expectedSpan)
	return expected
}

func (e diagnosticSpan) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticSpan) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	diagnostic := r.value.record
	if diagnostic.Span == nil {
		witness := observed(subjectDiagnosticSpan, observationAbsent)
		return disprovedResult(r.subject, expected, witness)
	}
	if *diagnostic.Span == e.span {
		return provedResult
	}
	text := fmt.Sprint(*diagnostic.Span)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticProviderOutput struct {
	diagnostic DiagnosticLocator
	output     cli.CommandProviderOutputLocator
}

func (diagnosticProviderOutput) inspectionExpectation() {}

func (diagnosticProviderOutput) completionExpectation() {}

func (diagnosticProviderOutput) diagnosticReportExpectation() {}

func (e diagnosticProviderOutput) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticProviderOutput) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticProviderOutput) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (diagnosticProviderOutput) requirement() evaluationField {
	return evaluationText("diagnostic provider output")
}

func (e diagnosticProviderOutput) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticProviderOutput) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	diagnostic := r.value.record
	if diagnostic.ProviderOutput != nil && *diagnostic.ProviderOutput == e.output {
		return provedResult
	}
	redacted := diagnostic.Sensitive || (diagnostic.ProviderOutput != nil && diagnostic.ProviderOutput.Redacted)
	detail := evaluationText("provider output differs")
	witness := redactedOutcomeField(redacted, detail)
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticRepairCount struct {
	diagnostic DiagnosticLocator
	count      int
}

func (diagnosticRepairCount) inspectionExpectation() {}

func (diagnosticRepairCount) completionExpectation() {}

func (diagnosticRepairCount) diagnosticReportExpectation() {}

func (e diagnosticRepairCount) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticRepairCount) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticRepairCount) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticRepairCount) requirement() evaluationField {
	name := evaluationText("repair count")
	text := strconv.Itoa(e.count)
	value := evaluationText(text)
	return comparison(name, value)
}

func (e diagnosticRepairCount) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticRepairCount) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	diagnostic := r.value.record
	if len(diagnostic.RepairIndexes) == e.count {
		return provedResult
	}
	text := strconv.Itoa(len(diagnostic.RepairIndexes))
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type exactDelivery struct {
	diagnostic DiagnosticLocator
	failure    cli.NoticeDeliveryFailure
}

func (exactDelivery) inspectionExpectation() {}

func (exactDelivery) completionExpectation() {}

func (exactDelivery) diagnosticReportExpectation() {}

func (e exactDelivery) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e exactDelivery) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e exactDelivery) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (exactDelivery) requirement() evaluationField {
	return evaluationText("exact Notice delivery failure")
}

func (e exactDelivery) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e exactDelivery) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	diagnostic := r.value.record
	if diagnostic.NoticeDelivery == nil {
		witness := observed(subjectStructuredFailureDetail, observationAbsent)
		return disprovedResult(r.subject, expected, witness)
	}
	actual := *diagnostic.NoticeDelivery
	if actual.Index == e.failure.Index && actual.Phase == e.failure.Phase && actual.Code == e.failure.Code {
		matches := slices.Equal(actual.CommandPath, e.failure.CommandPath)
		if matches {
			return provedResult
		}
	}
	witness := observed(subjectStructuredFailureDetail, observationDifferent)
	return disprovedResult(r.subject, expected, witness)
}

type deliveryIndex struct {
	delivery DiagnosticNoticeDeliveryFailureLocator
	index    int
}

func (deliveryIndex) inspectionExpectation() {}

func (deliveryIndex) completionExpectation() {}

func (deliveryIndex) diagnosticReportExpectation() {}

func (e deliveryIndex) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.delivery.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e deliveryIndex) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.delivery.diagnostic.report(report)
	return e.evaluate(r)
}

func (e deliveryIndex) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.delivery.diagnostic.report(report)
	return e.evaluate(r)
}

func (e deliveryIndex) requirement() evaluationField {
	text := fmt.Sprintf("notice index=%d", e.index)
	return evaluationText(text)
}

func (e deliveryIndex) invalid() (evaluationResult, bool) {
	if subject, detail := e.delivery.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e deliveryIndex) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := deliveryFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	notice := payload.value
	if notice.Index == e.index {
		return provedResult
	}
	text := fmt.Sprintf("index=%d", notice.Index)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type deliveryPhase struct {
	delivery DiagnosticNoticeDeliveryFailureLocator
	phase    cli.NoticePhase
}

func (deliveryPhase) inspectionExpectation() {}

func (deliveryPhase) completionExpectation() {}

func (deliveryPhase) diagnosticReportExpectation() {}

func (e deliveryPhase) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.delivery.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e deliveryPhase) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.delivery.diagnostic.report(report)
	return e.evaluate(r)
}

func (e deliveryPhase) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.delivery.diagnostic.report(report)
	return e.evaluate(r)
}

func (e deliveryPhase) requirement() evaluationField {
	text := fmt.Sprintf("notice phase=%v", e.phase)
	return evaluationText(text)
}

func (e deliveryPhase) invalid() (evaluationResult, bool) {
	if subject, detail := e.delivery.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e deliveryPhase) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := deliveryFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	notice := payload.value
	if notice.Phase == e.phase {
		return provedResult
	}
	text := fmt.Sprintf("phase=%v", notice.Phase)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type deliveryCode struct {
	delivery DiagnosticNoticeDeliveryFailureLocator
	code     cli.NoticeCode
}

func (deliveryCode) inspectionExpectation() {}

func (deliveryCode) completionExpectation() {}

func (deliveryCode) diagnosticReportExpectation() {}

func (e deliveryCode) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.delivery.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e deliveryCode) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.delivery.diagnostic.report(report)
	return e.evaluate(r)
}

func (e deliveryCode) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.delivery.diagnostic.report(report)
	return e.evaluate(r)
}

func (e deliveryCode) requirement() evaluationField {
	name := evaluationText("notice code")
	value := quotedTextField(string(e.code))
	return property(name, value)
}

func (e deliveryCode) invalid() (evaluationResult, bool) {
	if subject, detail := e.delivery.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e deliveryCode) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := deliveryFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	notice := payload.value
	if notice.Code == e.code {
		return provedResult
	}
	name := evaluationText("code")
	value := quotedTextField(string(notice.Code))
	witness := property(name, value)
	return disprovedResult(r.subject, expected, witness)
}

type deliveryPath struct {
	delivery DiagnosticNoticeDeliveryFailureLocator
	path     []string
}

func (deliveryPath) inspectionExpectation() {}

func (deliveryPath) completionExpectation() {}

func (deliveryPath) diagnosticReportExpectation() {}

func (e deliveryPath) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.delivery.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e deliveryPath) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.delivery.diagnostic.report(report)
	return e.evaluate(r)
}

func (e deliveryPath) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.delivery.diagnostic.report(report)
	return e.evaluate(r)
}

func (e deliveryPath) requirement() evaluationField {
	expectedPath := stringsField(e.path)
	name := evaluationText("notice command-path")
	return property(name, expectedPath)
}

func (e deliveryPath) invalid() (evaluationResult, bool) {
	if subject, detail := e.delivery.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e deliveryPath) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := deliveryFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	notice := payload.value
	field := stringsField(notice.CommandPath)
	name := evaluationText("command-path")
	observed := property(name, field)
	if slices.Equal(notice.CommandPath, e.path) {
		return provedResult
	}
	witness := observed
	return disprovedResult(r.subject, expected, witness)
}

type diagnosticReason struct {
	diagnostic DiagnosticLocator
	reason     string
}

func (diagnosticReason) inspectionExpectation() {}

func (diagnosticReason) completionExpectation() {}

func (diagnosticReason) diagnosticReportExpectation() {}

func (e diagnosticReason) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticReason) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticReason) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticReason) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		r := resolution[row[cli.Diagnostic]]{
			status:  resolutionInvalid,
			subject: subject,
			detail:  detail,
		}
		outcome := e.evaluate(r)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticReason) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	requirement := evaluationText("requested diagnostic reason")
	if r.status != resolutionFound {
		return r.failure(requirement)
	}
	d := r.value.record
	if d.Sensitive {
		actual := evaluationText("protected diagnostic reason")
		return notProvableResult(r.subject, requirement, actual)
	}
	if d.Reason == e.reason {
		return provedResult
	}
	return publicTextMismatch(r.subject, "reason", e.reason, d.Reason)
}

type diagnosticPresence struct {
	diagnostic DiagnosticLocator
}

func (diagnosticPresence) inspectionExpectation() {}

func (diagnosticPresence) completionExpectation() {}

func (diagnosticPresence) diagnosticReportExpectation() {}

func (e diagnosticPresence) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticPresence) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticPresence) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticPresence) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		r := resolution[row[cli.Diagnostic]]{
			status:  resolutionInvalid,
			subject: subject,
			detail:  detail,
		}
		outcome := e.evaluate(r)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticPresence) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	if r.status == resolutionFound {
		return provedResult
	}
	expected := evaluationText("present")
	return r.failure(expected)
}

type diagnosticAbsent struct {
	diagnostic DiagnosticLocator
}

func (diagnosticAbsent) inspectionExpectation() {}

func (diagnosticAbsent) completionExpectation() {}

func (diagnosticAbsent) diagnosticReportExpectation() {}

func (e diagnosticAbsent) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e diagnosticAbsent) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticAbsent) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e diagnosticAbsent) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		r := resolution[row[cli.Diagnostic]]{
			status:  resolutionInvalid,
			subject: subject,
			detail:  detail,
		}
		outcome := e.evaluate(r)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e diagnosticAbsent) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	switch r.status {
	case resolutionAbsent:
		return provedResult
	case resolutionFound:
		actual := evaluationText("present")
		return disprovedResult(r.subject, requirementAbsent, actual)
	default:
		return r.failure(requirementAbsent)
	}
}

const maxLocatorDepth = 24

type diagnosticInputSource struct {
	diagnostic DiagnosticLocator
	source     InputSourceLocator
}

type diagnosticOrigins struct {
	diagnostic DiagnosticLocator
	origins    []InputOriginLocator
}

type diagnosticReplacement struct {
	diagnostic  DiagnosticLocator
	replacement DeclarationIdentityLocator
}

type valueDiagnostics struct {
	locator  ValueLocator
	expected []DiagnosticLocator
}

type candidateDiagnostics struct {
	locator  ValueCandidateLocator
	expected []DiagnosticLocator
}

// Resolved diagnostic subjects are typed match operations, not a discriminator
// with five mutually inactive identity fields. The public lazy locator grammar
// remains independent of these report/Inspection-local matches.
type diagnosticSubjectMatch interface {
	matches(diagnostic cli.Diagnostic) bool
}

type diagnosticCommandPathSubject []string

type diagnosticCommandIDSubject cli.CommandID

type diagnosticDeclarationSubject cli.DeclarationIdentity

type diagnosticDefaultSubject cli.CommandDefaultID

type diagnosticProviderSubject cli.CommandProviderID

type diagnosticCoordinate interface{ diagnosticCoordinate() }

type diagnosticByCode struct{ code cli.DiagnosticCode }

type diagnosticAt struct{ index int }

func (diagnosticByCode) diagnosticCoordinate() {}
func (diagnosticAt) diagnosticCoordinate()     {}

func sourcePresent(report cli.DiagnosticReport, id cli.InputSourceID) bool {
	if id == (cli.InputSourceID{}) {
		return true
	}
	_, ok := report.Sources[id]
	return ok
}

func originPresent(report cli.DiagnosticReport, id cli.InputOriginID) bool {
	if id == (cli.InputOriginID{}) {
		return true
	}
	_, ok := report.Origins[id]
	return ok
}

func diagnosticInputGap(report cli.DiagnosticReport) string {
	for index, diagnostic := range report.Diagnostics {
		if !sourcePresent(report, diagnostic.InputSource) {
			return fmt.Sprintf("diagnostic %d references missing input source", index)
		}
		if diagnostic.Span != nil && !sourcePresent(report, diagnostic.Span.Source) {
			return fmt.Sprintf("diagnostic %d span references missing input source", index)
		}
		if diagnostic.Rejection != nil {
			for _, span := range diagnostic.Rejection.Spans {
				if !sourcePresent(report, span.Source) {
					return fmt.Sprintf("diagnostic %d rejection span references missing input source", index)
				}
			}
		}
		for _, id := range diagnostic.Origins {
			if !originPresent(report, id) {
				return fmt.Sprintf("diagnostic %d references missing input origin", index)
			}
		}
		for _, repair := range diagnostic.RepairIndexes {
			if repair < 0 || repair >= len(report.Repairs) {
				return fmt.Sprintf("diagnostic %d references unavailable repair", index)
			}
		}
	}
	for _, origin := range report.Origins {
		if !sourcePresent(report, origin.Span.Source) {
			return "input origin span references missing source"
		}
		for _, parent := range origin.Parents {
			if !originPresent(report, parent) {
				return "input origin references missing parent"
			}
		}
	}
	for repairIndex, repair := range report.Repairs {
		for sourceIndex, source := range repair.Sources {
			if !sourcePresent(report, source.Source) {
				return fmt.Sprintf("repair %d source %d references missing input source", repairIndex, sourceIndex)
			}
			for _, edit := range source.TextEdits {
				if !sourcePresent(report, edit.Span.Source) {
					return fmt.Sprintf("repair %d text edit references missing input source", repairIndex)
				}
				for _, part := range edit.Replacement {
					if part.Copy != nil && !sourcePresent(report, part.Copy.Source) {
						return fmt.Sprintf("repair %d text replacement references missing input source", repairIndex)
					}
				}
			}
			for _, edit := range source.EntryEdits {
				for _, replacement := range edit.Entries {
					for _, part := range replacement {
						if part.Copy != nil && !sourcePresent(report, part.Copy.Source) {
							return fmt.Sprintf("repair %d entry replacement references missing input source", repairIndex)
						}
					}
				}
			}
		}
	}
	return ""
}

func producerKindLabel(kind cli.ValueProducerKind) string {
	switch kind {
	case cli.ValueProducerKindUnknown:
		return "unknown"
	case cli.ValueProducerKindFlag:
		return "flag"
	case cli.ValueProducerKindArgument:
		return "argument"
	case cli.ValueProducerKindRemainder:
		return "remainder"
	case cli.ValueProducerKindPassThrough:
		return "pass-through"
	case cli.ValueProducerKindShortcutDefault:
		return "shortcut-default"
	case cli.ValueProducerKindEnvironment:
		return environmentLabel
	case cli.ValueProducerKindInvocationDefault:
		return "invocation-default"
	case cli.ValueProducerKindComputedDefault:
		return "computed-default"
	case cli.ValueProducerKindStaticDefault:
		return "static-default"
	case cli.ValueProducerKindInitial:
		return "initial"
	case cli.ValueProducerKindSuppliedFact:
		return "supplied-fact"
	case cli.ValueProducerKindResolvedFact:
		return "resolved-fact"
	case cli.ValueProducerKindDerived:
		return "derived"
	default:
		return fmt.Sprintf("producer-kind(%d)", kind)
	}
}

// diagnosticArtifact is the exact closed set of artifacts that own diagnostic
// source/origin/repair relationships. Completion supplies its report projection.
type diagnosticArtifact interface {
	cli.DiagnosticReport | cli.Inspection
}

func diagnosticReport[A diagnosticArtifact](artifact A) cli.DiagnosticReport {
	switch value := any(artifact).(type) {
	case cli.DiagnosticReport:
		return value
	case cli.Inspection:
		return inspectionReport(value)
	default:
		panic("clitest: unsupported diagnostic artifact")
	}
}

func (l DiagnosticLocator) resolve[A diagnosticArtifact](artifact A) resolution[row[cli.Diagnostic]] {
	switch value := any(artifact).(type) {
	case cli.DiagnosticReport:
		return l.report(value)
	case cli.Inspection:
		return l.inspection(value)
	default:
		panic("clitest: unsupported diagnostic artifact")
	}
}

func inspectionReport(inspection cli.Inspection) cli.DiagnosticReport {
	report := cli.DiagnosticReport{
		Diagnostics: inspection.Diagnostics,
		Sources:     inspection.Sources,
		Origins:     inspection.Origins,
		Repairs:     inspection.Repairs,
		Truncated:   inspection.Truncated,
	}

	return report
}

func attachedDiagnostics(subject evaluationField, indexes []int, expected []DiagnosticLocator, inspection cli.Inspection) evaluationResult {
	requirement := evaluationText("exact attached diagnostics in public order")
	if inspection.Truncated {
		actual := observed(subjectInspection, observationTruncated)
		return notProvableResult(subject, requirement, actual)
	}
	resolve := func(locator DiagnosticLocator) resolution[int] {
		resolved := locator.inspection(inspection)
		return resolved.identity(resolved.value.index)
	}
	comparison := compareOrder(indexes, expected, resolve)
	return comparison.compareAs(subject, requirement, "attached diagnostics")
}

func (l DiagnosticLocator) reportSubject() resolution[diagnosticSubjectMatch] {
	label := evaluationText("diagnostic subject")
	switch subject := l.subject.(type) {
	case CommandLocator:
		if coordinate, exact := subject.coordinate.(*commandByID); exact {
			r := resolution[diagnosticSubjectMatch]{
				value:   diagnosticCommandIDSubject(coordinate.id),
				status:  resolutionFound,
				subject: label,
			}
			return r
		}
		if path, ok := subject.pathCoordinate(); ok {
			r := resolution[diagnosticSubjectMatch]{
				value:   diagnosticCommandPathSubject(path),
				status:  resolutionFound,
				subject: label,
			}
			return r
		}
	case DeclarationIdentityLocator:
		if identity, exact := declarationID(subject); exact {
			r := resolution[diagnosticSubjectMatch]{
				value:   diagnosticDeclarationSubject(identity),
				status:  resolutionFound,
				subject: label,
			}
			return r
		}
	case CommandDefaultLocator:
		if coordinate, exact := subject.coordinate.(commandDefaultExactID); exact {
			r := resolution[diagnosticSubjectMatch]{
				value:   diagnosticDefaultSubject(coordinate.id),
				status:  resolutionFound,
				subject: label,
			}
			return r
		}
	case CommandProviderLocator:
		if coordinate, exact := subject.coordinate.(providerByID); exact {
			r := resolution[diagnosticSubjectMatch]{
				value:   diagnosticProviderSubject(coordinate.id),
				status:  resolutionFound,
				subject: label,
			}
			return r
		}
	default:
		panic("clitest: invalid admitted diagnostic subject")
	}
	r := resolution[diagnosticSubjectMatch]{
		status:  resolutionNotProvable,
		subject: label,
		detail:  evaluationText("diagnostic report does not expose the requested subject relationship"),
	}
	return r
}

func (l DiagnosticLocator) inspectionSubject(i cli.Inspection) resolution[diagnosticSubjectMatch] {
	switch l := l.subject.(type) {
	case CommandLocator:
		r := l.admittedID(i)
		match := diagnosticCommandIDSubject(r.value)
		return r.project[diagnosticSubjectMatch](match, r.subject)
	case DeclarationIdentityLocator:
		r := inspectionIdentity(l, i)
		match := diagnosticDeclarationSubject(r.value)
		return r.project[diagnosticSubjectMatch](match, r.subject)
	case CommandDefaultLocator:
		r := l.inspectionID(i)
		match := diagnosticDefaultSubject(r.value)
		return r.project[diagnosticSubjectMatch](match, r.subject)
	case CommandProviderLocator:
		r := l.inspectionID(i)
		match := diagnosticProviderSubject(r.value)
		return r.project[diagnosticSubjectMatch](match, r.subject)
	default:
		label := evaluationText("diagnostic subject")
		detail := observed(subjectLocator, observationInvalidLocator)
		r := resolution[diagnosticSubjectMatch]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
}

func (l DiagnosticLocator) label() evaluationField {
	if l.coordinate == nil {
		return evaluationText("diagnostic")
	}
	switch coordinate := l.coordinate.(type) {
	case diagnosticAt:
		text := fmt.Sprintf("diagnostic at index %d", coordinate.index)
		return evaluationText(text)
	case diagnosticByCode:
		name := evaluationText("diagnostic")
		return subjectNamed(name, string(coordinate.code))
	default:
		name := evaluationText("diagnostic")
		return subjectNamed(name, "")
	}
}

func (l DiagnosticLocator) matches(subject diagnosticSubjectMatch, diagnostic cli.Diagnostic) bool {
	if l.ruleSet && (diagnostic.Rule == nil || diagnostic.Rule.RuleCode != l.rule) {
		return false
	}
	if l.advisorySet && diagnostic.AdvisoryCode != l.advisory {
		return false
	}

	return subject == nil || subject.matches(diagnostic)
}

// The complete coordinate grammar includes its independently authored subject.
// Artifact-specific matchers may still find a valid subject unavailable.
func (l DiagnosticLocator) subjectOperand() (authoredCoordinate, evaluationField) {
	switch subject := l.subject.(type) {
	case CommandLocator:
		label := subject.label()
		return subject, label
	case DeclarationIdentityLocator:
		return declarationOperand(subject)
	case CommandDefaultLocator:
		label := subject.label()
		return subject, label
	case CommandProviderLocator:
		label := subject.label()
		return subject, label
	default:
		return nil, subjectLocator
	}
}

func (l DiagnosticLocator) valid() bool {
	if !l.coordinateValid() {
		return false
	}
	return l.subjectValid()
}

func (l DiagnosticLocator) subjectValid() bool {
	if !l.subjectSet {
		return true
	}
	switch subject := l.subject.(type) {
	case CommandLocator:
		return subject.valid()
	case DeclarationIdentityLocator:
		return validDeclaration(subject)
	case CommandDefaultLocator:
		return subject.valid()
	case CommandProviderLocator:
		return subject.valid()
	default:
		return false
	}
}

func (l DiagnosticLocator) coordinateValid() bool {
	switch c := l.coordinate.(type) {
	case diagnosticAt:
		return c.index >= 0
	case diagnosticByCode:
		return true
	default:
		return false
	}
}

func (l DiagnosticLocator) lookup(report cli.DiagnosticReport, subject diagnosticSubjectMatch) resolution[row[cli.Diagnostic]] {
	label := l.label()
	switch coordinate := l.coordinate.(type) {
	case diagnosticAt:
		if coordinate.index < len(report.Diagnostics) {
			d := report.Diagnostics[coordinate.index]
			if l.matches(subject, d) {
				record := row[cli.Diagnostic]{
					record: d,
					index:  coordinate.index,
				}
				r := resolution[row[cli.Diagnostic]]{
					status:  resolutionFound,
					subject: label,
					value:   record,
				}
				return r
			}
			r := resolution[row[cli.Diagnostic]]{
				status:  resolutionAbsent,
				subject: label,
				detail:  evaluationText("diagnostic premise is absent"),
			}
			return r
		}
	case diagnosticByCode:
		var first, count int
		for index, diagnostic := range report.Diagnostics {
			if diagnostic.Code != coordinate.code {
				continue
			}
			if !l.matches(subject, diagnostic) {
				continue
			}
			if count == 0 {
				first = index
			}
			count++
		}
		if count > 1 {
			text := fmt.Sprintf("locator matched %d diagnostics; refine with public subject identity or DiagnosticAt", count)
			detail := evaluationText(text)
			r := resolution[row[cli.Diagnostic]]{
				status:  resolutionAmbiguous,
				subject: label,
				detail:  detail,
			}
			return r
		}
		if count == 1 && !report.Truncated {
			record := row[cli.Diagnostic]{
				record: report.Diagnostics[first],
				index:  first,
			}
			r := resolution[row[cli.Diagnostic]]{
				status:  resolutionFound,
				subject: label,
				value:   record,
			}
			return r
		}
	}
	if report.Truncated {
		detail := observed(subjectDiagnosticReport, observationTruncated)
		r := resolution[row[cli.Diagnostic]]{
			status:  resolutionNotProvable,
			subject: label,
			detail:  detail,
		}
		return r
	}
	r := resolution[row[cli.Diagnostic]]{
		status:  resolutionAbsent,
		subject: label,
		detail:  evaluationText("diagnostic premise is absent"),
	}
	return r
}

func (l DiagnosticLocator) report(report cli.DiagnosticReport) resolution[row[cli.Diagnostic]] {
	var subject diagnosticSubjectMatch
	if l.subjectSet {
		r := l.reportSubject()
		if r.status != resolutionFound {
			label := evaluationText("diagnostic subject")
			return r.project(row[cli.Diagnostic]{}, label)
		}
		subject = r.value
	}
	return l.lookup(report, subject)
}

func (l DiagnosticLocator) inspection(inspection cli.Inspection) resolution[row[cli.Diagnostic]] {
	var subject diagnosticSubjectMatch
	if l.subjectSet {
		r := l.inspectionSubject(inspection)
		if r.status != resolutionFound {
			label := evaluationText("diagnostic subject")
			return r.project(row[cli.Diagnostic]{}, label)
		}
		subject = r.value
	}
	report := inspectionReport(inspection)
	return l.lookup(report, subject)
}

func (diagnosticInputGraphClosed) diagnosticReportExpectation() {}

func (diagnosticInputGraphClosed) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	if detail := diagnosticInputGap(report); detail != "" {
		subject := evaluationText("diagnostic input relationships")
		expected := evaluationText("all source/origin/repair references closed")
		actual := evaluationText(detail)
		return disprovedResult(subject, expected, actual)
	}
	return provedResult
}

func (diagnosticInputGraphClosed) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (diagnosticCodesField) evaluationField() {}

func (diagnosticsTruncated) completionExpectation() {}

func (diagnosticsTruncated) diagnosticReportExpectation() {}

func (diagnosticsTruncated) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	if report.Truncated {
		return provedResult
	}
	subject := evaluationText("diagnostic report")
	expected := evaluationText("truncated")
	actual := evaluationText("complete")
	return disprovedResult(subject, expected, actual)
}

func (diagnosticsTruncated) evaluateCompletion(result cli.Completion) evaluationResult {
	if result.DiagnosticsTruncated {
		return provedResult
	}
	subject := evaluationText("completion diagnostics")
	expected := evaluationText("truncated")
	actual := evaluationText("complete")
	return disprovedResult(subject, expected, actual)
}

func (diagnosticsTruncated) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (diagnosticsExactly) inspectionExpectation() {}

func (diagnosticsExactly) completionExpectation() {}

func (diagnosticsExactly) diagnosticReportExpectation() {}

func (e diagnosticsExactly) evaluateInspection(inspection cli.Inspection) evaluationResult {
	return e.evaluate(inspection)
}

func (e diagnosticsExactly) evaluateCompletion(result cli.Completion) evaluationResult {
	report := completionReport(result)
	return e.evaluateDiagnosticReport(report)
}

func (e diagnosticsExactly) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	return e.evaluate(report)
}

func (e diagnosticsExactly) invalid() (evaluationResult, bool) {
	subject := evaluationText("diagnostics")
	expected := evaluationText("exact diagnostic collection")
	missing := observed(subjectDiagnostic, observationInvalidLocator)
	return listFailure(subject, expected, missing, e.locators)
}

func (e diagnosticsExactly) evaluate[A diagnosticArtifact](artifact A) evaluationResult {
	report := diagnosticReport(artifact)
	subject := evaluationText("diagnostic report")
	requirement := evaluationText("exact diagnostics in authoritative order")
	if report.Truncated {
		actual := observed(subjectDiagnosticReport, observationTruncated)
		return notProvableResult(subject, requirement, actual)
	}
	resolve := func(locator DiagnosticLocator) resolution[int] {
		resolved := locator.resolve(artifact)
		return resolved.identity(resolved.value.index)
	}
	comparison := compareOrdinals(len(report.Diagnostics), e.locators, resolve)
	return comparison.compareAs(subject, requirement, "diagnostics")
}

func (diagnosticInputSource) inspectionExpectation() {}

func (diagnosticInputSource) completionExpectation() {}

func (diagnosticInputSource) diagnosticReportExpectation() {}

func (e diagnosticInputSource) evaluate[A diagnosticArtifact](artifact A) evaluationResult {
	diagnostic := e.diagnostic.resolve(artifact)
	expected := evaluationText("diagnostic input source")
	if diagnostic.status != resolutionFound {
		return diagnostic.failure(expected)
	}
	source := e.source.identity(artifact)
	if source.status != resolutionFound {
		source.subject = qualifySubject(diagnostic.subject, source.subject)
		return source.failure(expected)
	}
	if diagnostic.value.record.InputSource == source.value {
		return provedResult
	}
	report := diagnosticReport(artifact)
	if report.Sources[diagnostic.value.record.InputSource].Sensitive || report.Sources[source.value].Sensitive || diagnostic.value.record.Sensitive {
		actual := evaluationText("value differs (redacted)")
		return disprovedResult(diagnostic.subject, expected, actual)
	}
	actual := evaluationText("different input source identity")
	return disprovedResult(diagnostic.subject, expected, actual)
}

func (e diagnosticInputSource) evaluateInspection(i cli.Inspection) evaluationResult {
	return e.evaluate(i)
}

func (e diagnosticInputSource) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	return e.evaluate(report)
}

func (e diagnosticInputSource) evaluateDiagnosticReport(r cli.DiagnosticReport) evaluationResult {
	return e.evaluate(r)
}

func (e diagnosticInputSource) invalid() (evaluationResult, bool) {
	expected := evaluationText("diagnostic input source")
	if outcome, invalid := coordinateFailure(e.diagnostic, expected); invalid {
		return outcome, true
	}
	subject := e.diagnostic.label()
	want := evaluationText("diagnostic input source")
	missing := observed(subjectInputSource, observationInvalidLocator)
	return operandFailure(subject, want, missing, e.source)
}

func (diagnosticOrigins) inspectionExpectation() {}

func (diagnosticOrigins) completionExpectation() {}

func (diagnosticOrigins) diagnosticReportExpectation() {}

func (e diagnosticOrigins) evaluate[A diagnosticArtifact](artifact A) evaluationResult {
	diagnostic := e.diagnostic.resolve(artifact)
	expectedField := evaluationText("exact diagnostic origins in authoritative order")
	if diagnostic.status != resolutionFound {
		return diagnostic.failure(expectedField)
	}
	actual := diagnostic.value.record.Origins
	comparison := compareOrigins(actual, e.origins, artifact)
	if comparison.unresolved != nil {
		return comparison.compareAs(diagnostic.subject, expectedField, "origins")
	}
	if comparison.matches() {
		return provedResult
	}
	if diagnostic.value.record.Sensitive {
		actual := evaluationText("value differs (redacted)")
		return disprovedResult(diagnostic.subject, expectedField, actual)
	}
	return comparison.difference(diagnostic.subject, "origins")
}

func (e diagnosticOrigins) evaluateInspection(i cli.Inspection) evaluationResult {
	return e.evaluate(i)
}

func (e diagnosticOrigins) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	return e.evaluate(report)
}

func (e diagnosticOrigins) evaluateDiagnosticReport(r cli.DiagnosticReport) evaluationResult {
	return e.evaluate(r)
}

func (e diagnosticOrigins) invalid() (evaluationResult, bool) {
	want := evaluationText("diagnostic origins")
	if outcome, invalid := coordinateFailure(e.diagnostic, want); invalid {
		return outcome, true
	}
	subject := evaluationText("diagnostic origins")
	expected := evaluationText("exact diagnostic origins")
	missing := observed(subjectInputOrigin, observationInvalidLocator)
	return originsInvalid(subject, expected, missing, e.origins)
}

func (diagnosticReplacement) inspectionExpectation() {}

func (diagnosticReplacement) completionExpectation() {}

func (diagnosticReplacement) diagnosticReportExpectation() {}

func (e diagnosticReplacement) evaluate[A diagnosticArtifact](artifact A) evaluationResult {
	inspection, hasLookup := any(artifact).(cli.Inspection)
	var identity cli.DeclarationIdentity
	// Detached report and Completion require an identity already carried by
	// the expected operand. The role is intrinsically exact-only there.
	if !hasLookup {
		identity, _ = declarationID(e.replacement)
		if identity.Kind == cli.DeclarationKindUnknown {
			subject := evaluationText("diagnostic replacement")
			expected := evaluationText("valid exact replacement declaration")
			actual := observed(subjectDeclaration, observationInvalidLocator)
			return disprovedResult(subject, expected, actual)
		}
	}
	diagnostic := e.diagnostic.resolve(artifact)
	var expected evaluationField = evaluationText("diagnostic replacement target")
	if diagnostic.status != resolutionFound {
		return diagnostic.failure(expected)
	}
	d := diagnostic.value.record
	protected := d.Sensitive || d.InputRedacted
	if d.Replacement == nil {
		detail := replacementWitness(nil)
		return disprovedResult(diagnostic.subject, expected, detail)
	}
	if hasLookup {
		resolved := inspectionIdentity(e.replacement, inspection)
		if resolved.status != resolutionFound {
			resolved.subject = diagnostic.subject
			resolved.detail = declarationResolutionCause(resolved.status)
			return resolved.failure(expected)
		}
		identity = resolved.value
	}
	if !identityPresent(identity) {
		want := evaluationText("valid replacement declaration")
		detail := observed(subjectDeclaration, observationInvalidLocator)
		return disprovedResult(diagnostic.subject, want, detail)
	}
	if d.Replacement.Target == identity {
		return provedResult
	}
	if !protected {
		if hasLookup {
			coordinate := inspectionDeclarationWitness(identity, inspection)
			name := relationCoordinate(coordinate)
			expected = qualifySubject(expected, name)
		} else {
			coordinate := declarationLabel(identity)
			name := relationCoordinate(coordinate)
			expected = qualifySubject(expected, name)
		}
	}
	if protected {
		actual := evaluationText("value differs (redacted)")
		return disprovedResult(diagnostic.subject, expected, actual)
	}
	actual := replacementWitness(d.Replacement)
	return disprovedResult(diagnostic.subject, expected, actual)
}

func (e diagnosticReplacement) evaluateInspection(i cli.Inspection) evaluationResult {
	return e.evaluate(i)
}

func (e diagnosticReplacement) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	return e.evaluate(report)
}

func (e diagnosticReplacement) evaluateDiagnosticReport(r cli.DiagnosticReport) evaluationResult {
	return e.evaluate(r)
}

func (e diagnosticReplacement) invalid() (evaluationResult, bool) {
	if outcome, invalid := coordinateFailure(e.diagnostic, requirementRequestedReplacement); invalid {
		return outcome, true
	}
	if !validDeclaration(e.replacement) {
		subject := evaluationText("diagnostic replacement")
		actual := observed(subjectDeclaration, observationInvalidLocator)
		outcome := disprovedResult(subject, requirementRequestedReplacement, actual)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (candidateDiagnostics) inspectionExpectation() {}

func (e candidateDiagnostics) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspection(inspection)
	if resolved.status != resolutionFound {
		expected := evaluationText("exact attached diagnostics in public order")
		return resolved.failure(expected)
	}
	return attachedDiagnostics(resolved.subject, resolved.value.DiagnosticIndexes, e.expected, inspection)
}

func (e candidateDiagnostics) invalid() (evaluationResult, bool) {
	expected := evaluationText("attached candidate diagnostics")
	if e.locator.coordinate == nil {
		return attachedDiagnosticsInvalid(expected, e.expected)
	}
	if outcome, invalid := coordinateFailure(e.locator, expected); invalid {
		return outcome, true
	}
	return attachedDiagnosticsInvalid(expected, e.expected)
}

func (s diagnosticCommandPathSubject) matches(diagnostic cli.Diagnostic) bool {
	// An empty path names the root only for a command-owned diagnostic.
	if len(diagnostic.CommandPath) == 0 && diagnostic.Command == 0 {
		return false
	}
	matches := slices.Equal(diagnostic.CommandPath, s)
	return matches
}

func (s diagnosticCommandIDSubject) matches(diagnostic cli.Diagnostic) bool {
	return diagnostic.Command == cli.CommandID(s)
}

func (s diagnosticDeclarationSubject) matches(diagnostic cli.Diagnostic) bool {
	return diagnostic.Declaration == cli.DeclarationIdentity(s)
}

func (s diagnosticDefaultSubject) matches(diagnostic cli.Diagnostic) bool {
	return diagnostic.Default == cli.CommandDefaultID(s)
}

func (s diagnosticProviderSubject) matches(diagnostic cli.Diagnostic) bool {
	return diagnostic.Provider == cli.CommandProviderID(s)
}

type diagnosticCodesField []cli.DiagnosticCode

type diagnosticsTruncated struct{}

type diagnosticsExactly struct {
	locators []DiagnosticLocator
}

func (l DiagnosticLocator) invalid() (evaluationField, evaluationField) {
	if !l.coordinateValid() {
		label := l.label()
		detail := observed(subjectDiagnostic, observationInvalidLocator)
		return label, detail
	}
	if l.subjectValid() {
		return nil, nil
	}
	label := l.label()
	operand, subject := l.subjectOperand()
	name := relationCoordinate(subject)
	witness := qualifySubject(label, name)
	if operand == nil {
		detail := evaluationText("invalid diagnostic subject locator")
		return witness, detail
	}
	coordinate, detail := operand.invalid()
	detail = operandDetail(coordinate, detail)
	return witness, detail
}

func (e valueDiagnostics) invalid() (evaluationResult, bool) {
	expected := evaluationText("attached value diagnostics")
	if outcome, invalid := coordinateFailure(e.locator, expected); invalid {
		return outcome, true
	}
	return attachedDiagnosticsInvalid(expected, e.expected)
}

func (e repairsExactly) invalid() (evaluationResult, bool) {
	subject := evaluationText("diagnostic repairs")
	expected := evaluationText("exact ordered repair collection")
	missing := evaluationText("invalid repair locator")
	return listFailure(subject, expected, missing, e.repairs)
}

func attachedDiagnosticsInvalid(label evaluationText, states []DiagnosticLocator) (evaluationResult, bool) {
	expected := evaluationText("exact attached diagnostic indexes")
	missing := observed(subjectDiagnostic, observationInvalidLocator)
	return listFailure(label, expected, missing, states)
}
