package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// ArgumentFormLocator identifies one argument form for clitest semantic expectation.
// Its zero value is invalid.
type ArgumentFormLocator struct {
	_          [0]func()
	coordinate formCoordinate
}

// ArgumentFormByID returns a locator for the argument form with the exact public ArgumentFormID
// within the observation being evaluated.
func ArgumentFormByID(id cli.ArgumentFormID) ArgumentFormLocator {
	coordinate := formByID{
		id: id,
	}
	state := ArgumentFormLocator{
		coordinate: coordinate,
	}
	return state
}

func (ArgumentFormLocator) declarationIdentityLocator() {}

func (ArgumentFormLocator) diagnosticSubject() {}

func (ArgumentFormLocator) noticeSubject() {}

func (ArgumentFormLocator) tokenOwner() {}

func (ArgumentFormLocator) completionTargetSubject() {}

// Term returns a locator for the uniquely resolved named term in the located argument form.
func (l ArgumentFormLocator) Term(name string) ArgumentTermLocator {
	coordinate := termFormName{
		form: l,
		text: name,
	}
	state := ArgumentTermLocator{
		coordinate: coordinate,
	}
	return state
}

// Literal returns a locator for the uniquely resolved literal term in the located argument form.
func (l ArgumentFormLocator) Literal(value string) ArgumentTermLocator {
	coordinate := termFormLiteral{
		form: l,
		text: value,
	}
	state := ArgumentTermLocator{
		coordinate: coordinate,
	}
	return state
}

// TermAt returns a locator for the argument term at index in the located form's authoritative
// public term order.
func (l ArgumentFormLocator) TermAt(index int) ArgumentTermLocator {
	coordinate := termFormIndex{
		form:  l,
		index: index,
	}
	state := ArgumentTermLocator{
		coordinate: coordinate,
	}
	return state
}

