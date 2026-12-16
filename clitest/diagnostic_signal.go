package clitest

import (
	"fmt"
	"slices"
	"time"

	"github.com/abstractionsinc/commandment/cli"
)

// DiagnosticSignalActionFailureLocator identifies structured signal-action failure detail on a
// public Diagnostic. It exposes only the failure relationships and host facts Commandment
// reports; the zero value is invalid.
type DiagnosticSignalActionFailureLocator struct{ diagnostic DiagnosticLocator }

// DiagnosticSignalActionLocator identifies the action embedded in a structured signal-action
// Diagnostic. It is a expectation view of that public failure detail, not an executable action or
// independent semantic object; the zero value is invalid.
type DiagnosticSignalActionLocator struct{ diagnostic DiagnosticLocator }

// DiagnosticSignalEventLocator identifies the signal event embedded in structured Diagnostic
// failure detail. It checks the event facts Commandment retained, including ordered observation
// and occurrence coordinates, without synthesizing runtime state; the zero value is invalid.
type DiagnosticSignalEventLocator struct{ diagnostic DiagnosticLocator }

// DiagnosticSignalOverflowFailureLocator identifies structured endpoint-overflow failure detail
// on a public Diagnostic. Endpoint presence, capacity, and buffered counts are proved only from
// the reported failure payload; the zero value is invalid.
type DiagnosticSignalOverflowFailureLocator struct{ diagnostic DiagnosticLocator }

// SignalAction returns a locator that follows the public signal action relationship from the
// located Diagnostic. The returned locator carries locator coordinates, not observed state.
func (l DiagnosticLocator) SignalAction() DiagnosticSignalActionFailureLocator {
	locator := DiagnosticSignalActionFailureLocator{
		diagnostic: l,
	}
	return locator
}

// SignalOverflow returns a locator that follows the public signal overflow relationship from
// the located Diagnostic. The returned locator carries locator coordinates, not observed state.
func (l DiagnosticLocator) SignalOverflow() DiagnosticSignalOverflowFailureLocator {
	locator := DiagnosticSignalOverflowFailureLocator{
		diagnostic: l,
	}
	return locator
}

// SignalActionFailure returns an outcome expectation that the Diagnostic carries structured SignalAction failure detail
// exactly equal to failure, including its copied command path and signal-event data.
func (l DiagnosticLocator) SignalActionFailure(failure cli.SignalActionFailure) OutcomeExpectation {
	failure = snapshotSignalActionFailure(failure)
	e := exactActionFailure{
		diagnostic: l,
		failure:    failure,
	}
	return e
}

// SignalOverflowFailure returns an outcome expectation that the Diagnostic carries structured SignalOverflow failure
// detail exactly equal to failure.
func (l DiagnosticLocator) SignalOverflowFailure(failure cli.SignalOverflowFailure) OutcomeExpectation {
	e := exactOverflow{
		diagnostic: l,
		failure:    failure,
	}
	return e
}

// PolicyIdentityPresent returns an outcome expectation that checks the signal-action failure
// carries a nonzero public signal-policy identity.
func (l DiagnosticSignalActionFailureLocator) PolicyIdentityPresent() OutcomeExpectation {
	e := actionFailurePolicyPresent{
		failure: l,
	}
	return e
}

// Index returns a reusable outcome expectation that checks the public index exposed by the
// located signal-action failure.
func (l DiagnosticSignalActionFailureLocator) Index(expected int) OutcomeExpectation {
	e := actionFailureIndex{
		failure: l,
		index:   expected,
	}
	return e
}

// Phase returns a reusable outcome expectation that checks the public phase exposed by the
// located signal-action failure.
func (l DiagnosticSignalActionFailureLocator) Phase(expected cli.SignalPhase) OutcomeExpectation {
	e := actionFailurePhase{
		failure: l,
		phase:   expected,
	}
	return e
}

// CommandPathExactly returns a reusable outcome expectation that checks the complete command
// path exactly in authoritative public order.
func (l DiagnosticSignalActionFailureLocator) CommandPathExactly(expected ...string) OutcomeExpectation {
	expected = slices.Clone(expected)
	e := actionFailurePath{
		failure: l,
		path:    expected,
	}
	return e
}

// Action returns a locator that follows the public action relationship from the located
// signal-action failure. The returned locator carries locator coordinates, not observed state.
func (l DiagnosticSignalActionFailureLocator) Action() DiagnosticSignalActionLocator {
	return DiagnosticSignalActionLocator(l)
}

