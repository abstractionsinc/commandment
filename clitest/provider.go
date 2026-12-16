package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// CommandProviderLocator identifies one command-provider declaration or
// materialization record for clitest semantic expectation. Its zero value is invalid.
type CommandProviderLocator struct {
	_          [0]func()
	coordinate providerCoordinate
}

// InspectionObservedCommandProvidersExactly returns an Inspection expectation that the returned CommandProviders map
// contains exactly the supplied distinct provider identities.
// This is observed membership of the materialized Inspection snapshot; map iteration order is not semantic and provider
// lifecycle/status remains a separate property expectation.
func InspectionObservedCommandProvidersExactly(providers ...CommandProviderLocator) InspectionExpectation {
	states := slices.Clone(providers)
	expectation := observedProviders{
		providers: states,
	}
	return expectation
}

// CommandProviderByID returns a locator for the exact public CommandProviderID in the
// observation being evaluated.
func CommandProviderByID(id cli.CommandProviderID) CommandProviderLocator {
	coordinate := providerByID{
		id: id,
	}
	state := CommandProviderLocator{
		coordinate: coordinate,
	}
	return state
}

// ProviderAt returns a locator for the command provider at index in the located command's
// authoritative public provider order.
func (l CommandLocator) ProviderAt(index int) CommandProviderLocator {
	coordinate := providerInCommand{
		command: l,
		index:   index,
	}
	state := CommandProviderLocator{
		coordinate: coordinate,
	}
	return state
}

// ProvidersExactly returns an expectation that checks the located command's command providers are
// exactly the supplied locators in authoritative public order. Exactness is not inferred from an
// incomplete observation.
func (l CommandLocator) ProvidersExactly(values ...CommandProviderLocator) DeclarationExpectation {
	states := slices.Clone(values)
	expectation := providers{
		command: l,
		items:   states,
	}
	return expectation
}

func (CommandProviderLocator) diagnosticSubject() {}

