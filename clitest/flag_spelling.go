package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// FlagSpellingLocator identifies one exact flag-spelling declaration for clitest
// semantic expectation. Its zero value is invalid.
type FlagSpellingLocator struct {
	_          [0]func()
	coordinate flagSpellingCoordinate
}

// FlagSpellingByID returns a locator for the flag spelling with the exact public FlagSpellingID
// within the observation being evaluated.
func FlagSpellingByID(id cli.FlagSpellingID) FlagSpellingLocator {
	coordinate := flagSpellingByID{
		id: id,
	}
	state := FlagSpellingLocator{
		coordinate: coordinate,
	}
	return state
}

func (FlagSpellingLocator) declarationIdentityLocator() {}

func (FlagSpellingLocator) diagnosticSubject() {}

func (FlagSpellingLocator) noticeSubject() {}

func (FlagSpellingLocator) tokenOwner() {}

// Exists returns an expectation that checks the located flag spelling exists. Positive existence
// may be satisfied by truthful partial output when the subject is present.
func (l FlagSpellingLocator) Exists() DeclarationExpectation {
	e := flagSpellingExistence{
		locator:  l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located flag spelling does not exist; an
// incomplete observation cannot establish absence.
func (l FlagSpellingLocator) DoesNotExist() DeclarationExpectation {
	e := flagSpellingExistence{
		locator:  l,
		expected: false,
	}
	return e
}

// Kind returns an expectation that checks the located flag spelling has the expected public kind.
func (l FlagSpellingLocator) Kind(v cli.FlagSpellingKind) DeclarationExpectation {
	value := flagSpellingKind{
		locator:  l,
		expected: v,
	}
	return value
}

// Lifecycle returns an expectation that checks the located flag spelling has the expected
// effective lifecycle state; this is distinct from release-lifecycle metadata.
func (l FlagSpellingLocator) Lifecycle(v cli.LifecycleState) DeclarationExpectation {
	value := flagSpellingLifecycle{
		locator:  l,
		expected: v,
	}
	return value
}

// ReplacedBy returns an expectation that checks the located flag spelling replacement points to
// the exact declaration identified by v, using public declaration identity rather than
// presentation text.
func (l FlagSpellingLocator) ReplacedBy(v DeclarationIdentityLocator) DeclarationExpectation {
	value := flagSpellingReplacement{
		locator:  l,
		expected: v,
	}
	return value
}

// Available returns an expectation that checks the located flag spelling is available in the
// applicable public observation.
func (l FlagSpellingLocator) Available() EffectiveDeclarationExpectation {
	e := flagSpellingAvailability{
		spelling:  l,
		available: true,
	}
	return e
}

// Unavailable returns an expectation that checks the located flag spelling is unavailable in the
// applicable public observation.
func (l FlagSpellingLocator) Unavailable() EffectiveDeclarationExpectation {
	e := flagSpellingAvailability{
		spelling:  l,
		available: false,
	}
	return e
}

// Visible returns an expectation that checks the located flag spelling is visible in the
// applicable public observation.
func (l FlagSpellingLocator) Visible() EffectiveDeclarationExpectation {
	e := flagSpellingVisibility{
		spelling: l,
		visible:  true,
	}
	return e
}

// NotVisible returns an expectation that checks the located flag spelling is not visible in the
// applicable public observation.
func (l FlagSpellingLocator) NotVisible() EffectiveDeclarationExpectation {
	e := flagSpellingVisibility{
		spelling: l,
		visible:  false,
	}
	return e
}

// Present returns an expectation that checks the located flag spelling is present in the analyzed
// invocation, independently of whether its declaration merely exists.
func (l FlagSpellingLocator) Present() InspectionExpectation {
	value := flagSpellingPresence{
		locator:  l,
		expected: true,
	}
	return value
}

// Absent returns an expectation that checks the located flag spelling is absent from the analyzed
// invocation; incomplete invocation evidence cannot be treated as fabricated absence.
func (l FlagSpellingLocator) Absent() InspectionExpectation {
	value := flagSpellingPresence{
		locator:  l,
		expected: false,
	}
	return value
}

// Hidden returns a reusable declaration expectation that checks the public hidden state exposed
// by the located flag spelling.
func (l FlagSpellingLocator) Hidden() DeclarationExpectation {
	e := flagSpellingHidden{
		spelling: l,
	}
	return e
}

// Sensitive returns a reusable declaration expectation that checks the located flag spelling is
// marked sensitive. Expectation failures preserve Commandment redaction boundaries.
func (l FlagSpellingLocator) Sensitive() DeclarationExpectation {
	e := flagSpellingSensitive{
		spelling: l,
	}
	return e
}

// FixedValue returns a locator that follows the public fixed value relationship from the
// located flag spelling. The returned locator carries locator coordinates, not observed state.
func (l FlagSpellingLocator) FixedValue() DeclarationValueLiteralLocator {
	state := &literalFromFlagSpelling{
		spelling: l,
	}
	locator := DeclarationValueLiteralLocator{
		coordinate: state,
	}
	return locator
}

// ValueFormsExactly returns a reusable declaration expectation that checks the complete flag
// value-form sequence exactly in authoritative public order.
func (l FlagSpellingLocator) ValueFormsExactly(expected ...cli.FlagValueForm) DeclarationExpectation {
	forms := slices.Clone(expected)
	e := flagSpellingForms{
		spelling: l,
		forms:    forms,
	}
	return e
}

// Origin returns an expectation that checks the located flag spelling has the
// framework-established DeclarationOrigin expected.
func (l FlagSpellingLocator) Origin(expected cli.DeclarationOrigin) DeclarationExpectation {
	e := flagSpellingOrigin{
		spelling: l,
		origin:   expected,
	}
	return e
}

// ReleaseLifecycle returns an expectation that checks the located flag spelling has the exact
// public release-lifecycle metadata expected.
func (l FlagSpellingLocator) ReleaseLifecycle(expected cli.ReleaseLifecycle) DeclarationExpectation {
	e := flagSpellingRelease{
		spelling: l,
		release:  expected,
	}
	return e
}

// NotReplaced returns an expectation that checks the located flag spelling has no public
// declaration-replacement relationship. Incomplete observation cannot manufacture replacement
// absence.
func (l FlagSpellingLocator) NotReplaced() DeclarationExpectation {
	e := flagSpellingNoReplacement{
		spelling: l,
	}
	return e
}

// ReplacementPresentation returns an expectation that checks the located flag spelling replacement
// carries the expected public presentation text.
func (l FlagSpellingLocator) ReplacementPresentation(expected string) DeclarationExpectation {
	e := flagSpellingReplacementPresentation{
		spelling:     l,
		presentation: expected,
	}
	return e
}

// ReplacementTargetDeprecatedDuringMigration returns an expectation that checks the located flag
// spelling replacement carries the expected migration-deprecation marker.
func (l FlagSpellingLocator) ReplacementTargetDeprecatedDuringMigration(expected bool) DeclarationExpectation {
	e := flagSpellingMigration{
		spelling:   l,
		deprecated: expected,
	}
	return e
}

// Exact identity, spelling text under a flag, and spelling order under a flag
// have exclusive coordinates and cannot carry contradictory inactive slots.
type flagSpellingCoordinate interface{ flagSpellingCoordinate() }

type (
	flagSpellingByID   struct{ id cli.FlagSpellingID }
	flagSpellingByText struct {
		flag FlagLocator
		text string
	}
	flagSpellingByIndex struct {
		flag  FlagLocator
		index int
	}
)

func (flagSpellingByID) flagSpellingCoordinate()    {}
func (flagSpellingByText) flagSpellingCoordinate()  {}
func (flagSpellingByIndex) flagSpellingCoordinate() {}

func (l FlagSpellingLocator) parent() FlagLocator {
	if l.coordinate == nil {
		return FlagLocator{}
	}
	switch coordinate := l.coordinate.(type) {
	case flagSpellingByText:
		return coordinate.flag
	case flagSpellingByIndex:
		return coordinate.flag
	default:
		return FlagLocator{}
	}
}

func (l FlagSpellingLocator) valid() bool {
	if l.coordinate == nil {
		return false
	}
	switch coordinate := l.coordinate.(type) {
	case flagSpellingByID:
		return coordinate.id != 0
	case flagSpellingByText:
		return coordinate.flag.valid()
	case flagSpellingByIndex:
		return coordinate.index >= 0 && coordinate.flag.valid()
	default:
		return false
	}
}

func (l FlagSpellingLocator) exactID() (cli.FlagSpellingID, bool) {
	c, ok := l.coordinate.(flagSpellingByID)
	return c.id, ok
}

type flagSpellings struct {
	locator  FlagLocator
	expected []FlagSpellingLocator
}

type flagSpellingKind struct {
	locator  FlagSpellingLocator
	expected cli.FlagSpellingKind
}

type flagSpellingLifecycle struct {
	locator  FlagSpellingLocator
	expected cli.LifecycleState
}

type flagSpellingReplacement struct {
	locator  FlagSpellingLocator
	expected DeclarationIdentityLocator
}

type flagSpellingPresence struct {
	locator  FlagSpellingLocator
	expected bool
}

type flagSpellingHidden struct {
	spelling FlagSpellingLocator
}

type flagSpellingSensitive struct {
	spelling FlagSpellingLocator
}

type flagSpellingForms struct {
	spelling FlagSpellingLocator
	forms    []cli.FlagValueForm
}

func (l FlagSpellingLocator) label() evaluationField {
	if l.coordinate == nil {
		return subjectFlagSpelling
	}
	switch coordinate := l.coordinate.(type) {
	case flagSpellingByID:
		field := locatorIDField{
			noun:   subjectFlagSpelling,
			prefix: "flag spelling id",
			value:  uint64(coordinate.id),
		}
		return field
	case flagSpellingByText:
		flag := coordinate.flag.label()
		name := evaluationText("spelling")
		member := subjectNamed(name, coordinate.text)
		return qualifySubject(flag, member)
	case flagSpellingByIndex:
		flag := coordinate.flag.label()
		text := fmt.Sprintf("spelling %d", coordinate.index)
		name := evaluationText(text)
		return qualifySubject(flag, name)
	default:
		return subjectFlagSpelling
	}
}

func (flagSpellings) schemaExpectation() {}

func (flagSpellings) referenceExpectation() {}

func (flagSpellings) inspectionExpectation() {}

func (e flagSpellings) evaluateSchema(schema *cli.Schema) evaluationResult {
	flag := e.locator.schemaRecord(schema)
	if flag.status != resolutionFound {
		expected := evaluationText("exact spellings")
		return flag.failure(expected)
	}
	resolve := func(locator FlagSpellingLocator) resolution[cli.FlagSpellingID] {
		r := locator.schema(schema)
		return r.identity(r.value.ID)
	}
	comparison := compareOrder(flag.value.Spellings, e.expected, resolve)
	expected := evaluationText("exact spellings")
	return comparison.compareAs(flag.subject, expected, "spellings")
}

func (e flagSpellings) evaluateReference(reference cli.Reference) evaluationResult {
	flag := e.locator.referenceRecord(reference)
	if flag.status != resolutionFound {
		expected := evaluationText("exact spellings")
		return flag.failure(expected)
	}
	resolve := func(locator FlagSpellingLocator) resolution[cli.FlagSpellingID] {
		r := locator.reference(reference)
		return r.identity(r.value.ID)
	}
	comparison := compareOrder(flag.value.Spellings, e.expected, resolve)
	expected := evaluationText("exact spellings")
	return comparison.compareAs(flag.subject, expected, "spellings")
}

func (e flagSpellings) evaluateInspection(inspection cli.Inspection) evaluationResult {
	flag := e.locator.inspectionRecord(inspection)
	if flag.status != resolutionFound {
		expected := evaluationText("exact spellings")
		return flag.failure(expected)
	}
	resolve := func(locator FlagSpellingLocator) resolution[cli.FlagSpellingID] {
		r := locator.inspection(inspection)
		return r.identity(r.value.ID)
	}
	comparison := compareOrder(flag.value.Spellings, e.expected, resolve)
	expected := evaluationText("exact spellings")
	return comparison.compareAs(flag.subject, expected, "spellings")
}

func (e flagSpellings) invalid() (evaluationResult, bool) {
	if subject, detail := e.locator.invalid(); detail != nil {
		expected := evaluationText("spellings exact ordered collection")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	base := e.locator.label()
	name := evaluationText("spellings")
	witness := qualifySubject(base, name)
	expected := evaluationText("spellings exact ordered collection")
	missing := observed(subjectFlagSpelling, observationInvalidLocator)
	return listFailure(witness, expected, missing, e.expected)
}

func (flagSpellingKind) schemaExpectation() {}

func (flagSpellingKind) referenceExpectation() {}

func (flagSpellingKind) inspectionExpectation() {}

func (e flagSpellingKind) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.Spelling.Kind, r.subject)
	return compareEnum(value, "kind", e.expected)
}

func (e flagSpellingKind) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.Spelling.Kind, r.subject)
	return compareEnum(value, "kind", e.expected)
}