// Event returns a locator that follows the public event relationship from the located
// signal-action failure. The returned locator carries locator coordinates, not observed state.
func (l DiagnosticSignalActionFailureLocator) Event() DiagnosticSignalEventLocator {
	return DiagnosticSignalEventLocator(l)
}

// Kind returns a reusable outcome expectation that checks the public kind exposed by the
// located failed signal action.
func (l DiagnosticSignalActionLocator) Kind(expected cli.SignalActionKind) OutcomeExpectation {
	e := failedActionKind{
		action: l,
		kind:   expected,
	}
	return e
}

// Name returns a reusable outcome expectation that checks the public name exposed by the
// located failed signal action.
func (l DiagnosticSignalActionLocator) Name(expected string) OutcomeExpectation {
	e := failedActionName{
		action: l,
		name:   expected,
	}
	return e
}

// Signal returns a reusable outcome expectation that checks the public signal exposed by the
// located signal event.
func (l DiagnosticSignalEventLocator) Signal(expected cli.Signal) OutcomeExpectation {
	e := eventSignal{
		event:  l,
		signal: expected,
	}
	return e
}

// Origin returns a reusable outcome expectation that checks the public origin exposed by the
// located signal event.
func (l DiagnosticSignalEventLocator) Origin(expected cli.SignalOrigin) OutcomeExpectation {
	e := eventOrigin{
		event:  l,
		origin: expected,
	}
	return e
}

// Sender returns a reusable outcome expectation that checks the public sender exposed by the
// located signal event.
func (l DiagnosticSignalEventLocator) Sender(expected cli.SignalSender) OutcomeExpectation {
	e := eventSender{
		event:  l,
		sender: expected,
	}
	return e
}

// NoSender returns a reusable outcome expectation that checks the located signal event
// explicitly has no sender.
func (l DiagnosticSignalEventLocator) NoSender() OutcomeExpectation {
	e := eventNoSender{
		event: l,
	}
	return e
}

// Phase returns a reusable outcome expectation that checks the public phase exposed by the
// located signal event.
func (l DiagnosticSignalEventLocator) Phase(expected cli.SignalPhase) OutcomeExpectation {
	e := eventPhase{
		event: l,
		phase: expected,
	}
	return e
}

// ObservedAt returns a reusable outcome expectation that checks the public observed time
// exposed by the located signal event.
func (l DiagnosticSignalEventLocator) ObservedAt(expected time.Time) OutcomeExpectation {
	e := eventObservedAt{
		event: l,
		time:  expected,
	}
	return e
}

// FirstObservedAt returns a reusable outcome expectation that checks the public first-observed
// time exposed by the located signal event.
func (l DiagnosticSignalEventLocator) FirstObservedAt(expected time.Time) OutcomeExpectation {
	e := eventFirstObservedAt{
		event: l,
		time:  expected,
	}
	return e
}

// LastObservedAt returns a reusable outcome expectation that checks the public last-observed
// time exposed by the located signal event.
func (l DiagnosticSignalEventLocator) LastObservedAt(expected time.Time) OutcomeExpectation {
	e := eventLastObservedAt{
		event: l,
		time:  expected,
	}
	return e
}

// FirstOccurrence returns a reusable outcome expectation that checks the public first
// occurrence exposed by the located signal event.
func (l DiagnosticSignalEventLocator) FirstOccurrence(expected int) OutcomeExpectation {
	e := eventFirstOccurrence{
		event:      l,
		occurrence: expected,
	}
	return e
}

// LastOccurrence returns a reusable outcome expectation that checks the public last occurrence
// exposed by the located signal event.
func (l DiagnosticSignalEventLocator) LastOccurrence(expected int) OutcomeExpectation {
	e := eventLastOccurrence{
		event:      l,
		occurrence: expected,
	}
	return e
}

// BatchSize returns a reusable outcome expectation that checks the public batch size exposed by
// the located signal event.
func (l DiagnosticSignalEventLocator) BatchSize(expected int) OutcomeExpectation {
	e := eventBatchSize{
		event: l,
		size:  expected,
	}
	return e
}

// Boundary returns a reusable outcome expectation that checks the public overflow boundary
// exposed by the located signal-overflow failure.
func (l DiagnosticSignalOverflowFailureLocator) Boundary(expected cli.SignalOverflowBoundary) OutcomeExpectation {
	e := overflowBoundary{
		overflow: l,
		boundary: expected,
	}
	return e
}

// EndpointIdentityPresent returns an outcome expectation that checks the overflow failure
// carries a nonzero public signal-endpoint identity.
func (l DiagnosticSignalOverflowFailureLocator) EndpointIdentityPresent() OutcomeExpectation {
	e := overflowEndpointPresent{
		overflow: l,
	}
	return e
}

