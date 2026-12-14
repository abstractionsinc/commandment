package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// ValueLocator identifies one declared or inspected value for clitest semantic
// expectation. Its zero value is invalid.
type ValueLocator struct {
	_          [0]func()
	coordinate valueCoordinate
}

// ValueByID returns a locator for the exact public ValueID in the observation being evaluated.
func ValueByID(id cli.ValueID) ValueLocator {
	state := &valueByID{
		id: id,
	}
	result := ValueLocator{
		coordinate: state,
	}
	return result
}

// ValueAt returns a locator for the value at index in the located command's authoritative public
// value order.
func (l CommandLocator) ValueAt(index int) ValueLocator {
	state := &valueInCommand{
		command: l,
		index:   index,
	}
	result := ValueLocator{
		coordinate: state,
	}
	return result
}

// ValuesExactly returns an expectation that checks the located command's values are exactly the
// supplied locators in authoritative public order. Exactness is not inferred from an incomplete
// observation.
func (l CommandLocator) ValuesExactly(values ...ValueLocator) DeclarationExpectation {
	states := slices.Clone(values)
	expectation := commandValues{
		command: l,
		items:   states,
	}
	return expectation
}

// Kind returns a reusable declaration expectation that checks the public kind exposed by the
// located value.
func (l ValueLocator) Kind(expected cli.ValueDestinationKind) DeclarationExpectation {
	e := valueKind{
		value: l,
		kind:  expected,
	}
	return e
}

// Type returns a reusable declaration expectation that checks the located value exposes the
// expected explicit ValueType. A value with HasType=false dischecks the expectation rather than
// supplying an inferred type.
func (l ValueLocator) Type(expected cli.ValueType) DeclarationExpectation {
	e := valueType{
		value: l,
		kind:  expected,
	}
	return e
}

// NoType returns a reusable declaration expectation that checks the located value explicitly
// reports HasType=false.
func (l ValueLocator) NoType() DeclarationExpectation {
	e := valueNoType{
		value: l,
	}
	return e
}

// DependenciesExactly returns a static declaration expectation that checks the value
// declaration's complete dependency list by public value identity and authoritative order.
func (l ValueLocator) DependenciesExactly(values ...ValueLocator) StaticDeclarationExpectation {
	dependencies := slices.Clone(values)
	expectation := valueDependencies{
		locator:      l,
		dependencies: dependencies,
	}
	return expectation
}

// Origin returns an expectation that checks the located value has the framework-established
// DeclarationOrigin expected.
func (l ValueLocator) Origin(expected cli.DeclarationOrigin) StaticDeclarationExpectation {
	value := staticValueOrigin{
		locator:  l,
		expected: expected,
	}
	return value
}

// DiagnosticsExactly returns an Inspection expectation that the diagnostics attached to the located subject are exactly
// expected in the subject's public DiagnosticIndexes order.
// This checks the returned attachment relationship; it does not reinterpret diagnostic identity from prose.
func (l ValueLocator) DiagnosticsExactly(expected ...DiagnosticLocator) InspectionExpectation {
	expected = slices.Clone(expected)
	expectation := valueDiagnostics{
		locator:  l,
		expected: expected,
	}
	return expectation
}

// NoRepresentation returns an Inspection expectation that the located value has no canonical ValueRepresentation. A
// redacted representation is still a present representation and does not satisfy this expectation.
func (l ValueLocator) NoRepresentation() InspectionExpectation {
	expectation := valueNoRepresentation{
		locator: l,
	}
	return expectation
}

// ContributorAt returns the contributing candidate at index in the value's authoritative
// contributor order.
//
//nolint:modernize // explicit embedded keyed literal is required by Go 1.27.1; eliminating its type does not compile.
func (l ValueLocator) ContributorAt(index int) ValueCandidateLocator {
	coordinate := &contributorAt{
		candidatePosition: candidatePosition{
			value: l,
			index: index,
		},
	}
	result := ValueCandidateLocator{
		coordinate: coordinate,
	}
	return result
}

