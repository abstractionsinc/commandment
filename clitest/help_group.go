package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// HelpCommandGroupLocator identifies one static command help group in the owning
// command's public Schema or Reference metadata. Its zero value is invalid;
// obtain a value from CommandLocator.HelpCommandGroup or
// CommandLocator.HelpCommandGroupAt.
type HelpCommandGroupLocator struct {
	_     [0]func()
	group helpGroupLocator
}

// HelpFlagGroupLocator identifies one static flag help group in the owning
// command's public Schema or Reference metadata. Its zero value is invalid;
// obtain a value from CommandLocator.HelpFlagGroup or
// CommandLocator.HelpFlagGroupAt.
type HelpFlagGroupLocator struct {
	_     [0]func()
	group helpGroupLocator
}

// HelpCommandGroupEntry is the closed set of locators that may occupy one
// static command help group while preserving heterogeneous entry order.
type HelpCommandGroupEntry interface {
	helpCommandGroupEntry()
}

func (CommandEntryLocator) helpCommandGroupEntry() {}

func (CommandProviderLocator) helpCommandGroupEntry() {}

// HelpCommandGroup returns a locator for the unique command help group with title under the
// located command; duplicate titles remain ambiguous.
func (l CommandLocator) HelpCommandGroup(title string) HelpCommandGroupLocator {
	state := helpGroupLocator{
		command: l,
		coordinate: helpGroupByTitle{
			title: title,
		},
	}
	locator := HelpCommandGroupLocator{
		group: state,
	}
	return locator
}

