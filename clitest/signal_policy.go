package clitest

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/abstractionsinc/commandment/cli"
)

// SignalSelectorLocator identifies the selector owned by one public signal policy. It checks
// only selector facts exposed by Commandment; expected collections retain exact public order,
// and the zero value is invalid.
type SignalSelectorLocator struct{ policy SignalPolicyLocator }

// SignalActionLocator identifies one public signal-policy action by its authoritative action
// index. It can follow the action's real endpoint and value relationships; it contains expectation
// coordinates, not runtime signal state, and its zero value is invalid.
type SignalActionLocator struct {
	policy SignalPolicyLocator
	index  int
}

// SignalPolicyLocator identifies one signal-policy declaration or effective
// policy record for clitest semantic expectation. Its zero value is invalid.
type SignalPolicyLocator struct {
	_          [0]func()
	coordinate signalPolicyCoordinate
}

// SignalEndpointLocator identifies one signal-endpoint declaration or effective
// endpoint record for clitest semantic expectation. Its zero value is invalid.
type SignalEndpointLocator struct {
	_          [0]func()
	coordinate endpointCoordinate
}

// SignalEndpointCount returns a reusable static declaration expectation that checks the number
// of public signal endpoints in the exact Schema or Reference observation.
func SignalEndpointCount(expected int) StaticDeclarationExpectation {
	expectation := endpointCount{
		expected: expected,
	}
	return expectation
}

// InspectionObservedSignalEndpointCount returns an Inspection expectation for the number of signal endpoints present in
// the returned SignalEndpoints map.
// It is an observed host-integration count; endpoint status and integration readiness are separate public facts.
func InspectionObservedSignalEndpointCount(expected int) InspectionExpectation {
	return observedEndpointCount(expected)
}

// InspectionSignalEndpoint returns a signal-endpoint locator selecting exactly one observed endpoint with status.
// Because status is not an identity, multiple matching endpoints are ambiguous and the expectation fails instead of depending
// on map iteration order.
func InspectionSignalEndpoint(status cli.SignalEndpointStatus) SignalEndpointLocator {
	coordinate := endpointByStatus{
		status: status,
	}
	state := SignalEndpointLocator{
		coordinate: coordinate,
	}
	return state
}

// SignalPolicyByID returns a locator for the exact public SignalPolicyID in the observation
// being evaluated.
func SignalPolicyByID(id cli.SignalPolicyID) SignalPolicyLocator {
	coordinate := signalPolicyByID{
		id: id,
	}
	state := SignalPolicyLocator{
		coordinate: coordinate,
	}
	return state
}

// SignalEndpointByID returns a locator for the exact public SignalEndpointID in the
// observation being evaluated.
func SignalEndpointByID(id cli.SignalEndpointID) SignalEndpointLocator {
	coordinate := endpointByID{
		id: id,
	}
	state := SignalEndpointLocator{
		coordinate: coordinate,
	}
	return state
}

// SignalPolicyAt returns a locator for the signal policy at index in the located command's
// authoritative public signal-policy order.
func (l CommandLocator) SignalPolicyAt(index int) SignalPolicyLocator {
	coordinate := signalPolicyInCommand{
		command: l,
		index:   index,
	}
	state := SignalPolicyLocator{
		coordinate: coordinate,
	}
	return state
}

// Activation returns a locator that follows the public activation relationship from the located
// signal policy. The returned locator carries locator coordinates, not observed state.
func (l SignalPolicyLocator) Activation() ConditionExpressionLocator {
	state := &expressionFromSignal{
		signalPolicy: l,
	}
	expression := ConditionExpressionLocator{
		coordinate: state,
	}
	return expression
}

// Selector returns a locator that follows the public selector relationship from the located
// signal policy. The returned locator carries locator coordinates, not observed state.
func (l SignalPolicyLocator) Selector() SignalSelectorLocator {
	selector := SignalSelectorLocator{
		policy: l,
	}
	return selector
}

// Occurrence returns a reusable declaration expectation that checks the public occurrence range
// exposed by the located signal policy.
func (l SignalPolicyLocator) Occurrence(expected cli.SignalOccurrenceRange) DeclarationExpectation {
	value := signalPolicyOccurrence{
		locator:  l,
		expected: expected,
	}
	return value
}

// Aggregation returns a reusable declaration expectation that checks the public aggregation
// mode exposed by the located signal policy.
func (l SignalPolicyLocator) Aggregation(expected cli.SignalAggregation) DeclarationExpectation {
	value := signalPolicyAggregation{
		locator:  l,
		expected: expected,
	}
	return value
}

// Deferred returns a reusable declaration expectation that checks the public deferred state
// exposed by the located signal policy.
func (l SignalPolicyLocator) Deferred() DeclarationExpectation {
	value := signalPolicyDeferred{
		locator:  l,
		expected: true,
	}
	return value
}

// NotDeferred returns a reusable declaration expectation that checks the located signal policy
// is not deferred.
func (l SignalPolicyLocator) NotDeferred() DeclarationExpectation {
	value := signalPolicyDeferred{
		locator:  l,
		expected: false,
	}
	return value
}

// ContinuesMatching returns a reusable declaration expectation that checks the public
// continue-matching state exposed by the located signal policy.
func (l SignalPolicyLocator) ContinuesMatching() DeclarationExpectation {
	value := signalPolicyContinueMatching{
		locator:  l,
		expected: true,
	}
	return value
}

// StopsMatching returns a reusable declaration expectation that checks the public stop-matching
// state exposed by the located signal policy.
func (l SignalPolicyLocator) StopsMatching() DeclarationExpectation {
	value := signalPolicyContinueMatching{
		locator:  l,
		expected: false,
	}
	return value
}

// Hint returns a reusable declaration expectation that checks the public hint exposed by the
// located signal policy.
func (l SignalPolicyLocator) Hint(expected string) DeclarationExpectation {
	value := signalPolicyHint{
		locator:  l,
		expected: expected,
	}
	return value
}

// ActionCount returns a reusable declaration expectation that checks the action count exposed
// by the located signal policy.
func (l SignalPolicyLocator) ActionCount(expected int) DeclarationExpectation {
	value := signalPolicyActionCount{
		locator:  l,
		expected: expected,
	}
	return value
}

// ActionAt returns a locator for the action at the supplied public ordered index of the located
// signal policy. It does not search for or silently choose a first match.
func (l SignalPolicyLocator) ActionAt(index int) SignalActionLocator {
	action := SignalActionLocator{
		policy: l,
		index:  index,
	}
	return action
}

// Origin returns an expectation that checks the located signal policy has the
// framework-established DeclarationOrigin expected.
func (l SignalPolicyLocator) Origin(expected cli.DeclarationOrigin) DeclarationExpectation {
	value := signalPolicyOrigin{
		locator:  l,
		expected: expected,
	}
	return value
}