// Exists returns an expectation that checks the located value exists in the relevant public
// declaration observation.
func (l ValueLocator) Exists() StaticDeclarationExpectation {
	e := valueExistence{
		locator:  l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located value is absent from a complete
// relevant public declaration domain; incomplete observation cannot manufacture absence.
func (l ValueLocator) DoesNotExist() StaticDeclarationExpectation {
	e := valueExistence{
		locator:  l,
		expected: false,
	}
	return e
}

// Required returns an expectation that checks the value is statically declared required.
func (l ValueLocator) Required() StaticDeclarationExpectation {
	value := staticValueRequired{
		locator: l,
	}
	return value
}

// DeclaredSensitive returns an expectation that checks the value is statically declared
// sensitive.
func (l ValueLocator) DeclaredSensitive() StaticDeclarationExpectation {
	value := staticValueSensitive{
		locator: l,
	}
	return value
}

// Observed returns an expectation that checks the value is present in the authoritative
// Inspection observation, independently of declaration existence.
func (l ValueLocator) Observed() InspectionExpectation {
	e := valueObservation{
		locator:  l,
		observed: true,
	}
	return e
}

// NotObserved returns an expectation that checks the value is absent from a complete relevant
// Inspection domain; partial observation cannot manufacture absence.
func (l ValueLocator) NotObserved() InspectionExpectation {
	e := valueObservation{
		locator:  l,
		observed: false,
	}
	return e
}

// Sensitive returns an expectation that checks the inspected value is sensitive; failure
// reporting preserves Commandment redaction semantics.
func (l ValueLocator) Sensitive() InspectionExpectation {
	e := valueSensitive{
		value: l,
	}
	return e
}

// Available returns an expectation that checks the located value is effective and available in
// the public Reference observation.
func (l ValueLocator) Available() ReferenceExpectation {
	value := valueReferenceAvailability{
		locator:  l,
		expected: true,
	}
	return value
}

// Unavailable returns an expectation that checks the located value is unavailable in the public
// Reference observation.
func (l ValueLocator) Unavailable() ReferenceExpectation {
	value := valueReferenceAvailability{
		locator:  l,
		expected: false,
	}
	return value
}

// Visible returns an expectation that checks the located value is visible in the public
// Reference observation.
func (l ValueLocator) Visible() ReferenceExpectation {
	value := valueReferenceVisibility{
		locator:  l,
		expected: true,
	}
	return value
}

// NotVisible returns an expectation that checks the located value is not visible in the public
// Reference observation.
func (l ValueLocator) NotVisible() ReferenceExpectation {
	value := valueReferenceVisibility{
		locator:  l,
		expected: false,
	}
	return value
}

// State returns an expectation that checks the inspected value has the requested
// ResolutionState.
func (l ValueLocator) State(state cli.ResolutionState) InspectionExpectation {
	e := valueState{
		value: l,
		state: state,
	}
	return e
}

// Inactive returns an expectation that checks the inspected value has ResolutionStateInactive.
func (l ValueLocator) Inactive() InspectionExpectation {
	return l.State(cli.ResolutionStateInactive)
}

// StateIfObserved returns an expectation that allows the value to be unobserved, but if
// observed requires one of the supplied ResolutionState values. An empty allowed set is
// invalid expectation intent.
func (l ValueLocator) StateIfObserved(states ...cli.ResolutionState) InspectionExpectation {
	states = slices.Clone(states)
	value := valueStateIfObserved{
		locator: l,
		states:  states,
	}
	return value
}

// Resolved returns an expectation that checks the inspected value has ResolutionStateResolved.
func (l ValueLocator) Resolved() InspectionExpectation {
	return l.State(cli.ResolutionStateResolved)
}

// Failed returns an expectation that checks the inspected value has ResolutionStateFailed.
func (l ValueLocator) Failed() InspectionExpectation {
	return l.State(cli.ResolutionStateFailed)
}

// Blocked returns an expectation that checks the inspected value has ResolutionStateBlocked.
func (l ValueLocator) Blocked() InspectionExpectation {
	return l.State(cli.ResolutionStateBlocked)
}

// Text returns an expectation that checks the value has the exact unredacted canonical text
// representation. Expected and observed secret material is redacted from mismatch output.
func (l ValueLocator) Text(text string) InspectionExpectation {
	e := valueText{
		value: l,
		text:  text,
	}
	return e
}

// Tokens returns an expectation that checks the value has exactly the requested unredacted
// canonical token sequence. Expected and observed secret material is redacted from mismatch
// output.
func (l ValueLocator) Tokens(tokens ...string) InspectionExpectation {
	tokens = slices.Clone(tokens)
	e := valueTokens{
		value:  l,
		tokens: tokens,
	}
	return e
}

// Redacted returns an expectation that checks the value has a canonical representation marked
// redacted; this is distinct from the value's sensitivity flag.
func (l ValueLocator) Redacted() InspectionExpectation {
	e := valueRedacted{
		value: l,
	}
	return e
}

// ContributedBy returns an expectation that checks at least one final contributing candidate
// was produced from the requested ValueProducerKind.
func (l ValueLocator) ContributedBy(source cli.ValueProducerKind) InspectionExpectation {
	e := valueContributedBy{
		value: l,
		kind:  source,
	}
	return e
}

// BlockedBy returns an expectation that checks the value's public blocking relationship
// includes the requested value.
func (l ValueLocator) BlockedBy(blocker ValueLocator) InspectionExpectation {
	value := valueBlockedBy{
		value:   l,
		blocker: blocker,
	}
	return value
}

// ContributorsExactly returns an expectation that checks the located value has exactly the
// requested contributing candidate records in authoritative public order.
func (l ValueLocator) ContributorsExactly(candidates ...ValueCandidateLocator) InspectionExpectation {
	candidates = slices.Clone(candidates)
	e := valueContributors{
		value:      l,
		candidates: candidates,
	}
	return e
}

// EntriesExactly returns an expectation that checks the located value has exactly the
// requested resolved keyed entries in authoritative public order.
func (l ValueLocator) EntriesExactly(entries ...ValueEntryLocator) InspectionExpectation {
	entries = slices.Clone(entries)
	e := valueEntries{
		value:   l,
		entries: entries,
	}
	return e
}

func (ValueLocator) tokenOwner() {}

func (ValueLocator) completionTargetSubject() {}

type valueReferenceAvailability struct {
	locator  ValueLocator
	expected bool
}

type valueReferenceVisibility struct {
	locator  ValueLocator
	expected bool
}

type (
	staticValueRequired  struct{ locator ValueLocator }
	staticValueSensitive struct{ locator ValueLocator }
	staticValueOrigin    struct {
		locator  ValueLocator
		expected cli.DeclarationOrigin
	}
)

type valueKind struct {
	value ValueLocator
	kind  cli.ValueDestinationKind
}

type valueType struct {
	value ValueLocator
	kind  cli.ValueType
}

type valueNoType struct {
	value ValueLocator
}

type valueDependencies struct {
	locator      ValueLocator
	dependencies []ValueLocator
}

type valueCoordinate interface {
	valueLocator()
}

type valueByID struct {
	id cli.ValueID
}

func (*valueByID) valueLocator() {}

type valueInCommand struct {
	command CommandLocator
	index   int
}

func (*valueInCommand) valueLocator() {}

type valueOfFlag struct {
	flag FlagLocator
}

func (*valueOfFlag) valueLocator() {}

type valueOfArgumentTerm struct {
	argument ArgumentTermLocator
}

func (*valueOfArgumentTerm) valueLocator() {}

type valueOfEnvironment struct {
	environment EnvironmentInputLocator
}

func (*valueOfEnvironment) valueLocator() {}

type valueOfFact struct {
	fact FactLocator
}

func (*valueOfFact) valueLocator() {}

func (l ValueLocator) valid() bool {
	switch c := l.coordinate.(type) {
	case *valueByID:
		return c.id != 0
	case *valueInCommand:
		return c.index >= 0 && c.command.valid()
	case *valueOfFlag:
		return c.flag.valid()
	case *valueOfArgumentTerm:
		return c.argument.valid()
	case *valueOfEnvironment:
		return c.environment.valid()
	case *valueOfFact:
		return c.fact.valid()
	default:
		return false
	}
}

type valueObservation struct {
	locator  ValueLocator
	observed bool
}

type valueBlockedBy struct {
	value   ValueLocator
	blocker ValueLocator
}

func (l ValueLocator) label() evaluationField {
	if l.coordinate == nil {
		return subjectValue
	}
	switch coordinate := l.coordinate.(type) {
	case *valueByID:
		field := locatorIDField{
			noun:   subjectValue,
			prefix: "value id",
			value:  uint64(coordinate.id),
		}
		return field
	case *valueInCommand:
		command := coordinate.command.label()
		text := fmt.Sprintf("value %d", coordinate.index)
		name := evaluationText(text)
		return qualifySubject(command, name)
	case *valueOfFlag:
		flag := coordinate.flag.label()
		value := evaluationText("value")
		return qualifySubject(flag, value)
	case *valueOfArgumentTerm:
		argument := coordinate.argument.label()
		value := evaluationText("value")
		return qualifySubject(argument, value)
	case *valueOfEnvironment:
		parent := coordinate.environment.label()
		value := evaluationText("value")
		return qualifySubject(parent, value)
	case *valueOfFact:
		parent := coordinate.fact.label()
		value := evaluationText("value")
		return qualifySubject(parent, value)
	default:
		return subjectValue
	}
}

// safeValueDestinationLabel retains a human coordinate but does not disclose
// an opaque exact typed ID in a failure witness.
func (l ValueLocator) safeLabel() evaluationField {
	switch c := l.coordinate.(type) {
	case *valueByID:
		return evaluationText("value destination")
	case *valueOfArgumentTerm:
		parent := c.argument.relationLabel()
		value := evaluationText("value")
		return qualifySubject(parent, value)
	default:
		return l.label()
	}
}

// Static value record acquisition is independent of the label used to
// display a particular proof. Ordered dependencies need the detail record
// but do not display each expected value's subject.
func (l ValueLocator) schemaRecord(schema *cli.Schema) resolution[cli.ValueSchema] {
	id := l.schemaID(schema)
	if id.status != resolutionFound {
		var value cli.ValueSchema
		return id.project(value, nil)
	}
	return staticValue(schema.Values, id.value)
}

func (l ValueLocator) referenceRecord(reference cli.Reference) resolution[cli.ValueReference] {
	id := l.referenceID(reference)
	if id.status != resolutionFound {
		var value cli.ValueReference
		return id.project(value, nil)
	}
	return staticValue(reference.Values, id.value)
}

func staticValue[R any](values map[cli.ValueID]R, id cli.ValueID) resolution[R] {
	value, ok := values[id]
	if !ok {
		detail := observed(subjectValue, observationAbsent)
		r := resolution[R]{
			status: resolutionAbsent,
			detail: detail,
		}
		return r
	}
	r := resolution[R]{
		status: resolutionFound,
		value:  value,
	}
	return r
}

func (l ValueLocator) schema(schema *cli.Schema) resolution[cli.ValueSchema] {
	if invalidSubject, invalidDetail := l.invalid(); invalidDetail != nil {
		r := resolution[cli.ValueSchema]{
			status:  resolutionInvalid,
			subject: invalidSubject,
			detail:  invalidDetail,
		}
		return r
	}

	r := l.schemaRecord(schema)
	r.subject = l.label()
	return r
}

func (l ValueLocator) reference(reference cli.Reference) resolution[cli.ValueReference] {
	if invalidSubject, invalidDetail := l.invalid(); invalidDetail != nil {
		r := resolution[cli.ValueReference]{
			status:  resolutionInvalid,
			subject: invalidSubject,
			detail:  invalidDetail,
		}
		return r
	}

	r := l.referenceRecord(reference)
	r.subject = l.label()
	return r
}

func (l ValueLocator) inspection(i cli.Inspection) resolution[cli.ValueInspection] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.ValueInspection]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.inspectionRecord(i)
}

