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

// CompletionDeclarationLocator identifies the public completion capabilities attached to a flag
// or argument term. Its zero value is invalid; it does not identify a Completion result.
type CompletionDeclarationLocator struct {
	_      [0]func()
	parent completionParent
}

type completionParent interface{ completionParent() }

type (
	completionOnFlag struct{ flag FlagLocator }
	completionOnTerm struct{ term ArgumentTermLocator }
)

func (completionOnFlag) completionParent() {}
func (completionOnTerm) completionParent() {}

// Dynamic checks the declaration's dynamic completion capability.
func (l CompletionDeclarationLocator) Dynamic() DeclarationExpectation {
	e := completionDynamic{
		completion: l,
	}
	return e
}

// Delegated checks the declaration's delegated completion capability.
func (l CompletionDeclarationLocator) Delegated() DeclarationExpectation {
	e := completionDelegated{
		completion: l,
	}
	return e
}

// Native checks the kind and mode of the declaration's native completion capability.
func (l CompletionDeclarationLocator) Native(kind cli.CompletionNativeKind, mode cli.CompletionNativeMode) DeclarationExpectation {
	e := completionNative{
		completion: l,
		kind:       kind,
		mode:       mode,
	}
	return e
}

// DependenciesExactly checks the complete semantic dependency list in public order.
func (l CompletionDeclarationLocator) DependenciesExactly(values ...ValueLocator) DeclarationExpectation {
	values = slices.Clone(values)
	e := completionDependencies{
		completion: l,
		values:     values,
	}
	return e
}

func (l CompletionDeclarationLocator) label() evaluationField {
	completion := evaluationText("completion")
	switch p := l.parent.(type) {
	case completionOnFlag:
		flag := p.flag.label()
		return qualifySubject(flag, completion)
	case completionOnTerm:
		term := p.term.label()
		return qualifySubject(term, completion)
	default:
		return evaluationText("completion declaration")
	}
}

func (l CompletionDeclarationLocator) invalid() (evaluationField, evaluationField) {
	switch p := l.parent.(type) {
	case completionOnFlag:
		if p.flag.valid() {
			return nil, nil
		}
	case completionOnTerm:
		if p.term.valid() {
			return nil, nil
		}
	case nil:
		label := l.label()
		detail := observed(subjectCompletionParent, observationInvalidLocator)
		return label, detail
	}
	label := l.label()
	return label, evaluationText("invalid completion declaration locator")
}

func (l CompletionDeclarationLocator) schema(s *cli.Schema) resolution[cli.CompletionDeclarationCapabilities] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.CompletionDeclarationCapabilities]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.schemaRecord(s)
}

func (l CompletionDeclarationLocator) schemaRecord(s *cli.Schema) resolution[cli.CompletionDeclarationCapabilities] {
	label := l.label()
	switch p := l.parent.(type) {
	case completionOnFlag:
		flag := p.flag.schemaRecord(s)
		return flag.project(flag.value.Completion, label)
	case completionOnTerm:
		term := p.term.schemaRecord(s)
		return term.project(term.value.Completion, label)
	default:
		panic("clitest: invalid completion parent")
	}
}

func (l CompletionDeclarationLocator) reference(ref cli.Reference) resolution[cli.CompletionDeclarationCapabilities] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.CompletionDeclarationCapabilities]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.referenceRecord(ref)
}

func (l CompletionDeclarationLocator) referenceRecord(ref cli.Reference) resolution[cli.CompletionDeclarationCapabilities] {
	label := l.label()
	switch p := l.parent.(type) {
	case completionOnFlag:
		flag := p.flag.referenceRecord(ref)
		return flag.project(flag.value.Completion, label)
	case completionOnTerm:
		term := p.term.referenceRecord(ref)
		return term.project(term.value.Completion, label)
	default:
		panic("clitest: invalid completion parent")
	}
}

func (l CompletionDeclarationLocator) inspection(i cli.Inspection) resolution[cli.CompletionDeclarationCapabilities] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.CompletionDeclarationCapabilities]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.inspectionRecord(i)
}

func (l CompletionDeclarationLocator) inspectionRecord(i cli.Inspection) resolution[cli.CompletionDeclarationCapabilities] {
	label := l.label()
	switch p := l.parent.(type) {
	case completionOnFlag:
		flag := p.flag.inspectionRecord(i)
		return flag.project(flag.value.Completion, label)
	case completionOnTerm:
		term := p.term.inspectionRecord(i)
		return term.project(term.value.Completion, label)
	default:
		panic("clitest: invalid completion parent")
	}
}

func identityPresent(identity cli.DeclarationIdentity) bool {
	switch identity.Kind {
	case cli.DeclarationKindCommand:
		return identity.Command != 0
	case cli.DeclarationKindCommandEntry:
		return identity.CommandEntry != 0
	case cli.DeclarationKindActionEntry:
		return identity.ActionEntry != 0
	case cli.DeclarationKindFlag:
		return identity.Flag != 0
	case cli.DeclarationKindFlagSpelling:
		return identity.FlagSpelling != 0
	case cli.DeclarationKindArgumentForm:
		return identity.ArgumentForm != 0
	case cli.DeclarationKindArgumentTerm:
		return identity.ArgumentTerm != 0
	case cli.DeclarationKindEnvironmentInput:
		return identity.EnvironmentInput != 0
	case cli.DeclarationKindValueDomainEntry:
		return identity.ValueDomainEntry != 0
	default:
		return false
	}
}