// NoEndpoint returns an outcome expectation that checks the overflow failure explicitly carries
// no endpoint identity; it does not infer absence from unrelated Diagnostic state.
func (l DiagnosticSignalOverflowFailureLocator) NoEndpoint() OutcomeExpectation {
	e := overflowNoEndpoint{
		overflow: l,
	}
	return e
}

// Capacity returns a reusable outcome expectation that checks the public capacity exposed by
// the located signal-overflow failure.
func (l DiagnosticSignalOverflowFailureLocator) Capacity(expected int) OutcomeExpectation {
	e := overflowCapacity{
		overflow: l,
		capacity: expected,
	}
	return e
}

// Buffered returns a reusable outcome expectation that checks the public buffered count exposed
// by the located signal-overflow failure.
func (l DiagnosticSignalOverflowFailureLocator) Buffered(expected int) OutcomeExpectation {
	e := overflowBuffered{
		overflow: l,
		buffered: expected,
	}
	return e
}

// DoesNotExist returns an outcome expectation that the located Diagnostic has no structured SignalOverflow failure
// payload.
// It tests absence of that diagnostic detail, not absence of the Diagnostic itself.
func (l DiagnosticSignalOverflowFailureLocator) DoesNotExist() OutcomeExpectation {
	e := overflowAbsent{
		overflow: l,
	}
	return e
}

func actionFailure(r resolution[row[cli.Diagnostic]]) resolution[cli.SignalActionFailure] {
	if r.status != resolutionFound {
		return r.project(cli.SignalActionFailure{}, r.subject)
	}
	value := r.value.record.SignalAction
	if value == nil {
		detail := observed(subjectSignalActionFailure, observationAbsent)
		result := resolution[cli.SignalActionFailure]{
			status:  resolutionAbsent,
			subject: r.subject,
			detail:  detail,
		}
		return result
	}
	return r.project(*value, r.subject)
}

func overflowFailure(r resolution[row[cli.Diagnostic]]) resolution[cli.SignalOverflowFailure] {
	if r.status != resolutionFound {
		return r.project(cli.SignalOverflowFailure{}, r.subject)
	}
	value := r.value.record.SignalOverflow
	if value == nil {
		result := resolution[cli.SignalOverflowFailure]{
			status:  resolutionAbsent,
			subject: r.subject,
			detail:  evaluationText("signal-overflow failure is absent"),
		}
		return result
	}
	return r.project(*value, r.subject)
}

type exactActionFailure struct {
	diagnostic DiagnosticLocator
	failure    cli.SignalActionFailure
}

func (exactActionFailure) inspectionExpectation() {}

func (exactActionFailure) completionExpectation() {}

func (exactActionFailure) diagnosticReportExpectation() {}

func (e exactActionFailure) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e exactActionFailure) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e exactActionFailure) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (exactActionFailure) requirement() evaluationField {
	return evaluationText("exact signal action failure")
}

func (e exactActionFailure) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e exactActionFailure) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	diagnostic := r.value.record
	if diagnostic.SignalAction == nil {
		witness := observed(subjectStructuredFailureDetail, observationAbsent)
		return disprovedResult(r.subject, expected, witness)
	}
	if equalSignalActionFailure(*diagnostic.SignalAction, e.failure) {
		return provedResult
	}
	witness := observed(subjectStructuredFailureDetail, observationDifferent)
	return disprovedResult(r.subject, expected, witness)
}

type exactOverflow struct {
	diagnostic DiagnosticLocator
	failure    cli.SignalOverflowFailure
}

func (exactOverflow) inspectionExpectation() {}

func (exactOverflow) completionExpectation() {}

func (exactOverflow) diagnosticReportExpectation() {}

func (e exactOverflow) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e exactOverflow) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (e exactOverflow) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.diagnostic.report(report)
	return e.evaluate(r)
}

func (exactOverflow) requirement() evaluationField {
	return evaluationText("exact signal overflow failure")
}

func (e exactOverflow) invalid() (evaluationResult, bool) {
	if subject, detail := e.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e exactOverflow) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	diagnostic := r.value.record
	if diagnostic.SignalOverflow == nil {
		witness := observed(subjectStructuredFailureDetail, observationAbsent)
		return disprovedResult(r.subject, expected, witness)
	}
	if *diagnostic.SignalOverflow == e.failure {
		return provedResult
	}
	witness := observed(subjectStructuredFailureDetail, observationDifferent)
	return disprovedResult(r.subject, expected, witness)
}

