package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// EnvironmentInputLocator identifies one environment-input declaration for
// clitest semantic expectation. Its zero value is invalid.
type EnvironmentInputLocator struct {
	_          [0]func()
	coordinate environmentInputCoordinate
}

// EnvironmentInputByID returns a locator for the environment input with the exact public
// EnvironmentInputID within the observation being evaluated.
func EnvironmentInputByID(id cli.EnvironmentInputID) EnvironmentInputLocator {
	coordinate := environmentInputByID{
		id: id,
	}
	locator := EnvironmentInputLocator{
		coordinate: coordinate,
	}
	return locator
}

func (EnvironmentInputLocator) declarationIdentityLocator() {}

func (EnvironmentInputLocator) diagnosticSubject() {}

func (EnvironmentInputLocator) noticeSubject() {}

func (EnvironmentInputLocator) tokenOwner() {}

// Value returns a locator for the public value associated with the located environment input.
func (l EnvironmentInputLocator) Value() ValueLocator {
	state := &valueOfEnvironment{
		environment: l,
	}
	result := ValueLocator{
		coordinate: state,
	}
	return result
}

// Exists returns an expectation that checks the located environment input exists. Positive
// existence may be satisfied by truthful partial output when the subject is present.
func (l EnvironmentInputLocator) Exists() DeclarationExpectation {
	e := environmentInputExistence{
		locator:  l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located environment input does not exist; an
// incomplete observation cannot establish absence.
func (l EnvironmentInputLocator) DoesNotExist() DeclarationExpectation {
	e := environmentInputExistence{
		locator:  l,
		expected: false,
	}
	return e
}

// Sensitive returns an expectation that checks the located environment input is marked sensitive.
// Expectation failure preserves Commandment redaction and does not expose secret material.
func (l EnvironmentInputLocator) Sensitive() DeclarationExpectation {
	value := environmentInputSensitive{
		locator: l,
	}
	return value
}

// Lifecycle returns an expectation that checks the located environment input has the expected
// effective lifecycle state; this is distinct from release-lifecycle metadata.
func (l EnvironmentInputLocator) Lifecycle(v cli.LifecycleState) DeclarationExpectation {
	value := environmentInputLifecycle{
		locator:  l,
		expected: v,
	}
	return value
}

// ReplacedBy returns an expectation that checks the located environment input replacement points
// to the exact declaration identified by v, using public declaration identity rather than
// presentation text.
func (l EnvironmentInputLocator) ReplacedBy(v DeclarationIdentityLocator) DeclarationExpectation {
	value := environmentInputReplacement{
		locator:  l,
		expected: v,
	}
	return value
}

// Available returns an expectation that checks the located environment input is available in the
// applicable public observation.
func (l EnvironmentInputLocator) Available() EffectiveDeclarationExpectation {
	expectation := environmentInputAvailability{
		locator:  l,
		expected: true,
	}
	return expectation
}

// Unavailable returns an expectation that checks the located environment input is unavailable in
// the applicable public observation.
func (l EnvironmentInputLocator) Unavailable() EffectiveDeclarationExpectation {
	expectation := environmentInputAvailability{
		locator:  l,
		expected: false,
	}
	return expectation
}

// Prefix returns a reusable declaration expectation that checks the public prefix mode exposed
// by the located environment-input declaration.
func (l EnvironmentInputLocator) Prefix() DeclarationExpectation {
	e := environmentInputPrefix{
		input:  l,
		prefix: true,
	}
	return e
}

// NotPrefix returns a reusable declaration expectation that checks the located
// environment-input declaration does not use prefix mode.
func (l EnvironmentInputLocator) NotPrefix() DeclarationExpectation {
	e := environmentInputPrefix{
		input:  l,
		prefix: false,
	}
	return e
}

// Delimiter returns a reusable declaration expectation that checks the public delimiter exposed
// by the located environment-input declaration.
func (l EnvironmentInputLocator) Delimiter(expected string) DeclarationExpectation {
	e := environmentInputDelimiter{
		input:     l,
		delimiter: expected,
	}
	return e
}

// Origin returns an expectation that checks the located environment input has the
// framework-established DeclarationOrigin expected.
func (l EnvironmentInputLocator) Origin(expected cli.DeclarationOrigin) DeclarationExpectation {
	e := environmentInputOrigin{
		input:  l,
		origin: expected,
	}
	return e
}

// ReleaseLifecycle returns an expectation that checks the located environment input has the exact
// public release-lifecycle metadata expected.
func (l EnvironmentInputLocator) ReleaseLifecycle(expected cli.ReleaseLifecycle) DeclarationExpectation {
	e := environmentInputRelease{
		input:   l,
		release: expected,
	}
	return e
}

// NotReplaced returns an expectation that checks the located environment input has no public
// declaration-replacement relationship. Incomplete observation cannot manufacture replacement
// absence.
func (l EnvironmentInputLocator) NotReplaced() DeclarationExpectation {
	e := environmentInputNoReplacement{
		input: l,
	}
	return e
}

// ReplacementPresentation returns an expectation that checks the located environment input
// replacement carries the expected public presentation text.
func (l EnvironmentInputLocator) ReplacementPresentation(expected string) DeclarationExpectation {
	e := environmentInputReplacementPresentation{
		input:        l,
		presentation: expected,
	}
	return e
}

// ReplacementTargetDeprecatedDuringMigration returns an expectation that checks the located
// environment input replacement carries the expected migration-deprecation marker.
func (l EnvironmentInputLocator) ReplacementTargetDeprecatedDuringMigration(expected bool) DeclarationExpectation {
	e := environmentInputMigration{
		input:      l,
		deprecated: expected,
	}
	return e
}

// Environment returns a locator for the uniquely resolved environment input named name under the
// located command.
func (l CommandLocator) Environment(name string) EnvironmentInputLocator {
	coordinate := environmentInputByName{
		command: l,
		name:    name,
	}
	state := EnvironmentInputLocator{
		coordinate: coordinate,
	}
	return state
}

// EnvironmentAt returns a locator for the environment input at index in the located command's
// authoritative public environment-input order.
func (l CommandLocator) EnvironmentAt(index int) EnvironmentInputLocator {
	coordinate := environmentInputByIndex{
		command: l,
		index:   index,
	}
	state := EnvironmentInputLocator{
		coordinate: coordinate,
	}
	return state
}

// EnvironmentInputsExactly returns a declaration expectation that checks the command's complete
// environment-input collection by public semantic locator and authoritative order.
func (l CommandLocator) EnvironmentInputsExactly(inputs ...EnvironmentInputLocator) DeclarationExpectation {
	expected := slices.Clone(inputs)
	expectation := commandEnvironmentInputs{
		command: l,
		inputs:  expected,
	}
	return expectation
}

// Exact ID, command-relative name, and command-relative index are disjoint.
type environmentInputCoordinate interface{ environmentInputCoordinate() }

type (
	environmentInputByID   struct{ id cli.EnvironmentInputID }
	environmentInputByName struct {
		command CommandLocator
		name    string
	}
	environmentInputByIndex struct {
		command CommandLocator
		index   int
	}
)

func (environmentInputByID) environmentInputCoordinate()    {}
func (environmentInputByName) environmentInputCoordinate()  {}
func (environmentInputByIndex) environmentInputCoordinate() {}

func (l EnvironmentInputLocator) valid() bool {
	if l.coordinate == nil {
		return false
	}
	switch c := l.coordinate.(type) {
	case environmentInputByID:
		return c.id != 0
	case environmentInputByName:
		return c.command.valid()
	case environmentInputByIndex:
		return c.index >= 0 && c.command.valid()
	default:
		return false
	}
}

func (l EnvironmentInputLocator) parent() CommandLocator {
	if l.coordinate == nil {
		return CommandLocator{}
	}
	switch coordinate := l.coordinate.(type) {
	case environmentInputByName:
		return coordinate.command
	case environmentInputByIndex:
		return coordinate.command
	default:
		return CommandLocator{}
	}
}

func (l EnvironmentInputLocator) exactID() (cli.EnvironmentInputID, bool) {
	c, ok := l.coordinate.(environmentInputByID)
	return c.id, ok
}

type environmentInputAvailability struct {
	locator  EnvironmentInputLocator
	expected bool
}

type commandEnvironmentInputs struct {
	command CommandLocator
	inputs  []EnvironmentInputLocator
}

type (
	environmentInputSensitive struct{ locator EnvironmentInputLocator }
	environmentInputLifecycle struct {
		locator  EnvironmentInputLocator
		expected cli.LifecycleState
	}
)

type environmentInputReplacement struct {
	locator  EnvironmentInputLocator
	expected DeclarationIdentityLocator
}

type environmentInputPrefix struct {
	input  EnvironmentInputLocator
	prefix bool
}

type environmentInputDelimiter struct {
	input     EnvironmentInputLocator
	delimiter string
}

func (l EnvironmentInputLocator) label() evaluationField {
	if l.coordinate == nil {
		return subjectEnvironmentInput
	}
	switch coordinate := l.coordinate.(type) {
	case environmentInputByID:
		field := locatorIDField{
			noun:   subjectEnvironmentInput,
			prefix: "environment input id",
			value:  uint64(coordinate.id),
		}
		return field
	case environmentInputByName:
		command := coordinate.command.label()
		name := evaluationText("environment")
		input := subjectNamed(name, coordinate.name)
		return qualifySubject(command, input)
	case environmentInputByIndex:
		command := coordinate.command.label()
		text := fmt.Sprintf("environment input %d", coordinate.index)
		input := evaluationText(text)
		return qualifySubject(command, input)
	default:
		return subjectEnvironmentInput
	}
}

func (l EnvironmentInputLocator) schema(schema *cli.Schema) resolution[cli.EnvironmentInputSchema] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.EnvironmentInputSchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.schemaRecord(schema)
}

func (l EnvironmentInputLocator) schemaRecord(schema *cli.Schema) resolution[cli.EnvironmentInputSchema] {
	label := l.label()
	if schema == nil {
		detail := observed(subjectEnvironmentInput, observationInvalidLocator)
		r := resolution[cli.EnvironmentInputSchema]{
			subject: label,
			detail:  detail,
		}
		return r
	}
	if coordinate, ok := l.coordinate.(environmentInputByID); ok {
		return declaredRecord(schema.EnvironmentInputs, coordinate.id, label, subjectEnvironmentInput)
	}
	commandLocator := l.parent()
	command := commandLocator.schemaRecord(schema)
	if command.status != resolutionFound {
		return command.project(cli.EnvironmentInputSchema{}, label)
	}
	ids := schemaEnvironmentOrder(command.value.Values, schema.Values)
	selected := l.selectSchema(ids, schema)
	selected.subject = label
	if selected.status != resolutionFound {
		return selected.project(cli.EnvironmentInputSchema{}, label)
	}
	if selected.value == 0 {
		detail := observed(subjectEnvironmentInput, observationInvalidLocator)
		r := resolution[cli.EnvironmentInputSchema]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
	missing := evaluationText("environment-input relationship points to missing detail")
	return relatedRecord(schema.EnvironmentInputs, selected, missing)
}

func (l EnvironmentInputLocator) reference(reference cli.Reference) resolution[cli.EnvironmentInputReference] {
	if invalidSubject, invalidDetail := l.invalid(); invalidDetail != nil {
		r := resolution[cli.EnvironmentInputReference]{
			status:  resolutionInvalid,
			subject: invalidSubject,
			detail:  invalidDetail,
		}
		return r
	}
	return l.referenceRecord(reference)
}

func (l EnvironmentInputLocator) referenceRecord(reference cli.Reference) resolution[cli.EnvironmentInputReference] {
	label := l.label()
	if coordinate, ok := l.coordinate.(environmentInputByID); ok {
		return declaredRecord(reference.EnvironmentInputs, coordinate.id, label, subjectEnvironmentInput)
	}
	commandLocator := l.parent()
	command := commandLocator.referenceRecord(reference)
	if command.status != resolutionFound {
		return command.project(cli.EnvironmentInputReference{}, label)
	}
	ids := referenceEnvironmentOrder(command.value.Values, reference.Values)
	selected := l.selectReference(ids, reference)
	selected.subject = label
	if selected.status != resolutionFound {
		return selected.project(cli.EnvironmentInputReference{}, label)
	}
	if selected.value == 0 {
		detail := observed(subjectEnvironmentInput, observationInvalidLocator)
		r := resolution[cli.EnvironmentInputReference]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
	missing := evaluationText("environment-input relationship points to missing detail")
	return relatedRecord(reference.EnvironmentInputs, selected, missing)
}

func (l EnvironmentInputLocator) inspection(i cli.Inspection) resolution[cli.EnvironmentInputInspection] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.EnvironmentInputInspection]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.inspectionRecord(i)
}

func (l EnvironmentInputLocator) inspectionRecord(i cli.Inspection) resolution[cli.EnvironmentInputInspection] {
	var r resolution[cli.EnvironmentInputInspection]
	label := l.label()
	if coordinate, ok := l.coordinate.(environmentInputByID); ok {
		value, ok := i.EnvironmentInputs[coordinate.id]
		if ok {
			r = resolution[cli.EnvironmentInputInspection]{
				status:  resolutionFound,
				value:   value,
				subject: label,
			}
			return r
		}
		if detail := catalogGap(i); detail != nil {
			r = resolution[cli.EnvironmentInputInspection]{
				status:  resolutionNotProvable,
				subject: label,
				detail:  detail,
			}
			return r
		}
		detail := observed(subjectEnvironmentInput, observationAbsent)
		r = resolution[cli.EnvironmentInputInspection]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	}
	parent := l.parent()
	command := parent.inspectionRecord(i)
	if command.status != resolutionFound {
		return command.project(cli.EnvironmentInputInspection{}, label)
	}
	if _, ok := l.coordinate.(environmentInputByIndex); ok {
		detail := evaluationText("inspection does not expose authoritative command environment-input order")
		r = resolution[cli.EnvironmentInputInspection]{
			status:  resolutionNotProvable,
			subject: label,
			detail:  detail,
		}
		return r
	}
	byName, ok := l.coordinate.(environmentInputByName)
	if !ok {
		panic("clitest: unexpected environment-input coordinate")
	}
	var first cli.EnvironmentInputInspection
	var count int
	for _, value := range i.EnvironmentInputs {
		if !effectiveEnvironmentInput(value, command.value) {
			continue
		}
		if value.Name != byName.name {
			continue
		}
		if count == 0 {
			first = value
		}
		count++
	}
	complete := bodyRetained(command.value.ID, i)
	if count == 1 && !complete {
		r := resolution[cli.EnvironmentInputInspection]{
			status:  resolutionNotProvable,
			subject: label,
			detail:  evaluationText("environment-name uniqueness is not established for a supporting command record"),
		}
		return r
	}
	absent := observed(subjectEnvironmentInput, observationAbsent)
	incomplete := evaluationText("environment-input namespace is incomplete")
	ambiguous := evaluationText("environment name is ambiguous")
	var gap evaluationField
	if !complete {
		gap = incomplete
	}
	return retainedMatch(first, count, label, absent, gap, ambiguous)
}

//nolint:dupl // Typed semantic-family code intentionally remains direct; generic callback or mode abstractions would recreate the rejected universal proof machinery.
//nolint:dupl // Separate public artifacts resolve their own environment-input relationships directly.
func (l EnvironmentInputLocator) selectSchema(ids []cli.EnvironmentInputID, schema *cli.Schema) resolution[cli.EnvironmentInputID] {
	subject := l.label()
	switch coordinate := l.coordinate.(type) {
	case environmentInputByIndex:
		if coordinate.index < 0 {
			detail := observed(subjectEnvironmentInput, observationInvalidLocator)
			r := resolution[cli.EnvironmentInputID]{
				subject: subject,
				detail:  detail,
			}
			return r
		}
		if coordinate.index < len(ids) {
			r := resolution[cli.EnvironmentInputID]{
				value:   ids[coordinate.index],
				status:  resolutionFound,
				subject: subject,
			}
			return r
		}
		detail := observed(subjectEnvironmentInput, observationAbsent)
		r := resolution[cli.EnvironmentInputID]{
			status:  resolutionAbsent,
			subject: subject,
			detail:  detail,
		}
		return r
	case environmentInputByName:
		var first cli.EnvironmentInputID
		var count int
		var missingDetail bool
		for _, id := range ids {
			value, ok := schema.EnvironmentInputs[id]
			if !ok {
				missingDetail = true
				continue
			}
			if value.Name == coordinate.name {
				if count == 0 {
					first = id
				}
				count++
			}
		}
		field := cardinalityField{
			name:  "matches environment-name IDs",
			count: count,
		}
		var gap evaluationField
		if missingDetail {
			gap = evaluationText("environment-input lookup domain is incomplete")
		}
		absent := observed(subjectEnvironmentInput, observationAbsent)
		return retainedMatch(first, count, subject, absent, gap, field)
	default:
		detail := observed(subjectEnvironmentInput, observationInvalidLocator)
		r := resolution[cli.EnvironmentInputID]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
}

//nolint:dupl // Separate public artifacts resolve their own environment-input relationships directly.
func (l EnvironmentInputLocator) selectReference(ids []cli.EnvironmentInputID, reference cli.Reference) resolution[cli.EnvironmentInputID] {
	subject := l.label()
	switch coordinate := l.coordinate.(type) {
	case environmentInputByIndex:
		if coordinate.index < 0 {
			detail := observed(subjectEnvironmentInput, observationInvalidLocator)
			r := resolution[cli.EnvironmentInputID]{
				subject: subject,
				detail:  detail,
			}
			return r
		}
		if coordinate.index < len(ids) {
			r := resolution[cli.EnvironmentInputID]{
				value:   ids[coordinate.index],
				status:  resolutionFound,
				subject: subject,
			}
			return r
		}
		detail := observed(subjectEnvironmentInput, observationAbsent)
		r := resolution[cli.EnvironmentInputID]{
			status:  resolutionAbsent,
			subject: subject,
			detail:  detail,
		}
		return r
	case environmentInputByName:
		var first cli.EnvironmentInputID
		var count int
		var missingDetail bool
		for _, id := range ids {
			value, ok := reference.EnvironmentInputs[id]
			if !ok {
				missingDetail = true
				continue
			}
			if value.Name == coordinate.name {
				if count == 0 {
					first = id
				}
				count++
			}
		}
		field := cardinalityField{
			name:  "matches environment-name IDs",
			count: count,
		}
		var gap evaluationField
		if missingDetail {
			gap = evaluationText("environment-input lookup domain is incomplete")
		}
		absent := observed(subjectEnvironmentInput, observationAbsent)
		return retainedMatch(first, count, subject, absent, gap, field)
	default:
		detail := observed(subjectEnvironmentInput, observationInvalidLocator)
		r := resolution[cli.EnvironmentInputID]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
}

func schemaEnvironmentOrder(valueIDs []cli.ValueID, values map[cli.ValueID]cli.ValueSchema) []cli.EnvironmentInputID {
	var out []cli.EnvironmentInputID
	for _, vid := range valueIDs {
		if v, ok := values[vid]; ok {
			out = append(out, v.EnvironmentInputs...)
		}
	}
	return out
}

func referenceEnvironmentOrder(valueIDs []cli.ValueID, values map[cli.ValueID]cli.ValueReference) []cli.EnvironmentInputID {
	var out []cli.EnvironmentInputID
	for _, vid := range valueIDs {
		if v, ok := values[vid]; ok {
			out = append(out, v.EnvironmentInputs...)
		}
	}
	return out
}

// The map contains support records as well as effective environment inputs.
// Match the producer's effective owner/profile rule, independently of availability.
func effectiveEnvironmentInput(input cli.EnvironmentInputInspection, owner cli.CommandInspection) bool {
	return input.Command == owner.ID && (input.Profile == 0 || input.Profile == owner.Profile)
}

func compareEnvironmentOrder(actual, expected []cli.EnvironmentInputID) evaluationResult {
	if slices.Equal(actual, expected) {
		return provedResult
	}
	subject := evaluationText("command environment inputs")
	want := evaluationText("authoritative ordered semantic inputs")
	seen := evaluationText("different semantic input sequence")
	return disprovedResult(subject, want, seen)
}

func compareEnvironmentMembership(actual, expected []cli.EnvironmentInputID) evaluationResult {
	if len(actual) != len(expected) {
		subject := evaluationText("command environment inputs")
		wantText := fmt.Sprintf("exactly %d semantic inputs", len(expected))
		seenText := fmt.Sprintf("%d inputs", len(actual))
		want := evaluationText(wantText)
		seen := evaluationText(seenText)
		return disprovedResult(subject, want, seen)
	}
	actualSet := make(map[cli.EnvironmentInputID]struct{}, len(actual))
	for _, id := range actual {
		actualSet[id] = struct{}{}
	}
	seen := make(map[cli.EnvironmentInputID]struct{}, len(expected))
	for index, id := range expected {
		if _, duplicate := seen[id]; duplicate {
			subject := evaluationText("command environment inputs")
			want := evaluationText("distinct semantic inputs")
			text := fmt.Sprintf("duplicate expected input at position %d", index)
			seen := evaluationText(text)
			return disprovedResult(subject, want, seen)
		}
		seen[id] = struct{}{}
		if _, ok := actualSet[id]; !ok {
			subject := evaluationText("command environment inputs")
			want := evaluationText("exact semantic membership")
			text := fmt.Sprintf("expected input at position %d is not owned by command", index)
			seen := evaluationText(text)
			return disprovedResult(subject, want, seen)
		}
	}
	return provedResult
}

func (environmentInputAvailability) referenceExpectation() {}

func (environmentInputAvailability) inspectionExpectation() {}

func (e environmentInputAvailability) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	return r.boolean("available", e.expected, r.value.Available)
}

func (e environmentInputAvailability) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	return r.boolean("available", e.expected, r.value.Available)
}

func (e environmentInputAvailability) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandEnvironmentInputs) schemaExpectation() {}