// Exists returns an expectation that checks the located signal policy exists in the relevant
// public declaration observation.
func (l SignalPolicyLocator) Exists() DeclarationExpectation {
	e := signalPolicyExistence{
		locator:  l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located signal policy is absent from a
// complete relevant public declaration domain; incomplete observation cannot manufacture
// absence.
func (l SignalPolicyLocator) DoesNotExist() DeclarationExpectation {
	e := signalPolicyExistence{
		locator:  l,
		expected: false,
	}
	return e
}

// Reachability returns an expectation that checks the signal policy has the requested declared
// reachability.
func (l SignalPolicyLocator) Reachability(v cli.Reachability) DeclarationExpectation {
	value := signalPolicyReachability{
		locator:  l,
		expected: v,
	}
	return value
}

// Available returns an expectation that checks the located signal policy is effective and
// available in the public Reference observation.
func (l SignalPolicyLocator) Available() ReferenceExpectation {
	value := signalPolicyAvailability{
		locator:  l,
		expected: true,
	}
	return value
}

// Unavailable returns an expectation that checks the located signal policy is unavailable in
// the public Reference observation.
func (l SignalPolicyLocator) Unavailable() ReferenceExpectation {
	value := signalPolicyAvailability{
		locator:  l,
		expected: false,
	}
	return value
}

// Visible returns an expectation that checks the located signal policy is visible in the
// public Reference observation.
func (l SignalPolicyLocator) Visible() ReferenceExpectation {
	value := signalPolicyVisibility{
		locator:  l,
		expected: true,
	}
	return value
}

// NotVisible returns an expectation that checks the located signal policy is not visible in
// the public Reference observation.
func (l SignalPolicyLocator) NotVisible() ReferenceExpectation {
	value := signalPolicyVisibility{
		locator:  l,
		expected: false,
	}
	return value
}

// Status returns an expectation that checks the signal policy's invocation-time status.
func (l SignalPolicyLocator) Status(status cli.SignalPolicyStatus) InspectionExpectation {
	value := signalPolicyStatus{
		locator: l,
		status:  status,
	}
	return value
}

// ActivationOutcome returns an expectation that checks the signal policy's activation
// evaluation outcome.
func (l SignalPolicyLocator) ActivationOutcome(outcome cli.EvaluationOutcome) InspectionExpectation {
	value := signalPolicyActivationOutcome{
		locator: l,
		outcome: outcome,
	}
	return value
}

// RequiredSourceCapabilities returns an expectation that checks the policy declares exactly
// the requested signal-source capabilities.
func (l SignalPolicyLocator) RequiredSourceCapabilities(v cli.SignalSourceCapabilities) DeclarationExpectation {
	value := signalPolicySourceCapabilities{
		locator:  l,
		expected: v,
	}
	return value
}

// RequiredHostCapabilities returns an expectation that checks the policy declares exactly the
// requested signal-host capabilities.
func (l SignalPolicyLocator) RequiredHostCapabilities(v cli.SignalHostCapabilities) DeclarationExpectation {
	value := signalPolicyHostCapabilities{
		locator:  l,
		expected: v,
	}
	return value
}

// Sensitive returns an expectation that checks the signal policy is declared sensitive; expectation
// failures preserve redaction.
func (l SignalPolicyLocator) Sensitive() DeclarationExpectation {
	value := signalPolicySensitive{
		locator: l,
	}
	return value
}

// Kind returns a reusable declaration expectation that checks the public kind exposed by the
// located signal selector.
func (l SignalSelectorLocator) Kind(expected cli.SignalSelectorKind) DeclarationExpectation {
	value := signalSelectorKind{
		selector: l,
		kind:     expected,
	}
	return value
}

// SignalsExactly returns a reusable declaration expectation that checks the complete signal
// list exactly in authoritative public order.
func (l SignalSelectorLocator) SignalsExactly(expected ...cli.Signal) DeclarationExpectation {
	expected = slices.Clone(expected)
	value := signalSelectorSignals{
		selector: l,
		signals:  expected,
	}
	return value
}

// ExcludedSignalsExactly returns a reusable declaration expectation that checks the complete
// excluded-signal list exactly in authoritative public order.
func (l SignalSelectorLocator) ExcludedSignalsExactly(expected ...cli.Signal) DeclarationExpectation {
	expected = slices.Clone(expected)
	value := signalSelectorExcludedSignals{
		selector: l,
		signals:  expected,
	}
	return value
}

// OriginsExactly returns a reusable declaration expectation that checks the complete origin
// list exactly in authoritative public order.
func (l SignalSelectorLocator) OriginsExactly(expected ...cli.SignalOrigin) DeclarationExpectation {
	expected = slices.Clone(expected)
	value := signalSelectorOrigins{
		selector: l,
		origins:  expected,
	}
	return value
}

// ExcludedOriginsExactly returns a reusable declaration expectation that checks the complete
// excluded-origin list exactly in authoritative public order.
func (l SignalSelectorLocator) ExcludedOriginsExactly(expected ...cli.SignalOrigin) DeclarationExpectation {
	expected = slices.Clone(expected)
	value := signalSelectorExcludedOrigins{
		selector: l,
		origins:  expected,
	}
	return value
}

// ExcludedSender returns a reusable declaration expectation that checks the public excluded
// sender exposed by the located signal selector.
func (l SignalSelectorLocator) ExcludedSender(expected string) DeclarationExpectation {
	value := signalSelectorExcludedSender{
		selector: l,
		sender:   expected,
	}
	return value
}

// PhasesExactly returns a reusable declaration expectation that checks the complete phase list
// exactly in authoritative public order.
func (l SignalSelectorLocator) PhasesExactly(expected ...cli.SignalPhase) DeclarationExpectation {
	expected = slices.Clone(expected)
	value := signalSelectorPhases{
		selector: l,
		phases:   expected,
	}
	return value
}

// Kind returns a reusable declaration expectation that checks the public kind exposed by the
// located signal action.
func (l SignalActionLocator) Kind(expected cli.SignalActionKind) DeclarationExpectation {
	value := signalActionKind{
		action: l,
		kind:   expected,
	}
	return value
}

// Name returns a reusable declaration expectation that checks the public name exposed by the
// located signal action.
func (l SignalActionLocator) Name(expected string) DeclarationExpectation {
	value := signalActionName{
		action: l,
		name:   expected,
	}
	return value
}

// Signal returns a reusable declaration expectation that checks the public signal exposed by
// the located signal action.
func (l SignalActionLocator) Signal(expected cli.Signal) DeclarationExpectation {
	value := signalActionSignal{
		action: l,
		signal: expected,
	}
	return value
}

// SignalRedacted returns a reusable declaration expectation that checks the public
// signal-redacted state exposed by the located signal action.
func (l SignalActionLocator) SignalRedacted() DeclarationExpectation {
	value := signalActionSignalRedacted{
		action:   l,
		expected: true,
	}
	return value
}

// Delayed returns a reusable declaration expectation that checks the public delayed state
// exposed by the located signal action.
func (l SignalActionLocator) Delayed() DeclarationExpectation {
	value := signalActionDelayed{
		action:   l,
		expected: true,
	}
	return value
}

// Immediate returns a reusable declaration expectation that checks the public immediate state
// exposed by the located signal action.
func (l SignalActionLocator) Immediate() DeclarationExpectation {
	value := signalActionDelayed{
		action: l,
	}
	return value
}

// Delay returns a reusable declaration expectation that checks the public delay exposed by the
// located signal action.
func (l SignalActionLocator) Delay(expected time.Duration) DeclarationExpectation {
	value := signalActionDelay{
		action: l,
		delay:  expected,
	}
	return value
}

// DelayRedacted returns a reusable declaration expectation that checks the public
// delay-redacted state exposed by the located signal action.
func (l SignalActionLocator) DelayRedacted() DeclarationExpectation {
	value := signalActionDelayRedacted{
		action:   l,
		expected: true,
	}
	return value
}

// ExitCode returns a reusable declaration expectation that checks the public exit code exposed
// by the located signal action.
func (l SignalActionLocator) ExitCode(expected int) DeclarationExpectation {
	value := signalActionExitCode{
		action: l,
		code:   expected,
	}
	return value
}

// Sensitive returns a reusable declaration expectation that checks the located signal action is
// marked sensitive. Expectation failures preserve Commandment redaction boundaries.
func (l SignalActionLocator) Sensitive() DeclarationExpectation {
	value := signalActionSensitive{
		action:   l,
		expected: true,
	}
	return value
}

// SignalEndpoint returns a locator by following the public endpoint identity carried by the
// located signal action. The returned locator does not invent an endpoint when that
// relationship is absent.
func (l SignalActionLocator) SignalEndpoint() SignalEndpointLocator {
	coordinate := endpointByAction{
		policy:      l.policy,
		actionIndex: l.index,
	}
	state := SignalEndpointLocator{
		coordinate: coordinate,
	}
	return state
}

// Endpoint returns a declaration expectation that checks the signal action's public EndpointID
// resolves to the same signal-endpoint identity as the expected locator.
func (l SignalActionLocator) Endpoint(expected SignalEndpointLocator) DeclarationExpectation {
	value := signalActionEndpoint{
		locator:  l,
		expected: expected,
	}
	return value
}

// SignalValue returns a declaration expectation that checks the action's signal-value
// relationship resolves to the same public value identity as the expected locator.
func (l SignalActionLocator) SignalValue(expected ValueLocator) DeclarationExpectation {
	value := signalActionSignalValue{
		action: l,
		value:  expected,
	}
	return value
}

// DelayValue returns a declaration expectation that checks the action's delay-value
// relationship resolves to the same public value identity as the expected locator.
func (l SignalActionLocator) DelayValue(expected ValueLocator) DeclarationExpectation {
	value := signalActionDelayValue{
		action: l,
		value:  expected,
	}
	return value
}

// Capacity returns a reusable declaration expectation that checks the public capacity exposed
// by the located signal endpoint.
func (l SignalEndpointLocator) Capacity(expected int) DeclarationExpectation {
	value := endpointCapacity{
		locator:  l,
		expected: expected,
	}
	return value
}

// Origin returns an expectation that checks the located signal endpoint has the
// framework-established DeclarationOrigin expected.
func (l SignalEndpointLocator) Origin(expected cli.DeclarationOrigin) DeclarationExpectation {
	value := endpointOrigin{
		locator:  l,
		expected: expected,
	}
	return value
}

// Exists returns an expectation that checks the located signal endpoint exists in the relevant
// public declaration observation.
func (l SignalEndpointLocator) Exists() DeclarationExpectation {
	e := endpointExistence{
		locator:  l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located signal endpoint is absent from a
// complete relevant public declaration domain; incomplete observation cannot manufacture
// absence.
func (l SignalEndpointLocator) DoesNotExist() DeclarationExpectation {
	e := endpointExistence{
		locator:  l,
		expected: false,
	}
	return e
}

// Status returns an expectation that checks the signal endpoint's invocation-time status.
func (l SignalEndpointLocator) Status(status cli.SignalEndpointStatus) InspectionExpectation {
	value := endpointStatus{
		locator: l,
		status:  status,
	}
	return value
}

// EffectivePoliciesExactly returns an expectation that checks the endpoint has exactly the
// requested effective signal policies in authoritative public order.
func (l SignalEndpointLocator) EffectivePoliciesExactly(policies ...SignalPolicyLocator) InspectionExpectation {
	states := slices.Clone(policies)
	e := endpointPoliciesExact{
		locator:  l,
		relation: effectiveEndpointPolicies{},
		states:   states,
	}
	return e
}

// BlockedPoliciesExactly returns an expectation that checks the endpoint has exactly the
// requested blocked signal policies in authoritative public order.
func (l SignalEndpointLocator) BlockedPoliciesExactly(policies ...SignalPolicyLocator) InspectionExpectation {
	states := slices.Clone(policies)
	e := endpointPoliciesExact{
		locator:  l,
		relation: blockedEndpointPolicies{},
		states:   states,
	}
	return e
}

type endpointCount struct{ expected int }

type admissionEndpoints struct {
	admission ExecutionAdmissionLocator
	locators  []SignalEndpointLocator
}

type signalPolicyStatus struct {
	locator SignalPolicyLocator
	status  cli.SignalPolicyStatus
}

type signalPolicyActivationOutcome struct {
	locator SignalPolicyLocator
	outcome cli.EvaluationOutcome
}

type endpointStatus struct {
	locator SignalEndpointLocator
	status  cli.SignalEndpointStatus
}

// These relations select different authoritative ordered collections.
// Carry the selected relation as a typed operation, not a positional mode.
type endpointPolicyRelation interface {
	ids(endpoint cli.SignalEndpointInspection) []cli.SignalPolicyID
	name() string
}

type (
	effectiveEndpointPolicies struct{}
	blockedEndpointPolicies   struct{}
)

func (effectiveEndpointPolicies) ids(endpoint cli.SignalEndpointInspection) []cli.SignalPolicyID {
	return endpoint.EffectivePolicies
}

func (blockedEndpointPolicies) ids(endpoint cli.SignalEndpointInspection) []cli.SignalPolicyID {
	return endpoint.BlockedPolicies
}

func (effectiveEndpointPolicies) name() string { return "effective" }
func (blockedEndpointPolicies) name() string   { return blockedLabel }

type endpointPoliciesExact struct {
	locator  SignalEndpointLocator
	relation endpointPolicyRelation
	states   []SignalPolicyLocator
}

type observedEndpointCount int

// A policy coordinate is either exact, command-order, or execution-order.
type signalPolicyCoordinate interface{ signalPolicyCoordinate() }

type (
	signalPolicyByID      struct{ id cli.SignalPolicyID }
	signalPolicyInCommand struct {
		command CommandLocator
		index   int
	}
	signalPolicyInAdmission struct{ index int }
)

func (signalPolicyByID) signalPolicyCoordinate()        {}
func (signalPolicyInCommand) signalPolicyCoordinate()   {}
func (signalPolicyInAdmission) signalPolicyCoordinate() {}

// An endpoint status is an observed selector, not a declaration identity.
// The action coordinate retains its real policy parent and action index.
type endpointCoordinate interface{ endpointCoordinate() }

type (
	endpointByID        struct{ id cli.SignalEndpointID }
	endpointByStatus    struct{ status cli.SignalEndpointStatus }
	endpointInAdmission struct{ index int }
	endpointByAction    struct {
		policy      SignalPolicyLocator
		actionIndex int
	}
)

func (endpointByID) endpointCoordinate()        {}
func (endpointByStatus) endpointCoordinate()    {}
func (endpointInAdmission) endpointCoordinate() {}
func (endpointByAction) endpointCoordinate()    {}

func (l SignalEndpointLocator) isAction() bool {
	if l.coordinate == nil {
		return false
	}
	_, ok := l.coordinate.(endpointByAction)
	return ok
}

type signalPolicyReachability struct {
	locator  SignalPolicyLocator
	expected cli.Reachability
}

type signalPolicySensitive struct {
	locator SignalPolicyLocator
}

type signalPolicySourceCapabilities struct {
	locator  SignalPolicyLocator
	expected cli.SignalSourceCapabilities
}

type signalPolicyHostCapabilities struct {
	locator  SignalPolicyLocator
	expected cli.SignalHostCapabilities
}

type signalPolicyAvailability struct {
	locator  SignalPolicyLocator
	expected bool
}

type signalPolicyVisibility struct {
	locator  SignalPolicyLocator
	expected bool
}

type signalPolicyOccurrence struct {
	locator  SignalPolicyLocator
	expected cli.SignalOccurrenceRange
}

type signalPolicyAggregation struct {
	locator  SignalPolicyLocator
	expected cli.SignalAggregation
}

type signalPolicyDeferred struct {
	locator  SignalPolicyLocator
	expected bool
}

type signalPolicyContinueMatching struct {
	locator  SignalPolicyLocator
	expected bool
}

type signalPolicyHint struct {
	locator  SignalPolicyLocator
	expected string
}

type signalPolicyActionCount struct {
	locator  SignalPolicyLocator
	expected int
}

type signalPolicyOrigin struct {
	locator  SignalPolicyLocator
	expected cli.DeclarationOrigin
}

type endpointCapacity struct {
	locator  SignalEndpointLocator
	expected int
}

type endpointOrigin struct {
	locator  SignalEndpointLocator
	expected cli.DeclarationOrigin
}

// Property checks own only their permitted typed selector or action payload.
type signalActionEndpoint struct {
	locator  SignalActionLocator
	expected SignalEndpointLocator
}

// actionAt selects an action from an established policy's action order.
func actionAt(actions []cli.SignalAction, index int) resolution[cli.SignalAction] {
	if index < 0 {
		detail := observed(subjectSignalAction, observationInvalidLocator)
		r := resolution[cli.SignalAction]{
			status: resolutionInvalid,
			detail: detail,
		}
		return r
	}
	r := resolution[[]cli.SignalAction]{
		status: resolutionFound,
		value:  actions,
	}
	absent := observed(subjectSignalAction, observationAbsent)
	return selectAt(r, index, absent)
}

func (l SignalActionLocator) schema(s *cli.Schema) resolution[cli.SignalAction] {
	if l.index < 0 {
		detail := observed(subjectSignalAction, observationInvalidLocator)
		r := resolution[cli.SignalAction]{
			status: resolutionInvalid,
			detail: detail,
		}
		return r
	}
	if subject, detail := l.policy.invalid(); detail != nil {
		subject = indexedSubject(subjectSignalAction, l.index, subject)
		r := resolution[cli.SignalAction]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.schemaRecord(s)
}

func (l SignalActionLocator) schemaRecord(s *cli.Schema) resolution[cli.SignalAction] {
	policy := l.policy.schemaMember(s)
	subject := indexedSubject(subjectSignalAction, l.index, policy.subject)
	actions := policy.project(policy.value.Actions, subject)
	absent := observed(subjectSignalAction, observationAbsent)
	return selectAt(actions, l.index, absent)
}

func (l SignalActionLocator) reference(ref cli.Reference) resolution[cli.SignalAction] {
	if l.index < 0 {
		detail := observed(subjectSignalAction, observationInvalidLocator)
		r := resolution[cli.SignalAction]{
			status: resolutionInvalid,
			detail: detail,
		}
		return r
	}
	if subject, detail := l.policy.invalid(); detail != nil {
		subject = indexedSubject(subjectSignalAction, l.index, subject)
		r := resolution[cli.SignalAction]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.referenceRecord(ref)
}

func (l SignalActionLocator) referenceRecord(ref cli.Reference) resolution[cli.SignalAction] {
	policy := l.policy.referenceMember(ref)
	subject := indexedSubject(subjectSignalAction, l.index, policy.subject)
	actions := policy.project(policy.value.Actions, subject)
	absent := observed(subjectSignalAction, observationAbsent)
	return selectAt(actions, l.index, absent)
}

func (l SignalActionLocator) inspection(i cli.Inspection) resolution[cli.SignalAction] {
	if l.index < 0 {
		detail := observed(subjectSignalAction, observationInvalidLocator)
		r := resolution[cli.SignalAction]{
			status: resolutionInvalid,
			detail: detail,
		}
		return r
	}
	if subject, detail := l.policy.invalid(); detail != nil {
		subject = indexedSubject(subjectSignalAction, l.index, subject)
		r := resolution[cli.SignalAction]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.inspectionRecord(i)
}

func (l SignalActionLocator) inspectionRecord(i cli.Inspection) resolution[cli.SignalAction] {
	policy := l.policy.inspectionMember(i)
	subject := indexedSubject(subjectSignalAction, l.index, policy.subject)
	actions := policy.project(policy.value.Actions, subject)
	absent := observed(subjectSignalAction, observationAbsent)
	return selectAt(actions, l.index, absent)
}

// endpointFromAction resolves the public endpoint relation for an action
// selected from an already resolved signal policy. Artifact-specific policy
// lookups remain with their Schema, Reference, and Inspection owners.
func endpointFromAction(actions []cli.SignalAction, index int) resolution[cli.SignalEndpointID] {
	action := actionAt(actions, index)
	if action.status != resolutionFound {
		r := resolution[cli.SignalEndpointID]{
			status: action.status,
			detail: action.detail,
		}
		return r
	}
	id := action.value.EndpointID
	if id == 0 {
		detail := observed(subjectSignalAction, observationNoSignalEndpointRelation)
		r := resolution[cli.SignalEndpointID]{
			status: resolutionAbsent,
			detail: detail,
		}
		return r
	}
	r := resolution[cli.SignalEndpointID]{
		status: resolutionFound,
		value:  id,
	}
	return r
}

func (l SignalEndpointLocator) schemaID(s *cli.Schema) resolution[cli.SignalEndpointID] {
	if s == nil {
		detail := observed(subjectSignalEndpoint, observationInvalidLocator)
		r := resolution[cli.SignalEndpointID]{
			status: resolutionInvalid,
			detail: detail,
		}
		return r
	}
	switch coordinate := l.coordinate.(type) {
	case endpointByID:
		r := resolution[cli.SignalEndpointID]{
			status:  resolutionFound,
			value:   coordinate.id,
			subject: nil,
		}
		return r
	case endpointByAction:
		policy := coordinate.policy.schemaMember(s)
		if policy.status != resolutionFound {
			return policy.project(cli.SignalEndpointID(0), nil)
		}
		return endpointFromAction(policy.value.Actions, coordinate.actionIndex)
	default:
		detail := observed(subjectSignalEndpoint, observationInvalidLocator)
		r := resolution[cli.SignalEndpointID]{
			status: resolutionInvalid,
			detail: detail,
		}
		return r
	}
}

func (l SignalEndpointLocator) referenceID(ref cli.Reference) resolution[cli.SignalEndpointID] {
	switch coordinate := l.coordinate.(type) {
	case endpointByID:
		r := resolution[cli.SignalEndpointID]{
			status:  resolutionFound,
			value:   coordinate.id,
			subject: nil,
		}
		return r
	case endpointByAction:
		policy := coordinate.policy.referenceMember(ref)
		if policy.status != resolutionFound {
			return policy.project(cli.SignalEndpointID(0), nil)
		}
		return endpointFromAction(policy.value.Actions, coordinate.actionIndex)
	default:
		detail := observed(subjectSignalEndpoint, observationInvalidLocator)
		r := resolution[cli.SignalEndpointID]{
			status: resolutionInvalid,
			detail: detail,
		}
		return r
	}
}

func (l SignalPolicyLocator) inspectionID(i cli.Inspection) resolution[cli.SignalPolicyID] {
	label := l.label()
	subject := relationCoordinate(label)
	r := resolution[cli.SignalPolicyID]{
		subject: subject,
	}
	switch c := l.coordinate.(type) {
	case signalPolicyByID:
		r.status = resolutionFound
		r.value = c.id
		return r
	case signalPolicyInCommand:
		command := c.command.inspectionRecord(i)
		if command.status != resolutionFound {
			return command.project(cli.SignalPolicyID(0), subject)
		}
		ids := command.value.SignalPolicies
		if c.index < len(ids) {
			r.status = resolutionFound
			r.value = ids[c.index]
			return r
		}
		if detail := policyBodyGap(command.value.ID, i); detail != nil {
			r.status = resolutionNotProvable
			r.detail = detail
			return r
		}
		r.status = resolutionAbsent
		r.detail = evaluationText("command signal policy is absent")
		return r
	case signalPolicyInAdmission:
		ids := i.ExecutionAdmission.SignalPolicies
		if c.index < len(ids) {
			r.status = resolutionFound
			r.value = ids[c.index]
			return r
		}
		if !signalPlanEstablished(i.SignalSource.Status) {
			r.status = resolutionNotProvable
			r.detail = evaluationText("signal planning is incomplete")
			return r
		}
		r.status = resolutionAbsent
		r.detail = evaluationText("execution admission signal policy is absent")
		return r
	default:
		panic("clitest: invalid admitted signal-policy coordinate")
	}
}

func (l SignalEndpointLocator) inspectionID(inspection cli.Inspection) resolution[cli.SignalEndpointID] {
	rawLabel := l.label()
	subject := relationCoordinate(rawLabel)
	r := resolution[cli.SignalEndpointID]{
		subject: subject,
	}
	switch coordinate := l.coordinate.(type) {
	case endpointByID:
		r.status = resolutionFound
		r.value = coordinate.id
		return r
	case endpointByStatus:
		var matched cli.SignalEndpointID
		var count int
		for id, endpoint := range inspection.SignalEndpoints {
			if endpoint.Status != coordinate.status {
				continue
			}
			matched = id
			count++
		}
		switch count {
		case 0:

			r.status = resolutionAbsent

			text := fmt.Sprintf("no observed signal endpoint has status %v", coordinate.status)

			r.detail = evaluationText(text)

			return r
		case 1:
			r.status = resolutionFound
			r.value = matched
			return r
		default:
			r.status = resolutionAmbiguous
			text := fmt.Sprintf("%d observed signal endpoints have status %v", count, coordinate.status)
			r.detail = evaluationText(text)
			return r
		}
	case endpointInAdmission:
		if coordinate.index < len(inspection.ExecutionAdmission.SignalEndpoints) {
			r.status = resolutionFound
			r.value = inspection.ExecutionAdmission.SignalEndpoints[coordinate.index]
			return r
		}
		if !endpointsEstablished(inspection.SignalSource.Status) {
			r.status = resolutionNotProvable
			r.detail = evaluationText("endpoint planning is incomplete")
			return r
		}
		r.status = resolutionAbsent
		r.detail = evaluationText("execution admission signal endpoint is absent")
		return r
	case endpointByAction:
		policy := coordinate.policy.inspectionMember(inspection)
		if policy.status != resolutionFound {
			r.status = policy.status
			r.detail = policy.detail
			return r
		}
		if coordinate.actionIndex >= len(policy.value.Actions) {
			r.status = resolutionAbsent
			r.detail = observed(subjectSignalAction, observationAbsent)
			return r
		}
		endpointID := policy.value.Actions[coordinate.actionIndex].EndpointID
		if endpointID == 0 {
			r.status = resolutionAbsent
			r.detail = observed(subjectSignalAction, observationNoSignalEndpointRelation)
			return r
		}
		r.status = resolutionFound
		r.value = endpointID
		return r
	default:
		r.detail = observed(subjectSignalEndpoint, observationInvalidLocator)
		return r
	}
}

func (l SignalPolicyLocator) schemaID(s *cli.Schema) resolution[cli.SignalPolicyID] {
	label := l.label()
	subject := relationCoordinate(label)
	if s == nil {
		detail := observed(subjectSignalPolicy, observationInvalidLocator)
		r := resolution[cli.SignalPolicyID]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	switch c := l.coordinate.(type) {
	case signalPolicyByID:
		r := resolution[cli.SignalPolicyID]{
			status:  resolutionFound,
			value:   c.id,
			subject: subject,
		}
		return r
	case signalPolicyInCommand:
		command := c.command.schemaRecord(s)
		policies := command.project(command.value.SignalPolicies, subject)
		absent := observed(subjectSignalPolicy, observationAbsent)
		return selectAt(policies, c.index, absent)
	default:
		detail := observed(subjectSignalPolicy, observationInvalidLocator)
		r := resolution[cli.SignalPolicyID]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
}

func (l SignalPolicyLocator) referenceID(ref cli.Reference) resolution[cli.SignalPolicyID] {
	label := l.label()
	subject := relationCoordinate(label)
	switch c := l.coordinate.(type) {
	case signalPolicyByID:
		r := resolution[cli.SignalPolicyID]{
			status:  resolutionFound,
			value:   c.id,
			subject: subject,
		}
		return r
	case signalPolicyInCommand:
		command := c.command.referenceRecord(ref)
		policies := command.project(command.value.SignalPolicies, subject)
		absent := observed(subjectSignalPolicy, observationAbsent)
		return selectAt(policies, c.index, absent)
	default:
		detail := observed(subjectSignalPolicy, observationInvalidLocator)
		r := resolution[cli.SignalPolicyID]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
}

func compareActionEndpoint(action resolution[cli.SignalAction], resolve func() resolution[cli.SignalEndpointID]) evaluationResult {
	requirement := evaluationText("endpoint matches expected signal-endpoint identity")
	if action.status != resolutionFound {
		return action.failure(requirement)
	}
	if action.value.EndpointID == 0 {
		actual := evaluationText("no signal endpoint relation")
		return disprovedResult(action.subject, requirement, actual)
	}
	endpoint := resolve()
	if endpoint.status != resolutionFound {
		member := relationCoordinate(endpoint.subject)
		expected := qualifySubject(requirement, member)
		endpoint.subject = action.subject
		return endpoint.failure(expected)
	}
	if action.value.EndpointID == endpoint.value {
		return provedResult
	}
	actual := evaluationText("endpoint has different signal-endpoint identity")
	return disprovedResult(action.subject, requirement, actual)
}

func equalSignalActionFailure(actual, expected cli.SignalActionFailure) bool {
	if !slices.Equal(actual.CommandPath, expected.CommandPath) {
		return false
	}
	if actual.PolicyID != expected.PolicyID || actual.Index != expected.Index || actual.Phase != expected.Phase {
		return false
	}

	actualAction, expectedAction := actual.Action, expected.Action
	actualActionSignal, expectedActionSignal := actualAction.Signal, expectedAction.Signal
	actualAction.Signal, expectedAction.Signal = cli.Signal{}, cli.Signal{}
	if actualAction != expectedAction || actualActionSignal != expectedActionSignal {
		return false
	}

	actualEvent, expectedEvent := actual.Event, expected.Event
	actualEventSignal, expectedEventSignal := actualEvent.Signal, expectedEvent.Signal
	actualSender, expectedSender := actualEvent.Sender, expectedEvent.Sender
	actualEvent.Signal, expectedEvent.Signal = cli.Signal{}, cli.Signal{}
	actualEvent.Sender, expectedEvent.Sender = nil, nil
	if actualEvent != expectedEvent || actualEventSignal != expectedEventSignal {
		return false
	}
	if actualSender == nil || expectedSender == nil {
		return actualSender == nil && expectedSender == nil
	}
	return *actualSender == *expectedSender
}

func (l SignalPolicyLocator) label() evaluationField {
	if l.coordinate == nil {
		return subjectSignalPolicy
	}
	switch coordinate := l.coordinate.(type) {
	case signalPolicyByID:
		field := locatorIDField{
			noun:   subjectSignalPolicy,
			prefix: "signal policy id",
			value:  uint64(coordinate.id),
		}
		return field
	case signalPolicyInCommand:
		command := coordinate.command.label()
		member := subjectAt(subjectSignalPolicy, coordinate.index)
		return qualifySubject(command, member)
	case signalPolicyInAdmission:
		text := fmt.Sprintf("execution admission signal policy %d", coordinate.index)
		return evaluationText(text)
	default:
		return subjectSignalPolicy
	}
}

func (l SignalEndpointLocator) label() evaluationField {
	if l.coordinate == nil {
		return subjectSignalEndpoint
	}
	switch coordinate := l.coordinate.(type) {
	case endpointByID:
		field := locatorIDField{
			noun:   evaluationText("signal endpoint"),
			prefix: "signal endpoint id",
			value:  uint64(coordinate.id),
		}
		return field
	case endpointByStatus:
		text := fmt.Sprintf("signal endpoint status %v", coordinate.status)
		return evaluationText(text)
	case endpointInAdmission:
		text := fmt.Sprintf("execution admission signal endpoint %d", coordinate.index)
		return evaluationText(text)
	case endpointByAction:
		parent := coordinate.policy.label()
		text := fmt.Sprintf("signal action endpoint at action %d", coordinate.actionIndex)
		member := evaluationText(text)
		return qualifySubject(parent, member)
	default:
		return subjectSignalEndpoint
	}
}

func (l SignalPolicyLocator) schema(schema *cli.Schema) resolution[cli.SignalPolicySchema] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.SignalPolicySchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.schemaMember(schema)
}

func (l SignalPolicyLocator) schemaMember(schema *cli.Schema) resolution[cli.SignalPolicySchema] {
	var r resolution[cli.SignalPolicySchema]
	label := l.label()
	if schema == nil {
		detail := observed(subjectSignalPolicy, observationInvalidLocator)
		r = resolution[cli.SignalPolicySchema]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
	var id cli.SignalPolicyID
	switch coordinate := l.coordinate.(type) {
	case signalPolicyByID:
		id = coordinate.id
	case signalPolicyInCommand:
		command := coordinate.command.schemaRecord(schema)
		if command.status != resolutionFound {
			return command.project(cli.SignalPolicySchema{}, label)
		}
		if coordinate.index >= len(command.value.SignalPolicies) {
			detail := observed(subjectSignalPolicy, observationAbsent)
			r = resolution[cli.SignalPolicySchema]{
				status:  resolutionAbsent,
				subject: label,
				detail:  detail,
			}
			return r
		}
		id = command.value.SignalPolicies[coordinate.index]
	default:
		detail := observed(subjectSignalPolicy, observationInvalidLocator)
		r = resolution[cli.SignalPolicySchema]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
	if id == 0 {
		detail := observed(subjectSignalPolicy, observationInvalidLocator)
		r := resolution[cli.SignalPolicySchema]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
	policy, ok := schema.SignalPolicies[id]
	if !ok {
		detail := observed(subjectSignalPolicy, observationAbsent)
		r = resolution[cli.SignalPolicySchema]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	}
	r = resolution[cli.SignalPolicySchema]{
		status:  resolutionFound,
		value:   policy,
		subject: label,
	}
	return r
}

func (l SignalPolicyLocator) reference(reference cli.Reference) resolution[cli.SignalPolicyReference] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.SignalPolicyReference]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.referenceMember(reference)
}

func (l SignalPolicyLocator) referenceMember(reference cli.Reference) resolution[cli.SignalPolicyReference] {
	var r resolution[cli.SignalPolicyReference]
	label := l.label()
	var id cli.SignalPolicyID
	switch coordinate := l.coordinate.(type) {
	case signalPolicyByID:
		id = coordinate.id
	case signalPolicyInCommand:
		command := coordinate.command.referenceRecord(reference)
		if command.status != resolutionFound {
			return command.project(cli.SignalPolicyReference{}, label)
		}
		if coordinate.index >= len(command.value.SignalPolicies) {
			detail := observed(subjectSignalPolicy, observationAbsent)
			r = resolution[cli.SignalPolicyReference]{
				status:  resolutionAbsent,
				subject: label,
				detail:  detail,
			}
			return r
		}
		id = command.value.SignalPolicies[coordinate.index]
	default:
		detail := observed(subjectSignalPolicy, observationInvalidLocator)
		r = resolution[cli.SignalPolicyReference]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
	if id == 0 {
		detail := observed(subjectSignalPolicy, observationInvalidLocator)
		r := resolution[cli.SignalPolicyReference]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
	policy, ok := reference.SignalPolicies[id]
	if !ok {
		detail := observed(subjectSignalPolicy, observationAbsent)
		r = resolution[cli.SignalPolicyReference]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	}
	r = resolution[cli.SignalPolicyReference]{
		status:  resolutionFound,
		value:   policy,
		subject: label,
	}
	return r
}

func (l SignalPolicyLocator) inspection(inspection cli.Inspection) resolution[cli.SignalPolicyInspection] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.SignalPolicyInspection]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.inspectionMember(inspection)
}

func (l SignalPolicyLocator) inspectionMember(inspection cli.Inspection) resolution[cli.SignalPolicyInspection] {
	var r resolution[cli.SignalPolicyInspection]
	label := l.label()
	identity := l.inspectionID(inspection)
	if identity.status != resolutionFound {
		return identity.project(cli.SignalPolicyInspection{}, label)
	}
	id := identity.value
	if id == 0 {
		detail := observed(subjectSignalPolicy, observationInvalidLocator)
		r := resolution[cli.SignalPolicyInspection]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
	policy, ok := inspection.SignalPolicies[id]
	if !ok {
		if _, exact := l.coordinate.(signalPolicyByID); !exact {
			detail := evaluationText("relationship points to missing declaration detail")
			r := resolution[cli.SignalPolicyInspection]{
				status:  resolutionNotProvable,
				subject: label,
				detail:  detail,
			}
			return r
		}
		if detail := catalogGap(inspection); detail != nil {
			r = resolution[cli.SignalPolicyInspection]{
				status:  resolutionNotProvable,
				subject: label,
				detail:  detail,
			}
			return r
		}
		detail := observed(subjectSignalPolicy, observationAbsent)
		r = resolution[cli.SignalPolicyInspection]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	}
	r = resolution[cli.SignalPolicyInspection]{
		status:  resolutionFound,
		value:   policy,
		subject: label,
	}
	return r
}

func (l SignalEndpointLocator) schema(schema *cli.Schema) resolution[cli.SignalEndpoint] {
	if invalidSubject, invalidDetail := l.invalid(); invalidDetail != nil {
		r := resolution[cli.SignalEndpoint]{
			status:  resolutionInvalid,
			subject: invalidSubject,
			detail:  invalidDetail,
		}
		return r
	}
	return l.schemaRecord(schema)
}

//nolint:dupl // artifact-specific resolution and proof domains deliberately remain typed rather than generalized through an unowned adapter.
func (l SignalEndpointLocator) schemaRecord(schema *cli.Schema) resolution[cli.SignalEndpoint] {
	var r resolution[cli.SignalEndpoint]
	label := l.label()
	if schema == nil {
		reason := observed(subjectSignalEndpoint, observationInvalidLocator)
		r = resolution[cli.SignalEndpoint]{
			status:  resolutionInvalid,
			subject: label,
			detail:  reason,
		}
		return r
	}
	var id cli.SignalEndpointID
	switch coordinate := l.coordinate.(type) {
	case endpointByID:
		id = coordinate.id
	case endpointByAction:
		policy := coordinate.policy.schemaMember(schema)
		if policy.status != resolutionFound {
			r = resolution[cli.SignalEndpoint]{
				status:  policy.status,
				subject: label,
				detail:  policy.detail,
			}
			return r
		}
		if coordinate.actionIndex >= len(policy.value.Actions) {
			reason := observed(subjectSignalAction, observationAbsent)
			r = resolution[cli.SignalEndpoint]{
				status:  resolutionAbsent,
				subject: label,
				detail:  reason,
			}
			return r
		}
		id = policy.value.Actions[coordinate.actionIndex].EndpointID
		if id == 0 {
			reason := observed(subjectSignalAction, observationNoSignalEndpointRelation)
			r = resolution[cli.SignalEndpoint]{
				status:  resolutionAbsent,
				subject: label,
				detail:  reason,
			}
			return r
		}
	default:
		reason := observed(subjectSignalEndpoint, observationInvalidLocator)
		r = resolution[cli.SignalEndpoint]{
			status:  resolutionInvalid,
			subject: label,
			detail:  reason,
		}
		return r
	}
	if id == 0 {
		reason := observed(subjectSignalEndpoint, observationInvalidLocator)
		r := resolution[cli.SignalEndpoint]{
			status:  resolutionInvalid,
			subject: label,
			detail:  reason,
		}
		return r
	}
	endpoint, ok := schema.SignalEndpoints[id]
	if !ok {
		var detail evaluationField = observed(subjectSignalEndpoint, observationAbsent)
		if l.isAction() {
			detail = evaluationText("related signal endpoint is absent")
		}
		r = resolution[cli.SignalEndpoint]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	}
	r = resolution[cli.SignalEndpoint]{
		status:  resolutionFound,
		value:   endpoint,
		subject: label,
	}
	return r
}

func (l SignalEndpointLocator) reference(reference cli.Reference) resolution[cli.SignalEndpoint] {
	if invalidSubject, invalidDetail := l.invalid(); invalidDetail != nil {
		r := resolution[cli.SignalEndpoint]{
			status:  resolutionInvalid,
			subject: invalidSubject,
			detail:  invalidDetail,
		}
		return r
	}
	return l.referenceRecord(reference)
}

//nolint:dupl // artifact-specific resolution and proof domains deliberately remain typed rather than generalized through an unowned adapter.
func (l SignalEndpointLocator) referenceRecord(reference cli.Reference) resolution[cli.SignalEndpoint] {
	var r resolution[cli.SignalEndpoint]
	label := l.label()
	var id cli.SignalEndpointID
	switch coordinate := l.coordinate.(type) {
	case endpointByID:
		id = coordinate.id
	case endpointByAction:
		policy := coordinate.policy.referenceMember(reference)
		if policy.status != resolutionFound {
			r = resolution[cli.SignalEndpoint]{
				status:  policy.status,
				subject: label,
				detail:  policy.detail,
			}
			return r
		}
		if coordinate.actionIndex >= len(policy.value.Actions) {
			reason := observed(subjectSignalAction, observationAbsent)
			r = resolution[cli.SignalEndpoint]{
				status:  resolutionAbsent,
				subject: label,
				detail:  reason,
			}
			return r
		}
		id = policy.value.Actions[coordinate.actionIndex].EndpointID
		if id == 0 {
			reason := observed(subjectSignalAction, observationNoSignalEndpointRelation)
			r = resolution[cli.SignalEndpoint]{
				status:  resolutionAbsent,
				subject: label,
				detail:  reason,
			}
			return r
		}
	default:
		reason := observed(subjectSignalEndpoint, observationInvalidLocator)
		r = resolution[cli.SignalEndpoint]{
			status:  resolutionInvalid,
			subject: label,
			detail:  reason,
		}
		return r
	}
	if id == 0 {
		reason := observed(subjectSignalEndpoint, observationInvalidLocator)
		r := resolution[cli.SignalEndpoint]{
			status:  resolutionInvalid,
			subject: label,
			detail:  reason,
		}
		return r
	}
	endpoint, ok := reference.SignalEndpoints[id]
	if !ok {
		var detail evaluationField = observed(subjectSignalEndpoint, observationAbsent)
		if l.isAction() {
			detail = evaluationText("related signal endpoint is absent")
		}
		r = resolution[cli.SignalEndpoint]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	}
	r = resolution[cli.SignalEndpoint]{
		status:  resolutionFound,
		value:   endpoint,
		subject: label,
	}
	return r
}

func (l SignalEndpointLocator) inspection(inspection cli.Inspection) resolution[cli.SignalEndpointInspection] {
	if invalidSubject, invalidDetail := l.invalid(); invalidDetail != nil {
		r := resolution[cli.SignalEndpointInspection]{
			status:  resolutionInvalid,
			subject: invalidSubject,
			detail:  invalidDetail,
		}
		return r
	}
	return l.inspectionRecord(inspection)
}

func (l SignalEndpointLocator) inspectionRecord(inspection cli.Inspection) resolution[cli.SignalEndpointInspection] {
	var r resolution[cli.SignalEndpointInspection]
	label := l.label()
	identity := l.inspectionID(inspection)
	if identity.status != resolutionFound {
		r = resolution[cli.SignalEndpointInspection]{
			status:  identity.status,
			subject: label,
			detail:  identity.detail,
		}
		return r
	}
	id := identity.value
	if id == 0 {
		reason := observed(subjectSignalEndpoint, observationInvalidLocator)
		r := resolution[cli.SignalEndpointInspection]{
			status:  resolutionInvalid,
			subject: label,
			detail:  reason,
		}
		return r
	}
	endpoint, ok := inspection.SignalEndpoints[id]
	if !ok {
		if _, exact := l.coordinate.(endpointByID); !exact {
			r := resolution[cli.SignalEndpointInspection]{
				status:  resolutionNotProvable,
				subject: label,
				detail:  evaluationText("relationship points to missing declaration detail"),
			}
			return r
		}
		if detail := catalogGap(inspection); detail != nil {
			r = resolution[cli.SignalEndpointInspection]{
				status:  resolutionNotProvable,
				subject: label,
				detail:  detail,
			}
			return r
		}
		var detail evaluationField = observed(subjectSignalEndpoint, observationAbsent)
		if l.isAction() {
			detail = evaluationText("related signal endpoint is absent")
		}
		r = resolution[cli.SignalEndpointInspection]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	}
	r = resolution[cli.SignalEndpointInspection]{
		status:  resolutionFound,
		value:   endpoint,
		subject: label,
	}
	return r
}

func (endpointCount) schemaExpectation() {}

func (endpointCount) referenceExpectation() {}

func (e endpointCount) evaluateSchema(schema *cli.Schema) evaluationResult {
	count := len(schema.SignalEndpoints)
	if count == e.expected {
		return provedResult
	}
	subject := evaluationText("signal endpoints")
	name := evaluationText("count")
	wantText := strconv.Itoa(e.expected)
	want := evaluationText(wantText)
	seenText := strconv.Itoa(count)
	seen := evaluationText(seenText)
	return propertyMismatch(subject, name, want, seen)
}

func (e endpointCount) evaluateReference(reference cli.Reference) evaluationResult {
	count := len(reference.SignalEndpoints)
	if count == e.expected {
		return provedResult
	}
	subject := evaluationText("signal endpoints")
	name := evaluationText("count")
	wantText := strconv.Itoa(e.expected)
	want := evaluationText(wantText)
	seenText := strconv.Itoa(count)
	seen := evaluationText(seenText)
	return propertyMismatch(subject, name, want, seen)
}

func (e endpointCount) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (signalPolicyStatus) inspectionExpectation() {}

func (e signalPolicyStatus) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspection(inspection)
	text := fmt.Sprintf("status %v", e.status)
	expected := evaluationText(text)
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.Status == e.status {
		return provedResult
	}
	if resolved.value.Sensitive {
		requirement := evaluationText("redacted expected signal-policy property")
		actual := evaluationText("redacted observed signal-policy property")
		return disprovedResult(resolved.subject, requirement, actual)
	}
	seen := fmt.Sprintf("status %v", resolved.value.Status)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e signalPolicyStatus) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (signalPolicyActivationOutcome) inspectionExpectation() {}

func (e signalPolicyActivationOutcome) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspection(inspection)
	text := fmt.Sprintf("activationoutcome %v", e.outcome)
	expected := evaluationText(text)
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.ActivationOutcome == e.outcome {
		return provedResult
	}
	if resolved.value.Sensitive {
		requirement := evaluationText("redacted expected signal-policy property")
		actual := evaluationText("redacted observed signal-policy property")
		return disprovedResult(resolved.subject, requirement, actual)
	}
	seen := fmt.Sprintf("activationoutcome %v", resolved.value.ActivationOutcome)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e signalPolicyActivationOutcome) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (endpointStatus) inspectionExpectation() {}

func (e endpointStatus) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspectionRecord(inspection)
	text := fmt.Sprintf("status %v", e.status)
	expected := evaluationText(text)
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.Status == e.status {
		return provedResult
	}
	seen := fmt.Sprintf("status %v", resolved.value.Status)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e endpointStatus) invalid() (evaluationResult, bool) {
	expected := evaluationText("signal endpoint status")
	return coordinateFailure(e.locator, expected)
}

func (endpointPoliciesExact) inspectionExpectation() {}

func (e endpointPoliciesExact) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspectionRecord(inspection)
	role := "signal endpoint policies"
	if e.locator.coordinate != nil {
		if _, ok := e.locator.coordinate.(endpointByAction); ok {
			role = "signal action endpoint policies"
		}
	}
	parent := evaluationText(role)
	label := qualifySubject(parent, resolved.subject)
	requirement := evaluationText("exact authoritative policy collection")
	if resolved.status != resolutionFound {
		if resolved.status != resolutionNotProvable {
			requirement = evaluationText("existing signal endpoint")
		}
		resolved.subject = label
		return resolved.failure(requirement)
	}
	endpoint := resolved.value
	if !signalPlanEstablished(inspection.SignalSource.Status) {
		actual := evaluationText("endpoint plan is incomplete")
		return notProvableResult(label, requirement, actual)
	}
	if endpoint.Status == cli.SignalEndpointStatusUnknown {
		actual := evaluationText("endpoint plan is incomplete")
		return notProvableResult(label, requirement, actual)
	}

	actualIDs := e.relation.ids(endpoint)
	resolve := func(state SignalPolicyLocator) resolution[cli.SignalPolicyID] {
		return state.inspectionID(inspection)
	}
	comparison := compareOrder(actualIDs, e.states, resolve)
	name := e.relation.name() + " policies"
	return comparison.compareAs(label, requirement, name)
}

func (e endpointPoliciesExact) invalid() (evaluationResult, bool) {
	expected := evaluationText("exact endpoint policies")
	if outcome, invalid := coordinateFailure(e.locator, expected); invalid {
		return outcome, true
	}
	subject := evaluationText("signal endpoint policies")
	requirement := evaluationText("exact endpoint policy collection")
	missing := observed(subjectSignalPolicy, observationInvalidLocator)
	return listFailure(subject, requirement, missing, e.states)
}

func (observedEndpointCount) inspectionExpectation() {}

func (e observedEndpointCount) evaluateInspection(inspection cli.Inspection) evaluationResult {
	actual := len(inspection.SignalEndpoints)
	expected := int(e)
	if actual == expected {
		return provedResult
	}
	subject := evaluationText("observed signal endpoints")
	want := fmt.Sprintf("count=%d", expected)
	requirement := evaluationText(want)
	seen := fmt.Sprintf("count=%d; signal-integration-status=%v", actual, inspection.SignalSource.Status)
	detail := evaluationText(seen)
	return disprovedResult(subject, requirement, detail)
}

func (e observedEndpointCount) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (signalPolicyReachability) schemaExpectation() {}

func (signalPolicyReachability) referenceExpectation() {}

func (signalPolicyReachability) inspectionExpectation() {}

func (e signalPolicyReachability) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("reachability")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Reachability, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyReachability) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("reachability")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Reachability, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyReachability) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("reachability")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Reachability, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyReachability) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (signalPolicySensitive) schemaExpectation() {}

func (signalPolicySensitive) referenceExpectation() {}

func (signalPolicySensitive) inspectionExpectation() {}

func (e signalPolicySensitive) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := requirementSensitive
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Sensitive, subject)
	return compareNamedBool(value, name, true)
}

func (e signalPolicySensitive) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := requirementSensitive
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Sensitive, subject)
	return compareNamedBool(value, name, true)
}

