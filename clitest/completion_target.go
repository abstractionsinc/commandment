package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// CompletionTargetLocator identifies one completion target in a Completion
// result for clitest semantic expectation. Its coordinates are interpreted only
// against the Completion observation being evaluated. Its zero value is invalid.
type CompletionTargetLocator struct {
	_          [0]func()
	coordinate completionTargetCoordinate
	subjectSet bool
	subject    CompletionTargetSubject
}

// CompletionTargetSubject is the closed set of semantic subjects that can be
// named as a completion target.
type CompletionTargetSubject interface{ completionTargetSubject() }

// CompletionTarget returns an expected coordinate for the unique target of kind in a Completion observation. A missing
// match in a partial or truncated Completion does not establish absence.
func CompletionTarget(kind cli.CompletionTargetKind) CompletionTargetLocator {
	result := CompletionTargetLocator{
		coordinate: completionTargetByKind{
			kind: kind,
		},
	}
	return result
}

// CompletionTargetAt returns an expected coordinate for the target at index in Completion.Targets authoritative order.
// An out-of-range coordinate in a partial or truncated Completion is not treated as expectation of absence.
func CompletionTargetAt(index int) CompletionTargetLocator {
	result := CompletionTargetLocator{
		coordinate: completionTargetAtIndex{
			index: index,
		},
	}
	return result
}

// CompletionObservedTargetsExactly returns an expectation that the targets present in the returned Completion snapshot
// are exactly the supplied locators in the same order.
// This is observed-snapshot exactness: it remains evaluable when Completion is partial or truncated and does not claim
// that omitted, unobserved subjects do not exist.
func CompletionObservedTargetsExactly(locators ...CompletionTargetLocator) CompletionExpectation {
	states := slices.Clone(locators)
	value := completionObservedTargets{
		states: states,
	}
	return value
}

// CompletionTargetsExactly checks the complete ordered Completion target
// collection. Exactness requires a complete observation.
func CompletionTargetsExactly(locators ...CompletionTargetLocator) CompletionExpectation {
	states := slices.Clone(locators)
	expectation := completionTargetsExactly{
		states: states,
	}
	return expectation
}

// On refines the target coordinate to the same Completion target as the supplied public subject coordinate. The
// relationship is proved only from subject identity exposed by the Completion observation; an unavailable subject
// coordinate remains not provable.
func (l CompletionTargetLocator) On(subject CompletionTargetSubject) CompletionTargetLocator {
	if l.coordinate == nil {
		return CompletionTargetLocator{}
	}
	l.subjectSet = true
	l.subject = subject
	return l
}

// Present returns an expectation that the target coordinate resolves in the returned Completion.
func (l CompletionTargetLocator) Present() CompletionExpectation {
	value := completionTargetPresence{
		locator: l,
		present: true,
	}
	return value
}

// Kind returns an expectation that the located target has the exact CompletionTarget.Kind value.
func (l CompletionTargetLocator) Kind(kind cli.CompletionTargetKind) CompletionExpectation {
	e := completionTargetKind{
		target: l,
		kind:   kind,
	}
	return e
}

// Absent returns an expectation that the target coordinate is absent from a complete Completion observation. Partial or
// truncated observations cannot establish that absence.
func (l CompletionTargetLocator) Absent() CompletionExpectation {
	value := completionTargetPresence{
		locator: l,
		present: false,
	}
	return value
}

// Name returns an expectation that the located target carries exactly the observed completion-target name; it does not
// infer declaration identity from display text.
func (l CompletionTargetLocator) Name(name string) CompletionExpectation {
	e := completionTargetName{
		target: l,
		name:   name,
	}
	return e
}

// Spelling returns an expectation that the located target carries exactly the observed completion-target spelling.
func (l CompletionTargetLocator) Spelling(spelling string) CompletionExpectation {
	e := completionTargetSpelling{
		target:   l,
		spelling: spelling,
	}
	return e
}

// CommandPathExactly returns an expectation that the located target carries exactly path, in order, as its Completion
// command path.
func (l CompletionTargetLocator) CommandPathExactly(path ...string) CompletionExpectation {
	path = slices.Clone(path)
	e := completionTargetPath{
		target: l,
		path:   path,
	}
	return e
}

// TermIndex returns an expectation that the located target carries exactly index as its argument-term index.
func (l CompletionTargetLocator) TermIndex(index int) CompletionExpectation {
	e := completionTargetTermIndex{
		target: l,
		index:  index,
	}
	return e
}