func (commandEnvironmentInputs) referenceExpectation() {}

func (commandEnvironmentInputs) inspectionExpectation() {}

func (e commandEnvironmentInputs) evaluateSchema(schema *cli.Schema) evaluationResult {
	subject := evaluationText("command environment inputs")
	requirement := evaluationText("exact semantic membership")
	command := e.command.schemaRecord(schema)
	if command.status != resolutionFound {
		command.subject = subject
		return command.declarationFailure(requirement)
	}
	actual := schemaEnvironmentOrder(command.value.Values, schema.Values)
	expected := make([]cli.EnvironmentInputID, len(e.inputs))
	for index, state := range e.inputs {
		resolved := state.schemaRecord(schema)
		if resolved.status != resolutionFound {
			resolved.subject = subject
			return resolved.declarationFailure(requirement)
		}
		expected[index] = resolved.value.ID
	}
	return compareEnvironmentOrder(actual, expected)
}

func (e commandEnvironmentInputs) evaluateReference(reference cli.Reference) evaluationResult {
	subject := evaluationText("command environment inputs")
	requirement := evaluationText("exact semantic membership")
	command := e.command.referenceRecord(reference)
	if command.status != resolutionFound {
		command.subject = subject
		return command.declarationFailure(requirement)
	}
	actual := referenceEnvironmentOrder(command.value.Values, reference.Values)
	expected := make([]cli.EnvironmentInputID, len(e.inputs))
	for index, state := range e.inputs {
		resolved := state.referenceRecord(reference)
		if resolved.status != resolutionFound {
			resolved.subject = subject
			return resolved.declarationFailure(requirement)
		}
		expected[index] = resolved.value.ID
	}
	return compareEnvironmentOrder(actual, expected)
}

