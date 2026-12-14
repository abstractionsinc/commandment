package clitest

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/abstractionsinc/commandment/cli"
)

// CompletionObservedMessagesExactly returns an expectation that the messages present in the returned Completion
// snapshot exactly equal the supplied messages in order.
// This is observed-snapshot exactness, so partial or truncated Completion does not by itself make the expectation
// not provable. Failure reporting does not expose sensitive message text.
func CompletionObservedMessagesExactly(messages ...cli.CompletionMessage) CompletionExpectation {
	messages = slices.Clone(messages)
	return completionObservedMessages(messages)
}

// CompletionNotPartial returns an expectation that the returned Completion does not carry the Partial marker.
func CompletionNotPartial() CompletionExpectation {
	e := completionPartial(false)
	return e
}

// CompletionNotTruncated returns an expectation that the returned Completion does not carry the Truncated marker.
func CompletionNotTruncated() CompletionExpectation {
	e := completionTruncated(false)
	return e
}

// CompletionNoRefreshOnInput returns an expectation that the returned Completion does not request refresh on further
// input.
func CompletionNoRefreshOnInput() CompletionExpectation {
	e := completionRefreshOnInput(false)
	return e
}

// CompletionObservedInputSourcesExactly returns a Completion expectation that the sources of kind present in the
// returned Completion source map have exactly the supplied distinct semantic members.
// This is observed-snapshot membership, not an assertion that a partial or truncated Completion contains every source
// that could exist. The map has no semantic iteration order.
func CompletionObservedInputSourcesExactly(kind cli.InputKind, sources ...InputSourceLocator) CompletionExpectation {
	sources = slices.Clone(sources)
	expectation := completionObservedInputSources{
		kind:    kind,
		sources: sources,
	}
	return expectation
}

// CompletionPartial checks that the Completion is partial.
func CompletionPartial() CompletionExpectation {
	e := completionPartial(true)
	return e
}

// CompletionTruncated checks that the Completion is truncated.
func CompletionTruncated() CompletionExpectation {
	e := completionTruncated(true)
	return e
}

// CompletionRefreshOnInput checks that the Completion requests refresh when
// input changes.
func CompletionRefreshOnInput() CompletionExpectation {
	e := completionRefreshOnInput(true)
	return e
}

// CompletionReplace checks the exact replacement span reported by Completion.
func CompletionReplace(span cli.CompletionSpan) CompletionExpectation {
	expectation := completionReplace{
		span: span,
	}
	return expectation
}

// CompletionMessagesExactly checks the complete ordered Completion message
// collection. Exactness requires a complete observation; withheld sensitive
// message text is not proof of the underlying semantic message.
func CompletionMessagesExactly(messages ...cli.CompletionMessage) CompletionExpectation {
	messages = slices.Clone(messages)
	expectation := completionMessages{
		messages: messages,
	}
	return expectation
}

// CompletionRankingAlgorithm checks the ranking algorithm reported by
// Completion.
func CompletionRankingAlgorithm(algorithm cli.CompletionRankingAlgorithm) CompletionExpectation {
	expectation := completionRanking{
		algorithm: algorithm,
	}
	return expectation
}

// CompletionSpacing checks the spacing policy reported by Completion.
func CompletionSpacing(spacing cli.CompletionSpacing) CompletionExpectation {
	expectation := completionSpacing{
		spacing: spacing,
	}
	return expectation
}

type completionMessages struct {
	messages []cli.CompletionMessage
}

type completionObservedMessages []cli.CompletionMessage

type completionObservedInputSources struct {
	kind    cli.InputKind
	sources []InputSourceLocator
}

type completionReplace struct{ span cli.CompletionSpan }

type completionRanking struct {
	algorithm cli.CompletionRankingAlgorithm
}

type completionSpacing struct{ spacing cli.CompletionSpacing }

// The population controls absence and exactness without changing the artifact.
type completionScope uint8

const (
	semanticPopulation completionScope = iota
	returnedPopulation
)

func completionAuthorityGap(c cli.Completion) evaluationField {
	switch {
	case c.Partial && c.Truncated:
		return evaluationText("completion observation is partial and truncated")
	case c.Partial:
		return evaluationText("completion observation is partial")
	case c.Truncated:
		return evaluationText("completion observation is truncated")
	default:
		return nil
	}
}

