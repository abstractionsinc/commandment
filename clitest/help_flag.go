package clitest

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/abstractionsinc/commandment/cli"
)

type helpFlagOrigin struct {
	flag   HelpPageFlagLocator
	origin cli.DeclarationOrigin
}

func (helpFlagOrigin) helpPresentationExpectation() {}

func (e helpFlagOrigin) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag identity")
	return coordinateFailure(e.flag, expected)
}

func (e helpFlagOrigin) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.flag.resolve(page)
	flag := r.value
	if r.status == resolutionFound && (flag.Origin == e.origin) {
		return provedResult
	}

	name := evaluationText("origin")
	wantText := fmt.Sprint(e.origin)
	want := evaluationText(wantText)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seenText := fmt.Sprint(flag.Origin)
	seen := evaluationText(seenText)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpFlagOrdinary struct {
	flag HelpPageFlagLocator
}

func (helpFlagOrdinary) helpPresentationExpectation() {}

func (e helpFlagOrdinary) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag identity")
	return coordinateFailure(e.flag, expected)
}

func (e helpFlagOrdinary) requirement() evaluationField {
	name := evaluationText("ordinary")
	value := evaluationText("true")
	return property(name, value)
}

func (e helpFlagOrdinary) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.flag.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	flag := r.value
	if flag.ActionEntry == 0 {
		return provedResult
	}
	name := evaluationText("ordinary")
	want := evaluationBool(true)
	seen := evaluationBool(false)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpFlagAction struct {
	flag HelpPageFlagLocator
}

func (helpFlagAction) helpPresentationExpectation() {}

func (e helpFlagAction) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag identity")
	return coordinateFailure(e.flag, expected)
}

func (e helpFlagAction) requirement() evaluationField {
	name := evaluationText("action")
	value := evaluationText("true")
	return property(name, value)
}

func (e helpFlagAction) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.flag.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	flag := r.value
	if flag.ActionEntry != 0 {
		return provedResult
	}
	name := evaluationText("action")
	want := evaluationBool(true)
	seen := evaluationBool(false)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpFlagActionEntryPresent struct {
	flag HelpPageFlagLocator
}

func (helpFlagActionEntryPresent) helpPresentationExpectation() {}

func (e helpFlagActionEntryPresent) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag identity")
	return coordinateFailure(e.flag, expected)
}

func (e helpFlagActionEntryPresent) requirement() evaluationField {
	return evaluationText("action-entry identity present")
}

func (e helpFlagActionEntryPresent) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.flag.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	flag := r.value
	if flag.ActionEntry != 0 {
		return provedResult
	}
	want := evaluationText("action-entry identity present")
	actual := evaluationText("action-entry identity is zero")
	return disprovedResult(r.subject, want, actual)
}

type helpFlagActionEntry struct {
	flag        HelpPageFlagLocator
	actionEntry ActionEntryLocator
}

func (helpFlagActionEntry) helpPresentationExpectation() {}

func (e helpFlagActionEntry) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag identity")
	return coordinateFailure(e.flag, expected)
}

func (e helpFlagActionEntry) requirement() evaluationField {
	return evaluationText("action-entry matches expected identity")
}

func (e helpFlagActionEntry) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.flag.resolve(page)
	id, exact := e.actionEntry.exactID()
	if !exact || id == 0 {
		expected := evaluationText("exact bound action-entry identity")
		actual := evaluationText("expected locator is not exact-identity-bound")
		return disprovedResult(r.subject, expected, actual)
	}
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	flag := r.value
	if flag.ActionEntry == id {
		return provedResult
	}
	want := evaluationText("action-entry matches expected identity")
	detail := evaluationText("action-entry has different identity")
	return disprovedResult(r.subject, want, detail)
}

type helpFlagOwnerPath struct {
	flag HelpPageFlagLocator
	path []string
}

func (helpFlagOwnerPath) helpPresentationExpectation() {}

func (e helpFlagOwnerPath) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag identity")
	return coordinateFailure(e.flag, expected)
}

func (e helpFlagOwnerPath) requirement() evaluationField {
	field := stringsField(e.path)
	name := evaluationText("owner-path")
	return property(name, field)
}

func (e helpFlagOwnerPath) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.flag.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	flag := r.value
	if slices.Equal(flag.OwnerPath, e.path) {
		return provedResult
	}
	field := stringsField(e.path)
	observedField := stringsField(flag.OwnerPath)
	name := evaluationText("owner-path")
	return propertyMismatch(r.subject, name, field, observedField)
}

type helpFlagActionSpelling struct {
	flag     HelpPageFlagLocator
	expected cli.FlagSpelling
}

func (helpFlagActionSpelling) helpPresentationExpectation() {}

func (e helpFlagActionSpelling) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag presentation")
	return coordinateFailure(e.flag, expected)
}

func (e helpFlagActionSpelling) requirement() evaluationField {
	return evaluationText("requested action spelling")
}

func (e helpFlagActionSpelling) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.flag.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	flag := r.value
	if flag.ActionEntry == 0 {
		want := evaluationText("inline action spelling")
		actual := evaluationText("inline action spelling is absent")
		return disprovedResult(r.subject, want, actual)
	}
	return proveHelpSpelling(r.subject, "action-spelling", e.expected, flag.ActionSpelling)
}

type helpFlagDescription struct {
	flag HelpPageFlagLocator
	text string
}

func (helpFlagDescription) helpPresentationExpectation() {}

func (e helpFlagDescription) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag presentation")
	return coordinateFailure(e.flag, expected)
}

func (e helpFlagDescription) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.flag.resolve(page)
	flag := r.value
	if r.status == resolutionFound && (flag.Description == e.text) {
		return provedResult
	}

	name := evaluationText("description")
	want := evaluationText(e.text)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seen := evaluationText(flag.Description)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpFlagPlacement struct {
	flag      HelpPageFlagLocator
	placement cli.FlagPlacement
}

func (helpFlagPlacement) helpPresentationExpectation() {}

func (e helpFlagPlacement) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag presentation")
	return coordinateFailure(e.flag, expected)
}

func (e helpFlagPlacement) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.flag.resolve(page)
	flag := r.value
	if r.status == resolutionFound && (flag.Placement == e.placement) {
		return provedResult
	}

	name := evaluationText("placement")
	wantText := fmt.Sprint(e.placement)
	want := evaluationText(wantText)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seenText := fmt.Sprint(flag.Placement)
	seen := evaluationText(seenText)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpFlagLifecycle struct {
	flag      HelpPageFlagLocator
	lifecycle cli.LifecycleState
}

func (helpFlagLifecycle) helpPresentationExpectation() {}

func (e helpFlagLifecycle) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag presentation")
	return coordinateFailure(e.flag, expected)
}

func (e helpFlagLifecycle) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.flag.resolve(page)
	flag := r.value
	if r.status == resolutionFound && (flag.LifecycleState == e.lifecycle) {
		return provedResult
	}

	name := evaluationText("lifecycle")
	wantText := fmt.Sprint(e.lifecycle)
	want := evaluationText(wantText)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seenText := fmt.Sprint(flag.LifecycleState)
	seen := evaluationText(seenText)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpFlagHidden struct {
	flag    HelpPageFlagLocator
	boolean bool
}

func (helpFlagHidden) helpPresentationExpectation() {}

func (e helpFlagHidden) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag visibility")
	return coordinateFailure(e.flag, expected)
}

func (e helpFlagHidden) requirement() evaluationField {
	name := evaluationText("hidden")
	text := strconv.FormatBool(e.boolean)
	value := evaluationText(text)
	return property(name, value)
}

func (e helpFlagHidden) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.flag.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	flag := r.value
	if flag.Hidden == e.boolean {
		return provedResult
	}
	name := evaluationText("hidden")
	want := evaluationBool(e.boolean)
	seen := evaluationBool(flag.Hidden)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpFlagSensitive struct {
	flag    HelpPageFlagLocator
	boolean bool
}

func (helpFlagSensitive) helpPresentationExpectation() {}

func (e helpFlagSensitive) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag visibility")
	return coordinateFailure(e.flag, expected)
}

func (e helpFlagSensitive) requirement() evaluationField {
	text := strconv.FormatBool(e.boolean)
	value := evaluationText(text)
	return property(requirementSensitive, value)
}

