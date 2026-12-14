package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// ActionEntryLocator identifies one action entry for clitest semantic expectation. Its
// zero value is invalid.
type ActionEntryLocator struct {
	_          [0]func()
	coordinate actionEntryCoordinate
}

// ActionEntriesLocator identifies the action-entry collection for one command and
// InvocationAction. Exact collection expectations use the authoritative Commandment order and require
// a complete relevant observation; the zero value is invalid.
type ActionEntriesLocator struct {
	_       [0]func()
	command CommandLocator
	action  cli.InvocationAction
}

// ActionEntryByID returns a locator for the action entry with the exact public ActionEntryID
// within the observation being evaluated.
func ActionEntryByID(id cli.ActionEntryID) ActionEntryLocator {
	state := &actionEntryByID{
		id: id,
	}
	locator := ActionEntryLocator{
		coordinate: state,
	}
	return locator
}

func (ActionEntryLocator) declarationIdentityLocator() {}

func (ActionEntryLocator) diagnosticSubject() {}

func (ActionEntryLocator) noticeSubject() {}

func (ActionEntryLocator) tokenOwner() {}

// Exists returns an expectation that checks the located action entry exists. Positive existence
// may be satisfied by truthful partial output when the subject is present.
func (l ActionEntryLocator) Exists() DeclarationExpectation {
	e := actionEntryExistence{
		entry:    l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located action entry does not exist; an
// incomplete observation cannot establish absence.
func (l ActionEntryLocator) DoesNotExist() DeclarationExpectation {
	e := actionEntryExistence{
		entry:    l,
		expected: false,
	}
	return e
}

// Kind returns an expectation that checks the located action entry has the expected public kind.
func (l ActionEntryLocator) Kind(v cli.ActionEntryKind) DeclarationExpectation {
	e := actionEntryKind{
		entry: l,
		kind:  v,
	}
	return e
}

// Hidden returns an expectation that checks the located action entry is marked hidden by the
// public Commandment observation.
func (l ActionEntryLocator) Hidden() DeclarationExpectation {
	e := actionEntryHidden{
		entry: l,
	}
	return e
}

// Lifecycle returns an expectation that checks the located action entry has the expected effective
// lifecycle state; this is distinct from release-lifecycle metadata.
func (l ActionEntryLocator) Lifecycle(v cli.LifecycleState) DeclarationExpectation {
	e := actionEntryLifecycle{
		entry: l,
		state: v,
	}
	return e
}

// ReplacedBy returns an expectation that checks the located action entry replacement points to the
// exact declaration identified by v, using public declaration identity rather than presentation
// text.
func (l ActionEntryLocator) ReplacedBy(v DeclarationIdentityLocator) DeclarationExpectation {
	value := actionEntryReplacement{
		entry:    l,
		expected: v,
	}
	return value
}

// Available returns an expectation that checks the located action entry is available in the
// applicable public observation.
func (l ActionEntryLocator) Available() EffectiveDeclarationExpectation {
	e := actionEntryAvailability{
		entry:     l,
		available: true,
	}
	return e
}

// Unavailable returns an expectation that checks the located action entry is unavailable in the
// applicable public observation.
func (l ActionEntryLocator) Unavailable() EffectiveDeclarationExpectation {
	e := actionEntryAvailability{
		entry:     l,
		available: false,
	}
	return e
}

// Visible returns an expectation that checks the located action entry is visible in the applicable
// public observation.
func (l ActionEntryLocator) Visible() EffectiveDeclarationExpectation {
	e := actionEntryVisibility{
		entry:   l,
		visible: true,
	}
	return e
}

// NotVisible returns an expectation that checks the located action entry is not visible in the
// applicable public observation.
func (l ActionEntryLocator) NotVisible() EffectiveDeclarationExpectation {
	e := actionEntryVisibility{
		entry:   l,
		visible: false,
	}
	return e
}

// Placement returns a reusable declaration expectation that checks the public placement exposed
// by the located action entry.
func (l ActionEntryLocator) Placement(expected cli.FlagPlacement) DeclarationExpectation {
	expectation := actionEntryPlacement{
		locator:  l,
		expected: expected,
	}
	return expectation
}

// HasSourceShortDescription returns a Schema expectation that checks the action entry's source
// short description is present in the static Schema observation.
func (l ActionEntryLocator) HasSourceShortDescription() SchemaExpectation {
	expectation := actionEntryShortDescription{
		entry: l,
	}
	return expectation
}

// SourceDescription returns a Schema expectation that checks the action entry's exact source
// Description in the static Schema observation.
func (l ActionEntryLocator) SourceDescription(expected cli.Description) SchemaExpectation {
	expectation := actionEntrySourceDescription{
		locator:  l,
		expected: expected,
	}
	return expectation
}

// Origin returns an expectation that checks the located action entry has the framework-established
// DeclarationOrigin expected.
func (l ActionEntryLocator) Origin(expected cli.DeclarationOrigin) DeclarationExpectation {
	e := actionEntryOrigin{
		entry:  l,
		origin: expected,
	}
	return e
}

// ReleaseLifecycle returns an expectation that checks the located action entry has the exact
// public release-lifecycle metadata expected.
func (l ActionEntryLocator) ReleaseLifecycle(expected cli.ReleaseLifecycle) DeclarationExpectation {
	e := actionEntryRelease{
		entry:   l,
		release: expected,
	}
	return e
}

// NotReplaced returns an expectation that checks the located action entry has no public
// declaration-replacement relationship. Incomplete observation cannot manufacture replacement
// absence.
func (l ActionEntryLocator) NotReplaced() DeclarationExpectation {
	e := actionEntryNoReplacement{
		entry: l,
	}
	return e
}

// ReplacementPresentation returns an expectation that checks the located action entry replacement
// carries the expected public presentation text.
func (l ActionEntryLocator) ReplacementPresentation(expected string) DeclarationExpectation {
	e := actionEntryReplacementPresentation{
		entry:        l,
		presentation: expected,
	}
	return e
}

// ReplacementTargetDeprecatedDuringMigration returns an expectation that checks the located action
// entry replacement carries the expected migration-deprecation marker.
func (l ActionEntryLocator) ReplacementTargetDeprecatedDuringMigration(expected bool) DeclarationExpectation {
	e := actionEntryMigration{
		entry:      l,
		deprecated: expected,
	}
	return e
}

// ActionEntryAt returns a locator for the action entry at index in the located command's
// authoritative public action-entry order.
func (l CommandLocator) ActionEntryAt(index int) ActionEntryLocator {
	state := &actionEntryInCommand{
		command: l,
		index:   index,
	}
	result := ActionEntryLocator{
		coordinate: state,
	}
	return result
}

// ActionEntriesExactly returns an expectation that checks the located command's action entries are
// exactly the supplied locators in authoritative public order. Exactness is not inferred from an
// incomplete observation.
func (l CommandLocator) ActionEntriesExactly(values ...ActionEntryLocator) DeclarationExpectation {
	states := slices.Clone(values)
	expectation := commandActionEntries{
		command: l,
		items:   states,
	}
	return expectation
}

// Long returns an ActionEntryLocator for the entry whose public long-form coordinate matches
// expected. Ambiguous coordinates fail expectation resolution; no first match is selected.
//
//nolint:modernize // explicit embedded keyed literal is required by Go 1.27.1; eliminating its type does not compile.
func (l ActionEntriesLocator) Long(expected string) ActionEntryLocator {
	state := &actionEntryByLong{
		actionEntryScope: actionEntryScope{
			command: l.command,
			action:  l.action,
		},
		text: expected,
	}
	result := ActionEntryLocator{
		coordinate: state,
	}
	return result
}

// Short returns an ActionEntryLocator for the entry whose public short-form coordinate matches
// expected. Ambiguous coordinates fail expectation resolution; no first match is selected.
//
//nolint:modernize // explicit embedded keyed literal is required by Go 1.27.1; eliminating its type does not compile.
func (l ActionEntriesLocator) Short(expected rune) ActionEntryLocator {
	state := &actionEntryByShort{
		actionEntryScope: actionEntryScope{
			command: l.command,
			action:  l.action,
		},
		short: expected,
	}
	result := ActionEntryLocator{
		coordinate: state,
	}
	return result
}

// Literal returns an ActionEntryLocator for the entry whose public literal coordinate matches
// expected. Ambiguous coordinates fail expectation resolution; no first match is selected.
//
//nolint:modernize // explicit embedded keyed literal is required by Go 1.27.1; eliminating its type does not compile.
func (l ActionEntriesLocator) Literal(expected string) ActionEntryLocator {
	state := &actionEntryByLiteral{
		actionEntryScope: actionEntryScope{
			command: l.command,
			action:  l.action,
		},
		text: expected,
	}
	result := ActionEntryLocator{
		coordinate: state,
	}
	return result
}

// Command returns an ActionEntryLocator for the command entry whose public command-name
// coordinate matches name. Ambiguous coordinates fail expectation resolution; no first match is
// selected.
//
//nolint:modernize // explicit embedded keyed literal is required by Go 1.27.1; eliminating its type does not compile.
func (l ActionEntriesLocator) Command(name string) ActionEntryLocator {
	state := &actionEntryByCommand{
		actionEntryScope: actionEntryScope{
			command: l.command,
			action:  l.action,
		},
		text: name,
	}
	result := ActionEntryLocator{
		coordinate: state,
	}
	return result
}

// Exactly returns a reusable declaration expectation that checks complete action-entry
// membership and authoritative Commandment order. Exactness is not provable from an incomplete
// relevant observation.
func (l ActionEntriesLocator) Exactly(entries ...ActionEntryLocator) DeclarationExpectation {
	expected := slices.Clone(entries)
	expectation := actionEntriesExact{
		scope:   l,
		entries: expected,
	}
	return expectation
}

type commandActionEntries struct {
	command CommandLocator
	items   []ActionEntryLocator
}

type actionEntryCoordinate interface {
	actionEntryCoordinate()
}

type actionEntryByID struct{ id cli.ActionEntryID }

func (*actionEntryByID) actionEntryCoordinate() {}

type actionEntryInCommand struct {
	command CommandLocator
	index   int
}

func (*actionEntryInCommand) actionEntryCoordinate() {}

type actionEntryScope struct {
	command CommandLocator
	action  cli.InvocationAction
}

type actionEntryByLong struct {
	actionEntryScope

	text string
}

func (*actionEntryByLong) actionEntryCoordinate() {}

type actionEntryByShort struct {
	actionEntryScope

	short rune
}

func (*actionEntryByShort) actionEntryCoordinate() {}

type actionEntryByLiteral struct {
	actionEntryScope

	text string
}

func (*actionEntryByLiteral) actionEntryCoordinate() {}

type actionEntryByCommand struct {
	actionEntryScope

	text string
}

func (*actionEntryByCommand) actionEntryCoordinate() {}

// An exact ID and a scoped coordinate are disjoint; only the latter needs a
// command parent, resolved against the same artifact as the entry.
func (l ActionEntryLocator) parent() CommandLocator {
	switch state := l.coordinate.(type) {
	case *actionEntryInCommand:
		return state.command
	case *actionEntryByLong:
		return state.command
	case *actionEntryByShort:
		return state.command
	case *actionEntryByLiteral:
		return state.command
	case *actionEntryByCommand:
		return state.command
	default:
		return CommandLocator{}
	}
}

func (l ActionEntryLocator) valid() bool {
	if exact, ok := l.coordinate.(*actionEntryByID); ok {
		return exact.id != 0
	}
	if indexed, ok := l.coordinate.(*actionEntryInCommand); ok && indexed.index < 0 {
		return false
	}
	parent := l.parent()
	return parent.valid()
}

func (l ActionEntryLocator) exactID() (cli.ActionEntryID, bool) {
	bound, exact := l.coordinate.(*actionEntryByID)
	if !exact {
		return 0, false
	}
	return bound.id, true
}

type actionEntryKind struct {
	entry ActionEntryLocator
	kind  cli.ActionEntryKind
}

type actionEntryHidden struct {
	entry ActionEntryLocator
}

type actionEntryLifecycle struct {
	entry ActionEntryLocator
	state cli.LifecycleState
}

func (actionEntryKind) schemaExpectation() {}

func (e actionEntryKind) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.entry.schema(s)
	value := r.project(r.value.Kind, r.subject)
	return compareEnum(value, "kind", e.kind)
}

func (actionEntryKind) referenceExpectation() {}

func (e actionEntryKind) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.reference(ref)
	value := r.project(r.value.Kind, r.subject)
	return compareEnum(value, "kind", e.kind)
}