// FlagValueForm returns an expectation that the located target carries exactly form as its flag-value form.
func (l CompletionTargetLocator) FlagValueForm(form cli.FlagValueForm) CompletionExpectation {
	e := completionTargetFlagValueForm{
		target: l,
		form:   form,
	}
	return e
}

// Occurrence returns an expectation that the located target carries exactly index as its occurrence coordinate.
func (l CompletionTargetLocator) Occurrence(index int) CompletionExpectation {
	e := completionTargetOccurrence{
		target: l,
		index:  index,
	}
	return e
}

// OnSelectedCommand returns an expectation that the located target carries a command identity equal to the Completion
// selection's selected command identity.
// The comparison uses identities from the same Completion observation, including operation-local materialized command
// identities; it does not require a Schema lookup.
func (l CompletionTargetLocator) OnSelectedCommand() CompletionExpectation {
	e := completionTargetSelectedCommand{
		target: l,
	}
	return e
}

// CommandIdentityPresent returns an expectation that the located completion target carries a nonzero command identity.
func (l CompletionTargetLocator) CommandIdentityPresent() CompletionExpectation {
	e := completionTargetCommandPresent{
		target: l,
	}
	return e
}

// ValueIdentityPresent returns an expectation that the located completion target carries a nonzero value identity.
func (l CompletionTargetLocator) ValueIdentityPresent() CompletionExpectation {
	e := completionTargetValuePresent{
		target: l,
	}
	return e
}

// TargetAt returns the target at index in the located item's ordered TargetIndexes relationship, preserving the target
// identity carried by the same Completion observation.
func (l CompletionItemLocator) TargetAt(index int) CompletionTargetLocator {
	if l.coordinate == nil {
		return CompletionTargetLocator{}
	}
	locator := CompletionTargetLocator{
		coordinate: completionTargetInItem{
			item:  l,
			index: index,
		},
	}
	return locator
}

// TargetsExactly returns an expectation that the located item's target relationships exactly equal targets in the same
// order. Exactness is not provable from a partial or truncated Completion.
func (l CompletionItemLocator) TargetsExactly(targets ...CompletionTargetLocator) CompletionExpectation {
	states := slices.Clone(targets)
	expectation := itemTargets{
		item:    l,
		targets: states,
	}
	return expectation
}

// Target returns the target referenced by the located native request's TargetIndex in the same Completion observation.
func (l CompletionNativeRequestLocator) Target() CompletionTargetLocator {
	if !l.valid {
		return CompletionTargetLocator{}
	}
	locator := CompletionTargetLocator{
		coordinate: completionTargetInNativeRequest{
			native: l,
		},
	}
	return locator
}

const completionTargetLabel = "completion target"

// The subject restriction is an additional filter on the closed target
// coordinate, not an alternative coordinate with inactive payload fields.
type completionTargetCoordinate interface{ completionTargetCoordinate() }

type completionTargetByKind struct{ kind cli.CompletionTargetKind }

func (completionTargetByKind) completionTargetCoordinate() {}

type completionTargetAtIndex struct{ index int }

func (completionTargetAtIndex) completionTargetCoordinate() {}

type completionTargetInItem struct {
	item  CompletionItemLocator
	index int
}

func (completionTargetInItem) completionTargetCoordinate() {}

type completionTargetInNativeRequest struct {
	native CompletionNativeRequestLocator
}

func (completionTargetInNativeRequest) completionTargetCoordinate() {}

type completionTargetPresence struct {
	locator CompletionTargetLocator
	present bool
}

type itemTargets struct {
	item    CompletionItemLocator
	targets []CompletionTargetLocator
}

type completionTargetsExactly struct {
	states []CompletionTargetLocator
}

type completionObservedTargets struct {
	states []CompletionTargetLocator
}

