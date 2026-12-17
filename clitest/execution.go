package clitest

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/abstractionsinc/commandment/cli"
)

// SignalIntegrationLocator identifies the operation-wide signal integration
// summary in Inspection for clitest semantic expectation. It describes validated
// source/host integration facts and does not subscribe to signals. Its zero
// value is invalid.
type SignalIntegrationLocator struct {
	_     [0]func()
	valid bool
}

// ExecutionAdmissionLocator identifies the operation-wide declarative execution-admission
// state in Inspection for clitest semantic expectation. It describes readiness and
// effective execution relationships; it is not an executable plan or trace. Its
// zero value is invalid.
type ExecutionAdmissionLocator struct {
	_     [0]func()
	valid bool
}

// MiddlewareLocator identifies one effective middleware entry in execution admission
// for clitest semantic expectation. Its zero value is invalid.
type MiddlewareLocator struct {
	_     [0]func()
	index int
	valid bool
}

// ExecutionAdmission returns the root locator for Inspection execution-admission state.
func ExecutionAdmission() ExecutionAdmissionLocator {
	l := ExecutionAdmissionLocator{
		valid: true,
	}
	return l
}

// SignalIntegration returns the root locator for Inspection signal-integration state.
func SignalIntegration() SignalIntegrationLocator {
	locator := SignalIntegrationLocator{
		valid: true,
	}
	return locator
}

// MiddlewareAt returns the middleware locator at index in the effective public middleware
// order.
func (l ExecutionAdmissionLocator) MiddlewareAt(index int) MiddlewareLocator {
	if !l.valid {
		return MiddlewareLocator{}
	}
	m := MiddlewareLocator{
		index: index,
		valid: true,
	}
	return m
}

// SignalPolicyAt returns the signal-policy locator at index in the effective execution-admission
// policy order.
func (l ExecutionAdmissionLocator) SignalPolicyAt(index int) SignalPolicyLocator {
	if !l.valid {
		return SignalPolicyLocator{}
	}
	coordinate := signalPolicyInAdmission{
		index: index,
	}
	state := SignalPolicyLocator{
		coordinate: coordinate,
	}
	return state
}

// SignalEndpointAt returns the signal-endpoint locator at index in the effective
// execution-admission endpoint order.
func (l ExecutionAdmissionLocator) SignalEndpointAt(index int) SignalEndpointLocator {
	if !l.valid {
		return SignalEndpointLocator{}
	}
	coordinate := endpointInAdmission{
		index: index,
	}
	state := SignalEndpointLocator{
		coordinate: coordinate,
	}
	return state
}

// Status returns an expectation that checks the declarative execution-admission status in
// Inspection.
func (l ExecutionAdmissionLocator) Status(status cli.ExecutionAdmissionStatus) InspectionExpectation {
	value := admissionStatus{
		locator: l,
		status:  status,
	}
	return value
}

// Ready returns an expectation that checks execution admission is Ready; it does not execute
// middleware or the handler.
func (l ExecutionAdmissionLocator) Ready() InspectionExpectation {
	value := admissionStatus{
		locator: l,
		status:  cli.ExecutionAdmissionReady,
	}
	return value
}

// Blocked returns an expectation that checks execution admission is Blocked; it does not
// manufacture an execution attempt.
func (l ExecutionAdmissionLocator) Blocked() InspectionExpectation {
	value := admissionStatus{
		locator: l,
		status:  cli.ExecutionAdmissionBlocked,
	}
	return value
}

// Handler returns an expectation that checks the selected handler belongs to the requested
// canonical command.
func (l ExecutionAdmissionLocator) Handler(command CommandLocator) InspectionExpectation {
	value := admissionHandler{
		locator: l,
		command: command,
	}
	return value
}

// MiddlewareExactly returns an expectation that checks the located execution admission has
// exactly the requested effective middleware entries in authoritative public order.
func (l ExecutionAdmissionLocator) MiddlewareExactly(middleware ...MiddlewareLocator) InspectionExpectation {
	middleware = slices.Clone(middleware)
	e := admissionMiddleware{
		admission: l,
		locators:  middleware,
	}
	return e
}

// SignalPoliciesExactly returns an expectation that checks the located execution admission has
// exactly the requested effective signal policies in authoritative public order.
func (l ExecutionAdmissionLocator) SignalPoliciesExactly(policies ...SignalPolicyLocator) InspectionExpectation {
	states := slices.Clone(policies)
	expectation := admissionPolicies{
		admission: l,
		locators:  states,
	}
	return expectation
}

