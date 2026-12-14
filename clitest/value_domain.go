package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// ValueDomainLocator identifies one value-domain use associated with a value for
// clitest semantic expectation. A value domain has no independent public domain ID;
// the locator follows the public value/domain relationship. Its zero value is
// invalid.
type ValueDomainLocator struct {
	_          [0]func()
	coordinate *domainCoordinate
}

// ValueDomainEntryLocator identifies one exact value-domain entry declaration
// for clitest semantic expectation. Its zero value is invalid.
type ValueDomainEntryLocator struct {
	_          [0]func()
	coordinate domainEntryCoordinate
}

// InspectionObservedValueDomainsExactly returns an Inspection expectation that Inspection.ValueDomains contains exactly
// the supplied domains in the same public slice order.
// The expectation checks the returned observation order rather than inventing a separate domain identity namespace.
func InspectionObservedValueDomainsExactly(domains ...ValueDomainLocator) InspectionExpectation {
	states := slices.Clone(domains)
	expectation := observedDomains{
		domains: states,
	}
	return expectation
}

// InspectionObservedValueDomainEntriesExactly returns an Inspection expectation that the returned ValueDomainEntries
// map contains exactly the supplied distinct semantic entries.
// The map has no semantic iteration order; entry identity and relationships are resolved through the public Inspection
// observation.
func InspectionObservedValueDomainEntriesExactly(entries ...ValueDomainEntryLocator) InspectionExpectation {
	states := slices.Clone(entries)
	expectation := observedDomainEntries{
		entries: states,
	}
	return expectation
}

// ValueDomainEntryByID returns a locator for the exact public ValueDomainEntryID in the
// observation being evaluated.
func ValueDomainEntryByID(id cli.ValueDomainEntryID) ValueDomainEntryLocator {
	coordinate := domainEntryByID{
		id: id,
	}
	locator := ValueDomainEntryLocator{
		coordinate: coordinate,
	}
	return locator
}

// Origin returns an expectation that checks the located value-domain entry has the
// framework-established DeclarationOrigin expected.
func (l ValueDomainEntryLocator) Origin(expected cli.DeclarationOrigin) DeclarationExpectation {
	e := domainEntryOrigin{
		entry:  l,
		origin: expected,
	}
	return e
}

// ReleaseLifecycle returns an expectation that checks the located value-domain entry has the exact
// public release-lifecycle metadata expected.
func (l ValueDomainEntryLocator) ReleaseLifecycle(expected cli.ReleaseLifecycle) DeclarationExpectation {
	e := domainEntryRelease{
		entry:   l,
		release: expected,
	}
	return e
}

// NotReplaced returns an expectation that checks the located value-domain entry has no public
// declaration-replacement relationship. Incomplete observation cannot manufacture replacement
// absence.
func (l ValueDomainEntryLocator) NotReplaced() DeclarationExpectation {
	e := domainEntryNoReplacement{
		entry: l,
	}
	return e
}

// ReplacementPresentation returns an expectation that checks the located value-domain entry
// replacement carries the expected public presentation text.
func (l ValueDomainEntryLocator) ReplacementPresentation(expected string) DeclarationExpectation {
	e := domainEntryReplacementPresentation{
		entry:        l,
		presentation: expected,
	}
	return e
}

// ReplacementTargetDeprecatedDuringMigration returns an expectation that checks the located
// value-domain entry replacement carries the expected migration-deprecation marker.
func (l ValueDomainEntryLocator) ReplacementTargetDeprecatedDuringMigration(expected bool) DeclarationExpectation {
	e := domainEntryMigration{
		entry:      l,
		deprecated: expected,
	}
	return e
}