func (e flagSpellingKind) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.Spelling.Kind, r.subject)
	return compareEnum(value, "kind", e.expected)
}

func (e flagSpellingKind) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (flagSpellingLifecycle) schemaExpectation() {}

func (flagSpellingLifecycle) referenceExpectation() {}

func (flagSpellingLifecycle) inspectionExpectation() {}

func (e flagSpellingLifecycle) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e flagSpellingLifecycle) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e flagSpellingLifecycle) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e flagSpellingLifecycle) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (flagSpellingReplacement) schemaExpectation() {}

func (flagSpellingReplacement) referenceExpectation() {}

func (flagSpellingReplacement) inspectionExpectation() {}

func (e flagSpellingReplacement) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schemaRecord(schema)
	replacement := r.project(r.value.Replacement, r.subject)
	return schemaReplacement(replacement, e.expected, schema)
}

func (e flagSpellingReplacement) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.referenceRecord(reference)
	replacement := r.project(r.value.Replacement, r.subject)
	return referenceReplacement(replacement, e.expected, reference)
}

func (e flagSpellingReplacement) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionRecord(inspection)
	replacement := r.project(r.value.Replacement, r.subject)
	return inspectionReplacement(replacement, e.expected, inspection)
}

func (flagSpellingPresence) inspectionExpectation() {}

