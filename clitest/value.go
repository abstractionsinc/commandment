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

// ValueComponentLocator identifies one structural value component in Inspection
// for clitest semantic expectation. Its zero value is invalid.
type ValueComponentLocator struct {
	_          [0]func()
	coordinate componentCoordinate
}

// ValueElementLocator identifies one sequence element through its
// value-component relationship for clitest semantic expectation. Its zero value is
// invalid.
type ValueElementLocator struct{ ValueComponentLocator }

// ValueEntryLocator identifies one keyed value entry in Inspection for clitest
// semantic expectation. Its zero value is invalid.
type ValueEntryLocator struct {
	_        [0]func()
	position *entryPosition
}

type entryPosition struct {
	candidate ValueCandidateLocator
	index     int
}

// ElementsExactly returns an expectation that checks the located value has exactly the
// requested resolved sequence elements in authoritative public order.
func (l ValueLocator) ElementsExactly(elements ...ValueElementLocator) InspectionExpectation {
	elements = slices.Clone(elements)
	e := valueElements{
		value:    l,
		elements: elements,
	}
	return e
}

// InputText returns an Inspection expectation that the located value component has raw input text exactly equal to
// expected.
// Mismatch reporting suppresses observed text when the component or input is sensitive/redacted.
func (l ValueComponentLocator) InputText(expected string) InspectionExpectation {
	e := componentInputText{
		component: l,
		text:      expected,
	}
	return e
}

// Text returns an expectation that checks the component has the exact unredacted text
// representation; secret mismatch data remains redacted.
func (l ValueComponentLocator) Text(text string) InspectionExpectation {
	e := componentText{
		component: l,
		text:      text,
	}
	return e
}

// Tokens returns an expectation that checks the component has exactly the requested unredacted
// token representation; secret mismatch data remains redacted.
func (l ValueComponentLocator) Tokens(tokens ...string) InspectionExpectation {
	tokens = slices.Clone(tokens)
	e := componentTokens{
		component: l,
		tokens:    tokens,
	}
	return e
}

// Redacted returns an expectation that checks the component representation is redacted,
// distinct from its sensitivity flag.
func (l ValueComponentLocator) Redacted() InspectionExpectation {
	e := componentRedacted{
		component: l,
	}
	return e
}

// DomainEntry returns an expectation that checks the component is related to the exact
// requested value-domain entry.
func (l ValueComponentLocator) DomainEntry(entry ValueDomainEntryLocator) InspectionExpectation {
	expectation := componentDomainEntry{
		component: l,
		entry:     entry,
	}
	return expectation
}

// OriginsExactly returns an expectation that checks the component's public input origins are
// exactly the requested origins in authoritative order.
func (l ValueComponentLocator) OriginsExactly(origins ...InputOriginLocator) InspectionExpectation {
	origins = slices.Clone(origins)
	e := componentOrigins{
		component: l,
		origins:   origins,
	}
	return e
}

// Sensitive returns an expectation that checks the component is sensitive; mismatch reporting
// preserves redaction.
func (l ValueComponentLocator) Sensitive() InspectionExpectation {
	e := componentSensitive{
		component: l,
	}
	return e
}

// Key follows the public relationship to the keyed entry's key component.
func (l ValueEntryLocator) Key() ValueComponentLocator {
	coordinate := &componentInEntryKey{
		entry: l,
	}
	result := ValueComponentLocator{
		coordinate: coordinate,
	}
	return result
}

// Value follows the public relationship to the keyed entry's value component.
func (l ValueEntryLocator) Value() ValueComponentLocator {
	coordinate := &componentInEntryValue{
		entry: l,
	}
	result := ValueComponentLocator{
		coordinate: coordinate,
	}
	return result
}

type componentCoordinate interface{ componentCoordinate() }

type componentInElement struct {
	candidate ValueCandidateLocator
	index     int
}

type (
	componentInEntryKey   struct{ entry ValueEntryLocator }
	componentInEntryValue struct{ entry ValueEntryLocator }
)

func (*componentInElement) componentCoordinate()    {}
func (*componentInEntryKey) componentCoordinate()   {}
func (*componentInEntryValue) componentCoordinate() {}

type componentDomainEntry struct {
	component ValueComponentLocator
	entry     ValueDomainEntryLocator
}