func (e helpFlagSensitive) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.flag.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	flag := r.value
	if flag.Sensitive == e.boolean {
		return provedResult
	}
	name := evaluationText("sensitive")
	want := evaluationBool(e.boolean)
	seen := evaluationBool(flag.Sensitive)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpFlagSpellingCount struct {
	flag  HelpPageFlagLocator
	count int
}

func (helpFlagSpellingCount) helpPresentationExpectation() {}

func (e helpFlagSpellingCount) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag count")
	return coordinateFailure(e.flag, expected)
}

func (e helpFlagSpellingCount) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.flag.resolve(page)
	flag := r.value
	spellings := ordinaryHelpSpellings(flag)
	count := len(spellings)
	if r.status == resolutionFound && (count == e.count) {
		return provedResult
	}

	name := evaluationText("spelling-count")
	wantText := strconv.Itoa(e.count)
	want := evaluationText(wantText)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seenText := strconv.Itoa(count)
	seen := evaluationText(seenText)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpFlagDomainEntryCount struct {
	flag       HelpPageFlagLocator
	domainKind cli.ValueDomainUseKind
	count      int
}

func (helpFlagDomainEntryCount) helpPresentationExpectation() {}

func (e helpFlagDomainEntryCount) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag count")
	return coordinateFailure(e.flag, expected)
}

func (e helpFlagDomainEntryCount) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.flag.resolve(page)
	flag := r.value
	actual := helpDomainEntryCount(flag.ValueDomainUses, e.domainKind)
	if r.status == resolutionFound && (actual == e.count) {
		return provedResult
	}

	name := evaluationText("value-domain-entry-count")
	wantText := strconv.Itoa(e.count)
	want := evaluationText(wantText)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seenText := strconv.Itoa(actual)
	seen := evaluationText(seenText)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpFlagSpellingValue struct {
	spelling HelpPageFlagSpellingLocator
	expected cli.FlagSpelling
}

func (helpFlagSpellingValue) helpPresentationExpectation() {}

func (e helpFlagSpellingValue) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag-spelling property")
	return coordinateFailure(e.spelling, expected)
}

func (e helpFlagSpellingValue) requirement() evaluationField {
	return evaluationText("requested flag spelling")
}

func (e helpFlagSpellingValue) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.spelling.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	spelling := r.value
	return proveHelpSpelling(r.subject, "spelling", e.expected, spelling.Spelling)
}

type helpFlagSpellingLifecycle struct {
	spelling  HelpPageFlagSpellingLocator
	lifecycle cli.LifecycleState
}

func (helpFlagSpellingLifecycle) helpPresentationExpectation() {}

func (e helpFlagSpellingLifecycle) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag-spelling property")
	return coordinateFailure(e.spelling, expected)
}

func (e helpFlagSpellingLifecycle) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.spelling.resolve(page)
	spelling := r.value
	if r.status == resolutionFound && (spelling.LifecycleState == e.lifecycle) {
		return provedResult
	}

	name := evaluationText("lifecycle")
	wantText := fmt.Sprint(e.lifecycle)
	want := evaluationText(wantText)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seenText := fmt.Sprint(spelling.LifecycleState)
	seen := evaluationText(seenText)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpFlagSpellingNotReplaced struct {
	spelling HelpPageFlagSpellingLocator
}

func (helpFlagSpellingNotReplaced) helpPresentationExpectation() {}

func (e helpFlagSpellingNotReplaced) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag-spelling property")
	return coordinateFailure(e.spelling, expected)
}

func (e helpFlagSpellingNotReplaced) requirement() evaluationField {
	return evaluationText("replacement absent")
}

func (e helpFlagSpellingNotReplaced) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.spelling.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	spelling := r.value
	if spelling.Replacement == 0 {
		return provedResult
	}
	want := evaluationText("replacement absent")
	actual := evaluationText("replacement relation is present")
	return disprovedResult(r.subject, want, actual)
}

type helpFlagSpellingExistence struct {
	spelling HelpPageFlagSpellingLocator
	exists   bool
}

func (helpFlagSpellingExistence) helpPresentationExpectation() {}

func (e helpFlagSpellingExistence) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag-spelling property")
	return coordinateFailure(e.spelling, expected)
}

func (e helpFlagSpellingExistence) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.spelling.resolve(page)
	return helpExistence(r, e.exists)
}

type helpFlagGroupKind struct {
	group HelpPageFlagGroupLocator
	kind  cli.HelpGroupKind
}

func (helpFlagGroupKind) helpPresentationExpectation() {}

func (e helpFlagGroupKind) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag-group property")
	return coordinateFailure(e.group, expected)
}

func (e helpFlagGroupKind) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.group.resolve(page)
	group := r.value
	if r.status == resolutionFound && (group.Kind == e.kind) {
		return provedResult
	}

	name := evaluationText("kind")
	wantText := fmt.Sprint(e.kind)
	want := evaluationText(wantText)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seenText := fmt.Sprint(group.Kind)
	seen := evaluationText(seenText)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpFlagGroupTitle struct {
	group HelpPageFlagGroupLocator
	title string
}

func (helpFlagGroupTitle) helpPresentationExpectation() {}

func (e helpFlagGroupTitle) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag-group property")
	return coordinateFailure(e.group, expected)
}

func (e helpFlagGroupTitle) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.group.resolve(page)
	group := r.value
	if r.status == resolutionFound && (group.Title == e.title) {
		return provedResult
	}

	name := evaluationText("title")
	want := evaluationText(e.title)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seen := evaluationText(group.Title)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpFlagGroupOrder struct {
	group HelpPageFlagGroupLocator
	order cli.HelpGroupOrder
}

func (helpFlagGroupOrder) helpPresentationExpectation() {}

func (e helpFlagGroupOrder) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag-group property")
	return coordinateFailure(e.group, expected)
}

func (e helpFlagGroupOrder) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.group.resolve(page)
	group := r.value
	if r.status == resolutionFound && (group.Order == e.order) {
		return provedResult
	}

	name := evaluationText("order")
	wantText := fmt.Sprint(e.order)
	want := evaluationText(wantText)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seenText := fmt.Sprint(group.Order)
	seen := evaluationText(seenText)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpFlagGroupCount struct {
	group HelpPageFlagGroupLocator
	count int
}

func (helpFlagGroupCount) helpPresentationExpectation() {}

func (e helpFlagGroupCount) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag-group property")
	return coordinateFailure(e.group, expected)
}

func (e helpFlagGroupCount) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.group.resolve(page)
	group := r.value
	if r.status == resolutionFound && (len(group.Flags) == e.count) {
		return provedResult
	}

	name := evaluationText("flag-count")
	wantText := strconv.Itoa(e.count)
	want := evaluationText(wantText)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seenCount := len(group.Flags)
	seenText := strconv.Itoa(seenCount)
	seen := evaluationText(seenText)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpFlagGroupExistence struct {
	group  HelpPageFlagGroupLocator
	exists bool
}

func (helpFlagGroupExistence) helpPresentationExpectation() {}

func (e helpFlagGroupExistence) invalid() (evaluationResult, bool) {
	expected := evaluationText("help flag-group property")
	return coordinateFailure(e.group, expected)
}

func (e helpFlagGroupExistence) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.group.resolve(page)
	return helpExistence(r, e.exists)
}

// HelpPageFlagGroupLocator identifies one flag group in the returned cli.HelpPage presentation artifact.
// Title selection requires an exact single match; index selection follows HelpPage.FlagGroups presentation order.
// Its zero value is invalid.
type HelpPageFlagGroupLocator struct {
	_        [0]func()
	selector helpPresentationCoordinate
}

// HelpPageFlagLocator identifies one ordinary or action-backed flag row in the returned, locale-selected cli.HelpPage
// presentation artifact.
// Group relations preserve group scope; spelling selection is exact and rejects ambiguity. Ordinary Flag and ActionFlag
// selectors keep the public distinction between semantic Flag rows and ActionEntry-backed syntax.
// Its zero value is invalid.
type HelpPageFlagLocator struct {
	_        [0]func()
	group    *HelpPageFlagGroupLocator
	selector helpPresentationCoordinate
}

// HelpFlagGroup returns a flag-group locator that selects an exact title match in HelpPage.FlagGroups.
func HelpFlagGroup(title string) HelpPageFlagGroupLocator {
	selector := helpTextCoordinate{
		text: title,
	}
	locator := HelpPageFlagGroupLocator{
		selector: selector,
	}
	return locator
}