func (l CompletionTargetLocator) resolve(result cli.Completion, scope completionScope) resolution[row[cli.CompletionTarget]] {
	start, end := 0, len(result.Targets)
	var label evaluationField = evaluationText(completionTargetLabel)
	unresolved := resolution[row[cli.CompletionTarget]]{
		status: resolutionFound,
	}
	switch coordinate := l.coordinate.(type) {
	case completionTargetInItem:
		item := coordinate.item.resolve(result, semanticPopulation)
		name := evaluationText("target")
		label = indexedSubject(name, coordinate.index, item.subject)
		if item.status != resolutionFound {
			unresolved = item.project(row[cli.CompletionTarget]{}, label)
			break
		}
		if coordinate.index >= len(item.value.record.TargetIndexes) {
			unresolved = semanticPopulation.miss[row[cli.CompletionTarget]](result, label, "item target relationship is absent")
			break
		}
		absolute := item.value.record.TargetIndexes[coordinate.index]
		if absolute < 0 || absolute >= len(result.Targets) {
			result := resolution[row[cli.CompletionTarget]]{
				status:  resolutionInvalid,
				subject: label,
				detail:  evaluationText("item references an unavailable completion target"),
			}
			return result
		}
		start, end = absolute, absolute+1
	case completionTargetInNativeRequest:
		request := coordinate.native.resolve(result)
		name := evaluationText("target of")
		label = qualifySubject(name, request.subject)
		if request.status != resolutionFound {
			unresolved = request.project(row[cli.CompletionTarget]{}, label)
			break
		}
		absolute := request.value.record.TargetIndex
		if absolute < 0 || absolute >= len(result.Targets) {
			result := resolution[row[cli.CompletionTarget]]{
				status:  resolutionInvalid,
				subject: label,
				detail:  evaluationText("native request references an unavailable completion target"),
			}
			return result
		}
		start, end = absolute, absolute+1
	case completionTargetAtIndex:
		name := evaluationText("completion target")
		label = subjectAt(name, coordinate.index)
		if coordinate.index < len(result.Targets) {
			start, end = coordinate.index, coordinate.index+1
		} else {
			start, end = 0, 0
		}
	case completionTargetByKind:
		text := fmt.Sprintf("completion target kind %v", coordinate.kind)
		label = evaluationText(text)
	}

	var matchesSubject func(cli.CompletionTarget) bool
	if l.subjectSet {
		refinement := targetSubject(l.subject)
		if refinement.status == resolutionInvalid {
			return refinement.project(row[cli.CompletionTarget]{}, label)
		}
		// A subject refinement cannot disambiguate the independently named
		// item that owns this relationship.
		if unresolved.status == resolutionAmbiguous {
			return unresolved
		}
		if refinement.status != resolutionFound {
			return refinement.project(row[cli.CompletionTarget]{}, label)
		}
		matchesSubject = refinement.value
	}
	if unresolved.status != resolutionFound {
		return unresolved
	}

	kind, byKind := l.coordinate.(completionTargetByKind)
	var first, count int
	for index := start; index < end; index++ {
		target := result.Targets[index]
		if byKind && target.Kind != kind.kind {
			continue
		}
		if matchesSubject != nil && !matchesSubject(target) {
			continue
		}
		if count == 0 {
			first = index
		}
		count++
	}

	if count == 1 {
		if byKind {
			if gap := scope.gap(result); gap != nil {
				result := resolution[row[cli.CompletionTarget]]{
					status:  resolutionNotProvable,
					subject: label,
					detail:  gap,
				}
				return result
			}
		}
		entry := row[cli.CompletionTarget]{
			index:  first,
			record: result.Targets[first],
		}
		r := resolution[row[cli.CompletionTarget]]{
			status:  resolutionFound,
			value:   entry,
			subject: label,
		}
		return r
	}
	if count > 1 {
		detail := cardinalityField{
			name:  "matches completion-target indexes",
			count: count,
		}
		r := resolution[row[cli.CompletionTarget]]{
			status:  resolutionAmbiguous,
			subject: label,
			detail:  detail,
		}
		return r
	}
	r := scope.miss[row[cli.CompletionTarget]](result, label, "completion target is absent")
	return r
}

