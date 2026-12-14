package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// CommandEntryLocator identifies one command entry for clitest semantic expectation.
// Its zero value is invalid.
type CommandEntryLocator struct {
	_          [0]func()
	coordinate commandEntryCoordinate
}

// CommandEntryByID returns a locator for the command entry with the exact public CommandEntryID
// within the observation being evaluated.
func CommandEntryByID(id cli.CommandEntryID) CommandEntryLocator {
	coordinate := commandEntryByID{
		id: id,
	}
	state := CommandEntryLocator{
		coordinate: coordinate,
	}
	return state
}

func (CommandEntryLocator) declarationIdentityLocator() {}

func (CommandEntryLocator) diagnosticSubject() {}

func (CommandEntryLocator) noticeSubject() {}

func (CommandEntryLocator) tokenOwner() {}

// Exists returns an expectation that checks the located command entry exists. Positive existence
// may be satisfied by truthful partial output when the subject is present.
func (l CommandEntryLocator) Exists() DeclarationExpectation {
	e := commandEntryExistence{
		locator:  l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located command entry does not exist; an
// incomplete observation cannot establish absence.
func (l CommandEntryLocator) DoesNotExist() DeclarationExpectation {
	e := commandEntryExistence{
		locator:  l,
		expected: false,
	}
	return e
}

// Kind returns an expectation that checks the located command entry has the expected public kind.
func (l CommandEntryLocator) Kind(v cli.CommandEntryKind) DeclarationExpectation {
	value := commandEntryKind{
		locator:  l,
		expected: v,
	}
	return value
}

// Hidden returns an expectation that checks the located command entry is marked hidden by the
// public Commandment observation.
func (l CommandEntryLocator) Hidden() DeclarationExpectation {
	value := commandEntryHidden{
		locator: l,
	}
	return value
}

// Lifecycle returns an expectation that checks the located command entry has the expected
// effective lifecycle state; this is distinct from release-lifecycle metadata.
func (l CommandEntryLocator) Lifecycle(v cli.LifecycleState) DeclarationExpectation {
	value := commandEntryLifecycle{
		locator:  l,
		expected: v,
	}
	return value
}

// ReplacedBy returns an expectation that checks the located command entry replacement points to
// the exact declaration identified by v, using public declaration identity rather than
// presentation text.
func (l CommandEntryLocator) ReplacedBy(v DeclarationIdentityLocator) DeclarationExpectation {
	value := commandEntryReplacement{
		locator:  l,
		expected: v,
	}
	return value
}

// Targets returns an expectation that checks the located command entry targets the exact command
// identified by v.
func (l CommandEntryLocator) Targets(v CommandLocator) DeclarationExpectation {
	value := commandEntryTarget{
		locator: l,
		target:  v,
	}
	return value
}

// Available returns an expectation that checks the located command entry is available in the
// applicable public observation.
func (l CommandEntryLocator) Available() EffectiveDeclarationExpectation {
	e := commandEntryAvailability{
		entry:     l,
		available: true,
	}
	return e
}

// Unavailable returns an expectation that checks the located command entry is unavailable in the
// applicable public observation.
func (l CommandEntryLocator) Unavailable() EffectiveDeclarationExpectation {
	e := commandEntryAvailability{
		entry:     l,
		available: false,
	}
	return e
}

// Visible returns an expectation that checks the located command entry is visible in the
// applicable public observation.
func (l CommandEntryLocator) Visible() EffectiveDeclarationExpectation {
	e := commandEntryVisibility{
		entry:   l,
		visible: true,
	}
	return e
}

// NotVisible returns an expectation that checks the located command entry is not visible in the
// applicable public observation.
func (l CommandEntryLocator) NotVisible() EffectiveDeclarationExpectation {
	e := commandEntryVisibility{
		entry:   l,
		visible: false,
	}
	return e
}

// SourceDescription returns a reusable Schema expectation that checks the public source
// description exposed by the located command entry.
func (l CommandEntryLocator) SourceDescription(expected cli.Description) SchemaExpectation {
	expectation := commandEntrySourceDescription{
		locator:  l,
		expected: expected,
	}
	return expectation
}

// Origin returns an expectation that checks the located command entry has the
// framework-established DeclarationOrigin expected.
func (l CommandEntryLocator) Origin(expected cli.DeclarationOrigin) DeclarationExpectation {
	e := commandEntryOrigin{
		entry:  l,
		origin: expected,
	}
	return e
}

// ReleaseLifecycle returns an expectation that checks the located command entry has the exact
// public release-lifecycle metadata expected.
func (l CommandEntryLocator) ReleaseLifecycle(expected cli.ReleaseLifecycle) DeclarationExpectation {
	e := commandEntryRelease{
		entry:   l,
		release: expected,
	}
	return e
}

// NotReplaced returns an expectation that checks the located command entry has no public
// declaration-replacement relationship. Incomplete observation cannot manufacture replacement
// absence.
func (l CommandEntryLocator) NotReplaced() DeclarationExpectation {
	e := commandEntryNoReplacement{
		entry: l,
	}
	return e
}

// ReplacementPresentation returns an expectation that checks the located command entry replacement
// carries the expected public presentation text.
func (l CommandEntryLocator) ReplacementPresentation(expected string) DeclarationExpectation {
	e := commandEntryReplacementPresentation{
		entry:        l,
		presentation: expected,
	}
	return e
}

// ReplacementTargetDeprecatedDuringMigration returns an expectation that checks the located
// command entry replacement carries the expected migration-deprecation marker.
func (l CommandEntryLocator) ReplacementTargetDeprecatedDuringMigration(expected bool) DeclarationExpectation {
	e := commandEntryMigration{
		entry:      l,
		deprecated: expected,
	}
	return e
}

// CanonicalEntry returns a locator for the located command's canonical command entry.
func (l CommandLocator) CanonicalEntry() CommandEntryLocator {
	coordinate := commandEntryByCanonical{
		command: l,
	}
	state := CommandEntryLocator{
		coordinate: coordinate,
	}
	return state
}

// Alias returns a locator for the uniquely resolved alias entry named name under the located
// command.
func (l CommandLocator) Alias(name string) CommandEntryLocator {
	coordinate := commandEntryByAlias{
		command: l,
		name:    name,
	}
	state := CommandEntryLocator{
		coordinate: coordinate,
	}
	return state
}

// EntryAt returns a locator for the command entry at index in the located command's authoritative
// public entry order.
func (l CommandLocator) EntryAt(index int) CommandEntryLocator {
	coordinate := commandEntryByIndex{
		command: l,
		index:   index,
	}
	state := CommandEntryLocator{
		coordinate: coordinate,
	}
	return state
}

// EntriesExactly returns an expectation that checks the located command's command entries are
// exactly the supplied locators in authoritative public order. Exactness is not inferred from an
// incomplete observation.
func (l CommandLocator) EntriesExactly(values ...CommandEntryLocator) DeclarationExpectation {
	states := slices.Clone(values)
	expectation := commandEntries{
		command: l,
		items:   states,
	}
	return expectation
}

// Exact entry identity and command-owned canonical, alias, shortcut and order
// relationships cannot coexist as inactive slots on one locator.
type commandEntryCoordinate interface{ commandEntryCoordinate() }

type (
	commandEntryByID        struct{ id cli.CommandEntryID }
	commandEntryByCanonical struct{ command CommandLocator }
	commandEntryByAlias     struct {
		command CommandLocator
		name    string
	}
	commandEntryByShortcut struct {
		command CommandLocator
		name    string
	}
	commandEntryByIndex struct {
		command CommandLocator
		index   int
	}
)

func (commandEntryByID) commandEntryCoordinate()        {}
func (commandEntryByCanonical) commandEntryCoordinate() {}
func (commandEntryByAlias) commandEntryCoordinate()     {}
func (commandEntryByShortcut) commandEntryCoordinate()  {}
func (commandEntryByIndex) commandEntryCoordinate()     {}

func (l CommandEntryLocator) parent() CommandLocator {
	if l.coordinate == nil {
		return CommandLocator{}
	}
	switch coordinate := l.coordinate.(type) {
	case commandEntryByCanonical:
		return coordinate.command
	case commandEntryByAlias:
		return coordinate.command
	case commandEntryByShortcut:
		return coordinate.command
	case commandEntryByIndex:
		return coordinate.command
	default:
		return CommandLocator{}
	}
}

func (l CommandEntryLocator) valid() bool {
	if id, exact := l.exactID(); exact {
		return id != 0
	}
	if l.coordinate == nil {
		return false
	}
	if indexed, ok := l.coordinate.(commandEntryByIndex); ok && indexed.index < 0 {
		return false
	}
	parent := l.parent()
	return parent.valid()
}

func (l CommandEntryLocator) exactID() (cli.CommandEntryID, bool) {
	c, ok := l.coordinate.(commandEntryByID)
	return c.id, ok
}

func (l CommandEntryLocator) nameAndKind() (string, cli.CommandEntryKind) {
	switch coordinate := l.coordinate.(type) {
	case commandEntryByShortcut:
		return coordinate.name, cli.CommandEntryShortcut
	case commandEntryByAlias:
		return coordinate.name, cli.CommandEntryAlias
	default:
		return "", 0
	}
}

type commandEntrySourceDescription struct {
	locator  CommandEntryLocator
	expected cli.Description
}

type commandEntryKind struct {
	locator  CommandEntryLocator
	expected cli.CommandEntryKind
}

type commandEntryHidden struct{ locator CommandEntryLocator }

type commandEntryLifecycle struct {
	locator  CommandEntryLocator
	expected cli.LifecycleState
}

type commandEntryReplacement struct {
	locator  CommandEntryLocator
	expected DeclarationIdentityLocator
}

type commandEntryTarget struct {
	locator CommandEntryLocator
	target  CommandLocator
}

func (l CommandEntryLocator) label() evaluationField {
	if l.coordinate == nil {
		return subjectCommandEntry
	}
	switch coordinate := l.coordinate.(type) {
	case commandEntryByID:
		field := locatorIDField{
			noun:   subjectCommandEntry,
			prefix: "command entry id",
			value:  uint64(coordinate.id),
		}
		return field
	case commandEntryByCanonical:
		command := coordinate.command.label()
		name := evaluationText("canonical entry")
		return qualifySubject(command, name)
	case commandEntryByAlias:
		command := coordinate.command.label()
		name := evaluationText("alias")
		member := subjectNamed(name, coordinate.name)
		return qualifySubject(command, member)
	case commandEntryByShortcut:
		command := coordinate.command.label()
		name := evaluationText("shortcut")
		member := subjectNamed(name, coordinate.name)
		return qualifySubject(command, member)
	case commandEntryByIndex:
		command := coordinate.command.label()
		text := fmt.Sprintf("command entry %d", coordinate.index)
		name := evaluationText(text)
		return qualifySubject(command, name)
	default:
		return subjectCommandEntry
	}
}

func (l CommandEntryLocator) schema(schema *cli.Schema) resolution[cli.CommandEntrySchema] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.CommandEntrySchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.schemaRecord(schema)
}

func (l CommandEntryLocator) schemaRecord(schema *cli.Schema) resolution[cli.CommandEntrySchema] {
	label := l.label()
	if schema == nil {
		detail := observed(subjectCommandEntry, observationInvalidLocator)
		r := resolution[cli.CommandEntrySchema]{
			subject: label,
			detail:  detail,
		}
		return r
	}
	if coordinate, ok := l.coordinate.(commandEntryByID); ok {
		return declaredRecord(schema.CommandEntries, coordinate.id, label, subjectCommandEntry)
	}
	parentLocator := l.parent()
	parent := parentLocator.schemaRecord(schema)
	if parent.status != resolutionFound {
		return parent.project(cli.CommandEntrySchema{}, label)
	}
	selected := l.selectSchema(label, parent.value, schema)
	missing := evaluationText("command-entry relationship points to missing detail")
	return relatedRecord(schema.CommandEntries, selected, missing)
}

func (l CommandEntryLocator) reference(reference cli.Reference) resolution[cli.CommandEntryReference] {
	if invalidSubject, invalidDetail := l.invalid(); invalidDetail != nil {
		r := resolution[cli.CommandEntryReference]{
			status:  resolutionInvalid,
			subject: invalidSubject,
			detail:  invalidDetail,
		}
		return r
	}
	return l.referenceRecord(reference)
}

func (l CommandEntryLocator) referenceRecord(reference cli.Reference) resolution[cli.CommandEntryReference] {
	label := l.label()
	if coordinate, ok := l.coordinate.(commandEntryByID); ok {
		return declaredRecord(reference.CommandEntries, coordinate.id, label, subjectCommandEntry)
	}
	parentLocator := l.parent()
	parent := parentLocator.referenceRecord(reference)
	if parent.status != resolutionFound {
		return parent.project(cli.CommandEntryReference{}, label)
	}
	selected := l.selectReference(label, parent.value, reference)
	missing := evaluationText("command-entry relationship points to missing detail")
	return relatedRecord(reference.CommandEntries, selected, missing)
}

func (l CommandEntryLocator) inspection(inspection cli.Inspection) resolution[cli.CommandEntryInspection] {
	if invalidSubject, invalidDetail := l.invalid(); invalidDetail != nil {
		r := resolution[cli.CommandEntryInspection]{
			status:  resolutionInvalid,
			subject: invalidSubject,
			detail:  invalidDetail,
		}
		return r
	}
	return l.inspectionRecord(inspection)
}

func (l CommandEntryLocator) inspectionRecord(inspection cli.Inspection) resolution[cli.CommandEntryInspection] {
	var r resolution[cli.CommandEntryInspection]
	label := l.label()
	if coordinate, ok := l.coordinate.(commandEntryByID); ok {
		entry, ok := inspection.CommandEntries[coordinate.id]
		if ok {
			r = resolution[cli.CommandEntryInspection]{
				status:  resolutionFound,
				value:   entry,
				subject: label,
			}
			return r
		}
		if detail := catalogGap(inspection); detail != nil {
			r = resolution[cli.CommandEntryInspection]{
				status:  resolutionNotProvable,
				subject: label,
				detail:  detail,
			}
			return r
		}
		reason := observed(subjectCommandEntry, observationAbsent)
		r = resolution[cli.CommandEntryInspection]{
			status:  resolutionAbsent,
			subject: label,
			detail:  reason,
		}
		return r
	}
	parentLocator := l.parent()
	parent := parentLocator.inspectionRecord(inspection)
	if parent.status != resolutionFound {
		return parent.project(cli.CommandEntryInspection{}, label)
	}
	selected := l.selectInspection(label, parent.value, inspection)
	missing := evaluationText("command-entry relationship points to missing detail")
	return relatedRecord(inspection.CommandEntries, selected, missing)
}

func (l CommandEntryLocator) selectEntry(subject evaluationField, canonical cli.CommandEntryID, ids []cli.CommandEntryID, ordinalGap, namespaceGap evaluationField, lookup func(cli.CommandEntryID) (string, cli.CommandEntryKind, bool)) resolution[cli.CommandEntryID] {
	switch c := l.coordinate.(type) {
	case commandEntryByCanonical:
		r := resolution[cli.CommandEntryID]{
			subject: subject,
		}
		if canonical == 0 {
			r.status = resolutionAbsent
			r.detail = observed(subjectCommandEntry, observationAbsent)
			return r
		}
		r.status = resolutionFound
		r.value = canonical
		return r
	case commandEntryByIndex:
		return ordinal(ids, c.index, subject, subjectCommandEntry, ordinalGap)
	case commandEntryByAlias, commandEntryByShortcut:
		name, kind := l.nameAndKind()
		var first cli.CommandEntryID
		var count int
		for _, id := range ids {
			text, actual, ok := lookup(id)
			if !ok {
				namespaceGap = evaluationText("command-entry lookup domain is incomplete")
				continue
			}
			if actual != kind || text != name {
				continue
			}
			if count == 0 {
				first = id
			}
			count++
		}
		absent := observed(subjectCommandEntry, observationAbsent)
		ambiguous := cardinalityField{
			name:  entryNameAmbiguityDetail,
			count: count,
		}
		return retainedMatch(first, count, subject, absent, namespaceGap, ambiguous)
	default:
		detail := observed(subjectCommandEntry, observationInvalidLocator)
		r := resolution[cli.CommandEntryID]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
}

func (l CommandEntryLocator) selectSchema(subject evaluationField, command cli.CommandSchema, s *cli.Schema) resolution[cli.CommandEntryID] {
	lookup := func(id cli.CommandEntryID) (string, cli.CommandEntryKind, bool) {
		entry, ok := s.CommandEntries[id]
		return entry.Name, entry.Kind, ok
	}
	return l.selectEntry(subject, command.CanonicalEntry, command.CommandEntries, nil, nil, lookup)
}

func (l CommandEntryLocator) selectReference(subject evaluationField, command cli.CommandReference, ref cli.Reference) resolution[cli.CommandEntryID] {
	lookup := func(id cli.CommandEntryID) (string, cli.CommandEntryKind, bool) {
		entry, ok := ref.CommandEntries[id]
		return entry.Name, entry.Kind, ok
	}
	return l.selectEntry(subject, command.CanonicalEntry, command.CommandEntries, nil, nil, lookup)
}

func (l CommandEntryLocator) selectInspection(subject evaluationField, command cli.CommandInspection, i cli.Inspection) resolution[cli.CommandEntryID] {
	lookup := func(id cli.CommandEntryID) (string, cli.CommandEntryKind, bool) {
		entry, ok := i.CommandEntries[id]
		return entry.Name, entry.Kind, ok
	}
	complete := bodyRetained(command.ID, i)
	namespaceComplete := complete && command.NamespaceCompleteness == cli.CommandNamespaceComplete
	var ordinalGap, namespaceGap evaluationField
	if !complete {
		ordinalGap = evaluationText("command namespace is incomplete")
	}
	if !namespaceComplete {
		namespaceGap = evaluationText("command-entry lookup domain is incomplete")
	}
	return l.selectEntry(subject, command.CanonicalEntry, command.CommandEntries, ordinalGap, namespaceGap, lookup)
}

func (l CommandEntryLocator) schemaID(schema *cli.Schema) resolution[cli.CommandEntryID] {
	subject := l.label()
	if schema == nil {
		detail := observed(subjectCommandEntry, observationInvalidLocator)
		r := resolution[cli.CommandEntryID]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	if id, exact := l.exactID(); exact {
		r := resolution[cli.CommandEntryID]{
			status:  resolutionFound,
			value:   id,
			subject: subject,
		}
		return r
	}
	parentLocator := l.parent()
	parent := parentLocator.schemaRecord(schema)
	if parent.status != resolutionFound {
		return parent.project[cli.CommandEntryID](0, subject)
	}
	return l.selectSchema(subject, parent.value, schema)
}

func (l CommandEntryLocator) referenceID(reference cli.Reference) resolution[cli.CommandEntryID] {
	subject := l.label()
	if id, exact := l.exactID(); exact {
		r := resolution[cli.CommandEntryID]{
			status:  resolutionFound,
			value:   id,
			subject: subject,
		}
		return r
	}
	parentLocator := l.parent()
	parent := parentLocator.referenceRecord(reference)
	if parent.status != resolutionFound {
		return parent.project[cli.CommandEntryID](0, subject)
	}
	return l.selectReference(subject, parent.value, reference)
}

func (l CommandEntryLocator) inspectionID(inspection cli.Inspection) resolution[cli.CommandEntryID] {
	subject := l.label()
	if id, exact := l.exactID(); exact {
		r := resolution[cli.CommandEntryID]{
			status:  resolutionFound,
			value:   id,
			subject: subject,
		}
		return r
	}
	parentLocator := l.parent()
	parent := parentLocator.inspectionRecord(inspection)
	if parent.status != resolutionFound {
		return parent.project[cli.CommandEntryID](0, subject)
	}
	return l.selectInspection(subject, parent.value, inspection)
}

func (commandEntrySourceDescription) schemaExpectation() {}

func (e commandEntrySourceDescription) evaluateSchema(schema *cli.Schema) evaluationResult {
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

func (e commandEntrySourceDescription) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandEntryKind) schemaExpectation() {}

func (commandEntryKind) referenceExpectation() {}

func (commandEntryKind) inspectionExpectation() {}

func (e commandEntryKind) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.Kind, r.subject)
	return compareEnum(value, "kind", e.expected)
}

func (e commandEntryKind) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.Kind, r.subject)
	return compareEnum(value, "kind", e.expected)
}

