package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// CompletionItemLocator identifies one completion item in a Completion result
// for clitest semantic expectation. Its coordinates are interpreted only against the
// Completion observation being evaluated. Its zero value is invalid.
type CompletionItemLocator struct {
	_          [0]func()
	coordinate itemCoordinate
}

// CompletionItem returns an expected coordinate for the unique item whose observed Value exactly equals value. It never
// chooses among duplicate values, and an unmatched value in an incomplete Completion is not expectation of absence.
func CompletionItem(value string) CompletionItemLocator {
	result := CompletionItemLocator{
		coordinate: itemByValue{
			value: value,
		},
	}
	return result
}

// CompletionItemAt returns an expected coordinate for the item at index in Completion.Items authoritative order. An
// out-of-range coordinate in a partial or truncated Completion remains not provable.
func CompletionItemAt(index int) CompletionItemLocator {
	result := CompletionItemLocator{
		coordinate: itemByIndex{
			index: index,
		},
	}
	return result
}

// CompletionObservedItemsExactly returns an expectation that the items present in the returned Completion snapshot are
// exactly the supplied locators in the same order.
// This is observed-snapshot exactness: it remains evaluable when Completion is partial or truncated and does not claim
// that omitted, unobserved subjects do not exist.
func CompletionObservedItemsExactly(locators ...CompletionItemLocator) CompletionExpectation {
	states := slices.Clone(locators)
	value := observedItems{
		states: states,
	}
	return value
}

// CompletionItemsExactly checks the complete Completion item collection in
// authoritative Commandment order. Exactness is not provable from an incomplete
// or truncated relevant domain.
func CompletionItemsExactly(locators ...CompletionItemLocator) CompletionExpectation {
	states := slices.Clone(locators)
	expectation := itemsExactly{
		states: states,
	}
	return expectation
}

// Present returns an expectation that the item coordinate resolves in the returned Completion.
func (l CompletionItemLocator) Present() CompletionExpectation {
	value := itemPresence{
		locator: l,
		present: true,
	}
	return value
}

// Value returns an expectation that the located item's semantic insertion value exactly equals value.
func (l CompletionItemLocator) Value(value string) CompletionExpectation {
	e := itemValue{
		item:  l,
		value: value,
	}
	return e
}

// DisplayText returns an expectation that the located item's observed presentation text exactly equals text.
func (l CompletionItemLocator) DisplayText(text string) CompletionExpectation {
	e := itemDisplayText{
		item: l,
		text: text,
	}
	return e
}

// Description returns an expectation that the located item's observed description exactly equals description.
func (l CompletionItemLocator) Description(description string) CompletionExpectation {
	e := itemDescription{
		item:        l,
		description: description,
	}
	return e
}

// Detail returns an expectation that the located item's observed detail exactly equals detail.
func (l CompletionItemLocator) Detail(detail string) CompletionExpectation {
	e := itemDetail{
		item:   l,
		detail: detail,
	}
	return e
}

// SearchTermsExactly returns an expectation that the located item's search terms exactly equal terms in authoritative
// order.
func (l CompletionItemLocator) SearchTermsExactly(terms ...string) CompletionExpectation {
	terms = slices.Clone(terms)
	e := itemSearchTerms{
		item:  l,
		terms: terms,
	}
	return e
}

// SortText returns an expectation that the located item's sort text exactly equals text.
func (l CompletionItemLocator) SortText(text string) CompletionExpectation {
	e := itemSortText{
		item: l,
		text: text,
	}
	return e
}

// CommitCharactersExactly returns an expectation that the located item's commit characters exactly equal characters in
// order.
func (l CompletionItemLocator) CommitCharactersExactly(characters ...rune) CompletionExpectation {
	characters = slices.Clone(characters)
	e := itemCommitCharacters{
		item:       l,
		characters: characters,
	}
	return e
}

// ReplacementExactly returns an expectation that the located item's replacement sequence exactly equals values in
// order.
func (l CompletionItemLocator) ReplacementExactly(values ...string) CompletionExpectation {
	values = slices.Clone(values)
	e := itemReplacement{
		item:   l,
		values: values,
	}
	return e
}

// Absent returns an expectation that the item coordinate is absent from a complete Completion observation. Partial or
// truncated observations cannot establish that absence.
func (l CompletionItemLocator) Absent() CompletionExpectation {
	value := itemPresence{
		locator: l,
		present: false,
	}
	return value
}

// Kind returns an expectation that the located item has the exact CompletionCandidateKind.
func (l CompletionItemLocator) Kind(kind cli.CompletionCandidateKind) CompletionExpectation {
	e := itemKind{
		item: l,
		kind: kind,
	}
	return e
}