// Exists returns an expectation that checks the located value-domain entry exists in the
// relevant public declaration observation.
func (l ValueDomainEntryLocator) Exists() DeclarationExpectation {
	e := domainEntryExistence{
		locator:  l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located value-domain entry is absent
// from a complete relevant public declaration domain; incomplete observation cannot
// manufacture absence.
func (l ValueDomainEntryLocator) DoesNotExist() DeclarationExpectation {
	e := domainEntryExistence{
		locator:  l,
		expected: false,
	}
	return e
}

// Kind returns an expectation that checks the value-domain entry has the requested
// ValueDomainEntryKind.
func (l ValueDomainEntryLocator) Kind(v cli.ValueDomainEntryKind) DeclarationExpectation {
	value := domainEntryKind{
		locator:  l,
		expected: v,
	}
	return value
}

// Hidden returns an expectation that checks the value-domain entry is declared hidden.
func (l ValueDomainEntryLocator) Hidden() DeclarationExpectation {
	value := domainEntryHidden{
		locator: l,
	}
	return value
}

// Lifecycle returns an expectation that checks the value-domain entry has the requested
// declared lifecycle state.
func (l ValueDomainEntryLocator) Lifecycle(v cli.LifecycleState) DeclarationExpectation {
	value := domainEntryLifecycle{
		locator:  l,
		expected: v,
	}
	return value
}

// ReplacedBy returns an expectation that checks the value-domain entry's replacement targets
// the exact heterogeneous declaration identity identified by the supplied locator.
func (l ValueDomainEntryLocator) ReplacedBy(v DeclarationIdentityLocator) DeclarationExpectation {
	value := domainEntryReplacement{
		locator:  l,
		expected: v,
	}
	return value
}

// Available returns an expectation that checks the located value-domain entry is available in
// the effective public declaration observation (Reference or Inspection).
func (l ValueDomainEntryLocator) Available() EffectiveDeclarationExpectation {
	e := domainEntryAvailability{
		entry:     l,
		available: true,
	}
	return e
}

// Unavailable returns an expectation that checks the located value-domain entry is unavailable
// in the effective public declaration observation (Reference or Inspection).
func (l ValueDomainEntryLocator) Unavailable() EffectiveDeclarationExpectation {
	e := domainEntryAvailability{
		entry:     l,
		available: false,
	}
	return e
}

// Visible returns an expectation that checks the located value-domain entry is visible in the
// effective public declaration observation (Reference or Inspection).
func (l ValueDomainEntryLocator) Visible() EffectiveDeclarationExpectation {
	e := domainEntryVisibility{
		entry:   l,
		visible: true,
	}
	return e
}

// NotVisible returns an expectation that checks the located value-domain entry is not visible
// in the effective public declaration observation (Reference or Inspection).
func (l ValueDomainEntryLocator) NotVisible() EffectiveDeclarationExpectation {
	e := domainEntryVisibility{
		entry:   l,
		visible: false,
	}
	return e
}

// Canonical returns an expectation that checks the value-domain entry's canonical-entry
// relationship points to the requested exact entry identity.
func (l ValueDomainEntryLocator) Canonical(v ValueDomainEntryLocator) DeclarationExpectation {
	value := domainEntryCanonical{
		locator: l,
		target:  v,
	}
	return value
}

// SourceDescription returns a reusable Schema expectation that checks the public source
// description exposed by the located value-domain entry.
func (l ValueDomainEntryLocator) SourceDescription(expected cli.Description) SchemaExpectation {
	value := domainEntrySourceDescription{
		locator:  l,
		expected: expected,
	}
	return value
}

// PresentedDescription returns a reusable declaration expectation that checks the public
// presented description exposed by the located value-domain entry.
func (l ValueDomainEntryLocator) PresentedDescription(expected cli.Description) PresentedDeclarationExpectation {
	value := domainEntryPresentedDescription{
		locator:  l,
		expected: expected,
	}
	return value
}

func (ValueDomainEntryLocator) declarationIdentityLocator() {}

func (ValueDomainEntryLocator) diagnosticSubject() {}

func (ValueDomainEntryLocator) noticeSubject() {}

func (ValueDomainEntryLocator) tokenOwner() {}

// Entry returns a locator for the uniquely named public entry in the located value domain.
func (l ValueDomainLocator) Entry(name string) ValueDomainEntryLocator {
	coordinate := domainEntryByName{
		domain: l,
		name:   name,
	}
	state := ValueDomainEntryLocator{
		coordinate: coordinate,
	}
	return state
}

// EntryAt returns the domain-entry locator at index in authoritative public domain-entry
// order.
func (l ValueDomainLocator) EntryAt(index int) ValueDomainEntryLocator {
	coordinate := domainEntryByIndex{
		domain: l,
		index:  index,
	}
	state := ValueDomainEntryLocator{
		coordinate: coordinate,
	}
	return state
}

// Exists returns an expectation that checks the located value domain exists in the relevant
// public declaration observation.
func (l ValueDomainLocator) Exists() DeclarationExpectation {
	e := domainExistence{
		locator:  l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located value domain is absent from a
// complete relevant public declaration domain; incomplete observation cannot manufacture
// absence.
func (l ValueDomainLocator) DoesNotExist() DeclarationExpectation {
	e := domainExistence{
		locator:  l,
		expected: false,
	}
	return e
}

// Outcome returns an expectation that checks the inspected value domain has the requested
// ValueDomainOutcome.
func (l ValueDomainLocator) Outcome(outcome cli.ValueDomainOutcome) InspectionExpectation {
	expectation := domainOutcome{
		domain:  l,
		outcome: outcome,
	}
	return expectation
}

// InvocationScoped returns an expectation that checks the inspected value domain is
// invocation-scoped.
func (l ValueDomainLocator) InvocationScoped() InspectionExpectation {
	expectation := domainInvocationScoped{
		domain: l,
	}
	return expectation
}

// DependenciesExactly returns an expectation that checks the inspected value domain depends on
// exactly the requested values in authoritative order.
func (l ValueDomainLocator) DependenciesExactly(values ...ValueLocator) InspectionExpectation {
	values = slices.Clone(values)
	expectation := domainDependencies{
		domain: l,
		values: values,
	}
	return expectation
}

// EntriesExactly returns an expectation that checks the value domain declares exactly the
// requested entries in authoritative public order.
func (l ValueDomainLocator) EntriesExactly(values ...ValueDomainEntryLocator) DeclarationExpectation {
	states := slices.Clone(values)
	expectation := domainEntries{
		locator: l,
		entries: states,
	}
	return expectation
}

// UsesExactly returns a declaration expectation that checks the value domain's complete uses
// relationship by public domain identity and authoritative order.
func (l ValueDomainLocator) UsesExactly(uses ...ValueDomainLocator) DeclarationExpectation {
	states := slices.Clone(uses)
	value := domainUses{
		locator: l,
		uses:    states,
	}
	return value
}

type observedDomains struct {
	domains []ValueDomainLocator
}

type observedDomainEntries struct {
	entries []ValueDomainEntryLocator
}

type domainEntries struct {
	locator ValueDomainLocator
	entries []ValueDomainEntryLocator
}

type domainEntryKind struct {
	locator  ValueDomainEntryLocator
	expected cli.ValueDomainEntryKind
}

type domainEntryHidden struct{ locator ValueDomainEntryLocator }

type domainEntryLifecycle struct {
	locator  ValueDomainEntryLocator
	expected cli.LifecycleState
}

type domainEntryReplacement struct {
	locator  ValueDomainEntryLocator
	expected DeclarationIdentityLocator
}

type domainEntryCanonical struct {
	locator ValueDomainEntryLocator
	target  ValueDomainEntryLocator
}

type domainEntrySourceDescription struct {
	locator  ValueDomainEntryLocator
	expected cli.Description
}

type domainEntryPresentedDescription struct {
	locator  ValueDomainEntryLocator
	expected cli.Description
}

type domainUses struct {
	locator ValueDomainLocator
	uses    []ValueDomainLocator
}

type domainCoordinate struct {
	value ValueLocator
	use   cli.ValueDomainUseKind
}

// Exact entry identity and its domain-owned name/order are exclusive coordinates.
type domainEntryCoordinate interface{ domainEntryCoordinate() }

type (
	domainEntryByID   struct{ id cli.ValueDomainEntryID }
	domainEntryByName struct {
		domain ValueDomainLocator
		name   string
	}
	domainEntryByIndex struct {
		domain ValueDomainLocator
		index  int
	}
)

func (domainEntryByID) domainEntryCoordinate()    {}
func (domainEntryByName) domainEntryCoordinate()  {}
func (domainEntryByIndex) domainEntryCoordinate() {}

func (l ValueDomainEntryLocator) parent() ValueDomainLocator {
	if l.coordinate == nil {
		return ValueDomainLocator{}
	}
	switch coordinate := l.coordinate.(type) {
	case domainEntryByName:
		return coordinate.domain
	case domainEntryByIndex:
		return coordinate.domain
	default:
		return ValueDomainLocator{}
	}
}

type domainPopulation uint8

const (
	semanticDomains domainPopulation = iota
	returnedDomains
)

func validDomainUse(kind cli.ValueDomainUseKind) bool {
	switch kind {
	case cli.ValueDomainUseDestination, cli.ValueDomainUseSequenceElement, cli.ValueDomainUseMapKey, cli.ValueDomainUseMapValue:
		return true
	default:
		return false
	}
}

func (l ValueDomainLocator) valid() bool {
	if l.coordinate == nil {
		return false
	}
	if !l.coordinate.value.valid() {
		return false
	}
	return validDomainUse(l.coordinate.use)
}

func (l ValueDomainEntryLocator) valid() bool {
	switch c := l.coordinate.(type) {
	case domainEntryByID:
		return c.id != 0
	case domainEntryByName:
		return c.domain.valid()
	case domainEntryByIndex:
		return c.index >= 0 && c.domain.valid()
	default:
		return false
	}
}

func (l ValueDomainEntryLocator) exactID() (cli.ValueDomainEntryID, bool) {
	c, ok := l.coordinate.(domainEntryByID)
	return c.id, ok
}

func (l ValueDomainLocator) label() evaluationField {
	if l.coordinate == nil {
		return subjectValueDomain
	}
	value := l.coordinate.value.label()
	text := fmt.Sprintf("domain use %v", l.coordinate.use)
	name := evaluationText(text)
	return qualifySubject(value, name)
}

func (l ValueDomainLocator) schema(schema *cli.Schema) resolution[cli.ValueDomainSchema] {
	label := l.label()
	if schema == nil {
		detail := observed(subjectValueDomain, observationInvalidLocator)
		r := resolution[cli.ValueDomainSchema]{
			subject: label,
			detail:  detail,
		}
		return r
	}

	var r resolution[cli.ValueDomainSchema]
	id := l.coordinate.value.schemaID(schema)
	if id.status != resolutionFound {
		r = resolution[cli.ValueDomainSchema]{
			status:  id.status,
			subject: label,
			detail:  id.detail,
		}
		return r
	}
	valueID := id.value
	var first, count int
	for index, domain := range schema.ValueDomains {
		for _, use := range domain.Uses {
			if use.Destination == valueID && use.Kind == l.coordinate.use {
				if count == 0 {
					first = index
				}
				count++
				break
			}
		}
	}
	switch count {
	case 1:
		r = resolution[cli.ValueDomainSchema]{
			status:  resolutionFound,
			value:   schema.ValueDomains[first],
			subject: label,
		}
		return r
	case 0:
		detail := observed(subjectValueDomain, observationAbsent)
		r = resolution[cli.ValueDomainSchema]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	default:
		detail := cardinalityField{
			name:  domainMatchesLabel,
			count: count,
		}
		r = resolution[cli.ValueDomainSchema]{
			status:  resolutionAmbiguous,
			subject: label,
			detail:  detail,
		}
		return r
	}
}

func (l ValueDomainLocator) reference(reference cli.Reference) resolution[cli.ValueDomainReference] {
	var r resolution[cli.ValueDomainReference]
	label := l.label()
	id := l.coordinate.value.referenceID(reference)
	if id.status != resolutionFound {
		r = resolution[cli.ValueDomainReference]{
			status:  id.status,
			subject: label,
			detail:  id.detail,
		}
		return r
	}
	valueID := id.value
	var first, count int
	for index, domain := range reference.ValueDomains {
		for _, use := range domain.Uses {
			if use.Destination == valueID && use.Kind == l.coordinate.use {
				if count == 0 {
					first = index
				}
				count++
				break
			}
		}
	}
	switch count {
	case 1:
		r = resolution[cli.ValueDomainReference]{
			status:  resolutionFound,
			value:   reference.ValueDomains[first],
			subject: label,
		}
		return r
	case 0:
		detail := observed(subjectValueDomain, observationAbsent)
		r = resolution[cli.ValueDomainReference]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	default:
		detail := cardinalityField{
			name:  domainMatchesLabel,
			count: count,
		}
		r = resolution[cli.ValueDomainReference]{
			status:  resolutionAmbiguous,
			subject: label,
			detail:  detail,
		}
		return r
	}
}

// domainUse retains the resolved destination as well as its published domain position.
type domainUse struct {
	index       int
	destination cli.ValueID
}

func domainUseComplete(i cli.Inspection, id cli.ValueID) bool {
	if _, retained := i.Values[id]; !retained {
		return catalogGap(i) == nil
	}
	for _, command := range i.Commands {
		if slices.Contains(command.Values, id) {
			return true
		}
		if slices.Contains(command.Facts, id) {
			return true
		}
	}
	return false
}

// resolveUse owns the Inspection-only relationship scan and
// its proof of a unique matching observation. The index is necessary to prove
// returned slice order; Schema and Reference have separate observation contracts.
func (l ValueDomainLocator) resolveUse(i cli.Inspection, population domainPopulation) resolution[domainUse] {
	subject := l.label()
	id := l.coordinate.value.inspectionID(i)
	if id.status != resolutionFound {
		return id.project(domainUse{}, subject)
	}
	var index, count int
	for position, domain := range i.ValueDomains {
		for _, use := range domain.Uses {
			if use.Destination == id.value && use.Kind == l.coordinate.use {
				index = position
				count++
				break
			}
		}
	}
	switch count {
	case 1:
		use := domainUse{
			index:       index,
			destination: id.value,
		}
		return id.project(use, subject)
	case 0:
		if population == returnedDomains || domainUseComplete(i, id.value) {
			detail := observed(subjectValueDomain, observationAbsent)
			r := resolution[domainUse]{
				status:  resolutionAbsent,
				subject: subject,
				detail:  detail,
			}
			return r
		}
		detail := evaluationText("value-domain use is not established")
		r := resolution[domainUse]{
			status:  resolutionNotProvable,
			subject: subject,
			detail:  detail,
		}
		return r
	default:
		detail := cardinalityField{
			name:  domainMatchesLabel,
			count: count,
		}
		r := resolution[domainUse]{
			status:  resolutionAmbiguous,
			subject: subject,
			detail:  detail,
		}
		return r
	}
}

func (l ValueDomainLocator) inspectionRecord(i cli.Inspection) resolution[cli.ValueDomainInspection] {
	match := l.resolveUse(i, semanticDomains)
	if match.status != resolutionFound {
		return match.project(cli.ValueDomainInspection{}, match.subject)
	}
	return match.project(i.ValueDomains[match.value.index], match.subject)
}

func (l ValueDomainEntryLocator) label() evaluationField {
	switch c := l.coordinate.(type) {
	case domainEntryByID:
		field := locatorIDField{
			noun:   subjectValueDomainEntry,
			prefix: "value-domain entry id",
			value:  uint64(c.id),
		}
		return field
	case domainEntryByName:
		parent := c.domain.label()
		noun := evaluationText("entry")
		subject := subjectNamed(noun, c.name)
		return qualifySubject(parent, subject)
	case domainEntryByIndex:
		parent := c.domain.label()
		text := fmt.Sprintf("entry %d", c.index)
		subject := evaluationText(text)
		return qualifySubject(parent, subject)
	default:
		return subjectValueDomainEntry
	}
}

func (l ValueDomainEntryLocator) schema(schema *cli.Schema) resolution[cli.ValueDomainEntrySchema] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.ValueDomainEntrySchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.schemaRecord(schema)
}

func (l ValueDomainEntryLocator) schemaRecord(schema *cli.Schema) resolution[cli.ValueDomainEntrySchema] {
	label := l.label()
	if schema == nil {
		detail := observed(subjectValueDomainEntry, observationInvalidLocator)
		r := resolution[cli.ValueDomainEntrySchema]{
			subject: label,
			detail:  detail,
		}
		return r
	}

	var r resolution[cli.ValueDomainEntrySchema]
	var id cli.ValueDomainEntryID
	if exact, ok := l.coordinate.(domainEntryByID); ok {
		id = exact.id
	} else {
		domainLocator := l.parent()
		domain := domainLocator.schema(schema)
		if domain.status != resolutionFound {
			r = resolution[cli.ValueDomainEntrySchema]{
				status:  domain.status,
				subject: label,
				detail:  domain.detail,
			}
			return r
		}
		selected := l.selectSchema(domain.value.Entries, schema)
		if selected.status != resolutionFound {
			return selected.project(cli.ValueDomainEntrySchema{}, label)
		}
		id = selected.value
	}
	if id == 0 {
		detail := observed(subjectValueDomainEntry, observationInvalidLocator)
		r := resolution[cli.ValueDomainEntrySchema]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
	value, ok := schema.ValueDomainEntries[id]
	if !ok {
		detail := observed(subjectValueDomainEntry, observationAbsent)
		r = resolution[cli.ValueDomainEntrySchema]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	}
	r = resolution[cli.ValueDomainEntrySchema]{
		status:  resolutionFound,
		value:   value,
		subject: label,
	}
	return r
}

func (l ValueDomainEntryLocator) reference(reference cli.Reference) resolution[cli.ValueDomainEntryReference] {
	if invalidSubject, invalidDetail := l.invalid(); invalidDetail != nil {
		r := resolution[cli.ValueDomainEntryReference]{
			status:  resolutionInvalid,
			subject: invalidSubject,
			detail:  invalidDetail,
		}
		return r
	}
	return l.referenceRecord(reference)
}

func (l ValueDomainEntryLocator) referenceRecord(reference cli.Reference) resolution[cli.ValueDomainEntryReference] {
	var r resolution[cli.ValueDomainEntryReference]
	label := l.label()
	var id cli.ValueDomainEntryID
	if exact, ok := l.coordinate.(domainEntryByID); ok {
		id = exact.id
	} else {
		domainLocator := l.parent()
		domain := domainLocator.reference(reference)
		if domain.status != resolutionFound {
			r = resolution[cli.ValueDomainEntryReference]{
				status:  domain.status,
				subject: label,
				detail:  domain.detail,
			}
			return r
		}
		selected := l.selectReference(domain.value.Entries, reference)
		if selected.status != resolutionFound {
			return selected.project(cli.ValueDomainEntryReference{}, label)
		}
		id = selected.value
	}
	if id == 0 {
		detail := observed(subjectValueDomainEntry, observationInvalidLocator)
		r := resolution[cli.ValueDomainEntryReference]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
	value, ok := reference.ValueDomainEntries[id]
	if !ok {
		detail := observed(subjectValueDomainEntry, observationAbsent)
		r = resolution[cli.ValueDomainEntryReference]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	}
	r = resolution[cli.ValueDomainEntryReference]{
		status:  resolutionFound,
		value:   value,
		subject: label,
	}
	return r
}

func (l ValueDomainEntryLocator) inspection(inspection cli.Inspection) resolution[cli.ValueDomainEntryInspection] {
	if invalidSubject, invalidDetail := l.invalid(); invalidDetail != nil {
		r := resolution[cli.ValueDomainEntryInspection]{
			status:  resolutionInvalid,
			subject: invalidSubject,
			detail:  invalidDetail,
		}
		return r
	}
	return l.inspectionRecord(inspection)
}

func (l ValueDomainEntryLocator) inspectionRecord(inspection cli.Inspection) resolution[cli.ValueDomainEntryInspection] {
	var r resolution[cli.ValueDomainEntryInspection]
	label := l.label()
	var id cli.ValueDomainEntryID
	if exact, ok := l.coordinate.(domainEntryByID); ok {
		id = exact.id
	} else {
		domainLocator := l.parent()
		domain := domainLocator.inspectionRecord(inspection)
		if domain.status != resolutionFound {
			r = resolution[cli.ValueDomainEntryInspection]{
				status:  domain.status,
				subject: label,
				detail:  domain.detail,
			}
			return r
		}
		selected := l.selectInspection(domain.value.Entries, inspection)
		if selected.status != resolutionFound {
			return selected.project(cli.ValueDomainEntryInspection{}, label)
		}
		id = selected.value
	}
	if id == 0 {
		reason := observed(subjectValueDomainEntry, observationInvalidLocator)
		r := resolution[cli.ValueDomainEntryInspection]{
			status:  resolutionInvalid,
			subject: label,
			detail:  reason,
		}
		return r
	}
	value, ok := inspection.ValueDomainEntries[id]
	if ok {
		r = resolution[cli.ValueDomainEntryInspection]{
			status:  resolutionFound,
			value:   value,
			subject: label,
		}
		return r
	}
	if _, exact := l.coordinate.(domainEntryByID); !exact {
		r := resolution[cli.ValueDomainEntryInspection]{
			status:  resolutionNotProvable,
			subject: label,
			detail:  evaluationText("entry relation references missing detail"),
		}
		return r
	}
	if detail := catalogGap(inspection); detail != nil {
		r := resolution[cli.ValueDomainEntryInspection]{
			status:  resolutionNotProvable,
			subject: label,
			detail:  detail,
		}
		return r
	}
	reason := observed(subjectValueDomainEntry, observationAbsent)
	r = resolution[cli.ValueDomainEntryInspection]{
		status:  resolutionAbsent,
		subject: label,
		detail:  reason,
	}
	return r
}

func (l ValueDomainEntryLocator) selectSchema(ids []cli.ValueDomainEntryID, schema *cli.Schema) resolution[cli.ValueDomainEntryID] {
	lookup := func(id cli.ValueDomainEntryID) (string, bool) {
		record, ok := schema.ValueDomainEntries[id]
		return record.Name, ok
	}
	return l.selectMember(ids, lookup)
}

func (l ValueDomainEntryLocator) selectReference(ids []cli.ValueDomainEntryID, reference cli.Reference) resolution[cli.ValueDomainEntryID] {
	lookup := func(id cli.ValueDomainEntryID) (string, bool) {
		record, ok := reference.ValueDomainEntries[id]
		return record.Name, ok
	}
	return l.selectMember(ids, lookup)
}

func (l ValueDomainEntryLocator) selectInspection(ids []cli.ValueDomainEntryID, inspection cli.Inspection) resolution[cli.ValueDomainEntryID] {
	lookup := func(id cli.ValueDomainEntryID) (string, bool) {
		record, ok := inspection.ValueDomainEntries[id]
		return record.Name, ok
	}
	return l.selectMember(ids, lookup)
}

// A domain entry name can carry the protected value matched by a candidate.
// Keep its authored declaration owner and ordinal independently of name disclosure.
func (l ValueDomainEntryLocator) relationLabel() evaluationField {
	if c, named := l.coordinate.(domainEntryByName); named {
		label := c.domain.label()
		domain := relationCoordinate(label)
		entry := evaluationText("named entry")
		return qualifySubject(domain, entry)
	}
	label := l.label()
	return relationCoordinate(label)
}

func (l ValueDomainEntryLocator) relationRequirement() evaluationField {
	subject := l.relationLabel()
	requirement := evaluationText("requested value-domain entry")
	return qualifySubject(requirement, subject)
}

// A published match associates an entry identity with a value's disclosure
// restriction. Candidates and components expose the same relationship.
type domainMatch struct {
	id        cli.ValueDomainEntryID
	sensitive bool
}

func (l ValueDomainEntryLocator) match(actual resolution[domainMatch], i cli.Inspection) evaluationResult {
	requirement := l.relationRequirement()
	if actual.status != resolutionFound {
		return actual.failure(requirement)
	}
	if actual.value.id == 0 {
		detail := evaluationText("no domain entry matched")
		return disprovedResult(actual.subject, requirement, detail)
	}
	expected := l.inspectionIdentity(i)
	if expected.status != resolutionFound {
		expected.subject = actual.subject
		return expected.failure(requirement)
	}
	if actual.value.id == expected.value.id {
		return provedResult
	}
	if actual.value.sensitive {
		detail := evaluationText("redacted domain-entry mismatch")
		return disprovedResult(actual.subject, requirement, detail)
	}
	if expected.value.disclosable {
		label := l.label()
		coordinate := relationCoordinate(label)
		name := evaluationText("requested value-domain entry")
		requirement = qualifySubject(name, coordinate)
	}
	if entry, ok := i.ValueDomainEntries[actual.value.id]; ok {
		detail := subjectNamed(subjectValueDomainEntry, entry.Name)
		return disprovedResult(actual.subject, requirement, detail)
	}
	detail := evaluationText("different value-domain entry identity")
	return disprovedResult(actual.subject, requirement, detail)
}

// The requirement already owns the safe expected coordinate. Repeating the
// raw invalid coordinate in the observed detail would bypass that protection.
func (l ValueDomainEntryLocator) relationInvalid(subject, requirement evaluationField) (evaluationResult, bool) {
	if l.valid() {
		return evaluationResult{}, false
	}
	detail := observed(subjectValueDomainEntry, observationInvalidLocator)
	result := disprovedResult(subject, requirement, detail)
	return result, true
}

// Relative entry identities retain the established disclosure authority.
// Exact identities need no destination lookup and grant no disclosure.
type domainEntryIdentity struct {
	id          cli.ValueDomainEntryID
	disclosable bool
}

func (l ValueDomainEntryLocator) inspectionIdentity(inspection cli.Inspection) resolution[domainEntryIdentity] {
	subject := l.relationLabel()
	if coordinate, ok := l.coordinate.(domainEntryByID); ok {
		identity := domainEntryIdentity{
			id: coordinate.id,
		}
		result := resolution[domainEntryIdentity]{
			status:  resolutionFound,
			value:   identity,
			subject: subject,
		}
		return result
	}
	domainLocator := l.parent()
	domain := domainLocator.resolveUse(inspection, semanticDomains)
	if domain.status != resolutionFound {
		return domain.project(domainEntryIdentity{}, subject)
	}
	entries := inspection.ValueDomains[domain.value.index].Entries
	selected := l.selectInspection(entries, inspection)
	if selected.status != resolutionFound {
		return selected.project(domainEntryIdentity{}, subject)
	}
	owner, ok := inspection.Values[domain.value.destination]
	disclosable := ok && !owner.Sensitive
	identity := domainEntryIdentity{
		id:          selected.value,
		disclosable: disclosable,
	}
	return selected.project(identity, subject)
}

func (l ValueDomainEntryLocator) schemaID(s *cli.Schema) resolution[cli.ValueDomainEntryID] {
	subject := l.relationLabel()
	if c, exact := l.coordinate.(domainEntryByID); exact {
		r := resolution[cli.ValueDomainEntryID]{
			subject: subject,
		}
		r.status = resolutionFound
		r.value = c.id
		return r
	}
	r := l.schemaRecord(s)
	return r.project(r.value.ID, subject)
}

func (l ValueDomainEntryLocator) referenceID(ref cli.Reference) resolution[cli.ValueDomainEntryID] {
	subject := l.relationLabel()
	if c, exact := l.coordinate.(domainEntryByID); exact {
		r := resolution[cli.ValueDomainEntryID]{
			subject: subject,
		}
		r.status = resolutionFound
		r.value = c.id
		return r
	}
	r := l.referenceRecord(ref)
	return r.project(r.value.ID, subject)
}

func (l ValueDomainLocator) schemaUse(a *cli.Schema) resolution[cli.ValueDomainUse] {
	label := l.label()
	subject := relationCoordinate(label)
	id := l.coordinate.value.schemaID(a)
	if id.status != resolutionFound {
		return id.project(cli.ValueDomainUse{}, subject)
	}
	use := cli.ValueDomainUse{
		Destination: id.value,
		Kind:        l.coordinate.use,
	}
	return id.project(use, subject)
}

func (l ValueDomainLocator) referenceUse(a cli.Reference) resolution[cli.ValueDomainUse] {
	label := l.label()
	subject := relationCoordinate(label)
	id := l.coordinate.value.referenceID(a)
	if id.status != resolutionFound {
		return id.project(cli.ValueDomainUse{}, subject)
	}
	use := cli.ValueDomainUse{
		Destination: id.value,
		Kind:        l.coordinate.use,
	}
	return id.project(use, subject)
}

func (l ValueDomainLocator) inspectionUse(i cli.Inspection) resolution[cli.ValueDomainUse] {
	label := l.label()
	subject := relationCoordinate(label)
	id := l.coordinate.value.inspectionID(i)
	if id.status != resolutionFound {
		return id.project(cli.ValueDomainUse{}, subject)
	}
	use := cli.ValueDomainUse{
		Destination: id.value,
		Kind:        l.coordinate.use,
	}
	return id.project(use, subject)
}

func (observedDomains) inspectionExpectation() {}

func (e observedDomains) evaluateInspection(i cli.Inspection) evaluationResult {
	// The snapshot is closed, but each relative destination retains its own
	// lookup authority. Resolve all expected operands before count/order mismatch.
	subject := evaluationText("observed value domains")
	count := len(i.ValueDomains)
	resolve := func(l ValueDomainLocator) resolution[int] {
		r := l.resolveUse(i, returnedDomains)
		return r.identity(r.value.index)
	}
	comparison := compareOrdinals(count, e.domains, resolve)
	requirement := evaluationText("exact returned domain order")
	return comparison.compareAs(subject, requirement, "domains")
}

func (e observedDomains) invalid() (evaluationResult, bool) {
	subject := evaluationText("observed value domains")
	expected := evaluationText("observed value-domain collection")
	missing := observed(subjectValueDomain, observationInvalidLocator)
	return listFailure(subject, expected, missing, e.domains)
}

func (observedDomainEntries) inspectionExpectation() {}

func (e observedDomainEntries) evaluateInspection(i cli.Inspection) evaluationResult {
	subject := evaluationText("observed value-domain entries")
	requirement := evaluationText("exact distinct semantic entries in returned snapshot")
	seen := make(map[cli.ValueDomainEntryID]struct{}, len(e.entries))
	var duplicate, absent *int
	for index, l := range e.entries {
		var id cli.ValueDomainEntryID
		if c, exact := l.coordinate.(domainEntryByID); exact {
			id = c.id
		} else {
			r := l.inspectionRecord(i)
			if r.status != resolutionFound {
				coordinate := l.relationLabel()
				expected := qualifySubject(requirement, coordinate)
				prefix := fmt.Sprintf("entry %d: ", index)
				r.detail = withDetail(prefix, r.detail)
				r.subject = subject
				return r.failure(expected)
			}
			id = r.value.ID
		}
		if _, ok := i.ValueDomainEntries[id]; !ok && absent == nil {
			absent = new(index)
		}
		if _, ok := seen[id]; ok && duplicate == nil {
			duplicate = new(index)
		}
		seen[id] = struct{}{}
	}
	if absent != nil {
		text := fmt.Sprintf("expected entry at position %d is absent from returned snapshot", *absent)
		detail := evaluationText(text)
		return disprovedResult(subject, requirement, detail)
	}
	if duplicate != nil {
		text := fmt.Sprintf("duplicate expected entry at position %d", *duplicate)
		detail := evaluationText(text)
		return disprovedResult(subject, requirement, detail)
	}
	if len(i.ValueDomainEntries) != len(e.entries) {
		want := fmt.Sprintf("exactly %d entries", len(e.entries))
		seen := fmt.Sprintf("%d observed entries", len(i.ValueDomainEntries))
		expected := evaluationText(want)
		actual := evaluationText(seen)
		return disprovedResult(subject, expected, actual)
	}
	return provedResult
}

func (e observedDomainEntries) invalid() (evaluationResult, bool) {
	subject := evaluationText("observed value-domain entries")
	expected := evaluationText("observed value-domain entry collection")
	missing := observed(subjectValueDomainEntry, observationInvalidLocator)
	return listFailure(subject, expected, missing, e.entries)
}

func (domainEntries) schemaExpectation() {}

func (domainEntries) referenceExpectation() {}

func (domainEntries) inspectionExpectation() {}

func (e domainEntries) compare(subject evaluationField, ids []cli.ValueDomainEntryID, resolve func(ValueDomainEntryLocator) resolution[cli.ValueDomainEntryID]) evaluationResult {
	c := compareOrder(ids, e.entries, resolve)
	requirement := evaluationText("exact value-domain entries")
	if c.unresolved != nil {
		prefix := fmt.Sprintf("entry %d", c.unresolved.index)
		detail := withDetail(prefix, c.unresolved.operand.detail)
		c.unresolved.operand.detail = detail
	}
	return c.compareAs(subject, requirement, "entries")
}

func (e domainEntries) evaluateSchema(s *cli.Schema) evaluationResult {
	requirement := evaluationText("exact value-domain entries")
	if s == nil {
		detail := observed(subjectValueDomain, observationInvalidLocator)
		return disprovedResult(subjectValueDomain, requirement, detail)
	}
	domain := e.locator.schema(s)
	if domain.status != resolutionFound {
		return domain.failure(requirement)
	}
	resolve := func(l ValueDomainEntryLocator) resolution[cli.ValueDomainEntryID] {
		return l.schemaID(s)
	}
	return e.compare(domain.subject, domain.value.Entries, resolve)
}

func (e domainEntries) evaluateReference(ref cli.Reference) evaluationResult {
	requirement := evaluationText("exact value-domain entries")
	domain := e.locator.reference(ref)
	if domain.status != resolutionFound {
		return domain.failure(requirement)
	}
	resolve := func(l ValueDomainEntryLocator) resolution[cli.ValueDomainEntryID] {
		return l.referenceID(ref)
	}
	return e.compare(domain.subject, domain.value.Entries, resolve)
}

func (e domainEntries) evaluateInspection(i cli.Inspection) evaluationResult {
	requirement := evaluationText("exact value-domain entries")
	domain := e.locator.inspectionRecord(i)
	if domain.status != resolutionFound {
		return domain.failure(requirement)
	}
	resolve := func(l ValueDomainEntryLocator) resolution[cli.ValueDomainEntryID] {
		r := l.inspectionIdentity(i)
		return r.project(r.value.id, r.subject)
	}
	return e.compare(domain.subject, domain.value.Entries, resolve)
}

func (e domainEntries) invalid() (evaluationResult, bool) {
	requirement := evaluationText("value-domain entries exact ordered collection")
	if outcome, invalid := coordinateFailure(e.locator, requirement); invalid {
		return outcome, true
	}
	base := e.locator.label()
	entries := evaluationText("entries")
	subject := qualifySubject(base, entries)
	missing := observed(subjectValueDomainEntry, observationInvalidLocator)
	return listFailure(subject, requirement, missing, e.entries)
}

func (domainEntryKind) schemaExpectation() {}

func (domainEntryKind) referenceExpectation() {}

func (domainEntryKind) inspectionExpectation() {}

func (e domainEntryKind) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.Kind, r.subject)
	return compareEnum(value, "kind", e.expected)
}

func (e domainEntryKind) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.Kind, r.subject)
	return compareEnum(value, "kind", e.expected)
}

func (e domainEntryKind) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.Kind, r.subject)
	return compareEnum(value, "kind", e.expected)
}