func (e commandEntryKind) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.Kind, r.subject)
	return compareEnum(value, "kind", e.expected)
}

func (e commandEntryKind) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandEntryHidden) schemaExpectation() {}

func (commandEntryHidden) referenceExpectation() {}

func (commandEntryHidden) inspectionExpectation() {}

func (e commandEntryHidden) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("hidden")
	return r.boolValue(name, true, r.value.Hidden)
}

func (e commandEntryHidden) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("hidden")
	return r.boolValue(name, true, r.value.Hidden)
}

func (e commandEntryHidden) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("hidden")
	return r.boolValue(name, true, r.value.Hidden)
}

func (e commandEntryHidden) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandEntryLifecycle) schemaExpectation() {}

func (commandEntryLifecycle) referenceExpectation() {}

func (commandEntryLifecycle) inspectionExpectation() {}

func (e commandEntryLifecycle) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e commandEntryLifecycle) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e commandEntryLifecycle) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e commandEntryLifecycle) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandEntryReplacement) schemaExpectation() {}

func (commandEntryReplacement) referenceExpectation() {}

func (commandEntryReplacement) inspectionExpectation() {}

func (e commandEntryReplacement) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schemaRecord(schema)
	replacement := r.project(r.value.Replacement, r.subject)
	return schemaReplacement(replacement, e.expected, schema)
}