func (e flagSpellingPresence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	return invocationPresence(r, inspection, e.expected, r.value.Present)
}

func (e flagSpellingPresence) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (flagSpellingHidden) schemaExpectation() {}

func (e flagSpellingHidden) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.spelling.schema(s)
	expected := evaluationText("hidden")
	actual := r.value.Hidden
	return r.boolValue(expected, true, actual)
}

func (flagSpellingHidden) referenceExpectation() {}

func (e flagSpellingHidden) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.spelling.reference(ref)
	expected := evaluationText("hidden")
	actual := r.value.Hidden
	return r.boolValue(expected, true, actual)
}

func (flagSpellingHidden) inspectionExpectation() {}

func (e flagSpellingHidden) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.spelling.inspection(i)
	expected := evaluationText("hidden")
	actual := r.value.Hidden
	return r.boolValue(expected, true, actual)
}

func (flagSpellingHidden) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (flagSpellingSensitive) schemaExpectation() {}

func (e flagSpellingSensitive) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.spelling.schema(s)
	expected := requirementSensitive
	actual := r.value.Spelling.Sensitive
	return r.boolValue(expected, true, actual)
}

func (flagSpellingSensitive) referenceExpectation() {}

func (e flagSpellingSensitive) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.spelling.reference(ref)
	expected := requirementSensitive
	actual := r.value.Spelling.Sensitive
	return r.boolValue(expected, true, actual)
}