func (l ValueLocator) inspectionRecord(i cli.Inspection) resolution[cli.ValueInspection] {
	subject := l.label()
	id := l.inspectionID(i)
	if id.status != resolutionFound {
		return id.project(cli.ValueInspection{}, subject)
	}
	if value, ok := i.Values[id.value]; ok {
		r := resolution[cli.ValueInspection]{
			status:  resolutionFound,
			value:   value,
			subject: subject,
		}
		return r
	}
	if _, exact := l.coordinate.(*valueByID); !exact {
		detail := evaluationText("value relationship references missing value detail")
		r := resolution[cli.ValueInspection]{
			status:  resolutionNotProvable,
			subject: subject,
			detail:  detail,
		}
		return r
	}
	if gap := catalogGap(i); gap != nil {
		r := resolution[cli.ValueInspection]{
			status:  resolutionNotProvable,
			subject: subject,
			detail:  gap,
		}
		return r
	}
	detail := observed(subjectValue, observationAbsent)
	r := resolution[cli.ValueInspection]{
		status:  resolutionAbsent,
		subject: subject,
		detail:  detail,
	}
	return r
}

// destinationID rejects an absent destination sentinel even when it
// was reached through a declaration relationship rather than ValueByID(0).
func destinationID(id cli.ValueID, subject evaluationField) resolution[cli.ValueID] {
	r := resolution[cli.ValueID]{
		subject: subject,
	}
	if id == 0 {
		r.detail = observed(subjectValue, observationInvalidLocator)
		return r
	}
	r.status = resolutionFound
	r.value = id
	return r
}

