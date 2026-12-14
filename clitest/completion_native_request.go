package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// CompletionNativeRequestLocator identifies one native-completion request in a
// Completion result for clitest semantic expectation. Its coordinates are interpreted
// only against the Completion observation being evaluated. Its zero value is
// invalid.
type CompletionNativeRequestLocator struct {
	_     [0]func()
	index int
	valid bool
}

// CompletionNativeRequestAt returns an expected coordinate for the native request at index in Completion.NativeRequests
// authoritative order. An out-of-range coordinate in an incomplete Completion remains not provable.
func CompletionNativeRequestAt(index int) CompletionNativeRequestLocator {
	result := CompletionNativeRequestLocator{
		index: index,
		valid: true,
	}
	return result
}

// CompletionObservedNativeRequestsExactly returns an expectation that the native requests present in the returned
// Completion snapshot are exactly the supplied locators in the same order.
// This is observed-snapshot exactness: it remains evaluable when Completion is partial or truncated and does not claim
// that omitted, unobserved subjects do not exist.
func CompletionObservedNativeRequestsExactly(locators ...CompletionNativeRequestLocator) CompletionExpectation {
	states := slices.Clone(locators)
	value := observedNativeRequests{
		states: states,
	}
	return value
}

// CompletionNativeRequestsExactly checks the complete ordered native-request
// collection. Exactness requires a complete observation.
func CompletionNativeRequestsExactly(locators ...CompletionNativeRequestLocator) CompletionExpectation {
	states := slices.Clone(locators)
	expectation := nativeRequests{
		states: states,
	}
	return expectation
}

// Kind returns an expectation that the located native request has exactly kind.
func (l CompletionNativeRequestLocator) Kind(kind cli.CompletionNativeKind) CompletionExpectation {
	e := nativeKind{
		request: l,
		kind:    kind,
	}
	return e
}

// Mode returns an expectation that the located native request has exactly mode.
func (l CompletionNativeRequestLocator) Mode(mode cli.CompletionNativeMode) CompletionExpectation {
	e := nativeMode{
		request: l,
		mode:    mode,
	}
	return e
}

// Required returns an expectation that the located native request is marked required.
func (l CompletionNativeRequestLocator) Required() CompletionExpectation {
	e := nativeRequired{
		request: l,
	}
	return e
}

// Conditional returns an expectation that the located native request is marked conditional.
func (l CompletionNativeRequestLocator) Conditional() CompletionExpectation {
	e := nativeConditional{
		request: l,
	}
	return e
}

type nativeRequests struct {
	states []CompletionNativeRequestLocator
}

type observedNativeRequests struct {
	states []CompletionNativeRequestLocator
}

func (l CompletionNativeRequestLocator) resolve(result cli.Completion) resolution[row[cli.CompletionNativeRequest]] {
	name := evaluationText("completion native request")
	label := subjectAt(name, l.index)
	if l.index >= len(result.NativeRequests) {
		return semanticPopulation.miss[row[cli.CompletionNativeRequest]](result, label, "completion native request is absent")
	}
	request := row[cli.CompletionNativeRequest]{
		index:  l.index,
		record: result.NativeRequests[l.index],
	}
	r := resolution[row[cli.CompletionNativeRequest]]{
		status:  resolutionFound,
		value:   request,
		subject: label,
	}
	return r
}

func (nativeRequests) completionExpectation() {}

func (e nativeRequests) evaluateCompletion(result cli.Completion) evaluationResult {
	subject := evaluationText("completion native requests")
	if gap := completionAuthorityGap(result); gap != nil {
		expected := evaluationText("exact authoritative collection")
		return notProvableResult(subject, expected, gap)
	}
	if len(result.NativeRequests) != len(e.states) {
		want := fmt.Sprintf("%d entries", len(e.states))
		seen := fmt.Sprintf("%d entries", len(result.NativeRequests))
		expected := evaluationText(want)
		actual := evaluationText(seen)
		return disprovedResult(subject, expected, actual)
	}
	for index, state := range e.states {
		resolved := state.resolve(result)
		if resolved.status != resolutionFound {
			resolved.subject = subject
			text := fmt.Sprintf("entry %d", index)
			expected := evaluationText(text)
			return resolved.failure(expected)
		}
		if resolved.value.index != index {
			want := fmt.Sprintf("locator entry %d at authoritative index %d", index, index)
			seen := fmt.Sprintf("resolved to index %d", resolved.value.index)
			expected := evaluationText(want)
			actual := evaluationText(seen)
			return disprovedResult(subject, expected, actual)
		}
	}
	return provedResult
}