func (e signalPolicySensitive) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := requirementSensitive
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Sensitive, subject)
	return compareNamedBool(value, name, true)
}

func (e signalPolicySensitive) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (signalPolicySourceCapabilities) schemaExpectation() {}

func (signalPolicySourceCapabilities) referenceExpectation() {}

func (signalPolicySourceCapabilities) inspectionExpectation() {}

func (e signalPolicySourceCapabilities) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("source-capabilities")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.RequiredSourceCapabilities, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicySourceCapabilities) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("source-capabilities")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.RequiredSourceCapabilities, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicySourceCapabilities) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("source-capabilities")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.RequiredSourceCapabilities, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicySourceCapabilities) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (signalPolicyHostCapabilities) schemaExpectation() {}

func (signalPolicyHostCapabilities) referenceExpectation() {}

func (signalPolicyHostCapabilities) inspectionExpectation() {}

func (e signalPolicyHostCapabilities) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("host-capabilities")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.RequiredHostCapabilities, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyHostCapabilities) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("host-capabilities")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.RequiredHostCapabilities, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyHostCapabilities) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("host-capabilities")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.RequiredHostCapabilities, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyHostCapabilities) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (signalPolicyAvailability) referenceExpectation() {}

func (e signalPolicyAvailability) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("available")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Available, subject)
	return compareNamedBool(value, name, e.expected)
}