func (actionEntryKind) inspectionExpectation() {}

func (e actionEntryKind) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspection(i)
	value := r.project(r.value.Kind, r.subject)
	return compareEnum(value, "kind", e.kind)
}

func (actionEntryKind) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (actionEntryHidden) schemaExpectation() {}

func (e actionEntryHidden) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.entry.schema(s)
	expected := evaluationText("hidden")
	actual := r.value.Hidden
	return r.boolValue(expected, true, actual)
}

func (actionEntryHidden) referenceExpectation() {}

func (e actionEntryHidden) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.reference(ref)
	expected := evaluationText("hidden")
	actual := r.value.Hidden
	return r.boolValue(expected, true, actual)
}

func (actionEntryHidden) inspectionExpectation() {}

func (e actionEntryHidden) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspection(i)
	expected := evaluationText("hidden")
	actual := r.value.Hidden
	return r.boolValue(expected, true, actual)
}

func (actionEntryHidden) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (actionEntryLifecycle) schemaExpectation() {}

func (e actionEntryLifecycle) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.entry.schema(s)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.state)
}

func (actionEntryLifecycle) referenceExpectation() {}

func (e actionEntryLifecycle) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.reference(ref)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.state)
}

func (actionEntryLifecycle) inspectionExpectation() {}

func (e actionEntryLifecycle) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspection(i)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.state)
}