// HelpFlagGroupAt returns a flag-group locator for the group at index in HelpPage.FlagGroups presentation order.
func HelpFlagGroupAt(index int) HelpPageFlagGroupLocator {
	selector := helpIndexCoordinate{
		index: index,
	}
	locator := HelpPageFlagGroupLocator{
		selector: selector,
	}
	return locator
}

// Exists returns a Help presentation expectation that the located help flag group resolves to exactly one row;
// ambiguous selectors do not count as existence.
func (l HelpPageFlagGroupLocator) Exists() HelpPresentationExpectation {
	expectation := helpFlagGroupExistence{
		group:  l,
		exists: true,
	}
	return expectation
}

// DoesNotExist returns a Help presentation expectation that the located help flag group is absent; ambiguous or invalid
// selectors fail rather than checking absence.
func (l HelpPageFlagGroupLocator) DoesNotExist() HelpPresentationExpectation {
	expectation := helpFlagGroupExistence{
		group: l,
	}
	return expectation
}

// Kind returns a Help presentation expectation that the located help flag group has Kind exactly equal to expected.
func (l HelpPageFlagGroupLocator) Kind(expected cli.HelpGroupKind) HelpPresentationExpectation {
	expectation := helpFlagGroupKind{
		group: l,
		kind:  expected,
	}
	return expectation
}

// Title returns a Help presentation expectation that the located help flag group has Title exactly equal to expected.
func (l HelpPageFlagGroupLocator) Title(expected string) HelpPresentationExpectation {
	expectation := helpFlagGroupTitle{
		group: l,
		title: expected,
	}
	return expectation
}

// Order returns a Help presentation expectation that the located help flag group has the requested public presentation
// Order.
func (l HelpPageFlagGroupLocator) Order(expected cli.HelpGroupOrder) HelpPresentationExpectation {
	expectation := helpFlagGroupOrder{
		group: l,
		order: expected,
	}
	return expectation
}

// Flag returns an ordinary-flag locator scoped to this flag group and requiring one exact spelling match;
// ActionEntry-backed rows are excluded.
func (l HelpPageFlagGroupLocator) Flag(spelling string) HelpPageFlagLocator {
	selector := helpFlagTextCoordinate{
		text: spelling,
	}
	flag := HelpPageFlagLocator{
		group:    new(l),
		selector: selector,
	}
	return flag
}

// ActionFlag returns an action-flag locator scoped to this flag group and requiring one exact action-spelling match;
// ordinary semantic Flag rows are excluded.
func (l HelpPageFlagGroupLocator) ActionFlag(spelling string) HelpPageFlagLocator {
	selector := helpFlagTextCoordinate{
		text:       spelling,
		actionOnly: true,
	}
	flag := HelpPageFlagLocator{
		group:    new(l),
		selector: selector,
	}
	return flag
}

// FlagAt returns a locator for the flag at index in the located help flag group's public presentation order.
func (l HelpPageFlagGroupLocator) FlagAt(index int) HelpPageFlagLocator {
	selector := helpIndexCoordinate{
		index: index,
	}
	flag := HelpPageFlagLocator{
		group:    new(l),
		selector: selector,
	}
	return flag
}

// FlagCount returns a Help presentation expectation that the located help flag group has exactly the expected number of
// flag rows.
func (l HelpPageFlagGroupLocator) FlagCount(expected int) HelpPresentationExpectation {
	expectation := helpFlagGroupCount{
		group: l,
		count: expected,
	}
	return expectation
}

func (l HelpPageFlagGroupLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectHelpFlagGroup, observationInvalidLocator)
	return label, detail
}

func (l HelpPageFlagGroupLocator) valid() bool {
	return helpCoordinateAuthored(l.selector)
}

// Exists returns a Help presentation expectation that the located help flag row resolves to exactly one row; ambiguous
// selectors do not count as existence.
func (l HelpPageFlagLocator) Exists() HelpPresentationExpectation {
	expectation := helpFlagExistence{
		locator: l,
		exists:  true,
	}
	return expectation
}

// DoesNotExist returns a Help presentation expectation that the located help flag row is absent; ambiguous or invalid
// selectors fail rather than checking absence.
func (l HelpPageFlagLocator) DoesNotExist() HelpPresentationExpectation {
	expectation := helpFlagExistence{
		locator: l,
		exists:  false,
	}
	return expectation
}

// Origin returns a Help presentation expectation that the located help flag row has DeclarationOrigin exactly equal to
// expected.
func (l HelpPageFlagLocator) Origin(expected cli.DeclarationOrigin) HelpPresentationExpectation {
	expectation := helpFlagOrigin{
		flag:   l,
		origin: expected,
	}
	return expectation
}

// Ordinary returns a Help presentation expectation that the located help flag row is an ordinary semantic Flag row
// (ActionEntry is zero).
func (l HelpPageFlagLocator) Ordinary() HelpPresentationExpectation {
	expectation := helpFlagOrdinary{
		flag: l,
	}
	return expectation
}

// Action returns a Help presentation expectation that the located help flag row is ActionEntry-backed help syntax
// (ActionEntry is nonzero).
func (l HelpPageFlagLocator) Action() HelpPresentationExpectation {
	expectation := helpFlagAction{
		flag: l,
	}
	return expectation
}

// ActionEntryIdentityPresent returns a Help presentation expectation that the located help flag row carries a nonzero
// ActionEntry identity.
func (l HelpPageFlagLocator) ActionEntryIdentityPresent() HelpPresentationExpectation {
	expectation := helpFlagActionEntryPresent{
		flag: l,
	}
	return expectation
}

// ActionEntry returns a Help presentation expectation that the located help flag row's ActionEntry identity equals
// expected.
// expected must already be rebound to an exact ActionEntry identity, for example with ResolveDeclaration; the expectation
// compares the real public identity relationship rather than a presentation spelling.
func (l HelpPageFlagLocator) ActionEntry(expected ActionEntryLocator) HelpPresentationExpectation {
	expectation := helpFlagActionEntry{
		flag:        l,
		actionEntry: expected,
	}
	return expectation
}

// SpellingCount returns a Help presentation expectation that the located help flag row has exactly the expected number
// of ordinary spelling identities.
func (l HelpPageFlagLocator) SpellingCount(expected int) HelpPresentationExpectation {
	expectation := helpFlagSpellingCount{
		flag:  l,
		count: expected,
	}
	return expectation
}

// SpellingAt returns a locator for the spelling at index in the located help flag row's public presentation order.
func (l HelpPageFlagLocator) SpellingAt(index int) HelpPageFlagSpellingLocator {
	coordinate := helpFlagSpellingInFlag{
		flag:  l,
		index: index,
	}
	locator := HelpPageFlagSpellingLocator{
		coordinate: coordinate,
	}
	return locator
}

// ActionSpelling returns a Help presentation expectation that the located help flag row has inline action spelling
// exactly equal to expected.
func (l HelpPageFlagLocator) ActionSpelling(expected cli.FlagSpelling) HelpPresentationExpectation {
	expected = snapshotFlagSpelling(expected)
	expectation := helpFlagActionSpelling{
		flag:     l,
		expected: expected,
	}
	return expectation
}

// Description returns a Help presentation expectation that the located help flag row has Description exactly equal to
// expected.
func (l HelpPageFlagLocator) Description(expected string) HelpPresentationExpectation {
	expectation := helpFlagDescription{
		flag: l,
		text: expected,
	}
	return expectation
}

// OwnerPathExactly returns a Help presentation expectation that the located help flag row's OwnerPath exactly equals
// expected in path order.
func (l HelpPageFlagLocator) OwnerPathExactly(expected ...string) HelpPresentationExpectation {
	expected = slices.Clone(expected)
	expectation := helpFlagOwnerPath{
		flag: l,
		path: expected,
	}
	return expectation
}

// Placement returns a Help presentation expectation that the located help flag row has FlagPlacement exactly equal to
// expected.
func (l HelpPageFlagLocator) Placement(expected cli.FlagPlacement) HelpPresentationExpectation {
	expectation := helpFlagPlacement{
		flag:      l,
		placement: expected,
	}
	return expectation
}

// Hidden returns a Help presentation expectation that the located help flag row is hidden (Hidden is true).
func (l HelpPageFlagLocator) Hidden() HelpPresentationExpectation {
	expectation := helpFlagHidden{
		flag:    l,
		boolean: true,
	}
	return expectation
}

// Visible returns a Help presentation expectation that the located help flag row is visible (Hidden is false).
func (l HelpPageFlagLocator) Visible() HelpPresentationExpectation {
	expectation := helpFlagHidden{
		flag:    l,
		boolean: false,
	}
	return expectation
}