type actionFailurePolicyPresent struct {
	failure DiagnosticSignalActionFailureLocator
}

func (actionFailurePolicyPresent) inspectionExpectation() {}

func (actionFailurePolicyPresent) completionExpectation() {}

func (actionFailurePolicyPresent) diagnosticReportExpectation() {}

func (e actionFailurePolicyPresent) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.failure.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e actionFailurePolicyPresent) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.failure.diagnostic.report(report)
	return e.evaluate(r)
}

func (e actionFailurePolicyPresent) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.failure.diagnostic.report(report)
	return e.evaluate(r)
}

func (actionFailurePolicyPresent) requirement() evaluationField {
	return evaluationText("signal-action policy identity present")
}

func (e actionFailurePolicyPresent) invalid() (evaluationResult, bool) {
	if subject, detail := e.failure.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e actionFailurePolicyPresent) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := actionFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	failure := payload.value
	if failure.PolicyID != 0 {
		return provedResult
	}
	witness := evaluationText("policy identity is zero")
	return disprovedResult(r.subject, expected, witness)
}

type actionFailureIndex struct {
	failure DiagnosticSignalActionFailureLocator
	index   int
}

func (actionFailureIndex) inspectionExpectation() {}

func (actionFailureIndex) completionExpectation() {}

func (actionFailureIndex) diagnosticReportExpectation() {}

func (e actionFailureIndex) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.failure.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e actionFailureIndex) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.failure.diagnostic.report(report)
	return e.evaluate(r)
}

func (e actionFailureIndex) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.failure.diagnostic.report(report)
	return e.evaluate(r)
}

func (e actionFailureIndex) requirement() evaluationField {
	text := fmt.Sprintf("signal-action index=%d", e.index)
	return evaluationText(text)
}

func (e actionFailureIndex) invalid() (evaluationResult, bool) {
	if subject, detail := e.failure.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e actionFailureIndex) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := actionFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	failure := payload.value
	if failure.Index == e.index {
		return provedResult
	}
	text := fmt.Sprintf("index=%d", failure.Index)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type actionFailurePhase struct {
	failure DiagnosticSignalActionFailureLocator
	phase   cli.SignalPhase
}

func (actionFailurePhase) inspectionExpectation() {}

func (actionFailurePhase) completionExpectation() {}

func (actionFailurePhase) diagnosticReportExpectation() {}

func (e actionFailurePhase) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.failure.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e actionFailurePhase) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.failure.diagnostic.report(report)
	return e.evaluate(r)
}

func (e actionFailurePhase) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.failure.diagnostic.report(report)
	return e.evaluate(r)
}

func (e actionFailurePhase) requirement() evaluationField {
	text := fmt.Sprintf("signal-action phase=%v", e.phase)
	return evaluationText(text)
}

func (e actionFailurePhase) invalid() (evaluationResult, bool) {
	if subject, detail := e.failure.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e actionFailurePhase) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := actionFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	failure := payload.value
	if failure.Phase == e.phase {
		return provedResult
	}
	text := fmt.Sprintf("phase=%v", failure.Phase)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type actionFailurePath struct {
	failure DiagnosticSignalActionFailureLocator
	path    []string
}

func (actionFailurePath) inspectionExpectation() {}

func (actionFailurePath) completionExpectation() {}

func (actionFailurePath) diagnosticReportExpectation() {}

func (e actionFailurePath) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.failure.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e actionFailurePath) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.failure.diagnostic.report(report)
	return e.evaluate(r)
}

func (e actionFailurePath) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.failure.diagnostic.report(report)
	return e.evaluate(r)
}

func (e actionFailurePath) requirement() evaluationField {
	expectedPath := stringsField(e.path)
	name := evaluationText("signal-action command-path")
	expectedField := property(name, expectedPath)
	return expectedField
}

func (e actionFailurePath) invalid() (evaluationResult, bool) {
	if subject, detail := e.failure.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e actionFailurePath) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := actionFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	failure := payload.value
	field := stringsField(failure.CommandPath)
	name := evaluationText("command-path")
	observed := property(name, field)
	if slices.Equal(failure.CommandPath, e.path) {
		return provedResult
	}
	witness := observed
	return disprovedResult(r.subject, expected, witness)
}

type failedActionKind struct {
	action DiagnosticSignalActionLocator
	kind   cli.SignalActionKind
}

func (failedActionKind) inspectionExpectation() {}

func (failedActionKind) completionExpectation() {}

func (failedActionKind) diagnosticReportExpectation() {}

func (e failedActionKind) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.action.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e failedActionKind) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.action.diagnostic.report(report)
	return e.evaluate(r)
}