// Recommended returns an expectation that the located item is marked recommended.
func (l CompletionItemLocator) Recommended() CompletionExpectation {
	e := itemRecommended{
		item: l,
	}
	return e
}

// FallbackOnly returns an expectation that the located item is marked fallback-only.
func (l CompletionItemLocator) FallbackOnly() CompletionExpectation {
	e := itemFallbackOnly{
		item: l,
	}
	return e
}

// Lifecycle returns an expectation that the located item carries exactly the observed lifecycle state. It checks
// Completion output, not declaration lifecycle through a separate artifact.
func (l CompletionItemLocator) Lifecycle(state cli.LifecycleState) CompletionExpectation {
	e := itemLifecycle{
		item:  l,
		state: state,
	}
	return e
}

// Sensitive returns an expectation that the located item is marked sensitive. Once an item is sensitive, clitest
// makes protected text properties not provable while independent public metadata remains testable.
func (l CompletionItemLocator) Sensitive() CompletionExpectation {
	e := itemSensitive{
		item: l,
	}
	return e
}

// Required returns an expectation that the located item is marked required.
func (l CompletionItemLocator) Required() CompletionExpectation {
	e := itemRequired{
		item: l,
	}
	return e
}

// Conditional returns an expectation that the located item is marked conditional.
func (l CompletionItemLocator) Conditional() CompletionExpectation {
	e := itemConditional{
		item: l,
	}
	return e
}

// Match returns an expectation that the located item carries exactly kind as its Completion match kind.
func (l CompletionItemLocator) Match(kind cli.CompletionMatchKind) CompletionExpectation {
	e := itemMatch{
		item: l,
		kind: kind,
	}
	return e
}

// MatchField returns an expectation that the located item's match metadata identifies exactly field.
func (l CompletionItemLocator) MatchField(field cli.CompletionMatchField) CompletionExpectation {
	e := itemMatchField{
		item:  l,
		field: field,
	}
	return e
}

// MatchFieldIndex returns an expectation that the located item's match metadata carries exactly index as the
// matched-field index.
func (l CompletionItemLocator) MatchFieldIndex(index int) CompletionExpectation {
	e := itemMatchFieldIndex{
		item:  l,
		index: index,
	}
	return e
}

// MatchScore returns an expectation that the located item's match metadata carries exactly score.
func (l CompletionItemLocator) MatchScore(score int64) CompletionExpectation {
	e := itemMatchScore{
		item:  l,
		score: score,
	}
	return e
}

// MatchRangesExactly returns an expectation that the located item's match ranges exactly equal ranges in authoritative
// order.
func (l CompletionItemLocator) MatchRangesExactly(ranges ...cli.CompletionRange) CompletionExpectation {
	ranges = slices.Clone(ranges)
	e := itemMatchRanges{
		item:   l,
		ranges: ranges,
	}
	return e
}

// MatchEdits returns an expectation that the located item's match metadata carries exactly edits as its edit count.
func (l CompletionItemLocator) MatchEdits(edits int) CompletionExpectation {
	e := itemMatchEdits{
		item:  l,
		edits: edits,
	}
	return e
}

// Declaration returns an expectation that CompletionItem.Declaration exactly equals the declaration identity carried by
// v. The expected locator must already be an exact declaration identity, such as one rebound by ResolveDeclaration;
// this expectation does not perform an independent declaration lookup.
func (l CompletionItemLocator) Declaration(v DeclarationIdentityLocator) CompletionExpectation {
	id, _ := declarationID(v)
	e := itemDeclaration{
		item:        l,
		declaration: id,
	}
	return e
}

// Group returns an expectation that the located item belongs to the uniquely identifiable Completion group selected by
// group. Group membership is not inferred when the observed group ID is empty or non-unique.
func (l CompletionItemLocator) Group(group CompletionGroupLocator) CompletionExpectation {
	value := itemGroup{
		item:  l,
		group: group,
	}
	return value
}

// Priority returns an expectation that the located item carries exactly priority.
func (l CompletionItemLocator) Priority(priority int) CompletionExpectation {
	e := itemPriority{
		item:     l,
		priority: priority,
	}
	return e
}

// Spacing returns an expectation that the located item carries exactly spacing as its completion spacing policy.
func (l CompletionItemLocator) Spacing(spacing cli.CompletionSpacing) CompletionExpectation {
	e := itemSpacing{
		item:    l,
		spacing: spacing,
	}
	return e
}

// DeclarationKind returns an expectation that the located completion item has the requested declaration kind and the
// corresponding typed declaration identity is nonzero.
// It tests the exact heterogeneous CompletionItem.Declaration relation; it does not substitute a parent or related
// declaration identity.
func (l CompletionItemLocator) DeclarationKind(expected cli.DeclarationKind) CompletionExpectation {
	e := itemDeclarationKind{
		item: l,
		kind: expected,
	}
	return e
}