func (e commandEnvironmentInputs) evaluateInspection(inspection cli.Inspection) evaluationResult {
	subject := evaluationText("command environment inputs")
	requirement := evaluationText("exact semantic membership")
	command := e.command.inspectionRecord(inspection)
	if command.status != resolutionFound {
		command.subject = subject
		return command.declarationFailure(requirement)
	}
	if !bodyRetained(command.value.ID, inspection) {
		detail := evaluationText("environment-input membership is unavailable for a supporting command record")
		return notProvableResult(subject, requirement, detail)
	}
	var actual []cli.EnvironmentInputID
	for id, input := range inspection.EnvironmentInputs {
		if effectiveEnvironmentInput(input, command.value) {
			actual = append(actual, id)
		}
	}
	expected := make([]cli.EnvironmentInputID, len(e.inputs))
	for index, state := range e.inputs {
		resolved := state.inspectionRecord(inspection)
		if resolved.status != resolutionFound {
			resolved.subject = subject
			return resolved.declarationFailure(requirement)
		}
		expected[index] = resolved.value.ID
	}
	return compareEnvironmentMembership(actual, expected)
}

func (e commandEnvironmentInputs) invalid() (evaluationResult, bool) {
	return e.command.collectionFailure("environment inputs", subjectEnvironmentInput, e.inputs)
}