// SignalEndpointsExactly returns an expectation that checks the located execution admission
// has exactly the requested effective signal endpoints in authoritative public order.
func (l ExecutionAdmissionLocator) SignalEndpointsExactly(endpoints ...SignalEndpointLocator) InspectionExpectation {
	states := slices.Clone(endpoints)
	expectation := admissionEndpoints{
		admission: l,
		locators:  states,
	}
	return expectation
}

// Status returns an expectation that checks the published signal-integration status.
func (l SignalIntegrationLocator) Status(status cli.SignalIntegrationStatus) InspectionExpectation {
	e := signalStatus{
		integration: l,
		status:      status,
	}
	return e
}

// Required returns an expectation that checks signal integration is required for the analyzed
// invocation.
func (l SignalIntegrationLocator) Required() InspectionExpectation {
	e := signalRequired{
		integration: l,
	}
	return e
}

// Supplied returns an expectation that checks a signal source integration was supplied for the
// analyzed invocation.
func (l SignalIntegrationLocator) Supplied() InspectionExpectation {
	e := signalSupplied{
		integration: l,
	}
	return e
}

// ResolvedSignalsExactly returns an expectation that checks the exact published
// resolved-signal sequence.
func (l SignalIntegrationLocator) ResolvedSignalsExactly(signals ...cli.Signal) InspectionExpectation {
	signals = slices.Clone(signals)
	e := resolvedSignals{
		integration: l,
		signals:     signals,
	}
	return e
}

// MissingSignalsExactly returns an expectation that checks the exact published missing-signal
// sequence.
func (l SignalIntegrationLocator) MissingSignalsExactly(signals ...cli.Signal) InspectionExpectation {
	signals = slices.Clone(signals)
	e := missingSignals{
		integration: l,
		signals:     signals,
	}
	return e
}

// RequiredSourceCapabilities returns an expectation that checks the exact source capabilities
// required by the analyzed invocation.
func (l SignalIntegrationLocator) RequiredSourceCapabilities(capabilities cli.SignalSourceCapabilities) InspectionExpectation {
	e := requiredSourceCapabilities{
		integration:  l,
		capabilities: capabilities,
	}
	return e
}

// MissingSourceCapabilities returns an expectation that checks the exact required source
// capabilities that the supplied integration lacks.
func (l SignalIntegrationLocator) MissingSourceCapabilities(capabilities cli.SignalSourceCapabilities) InspectionExpectation {
	e := missingSourceCapabilities{
		integration:  l,
		capabilities: capabilities,
	}
	return e
}

// RequiredHostCapabilities returns an expectation that checks the exact host capabilities
// required by the analyzed invocation.
func (l SignalIntegrationLocator) RequiredHostCapabilities(capabilities cli.SignalHostCapabilities) InspectionExpectation {
	e := requiredHostCapabilities{
		integration:  l,
		capabilities: capabilities,
	}
	return e
}

// MissingHostCapabilities returns an expectation that checks the exact required host
// capabilities that the host integration lacks.
func (l SignalIntegrationLocator) MissingHostCapabilities(capabilities cli.SignalHostCapabilities) InspectionExpectation {
	e := missingHostCapabilities{
		integration:  l,
		capabilities: capabilities,
	}
	return e
}

// AvailableHostCapabilities returns an Inspection expectation that the signal integration reports exactly the supplied
// available host-capability set.
func (l SignalIntegrationLocator) AvailableHostCapabilities(expected cli.SignalHostCapabilities) InspectionExpectation {
	e := availableHostCapabilities{
		integration:  l,
		capabilities: expected,
	}
	return e
}

// Scope returns an expectation that checks the located effective middleware has the requested
// public scope.
func (l MiddlewareLocator) Scope(scope cli.MiddlewareScope) InspectionExpectation {
	value := middlewareScope{
		locator: l,
		scope:   scope,
	}
	return value
}

// Command returns an expectation that checks the located effective middleware is owned by the
// requested canonical command.
func (l MiddlewareLocator) Command(command CommandLocator) InspectionExpectation {
	value := middlewareCommand{
		middleware: l,
		command:    command,
	}
	return value
}

type admissionStatus struct {
	locator ExecutionAdmissionLocator
	status  cli.ExecutionAdmissionStatus
}