// Ungrouped returns an expectation that the located completion item has no completion-group relation.
func (l CompletionItemLocator) Ungrouped() CompletionExpectation {
	e := itemUngrouped{
		item: l,
	}
	return e
}

// Presentation returns a Completion expectation that checks the located item's
// display text and description. It does not define completion ranking or
// matching semantics.
func (l CompletionItemLocator) Presentation(displayText, description string) CompletionExpectation {
	expectation := itemPresentation{
		locator:     l,
		displayText: displayText,
		description: description,
	}
	return expectation
}

// ItemsExactly returns an expectation that the located group contains exactly items in Completion.Items authoritative
// order. Exactness is not provable from a partial or truncated Completion.
func (l CompletionGroupLocator) ItemsExactly(items ...CompletionItemLocator) CompletionExpectation {
	states := slices.Clone(items)
	expectation := completionGroupItems{
		group: l,
		items: states,
	}
	return expectation
}

// Item value and absolute index are independent exclusive completion coordinates.
type itemCoordinate interface{ itemCoordinate() }

type (
	itemByValue struct{ value string }
	itemByIndex struct{ index int }
)

func (itemByValue) itemCoordinate() {}
func (itemByIndex) itemCoordinate() {}

type itemPresence struct {
	locator CompletionItemLocator
	present bool
}

// A closed set of typed property families retains item-level resolution and
// redaction in one place while giving each family only its meaningful payload.
type itemGroup struct {
	item  CompletionItemLocator
	group CompletionGroupLocator
}

type itemsExactly struct {
	states []CompletionItemLocator
}

type completionGroupItems struct {
	group CompletionGroupLocator
	items []CompletionItemLocator
}

type observedItems struct {
	states []CompletionItemLocator
}

func (l CompletionItemLocator) resolve(result cli.Completion, scope completionScope) resolution[row[cli.CompletionItem]] {
	var r resolution[row[cli.CompletionItem]]
	var first, count int
	var label evaluationField = evaluationText("completion item")
	switch coordinate := l.coordinate.(type) {
	case itemByIndex:
		name := evaluationText("completion item")
		label = subjectAt(name, coordinate.index)
		if coordinate.index < len(result.Items) {
			first = coordinate.index
			count = 1
		}
	case itemByValue:
		// A caller-provided value is not independently marked safe. A failed
		// lookup cannot publish its spelling merely because no visible item
		// advertised sensitivity.
		label = evaluationText("completion item by value")
		var hidden bool
		for index, item := range result.Items {
			if item.Sensitive {
				hidden = true
				continue
			}
			if item.Value == coordinate.value {
				if count == 0 {
					first = index
				}
				count++
			}
		}
		// A protected value may equal any requested spelling. It cannot
		// establish identity or disambiguate a single visible match.
		if hidden && count < 2 {
			// The caller's coordinate may itself be the protected value. Neither
			// observed nor expected spelling may reach a failure subject.
			label = evaluationText("completion item (sensitive identity hidden)")
			r = resolution[row[cli.CompletionItem]]{
				status:  resolutionNotProvable,
				subject: label,
				detail:  evaluationText("sensitive completion-item identity is hidden"),
			}
			return r
		}
	}
	if count == 1 {
		if _, byValue := l.coordinate.(itemByValue); byValue {
			if gap := scope.gap(result); gap != nil {
				r = resolution[row[cli.CompletionItem]]{
					status:  resolutionNotProvable,
					subject: label,
					detail:  gap,
				}
				return r
			}
			name := evaluationText("completion item")
			label = subjectNamed(name, result.Items[first].Value)
		}
		record := row[cli.CompletionItem]{
			index:  first,
			record: result.Items[first],
		}
		r = resolution[row[cli.CompletionItem]]{
			status:  resolutionFound,
			value:   record,
			subject: label,
		}
		return r
	}
	if count > 1 {
		detail := cardinalityField{
			name:  "matches completion-item indexes",
			count: count,
		}
		r = resolution[row[cli.CompletionItem]]{
			status:  resolutionAmbiguous,
			subject: label,
			detail:  detail,
		}
		return r
	}
	r = scope.miss[row[cli.CompletionItem]](result, label, "completion item is absent")
	return r
}

func (itemPresence) completionExpectation() {}

func (e itemPresence) evaluateCompletion(result cli.Completion) evaluationResult {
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
		actual := evaluationText("completion item is present")
		return disprovedResult(resolved.subject, requirementAbsent, actual)
	}
	return disprovedResult(resolved.subject, requirementAbsent, resolved.detail)
}

func (e itemPresence) invalid() (evaluationResult, bool) {
	expected := evaluationText("completion item presence")
	return coordinateFailure(e.locator, expected)
}

