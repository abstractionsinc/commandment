package clitest

import (
	"fmt"
	"strconv"

	"github.com/abstractionsinc/commandment/cli"
)

type helpCommandKind struct {
	command HelpPageCommandLocator
	kind    cli.HelpCommandKind
}

func (helpCommandKind) helpPresentationExpectation() {}

func (e helpCommandKind) invalid() (evaluationResult, bool) {
	expected := evaluationText("help command identity")
	return coordinateFailure(e.command, expected)
}

func (e helpCommandKind) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.command.resolve(page)
	command := r.value
	if r.status == resolutionFound && (command.Kind == e.kind) {
		return provedResult
	}

	name := evaluationText("kind")
	wantText := fmt.Sprint(e.kind)
	want := evaluationText(wantText)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seenText := fmt.Sprint(command.Kind)
	seen := evaluationText(seenText)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpCommandOrigin struct {
	command HelpPageCommandLocator
	origin  cli.DeclarationOrigin
}

func (helpCommandOrigin) helpPresentationExpectation() {}

func (e helpCommandOrigin) invalid() (evaluationResult, bool) {
	expected := evaluationText("help command identity")
	return coordinateFailure(e.command, expected)
}

func (e helpCommandOrigin) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.command.resolve(page)
	command := r.value
	if r.status == resolutionFound && (command.Origin == e.origin) {
		return provedResult
	}

	name := evaluationText("origin")
	wantText := fmt.Sprint(e.origin)
	want := evaluationText(wantText)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seenText := fmt.Sprint(command.Origin)
	seen := evaluationText(seenText)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpCommandEntryPresent struct {
	command HelpPageCommandLocator
}

func (helpCommandEntryPresent) helpPresentationExpectation() {}

func (e helpCommandEntryPresent) invalid() (evaluationResult, bool) {
	expected := evaluationText("help command identity")
	return coordinateFailure(e.command, expected)
}

func (e helpCommandEntryPresent) requirement() evaluationField {
	return evaluationText("command-entry identity present")
}

func (e helpCommandEntryPresent) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.command.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	command := r.value
	if command.CommandEntry != 0 {
		return provedResult
	}
	want := evaluationText("command-entry identity present")
	actual := evaluationText("command-entry identity is zero")
	return disprovedResult(r.subject, want, actual)
}

type helpCommandActionEntryPresent struct {
	command HelpPageCommandLocator
}

func (helpCommandActionEntryPresent) helpPresentationExpectation() {}

func (e helpCommandActionEntryPresent) invalid() (evaluationResult, bool) {
	expected := evaluationText("help command identity")
	return coordinateFailure(e.command, expected)
}

func (e helpCommandActionEntryPresent) requirement() evaluationField {
	return evaluationText("action-entry identity present")
}

func (e helpCommandActionEntryPresent) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.command.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	command := r.value
	if command.ActionEntry != 0 {
		return provedResult
	}
	want := evaluationText("action-entry identity present")
	actual := evaluationText("action-entry identity is zero")
	return disprovedResult(r.subject, want, actual)
}

type helpCommandActionEntry struct {
	command     HelpPageCommandLocator
	actionEntry ActionEntryLocator
}

func (helpCommandActionEntry) helpPresentationExpectation() {}

func (e helpCommandActionEntry) invalid() (evaluationResult, bool) {
	expected := evaluationText("help command identity")
	if outcome, invalid := coordinateFailure(e.command, expected); invalid {
		return outcome, true
	}
	if outcome, invalid := coordinateFailure(e.actionEntry, expected); invalid {
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e helpCommandActionEntry) requirement() evaluationField {
	return evaluationText("action-entry matches expected identity")
}

func (e helpCommandActionEntry) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.command.resolve(page)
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
	command := r.value
	if command.ActionEntry == id {
		return provedResult
	}
	want := evaluationText("action-entry matches expected identity")
	detail := evaluationText("action-entry has different identity")
	return disprovedResult(r.subject, want, detail)
}

type helpCommandName struct {
	command HelpPageCommandLocator
	text    string
}

func (helpCommandName) helpPresentationExpectation() {}

func (e helpCommandName) invalid() (evaluationResult, bool) {
	expected := evaluationText("help command presentation")
	return coordinateFailure(e.command, expected)
}

