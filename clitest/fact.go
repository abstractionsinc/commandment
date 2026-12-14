package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// FactLocator identifies one declared fact for clitest semantic expectation. Its zero
// value is invalid.
type FactLocator struct {
	_          [0]func()
	coordinate factCoordinate
}

// FactByID returns a locator for the exact public ValueID identifying a fact in the
// observation being evaluated.
func FactByID(id cli.ValueID) FactLocator {
	coordinate := factExactID{
		id: id,
	}
	state := FactLocator{
		coordinate: coordinate,
	}
	return state
}

func (FactLocator) tokenOwner() {}

// DependenciesExactly returns a declaration expectation that checks the fact's complete
// dependency list by public value identity and authoritative order.
func (l FactLocator) DependenciesExactly(values ...ValueLocator) DeclarationExpectation {
	dependencies := slices.Clone(values)
	expectation := factDependencies{
		locator:      l,
		dependencies: dependencies,
	}
	return expectation
}

// Value follows the public fact-to-value relationship.
func (l FactLocator) Value() ValueLocator {
	state := &valueOfFact{
		fact: l,
	}
	result := ValueLocator{
		coordinate: state,
	}
	return result
}

// Exists returns an expectation that checks the located fact exists in the relevant public
// declaration observation.
func (l FactLocator) Exists() DeclarationExpectation {
	e := factExistence{
		locator:  l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located fact is absent from a complete
// relevant public declaration domain; incomplete observation cannot manufacture absence.
func (l FactLocator) DoesNotExist() DeclarationExpectation {
	e := factExistence{
		locator:  l,
		expected: false,
	}
	return e
}

// HasResolver returns an expectation that checks the declared fact has a resolver.
func (l FactLocator) HasResolver() DeclarationExpectation {
	value := factHasResolver{
		locator: l,
	}
	return value
}

// Available returns an expectation that checks the located fact is effective and available in
// the public Reference observation.
func (l FactLocator) Available() ReferenceExpectation {
	expectation := factAvailability{
		locator:  l,
		expected: true,
	}
	return expectation
}

// Unavailable returns an expectation that checks the located fact is unavailable in the public
// Reference observation.
func (l FactLocator) Unavailable() ReferenceExpectation {
	expectation := factAvailability{
		locator:  l,
		expected: false,
	}
	return expectation
}

// FactAt returns a locator for the fact at index in the located command's authoritative public
// fact order.
func (l CommandLocator) FactAt(index int) FactLocator {
	coordinate := factInCommand{
		command: l,
		index:   index,
	}
	state := FactLocator{
		coordinate: coordinate,
	}
	return state
}

// FactsExactly returns an expectation that checks the located command's facts are exactly the
// supplied locators in authoritative public order. Exactness is not inferred from an incomplete
// observation.
func (l CommandLocator) FactsExactly(values ...FactLocator) DeclarationExpectation {
	states := slices.Clone(values)
	expectation := commandFacts{
		command: l,
		items:   states,
	}
	return expectation
}

type commandFacts struct {
	command CommandLocator
	items   []FactLocator
}

type factCoordinate interface{ factCoordinate() }

type factExactID struct{ id cli.ValueID }

type factInCommand struct {
	command CommandLocator
	index   int
}

func (factExactID) factCoordinate()   {}
func (factInCommand) factCoordinate() {}

func (l FactLocator) valid() bool {
	if l.coordinate == nil {
		return false
	}
	switch c := l.coordinate.(type) {
	case factExactID:
		return c.id != 0
	case factInCommand:
		return c.index >= 0 && c.command.valid()
	default:
		return false
	}
}

type factAvailability struct {
	locator  FactLocator
	expected bool
}

type factDependencies struct {
	locator      FactLocator
	dependencies []ValueLocator
}

type factHasResolver struct{ locator FactLocator }

func (l FactLocator) label() evaluationField {
	if l.coordinate == nil {
		return subjectFact
	}
	switch coordinate := l.coordinate.(type) {
	case factExactID:
		field := locatorIDField{
			noun:   evaluationText("fact value"),
			prefix: "fact value id",
			value:  uint64(coordinate.id),
		}
		return field
	case factInCommand:
		command := coordinate.command.label()
		text := fmt.Sprintf("fact %d", coordinate.index)
		name := evaluationText(text)
		return qualifySubject(command, name)
	default:
		return subjectFact
	}
}

func (l FactLocator) schema(schema *cli.Schema) resolution[cli.FactSchema] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.FactSchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.schemaRecord(schema)
}

func (l FactLocator) schemaRecord(schema *cli.Schema) resolution[cli.FactSchema] {
	label := l.label()
	if schema == nil {
		detail := observed(subjectFact, observationInvalidLocator)
		r := resolution[cli.FactSchema]{
			subject: label,
			detail:  detail,
		}
		return r
	}
	byID, exact := l.coordinate.(factExactID)
	id := byID.id
	if !exact {
		coordinate, ok := l.coordinate.(factInCommand)
		if !ok {
			panic("clitest: unexpected fact coordinate")
		}
		command := coordinate.command.schemaRecord(schema)
		if command.status != resolutionFound {
			return command.project(cli.FactSchema{}, label)
		}
		if coordinate.index >= len(command.value.Facts) {
			detail := observed(subjectFact, observationAbsent)
			r := resolution[cli.FactSchema]{
				status:  resolutionAbsent,
				subject: label,
				detail:  detail,
			}
			return r
		}
		id = command.value.Facts[coordinate.index]
	}
	if id == 0 {
		detail := observed(subjectFact, observationInvalidLocator)
		r := resolution[cli.FactSchema]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
	return declaredRecord(schema.Facts, id, label, subjectFact)
}

func (l FactLocator) reference(reference cli.Reference) resolution[cli.FactReference] {
	if invalidSubject, invalidDetail := l.invalid(); invalidDetail != nil {
		r := resolution[cli.FactReference]{
			status:  resolutionInvalid,
			subject: invalidSubject,
			detail:  invalidDetail,
		}
		return r
	}
	return l.referenceRecord(reference)
}

func (l FactLocator) referenceRecord(reference cli.Reference) resolution[cli.FactReference] {
	label := l.label()
	byID, exact := l.coordinate.(factExactID)
	id := byID.id
	if !exact {
		coordinate, ok := l.coordinate.(factInCommand)
		if !ok {
			panic("clitest: unexpected fact coordinate")
		}
		command := coordinate.command.referenceRecord(reference)
		if command.status != resolutionFound {
			return command.project(cli.FactReference{}, label)
		}
		if coordinate.index >= len(command.value.Facts) {
			detail := observed(subjectFact, observationAbsent)
			r := resolution[cli.FactReference]{
				status:  resolutionAbsent,
				subject: label,
				detail:  detail,
			}
			return r
		}
		id = command.value.Facts[coordinate.index]
	}
	if id == 0 {
		detail := observed(subjectFact, observationInvalidLocator)
		r := resolution[cli.FactReference]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
	return declaredRecord(reference.Facts, id, label, subjectFact)
}

func (l FactLocator) inspection(i cli.Inspection) resolution[cli.FactInspection] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.FactInspection]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.inspectionRecord(i)
}

func (l FactLocator) inspectionRecord(inspection cli.Inspection) resolution[cli.FactInspection] {
	label := l.label()
	var id cli.ValueID
	switch coordinate := l.coordinate.(type) {
	case factExactID:
		id = coordinate.id
	case factInCommand:
		command := coordinate.command.inspectionRecord(inspection)
		if command.status != resolutionFound {
			return command.project(cli.FactInspection{}, label)
		}
		if coordinate.index >= len(command.value.Facts) {
			if !bodyRetained(command.value.ID, inspection) {
				r := resolution[cli.FactInspection]{
					status:  resolutionNotProvable,
					subject: label,
					detail:  evaluationText("fact order is incomplete"),
				}
				return r
			}
			reason := observed(subjectFact, observationAbsent)
			r := resolution[cli.FactInspection]{
				status:  resolutionAbsent,
				subject: label,
				detail:  reason,
			}
			return r
		}
		id = command.value.Facts[coordinate.index]
	}
	if id == 0 {
		reason := observed(subjectFact, observationInvalidLocator)
		r := resolution[cli.FactInspection]{
			status:  resolutionInvalid,
			subject: label,
			detail:  reason,
		}
		return r
	}
	if value, ok := inspection.Facts[id]; ok {
		r := resolution[cli.FactInspection]{
			status:  resolutionFound,
			subject: label,
			value:   value,
		}
		return r
	}
	if _, exact := l.coordinate.(factExactID); !exact {
		r := resolution[cli.FactInspection]{
			status:  resolutionNotProvable,
			subject: label,
			detail:  evaluationText("fact order references missing fact detail"),
		}
		return r
	}
	if detail := catalogGap(inspection); detail != nil {
		r := resolution[cli.FactInspection]{
			status:  resolutionNotProvable,
			subject: label,
			detail:  detail,
		}
		return r
	}
	reason := observed(subjectFact, observationAbsent)
	r := resolution[cli.FactInspection]{
		status:  resolutionAbsent,
		subject: label,
		detail:  reason,
	}
	return r
}

func (commandFacts) schemaExpectation() {}

func (commandFacts) referenceExpectation() {}

func (commandFacts) inspectionExpectation() {}

func (e commandFacts) evaluateSchema(schema *cli.Schema) evaluationResult {
	command := e.command.schemaRecord(schema)
	if command.status != resolutionFound {
		expected := evaluationText("facts exactly")
		return command.failure(expected)
	}
	facts := evaluationText("facts")
	label := qualifySubject(command.subject, facts)
	resolve := func(locator FactLocator) resolution[cli.ValueID] {
		r := locator.schemaRecord(schema)
		return r.identity(r.value.ID)
	}
	return proveRetainedOrder(label, "facts", command.value.Facts, schema.Facts, e.items, resolve)
}

func (e commandFacts) evaluateReference(reference cli.Reference) evaluationResult {
	command := e.command.referenceRecord(reference)
	if command.status != resolutionFound {
		expected := evaluationText("facts exactly")
		return command.failure(expected)
	}
	facts := evaluationText("facts")
	label := qualifySubject(command.subject, facts)
	resolve := func(locator FactLocator) resolution[cli.ValueID] {
		r := locator.referenceRecord(reference)
		return r.identity(r.value.ID)
	}
	return proveRetainedOrder(label, "facts", command.value.Facts, reference.Facts, e.items, resolve)
}

func (e commandFacts) evaluateInspection(inspection cli.Inspection) evaluationResult {
	c := e.command.localCollection(inspection, "facts")
	if failure, failed := c.failure(); failed {
		return failure
	}
	resolve := func(locator FactLocator) resolution[cli.ValueID] {
		r := locator.inspectionRecord(inspection)
		return r.identity(r.value.ID)
	}
	subject := c.subject()
	return proveRetainedOrder(subject, c.name, c.command.value.Facts, inspection.Facts, e.items, resolve)
}

func (e commandFacts) invalid() (evaluationResult, bool) {
	return e.command.collectionFailure("facts", subjectFact, e.items)
}

func (factAvailability) referenceExpectation() {}

func (e factAvailability) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	return r.boolean("available", e.expected, r.value.Available)
}

