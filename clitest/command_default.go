package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// CommandDefaultLocator identifies one command-default declaration for clitest
// semantic expectation. Its zero value is invalid.
type CommandDefaultLocator struct {
	_          [0]func()
	coordinate commandDefaultCoordinate
}

// CommandDefaultByID returns a locator for the exact public CommandDefaultID in the
// observation being evaluated.
func CommandDefaultByID(id cli.CommandDefaultID) CommandDefaultLocator {
	coordinate := commandDefaultExactID{
		id: id,
	}
	state := CommandDefaultLocator{
		coordinate: coordinate,
	}
	return state
}

// DefaultAt returns a locator for the command default at index in the located command's
// authoritative public default order.
func (l CommandLocator) DefaultAt(index int) CommandDefaultLocator {
	coordinate := commandDefaultInCommand{
		command: l,
		index:   index,
	}
	state := CommandDefaultLocator{
		coordinate: coordinate,
	}
	return state
}

// DefaultsExactly returns an expectation that checks the located command's command defaults are
// exactly the supplied locators in authoritative public order. Exactness is not inferred from an
// incomplete observation.
func (l CommandLocator) DefaultsExactly(values ...CommandDefaultLocator) DeclarationExpectation {
	states := slices.Clone(values)
	expectation := commandDefaults{
		command: l,
		items:   states,
	}
	return expectation
}

// DefaultGrammarProfile returns a static declaration expectation that checks the command's
// default grammar-profile relationship resolves to the expected public profile identity.
func (l CommandLocator) DefaultGrammarProfile(expected GrammarProfileLocator) StaticDeclarationExpectation {
	expectation := commandDefaultGrammarProfile{
		command: l,
		profile: expected,
	}
	return expectation
}

// Condition returns a locator that follows the public condition relationship from the located
// command default. The returned locator carries locator coordinates, not observed state.
func (l CommandDefaultLocator) Condition() ConditionExpressionLocator {
	state := &expressionFromDefault{
		commandDefault: l,
	}
	expression := ConditionExpressionLocator{
		coordinate: state,
	}
	return expression
}

// Origin also applies to public declaration families that are not represented
// by DeclarationIdentity but still expose framework-established origin in the
// public Schema/Reference/Inspection model.
func (l CommandDefaultLocator) Origin(expected cli.DeclarationOrigin) DeclarationExpectation {
	value := commandDefaultOrigin{
		locator:  l,
		expected: expected,
	}
	return value
}

func (CommandDefaultLocator) diagnosticSubject() {}

