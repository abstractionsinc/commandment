package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// SelectionStepLocator identifies one causal command-selection step for clitest
// semantic expectation. Its zero value is invalid.
type SelectionStepLocator struct {
	_        [0]func()
	cause    selectionStepCause
	origin   InputOriginLocator
	commands []CommandLocator
}

// SelectionPathExactly checks the complete command selection path in
// authoritative order.
func SelectionPathExactly(locators ...CommandLocator) SelectionExpectation {
	states := slices.Clone(locators)
	expectation := selectionPath{
		commands: states,
	}
	return expectation
}

// SelectionStepsExactly checks the complete ordered causal selection-step
// sequence.
func SelectionStepsExactly(locators ...SelectionStepLocator) SelectionExpectation {
	locators = slices.Clone(locators)
	e := selectionSteps{
		steps: locators,
	}
	return e
}

// SelectionStep returns a locator that matches a command-selection entry step for the located
// command entry.
func (l CommandEntryLocator) SelectionStep() SelectionStepLocator {
	if l.coordinate == nil {
		return SelectionStepLocator{}
	}
	cause := selectionEntryCause{
		entry: l,
	}
	step := SelectionStepLocator{
		cause: cause,
	}
	return step
}

// Selected returns an expectation that checks the located command entry participates in the
// authoritative selection state.
func (l CommandEntryLocator) Selected() SelectionExpectation {
	e := commandEntrySelection{
		locator:  l,
		selected: true,
	}
	return e
}

// NotSelected returns an expectation that checks the located command entry does not participate in
// the authoritative selection state.
func (l CommandEntryLocator) NotSelected() SelectionExpectation {
	e := commandEntrySelection{
		locator:  l,
		selected: false,
	}
	return e
}

// Selected returns an expectation that checks the located command participates in the
// authoritative selection state.
func (l CommandLocator) Selected() SelectionExpectation {
	e := commandSelection{
		locator:  l,
		selected: true,
	}
	return e
}

// NotSelected returns an expectation that checks the located command does not participate in the
// authoritative selection state.
func (l CommandLocator) NotSelected() SelectionExpectation {
	e := commandSelection{
		locator:  l,
		selected: false,
	}
	return e
}

// DefaultSelectionOutcome returns an expectation that checks the located command has the expected
// default-command selection outcome.
func (l CommandLocator) DefaultSelectionOutcome(status cli.DefaultCommandSelectionOutcome) InspectionExpectation {
	expectation := commandDefaultOutcome{
		command: l,
		outcome: status,
	}
	return expectation
}

// DefaultCandidatesExactly returns an expectation that checks the located command's
// default-command candidates are exactly the supplied locators in authoritative public order.
// Exactness is not inferred from an incomplete observation.
func (l CommandLocator) DefaultCandidatesExactly(defaults ...CommandDefaultLocator) InspectionExpectation {
	defaults = slices.Clone(defaults)
	e := commandDefaultCandidates{
		command:  l,
		defaults: defaults,
	}
	return e
}

// ApplicableDefaultsExactly returns an expectation that checks the located command's applicable
// defaults are exactly the supplied locators in authoritative public order. Exactness is not
// inferred from an incomplete observation.
func (l CommandLocator) ApplicableDefaultsExactly(defaults ...CommandDefaultLocator) InspectionExpectation {
	defaults = slices.Clone(defaults)
	e := commandDefaultApplicable{
		command:  l,
		defaults: defaults,
	}
	return e
}

// BlockedDefaultsExactly returns an expectation that checks the located command's blocked defaults
// are exactly the supplied locators in authoritative public order. Exactness is not inferred from
// an incomplete observation.
func (l CommandLocator) BlockedDefaultsExactly(defaults ...CommandDefaultLocator) InspectionExpectation {
	defaults = slices.Clone(defaults)
	e := commandDefaultBlocked{
		command:  l,
		defaults: defaults,
	}
	return e
}

// ArgumentFormSelectionOutcome returns an expectation that checks the located command has the expected
// argument-form selection outcome.
func (l CommandLocator) ArgumentFormSelectionOutcome(status cli.ArgumentFormSelectionOutcome) InspectionExpectation {
	expectation := commandArgumentFormOutcome{
		command: l,
		outcome: status,
	}
	return expectation
}

// MatchingArgumentFormsExactly returns an expectation that checks the located command's matching
// argument forms are exactly the supplied locators in authoritative public order. Exactness is not
// inferred from an incomplete observation.
func (l CommandLocator) MatchingArgumentFormsExactly(forms ...ArgumentFormLocator) InspectionExpectation {
	forms = slices.Clone(forms)
	e := commandArgumentFormMatches{
		command: l,
		forms:   forms,
	}
	return e
}

// BlockedArgumentFormsExactly returns an expectation that checks the located command's blocked
// argument forms are exactly the supplied locators in authoritative public order. Exactness is not
// inferred from an incomplete observation.
func (l CommandLocator) BlockedArgumentFormsExactly(forms ...ArgumentFormLocator) InspectionExpectation {
	forms = slices.Clone(forms)
	e := commandArgumentFormBlocked{
		command: l,
		forms:   forms,
	}
	return e
}

// FailedArgumentFormsExactly returns an expectation that checks the located command's failed
// argument forms are exactly the supplied locators in authoritative public order. Exactness is not
// inferred from an incomplete observation.
func (l CommandLocator) FailedArgumentFormsExactly(forms ...ArgumentFormLocator) InspectionExpectation {
	forms = slices.Clone(forms)
	e := commandArgumentFormFailed{
		command: l,
		forms:   forms,
	}
	return e
}

// Selected returns an expectation that checks the located invocation action participates in the
// authoritative selection state.
func (l InvocationActionLocator) Selected() InspectionExpectation {
	e := actionSelection{
		locator:  l,
		selected: true,
	}
	return e
}