func (actionEntryLifecycle) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

type actionEntryAvailability struct {
	entry     ActionEntryLocator
	available bool
}

func (actionEntryAvailability) referenceExpectation() {}

func (e actionEntryAvailability) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.referenceRecord(ref)
	actual := r.value.Available
	return r.boolean("available", e.available, actual)
}

func (actionEntryAvailability) inspectionExpectation() {}

func (e actionEntryAvailability) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspectionRecord(i)
	actual := r.value.Available
	return r.boolean("available", e.available, actual)
}

func (e actionEntryAvailability) invalid() (evaluationResult, bool) {
	requirement := booleanField("available", e.available)
	return coordinateFailure(e.entry, requirement)
}

type actionEntryVisibility struct {
	entry   ActionEntryLocator
	visible bool
}

func (actionEntryVisibility) referenceExpectation() {}

func (e actionEntryVisibility) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.referenceRecord(ref)
	actual := r.value.Visible
	return r.boolean("visible", e.visible, actual)
}

func (actionEntryVisibility) inspectionExpectation() {}

func (e actionEntryVisibility) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspectionRecord(i)
	actual := r.value.Visible
	return r.boolean("visible", e.visible, actual)
}

func (e actionEntryVisibility) invalid() (evaluationResult, bool) {
	requirement := booleanField("visible", e.visible)
	return coordinateFailure(e.entry, requirement)
}

type actionEntriesExact struct {
	scope   ActionEntriesLocator
	entries []ActionEntryLocator
}

type actionEntryPlacement struct {
	locator  ActionEntryLocator
	expected cli.FlagPlacement
}

type actionEntryShortDescription struct{ entry ActionEntryLocator }

type actionEntrySourceDescription struct {
	locator  ActionEntryLocator
	expected cli.Description
}

type actionEntryReplacement struct {
	entry    ActionEntryLocator
	expected DeclarationIdentityLocator
}

func (l ActionEntryLocator) label() evaluationField {
	if l.coordinate == nil {
		return subjectActionEntry
	}
	switch state := l.coordinate.(type) {
	case *actionEntryByID:
		field := locatorIDField{
			noun:   subjectActionEntry,
			prefix: "action entry id",
			value:  uint64(state.id),
		}
		return field
	case *actionEntryInCommand:
		command := state.command.label()
		text := fmt.Sprintf("action entry %d", state.index)
		entry := evaluationText(text)
		return qualifySubject(command, entry)
	case *actionEntryByLong:
		command := state.command.label()
		text := fmt.Sprintf("action %v", state.action)
		action := evaluationText(text)
		name := evaluationText("--")
		entry := subjectNamed(name, state.text)
		qualified := qualifySubject(action, entry)
		return qualifySubject(command, qualified)
	case *actionEntryByShort:
		command := state.command.label()
		text := fmt.Sprintf("action %v -%c", state.action, state.short)
		entry := evaluationText(text)
		return qualifySubject(command, entry)
	case *actionEntryByLiteral:
		command := state.command.label()
		text := fmt.Sprintf("action %v", state.action)
		action := evaluationText(text)
		name := evaluationText("literal")
		entry := subjectNamed(name, state.text)
		qualified := qualifySubject(action, entry)
		return qualifySubject(command, qualified)
	case *actionEntryByCommand:
		command := state.command.label()
		text := fmt.Sprintf("action %v", state.action)
		action := evaluationText(text)
		name := evaluationText("command")
		entry := subjectNamed(name, state.text)
		qualified := qualifySubject(action, entry)
		return qualifySubject(command, qualified)
	default:
		return subjectActionEntry
	}
}