func (e failedActionKind) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.action.diagnostic.report(report)
	return e.evaluate(r)
}

func (e failedActionKind) requirement() evaluationField {
	text := fmt.Sprintf("signal action kind=%v", e.kind)
	return evaluationText(text)
}

func (e failedActionKind) invalid() (evaluationResult, bool) {
	if subject, detail := e.action.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e failedActionKind) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := actionFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	failure := payload.value
	if failure.Action.Kind == e.kind {
		return provedResult
	}
	text := fmt.Sprintf("kind=%v", failure.Action.Kind)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type failedActionName struct {
	action DiagnosticSignalActionLocator
	name   string
}

func (failedActionName) inspectionExpectation() {}

func (failedActionName) completionExpectation() {}

func (failedActionName) diagnosticReportExpectation() {}

func (e failedActionName) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.action.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e failedActionName) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.action.diagnostic.report(report)
	return e.evaluate(r)
}

func (e failedActionName) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.action.diagnostic.report(report)
	return e.evaluate(r)
}

func (e failedActionName) requirement() evaluationField {
	name := evaluationText("signal action name")
	value := quotedTextField(e.name)
	return property(name, value)
}

func (e failedActionName) invalid() (evaluationResult, bool) {
	if subject, detail := e.action.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e failedActionName) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := actionFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	failure := payload.value
	if failure.Action.Name == e.name {
		return provedResult
	}
	name := evaluationText("name")
	value := quotedTextField(failure.Action.Name)
	witness := property(name, value)
	return disprovedResult(r.subject, expected, witness)
}

type eventSignal struct {
	event  DiagnosticSignalEventLocator
	signal cli.Signal
}

func (eventSignal) inspectionExpectation() {}

func (eventSignal) completionExpectation() {}

func (eventSignal) diagnosticReportExpectation() {}

func (e eventSignal) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.event.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e eventSignal) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventSignal) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (eventSignal) requirement() evaluationField {
	return evaluationText("exact signal identity")
}

func (e eventSignal) invalid() (evaluationResult, bool) {
	if subject, detail := e.event.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e eventSignal) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := actionFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	failure := payload.value
	if failure.Event.Signal == e.signal {
		return provedResult
	}
	witness := evaluationText("different signal identity")
	return disprovedResult(r.subject, expected, witness)
}

type eventOrigin struct {
	event  DiagnosticSignalEventLocator
	origin cli.SignalOrigin
}

func (eventOrigin) inspectionExpectation() {}

func (eventOrigin) completionExpectation() {}

func (eventOrigin) diagnosticReportExpectation() {}

func (e eventOrigin) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.event.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e eventOrigin) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventOrigin) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventOrigin) requirement() evaluationField {
	text := fmt.Sprintf("origin=%v", e.origin)
	return evaluationText(text)
}

func (e eventOrigin) invalid() (evaluationResult, bool) {
	if subject, detail := e.event.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e eventOrigin) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := actionFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	failure := payload.value
	if failure.Event.Origin == e.origin {
		return provedResult
	}
	text := fmt.Sprintf("origin=%v", failure.Event.Origin)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type eventSender struct {
	event  DiagnosticSignalEventLocator
	sender cli.SignalSender
}

func (eventSender) inspectionExpectation() {}

func (eventSender) completionExpectation() {}

func (eventSender) diagnosticReportExpectation() {}

func (e eventSender) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.event.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e eventSender) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventSender) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventSender) requirement() evaluationField {
	expectedSender := signalSenderField(e.sender)
	name := evaluationText("sender")
	return property(name, expectedSender)
}

func (e eventSender) invalid() (evaluationResult, bool) {
	if subject, detail := e.event.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e eventSender) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := actionFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	failure := payload.value
	if failure.Event.Sender == nil {
		witness := evaluationText("sender is absent")
		return disprovedResult(r.subject, expected, witness)
	}
	field := signalSenderField(*failure.Event.Sender)
	name := evaluationText("sender")
	observed := property(name, field)
	if *failure.Event.Sender == e.sender {
		return provedResult
	}
	witness := observed
	return disprovedResult(r.subject, expected, witness)
}

type eventNoSender struct {
	event DiagnosticSignalEventLocator
}

func (eventNoSender) inspectionExpectation() {}

func (eventNoSender) completionExpectation() {}

func (eventNoSender) diagnosticReportExpectation() {}

func (e eventNoSender) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.event.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e eventNoSender) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventNoSender) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (eventNoSender) requirement() evaluationField {
	return evaluationText("sender absent")
}