// targetSubject separates intrinsic validity from the identity lookup domains
// that Completion actually exposes. It never disambiguates a parent item.
func targetSubject(subject CompletionTargetSubject) resolution[func(cli.CompletionTarget) bool] {
	var r resolution[func(cli.CompletionTarget) bool]
	invalid := evaluationText("invalid completion-target subject locator")
	unavailable := evaluationText("completion observation does not expose the requested target-subject coordinate")
	switch l := subject.(type) {
	case CommandLocator:
		if !l.valid() {
			r.detail = invalid
			return r
		}
		if c, exact := l.coordinate.(*commandByID); exact {
			r.status = resolutionFound
			r.value = func(target cli.CompletionTarget) bool {
				return target.Command == c.id
			}
			return r
		}
		path, ok := l.pathCoordinate()
		if ok {
			r.status = resolutionFound
			r.value = func(target cli.CompletionTarget) bool {
				return slices.Equal(target.CommandPath, path)
			}
			return r
		}
	case ArgumentFormLocator:
		if !l.valid() {
			r.detail = invalid
			return r
		}
		if c, exact := l.coordinate.(formByID); exact {
			r.status = resolutionFound
			r.value = func(target cli.CompletionTarget) bool {
				return target.ArgumentFormID == c.id
			}
			return r
		}
	case ValueLocator:
		if !l.valid() {
			r.detail = invalid
			return r
		}
		if c, exact := l.coordinate.(*valueByID); exact {
			r.status = resolutionFound
			r.value = func(target cli.CompletionTarget) bool {
				return target.ValueID == c.id
			}
			return r
		}
	case FlagLocator:
		if !l.valid() {
			r.detail = invalid
			return r
		}
	case ArgumentTermLocator:
		if !l.valid() {
			r.detail = invalid
			return r
		}
	default:
		r.detail = invalid
		return r
	}
	r.status = resolutionNotProvable
	r.detail = unavailable
	return r
}

func (completionTargetPresence) completionExpectation() {}

func (e completionTargetPresence) evaluateCompletion(result cli.Completion) evaluationResult {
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
		actual := evaluationText("completion target is present")
		return disprovedResult(resolved.subject, requirementAbsent, actual)
	}
	return disprovedResult(resolved.subject, requirementAbsent, resolved.detail)
}

func (e completionTargetPresence) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion target presence")
	return coordinateFailure(e.locator, expected)
}

func (itemTargets) completionExpectation() {}

func (e itemTargets) evaluateCompletion(c cli.Completion) evaluationResult {
	item := e.item.resolve(c, semanticPopulation)
	if item.status != resolutionFound {
		expected := evaluationText("exact targets")
		return item.failure(expected)
	}
	name := evaluationText("targets")
	subject := qualifySubject(item.subject, name)
	expected := evaluationText("exact target collection")
	if gap := completionAuthorityGap(c); gap != nil {
		return notProvableResult(subject, expected, gap)
	}
	for _, index := range item.value.record.TargetIndexes {
		if index < 0 || index >= len(c.Targets) {
			required := evaluationText("valid authoritative target relationship")
			actual := evaluationText("item references unavailable target")
			return disprovedResult(subject, required, actual)
		}
	}
	resolve := func(l CompletionTargetLocator) resolution[int] {
		r := l.resolve(c, semanticPopulation)
		return r.project(r.value.index, r.subject)
	}
	comparison := compareOrder(item.value.record.TargetIndexes, e.targets, resolve)
	return comparison.compareAs(subject, expected, "targets")
}

func (e itemTargets) invalid() (evaluationResult, bool) {
	requirement := evaluationText("completion item targets")
	if outcome, invalid := coordinateFailure(e.item, requirement); invalid {
		return outcome, true
	}
	subject := evaluationText("completion targets")
	expected := evaluationText("exact item target collection")
	missing := evaluationText("invalid completion-target locator")
	return listFailure(subject, expected, missing, e.targets)
}

func (completionTargetsExactly) completionExpectation() {}

func (e completionTargetsExactly) evaluateCompletion(result cli.Completion) evaluationResult {
	subject := evaluationText("completion targets")
	expected := evaluationText("exact authoritative collection")
	if gap := completionAuthorityGap(result); gap != nil {
		return notProvableResult(subject, expected, gap)
	}
	resolve := func(state CompletionTargetLocator) resolution[int] {
		resolved := state.resolve(result, semanticPopulation)
		return resolved.project(resolved.value.index, resolved.subject)
	}
	comparison := compareOrdinals(len(result.Targets), e.states, resolve)
	return comparison.compareAs(subject, expected, "targets")
}

func (e completionTargetsExactly) invalid() (evaluationResult, bool) {
	subject := evaluationText(completionTargetLabel)
	expected := evaluationText("exact completion-target collection")
	missing := evaluationText("invalid completion-target locator")
	return listFailure(subject, expected, missing, e.states)
}

func (completionObservedTargets) completionExpectation() {}