func (itemGroup) completionExpectation() {}

func (e itemGroup) evaluateCompletion(c cli.Completion) evaluationResult {
	item := e.item.resolve(c, semanticPopulation)
	expected := evaluationText("configured completion group")
	if item.status != resolutionFound {
		return item.failure(expected)
	}
	group := e.group.resolve(c, semanticPopulation)
	name := evaluationText("group")
	subject := qualifySubject(item.subject, name)
	if group.status != resolutionFound {
		group.subject = subject
		return group.failure(expected)
	}
	if !uniqueGroupID(group.value.record, c) {
		required := evaluationText("uniquely identifiable completion group")
		actual := evaluationText("group membership is ambiguous because the group ID is empty or non-unique")
		return disprovedResult(subject, required, actual)
	}
	if item.value.record.GroupID == group.value.record.ID {
		return provedResult
	}
	actual := evaluationText("item belongs to a different completion group")
	return disprovedResult(subject, expected, actual)
}

func (e itemGroup) invalid() (evaluationResult, bool) {
	requirement := evaluationText("completion item group")
	if outcome, invalid := coordinateFailure(e.item, requirement); invalid {
		return outcome, true
	}
	return coordinateFailure(e.group, requirement)
}

func (itemsExactly) completionExpectation() {}

func (e itemsExactly) evaluateCompletion(result cli.Completion) evaluationResult {
	subject := evaluationText("completion items")
	expected := evaluationText("exact authoritative collection")
	if gap := completionAuthorityGap(result); gap != nil {
		return notProvableResult(subject, expected, gap)
	}
	resolve := func(state CompletionItemLocator) resolution[int] {
		resolved := state.resolve(result, semanticPopulation)
		return resolved.project(resolved.value.index, resolved.subject)
	}
	comparison := compareOrdinals(len(result.Items), e.states, resolve)
	return comparison.compareAs(subject, expected, "items")
}

func (e itemsExactly) invalid() (evaluationResult, bool) {
	subject := evaluationText("completion items")
	expected := evaluationText("exact completion-item collection")
	missing := evaluationText("invalid completion-item locator")
	return listFailure(subject, expected, missing, e.states)
}

func (completionGroupItems) completionExpectation() {}

func (e completionGroupItems) evaluateCompletion(result cli.Completion) evaluationResult {
	group := e.group.resolve(result, semanticPopulation)
	expected := evaluationText("exact group membership")
	if group.status != resolutionFound {
		return group.failure(expected)
	}
	name := evaluationText("membership")
	subject := qualifySubject(group.subject, name)
	if gap := completionAuthorityGap(result); gap != nil {
		required := evaluationText("exact authoritative membership")
		return notProvableResult(subject, required, gap)
	}
	if !uniqueGroupID(group.value.record, result) {
		required := evaluationText("uniquely identifiable completion group")
		actual := evaluationText("group membership is ambiguous because the group ID is empty or non-unique")
		return disprovedResult(subject, required, actual)
	}

	actualIndexes := make([]int, 0, len(e.items))
	for index, item := range result.Items {
		if item.GroupID == group.value.record.ID {
			actualIndexes = append(actualIndexes, index)
		}
	}
	resolve := func(state CompletionItemLocator) resolution[int] {
		resolved := state.resolve(result, semanticPopulation)
		return resolved.project(resolved.value.index, resolved.subject)
	}
	comparison := compareOrder(actualIndexes, e.items, resolve)
	return comparison.compareAs(subject, expected, "items")
}

func (e completionGroupItems) invalid() (evaluationResult, bool) {
	subject := evaluationText("completion group items")
	if outcome, invalid := coordinateFailure(e.group, subject); invalid {
		return outcome, true
	}
	expected := evaluationText("exact completion group items")
	missing := evaluationText("invalid completion-item locator")
	return listFailure(subject, expected, missing, e.items)
}

func (observedItems) completionExpectation() {}

func (e observedItems) evaluateCompletion(result cli.Completion) evaluationResult {
	text := fmt.Sprintf("observed completion items snapshot (partial=%t truncated=%t)", result.Partial, result.Truncated)
	subject := evaluationText(text)
	resolve := func(state CompletionItemLocator) resolution[int] {
		resolved := state.resolve(result, returnedPopulation)
		return resolved.project(resolved.value.index, resolved.subject)
	}
	comparison := compareOrdinals(len(result.Items), e.states, resolve)
	expected := evaluationText("exact returned collection")
	return comparison.compareAs(subject, expected, "items")
}

func (e observedItems) invalid() (evaluationResult, bool) {
	subject := evaluationText("completion items")
	expected := evaluationText("observed completion-item collection")
	missing := evaluationText("invalid completion-item locator")
	return listFailure(subject, expected, missing, e.states)
}