// NotSelected returns an expectation that checks the located invocation action does not
// participate in the authoritative selection state.
func (l InvocationActionLocator) NotSelected() InspectionExpectation {
	e := actionSelection{
		locator:  l,
		selected: false,
	}
	return e
}

// Trigger returns an expectation that checks the selected invocation action has the expected
// public trigger classification.
func (l InvocationActionLocator) Trigger(trigger cli.InvocationActionTrigger) InspectionExpectation {
	value := actionTrigger{
		locator: l,
		trigger: trigger,
	}
	return value
}

// SelectedEntry returns an expectation that checks the selected invocation action is attributed to
// the exact action entry identified by entry.
func (l InvocationActionLocator) SelectedEntry(entry ActionEntryLocator) InspectionExpectation {
	value := actionSelectedEntry{
		action: l,
		entry:  entry,
	}
	return value
}

// TriggeredBy returns an expectation that checks the selected invocation action is attributed to
// the exact input origin identified by origin.
func (l InvocationActionLocator) TriggeredBy(origin InputOriginLocator) InspectionExpectation {
	value := actionOrigin{
		action: l,
		origin: origin,
	}
	return value
}

// Selected returns an expectation that checks the located action entry participates in the
// authoritative selection state.
func (l ActionEntryLocator) Selected() InspectionExpectation {
	e := actionEntrySelected{
		locator:  l,
		selected: true,
	}
	return e
}

// NotSelected returns an expectation that checks the located action entry does not participate in
// the authoritative selection state.
func (l ActionEntryLocator) NotSelected() InspectionExpectation {
	e := actionEntrySelected{
		locator:  l,
		selected: false,
	}
	return e
}

// Selected returns an expectation that checks the located grammar profile participates in the
// authoritative selection state.
func (l GrammarProfileLocator) Selected() InspectionExpectation {
	e := grammarProfileSelection{
		locator:  l,
		selected: true,
	}
	return e
}

// NotSelected returns an expectation that checks the located grammar profile does not participate
// in the authoritative selection state.
func (l GrammarProfileLocator) NotSelected() InspectionExpectation {
	e := grammarProfileSelection{
		locator:  l,
		selected: false,
	}
	return e
}

// Outcome returns an expectation that checks the located argument form has the expected
// invocation-time ArgumentFormOutcome.
func (l ArgumentFormLocator) Outcome(status cli.ArgumentFormOutcome) InspectionExpectation {
	value := formOutcome{
		locator: l,
		outcome: status,
	}
	return value
}

// Selected returns an expectation that checks the located argument form participates in the
// authoritative selection state.
func (l ArgumentFormLocator) Selected() InspectionExpectation {
	e := formSelected{
		locator:  l,
		selected: true,
	}
	return e
}

// NotSelected returns an expectation that checks the located argument form does not participate in
// the authoritative selection state.
func (l ArgumentFormLocator) NotSelected() InspectionExpectation {
	e := formSelected{
		locator:  l,
		selected: false,
	}
	return e
}

// From returns a copy of the selection-step locator constrained to the exact public input-origin
// relationship identified by origin.
func (l SelectionStepLocator) From(origin InputOriginLocator) SelectionStepLocator {
	if l.cause == nil || origin.coordinate == nil {
		return SelectionStepLocator{}
	}
	l.origin = origin
	return l
}

// Selects returns a copy of the selection-step locator constrained to the exact selected-command
// sequence identified by commands.
func (l SelectionStepLocator) Selects(commands ...CommandLocator) SelectionStepLocator {
	if l.cause == nil {
		return SelectionStepLocator{}
	}
	for _, command := range commands {
		if command.coordinate == nil {
			return SelectionStepLocator{}
		}
	}
	l.commands = make([]CommandLocator, len(commands))
	copy(l.commands, commands)
	return l
}

// SelectionStep follows the public relationship from the command default to its causal
// selection step.
func (l CommandDefaultLocator) SelectionStep() SelectionStepLocator {
	if l.coordinate == nil {
		return SelectionStepLocator{}
	}
	cause := selectionDefaultCause{
		commandDefault: l,
	}
	step := SelectionStepLocator{
		cause: cause,
	}
	return step
}

// Selected returns an expectation that checks this command default was the effective
// default-selection cause.
func (l CommandDefaultLocator) Selected() SelectionExpectation {
	e := commandDefaultSelected{
		locator:  l,
		selected: true,
	}
	return e
}

// NotSelected returns an expectation that checks this command default was not the effective
// default-selection cause.
func (l CommandDefaultLocator) NotSelected() SelectionExpectation {
	e := commandDefaultSelected{
		locator:  l,
		selected: false,
	}
	return e
}

type commandDefaultOutcome struct {
	command CommandLocator
	outcome cli.DefaultCommandSelectionOutcome
}

type commandArgumentFormOutcome struct {
	command CommandLocator
	outcome cli.ArgumentFormSelectionOutcome
}

// A step has exactly one causal coordinate. Its origin and selected path are
// constraints shared by both causes, not alternative cause payloads.
type selectionStepCause interface {
	invalidDetail() evaluationField
	resolve(lookup selectionLookup) resolution[selectionCauseIdentity]
}

type selectionEntryCause struct {
	entry CommandEntryLocator
}

type selectionDefaultCause struct {
	commandDefault CommandDefaultLocator
}

type commandSelection struct {
	locator  CommandLocator
	selected bool
}

type commandEntrySelection struct {
	locator  CommandEntryLocator
	selected bool
}

type selectionPath struct{ commands []CommandLocator }

type selectionSteps struct{ steps []SelectionStepLocator }

type actionSelection struct {
	locator  InvocationActionLocator
	selected bool
}

type actionTrigger struct {
	locator InvocationActionLocator
	trigger cli.InvocationActionTrigger
}