// Exists returns an expectation that checks the located argument form exists. Positive existence
// may be satisfied by truthful partial output when the subject is present.
func (l ArgumentFormLocator) Exists() DeclarationExpectation {
	e := formExistence{
		locator:  l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located argument form does not exist; an
// incomplete observation cannot establish absence.
func (l ArgumentFormLocator) DoesNotExist() DeclarationExpectation {
	e := formExistence{
		locator:  l,
		expected: false,
	}
	return e
}

// Lifecycle returns an expectation that checks the located argument form has the expected
// effective lifecycle state; this is distinct from release-lifecycle metadata.
func (l ArgumentFormLocator) Lifecycle(v cli.LifecycleState) DeclarationExpectation {
	value := formLifecycle{
		locator:  l,
		expected: v,
	}
	return value
}

// ReplacedBy returns an expectation that checks the located argument form replacement points to
// the exact declaration identified by v, using public declaration identity rather than
// presentation text.
func (l ArgumentFormLocator) ReplacedBy(v DeclarationIdentityLocator) DeclarationExpectation {
	value := formReplacement{
		locator:  l,
		expected: v,
	}
	return value
}

// Reachability returns an expectation that checks the located argument form has the expected
// public reachability state.
func (l ArgumentFormLocator) Reachability(v cli.Reachability) DeclarationExpectation {
	value := formReachability{
		locator:  l,
		expected: v,
	}
	return value
}

// Available returns an expectation that checks the located argument form is available in the
// applicable public observation.
func (l ArgumentFormLocator) Available() EffectiveDeclarationExpectation {
	e := formAvailability{
		form:      l,
		available: true,
	}
	return e
}

// Unavailable returns an expectation that checks the located argument form is unavailable in the
// applicable public observation.
func (l ArgumentFormLocator) Unavailable() EffectiveDeclarationExpectation {
	e := formAvailability{
		form:      l,
		available: false,
	}
	return e
}

// Visible returns an expectation that checks the located argument form is visible in the
// applicable public observation.
func (l ArgumentFormLocator) Visible() EffectiveDeclarationExpectation {
	e := formVisibility{
		form:    l,
		visible: true,
	}
	return e
}

// NotVisible returns an expectation that checks the located argument form is not visible in the
// applicable public observation.
func (l ArgumentFormLocator) NotVisible() EffectiveDeclarationExpectation {
	e := formVisibility{
		form:    l,
		visible: false,
	}
	return e
}

// TermsExactly returns an expectation that checks the located argument form's argument terms are
// exactly the supplied locators in authoritative public order. Exactness is not inferred from an
// incomplete observation.
func (l ArgumentFormLocator) TermsExactly(v ...ArgumentTermLocator) DeclarationExpectation {
	expected := slices.Clone(v)
	value := formTerms{
		locator:  l,
		expected: expected,
	}
	return value
}

// GrammarProfile returns a static declaration expectation that checks the argument form refers
// to the same public grammar-profile identity as the expected locator.
func (l ArgumentFormLocator) GrammarProfile(expected GrammarProfileLocator) StaticDeclarationExpectation {
	expectation := formGrammarProfile{
		form:    l,
		profile: expected,
	}
	return expectation
}

// Origin returns an expectation that checks the located argument form has the
// framework-established DeclarationOrigin expected.
func (l ArgumentFormLocator) Origin(expected cli.DeclarationOrigin) DeclarationExpectation {
	e := formOrigin{
		form:   l,
		origin: expected,
	}
	return e
}

// ReleaseLifecycle returns an expectation that checks the located argument form has the exact
// public release-lifecycle metadata expected.
func (l ArgumentFormLocator) ReleaseLifecycle(expected cli.ReleaseLifecycle) DeclarationExpectation {
	e := formRelease{
		form:    l,
		release: expected,
	}
	return e
}

// NotReplaced returns an expectation that checks the located argument form has no public
// declaration-replacement relationship. Incomplete observation cannot manufacture replacement
// absence.
func (l ArgumentFormLocator) NotReplaced() DeclarationExpectation {
	e := formNoReplacement{
		form: l,
	}
	return e
}

// ReplacementPresentation returns an expectation that checks the located argument form replacement
// carries the expected public presentation text.
func (l ArgumentFormLocator) ReplacementPresentation(expected string) DeclarationExpectation {
	e := formReplacementPresentation{
		form:         l,
		presentation: expected,
	}
	return e
}

// ReplacementTargetDeprecatedDuringMigration returns an expectation that checks the located
// argument form replacement carries the expected migration-deprecation marker.
func (l ArgumentFormLocator) ReplacementTargetDeprecatedDuringMigration(expected bool) DeclarationExpectation {
	e := formMigration{
		form:       l,
		deprecated: expected,
	}
	return e
}

// Argument returns a locator for the uniquely resolved named argument term under the located
// command.
func (l CommandLocator) Argument(name string) ArgumentTermLocator {
	coordinate := termCommandName{
		command: l,
		text:    name,
	}
	state := ArgumentTermLocator{
		coordinate: coordinate,
	}
	return state
}

// ArgumentLiteral returns a locator for the uniquely resolved literal argument term under the
// located command.
func (l CommandLocator) ArgumentLiteral(value string) ArgumentTermLocator {
	coordinate := termCommandLiteral{
		command: l,
		text:    value,
	}
	state := ArgumentTermLocator{
		coordinate: coordinate,
	}
	return state
}

// ArgumentFormAt returns a locator for the argument form at index in the located command's
// authoritative public form order.
func (l CommandLocator) ArgumentFormAt(index int) ArgumentFormLocator {
	coordinate := formInCommand{
		command: l,
		index:   index,
	}
	state := ArgumentFormLocator{
		coordinate: coordinate,
	}
	return state
}

// ArgumentFormsExactly returns an expectation that checks the located command's argument forms are
// exactly the supplied locators in authoritative public order. Exactness is not inferred from an
// incomplete observation.
func (l CommandLocator) ArgumentFormsExactly(values ...ArgumentFormLocator) DeclarationExpectation {
	states := slices.Clone(values)
	expectation := commandForms{
		command: l,
		items:   states,
	}
	return expectation
}

type commandForms struct {
	command CommandLocator
	items   []ArgumentFormLocator
}

type formCoordinate interface{ formCoordinate() }

type formByID struct{ id cli.ArgumentFormID }

type formInCommand struct {
	command CommandLocator
	index   int
}

func (formByID) formCoordinate()      {}
func (formInCommand) formCoordinate() {}

func (l ArgumentFormLocator) valid() bool {
	if l.coordinate == nil {
		return false
	}
	switch c := l.coordinate.(type) {
	case formByID:
		return c.id != 0
	case formInCommand:
		return c.index >= 0 && c.command.valid()
	default:
		return false
	}
}

type formLifecycle struct {
	locator  ArgumentFormLocator
	expected cli.LifecycleState
}

type formReplacement struct {
	locator  ArgumentFormLocator
	expected DeclarationIdentityLocator
}

type formReachability struct {
	locator  ArgumentFormLocator
	expected cli.Reachability
}

type formTerms struct {
	locator  ArgumentFormLocator
	expected []ArgumentTermLocator
}

func (l ArgumentFormLocator) label() evaluationField {
	if l.coordinate == nil {
		return subjectArgumentForm
	}
	switch coordinate := l.coordinate.(type) {
	case formByID:
		field := locatorIDField{
			noun:   subjectArgumentForm,
			prefix: "argument form id",
			value:  uint64(coordinate.id),
		}
		return field
	case formInCommand:
		command := coordinate.command.label()
		text := fmt.Sprintf("argument form %d", coordinate.index)
		name := evaluationText(text)
		return qualifySubject(command, name)
	default:
		return subjectArgumentForm
	}
}

func (l ArgumentFormLocator) schema(schema *cli.Schema) resolution[cli.ArgumentFormSchema] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.ArgumentFormSchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.schemaRecord(schema)
}

func (l ArgumentFormLocator) schemaRecord(schema *cli.Schema) resolution[cli.ArgumentFormSchema] {
	label := l.label()
	if schema == nil {
		detail := observed(subjectArgumentForm, observationInvalidLocator)
		r := resolution[cli.ArgumentFormSchema]{
			subject: label,
			detail:  detail,
		}
		return r
	}
	if coordinate, byID := l.coordinate.(formByID); byID {
		return declaredRecord(schema.ArgumentForms, coordinate.id, label, subjectArgumentForm)
	}
	coordinate, ok := l.coordinate.(formInCommand)
	if !ok {
		panic("clitest: unexpected argument-form coordinate")
	}
	command := coordinate.command.schemaRecord(schema)
	if command.status != resolutionFound {
		return command.project(cli.ArgumentFormSchema{}, label)
	}
	forms := command.project(command.value.ArgumentForms, label)
	absent := observed(subjectArgumentForm, observationAbsent)
	selected := selectAt(forms, coordinate.index, absent)
	missing := evaluationText("argument-form relationship points to missing detail")
	return relatedRecord(schema.ArgumentForms, selected, missing)
}

func (l ArgumentFormLocator) reference(reference cli.Reference) resolution[cli.ArgumentFormReference] {
	if invalidSubject, invalidDetail := l.invalid(); invalidDetail != nil {
		r := resolution[cli.ArgumentFormReference]{
			status:  resolutionInvalid,
			subject: invalidSubject,
			detail:  invalidDetail,
		}
		return r
	}

	return l.referenceRecord(reference)
}

func (l ArgumentFormLocator) referenceRecord(reference cli.Reference) resolution[cli.ArgumentFormReference] {
	label := l.label()
	if coordinate, byID := l.coordinate.(formByID); byID {
		return declaredRecord(reference.ArgumentForms, coordinate.id, label, subjectArgumentForm)
	}
	coordinate, ok := l.coordinate.(formInCommand)
	if !ok {
		panic("clitest: unexpected argument-form coordinate")
	}
	command := coordinate.command.referenceRecord(reference)
	if command.status != resolutionFound {
		return command.project(cli.ArgumentFormReference{}, label)
	}
	forms := command.project(command.value.ArgumentForms, label)
	absent := observed(subjectArgumentForm, observationAbsent)
	selected := selectAt(forms, coordinate.index, absent)
	missing := evaluationText("argument-form relationship points to missing detail")
	return relatedRecord(reference.ArgumentForms, selected, missing)
}

func (c formInCommand) inspectionID(i cli.Inspection, subject, incomplete evaluationField) resolution[cli.ArgumentFormID] {
	command := c.command.inspectionRecord(i)
	if command.status != resolutionFound {
		return command.project(cli.ArgumentFormID(0), subject)
	}
	forms := command.project(command.value.ArgumentForms, subject)
	absent := observed(subjectArgumentForm, observationAbsent)
	selected := selectAt(forms, c.index, absent)
	if selected.status == resolutionAbsent {
		if !bodyRetained(command.value.ID, i) {
			selected.status = resolutionNotProvable
			selected.detail = incomplete
		}
	}
	return selected
}

func (l ArgumentFormLocator) inspection(i cli.Inspection) resolution[cli.ArgumentFormInspection] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.ArgumentFormInspection]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.inspectionRecord(i)
}