func (e signalPolicyAvailability) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (signalPolicyVisibility) referenceExpectation() {}

func (e signalPolicyVisibility) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("visible")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Visible, subject)
	return compareNamedBool(value, name, e.expected)
}

func (e signalPolicyVisibility) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (signalPolicyOccurrence) schemaExpectation() {}

func (signalPolicyOccurrence) referenceExpectation() {}

func (signalPolicyOccurrence) inspectionExpectation() {}

func (e signalPolicyOccurrence) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("occurrence")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Occurrence, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyOccurrence) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("occurrence")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Occurrence, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyOccurrence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("occurrence")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Occurrence, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyOccurrence) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (signalPolicyAggregation) schemaExpectation() {}

func (signalPolicyAggregation) referenceExpectation() {}

func (signalPolicyAggregation) inspectionExpectation() {}

func (e signalPolicyAggregation) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("aggregation")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Aggregation, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyAggregation) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("aggregation")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Aggregation, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyAggregation) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("aggregation")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Aggregation, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyAggregation) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (signalPolicyDeferred) schemaExpectation() {}

func (signalPolicyDeferred) referenceExpectation() {}

func (signalPolicyDeferred) inspectionExpectation() {}

func (e signalPolicyDeferred) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("deferred")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Deferred, subject)
	return compareNamedBool(value, name, e.expected)
}