type actionSelectedEntry struct {
	action InvocationActionLocator
	entry  ActionEntryLocator
}

type actionOrigin struct {
	action InvocationActionLocator
	origin InputOriginLocator
}

type actionEntrySelected struct {
	locator  ActionEntryLocator
	selected bool
}

type grammarProfileSelection struct {
	locator  GrammarProfileLocator
	selected bool
}

type formOutcome struct {
	locator ArgumentFormLocator
	outcome cli.ArgumentFormOutcome
}

type formSelected struct {
	locator  ArgumentFormLocator
	selected bool
}

type commandDefaultSelected struct {
	locator  CommandDefaultLocator
	selected bool
}

type commandDefaultCondition struct {
	locator CommandDefaultLocator
	outcome cli.EvaluationOutcome
}

func (l CommandLocator) evaluateSelection(selected bool, lookup selectionLookup) evaluationResult {
	selection := lookup.selection()
	label := evaluationText("command selection")
	text := selectionPresenceWord(selected)
	expected := evaluationText(text)
	if _, detail := l.invalid(); detail != nil {
		return disprovedResult(label, expected, detail)
	}
	r := lookup.command(l)
	if r.status != resolutionFound {
		r.subject = label
		return r.failure(expected)
	}
	found := slices.Contains(selection.Path, r.value)
	if !found && !lookup.complete() {
		actual := evaluationText("command selection is unresolved")
		return notProvableResult(label, expected, actual)
	}
	if found == selected {
		return provedResult
	}
	name := lookup.commandWitness(l, r.value)
	subject := qualifySubject(label, name)
	if selected {
		actual := evaluationText("not in selected path")
		return disprovedResult(subject, expected, actual)
	}
	actual := evaluationText("in selected path")
	return disprovedResult(subject, expected, actual)
}

func selectionPresenceWord(selected bool) string {
	if selected {
		return "selected"
	}
	return "not selected"
}

func evaluateCommandEntrySelection(id cli.CommandEntryID, selected bool, lookup selectionLookup) evaluationResult {
	selection := lookup.selection()
	if id == 0 {
		label := evaluationText("command-entry selection")
		requirement := selectionPresenceWord(selected)
		want := evaluationText(requirement)
		detail := observed(subjectCommandEntry, observationInvalidLocator)
		return disprovedResult(label, want, detail)
	}
	var found bool
	for _, step := range selection.Steps {
		if step.Kind == cli.CommandSelectionStepEntry && step.Entry == id {
			found = true
			break
		}
	}
	if !found && !lookup.complete() {
		label := evaluationText("command-entry selection")
		requirement := selectionPresenceWord(selected)
		want := evaluationText(requirement)
		detail := evaluationText("command selection is unresolved")
		return notProvableResult(label, want, detail)
	}
	if found == selected {
		return provedResult
	}
	if selected {
		subject := evaluationText("command-entry selection")
		expected := evaluationText("selected")
		actual := evaluationText("entry is not in selection steps")
		return disprovedResult(subject, expected, actual)
	}
	subject := evaluationText("command-entry selection")
	expected := evaluationText("not selected")
	actual := evaluationText("entry is in selection steps")
	return disprovedResult(subject, expected, actual)
}

func (e selectionPath) evaluate(lookup selectionLookup) evaluationResult {
	selection := lookup.selection()
	subject := evaluationText("selection path")
	requirement := evaluationText("complete command path")
	resolve := func(state CommandLocator) resolution[cli.CommandID] {
		r := lookup.command(state)
		label := state.label()
		r.subject = relationCoordinate(label)
		return r
	}
	comparison := compareOrder(selection.Path, e.commands, resolve)
	if comparison.unresolved != nil || comparison.mismatch != nil || len(selection.Path) > len(e.commands) {
		return comparison.compareAs(subject, requirement, "commands")
	}
	if !lookup.complete() {
		actual := evaluationText("command selection is unresolved")
		return notProvableResult(subject, requirement, actual)
	}
	return comparison.compareAs(subject, requirement, "commands")
}

// selectionLookup resolves the coordinates available from one actual
// operation artifact. Completion intentionally cannot resolve inspection-only
// entry/default and command-detail coordinates.
//
// Coordinates passed to entry, commandDefault, command and origin are
// intrinsically admitted. Signatures retain their artifact-specific
// limitations.
type selectionLookup interface {
	selection() cli.CommandSelection
	complete() bool
	defaultComplete(id cli.CommandDefaultID) bool
	entry(state CommandEntryLocator) resolution[cli.CommandEntryID]
	commandDefault(state CommandDefaultLocator) resolution[cli.CommandDefaultID]
	command(state CommandLocator) resolution[cli.CommandID]
	commandWitness(state CommandLocator, id cli.CommandID) evaluationField
	origin(state InputOriginLocator) resolution[cli.InputOriginID]
}

type inspectionSelection struct{ value cli.Inspection }

type completionSelection struct{ value cli.Completion }

func (l inspectionSelection) selection() cli.CommandSelection {
	return l.value.Selection.Command
}

func (l completionSelection) selection() cli.CommandSelection {
	return l.value.Selection
}

// Argument-form allocation is published only after input acquisition and
// ownership scanning reach the allocation phase. Ready also covers successful
// terminal actions that intentionally bypass allocation. An unrelated later
// Diagnostic limit cannot erase this earlier evidence.
func allocationReached(inspection cli.Inspection) bool {
	command, ok := inspection.Commands[inspection.Selection.Command.Selected]
	if !ok {
		return false
	}
	switch command.ArgumentFormSelection.Outcome {
	case cli.ArgumentFormSelectionNoForms, cli.ArgumentFormSelectionNoMatch,
		cli.ArgumentFormSelectionRejected, cli.ArgumentFormSelectionSelected,
		cli.ArgumentFormSelectionAmbiguous, cli.ArgumentFormSelectionBlocked,
		cli.ArgumentFormSelectionFailed:
		return true
	default:
		return false
	}
}