func (e commandEntryReplacement) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.referenceRecord(reference)
	replacement := r.project(r.value.Replacement, r.subject)
	return referenceReplacement(replacement, e.expected, reference)
}

func (e commandEntryReplacement) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionRecord(inspection)
	replacement := r.project(r.value.Replacement, r.subject)
	return inspectionReplacement(replacement, e.expected, inspection)
}

func (commandEntryTarget) schemaExpectation() {}

func (commandEntryTarget) referenceExpectation() {}

func (commandEntryTarget) inspectionExpectation() {}

func (e commandEntryTarget) evaluateSchema(schema *cli.Schema) evaluationResult {
	entry := e.locator.schemaRecord(schema)
	target := e.target.schemaRecord(schema)
	actualID := lastCommandID(entry.value.TargetPath)
	actual := entry.project(actualID, entry.subject)
	expected := target.project(target.value.ID, target.subject)
	return compareTarget(actual, expected)
}

func (e commandEntryTarget) evaluateReference(reference cli.Reference) evaluationResult {
	entry := e.locator.referenceRecord(reference)
	target := e.target.referenceRecord(reference)
	actualID := lastCommandID(entry.value.TargetPath)
	actual := entry.project(actualID, entry.subject)
	expected := target.project(target.value.ID, target.subject)
	return compareTarget(actual, expected)
}