func (s completionScope) gap(c cli.Completion) evaluationField {
	switch s {
	case semanticPopulation:
		return completionAuthorityGap(c)
	case returnedPopulation:
		return nil
	default:
		panic("clitest: invalid completion scope")
	}
}

func (s completionScope) miss[T any](c cli.Completion, subject evaluationField, absent string) resolution[T] {
	r := resolution[T]{
		subject: subject,
	}
	if s.gap(c) == nil {
		r.status = resolutionAbsent
		r.detail = evaluationText(absent)
		return r
	}
	detail := evaluationText("is not present in an incomplete completion observation")
	r.status = resolutionNotProvable
	r.detail = qualifySubject(subject, detail)
	return r
}

func completionReport(result cli.Completion) cli.DiagnosticReport {
	report := cli.DiagnosticReport{
		Diagnostics: result.Diagnostics,
		Sources:     result.Sources,
		Origins:     result.Origins,
		Repairs:     result.Repairs,
		Truncated:   result.DiagnosticsTruncated,
	}

	return report
}

func (completionMessages) completionExpectation() {}

func (e completionMessages) evaluateCompletion(c cli.Completion) evaluationResult {
	subject := evaluationText("completion messages")
	if gap := completionAuthorityGap(c); gap != nil {
		expected := evaluationText("exact authoritative messages")
		return notProvableResult(subject, expected, gap)
	}
	if len(c.Messages) != len(e.messages) {
		want := fmt.Sprintf("%d messages", len(e.messages))
		seen := fmt.Sprintf("%d messages", len(c.Messages))
		expected := evaluationText(want)
		actual := evaluationText(seen)
		return disprovedResult(subject, expected, actual)
	}
	var protectedText bool
	for index, expected := range e.messages {
		actual := c.Messages[index]
		// The public producer clears sensitive Text, not Kind or Sensitive.
		// A disagreement on either published field is definite, but a
		// withheld string can neither prove nor disprove semantic equality.
		if actual.Kind != expected.Kind || actual.Sensitive != expected.Sensitive {
			want := fmt.Sprintf("message %d kind=%v sensitive=%t (text=<redacted>)", index, expected.Kind, expected.Sensitive)
			expectedField := evaluationText(want)
			seen := fmt.Sprintf("message %d kind=%v sensitive=%t (text=<redacted>)", index, actual.Kind, actual.Sensitive)
			observedField := evaluationText(seen)
			return disprovedResult(subject, expectedField, observedField)
		}
		if actual.Sensitive {
			protectedText = true
			continue
		}
		if actual.Text != expected.Text {
			field := completionMessageField{
				index: index,
				value: expected,
			}
			observedMessage := completionMessageField{
				index: index,
				value: actual,
			}
			return disprovedResult(subject, field, observedMessage)
		}
	}
	if protectedText {
		expected := evaluationText("redacted expected message text")
		actual := evaluationText("redacted observed message text")
		return notProvableResult(subject, expected, actual)
	}
	return provedResult
}

func (e completionMessages) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (completionObservedMessages) completionExpectation() {}

func (e completionObservedMessages) evaluateCompletion(c cli.Completion) evaluationResult {
	var firstMismatch *int
	var expectedSensitive bool
	var observedSensitive bool
	common := min(len(e), len(c.Messages))
	for index := range common {
		if e[index].Sensitive {
			expectedSensitive = true
		}
		if c.Messages[index].Sensitive {
			observedSensitive = true
		}
		if firstMismatch == nil && e[index] != c.Messages[index] {
			firstMismatch = new(index)
		}
	}
	for index := common; index < len(e); index++ {
		if e[index].Sensitive {
			expectedSensitive = true
		}
	}
	for index := common; index < len(c.Messages); index++ {
		if c.Messages[index].Sensitive {
			observedSensitive = true
		}
	}
	if firstMismatch == nil && len(e) == len(c.Messages) {
		return provedResult
	}
	text := fmt.Sprintf("observed completion messages snapshot (partial=%t truncated=%t)", c.Partial, c.Truncated)
	subject := evaluationText(text)
	if expectedSensitive {
		want := fmt.Sprintf("count=%d with sensitive text <redacted>", len(e))
		seen := fmt.Sprintf("count=%d", len(c.Messages))
		expected := evaluationText(want)
		actual := evaluationText(seen)
		return disprovedResult(subject, expected, actual)
	}
	if observedSensitive {
		want := fmt.Sprintf("count=%d", len(e))
		seen := fmt.Sprintf("count=%d with sensitive text <redacted>", len(c.Messages))
		expected := evaluationText(want)
		actual := evaluationText(seen)
		return disprovedResult(subject, expected, actual)
	}
	if len(e) != len(c.Messages) {
		field := cardinalityField{
			name:  "expected completion messages",
			count: len(e),
		}
		observedCount := cardinalityField{
			name:  "observed completion messages",
			count: len(c.Messages),
		}
		return disprovedResult(subject, field, observedCount)
	}
	index := *firstMismatch
	field := completionMessageField{
		index: index,
		value: e[index],
	}
	observedMessage := completionMessageField{
		index: index,
		value: c.Messages[index],
	}
	return disprovedResult(subject, field, observedMessage)
}