// Selection closure needs the completed routing frontier, not candidate or
// Diagnostic population closure. Run is published only after recognition closes;
// a retained explicit action on a rejected prefix does not establish that fact.
func (l inspectionSelection) complete() bool {
	selection := l.selection()
	if selection.Root == 0 {
		return false
	}
	if selection.Selected == 0 {
		return false
	}
	if len(selection.Path) == 0 {
		return false
	}

	if l.value.Status != cli.InspectionStatusReady {
		if l.value.Selection.Action.Selected != cli.InvocationActionRun && !allocationReached(l.value) {
			return false
		}
	}
	for _, id := range selection.Path {
		command, ok := l.value.Commands[id]
		if !ok || command.NamespaceCompleteness != cli.CommandNamespaceComplete {
			return false
		}
	}
	terminal := l.value.Commands[selection.Selected]
	if l.value.Status != cli.InspectionStatusReady {
		if terminal.DefaultSelection.Outcome == cli.DefaultCommandSelectionUnknown && len(terminal.CommandDefaults) != 0 {
			return false
		}
	}
	return true
}

// A published owner-local result can exclude a default even if routing never
// completed. The actual selection step remains the evidence of selection.
func (l inspectionSelection) defaultComplete(id cli.CommandDefaultID) bool {
	if record, ok := l.value.CommandDefaults[id]; ok {
		if owner, ok := l.value.Commands[record.Parent]; ok {
			switch owner.DefaultSelection.Outcome {
			case cli.DefaultCommandSelectionNone, cli.DefaultCommandSelectionAmbiguous, cli.DefaultCommandSelectionBlocked:
				return true
			case cli.DefaultCommandSelectionSelected:
				if owner.DefaultSelection.Selected != id {
					return true
				}
			case cli.DefaultCommandSelectionUnknown, cli.DefaultCommandSelectionNotEvaluated:
				// The owner did not settle default selection.
			}
		}
	}
	return l.complete()
}

func (l completionSelection) defaultComplete(_ cli.CommandDefaultID) bool {
	return l.complete()
}

func (l completionSelection) complete() bool {
	selection := l.selection()
	// Candidate retention is independent of prefix selection. Partial marks
	// unresolved analysis; Truncated is set by candidate/contribution limits.
	return !l.value.Partial && selection.Root != 0 && selection.Selected != 0 && len(selection.Path) != 0
}

func (l inspectionSelection) entry(state CommandEntryLocator) resolution[cli.CommandEntryID] {
	if l.value.Commands == nil || l.value.CommandEntries == nil {
		r := resolution[cli.CommandEntryID]{
			status: resolutionNotProvable,
			detail: evaluationText("operation does not expose the command-entry lookup domain"),
		}
		return r
	}
	resolved := state.inspectionRecord(l.value)
	return resolved.project(resolved.value.ID, resolved.subject)
}

func (completionSelection) entry(_ CommandEntryLocator) resolution[cli.CommandEntryID] {
	r := resolution[cli.CommandEntryID]{
		status: resolutionNotProvable,
		detail: evaluationText("operation does not expose the command-entry lookup domain"),
	}
	return r
}

func (l inspectionSelection) commandDefault(state CommandDefaultLocator) resolution[cli.CommandDefaultID] {
	if l.value.Commands == nil || l.value.CommandDefaults == nil {
		r := resolution[cli.CommandDefaultID]{
			status: resolutionNotProvable,
			detail: evaluationText("operation does not expose the command-default lookup domain"),
		}
		return r
	}
	resolved := state.inspectionMember(l.value)
	return resolved.project(resolved.value.ID, resolved.subject)
}

func (completionSelection) commandDefault(_ CommandDefaultLocator) resolution[cli.CommandDefaultID] {
	r := resolution[cli.CommandDefaultID]{
		status: resolutionNotProvable,
		detail: evaluationText("operation does not expose the command-default lookup domain"),
	}
	return r
}

func (l inspectionSelection) command(state CommandLocator) resolution[cli.CommandID] {
	return state.admittedID(l.value)
}

func (completionSelection) command(state CommandLocator) resolution[cli.CommandID] {
	if exact, ok := state.coordinate.(*commandByID); ok {
		r := resolution[cli.CommandID]{
			value:  exact.id,
			status: resolutionFound,
		}
		return r
	}
	r := resolution[cli.CommandID]{
		status: resolutionNotProvable,
		detail: evaluationText("operation does not expose the command lookup domain"),
	}
	return r
}

func (l inspectionSelection) commandWitness(_ CommandLocator, id cli.CommandID) evaluationField {
	return inspectionCommandWitness(id, l.value)
}

func (completionSelection) commandWitness(state CommandLocator, _ cli.CommandID) evaluationField {
	return state.label()
}

func (l inspectionSelection) origin(state InputOriginLocator) resolution[cli.InputOriginID] {
	return state.admittedID(l.value)
}

func (l completionSelection) origin(state InputOriginLocator) resolution[cli.InputOriginID] {
	return state.selectionID(l.value.Origins)
}

// Validate every authored coordinate before comparing the observed prefix.
// An omitted step cannot turn a malformed coordinate into an unknown fact.
func (l SelectionStepLocator) invalidDetail() evaluationField {
	if l.cause == nil {
		return evaluationText("invalid selection-step locator")
	}
	if detail := l.cause.invalidDetail(); detail != nil {
		return detail
	}
	if l.origin.coordinate != nil && !l.origin.valid() {
		return evaluationText("invalid origin locator")
	}
	for _, command := range l.commands {
		if !command.valid() {
			return observed(subjectCommand, observationInvalidLocator)
		}
	}
	return nil
}

