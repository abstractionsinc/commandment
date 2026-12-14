package clitest

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

type inspectionResultState struct {
	observation cli.Inspection
	failure     *operationFailure
}

type completionResultState struct {
	observation cli.Completion
	failure     *operationFailure
}

type schemaResultState struct{ observation cli.Schema }

type diagnosticsResultState struct{ observation cli.DiagnosticReport }

type referenceResultState struct {
	observation cli.Reference
	failure     *operationFailure
}

// InspectionExpectation is a closed semantic expectation applicable to an
// InspectionResult. Values returned by clitest are immutable reusable snapshots.
// Custom inspection logic remains ordinary Go over the public Inspection
// returned by InspectionResult.Inspection.
type InspectionExpectation interface {
	inspectionExpectation()
	invalid() (evaluationResult, bool)
}

// CompletionExpectation is a closed semantic expectation applicable to a
// CompletionResult. Values returned by clitest are immutable reusable snapshots.
// Custom completion logic remains ordinary Go over the public Completion
// returned by CompletionResult.Completion.
type CompletionExpectation interface {
	completionExpectation()
	invalid() (evaluationResult, bool)
}

// SchemaExpectation is a closed semantic expectation applicable to a SchemaResult.
// Values returned by clitest are immutable reusable snapshots.
type SchemaExpectation interface {
	schemaExpectation()
	invalid() (evaluationResult, bool)
}

// ReferenceExpectation is a closed semantic expectation applicable to a
// ReferenceResult. Values returned by clitest are immutable reusable snapshots.
type ReferenceExpectation interface {
	referenceExpectation()
	invalid() (evaluationResult, bool)
}

// DiagnosticReportExpectation is a closed semantic expectation applicable to a
// DiagnosticsResult. Values returned by clitest are immutable reusable
// snapshots. Application-owned error interpretation remains ordinary Go.
type DiagnosticReportExpectation interface {
	diagnosticReportExpectation()
	invalid() (evaluationResult, bool)
}

// SelectionExpectation is a selection expectation applicable to Inspection and
// Completion observations.
type SelectionExpectation interface {
	InspectionExpectation
	CompletionExpectation
}

// OutcomeExpectation is an outcome expectation applicable where the same structured
// Commandment fact is authoritative in Inspection, Completion, and Diagnostics.
type OutcomeExpectation interface {
	InspectionExpectation
	CompletionExpectation
	DiagnosticReportExpectation
}

// FailureExpectation states that a fallible operation is expected to fail with
// structured Commandment diagnostics. It is produced by FailsWith.
type FailureExpectation interface {
	InspectionExpectation
	CompletionExpectation
	ReferenceExpectation
}

// EffectiveLocaleExpectation checks the authoritative locale on Reference, Inspection,
// Completion, or an already-observed HelpPage.
type EffectiveLocaleExpectation interface {
	ReferenceExpectation
	InspectionExpectation
	CompletionExpectation
	HelpPresentationExpectation
}

// ReleaseExpectation checks the evaluated release where it is authoritative in
// Schema, Reference, and Inspection observations.
//
//nolint:iface // Distinct closed public expectation roles are part of the accepted clitest API.
type ReleaseExpectation interface {
	SchemaExpectation
	ReferenceExpectation
	InspectionExpectation
}

// DiagnosticTruncationExpectation checks diagnostic truncation on Completion
// or Diagnostics observations.
type DiagnosticTruncationExpectation interface {
	CompletionExpectation
	DiagnosticReportExpectation
}

// InspectionResult is a testing carrier for one exact public Inspection
// observation and its operation error; it has no independent Commandment
// semantic identity. Its zero value is invalid; obtain a value from Inspect.
// Requiring or reading it does not rerun inspection.
type InspectionResult struct {
	_     [0]func()
	state *inspectionResultState
}

// CompletionResult is a testing carrier for one exact public Completion
// observation and its operation error; it has no independent Commandment
// semantic identity. Its zero value is invalid; obtain a value from Complete.
// Requiring or reading it does not rerun completion.
type CompletionResult struct {
	_     [0]func()
	state *completionResultState
}

// SchemaResult is a testing carrier for one exact public Schema observation; it
// has no independent Commandment semantic identity. Its zero value is invalid;
// obtain a value from Schema. Requiring or reading it does not rerun schema
// projection.
type SchemaResult struct {
	_     [0]func()
	state *schemaResultState
}

// ReferenceResult is a testing carrier for one exact public Reference
// observation and its operation error; it has no independent Commandment
// semantic identity. Its zero value is invalid; obtain a value from Reference.
// Requiring or reading it does not rerun reference projection.
type ReferenceResult struct {
	_     [0]func()
	state *referenceResultState
}