type itemPresentation struct {
	locator     CompletionItemLocator
	displayText string
	description string
}

func (itemPresentation) completionExpectation() {}

func (e itemPresentation) evaluateCompletion(result cli.Completion) evaluationResult {
	resolved := e.locator.resolve(result, semanticPopulation)
	if resolved.status != resolutionFound {
		expected := evaluationText("requested completion-item presentation (identity not disclosed)")
		return resolved.failure(expected)
	}
	name := evaluationText("presentation")
	subject := qualifySubject(resolved.subject, name)
	item := resolved.value.record
	if item.Sensitive {
		expected := evaluationText("redacted expected presentation")
		actual := evaluationText("redacted observed presentation")
		return notProvableResult(subject, expected, actual)
	}
	if item.DisplayText == e.displayText && item.Description == e.description {
		return provedResult
	}
	expected := itemPresentationLabel(e.displayText, e.description)
	actual := itemPresentationLabel(item.DisplayText, item.Description)
	return disprovedResult(subject, expected, actual)
}

func (e itemPresentation) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested completion-item presentation")
	return coordinateFailure(e.locator, expected)
}

func itemPresentationLabel(display, description string) evaluationField {
	name := evaluationText("display")
	displayField := subjectNamed(name, display)
	name = evaluationText("description")
	descriptionField := subjectNamed(name, description)
	return qualifySubject(displayField, descriptionField)
}

type itemAdmission uint8

const (
	itemValid itemAdmission = iota
	itemBadIndex
	itemBadLocator
)

func (l CompletionItemLocator) invalid() (evaluationField, evaluationField) {
	switch l.admission() {
	case itemValid:
		return nil, nil
	case itemBadIndex:
		return evaluationText("completion item"), evaluationText("invalid completion-item index")
	default:
		return evaluationText("completion item"), evaluationText("invalid completion-item locator")
	}
}

func (l CompletionItemLocator) admission() itemAdmission {
	switch c := l.coordinate.(type) {
	case itemByIndex:
		if c.index < 0 {
			return itemBadIndex
		}
		return itemValid
	case itemByValue:
		return itemValid
	default:
		return itemBadLocator
	}
}

type itemValue struct {
	item  CompletionItemLocator
	value string
}

func (itemValue) completionExpectation() {}

func (e itemValue) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested value")
	return coordinateFailure(e.item, expected)
}

func (e itemValue) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	return itemText(r, "value", e.value, r.value.record.Value)
}

type itemDisplayText struct {
	item CompletionItemLocator
	text string
}

func (itemDisplayText) completionExpectation() {}

func (e itemDisplayText) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested display text")
	return coordinateFailure(e.item, expected)
}

func (e itemDisplayText) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	return itemText(r, "display text", e.text, r.value.record.DisplayText)
}

type itemDescription struct {
	item        CompletionItemLocator
	description string
}

func (itemDescription) completionExpectation() {}

func (e itemDescription) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested description")
	return coordinateFailure(e.item, expected)
}

func (e itemDescription) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	return itemText(r, "description", e.description, r.value.record.Description)
}

type itemDetail struct {
	item   CompletionItemLocator
	detail string
}

func (itemDetail) completionExpectation() {}

func (e itemDetail) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested detail")
	return coordinateFailure(e.item, expected)
}

func (e itemDetail) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	return itemText(r, "detail", e.detail, r.value.record.Detail)
}

type itemSortText struct {
	item CompletionItemLocator
	text string
}

func (itemSortText) completionExpectation() {}

func (e itemSortText) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested sort text")
	return coordinateFailure(e.item, expected)
}

func (e itemSortText) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	return itemText(r, "sort text", e.text, r.value.record.SortText)
}

func itemText(r resolution[row[cli.CompletionItem]], name, expected, actual string) evaluationResult {
	if outcome, failed := protectedItem(r, name); failed {
		return outcome
	}
	if expected == actual {
		return provedResult
	}
	label := evaluationText(name)
	want := evaluationText(expected)
	seen := evaluationText(actual)
	expectedField := property(label, want)
	actualField := property(label, seen)
	return disprovedResult(r.subject, expectedField, actualField)
}

func protectedItem(r resolution[row[cli.CompletionItem]], name string) (evaluationResult, bool) {
	if r.status != resolutionFound {
		expected := evaluationText("requested " + name + " (identity not disclosed)")
		outcome := r.failure(expected)
		return outcome, true
	}
	if r.value.record.Sensitive {
		label := evaluationText(name)
		subject := qualifySubject(r.subject, label)
		expected := evaluationText("redacted expected " + name)
		actual := evaluationText("redacted observed " + name)
		outcome := notProvableResult(subject, expected, actual)
		return outcome, true
	}
	return evaluationResult{}, false
}