// Keep a resolved cause separate from the observed step. A later unresolved
// operand takes precedence over any recorded ordinary sequence difference.
type selectionCauseIdentity struct {
	kind           cli.CommandSelectionStepKind
	entry          cli.CommandEntryID
	commandDefault cli.CommandDefaultID
}

func (e selectionSteps) evaluate(lookup selectionLookup) evaluationResult {
	selection := lookup.selection()
	difference := provedResult
	for i, state := range e.steps {
		var observed *cli.CommandSelectionStep
		if i < len(selection.Steps) {
			observed = &selection.Steps[i]
		}
		name := evaluationText("selection step")
		subject := subjectAt(name, i)
		mismatch, failure := state.compare(subject, observed, lookup)
		if failure.status != evaluationProved {
			return failure
		}
		if difference.status == evaluationProved && mismatch.status != evaluationProved {
			difference = mismatch
		}
	}
	if difference.status != evaluationProved {
		return difference
	}
	if len(selection.Steps) > len(e.steps) {
		witness := evaluationText("selection steps")
		return orderDifference(witness, "steps", len(e.steps), len(selection.Steps), nil)
	}
	if !lookup.complete() {
		label := evaluationText("selection steps")
		expected := evaluationText("complete selection steps")
		actual := evaluationText("command selection is unresolved")
		return notProvableResult(label, expected, actual)
	}
	if len(selection.Steps) == len(e.steps) {
		return provedResult
	}
	witness := evaluationText("selection steps")
	return orderDifference(witness, "steps", len(e.steps), len(selection.Steps), nil)
}

func (c selectionEntryCause) invalidDetail() evaluationField {
	if !c.entry.valid() {
		return evaluationText("invalid command-entry locator")
	}
	return nil
}

func (c selectionEntryCause) resolve(lookup selectionLookup) resolution[selectionCauseIdentity] {
	var r resolution[cli.CommandEntryID]
	if id, exact := c.entry.exactID(); exact {
		r.status = resolutionFound
		r.value = id
	} else {
		r = lookup.entry(c.entry)
	}
	cause := selectionCauseIdentity{
		kind:  cli.CommandSelectionStepEntry,
		entry: r.value,
	}
	return r.project(cause, r.subject)
}

func (c selectionDefaultCause) invalidDetail() evaluationField {
	if !c.commandDefault.valid() {
		return evaluationText("invalid command default locator")
	}
	return nil
}

func (c selectionDefaultCause) resolve(lookup selectionLookup) resolution[selectionCauseIdentity] {
	var r resolution[cli.CommandDefaultID]
	if coordinate, exact := c.commandDefault.coordinate.(commandDefaultExactID); exact {
		r.status = resolutionFound
		r.value = coordinate.id
	} else {
		r = lookup.commandDefault(c.commandDefault)
	}
	cause := selectionCauseIdentity{
		kind:           cli.CommandSelectionStepDefault,
		commandDefault: r.value,
	}
	return r.project(cause, r.subject)
}

// A nil observed step means that no corresponding step was returned. Resolve
// all independent coordinates anyway; compare only real observed records.
func (l SelectionStepLocator) compare(subject evaluationField, step *cli.CommandSelectionStep, lookup selectionLookup) (evaluationResult, evaluationResult) {
	difference := provedResult
	cause := l.cause.resolve(lookup)
	if cause.status != resolutionFound {
		cause.subject = subject
		expected := evaluationText("configured selection cause")
		failure := cause.failure(expected)
		return difference, failure
	}
	if step != nil && !cause.value.matches(*step) {
		requirement := evaluationText("configured selection cause")
		detail := evaluationText("different selection cause identity")
		difference = disprovedResult(subject, requirement, detail)
	}
	if l.origin.coordinate != nil {
		origin := lookup.origin(l.origin)
		if origin.status != resolutionFound {
			origin.subject = subject
			expected := evaluationText("configured origin")
			failure := origin.failure(expected)
			return difference, failure
		}
		if step != nil && step.Input != origin.value && difference.status == evaluationProved {
			requirement := evaluationText("configured origin identity")
			detail := evaluationText("different selected origin identity")
			difference = disprovedResult(subject, requirement, detail)
		}
	}
	if l.commands != nil {
		var actual []cli.CommandID
		if step != nil {
			actual = step.Commands
		}
		resolve := func(state CommandLocator) resolution[cli.CommandID] {
			r := lookup.command(state)
			label := state.label()
			r.subject = relationCoordinate(label)
			return r
		}
		comparison := compareOrder(actual, l.commands, resolve)
		if comparison.unresolved != nil {
			requirement := evaluationText("configured selected commands")
			failure := comparison.compareAs(subject, requirement, "commands")
			return difference, failure
		}
		if step != nil && difference.status == evaluationProved && !comparison.matches() {
			requirement := evaluationText("configured selected commands")
			difference = comparison.compareAs(subject, requirement, "commands")
		}
	}
	return difference, provedResult
}

// InvocationActionUnknown is the absence of an authoritative action selection, not a selected
// action. Neither a locator for it nor an observed value of it can prove presence or absence.
func (l InvocationActionLocator) authoritative(selection cli.InvocationActionSelection) bool {
	return l.valid && l.action != cli.InvocationActionUnknown && selection.Selected != cli.InvocationActionUnknown
}

const actionSelectionGap = evaluationText("invocation action selection is not authoritative")