func (l ArgumentFormLocator) inspectionRecord(i cli.Inspection) resolution[cli.ArgumentFormInspection] {
	var r resolution[cli.ArgumentFormInspection]
	label := l.label()
	if coordinate, byID := l.coordinate.(formByID); byID {
		value, ok := i.ArgumentForms[coordinate.id]
		if ok {
			r = resolution[cli.ArgumentFormInspection]{
				status:  resolutionFound,
				value:   value,
				subject: label,
			}
			return r
		}
		if detail := catalogGap(i); detail != nil {
			r = resolution[cli.ArgumentFormInspection]{
				status:  resolutionNotProvable,
				subject: label,
				detail:  detail,
			}
			return r
		}
		detail := observed(subjectArgumentForm, observationAbsent)
		r = resolution[cli.ArgumentFormInspection]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	}
	coordinate, ok := l.coordinate.(formInCommand)
	if !ok {
		panic("clitest: unexpected argument-form coordinate")
	}
	incomplete := evaluationText("argument-form order is incomplete")
	selected := coordinate.inspectionID(i, label, incomplete)
	missing := evaluationText("argument-form relationship points to missing detail")
	return relatedRecord(i.ArgumentForms, selected, missing)
}

func (commandForms) schemaExpectation() {}

func (commandForms) referenceExpectation() {}