// Exists returns an expectation that checks the located command provider exists in the
// relevant public declaration observation.
func (l CommandProviderLocator) Exists() DeclarationExpectation {
	e := providerExistence{
		locator:  l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located command provider is absent from
// a complete relevant public declaration domain; incomplete observation cannot manufacture
// absence.
func (l CommandProviderLocator) DoesNotExist() DeclarationExpectation {
	e := providerExistence{
		locator:  l,
		expected: false,
	}
	return e
}

// Outcome returns an expectation that checks the provider materialization outcome in Inspection.
func (l CommandProviderLocator) Outcome(status cli.CommandProviderOutcome) InspectionExpectation {
	value := providerOutcome{
		locator:  l,
		expected: status,
	}
	return value
}

// EntriesExactly returns an expectation that checks the provider committed exactly the
// requested command entries in authoritative public order; truncated Inspection cannot establish
// exactness.
func (l CommandProviderLocator) EntriesExactly(entries ...CommandEntryLocator) InspectionExpectation {
	states := slices.Clone(entries)
	expectation := providerEntries{
		locator: l,
		entries: states,
	}
	return expectation
}

// DependenciesExactly returns an expectation that checks the declared provider dependencies
// are exactly the requested values in authoritative order.
func (l CommandProviderLocator) DependenciesExactly(values ...ValueLocator) DeclarationExpectation {
	states := slices.Clone(values)
	expectation := providerDependencies{
		locator:  l,
		expected: states,
	}
	return expectation
}

// HasLocalization returns an expectation that checks the provider published localization
// payload for this Inspection.
func (l CommandProviderLocator) HasLocalization() InspectionExpectation {
	expectation := providerLocalizationPresence{
		locator: l,
		present: true,
	}
	return expectation
}

// NoLocalization returns an expectation that checks the provider published no localization
// payload; truncated Inspection cannot establish this absence.
func (l CommandProviderLocator) NoLocalization() InspectionExpectation {
	expectation := providerLocalizationPresence{
		locator: l,
		present: false,
	}
	return expectation
}

// LocalizationExactly returns an Inspection expectation that checks the located
// provider's complete canonical localization payload. Use HasLocalization or
// NoLocalization when only presence is under test.
func (l CommandProviderLocator) LocalizationExactly(expected cli.Localization) InspectionExpectation {
	expected = snapshotLocalization(expected)
	expectation := providerLocalizationPayload{
		locator:  l,
		expected: expected,
	}
	return expectation
}

type observedProviders struct {
	providers []CommandProviderLocator
}

type providers struct {
	command CommandLocator
	items   []CommandProviderLocator
}

type providerCoordinate interface{ providerCoordinate() }

type providerByID struct{ id cli.CommandProviderID }

type providerInCommand struct {
	command CommandLocator
	index   int
}

func (providerByID) providerCoordinate()      {}
func (providerInCommand) providerCoordinate() {}

type providerDependencies struct {
	locator  CommandProviderLocator
	expected []ValueLocator
}

type providerLocalizationPresence struct {
	locator CommandProviderLocator
	present bool
}

type providerLocalizationPayload struct {
	locator  CommandProviderLocator
	expected cli.Localization
}

type providerEntries struct {
	locator CommandProviderLocator
	entries []CommandEntryLocator
}

type providerOutcome struct {
	locator  CommandProviderLocator
	expected cli.CommandProviderOutcome
}

func (l CommandProviderLocator) valid() bool {
	if l.coordinate == nil {
		return false
	}
	switch coordinate := l.coordinate.(type) {
	case providerByID:
		return coordinate.id != 0
	case providerInCommand:
		return coordinate.index >= 0 && coordinate.command.valid()
	default:
		return false
	}
}

func (l CommandProviderLocator) label() evaluationField {
	if l.coordinate == nil {
		return subjectCommandProvider
	}
	switch coordinate := l.coordinate.(type) {
	case providerByID:
		field := locatorIDField{
			noun:   subjectCommandProvider,
			prefix: "command provider id",
			value:  uint64(coordinate.id),
		}
		return field
	case providerInCommand:
		command := coordinate.command.label()
		name := subjectAt(subjectCommandProvider, coordinate.index)
		return qualifySubject(command, name)
	default:
		return subjectCommandProvider
	}
}

func (l CommandProviderLocator) inspection(inspection cli.Inspection) resolution[cli.CommandProviderInspection] {
	if invalidSubject, invalidDetail := l.invalid(); invalidDetail != nil {
		r := resolution[cli.CommandProviderInspection]{
			status:  resolutionInvalid,
			subject: invalidSubject,
			detail:  invalidDetail,
		}
		return r
	}
	return l.inspectionRecord(inspection)
}

func (l CommandProviderLocator) inspectionRecord(inspection cli.Inspection) resolution[cli.CommandProviderInspection] {
	var r resolution[cli.CommandProviderInspection]
	label := l.label()
	var id cli.CommandProviderID
	switch coordinate := l.coordinate.(type) {
	case providerByID:
		id = coordinate.id
	case providerInCommand:
		command := coordinate.command.inspectionRecord(inspection)
		if command.status != resolutionFound {
			return command.project(cli.CommandProviderInspection{}, label)
		}
		if coordinate.index >= len(command.value.CommandProviders) {
			if detail := policyBodyGap(command.value.ID, inspection); detail != nil {
				r = resolution[cli.CommandProviderInspection]{
					status:  resolutionNotProvable,
					subject: label,
					detail:  detail,
				}
				return r
			}
			reason := observed(subjectCommandProvider, observationAbsent)
			r = resolution[cli.CommandProviderInspection]{
				status:  resolutionAbsent,
				subject: label,
				detail:  reason,
			}
			return r
		}
		id = command.value.CommandProviders[coordinate.index]
	}
	if id == 0 {
		reason := observed(subjectCommandProvider, observationInvalidLocator)
		r := resolution[cli.CommandProviderInspection]{
			status:  resolutionInvalid,
			subject: label,
			detail:  reason,
		}
		return r
	}
	value, ok := inspection.CommandProviders[id]
	if ok {
		r = resolution[cli.CommandProviderInspection]{
			status:  resolutionFound,
			value:   value,
			subject: label,
		}
		return r
	}
	if _, exact := l.coordinate.(providerByID); !exact {
		r := resolution[cli.CommandProviderInspection]{
			status:  resolutionNotProvable,
			subject: label,
			detail:  evaluationText("relationship points to missing detail"),
		}
		return r
	}
	if detail := catalogGap(inspection); detail != nil {
		r := resolution[cli.CommandProviderInspection]{
			status:  resolutionNotProvable,
			subject: label,
			detail:  detail,
		}
		return r
	}
	reason := observed(subjectCommandProvider, observationAbsent)
	r = resolution[cli.CommandProviderInspection]{
		status:  resolutionAbsent,
		subject: label,
		detail:  reason,
	}
	return r
}

//nolint:dupl // Same typed declaration-record lookup over independent public artifact families; a generic adapter would erase artifact roles.
func (l CommandProviderLocator) schema(schema *cli.Schema) resolution[cli.CommandProviderSchema] {
	label := l.label()
	if schema == nil {
		detail := observed(subjectCommandProvider, observationInvalidLocator)
		r := resolution[cli.CommandProviderSchema]{
			subject: label,
			detail:  detail,
		}
		return r
	}
	var id cli.CommandProviderID
	switch coordinate := l.coordinate.(type) {
	case providerByID:
		id = coordinate.id
	case providerInCommand:
		command := coordinate.command.schemaRecord(schema)
		if command.status != resolutionFound {
			return command.project(cli.CommandProviderSchema{}, label)
		}
		if coordinate.index >= len(command.value.CommandProviders) {
			detail := observed(subjectCommandProvider, observationAbsent)
			r := resolution[cli.CommandProviderSchema]{
				status:  resolutionAbsent,
				subject: label,
				detail:  detail,
			}
			return r
		}
		id = command.value.CommandProviders[coordinate.index]
	}
	if id == 0 {
		detail := observed(subjectCommandProvider, observationInvalidLocator)
		r := resolution[cli.CommandProviderSchema]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
	return declaredRecord(schema.CommandProviders, id, label, subjectCommandProvider)
}

func (l CommandProviderLocator) reference(reference cli.Reference) resolution[cli.CommandProviderReference] {
	label := l.label()
	var id cli.CommandProviderID
	switch coordinate := l.coordinate.(type) {
	case providerByID:
		id = coordinate.id
	case providerInCommand:
		command := coordinate.command.referenceRecord(reference)
		if command.status != resolutionFound {
			return command.project(cli.CommandProviderReference{}, label)
		}
		if coordinate.index >= len(command.value.CommandProviders) {
			detail := observed(subjectCommandProvider, observationAbsent)
			r := resolution[cli.CommandProviderReference]{
				status:  resolutionAbsent,
				subject: label,
				detail:  detail,
			}
			return r
		}
		id = command.value.CommandProviders[coordinate.index]
	}
	if id == 0 {
		detail := observed(subjectCommandProvider, observationInvalidLocator)
		r := resolution[cli.CommandProviderReference]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
	return declaredRecord(reference.CommandProviders, id, label, subjectCommandProvider)
}

func (l CommandProviderLocator) schemaID(s *cli.Schema) resolution[cli.CommandProviderID] {
	label := l.label()
	subject := relationCoordinate(label)
	if s == nil {
		detail := observed(subjectCommandProvider, observationInvalidLocator)
		r := resolution[cli.CommandProviderID]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	switch c := l.coordinate.(type) {
	case providerByID:
		r := resolution[cli.CommandProviderID]{
			status:  resolutionFound,
			value:   c.id,
			subject: subject,
		}
		return r
	case providerInCommand:
		command := c.command.schemaRecord(s)
		providers := command.project(command.value.CommandProviders, subject)
		absent := observed(subjectCommandProvider, observationAbsent)
		return selectAt(providers, c.index, absent)
	default:
		panic("clitest: invalid admitted command member coordinate")
	}
}

func (l CommandProviderLocator) referenceID(ref cli.Reference) resolution[cli.CommandProviderID] {
	label := l.label()
	subject := relationCoordinate(label)
	switch c := l.coordinate.(type) {
	case providerByID:
		r := resolution[cli.CommandProviderID]{
			status:  resolutionFound,
			value:   c.id,
			subject: subject,
		}
		return r
	case providerInCommand:
		command := c.command.referenceRecord(ref)
		providers := command.project(command.value.CommandProviders, subject)
		absent := observed(subjectCommandProvider, observationAbsent)
		return selectAt(providers, c.index, absent)
	default:
		panic("clitest: invalid admitted command member coordinate")
	}
}

//nolint:dupl // CommandDefault and CommandProvider have distinct typed identity domains.
func (l CommandProviderLocator) inspectionID(i cli.Inspection) resolution[cli.CommandProviderID] {
	label := l.label()
	subject := relationCoordinate(label)
	switch c := l.coordinate.(type) {
	case providerByID:
		r := resolution[cli.CommandProviderID]{
			status:  resolutionFound,
			value:   c.id,
			subject: subject,
		}
		return r
	case providerInCommand:
		command := c.command.inspectionRecord(i)
		if command.status != resolutionFound {
			return command.project(cli.CommandProviderID(0), subject)
		}
		providers := command.project(command.value.CommandProviders, subject)
		absent := observed(subjectCommandProvider, observationAbsent)
		selected := selectAt(providers, c.index, absent)
		if selected.status == resolutionAbsent {
			if !bodyRetained(command.value.ID, i) {
				selected.status = resolutionNotProvable
				selected.detail = evaluationText("command-provider collection is not closed")
			}
		}
		return selected
	default:
		panic("clitest: invalid admitted command member coordinate")
	}
}

func (observedProviders) inspectionExpectation() {}

func (e observedProviders) evaluateInspection(inspection cli.Inspection) evaluationResult {
	subject := evaluationText("observed command providers")
	requirement := evaluationText("exact distinct semantic providers in returned snapshot")
	seen := make(map[cli.CommandProviderID]struct{}, len(e.providers))
	var absent, duplicate *int
	for index, state := range e.providers {
		// An exact typed ID is an authored identity, not an authoritative catalog lookup.
		// A relative provider coordinate still needs its original owner's evidence.
		r := state.inspectionID(inspection)
		if r.status != resolutionFound {
			r.subject = qualifySubject(subject, r.subject)
			prefix := fmt.Sprintf("provider %d: ", index)
			r.detail = withDetail(prefix, r.detail)
			return r.failure(requirement)
		}
		id := r.value
		if _, ok := inspection.CommandProviders[id]; !ok && absent == nil {
			absent = new(index)
		}
		if _, ok := seen[id]; ok && duplicate == nil {
			duplicate = new(index)
		}
		seen[id] = struct{}{}
	}
	if absent != nil {
		text := fmt.Sprintf("provider at position %d is not in observed snapshot", *absent)
		detail := evaluationText(text)
		return disprovedResult(subject, requirement, detail)
	}
	if duplicate != nil {
		text := fmt.Sprintf("duplicate expected provider at position %d", *duplicate)
		detail := evaluationText(text)
		return disprovedResult(subject, requirement, detail)
	}
	if len(inspection.CommandProviders) != len(e.providers) {
		want := fmt.Sprintf("exactly %d providers", len(e.providers))
		expected := evaluationText(want)
		actualText := fmt.Sprintf("%d observed providers", len(inspection.CommandProviders))
		actual := evaluationText(actualText)
		return disprovedResult(subject, expected, actual)
	}
	return provedResult
}

func (e observedProviders) invalid() (evaluationResult, bool) {
	subject := evaluationText("observed command providers")
	expected := evaluationText("observed provider collection")
	missing := observed(subjectCommandProvider, observationInvalidLocator)
	return listFailure(subject, expected, missing, e.providers)
}

func (providers) schemaExpectation() {}

func (providers) referenceExpectation() {}

func (providers) inspectionExpectation() {}

func (e providers) evaluateSchema(schema *cli.Schema) evaluationResult {
	command := e.command.schemaRecord(schema)
	if command.status != resolutionFound {
		expected := evaluationText("providers exactly")
		return command.failure(expected)
	}
	providers := evaluationText("providers")
	label := qualifySubject(command.subject, providers)
	resolve := func(l CommandProviderLocator) resolution[cli.CommandProviderID] {
		return l.schemaID(schema)
	}
	comparison := compareOrder(command.value.CommandProviders, e.items, resolve)
	return comparison.result(label, "providers")
}

func (e providers) evaluateReference(reference cli.Reference) evaluationResult {
	command := e.command.referenceRecord(reference)
	if command.status != resolutionFound {
		expected := evaluationText("providers exactly")
		return command.failure(expected)
	}
	providers := evaluationText("providers")
	label := qualifySubject(command.subject, providers)
	resolve := func(l CommandProviderLocator) resolution[cli.CommandProviderID] {
		return l.referenceID(reference)
	}
	comparison := compareOrder(command.value.CommandProviders, e.items, resolve)
	return comparison.result(label, "providers")
}

func (e providers) evaluateInspection(inspection cli.Inspection) evaluationResult {
	c := e.command.localCollection(inspection, "providers")
	if failure, failed := c.failure(); failed {
		return failure
	}
	resolve := func(l CommandProviderLocator) resolution[cli.CommandProviderID] {
		return l.inspectionID(inspection)
	}
	comparison := compareOrder(c.command.value.CommandProviders, e.items, resolve)
	subject := c.subject()
	return comparison.result(subject, c.name)
}

func (e providers) invalid() (evaluationResult, bool) {
	return e.command.collectionFailure("providers", subjectCommandProvider, e.items)
}

func (providerDependencies) schemaExpectation() {}

func (providerDependencies) referenceExpectation() {}

func (providerDependencies) inspectionExpectation() {}

func (e providerDependencies) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	if r.status != resolutionFound {
		expected := evaluationText("exact dependencies")
		return r.failure(expected)
	}
	actual := r.value.Dependencies
	name := dependenciesLabel
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.schemaID(schema)
	}
	return compareValues(r.subject, actual, e.expected, resolve, name)
}

func (e providerDependencies) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	if r.status != resolutionFound {
		expected := evaluationText("exact dependencies")
		return r.failure(expected)
	}
	actual := r.value.Dependencies
	name := dependenciesLabel
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.referenceID(reference)
	}
	return compareValues(r.subject, actual, e.expected, resolve, name)
}

func (e providerDependencies) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionRecord(inspection)
	if r.status != resolutionFound {
		expected := evaluationText("exact dependencies")
		return r.failure(expected)
	}
	actual := r.value.Dependencies
	name := dependenciesLabel
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.inspectionID(inspection)
	}
	return compareValues(r.subject, actual, e.expected, resolve, name)
}