func (e domainEntryKind) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (domainEntryHidden) schemaExpectation() {}

func (domainEntryHidden) referenceExpectation() {}

func (domainEntryHidden) inspectionExpectation() {}

func (e domainEntryHidden) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("hidden")
	return r.boolValue(name, true, r.value.Hidden)
}

func (e domainEntryHidden) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("hidden")
	return r.boolValue(name, true, r.value.Hidden)
}

func (e domainEntryHidden) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	name := evaluationText("hidden")
	return r.boolValue(name, true, r.value.Hidden)
}

func (e domainEntryHidden) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (domainEntryLifecycle) schemaExpectation() {}

func (domainEntryLifecycle) referenceExpectation() {}

func (domainEntryLifecycle) inspectionExpectation() {}

func (e domainEntryLifecycle) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e domainEntryLifecycle) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e domainEntryLifecycle) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e domainEntryLifecycle) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (domainEntryReplacement) schemaExpectation() {}

func (domainEntryReplacement) referenceExpectation() {}

func (domainEntryReplacement) inspectionExpectation() {}

func (e domainEntryReplacement) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schemaRecord(schema)
	replacement := r.project(r.value.Replacement, r.subject)
	return schemaReplacement(replacement, e.expected, schema)
}

func (e domainEntryReplacement) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.referenceRecord(reference)
	replacement := r.project(r.value.Replacement, r.subject)
	return referenceReplacement(replacement, e.expected, reference)
}

