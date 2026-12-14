package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// CompletionGroupLocator identifies one completion group in a Completion result
// for clitest semantic expectation. Its coordinates are interpreted only against the
// Completion observation being evaluated. Its zero value is invalid.
type CompletionGroupLocator struct {
	_          [0]func()
	coordinate completionGroupCoordinate
}

// CompletionGroup returns an expected coordinate for the unique group whose observed ID exactly equals id. Duplicate
// IDs are ambiguous, and an unmatched ID in an incomplete Completion is not expectation of absence.
func CompletionGroup(id string) CompletionGroupLocator {
	result := CompletionGroupLocator{
		coordinate: completionGroupByID{
			id: id,
		},
	}
	return result
}

// CompletionGroupAt returns an expected coordinate for the group at index in Completion.Groups authoritative order. An
// out-of-range coordinate in a partial or truncated Completion remains not provable.
func CompletionGroupAt(index int) CompletionGroupLocator {
	result := CompletionGroupLocator{
		coordinate: completionGroupByIndex{
			index: index,
		},
	}
	return result
}

// CompletionObservedGroupsExactly returns an expectation that the groups present in the returned Completion snapshot
// are exactly the supplied locators in the same order.
// This is observed-snapshot exactness: it remains evaluable when Completion is partial or truncated and does not claim
// that omitted, unobserved subjects do not exist.
func CompletionObservedGroupsExactly(locators ...CompletionGroupLocator) CompletionExpectation {
	states := slices.Clone(locators)
	value := completionObservedGroups{
		states: states,
	}
	return value
}

// CompletionGroupsExactly checks the complete Completion group collection in
// authoritative Commandment order. Exactness requires a complete observation.
func CompletionGroupsExactly(locators ...CompletionGroupLocator) CompletionExpectation {
	states := slices.Clone(locators)
	expectation := completionGroupsExactly{
		states: states,
	}
	return expectation
}

// Present returns an expectation that the group coordinate resolves in the returned Completion.
func (l CompletionGroupLocator) Present() CompletionExpectation {
	value := completionGroupPresence{
		locator: l,
		present: true,
	}
	return value
}

// ID returns an expectation that the located group's observed ID exactly equals id.
func (l CompletionGroupLocator) ID(id string) CompletionExpectation {
	e := completionGroupID{
		group: l,
		id:    id,
	}
	return e
}

// Absent returns an expectation that the group coordinate is absent from a complete Completion observation. Partial or
// truncated observations cannot establish that absence.
func (l CompletionGroupLocator) Absent() CompletionExpectation {
	value := completionGroupPresence{
		locator: l,
		present: false,
	}
	return value
}

// Priority returns an expectation that the located group carries exactly priority.
func (l CompletionGroupLocator) Priority(priority int) CompletionExpectation {
	e := completionGroupPriority{
		group:    l,
		priority: priority,
	}
	return e
}

// Label returns an expectation that the located group's observed presentation label exactly equals label.
func (l CompletionGroupLocator) Label(label string) CompletionExpectation {
	e := completionGroupLabel{
		group: l,
		label: label,
	}
	return e
}

// Sensitive returns an expectation that the located group is marked sensitive. Mismatched group-property diagnostics
// preserve protected label uncertainty while leaving independent public group metadata testable.
func (l CompletionGroupLocator) Sensitive() CompletionExpectation {
	e := completionGroupSensitive{
		group: l,
	}
	return e
}

// Group identity and absolute order are distinct, exclusive coordinates.
type completionGroupCoordinate interface{ completionGroupCoordinate() }

type (
	completionGroupByID    struct{ id string }
	completionGroupByIndex struct{ index int }
)

func (completionGroupByID) completionGroupCoordinate()    {}
func (completionGroupByIndex) completionGroupCoordinate() {}

type completionGroupPresence struct {
	locator CompletionGroupLocator
	present bool
}

type completionGroupsExactly struct {
	states []CompletionGroupLocator
}

type completionObservedGroups struct {
	states []CompletionGroupLocator
}