func (environmentInputSensitive) schemaExpectation() {}

func (environmentInputSensitive) referenceExpectation() {}

func (environmentInputSensitive) inspectionExpectation() {}

func (e environmentInputSensitive) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	return r.boolValue(requirementSensitive, true, r.value.Sensitive)
}

func (e environmentInputSensitive) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	return r.boolValue(requirementSensitive, true, r.value.Sensitive)
}

func (e environmentInputSensitive) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	return r.boolValue(requirementSensitive, true, r.value.Sensitive)
}

func (e environmentInputSensitive) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (environmentInputLifecycle) schemaExpectation() {}

func (environmentInputLifecycle) referenceExpectation() {}

func (environmentInputLifecycle) inspectionExpectation() {}

func (e environmentInputLifecycle) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e environmentInputLifecycle) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e environmentInputLifecycle) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e environmentInputLifecycle) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (environmentInputReplacement) schemaExpectation() {}

func (environmentInputReplacement) referenceExpectation() {}

func (environmentInputReplacement) inspectionExpectation() {}

func (e environmentInputReplacement) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schemaRecord(schema)
	replacement := r.project(r.value.Replacement, r.subject)
	return schemaReplacement(replacement, e.expected, schema)
}

func (e environmentInputReplacement) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.referenceRecord(reference)
	replacement := r.project(r.value.Replacement, r.subject)
	return referenceReplacement(replacement, e.expected, reference)
}