func (e factAvailability) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (factDependencies) schemaExpectation() {}

func (factDependencies) referenceExpectation() {}

func (factDependencies) inspectionExpectation() {}

func (e factDependencies) evaluateSchema(schema *cli.Schema) evaluationResult {
	resolved := e.locator.schemaRecord(schema)
	const expected = "exact semantic fact dependencies in order"
	if resolved.status != resolutionFound {
		requirement := evaluationText(expected)
		return resolved.declarationFailure(requirement)
	}
	resolve := func(locator ValueLocator) resolution[cli.ValueID] {
		r := locator.schemaRecord(schema)
		return r.identity(r.value.ID)
	}
	comparison := compareOrder(resolved.value.Dependencies, e.dependencies, resolve)
	requirement := evaluationText(expected)
	return comparison.compareAs(resolved.subject, requirement, "semantic dependencies")
}

func (e factDependencies) evaluateReference(reference cli.Reference) evaluationResult {
	resolved := e.locator.referenceRecord(reference)
	const expected = "exact semantic fact dependencies in order"
	if resolved.status != resolutionFound {
		requirement := evaluationText(expected)
		return resolved.declarationFailure(requirement)
	}
	resolve := func(locator ValueLocator) resolution[cli.ValueID] {
		r := locator.referenceRecord(reference)
		return r.identity(r.value.ID)
	}
	comparison := compareOrder(resolved.value.Dependencies, e.dependencies, resolve)
	requirement := evaluationText(expected)
	return comparison.compareAs(resolved.subject, requirement, "semantic dependencies")
}