func (e helpCommandName) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.command.resolve(page)
	command := r.value
	if r.status == resolutionFound && (command.Name == e.text) {
		return provedResult
	}

	name := evaluationText("name")
	want := evaluationText(e.text)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seen := evaluationText(command.Name)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpCommandDescription struct {
	command     HelpPageCommandLocator
	description cli.Description
}

func (helpCommandDescription) helpPresentationExpectation() {}

func (e helpCommandDescription) invalid() (evaluationResult, bool) {
	expected := evaluationText("help command presentation")
	return coordinateFailure(e.command, expected)
}

func (e helpCommandDescription) requirement() evaluationField {
	field := descriptionField(e.description)
	name := evaluationText("description")
	return property(name, field)
}

func (e helpCommandDescription) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.command.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	command := r.value
	if command.Description == e.description {
		return provedResult
	}
	field := descriptionField(e.description)
	observedField := descriptionField(command.Description)
	name := evaluationText("description")
	return propertyMismatch(r.subject, name, field, observedField)
}

type helpCommandLifecycle struct {
	command   HelpPageCommandLocator
	lifecycle cli.LifecycleState
}

func (helpCommandLifecycle) helpPresentationExpectation() {}

func (e helpCommandLifecycle) invalid() (evaluationResult, bool) {
	expected := evaluationText("help command presentation")
	return coordinateFailure(e.command, expected)
}

func (e helpCommandLifecycle) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.command.resolve(page)
	command := r.value
	if r.status == resolutionFound && (command.LifecycleState == e.lifecycle) {
		return provedResult
	}

	name := evaluationText("lifecycle")
	wantText := fmt.Sprint(e.lifecycle)
	want := evaluationText(wantText)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seenText := fmt.Sprint(command.LifecycleState)
	seen := evaluationText(seenText)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpCommandHidden struct {
	command HelpPageCommandLocator
	boolean bool
}

func (helpCommandHidden) helpPresentationExpectation() {}

func (e helpCommandHidden) invalid() (evaluationResult, bool) {
	expected := evaluationText("help command behavior")
	return coordinateFailure(e.command, expected)
}

func (e helpCommandHidden) requirement() evaluationField {
	name := evaluationText("hidden")
	text := strconv.FormatBool(e.boolean)
	value := evaluationText(text)
	return property(name, value)
}

func (e helpCommandHidden) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.command.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	command := r.value
	if command.Hidden == e.boolean {
		return provedResult
	}
	name := evaluationText("hidden")
	want := evaluationBool(e.boolean)
	seen := evaluationBool(command.Hidden)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpCommandDefault struct {
	command HelpPageCommandLocator
	boolean bool
}

func (helpCommandDefault) helpPresentationExpectation() {}

func (e helpCommandDefault) invalid() (evaluationResult, bool) {
	expected := evaluationText("help command behavior")
	return coordinateFailure(e.command, expected)
}

func (e helpCommandDefault) requirement() evaluationField {
	name := evaluationText("default")
	text := strconv.FormatBool(e.boolean)
	value := evaluationText(text)
	return property(name, value)
}

func (e helpCommandDefault) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.command.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	command := r.value
	if command.Default == e.boolean {
		return provedResult
	}
	name := evaluationText("default")
	want := evaluationBool(e.boolean)
	seen := evaluationBool(command.Default)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpCommandRunnable struct {
	command HelpPageCommandLocator
	boolean bool
}

func (helpCommandRunnable) helpPresentationExpectation() {}

func (e helpCommandRunnable) invalid() (evaluationResult, bool) {
	expected := evaluationText("help command behavior")
	return coordinateFailure(e.command, expected)
}

func (e helpCommandRunnable) requirement() evaluationField {
	name := evaluationText("runnable")
	text := strconv.FormatBool(e.boolean)
	value := evaluationText(text)
	return property(name, value)
}

func (e helpCommandRunnable) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.command.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	command := r.value
	if command.Runnable == e.boolean {
		return provedResult
	}
	name := evaluationText("runnable")
	want := evaluationBool(e.boolean)
	seen := evaluationBool(command.Runnable)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpCommandHasSubcommands struct {
	command HelpPageCommandLocator
	boolean bool
}

func (helpCommandHasSubcommands) helpPresentationExpectation() {}

func (e helpCommandHasSubcommands) invalid() (evaluationResult, bool) {
	expected := evaluationText("help command behavior")
	return coordinateFailure(e.command, expected)
}