func (e signalPolicyDeferred) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("deferred")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Deferred, subject)
	return compareNamedBool(value, name, e.expected)
}

func (e signalPolicyDeferred) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("deferred")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Deferred, subject)
	return compareNamedBool(value, name, e.expected)
}

func (e signalPolicyDeferred) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (signalPolicyContinueMatching) schemaExpectation() {}

func (signalPolicyContinueMatching) referenceExpectation() {}

func (signalPolicyContinueMatching) inspectionExpectation() {}

func (e signalPolicyContinueMatching) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("continue-matching")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.ContinueMatching, subject)
	return compareNamedBool(value, name, e.expected)
}

func (e signalPolicyContinueMatching) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("continue-matching")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.ContinueMatching, subject)
	return compareNamedBool(value, name, e.expected)
}

func (e signalPolicyContinueMatching) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("continue-matching")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.ContinueMatching, subject)
	return compareNamedBool(value, name, e.expected)
}

func (e signalPolicyContinueMatching) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (signalPolicyHint) schemaExpectation() {}

func (signalPolicyHint) referenceExpectation() {}

func (signalPolicyHint) inspectionExpectation() {}

func (e signalPolicyHint) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("hint")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Hint, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyHint) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("hint")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Hint, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyHint) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("hint")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Hint, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyHint) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (signalPolicyActionCount) schemaExpectation() {}