func (e environmentInputReplacement) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionRecord(inspection)
	replacement := r.project(r.value.Replacement, r.subject)
	return inspectionReplacement(replacement, e.expected, inspection)
}

func (environmentInputPrefix) schemaExpectation() {}

func (e environmentInputPrefix) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.input.schema(s)
	expected := evaluationText("prefix")
	actual := r.value.Prefix
	return r.boolValue(expected, e.prefix, actual)
}

func (environmentInputPrefix) referenceExpectation() {}

func (e environmentInputPrefix) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.input.reference(ref)
	expected := evaluationText("prefix")
	actual := r.value.Prefix
	return r.boolValue(expected, e.prefix, actual)
}

func (environmentInputPrefix) inspectionExpectation() {}

func (e environmentInputPrefix) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.input.inspection(i)
	expected := evaluationText("prefix")
	actual := r.value.Prefix
	return r.boolValue(expected, e.prefix, actual)
}

func (environmentInputPrefix) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (environmentInputDelimiter) schemaExpectation() {}

func (e environmentInputDelimiter) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.input.schema(s)
	name := evaluationText("delimiter")
	value := r.project(r.value.Delimiter, r.subject)
	return compareQuoted(value, name, e.delimiter)
}

func (environmentInputDelimiter) referenceExpectation() {}