//nolint:dupl // Same typed predicate over three independently owned public artifact types; a generic transport layer would erase artifact roles.
func (l ActionEntryLocator) matchesSchema(entry cli.ActionEntrySchema) bool {
	switch state := l.coordinate.(type) {
	case *actionEntryByLong:
		if entry.Action != state.action {
			return false
		}
		if entry.Kind != cli.ActionEntryFlag {
			return false
		}
		matches := entry.Long == state.text && entry.Short == 0 && entry.Literal == ""
		return matches
	case *actionEntryByShort:
		if entry.Action != state.action {
			return false
		}
		if entry.Kind != cli.ActionEntryFlag {
			return false
		}
		matches := entry.Short == state.short && entry.Long == "" && entry.Literal == ""
		return matches
	case *actionEntryByLiteral:
		if entry.Action != state.action {
			return false
		}
		if entry.Kind != cli.ActionEntryFlag {
			return false
		}
		matches := entry.Literal == state.text && entry.Long == "" && entry.Short == 0
		return matches
	case *actionEntryByCommand:
		if entry.Action != state.action {
			return false
		}
		if entry.Kind != cli.ActionEntryCommand {
			return false
		}
		matches := entry.Name == state.text
		return matches
	default:
		return false
	}
}

//nolint:dupl // Same typed predicate over three independently owned public artifact types; a generic transport layer would erase artifact roles.
func (l ActionEntryLocator) matchesReference(entry cli.ActionEntryReference) bool {
	switch state := l.coordinate.(type) {
	case *actionEntryByLong:
		if entry.Action != state.action {
			return false
		}
		if entry.Kind != cli.ActionEntryFlag {
			return false
		}
		matches := entry.Long == state.text && entry.Short == 0 && entry.Literal == ""
		return matches
	case *actionEntryByShort:
		if entry.Action != state.action {
			return false
		}
		if entry.Kind != cli.ActionEntryFlag {
			return false
		}
		matches := entry.Short == state.short && entry.Long == "" && entry.Literal == ""
		return matches
	case *actionEntryByLiteral:
		if entry.Action != state.action {
			return false
		}
		if entry.Kind != cli.ActionEntryFlag {
			return false
		}
		matches := entry.Literal == state.text && entry.Long == "" && entry.Short == 0
		return matches
	case *actionEntryByCommand:
		if entry.Action != state.action {
			return false
		}
		if entry.Kind != cli.ActionEntryCommand {
			return false
		}
		matches := entry.Name == state.text
		return matches
	default:
		return false
	}
}

//nolint:dupl // Same typed predicate over three independently owned public artifact types; a generic transport layer would erase artifact roles.
func (l ActionEntryLocator) matchesInspection(entry cli.ActionEntryInspection) bool {
	switch state := l.coordinate.(type) {
	case *actionEntryByLong:
		if entry.Action != state.action {
			return false
		}
		if entry.Kind != cli.ActionEntryFlag {
			return false
		}
		matches := entry.Long == state.text && entry.Short == 0 && entry.Literal == ""
		return matches
	case *actionEntryByShort:
		if entry.Action != state.action {
			return false
		}
		if entry.Kind != cli.ActionEntryFlag {
			return false
		}
		matches := entry.Short == state.short && entry.Long == "" && entry.Literal == ""
		return matches
	case *actionEntryByLiteral:
		if entry.Action != state.action {
			return false
		}
		if entry.Kind != cli.ActionEntryFlag {
			return false
		}
		matches := entry.Literal == state.text && entry.Long == "" && entry.Short == 0
		return matches
	case *actionEntryByCommand:
		if entry.Action != state.action {
			return false
		}
		if entry.Kind != cli.ActionEntryCommand {
			return false
		}
		matches := entry.Name == state.text
		return matches
	default:
		return false
	}
}

func (l ActionEntryLocator) schema(schema *cli.Schema) resolution[cli.ActionEntrySchema] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.ActionEntrySchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.schemaRecord(schema)
}

func (l ActionEntryLocator) schemaRecord(schema *cli.Schema) resolution[cli.ActionEntrySchema] {
	label := l.label()
	if schema == nil {
		detail := observed(subjectActionEntry, observationInvalidLocator)
		r := resolution[cli.ActionEntrySchema]{
			subject: label,
			detail:  detail,
		}
		return r
	}
	if exact, ok := l.coordinate.(*actionEntryByID); ok {
		return declaredRecord(schema.ActionEntries, exact.id, label, subjectActionEntry)
	}
	parentLocator := l.parent()
	parent := parentLocator.schemaRecord(schema)
	if parent.status != resolutionFound {
		return parent.project(cli.ActionEntrySchema{}, label)
	}
	const complete = true
	selected := l.selectEntry(parent.value.ActionEntries, schema.ActionEntries, l.matchesSchema, complete)
	missing := evaluationText("action-entry relationship points to missing detail")
	return relatedRecord(schema.ActionEntries, selected, missing)
}

func (l ActionEntryLocator) reference(reference cli.Reference) resolution[cli.ActionEntryReference] {
	if invalidSubject, invalidDetail := l.invalid(); invalidDetail != nil {
		r := resolution[cli.ActionEntryReference]{
			status:  resolutionInvalid,
			subject: invalidSubject,
			detail:  invalidDetail,
		}
		return r
	}
	return l.referenceRecord(reference)
}