type entryRecord struct {
	ref    cli.ValueEntryReference
	record cli.ValueEntryInspection
}

type elementRecord struct {
	ref    cli.ValueElementReference
	record cli.ValueComponentInspection
}

type entryAdmission uint8

const (
	entryInvalid entryAdmission = iota
	entryCandidateInvalid
	entryAdmitted
)

func (p *entryPosition) admission() entryAdmission {
	if p == nil {
		return entryInvalid
	}
	if p.candidate.coordinate == nil {
		return entryInvalid
	}
	if p.index < 0 {
		return entryInvalid
	}

	if !p.candidate.valid() {
		return entryCandidateInvalid
	}
	return entryAdmitted
}

func (l ValueEntryLocator) label() evaluationField {
	if l.position == nil {
		return evaluationText("value entry")
	}
	subject := l.position.candidate.label()
	text := fmt.Sprintf("entry at index %d", l.position.index)
	entry := evaluationText(text)
	return qualifySubject(subject, entry)
}

func (l ValueEntryLocator) invalid() (evaluationField, evaluationField) {
	if l.position.admission() == entryAdmitted {
		return nil, nil
	}
	subject := l.label()
	detail := evaluationText("invalid value-entry locator")
	return subject, detail
}

// inspection consumes a previously admitted Entry coordinate.
func (l ValueEntryLocator) inspection(i cli.Inspection) resolution[entryRecord] {
	subject := l.label()
	candidate := l.position.candidate.inspection(i)
	if candidate.status != resolutionFound {
		return candidate.project(entryRecord{}, subject)
	}
	index := l.position.index
	if index >= len(candidate.value.Entries) {
		detail := evaluationText("entry is absent")
		r := resolution[entryRecord]{
			status:  resolutionAbsent,
			subject: subject,
			detail:  detail,
		}
		return r
	}
	ref := cli.ValueEntryReference{
		Candidate: candidate.value.ID,
		Index:     index,
	}
	entry := entryRecord{
		ref:    ref,
		record: candidate.value.Entries[index],
	}
	r := resolution[entryRecord]{
		status:  resolutionFound,
		value:   entry,
		subject: subject,
	}
	return r
}

func (l ValueEntryLocator) inspectionReference(i cli.Inspection) resolution[cli.ValueEntryReference] {
	r := l.inspection(i)
	return r.identity(r.value.ref)
}

func (c *componentInElement) positioned() bool {
	return c != nil && c.candidate.coordinate != nil && c.index >= 0
}

func (c *componentInElement) label() evaluationField {
	subject := c.candidate.label()
	text := fmt.Sprintf("element at index %d", c.index)
	element := evaluationText(text)
	return qualifySubject(subject, element)
}

func (c *componentInElement) inspection(i cli.Inspection) resolution[elementRecord] {
	subject := c.label()
	candidate := c.candidate.inspection(i)
	if candidate.status != resolutionFound {
		return candidate.project(elementRecord{}, subject)
	}
	if c.index >= len(candidate.value.Elements) {
		detail := evaluationText("element is absent")
		r := resolution[elementRecord]{
			status:  resolutionAbsent,
			subject: subject,
			detail:  detail,
		}
		return r
	}
	ref := cli.ValueElementReference{
		Candidate: candidate.value.ID,
		Index:     c.index,
	}
	element := elementRecord{
		ref:    ref,
		record: candidate.value.Elements[c.index],
	}
	r := resolution[elementRecord]{
		status:  resolutionFound,
		value:   element,
		subject: subject,
	}
	return r
}

func (l ValueComponentLocator) label() evaluationField {
	switch c := l.coordinate.(type) {
	case *componentInElement:
		return c.label()
	case *componentInEntryKey:
		subject := c.entry.label()
		key := evaluationText("key")
		return qualifySubject(subject, key)
	case *componentInEntryValue:
		subject := c.entry.label()
		value := evaluationText("value")
		return qualifySubject(subject, value)
	default:
		return evaluationText("value component")
	}
}