func (e helpCommandHasSubcommands) requirement() evaluationField {
	name := evaluationText("has-subcommands")
	text := strconv.FormatBool(e.boolean)
	value := evaluationText(text)
	return property(name, value)
}

func (e helpCommandHasSubcommands) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.command.resolve(page)
	if r.status != resolutionFound {
		expected := e.requirement()
		return r.failure(expected)
	}
	command := r.value
	if command.HasSubcommands == e.boolean {
		return provedResult
	}
	name := evaluationText("has-subcommands")
	want := evaluationBool(e.boolean)
	seen := evaluationBool(command.HasSubcommands)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpCommandGroupKind struct {
	group HelpPageCommandGroupLocator
	kind  cli.HelpGroupKind
}

func (helpCommandGroupKind) helpPresentationExpectation() {}

func (e helpCommandGroupKind) invalid() (evaluationResult, bool) {
	expected := evaluationText("help command-group property")
	return coordinateFailure(e.group, expected)
}

func (e helpCommandGroupKind) evaluateHelp(page cli.HelpPage) evaluationResult {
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

type helpCommandGroupTitle struct {
	group HelpPageCommandGroupLocator
	title string
}

func (helpCommandGroupTitle) helpPresentationExpectation() {}

func (e helpCommandGroupTitle) invalid() (evaluationResult, bool) {
	expected := evaluationText("help command-group property")
	return coordinateFailure(e.group, expected)
}

func (e helpCommandGroupTitle) evaluateHelp(page cli.HelpPage) evaluationResult {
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

type helpCommandGroupOrder struct {
	group HelpPageCommandGroupLocator
	order cli.HelpGroupOrder
}

func (helpCommandGroupOrder) helpPresentationExpectation() {}

func (e helpCommandGroupOrder) invalid() (evaluationResult, bool) {
	expected := evaluationText("help command-group property")
	return coordinateFailure(e.group, expected)
}

func (e helpCommandGroupOrder) evaluateHelp(page cli.HelpPage) evaluationResult {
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

type helpCommandGroupCount struct {
	group HelpPageCommandGroupLocator
	count int
}

func (helpCommandGroupCount) helpPresentationExpectation() {}

func (e helpCommandGroupCount) invalid() (evaluationResult, bool) {
	expected := evaluationText("help command-group property")
	return coordinateFailure(e.group, expected)
}

func (e helpCommandGroupCount) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.group.resolve(page)
	group := r.value
	if r.status == resolutionFound && (len(group.Commands) == e.count) {
		return provedResult
	}

	name := evaluationText("command-count")
	wantText := strconv.Itoa(e.count)
	want := evaluationText(wantText)
	if r.status != resolutionFound {
		requirement := property(name, want)
		return r.failure(requirement)
	}
	seenCount := len(group.Commands)
	seenText := strconv.Itoa(seenCount)
	seen := evaluationText(seenText)
	return propertyMismatch(r.subject, name, want, seen)
}

type helpCommandGroupExistence struct {
	group  HelpPageCommandGroupLocator
	exists bool
}

func (helpCommandGroupExistence) helpPresentationExpectation() {}

func (e helpCommandGroupExistence) invalid() (evaluationResult, bool) {
	expected := evaluationText("help command-group property")
	return coordinateFailure(e.group, expected)
}

func (e helpCommandGroupExistence) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.group.resolve(page)
	return helpExistence(r, e.exists)
}

// HelpPageCommandGroupLocator identifies one command group in the returned cli.HelpPage presentation artifact.
// Title selection requires an exact single match; index selection follows HelpPage.CommandGroups presentation order.
// The locator describes a expectation subject only and does not create a second command-group model.
// Its zero value is invalid.
type HelpPageCommandGroupLocator struct {
	_        [0]func()
	selector helpPresentationCoordinate
}

// HelpPageCommandLocator identifies one command row in the returned, locale-selected cli.HelpPage presentation artifact.
// HelpCommand searches exact names across rendered command groups, while group-scoped and index relations retain their
// presentation scope and order. Ambiguous name selection fails rather than choosing an arbitrary row.
// Its zero value is invalid.
type HelpPageCommandLocator struct {
	_        [0]func()
	group    *HelpPageCommandGroupLocator
	selector helpPresentationCoordinate
}

// HelpCommandGroup returns a command-group locator that selects an exact title match in HelpPage.CommandGroups.
func HelpCommandGroup(title string) HelpPageCommandGroupLocator {
	selector := helpTextCoordinate{
		text: title,
	}
	locator := HelpPageCommandGroupLocator{
		selector: selector,
	}
	return locator
}

// HelpCommandGroupAt returns a command-group locator for the group at index in HelpPage.CommandGroups presentation
// order.
func HelpCommandGroupAt(index int) HelpPageCommandGroupLocator {
	selector := helpIndexCoordinate{
		index: index,
	}
	locator := HelpPageCommandGroupLocator{
		selector: selector,
	}
	return locator
}

// HelpCommand returns a command locator that selects an exact name match across HelpPage command groups and rejects
// ambiguity.
func HelpCommand(name string) HelpPageCommandLocator {
	selector := helpTextCoordinate{
		text: name,
	}
	locator := HelpPageCommandLocator{
		selector: selector,
	}
	return locator
}

// Exists returns a Help presentation expectation that the located help command group resolves to exactly one row;
// ambiguous selectors do not count as existence.
func (l HelpPageCommandGroupLocator) Exists() HelpPresentationExpectation {
	expectation := helpCommandGroupExistence{
		group:  l,
		exists: true,
	}
	return expectation
}

// DoesNotExist returns a Help presentation expectation that the located help command group is absent; ambiguous or
// invalid selectors fail rather than checking absence.
func (l HelpPageCommandGroupLocator) DoesNotExist() HelpPresentationExpectation {
	expectation := helpCommandGroupExistence{
		group: l,
	}
	return expectation
}

// Kind returns a Help presentation expectation that the located help command group has Kind exactly equal to expected.
func (l HelpPageCommandGroupLocator) Kind(expected cli.HelpGroupKind) HelpPresentationExpectation {
	expectation := helpCommandGroupKind{
		group: l,
		kind:  expected,
	}
	return expectation
}

// Title returns a Help presentation expectation that the located help command group has Title exactly equal to
// expected.
func (l HelpPageCommandGroupLocator) Title(expected string) HelpPresentationExpectation {
	expectation := helpCommandGroupTitle{
		group: l,
		title: expected,
	}
	return expectation
}

// Order returns a Help presentation expectation that the located help command group has the requested public
// presentation Order.
func (l HelpPageCommandGroupLocator) Order(expected cli.HelpGroupOrder) HelpPresentationExpectation {
	expectation := helpCommandGroupOrder{
		group: l,
		order: expected,
	}
	return expectation
}

// Command returns a command locator scoped to this command group and requiring one exact command-name match within the
// group.
func (l HelpPageCommandGroupLocator) Command(name string) HelpPageCommandLocator {
	selector := helpTextCoordinate{
		text: name,
	}
	locator := HelpPageCommandLocator{
		group:    new(l),
		selector: selector,
	}
	return locator
}

// CommandAt returns a locator for the command at index in the located help command group's public presentation order.
func (l HelpPageCommandGroupLocator) CommandAt(index int) HelpPageCommandLocator {
	selector := helpIndexCoordinate{
		index: index,
	}
	locator := HelpPageCommandLocator{
		group:    new(l),
		selector: selector,
	}
	return locator
}

// CommandCount returns a Help presentation expectation that the located help command group has exactly the expected
// number of command rows.
func (l HelpPageCommandGroupLocator) CommandCount(expected int) HelpPresentationExpectation {
	expectation := helpCommandGroupCount{
		group: l,
		count: expected,
	}
	return expectation
}

func (l HelpPageCommandGroupLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectHelpCommandGroup, observationInvalidLocator)
	return label, detail
}