func (e commandEntryTarget) evaluateInspection(inspection cli.Inspection) evaluationResult {
	entry := e.locator.inspectionRecord(inspection)
	target := e.target.admittedID(inspection)
	actualID := lastCommandID(entry.value.TargetPath)
	actual := entry.project(actualID, entry.subject)
	return compareTarget(actual, target)
}

func (commandEntrySelection) inspectionExpectation() {}

func (commandEntrySelection) completionExpectation() {}

func (e commandEntrySelection) evaluateInspection(inspection cli.Inspection) evaluationResult {
	if e.locator.coordinate == nil {
		subject := evaluationText("command-entry selection")
		text := selectionPresenceWord(e.selected)
		requirement := evaluationText(text)
		actual := observed(subjectCommandEntry, observationInvalidLocator)
		return disprovedResult(subject, requirement, actual)
	}
	if id, ok := e.locator.exactID(); ok {
		lookup := inspectionSelection{
			value: inspection,
		}
		return evaluateCommandEntrySelection(id, e.selected, lookup)
	}
	r := e.locator.inspection(inspection)
	if r.status == resolutionNotProvable {
		subject := evaluationText("command-entry selection")
		text := selectionPresenceWord(e.selected)
		requirement := evaluationText(text)
		return notProvableResult(subject, requirement, r.detail)
	}
	if r.status != resolutionFound {
		subject := evaluationText("command-entry selection")
		text := selectionPresenceWord(e.selected)
		requirement := evaluationText(text)
		return disprovedResult(subject, requirement, r.detail)
	}
	lookup := inspectionSelection{
		value: inspection,
	}
	return evaluateCommandEntrySelection(r.value.ID, e.selected, lookup)
}