//nolint:dupl // Typed semantic-family code intentionally remains direct; generic callback or mode abstractions would recreate the rejected universal proof machinery.
func (l ValueLocator) schemaID(schema *cli.Schema) resolution[cli.ValueID] {
	label := l.label()
	subject := relationCoordinate(label)
	r := resolution[cli.ValueID]{
		subject: subject,
	}
	if schema == nil {
		r.detail = observed(subjectValue, observationInvalidLocator)
		return r
	}
	switch coordinate := l.coordinate.(type) {
	case *valueByID:
		r.status = resolutionFound
		r.value = coordinate.id
		return r
	case *valueInCommand:
		command := coordinate.command.schemaRecord(schema)
		if command.status != resolutionFound {
			return command.project(cli.ValueID(0), subject)
		}
		if coordinate.index >= len(command.value.Values) {
			r.status = resolutionAbsent
			r.detail = observed(subjectValue, observationAbsent)
			return r
		}
		return destinationID(command.value.Values[coordinate.index], subject)
	case *valueOfFlag:
		flag := coordinate.flag.schemaRecord(schema)
		if flag.status != resolutionFound {
			return flag.project(cli.ValueID(0), subject)
		}
		return destinationID(flag.value.Destination, subject)
	case *valueOfArgumentTerm:
		term := coordinate.argument.schemaRecord(schema)
		if term.status != resolutionFound {
			return term.project(cli.ValueID(0), subject)
		}
		return destinationID(term.value.Destination, subject)
	case *valueOfEnvironment:
		environment := coordinate.environment.schemaRecord(schema)
		if environment.status != resolutionFound {
			return environment.project(cli.ValueID(0), subject)
		}
		return destinationID(environment.value.Destination, subject)
	case *valueOfFact:
		fact := coordinate.fact.schemaRecord(schema)
		if fact.status != resolutionFound {
			return fact.project(cli.ValueID(0), subject)
		}
		return destinationID(fact.value.ID, subject)
	default:
		panic("clitest: invalid admitted value coordinate")
	}
}

//nolint:dupl // Typed semantic-family code intentionally remains direct; generic callback or mode abstractions would recreate the rejected universal proof machinery.
func (l ValueLocator) referenceID(reference cli.Reference) resolution[cli.ValueID] {
	label := l.label()
	subject := relationCoordinate(label)
	r := resolution[cli.ValueID]{
		subject: subject,
	}
	switch coordinate := l.coordinate.(type) {
	case *valueByID:
		r.status = resolutionFound
		r.value = coordinate.id
		return r
	case *valueInCommand:
		command := coordinate.command.referenceRecord(reference)
		if command.status != resolutionFound {
			return command.project(cli.ValueID(0), subject)
		}
		if coordinate.index >= len(command.value.Values) {
			r.status = resolutionAbsent
			r.detail = observed(subjectValue, observationAbsent)
			return r
		}
		return destinationID(command.value.Values[coordinate.index], subject)
	case *valueOfFlag:
		flag := coordinate.flag.referenceRecord(reference)
		if flag.status != resolutionFound {
			return flag.project(cli.ValueID(0), subject)
		}
		return destinationID(flag.value.Destination, subject)
	case *valueOfArgumentTerm:
		term := coordinate.argument.referenceRecord(reference)
		if term.status != resolutionFound {
			return term.project(cli.ValueID(0), subject)
		}
		return destinationID(term.value.Destination, subject)
	case *valueOfEnvironment:
		environment := coordinate.environment.referenceRecord(reference)
		if environment.status != resolutionFound {
			return environment.project(cli.ValueID(0), subject)
		}
		return destinationID(environment.value.Destination, subject)
	case *valueOfFact:
		fact := coordinate.fact.referenceRecord(reference)
		if fact.status != resolutionFound {
			return fact.project(cli.ValueID(0), subject)
		}
		return destinationID(fact.value.ID, subject)
	default:
		panic("clitest: invalid admitted value coordinate")
	}
}

func (l ValueLocator) inspectionID(i cli.Inspection) resolution[cli.ValueID] {
	label := l.label()
	subject := relationCoordinate(label)
	var id cli.ValueID
	switch c := l.coordinate.(type) {
	case *valueByID:
		id = c.id
	case *valueInCommand:
		command := c.command.inspectionRecord(i)
		if command.status != resolutionFound {
			return command.project(cli.ValueID(0), subject)
		}
		if c.index >= len(command.value.Values) {
			r := resolution[cli.ValueID]{
				subject: subject,
			}
			if !bodyRetained(command.value.ID, i) {
				r.status = resolutionNotProvable
				r.detail = evaluationText("value order is incomplete")
				return r
			}
			r.status = resolutionAbsent
			r.detail = observed(subjectValue, observationAbsent)
			return r
		}
		id = command.value.Values[c.index]
	case *valueOfFlag:
		flag := c.flag.inspectionRecord(i)
		if flag.status != resolutionFound {
			return flag.project(cli.ValueID(0), subject)
		}
		id = flag.value.Destination
	case *valueOfArgumentTerm:
		term := c.argument.inspectionRecord(i)
		if term.status != resolutionFound {
			return term.project(cli.ValueID(0), subject)
		}
		id = term.value.Destination
	case *valueOfEnvironment:
		input := c.environment.inspectionRecord(i)
		if input.status != resolutionFound {
			return input.project(cli.ValueID(0), subject)
		}
		id = input.value.Destination
	case *valueOfFact:
		fact := c.fact.inspectionRecord(i)
		if fact.status != resolutionFound {
			return fact.project(cli.ValueID(0), subject)
		}
		id = fact.value.ID
	default:
		panic("clitest: invalid admitted value coordinate")
	}
	return destinationID(id, subject)
}