func (l HelpPageCommandGroupLocator) valid() bool {
	return helpCoordinateAuthored(l.selector)
}

// Exists returns a Help presentation expectation that the located help command row resolves to exactly one row;
// ambiguous selectors do not count as existence.
func (l HelpPageCommandLocator) Exists() HelpPresentationExpectation {
	expectation := helpCommandExistence{
		locator: l,
		exists:  true,
	}
	return expectation
}

// DoesNotExist returns a Help presentation expectation that the located help command row is absent; ambiguous or
// invalid selectors fail rather than checking absence.
func (l HelpPageCommandLocator) DoesNotExist() HelpPresentationExpectation {
	expectation := helpCommandExistence{
		locator: l,
		exists:  false,
	}
	return expectation
}

// Kind returns a Help presentation expectation that the located help command row has Kind exactly equal to expected.
func (l HelpPageCommandLocator) Kind(expected cli.HelpCommandKind) HelpPresentationExpectation {
	expectation := helpCommandKind{
		command: l,
		kind:    expected,
	}
	return expectation
}

// Origin returns a Help presentation expectation that the located help command row has DeclarationOrigin exactly equal
// to expected.
func (l HelpPageCommandLocator) Origin(expected cli.DeclarationOrigin) HelpPresentationExpectation {
	expectation := helpCommandOrigin{
		command: l,
		origin:  expected,
	}
	return expectation
}