func (e completionObservedMessages) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (completionObservedInputSources) completionExpectation() {}

func (e completionObservedInputSources) evaluateCompletion(result cli.Completion) evaluationResult {
	report := completionReport(result)
	return observedInputSourcesExactly(report, e.kind, e.sources)
}

type completionPartial bool

func (completionPartial) completionExpectation() {}

func (completionPartial) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e completionPartial) evaluateCompletion(c cli.Completion) evaluationResult {
	if c.Partial == bool(e) {
		return provedResult
	}
	subject := evaluationText("completion partiality")
	if !e {
		subject = evaluationText("completion Partial")
	}
	text := strconv.FormatBool(bool(e))
	expected := evaluationText(text)
	text = strconv.FormatBool(c.Partial)
	actual := evaluationText(text)
	return disprovedResult(subject, expected, actual)
}

type completionTruncated bool

func (completionTruncated) completionExpectation() {}

func (completionTruncated) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e completionTruncated) evaluateCompletion(c cli.Completion) evaluationResult {
	if c.Truncated == bool(e) {
		return provedResult
	}
	subject := evaluationText("completion truncation")
	if !e {
		subject = evaluationText("completion Truncated")
	}
	text := strconv.FormatBool(bool(e))
	expected := evaluationText(text)
	text = strconv.FormatBool(c.Truncated)
	actual := evaluationText(text)
	return disprovedResult(subject, expected, actual)
}

type completionRefreshOnInput bool

func (completionRefreshOnInput) completionExpectation() {}

func (completionRefreshOnInput) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e completionRefreshOnInput) evaluateCompletion(c cli.Completion) evaluationResult {
	if c.RefreshOnInput == bool(e) {
		return provedResult
	}
	subject := evaluationText("completion refresh-on-input")
	if !e {
		subject = evaluationText("completion RefreshOnInput")
	}
	text := strconv.FormatBool(bool(e))
	expected := evaluationText(text)
	text = strconv.FormatBool(c.RefreshOnInput)
	actual := evaluationText(text)
	return disprovedResult(subject, expected, actual)
}

func (completionReplace) completionExpectation() {}

func (e completionReplace) evaluateCompletion(result cli.Completion) evaluationResult {
	if result.Replace == e.span {
		return provedResult
	}
	field := completionSpanField(e.span)
	observedSpan := completionSpanField(result.Replace)
	subject := evaluationText("completion replacement")
	return disprovedResult(subject, field, observedSpan)
}

func (e completionReplace) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (completionRanking) completionExpectation() {}

func (e completionRanking) evaluateCompletion(result cli.Completion) evaluationResult {
	if result.RankingAlgorithm == e.algorithm {
		return provedResult
	}
	subject := evaluationText("completion ranking")
	expected := quotedTextField(e.algorithm)
	actual := quotedTextField(result.RankingAlgorithm)
	return disprovedResult(subject, expected, actual)
}

func (e completionRanking) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (completionSpacing) completionExpectation() {}

func (e completionSpacing) evaluateCompletion(result cli.Completion) evaluationResult {
	if result.Spacing == e.spacing {
		return provedResult
	}
	subject := evaluationText("completion spacing")
	want := fmt.Sprintf("%v", e.spacing)
	expected := evaluationText(want)
	seen := fmt.Sprintf("%v", result.Spacing)
	actual := evaluationText(seen)
	return disprovedResult(subject, expected, actual)
}

func (e completionSpacing) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e completionObservedInputSources) invalid() (evaluationResult, bool) {
	return observedInputSourceAuthored(e.sources)
}