func evaluateCommandDefaultSelection(id cli.CommandDefaultID, selected bool, lookup selectionLookup) evaluationResult {
	if id == 0 {
		subject := evaluationText("command default")
		text := selectionPresenceWord(selected)
		requirement := evaluationText(text)
		actual := evaluationText("invalid command-default locator")
		return disprovedResult(subject, requirement, actual)
	}
	var found bool
	for _, step := range lookup.selection().Steps {
		if step.Kind == cli.CommandSelectionStepDefault && step.Default == id {
			found = true
			break
		}
	}
	if !found && !lookup.defaultComplete(id) {
		subject := evaluationText("command default")
		text := selectionPresenceWord(selected)
		requirement := evaluationText(text)
		actual := evaluationText("default selection is unresolved")
		return notProvableResult(subject, requirement, actual)
	}
	if found == selected {
		return provedResult
	}
	subject := evaluationText("command default")
	text := selectionPresenceWord(selected)
	requirement := evaluationText(text)
	actual := evaluationText("selection steps do not match expectation")
	return disprovedResult(subject, requirement, actual)
}

func (commandDefaultOutcome) inspectionExpectation()      {}
func (commandArgumentFormOutcome) inspectionExpectation() {}

func (e commandDefaultOutcome) evaluateInspection(inspection cli.Inspection) evaluationResult {
	command := e.command.inspection(inspection)
	text := fmt.Sprintf("default selection outcome %v", e.outcome)
	expected := evaluationText(text)
	if command.status != resolutionFound {
		return command.failure(expected)
	}
	actual := command.value.DefaultSelection.Outcome
	if actual == e.outcome {
		return provedResult
	}
	seen := fmt.Sprintf("default selection outcome %v", actual)
	detail := evaluationText(seen)
	return disprovedResult(command.subject, expected, detail)
}

func (e commandDefaultOutcome) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e commandArgumentFormOutcome) evaluateInspection(inspection cli.Inspection) evaluationResult {
	command := e.command.inspection(inspection)
	text := fmt.Sprintf("argument-form selection outcome %v", e.outcome)
	expected := evaluationText(text)
	if command.status != resolutionFound {
		return command.failure(expected)
	}
	actual := command.value.ArgumentFormSelection.Outcome
	if actual == e.outcome {
		return provedResult
	}
	seen := fmt.Sprintf("argument-form selection outcome %v", actual)
	detail := evaluationText(seen)
	return disprovedResult(command.subject, expected, detail)
}

func (e commandArgumentFormOutcome) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func compareDefaults(actual, memberships []cli.CommandDefaultID, defaults []CommandDefaultLocator, inspection cli.Inspection) orderedComparison[cli.CommandDefaultID] {
	members := make(map[cli.CommandDefaultID]struct{}, len(memberships))
	for _, id := range memberships {
		members[id] = struct{}{}
	}

	resolve := func(state CommandDefaultLocator) resolution[cli.CommandDefaultID] {
		r := state.inspectionID(inspection)
		_, member := members[r.value]
		if r.status == resolutionFound && !member {
			r.status = resolutionInvalid
			r.value = 0
			r.detail = evaluationText("invalid or foreign command-default locator")
		}
		return r
	}
	return compareOrder(actual, defaults, resolve)
}

func defaultSelectionGap(command cli.CommandInspection) evaluationField {
	outcome := command.DefaultSelection.Outcome
	unset := outcome == cli.DefaultCommandSelectionUnknown || outcome == cli.DefaultCommandSelectionNotEvaluated
	incomplete := command.NamespaceCompleteness != cli.CommandNamespaceComplete || len(command.CommandDefaults) != 0
	if unset && incomplete {
		return evaluationText("default selection has no authoritative completed collection")
	}
	return nil
}

func compareForms(actual, memberships []cli.ArgumentFormID, forms []ArgumentFormLocator, inspection cli.Inspection) orderedComparison[cli.ArgumentFormID] {
	members := make(map[cli.ArgumentFormID]struct{}, len(memberships))
	for _, id := range memberships {
		members[id] = struct{}{}
	}

	resolve := func(l ArgumentFormLocator) resolution[cli.ArgumentFormID] {
		r := l.inspectionID(inspection)
		label := l.label()
		r.subject = relationCoordinate(label)
		_, member := members[r.value]
		if r.status == resolutionFound && !member {
			r.status = resolutionInvalid
			r.value = 0
			r.detail = observed(subjectArgumentForm, observationInvalidOrForeignLocator)
		}
		return r
	}

	return compareOrder(actual, forms, resolve)
}

func argumentFormSelectionGap(command cli.CommandInspection) evaluationField {
	outcome := command.ArgumentFormSelection.Outcome
	unset := outcome == cli.ArgumentFormSelectionUnknown || outcome == cli.ArgumentFormSelectionNotEvaluated
	incomplete := command.NamespaceCompleteness != cli.CommandNamespaceComplete || len(command.ArgumentForms) != 0
	if unset && incomplete {
		return evaluationText("argument form selection has no authoritative completed collection")
	}
	return nil
}

func (commandSelection) inspectionExpectation() {}

func (commandSelection) completionExpectation() {}

func (e commandSelection) evaluateInspection(inspection cli.Inspection) evaluationResult {
	lookup := inspectionSelection{
		value: inspection,
	}
	return e.locator.evaluateSelection(e.selected, lookup)
}

func (e commandSelection) evaluateCompletion(result cli.Completion) evaluationResult {
	lookup := completionSelection{
		value: result,
	}
	return e.locator.evaluateSelection(e.selected, lookup)
}

func (e commandSelection) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (selectionPath) inspectionExpectation() {}

func (selectionPath) completionExpectation() {}

func (e selectionPath) evaluateInspection(inspection cli.Inspection) evaluationResult {
	lookup := inspectionSelection{
		value: inspection,
	}
	return e.evaluate(lookup)
}

func (e selectionPath) evaluateCompletion(result cli.Completion) evaluationResult {
	lookup := completionSelection{
		value: result,
	}
	return e.evaluate(lookup)
}

func (selectionSteps) inspectionExpectation() {}

func (selectionSteps) completionExpectation() {}

func (e selectionSteps) evaluateInspection(inspection cli.Inspection) evaluationResult {
	lookup := inspectionSelection{
		value: inspection,
	}
	return e.evaluate(lookup)
}