func (e commandEntrySelection) evaluateCompletion(result cli.Completion) evaluationResult {
	if !e.locator.valid() {
		subject := evaluationText("command-entry selection")
		text := selectionPresenceWord(e.selected)
		requirement := evaluationText(text)
		actual := observed(subjectCommandEntry, observationInvalidLocator)
		return disprovedResult(subject, requirement, actual)
	}
	id, exact := e.locator.exactID()
	if !exact {
		subject := evaluationText("command-entry selection")
		text := selectionPresenceWord(e.selected)
		requirement := evaluationText(text)
		actual := evaluationText("completion does not expose the command-entry lookup domain")
		return notProvableResult(subject, requirement, actual)
	}
	lookup := completionSelection{
		value: result,
	}
	return evaluateCommandEntrySelection(id, e.selected, lookup)
}

type commandEntryAvailability struct {
	entry     CommandEntryLocator
	available bool
}

func (commandEntryAvailability) referenceExpectation() {}

func (e commandEntryAvailability) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.referenceRecord(ref)
	actual := r.value.Available
	return r.boolean("available", e.available, actual)
}

func (commandEntryAvailability) inspectionExpectation() {}

func (e commandEntryAvailability) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspectionRecord(i)
	actual := r.value.Available
	return r.boolean("available", e.available, actual)
}