type admissionHandler struct {
	locator ExecutionAdmissionLocator
	command CommandLocator
}

type middlewareScope struct {
	locator MiddlewareLocator
	scope   cli.MiddlewareScope
}

type middlewareCommand struct {
	middleware MiddlewareLocator
	command    CommandLocator
}

type admissionMiddleware struct {
	admission ExecutionAdmissionLocator
	locators  []MiddlewareLocator
}

type admissionPolicies struct {
	admission ExecutionAdmissionLocator
	locators  []SignalPolicyLocator
}

func executionAdmissionStageComplete(inspection cli.Inspection) bool {
	switch inspection.ExecutionAdmission.Status {
	case cli.ExecutionAdmissionReady, cli.ExecutionAdmissionNotApplicable, cli.ExecutionAdmissionNotRunnable:
		return true
	default:
		return false
	}
}

func (l MiddlewareLocator) inspection(i cli.Inspection) resolution[cli.MiddlewareInspection] {
	var r resolution[cli.MiddlewareInspection]
	text := fmt.Sprintf("execution admission middleware at index %d", l.index)
	r.subject = evaluationText(text)
	middleware := i.ExecutionAdmission.Middleware
	if l.index < len(middleware) {
		r.status = resolutionFound
		r.value = middleware[l.index]
		return r
	}
	if !executionAdmissionStageComplete(i) {
		r.status = resolutionNotProvable
		r.detail = evaluationText("effective middleware stage was not completed")
		return r
	}
	r.status = resolutionAbsent
	r.detail = evaluationText("middleware is absent")
	return r
}

func (admissionStatus) inspectionExpectation() {}

func (e admissionStatus) evaluateInspection(inspection cli.Inspection) evaluationResult {
	if inspection.ExecutionAdmission.Status == e.status {
		return provedResult
	}
	expectedText := fmt.Sprintf("status %v", e.status)
	expected := evaluationText(expectedText)
	actualText := fmt.Sprintf("status %v", inspection.ExecutionAdmission.Status)
	actual := evaluationText(actualText)
	subject := evaluationText("execution admission")
	return disprovedResult(subject, expected, actual)
}

func (e admissionStatus) invalid() (evaluationResult, bool) {
	text := fmt.Sprintf("status %v", e.status)
	requirement := evaluationText(text)
	return coordinateFailure(e.locator, requirement)
}

func (admissionHandler) inspectionExpectation() {}

func (e admissionHandler) evaluateInspection(inspection cli.Inspection) evaluationResult {
	id := e.command.admittedID(inspection)
	subject := evaluationText("execution admission")
	requirement := evaluationText("configured handler command")
	if id.status != resolutionFound {
		id.subject = subject
		return id.failure(requirement)
	}
	if inspection.ExecutionAdmission.HandlerCommand == id.value {
		return provedResult
	}
	expectedText := fmt.Sprintf("handler command %v", id.value)
	expected := evaluationText(expectedText)
	actualText := fmt.Sprintf("handler command %v", inspection.ExecutionAdmission.HandlerCommand)
	actual := evaluationText(actualText)
	return disprovedResult(subject, expected, actual)
}

func (e admissionHandler) invalid() (evaluationResult, bool) {
	requirement := evaluationText("configured handler command")
	if outcome, invalid := coordinateFailure(e.locator, requirement); invalid {
		return outcome, true
	}
	return coordinateFailure(e.command, requirement)
}

func (middlewareScope) inspectionExpectation() {}

func (e middlewareScope) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.locator.inspection(i)
	if r.status == resolutionFound && r.value.Scope == e.scope {
		return provedResult
	}
	text := fmt.Sprintf("scope %v", e.scope)
	expected := evaluationText(text)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	text = fmt.Sprintf("scope %v", r.value.Scope)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

func (e middlewareScope) invalid() (evaluationResult, bool) {
	text := fmt.Sprintf("scope %v", e.scope)
	requirement := evaluationText(text)
	return coordinateFailure(e.locator, requirement)
}

func (middlewareCommand) inspectionExpectation() {}

func (e middlewareCommand) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.middleware.inspection(i)
	expected := evaluationText("configured command")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	id := e.command.admittedID(i)
	if id.status != resolutionFound {
		id.subject = r.subject
		return id.failure(expected)
	}
	if r.value.Command == id.value {
		return provedResult
	}
	text := fmt.Sprintf("command %v", id.value)
	expected = evaluationText(text)
	text = fmt.Sprintf("command %v", r.value.Command)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