func (e domainEntryReplacement) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionRecord(inspection)
	replacement := r.project(r.value.Replacement, r.subject)
	return inspectionReplacement(replacement, e.expected, inspection)
}

func (domainEntryCanonical) schemaExpectation() {}

func (domainEntryCanonical) referenceExpectation() {}

func (domainEntryCanonical) inspectionExpectation() {}

func (e domainEntryCanonical) evaluateSchema(a *cli.Schema) evaluationResult {
	subject := e.locator.schemaRecord(a)
	expected := evaluationText("valid canonical value-domain entry")
	if subject.status != resolutionFound {
		return subject.failure(expected)
	}
	target := e.target.schemaID(a)
	if target.status != resolutionFound {
		target.subject = subject.subject
		return target.failure(expected)
	}
	if subject.value.Canonical == target.value {
		return provedResult
	}
	text := fmt.Sprintf("canonical %d", target.value)
	expected = evaluationText(text)
	text = fmt.Sprintf("canonical %d", subject.value.Canonical)
	actual := evaluationText(text)
	return disprovedResult(subject.subject, expected, actual)
}

func (e domainEntryCanonical) evaluateReference(a cli.Reference) evaluationResult {
	subject := e.locator.referenceRecord(a)
	expected := evaluationText("valid canonical value-domain entry")
	if subject.status != resolutionFound {
		return subject.failure(expected)
	}
	target := e.target.referenceID(a)
	if target.status != resolutionFound {
		target.subject = subject.subject
		return target.failure(expected)
	}
	if subject.value.Canonical == target.value {
		return provedResult
	}
	text := fmt.Sprintf("canonical %d", target.value)
	expected = evaluationText(text)
	text = fmt.Sprintf("canonical %d", subject.value.Canonical)
	actual := evaluationText(text)
	return disprovedResult(subject.subject, expected, actual)
}