// DiagnosticsResult is a testing carrier for the exact public DiagnosticReport
// extracted from an existing error; it has no independent Commandment semantic
// identity. Its zero value is invalid; obtain a value from Diagnostics or
// CompileFails. It does not reinterpret or rerun the operation that failed.
type DiagnosticsResult struct {
	_     [0]func()
	state *diagnosticsResultState
}

// Inspect performs exactly one public Application.Inspect operation and retains
// its exact Inspection and error for reusable expectation evaluation or ordinary-Go
// access.
func Inspect(ctx context.Context, app cli.Application, request cli.InspectionRequest) InspectionResult {
	observation, err := app.Inspect(ctx, request)
	failure := retainFailure(err)
	state := &inspectionResultState{
		observation: observation,
		failure:     failure,
	}
	result := InspectionResult{
		state: state,
	}
	return result
}

// Complete performs exactly one public Application.Complete operation and
// retains its exact Completion and error for reusable semantic expectation or
// ordinary-Go access.
func Complete(ctx context.Context, app cli.Application, request cli.CompletionRequest) CompletionResult {
	observation, err := app.Complete(ctx, request)
	failure := retainFailure(err)
	state := &completionResultState{
		observation: observation,
		failure:     failure,
	}
	result := CompletionResult{
		state: state,
	}
	return result
}

// Schema captures the application's exact public Schema once for reusable
// expectation evaluation or ordinary-Go access.
func Schema(app cli.Application) SchemaResult {
	observation := app.Schema()
	state := &schemaResultState{
		observation: observation,
	}
	result := SchemaResult{
		state: state,
	}
	return result
}

// Reference performs exactly one public Application.Reference operation and
// retains its exact Reference and error for reusable semantic expectation or
// ordinary-Go access.
func Reference(app cli.Application, options cli.ReferenceOptions) ReferenceResult {
	observation, err := app.Reference(options)
	failure := retainFailure(err)
	state := &referenceResultState{
		observation: observation,
		failure:     failure,
	}
	result := ReferenceResult{
		state: state,
	}
	return result
}

// Diagnostics captures the exact public DiagnosticReport exposed by err. It
// does not rerun or reinterpret the operation that produced err.
func Diagnostics(err error) DiagnosticsResult {
	observation := cli.Diagnostics(err)
	state := &diagnosticsResultState{
		observation: observation,
	}
	result := DiagnosticsResult{
		state: state,
	}
	return result
}

type expectedFailure struct {
	expectations []DiagnosticReportExpectation
}

// FailsWith states that a fallible wrapped operation is expected to fail and
// that its structured DiagnosticReport must satisfy expectations. Without
// FailsWith, success remains the default expectation.
func FailsWith(expectations ...DiagnosticReportExpectation) FailureExpectation {
	expectations = slices.Clone(expectations)
	value := expectedFailure{
		expectations: expectations,
	}
	return value
}

func (expectedFailure) inspectionExpectation() {}

func (expectedFailure) completionExpectation() {}

func (expectedFailure) referenceExpectation() {}

// operationFailure owns both the opaque error and its acquired diagnostic
// evidence. A nil failure means success; a nonnil failure can have an
// empty diagnostic report.
type operationFailure struct {
	err    error
	report cli.DiagnosticReport
}

func retainFailure(err error) *operationFailure {
	if err == nil {
		return nil
	}
	report := cli.Diagnostics(err)
	failure := &operationFailure{
		err:    err,
		report: report,
	}
	return failure
}

func (f *operationFailure) rawError() error {
	if f == nil {
		return nil
	}
	return f.err
}

func (e expectedFailure) evaluateFailure(operation string, failure *operationFailure) evaluationResult {
	if failure == nil {
		subject := evaluationText(operation)
		expected := evaluationText("Commandment-owned structured failure")
		actual := evaluationText("operation succeeded")
		return disprovedResult(subject, expected, actual)
	}
	if len(e.expectations) == 0 {
		subject := evaluationText(operation)
		expected := evaluationText("structured diagnostic expectations for expected failure")
		actual := evaluationText("FailsWith has no diagnostic expectations")
		return disprovedResult(subject, expected, actual)
	}

	if len(failure.report.Diagnostics) == 0 {
		if failure.report.Truncated {
			subject := evaluationText(operation)
			expected := evaluationText("Commandment-owned structured diagnostic failure")
			actual := evaluationText("diagnostic discovery is truncated")
			return notProvableResult(subject, expected, actual)
		}
		subject := evaluationText(operation)
		expected := evaluationText("Commandment-owned structured diagnostic failure")
		actual := evaluationText("returned error exposes no diagnostics")
		return disprovedResult(subject, expected, actual)
	}

	outcomes := evaluateDiagnosticReport(failure.report, e.expectations)
	switch outcomes.status() {
	case evaluationProved:
		return provedResult
	case evaluationNotProvable:
		subject := evaluationText(operation)
		expected := evaluationText("expected structured failure diagnostics")
		return notProvableResult(subject, expected, &outcomes)
	default:
		subject := evaluationText(operation)
		expected := evaluationText("expected structured failure diagnostics")
		return disprovedResult(subject, expected, &outcomes)
	}
}