func (signalPolicyActionCount) referenceExpectation() {}

func (signalPolicyActionCount) inspectionExpectation() {}

func (e signalPolicyActionCount) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("action-count")
	subject := qualifySubject(r.subject, name)
	count := len(r.value.Actions)
	value := r.project(count, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyActionCount) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("action-count")
	subject := qualifySubject(r.subject, name)
	count := len(r.value.Actions)
	value := r.project(count, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyActionCount) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("action-count")
	subject := qualifySubject(r.subject, name)
	count := len(r.value.Actions)
	value := r.project(count, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyActionCount) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (signalPolicyOrigin) schemaExpectation() {}

func (signalPolicyOrigin) referenceExpectation() {}

func (signalPolicyOrigin) inspectionExpectation() {}

func (e signalPolicyOrigin) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("origin")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Origin, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyOrigin) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("origin")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Origin, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyOrigin) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("origin")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Origin, subject)
	return compareNamed(value, name, e.expected)
}

func (e signalPolicyOrigin) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (endpointCapacity) schemaExpectation() {}

func (endpointCapacity) referenceExpectation() {}

func (endpointCapacity) inspectionExpectation() {}

func (e endpointCapacity) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("capacity")
	subject := qualifySubject(r.subject, name)
	count := r.value.Capacity
	value := r.project(count, subject)
	return compareNamed(value, name, e.expected)
}

func (e endpointCapacity) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("capacity")
	subject := qualifySubject(r.subject, name)
	count := r.value.Capacity
	value := r.project(count, subject)
	return compareNamed(value, name, e.expected)
}

func (e endpointCapacity) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("capacity")
	subject := qualifySubject(r.subject, name)
	count := r.value.Capacity
	value := r.project(count, subject)
	return compareNamed(value, name, e.expected)
}

func (e endpointCapacity) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (endpointOrigin) schemaExpectation() {}

func (endpointOrigin) referenceExpectation() {}

func (endpointOrigin) inspectionExpectation() {}

func (e endpointOrigin) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("origin")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Origin, subject)
	return compareNamed(value, name, e.expected)
}

func (e endpointOrigin) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("origin")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Origin, subject)
	return compareNamed(value, name, e.expected)
}

func (e endpointOrigin) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("origin")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Origin, subject)
	return compareNamed(value, name, e.expected)
}

func (e endpointOrigin) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (signalActionEndpoint) schemaExpectation() {}

func (signalActionEndpoint) referenceExpectation() {}

func (signalActionEndpoint) inspectionExpectation() {}

func (e signalActionEndpoint) evaluateSchema(schema *cli.Schema) evaluationResult {
	action := e.locator.schemaRecord(schema)
	resolve := func() resolution[cli.SignalEndpointID] {
		return e.expected.schemaID(schema)
	}
	return compareActionEndpoint(action, resolve)
}

func (e signalActionEndpoint) evaluateReference(reference cli.Reference) evaluationResult {
	action := e.locator.referenceRecord(reference)
	resolve := func() resolution[cli.SignalEndpointID] {
		return e.expected.referenceID(reference)
	}
	return compareActionEndpoint(action, resolve)
}

func (e signalActionEndpoint) evaluateInspection(inspection cli.Inspection) evaluationResult {
	action := e.locator.inspectionRecord(inspection)
	resolve := func() resolution[cli.SignalEndpointID] {
		return e.expected.inspectionID(inspection)
	}
	return compareActionEndpoint(action, resolve)
}

func (e signalActionEndpoint) invalid() (evaluationResult, bool) {
	subject := evaluationText("signal action")
	requirement := evaluationText("endpoint")
	if e.locator.index < 0 {
		actual := observed(subjectSignalAction, observationInvalidLocator)
		outcome := disprovedResult(subject, requirement, actual)
		return outcome, true
	}
	missing := observed(subjectSignalPolicy, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, e.locator.policy); invalid {
		return outcome, true
	}
	detail := observed(subjectSignalEndpoint, observationInvalidLocator)
	return operandFailure(subject, requirement, detail, e.expected)
}

func (l SignalPolicyLocator) valid() bool {
	switch c := l.coordinate.(type) {
	case signalPolicyByID:
		return c.id != 0
	case signalPolicyInCommand:
		return c.index >= 0 && c.command.valid()
	case signalPolicyInAdmission:
		return c.index >= 0
	default:
		return false
	}
}

func (l SignalPolicyLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	subject := relationCoordinate(label)
	detail := observed(subjectSignalPolicy, observationInvalidLocator)
	return subject, detail
}

func (l SignalEndpointLocator) invalid() (evaluationField, evaluationField) {
	if l.coordinate == nil {
		subject := l.label()
		label := relationCoordinate(subject)
		detail := observed(subjectSignalEndpoint, observationInvalidLocator)
		return label, detail
	}
	switch coordinate := l.coordinate.(type) {
	case endpointByID:
		if coordinate.id == 0 {
			subject := l.label()
			label := relationCoordinate(subject)
			detail := observed(subjectSignalEndpoint, observationInvalidLocator)
			return label, detail
		}
	case endpointByStatus:
		if coordinate.status > cli.SignalEndpointStatusBlocked {
			subject := l.label()
			label := relationCoordinate(subject)
			detail := observed(subjectSignalEndpoint, observationInvalidLocator)
			return label, detail
		}
	case endpointInAdmission:
		if coordinate.index < 0 {
			subject := l.label()
			label := relationCoordinate(subject)
			detail := observed(subjectSignalEndpoint, observationInvalidLocator)
			return label, detail
		}
	case endpointByAction:
		if coordinate.actionIndex < 0 || !coordinate.policy.valid() {
			subject := l.label()
			label := relationCoordinate(subject)
			detail := observed(subjectSignalEndpoint, observationInvalidLocator)
			return label, detail
		}
	default:
		subject := l.label()
		label := relationCoordinate(subject)
		detail := observed(subjectSignalEndpoint, observationInvalidLocator)
		return label, detail
	}
	return nil, nil
}

func (e admissionEndpoints) invalid() (evaluationResult, bool) {
	requirement := evaluationText("execution admission signal endpoints exact ordered collection")
	if outcome, invalid := coordinateFailure(e.admission, requirement); invalid {
		return outcome, true
	}
	subject := evaluationText("execution admission signal endpoints")
	missing := observed(subjectSignalEndpoint, observationInvalidLocator)
	return listFailure(subject, requirement, missing, e.locators)
}

type signalPolicyExistence struct {
	locator  SignalPolicyLocator
	expected bool
}