func (providerLocalizationPresence) inspectionExpectation() {}

func (e providerLocalizationPresence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	expect := "localization present"
	if !e.present {
		expect = "no localization"
	}
	if r.status != resolutionFound {
		expected := evaluationText(expect)
		return r.failure(expected)
	}
	actual := r.value.Localization != nil
	if actual == e.present {
		return provedResult
	}
	expected := evaluationText(expect)
	seen := fmt.Sprintf("localization present=%t", actual)
	detail := evaluationText(seen)
	return disprovedResult(r.subject, expected, detail)
}

func (e providerLocalizationPresence) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (providerLocalizationPayload) inspectionExpectation() {}

func (e providerLocalizationPayload) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.locator.inspection(i)

	requirement := evaluationText("exact provider localization")
	localization := formatLocalization(e.expected)
	expected := qualifySubject(requirement, localization)

	if r.status != resolutionFound {
		return r.failure(expected)
	}

	name := evaluationText("localization")
	subject := qualifySubject(r.subject, name)

	if r.value.Localization == nil {
		actual := evaluationText("localization is absent")
		return disprovedResult(subject, expected, actual)
	}

	if actual := compareLocalization(e.expected, *r.value.Localization); actual != nil {
		return disprovedResult(subject, expected, actual)
	}

	return provedResult
}