func (l ValueComponentLocator) invalid() (evaluationField, evaluationField) {
	switch c := l.coordinate.(type) {
	case *componentInElement:
		if c.positioned() {
			return c.candidate.invalid()
		}
	case *componentInEntryKey:
		return c.entry.componentInvalid()
	case *componentInEntryValue:
		return c.entry.componentInvalid()
	case nil:
		detail := evaluationText("invalid value-component locator")
		return nil, detail
	}
	subject := evaluationText("value component")
	detail := evaluationText("invalid value-component locator")
	return subject, detail
}

// The entry's own invalidity and a key/value coordinate's inherited invalidity
// have distinct witnesses. Preserve the actual entry owner in either case.
func (l ValueEntryLocator) componentInvalid() (evaluationField, evaluationField) {
	switch l.position.admission() {
	case entryAdmitted:
		return nil, nil
	case entryCandidateInvalid:
		subject := l.label()
		detail := evaluationText("invalid value-candidate locator")
		return subject, detail
	default:
		subject := l.label()
		detail := evaluationText("invalid value-entry locator")
		return subject, detail
	}
}

// The seven property/relationship expectations admit the component first.
func (l ValueComponentLocator) inspection(i cli.Inspection) resolution[cli.ValueComponentInspection] {
	switch c := l.coordinate.(type) {
	case *componentInElement:
		r := c.inspection(i)
		return r.project(r.value.record, r.subject)
	case *componentInEntryKey:
		r := c.entry.inspection(i)
		key := evaluationText("key")
		subject := qualifySubject(r.subject, key)
		return r.project(r.value.record.Key, subject)
	case *componentInEntryValue:
		r := c.entry.inspection(i)
		value := evaluationText("value")
		subject := qualifySubject(r.subject, value)
		return r.project(r.value.record.Value, subject)
	default:
		panic("clitest: invalid admitted component coordinate")
	}
}

// An embedded component can be replaced by the caller. An element relationship
// admits only a component whose coordinate actually selects an element.
func (l ValueElementLocator) invalid() (evaluationField, evaluationField) {
	c, ok := l.coordinate.(*componentInElement)
	if !ok || !c.positioned() {
		label := l.label()
		subject := relationCoordinate(label)
		detail := evaluationText("invalid value-element locator")
		return subject, detail
	}
	return c.candidate.invalid()
}

func (l ValueElementLocator) inspectionReference(i cli.Inspection) resolution[cli.ValueElementReference] {
	c, ok := l.coordinate.(*componentInElement)
	if !ok {
		panic("clitest: invalid admitted element coordinate")
	}
	r := c.inspection(i)
	return r.identity(r.value.ref)
}

type componentInputText struct {
	component ValueComponentLocator
	text      string
}

func (componentInputText) inspectionExpectation() {}

func (e componentInputText) invalid() (evaluationResult, bool) {
	subject := e.component.label()
	expected := evaluationText("requested raw input text")
	missing := evaluationText("invalid value-component locator")
	return operandFailure(subject, expected, missing, e.component)
}

func (e componentInputText) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.component.inspection(i)
	expected := evaluationText("requested raw input text")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	return proveRawInputText(r.subject, e.text, r.value.Input, r.value.Sensitive)
}

type componentText struct {
	component ValueComponentLocator
	text      string
}

func (componentText) inspectionExpectation() {}

func (e componentText) invalid() (evaluationResult, bool) {
	subject := e.component.label()
	expected := evaluationText("requested canonical text")
	missing := evaluationText("invalid value-component locator")
	return operandFailure(subject, expected, missing, e.component)
}

func (e componentText) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.component.inspection(i)
	expected := evaluationText("requested canonical text")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	return proveCanonicalText(r.subject, e.text, r.value.Representation, r.value.Sensitive)
}

type componentTokens struct {
	component ValueComponentLocator
	tokens    []string
}

func (componentTokens) inspectionExpectation() {}

func (e componentTokens) invalid() (evaluationResult, bool) {
	subject := e.component.label()
	expected := requirementExactCanonicalTokens
	missing := evaluationText("invalid value-component locator")
	return operandFailure(subject, expected, missing, e.component)
}

func (e componentTokens) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.component.inspection(i)
	expected := requirementExactCanonicalTokens
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	return proveCanonicalTokens(r.subject, e.tokens, r.value.Representation, r.value.Sensitive)
}

type componentRedacted struct {
	component ValueComponentLocator
}

func (componentRedacted) inspectionExpectation() {}