func (e middlewareCommand) invalid() (evaluationResult, bool) {
	requirement := evaluationText("configured command")
	if outcome, invalid := coordinateFailure(e.middleware, requirement); invalid {
		return outcome, true
	}
	name := evaluationText("execution admission middleware")
	subject := subjectAt(name, e.middleware.index)
	missing := observed(subjectCommand, observationInvalidLocator)
	return operandFailure(subject, requirement, missing, e.command)
}

func (admissionMiddleware) inspectionExpectation() {}

func (e admissionMiddleware) evaluateInspection(inspection cli.Inspection) evaluationResult {
	subject := evaluationText("execution admission middleware")
	if !executionAdmissionStageComplete(inspection) {
		expected := evaluationText("completed execution admission")
		actual := evaluationText("effective middleware stage was not completed")
		return notProvableResult(subject, expected, actual)
	}
	if len(inspection.ExecutionAdmission.Middleware) != len(e.locators) {
		expectedText := fmt.Sprintf("%d entries", len(e.locators))
		expected := evaluationText(expectedText)
		actualText := fmt.Sprintf("%d entries", len(inspection.ExecutionAdmission.Middleware))
		actual := evaluationText(actualText)
		return disprovedResult(subject, expected, actual)
	}
	for index, state := range e.locators {
		r := state.inspection(inspection)
		if r.status != resolutionFound {
			text := fmt.Sprintf("locator at position %d", index)
			expected := evaluationText(text)
			return disprovedResult(subject, expected, r.detail)
		}
		if state.index != index {
			want := fmt.Sprintf("middleware index %d", index)
			seen := fmt.Sprintf("locator resolves to index %d", state.index)
			expected := evaluationText(want)
			actual := evaluationText(seen)
			return disprovedResult(subject, expected, actual)
		}
	}
	return provedResult
}

func (e admissionMiddleware) invalid() (evaluationResult, bool) {
	requirement := evaluationText("execution admission middleware exact ordered collection")
	if outcome, invalid := coordinateFailure(e.admission, requirement); invalid {
		return outcome, true
	}
	subject := evaluationText("execution admission middleware")
	missing := evaluationText("invalid middleware locator")
	return listFailure(subject, requirement, missing, e.locators)
}

func (admissionPolicies) inspectionExpectation() {}

func (e admissionPolicies) evaluateInspection(inspection cli.Inspection) evaluationResult {
	label := evaluationText("execution admission signal policies")
	if !signalPlanEstablished(inspection.SignalSource.Status) {
		expected := evaluationText("completed signal plan")
		actual := evaluationText("signal planning was not completed")
		return notProvableResult(label, expected, actual)
	}
	resolve := func(l SignalPolicyLocator) resolution[cli.SignalPolicyID] {
		return l.inspectionID(inspection)
	}
	comparison := compareOrder(inspection.ExecutionAdmission.SignalPolicies, e.locators, resolve)
	expected := evaluationText("exact authoritative collection")
	return comparison.compareAs(label, expected, "policies")
}

func (e admissionPolicies) invalid() (evaluationResult, bool) {
	requirement := evaluationText("execution admission signal policies exact ordered collection")
	if outcome, invalid := coordinateFailure(e.admission, requirement); invalid {
		return outcome, true
	}
	subject := evaluationText("execution admission signal policies")
	missing := observed(subjectSignalPolicy, observationInvalidLocator)
	return listFailure(subject, requirement, missing, e.locators)
}

func (admissionEndpoints) inspectionExpectation() {}

func (e admissionEndpoints) evaluateInspection(inspection cli.Inspection) evaluationResult {
	label := evaluationText("execution admission signal endpoints")
	if !endpointsEstablished(inspection.SignalSource.Status) {
		expected := evaluationText("completed signal plan")
		actual := evaluationText("signal planning was not completed")
		return notProvableResult(label, expected, actual)
	}
	resolve := func(l SignalEndpointLocator) resolution[cli.SignalEndpointID] {
		r := l.inspectionID(inspection)
		subject := l.label()
		r.subject = relationCoordinate(subject)
		return r
	}
	comparison := compareOrder(inspection.ExecutionAdmission.SignalEndpoints, e.locators, resolve)
	expected := evaluationText("exact authoritative collection")
	return comparison.compareAs(label, expected, "endpoints")
}