// Exists returns an expectation that checks the located command default exists in the relevant
// public declaration observation.
func (l CommandDefaultLocator) Exists() DeclarationExpectation {
	e := commandDefaultExistence{
		locator:  l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located command default is absent from a
// complete relevant public declaration domain; incomplete observation cannot manufacture
// absence.
func (l CommandDefaultLocator) DoesNotExist() DeclarationExpectation {
	e := commandDefaultExistence{
		locator:  l,
		expected: false,
	}
	return e
}

// Target returns an expectation that checks the command default targets the requested
// canonical command.
func (l CommandDefaultLocator) Target(v CommandLocator) DeclarationExpectation {
	value := commandDefaultTarget{
		locator: l,
		target:  v,
	}
	return value
}

// Reachability returns an expectation that checks the declared command-default reachability.
func (l CommandDefaultLocator) Reachability(v cli.Reachability) DeclarationExpectation {
	value := commandDefaultReachability{
		locator:  l,
		expected: v,
	}
	return value
}

// ConditionOutcome returns an expectation that checks the command default's invocation-time
// condition evaluation outcome.
func (l CommandDefaultLocator) ConditionOutcome(outcome cli.EvaluationOutcome) InspectionExpectation {
	value := commandDefaultCondition{
		locator: l,
		outcome: outcome,
	}
	return value
}

type commandDefaults struct {
	command CommandLocator
	items   []CommandDefaultLocator
}

type commandDefaultCoordinate interface{ commandDefaultCoordinate() }

type commandDefaultExactID struct{ id cli.CommandDefaultID }

type commandDefaultInCommand struct {
	command CommandLocator
	index   int
}

func (commandDefaultExactID) commandDefaultCoordinate()   {}
func (commandDefaultInCommand) commandDefaultCoordinate() {}

type commandDefaultReachability struct {
	locator  CommandDefaultLocator
	expected cli.Reachability
}

type commandDefaultTarget struct {
	locator CommandDefaultLocator
	target  CommandLocator
}

type commandDefaultOrigin struct {
	locator  CommandDefaultLocator
	expected cli.DeclarationOrigin
}

func (l CommandDefaultLocator) valid() bool {
	if l.coordinate == nil {
		return false
	}
	switch coordinate := l.coordinate.(type) {
	case commandDefaultExactID:
		return coordinate.id != 0
	case commandDefaultInCommand:
		return coordinate.index >= 0 && coordinate.command.valid()
	default:
		return false
	}
}

func (l CommandDefaultLocator) label() evaluationField {
	if l.coordinate == nil {
		return subjectCommandDefault
	}
	switch coordinate := l.coordinate.(type) {
	case commandDefaultExactID:
		field := locatorIDField{
			noun:   subjectCommandDefault,
			prefix: "command default id",
			value:  uint64(coordinate.id),
		}
		return field
	case commandDefaultInCommand:
		command := coordinate.command.label()
		return indexedSubject(subjectCommandDefault, coordinate.index, command)
	default:
		return subjectCommandDefault
	}
}

func (l CommandDefaultLocator) inspection(inspection cli.Inspection) resolution[cli.CommandDefaultInspection] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.CommandDefaultInspection]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.inspectionMember(inspection)
}

func (l CommandDefaultLocator) inspectionMember(inspection cli.Inspection) resolution[cli.CommandDefaultInspection] {
	label := l.label()
	var id cli.CommandDefaultID
	switch coordinate := l.coordinate.(type) {
	case commandDefaultExactID:
		id = coordinate.id
	case commandDefaultInCommand:
		command := coordinate.command.inspectionRecord(inspection)
		if command.status != resolutionFound {
			return command.project(cli.CommandDefaultInspection{}, label)
		}
		if coordinate.index >= len(command.value.CommandDefaults) {
			if !bodyRetained(command.value.ID, inspection) {
				detail := evaluationText("command is not an effective owner of the default collection")
				r := resolution[cli.CommandDefaultInspection]{
					status:  resolutionNotProvable,
					subject: label,
					detail:  detail,
				}
				return r
			}
			detail := observed(subjectCommandDefault, observationAbsent)
			r := resolution[cli.CommandDefaultInspection]{
				status:  resolutionAbsent,
				subject: label,
				detail:  detail,
			}
			return r
		}
		id = command.value.CommandDefaults[coordinate.index]
	}
	if id == 0 {
		detail := observed(subjectCommandDefault, observationInvalidLocator)
		r := resolution[cli.CommandDefaultInspection]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
	if value, ok := inspection.CommandDefaults[id]; ok {
		r := resolution[cli.CommandDefaultInspection]{
			status:  resolutionFound,
			subject: label,
			value:   value,
		}
		return r
	}
	if _, exact := l.coordinate.(commandDefaultExactID); !exact {
		detail := evaluationText("relationship points to missing detail")
		r := resolution[cli.CommandDefaultInspection]{
			status:  resolutionNotProvable,
			subject: label,
			detail:  detail,
		}
		return r
	}
	if detail := catalogGap(inspection); detail != nil {
		r := resolution[cli.CommandDefaultInspection]{
			status:  resolutionNotProvable,
			subject: label,
			detail:  detail,
		}
		return r
	}
	detail := observed(subjectCommandDefault, observationAbsent)
	r := resolution[cli.CommandDefaultInspection]{
		status:  resolutionAbsent,
		subject: label,
		detail:  detail,
	}
	return r
}

func (l CommandDefaultLocator) schema(schema *cli.Schema) resolution[cli.CommandDefaultSchema] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.CommandDefaultSchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.schemaMember(schema)
}

