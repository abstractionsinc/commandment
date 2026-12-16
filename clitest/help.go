package clitest

import (
	"fmt"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// HelpPresentationExpectation is a closed presentation expectation over an
// already-observed public HelpPage. Use RequireHelpPresentation to evaluate it
// without running a Commandment operation or rendering golden text.
type HelpPresentationExpectation interface {
	helpPresentationExpectation()
	invalid() (evaluationResult, bool)
}

// RequireHelpPresentation checks already-observed public HelpPage presentation.
// It deliberately does not run Commandment or render golden text.
func RequireHelpPresentation(t testing.TB, page cli.HelpPage, expectations ...HelpPresentationExpectation) {
	t.Helper()
	var outcomes evaluationSummary
	for _, expectation := range expectations {
		if expectation == nil {
			subject := evaluationText("help presentation")
			expected := evaluationText("valid expectation")
			actual := evaluationText("nil expectation")
			outcome := disprovedResult(subject, expected, actual)
			outcomes.add(outcome)
			continue
		}
		evaluator, ok := expectation.(interface {
			evaluateHelp(page cli.HelpPage) evaluationResult
		})
		if !ok {
			message := fmt.Sprintf("clitest: invalid HelpPresentationExpectation implementation %T", expectation)
			panic(message)
		}
		if outcome, invalid := expectation.invalid(); invalid {
			outcomes.add(outcome)
			continue
		}
		outcome := evaluator.evaluateHelp(page)
		outcomes.add(outcome)
	}
	reportFailures(t, outcomes)
}

// HelpDescription returns a HelpPresentationExpectation that checks the public
// HelpPage description.
func HelpDescription(expected cli.Description) HelpPresentationExpectation {
	expectation := helpDescription{
		expected: expected,
	}
	return expectation
}

// HelpExamplesExactly returns a HelpPresentationExpectation that checks the
// complete ordered public HelpPage examples.
func HelpExamplesExactly(expected ...cli.Example) HelpPresentationExpectation {
	expected = slices.Clone(expected)
	expectation := helpExamples{
		expected: expected,
	}
	return expectation
}

type helpDescription struct{ expected cli.Description }

type helpExamples struct{ expected []cli.Example }

// HelpLabels returns an expectation that the localized presentation labels in HelpPage.Labels exactly equal expected.
func HelpLabels(expected cli.HelpLabels) HelpPresentationExpectation {
	expectation := helpLabels{
		expected: expected,
	}
	return expectation
}

// HelpUsageExactly returns an expectation that HelpPage.Usage exactly equals a snapshot of the supplied lines in
// presentation order.
func HelpUsageExactly(expected ...string) HelpPresentationExpectation {
	expected = slices.Clone(expected)
	e := helpUsage{
		expected: expected,
	}
	return e
}

// HelpSelectedPathExactly returns an expectation that HelpPage.SelectedPath exactly equals a snapshot of the supplied
// path components in order.
func HelpSelectedPathExactly(expected ...string) HelpPresentationExpectation {
	expected = slices.Clone(expected)
	e := helpSelectedPath{
		expected: expected,
	}
	return e
}

// HelpRequestedPathExactly returns an expectation that HelpPage.RequestedPath exactly equals a snapshot of the supplied
// path components in order.
func HelpRequestedPathExactly(expected ...string) HelpPresentationExpectation {
	expected = slices.Clone(expected)
	e := helpRequestedPath{
		expected: expected,
	}
	return e
}

type helpPresentationCoordinate interface{ helpPresentationCoordinate() }

type helpTextCoordinate struct{ text string }

type helpIndexCoordinate struct{ index int }

func (helpTextCoordinate) helpPresentationCoordinate()  {}
func (helpIndexCoordinate) helpPresentationCoordinate() {}

type helpLabels struct{ expected cli.HelpLabels }

// Render only authored structural coordinates. Do not use expectation payloads
// or unresolved value data to name a Help proof subject.
func helpCoordinateLabel(base evaluationField, selector helpPresentationCoordinate) evaluationField {
	switch coordinate := selector.(type) {
	case helpTextCoordinate:
		return subjectNamed(base, coordinate.text)
	case helpIndexCoordinate:
		return subjectAt(base, coordinate.index)
	case helpFlagTextCoordinate:
		if coordinate.actionOnly {
			base = evaluationText("help action flag")
		}
		return subjectNamed(base, coordinate.text)
	default:
		return base
	}
}

func helpExistence[T any](r resolution[T], expected bool) evaluationResult {
	present := r.status == resolutionFound
	if (r.status == resolutionFound || r.status == resolutionAbsent) && present == expected {
		return provedResult
	}
	name := evaluationText("exists")
	want := evaluationBool(expected)
	requirement := property(name, want)
	switch r.status {
	case resolutionNotProvable:
		fallback := evaluationText("help detail is unavailable")
		r.detail = nonempty(r.detail, fallback)
	case resolutionAmbiguous:
		fallback := evaluationText("locator is ambiguous")
		r.detail = nonempty(r.detail, fallback)
	case resolutionInvalid:
		fallback := evaluationText("locator is invalid")
		r.detail = nonempty(r.detail, fallback)
	default:
		seen := evaluationBool(present)
		actual := property(name, seen)
		return disprovedResult(r.subject, requirement, actual)
	}
	return r.failure(requirement)
}

func (helpLabels) helpPresentationExpectation() {}

func (e helpLabels) evaluateHelp(page cli.HelpPage) evaluationResult {
	if page.Labels == e.expected {
		return provedResult
	}
	field := helpLabelsField(e.expected)
	observedField := helpLabelsField(page.Labels)
	subject := evaluationText("help labels")
	name := evaluationText("labels")
	expected := property(name, field)
	noun := evaluationText("labels")
	actual := property(noun, observedField)
	return disprovedResult(subject, expected, actual)
}

func (e helpLabels) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (helpDescription) helpPresentationExpectation() {}

func (e helpDescription) evaluateHelp(page cli.HelpPage) evaluationResult {
	subject := evaluationText("help description")
	return compareDescription(subject, e.expected, page.Description)
}

func (e helpDescription) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (helpExamples) helpPresentationExpectation() {}

func (e helpExamples) evaluateHelp(page cli.HelpPage) evaluationResult {
	subject := evaluationText("help examples")
	return compareSequence(subject, examplesLabel, e.expected, page.Examples)
}

func (e helpExamples) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func helpCoordinateAuthored(selector helpPresentationCoordinate) bool {
	if selector == nil {
		return false
	}
	switch selector := selector.(type) {
	case helpIndexCoordinate:
		return selector.index >= 0
	case helpTextCoordinate:
		return true
	case helpFlagTextCoordinate:
		return true
	default:
		return false
	}
}

type helpUsage struct {
	expected []string
}

func (helpUsage) helpPresentationExpectation() {}
func (helpUsage) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e helpUsage) evaluateHelp(p cli.HelpPage) evaluationResult {
	subject := evaluationText("help usage")
	return compareSequence(subject, "usage", e.expected, p.Usage)
}