func (e domainEntryCanonical) evaluateInspection(i cli.Inspection) evaluationResult {
	subject := e.locator.inspectionRecord(i)
	expected := evaluationText("valid canonical value-domain entry")
	if subject.status != resolutionFound {
		return subject.failure(expected)
	}
	target := e.target.inspectionIdentity(i)
	if target.status != resolutionFound {
		target.subject = subject.subject
		return target.failure(expected)
	}
	if subject.value.Canonical == target.value.id {
		return provedResult
	}
	text := fmt.Sprintf("canonical %d", target.value.id)
	expected = evaluationText(text)
	text = fmt.Sprintf("canonical %d", subject.value.Canonical)
	actual := evaluationText(text)
	return disprovedResult(subject.subject, expected, actual)
}

func (domainEntrySourceDescription) schemaExpectation() {}

func (e domainEntrySourceDescription) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	if r.status != resolutionFound {
		expected := evaluationText("exact source description")
		return r.failure(expected)
	}
	if r.value.Description == e.expected {
		return provedResult
	}
	expected := evaluationText("exact source description")
	actual := evaluationText("different source description")
	return disprovedResult(r.subject, expected, actual)
}

func (e domainEntrySourceDescription) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (domainEntryPresentedDescription) referenceExpectation() {}

func (domainEntryPresentedDescription) inspectionExpectation() {}