func (e expectedFailure) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

// EvaluatedRelease checks the release value under which the observed declaration
// was evaluated.
func EvaluatedRelease(release string) ReleaseExpectation {
	value := releaseExpectation{
		release: release,
	}
	return value
}

// InspectionReady checks that the Inspection reached ready status.
func InspectionReady() InspectionExpectation {
	expectation := inspectionStatus{
		status: cli.InspectionStatusReady,
	}
	return expectation
}

// InspectionRejected checks that the Inspection reached rejected status.
func InspectionRejected() InspectionExpectation {
	expectation := inspectionStatus{
		status: cli.InspectionStatusRejected,
	}
	return expectation
}

// InspectionIncomplete checks that the Inspection reached incomplete status.
func InspectionIncomplete() InspectionExpectation {
	expectation := inspectionStatus{
		status: cli.InspectionStatusIncomplete,
	}
	return expectation
}

// InspectionTruncated checks that the Inspection reports truncated output.
func InspectionTruncated() InspectionExpectation { return inspectionTruncated{} }

// Require evaluates the retained Inspection against expectations. It marks itself
// as a test helper, aggregates independent mismatches for this observation, and
// never reruns inspection.
func (r InspectionResult) Require(t testing.TB, expectations ...InspectionExpectation) {
	t.Helper()

	if r.state == nil {
		panic("clitest: invalid inspection result")
	}

	evaluate := func(expectation InspectionExpectation) evaluationResult {
		evaluator, ok := expectation.(interface {
			evaluateInspection(inspection cli.Inspection) evaluationResult
		})
		if !ok {
			message := fmt.Sprintf("clitest: invalid InspectionExpectation implementation %T", expectation)
			panic(message)
		}
		return evaluator.evaluateInspection(r.state.observation)
	}
	outcomes := evaluateOperation("inspection", r.state.failure, expectations, evaluate)
	reportFailures(t, outcomes)
}

// Inspection returns a detached structural snapshot of the exact public Inspection retained by Inspect, plus the exact
// retained opaque error unchanged. It panics on an invalid zero result.
func (r InspectionResult) Inspection() (cli.Inspection, error) {
	if r.state == nil {
		panic("clitest: invalid inspection result")
	}
	observation := snapshotInspection(r.state.observation)

	err := r.state.failure.rawError()

	return observation, err
}

// Require evaluates the retained Completion against expectations. It marks itself
// as a test helper, aggregates independent mismatches for this observation, and
// never reruns completion.
func (r CompletionResult) Require(t testing.TB, expectations ...CompletionExpectation) {
	t.Helper()

	if r.state == nil {
		panic("clitest: invalid completion result")
	}

	evaluate := func(expectation CompletionExpectation) evaluationResult {
		// A rejected request has no admitted product. Every admitted failure
		// is Partial. evaluateOperation handles failure expectations separately.
		if r.state.failure != nil && !r.state.observation.Partial {
			subject := evaluationText("completion operation")
			expected := evaluationText("admitted completion observation")
			actual := evaluationText("completion request was not admitted")
			return notProvableResult(subject, expected, actual)
		}
		evaluator, ok := expectation.(interface {
			evaluateCompletion(completion cli.Completion) evaluationResult
		})
		if !ok {
			message := fmt.Sprintf("clitest: invalid CompletionExpectation implementation %T", expectation)
			panic(message)
		}
		return evaluator.evaluateCompletion(r.state.observation)
	}
	outcomes := evaluateOperation("completion", r.state.failure, expectations, evaluate)
	reportFailures(t, outcomes)
}

// Completion returns a detached structural snapshot of the exact public Completion retained by Complete, plus the
// exact retained opaque error unchanged. It panics on an invalid zero result.
func (r CompletionResult) Completion() (cli.Completion, error) {
	if r.state == nil {
		panic("clitest: invalid completion result")
	}
	observation := snapshotCompletion(r.state.observation)

	err := r.state.failure.rawError()

	return observation, err
}