func compareDeclaredValues(r resolution[[]cli.ValueID], expected []ValueLocator, resolve func(ValueLocator) resolution[cli.ValueID], name string) evaluationResult {
	if r.status != resolutionFound {
		requirement := evaluationText("exact " + name)
		return r.failure(requirement)
	}
	return compareValues(r.subject, r.value, expected, resolve, name)
}

func compareValues(subject evaluationField, actual []cli.ValueID, expected []ValueLocator, resolve func(ValueLocator) resolution[cli.ValueID], name string) evaluationResult {
	comparison := compareOrder(actual, expected, resolve)
	requirement := evaluationText("exact " + name)
	return comparison.compareAs(subject, requirement, name)
}

func (valueReferenceAvailability) referenceExpectation() {}

func (e valueReferenceAvailability) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	return r.boolean("available", e.expected, r.value.Available)
}

func (e valueReferenceAvailability) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (valueReferenceVisibility) referenceExpectation() {}

func (e valueReferenceVisibility) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	return r.boolean("visible", e.expected, r.value.Visible)
}

func (e valueReferenceVisibility) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (staticValueRequired) schemaExpectation() {}

func (staticValueRequired) referenceExpectation() {}

func (e staticValueRequired) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("required")
	return r.boolValue(name, true, r.value.Required)
}

func (e staticValueRequired) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("required")
	return r.boolValue(name, true, r.value.Required)
}

func (e staticValueRequired) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (staticValueSensitive) schemaExpectation() {}

func (staticValueSensitive) referenceExpectation() {}

func (e staticValueSensitive) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	return r.boolValue(requirementSensitive, true, r.value.Sensitive)
}

func (e staticValueSensitive) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	return r.boolValue(requirementSensitive, true, r.value.Sensitive)
}

func (e staticValueSensitive) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (staticValueOrigin) schemaExpectation() {}

func (staticValueOrigin) referenceExpectation() {}

func (e staticValueOrigin) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.expected)
}

func (e staticValueOrigin) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.expected)
}

func (e staticValueOrigin) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (valueKind) schemaExpectation() {}

func (e valueKind) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.value.schema(s)
	name := evaluationText("kind")
	value := r.project(r.value.Kind, r.subject)
	return compareNamed(value, name, e.kind)
}

func (valueKind) referenceExpectation() {}

func (e valueKind) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.value.reference(ref)
	name := evaluationText("kind")
	value := r.project(r.value.Kind, r.subject)
	return compareNamed(value, name, e.kind)
}

func (valueKind) inspectionExpectation() {}

func (e valueKind) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.value.inspection(i)
	name := evaluationText("kind")
	value := r.project(r.value.Kind, r.subject)
	return compareNamed(value, name, e.kind)
}

func (valueKind) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (valueType) schemaExpectation() {}

func (e valueType) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.value.schema(s)
	expected := evaluationText("typed value")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	name := evaluationText("type")
	field := valueTypeField(e.kind)
	if !r.value.HasType {
		requirement := property(name, field)
		detail := evaluationText("has-type=false")
		return disprovedResult(r.subject, requirement, detail)
	}
	actual := valueTypeField(r.value.Type)
	if r.value.Type == e.kind {
		return provedResult
	}
	return propertyMismatch(r.subject, name, field, actual)
}

func (valueType) referenceExpectation() {}

func (e valueType) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.value.reference(ref)
	expected := evaluationText("typed value")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	name := evaluationText("type")
	field := valueTypeField(e.kind)
	if !r.value.HasType {
		requirement := property(name, field)
		detail := evaluationText("has-type=false")
		return disprovedResult(r.subject, requirement, detail)
	}
	actual := valueTypeField(r.value.Type)
	if r.value.Type == e.kind {
		return provedResult
	}
	return propertyMismatch(r.subject, name, field, actual)
}

func (valueType) inspectionExpectation() {}

func (e valueType) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.value.inspection(i)
	expected := evaluationText("typed value")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	name := evaluationText("type")
	field := valueTypeField(e.kind)
	if !r.value.HasType {
		requirement := property(name, field)
		detail := evaluationText("has-type=false")
		return disprovedResult(r.subject, requirement, detail)
	}
	actual := valueTypeField(r.value.Type)
	if r.value.Type == e.kind {
		return provedResult
	}
	return propertyMismatch(r.subject, name, field, actual)
}

func (valueType) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (valueNoType) schemaExpectation() {}

func (e valueNoType) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.value.schema(s)
	name := evaluationText("has-type")
	value := r.project(r.value.HasType, r.subject)
	return compareNamedBool(value, name, false)
}

func (valueNoType) referenceExpectation() {}

func (e valueNoType) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.value.reference(ref)
	name := evaluationText("has-type")
	value := r.project(r.value.HasType, r.subject)
	return compareNamedBool(value, name, false)
}

func (valueNoType) inspectionExpectation() {}

func (e valueNoType) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.value.inspection(i)
	name := evaluationText("has-type")
	value := r.project(r.value.HasType, r.subject)
	return compareNamedBool(value, name, false)
}

func (valueNoType) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (valueDependencies) schemaExpectation() {}

func (valueDependencies) referenceExpectation() {}