// Name returns a Help presentation expectation that the located help command row has Name exactly equal to expected.
func (l HelpPageCommandLocator) Name(expected string) HelpPresentationExpectation {
	expectation := helpCommandName{
		command: l,
		text:    expected,
	}
	return expectation
}

// Description returns a Help presentation expectation that the located help command row has Description exactly equal
// to expected.
func (l HelpPageCommandLocator) Description(expected cli.Description) HelpPresentationExpectation {
	expectation := helpCommandDescription{
		command:     l,
		description: expected,
	}
	return expectation
}

// Hidden returns a Help presentation expectation that the located help command row is hidden (Hidden is true).
func (l HelpPageCommandLocator) Hidden() HelpPresentationExpectation {
	expectation := helpCommandHidden{
		command: l,
		boolean: true,
	}
	return expectation
}

// Visible returns a Help presentation expectation that the located help command row is visible (Hidden is false).
func (l HelpPageCommandLocator) Visible() HelpPresentationExpectation {
	expectation := helpCommandHidden{
		command: l,
		boolean: false,
	}
	return expectation
}

// Default returns a Help presentation expectation that the located help command row is marked default (Default is
// true).
func (l HelpPageCommandLocator) Default() HelpPresentationExpectation {
	expectation := helpCommandDefault{
		command: l,
		boolean: true,
	}
	return expectation
}

// NotDefault returns a Help presentation expectation that the located help command row is not marked default (Default
// is false).
func (l HelpPageCommandLocator) NotDefault() HelpPresentationExpectation {
	expectation := helpCommandDefault{
		command: l,
		boolean: false,
	}
	return expectation
}

// Runnable returns a Help presentation expectation that the located help command row is runnable in the Help
// presentation (Runnable is true).
func (l HelpPageCommandLocator) Runnable() HelpPresentationExpectation {
	expectation := helpCommandRunnable{
		command: l,
		boolean: true,
	}
	return expectation
}

// NotRunnable returns a Help presentation expectation that the located help command row is not runnable in the Help
// presentation (Runnable is false).
func (l HelpPageCommandLocator) NotRunnable() HelpPresentationExpectation {
	expectation := helpCommandRunnable{
		command: l,
		boolean: false,
	}
	return expectation
}

// HasSubcommands returns a Help presentation expectation that the located help command row reports subcommands
// (HasSubcommands is true).
func (l HelpPageCommandLocator) HasSubcommands() HelpPresentationExpectation {
	expectation := helpCommandHasSubcommands{
		command: l,
		boolean: true,
	}
	return expectation
}

// NoSubcommands returns a Help presentation expectation that the located help command row reports no subcommands
// (HasSubcommands is false).
func (l HelpPageCommandLocator) NoSubcommands() HelpPresentationExpectation {
	expectation := helpCommandHasSubcommands{
		command: l,
		boolean: false,
	}
	return expectation
}

// CommandEntryIdentityPresent returns a Help presentation expectation that the located command row carries a nonzero
// CommandEntry identity.
func (l HelpPageCommandLocator) CommandEntryIdentityPresent() HelpPresentationExpectation {
	expectation := helpCommandEntryPresent{
		command: l,
	}
	return expectation
}

// ActionEntryIdentityPresent returns a Help presentation expectation that the located help command row carries a
// nonzero ActionEntry identity.
func (l HelpPageCommandLocator) ActionEntryIdentityPresent() HelpPresentationExpectation {
	expectation := helpCommandActionEntryPresent{
		command: l,
	}
	return expectation
}

// ActionEntry returns a Help presentation expectation that the located help command row's ActionEntry identity equals
// expected.
// expected must already be rebound to an exact ActionEntry identity, for example with ResolveDeclaration; the expectation
// compares the real public identity relationship rather than a presentation spelling.
func (l HelpPageCommandLocator) ActionEntry(expected ActionEntryLocator) HelpPresentationExpectation {
	expectation := helpCommandActionEntry{
		command:     l,
		actionEntry: expected,
	}
	return expectation
}