type completionDynamic struct{ completion CompletionDeclarationLocator }

func (e completionDynamic) evaluate(r resolution[cli.CompletionDeclarationCapabilities]) evaluationResult {
	subject := evaluationText("completion declaration")
	requirement := evaluationText("dynamic=true")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	if r.value.Dynamic {
		return provedResult
	}
	actual := evaluationText("dynamic=false")
	return disprovedResult(subject, requirement, actual)
}

func (e completionDynamic) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (completionDynamic) schemaExpectation()     {}
func (completionDynamic) referenceExpectation()  {}
func (completionDynamic) inspectionExpectation() {}

func (e completionDynamic) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.completion.schema(s)
	return e.evaluate(r)
}

func (e completionDynamic) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.completion.reference(ref)
	return e.evaluate(r)
}

func (e completionDynamic) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.completion.inspection(i)
	return e.evaluate(r)
}

type completionDelegated struct{ completion CompletionDeclarationLocator }

func (e completionDelegated) evaluate(r resolution[cli.CompletionDeclarationCapabilities]) evaluationResult {
	subject := evaluationText("completion declaration")
	requirement := evaluationText("delegated=true")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	if r.value.Delegated {
		return provedResult
	}
	actual := evaluationText("delegated=false")
	return disprovedResult(subject, requirement, actual)
}

func (e completionDelegated) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (completionDelegated) schemaExpectation()     {}
func (completionDelegated) referenceExpectation()  {}
func (completionDelegated) inspectionExpectation() {}

func (e completionDelegated) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.completion.schema(s)
	return e.evaluate(r)
}

func (e completionDelegated) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.completion.reference(ref)
	return e.evaluate(r)
}

func (e completionDelegated) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.completion.inspection(i)
	return e.evaluate(r)
}

type completionNative struct {
	completion CompletionDeclarationLocator
	kind       cli.CompletionNativeKind
	mode       cli.CompletionNativeMode
}

func (e completionNative) evaluate(r resolution[cli.CompletionDeclarationCapabilities]) evaluationResult {
	subject := evaluationText("completion declaration")
	text := fmt.Sprintf("native kind=%v mode=%v", e.kind, e.mode)
	requirement := evaluationText(text)
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	native := r.value.Native
	if native == nil {
		detail := evaluationText("native completion is absent")
		return disprovedResult(subject, requirement, detail)
	}
	if native.Kind == e.kind && native.Mode == e.mode {
		return provedResult
	}
	text = fmt.Sprintf("native kind=%v mode=%v", native.Kind, native.Mode)
	actual := evaluationText(text)
	return disprovedResult(subject, requirement, actual)
}

func (e completionNative) invalid() (evaluationResult, bool) { return evaluationResult{}, false }
func (completionNative) schemaExpectation()                  {}
func (completionNative) referenceExpectation()               {}
func (completionNative) inspectionExpectation()              {}

func (e completionNative) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.completion.schema(s)
	return e.evaluate(r)
}

func (e completionNative) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.completion.reference(ref)
	return e.evaluate(r)
}

func (e completionNative) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.completion.inspection(i)
	return e.evaluate(r)
}

type completionDependencies struct {
	completion CompletionDeclarationLocator
	values     []ValueLocator
}

func (completionDependencies) schemaExpectation()     {}
func (completionDependencies) referenceExpectation()  {}
func (completionDependencies) inspectionExpectation() {}

const completionDependencyRequirement = "exact semantic completion dependencies in order"

func (e completionDependencies) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.completion.schemaRecord(s)
	subject := evaluationText("completion declaration")
	requirement := evaluationText(completionDependencyRequirement)
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	resolve := func(value ValueLocator) resolution[cli.ValueID] {
		r := value.schemaRecord(s)
		return r.identity(r.value.ID)
	}
	actual := r.value.Dependencies
	comparison := compareOrder(actual, e.values, resolve)
	return comparison.compareAs(subject, requirement, "semantic dependencies")
}

func (e completionDependencies) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.completion.referenceRecord(ref)
	subject := evaluationText("completion declaration")
	requirement := evaluationText(completionDependencyRequirement)
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	resolve := func(value ValueLocator) resolution[cli.ValueID] {
		r := value.referenceRecord(ref)
		return r.identity(r.value.ID)
	}
	actual := r.value.Dependencies
	comparison := compareOrder(actual, e.values, resolve)
	return comparison.compareAs(subject, requirement, "semantic dependencies")
}

func (e completionDependencies) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.completion.inspectionRecord(i)
	subject := evaluationText("completion declaration")
	requirement := evaluationText(completionDependencyRequirement)
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	resolve := func(value ValueLocator) resolution[cli.ValueID] {
		return value.inspectionID(i)
	}
	actual := r.value.Dependencies
	comparison := compareOrder(actual, e.values, resolve)
	return comparison.compareAs(subject, requirement, "semantic dependencies")
}

func (e completionDependencies) invalid() (evaluationResult, bool) {
	subject := evaluationText("completion declaration")
	requirement := evaluationText(completionDependencyRequirement)
	missing := evaluationText("invalid completion declaration locator")
	if e.completion.parent == nil {
		outcome := disprovedResult(subject, requirement, missing)
		return outcome, true
	}
	if outcome, invalid := operandFailure(subject, requirement, missing, e.completion); invalid {
		return outcome, true
	}
	missingValue := observed(subjectValue, observationInvalidLocator)
	return listFailure(subject, requirement, missingValue, e.values)
}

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