//nolint:dupl // Same typed declaration-record lookup over independent public artifact families; a generic adapter would erase artifact roles.
func (l CommandDefaultLocator) schemaMember(schema *cli.Schema) resolution[cli.CommandDefaultSchema] {
	label := l.label()
	if schema == nil {
		detail := observed(subjectCommandDefault, observationInvalidLocator)
		r := resolution[cli.CommandDefaultSchema]{
			subject: label,
			detail:  detail,
		}
		return r
	}
	var id cli.CommandDefaultID
	switch coordinate := l.coordinate.(type) {
	case commandDefaultExactID:
		id = coordinate.id
	case commandDefaultInCommand:
		command := coordinate.command.schemaRecord(schema)
		if command.status != resolutionFound {
			return command.project(cli.CommandDefaultSchema{}, label)
		}
		if coordinate.index >= len(command.value.CommandDefaults) {
			detail := observed(subjectCommandDefault, observationAbsent)
			r := resolution[cli.CommandDefaultSchema]{
				status:  resolutionAbsent,
				subject: label,
				detail:  detail,
			}
			return r
		}
		id = command.value.CommandDefaults[coordinate.index]
	}
	if id == 0 {
		detail := observed(subjectCommandDefault, observationInvalidLocator)
		r := resolution[cli.CommandDefaultSchema]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
	return declaredRecord(schema.CommandDefaults, id, label, subjectCommandDefault)
}

func (l CommandDefaultLocator) reference(reference cli.Reference) resolution[cli.CommandDefaultReference] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.CommandDefaultReference]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.referenceMember(reference)
}