func (flagSpellingSensitive) inspectionExpectation() {}

func (e flagSpellingSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.spelling.inspection(i)
	expected := requirementSensitive
	actual := r.value.Spelling.Sensitive
	return r.boolValue(expected, true, actual)
}

func (flagSpellingSensitive) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (flagSpellingForms) schemaExpectation() {}

func (e flagSpellingForms) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.spelling.schema(s)
	expected := evaluationText("exact value forms in order")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	return compareSequence(r.subject, "value forms", e.forms, r.value.Spelling.ValueForms)
}

func (flagSpellingForms) referenceExpectation() {}

func (e flagSpellingForms) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.spelling.reference(ref)
	expected := evaluationText("exact value forms in order")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	return compareSequence(r.subject, "value forms", e.forms, r.value.Spelling.ValueForms)
}

func (flagSpellingForms) inspectionExpectation() {}

func (e flagSpellingForms) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.spelling.inspection(i)
	expected := evaluationText("exact value forms in order")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	return compareSequence(r.subject, "value forms", e.forms, r.value.Spelling.ValueForms)
}

func (flagSpellingForms) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (l FlagSpellingLocator) schema(schema *cli.Schema) resolution[cli.FlagSpellingSchema] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.FlagSpellingSchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.schemaRecord(schema)
}