func (e providerLocalizationPayload) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (providerEntries) inspectionExpectation() {}

func (e providerEntries) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionRecord(inspection)
	if r.status != resolutionFound {
		expected := evaluationText("exact provider command entries in authoritative order")
		return r.failure(expected)
	}
	resolve := func(state CommandEntryLocator) resolution[cli.CommandEntryID] {
		r := state.inspectionID(inspection)
		label := state.label()
		r.subject = relationCoordinate(label)
		return r
	}
	comparison := compareOrder(r.value.CommandEntries, e.entries, resolve)
	expected := evaluationText("exact provider command entries in authoritative order")
	return comparison.compareAs(r.subject, expected, "entry IDs")
}

func (e providerEntries) invalid() (evaluationResult, bool) {
	if subject, detail := e.locator.invalid(); detail != nil {
		expected := evaluationText("provider entries exact ordered collection")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	parent := e.locator.label()
	entries := evaluationText("entries")
	witness := qualifySubject(parent, entries)
	expected := evaluationText("provider entries exact ordered collection")
	missing := observed(subjectCommandEntry, observationInvalidLocator)
	return listFailure(witness, expected, missing, e.entries)
}

func (providerOutcome) inspectionExpectation() {}

func (e providerOutcome) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("outcome")
	value := r.project(r.value.Outcome, r.subject)
	return compareQualified(value, name, e.expected)
}

func (e providerOutcome) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e providerDependencies) invalid() (evaluationResult, bool) {
	subject := e.locator.label()
	requirement := evaluationText("exact dependencies")
	missing := observed(subjectCommandProvider, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, e.locator); invalid {
		return outcome, true
	}
	detail := observed(subjectValue, observationInvalidLocator)
	return listFailure(subject, requirement, detail, e.expected)
}

func (l CommandProviderLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectCommandProvider, observationInvalidLocator)
	return label, detail
}

type providerExistence struct {
	locator  CommandProviderLocator
	expected bool
}

func (providerExistence) schemaExpectation() {}

func (providerExistence) referenceExpectation() {}

func (providerExistence) inspectionExpectation() {}

func (e providerExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	return r.existence(e.expected)
}

func (e providerExistence) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	return r.existence(e.expected)
}

func (e providerExistence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionRecord(inspection)
	return r.existence(e.expected)
}

func (e providerExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.locator, requirement)
}