func (l CommandDefaultLocator) referenceMember(reference cli.Reference) resolution[cli.CommandDefaultReference] {
	label := l.label()
	var id cli.CommandDefaultID
	switch coordinate := l.coordinate.(type) {
	case commandDefaultExactID:
		id = coordinate.id
	case commandDefaultInCommand:
		command := coordinate.command.referenceRecord(reference)
		if command.status != resolutionFound {
			return command.project(cli.CommandDefaultReference{}, label)
		}
		if coordinate.index >= len(command.value.CommandDefaults) {
			detail := observed(subjectCommandDefault, observationAbsent)
			r := resolution[cli.CommandDefaultReference]{
				status:  resolutionAbsent,
				subject: label,
				detail:  detail,
			}
			return r
		}
		id = command.value.CommandDefaults[coordinate.index]
	}
	if id == 0 {
		detail := observed(subjectCommandDefault, observationInvalidLocator)
		r := resolution[cli.CommandDefaultReference]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
	return declaredRecord(reference.CommandDefaults, id, label, subjectCommandDefault)
}

func (l CommandDefaultLocator) schemaID(s *cli.Schema) resolution[cli.CommandDefaultID] {
	label := l.label()
	subject := relationCoordinate(label)
	if s == nil {
		detail := observed(subjectCommandDefault, observationInvalidLocator)
		r := resolution[cli.CommandDefaultID]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	switch c := l.coordinate.(type) {
	case commandDefaultExactID:
		r := resolution[cli.CommandDefaultID]{
			status:  resolutionFound,
			value:   c.id,
			subject: subject,
		}
		return r
	case commandDefaultInCommand:
		command := c.command.schemaRecord(s)
		defaults := command.project(command.value.CommandDefaults, subject)
		absent := observed(subjectCommandDefault, observationAbsent)
		return selectAt(defaults, c.index, absent)
	default:
		panic("clitest: invalid admitted command member coordinate")
	}
}

func (l CommandDefaultLocator) referenceID(ref cli.Reference) resolution[cli.CommandDefaultID] {
	label := l.label()
	subject := relationCoordinate(label)
	switch c := l.coordinate.(type) {
	case commandDefaultExactID:
		r := resolution[cli.CommandDefaultID]{
			status:  resolutionFound,
			value:   c.id,
			subject: subject,
		}
		return r
	case commandDefaultInCommand:
		command := c.command.referenceRecord(ref)
		defaults := command.project(command.value.CommandDefaults, subject)
		absent := observed(subjectCommandDefault, observationAbsent)
		return selectAt(defaults, c.index, absent)
	default:
		panic("clitest: invalid admitted command member coordinate")
	}
}

//nolint:dupl // CommandDefault and CommandProvider have distinct typed identity domains.
func (l CommandDefaultLocator) inspectionID(i cli.Inspection) resolution[cli.CommandDefaultID] {
	label := l.label()
	subject := relationCoordinate(label)
	switch c := l.coordinate.(type) {
	case commandDefaultExactID:
		r := resolution[cli.CommandDefaultID]{
			status:  resolutionFound,
			value:   c.id,
			subject: subject,
		}
		return r
	case commandDefaultInCommand:
		command := c.command.inspectionRecord(i)
		if command.status != resolutionFound {
			return command.project(cli.CommandDefaultID(0), subject)
		}
		defaults := command.project(command.value.CommandDefaults, subject)
		absent := observed(subjectCommandDefault, observationAbsent)
		selected := selectAt(defaults, c.index, absent)
		if selected.status == resolutionAbsent {
			if !bodyRetained(command.value.ID, i) {
				selected.status = resolutionNotProvable
				selected.detail = evaluationText("command-default collection is not closed")
			}
		}
		return selected
	default:
		panic("clitest: invalid admitted command member coordinate")
	}
}

func (commandDefaultGrammarProfile) schemaExpectation() {}

func (commandDefaultGrammarProfile) referenceExpectation() {}

func (e commandDefaultGrammarProfile) evaluateSchema(schema *cli.Schema) evaluationResult {
	command := e.command.schemaRecord(schema)
	if command.status != resolutionFound {
		requirement := evaluationText("default grammar profile")
		return command.failure(requirement)
	}
	if command.value.Profiles == nil {
		requirement := evaluationText("default grammar profile")
		actual := evaluationText("grammar profiles absent")
		return missingResult(command.subject, requirement, actual)
	}
	profile := e.profile.schemaID(schema)
	name := evaluationText("default grammar profile")
	value := e.profile.safeLabel()
	expected := property(name, value)
	if profile.status != resolutionFound {
		profile.subject = command.subject
		return profile.failure(expected)
	}
	if command.value.Profiles.Default == profile.value {
		return provedResult
	}
	actual := evaluationText("default grammar profile has different identity")
	return disprovedResult(command.subject, expected, actual)
}

func (e commandDefaultGrammarProfile) evaluateReference(reference cli.Reference) evaluationResult {
	command := e.command.referenceRecord(reference)
	if command.status != resolutionFound {
		requirement := evaluationText("default grammar profile")
		return command.failure(requirement)
	}
	if command.value.Profiles == nil {
		requirement := evaluationText("default grammar profile")
		actual := evaluationText("grammar profiles absent")
		return missingResult(command.subject, requirement, actual)
	}
	profile := e.profile.referenceID(reference)
	name := evaluationText("default grammar profile")
	value := e.profile.safeLabel()
	expected := property(name, value)
	if profile.status != resolutionFound {
		profile.subject = command.subject
		return profile.failure(expected)
	}
	if command.value.Profiles.Default == profile.value {
		return provedResult
	}
	actual := evaluationText("default grammar profile has different identity")
	return disprovedResult(command.subject, expected, actual)
}

func (commandDefaults) schemaExpectation() {}

func (commandDefaults) referenceExpectation() {}

func (commandDefaults) inspectionExpectation() {}

func (e commandDefaults) evaluateSchema(schema *cli.Schema) evaluationResult {
	command := e.command.schemaRecord(schema)
	if command.status != resolutionFound {
		expected := evaluationText("defaults exactly")
		return command.failure(expected)
	}
	defaults := evaluationText("defaults")
	label := qualifySubject(command.subject, defaults)
	resolve := func(l CommandDefaultLocator) resolution[cli.CommandDefaultID] {
		return l.schemaID(schema)
	}
	comparison := compareOrder(command.value.CommandDefaults, e.items, resolve)
	return comparison.result(label, "defaults")
}

func (e commandDefaults) evaluateReference(reference cli.Reference) evaluationResult {
	command := e.command.referenceRecord(reference)
	if command.status != resolutionFound {
		expected := evaluationText("defaults exactly")
		return command.failure(expected)
	}
	defaults := evaluationText("defaults")
	label := qualifySubject(command.subject, defaults)
	resolve := func(l CommandDefaultLocator) resolution[cli.CommandDefaultID] {
		return l.referenceID(reference)
	}
	comparison := compareOrder(command.value.CommandDefaults, e.items, resolve)
	return comparison.result(label, "defaults")
}

func (e commandDefaults) evaluateInspection(inspection cli.Inspection) evaluationResult {
	c := e.command.localCollection(inspection, "defaults")
	if failure, failed := c.failure(); failed {
		return failure
	}
	resolve := func(l CommandDefaultLocator) resolution[cli.CommandDefaultID] {
		return l.inspectionID(inspection)
	}
	comparison := compareOrder(c.command.value.CommandDefaults, e.items, resolve)
	subject := c.subject()
	return comparison.result(subject, c.name)
}

func (e commandDefaults) invalid() (evaluationResult, bool) {
	return e.command.collectionFailure("defaults", subjectCommandDefault, e.items)
}

func (commandDefaultReachability) schemaExpectation() {}

func (commandDefaultReachability) referenceExpectation() {}

func (commandDefaultReachability) inspectionExpectation() {}

func (e commandDefaultReachability) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.Reachability, r.subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e commandDefaultReachability) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.Reachability, r.subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e commandDefaultReachability) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.Reachability, r.subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e commandDefaultReachability) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandDefaultTarget) schemaExpectation() {}