func (e eventNoSender) invalid() (evaluationResult, bool) {
	if subject, detail := e.event.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e eventNoSender) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := actionFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	failure := payload.value
	if failure.Event.Sender == nil {
		return provedResult
	}
	witness := evaluationText("sender is present")
	return disprovedResult(r.subject, expected, witness)
}

type eventPhase struct {
	event DiagnosticSignalEventLocator
	phase cli.SignalPhase
}

func (eventPhase) inspectionExpectation() {}

func (eventPhase) completionExpectation() {}

func (eventPhase) diagnosticReportExpectation() {}

func (e eventPhase) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.event.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e eventPhase) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventPhase) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventPhase) requirement() evaluationField {
	text := fmt.Sprintf("phase=%v", e.phase)
	return evaluationText(text)
}

func (e eventPhase) invalid() (evaluationResult, bool) {
	if subject, detail := e.event.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e eventPhase) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := actionFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	failure := payload.value
	if failure.Event.Phase == e.phase {
		return provedResult
	}
	text := fmt.Sprintf("phase=%v", failure.Event.Phase)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type eventObservedAt struct {
	event DiagnosticSignalEventLocator
	time  time.Time
}

func (eventObservedAt) inspectionExpectation() {}

func (eventObservedAt) completionExpectation() {}

func (eventObservedAt) diagnosticReportExpectation() {}

func (e eventObservedAt) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.event.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e eventObservedAt) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventObservedAt) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventObservedAt) requirement() evaluationField {
	expectedTime := timeField{
		value: e.time,
	}
	name := evaluationText("observed-at")
	return property(name, expectedTime)
}

func (e eventObservedAt) invalid() (evaluationResult, bool) {
	if subject, detail := e.event.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e eventObservedAt) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := actionFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	failure := payload.value
	field := timeField{
		value: failure.Event.ObservedAt,
	}
	name := evaluationText("observed-at")
	observed := property(name, field)
	if failure.Event.ObservedAt.Equal(e.time) {
		return provedResult
	}
	witness := observed
	return disprovedResult(r.subject, expected, witness)
}

type eventFirstObservedAt struct {
	event DiagnosticSignalEventLocator
	time  time.Time
}

func (eventFirstObservedAt) inspectionExpectation() {}

func (eventFirstObservedAt) completionExpectation() {}

func (eventFirstObservedAt) diagnosticReportExpectation() {}

func (e eventFirstObservedAt) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.event.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e eventFirstObservedAt) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventFirstObservedAt) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventFirstObservedAt) requirement() evaluationField {
	expectedTime := timeField{
		value: e.time,
	}
	name := evaluationText("first-observed-at")
	return property(name, expectedTime)
}

func (e eventFirstObservedAt) invalid() (evaluationResult, bool) {
	if subject, detail := e.event.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e eventFirstObservedAt) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := actionFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	failure := payload.value
	field := timeField{
		value: failure.Event.FirstObservedAt,
	}
	name := evaluationText("first-observed-at")
	observed := property(name, field)
	if failure.Event.FirstObservedAt.Equal(e.time) {
		return provedResult
	}
	witness := observed
	return disprovedResult(r.subject, expected, witness)
}

type eventLastObservedAt struct {
	event DiagnosticSignalEventLocator
	time  time.Time
}

func (eventLastObservedAt) inspectionExpectation() {}

func (eventLastObservedAt) completionExpectation() {}

func (eventLastObservedAt) diagnosticReportExpectation() {}

func (e eventLastObservedAt) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.event.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e eventLastObservedAt) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventLastObservedAt) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventLastObservedAt) requirement() evaluationField {
	expectedTime := timeField{
		value: e.time,
	}
	name := evaluationText("last-observed-at")
	return property(name, expectedTime)
}

func (e eventLastObservedAt) invalid() (evaluationResult, bool) {
	if subject, detail := e.event.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e eventLastObservedAt) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := actionFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	failure := payload.value
	field := timeField{
		value: failure.Event.LastObservedAt,
	}
	name := evaluationText("last-observed-at")
	observed := property(name, field)
	if failure.Event.LastObservedAt.Equal(e.time) {
		return provedResult
	}
	witness := observed
	return disprovedResult(r.subject, expected, witness)
}

type eventFirstOccurrence struct {
	event      DiagnosticSignalEventLocator
	occurrence int
}

func (eventFirstOccurrence) inspectionExpectation() {}

func (eventFirstOccurrence) completionExpectation() {}

func (eventFirstOccurrence) diagnosticReportExpectation() {}