func (l FlagSpellingLocator) schemaRecord(schema *cli.Schema) resolution[cli.FlagSpellingSchema] {
	label := l.label()
	if schema == nil {
		detail := observed(subjectFlagSpelling, observationInvalidLocator)
		r := resolution[cli.FlagSpellingSchema]{
			subject: label,
			detail:  detail,
		}
		return r
	}
	if coordinate, ok := l.coordinate.(flagSpellingByID); ok {
		return declaredRecord(schema.FlagSpellings, coordinate.id, label, subjectFlagSpelling)
	}
	flagLocator := l.parent()
	flag := flagLocator.schemaRecord(schema)
	if flag.status != resolutionFound {
		return flag.project(cli.FlagSpellingSchema{}, label)
	}
	selected := l.selectSchema(flag.value.Spellings, schema)
	missing := evaluationText("flag-spelling relationship points to missing detail")
	return relatedRecord(schema.FlagSpellings, selected, missing)
}

func (l FlagSpellingLocator) reference(reference cli.Reference) resolution[cli.FlagSpellingReference] {
	if invalidSubject, invalidDetail := l.invalid(); invalidDetail != nil {
		r := resolution[cli.FlagSpellingReference]{
			status:  resolutionInvalid,
			subject: invalidSubject,
			detail:  invalidDetail,
		}
		return r
	}
	return l.referenceRecord(reference)
}

func (l FlagSpellingLocator) referenceRecord(reference cli.Reference) resolution[cli.FlagSpellingReference] {
	label := l.label()
	if coordinate, ok := l.coordinate.(flagSpellingByID); ok {
		return declaredRecord(reference.FlagSpellings, coordinate.id, label, subjectFlagSpelling)
	}
	flagLocator := l.parent()
	flag := flagLocator.referenceRecord(reference)
	if flag.status != resolutionFound {
		return flag.project(cli.FlagSpellingReference{}, label)
	}
	selected := l.selectReference(flag.value.Spellings, reference)
	missing := evaluationText("flag-spelling relationship points to missing detail")
	return relatedRecord(reference.FlagSpellings, selected, missing)
}

func (l FlagSpellingLocator) inspection(inspection cli.Inspection) resolution[cli.FlagSpellingInspection] {
	if invalidSubject, invalidDetail := l.invalid(); invalidDetail != nil {
		r := resolution[cli.FlagSpellingInspection]{
			status:  resolutionInvalid,
			subject: invalidSubject,
			detail:  invalidDetail,
		}
		return r
	}
	return l.inspectionRecord(inspection)
}

