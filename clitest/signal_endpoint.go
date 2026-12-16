package clitest

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/abstractionsinc/commandment/cli"
)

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

type endpointCapacity struct {
	locator  SignalEndpointLocator
	expected int
}

type endpointOrigin struct {
	locator  SignalEndpointLocator
	expected cli.DeclarationOrigin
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