func (e completionObservedTargets) evaluateCompletion(result cli.Completion) evaluationResult {
	text := fmt.Sprintf("observed completion targets snapshot (partial=%t truncated=%t)", result.Partial, result.Truncated)
	subject := evaluationText(text)
	resolve := func(state CompletionTargetLocator) resolution[int] {
		resolved := state.resolve(result, returnedPopulation)
		return resolved.project(resolved.value.index, resolved.subject)
	}
	comparison := compareOrdinals(len(result.Targets), e.states, resolve)
	expected := evaluationText("exact returned collection")
	return comparison.compareAs(subject, expected, "targets")
}

func (e completionObservedTargets) invalid() (evaluationResult, bool) {
	subject := evaluationText("completion targets")
	expected := evaluationText("observed completion-target collection")
	missing := evaluationText("invalid completion-target locator")
	return listFailure(subject, expected, missing, e.states)
}

func (l CompletionTargetLocator) invalid() (evaluationField, evaluationField) {
	if l.coordinate == nil {
		return evaluationText(completionTargetLabel), evaluationText("invalid completion-target locator")
	}
	switch coordinate := l.coordinate.(type) {
	case completionTargetAtIndex:
		if coordinate.index < 0 {
			return evaluationText(completionTargetLabel), evaluationText("invalid completion-target index")
		}
	case completionTargetInItem:
		if coordinate.index < 0 {
			return evaluationText(completionTargetLabel), evaluationText("invalid completion-target locator")
		}
		if coordinate.item.admission() != itemValid {
			return evaluationText(completionTargetLabel), evaluationText("invalid completion-target locator")
		}
	case completionTargetInNativeRequest:
		if !coordinate.native.positioned() {
			return evaluationText(completionTargetLabel), evaluationText("invalid completion-target locator")
		}
	case completionTargetByKind:
		// The zero/unknown classification is not a public target domain.
		if coordinate.kind == cli.CompletionTargetUnknown {
			return evaluationText(completionTargetLabel), evaluationText("invalid completion-target kind")
		}
	default:
		return evaluationText(completionTargetLabel), evaluationText("invalid completion-target locator")
	}
	return nil, nil
}

type completionTargetKind struct {
	target CompletionTargetLocator
	kind   cli.CompletionTargetKind
}

func (completionTargetKind) completionExpectation() {}

func (e completionTargetKind) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion target property")
	return coordinateFailure(e.target, expected)
}

func (e completionTargetKind) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.target.resolve(c, semanticPopulation)
	if r.status == resolutionFound && r.value.record.Kind == e.kind {
		return provedResult
	}
	name := evaluationText("kind")
	text := fmt.Sprint(e.kind)
	want := evaluationText(text)
	expected := property(name, want)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	text = fmt.Sprint(r.value.record.Kind)
	seen := evaluationText(text)
	actual := property(name, seen)
	return disprovedResult(r.subject, expected, actual)
}

type completionTargetName struct {
	target CompletionTargetLocator
	name   string
}

func (completionTargetName) completionExpectation() {}

func (e completionTargetName) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion target property")
	return coordinateFailure(e.target, expected)
}

func (e completionTargetName) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.target.resolve(c, semanticPopulation)
	if r.status == resolutionFound && r.value.record.Name == e.name {
		return provedResult
	}
	name := evaluationText("name")
	want := evaluationText(e.name)
	expected := property(name, want)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	seen := evaluationText(r.value.record.Name)
	actual := property(name, seen)
	return disprovedResult(r.subject, expected, actual)
}

type completionTargetSpelling struct {
	target   CompletionTargetLocator
	spelling string
}

func (completionTargetSpelling) completionExpectation() {}

func (e completionTargetSpelling) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion target property")
	return coordinateFailure(e.target, expected)
}

func (e completionTargetSpelling) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.target.resolve(c, semanticPopulation)
	if r.status == resolutionFound && r.value.record.Spelling == e.spelling {
		return provedResult
	}
	name := evaluationText("spelling")
	want := evaluationText(e.spelling)
	expected := property(name, want)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	seen := evaluationText(r.value.record.Spelling)
	actual := property(name, seen)
	return disprovedResult(r.subject, expected, actual)
}

type completionTargetFlagValueForm struct {
	target CompletionTargetLocator
	form   cli.FlagValueForm
}

func (completionTargetFlagValueForm) completionExpectation() {}

func (e completionTargetFlagValueForm) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion target property")
	return coordinateFailure(e.target, expected)
}