const signalIntegrationPropertyRequirement = evaluationText("signal integration property")

//nolint:gochecknoglobals // immutable incomplete signal-integration evaluation result.
var signalIntegrationIncomplete = notProvableResult(evaluationText("signal integration"), evaluationText("authoritative signal integration"), evaluationText("signal planning or source resolution is incomplete"))

// Signal status is always published. A completed plan and an established
// source result are separate prerequisites for the other propositions.
func (l SignalIntegrationLocator) invalid() (evaluationField, evaluationField) {
	if l.valid {
		return nil, nil
	}
	return evaluationText("signal integration"), evaluationText("invalid signal integration locator")
}

func signalSourceEstablished(status cli.SignalIntegrationStatus) bool {
	return endpointsEstablished(status) || status == cli.SignalIntegrationStatusMissing
}

type signalStatus struct {
	integration SignalIntegrationLocator
	status      cli.SignalIntegrationStatus
}

func (signalStatus) inspectionExpectation() {}

func (e signalStatus) invalid() (evaluationResult, bool) {
	return coordinateFailure(e.integration, signalIntegrationPropertyRequirement)
}

func (e signalStatus) evaluateInspection(i cli.Inspection) evaluationResult {
	source := i.SignalSource
	if source.Status == e.status {
		return provedResult
	}
	text := fmt.Sprintf("status %v", e.status)
	expected := evaluationText(text)
	text = fmt.Sprintf("status %v", source.Status)
	actual := evaluationText(text)
	subject := evaluationText("signal integration")
	return disprovedResult(subject, expected, actual)
}

type signalRequired struct {
	integration SignalIntegrationLocator
}

func (signalRequired) inspectionExpectation() {}

func (e signalRequired) invalid() (evaluationResult, bool) {
	return coordinateFailure(e.integration, signalIntegrationPropertyRequirement)
}

func (e signalRequired) evaluateInspection(i cli.Inspection) evaluationResult {
	source := i.SignalSource
	if !signalPlanEstablished(source.Status) {
		return signalIntegrationIncomplete
	}
	if source.Required {
		return provedResult
	}
	expected := evaluationText("required")
	text := fmt.Sprintf("required=%t", source.Required)
	actual := evaluationText(text)
	subject := evaluationText("signal integration")
	return disprovedResult(subject, expected, actual)
}

type signalSupplied struct {
	integration SignalIntegrationLocator
}

func (signalSupplied) inspectionExpectation() {}

func (e signalSupplied) invalid() (evaluationResult, bool) {
	return coordinateFailure(e.integration, signalIntegrationPropertyRequirement)
}

func (e signalSupplied) evaluateInspection(i cli.Inspection) evaluationResult {
	source := i.SignalSource
	if !signalPlanEstablished(source.Status) {
		return signalIntegrationIncomplete
	}
	if source.Supplied {
		return provedResult
	}
	expected := evaluationText("supplied")
	text := fmt.Sprintf("supplied=%t", source.Supplied)
	actual := evaluationText(text)
	subject := evaluationText("signal integration")
	return disprovedResult(subject, expected, actual)
}

type resolvedSignals struct {
	integration SignalIntegrationLocator
	signals     []cli.Signal
}

func (resolvedSignals) inspectionExpectation() {}

func (e resolvedSignals) invalid() (evaluationResult, bool) {
	return coordinateFailure(e.integration, signalIntegrationPropertyRequirement)
}

func (e resolvedSignals) evaluateInspection(i cli.Inspection) evaluationResult {
	source := i.SignalSource
	if !signalSourceEstablished(source.Status) {
		return signalIntegrationIncomplete
	}
	if slices.Equal(source.ResolvedSignals, e.signals) {
		return provedResult
	}
	expected := evaluationText("exact resolved signals")
	text := fmt.Sprintf("%d resolved signals", len(source.ResolvedSignals))
	actual := evaluationText(text)
	subject := evaluationText("signal integration")
	return disprovedResult(subject, expected, actual)
}

type missingSignals struct {
	integration SignalIntegrationLocator
	signals     []cli.Signal
}

func (missingSignals) inspectionExpectation() {}

func (e missingSignals) invalid() (evaluationResult, bool) {
	return coordinateFailure(e.integration, signalIntegrationPropertyRequirement)
}