type itemSearchTerms struct {
	item  CompletionItemLocator
	terms []string
}

func (itemSearchTerms) completionExpectation() {}

func (e itemSearchTerms) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested search terms")
	return coordinateFailure(e.item, expected)
}

func (e itemSearchTerms) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if outcome, failed := protectedItem(r, "search terms"); failed {
		return outcome
	}
	values := r.value.record.SearchTerms
	if slices.Equal(values, e.terms) {
		return provedResult
	}
	name := evaluationText("search terms")
	want := stringsField(e.terms)
	seen := stringsField(values)
	expected := property(name, want)
	actual := property(name, seen)
	return disprovedResult(r.subject, expected, actual)
}

type itemReplacement struct {
	item   CompletionItemLocator
	values []string
}

func (itemReplacement) completionExpectation() {}

func (e itemReplacement) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested replacement")
	return coordinateFailure(e.item, expected)
}

func (e itemReplacement) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if outcome, failed := protectedItem(r, "replacement"); failed {
		return outcome
	}
	values := r.value.record.Replacement
	if slices.Equal(values, e.values) {
		return provedResult
	}
	name := evaluationText("replacement")
	want := stringsField(e.values)
	seen := stringsField(values)
	expected := property(name, want)
	actual := property(name, seen)
	return disprovedResult(r.subject, expected, actual)
}

type itemCommitCharacters struct {
	item       CompletionItemLocator
	characters []rune
}

func (itemCommitCharacters) completionExpectation() {}

func (e itemCommitCharacters) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested commit characters")
	return coordinateFailure(e.item, expected)
}

func (e itemCommitCharacters) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if outcome, failed := protectedItem(r, "commit characters"); failed {
		return outcome
	}
	values := r.value.record.CommitCharacters
	if slices.Equal(values, e.characters) {
		return provedResult
	}
	name := evaluationText("commit characters")
	want := runesField(e.characters)
	seen := runesField(values)
	expected := property(name, want)
	actual := property(name, seen)
	return disprovedResult(r.subject, expected, actual)
}

type itemRecommended struct {
	item CompletionItemLocator
}

func (itemRecommended) completionExpectation() {}

func (e itemRecommended) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested state")
	return coordinateFailure(e.item, expected)
}

func (e itemRecommended) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("requested state (identity not disclosed)")
		return r.failure(expected)
	}
	if r.value.record.Recommended {
		return provedResult
	}
	expected := evaluationText("recommended")
	seen := evaluationBool(false)
	actual := property(expected, seen)
	return disprovedResult(r.subject, expected, actual)
}

type itemFallbackOnly struct {
	item CompletionItemLocator
}

func (itemFallbackOnly) completionExpectation() {}

func (e itemFallbackOnly) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested state")
	return coordinateFailure(e.item, expected)
}

func (e itemFallbackOnly) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("requested state (identity not disclosed)")
		return r.failure(expected)
	}
	if r.value.record.FallbackOnly {
		return provedResult
	}
	expected := evaluationText("fallback-only")
	seen := evaluationBool(false)
	actual := property(expected, seen)
	return disprovedResult(r.subject, expected, actual)
}

type itemSensitive struct {
	item CompletionItemLocator
}

func (itemSensitive) completionExpectation() {}

func (e itemSensitive) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested state")
	return coordinateFailure(e.item, expected)
}

func (e itemSensitive) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("requested state (identity not disclosed)")
		return r.failure(expected)
	}
	if r.value.record.Sensitive {
		return provedResult
	}
	expected := evaluationText("sensitive")
	seen := evaluationBool(false)
	actual := property(expected, seen)
	return disprovedResult(r.subject, expected, actual)
}

type itemRequired struct {
	item CompletionItemLocator
}

func (itemRequired) completionExpectation() {}

func (e itemRequired) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested state")
	return coordinateFailure(e.item, expected)
}

func (e itemRequired) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("requested state (identity not disclosed)")
		return r.failure(expected)
	}
	if r.value.record.Required {
		return provedResult
	}
	expected := evaluationText("required")
	seen := evaluationBool(false)
	actual := property(expected, seen)
	return disprovedResult(r.subject, expected, actual)
}

type itemConditional struct {
	item CompletionItemLocator
}

func (itemConditional) completionExpectation() {}

func (e itemConditional) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested state")
	return coordinateFailure(e.item, expected)
}

func (e itemConditional) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("requested state (identity not disclosed)")
		return r.failure(expected)
	}
	if r.value.record.Conditional {
		return provedResult
	}
	expected := evaluationText("conditional")
	seen := evaluationBool(false)
	actual := property(expected, seen)
	return disprovedResult(r.subject, expected, actual)
}