func (e nativeRequests) invalid() (evaluationResult, bool) {
	subject := evaluationText("completion native requests")
	expected := evaluationText("exact completion native-request collection")
	missing := evaluationText("invalid completion native-request locator")
	return listFailure(subject, expected, missing, e.states)
}

func (observedNativeRequests) completionExpectation() {}

func (e observedNativeRequests) evaluateCompletion(result cli.Completion) evaluationResult {
	subject := evaluationText("observed completion native requests")
	if len(result.NativeRequests) != len(e.states) {
		text := fmt.Sprintf("%s snapshot (partial=%t truncated=%t)", subject, result.Partial, result.Truncated)
		label := evaluationText(text)
		want := fmt.Sprintf("observed count=%d", len(e.states))
		seen := fmt.Sprintf("observed count=%d", len(result.NativeRequests))
		expected := evaluationText(want)
		actual := evaluationText(seen)
		return disprovedResult(label, expected, actual)
	}
	for index, state := range e.states {
		if state.index >= len(result.NativeRequests) {
			text := fmt.Sprintf("observed entry %d", index)
			expected := evaluationText(text)
			actual := evaluationText("requested completion native request index is outside the observed snapshot")
			return disprovedResult(subject, expected, actual)
		}
		if state.index != index {
			want := fmt.Sprintf("observed locator at index %d", index)
			seen := fmt.Sprintf("resolved to index %d", state.index)
			expected := evaluationText(want)
			actual := evaluationText(seen)
			return disprovedResult(subject, expected, actual)
		}
	}
	return provedResult
}

func (l CompletionNativeRequestLocator) invalid() (evaluationField, evaluationField) {
	if !l.positioned() {
		return evaluationText("completion native request"), evaluationText("invalid completion native-request locator")
	}
	return nil, nil
}

func (l CompletionNativeRequestLocator) positioned() bool {
	return l.valid && l.index >= 0
}

func (e observedNativeRequests) invalid() (evaluationResult, bool) {
	subject := evaluationText("completion native requests")
	expected := evaluationText("observed completion native-request collection")
	missing := evaluationText("invalid completion native-request locator")
	return listFailure(subject, expected, missing, e.states)
}

type nativeKind struct {
	request CompletionNativeRequestLocator
	kind    cli.CompletionNativeKind
}

func (nativeKind) completionExpectation() {}

func (e nativeKind) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion native-request property")
	return coordinateFailure(e.request, expected)
}

func (e nativeKind) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.request.resolve(c)
	if r.status != resolutionFound {
		expected := evaluationText("native request property")
		return r.failure(expected)
	}
	value := r.value.record.Kind
	if value == e.kind {
		return provedResult
	}
	text := fmt.Sprintf("kind %v", e.kind)
	expected := evaluationText(text)
	text = fmt.Sprintf("kind %v", value)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

type nativeMode struct {
	request CompletionNativeRequestLocator
	mode    cli.CompletionNativeMode
}

func (nativeMode) completionExpectation() {}

func (e nativeMode) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion native-request property")
	return coordinateFailure(e.request, expected)
}

func (e nativeMode) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.request.resolve(c)
	if r.status != resolutionFound {
		expected := evaluationText("native request property")
		return r.failure(expected)
	}
	value := r.value.record.Mode
	if value == e.mode {
		return provedResult
	}
	text := fmt.Sprintf("mode %v", e.mode)
	expected := evaluationText(text)
	text = fmt.Sprintf("mode %v", value)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

type nativeRequired struct {
	request CompletionNativeRequestLocator
}

func (nativeRequired) completionExpectation() {}

func (e nativeRequired) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion native-request property")
	return coordinateFailure(e.request, expected)
}

func (e nativeRequired) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.request.resolve(c)
	if r.status != resolutionFound {
		expected := evaluationText("native request property")
		return r.failure(expected)
	}
	if r.value.record.Required {
		return provedResult
	}
	expected := evaluationText("required")
	actual := evaluationText("required=false")
	return disprovedResult(r.subject, expected, actual)
}

type nativeConditional struct {
	request CompletionNativeRequestLocator
}

func (nativeConditional) completionExpectation() {}

func (e nativeConditional) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion native-request property")
	return coordinateFailure(e.request, expected)
}

func (e nativeConditional) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.request.resolve(c)
	if r.status != resolutionFound {
		expected := evaluationText("native request property")
		return r.failure(expected)
	}
	if r.value.record.Conditional {
		return provedResult
	}
	expected := evaluationText("conditional")
	actual := evaluationText("conditional=false")
	return disprovedResult(r.subject, expected, actual)
}