type helpSelectedPath struct {
	expected []string
}

func (helpSelectedPath) helpPresentationExpectation() {}
func (helpSelectedPath) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e helpSelectedPath) evaluateHelp(p cli.HelpPage) evaluationResult {
	subject := evaluationText("help selected path")
	return compareSequence(subject, "selected path", e.expected, p.SelectedPath)
}

type helpRequestedPath struct {
	expected []string
}

func (helpRequestedPath) helpPresentationExpectation() {}
func (helpRequestedPath) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e helpRequestedPath) evaluateHelp(p cli.HelpPage) evaluationResult {
	subject := evaluationText("help requested path")
	return compareSequence(subject, "requested path", e.expected, p.RequestedPath)
}

// The group parent is shared by mutually exclusive title and order coordinates.
type helpGroupCoordinate interface{ helpGroupCoordinate() }

type (
	helpGroupByTitle struct{ title string }
	helpGroupByIndex struct{ index int }
)

func (helpGroupByTitle) helpGroupCoordinate() {}
func (helpGroupByIndex) helpGroupCoordinate() {}

type helpGroupLocator struct {
	command    CommandLocator
	coordinate helpGroupCoordinate
}

// Static command and flag Help groups have the same complete title/index
// selection semantics. The group record stays typed, including its distinct
// membership representation. Only the title projection differs.
func selectHelpGroup[G any](coordinate helpGroupCoordinate, groups []G, commandLabel evaluationField, subject semanticSubject, title func(G) string) resolution[G] {
	switch coordinate := coordinate.(type) {
	case helpGroupByIndex:
		name := subjectAt(subject, coordinate.index)
		label := qualifySubject(commandLabel, name)
		if coordinate.index >= len(groups) {
			detail := observed(subject, observationAbsent)
			result := resolution[G]{
				status:  resolutionAbsent,
				subject: label,
				detail:  detail,
			}
			return result
		}
		result := resolution[G]{
			value:   groups[coordinate.index],
			status:  resolutionFound,
			subject: label,
		}
		return result
	case helpGroupByTitle:
		name := subjectNamed(subject, coordinate.title)
		label := qualifySubject(commandLabel, name)
		var first, count int
		for index, group := range groups {
			if title(group) == coordinate.title {
				if count == 0 {
					first = index
				}
				count++
			}
		}
		if count == 1 {
			result := resolution[G]{
				value:   groups[first],
				status:  resolutionFound,
				subject: label,
			}
			return result
		}
		if count > 1 {
			detail := cardinalityField{
				name:  "matches title indexes",
				count: count,
			}
			result := resolution[G]{
				status:  resolutionAmbiguous,
				subject: label,
				detail:  detail,
			}
			return result
		}
		detail := observed(subject, observationAbsent)
		result := resolution[G]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return result
	default:
		detail := observed(subject, observationInvalidLocator)
		result := resolution[G]{
			status:  resolutionInvalid,
			subject: subject,
			detail:  detail,
		}
		return result
	}
}

// The common coordinate has no command-group or flag-group identity of its
// own. Its typed expectation supplies the corresponding failure subject.
func (c helpGroupLocator) valid() bool {
	if !c.command.valid() {
		return false
	}
	switch coordinate := c.coordinate.(type) {
	case helpGroupByIndex:
		return coordinate.index >= 0
	case helpGroupByTitle:
		return true
	default:
		return false
	}
}

// A static Help group has a Boolean existence witness when membership is settled.
func staticGroupExistence[T any](r resolution[T], expected bool) evaluationResult {
	if r.status == resolutionAbsent {
		r.detail = evaluationText("exists=false")
	}
	return r.existence(expected)
}