func (e eventFirstOccurrence) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.event.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e eventFirstOccurrence) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventFirstOccurrence) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventFirstOccurrence) requirement() evaluationField {
	text := fmt.Sprintf("first-occurrence=%d", e.occurrence)
	return evaluationText(text)
}

func (e eventFirstOccurrence) invalid() (evaluationResult, bool) {
	if subject, detail := e.event.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e eventFirstOccurrence) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := actionFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	failure := payload.value
	if failure.Event.FirstOccurrence == e.occurrence {
		return provedResult
	}
	text := fmt.Sprintf("first-occurrence=%d", failure.Event.FirstOccurrence)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type eventLastOccurrence struct {
	event      DiagnosticSignalEventLocator
	occurrence int
}

func (eventLastOccurrence) inspectionExpectation() {}

func (eventLastOccurrence) completionExpectation() {}

func (eventLastOccurrence) diagnosticReportExpectation() {}

func (e eventLastOccurrence) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.event.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e eventLastOccurrence) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventLastOccurrence) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventLastOccurrence) requirement() evaluationField {
	text := fmt.Sprintf("last-occurrence=%d", e.occurrence)
	return evaluationText(text)
}

func (e eventLastOccurrence) invalid() (evaluationResult, bool) {
	if subject, detail := e.event.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e eventLastOccurrence) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := actionFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	failure := payload.value
	if failure.Event.LastOccurrence == e.occurrence {
		return provedResult
	}
	text := fmt.Sprintf("last-occurrence=%d", failure.Event.LastOccurrence)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type eventBatchSize struct {
	event DiagnosticSignalEventLocator
	size  int
}

func (eventBatchSize) inspectionExpectation() {}

func (eventBatchSize) completionExpectation() {}

func (eventBatchSize) diagnosticReportExpectation() {}

func (e eventBatchSize) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.event.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e eventBatchSize) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventBatchSize) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.event.diagnostic.report(report)
	return e.evaluate(r)
}

func (e eventBatchSize) requirement() evaluationField {
	text := fmt.Sprintf("batch-size=%d", e.size)
	return evaluationText(text)
}

func (e eventBatchSize) invalid() (evaluationResult, bool) {
	if subject, detail := e.event.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e eventBatchSize) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := actionFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	failure := payload.value
	if failure.Event.BatchSize == e.size {
		return provedResult
	}
	text := fmt.Sprintf("batch-size=%d", failure.Event.BatchSize)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type overflowBoundary struct {
	overflow DiagnosticSignalOverflowFailureLocator
	boundary cli.SignalOverflowBoundary
}

func (overflowBoundary) inspectionExpectation() {}

func (overflowBoundary) completionExpectation() {}

func (overflowBoundary) diagnosticReportExpectation() {}

func (e overflowBoundary) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.overflow.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e overflowBoundary) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.overflow.diagnostic.report(report)
	return e.evaluate(r)
}

func (e overflowBoundary) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.overflow.diagnostic.report(report)
	return e.evaluate(r)
}

func (e overflowBoundary) requirement() evaluationField {
	text := fmt.Sprintf("overflow boundary=%v", e.boundary)
	return evaluationText(text)
}

func (e overflowBoundary) invalid() (evaluationResult, bool) {
	if subject, detail := e.overflow.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e overflowBoundary) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := overflowFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	overflow := payload.value
	if overflow.Boundary == e.boundary {
		return provedResult
	}
	text := fmt.Sprintf("boundary=%v", overflow.Boundary)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type overflowEndpointPresent struct {
	overflow DiagnosticSignalOverflowFailureLocator
}

func (overflowEndpointPresent) inspectionExpectation() {}

func (overflowEndpointPresent) completionExpectation() {}

func (overflowEndpointPresent) diagnosticReportExpectation() {}

func (e overflowEndpointPresent) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.overflow.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e overflowEndpointPresent) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.overflow.diagnostic.report(report)
	return e.evaluate(r)
}

func (e overflowEndpointPresent) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.overflow.diagnostic.report(report)
	return e.evaluate(r)
}

func (overflowEndpointPresent) requirement() evaluationField {
	return evaluationText("overflow endpoint identity present")
}

func (e overflowEndpointPresent) invalid() (evaluationResult, bool) {
	if subject, detail := e.overflow.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e overflowEndpointPresent) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := overflowFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	overflow := payload.value
	if overflow.EndpointID != 0 {
		return provedResult
	}
	witness := evaluationText("endpoint identity is zero")
	return disprovedResult(r.subject, expected, witness)
}