type itemUngrouped struct {
	item CompletionItemLocator
}

func (itemUngrouped) completionExpectation() {}

func (e itemUngrouped) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested state")
	return coordinateFailure(e.item, expected)
}

func (e itemUngrouped) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("requested state (identity not disclosed)")
		return r.failure(expected)
	}
	if r.value.record.GroupID == "" {
		return provedResult
	}
	expected := evaluationText("no completion group relation")
	actual := evaluationText("completion group relation is present")
	return disprovedResult(r.subject, expected, actual)
}

type itemKind struct {
	item CompletionItemLocator
	kind cli.CompletionCandidateKind
}

func (itemKind) completionExpectation() {}

func (e itemKind) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested kind")
	return coordinateFailure(e.item, expected)
}

func (e itemKind) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("requested kind (identity not disclosed)")
		return r.failure(expected)
	}
	value := r.value.record.Kind
	if value == e.kind {
		return provedResult
	}
	name := evaluationText("kind")
	text := fmt.Sprint(e.kind)
	want := evaluationText(text)
	text = fmt.Sprint(value)
	seen := evaluationText(text)
	expected := property(name, want)
	actual := property(name, seen)
	return disprovedResult(r.subject, expected, actual)
}

type itemLifecycle struct {
	item  CompletionItemLocator
	state cli.LifecycleState
}

func (itemLifecycle) completionExpectation() {}

func (e itemLifecycle) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested lifecycle")
	return coordinateFailure(e.item, expected)
}

func (e itemLifecycle) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("requested lifecycle (identity not disclosed)")
		return r.failure(expected)
	}
	value := r.value.record.LifecycleState
	if value == e.state {
		return provedResult
	}
	name := evaluationText("lifecycle")
	text := fmt.Sprint(e.state)
	want := evaluationText(text)
	text = fmt.Sprint(value)
	seen := evaluationText(text)
	expected := property(name, want)
	actual := property(name, seen)
	return disprovedResult(r.subject, expected, actual)
}

type itemSpacing struct {
	item    CompletionItemLocator
	spacing cli.CompletionSpacing
}

func (itemSpacing) completionExpectation() {}

func (e itemSpacing) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested spacing")
	return coordinateFailure(e.item, expected)
}

func (e itemSpacing) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("requested spacing (identity not disclosed)")
		return r.failure(expected)
	}
	value := r.value.record.Spacing
	if value == e.spacing {
		return provedResult
	}
	name := evaluationText("spacing")
	text := fmt.Sprint(e.spacing)
	want := evaluationText(text)
	text = fmt.Sprint(value)
	seen := evaluationText(text)
	expected := property(name, want)
	actual := property(name, seen)
	return disprovedResult(r.subject, expected, actual)
}

type itemMatch struct {
	item CompletionItemLocator
	kind cli.CompletionMatchKind
}

func (itemMatch) completionExpectation() {}

func (e itemMatch) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested match kind")
	return coordinateFailure(e.item, expected)
}

func (e itemMatch) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("requested match kind (identity not disclosed)")
		return r.failure(expected)
	}
	value := r.value.record.Match.Kind
	if value == e.kind {
		return provedResult
	}
	name := evaluationText("match kind")
	text := fmt.Sprint(e.kind)
	want := evaluationText(text)
	text = fmt.Sprint(value)
	seen := evaluationText(text)
	expected := property(name, want)
	actual := property(name, seen)
	return disprovedResult(r.subject, expected, actual)
}

type itemMatchField struct {
	item  CompletionItemLocator
	field cli.CompletionMatchField
}

func (itemMatchField) completionExpectation() {}

func (e itemMatchField) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested match field")
	return coordinateFailure(e.item, expected)
}

func (e itemMatchField) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("requested match field (identity not disclosed)")
		return r.failure(expected)
	}
	value := r.value.record.Match.Field
	if value == e.field {
		return provedResult
	}
	name := evaluationText("match field")
	text := fmt.Sprint(e.field)
	want := evaluationText(text)
	text = fmt.Sprint(value)
	seen := evaluationText(text)
	expected := property(name, want)
	actual := property(name, seen)
	return disprovedResult(r.subject, expected, actual)
}

type itemMatchFieldIndex struct {
	item  CompletionItemLocator
	index int
}

func (itemMatchFieldIndex) completionExpectation() {}

func (e itemMatchFieldIndex) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested match field index")
	return coordinateFailure(e.item, expected)
}

func (e itemMatchFieldIndex) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("requested match field index (identity not disclosed)")
		return r.failure(expected)
	}
	value := r.value.record.Match.FieldIndex
	if value == e.index {
		return provedResult
	}
	text := fmt.Sprintf("match field index %d", e.index)
	expected := evaluationText(text)
	text = fmt.Sprintf("match field index %d", value)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