func (e environmentInputDelimiter) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.input.reference(ref)
	name := evaluationText("delimiter")
	value := r.project(r.value.Delimiter, r.subject)
	return compareQuoted(value, name, e.delimiter)
}

func (environmentInputDelimiter) inspectionExpectation() {}

func (e environmentInputDelimiter) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.input.inspection(i)
	name := evaluationText("delimiter")
	value := r.project(r.value.Delimiter, r.subject)
	return compareQuoted(value, name, e.delimiter)
}

func (environmentInputDelimiter) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (l EnvironmentInputLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectEnvironmentInput, observationInvalidLocator)
	return label, detail
}

func (e environmentInputReplacement) invalid() (evaluationResult, bool) {
	subject := e.locator.label()
	requirement := operandRequirement(requirementRequestedReplacement, e.expected)
	missing := observed(subjectEnvironmentInput, observationInvalidLocator)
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

type environmentInputExistence struct {
	locator  EnvironmentInputLocator
	expected bool
}

func (environmentInputExistence) schemaExpectation() {}

func (environmentInputExistence) referenceExpectation() {}

func (environmentInputExistence) inspectionExpectation() {}

func (e environmentInputExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schemaRecord(schema)
	return r.existence(e.expected)
}

func (e environmentInputExistence) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.referenceRecord(reference)
	return r.existence(e.expected)
}