type overflowNoEndpoint struct {
	overflow DiagnosticSignalOverflowFailureLocator
}

func (overflowNoEndpoint) inspectionExpectation() {}

func (overflowNoEndpoint) completionExpectation() {}

func (overflowNoEndpoint) diagnosticReportExpectation() {}

func (e overflowNoEndpoint) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.overflow.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e overflowNoEndpoint) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.overflow.diagnostic.report(report)
	return e.evaluate(r)
}

func (e overflowNoEndpoint) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.overflow.diagnostic.report(report)
	return e.evaluate(r)
}

func (overflowNoEndpoint) requirement() evaluationField {
	return evaluationText("overflow endpoint absent")
}

func (e overflowNoEndpoint) invalid() (evaluationResult, bool) {
	if subject, detail := e.overflow.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e overflowNoEndpoint) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := overflowFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	overflow := payload.value
	if overflow.EndpointID == 0 {
		return provedResult
	}
	witness := evaluationText("endpoint relation is present")
	return disprovedResult(r.subject, expected, witness)
}

type overflowCapacity struct {
	overflow DiagnosticSignalOverflowFailureLocator
	capacity int
}

func (overflowCapacity) inspectionExpectation() {}

func (overflowCapacity) completionExpectation() {}

func (overflowCapacity) diagnosticReportExpectation() {}

func (e overflowCapacity) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.overflow.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e overflowCapacity) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.overflow.diagnostic.report(report)
	return e.evaluate(r)
}

func (e overflowCapacity) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.overflow.diagnostic.report(report)
	return e.evaluate(r)
}

func (e overflowCapacity) requirement() evaluationField {
	text := fmt.Sprintf("overflow capacity=%d", e.capacity)
	return evaluationText(text)
}

func (e overflowCapacity) invalid() (evaluationResult, bool) {
	if subject, detail := e.overflow.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e overflowCapacity) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := overflowFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	overflow := payload.value
	if overflow.Capacity == e.capacity {
		return provedResult
	}
	text := fmt.Sprintf("capacity=%d", overflow.Capacity)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type overflowBuffered struct {
	overflow DiagnosticSignalOverflowFailureLocator
	buffered int
}

func (overflowBuffered) inspectionExpectation() {}

func (overflowBuffered) completionExpectation() {}

func (overflowBuffered) diagnosticReportExpectation() {}

func (e overflowBuffered) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.overflow.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e overflowBuffered) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.overflow.diagnostic.report(report)
	return e.evaluate(r)
}

func (e overflowBuffered) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.overflow.diagnostic.report(report)
	return e.evaluate(r)
}

func (e overflowBuffered) requirement() evaluationField {
	text := fmt.Sprintf("overflow buffered=%d", e.buffered)
	return evaluationText(text)
}

func (e overflowBuffered) invalid() (evaluationResult, bool) {
	if subject, detail := e.overflow.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e overflowBuffered) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	payload := overflowFailure(r)
	if payload.status != resolutionFound {
		return payload.failure(expected)
	}
	overflow := payload.value
	if overflow.Buffered == e.buffered {
		return provedResult
	}
	text := fmt.Sprintf("buffered=%d", overflow.Buffered)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}

type overflowAbsent struct {
	overflow DiagnosticSignalOverflowFailureLocator
}

func (overflowAbsent) inspectionExpectation() {}

func (overflowAbsent) completionExpectation() {}

func (overflowAbsent) diagnosticReportExpectation() {}

func (e overflowAbsent) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.overflow.diagnostic.inspection(i)
	return e.evaluate(r)
}

func (e overflowAbsent) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.overflow.diagnostic.report(report)
	return e.evaluate(r)
}

func (e overflowAbsent) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.overflow.diagnostic.report(report)
	return e.evaluate(r)
}

func (overflowAbsent) requirement() evaluationField {
	return evaluationText("signal-overflow payload absent")
}

func (e overflowAbsent) invalid() (evaluationResult, bool) {
	if subject, detail := e.overflow.diagnostic.invalid(); detail != nil {
		expected := e.requirement()
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e overflowAbsent) evaluate(r resolution[row[cli.Diagnostic]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	diagnostic := r.value.record
	if diagnostic.SignalOverflow == nil {
		return provedResult
	}
	text := fmt.Sprintf("unexpected signal-overflow payload present (boundary=%v capacity=%d buffered=%d)", diagnostic.SignalOverflow.Boundary, diagnostic.SignalOverflow.Capacity, diagnostic.SignalOverflow.Buffered)
	witness := evaluationText(text)
	return disprovedResult(r.subject, expected, witness)
}