func (e domainEntryPresentedDescription) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	if r.status != resolutionFound {
		expected := evaluationText("exact presented description")
		return r.failure(expected)
	}
	if r.value.Description == e.expected {
		return provedResult
	}
	expected := evaluationText("exact presented description")
	actual := evaluationText("different presented description")
	return disprovedResult(r.subject, expected, actual)
}

func (e domainEntryPresentedDescription) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	if r.status != resolutionFound {
		expected := evaluationText("exact presented description")
		return r.failure(expected)
	}
	if r.value.Description == e.expected {
		return provedResult
	}
	expected := evaluationText("exact presented description")
	actual := evaluationText("different presented description")
	return disprovedResult(r.subject, expected, actual)
}

func (e domainEntryPresentedDescription) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (domainUses) schemaExpectation() {}

func (domainUses) referenceExpectation() {}

func (domainUses) inspectionExpectation() {}

func (e domainUses) evaluateSchema(a *cli.Schema) evaluationResult {
	expected := evaluationText("exact semantic value-domain uses in public order")
	if a == nil {
		detail := observed(subjectValueDomain, observationInvalidLocator)
		return disprovedResult(subjectValueDomain, expected, detail)
	}
	domain := e.locator.schema(a)
	if domain.status != resolutionFound {
		return domain.failure(expected)
	}
	actual := domain.project(domain.value.Uses, domain.subject)
	resolve := func(l ValueDomainLocator) resolution[cli.ValueDomainUse] {
		return l.schemaUse(a)
	}
	required := func(l ValueDomainLocator) resolution[cli.ValueDomainSchema] {
		return l.schema(a)
	}
	return compareDomainUses(e.uses, actual, expected, resolve, required)
}