func (l CompletionGroupLocator) resolve(result cli.Completion, scope completionScope) resolution[row[cli.CompletionGroup]] {
	var r resolution[row[cli.CompletionGroup]]
	var first, count int
	var label evaluationField = evaluationText("completion group")
	switch coordinate := l.coordinate.(type) {
	case completionGroupByIndex:
		name := evaluationText("completion group")
		label = subjectAt(name, coordinate.index)
		if coordinate.index < len(result.Groups) {
			first = coordinate.index
			count = 1
		}
	case completionGroupByID:
		name := evaluationText("completion group")
		label = subjectNamed(name, coordinate.id)
		for index, group := range result.Groups {
			if group.ID == coordinate.id {
				if count == 0 {
					first = index
				}
				count++
			}
		}
	}
	if count == 1 {
		if _, byName := l.coordinate.(completionGroupByID); byName {
			if gap := scope.gap(result); gap != nil {
				r = resolution[row[cli.CompletionGroup]]{
					status:  resolutionNotProvable,
					subject: label,
					detail:  gap,
				}
				return r
			}
		}
		record := row[cli.CompletionGroup]{
			index:  first,
			record: result.Groups[first],
		}
		r = resolution[row[cli.CompletionGroup]]{
			status:  resolutionFound,
			value:   record,
			subject: label,
		}
		return r
	}
	if count > 1 {
		detail := cardinalityField{
			name:  "matches completion-group indexes",
			count: count,
		}
		r = resolution[row[cli.CompletionGroup]]{
			status:  resolutionAmbiguous,
			subject: label,
			detail:  detail,
		}
		return r
	}
	r = scope.miss[row[cli.CompletionGroup]](result, label, "completion group is absent")
	return r
}

func uniqueGroupID(group cli.CompletionGroup, result cli.Completion) bool {
	if group.ID == "" {
		return false
	}
	var matches int
	for _, candidate := range result.Groups {
		if candidate.ID == group.ID {
			matches++
		}
	}
	return matches == 1
}

func (completionGroupPresence) completionExpectation() {}

func (e completionGroupPresence) evaluateCompletion(result cli.Completion) evaluationResult {
	resolved := e.locator.resolve(result, semanticPopulation)
	if e.present {
		if resolved.status == resolutionFound {
			return provedResult
		}
		expected := evaluationText("present")
		return resolved.failure(expected)
	}
	if resolved.status == resolutionAbsent {
		return provedResult
	}
	if resolved.status == resolutionNotProvable {
		return notProvableResult(resolved.subject, requirementAbsent, resolved.detail)
	}
	if resolved.status == resolutionFound {
		actual := evaluationText("completion group is present")
		return disprovedResult(resolved.subject, requirementAbsent, actual)
	}
	return disprovedResult(resolved.subject, requirementAbsent, resolved.detail)
}

func (e completionGroupPresence) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion group presence")
	return coordinateFailure(e.locator, expected)
}

func (completionGroupsExactly) completionExpectation() {}

func (e completionGroupsExactly) evaluateCompletion(result cli.Completion) evaluationResult {
	subject := evaluationText("completion groups")
	expected := evaluationText("exact authoritative collection")
	if gap := completionAuthorityGap(result); gap != nil {
		return notProvableResult(subject, expected, gap)
	}
	resolve := func(state CompletionGroupLocator) resolution[int] {
		resolved := state.resolve(result, semanticPopulation)
		return resolved.project(resolved.value.index, resolved.subject)
	}
	comparison := compareOrdinals(len(result.Groups), e.states, resolve)
	return comparison.compareAs(subject, expected, "groups")
}

func (e completionGroupsExactly) invalid() (evaluationResult, bool) {
	subject := evaluationText("completion groups")
	expected := evaluationText("exact completion-group collection")
	missing := evaluationText("invalid completion-group locator")
	return listFailure(subject, expected, missing, e.states)
}

func (completionObservedGroups) completionExpectation() {}