func (l ActionEntryLocator) referenceRecord(reference cli.Reference) resolution[cli.ActionEntryReference] {
	label := l.label()
	if exact, ok := l.coordinate.(*actionEntryByID); ok {
		return declaredRecord(reference.ActionEntries, exact.id, label, subjectActionEntry)
	}
	parentLocator := l.parent()
	parent := parentLocator.referenceRecord(reference)
	if parent.status != resolutionFound {
		return parent.project(cli.ActionEntryReference{}, label)
	}
	const complete = true
	selected := l.selectEntry(parent.value.ActionEntries, reference.ActionEntries, l.matchesReference, complete)
	missing := evaluationText("action-entry relationship points to missing detail")
	return relatedRecord(reference.ActionEntries, selected, missing)
}

func (l ActionEntryLocator) inspection(inspection cli.Inspection) resolution[cli.ActionEntryInspection] {
	if invalidSubject, invalidDetail := l.invalid(); invalidDetail != nil {
		r := resolution[cli.ActionEntryInspection]{
			status:  resolutionInvalid,
			subject: invalidSubject,
			detail:  invalidDetail,
		}
		return r
	}
	return l.inspectionRecord(inspection)
}

func (l ActionEntryLocator) inspectionRecord(inspection cli.Inspection) resolution[cli.ActionEntryInspection] {
	var r resolution[cli.ActionEntryInspection]
	label := l.label()
	if exact, ok := l.coordinate.(*actionEntryByID); ok {
		entry, ok := inspection.ActionEntries[exact.id]
		if ok {
			r = resolution[cli.ActionEntryInspection]{
				status:  resolutionFound,
				value:   entry,
				subject: label,
			}
			return r
		}
		if detail := catalogGap(inspection); detail != nil {
			r = resolution[cli.ActionEntryInspection]{
				status:  resolutionNotProvable,
				subject: label,
				detail:  detail,
			}
			return r
		}
		reason := observed(subjectActionEntry, observationAbsent)
		r = resolution[cli.ActionEntryInspection]{
			status:  resolutionAbsent,
			subject: label,
			detail:  reason,
		}
		return r
	}
	parentLocator := l.parent()
	parent := parentLocator.inspectionRecord(inspection)
	if parent.status != resolutionFound {
		r = resolution[cli.ActionEntryInspection]{
			status:  parent.status,
			subject: label,
			detail:  parent.detail,
		}
		return r
	}
	complete := bodyRetained(parent.value.ID, inspection)
	selected := l.selectEntry(parent.value.ActionEntries, inspection.ActionEntries, l.matchesInspection, complete)
	missing := evaluationText("action-entry relationship points to missing detail")
	return relatedRecord(inspection.ActionEntries, selected, missing)
}

func (l ActionEntryLocator) selectEntry[R any](ids []cli.ActionEntryID, entries map[cli.ActionEntryID]R, matches func(R) bool, complete bool) resolution[cli.ActionEntryID] {
	subject := l.label()
	incomplete := evaluationText("action-entry lookup domain is incomplete")
	if indexed, ok := l.coordinate.(*actionEntryInCommand); ok {
		incomplete := evaluationText("command namespace is incomplete")
		var gap evaluationField
		if !complete {
			gap = incomplete
		}
		return ordinal(ids, indexed.index, subject, subjectActionEntry, gap)
	}
	var first cli.ActionEntryID
	var count int
	var missingDetail bool
	for _, id := range ids {
		entry, ok := entries[id]
		if !ok {
			missingDetail = true
			continue
		}
		if matches(entry) {
			if count == 0 {
				first = id
			}
			count++
		}
	}
	ambiguous := cardinalityField{
		name:  actionEntryAmbiguityDetail,
		count: count,
	}
	closed := complete && !missingDetail
	absent := observed(subjectActionEntry, observationAbsent)
	var gap evaluationField
	if !closed {
		gap = incomplete
	}
	return retainedMatch(first, count, subject, absent, gap, ambiguous)
}

func (l ActionEntriesLocator) schemaIDs(schema *cli.Schema) resolution[[]cli.ActionEntryID] {
	subject := l.label()
	resolved := l.command.schemaRecord(schema)
	if resolved.status != resolutionFound {
		return resolved.project[[]cli.ActionEntryID](nil, subject)
	}
	command := resolved.value
	var ids []cli.ActionEntryID
	for _, id := range command.ActionEntries {
		entry, ok := schema.ActionEntries[id]
		if !ok {
			r := resolution[[]cli.ActionEntryID]{
				status:  resolutionNotProvable,
				subject: subject,
				detail:  evaluationText("command action-entry relationship points to missing detail"),
			}
			return r
		}
		if entry.Action == l.action {
			ids = append(ids, id)
		}
	}
	r := resolution[[]cli.ActionEntryID]{
		value:   ids,
		status:  resolutionFound,
		subject: subject,
	}
	return r
}

func (l ActionEntriesLocator) referenceIDs(reference cli.Reference) resolution[[]cli.ActionEntryID] {
	subject := l.label()
	resolved := l.command.referenceRecord(reference)
	if resolved.status != resolutionFound {
		return resolved.project[[]cli.ActionEntryID](nil, subject)
	}
	command := resolved.value
	var ids []cli.ActionEntryID
	for _, id := range command.ActionEntries {
		entry, ok := reference.ActionEntries[id]
		if !ok {
			r := resolution[[]cli.ActionEntryID]{
				status:  resolutionNotProvable,
				subject: subject,
				detail:  evaluationText("command action-entry relationship points to missing detail"),
			}
			return r
		}
		if entry.Action == l.action {
			ids = append(ids, id)
		}
	}
	r := resolution[[]cli.ActionEntryID]{
		value:   ids,
		status:  resolutionFound,
		subject: subject,
	}
	return r
}