func (e domainUses) evaluateReference(a cli.Reference) evaluationResult {
	expected := evaluationText("exact semantic value-domain uses in public order")

	domain := e.locator.reference(a)
	if domain.status != resolutionFound {
		return domain.failure(expected)
	}
	actual := domain.project(domain.value.Uses, domain.subject)
	resolve := func(l ValueDomainLocator) resolution[cli.ValueDomainUse] {
		return l.referenceUse(a)
	}
	required := func(l ValueDomainLocator) resolution[cli.ValueDomainReference] {
		return l.reference(a)
	}
	return compareDomainUses(e.uses, actual, expected, resolve, required)
}

func (e domainUses) evaluateInspection(a cli.Inspection) evaluationResult {
	expected := evaluationText("exact semantic value-domain uses in public order")

	domain := e.locator.inspectionRecord(a)
	if domain.status != resolutionFound {
		return domain.failure(expected)
	}
	actual := domain.project(domain.value.Uses, domain.subject)
	resolve := func(l ValueDomainLocator) resolution[cli.ValueDomainUse] {
		return l.inspectionUse(a)
	}
	required := func(l ValueDomainLocator) resolution[cli.ValueDomainInspection] {
		return l.inspectionRecord(a)
	}
	return compareDomainUses(e.uses, actual, expected, resolve, required)
}

func (e domainUses) invalid() (evaluationResult, bool) {
	requirement := evaluationText("value-domain uses exact ordered collection")
	if outcome, invalid := coordinateFailure(e.locator, requirement); invalid {
		return outcome, true
	}
	subject := evaluationText("value-domain uses")
	missing := observed(subjectValueDomainUse, observationInvalidLocator)
	return listFailure(subject, requirement, missing, e.uses)
}

// Domain follows the public relationship to the value-domain use of the requested kind.
func (l ValueLocator) Domain(kind cli.ValueDomainUseKind) ValueDomainLocator {
	coordinate := &domainCoordinate{
		value: l,
		use:   kind,
	}
	state := ValueDomainLocator{
		coordinate: coordinate,
	}
	return state
}

type domainOutcome struct {
	domain  ValueDomainLocator
	outcome cli.ValueDomainOutcome
}

type domainInvocationScoped struct {
	domain ValueDomainLocator
}

type domainDependencies struct {
	domain ValueDomainLocator
	values []ValueLocator
}

func (domainOutcome) inspectionExpectation() {}

func (e domainOutcome) requirement() evaluationField {
	text := fmt.Sprintf("outcome %v", e.outcome)
	return evaluationText(text)
}

func (e domainOutcome) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.domain.inspectionRecord(i)
	if r.status == resolutionFound && r.value.Outcome == e.outcome {
		return provedResult
	}
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	text := fmt.Sprintf("outcome %v", r.value.Outcome)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

func (domainInvocationScoped) inspectionExpectation() {}

func (e domainInvocationScoped) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.domain.inspectionRecord(i)
	if r.status == resolutionFound && r.value.InvocationScoped {
		return provedResult
	}
	expected := evaluationText("invocation scoped")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	actual := evaluationText("invocation-scoped=false")
	return disprovedResult(r.subject, expected, actual)
}

func (domainDependencies) inspectionExpectation() {}

func (e domainDependencies) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.domain.inspectionRecord(i)
	expected := evaluationText("exact dependencies in authoritative order")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.inspectionID(i)
	}
	ids := r.value.Dependencies
	comparison := compareOrder(ids, e.values, resolve)
	if comparison.unresolved != nil {
		return comparison.compareAs(r.subject, expected, "dependencies")
	}
	if comparison.matches() {
		return provedResult
	}
	actual := cardinalityField{
		name:  "dependency IDs",
		count: len(ids),
	}
	return disprovedResult(r.subject, expected, actual)
}

type domainEntryAvailability struct {
	entry     ValueDomainEntryLocator
	available bool
}

func (domainEntryAvailability) referenceExpectation() {}

func (e domainEntryAvailability) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.referenceRecord(ref)
	actual := r.value.Available
	return r.boolean("available", e.available, actual)
}

func (domainEntryAvailability) inspectionExpectation() {}

func (e domainEntryAvailability) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspectionRecord(i)
	actual := r.value.Available
	return r.boolean("available", e.available, actual)
}

func (e domainEntryAvailability) invalid() (evaluationResult, bool) {
	requirement := booleanField("available", e.available)
	return coordinateFailure(e.entry, requirement)
}

type domainEntryVisibility struct {
	entry   ValueDomainEntryLocator
	visible bool
}

func (domainEntryVisibility) referenceExpectation() {}

func (e domainEntryVisibility) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.referenceRecord(ref)
	actual := r.value.Visible
	return r.boolean("visible", e.visible, actual)
}

func (domainEntryVisibility) inspectionExpectation() {}

func (e domainEntryVisibility) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspectionRecord(i)
	actual := r.value.Visible
	return r.boolean("visible", e.visible, actual)
}

func (e domainEntryVisibility) invalid() (evaluationResult, bool) {
	requirement := booleanField("visible", e.visible)
	return coordinateFailure(e.entry, requirement)
}

func (l ValueDomainEntryLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	subject := l.relationLabel()
	detail := observed(subjectValueDomainEntry, observationInvalidLocator)
	return subject, detail
}