func (e componentRedacted) invalid() (evaluationResult, bool) {
	subject := e.component.label()
	expected := evaluationText("redacted canonical representation")
	missing := evaluationText("invalid value-component locator")
	return operandFailure(subject, expected, missing, e.component)
}

func (e componentRedacted) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.component.inspection(i)
	expected := evaluationText("redacted canonical representation")
	if r.status != resolutionFound {
		return r.failure(expected)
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

type componentOrigins struct {
	component ValueComponentLocator
	origins   []InputOriginLocator
}

func (componentOrigins) inspectionExpectation() {}

func (e componentOrigins) invalid() (evaluationResult, bool) {
	subject := e.component.label()
	expected := requirementExactOrigins
	missing := evaluationText("invalid value-component locator")
	if outcome, invalid := operandFailure(subject, expected, missing, e.component); invalid {
		return outcome, true
	}
	missing = evaluationText("invalid origin locator in expected collection")
	return originsInvalid(subject, expected, missing, e.origins)
}

func (e componentOrigins) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.component.inspection(i)
	expected := requirementExactOrigins
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	comparison := compareOrigins(r.value.Origins, e.origins, i)
	return comparison.compareAs(r.subject, expected, originIDsLabel)
}

type componentSensitive struct {
	component ValueComponentLocator
}

func (componentSensitive) inspectionExpectation() {}

func (e componentSensitive) invalid() (evaluationResult, bool) {
	subject := e.component.label()
	expected := requirementSensitive
	missing := evaluationText("invalid value-component locator")
	return operandFailure(subject, expected, missing, e.component)
}

func (e componentSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.component.inspection(i)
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

func (componentDomainEntry) inspectionExpectation() {}

func (e componentDomainEntry) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.component.inspection(i)
	match := domainMatch{
		id:        r.value.DomainEntry,
		sensitive: r.value.Sensitive,
	}
	actual := r.project(match, r.subject)
	return e.entry.match(actual, i)
}

func (e componentDomainEntry) invalid() (evaluationResult, bool) {
	subject := e.component.label()
	requirement := e.entry.relationRequirement()
	missing := evaluationText("invalid value-component locator")
	if outcome, invalid := operandFailure(subject, requirement, missing, e.component); invalid {
		return outcome, true
	}
	return e.entry.relationInvalid(subject, requirement)
}

// ValueProducerLocator identifies one producer record for a value in Inspection
// for clitest semantic expectation. Its zero value is invalid.
type ValueProducerLocator struct {
	_        [0]func()
	position *producerPosition
}

// ProducerAt returns the producer at index in the value's authoritative producer order.
func (l ValueLocator) ProducerAt(index int) ValueProducerLocator {
	position := &producerPosition{
		value: l,
		index: index,
	}
	result := ValueProducerLocator{
		position: position,
	}
	return result
}

// ProducersExactly returns an expectation that checks the located value has exactly the
// requested producer records in authoritative public order.
func (l ValueLocator) ProducersExactly(producers ...ValueProducerLocator) InspectionExpectation {
	producers = slices.Clone(producers)
	e := valueProducers{
		value:     l,
		producers: producers,
	}
	return e
}

// Kind returns an expectation that checks the producer has the requested ValueProducerKind.
func (l ValueProducerLocator) Kind(source cli.ValueProducerKind) InspectionExpectation {
	e := producerKind{
		producer: l,
		kind:     source,
	}
	return e
}

// Tier returns an expectation that checks the producer occupies the requested ResolutionTier.
func (l ValueProducerLocator) Tier(tier cli.ResolutionTier) InspectionExpectation {
	e := producerTier{
		producer: l,
		tier:     tier,
	}
	return e
}

// Outcome returns an expectation that checks the producer has the requested
// ValueProducerOutcome.
func (l ValueProducerLocator) Outcome(outcome cli.ValueProducerOutcome) InspectionExpectation {
	e := producerOutcome{
		producer: l,
		outcome:  outcome,
	}
	return e
}

// Sensitive returns an expectation that checks the producer is sensitive; mismatch reporting
// preserves redaction.
func (l ValueProducerLocator) Sensitive() InspectionExpectation {
	e := producerSensitive{
		producer: l,
	}
	return e
}

