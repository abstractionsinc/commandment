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