func (e missingSignals) evaluateInspection(i cli.Inspection) evaluationResult {
	source := i.SignalSource
	if !signalSourceEstablished(source.Status) {
		return signalIntegrationIncomplete
	}
	if slices.Equal(source.MissingSignals, e.signals) {
		return provedResult
	}
	expected := evaluationText("exact missing signals")
	text := fmt.Sprintf("%d missing signals", len(source.MissingSignals))
	actual := evaluationText(text)
	subject := evaluationText("signal integration")
	return disprovedResult(subject, expected, actual)
}

type requiredSourceCapabilities struct {
	integration  SignalIntegrationLocator
	capabilities cli.SignalSourceCapabilities
}

func (requiredSourceCapabilities) inspectionExpectation() {}

func (e requiredSourceCapabilities) invalid() (evaluationResult, bool) {
	return coordinateFailure(e.integration, signalIntegrationPropertyRequirement)
}

func (e requiredSourceCapabilities) evaluateInspection(i cli.Inspection) evaluationResult {
	source := i.SignalSource
	if !signalPlanEstablished(source.Status) {
		return signalIntegrationIncomplete
	}
	if source.RequiredSourceCapabilities == e.capabilities {
		return provedResult
	}
	text := fmt.Sprintf("required source capabilities %v", e.capabilities)
	expected := evaluationText(text)
	text = fmt.Sprintf("required source capabilities %v", source.RequiredSourceCapabilities)
	actual := evaluationText(text)
	subject := evaluationText("signal integration")
	return disprovedResult(subject, expected, actual)
}

type missingSourceCapabilities struct {
	integration  SignalIntegrationLocator
	capabilities cli.SignalSourceCapabilities
}

func (missingSourceCapabilities) inspectionExpectation() {}

func (e missingSourceCapabilities) invalid() (evaluationResult, bool) {
	return coordinateFailure(e.integration, signalIntegrationPropertyRequirement)
}

func (e missingSourceCapabilities) evaluateInspection(i cli.Inspection) evaluationResult {
	source := i.SignalSource
	if !signalSourceEstablished(source.Status) {
		return signalIntegrationIncomplete
	}
	if source.MissingSourceCapabilities == e.capabilities {
		return provedResult
	}
	text := fmt.Sprintf("missing source capabilities %v", e.capabilities)
	expected := evaluationText(text)
	text = fmt.Sprintf("missing source capabilities %v", source.MissingSourceCapabilities)
	actual := evaluationText(text)
	subject := evaluationText("signal integration")
	return disprovedResult(subject, expected, actual)
}

type requiredHostCapabilities struct {
	integration  SignalIntegrationLocator
	capabilities cli.SignalHostCapabilities
}

func (requiredHostCapabilities) inspectionExpectation() {}

func (e requiredHostCapabilities) invalid() (evaluationResult, bool) {
	return coordinateFailure(e.integration, signalIntegrationPropertyRequirement)
}

func (e requiredHostCapabilities) evaluateInspection(i cli.Inspection) evaluationResult {
	source := i.SignalSource
	if !signalPlanEstablished(source.Status) {
		return signalIntegrationIncomplete
	}
	if source.RequiredHostCapabilities == e.capabilities {
		return provedResult
	}
	text := fmt.Sprintf("required host capabilities %v", e.capabilities)
	expected := evaluationText(text)
	text = fmt.Sprintf("required host capabilities %v", source.RequiredHostCapabilities)
	actual := evaluationText(text)
	subject := evaluationText("signal integration")
	return disprovedResult(subject, expected, actual)
}

type missingHostCapabilities struct {
	integration  SignalIntegrationLocator
	capabilities cli.SignalHostCapabilities
}

func (missingHostCapabilities) inspectionExpectation() {}

func (e missingHostCapabilities) invalid() (evaluationResult, bool) {
	return coordinateFailure(e.integration, signalIntegrationPropertyRequirement)
}

func (e missingHostCapabilities) evaluateInspection(i cli.Inspection) evaluationResult {
	source := i.SignalSource
	if !signalSourceEstablished(source.Status) {
		return signalIntegrationIncomplete
	}
	if source.MissingHostCapabilities == e.capabilities {
		return provedResult
	}
	text := fmt.Sprintf("missing host capabilities %v", e.capabilities)
	expected := evaluationText(text)
	text = fmt.Sprintf("missing host capabilities %v", source.MissingHostCapabilities)
	actual := evaluationText(text)
	subject := evaluationText("signal integration")
	return disprovedResult(subject, expected, actual)
}