func (e domainEntryReplacement) invalid() (evaluationResult, bool) {
	subject := e.locator.label()
	requirement := operandRequirement(requirementRequestedReplacement, e.expected)
	missing := observed(subjectValueDomainEntry, observationInvalidLocator)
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

func (e domainEntryCanonical) invalid() (evaluationResult, bool) {
	subject := e.locator.label()
	requirement := evaluationText("valid canonical value-domain entry")
	missing := observed(subjectValueDomainEntry, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, e.locator); invalid {
		return outcome, true
	}
	if !e.target.valid() {
		actual := evaluationText("invalid value-domain-entry locator")
		outcome := disprovedResult(subject, requirement, actual)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e domainOutcome) invalid() (evaluationResult, bool) {
	expected := e.requirement()
	return e.domain.invalidFor(expected)
}

func (e domainInvocationScoped) invalid() (evaluationResult, bool) {
	expected := evaluationText("invocation scoped")
	return e.domain.invalidFor(expected)
}

func (e domainDependencies) invalid() (evaluationResult, bool) {
	expected := evaluationText("exact dependencies in authoritative order")
	if outcome, invalid := e.domain.invalidFor(expected); invalid {
		return outcome, true
	}
	subject := e.domain.label()
	missing := evaluationText("invalid value locator in expected collection")
	return listFailure(subject, expected, missing, e.values)
}

func (l ValueDomainLocator) invalidFor(expected evaluationField) (evaluationResult, bool) {
	subject := l.label()
	missing := observed(subjectValueDomain, observationInvalidLocator)
	return operandFailure(subject, expected, missing, l)
}

func (l ValueDomainLocator) invalid() (evaluationField, evaluationField) {
	if !l.valid() {
		label := l.label()
		detail := observed(subjectValueDomain, observationInvalidLocator)
		return label, detail
	}
	return nil, nil
}

type domainEntryExistence struct {
	locator  ValueDomainEntryLocator
	expected bool
}

func (domainEntryExistence) schemaExpectation() {}

func (domainEntryExistence) referenceExpectation() {}

func (domainEntryExistence) inspectionExpectation() {}

func (e domainEntryExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schemaRecord(schema)
	return r.existence(e.expected)
}

func (e domainEntryExistence) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.referenceRecord(reference)
	return r.existence(e.expected)
}

func (e domainEntryExistence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionRecord(inspection)
	return r.existence(e.expected)
}

func (e domainEntryExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.locator, requirement)
}

type domainExistence struct {
	locator  ValueDomainLocator
	expected bool
}

func (domainExistence) schemaExpectation() {}

func (domainExistence) referenceExpectation() {}

func (domainExistence) inspectionExpectation() {}

func (e domainExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	return r.existence(e.expected)
}

func (e domainExistence) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	return r.existence(e.expected)
}

func (e domainExistence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionRecord(inspection)
	return r.existence(e.expected)
}

func (e domainExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.locator, requirement)
}

type domainEntryOrigin struct {
	entry  ValueDomainEntryLocator
	origin cli.DeclarationOrigin
}

func (domainEntryOrigin) schemaExpectation()     {}
func (domainEntryOrigin) referenceExpectation()  {}
func (domainEntryOrigin) inspectionExpectation() {}

func (domainEntryOrigin) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e domainEntryOrigin) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.entry.schema(s)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

func (e domainEntryOrigin) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.reference(ref)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

func (e domainEntryOrigin) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspection(i)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

type domainEntryRelease struct {
	entry   ValueDomainEntryLocator
	release cli.ReleaseLifecycle
}

func (domainEntryRelease) schemaExpectation()     {}
func (domainEntryRelease) referenceExpectation()  {}
func (domainEntryRelease) inspectionExpectation() {}

func (domainEntryRelease) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e domainEntryRelease) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.entry.schema(s)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

func (e domainEntryRelease) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.reference(ref)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

func (e domainEntryRelease) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspection(i)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

type domainEntryNoReplacement struct {
	entry ValueDomainEntryLocator
}

func (domainEntryNoReplacement) schemaExpectation()     {}
func (domainEntryNoReplacement) referenceExpectation()  {}
func (domainEntryNoReplacement) inspectionExpectation() {}

func (domainEntryNoReplacement) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e domainEntryNoReplacement) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.entry.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

func (e domainEntryNoReplacement) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

func (e domainEntryNoReplacement) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

type domainEntryReplacementPresentation struct {
	entry        ValueDomainEntryLocator
	presentation string
}

func (domainEntryReplacementPresentation) schemaExpectation()     {}
func (domainEntryReplacementPresentation) referenceExpectation()  {}
func (domainEntryReplacementPresentation) inspectionExpectation() {}

func (domainEntryReplacementPresentation) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e domainEntryReplacementPresentation) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.entry.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

func (e domainEntryReplacementPresentation) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

func (e domainEntryReplacementPresentation) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

type domainEntryMigration struct {
	entry      ValueDomainEntryLocator
	deprecated bool
}

func (domainEntryMigration) schemaExpectation()     {}
func (domainEntryMigration) referenceExpectation()  {}
func (domainEntryMigration) inspectionExpectation() {}

func (domainEntryMigration) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e domainEntryMigration) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.entry.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func (e domainEntryMigration) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.entry.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func (e domainEntryMigration) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.entry.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func (l ValueDomainEntryLocator) selectMember(ids []cli.ValueDomainEntryID, lookup func(cli.ValueDomainEntryID) (string, bool)) resolution[cli.ValueDomainEntryID] {
	subject := l.relationLabel()
	incomplete := evaluationText("value-domain entry lookup domain is incomplete")
	switch c := l.coordinate.(type) {
	case domainEntryByIndex:
		if c.index >= len(ids) {
			detail := observed(subjectValueDomainEntry, observationAbsent)
			r := resolution[cli.ValueDomainEntryID]{
				status:  resolutionAbsent,
				subject: subject,
				detail:  detail,
			}
			return r
		}
		r := resolution[cli.ValueDomainEntryID]{
			status:  resolutionFound,
			value:   ids[c.index],
			subject: subject,
		}
		return r
	case domainEntryByName:
		var first cli.ValueDomainEntryID
		var count int
		var gap evaluationField
		for _, id := range ids {
			name, ok := lookup(id)
			if !ok {
				gap = incomplete
				continue
			}
			if name != c.name {
				continue
			}
			if count == 0 {
				first = id
			}
			count++
		}
		absent := observed(subjectValueDomainEntry, observationAbsent)
		ambiguous := cardinalityField{
			name:  entryNameAmbiguityDetail,
			count: count,
		}
		return retainedMatch(first, count, subject, absent, gap, ambiguous)
	default:
		detail := observed(subjectValueDomainEntry, observationInvalidLocator)
		r := resolution[cli.ValueDomainEntryID]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
}

// compareDomainUses only requires full domain lookup for a coordinate not already
// established by the retained Uses relationship.
func compareDomainUses[D any](uses []ValueDomainLocator, actual resolution[[]cli.ValueDomainUse], expected evaluationField, resolve func(ValueDomainLocator) resolution[cli.ValueDomainUse], required func(ValueDomainLocator) resolution[D]) evaluationResult {
	retained := make(map[cli.ValueDomainUse]struct{}, len(actual.value))
	for _, use := range actual.value {
		retained[use] = struct{}{}
	}
	lookup := func(l ValueDomainLocator) resolution[cli.ValueDomainUse] {
		use := resolve(l)
		if use.status != resolutionFound {
			return use
		}
		if _, ok := retained[use.value]; ok {
			return use
		}
		other := required(l)
		if other.status != resolutionFound {
			return other.project(use.value, use.subject)
		}
		return use
	}
	c := compareOrder(actual.value, uses, lookup)
	return c.compareAs(actual.subject, expected, "uses")
}