type itemMatchEdits struct {
	item  CompletionItemLocator
	edits int
}

func (itemMatchEdits) completionExpectation() {}

func (e itemMatchEdits) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested match edits")
	return coordinateFailure(e.item, expected)
}

func (e itemMatchEdits) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("requested match edits (identity not disclosed)")
		return r.failure(expected)
	}
	value := r.value.record.Match.Edits
	if value == e.edits {
		return provedResult
	}
	text := fmt.Sprintf("match edits %d", e.edits)
	expected := evaluationText(text)
	text = fmt.Sprintf("match edits %d", value)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

type itemMatchScore struct {
	item  CompletionItemLocator
	score int64
}

func (itemMatchScore) completionExpectation() {}

func (e itemMatchScore) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested match score")
	return coordinateFailure(e.item, expected)
}

func (e itemMatchScore) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("requested match score (identity not disclosed)")
		return r.failure(expected)
	}
	value := r.value.record.Match.Score
	if value == e.score {
		return provedResult
	}
	text := fmt.Sprintf("match score %d", e.score)
	expected := evaluationText(text)
	text = fmt.Sprintf("match score %d", value)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

type itemPriority struct {
	item     CompletionItemLocator
	priority int
}

func (itemPriority) completionExpectation() {}

func (e itemPriority) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested priority")
	return coordinateFailure(e.item, expected)
}

func (e itemPriority) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("requested priority (identity not disclosed)")
		return r.failure(expected)
	}
	value := r.value.record.Priority
	if value == e.priority {
		return provedResult
	}
	text := fmt.Sprintf("priority %d", e.priority)
	expected := evaluationText(text)
	text = fmt.Sprintf("priority %d", value)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

type itemMatchRanges struct {
	item   CompletionItemLocator
	ranges []cli.CompletionRange
}

func (itemMatchRanges) completionExpectation() {}

func (e itemMatchRanges) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested match ranges")
	return coordinateFailure(e.item, expected)
}

func (e itemMatchRanges) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("requested match ranges (identity not disclosed)")
		return r.failure(expected)
	}
	values := r.value.record.Match.Ranges
	if slices.Equal(values, e.ranges) {
		return provedResult
	}
	name := evaluationText("match ranges")
	want := completionRangesField(e.ranges)
	seen := completionRangesField(values)
	expected := property(name, want)
	actual := property(name, seen)
	return disprovedResult(r.subject, expected, actual)
}

type itemDeclaration struct {
	item        CompletionItemLocator
	declaration cli.DeclarationIdentity
}

func (itemDeclaration) completionExpectation() {}

func (e itemDeclaration) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested declaration identity")
	if outcome, invalid := coordinateFailure(e.item, expected); invalid {
		return outcome, true
	}
	if e.declaration.Kind == cli.DeclarationKindUnknown {
		var subject evaluationField = evaluationText("completion item")
		if c, ok := e.item.coordinate.(itemByIndex); ok {
			subject = subjectAt(subject, c.index)
		}
		expected := evaluationText("declaration identity")
		actual := evaluationText("invalid declaration locator")
		outcome := disprovedResult(subject, expected, actual)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e itemDeclaration) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("requested declaration identity (identity not disclosed)")
		return r.failure(expected)
	}
	id := r.value.record.Declaration
	if id == e.declaration {
		return provedResult
	}
	want := declarationLabel(e.declaration)
	want = relationCoordinate(want)
	name := evaluationText("declaration identity")
	expected := qualifySubject(name, want)
	actual := declarationLabel(id)
	actual = relationCoordinate(actual)
	return disprovedResult(r.subject, expected, actual)
}

type itemDeclarationKind struct {
	item CompletionItemLocator
	kind cli.DeclarationKind
}

func (itemDeclarationKind) completionExpectation() {}

func (e itemDeclarationKind) invalid() (evaluationResult, bool) {
	expected := evaluationText("requested declaration kind")
	return coordinateFailure(e.item, expected)
}

func (e itemDeclarationKind) evaluateCompletion(c cli.Completion) evaluationResult {
	r := e.item.resolve(c, semanticPopulation)
	if r.status != resolutionFound {
		expected := evaluationText("requested declaration kind (identity not disclosed)")
		return r.failure(expected)
	}
	id := r.value.record.Declaration
	if id.Kind == e.kind && identityPresent(id) {
		return provedResult
	}
	text := fmt.Sprintf("declaration kind %v with identity present", e.kind)
	expected := evaluationText(text)
	text = fmt.Sprintf("declaration kind %v", id.Kind)
	if id.Kind == e.kind {
		text += " with identity absent"
	}
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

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