// BlockedByExactly returns an expectation that checks the producer's blocking value IDs are
// exactly the requested values in authoritative order.
func (l ValueProducerLocator) BlockedByExactly(values ...ValueLocator) InspectionExpectation {
	values = slices.Clone(values)
	e := producerBlockers{
		producer: l,
		values:   values,
	}
	return e
}

// OriginsExactly returns an expectation that checks the producer's public input-origin
// relationship is exactly the requested origins in authoritative order.
func (l ValueProducerLocator) OriginsExactly(origins ...InputOriginLocator) InspectionExpectation {
	origins = slices.Clone(origins)
	e := producerOrigins{
		producer: l,
		origins:  origins,
	}
	return e
}

// DependenciesExactly returns an expectation that checks the producer's value dependencies are
// exactly the requested values in authoritative order.
func (l ValueProducerLocator) DependenciesExactly(values ...ValueLocator) InspectionExpectation {
	values = slices.Clone(values)
	e := producerDependencies{
		producer: l,
		values:   values,
	}
	return e
}

type producerPosition struct {
	value ValueLocator
	index int
}

// A producer is identified by its destination and its position in that
// destination's producer list, not by a new globally assigned ID.
type producerRef struct {
	owner cli.ValueID
	index int
}

type producerRecord struct {
	ref    producerRef
	record cli.ValueProducerInspection
}

func (l ValueProducerLocator) label() evaluationField {
	if l.position == nil {
		return evaluationText("value producer")
	}
	owner := l.position.value.label()
	text := fmt.Sprintf("producer at index %d", l.position.index)
	name := evaluationText(text)
	return qualifySubject(owner, name)
}

func (l ValueProducerLocator) relationLabel() evaluationField {
	label := l.label()
	return relationCoordinate(label)
}

func (l ValueProducerLocator) invalid() (evaluationField, evaluationField) {
	if l.position == nil {
		return nil, evaluationText("invalid value-producer locator")
	}
	if l.position.index < 0 || !l.position.value.valid() {
		label := l.label()
		return label, evaluationText("invalid value-producer locator")
	}
	return nil, nil
}

func (l ValueProducerLocator) inspection(i cli.Inspection) resolution[producerRecord] {
	subject := l.label()
	parent := l.position.value.inspectionRecord(i)
	if parent.status != resolutionFound {
		return parent.project(producerRecord{}, subject)
	}
	index := l.position.index
	if index < len(parent.value.Producers) {
		ref := producerRef{
			owner: parent.value.ID,
			index: index,
		}
		record := producerRecord{
			ref:    ref,
			record: parent.value.Producers[index],
		}
		r := resolution[producerRecord]{
			status:  resolutionFound,
			value:   record,
			subject: subject,
		}
		return r
	}
	r := resolution[producerRecord]{
		subject: subject,
	}
	if parent.value.State == cli.ResolutionStateUnknown {
		r.status = resolutionNotProvable
		r.detail = evaluationText("value resolution is incomplete")
		return r
	}
	r.status = resolutionAbsent
	r.detail = evaluationText("producer is absent")
	return r
}

func (l ValueProducerLocator) inspectionRef(i cli.Inspection) resolution[producerRef] {
	r := l.inspection(i)
	return r.identity(r.value.ref)
}

// The producer's sensitivity protects either role of a property mismatch.
// Comparison is complete before this witness is constructed.
func producerMismatch(r resolution[producerRecord], expected, actual evaluationField) evaluationResult {
	if r.value.record.Sensitive {
		expected = evaluationText("redacted expected producer property")
		actual = evaluationText("redacted observed producer property")
	}
	return disprovedResult(r.subject, expected, actual)
}

type producerKind struct {
	producer ValueProducerLocator
	kind     cli.ValueProducerKind
}

func (producerKind) inspectionExpectation() {}

func (e producerKind) requirement() evaluationField {
	text := fmt.Sprintf("producer kind %v", e.kind)
	return evaluationText(text)
}

func (e producerKind) invalid() (evaluationResult, bool) {
	subject := e.producer.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-producer locator")
	return operandFailure(subject, expected, missing, e.producer)
}

func (e producerKind) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.producer.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.record.Kind == e.kind {
		return provedResult
	}
	text := fmt.Sprintf("producer kind %v", r.value.record.Kind)
	actual := evaluationText(text)
	return producerMismatch(r, expected, actual)
}