type availableHostCapabilities struct {
	integration  SignalIntegrationLocator
	capabilities cli.SignalHostCapabilities
}

func (availableHostCapabilities) inspectionExpectation() {}

func (e availableHostCapabilities) invalid() (evaluationResult, bool) {
	return coordinateFailure(e.integration, signalIntegrationPropertyRequirement)
}

func (e availableHostCapabilities) evaluateInspection(i cli.Inspection) evaluationResult {
	source := i.SignalSource
	if !signalPlanEstablished(source.Status) {
		return signalIntegrationIncomplete
	}
	if source.AvailableHostCapabilities == e.capabilities {
		return provedResult
	}
	text := fmt.Sprintf("available host capabilities %v", e.capabilities)
	expected := evaluationText(text)
	text = fmt.Sprintf("available host capabilities %v", source.AvailableHostCapabilities)
	actual := evaluationText(text)
	subject := evaluationText("signal integration")
	return disprovedResult(subject, expected, actual)
}

func signalPlanEstablished(status cli.SignalIntegrationStatus) bool {
	return endpointsEstablished(status) || status == cli.SignalIntegrationStatusMissing || status == cli.SignalIntegrationStatusFailed
}

func endpointsEstablished(status cli.SignalIntegrationStatus) bool {
	return status == cli.SignalIntegrationStatusReady || status == cli.SignalIntegrationStatusNotRequired || status == cli.SignalIntegrationStatusIncompatible
}

func (l ExecutionAdmissionLocator) invalid() (evaluationField, evaluationField) {
	if !l.valid {
		return evaluationText("execution admission"), evaluationText("invalid execution admission locator")
	}
	return nil, nil
}

func (l MiddlewareLocator) invalid() (evaluationField, evaluationField) {
	subject := evaluationText("middleware")
	detail := evaluationText("invalid middleware locator")
	if !l.valid {
		return subject, detail
	}
	if l.index < 0 {
		return subject, detail
	}
	return nil, nil
}

// ExecutionAccess declares the exact public execution-access relationships and
// facilities expected on one command. Value relationships use ValueLocator
// rather than raw IDs. The zero value expects no execution access.
type ExecutionAccess struct {
	Values         []ValueLocator
	OptionalValues []ValueLocator
	ValueStates    []ValueLocator

	Locale           bool
	CommandSelection bool
	CommandPath      bool
	WorkingDirectory bool

	Stdin  bool
	Stdout bool
	Stderr bool
}

// ExecutionAccessExactly snapshots expected and checks the exact command-owned
// execution-access declaration exposed by Schema, Reference, or Inspection.
func (l CommandLocator) ExecutionAccessExactly(expected ExecutionAccess) DeclarationExpectation {
	expected.Values = slices.Clone(expected.Values)
	expected.OptionalValues = slices.Clone(expected.OptionalValues)
	expected.ValueStates = slices.Clone(expected.ValueStates)
	e := commandExecutionAccess{
		command: l,
		access:  expected,
	}
	return e
}

type commandExecutionAccess struct {
	command CommandLocator
	access  ExecutionAccess
}

// All required identities resolve before ordinary differences are reported.
func (e commandExecutionAccess) compare(subject evaluationField, actual cli.ExecutionAccess, resolve func(ValueLocator) resolution[cli.ValueID]) evaluationResult {
	name := evaluationText("execution access")
	subject = qualifySubject(subject, name)
	values := compareOrder(actual.Values, e.access.Values, resolve)
	if values.unresolved != nil {
		member := evaluationText("Values")
		label := qualifySubject(subject, member)
		expected := evaluationText("resolvable expected access")
		return values.unresolved.result(label, expected)
	}
	optional := compareOrder(actual.OptionalValues, e.access.OptionalValues, resolve)
	if optional.unresolved != nil {
		member := evaluationText("OptionalValues")
		label := qualifySubject(subject, member)
		expected := evaluationText("resolvable expected access")
		return optional.unresolved.result(label, expected)
	}
	states := compareOrder(actual.ValueStates, e.access.ValueStates, resolve)
	if states.unresolved != nil {
		member := evaluationText("ValueStates")
		label := qualifySubject(subject, member)
		expected := evaluationText("resolvable expected access")
		return states.unresolved.result(label, expected)
	}
	if !values.matches() {
		name := evaluationText("Values")
		label := qualifySubject(subject, name)
		return values.difference(label, "values")
	}
	if !optional.matches() {
		name := evaluationText("OptionalValues")
		label := qualifySubject(subject, name)
		return optional.difference(label, "optional-values")
	}
	if !states.matches() {
		name := evaluationText("ValueStates")
		label := qualifySubject(subject, name)
		return states.difference(label, "value-states")
	}
	return e.facilities(subject, actual)
}