func (e commandEntryAvailability) invalid() (evaluationResult, bool) {
	requirement := booleanField("available", e.available)
	return coordinateFailure(e.entry, requirement)
}

type commandEntryVisibility struct {
	entry   CommandEntryLocator
	visible bool
}

func (commandEntryVisibility) referenceExpectation() {}

func (e commandEntryVisibility) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.referenceRecord(ref)
	actual := r.value.Visible
	return r.boolean("visible", e.visible, actual)
}

func (commandEntryVisibility) inspectionExpectation() {}

func (e commandEntryVisibility) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspectionRecord(i)
	actual := r.value.Visible
	return r.boolean("visible", e.visible, actual)
}

func (e commandEntryVisibility) invalid() (evaluationResult, bool) {
	requirement := booleanField("visible", e.visible)
	return coordinateFailure(e.entry, requirement)
}

func (l CommandEntryLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectCommandEntry, observationInvalidLocator)
	return label, detail
}

func (e commandEntryReplacement) invalid() (evaluationResult, bool) {
	subject := e.locator.label()
	requirement := operandRequirement(requirementRequestedReplacement, e.expected)
	missing := observed(subjectCommandEntry, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, e.locator); invalid {
		return outcome, true
	}
	if !validDeclaration(e.expected) {
		actual := observed(subjectDeclaration, observationLocatorDoesNotIdentify)
		outcome := disprovedResult(subject, requirement, actual)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e commandEntryTarget) invalid() (evaluationResult, bool) {
	subject := e.locator.label()
	requirement := evaluationText("resolvable target command")
	missing := observed(subjectCommandEntry, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, e.locator); invalid {
		return outcome, true
	}
	detail := observed(subjectCommand, observationInvalidLocator)
	return operandFailure(subject, requirement, detail, e.target)
}

type commandEntryExistence struct {
	locator  CommandEntryLocator
	expected bool
}

func (commandEntryExistence) schemaExpectation() {}

func (commandEntryExistence) referenceExpectation() {}

func (commandEntryExistence) inspectionExpectation() {}

func (e commandEntryExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schemaRecord(schema)
	return r.existence(e.expected)
}

func (e commandEntryExistence) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.referenceRecord(reference)
	return r.existence(e.expected)
}