func (e valueDependencies) evaluateSchema(schema *cli.Schema) evaluationResult {
	resolved := e.locator.schemaRecord(schema)
	resolved.subject = e.locator.label()
	const expected = "exact static semantic dependencies in order"
	if resolved.status != resolutionFound {
		resolved.subject = subjectValue
		want := evaluationText(expected)
		return resolved.declarationFailure(want)
	}
	resolve := func(locator ValueLocator) resolution[cli.ValueID] {
		r := locator.schemaRecord(schema)
		return r.identity(r.value.ID)
	}
	comparison := compareOrder(resolved.value.Dependencies, e.dependencies, resolve)
	requirement := evaluationText(expected)
	return comparison.compareAs(subjectValue, requirement, "semantic dependencies")
}

func (e valueDependencies) evaluateReference(reference cli.Reference) evaluationResult {
	resolved := e.locator.referenceRecord(reference)
	resolved.subject = e.locator.label()
	const expected = "exact static semantic dependencies in order"
	if resolved.status != resolutionFound {
		resolved.subject = subjectValue
		want := evaluationText(expected)
		return resolved.declarationFailure(want)
	}
	resolve := func(locator ValueLocator) resolution[cli.ValueID] {
		r := locator.referenceRecord(reference)
		return r.identity(r.value.ID)
	}
	comparison := compareOrder(resolved.value.Dependencies, e.dependencies, resolve)
	requirement := evaluationText(expected)
	return comparison.compareAs(subjectValue, requirement, "semantic dependencies")
}

func (e valueDependencies) invalid() (evaluationResult, bool) {
	requirement := evaluationText("value dependencies exact ordered collection")
	if outcome, invalid := coordinateFailure(e.locator, requirement); invalid {
		return outcome, true
	}
	parent := e.locator.label()
	dependencies := evaluationText("dependencies")
	subject := qualifySubject(parent, dependencies)
	missing := observed(subjectValue, observationInvalidLocator)
	return listFailure(subject, requirement, missing, e.dependencies)
}

func (valueDiagnostics) inspectionExpectation() {}

func (e valueDiagnostics) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspectionRecord(inspection)
	if resolved.status != resolutionFound {
		expected := evaluationText("exact attached diagnostics in public order")
		return resolved.failure(expected)
	}
	if resolved.value.State == cli.ResolutionStateUnknown {
		expected := evaluationText("exact attached diagnostics in public order")
		actual := evaluationText("value resolution is incomplete")
		return notProvableResult(resolved.subject, expected, actual)
	}
	return attachedDiagnostics(resolved.subject, resolved.value.DiagnosticIndexes, e.expected, inspection)
}

type valueNoRepresentation struct {
	locator ValueLocator
}

func (valueNoRepresentation) inspectionExpectation() {}

func (e valueNoRepresentation) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspection(inspection)
	if resolved.status != resolutionFound {
		expected := evaluationText("representation absent")
		return resolved.failure(expected)
	}
	if resolved.value.Representation == nil && resolved.value.State == cli.ResolutionStateUnknown {
		expected := evaluationText("representation absent")
		actual := evaluationText("value resolution is incomplete")
		return notProvableResult(resolved.subject, expected, actual)
	}
	if resolved.value.Representation == nil {
		return provedResult
	}
	expected := evaluationText("representation absent")
	actual := evaluationText("representation is present")
	return disprovedResult(resolved.subject, expected, actual)
}

func (e valueNoRepresentation) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

type valueSensitive struct {
	value ValueLocator
}

func (valueSensitive) inspectionExpectation() {}

func (valueSensitive) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e valueSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.value.inspection(i)
	expected := requirementSensitive
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Sensitive {
		return provedResult
	}
	name := evaluationText("sensitive")
	value := evaluationBool(false)
	actual := property(name, value)
	return disprovedResult(r.subject, expected, actual)
}

type valueText struct {
	value ValueLocator
	text  string
}

func (valueText) inspectionExpectation() {}

func (valueText) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e valueText) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.value.inspection(i)
	expected := evaluationText("requested canonical text")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.State == cli.ResolutionStateUnknown && r.value.Representation == nil {
		detail := evaluationText("value resolution is incomplete")
		return notProvableResult(r.subject, expected, detail)
	}
	return proveCanonicalText(r.subject, e.text, r.value.Representation, r.value.Sensitive)
}

type valueTokens struct {
	value  ValueLocator
	tokens []string
}

func (valueTokens) inspectionExpectation() {}

func (valueTokens) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e valueTokens) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.value.inspection(i)
	expected := requirementExactCanonicalTokens
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.State == cli.ResolutionStateUnknown && r.value.Representation == nil {
		detail := evaluationText("value resolution is incomplete")
		return notProvableResult(r.subject, expected, detail)
	}
	return proveCanonicalTokens(r.subject, e.tokens, r.value.Representation, r.value.Sensitive)
}

type valueRedacted struct {
	value ValueLocator
}

func (valueRedacted) inspectionExpectation() {}

func (valueRedacted) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e valueRedacted) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.value.inspection(i)
	expected := evaluationText("redacted canonical representation")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.State == cli.ResolutionStateUnknown && r.value.Representation == nil {
		detail := evaluationText("value resolution is incomplete")
		return notProvableResult(r.subject, expected, detail)
	}
	if r.value.Representation == nil {
		return disprovedResult(r.subject, expected, requirementNoCanonicalRepresentation)
	}
	if r.value.Representation.Redacted {
		return provedResult
	}
	name := evaluationText("redacted")
	value := evaluationBool(false)
	actual := property(name, value)
	return disprovedResult(r.subject, expected, actual)
}

type valueContributedBy struct {
	value ValueLocator
	kind  cli.ValueProducerKind
}

func (valueContributedBy) inspectionExpectation() {}