type producerTier struct {
	producer ValueProducerLocator
	tier     cli.ResolutionTier
}

func (producerTier) inspectionExpectation() {}

func (e producerTier) requirement() evaluationField {
	text := fmt.Sprintf("tier %v", e.tier)
	return evaluationText(text)
}

func (e producerTier) invalid() (evaluationResult, bool) {
	subject := e.producer.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-producer locator")
	return operandFailure(subject, expected, missing, e.producer)
}

func (e producerTier) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.producer.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.record.Tier == e.tier {
		return provedResult
	}
	text := fmt.Sprintf("tier %v", r.value.record.Tier)
	actual := evaluationText(text)
	return producerMismatch(r, expected, actual)
}

type producerOutcome struct {
	producer ValueProducerLocator
	outcome  cli.ValueProducerOutcome
}

func (producerOutcome) inspectionExpectation() {}

func (e producerOutcome) requirement() evaluationField {
	text := fmt.Sprintf("outcome %v", e.outcome)
	return evaluationText(text)
}

func (e producerOutcome) invalid() (evaluationResult, bool) {
	subject := e.producer.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-producer locator")
	return operandFailure(subject, expected, missing, e.producer)
}

func (e producerOutcome) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.producer.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.record.Outcome == e.outcome {
		return provedResult
	}
	text := fmt.Sprintf("outcome %v", r.value.record.Outcome)
	actual := evaluationText(text)
	return producerMismatch(r, expected, actual)
}

type producerSensitive struct {
	producer ValueProducerLocator
}

func (producerSensitive) inspectionExpectation() {}

func (e producerSensitive) requirement() evaluationField {
	return requirementSensitive
}

func (e producerSensitive) invalid() (evaluationResult, bool) {
	subject := e.producer.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-producer locator")
	return operandFailure(subject, expected, missing, e.producer)
}

func (e producerSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.producer.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.record.Sensitive {
		return provedResult
	}
	actual := evaluationText("sensitive=false")
	return producerMismatch(r, expected, actual)
}

type producerBlockers struct {
	producer ValueProducerLocator
	values   []ValueLocator
}

func (producerBlockers) inspectionExpectation() {}

func (e producerBlockers) requirement() evaluationField {
	return evaluationText("exact blocked by")
}

func (e producerBlockers) invalid() (evaluationResult, bool) {
	subject := e.producer.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-producer locator")
	if outcome, invalid := operandFailure(subject, expected, missing, e.producer); invalid {
		return outcome, true
	}
	missing = evaluationText("invalid value locator in expected collection")
	return listFailure(subject, expected, missing, e.values)
}

func (e producerBlockers) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.producer.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	ids := r.value.record.BlockedBy
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.inspectionID(i)
	}
	c := compareOrder(ids, e.values, resolve)
	return producerOrderResult(r, expected, "blocked by IDs", c)
}

type producerDependencies struct {
	producer ValueProducerLocator
	values   []ValueLocator
}

func (producerDependencies) inspectionExpectation() {}

func (e producerDependencies) requirement() evaluationField {
	return evaluationText("exact dependencies")
}

func (e producerDependencies) invalid() (evaluationResult, bool) {
	subject := e.producer.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-producer locator")
	if outcome, invalid := operandFailure(subject, expected, missing, e.producer); invalid {
		return outcome, true
	}
	missing = evaluationText("invalid value locator in expected collection")
	return listFailure(subject, expected, missing, e.values)
}

func (e producerDependencies) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.producer.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	ids := r.value.record.Dependencies
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.inspectionID(i)
	}
	c := compareOrder(ids, e.values, resolve)
	return producerOrderResult(r, expected, "dependencies IDs", c)
}

type producerOrigins struct {
	producer ValueProducerLocator
	origins  []InputOriginLocator
}

func (producerOrigins) inspectionExpectation() {}

func (e producerOrigins) requirement() evaluationField {
	return requirementExactOrigins
}

func (e producerOrigins) invalid() (evaluationResult, bool) {
	subject := e.producer.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-producer locator")
	if outcome, invalid := operandFailure(subject, expected, missing, e.producer); invalid {
		return outcome, true
	}
	missing = evaluationText("invalid origin locator in expected collection")
	return originsInvalid(subject, expected, missing, e.origins)
}