func (l FlagSpellingLocator) inspectionRecord(inspection cli.Inspection) resolution[cli.FlagSpellingInspection] {
	var r resolution[cli.FlagSpellingInspection]
	label := l.label()
	if coordinate, ok := l.coordinate.(flagSpellingByID); ok {
		value, ok := inspection.FlagSpellings[coordinate.id]
		if ok {
			r = resolution[cli.FlagSpellingInspection]{
				status:  resolutionFound,
				value:   value,
				subject: label,
			}
			return r
		}
		if detail := catalogGap(inspection); detail != nil {
			r = resolution[cli.FlagSpellingInspection]{
				status:  resolutionNotProvable,
				subject: label,
				detail:  detail,
			}
			return r
		}
		reason := observed(subjectFlagSpelling, observationAbsent)
		r = resolution[cli.FlagSpellingInspection]{
			status:  resolutionAbsent,
			subject: label,
			detail:  reason,
		}
		return r
	}
	flagLocator := l.parent()
	flag := flagLocator.inspectionRecord(inspection)
	if flag.status != resolutionFound {
		return flag.project(cli.FlagSpellingInspection{}, label)
	}
	selected := l.selectInspection(flag.value.Spellings, inspection)
	missing := evaluationText("flag-spelling relationship points to missing detail")
	return relatedRecord(inspection.FlagSpellings, selected, missing)
}

func (l FlagSpellingLocator) selectSchema(ids []cli.FlagSpellingID, schema *cli.Schema) resolution[cli.FlagSpellingID] {
	lookup := func(id cli.FlagSpellingID) (string, bool) {
		record, ok := schema.FlagSpellings[id]
		return record.Spelling.Text, ok
	}
	return l.selectMember(ids, lookup)
}

func (l FlagSpellingLocator) selectReference(ids []cli.FlagSpellingID, reference cli.Reference) resolution[cli.FlagSpellingID] {
	lookup := func(id cli.FlagSpellingID) (string, bool) {
		record, ok := reference.FlagSpellings[id]
		return record.Spelling.Text, ok
	}
	return l.selectMember(ids, lookup)
}

func (l FlagSpellingLocator) selectInspection(ids []cli.FlagSpellingID, inspection cli.Inspection) resolution[cli.FlagSpellingID] {
	lookup := func(id cli.FlagSpellingID) (string, bool) {
		record, ok := inspection.FlagSpellings[id]
		return record.Spelling.Text, ok
	}
	return l.selectMember(ids, lookup)
}

type flagSpellingAvailability struct {
	spelling  FlagSpellingLocator
	available bool
}

func (flagSpellingAvailability) referenceExpectation() {}

func (e flagSpellingAvailability) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.spelling.referenceRecord(ref)
	actual := r.value.Available
	return r.boolean("available", e.available, actual)
}

func (flagSpellingAvailability) inspectionExpectation() {}

func (e flagSpellingAvailability) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.spelling.inspectionRecord(i)
	actual := r.value.Available
	return r.boolean("available", e.available, actual)
}

func (e flagSpellingAvailability) invalid() (evaluationResult, bool) {
	requirement := booleanField("available", e.available)
	return coordinateFailure(e.spelling, requirement)
}

type flagSpellingVisibility struct {
	spelling FlagSpellingLocator
	visible  bool
}

func (flagSpellingVisibility) referenceExpectation() {}

func (e flagSpellingVisibility) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.spelling.referenceRecord(ref)
	actual := r.value.Visible
	return r.boolean("visible", e.visible, actual)
}

func (flagSpellingVisibility) inspectionExpectation() {}

func (e flagSpellingVisibility) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.spelling.inspectionRecord(i)
	actual := r.value.Visible
	return r.boolean("visible", e.visible, actual)
}

func (e flagSpellingVisibility) invalid() (evaluationResult, bool) {
	requirement := booleanField("visible", e.visible)
	return coordinateFailure(e.spelling, requirement)
}

func (l FlagSpellingLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectFlagSpelling, observationInvalidLocator)
	return label, detail
}

func (e flagSpellingReplacement) invalid() (evaluationResult, bool) {
	subject := e.locator.label()
	requirement := operandRequirement(requirementRequestedReplacement, e.expected)
	missing := observed(subjectFlagSpelling, observationInvalidLocator)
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

type flagSpellingExistence struct {
	locator  FlagSpellingLocator
	expected bool
}

func (flagSpellingExistence) schemaExpectation() {}

func (flagSpellingExistence) referenceExpectation() {}

func (flagSpellingExistence) inspectionExpectation() {}

func (e flagSpellingExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schemaRecord(schema)
	return r.existence(e.expected)
}

func (e flagSpellingExistence) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.referenceRecord(reference)
	return r.existence(e.expected)
}