func (signalPolicyExistence) schemaExpectation() {}

func (signalPolicyExistence) referenceExpectation() {}

func (signalPolicyExistence) inspectionExpectation() {}

func (e signalPolicyExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schemaMember(schema)
	return r.existence(e.expected)
}

func (e signalPolicyExistence) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.referenceMember(reference)
	return r.existence(e.expected)
}

func (e signalPolicyExistence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionMember(inspection)
	return r.existence(e.expected)
}

func (e signalPolicyExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.locator, requirement)
}

type endpointExistence struct {
	locator  SignalEndpointLocator
	expected bool
}

func (endpointExistence) schemaExpectation() {}

func (endpointExistence) referenceExpectation() {}

func (endpointExistence) inspectionExpectation() {}

func (e endpointExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schemaRecord(schema)
	return r.existence(e.expected)
}

func (e endpointExistence) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.referenceRecord(reference)
	return r.existence(e.expected)
}

func (e endpointExistence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionRecord(inspection)
	return r.existence(e.expected)
}

func (e endpointExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.locator, requirement)
}

type signalSelectorKind struct {
	selector SignalSelectorLocator
	kind     cli.SignalSelectorKind
}

func (signalSelectorKind) schemaExpectation() {}
func (e signalSelectorKind) evaluateSchema(s *cli.Schema) evaluationResult {
	policy := e.selector.policy.schema(s)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (signalSelectorKind) referenceExpectation() {}
func (e signalSelectorKind) evaluateReference(ref cli.Reference) evaluationResult {
	policy := e.selector.policy.reference(ref)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (signalSelectorKind) inspectionExpectation() {}
func (e signalSelectorKind) evaluateInspection(i cli.Inspection) evaluationResult {
	policy := e.selector.policy.inspection(i)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (e signalSelectorKind) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e signalSelectorKind) evaluate(r resolution[cli.SignalSelector]) evaluationResult {
	name := evaluationText("selector kind")
	if r.status != resolutionFound {
		return r.failure(name)
	}
	actual := r.value.Kind
	if actual == e.kind {
		return provedResult
	}
	text := fmt.Sprint(e.kind)
	want := evaluationText(text)
	text = fmt.Sprint(actual)
	seen := evaluationText(text)
	subject := qualifySubject(r.subject, name)
	return propertyMismatch(subject, name, want, seen)
}

type signalSelectorExcludedSender struct {
	selector SignalSelectorLocator
	sender   string
}

func (signalSelectorExcludedSender) schemaExpectation() {}
func (e signalSelectorExcludedSender) evaluateSchema(s *cli.Schema) evaluationResult {
	policy := e.selector.policy.schema(s)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (signalSelectorExcludedSender) referenceExpectation() {}
func (e signalSelectorExcludedSender) evaluateReference(ref cli.Reference) evaluationResult {
	policy := e.selector.policy.reference(ref)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (signalSelectorExcludedSender) inspectionExpectation() {}
func (e signalSelectorExcludedSender) evaluateInspection(i cli.Inspection) evaluationResult {
	policy := e.selector.policy.inspection(i)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (e signalSelectorExcludedSender) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e signalSelectorExcludedSender) evaluate(r resolution[cli.SignalSelector]) evaluationResult {
	name := evaluationText("selector excluded-sender")
	if r.status != resolutionFound {
		return r.failure(name)
	}
	actual := r.value.ExcludedSender
	if actual == e.sender {
		return provedResult
	}
	want := evaluationText(e.sender)
	seen := evaluationText(actual)
	subject := qualifySubject(r.subject, name)
	return propertyMismatch(subject, name, want, seen)
}

type signalSelectorSignals struct {
	selector SignalSelectorLocator
	signals  []cli.Signal
}

func (signalSelectorSignals) schemaExpectation() {}
func (e signalSelectorSignals) evaluateSchema(s *cli.Schema) evaluationResult {
	policy := e.selector.policy.schema(s)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (signalSelectorSignals) referenceExpectation() {}
func (e signalSelectorSignals) evaluateReference(ref cli.Reference) evaluationResult {
	policy := e.selector.policy.reference(ref)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (signalSelectorSignals) inspectionExpectation() {}
func (e signalSelectorSignals) evaluateInspection(i cli.Inspection) evaluationResult {
	policy := e.selector.policy.inspection(i)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (e signalSelectorSignals) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e signalSelectorSignals) evaluate(r resolution[cli.SignalSelector]) evaluationResult {
	name := evaluationText("selector signals")
	if r.status != resolutionFound {
		return r.failure(name)
	}
	actual := r.value.Signals
	return compareSequence(r.subject, "selector signals", e.signals, actual)
}

type signalSelectorExcludedSignals struct {
	selector SignalSelectorLocator
	signals  []cli.Signal
}

func (signalSelectorExcludedSignals) schemaExpectation() {}
func (e signalSelectorExcludedSignals) evaluateSchema(s *cli.Schema) evaluationResult {
	policy := e.selector.policy.schema(s)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (signalSelectorExcludedSignals) referenceExpectation() {}
func (e signalSelectorExcludedSignals) evaluateReference(ref cli.Reference) evaluationResult {
	policy := e.selector.policy.reference(ref)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (signalSelectorExcludedSignals) inspectionExpectation() {}
func (e signalSelectorExcludedSignals) evaluateInspection(i cli.Inspection) evaluationResult {
	policy := e.selector.policy.inspection(i)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (e signalSelectorExcludedSignals) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e signalSelectorExcludedSignals) evaluate(r resolution[cli.SignalSelector]) evaluationResult {
	name := evaluationText("selector excluded-signals")
	if r.status != resolutionFound {
		return r.failure(name)
	}
	actual := r.value.ExcludedSignals
	return compareSequence(r.subject, "selector excluded-signals", e.signals, actual)
}

type signalSelectorOrigins struct {
	selector SignalSelectorLocator
	origins  []cli.SignalOrigin
}

func (signalSelectorOrigins) schemaExpectation() {}
func (e signalSelectorOrigins) evaluateSchema(s *cli.Schema) evaluationResult {
	policy := e.selector.policy.schema(s)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (signalSelectorOrigins) referenceExpectation() {}
func (e signalSelectorOrigins) evaluateReference(ref cli.Reference) evaluationResult {
	policy := e.selector.policy.reference(ref)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (signalSelectorOrigins) inspectionExpectation() {}
func (e signalSelectorOrigins) evaluateInspection(i cli.Inspection) evaluationResult {
	policy := e.selector.policy.inspection(i)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (e signalSelectorOrigins) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e signalSelectorOrigins) evaluate(r resolution[cli.SignalSelector]) evaluationResult {
	name := evaluationText("selector origins")
	if r.status != resolutionFound {
		return r.failure(name)
	}
	actual := r.value.Origins
	return compareSequence(r.subject, "selector origins", e.origins, actual)
}

type signalSelectorExcludedOrigins struct {
	selector SignalSelectorLocator
	origins  []cli.SignalOrigin
}

func (signalSelectorExcludedOrigins) schemaExpectation() {}
func (e signalSelectorExcludedOrigins) evaluateSchema(s *cli.Schema) evaluationResult {
	policy := e.selector.policy.schema(s)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (signalSelectorExcludedOrigins) referenceExpectation() {}
func (e signalSelectorExcludedOrigins) evaluateReference(ref cli.Reference) evaluationResult {
	policy := e.selector.policy.reference(ref)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (signalSelectorExcludedOrigins) inspectionExpectation() {}
func (e signalSelectorExcludedOrigins) evaluateInspection(i cli.Inspection) evaluationResult {
	policy := e.selector.policy.inspection(i)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (e signalSelectorExcludedOrigins) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e signalSelectorExcludedOrigins) evaluate(r resolution[cli.SignalSelector]) evaluationResult {
	name := evaluationText("selector excluded-origins")
	if r.status != resolutionFound {
		return r.failure(name)
	}
	actual := r.value.ExcludedOrigins
	return compareSequence(r.subject, "selector excluded-origins", e.origins, actual)
}

type signalSelectorPhases struct {
	selector SignalSelectorLocator
	phases   []cli.SignalPhase
}

func (signalSelectorPhases) schemaExpectation() {}
func (e signalSelectorPhases) evaluateSchema(s *cli.Schema) evaluationResult {
	policy := e.selector.policy.schema(s)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (signalSelectorPhases) referenceExpectation() {}
func (e signalSelectorPhases) evaluateReference(ref cli.Reference) evaluationResult {
	policy := e.selector.policy.reference(ref)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (signalSelectorPhases) inspectionExpectation() {}
func (e signalSelectorPhases) evaluateInspection(i cli.Inspection) evaluationResult {
	policy := e.selector.policy.inspection(i)
	r := policy.project(policy.value.Selector, policy.subject)
	return e.evaluate(r)
}

func (e signalSelectorPhases) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e signalSelectorPhases) evaluate(r resolution[cli.SignalSelector]) evaluationResult {
	name := evaluationText("selector phases")
	if r.status != resolutionFound {
		return r.failure(name)
	}
	actual := r.value.Phases
	return compareSequence(r.subject, "selector phases", e.phases, actual)
}

type signalActionKind struct {
	action SignalActionLocator
	kind   cli.SignalActionKind
}

func (signalActionKind) schemaExpectation() {}
func (e signalActionKind) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.action.schema(s)
	return e.evaluate(r)
}

func (signalActionKind) referenceExpectation() {}
func (e signalActionKind) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.action.reference(ref)
	return e.evaluate(r)
}

func (signalActionKind) inspectionExpectation() {}
func (e signalActionKind) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.action.inspection(i)
	return e.evaluate(r)
}

func (e signalActionKind) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e signalActionKind) evaluate(r resolution[cli.SignalAction]) evaluationResult {
	subject := evaluationText("signal action")
	name := evaluationText("kind")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(name)
	}
	actual := r.value.Kind
	if actual == e.kind {
		return provedResult
	}
	text := fmt.Sprint(e.kind)
	want := evaluationText(text)
	text = fmt.Sprint(actual)
	seen := evaluationText(text)
	return propertyMismatch(subject, name, want, seen)
}

type signalActionName struct {
	action SignalActionLocator
	name   string
}

func (signalActionName) schemaExpectation() {}
func (e signalActionName) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.action.schema(s)
	return e.evaluate(r)
}

func (signalActionName) referenceExpectation() {}
func (e signalActionName) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.action.reference(ref)
	return e.evaluate(r)
}

func (signalActionName) inspectionExpectation() {}
func (e signalActionName) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.action.inspection(i)
	return e.evaluate(r)
}

func (e signalActionName) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e signalActionName) evaluate(r resolution[cli.SignalAction]) evaluationResult {
	subject := evaluationText("signal action")
	name := evaluationText("name")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(name)
	}
	actual := r.value.Name
	if actual == e.name {
		return provedResult
	}
	want := evaluationText(e.name)
	seen := evaluationText(actual)
	return propertyMismatch(subject, name, want, seen)
}

type signalActionSignal struct {
	action SignalActionLocator
	signal cli.Signal
}

func (signalActionSignal) schemaExpectation() {}
func (e signalActionSignal) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.action.schema(s)
	return e.evaluate(r)
}

func (signalActionSignal) referenceExpectation() {}
func (e signalActionSignal) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.action.reference(ref)
	return e.evaluate(r)
}

func (signalActionSignal) inspectionExpectation() {}
func (e signalActionSignal) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.action.inspection(i)
	return e.evaluate(r)
}