func (l ActionEntriesLocator) inspectionIDs(inspection cli.Inspection) resolution[[]cli.ActionEntryID] {
	subject := l.label()
	resolved := l.command.inspectionRecord(inspection)
	if resolved.status != resolutionFound {
		return resolved.project[[]cli.ActionEntryID](nil, subject)
	}
	command := resolved.value
	if !bodyRetained(command.ID, inspection) {
		r := resolution[[]cli.ActionEntryID]{
			status:  resolutionNotProvable,
			subject: subject,
			detail:  evaluationText("command is not an effective owner of the action-entry collection"),
		}
		return r
	}
	var ids []cli.ActionEntryID
	for _, id := range command.ActionEntries {
		entry, ok := inspection.ActionEntries[id]
		if !ok {
			r := resolution[[]cli.ActionEntryID]{
				status:  resolutionNotProvable,
				subject: subject,
				detail:  evaluationText("command action-entry relationship points to missing detail"),
			}
			return r
		}
		if entry.Action == l.action {
			ids = append(ids, id)
		}
	}
	r := resolution[[]cli.ActionEntryID]{
		value:   ids,
		status:  resolutionFound,
		subject: subject,
	}
	return r
}

func (commandActionEntries) schemaExpectation() {}

func (commandActionEntries) referenceExpectation() {}

func (commandActionEntries) inspectionExpectation() {}

func (e commandActionEntries) evaluateSchema(schema *cli.Schema) evaluationResult {
	command := e.command.schemaRecord(schema)
	if command.status != resolutionFound {
		expected := evaluationText("action entries exactly")
		return command.failure(expected)
	}
	name := evaluationText("action entries")
	label := qualifySubject(command.subject, name)
	resolve := func(locator ActionEntryLocator) resolution[cli.ActionEntryID] {
		r := locator.schemaRecord(schema)
		return r.identity(r.value.ID)
	}
	return proveRetainedOrder(label, "action entries", command.value.ActionEntries, schema.ActionEntries, e.items, resolve)
}

func (e commandActionEntries) evaluateReference(reference cli.Reference) evaluationResult {
	command := e.command.referenceRecord(reference)
	if command.status != resolutionFound {
		expected := evaluationText("action entries exactly")
		return command.failure(expected)
	}
	name := evaluationText("action entries")
	label := qualifySubject(command.subject, name)
	resolve := func(locator ActionEntryLocator) resolution[cli.ActionEntryID] {
		r := locator.referenceRecord(reference)
		return r.identity(r.value.ID)
	}
	return proveRetainedOrder(label, "action entries", command.value.ActionEntries, reference.ActionEntries, e.items, resolve)
}

func (e commandActionEntries) evaluateInspection(inspection cli.Inspection) evaluationResult {
	c := e.command.localCollection(inspection, "action entries")
	if failure, failed := c.failure(); failed {
		return failure
	}
	resolve := func(locator ActionEntryLocator) resolution[cli.ActionEntryID] {
		r := locator.inspectionRecord(inspection)
		return r.identity(r.value.ID)
	}
	subject := c.subject()
	return proveRetainedOrder(subject, c.name, c.command.value.ActionEntries, inspection.ActionEntries, e.items, resolve)
}

func (e commandActionEntries) invalid() (evaluationResult, bool) {
	return e.command.collectionFailure("action entries", subjectActionEntry, e.items)
}

func (actionEntriesExact) schemaExpectation() {}

func (actionEntriesExact) referenceExpectation() {}

func (actionEntriesExact) inspectionExpectation() {}

func (e actionEntriesExact) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.scope.schemaIDs(schema)
	if r.status != resolutionFound {
		expected := evaluationText("exact action-entry sequence")
		return r.declarationFailure(expected)
	}
	resolve := func(locator ActionEntryLocator) resolution[cli.ActionEntryID] {
		r := locator.schemaRecord(schema)
		return r.identity(r.value.ID)
	}
	comparison := compareOrder(r.value, e.entries, resolve)
	return comparison.result(r.subject, "action entries")
}

func (e actionEntriesExact) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.scope.referenceIDs(reference)
	if r.status != resolutionFound {
		expected := evaluationText("exact action-entry sequence")
		return r.declarationFailure(expected)
	}
	resolve := func(locator ActionEntryLocator) resolution[cli.ActionEntryID] {
		r := locator.referenceRecord(reference)
		return r.identity(r.value.ID)
	}
	comparison := compareOrder(r.value, e.entries, resolve)
	return comparison.result(r.subject, "action entries")
}

func (e actionEntriesExact) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.scope.inspectionIDs(inspection)
	if r.status != resolutionFound {
		expected := evaluationText("exact action-entry sequence")
		return r.declarationFailure(expected)
	}
	resolve := func(locator ActionEntryLocator) resolution[cli.ActionEntryID] {
		r := locator.inspectionRecord(inspection)
		return r.identity(r.value.ID)
	}
	comparison := compareOrder(r.value, e.entries, resolve)
	return comparison.result(r.subject, "action entries")
}