// Require evaluates the retained Schema against expectations. It marks itself as a
// test helper, aggregates independent mismatches for this observation, and never
// reacquires the Schema.
func (r SchemaResult) Require(t testing.TB, expectations ...SchemaExpectation) {
	t.Helper()

	if r.state == nil {
		panic("clitest: invalid schema result")
	}

	var outcomes evaluationSummary
	for _, expectation := range expectations {
		if expectation == nil {
			subject := evaluationText("schema")
			expected := evaluationText("valid expectation")
			actual := evaluationText("nil expectation")
			outcome := disprovedResult(subject, expected, actual)
			outcomes.add(outcome)
			continue
		}

		evaluator, ok := expectation.(interface {
			evaluateSchema(schema *cli.Schema) evaluationResult
		})
		if !ok {
			message := fmt.Sprintf("clitest: invalid SchemaExpectation implementation %T", expectation)
			panic(message)
		}

		if outcome, invalid := expectation.invalid(); invalid {
			outcomes.add(outcome)
			continue
		}
		outcome := evaluator.evaluateSchema(&r.state.observation)
		outcomes.add(outcome)
	}

	reportFailures(t, outcomes)
}

// Schema returns a detached structural snapshot of the exact public Schema retained by the Schema operation. It
// panics on an invalid zero result.
func (r SchemaResult) Schema() cli.Schema {
	if r.state == nil {
		panic("clitest: invalid schema result")
	}
	observation := snapshotSchema(r.state.observation)

	return observation
}

// Require evaluates the retained Reference against expectations. It marks itself
// as a test helper, aggregates independent mismatches for this observation, and
// never reruns reference projection.
func (r ReferenceResult) Require(t testing.TB, expectations ...ReferenceExpectation) {
	t.Helper()

	if r.state == nil {
		panic("clitest: invalid reference result")
	}

	evaluate := func(expectation ReferenceExpectation) evaluationResult {
		evaluator, ok := expectation.(interface {
			evaluateReference(reference cli.Reference) evaluationResult
		})
		if !ok {
			message := fmt.Sprintf("clitest: invalid ReferenceExpectation implementation %T", expectation)
			panic(message)
		}
		return evaluator.evaluateReference(r.state.observation)
	}
	outcomes := evaluateOperation("reference", r.state.failure, expectations, evaluate)
	reportFailures(t, outcomes)
}

// Reference returns a detached structural snapshot of the exact public Reference retained by Reference, plus the exact
// retained opaque error unchanged. It panics on an invalid zero result.
func (r ReferenceResult) Reference() (cli.Reference, error) {
	if r.state == nil {
		panic("clitest: invalid reference result")
	}
	observation := snapshotReference(r.state.observation)

	err := r.state.failure.rawError()

	return observation, err
}

// Require evaluates the retained DiagnosticReport against expectations. It marks
// itself as a test helper, aggregates independent mismatches for this observation,
// and does not reinterpret the source error.
func (r DiagnosticsResult) Require(t testing.TB, expectations ...DiagnosticReportExpectation) {
	t.Helper()

	if r.state == nil {
		panic("clitest: invalid diagnostics result")
	}

	outcomes := evaluateDiagnosticReport(r.state.observation, expectations)
	reportFailures(t, outcomes)
}

func evaluateDiagnosticReport(report cli.DiagnosticReport, expectations []DiagnosticReportExpectation) evaluationSummary {
	var outcomes evaluationSummary
	for _, expectation := range expectations {
		if expectation == nil {
			subject := evaluationText("diagnostic report")
			expected := evaluationText("valid expectation")
			actual := evaluationText("nil expectation")
			outcome := disprovedResult(subject, expected, actual)
			outcomes.add(outcome)
			continue
		}
		evaluator, ok := expectation.(interface {
			evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult
		})
		if !ok {
			message := fmt.Sprintf("clitest: invalid DiagnosticReportExpectation implementation %T", expectation)
			panic(message)
		}
		if outcome, invalid := expectation.invalid(); invalid {
			outcomes.add(outcome)
			continue
		}
		outcome := evaluator.evaluateDiagnosticReport(report)
		outcomes.add(outcome)
	}
	return outcomes
}

// Report returns a detached structural snapshot of the exact public DiagnosticReport retained by Diagnostics or
// CompileFails. It panics on an invalid zero result.
func (r DiagnosticsResult) Report() cli.DiagnosticReport {
	if r.state == nil {
		panic("clitest: invalid diagnostics result")
	}
	report := snapshotDiagnosticReport(r.state.observation)

	return report
}