func (commandForms) inspectionExpectation() {}

func (e commandForms) evaluateSchema(schema *cli.Schema) evaluationResult {
	command := e.command.schemaRecord(schema)
	if command.status != resolutionFound {
		expected := evaluationText("argument forms exactly")
		return command.failure(expected)
	}
	name := evaluationText("argument forms")
	label := qualifySubject(command.subject, name)
	resolve := func(locator ArgumentFormLocator) resolution[cli.ArgumentFormID] {
		r := locator.schemaRecord(schema)
		return r.identity(r.value.ID)
	}
	return proveRetainedOrder(label, "argument forms", command.value.ArgumentForms, schema.ArgumentForms, e.items, resolve)
}

func (e commandForms) evaluateReference(reference cli.Reference) evaluationResult {
	command := e.command.referenceRecord(reference)
	if command.status != resolutionFound {
		expected := evaluationText("argument forms exactly")
		return command.failure(expected)
	}
	name := evaluationText("argument forms")
	label := qualifySubject(command.subject, name)
	resolve := func(locator ArgumentFormLocator) resolution[cli.ArgumentFormID] {
		r := locator.referenceRecord(reference)
		return r.identity(r.value.ID)
	}
	return proveRetainedOrder(label, "argument forms", command.value.ArgumentForms, reference.ArgumentForms, e.items, resolve)
}