func (e commandExecutionAccess) facilities(subject evaluationField, actual cli.ExecutionAccess) evaluationResult {
	if e.access.Locale != actual.Locale {
		return facilityMismatch(subject, "Locale", e.access.Locale, actual.Locale)
	}
	if e.access.CommandSelection != actual.CommandSelection {
		return facilityMismatch(subject, "CommandSelection", e.access.CommandSelection, actual.CommandSelection)
	}
	if e.access.CommandPath != actual.CommandPath {
		return facilityMismatch(subject, "CommandPath", e.access.CommandPath, actual.CommandPath)
	}
	if e.access.WorkingDirectory != actual.WorkingDirectory {
		return facilityMismatch(subject, "WorkingDirectory", e.access.WorkingDirectory, actual.WorkingDirectory)
	}
	if e.access.Stdin != actual.Stdin {
		return facilityMismatch(subject, "Stdin", e.access.Stdin, actual.Stdin)
	}
	if e.access.Stdout != actual.Stdout {
		return facilityMismatch(subject, "Stdout", e.access.Stdout, actual.Stdout)
	}
	if e.access.Stderr != actual.Stderr {
		return facilityMismatch(subject, "Stderr", e.access.Stderr, actual.Stderr)
	}
	return provedResult
}

func facilityMismatch(subject evaluationField, name string, expected, actual bool) evaluationResult {
	field := evaluationText(name)
	subject = qualifySubject(subject, field)
	wantText := strconv.FormatBool(expected)
	want := evaluationText(wantText)
	seenText := strconv.FormatBool(actual)
	seen := evaluationText(seenText)
	return disprovedResult(subject, want, seen)
}

func (commandExecutionAccess) schemaExpectation() {}

func (commandExecutionAccess) referenceExpectation() {}

func (commandExecutionAccess) inspectionExpectation() {}

func (e commandExecutionAccess) evaluateSchema(a *cli.Schema) evaluationResult {
	command := e.command.schemaRecord(a)
	if command.status != resolutionFound {
		expected := evaluationText("execution access")
		return command.failure(expected)
	}
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.schemaID(a)
	}
	return e.compare(command.subject, command.value.Access, resolve)
}

func (e commandExecutionAccess) evaluateReference(a cli.Reference) evaluationResult {
	command := e.command.referenceRecord(a)
	if command.status != resolutionFound {
		expected := evaluationText("execution access")
		return command.failure(expected)
	}
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.referenceID(a)
	}
	return e.compare(command.subject, command.value.Access, resolve)
}

func (e commandExecutionAccess) evaluateInspection(a cli.Inspection) evaluationResult {
	command := e.command.inspectionRecord(a)
	if command.status != resolutionFound {
		expected := evaluationText("execution access")
		return command.failure(expected)
	}
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.inspectionID(a)
	}
	return e.compare(command.subject, command.value.Access, resolve)
}

func (e commandExecutionAccess) invalid() (evaluationResult, bool) {
	command := e.command.label()
	member := evaluationText("execution access")
	subject := qualifySubject(command, member)
	requirement := evaluationText("resolvable expected access")
	missing := observed(subjectCommand, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, e.command); invalid {
		return outcome, true
	}
	for _, list := range []struct {
		name   string
		states []ValueLocator
	}{
		{
			name:   "Values",
			states: e.access.Values,
		},
		{
			name:   "OptionalValues",
			states: e.access.OptionalValues,
		},
		{
			name:   "ValueStates",
			states: e.access.ValueStates,
		},
	} {
		qualifier := evaluationText(list.name)
		label := qualifySubject(subject, qualifier)
		detail := observed(subjectValue, observationInvalidLocator)
		if outcome, invalid := listFailure(label, requirement, detail, list.states); invalid {
			return outcome, true
		}
	}
	return evaluationResult{}, false
}