func (e selectionSteps) evaluateCompletion(result cli.Completion) evaluationResult {
	lookup := completionSelection{
		value: result,
	}
	return e.evaluate(lookup)
}

func (actionSelection) inspectionExpectation() {}

func (e actionSelection) evaluateInspection(inspection cli.Inspection) evaluationResult {
	text := selectionPresenceWord(e.selected)
	expected := evaluationText(text)
	if !e.locator.valid {
		subject := evaluationText("invocation action")
		detail := evaluationText("invalid action locator")
		return disprovedResult(subject, expected, detail)
	}
	selection := inspection.Selection.Action
	if !e.locator.authoritative(selection) {
		subject := evaluationText("invocation action")
		return notProvableResult(subject, expected, actionSelectionGap)
	}
	actual := selection.Selected == e.locator.action
	if actual == e.selected {
		return provedResult
	}
	subject := evaluationText("invocation action")
	seen := fmt.Sprintf("selected action %v", selection.Selected)
	detail := evaluationText(seen)
	return disprovedResult(subject, expected, detail)
}

func (e actionSelection) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (actionTrigger) inspectionExpectation() {}

func (e actionTrigger) evaluateInspection(inspection cli.Inspection) evaluationResult {
	text := fmt.Sprintf("trigger %v", e.trigger)
	expected := evaluationText(text)
	if !e.locator.valid {
		subject := evaluationText("invocation action")
		actual := evaluationText("invalid action locator")
		return disprovedResult(subject, expected, actual)
	}
	selection := inspection.Selection.Action
	if !e.locator.authoritative(selection) {
		subject := evaluationText("invocation action")
		return notProvableResult(subject, expected, actionSelectionGap)
	}
	if selection.Selected != e.locator.action {
		subject := evaluationText("invocation action")
		seen := fmt.Sprintf("selected action %v", selection.Selected)
		actual := evaluationText(seen)
		return disprovedResult(subject, expected, actual)
	}
	if selection.Trigger == e.trigger {
		return provedResult
	}
	subject := evaluationText("invocation action")
	seen := fmt.Sprintf("trigger %v", selection.Trigger)
	actual := evaluationText(seen)
	return disprovedResult(subject, expected, actual)
}

func (e actionTrigger) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (actionOrigin) inspectionExpectation() {}

func (e actionOrigin) evaluateInspection(inspection cli.Inspection) evaluationResult {
	expected := evaluationText("configured trigger origin")
	if !e.action.valid {
		subject := evaluationText("invocation action")
		actual := evaluationText("invalid action locator")
		return disprovedResult(subject, expected, actual)
	}
	if !e.origin.valid() {
		subject := evaluationText("invocation action")
		actual := observed(subjectInputOrigin, observationInvalidLocator)
		return disprovedResult(subject, expected, actual)
	}
	selection := inspection.Selection.Action
	if !e.action.authoritative(selection) {
		subject := evaluationText("invocation action")
		return notProvableResult(subject, expected, actionSelectionGap)
	}
	if selection.Selected != e.action.action {
		subject := evaluationText("invocation action")
		seen := fmt.Sprintf("selected action %v", selection.Selected)
		actual := evaluationText(seen)
		return disprovedResult(subject, expected, actual)
	}
	origin := e.origin.admittedID(inspection)
	if origin.status != resolutionFound {
		origin.subject = evaluationText("invocation action")
		return origin.failure(expected)
	}
	if selection.Input == origin.value {
		return provedResult
	}
	subject := evaluationText("invocation action")
	requirement := evaluationText("configured trigger origin identity")
	actual := evaluationText("different selected trigger origin identity")
	return disprovedResult(subject, requirement, actual)
}

func (e actionOrigin) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func invalidDefaultCollection(command CommandLocator, defaults []CommandDefaultLocator, name string) (evaluationResult, bool) {
	subject := command.label()
	requirement := evaluationText(name + " defaults exactly")
	missing := observed(subjectCommand, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, command); invalid {
		return outcome, true
	}
	detail := observed(subjectCommandDefault, observationInvalidLocator)
	return listFailure(subject, requirement, detail, defaults)
}

func invalidArgumentFormCollection(command CommandLocator, forms []ArgumentFormLocator, name string) (evaluationResult, bool) {
	subject := command.label()
	requirement := evaluationText(name + " argument forms exactly")
	missing := observed(subjectCommand, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, command); invalid {
		return outcome, true
	}
	detail := observed(subjectArgumentForm, observationInvalidLocator)
	return listFailure(subject, requirement, detail, forms)
}

func (e selectionPath) invalid() (evaluationResult, bool) {
	for index, state := range e.commands {
		if !state.valid() {
			subject := evaluationText("selection path")
			want := fmt.Sprintf("command at position %d", index)
			expected := evaluationText(want)
			actual := observed(subjectCommand, observationInvalidLocator)
			outcome := disprovedResult(subject, expected, actual)
			return outcome, true
		}
	}
	return evaluationResult{}, false
}

func (e selectionSteps) invalid() (evaluationResult, bool) {
	for index, state := range e.steps {
		if detail := state.invalidDetail(); detail != nil {
			text := fmt.Sprintf("selection step %d", index)
			subject := evaluationText(text)
			expected := evaluationText("valid locator")
			outcome := disprovedResult(subject, expected, detail)
			return outcome, true
		}
	}
	return evaluationResult{}, false
}

func (e grammarProfileSelection) invalid() (evaluationResult, bool) {
	expected := evaluationText("grammar profile selection")
	return coordinateFailure(e.locator, expected)
}