func (e commandEntryExistence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionRecord(inspection)
	return r.existence(e.expected)
}

func (e commandEntryExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.locator, requirement)
}

type commandEntryOrigin struct {
	entry  CommandEntryLocator
	origin cli.DeclarationOrigin
}

func (commandEntryOrigin) schemaExpectation()     {}
func (commandEntryOrigin) referenceExpectation()  {}
func (commandEntryOrigin) inspectionExpectation() {}

func (commandEntryOrigin) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e commandEntryOrigin) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.entry.schema(s)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

func (e commandEntryOrigin) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.reference(ref)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

func (e commandEntryOrigin) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspection(i)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

type commandEntryRelease struct {
	entry   CommandEntryLocator
	release cli.ReleaseLifecycle
}

func (commandEntryRelease) schemaExpectation()     {}
func (commandEntryRelease) referenceExpectation()  {}
func (commandEntryRelease) inspectionExpectation() {}

func (commandEntryRelease) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e commandEntryRelease) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.entry.schema(s)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

func (e commandEntryRelease) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.reference(ref)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

func (e commandEntryRelease) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspection(i)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

type commandEntryNoReplacement struct {
	entry CommandEntryLocator
}

func (commandEntryNoReplacement) schemaExpectation()     {}
func (commandEntryNoReplacement) referenceExpectation()  {}
func (commandEntryNoReplacement) inspectionExpectation() {}

func (commandEntryNoReplacement) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e commandEntryNoReplacement) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.entry.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

func (e commandEntryNoReplacement) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

func (e commandEntryNoReplacement) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

type commandEntryReplacementPresentation struct {
	entry        CommandEntryLocator
	presentation string
}

func (commandEntryReplacementPresentation) schemaExpectation()     {}
func (commandEntryReplacementPresentation) referenceExpectation()  {}
func (commandEntryReplacementPresentation) inspectionExpectation() {}

func (commandEntryReplacementPresentation) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e commandEntryReplacementPresentation) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.entry.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

func (e commandEntryReplacementPresentation) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

func (e commandEntryReplacementPresentation) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

type commandEntryMigration struct {
	entry      CommandEntryLocator
	deprecated bool
}

func (commandEntryMigration) schemaExpectation()     {}
func (commandEntryMigration) referenceExpectation()  {}
func (commandEntryMigration) inspectionExpectation() {}

func (commandEntryMigration) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e commandEntryMigration) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.entry.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func (e commandEntryMigration) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func (e commandEntryMigration) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}