func (commandDefaultTarget) referenceExpectation() {}

func (commandDefaultTarget) inspectionExpectation() {}

func (e commandDefaultTarget) evaluateSchema(schema *cli.Schema) evaluationResult {
	subject := e.locator.schemaMember(schema)
	target := e.target.schemaRecord(schema)
	actualID := subject.value.Target
	actual := subject.project(actualID, subject.subject)
	expected := target.project(target.value.ID, target.subject)
	return compareTarget(actual, expected)
}

func (e commandDefaultTarget) evaluateReference(reference cli.Reference) evaluationResult {
	subject := e.locator.referenceMember(reference)
	target := e.target.referenceRecord(reference)
	actualID := subject.value.Target
	actual := subject.project(actualID, subject.subject)
	expected := target.project(target.value.ID, target.subject)
	return compareTarget(actual, expected)
}

func (e commandDefaultTarget) evaluateInspection(inspection cli.Inspection) evaluationResult {
	subject := e.locator.inspectionMember(inspection)
	target := e.target.admittedID(inspection)
	actualID := subject.value.Target
	actual := subject.project(actualID, subject.subject)
	return compareTarget(actual, target)
}

func (commandDefaultOrigin) schemaExpectation() {}

func (commandDefaultOrigin) referenceExpectation() {}

func (commandDefaultOrigin) inspectionExpectation() {}