func (e commandForms) evaluateInspection(inspection cli.Inspection) evaluationResult {
	c := e.command.localCollection(inspection, "argument forms")
	if failure, failed := c.failure(); failed {
		return failure
	}
	resolve := func(locator ArgumentFormLocator) resolution[cli.ArgumentFormID] {
		r := locator.inspectionRecord(inspection)
		return r.identity(r.value.ID)
	}
	subject := c.subject()
	return proveRetainedOrder(subject, c.name, c.command.value.ArgumentForms, inspection.ArgumentForms, e.items, resolve)
}

func (e commandForms) invalid() (evaluationResult, bool) {
	return e.command.collectionFailure("argument forms", subjectArgumentForm, e.items)
}

func (formLifecycle) schemaExpectation() {}

func (formLifecycle) referenceExpectation() {}

func (formLifecycle) inspectionExpectation() {}

func (e formLifecycle) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e formLifecycle) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e formLifecycle) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e formLifecycle) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (formReplacement) schemaExpectation() {}

func (formReplacement) referenceExpectation() {}

func (formReplacement) inspectionExpectation() {}

func (e formReplacement) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schemaRecord(schema)
	replacement := r.project(r.value.Replacement, r.subject)
	return schemaReplacement(replacement, e.expected, schema)
}

func (e formReplacement) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.referenceRecord(reference)
	replacement := r.project(r.value.Replacement, r.subject)
	return referenceReplacement(replacement, e.expected, reference)
}

func (e formReplacement) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionRecord(inspection)
	replacement := r.project(r.value.Replacement, r.subject)
	return inspectionReplacement(replacement, e.expected, inspection)
}

func (formReachability) schemaExpectation() {}

func (formReachability) referenceExpectation() {}

func (formReachability) inspectionExpectation() {}

func (e formReachability) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.Reachability, r.subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e formReachability) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.Reachability, r.subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e formReachability) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	value := r.project(r.value.Reachability, r.subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e formReachability) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (formTerms) schemaExpectation() {}

func (formTerms) referenceExpectation() {}

func (formTerms) inspectionExpectation() {}

func (e formTerms) evaluateSchema(schema *cli.Schema) evaluationResult {
	form := e.locator.schemaRecord(schema)
	if form.status != resolutionFound {
		expected := evaluationText("exact terms")
		return form.failure(expected)
	}
	resolve := func(locator ArgumentTermLocator) resolution[cli.ArgumentTermID] {
		r := locator.schema(schema)
		return r.identity(r.value.ID)
	}
	comparison := compareOrder(form.value.Terms, e.expected, resolve)
	expected := evaluationText("exact terms")
	return comparison.compareAs(form.subject, expected, "terms")
}

func (e formTerms) evaluateReference(reference cli.Reference) evaluationResult {
	form := e.locator.referenceRecord(reference)
	if form.status != resolutionFound {
		expected := evaluationText("exact terms")
		return form.failure(expected)
	}
	resolve := func(locator ArgumentTermLocator) resolution[cli.ArgumentTermID] {
		r := locator.reference(reference)
		return r.identity(r.value.ID)
	}
	comparison := compareOrder(form.value.Terms, e.expected, resolve)
	expected := evaluationText("exact terms")
	return comparison.compareAs(form.subject, expected, "terms")
}

func (e formTerms) evaluateInspection(inspection cli.Inspection) evaluationResult {
	form := e.locator.inspectionRecord(inspection)
	if form.status != resolutionFound {
		expected := evaluationText("exact terms")
		return form.failure(expected)
	}
	resolve := func(locator ArgumentTermLocator) resolution[cli.ArgumentTermID] {
		r := locator.inspection(inspection)
		return r.identity(r.value.ID)
	}
	comparison := compareOrder(form.value.Terms, e.expected, resolve)
	expected := evaluationText("exact terms")
	return comparison.compareAs(form.subject, expected, "terms")
}