// Sensitive returns a Help presentation expectation that the located help flag row is marked sensitive (Sensitive is
// true).
// It checks the public Help sensitivity marker without reconstructing or exposing sensitive value material.
func (l HelpPageFlagLocator) Sensitive() HelpPresentationExpectation {
	expectation := helpFlagSensitive{
		flag:    l,
		boolean: true,
	}
	return expectation
}

// NotSensitive returns a Help presentation expectation that the located help flag row is not marked sensitive
// (Sensitive is false).
// It tests the public marker only and does not infer sensitivity state for other related declarations or inputs.
func (l HelpPageFlagLocator) NotSensitive() HelpPresentationExpectation {
	expectation := helpFlagSensitive{
		flag:    l,
		boolean: false,
	}
	return expectation
}

// Lifecycle returns a Help presentation expectation that the located help flag row has LifecycleState exactly equal to
// expected.
func (l HelpPageFlagLocator) Lifecycle(expected cli.LifecycleState) HelpPresentationExpectation {
	expectation := helpFlagLifecycle{
		flag:      l,
		lifecycle: expected,
	}
	return expectation
}

// ValueDomainEntryCount returns a Help presentation expectation for the number of value-domain entries referenced by
// all help flag row uses of kind, preserving each use's public entry order for related At selection.
func (l HelpPageFlagLocator) ValueDomainEntryCount(kind cli.ValueDomainUseKind, expected int) HelpPresentationExpectation {
	expectation := helpFlagDomainEntryCount{
		flag:       l,
		domainKind: kind,
		count:      expected,
	}
	return expectation
}

// ValueDomainEntryAt returns a value-domain-entry locator for index among the located help flag row's public domain-use
// entries of kind, in their retained use order.
func (l HelpPageFlagLocator) ValueDomainEntryAt(kind cli.ValueDomainUseKind, index int) HelpPageValueDomainEntryLocator {
	coordinate := helpDomainFromFlag{
		flag:  l,
		kind:  kind,
		index: index,
	}
	entry := HelpPageValueDomainEntryLocator{
		coordinate: coordinate,
	}
	return entry
}

func (l HelpPageFlagLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectFlag, observationInvalidLocator)
	return label, detail
}

func (l HelpPageFlagLocator) valid() bool {
	if l.group != nil && !l.group.valid() {
		return false
	}
	return helpCoordinateAuthored(l.selector)
}

// Only spelling selection has an ordinary/action choice. Indexed selection
// identifies the presentation row independently of the declaration kind.
type helpFlagTextCoordinate struct {
	text       string
	actionOnly bool
}

func (helpFlagTextCoordinate) helpPresentationCoordinate() {}

type helpFlagExistence struct {
	locator HelpPageFlagLocator
	exists  bool
}

//nolint:dupl // Command and flag Help groups intentionally keep direct typed resolution instead of a callback-driven generic selector.
func (l HelpPageFlagGroupLocator) resolve(page cli.HelpPage) resolution[cli.HelpFlagGroup] {
	subject := l.label()
	r := resolution[cli.HelpFlagGroup]{
		subject: subject,
	}
	switch selector := l.selector.(type) {
	case helpIndexCoordinate:
		if selector.index >= len(page.FlagGroups) {
			r.status = resolutionAbsent
			r.detail = evaluationText("flag group is absent")
			return r
		}
		r.value = page.FlagGroups[selector.index]
		r.status = resolutionFound
		return r
	case helpTextCoordinate:
		var first cli.HelpFlagGroup
		var count int
		for _, group := range page.FlagGroups {
			if group.Title == selector.text {
				if count == 0 {
					first = group
				}
				count++
			}
		}
		if count == 1 {
			r.value = first
			r.status = resolutionFound
			return r
		}
		if count > 1 {
			r.status = resolutionAmbiguous
			text := fmt.Sprintf("flag-group title matches %d groups", count)
			r.detail = evaluationText(text)
			return r
		}
		r.status = resolutionAbsent
		r.detail = evaluationText("flag group is absent")
		return r
	default:
		r.status = resolutionInvalid
		r.detail = evaluationText("flag-group locator is invalid")
		return r
	}
}

// ordinaryHelpSpellings returns only the spelling relationship owned by the row.
// Action rows own inline syntax, not ordinary spelling identities.
func ordinaryHelpSpellings(flag cli.HelpFlag) []cli.FlagSpellingID {
	if flag.ActionEntry != 0 {
		return nil
	}
	return flag.FlagSpellings
}

// flagSpellingMatch resolves text membership in one ordinary flag row.
// A known match settles membership even when another spelling detail is missing.
func flagSpellingMatch(flag cli.HelpFlag, text string, page cli.HelpPage) resolutionStatus {
	status := resolutionAbsent
	for _, id := range ordinaryHelpSpellings(flag) {
		spelling, ok := page.FlagSpellings[id]
		if !ok {
			status = resolutionNotProvable
			continue
		}
		if spelling.Spelling.Text == text {
			return resolutionFound
		}
	}
	return status
}

func (l HelpPageFlagLocator) resolve(page cli.HelpPage) resolution[cli.HelpFlag] {
	subject := l.label()
	r := resolution[cli.HelpFlag]{
		subject: subject,
	}
	groups := page.FlagGroups
	if l.group != nil {
		groupResult := l.group.resolve(page)
		if groupResult.status != resolutionFound {
			return groupResult.project(cli.HelpFlag{}, subject)
		}
		group := groupResult.value
		groups = []cli.HelpFlagGroup{group}
	}
	switch selector := l.selector.(type) {
	case helpIndexCoordinate:
		if len(groups) != 1 {
			r.status = resolutionInvalid
			r.detail = evaluationText("flag index requires one flag group")
			return r
		}
		if selector.index >= len(groups[0].Flags) {
			r.status = resolutionAbsent
			r.detail = evaluationText("flag row is absent")
			return r
		}
		r.value = groups[0].Flags[selector.index]
		r.status = resolutionFound
		return r
	case helpFlagTextCoordinate:
		var first cli.HelpFlag
		var count int
		complete := true
		for _, group := range groups {
			for _, flag := range group.Flags {
				if selector.actionOnly {
					if flag.ActionEntry == 0 {
						continue
					}
					if flag.ActionSpelling.Text == selector.text {
						if count == 0 {
							first = flag
						}
						count++
					}
					continue
				}
				if flag.ActionEntry != 0 {
					continue
				}
				match := flagSpellingMatch(flag, selector.text, page)
				if match == resolutionFound {
					if count == 0 {
						first = flag
					}
					count++
				} else if match != resolutionAbsent {
					complete = false
				}
			}
		}
		if count > 1 {
			r.status = resolutionAmbiguous
			text := fmt.Sprintf("flag spelling matches %d rows", count)
			r.detail = evaluationText(text)
			return r
		}
		if !complete {
			detail := evaluationText("flag spelling lookup has missing spelling detail")
			if count == 1 {
				r.value = first
				r.status = resolutionNotProvable
				r.detail = detail
				return r
			}
			r.status = resolutionNotProvable
			r.detail = detail
			return r
		}
		if count == 1 {
			r.value = first
			r.status = resolutionFound
			return r
		}
		r.status = resolutionAbsent
		r.detail = evaluationText("flag row is absent")
		return r
	default:
		r.status = resolutionInvalid
		r.detail = evaluationText("flag locator is invalid")
		return r
	}
}

func (l HelpPageFlagGroupLocator) label() evaluationField {
	return helpCoordinateLabel(evaluationText("help flag group"), l.selector)
}

func (l HelpPageFlagLocator) label() evaluationField {
	label := helpCoordinateLabel(evaluationText("help flag"), l.selector)
	if l.group != nil {
		group := l.group.label()
		return qualifySubject(group, label)
	}
	return label
}

func (e helpFlagExistence) invalid() (evaluationResult, bool) {
	want := fmt.Sprintf("exists=%t", e.exists)
	expected := evaluationText(want)
	return coordinateFailure(e.locator, expected)
}

// HelpFlagGroupLocator identifies one static flag help group in the owning
// command's public Schema or Reference metadata. Its zero value is invalid;
// obtain a value from CommandLocator.HelpFlagGroup or
// CommandLocator.HelpFlagGroupAt.
type HelpFlagGroupLocator struct {
	_     [0]func()
	group helpGroupLocator
}