func (e factDependencies) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspectionRecord(inspection)
	const expected = "exact semantic fact dependencies in order"
	if resolved.status != resolutionFound {
		requirement := evaluationText(expected)
		return resolved.declarationFailure(requirement)
	}
	resolve := func(locator ValueLocator) resolution[cli.ValueID] {
		r := locator.inspection(inspection)
		return r.identity(r.value.ID)
	}
	comparison := compareOrder(resolved.value.Dependencies, e.dependencies, resolve)
	requirement := evaluationText(expected)
	return comparison.compareAs(resolved.subject, requirement, "semantic dependencies")
}

func (e factDependencies) invalid() (evaluationResult, bool) {
	if subject, detail := e.locator.invalid(); detail != nil {
		expected := evaluationText("fact dependencies exact ordered collection")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	parent := e.locator.label()
	dependencies := evaluationText("dependencies")
	witness := qualifySubject(parent, dependencies)
	expected := evaluationText("fact dependencies exact ordered collection")
	missing := observed(subjectFact, observationInvalidLocator)
	return listFailure(witness, expected, missing, e.dependencies)
}

func (factHasResolver) schemaExpectation() {}

func (factHasResolver) referenceExpectation() {}

func (factHasResolver) inspectionExpectation() {}

func (e factHasResolver) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("has resolver")
	return r.boolValue(name, true, r.value.HasResolver)
}

func (e factHasResolver) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("has resolver")
	return r.boolValue(name, true, r.value.HasResolver)
}

func (e factHasResolver) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("has resolver")
	return r.boolValue(name, true, r.value.HasResolver)
}

func (l FactLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectFact, observationInvalidLocator)
	return label, detail
}

func (e factHasResolver) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

type factExistence struct {
	locator  FactLocator
	expected bool
}

func (factExistence) schemaExpectation() {}

func (factExistence) referenceExpectation() {}

func (factExistence) inspectionExpectation() {}

func (e factExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schemaRecord(schema)
	return r.existence(e.expected)
}

func (e factExistence) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.referenceRecord(reference)
	return r.existence(e.expected)
}

func (e factExistence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionRecord(inspection)
	return r.existence(e.expected)
}

func (e factExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.locator, requirement)
}