func (e formTerms) invalid() (evaluationResult, bool) {
	if subject, detail := e.locator.invalid(); detail != nil {
		expected := evaluationText("argument terms exact ordered collection")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	parent := e.locator.label()
	terms := evaluationText("terms")
	witness := qualifySubject(parent, terms)
	expected := evaluationText("argument terms exact ordered collection")
	missing := observed(subjectArgumentTerm, observationInvalidLocator)
	return listFailure(witness, expected, missing, e.expected)
}

func (formOutcome) inspectionExpectation() {}

func (e formOutcome) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	text := fmt.Sprintf("outcome %v", e.outcome)
	expected := evaluationText(text)
	if r.status == resolutionNotProvable {
		subject := evaluationText("argument form")
		return notProvableResult(subject, expected, r.detail)
	}
	if r.status != resolutionFound {
		subject := evaluationText("argument form")
		return disprovedResult(subject, expected, r.detail)
	}
	if r.value.Outcome == e.outcome {
		return provedResult
	}
	subject := evaluationText("argument form")
	seen := fmt.Sprintf("outcome %v", r.value.Outcome)
	actual := evaluationText(seen)
	return disprovedResult(subject, expected, actual)
}

func (formSelected) inspectionExpectation() {}

func (e formSelected) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspection(inspection)
	text := selectionPresenceWord(e.selected)
	expected := evaluationText(text)
	if r.status == resolutionNotProvable {
		subject := evaluationText("argument form")
		return notProvableResult(subject, expected, r.detail)
	}
	if r.status != resolutionFound {
		subject := evaluationText("argument form")
		return disprovedResult(subject, expected, r.detail)
	}
	command, ok := inspection.Commands[r.value.Command]
	if !ok {
		subject := evaluationText("argument form")
		actual := evaluationText("owning command detail is unavailable")
		return notProvableResult(subject, expected, actual)
	}
	found := command.ArgumentFormSelection.Selected == r.value.ID
	outcome := command.ArgumentFormSelection.Outcome
	unresolved := outcome == cli.ArgumentFormSelectionUnknown || outcome == cli.ArgumentFormSelectionNotEvaluated
	if !found && unresolved && inspection.Status != cli.InspectionStatusReady {
		subject := evaluationText("argument form")
		actual := evaluationText("argument-form selection is unresolved")
		return notProvableResult(subject, expected, actual)
	}
	if found == e.selected {
		return provedResult
	}
	subject := evaluationText("argument form")
	seen := fmt.Sprintf("selected form %v", command.ArgumentFormSelection.Selected)
	actual := evaluationText(seen)
	return disprovedResult(subject, expected, actual)
}

type formAvailability struct {
	form      ArgumentFormLocator
	available bool
}

func (formAvailability) referenceExpectation() {}

func (e formAvailability) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.form.referenceRecord(ref)
	actual := r.value.Available
	return r.boolean("available", e.available, actual)
}

func (formAvailability) inspectionExpectation() {}

func (e formAvailability) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.form.inspectionRecord(i)
	actual := r.value.Available
	return r.boolean("available", e.available, actual)
}

func (e formAvailability) invalid() (evaluationResult, bool) {
	requirement := booleanField("available", e.available)
	return coordinateFailure(e.form, requirement)
}

type formVisibility struct {
	form    ArgumentFormLocator
	visible bool
}

func (formVisibility) referenceExpectation() {}

func (e formVisibility) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.form.referenceRecord(ref)
	actual := r.value.Visible
	return r.boolean("visible", e.visible, actual)
}

func (formVisibility) inspectionExpectation() {}