func (e completionTargetFlagValueForm) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.target.resolve(c, semanticPopulation)
	if r.status == resolutionFound && r.value.record.FlagValueForm == e.form {
		return provedResult
	}
	name := evaluationText("flag value form")
	text := fmt.Sprint(e.form)
	want := evaluationText(text)
	expected := property(name, want)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	text = fmt.Sprint(r.value.record.FlagValueForm)
	seen := evaluationText(text)
	actual := property(name, seen)
	return disprovedResult(r.subject, expected, actual)
}

type completionTargetTermIndex struct {
	target CompletionTargetLocator
	index  int
}

func (completionTargetTermIndex) completionExpectation() {}

func (e completionTargetTermIndex) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion target property")
	return coordinateFailure(e.target, expected)
}

func (e completionTargetTermIndex) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.target.resolve(c, semanticPopulation)
	if r.status == resolutionFound && r.value.record.TermIndex == e.index {
		return provedResult
	}
	text := fmt.Sprintf("term index %d", e.index)
	expected := evaluationText(text)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	text = fmt.Sprintf("term index %d", r.value.record.TermIndex)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

type completionTargetOccurrence struct {
	target CompletionTargetLocator
	index  int
}

func (completionTargetOccurrence) completionExpectation() {}

func (e completionTargetOccurrence) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion target property")
	return coordinateFailure(e.target, expected)
}

func (e completionTargetOccurrence) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.target.resolve(c, semanticPopulation)
	if r.status == resolutionFound && r.value.record.Occurrence == e.index {
		return provedResult
	}
	text := fmt.Sprintf("occurrence %d", e.index)
	expected := evaluationText(text)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	text = fmt.Sprintf("occurrence %d", r.value.record.Occurrence)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

type completionTargetPath struct {
	target CompletionTargetLocator
	path   []string
}

func (completionTargetPath) completionExpectation() {}

func (e completionTargetPath) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion target property")
	return coordinateFailure(e.target, expected)
}

func (e completionTargetPath) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.target.resolve(c, semanticPopulation)
	path := r.value.record.CommandPath
	if r.status == resolutionFound {
		matches := slices.Equal(path, e.path)
		if matches {
			return provedResult
		}
	}
	name := evaluationText("command path")
	want := stringsField(e.path)
	expected := property(name, want)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	seen := stringsField(path)
	actual := property(name, seen)
	return disprovedResult(r.subject, expected, actual)
}

type completionTargetCommandPresent struct {
	target CompletionTargetLocator
}

func (completionTargetCommandPresent) completionExpectation() {}

func (e completionTargetCommandPresent) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion target identity")
	return coordinateFailure(e.target, expected)
}

func (e completionTargetCommandPresent) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.target.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("target identity relation")
		return r.failure(expected)
	}
	if r.value.record.Command != 0 {
		return provedResult
	}
	expected := evaluationText("command identity present")
	actual := evaluationText("command identity is absent")
	return disprovedResult(r.subject, expected, actual)
}

type completionTargetValuePresent struct {
	target CompletionTargetLocator
}

func (completionTargetValuePresent) completionExpectation() {}

func (e completionTargetValuePresent) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion target identity")
	return coordinateFailure(e.target, expected)
}

func (e completionTargetValuePresent) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.target.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("target identity relation")
		return r.failure(expected)
	}
	if r.value.record.ValueID != 0 {
		return provedResult
	}
	expected := evaluationText("value identity present")
	actual := evaluationText("value identity is absent")
	return disprovedResult(r.subject, expected, actual)
}

type completionTargetSelectedCommand struct {
	target CompletionTargetLocator
}

func (completionTargetSelectedCommand) completionExpectation() {}

func (e completionTargetSelectedCommand) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion target identity")
	return coordinateFailure(e.target, expected)
}

func (e completionTargetSelectedCommand) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.target.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("target identity relation")
		return r.failure(expected)
	}
	expected := evaluationText("owned by selected command")
	id := r.value.record.Command
	if id == 0 {
		actual := evaluationText("target command identity is absent")
		return disprovedResult(r.subject, expected, actual)
	}
	if c.Selection.Selected == 0 {
		actual := evaluationText("selected-command identity is absent")
		return disprovedResult(r.subject, expected, actual)
	}
	if id == c.Selection.Selected {
		return provedResult
	}
	actual := evaluationText("target is not owned by the selected command")
	return disprovedResult(r.subject, expected, actual)
}