func (e signalActionSignal) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e signalActionSignal) evaluate(r resolution[cli.SignalAction]) evaluationResult {
	subject := evaluationText("signal action")
	name := evaluationText("signal")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(name)
	}
	actual := r.value.Signal
	if actual == e.signal {
		return provedResult
	}
	text := fmt.Sprint(e.signal)
	want := evaluationText(text)
	text = fmt.Sprint(actual)
	seen := evaluationText(text)
	return propertyMismatch(subject, name, want, seen)
}

type signalActionDelay struct {
	action SignalActionLocator
	delay  time.Duration
}

func (signalActionDelay) schemaExpectation() {}
func (e signalActionDelay) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.action.schema(s)
	return e.evaluate(r)
}

func (signalActionDelay) referenceExpectation() {}
func (e signalActionDelay) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.action.reference(ref)
	return e.evaluate(r)
}

func (signalActionDelay) inspectionExpectation() {}
func (e signalActionDelay) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.action.inspection(i)
	return e.evaluate(r)
}

func (e signalActionDelay) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e signalActionDelay) evaluate(r resolution[cli.SignalAction]) evaluationResult {
	subject := evaluationText("signal action")
	name := evaluationText("delay")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(name)
	}
	actual := r.value.Delay
	if actual == e.delay {
		return provedResult
	}
	text := e.delay.String()
	want := evaluationText(text)
	text = actual.String()
	seen := evaluationText(text)
	return propertyMismatch(subject, name, want, seen)
}

type signalActionExitCode struct {
	action SignalActionLocator
	code   int
}

func (signalActionExitCode) schemaExpectation() {}
func (e signalActionExitCode) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.action.schema(s)
	return e.evaluate(r)
}

func (signalActionExitCode) referenceExpectation() {}
func (e signalActionExitCode) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.action.reference(ref)
	return e.evaluate(r)
}

func (signalActionExitCode) inspectionExpectation() {}
func (e signalActionExitCode) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.action.inspection(i)
	return e.evaluate(r)
}

func (e signalActionExitCode) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e signalActionExitCode) evaluate(r resolution[cli.SignalAction]) evaluationResult {
	subject := evaluationText("signal action")
	name := evaluationText("exit-code")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(name)
	}
	actual := r.value.ExitCode
	if actual == e.code {
		return provedResult
	}
	text := strconv.Itoa(e.code)
	want := evaluationText(text)
	text = strconv.Itoa(actual)
	seen := evaluationText(text)
	return propertyMismatch(subject, name, want, seen)
}

type signalActionSignalRedacted struct {
	action   SignalActionLocator
	expected bool
}

func (signalActionSignalRedacted) schemaExpectation() {}
func (e signalActionSignalRedacted) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.action.schema(s)
	return e.evaluate(r)
}

func (signalActionSignalRedacted) referenceExpectation() {}
func (e signalActionSignalRedacted) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.action.reference(ref)
	return e.evaluate(r)
}

func (signalActionSignalRedacted) inspectionExpectation() {}
func (e signalActionSignalRedacted) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.action.inspection(i)
	return e.evaluate(r)
}

func (e signalActionSignalRedacted) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e signalActionSignalRedacted) evaluate(r resolution[cli.SignalAction]) evaluationResult {
	subject := evaluationText("signal action")
	name := evaluationText("signal-redacted")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(name)
	}
	actual := r.value.SignalRedacted
	if actual == e.expected {
		return provedResult
	}
	want := evaluationBool(e.expected)
	seen := evaluationBool(actual)
	return propertyMismatch(subject, name, want, seen)
}

type signalActionDelayed struct {
	action   SignalActionLocator
	expected bool
}

func (signalActionDelayed) schemaExpectation() {}
func (e signalActionDelayed) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.action.schema(s)
	return e.evaluate(r)
}

func (signalActionDelayed) referenceExpectation() {}
func (e signalActionDelayed) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.action.reference(ref)
	return e.evaluate(r)
}

func (signalActionDelayed) inspectionExpectation() {}
func (e signalActionDelayed) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.action.inspection(i)
	return e.evaluate(r)
}

func (e signalActionDelayed) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e signalActionDelayed) evaluate(r resolution[cli.SignalAction]) evaluationResult {
	subject := evaluationText("signal action")
	name := evaluationText("delayed")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(name)
	}
	actual := r.value.Delayed
	if actual == e.expected {
		return provedResult
	}
	want := evaluationBool(e.expected)
	seen := evaluationBool(actual)
	return propertyMismatch(subject, name, want, seen)
}

type signalActionDelayRedacted struct {
	action   SignalActionLocator
	expected bool
}

func (signalActionDelayRedacted) schemaExpectation() {}
func (e signalActionDelayRedacted) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.action.schema(s)
	return e.evaluate(r)
}

func (signalActionDelayRedacted) referenceExpectation() {}
func (e signalActionDelayRedacted) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.action.reference(ref)
	return e.evaluate(r)
}

func (signalActionDelayRedacted) inspectionExpectation() {}
func (e signalActionDelayRedacted) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.action.inspection(i)
	return e.evaluate(r)
}

func (e signalActionDelayRedacted) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e signalActionDelayRedacted) evaluate(r resolution[cli.SignalAction]) evaluationResult {
	subject := evaluationText("signal action")
	name := evaluationText("delay-redacted")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(name)
	}
	actual := r.value.DelayRedacted
	if actual == e.expected {
		return provedResult
	}
	want := evaluationBool(e.expected)
	seen := evaluationBool(actual)
	return propertyMismatch(subject, name, want, seen)
}

type signalActionSensitive struct {
	action   SignalActionLocator
	expected bool
}

func (signalActionSensitive) schemaExpectation() {}
func (e signalActionSensitive) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.action.schema(s)
	return e.evaluate(r)
}

func (signalActionSensitive) referenceExpectation() {}
func (e signalActionSensitive) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.action.reference(ref)
	return e.evaluate(r)
}

func (signalActionSensitive) inspectionExpectation() {}
func (e signalActionSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.action.inspection(i)
	return e.evaluate(r)
}

func (e signalActionSensitive) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e signalActionSensitive) evaluate(r resolution[cli.SignalAction]) evaluationResult {
	subject := evaluationText("signal action")
	name := requirementSensitive
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(name)
	}
	actual := r.value.Sensitive
	if actual == e.expected {
		return provedResult
	}
	want := evaluationBool(e.expected)
	seen := evaluationBool(actual)
	return propertyMismatch(subject, name, want, seen)
}

type signalActionSignalValue struct {
	action SignalActionLocator
	value  ValueLocator
}

func (signalActionSignalValue) schemaExpectation() {}
func (e signalActionSignalValue) evaluateSchema(s *cli.Schema) evaluationResult {
	action := e.action.schemaRecord(s)
	actual := action.project(action.value.SignalValueID, action.subject)
	expected := e.value.schemaID(s)
	expected.subject = e.value.safeLabel()
	parent := e.action.policy.label()
	subject := indexedSubject(subjectSignalAction, e.action.index, parent)
	actual.subject = subject
	return compareActionValue(actual, expected, "signal-value")
}

func (signalActionSignalValue) referenceExpectation() {}
func (e signalActionSignalValue) evaluateReference(ref cli.Reference) evaluationResult {
	action := e.action.referenceRecord(ref)
	actual := action.project(action.value.SignalValueID, action.subject)
	expected := e.value.referenceID(ref)
	expected.subject = e.value.safeLabel()
	parent := e.action.policy.label()
	subject := indexedSubject(subjectSignalAction, e.action.index, parent)
	actual.subject = subject
	return compareActionValue(actual, expected, "signal-value")
}

func (signalActionSignalValue) inspectionExpectation() {}
func (e signalActionSignalValue) evaluateInspection(i cli.Inspection) evaluationResult {
	action := e.action.inspectionRecord(i)
	actual := action.project(action.value.SignalValueID, action.subject)
	expected := e.value.inspectionID(i)
	expected.subject = e.value.safeLabel()
	parent := e.action.policy.label()
	subject := indexedSubject(subjectSignalAction, e.action.index, parent)
	actual.subject = subject
	return compareActionValue(actual, expected, "signal-value")
}

func (e signalActionSignalValue) invalid() (evaluationResult, bool) {
	return admitActionValue(e.action, e.value, "signal-value")
}

type signalActionDelayValue struct {
	action SignalActionLocator
	value  ValueLocator
}

func (signalActionDelayValue) schemaExpectation() {}
func (e signalActionDelayValue) evaluateSchema(s *cli.Schema) evaluationResult {
	action := e.action.schemaRecord(s)
	actual := action.project(action.value.DelayValueID, action.subject)
	expected := e.value.schemaID(s)
	expected.subject = e.value.safeLabel()
	parent := e.action.policy.label()
	subject := indexedSubject(subjectSignalAction, e.action.index, parent)
	actual.subject = subject
	return compareActionValue(actual, expected, "delay-value")
}

func (signalActionDelayValue) referenceExpectation() {}
func (e signalActionDelayValue) evaluateReference(ref cli.Reference) evaluationResult {
	action := e.action.referenceRecord(ref)
	actual := action.project(action.value.DelayValueID, action.subject)
	expected := e.value.referenceID(ref)
	expected.subject = e.value.safeLabel()
	parent := e.action.policy.label()
	subject := indexedSubject(subjectSignalAction, e.action.index, parent)
	actual.subject = subject
	return compareActionValue(actual, expected, "delay-value")
}

func (signalActionDelayValue) inspectionExpectation() {}
func (e signalActionDelayValue) evaluateInspection(i cli.Inspection) evaluationResult {
	action := e.action.inspectionRecord(i)
	actual := action.project(action.value.DelayValueID, action.subject)
	expected := e.value.inspectionID(i)
	expected.subject = e.value.safeLabel()
	parent := e.action.policy.label()
	subject := indexedSubject(subjectSignalAction, e.action.index, parent)
	actual.subject = subject
	return compareActionValue(actual, expected, "delay-value")
}

func (e signalActionDelayValue) invalid() (evaluationResult, bool) {
	return admitActionValue(e.action, e.value, "delay-value")
}

func compareActionValue(actual, expected resolution[cli.ValueID], name string) evaluationResult {
	propertyName := evaluationText(name)
	requirement := property(propertyName, expected.subject)
	if actual.status != resolutionFound {
		return actual.declarationFailure(requirement)
	}
	if expected.status != resolutionFound {
		expected.subject = actual.subject
		return expected.failure(requirement)
	}
	if actual.value == expected.value {
		return provedResult
	}
	detail := evaluationText(name + " has different value identity")
	return disprovedResult(actual.subject, requirement, detail)
}

func admitActionValue(action SignalActionLocator, value ValueLocator, name string) (evaluationResult, bool) {
	subject := evaluationText("signal action")
	requirement := evaluationText(name)
	if action.index < 0 {
		detail := observed(subjectSignalAction, observationInvalidLocator)
		outcome := disprovedResult(subject, requirement, detail)
		return outcome, true
	}
	missing := observed(subjectSignalPolicy, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, action.policy); invalid {
		return outcome, true
	}
	if !value.valid() {
		detail := evaluationText("expected value locator is invalid")
		outcome := disprovedResult(subject, requirement, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}