func (e formVisibility) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.form.inspectionRecord(i)
	actual := r.value.Visible
	return r.boolean("visible", e.visible, actual)
}

func (e formVisibility) invalid() (evaluationResult, bool) {
	requirement := booleanField("visible", e.visible)
	return coordinateFailure(e.form, requirement)
}

func (l ArgumentFormLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectArgumentForm, observationInvalidLocator)
	return label, detail
}

func (e formReplacement) invalid() (evaluationResult, bool) {
	subject := e.locator.label()
	requirement := operandRequirement(requirementRequestedReplacement, e.expected)
	missing := observed(subjectArgumentForm, observationInvalidLocator)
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

type formExistence struct {
	locator  ArgumentFormLocator
	expected bool
}

func (formExistence) schemaExpectation() {}

func (formExistence) referenceExpectation() {}

func (formExistence) inspectionExpectation() {}

func (e formExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schemaRecord(schema)
	return r.existence(e.expected)
}

func (e formExistence) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.referenceRecord(reference)
	return r.existence(e.expected)
}

func (e formExistence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionRecord(inspection)
	return r.existence(e.expected)
}

func (e formExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.locator, requirement)
}

func (l ArgumentFormLocator) inspectionID(i cli.Inspection) resolution[cli.ArgumentFormID] {
	subject := l.label()
	if id, exact := l.exactID(); exact {
		r := resolution[cli.ArgumentFormID]{
			status:  resolutionFound,
			subject: subject,
			value:   id,
		}
		return r
	}
	c, scoped := l.coordinate.(formInCommand)
	if !scoped {
		panic("clitest: invalid admitted argument-form coordinate")
	}
	incomplete := evaluationText("argument-form collection is not closed")
	return c.inspectionID(i, subject, incomplete)
}

func (l ArgumentFormLocator) exactID() (cli.ArgumentFormID, bool) {
	c, ok := l.coordinate.(formByID)
	return c.id, ok
}

type formOrigin struct {
	form   ArgumentFormLocator
	origin cli.DeclarationOrigin
}

func (formOrigin) schemaExpectation()     {}
func (formOrigin) referenceExpectation()  {}
func (formOrigin) inspectionExpectation() {}

func (formOrigin) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e formOrigin) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.form.schema(s)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

func (e formOrigin) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.form.reference(ref)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

func (e formOrigin) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.form.inspection(i)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

type formRelease struct {
	form    ArgumentFormLocator
	release cli.ReleaseLifecycle
}

func (formRelease) schemaExpectation()     {}
func (formRelease) referenceExpectation()  {}
func (formRelease) inspectionExpectation() {}

func (formRelease) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e formRelease) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.form.schema(s)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

func (e formRelease) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.form.reference(ref)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

func (e formRelease) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.form.inspection(i)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

type formNoReplacement struct {
	form ArgumentFormLocator
}

func (formNoReplacement) schemaExpectation()     {}
func (formNoReplacement) referenceExpectation()  {}
func (formNoReplacement) inspectionExpectation() {}

func (formNoReplacement) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e formNoReplacement) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.form.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

func (e formNoReplacement) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.form.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

func (e formNoReplacement) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.form.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

type formReplacementPresentation struct {
	form         ArgumentFormLocator
	presentation string
}

func (formReplacementPresentation) schemaExpectation()     {}
func (formReplacementPresentation) referenceExpectation()  {}
func (formReplacementPresentation) inspectionExpectation() {}

func (formReplacementPresentation) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e formReplacementPresentation) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.form.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

func (e formReplacementPresentation) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.form.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

func (e formReplacementPresentation) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.form.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

type formMigration struct {
	form       ArgumentFormLocator
	deprecated bool
}

func (formMigration) schemaExpectation()     {}
func (formMigration) referenceExpectation()  {}
func (formMigration) inspectionExpectation() {}

func (formMigration) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e formMigration) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.form.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func (e formMigration) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.form.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func (e formMigration) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.form.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}