func (valueContributedBy) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e valueContributedBy) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.value.inspection(i)
	text := fmt.Sprintf("contributed by producer kind %v", e.kind)
	expected := evaluationText(text)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	incomplete := r.value.State == cli.ResolutionStateUnknown
	for _, id := range r.value.Contributors {
		candidate, ok := i.ValueCandidates[id]
		if !ok {
			incomplete = true
			continue
		}
		if candidate.ProducerIndex < 0 || candidate.ProducerIndex >= len(r.value.Producers) {
			incomplete = true
			continue
		}
		if r.value.Producers[candidate.ProducerIndex].Kind == e.kind {
			return provedResult
		}
	}
	if incomplete {
		detail := evaluationText("contributor evidence is incomplete")
		return notProvableResult(r.subject, expected, detail)
	}
	actual := evaluationText("no contributing candidate has that producer kind")
	return disprovedResult(r.subject, expected, actual)
}

type valueState struct {
	value ValueLocator
	state cli.ResolutionState
}

func (valueState) inspectionExpectation() {}

func (valueState) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e valueState) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.value.inspection(i)
	text := fmt.Sprintf("resolution state %v", e.state)
	expected := evaluationText(text)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.State == e.state {
		return provedResult
	}
	text = fmt.Sprintf("resolution state %v", r.value.State)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

func (valueObservation) inspectionExpectation() {}

func (e valueObservation) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspection(inspection)
	expect := "observed"
	if !e.observed {
		expect = "not observed"
	}
	switch resolved.status {
	case resolutionFound:
		if e.observed {
			return provedResult
		}
		expected := evaluationText(expect)
		actual := evaluationText("value is observed")
		return disprovedResult(resolved.subject, expected, actual)
	case resolutionAbsent:
		if !e.observed {
			return provedResult
		}
		expected := evaluationText(expect)
		return disprovedResult(resolved.subject, expected, resolved.detail)
	case resolutionNotProvable:
		expected := evaluationText(expect)
		return notProvableResult(resolved.subject, expected, resolved.detail)
	default:
		expected := evaluationText(expect)
		return disprovedResult(resolved.subject, expected, resolved.detail)
	}
}

func (e valueObservation) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

type valueStateIfObserved struct {
	locator ValueLocator
	states  []cli.ResolutionState
}

func (valueStateIfObserved) inspectionExpectation() {}

func (e valueStateIfObserved) evaluateInspection(inspection cli.Inspection) evaluationResult {
	if len(e.states) == 0 {
		subject := evaluationText("value state if observed")
		requirement := evaluationText("at least one allowed resolution state")
		actual := evaluationText("no allowed states")
		return disprovedResult(subject, requirement, actual)
	}
	resolved := e.locator.inspection(inspection)
	name := evaluationText("state if observed in")
	value := resolutionStatesField(e.states)
	expected := property(name, value)
	switch resolved.status {
	case resolutionAbsent:
		return provedResult
	case resolutionNotProvable:
		return notProvableResult(resolved.subject, expected, resolved.detail)
	case resolutionFound:
		if slices.Contains(e.states, resolved.value.State) {
			return provedResult
		}
		seen := fmt.Sprintf("resolution state %v", resolved.value.State)
		actual := evaluationText(seen)
		return disprovedResult(resolved.subject, expected, actual)
	default:
		return disprovedResult(resolved.subject, expected, resolved.detail)
	}
}

func (e valueStateIfObserved) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (valueBlockedBy) inspectionExpectation() {}

func (e valueBlockedBy) evaluateInspection(inspection cli.Inspection) evaluationResult {
	value := e.value.inspectionRecord(inspection)
	expected := evaluationText("blocked by requested value")
	if value.status != resolutionFound {
		return value.failure(expected)
	}

	blocker := e.blocker.inspectionID(inspection)
	detail := blocker.detail
	if blocker.status == resolutionNotProvable {
		return notProvableResult(value.subject, expected, detail)
	}
	if blocker.status != resolutionFound {
		if blocker.status == resolutionInvalid || emptyEvaluationField(detail) {
			detail = evaluationText("invalid blocker locator")
		}
		return disprovedResult(value.subject, expected, detail)
	}
	if slices.Contains(value.value.BlockedBy, blocker.value) {
		return provedResult
	}
	if value.value.State == cli.ResolutionStateUnknown {
		actual := evaluationText("value resolution is incomplete")
		return notProvableResult(value.subject, expected, actual)
	}
	field := cardinalityField{
		name:  "blocked-by IDs",
		count: len(value.value.BlockedBy),
	}
	want := fmt.Sprintf("blocked by value ID %d", blocker.value)
	requirement := evaluationText(want)
	return disprovedResult(value.subject, requirement, field)
}

func (e valueBlockedBy) invalid() (evaluationResult, bool) {
	subject := e.value.label()
	requirement := evaluationText("blocked by requested value")
	missing := observed(subjectValue, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, e.value); invalid {
		return outcome, true
	}
	if !e.blocker.valid() {
		actual := evaluationText("invalid blocker locator")
		outcome := disprovedResult(subject, requirement, actual)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (l ValueLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectValue, observationInvalidLocator)
	return label, detail
}

// The role selection acts on the canonical family label, not on lookup data.
func (l ValueLocator) relationLabel() evaluationField {
	label := l.safeLabel()
	return relationCoordinate(label)
}

type valueExistence struct {
	locator  ValueLocator
	expected bool
}

func (valueExistence) schemaExpectation() {}

func (valueExistence) referenceExpectation() {}

func (e valueExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schemaRecord(schema)
	r.subject = e.locator.label()
	return r.existence(e.expected)
}

func (e valueExistence) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.referenceRecord(reference)
	r.subject = e.locator.label()
	return r.existence(e.expected)
}

func (e valueExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.locator, requirement)
}

type valueProducers struct {
	value     ValueLocator
	producers []ValueProducerLocator
}

func (valueProducers) inspectionExpectation() {}

