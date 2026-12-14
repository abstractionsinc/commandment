package clitest

import (
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// CompletionDelegationLocator identifies the delegated-completion relationship
// in a Completion result for clitest semantic expectation. Its coordinates are
// interpreted only against the Completion observation being evaluated. Its zero
// value is invalid.
type CompletionDelegationLocator struct {
	_     [0]func()
	valid bool
}

// CompletionDelegation returns the expected coordinate for the optional Completion delegation relationship. When an
// incomplete Completion carries no delegation, its absence and dependent properties are not provable.
func CompletionDelegation() CompletionDelegationLocator {
	l := CompletionDelegationLocator{
		valid: true,
	}
	return l
}

// Present returns an expectation that the returned Completion carries a delegation relationship.
func (l CompletionDelegationLocator) Present() CompletionExpectation {
	e := delegationPresence{
		delegation: l,
		present:    true,
	}
	return e
}

// Absent returns an expectation that a complete Completion carries no delegation relationship. A missing delegation in
// a partial or truncated Completion is not expectation of absence.
func (l CompletionDelegationLocator) Absent() CompletionExpectation {
	e := delegationPresence{
		delegation: l,
		present:    false,
	}
	return e
}

// ArgsExactly returns an expectation that the delegation arguments exactly equal args in order.
func (l CompletionDelegationLocator) ArgsExactly(args ...string) CompletionExpectation {
	args = slices.Clone(args)
	e := delegationArgs{
		delegation: l,
		args:       args,
	}
	return e
}

// Cursor returns an expectation that the delegation carries exactly cursor.
func (l CompletionDelegationLocator) Cursor(cursor cli.CompletionCursor) CompletionExpectation {
	e := delegationCursor{
		delegation: l,
		cursor:     cursor,
	}
	return e
}

// Sensitive returns an expectation that the delegation is present and marked sensitive. When a sensitive delegation
// mismatches, clitest redacts both expected and observed delegation-property details.
func (l CompletionDelegationLocator) Sensitive() CompletionExpectation {
	e := delegationSensitive{
		delegation: l,
	}
	return e
}

func (l CompletionDelegationLocator) resolve(c cli.Completion) resolution[cli.CompletionDelegation] {
	r := resolution[cli.CompletionDelegation]{
		subject: evaluationText("completion delegation"),
	}
	if !l.valid {
		r.status = resolutionInvalid
		r.detail = observed(subjectDelegation, observationInvalidLocator)
		return r
	}
	if c.Delegation != nil {
		r.status = resolutionFound
		r.value = *c.Delegation
		return r
	}
	if gap := completionAuthorityGap(c); gap != nil {
		r.status = resolutionNotProvable
		r.detail = gap
		return r
	}
	r.status = resolutionAbsent
	r.detail = observed(subjectDelegation, observationAbsent)
	return r
}

type delegationPresence struct {
	delegation CompletionDelegationLocator
	present    bool
}

func (delegationPresence) completionExpectation() {}
func (delegationPresence) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e delegationPresence) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.delegation.resolve(c)
	if r.status == resolutionInvalid {
		expected := evaluationText("valid delegation coordinate")
		return r.failure(expected)
	}
	var expected evaluationField = requirementAbsent
	if e.present {
		expected = evaluationText("present")
	}
	if r.status == resolutionAbsent && !e.present {
		return provedResult
	}
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if e.present {
		return provedResult
	}
	if r.value.Sensitive {
		return delegationMismatch(r.subject)
	}
	actual := evaluationText("present")
	return disprovedResult(r.subject, expected, actual)
}

type delegationArgs struct {
	delegation CompletionDelegationLocator
	args       []string
}

func (delegationArgs) completionExpectation() {}
func (delegationArgs) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e delegationArgs) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.delegation.resolve(c)
	if r.status == resolutionInvalid {
		expected := evaluationText("valid delegation coordinate")
		return r.failure(expected)
	}
	if r.status != resolutionFound {
		expected := evaluationText("requested delegation args (unverified)")
		return r.failure(expected)
	}
	if slices.Equal(r.value.Args, e.args) {
		return provedResult
	}
	if r.value.Sensitive {
		return delegationMismatch(r.subject)
	}
	name := evaluationText("args")
	expectedArgs := stringsField(e.args)
	actualArgs := stringsField(r.value.Args)
	expected := property(name, expectedArgs)
	actual := property(name, actualArgs)
	return disprovedResult(r.subject, expected, actual)
}

type delegationCursor struct {
	delegation CompletionDelegationLocator
	cursor     cli.CompletionCursor
}

func (delegationCursor) completionExpectation() {}
func (delegationCursor) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e delegationCursor) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.delegation.resolve(c)
	if r.status == resolutionInvalid {
		expected := evaluationText("valid delegation coordinate")
		return r.failure(expected)
	}
	expected := completionCursorField(e.cursor)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Cursor == e.cursor {
		return provedResult
	}
	if r.value.Sensitive {
		return delegationMismatch(r.subject)
	}
	actual := completionCursorField(r.value.Cursor)
	return disprovedResult(r.subject, expected, actual)
}

type delegationSensitive struct {
	delegation CompletionDelegationLocator
}

func (delegationSensitive) completionExpectation() {}
func (delegationSensitive) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e delegationSensitive) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.delegation.resolve(c)
	if r.status == resolutionInvalid {
		expected := evaluationText("valid delegation coordinate")
		return r.failure(expected)
	}
	if r.status != resolutionFound {
		return r.failure(requirementSensitive)
	}
	if r.value.Sensitive {
		return provedResult
	}
	actual := evaluationText("sensitive=false")
	return disprovedResult(r.subject, requirementSensitive, actual)
}

func delegationMismatch(subject evaluationField) evaluationResult {
	expected := evaluationText("redacted expected delegation property")
	actual := evaluationText("redacted observed delegation property")
	return disprovedResult(subject, expected, actual)
}