func (e commandDefaultOrigin) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("origin")
	value := r.project(r.value.Origin, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e commandDefaultOrigin) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("origin")
	value := r.project(r.value.Origin, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e commandDefaultOrigin) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("origin")
	value := r.project(r.value.Origin, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e commandDefaultOrigin) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandDefaultSelected) inspectionExpectation() {}

func (commandDefaultSelected) completionExpectation() {}

func (e commandDefaultSelected) evaluateInspection(inspection cli.Inspection) evaluationResult {
	if e.locator.coordinate == nil {
		subject := evaluationText("command default")
		requirement := selectionPresenceWord(e.selected)
		want := evaluationText(requirement)
		actual := evaluationText("invalid command-default locator")
		return disprovedResult(subject, want, actual)
	}
	exact, byID := e.locator.coordinate.(commandDefaultExactID)
	id := exact.id
	if !byID {
		resolved := e.locator.inspection(inspection)
		if resolved.status != resolutionFound {
			resolved.subject = evaluationText("command default")
			text := selectionPresenceWord(e.selected)
			expected := evaluationText(text)
			return resolved.failure(expected)
		}
		id = resolved.value.ID
	}
	lookup := inspectionSelection{
		value: inspection,
	}
	return evaluateCommandDefaultSelection(id, e.selected, lookup)
}

func (e commandDefaultSelected) evaluateCompletion(result cli.Completion) evaluationResult {
	if !e.locator.valid() {
		subject := evaluationText("command default")
		text := selectionPresenceWord(e.selected)
		requirement := evaluationText(text)
		actual := observed(subjectCommandDefault, observationInvalidLocator)
		return disprovedResult(subject, requirement, actual)
	}
	coordinate, byID := e.locator.coordinate.(commandDefaultExactID)
	if !byID {
		subject := evaluationText("command default")
		text := selectionPresenceWord(e.selected)
		requirement := evaluationText(text)
		actual := evaluationText("completion does not expose the command-default lookup domain")
		return notProvableResult(subject, requirement, actual)
	}
	lookup := completionSelection{
		value: result,
	}
	return evaluateCommandDefaultSelection(coordinate.id, e.selected, lookup)
}

func (commandDefaultCondition) inspectionExpectation() {}

func (e commandDefaultCondition) evaluateInspection(inspection cli.Inspection) evaluationResult {
	expect := fmt.Sprintf("result %v", e.outcome)
	resolved := e.locator.inspection(inspection)
	if resolved.status != resolutionFound {
		resolved.subject = evaluationText("command default condition")
		expected := evaluationText(expect)
		return resolved.failure(expected)
	}
	if resolved.value.ConditionOutcome == e.outcome {
		return provedResult
	}
	subject := evaluationText("command default condition")
	requirement := evaluationText(expect)
	seen := fmt.Sprintf("result %v", resolved.value.ConditionOutcome)
	actual := evaluationText(seen)
	return disprovedResult(subject, requirement, actual)
}

func (e commandDefaultTarget) invalid() (evaluationResult, bool) {
	subject := e.locator.label()
	requirement := evaluationText("resolvable target command")
	missing := observed(subjectCommandDefault, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, e.locator); invalid {
		return outcome, true
	}
	detail := observed(subjectCommand, observationInvalidLocator)
	return operandFailure(subject, requirement, detail, e.target)
}

func (l CommandDefaultLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectCommandDefault, observationInvalidLocator)
	return label, detail
}

type commandDefaultExistence struct {
	locator  CommandDefaultLocator
	expected bool
}

func (commandDefaultExistence) schemaExpectation() {}

func (commandDefaultExistence) referenceExpectation() {}

func (commandDefaultExistence) inspectionExpectation() {}

func (e commandDefaultExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schemaMember(schema)
	return r.existence(e.expected)
}

func (e commandDefaultExistence) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.referenceMember(reference)
	return r.existence(e.expected)
}

func (e commandDefaultExistence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionMember(inspection)
	return r.existence(e.expected)
}

func (e commandDefaultExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.locator, requirement)
}