func (e completionObservedGroups) evaluateCompletion(result cli.Completion) evaluationResult {
	text := fmt.Sprintf("observed completion groups snapshot (partial=%t truncated=%t)", result.Partial, result.Truncated)
	subject := evaluationText(text)
	resolve := func(state CompletionGroupLocator) resolution[int] {
		resolved := state.resolve(result, returnedPopulation)
		return resolved.project(resolved.value.index, resolved.subject)
	}
	comparison := compareOrdinals(len(result.Groups), e.states, resolve)
	expected := evaluationText("exact returned collection")
	return comparison.compareAs(subject, expected, "groups")
}

func (l CompletionGroupLocator) invalid() (evaluationField, evaluationField) {
	if l.coordinate == nil {
		return evaluationText("completion group"), evaluationText("invalid completion-group locator")
	}
	switch coordinate := l.coordinate.(type) {
	case completionGroupByID:
		if coordinate.id == "" {
			return evaluationText("completion group"), evaluationText("invalid completion-group locator")
		}
	case completionGroupByIndex:
		if coordinate.index < 0 {
			name := evaluationText("completion group")
			subject := subjectAt(name, coordinate.index)
			return subject, evaluationText("invalid completion-group index")
		}
	default:
		return evaluationText("completion group"), evaluationText("invalid completion-group locator")
	}
	return nil, nil
}

func (e completionObservedGroups) invalid() (evaluationResult, bool) {
	subject := evaluationText("completion groups")
	expected := evaluationText("observed completion-group collection")
	missing := evaluationText("invalid completion-group locator")
	return listFailure(subject, expected, missing, e.states)
}

type completionGroupID struct {
	group CompletionGroupLocator
	id    string
}

func (completionGroupID) completionExpectation() {}

func (e completionGroupID) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion group property")
	return coordinateFailure(e.group, expected)
}

func (e completionGroupID) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.group.resolve(c, semanticPopulation)
	if r.status == resolutionFound && r.value.record.ID == e.id {
		return provedResult
	}
	name := evaluationText("ID")
	expected := subjectNamed(name, e.id)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	actual := subjectNamed(name, r.value.record.ID)
	return disprovedResult(r.subject, expected, actual)
}

type completionGroupPriority struct {
	group    CompletionGroupLocator
	priority int
}

func (completionGroupPriority) completionExpectation() {}

func (e completionGroupPriority) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion group property")
	return coordinateFailure(e.group, expected)
}

func (e completionGroupPriority) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.group.resolve(c, semanticPopulation)
	if r.status == resolutionFound && r.value.record.Priority == e.priority {
		return provedResult
	}
	text := fmt.Sprintf("priority %d", e.priority)
	expected := evaluationText(text)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	text = fmt.Sprintf("priority %d", r.value.record.Priority)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

type completionGroupLabel struct {
	group CompletionGroupLocator
	label string
}

func (completionGroupLabel) completionExpectation() {}

func (e completionGroupLabel) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion group property")
	return coordinateFailure(e.group, expected)
}

func (e completionGroupLabel) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.group.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("requested completion-group label (identity not disclosed)")
		return r.failure(expected)
	}
	if r.value.record.Sensitive {
		expected := evaluationText("redacted expected group label")
		actual := evaluationText("redacted observed group label")
		return notProvableResult(r.subject, expected, actual)
	}
	if r.value.record.Label == e.label {
		return provedResult
	}
	name := evaluationText("label")
	expected := subjectNamed(name, e.label)
	actual := subjectNamed(name, r.value.record.Label)
	return disprovedResult(r.subject, expected, actual)
}

type completionGroupSensitive struct {
	group CompletionGroupLocator
}

func (completionGroupSensitive) completionExpectation() {}

func (e completionGroupSensitive) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion group property")
	return coordinateFailure(e.group, expected)
}

func (e completionGroupSensitive) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.group.resolve(c, semanticPopulation)
	if r.status == resolutionFound && r.value.record.Sensitive {
		return provedResult
	}
	expected := requirementSensitive
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	actual := evaluationText("sensitive=false")
	return disprovedResult(r.subject, expected, actual)
}