func (e flagSpellingExistence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionRecord(inspection)
	return r.existence(e.expected)
}

func (e flagSpellingExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.locator, requirement)
}

type flagSpellingOrigin struct {
	spelling FlagSpellingLocator
	origin   cli.DeclarationOrigin
}

func (flagSpellingOrigin) schemaExpectation()     {}
func (flagSpellingOrigin) referenceExpectation()  {}
func (flagSpellingOrigin) inspectionExpectation() {}

func (flagSpellingOrigin) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e flagSpellingOrigin) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.spelling.schema(s)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

func (e flagSpellingOrigin) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.spelling.reference(ref)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

func (e flagSpellingOrigin) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.spelling.inspection(i)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

type flagSpellingRelease struct {
	spelling FlagSpellingLocator
	release  cli.ReleaseLifecycle
}

func (flagSpellingRelease) schemaExpectation()     {}
func (flagSpellingRelease) referenceExpectation()  {}
func (flagSpellingRelease) inspectionExpectation() {}

func (flagSpellingRelease) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e flagSpellingRelease) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.spelling.schema(s)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

func (e flagSpellingRelease) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.spelling.reference(ref)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

func (e flagSpellingRelease) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.spelling.inspection(i)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

type flagSpellingNoReplacement struct {
	spelling FlagSpellingLocator
}

func (flagSpellingNoReplacement) schemaExpectation()     {}
func (flagSpellingNoReplacement) referenceExpectation()  {}
func (flagSpellingNoReplacement) inspectionExpectation() {}

func (flagSpellingNoReplacement) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e flagSpellingNoReplacement) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.spelling.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

func (e flagSpellingNoReplacement) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.spelling.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

func (e flagSpellingNoReplacement) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.spelling.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

type flagSpellingReplacementPresentation struct {
	spelling     FlagSpellingLocator
	presentation string
}

func (flagSpellingReplacementPresentation) schemaExpectation()     {}
func (flagSpellingReplacementPresentation) referenceExpectation()  {}
func (flagSpellingReplacementPresentation) inspectionExpectation() {}

func (flagSpellingReplacementPresentation) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e flagSpellingReplacementPresentation) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.spelling.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

func (e flagSpellingReplacementPresentation) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.spelling.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

func (e flagSpellingReplacementPresentation) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.spelling.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

type flagSpellingMigration struct {
	spelling   FlagSpellingLocator
	deprecated bool
}

func (flagSpellingMigration) schemaExpectation()     {}
func (flagSpellingMigration) referenceExpectation()  {}
func (flagSpellingMigration) inspectionExpectation() {}

func (flagSpellingMigration) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e flagSpellingMigration) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.spelling.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func (e flagSpellingMigration) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.spelling.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func (e flagSpellingMigration) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.spelling.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func (l FlagSpellingLocator) selectMember(ids []cli.FlagSpellingID, lookup func(cli.FlagSpellingID) (string, bool)) resolution[cli.FlagSpellingID] {
	subject := l.label()
	incomplete := evaluationText("flag-spelling lookup domain is incomplete")
	switch c := l.coordinate.(type) {
	case flagSpellingByIndex:
		return ordinal(ids, c.index, subject, subjectFlagSpelling, nil)
	case flagSpellingByText:
		var first cli.FlagSpellingID
		var count int
		var gap evaluationField
		for _, id := range ids {
			name, ok := lookup(id)
			if !ok {
				gap = incomplete
				continue
			}
			if name != c.text {
				continue
			}
			if count == 0 {
				first = id
			}
			count++
		}
		absent := observed(subjectFlagSpelling, observationAbsent)
		ambiguous := cardinalityField{
			name:  flagSpellingAmbiguityDetail,
			count: count,
		}
		return retainedMatch(first, count, subject, absent, gap, ambiguous)
	default:
		detail := observed(subjectFlagSpelling, observationInvalidLocator)
		r := resolution[cli.FlagSpellingID]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
}