// HelpFlagGroup returns a locator for the unique flag help group with title under the located
// command; duplicate titles remain ambiguous.
func (l CommandLocator) HelpFlagGroup(title string) HelpFlagGroupLocator {
	state := helpGroupLocator{
		command: l,
		coordinate: helpGroupByTitle{
			title: title,
		},
	}
	locator := HelpFlagGroupLocator{
		group: state,
	}
	return locator
}

// HelpFlagGroupAt returns a locator for the flag help group at index in the located command's
// authoritative public help-group order.
func (l CommandLocator) HelpFlagGroupAt(index int) HelpFlagGroupLocator {
	state := helpGroupLocator{
		command: l,
		coordinate: helpGroupByIndex{
			index: index,
		},
	}
	locator := HelpFlagGroupLocator{
		group: state,
	}
	return locator
}

// Exists returns an expectation that checks the located flag help group exists in the static
// public help metadata.
func (l HelpFlagGroupLocator) Exists() StaticDeclarationExpectation {
	expectation := staticFlagGroupExists{
		group:  l,
		exists: true,
	}
	return expectation
}

// DoesNotExist returns an expectation that checks no flag help group matches this locator in the
// complete static public help metadata.
func (l HelpFlagGroupLocator) DoesNotExist() StaticDeclarationExpectation {
	expectation := staticFlagGroupExists{
		group:  l,
		exists: false,
	}
	return expectation
}

// Kind returns an expectation that checks the located flag help group has the expected
// HelpGroupKind.
func (l HelpFlagGroupLocator) Kind(expected cli.HelpGroupKind) StaticDeclarationExpectation {
	expectation := staticFlagGroupKind{
		group: l,
		kind:  expected,
	}
	return expectation
}

// Title returns an expectation that checks the located flag help group has exactly the expected
// public title.
func (l HelpFlagGroupLocator) Title(expected string) StaticDeclarationExpectation {
	expectation := staticFlagGroupTitle{
		group: l,
		title: expected,
	}
	return expectation
}

// Order returns an expectation that checks the located flag help group has the expected public
// HelpGroupOrder metadata.
func (l HelpFlagGroupLocator) Order(expected cli.HelpGroupOrder) StaticDeclarationExpectation {
	expectation := staticFlagGroupOrder{
		group: l,
		order: expected,
	}
	return expectation
}

// Profile returns an expectation that checks the located flag help group is related to the exact
// grammar profile identified by expected.
func (l HelpFlagGroupLocator) Profile(expected GrammarProfileLocator) StaticDeclarationExpectation {
	expectation := staticFlagGroupProfile{
		group:   l,
		profile: expected,
	}
	return expectation
}

// NoProfile returns an expectation that checks the located flag help group has no grammar-profile
// relationship.
func (l HelpFlagGroupLocator) NoProfile() StaticDeclarationExpectation {
	expectation := staticFlagGroupNoProfile{
		group: l,
	}
	return expectation
}

// FlagsExactly returns an expectation that checks the flag help group members are exactly expected
// in authoritative public order.
func (l HelpFlagGroupLocator) FlagsExactly(expected ...FlagLocator) StaticDeclarationExpectation {
	states := slices.Clone(expected)
	expectation := staticFlagGroupFlags{
		group: l,
		flags: states,
	}
	return expectation
}

func (l HelpFlagGroupLocator) schema(schema *cli.Schema) resolution[cli.HelpFlagGroupSchema] {
	if schema == nil {
		detail := observed(subjectHelpFlagGroup, observationInvalidLocator)
		r := resolution[cli.HelpFlagGroupSchema]{
			status:  resolutionInvalid,
			subject: subjectHelpFlagGroup,
			detail:  detail,
		}
		return r
	}
	command := l.group.command.schemaRecord(schema)
	if command.status != resolutionFound {
		subject := qualifySubject(command.subject, subjectHelpFlagGroup)
		return command.project(cli.HelpFlagGroupSchema{}, subject)
	}
	title := func(group cli.HelpFlagGroupSchema) string { return group.Title }
	return selectHelpGroup(l.group.coordinate, command.value.Help.FlagGroups, command.subject, subjectHelpFlagGroup, title)
}

func (l HelpFlagGroupLocator) reference(reference cli.Reference) resolution[cli.HelpFlagGroupSchema] {
	command := l.group.command.referenceRecord(reference)
	if command.status != resolutionFound {
		subject := qualifySubject(command.subject, subjectHelpFlagGroup)
		return command.project(cli.HelpFlagGroupSchema{}, subject)
	}
	title := func(group cli.HelpFlagGroupSchema) string { return group.Title }
	return selectHelpGroup(l.group.coordinate, command.value.Help.FlagGroups, command.subject, subjectHelpFlagGroup, title)
}

type staticFlagGroupExists struct {
	group  HelpFlagGroupLocator
	exists bool
}

func (staticFlagGroupExists) schemaExpectation() {}
func (e staticFlagGroupExists) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.group.schema(schema)
	return staticGroupExistence(r, e.exists)
}

func (staticFlagGroupExists) referenceExpectation() {}
func (e staticFlagGroupExists) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.group.reference(reference)
	return staticGroupExistence(r, e.exists)
}