func (e actionEntriesExact) invalid() (evaluationResult, bool) {
	label := e.scope.label()
	if subject, detail := e.scope.command.invalid(); detail != nil {
		expected := evaluationText("exact action-entry sequence")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	expected := evaluationText("exact action-entry sequence")
	missing := observed(subjectActionEntry, observationInvalidLocator)
	return listFailure(label, expected, missing, e.entries)
}

func (actionEntryPlacement) schemaExpectation() {}

func (actionEntryPlacement) referenceExpectation() {}

func (actionEntryPlacement) inspectionExpectation() {}

func (e actionEntryPlacement) evaluateSchema(schema *cli.Schema) evaluationResult {
	resolved := e.locator.schema(schema)
	want := fmt.Sprintf("placement=%v", e.expected)
	expected := evaluationText(want)
	if resolved.status != resolutionFound {
		return resolved.declarationFailure(expected)
	}
	if resolved.value.Placement == e.expected {
		return provedResult
	}
	seen := fmt.Sprintf("placement=%v", resolved.value.Placement)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e actionEntryPlacement) evaluateReference(reference cli.Reference) evaluationResult {
	resolved := e.locator.reference(reference)
	want := fmt.Sprintf("placement=%v", e.expected)
	expected := evaluationText(want)
	if resolved.status != resolutionFound {
		return resolved.declarationFailure(expected)
	}
	if resolved.value.Placement == e.expected {
		return provedResult
	}
	seen := fmt.Sprintf("placement=%v", resolved.value.Placement)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e actionEntryPlacement) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspection(inspection)
	want := fmt.Sprintf("placement=%v", e.expected)
	expected := evaluationText(want)
	if resolved.status != resolutionFound {
		return resolved.declarationFailure(expected)
	}
	if resolved.value.Placement == e.expected {
		return provedResult
	}
	seen := fmt.Sprintf("placement=%v", resolved.value.Placement)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e actionEntryPlacement) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (actionEntryShortDescription) schemaExpectation() {}

func (e actionEntryShortDescription) evaluateSchema(schema *cli.Schema) evaluationResult {
	resolved := e.entry.schema(schema)
	if resolved.status != resolutionFound {
		expected := evaluationText("non-empty source short description")
		return resolved.failure(expected)
	}
	if resolved.value.Description.Short != "" {
		return provedResult
	}
	expected := evaluationText("non-empty source short description")
	actual := evaluationText("source short description is empty")
	return disprovedResult(resolved.subject, expected, actual)
}

func (e actionEntryShortDescription) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (actionEntrySourceDescription) schemaExpectation() {}

func (e actionEntrySourceDescription) evaluateSchema(schema *cli.Schema) evaluationResult {
	resolved := e.locator.schema(schema)
	if resolved.status != resolutionFound {
		expected := evaluationText("exact source description")
		return resolved.failure(expected)
	}
	if resolved.value.Description == e.expected {
		return provedResult
	}
	expected := descriptionField(e.expected)
	actual := descriptionField(resolved.value.Description)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e actionEntrySourceDescription) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (actionEntryReplacement) schemaExpectation() {}

func (actionEntryReplacement) referenceExpectation() {}

func (actionEntryReplacement) inspectionExpectation() {}

func (e actionEntryReplacement) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.entry.schemaRecord(schema)
	replacement := r.project(r.value.Replacement, r.subject)
	return schemaReplacement(replacement, e.expected, schema)
}

func (e actionEntryReplacement) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.entry.referenceRecord(reference)
	replacement := r.project(r.value.Replacement, r.subject)
	return referenceReplacement(replacement, e.expected, reference)
}

func (e actionEntryReplacement) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.entry.inspectionRecord(inspection)
	replacement := r.project(r.value.Replacement, r.subject)
	return inspectionReplacement(replacement, e.expected, inspection)
}

func (actionSelectedEntry) inspectionExpectation() {}

func (e actionSelectedEntry) evaluateInspection(inspection cli.Inspection) evaluationResult {
	if !e.action.valid {
		subject := evaluationText("invocation action")
		expected := evaluationText("configured selected action entry")
		actual := evaluationText("invalid action locator")
		return disprovedResult(subject, expected, actual)
	}
	if !e.entry.valid() {
		subject := evaluationText("invocation action")
		expected := evaluationText("configured selected action entry")
		actual := observed(subjectActionEntry, observationInvalidLocator)
		return disprovedResult(subject, expected, actual)
	}
	selection := inspection.Selection.Action
	if !e.action.authoritative(selection) {
		subject := evaluationText("invocation action")
		expected := evaluationText("configured selected action entry")
		return notProvableResult(subject, expected, actionSelectionGap)
	}
	if selection.Selected != e.action.action {
		subject := evaluationText("invocation action")
		expected := evaluationText("configured selected action entry")
		seen := fmt.Sprintf("selected action %v", selection.Selected)
		actual := evaluationText(seen)
		return disprovedResult(subject, expected, actual)
	}
	if exact, ok := e.entry.coordinate.(*actionEntryByID); ok {
		if selection.Entry == exact.id {
			return provedResult
		}
		subject := evaluationText("invocation action")
		want := fmt.Sprintf("action entry %v", exact.id)
		expected := evaluationText(want)
		seen := fmt.Sprintf("action entry %v", selection.Entry)
		actual := evaluationText(seen)
		return disprovedResult(subject, expected, actual)
	}
	r := e.entry.inspection(inspection)
	if r.status == resolutionNotProvable {
		subject := evaluationText("invocation action")
		expected := evaluationText("configured selected action entry")
		return notProvableResult(subject, expected, r.detail)
	}
	if r.status != resolutionFound {
		subject := evaluationText("invocation action")
		expected := evaluationText("configured selected action entry")
		return disprovedResult(subject, expected, r.detail)
	}
	if selection.Entry == r.value.ID {
		return provedResult
	}
	subject := evaluationText("invocation action")
	want := fmt.Sprintf("action entry %v", r.value.ID)
	expected := evaluationText(want)
	seen := fmt.Sprintf("action entry %v", selection.Entry)
	actual := evaluationText(seen)
	return disprovedResult(subject, expected, actual)
}

func (actionEntrySelected) inspectionExpectation() {}