// HelpCommandGroupAt returns a locator for the command help group at index in the located
// command's authoritative public help-group order.
func (l CommandLocator) HelpCommandGroupAt(index int) HelpCommandGroupLocator {
	state := helpGroupLocator{
		command: l,
		coordinate: helpGroupByIndex{
			index: index,
		},
	}
	locator := HelpCommandGroupLocator{
		group: state,
	}
	return locator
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

// Exists returns an expectation that checks the located command help group exists in the static
// public help metadata.
func (l HelpCommandGroupLocator) Exists() StaticDeclarationExpectation {
	expectation := staticCommandGroupExists{
		group:  l,
		exists: true,
	}
	return expectation
}

// DoesNotExist returns an expectation that checks no command help group matches this locator in
// the complete static public help metadata.
func (l HelpCommandGroupLocator) DoesNotExist() StaticDeclarationExpectation {
	expectation := staticCommandGroupExists{
		group:  l,
		exists: false,
	}
	return expectation
}

// Kind returns an expectation that checks the located command help group has the expected
// HelpGroupKind.
func (l HelpCommandGroupLocator) Kind(expected cli.HelpGroupKind) StaticDeclarationExpectation {
	expectation := staticCommandGroupKind{
		group: l,
		kind:  expected,
	}
	return expectation
}

// Title returns an expectation that checks the located command help group has exactly the expected
// public title.
func (l HelpCommandGroupLocator) Title(expected string) StaticDeclarationExpectation {
	expectation := staticCommandGroupTitle{
		group: l,
		title: expected,
	}
	return expectation
}

// Order returns an expectation that checks the located command help group has the expected public
// HelpGroupOrder metadata.
func (l HelpCommandGroupLocator) Order(expected cli.HelpGroupOrder) StaticDeclarationExpectation {
	expectation := staticCommandGroupOrder{
		group: l,
		order: expected,
	}
	return expectation
}

// Profile returns an expectation that checks the located command help group is related to the
// exact grammar profile identified by expected.
func (l HelpCommandGroupLocator) Profile(expected GrammarProfileLocator) StaticDeclarationExpectation {
	expectation := staticCommandGroupProfile{
		group:   l,
		profile: expected,
	}
	return expectation
}

// NoProfile returns an expectation that checks the located command help group has no
// grammar-profile relationship.
func (l HelpCommandGroupLocator) NoProfile() StaticDeclarationExpectation {
	expectation := staticCommandGroupNoProfile{
		group: l,
	}
	return expectation
}

// EntriesExactly returns an expectation that checks the command help group entries are exactly
// expected in authoritative public order.
func (l HelpCommandGroupLocator) EntriesExactly(expected ...HelpCommandGroupEntry) StaticDeclarationExpectation {
	entries := make([]helpGroupEntry, len(expected))
	for i, entry := range expected {
		entries[i] = retainHelpGroupEntry(entry)
	}
	expectation := staticCommandGroupEntries{
		group:   l,
		entries: entries,
	}
	return expectation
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

// A static Help command-group member is either an entry or a provider.
// The typed alternatives preserve the lazy locator without inactive slots.
type helpGroupEntry interface {
	schema(s *cli.Schema, profile cli.GrammarProfileID) resolution[cli.HelpCommandGroupEntrySchema]
	reference(ref cli.Reference, profile cli.GrammarProfileID) resolution[cli.HelpCommandGroupEntrySchema]
	invalid() (evaluationField, evaluationField)
}

type (
	helpGroupCommand  struct{ entry CommandEntryLocator }
	helpGroupProvider struct{ provider CommandProviderLocator }
)

func (c helpGroupCommand) invalid() (evaluationField, evaluationField) {
	if c.entry.valid() {
		return nil, nil
	}
	detail := observed(subjectCommandEntry, observationInvalidLocator)
	return evaluationText("help command-group entry"), detail
}

func (c helpGroupProvider) invalid() (evaluationField, evaluationField) {
	if c.provider.valid() {
		return nil, nil
	}
	detail := observed(subjectCommandProvider, observationInvalidLocator)
	return evaluationText("help command-group entry"), detail
}

func retainHelpGroupEntry(entry HelpCommandGroupEntry) helpGroupEntry {
	var member helpGroupEntry
	switch value := entry.(type) {
	case CommandEntryLocator:
		member = helpGroupCommand{
			entry: value,
		}
	case *CommandEntryLocator:
		if value == nil {
			panic("clitest: nil help command group entry locator")
		}
		member = helpGroupCommand{
			entry: *value,
		}
	case CommandProviderLocator:
		member = helpGroupProvider{
			provider: value,
		}
	case *CommandProviderLocator:
		if value == nil {
			panic("clitest: nil help command group provider locator")
		}
		member = helpGroupProvider{
			provider: *value,
		}
	default:
		message := fmt.Sprintf("clitest: unsupported help command group entry %T", entry)
		panic(message)
	}
	return member
}

func (l HelpCommandGroupLocator) schema(schema *cli.Schema) resolution[cli.HelpCommandGroupSchema] {
	if schema == nil {
		detail := observed(subjectHelpCommandGroup, observationInvalidLocator)
		r := resolution[cli.HelpCommandGroupSchema]{
			status:  resolutionInvalid,
			subject: subjectHelpCommandGroup,
			detail:  detail,
		}
		return r
	}
	command := l.group.command.schemaRecord(schema)
	if command.status != resolutionFound {
		subject := qualifySubject(command.subject, subjectHelpCommandGroup)
		return command.project(cli.HelpCommandGroupSchema{}, subject)
	}
	title := func(group cli.HelpCommandGroupSchema) string { return group.Title }
	return selectHelpGroup(l.group.coordinate, command.value.Help.CommandGroups, command.subject, subjectHelpCommandGroup, title)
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

func (l HelpCommandGroupLocator) reference(reference cli.Reference) resolution[cli.HelpCommandGroupSchema] {
	command := l.group.command.referenceRecord(reference)
	if command.status != resolutionFound {
		subject := qualifySubject(command.subject, subjectHelpCommandGroup)
		return command.project(cli.HelpCommandGroupSchema{}, subject)
	}
	title := func(group cli.HelpCommandGroupSchema) string { return group.Title }
	return selectHelpGroup(l.group.coordinate, command.value.Help.CommandGroups, command.subject, subjectHelpCommandGroup, title)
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

// A retained group member binds its exact identity to the group's profile.
// Its coordinate stays role-safe in an ordered membership witness.
func (c helpGroupCommand) schema(s *cli.Schema, profile cli.GrammarProfileID) resolution[cli.HelpCommandGroupEntrySchema] {
	label := c.entry.label()
	subject := relationCoordinate(label)
	id := c.entry.schemaID(s)
	member := cli.HelpCommandGroupEntrySchema{
		Kind:         cli.HelpCommandGroupEntryCommandEntry,
		Profile:      profile,
		CommandEntry: id.value,
	}
	return id.project(member, subject)
}

func (c helpGroupCommand) reference(ref cli.Reference, profile cli.GrammarProfileID) resolution[cli.HelpCommandGroupEntrySchema] {
	label := c.entry.label()
	subject := relationCoordinate(label)
	id := c.entry.referenceID(ref)
	member := cli.HelpCommandGroupEntrySchema{
		Kind:         cli.HelpCommandGroupEntryCommandEntry,
		Profile:      profile,
		CommandEntry: id.value,
	}
	return id.project(member, subject)
}

func (c helpGroupProvider) schema(s *cli.Schema, profile cli.GrammarProfileID) resolution[cli.HelpCommandGroupEntrySchema] {
	label := c.provider.label()
	subject := relationCoordinate(label)
	id := c.provider.schemaID(s)
	member := cli.HelpCommandGroupEntrySchema{
		Kind:     cli.HelpCommandGroupEntryCommandProvider,
		Profile:  profile,
		Provider: id.value,
	}
	return id.project(member, subject)
}

func (c helpGroupProvider) reference(ref cli.Reference, profile cli.GrammarProfileID) resolution[cli.HelpCommandGroupEntrySchema] {
	label := c.provider.label()
	subject := relationCoordinate(label)
	id := c.provider.referenceID(ref)
	member := cli.HelpCommandGroupEntrySchema{
		Kind:     cli.HelpCommandGroupEntryCommandProvider,
		Profile:  profile,
		Provider: id.value,
	}
	return id.project(member, subject)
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

type staticCommandGroupExists struct {
	group  HelpCommandGroupLocator
	exists bool
}

func (staticCommandGroupExists) schemaExpectation() {}
func (e staticCommandGroupExists) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.group.schema(schema)
	return staticGroupExistence(r, e.exists)
}

func (staticCommandGroupExists) referenceExpectation() {}
func (e staticCommandGroupExists) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.group.reference(reference)
	return staticGroupExistence(r, e.exists)
}

func (e staticCommandGroupExists) invalid() (evaluationResult, bool) {
	if !e.group.group.valid() {
		expected := existenceRequirement(e.exists)
		detail := observed(subjectHelpCommandGroup, observationInvalidLocator)
		outcome := disprovedResult(subjectHelpCommandGroup, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

type staticCommandGroupKind struct {
	group HelpCommandGroupLocator
	kind  cli.HelpGroupKind
}

func (staticCommandGroupKind) schemaExpectation() {}
func (e staticCommandGroupKind) evaluateSchema(schema *cli.Schema) evaluationResult {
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

func (staticCommandGroupKind) referenceExpectation() {}
func (e staticCommandGroupKind) evaluateReference(reference cli.Reference) evaluationResult {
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

func (e staticCommandGroupKind) invalid() (evaluationResult, bool) {
	if !e.group.group.valid() {
		expected := evaluationText("static help group proof")
		detail := observed(subjectHelpCommandGroup, observationInvalidLocator)
		outcome := disprovedResult(subjectHelpCommandGroup, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

type staticCommandGroupTitle struct {
	group HelpCommandGroupLocator
	title string
}

func (staticCommandGroupTitle) schemaExpectation() {}
func (e staticCommandGroupTitle) evaluateSchema(schema *cli.Schema) evaluationResult {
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

func (staticCommandGroupTitle) referenceExpectation() {}
func (e staticCommandGroupTitle) evaluateReference(reference cli.Reference) evaluationResult {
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

func (e staticCommandGroupTitle) invalid() (evaluationResult, bool) {
	if !e.group.group.valid() {
		expected := evaluationText("static help group proof")
		detail := observed(subjectHelpCommandGroup, observationInvalidLocator)
		outcome := disprovedResult(subjectHelpCommandGroup, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

type staticCommandGroupOrder struct {
	group HelpCommandGroupLocator
	order cli.HelpGroupOrder
}

func (staticCommandGroupOrder) schemaExpectation() {}
func (e staticCommandGroupOrder) evaluateSchema(schema *cli.Schema) evaluationResult {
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

func (staticCommandGroupOrder) referenceExpectation() {}
func (e staticCommandGroupOrder) evaluateReference(reference cli.Reference) evaluationResult {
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

func (e staticCommandGroupOrder) invalid() (evaluationResult, bool) {
	if !e.group.group.valid() {
		expected := evaluationText("static help group proof")
		detail := observed(subjectHelpCommandGroup, observationInvalidLocator)
		outcome := disprovedResult(subjectHelpCommandGroup, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

type staticCommandGroupProfile struct {
	group   HelpCommandGroupLocator
	profile GrammarProfileLocator
}

func (staticCommandGroupProfile) schemaExpectation() {}
func (e staticCommandGroupProfile) evaluateSchema(schema *cli.Schema) evaluationResult {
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

func (staticCommandGroupProfile) referenceExpectation() {}
func (e staticCommandGroupProfile) evaluateReference(reference cli.Reference) evaluationResult {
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

func (e staticCommandGroupProfile) invalid() (evaluationResult, bool) {
	if !e.group.group.valid() {
		expected := evaluationText("static help group proof")
		detail := observed(subjectHelpCommandGroup, observationInvalidLocator)
		outcome := disprovedResult(subjectHelpCommandGroup, expected, detail)
		return outcome, true
	}
	subject := evaluationText("help command-group profile")
	expected := evaluationText("valid grammar profile")
	missing := observed(subjectGrammarProfile, observationInvalidLocator)
	return operandFailure(subject, expected, missing, e.profile)
}

type staticCommandGroupNoProfile struct {
	group HelpCommandGroupLocator
}

func (staticCommandGroupNoProfile) schemaExpectation() {}
func (e staticCommandGroupNoProfile) evaluateSchema(schema *cli.Schema) evaluationResult {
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

func (staticCommandGroupNoProfile) referenceExpectation() {}
func (e staticCommandGroupNoProfile) evaluateReference(reference cli.Reference) evaluationResult {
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

func (e staticCommandGroupNoProfile) invalid() (evaluationResult, bool) {
	if !e.group.group.valid() {
		expected := evaluationText("static help group proof")
		detail := observed(subjectHelpCommandGroup, observationInvalidLocator)
		outcome := disprovedResult(subjectHelpCommandGroup, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

type staticCommandGroupEntries struct {
	group   HelpCommandGroupLocator
	entries []helpGroupEntry
}

func (staticCommandGroupEntries) schemaExpectation() {}
func (e staticCommandGroupEntries) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.group.schema(schema)
	if r.status != resolutionFound {
		name := evaluationText("entries")
		r.subject = qualifySubject(r.subject, name)
		expected := evaluationText("exact entries")
		return r.failure(expected)
	}
	resolve := func(entry helpGroupEntry) resolution[cli.HelpCommandGroupEntrySchema] {
		return entry.schema(schema, r.value.Profile)
	}
	c := compareOrder(r.value.Entries, e.entries, resolve)
	name := evaluationText("entries")
	subject := qualifySubject(r.subject, name)
	return c.result(subject, commandGroupEntriesLabel)
}

func (staticCommandGroupEntries) referenceExpectation() {}
func (e staticCommandGroupEntries) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.group.reference(reference)
	if r.status != resolutionFound {
		name := evaluationText("entries")
		r.subject = qualifySubject(r.subject, name)
		expected := evaluationText("exact entries")
		return r.failure(expected)
	}
	resolve := func(entry helpGroupEntry) resolution[cli.HelpCommandGroupEntrySchema] {
		return entry.reference(reference, r.value.Profile)
	}
	c := compareOrder(r.value.Entries, e.entries, resolve)
	name := evaluationText("entries")
	subject := qualifySubject(r.subject, name)
	return c.result(subject, commandGroupEntriesLabel)
}

func (e staticCommandGroupEntries) invalid() (evaluationResult, bool) {
	if !e.group.group.valid() {
		expected := evaluationText("static help group proof")
		detail := observed(subjectHelpCommandGroup, observationInvalidLocator)
		outcome := disprovedResult(subjectHelpCommandGroup, expected, detail)
		return outcome, true
	}
	subject := evaluationText("help command-group entry")
	expected := evaluationText("exact help command-group entries")
	missing := observed(subjectCommandEntry, observationInvalidLocator)
	return listFailure(subject, expected, missing, e.entries)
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