func (e staticFlagGroupExists) invalid() (evaluationResult, bool) {
	if !e.group.group.valid() {
		expected := existenceRequirement(e.exists)
		detail := observed(subjectHelpFlagGroup, observationInvalidLocator)
		outcome := disprovedResult(subjectHelpFlagGroup, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

type staticFlagGroupKind struct {
	group HelpFlagGroupLocator
	kind  cli.HelpGroupKind
}

func (staticFlagGroupKind) schemaExpectation() {}
func (e staticFlagGroupKind) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.group.schema(schema)
	name := evaluationText("kind")
	subject := qualifySubject(r.subject, name)
	if r.status == resolutionFound && r.value.Kind == e.kind {
		return provedResult
	}
	text := fmt.Sprint(e.kind)
	want := evaluationText(text)
	text = fmt.Sprint(r.value.Kind)
	seen := evaluationText(text)
	expected := property(name, want)
	if r.status != resolutionFound {
		r.subject = subject
		return r.failure(expected)
	}
	actual := property(name, seen)
	return disprovedResult(subject, expected, actual)
}

func (staticFlagGroupKind) referenceExpectation() {}
func (e staticFlagGroupKind) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.group.reference(reference)
	name := evaluationText("kind")
	subject := qualifySubject(r.subject, name)
	if r.status == resolutionFound && r.value.Kind == e.kind {
		return provedResult
	}
	text := fmt.Sprint(e.kind)
	want := evaluationText(text)
	text = fmt.Sprint(r.value.Kind)
	seen := evaluationText(text)
	expected := property(name, want)
	if r.status != resolutionFound {
		r.subject = subject
		return r.failure(expected)
	}
	actual := property(name, seen)
	return disprovedResult(subject, expected, actual)
}

func (e staticFlagGroupKind) invalid() (evaluationResult, bool) {
	if !e.group.group.valid() {
		expected := evaluationText("static help group proof")
		detail := observed(subjectHelpFlagGroup, observationInvalidLocator)
		outcome := disprovedResult(subjectHelpFlagGroup, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

type staticFlagGroupTitle struct {
	group HelpFlagGroupLocator
	title string
}

func (staticFlagGroupTitle) schemaExpectation() {}
func (e staticFlagGroupTitle) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.group.schema(schema)
	name := evaluationText("title")
	subject := qualifySubject(r.subject, name)
	if r.status == resolutionFound && r.value.Title == e.title {
		return provedResult
	}
	want := evaluationText(e.title)
	seen := evaluationText(r.value.Title)
	expected := property(name, want)
	if r.status != resolutionFound {
		r.subject = subject
		return r.failure(expected)
	}
	actual := property(name, seen)
	return disprovedResult(subject, expected, actual)
}

func (staticFlagGroupTitle) referenceExpectation() {}
func (e staticFlagGroupTitle) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.group.reference(reference)
	name := evaluationText("title")
	subject := qualifySubject(r.subject, name)
	if r.status == resolutionFound && r.value.Title == e.title {
		return provedResult
	}
	want := evaluationText(e.title)
	seen := evaluationText(r.value.Title)
	expected := property(name, want)
	if r.status != resolutionFound {
		r.subject = subject
		return r.failure(expected)
	}
	actual := property(name, seen)
	return disprovedResult(subject, expected, actual)
}

func (e staticFlagGroupTitle) invalid() (evaluationResult, bool) {
	if !e.group.group.valid() {
		expected := evaluationText("static help group proof")
		detail := observed(subjectHelpFlagGroup, observationInvalidLocator)
		outcome := disprovedResult(subjectHelpFlagGroup, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

type staticFlagGroupOrder struct {
	group HelpFlagGroupLocator
	order cli.HelpGroupOrder
}

func (staticFlagGroupOrder) schemaExpectation() {}
func (e staticFlagGroupOrder) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.group.schema(schema)
	name := evaluationText("order")
	subject := qualifySubject(r.subject, name)
	if r.status == resolutionFound && r.value.Order == e.order {
		return provedResult
	}
	text := fmt.Sprint(e.order)
	want := evaluationText(text)
	text = fmt.Sprint(r.value.Order)
	seen := evaluationText(text)
	expected := property(name, want)
	if r.status != resolutionFound {
		r.subject = subject
		return r.failure(expected)
	}
	actual := property(name, seen)
	return disprovedResult(subject, expected, actual)
}

func (staticFlagGroupOrder) referenceExpectation() {}
func (e staticFlagGroupOrder) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.group.reference(reference)
	name := evaluationText("order")
	subject := qualifySubject(r.subject, name)
	if r.status == resolutionFound && r.value.Order == e.order {
		return provedResult
	}
	text := fmt.Sprint(e.order)
	want := evaluationText(text)
	text = fmt.Sprint(r.value.Order)
	seen := evaluationText(text)
	expected := property(name, want)
	if r.status != resolutionFound {
		r.subject = subject
		return r.failure(expected)
	}
	actual := property(name, seen)
	return disprovedResult(subject, expected, actual)
}

func (e staticFlagGroupOrder) invalid() (evaluationResult, bool) {
	if !e.group.group.valid() {
		expected := evaluationText("static help group proof")
		detail := observed(subjectHelpFlagGroup, observationInvalidLocator)
		outcome := disprovedResult(subjectHelpFlagGroup, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

type staticFlagGroupProfile struct {
	group   HelpFlagGroupLocator
	profile GrammarProfileLocator
}

func (staticFlagGroupProfile) schemaExpectation() {}
func (e staticFlagGroupProfile) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.group.schema(schema)
	name := evaluationText("profile")
	r.subject = qualifySubject(r.subject, name)
	if r.status != resolutionFound {
		return r.failure(name)
	}
	profile := e.profile.schemaID(schema)
	expected := e.profile.safeLabel()
	if profile.status != resolutionFound {
		profile.subject = r.subject
		return profile.failure(expected)
	}
	if profile.value == r.value.Profile {
		return provedResult
	}
	actual := evaluationText("different profile identity")
	return disprovedResult(r.subject, expected, actual)
}

func (staticFlagGroupProfile) referenceExpectation() {}
func (e staticFlagGroupProfile) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.group.reference(reference)
	name := evaluationText("profile")
	r.subject = qualifySubject(r.subject, name)
	if r.status != resolutionFound {
		return r.failure(name)
	}
	profile := e.profile.referenceID(reference)
	expected := e.profile.safeLabel()
	if profile.status != resolutionFound {
		profile.subject = r.subject
		return profile.failure(expected)
	}
	if profile.value == r.value.Profile {
		return provedResult
	}
	actual := evaluationText("different profile identity")
	return disprovedResult(r.subject, expected, actual)
}

func (e staticFlagGroupProfile) invalid() (evaluationResult, bool) {
	if !e.group.group.valid() {
		expected := evaluationText("static help group proof")
		detail := observed(subjectHelpFlagGroup, observationInvalidLocator)
		outcome := disprovedResult(subjectHelpFlagGroup, expected, detail)
		return outcome, true
	}
	subject := evaluationText("help flag-group profile")
	expected := evaluationText("valid grammar profile")
	missing := observed(subjectGrammarProfile, observationInvalidLocator)
	return operandFailure(subject, expected, missing, e.profile)
}

type staticFlagGroupNoProfile struct {
	group HelpFlagGroupLocator
}

func (staticFlagGroupNoProfile) schemaExpectation() {}
func (e staticFlagGroupNoProfile) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.group.schema(schema)
	name := evaluationText("profile")
	r.subject = qualifySubject(r.subject, name)
	if r.status != resolutionFound {
		return r.failure(name)
	}
	if r.value.Profile == 0 {
		return provedResult
	}
	expected := evaluationText("none")
	actual := evaluationText("profile is present")
	return disprovedResult(r.subject, expected, actual)
}

func (staticFlagGroupNoProfile) referenceExpectation() {}
func (e staticFlagGroupNoProfile) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.group.reference(reference)
	name := evaluationText("profile")
	r.subject = qualifySubject(r.subject, name)
	if r.status != resolutionFound {
		return r.failure(name)
	}
	if r.value.Profile == 0 {
		return provedResult
	}
	expected := evaluationText("none")
	actual := evaluationText("profile is present")
	return disprovedResult(r.subject, expected, actual)
}

func (e staticFlagGroupNoProfile) invalid() (evaluationResult, bool) {
	if !e.group.group.valid() {
		expected := evaluationText("static help group proof")
		detail := observed(subjectHelpFlagGroup, observationInvalidLocator)
		outcome := disprovedResult(subjectHelpFlagGroup, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

type staticFlagGroupFlags struct {
	group HelpFlagGroupLocator
	flags []FlagLocator
}

func (staticFlagGroupFlags) schemaExpectation() {}
func (e staticFlagGroupFlags) evaluateSchema(a *cli.Schema) evaluationResult {
	r := e.group.schema(a)
	name := evaluationText("flags")
	subject := qualifySubject(r.subject, name)
	if r.status != resolutionFound {
		r.subject = subject
		expected := evaluationText("exact flags")
		return r.failure(expected)
	}
	resolve := func(l FlagLocator) resolution[cli.FlagID] {
		return l.schemaID(a)
	}
	c := compareOrder(r.value.Flags, e.flags, resolve)
	if c.unresolved != nil {
		return flagGroupFailure(subject, *c.unresolved)
	}
	if c.matches() {
		return provedResult
	}
	return c.difference(subject, "flag IDs")
}

func (staticFlagGroupFlags) referenceExpectation() {}
func (e staticFlagGroupFlags) evaluateReference(a cli.Reference) evaluationResult {
	r := e.group.reference(a)
	name := evaluationText("flags")
	subject := qualifySubject(r.subject, name)
	if r.status != resolutionFound {
		r.subject = subject
		expected := evaluationText("exact flags")
		return r.failure(expected)
	}
	resolve := func(l FlagLocator) resolution[cli.FlagID] {
		return l.referenceID(a)
	}
	c := compareOrder(r.value.Flags, e.flags, resolve)
	if c.unresolved != nil {
		return flagGroupFailure(subject, *c.unresolved)
	}
	if c.matches() {
		return provedResult
	}
	return c.difference(subject, "flag IDs")
}

func (e staticFlagGroupFlags) invalid() (evaluationResult, bool) {
	if !e.group.group.valid() {
		expected := evaluationText("static help group proof")
		detail := observed(subjectHelpFlagGroup, observationInvalidLocator)
		outcome := disprovedResult(subjectHelpFlagGroup, expected, detail)
		return outcome, true
	}
	subject := evaluationText("help flag-group flag")
	expected := evaluationText("exact help flag-group flags")
	missing := observed(subjectFlag, observationInvalidLocator)
	return listFailure(subject, expected, missing, e.flags)
}

func flagGroupFailure(subject evaluationField, f orderFailure[cli.FlagID]) evaluationResult {
	expected := evaluationText("valid expected flags")
	return f.operand.status.failure(subject, expected, f.operand.detail)
}

// The same typed traversal owns equality and the first reportable difference.
// No caller-provided full structural field becomes a renderable failure field.
func proveHelpSpelling(subject evaluationField, name string, expected, actual cli.FlagSpelling) evaluationResult {
	if r := spellingFact(subject, name+" kind", expected.Kind, actual.Kind); r.status != evaluationProved {
		return r
	}
	if expected.Text != actual.Text {
		return publicTextMismatch(subject, name+" text", expected.Text, actual.Text)
	}
	if r := spellingFact(subject, name+" value-mode", expected.ValueMode, actual.ValueMode); r.status != evaluationProved {
		return r
	}
	if r := spellingFact(subject, name+" sensitive", expected.Sensitive, actual.Sensitive); r.status != evaluationProved {
		return r
	}
	for i := range max(len(expected.ValueForms), len(actual.ValueForms)) {
		path := fmt.Sprintf("%s value-form %d", name, i)
		if i == len(expected.ValueForms) {
			field := evaluationText(path)
			want := evaluationText("absent")
			seenText := fmt.Sprint(actual.ValueForms[i])
			seen := evaluationText(seenText)
			return propertyMismatch(subject, field, want, seen)
		}
		if i == len(actual.ValueForms) {
			field := evaluationText(path)
			wantText := fmt.Sprint(expected.ValueForms[i])
			want := evaluationText(wantText)
			seen := evaluationText("absent")
			return propertyMismatch(subject, field, want, seen)
		}
		if r := spellingFact(subject, path, expected.ValueForms[i], actual.ValueForms[i]); r.status != evaluationProved {
			return r
		}
	}
	protected := expected.Sensitive || actual.Sensitive
	if r := proveSpellingContribution(subject, name+" fixed-value", expected.FixedValue, actual.FixedValue, protected); r.status != evaluationProved {
		return r
	}
	return proveSpellingContribution(subject, name+" implicit-value", expected.ImplicitValue, actual.ImplicitValue, protected)
}

func spellingFact[T comparable](subject evaluationField, name string, expected, actual T) evaluationResult {
	if expected == actual {
		return provedResult
	}
	field := evaluationText(name)
	wantText := fmt.Sprint(expected)
	want := evaluationText(wantText)
	seenText := fmt.Sprint(actual)
	seen := evaluationText(seenText)
	return propertyMismatch(subject, field, want, seen)
}

func spellingPresence(subject evaluationField, name string, expected, actual bool) evaluationResult {
	if expected == actual {
		return provedResult
	}
	field := evaluationText(name + " present")
	want := evaluationBool(expected)
	seen := evaluationBool(actual)
	return propertyMismatch(subject, field, want, seen)
}

func spellingType(subject evaluationField, name string, expected, actual cli.ValueType) evaluationResult {
	if r := spellingFact(subject, name+" kind", expected.Kind, actual.Kind); r.status != evaluationProved {
		return r
	}
	if expected.Name != actual.Name {
		return publicTextMismatch(subject, name+" name", expected.Name, actual.Name)
	}
	return provedResult
}

func protectedSpellingDifference(subject evaluationField, name string) evaluationResult {
	field := evaluationText(name)
	want := evaluationText("requested protected or unavailable contribution")
	seen := evaluationText("different protected or unavailable contribution")
	return propertyMismatch(subject, field, want, seen)
}

func proveSpellingLiteral(subject evaluationField, name string, expected, actual cli.ValueLiteral, protected bool) evaluationResult {
	if expected == actual {
		return provedResult
	}
	if protected {
		return protectedSpellingDifference(subject, name)
	}
	if r := spellingType(subject, name+" type", expected.Type, actual.Type); r.status != evaluationProved {
		return r
	}
	if r := spellingFact(subject, name+" sensitive", expected.Sensitive, actual.Sensitive); r.status != evaluationProved {
		return r
	}
	if r := spellingFact(subject, name+" redacted", expected.Redacted, actual.Redacted); r.status != evaluationProved {
		return r
	}
	if expected.Sensitive || actual.Sensitive || expected.Redacted || actual.Redacted {
		return protectedSpellingDifference(subject, name)
	}
	return publicTextMismatch(subject, name+" text", expected.Text, actual.Text)
}

func literalProtected(v cli.ValueLiteral) bool { return v.Sensitive || v.Redacted }

func literalsProtected(v []cli.ValueLiteral) bool {
	return slices.ContainsFunc(v, literalProtected)
}

func entriesProtected(v []cli.ValueKeyedEntry) bool {
	protected := func(entry cli.ValueKeyedEntry) bool {
		if literalProtected(entry.Key) {
			return true
		}
		hidden := literalProtected(entry.Value)
		return hidden
	}
	return slices.ContainsFunc(v, protected)
}

func proveSpellingContribution(subject evaluationField, name string, expected, actual *cli.ValueDefault, protected bool) evaluationResult {
	if r := spellingPresence(subject, name, expected != nil, actual != nil); r.status != evaluationProved {
		return r
	}
	if expected == nil {
		return provedResult
	}
	if r := spellingFact(subject, name+" sensitive", expected.Sensitive, actual.Sensitive); r.status != evaluationProved {
		return r
	}
	if r := spellingFact(subject, name+" redacted", expected.Redacted, actual.Redacted); r.status != evaluationProved {
		return r
	}
	if r := spellingFact(subject, name+" has-representation", expected.HasRepresentation, actual.HasRepresentation); r.status != evaluationProved {
		return r
	}
	// For an unavailable or protected carrier, type and shape are public only
	// where the actual contract authorizes them. Compare all actual branches
	// even in unusual caller-held DTOs; never normalize equality.
	protected = protected || expected.Sensitive || actual.Sensitive || expected.Redacted || actual.Redacted || !expected.HasRepresentation || !actual.HasRepresentation
	if r := spellingPresence(subject, name+" scalar", expected.Scalar != nil, actual.Scalar != nil); r.status != evaluationProved {
		return r
	}
	if expected.Scalar != nil {
		if r := proveSpellingLiteral(subject, name+" scalar", *expected.Scalar, *actual.Scalar, protected); r.status != evaluationProved {
			return r
		}
	}
	if r := proveSpellingSequence(subject, name+" sequence", expected.Sequence, actual.Sequence, protected); r.status != evaluationProved {
		return r
	}
	return proveSpellingKeyed(subject, name+" keyed", expected.Keyed, actual.Keyed, protected)
}

func proveSpellingSequence(subject evaluationField, name string, expected, actual *cli.ValueSequenceLiteral, protected bool) evaluationResult {
	if r := spellingPresence(subject, name, expected != nil, actual != nil); r.status != evaluationProved {
		return r
	}
	if expected == nil {
		return provedResult
	}
	if protected && expected.ElementType != actual.ElementType {
		return protectedSpellingDifference(subject, name)
	}
	if d := spellingType(subject, name+" element type", expected.ElementType, actual.ElementType); d.status != evaluationProved {
		return d
	}
	if len(expected.Elements) != len(actual.Elements) {
		hidden := protected
		if !hidden {
			hidden = literalsProtected(expected.Elements)
		}
		if !hidden {
			hidden = literalsProtected(actual.Elements)
		}
		if hidden {
			return protectedSpellingDifference(subject, name)
		}
		return spellingFact(subject, name+" count", len(expected.Elements), len(actual.Elements))
	}
	for i, element := range expected.Elements {
		if element == actual.Elements[i] {
			continue
		}
		hidden := protected
		if !hidden {
			hidden = literalsProtected(expected.Elements)
		}
		if !hidden {
			hidden = literalsProtected(actual.Elements)
		}
		path := name
		if !hidden {
			path = fmt.Sprintf("%s element %d", name, i)
		}
		if d := proveSpellingLiteral(subject, path, element, actual.Elements[i], hidden); d.status != evaluationProved {
			return d
		}
	}
	return provedResult
}

func proveSpellingKeyed(subject evaluationField, name string, expected, actual *cli.ValueKeyedLiteral, protected bool) evaluationResult {
	if r := spellingPresence(subject, name, expected != nil, actual != nil); r.status != evaluationProved {
		return r
	}
	if expected == nil {
		return provedResult
	}
	if protected && (expected.KeyType != actual.KeyType || expected.ValueType != actual.ValueType) {
		return protectedSpellingDifference(subject, name)
	}
	if d := spellingType(subject, name+" key type", expected.KeyType, actual.KeyType); d.status != evaluationProved {
		return d
	}
	if d := spellingType(subject, name+" value type", expected.ValueType, actual.ValueType); d.status != evaluationProved {
		return d
	}
	if len(expected.Entries) != len(actual.Entries) {
		hidden := protected
		if !hidden {
			hidden = entriesProtected(expected.Entries)
		}
		if !hidden {
			hidden = entriesProtected(actual.Entries)
		}
		if hidden {
			return protectedSpellingDifference(subject, name)
		}
		return spellingFact(subject, name+" count", len(expected.Entries), len(actual.Entries))
	}
	for i, entry := range expected.Entries {
		if entry == actual.Entries[i] {
			continue
		}
		hidden := protected
		if !hidden {
			hidden = entriesProtected(expected.Entries)
		}
		if !hidden {
			hidden = entriesProtected(actual.Entries)
		}
		path := name
		if !hidden {
			path = fmt.Sprintf("%s entry %d", name, i)
		}
		if d := proveSpellingLiteral(subject, path+" key", entry.Key, actual.Entries[i].Key, hidden); d.status != evaluationProved {
			return d
		}
		if d := proveSpellingLiteral(subject, path+" value", entry.Value, actual.Entries[i].Value, hidden); d.status != evaluationProved {
			return d
		}
	}
	return provedResult
}

// HelpPageFlagSpellingLocator identifies a Help flag-spelling node through exact spelling, ordered flag membership, or
// the public replacement relation.
// HelpPage.FlagSpellings is an identity map rather than an ordering source; ordered spelling traversal comes from a
// HelpFlag.FlagSpellings relationship.
// Its zero value is invalid.
type HelpPageFlagSpellingLocator struct {
	_          [0]func()
	coordinate helpFlagSpellingCoordinate
}

// HelpFlagSpelling returns a flag-spelling locator that requires one exact spelling-text match in the HelpPage spelling
// map.
func HelpFlagSpelling(spelling string) HelpPageFlagSpellingLocator {
	coordinate := helpFlagSpellingByText{
		text: spelling,
	}
	locator := HelpPageFlagSpellingLocator{
		coordinate: coordinate,
	}
	return locator
}

// Exists returns a Help presentation expectation that the located help flag spelling resolves to exactly one row;
// ambiguous selectors do not count as existence.
func (l HelpPageFlagSpellingLocator) Exists() HelpPresentationExpectation {
	expectation := helpFlagSpellingExistence{
		spelling: l,
		exists:   true,
	}
	return expectation
}

// DoesNotExist returns a Help presentation expectation that the located help flag spelling is absent; ambiguous or
// invalid selectors fail rather than checking absence.
func (l HelpPageFlagSpellingLocator) DoesNotExist() HelpPresentationExpectation {
	expectation := helpFlagSpellingExistence{
		spelling: l,
		exists:   false,
	}
	return expectation
}

// Spelling returns a Help presentation expectation that the located help flag spelling has exact public FlagSpelling
// value equal to expected.
func (l HelpPageFlagSpellingLocator) Spelling(expected cli.FlagSpelling) HelpPresentationExpectation {
	expected = snapshotFlagSpelling(expected)
	expectation := helpFlagSpellingValue{
		spelling: l,
		expected: expected,
	}
	return expectation
}

// Lifecycle returns a Help presentation expectation that the located help flag spelling has LifecycleState exactly
// equal to expected.
func (l HelpPageFlagSpellingLocator) Lifecycle(expected cli.LifecycleState) HelpPresentationExpectation {
	expectation := helpFlagSpellingLifecycle{
		spelling:  l,
		lifecycle: expected,
	}
	return expectation
}

// Replacement returns a locator that follows the located help flag spelling's direct public Replacement relation. It
// does not chase beyond the direct replacement relation.
func (l HelpPageFlagSpellingLocator) Replacement() HelpPageFlagSpellingLocator {
	coordinate := helpFlagSpellingReplacement{
		parent: l,
	}
	locator := HelpPageFlagSpellingLocator{
		coordinate: coordinate,
	}
	return locator
}

// NotReplaced returns a Help presentation expectation that the located help flag spelling has no direct Replacement
// relation.
func (l HelpPageFlagSpellingLocator) NotReplaced() HelpPresentationExpectation {
	expectation := helpFlagSpellingNotReplaced{
		spelling: l,
	}
	return expectation
}

func (l HelpPageFlagSpellingLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectFlagSpelling, observationInvalidLocator)
	return label, detail
}

func (l HelpPageFlagSpellingLocator) valid() bool {
	switch c := l.coordinate.(type) {
	case helpFlagSpellingByText:
		return true
	case helpFlagSpellingInFlag:
		if c.index < 0 {
			return false
		}
		return c.flag.valid()
	case helpFlagSpellingReplacement:
		return c.parent.valid()
	default:
		return false
	}
}

type helpFlagSpellingCoordinate interface{ helpFlagSpellingCoordinate() }

type (
	helpFlagSpellingByText struct{ text string }
	helpFlagSpellingInFlag struct {
		flag  HelpPageFlagLocator
		index int
	}
	helpFlagSpellingReplacement struct{ parent HelpPageFlagSpellingLocator }
)

func (helpFlagSpellingByText) helpFlagSpellingCoordinate()      {}
func (helpFlagSpellingInFlag) helpFlagSpellingCoordinate()      {}
func (helpFlagSpellingReplacement) helpFlagSpellingCoordinate() {}

func helpSpellingDetailsComplete(page cli.HelpPage) bool {
	for _, group := range page.FlagGroups {
		for _, flag := range group.Flags {
			for _, id := range ordinaryHelpSpellings(flag) {
				if _, ok := page.FlagSpellings[id]; !ok {
					return false
				}
			}
		}
	}
	// Every retained node is visited. Checking its direct replacement target
	// suffices to establish detail closure, without walking replacement chains.
	for _, spelling := range page.FlagSpellings {
		if spelling.Replacement != 0 {
			if _, ok := page.FlagSpellings[spelling.Replacement]; !ok {
				return false
			}
		}
	}
	return true
}

func (l HelpPageFlagSpellingLocator) resolve(page cli.HelpPage) resolution[cli.HelpFlagSpelling] {
	subject := l.label()
	r := resolution[cli.HelpFlagSpelling]{
		subject: subject,
	}
	switch coordinate := l.coordinate.(type) {
	case helpFlagSpellingReplacement:
		valueResult := coordinate.parent.resolve(page)
		if valueResult.status != resolutionFound {
			return valueResult.project(cli.HelpFlagSpelling{}, subject)
		}
		value := valueResult.value
		if value.Replacement == 0 {
			r.status = resolutionAbsent
			r.detail = evaluationText("replacement flag spelling is absent")
			return r
		}
		replacement, ok := page.FlagSpellings[value.Replacement]
		if !ok {
			r.status = resolutionNotProvable
			r.detail = evaluationText("replacement flag spelling detail is missing")
			return r
		}
		r.value = replacement
		r.status = resolutionFound
		return r
	case helpFlagSpellingInFlag:
		flagResult := coordinate.flag.resolve(page)
		if flagResult.status != resolutionFound {
			return flagResult.project(cli.HelpFlagSpelling{}, subject)
		}
		flag := flagResult.value
		spellings := ordinaryHelpSpellings(flag)
		if coordinate.index >= len(spellings) {
			r.status = resolutionAbsent
			r.detail = observed(subjectFlagSpelling, observationAbsent)
			return r
		}
		value, ok := page.FlagSpellings[spellings[coordinate.index]]
		if !ok {
			r.status = resolutionNotProvable
			r.detail = evaluationText("ordered flag spelling detail is missing")
			return r
		}
		r.value = value
		r.status = resolutionFound
		return r
	case helpFlagSpellingByText:
		var first cli.HelpFlagSpelling
		var count int
		for _, value := range page.FlagSpellings {
			if value.Spelling.Text == coordinate.text {
				if count == 0 {
					first = value
				}
				count++
			}
		}
		if count > 1 {
			r.status = resolutionAmbiguous
			text := fmt.Sprintf("flag spelling matches %d subjects", count)
			r.detail = evaluationText(text)
			return r
		}
		if !helpSpellingDetailsComplete(page) {
			detail := evaluationText("flag spelling lookup has missing spelling detail")
			if count == 1 {
				r.value = first
				r.status = resolutionNotProvable
				r.detail = detail
				return r
			}
			r.status = resolutionNotProvable
			r.detail = detail
			return r
		}
		if count == 1 {
			r.value = first
			r.status = resolutionFound
			return r
		}
		r.status = resolutionAbsent
		r.detail = observed(subjectFlagSpelling, observationAbsent)
		return r
	default:
		r.status = resolutionInvalid
		r.detail = evaluationText("flag spelling locator is invalid")
		return r
	}
}

func (l HelpPageFlagSpellingLocator) label() evaluationField {
	label := evaluationText("help flag spelling")
	switch coordinate := l.coordinate.(type) {
	case helpFlagSpellingByText:
		return subjectNamed(label, coordinate.text)
	case helpFlagSpellingInFlag:
		flag := coordinate.flag.label()
		name := subjectAt(label, coordinate.index)
		return qualifySubject(flag, name)
	case helpFlagSpellingReplacement:
		parent := coordinate.parent.label()
		replacement := evaluationText("replacement")
		return qualifySubject(parent, replacement)
	default:
		return label
	}
}