func (e valueProducers) invalid() (evaluationResult, bool) {
	subject := e.value.label()
	expected := evaluationText("exact producers in authoritative order")
	missing := observed(subjectValue, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, expected, missing, e.value); invalid {
		return outcome, true
	}
	for index, locator := range e.producers {
		if _, detail := locator.invalid(); detail != nil {
			coordinate := locator.relationLabel()
			label := qualifySubject(subject, coordinate)
			outcome := indexedFailure(label, expected, index, detail)
			return outcome, true
		}
	}
	return evaluationResult{}, false
}

func (e valueProducers) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.value.inspectionRecord(i)
	expected := evaluationText("exact producers in authoritative order")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.State == cli.ResolutionStateUnknown {
		detail := evaluationText("value resolution is incomplete")
		return notProvableResult(r.subject, expected, detail)
	}
	resolve := func(l ValueProducerLocator) resolution[producerRef] { return l.inspectionRef(i) }
	at := func(index int) producerRef {
		ref := producerRef{
			owner: r.value.ID,
			index: index,
		}
		return ref
	}
	c := compareAdmitted(len(r.value.Producers), e.producers, resolve, at)
	return c.compareAs(r.subject, expected, "producers")
}

type valueCandidates struct {
	value      ValueLocator
	candidates []ValueCandidateLocator
}

func (valueCandidates) inspectionExpectation() {}

func (e valueCandidates) invalid() (evaluationResult, bool) {
	subject := e.value.label()
	expected := evaluationText("exact candidates in authoritative order")
	missing := observed(subjectValue, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, expected, missing, e.value); invalid {
		return outcome, true
	}
	for index, locator := range e.candidates {
		if _, detail := locator.invalid(); detail != nil {
			label := locator.label()
			coordinate := relationCoordinate(label)
			qualified := qualifySubject(subject, coordinate)
			outcome := indexedFailure(qualified, expected, index, detail)
			return outcome, true
		}
	}
	return evaluationResult{}, false
}

func (e valueCandidates) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.value.inspectionRecord(i)
	expected := evaluationText("exact candidates in authoritative order")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.State == cli.ResolutionStateUnknown {
		detail := evaluationText("value resolution is incomplete")
		return notProvableResult(r.subject, expected, detail)
	}
	ids := r.value.Candidates
	resolve := func(l ValueCandidateLocator) resolution[cli.ValueCandidateID] { return l.inspectionID(i) }
	c := compareOrder(ids, e.candidates, resolve)
	return c.compareAs(r.subject, expected, "candidate IDs")
}

type valueContributors struct {
	value      ValueLocator
	candidates []ValueCandidateLocator
}

func (valueContributors) inspectionExpectation() {}

func (e valueContributors) invalid() (evaluationResult, bool) {
	subject := e.value.label()
	expected := evaluationText("exact contributors in authoritative order")
	missing := observed(subjectValue, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, expected, missing, e.value); invalid {
		return outcome, true
	}
	for index, locator := range e.candidates {
		if _, detail := locator.invalid(); detail != nil {
			label := locator.label()
			coordinate := relationCoordinate(label)
			qualified := qualifySubject(subject, coordinate)
			outcome := indexedFailure(qualified, expected, index, detail)
			return outcome, true
		}
	}
	return evaluationResult{}, false
}

func (e valueContributors) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.value.inspectionRecord(i)
	expected := evaluationText("exact contributors in authoritative order")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.State == cli.ResolutionStateUnknown {
		detail := evaluationText("value resolution is incomplete")
		return notProvableResult(r.subject, expected, detail)
	}
	ids := r.value.Contributors
	resolve := func(l ValueCandidateLocator) resolution[cli.ValueCandidateID] { return l.inspectionID(i) }
	c := compareOrder(ids, e.candidates, resolve)
	return c.compareAs(r.subject, expected, "contributor IDs")
}

type valueElements struct {
	value    ValueLocator
	elements []ValueElementLocator
}

func (valueElements) inspectionExpectation() {}

func (e valueElements) invalid() (evaluationResult, bool) {
	subject := e.value.label()
	expected := evaluationText("exact resolved elements in authoritative order")
	missing := observed(subjectValue, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, expected, missing, e.value); invalid {
		return outcome, true
	}
	detail := evaluationText("invalid value-element locator")
	return listFailure(subject, expected, detail, e.elements)
}

func (e valueElements) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.value.inspectionRecord(i)
	expected := evaluationText("exact resolved elements in authoritative order")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.State == cli.ResolutionStateUnknown {
		detail := evaluationText("value resolution is incomplete")
		return notProvableResult(r.subject, expected, detail)
	}
	ids := r.value.Elements
	resolve := func(l ValueElementLocator) resolution[cli.ValueElementReference] { return l.inspectionReference(i) }
	c := compareOrder(ids, e.elements, resolve)
	return c.compareAs(r.subject, expected, "element references")
}

type valueEntries struct {
	value   ValueLocator
	entries []ValueEntryLocator
}

func (valueEntries) inspectionExpectation() {}

func (e valueEntries) invalid() (evaluationResult, bool) {
	subject := e.value.label()
	expected := evaluationText("exact resolved entries in authoritative order")
	missing := observed(subjectValue, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, expected, missing, e.value); invalid {
		return outcome, true
	}
	detail := evaluationText("invalid value-entry locator")
	return listFailure(subject, expected, detail, e.entries)
}

func (e valueEntries) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.value.inspectionRecord(i)
	expected := evaluationText("exact resolved entries in authoritative order")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.State == cli.ResolutionStateUnknown {
		detail := evaluationText("value resolution is incomplete")
		return notProvableResult(r.subject, expected, detail)
	}
	ids := r.value.Entries
	resolve := func(l ValueEntryLocator) resolution[cli.ValueEntryReference] { return l.inspectionReference(i) }
	c := compareOrder(ids, e.entries, resolve)
	return c.compareAs(r.subject, expected, "entry references")
}
