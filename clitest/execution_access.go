package clitest

import (
	"slices"
	"strconv"

	"github.com/abstractionsinc/commandment/cli"
)

// ExecutionAccess declares the exact public execution-access relationships and
// facilities expected on one command. Value relationships use ValueLocator
// rather than raw IDs. The zero value expects no execution access.
type ExecutionAccess struct {
	Values         []ValueLocator
	OptionalValues []ValueLocator
	ValueStates    []ValueLocator

	Locale           bool
	CommandSelection bool
	WorkingDirectory bool

	Stdin  bool
	Stdout bool
	Stderr bool
}

// ExecutionAccessExactly snapshots expected and checks the exact command-owned
// execution-access declaration exposed by Schema, Reference, or Inspection.
func (l CommandLocator) ExecutionAccessExactly(expected ExecutionAccess) DeclarationExpectation {
	expected.Values = slices.Clone(expected.Values)
	expected.OptionalValues = slices.Clone(expected.OptionalValues)
	expected.ValueStates = slices.Clone(expected.ValueStates)
	e := commandExecutionAccess{
		command: l,
		access:  expected,
	}
	return e
}

type commandExecutionAccess struct {
	command CommandLocator
	access  ExecutionAccess
}

// All required identities resolve before ordinary differences are reported.
func (e commandExecutionAccess) compare(subject evaluationField, actual cli.ExecutionAccess, resolve func(ValueLocator) resolution[cli.ValueID]) evaluationResult {
	name := evaluationText("execution access")
	subject = qualifySubject(subject, name)
	values := compareOrder(actual.Values, e.access.Values, resolve)
	if values.unresolved != nil {
		member := evaluationText("Values")
		label := qualifySubject(subject, member)
		expected := evaluationText("resolvable expected access")
		return values.unresolved.result(label, expected)
	}
	optional := compareOrder(actual.OptionalValues, e.access.OptionalValues, resolve)
	if optional.unresolved != nil {
		member := evaluationText("OptionalValues")
		label := qualifySubject(subject, member)
		expected := evaluationText("resolvable expected access")
		return optional.unresolved.result(label, expected)
	}
	states := compareOrder(actual.ValueStates, e.access.ValueStates, resolve)
	if states.unresolved != nil {
		member := evaluationText("ValueStates")
		label := qualifySubject(subject, member)
		expected := evaluationText("resolvable expected access")
		return states.unresolved.result(label, expected)
	}
	if !values.matches() {
		name := evaluationText("Values")
		label := qualifySubject(subject, name)
		return values.difference(label, "values")
	}
	if !optional.matches() {
		name := evaluationText("OptionalValues")
		label := qualifySubject(subject, name)
		return optional.difference(label, "optional-values")
	}
	if !states.matches() {
		name := evaluationText("ValueStates")
		label := qualifySubject(subject, name)
		return states.difference(label, "value-states")
	}
	return e.facilities(subject, actual)
}

func (e commandExecutionAccess) facilities(subject evaluationField, actual cli.ExecutionAccess) evaluationResult {
	if e.access.Locale != actual.Locale {
		return facilityMismatch(subject, "Locale", e.access.Locale, actual.Locale)
	}
	if e.access.CommandSelection != actual.CommandSelection {
		return facilityMismatch(subject, "CommandSelection", e.access.CommandSelection, actual.CommandSelection)
	}
	if e.access.WorkingDirectory != actual.WorkingDirectory {
		return facilityMismatch(subject, "WorkingDirectory", e.access.WorkingDirectory, actual.WorkingDirectory)
	}
	if e.access.Stdin != actual.Stdin {
		return facilityMismatch(subject, "Stdin", e.access.Stdin, actual.Stdin)
	}
	if e.access.Stdout != actual.Stdout {
		return facilityMismatch(subject, "Stdout", e.access.Stdout, actual.Stdout)
	}
	if e.access.Stderr != actual.Stderr {
		return facilityMismatch(subject, "Stderr", e.access.Stderr, actual.Stderr)
	}
	return provedResult
}

func facilityMismatch(subject evaluationField, name string, expected, actual bool) evaluationResult {
	field := evaluationText(name)
	subject = qualifySubject(subject, field)
	wantText := strconv.FormatBool(expected)
	want := evaluationText(wantText)
	seenText := strconv.FormatBool(actual)
	seen := evaluationText(seenText)
	return disprovedResult(subject, want, seen)
}

func (commandExecutionAccess) schemaExpectation() {}

func (commandExecutionAccess) referenceExpectation() {}

func (commandExecutionAccess) inspectionExpectation() {}

func (e commandExecutionAccess) evaluateSchema(a *cli.Schema) evaluationResult {
	command := e.command.schemaRecord(a)
	if command.status != resolutionFound {
		expected := evaluationText("execution access")
		return command.failure(expected)
	}
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.schemaID(a)
	}
	return e.compare(command.subject, command.value.Access, resolve)
}

func (e commandExecutionAccess) evaluateReference(a cli.Reference) evaluationResult {
	command := e.command.referenceRecord(a)
	if command.status != resolutionFound {
		expected := evaluationText("execution access")
		return command.failure(expected)
	}
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.referenceID(a)
	}
	return e.compare(command.subject, command.value.Access, resolve)
}

func (e commandExecutionAccess) evaluateInspection(a cli.Inspection) evaluationResult {
	command := e.command.inspectionRecord(a)
	if command.status != resolutionFound {
		expected := evaluationText("execution access")
		return command.failure(expected)
	}
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.inspectionID(a)
	}
	return e.compare(command.subject, command.value.Access, resolve)
}

func (e commandExecutionAccess) invalid() (evaluationResult, bool) {
	command := e.command.label()
	member := evaluationText("execution access")
	subject := qualifySubject(command, member)
	requirement := evaluationText("resolvable expected access")
	missing := observed(subjectCommand, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, e.command); invalid {
		return outcome, true
	}
	for _, list := range []struct {
		name   string
		states []ValueLocator
	}{
		{
			name:   "Values",
			states: e.access.Values,
		},
		{
			name:   "OptionalValues",
			states: e.access.OptionalValues,
		},
		{
			name:   "ValueStates",
			states: e.access.ValueStates,
		},
	} {
		qualifier := evaluationText(list.name)
		label := qualifySubject(subject, qualifier)
		detail := observed(subjectValue, observationInvalidLocator)
		if outcome, invalid := listFailure(label, requirement, detail, list.states); invalid {
			return outcome, true
		}
	}
	return evaluationResult{}, false
}