func (e environmentInputExistence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionRecord(inspection)
	return r.existence(e.expected)
}

func (e environmentInputExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.locator, requirement)
}

type environmentInputOrigin struct {
	input  EnvironmentInputLocator
	origin cli.DeclarationOrigin
}

func (environmentInputOrigin) schemaExpectation()     {}
func (environmentInputOrigin) referenceExpectation()  {}
func (environmentInputOrigin) inspectionExpectation() {}

func (environmentInputOrigin) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e environmentInputOrigin) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.input.schema(s)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

func (e environmentInputOrigin) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.input.reference(ref)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

func (e environmentInputOrigin) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.input.inspection(i)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

type environmentInputRelease struct {
	input   EnvironmentInputLocator
	release cli.ReleaseLifecycle
}

func (environmentInputRelease) schemaExpectation()     {}
func (environmentInputRelease) referenceExpectation()  {}
func (environmentInputRelease) inspectionExpectation() {}

func (environmentInputRelease) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e environmentInputRelease) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.input.schema(s)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

func (e environmentInputRelease) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.input.reference(ref)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

func (e environmentInputRelease) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.input.inspection(i)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

type environmentInputNoReplacement struct {
	input EnvironmentInputLocator
}

func (environmentInputNoReplacement) schemaExpectation()     {}
func (environmentInputNoReplacement) referenceExpectation()  {}
func (environmentInputNoReplacement) inspectionExpectation() {}

func (environmentInputNoReplacement) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e environmentInputNoReplacement) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.input.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

func (e environmentInputNoReplacement) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.input.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

func (e environmentInputNoReplacement) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.input.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

type environmentInputReplacementPresentation struct {
	input        EnvironmentInputLocator
	presentation string
}

func (environmentInputReplacementPresentation) schemaExpectation()     {}
func (environmentInputReplacementPresentation) referenceExpectation()  {}
func (environmentInputReplacementPresentation) inspectionExpectation() {}

func (environmentInputReplacementPresentation) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e environmentInputReplacementPresentation) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.input.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

func (e environmentInputReplacementPresentation) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.input.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

func (e environmentInputReplacementPresentation) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.input.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

type environmentInputMigration struct {
	input      EnvironmentInputLocator
	deprecated bool
}

func (environmentInputMigration) schemaExpectation()     {}
func (environmentInputMigration) referenceExpectation()  {}
func (environmentInputMigration) inspectionExpectation() {}

func (environmentInputMigration) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e environmentInputMigration) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.input.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func (e environmentInputMigration) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.input.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func (e environmentInputMigration) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.input.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}