// Lifecycle returns a Help presentation expectation that the located help command row has LifecycleState exactly equal
// to expected.
func (l HelpPageCommandLocator) Lifecycle(expected cli.LifecycleState) HelpPresentationExpectation {
	expectation := helpCommandLifecycle{
		command:   l,
		lifecycle: expected,
	}
	return expectation
}

func (l HelpPageCommandLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectCommand, observationInvalidLocator)
	return label, detail
}

func (l HelpPageCommandLocator) valid() bool {
	if l.group != nil && !l.group.valid() {
		return false
	}
	return helpCoordinateAuthored(l.selector)
}

type helpCommandExistence struct {
	locator HelpPageCommandLocator
	exists  bool
}

//nolint:dupl // Command and flag Help groups intentionally keep direct typed resolution instead of a callback-driven generic selector.
func (l HelpPageCommandGroupLocator) resolve(page cli.HelpPage) resolution[cli.HelpCommandGroup] {
	subject := l.label()
	r := resolution[cli.HelpCommandGroup]{
		subject: subject,
	}
	switch selector := l.selector.(type) {
	case helpIndexCoordinate:
		if selector.index >= len(page.CommandGroups) {
			r.status = resolutionAbsent
			r.detail = evaluationText("command group is absent")
			return r
		}
		r.value = page.CommandGroups[selector.index]
		r.status = resolutionFound
		return r
	case helpTextCoordinate:
		var first cli.HelpCommandGroup
		var count int
		for _, group := range page.CommandGroups {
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
			text := fmt.Sprintf("command-group title matches %d groups", count)
			r.detail = evaluationText(text)
			return r
		}
		r.status = resolutionAbsent
		r.detail = evaluationText("command group is absent")
		return r
	default:
		r.status = resolutionInvalid
		r.detail = evaluationText("command-group locator is invalid")
		return r
	}
}

func (l HelpPageCommandLocator) resolve(page cli.HelpPage) resolution[cli.HelpCommand] {
	subject := l.label()
	r := resolution[cli.HelpCommand]{
		subject: subject,
	}
	groups := page.CommandGroups
	if l.group != nil {
		groupResult := l.group.resolve(page)
		if groupResult.status != resolutionFound {
			return groupResult.project(cli.HelpCommand{}, subject)
		}
		group := groupResult.value
		groups = []cli.HelpCommandGroup{group}
	}
	switch selector := l.selector.(type) {
	case helpIndexCoordinate:
		if len(groups) != 1 {
			r.status = resolutionInvalid
			r.detail = evaluationText("command index requires one command group")
			return r
		}
		if selector.index >= len(groups[0].Commands) {
			r.status = resolutionAbsent
			r.detail = evaluationText("command row is absent")
			return r
		}
		r.value = groups[0].Commands[selector.index]
		r.status = resolutionFound
		return r
	case helpTextCoordinate:
		var first cli.HelpCommand
		var count int
		for _, group := range groups {
			for _, command := range group.Commands {
				if command.Name == selector.text {
					if count == 0 {
						first = command
					}
					count++
				}
			}
		}
		if count == 1 {
			r.value = first
			r.status = resolutionFound
			return r
		}
		if count > 1 {
			r.status = resolutionAmbiguous
			text := fmt.Sprintf("command name matches %d rows", count)
			r.detail = evaluationText(text)
			return r
		}
		r.status = resolutionAbsent
		r.detail = evaluationText("command row is absent")
		return r
	default:
		r.status = resolutionInvalid
		r.detail = evaluationText("command locator is invalid")
		return r
	}
}

func (l HelpPageCommandGroupLocator) label() evaluationField {
	return helpCoordinateLabel(evaluationText("help command group"), l.selector)
}

func (l HelpPageCommandLocator) label() evaluationField {
	label := helpCoordinateLabel(evaluationText("help command"), l.selector)
	if l.group != nil {
		group := l.group.label()
		return qualifySubject(group, label)
	}
	return label
}

func (helpCommandExistence) helpPresentationExpectation() {}

func (e helpCommandExistence) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.locator.resolve(page)
	return helpExistence(r, e.exists)
}

func (e helpCommandExistence) invalid() (evaluationResult, bool) {
	want := fmt.Sprintf("exists=%t", e.exists)
	expected := evaluationText(want)
	return coordinateFailure(e.locator, expected)
}