func (e actionEntrySelected) evaluateInspection(inspection cli.Inspection) evaluationResult {
	text := selectionPresenceWord(e.selected)
	expected := evaluationText(text)
	if !e.locator.valid() {
		subject := evaluationText("action entry")
		actual := observed(subjectActionEntry, observationInvalidLocator)
		return disprovedResult(subject, expected, actual)
	}
	if exact, ok := e.locator.coordinate.(*actionEntryByID); ok {
		selection := inspection.Selection.Action
		if selection.Selected == cli.InvocationActionUnknown {
			subject := evaluationText("action entry")
			return notProvableResult(subject, expected, actionSelectionGap)
		}
		found := selection.Entry == exact.id
		if found == e.selected {
			return provedResult
		}
		subject := evaluationText("action entry")
		seen := fmt.Sprintf("selected action entry %v", selection.Entry)
		actual := evaluationText(seen)
		return disprovedResult(subject, expected, actual)
	}
	r := e.locator.inspection(inspection)
	if r.status == resolutionInvalid {
		subject := evaluationText("action entry")
		return disprovedResult(subject, expected, r.detail)
	}
	if inspection.Selection.Action.Selected == cli.InvocationActionUnknown {
		subject := evaluationText("action entry")
		return notProvableResult(subject, expected, actionSelectionGap)
	}
	if r.status == resolutionNotProvable {
		subject := evaluationText("action entry")
		return notProvableResult(subject, expected, r.detail)
	}
	if r.status != resolutionFound {
		subject := evaluationText("action entry")
		return disprovedResult(subject, expected, r.detail)
	}
	found := inspection.Selection.Action.Entry == r.value.ID
	if found == e.selected {
		return provedResult
	}
	subject := evaluationText("action entry")
	seen := fmt.Sprintf("selected action entry %v", inspection.Selection.Action.Entry)
	actual := evaluationText(seen)
	return disprovedResult(subject, expected, actual)
}

// The action entry coordinate has several disjoint state representations.
func (e actionEntryReplacement) invalid() (evaluationResult, bool) {
	subject := e.entry.label()
	requirement := operandRequirement(requirementRequestedReplacement, e.expected)
	missing := observed(subjectActionEntry, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, e.entry); invalid {
		return outcome, true
	}
	if !validDeclaration(e.expected) {
		actual := observed(subjectDeclaration, observationLocatorDoesNotIdentify)
		outcome := disprovedResult(subject, requirement, actual)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (l ActionEntryLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectActionEntry, observationInvalidLocator)
	return label, detail
}

type actionEntryExistence struct {
	entry    ActionEntryLocator
	expected bool
}

func (actionEntryExistence) schemaExpectation() {}

func (actionEntryExistence) referenceExpectation() {}

func (actionEntryExistence) inspectionExpectation() {}

func (e actionEntryExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.entry.schemaRecord(schema)
	return r.existence(e.expected)
}

func (e actionEntryExistence) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.entry.referenceRecord(reference)
	return r.existence(e.expected)
}

func (e actionEntryExistence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.entry.inspectionRecord(inspection)
	return r.existence(e.expected)
}

func (e actionEntryExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.entry, requirement)
}

type actionEntryOrigin struct {
	entry  ActionEntryLocator
	origin cli.DeclarationOrigin
}

func (actionEntryOrigin) schemaExpectation()     {}
func (actionEntryOrigin) referenceExpectation()  {}
func (actionEntryOrigin) inspectionExpectation() {}

func (actionEntryOrigin) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e actionEntryOrigin) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.entry.schema(s)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

func (e actionEntryOrigin) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.reference(ref)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

func (e actionEntryOrigin) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspection(i)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

type actionEntryRelease struct {
	entry   ActionEntryLocator
	release cli.ReleaseLifecycle
}

func (actionEntryRelease) schemaExpectation()     {}
func (actionEntryRelease) referenceExpectation()  {}
func (actionEntryRelease) inspectionExpectation() {}

func (actionEntryRelease) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e actionEntryRelease) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.entry.schema(s)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

func (e actionEntryRelease) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.reference(ref)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

func (e actionEntryRelease) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspection(i)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

type actionEntryNoReplacement struct {
	entry ActionEntryLocator
}

func (actionEntryNoReplacement) schemaExpectation()     {}
func (actionEntryNoReplacement) referenceExpectation()  {}
func (actionEntryNoReplacement) inspectionExpectation() {}

func (actionEntryNoReplacement) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e actionEntryNoReplacement) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.entry.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

func (e actionEntryNoReplacement) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

func (e actionEntryNoReplacement) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

type actionEntryReplacementPresentation struct {
	entry        ActionEntryLocator
	presentation string
}

func (actionEntryReplacementPresentation) schemaExpectation()     {}
func (actionEntryReplacementPresentation) referenceExpectation()  {}
func (actionEntryReplacementPresentation) inspectionExpectation() {}

func (actionEntryReplacementPresentation) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e actionEntryReplacementPresentation) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.entry.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

func (e actionEntryReplacementPresentation) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

func (e actionEntryReplacementPresentation) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

type actionEntryMigration struct {
	entry      ActionEntryLocator
	deprecated bool
}

func (actionEntryMigration) schemaExpectation()     {}
func (actionEntryMigration) referenceExpectation()  {}
func (actionEntryMigration) inspectionExpectation() {}

func (actionEntryMigration) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e actionEntryMigration) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.entry.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func (e actionEntryMigration) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func (e actionEntryMigration) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func (l ActionEntriesLocator) label() evaluationField {
	command := l.command.label()
	text := fmt.Sprintf("action %v entries", l.action)
	action := evaluationText(text)
	return qualifySubject(command, action)
}