func (e actionSelectedEntry) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e actionEntrySelected) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e formOutcome) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e formSelected) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e commandDefaultCondition) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e commandDefaultSelected) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e commandEntrySelection) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (c selectionCauseIdentity) matches(step cli.CommandSelectionStep) bool {
	if step.Kind != c.kind {
		return false
	}
	switch c.kind {
	case cli.CommandSelectionStepEntry:
		return step.Entry == c.entry
	case cli.CommandSelectionStepDefault:
		return step.Default == c.commandDefault
	default:
		panic("clitest: invalid selection cause")
	}
}

type commandDefaultCandidates struct {
	command  CommandLocator
	defaults []CommandDefaultLocator
}

func (commandDefaultCandidates) inspectionExpectation() {}
func (e commandDefaultCandidates) invalid() (evaluationResult, bool) {
	return invalidDefaultCollection(e.command, e.defaults, candidateLabel)
}

func (e commandDefaultCandidates) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.command.inspectionRecord(i)
	expected := evaluationText("candidate defaults exactly")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	actual := r.value.DefaultSelection.Candidates
	members := r.value.CommandDefaults
	c := compareDefaults(actual, members, e.defaults, i)
	if c.unresolved != nil {
		return c.compareAs(r.subject, expected, "candidate defaults")
	}
	if gap := defaultSelectionGap(r.value); gap != nil {
		return notProvableResult(r.subject, expected, gap)
	}
	return c.compareAs(r.subject, expected, "candidate defaults")
}

type commandDefaultApplicable struct {
	command  CommandLocator
	defaults []CommandDefaultLocator
}

func (commandDefaultApplicable) inspectionExpectation() {}
func (e commandDefaultApplicable) invalid() (evaluationResult, bool) {
	return invalidDefaultCollection(e.command, e.defaults, "applicable")
}

func (e commandDefaultApplicable) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.command.inspectionRecord(i)
	expected := evaluationText("applicable defaults exactly")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	actual := r.value.DefaultSelection.Applicable
	members := r.value.CommandDefaults
	c := compareDefaults(actual, members, e.defaults, i)
	if c.unresolved != nil {
		return c.compareAs(r.subject, expected, "applicable defaults")
	}
	if gap := defaultSelectionGap(r.value); gap != nil {
		return notProvableResult(r.subject, expected, gap)
	}
	return c.compareAs(r.subject, expected, "applicable defaults")
}

type commandDefaultBlocked struct {
	command  CommandLocator
	defaults []CommandDefaultLocator
}

func (commandDefaultBlocked) inspectionExpectation() {}
func (e commandDefaultBlocked) invalid() (evaluationResult, bool) {
	return invalidDefaultCollection(e.command, e.defaults, blockedLabel)
}

func (e commandDefaultBlocked) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.command.inspectionRecord(i)
	expected := evaluationText("blocked defaults exactly")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	actual := r.value.DefaultSelection.Blocked
	members := r.value.CommandDefaults
	c := compareDefaults(actual, members, e.defaults, i)
	if c.unresolved != nil {
		return c.compareAs(r.subject, expected, "blocked defaults")
	}
	if gap := defaultSelectionGap(r.value); gap != nil {
		return notProvableResult(r.subject, expected, gap)
	}
	return c.compareAs(r.subject, expected, "blocked defaults")
}

type commandArgumentFormMatches struct {
	command CommandLocator
	forms   []ArgumentFormLocator
}

func (commandArgumentFormMatches) inspectionExpectation() {}
func (e commandArgumentFormMatches) invalid() (evaluationResult, bool) {
	return invalidArgumentFormCollection(e.command, e.forms, "matching")
}

func (e commandArgumentFormMatches) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.command.inspectionRecord(i)
	expected := evaluationText("matching argument forms exactly")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	actual := r.value.ArgumentFormSelection.Matches
	members := r.value.ArgumentForms
	c := compareForms(actual, members, e.forms, i)
	if c.unresolved != nil {
		return c.compareAs(r.subject, expected, "matching argument forms")
	}
	if gap := argumentFormSelectionGap(r.value); gap != nil {
		return notProvableResult(r.subject, expected, gap)
	}
	return c.compareAs(r.subject, expected, "matching argument forms")
}

type commandArgumentFormBlocked struct {
	command CommandLocator
	forms   []ArgumentFormLocator
}

func (commandArgumentFormBlocked) inspectionExpectation() {}
func (e commandArgumentFormBlocked) invalid() (evaluationResult, bool) {
	return invalidArgumentFormCollection(e.command, e.forms, blockedLabel)
}

func (e commandArgumentFormBlocked) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.command.inspectionRecord(i)
	expected := evaluationText("blocked argument forms exactly")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	actual := r.value.ArgumentFormSelection.Blocked
	members := r.value.ArgumentForms
	c := compareForms(actual, members, e.forms, i)
	if c.unresolved != nil {
		return c.compareAs(r.subject, expected, "blocked argument forms")
	}
	if gap := argumentFormSelectionGap(r.value); gap != nil {
		return notProvableResult(r.subject, expected, gap)
	}
	return c.compareAs(r.subject, expected, "blocked argument forms")
}

type commandArgumentFormFailed struct {
	command CommandLocator
	forms   []ArgumentFormLocator
}

func (commandArgumentFormFailed) inspectionExpectation() {}
func (e commandArgumentFormFailed) invalid() (evaluationResult, bool) {
	return invalidArgumentFormCollection(e.command, e.forms, "failed")
}

func (e commandArgumentFormFailed) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.command.inspectionRecord(i)
	expected := evaluationText("failed argument forms exactly")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	actual := r.value.ArgumentFormSelection.Failed
	members := r.value.ArgumentForms
	c := compareForms(actual, members, e.forms, i)
	if c.unresolved != nil {
		return c.compareAs(r.subject, expected, "failed argument forms")
	}
	if gap := argumentFormSelectionGap(r.value); gap != nil {
		return notProvableResult(r.subject, expected, gap)
	}
	return c.compareAs(r.subject, expected, "failed argument forms")
}