func expectsOperationFailure[T any](expectations []T) bool {
	for _, expectation := range expectations {
		if _, ok := any(expectation).(expectedFailure); ok {
			return true
		}
	}
	return false
}

// evaluateOperation shares the success gate, failure dispatch and ordered
// collection of outcomes. Artifact-specific proof remains in the caller.
func evaluateOperation[T authoredExpectation](operation string, failure *operationFailure, expectations []T, evaluate func(T) evaluationResult) evaluationSummary {
	var outcomes evaluationSummary
	if failure != nil {
		if !expectsOperationFailure(expectations) {
			subject := evaluationText(operation + " operation")
			expected := evaluationText("success")
			actual := evaluationText("operation returned an error")
			outcome := disprovedResult(subject, expected, actual)
			outcomes.add(outcome)
			return outcomes
		}
	}
	for _, expectation := range expectations {
		var outcome evaluationResult
		switch e := any(expectation).(type) {
		case nil:
			subject := evaluationText(operation)
			expected := evaluationText("valid expectation")
			actual := evaluationText("nil expectation")
			outcome = disprovedResult(subject, expected, actual)
		case expectedFailure:
			outcome = e.evaluateFailure(operation, failure)
		default:
			if invalid, failed := expectation.invalid(); failed {
				outcome = invalid
				break
			}
			outcome = evaluate(expectation)
		}
		outcomes.add(outcome)
	}
	return outcomes
}

type releaseExpectation struct{ release string }

type inspectionStatus struct{ status cli.InspectionStatus }

type inspectionTruncated struct{}

func compareRelease(name, expected, actual string) evaluationResult {
	if actual == expected {
		return provedResult
	}
	subject := evaluationText(name)
	want := quotedTextField(expected)
	seen := quotedTextField(actual)
	return disprovedResult(subject, want, seen)
}

func (releaseExpectation) schemaExpectation() {}

func (releaseExpectation) referenceExpectation() {}

func (releaseExpectation) inspectionExpectation() {}

func (e releaseExpectation) evaluateSchema(s *cli.Schema) evaluationResult {
	if s == nil {
		subject := evaluationText("evaluated release")
		expected := quotedTextField(e.release)
		actual := evaluationText("schema is unavailable")
		return notProvableResult(subject, expected, actual)
	}
	return compareRelease("schema evaluated release", e.release, s.EvaluatedRelease)
}

func (e releaseExpectation) evaluateReference(reference cli.Reference) evaluationResult {
	return compareRelease("reference evaluated release", e.release, reference.EvaluatedRelease)
}

func (e releaseExpectation) evaluateInspection(inspection cli.Inspection) evaluationResult {
	return compareRelease("inspection evaluated release", e.release, inspection.EvaluatedRelease)
}

func (e releaseExpectation) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (inspectionStatus) inspectionExpectation() {}

func (e inspectionStatus) evaluateInspection(i cli.Inspection) evaluationResult {
	if i.Status == e.status {
		return provedResult
	}
	subject := evaluationText("inspection status")
	want := fmt.Sprint(e.status)
	seen := fmt.Sprint(i.Status)
	expected := evaluationText(want)
	actual := evaluationText(seen)
	return disprovedResult(subject, expected, actual)
}

func (e inspectionStatus) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (inspectionTruncated) inspectionExpectation() {}

func (inspectionTruncated) evaluateInspection(inspection cli.Inspection) evaluationResult {
	if inspection.Truncated {
		return provedResult
	}
	subject := evaluationText("inspection")
	expected := evaluationText("truncated observation")
	actual := evaluationText("observation is complete")
	return disprovedResult(subject, expected, actual)
}

func (inspectionTruncated) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

// A later policy evaluation or signal-integration outcome can only be
// published after acquisition and final value settlement succeeded. Ready
// also certifies completed terminal actions that intentionally bypass values.
// The absence of these facts does not prove that an earlier phase failed.
func valuesSettled(i cli.Inspection) bool {
	if i.Status == cli.InspectionStatusReady || i.SignalSource.Status != cli.SignalIntegrationStatusUnknown {
		return true
	}
	for _, owner := range i.Commands {
		for _, rule := range owner.Rules {
			if rule.Outcome != cli.EvaluationOutcomeUnknown {
				return true
			}
		}
		for _, advisory := range owner.Advisories {
			if advisory.Outcome != cli.AdvisoryOutcomeUnknown && advisory.Outcome != cli.AdvisoryOutcomeNotEvaluated {
				return true
			}
		}
	}
	return false
}