func (e producerOrigins) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.producer.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	ids := r.value.record.Origins
	c := compareOrigins(ids, e.origins, i)
	return producerOrderResult(r, expected, originIDsLabel, c)
}

func producerOrderResult[ID comparable](r resolution[producerRecord], expected evaluationField, name string, c orderedComparison[ID]) evaluationResult {
	if c.unresolved != nil {
		return c.unresolved.result(r.subject, expected)
	}
	if c.matches() {
		return provedResult
	}
	actual := cardinalityField{
		name:  name,
		count: c.actualCount,
	}
	return producerMismatch(r, expected, actual)
}

func proveCanonicalText(subject evaluationField, expected string, r *cli.ValueRepresentation, sensitive bool) evaluationResult {
	requirement := evaluationText("requested canonical text")
	if r == nil {
		return disprovedResult(subject, requirement, requirementNoCanonicalRepresentation)
	}
	if r.Kind == cli.ValueRepresentationText && !r.Redacted {
		matches := r.Text == expected
		if matches {
			return provedResult
		}
	}
	if r.Redacted {
		detail := evaluationText("protected canonical representation (redacted)")
		return disprovedResult(subject, requirement, detail)
	}
	if sensitive {
		detail := evaluationText("protected canonical representation")
		return disprovedResult(subject, requirement, detail)
	}
	if r.Kind == cli.ValueRepresentationUnknown {
		return disprovedResult(subject, requirement, requirementNoCanonicalRepresentation)
	}
	if r.Kind != cli.ValueRepresentationText {
		text := fmt.Sprintf("canonical representation kind %v", r.Kind)
		actual := evaluationText(text)
		return disprovedResult(subject, requirement, actual)
	}
	return publicTextMismatch(subject, "canonical text", expected, r.Text)
}

func proveCanonicalTokens(subject evaluationField, expected []string, r *cli.ValueRepresentation, sensitive bool) evaluationResult {
	requirement := requirementExactCanonicalTokens
	if r == nil {
		return disprovedResult(subject, requirement, requirementNoCanonicalRepresentation)
	}
	if r.Kind == cli.ValueRepresentationTokens && !r.Redacted {
		matches := slices.Equal(r.Tokens, expected)
		if matches {
			return provedResult
		}
	}
	if r.Redacted {
		detail := evaluationText("protected canonical representation (redacted)")
		return disprovedResult(subject, requirement, detail)
	}
	if sensitive {
		detail := evaluationText("protected canonical representation")
		return disprovedResult(subject, requirement, detail)
	}
	if r.Kind == cli.ValueRepresentationUnknown {
		return disprovedResult(subject, requirement, requirementNoCanonicalRepresentation)
	}
	if r.Kind != cli.ValueRepresentationTokens {
		text := fmt.Sprintf("canonical representation kind %v", r.Kind)
		actual := evaluationText(text)
		return disprovedResult(subject, requirement, actual)
	}
	if len(expected) != len(r.Tokens) {
		want := cardinalityField{
			name:  "canonical tokens",
			count: len(expected),
		}
		actual := cardinalityField{
			name:  "canonical tokens",
			count: len(r.Tokens),
		}
		return disprovedResult(subject, want, actual)
	}
	for index, token := range expected {
		if token != r.Tokens[index] {
			name := fmt.Sprintf("canonical token %d", index)
			return publicTextMismatch(subject, name, token, r.Tokens[index])
		}
	}
	return provedResult
}

func proveRawInputText(subject evaluationField, expected string, input *cli.ValueInputInspection, sensitive bool) evaluationResult {
	requirement := evaluationText("requested input text")
	if input == nil {
		actual := observed(subjectRawInput, observationAbsent)
		return disprovedResult(subject, requirement, actual)
	}
	if !input.Redacted {
		matches := input.Text == expected
		if matches {
			return provedResult
		}
	}
	if input.Redacted {
		actual := evaluationText("protected input text (redacted)")
		return disprovedResult(subject, requirement, actual)
	}
	if sensitive {
		actual := evaluationText("protected input text")
		return disprovedResult(subject, requirement, actual)
	}
	return publicTextMismatch(subject, "raw input text", expected, input.Text)
}
