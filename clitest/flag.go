package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// FlagLocator identifies one flag declaration for clitest semantic expectation. Its
// zero value is invalid.
type FlagLocator struct {
	_          [0]func()
	coordinate flagCoordinate
}

// FlagByID returns a locator for the flag with the exact public FlagID within the observation
// being evaluated.
func FlagByID(id cli.FlagID) FlagLocator {
	coordinate := flagByID{
		id: id,
	}
	locator := FlagLocator{
		coordinate: coordinate,
	}
	return locator
}

func (FlagLocator) declarationIdentityLocator() {}

func (FlagLocator) diagnosticSubject() {}

func (FlagLocator) noticeSubject() {}

func (FlagLocator) tokenOwner() {}

func (FlagLocator) completionTargetSubject() {}

// Spelling returns a locator for the uniquely resolved spelling text belonging to the located
// flag.
func (l FlagLocator) Spelling(text string) FlagSpellingLocator {
	coordinate := flagSpellingByText{
		flag: l,
		text: text,
	}
	state := FlagSpellingLocator{
		coordinate: coordinate,
	}
	return state
}

// SpellingAt returns a locator for the flag spelling at index in the located flag's authoritative
// public spelling order.
func (l FlagLocator) SpellingAt(index int) FlagSpellingLocator {
	coordinate := flagSpellingByIndex{
		flag:  l,
		index: index,
	}
	state := FlagSpellingLocator{
		coordinate: coordinate,
	}
	return state
}

// Value returns a locator for the public value associated with the located flag.
func (l FlagLocator) Value() ValueLocator {
	state := &valueOfFlag{
		flag: l,
	}
	result := ValueLocator{
		coordinate: state,
	}
	return result
}

// Exists returns an expectation that checks the located flag exists. Positive existence may be
// satisfied by truthful partial output when the subject is present.
func (l FlagLocator) Exists() DeclarationExpectation {
	e := flagExistence{
		flag:     l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located flag does not exist; an incomplete
// observation cannot establish absence.
func (l FlagLocator) DoesNotExist() DeclarationExpectation {
	e := flagExistence{
		flag:     l,
		expected: false,
	}
	return e
}

// Required returns an expectation that checks the located flag is required.
func (l FlagLocator) Required() DeclarationExpectation {
	value := flagRequired{
		flag: l,
	}
	return value
}

// Hidden returns an expectation that checks the located flag is marked hidden by the public
// Commandment observation.
func (l FlagLocator) Hidden() DeclarationExpectation {
	value := flagHidden{
		flag: l,
	}
	return value
}

// Sensitive returns an expectation that checks the located flag is marked sensitive. Expectation failure
// preserves Commandment redaction and does not expose secret material.
func (l FlagLocator) Sensitive() DeclarationExpectation {
	value := flagSensitive{
		flag: l,
	}
	return value
}

// Lifecycle returns an expectation that checks the located flag has the expected effective
// lifecycle state; this is distinct from release-lifecycle metadata.
func (l FlagLocator) Lifecycle(v cli.LifecycleState) DeclarationExpectation {
	value := flagLifecycle{
		flag:     l,
		expected: v,
	}
	return value
}

// ReplacedBy returns an expectation that checks the located flag replacement points to the exact
// declaration identified by v, using public declaration identity rather than presentation text.
func (l FlagLocator) ReplacedBy(v DeclarationIdentityLocator) DeclarationExpectation {
	value := flagReplacement{
		flag:     l,
		expected: v,
	}
	return value
}

// Available returns an expectation that checks the located flag is available in the applicable
// public observation.
func (l FlagLocator) Available() EffectiveDeclarationExpectation {
	e := flagAvailability{
		flag:      l,
		available: true,
	}
	return e
}

// Unavailable returns an expectation that checks the located flag is unavailable in the applicable
// public observation.
func (l FlagLocator) Unavailable() EffectiveDeclarationExpectation {
	e := flagAvailability{
		flag:      l,
		available: false,
	}
	return e
}

// Visible returns an expectation that checks the located flag is visible in the applicable public
// observation.
func (l FlagLocator) Visible() EffectiveDeclarationExpectation {
	e := flagVisibility{
		flag:    l,
		visible: true,
	}
	return e
}

// NotVisible returns an expectation that checks the located flag is not visible in the applicable
// public observation.
func (l FlagLocator) NotVisible() EffectiveDeclarationExpectation {
	e := flagVisibility{
		flag:    l,
		visible: false,
	}
	return e
}

// SpellingsExactly returns an expectation that checks the located flag's flag spellings are
// exactly the supplied locators in authoritative public order. Exactness is not inferred from an
// incomplete observation.
func (l FlagLocator) SpellingsExactly(v ...FlagSpellingLocator) DeclarationExpectation {
	expected := slices.Clone(v)
	value := flagSpellings{
		locator:  l,
		expected: expected,
	}
	return value
}

// Present returns an expectation that checks the located flag is present in the analyzed
// invocation, independently of whether its declaration merely exists.
func (l FlagLocator) Present() InspectionExpectation {
	value := flagPresence{
		flag:     l,
		expected: true,
	}
	return value
}

// Absent returns an expectation that checks the located flag is absent from the analyzed
// invocation; incomplete invocation evidence cannot be treated as fabricated absence.
func (l FlagLocator) Absent() InspectionExpectation {
	value := flagPresence{
		flag:     l,
		expected: false,
	}
	return value
}

// LocaleSelector returns a reusable declaration expectation that checks the public
// locale-selector state exposed by the located flag.
func (l FlagLocator) LocaleSelector() DeclarationExpectation {
	e := flagLocaleSelector{
		flag: l,
	}
	return e
}

// Occurrences returns a reusable declaration expectation that checks the public occurrence
// range exposed by the located flag.
func (l FlagLocator) Occurrences(expected cli.CountRange) DeclarationExpectation {
	e := flagOccurrences{
		flag:  l,
		count: expected,
	}
	return e
}

// ValuesPerOccurrence returns a reusable declaration expectation that checks the public
// values-per-occurrence range exposed by the located flag.
func (l FlagLocator) ValuesPerOccurrence(expected cli.CountRange) DeclarationExpectation {
	e := flagValuesPerOccurrence{
		flag:  l,
		count: expected,
	}
	return e
}

// Placement returns a reusable declaration expectation that checks the public placement exposed
// by the located flag.
func (l FlagLocator) Placement(expected cli.FlagPlacement) DeclarationExpectation {
	e := flagPlacement{
		flag:      l,
		placement: expected,
	}
	return e
}

// ValueName returns a reusable declaration expectation that checks the public value name
// exposed by the located flag.
func (l FlagLocator) ValueName(expected string) DeclarationExpectation {
	e := flagValueName{
		flag: l,
		text: expected,
	}
	return e
}

// Description returns a reusable declaration expectation that checks the public description
// exposed by the located flag.
func (l FlagLocator) Description(expected string) DeclarationExpectation {
	e := flagDescription{
		flag: l,
		text: expected,
	}
	return e
}

// Completion returns a locator that follows the public completion relationship from the located
// flag. The returned locator carries locator coordinates, not observed state.
func (l FlagLocator) Completion() CompletionDeclarationLocator {
	parent := completionOnFlag{
		flag: l,
	}
	locator := CompletionDeclarationLocator{
		parent: parent,
	}
	return locator
}

// Origin returns an expectation that checks the located flag has the framework-established
// DeclarationOrigin expected.
func (l FlagLocator) Origin(expected cli.DeclarationOrigin) DeclarationExpectation {
	e := flagOrigin{
		flag:   l,
		origin: expected,
	}
	return e
}

// ReleaseLifecycle returns an expectation that checks the located flag has the exact public
// release-lifecycle metadata expected.
func (l FlagLocator) ReleaseLifecycle(expected cli.ReleaseLifecycle) DeclarationExpectation {
	e := flagRelease{
		flag:    l,
		release: expected,
	}
	return e
}

// NotReplaced returns an expectation that checks the located flag has no public
// declaration-replacement relationship. Incomplete observation cannot manufacture replacement
// absence.
func (l FlagLocator) NotReplaced() DeclarationExpectation {
	e := flagNoReplacement{
		flag: l,
	}
	return e
}

// ReplacementPresentation returns an expectation that checks the located flag replacement carries
// the expected public presentation text.
func (l FlagLocator) ReplacementPresentation(expected string) DeclarationExpectation {
	e := flagReplacementPresentation{
		flag:         l,
		presentation: expected,
	}
	return e
}

// ReplacementTargetDeprecatedDuringMigration returns an expectation that checks the located flag
// replacement carries the expected migration-deprecation marker.
func (l FlagLocator) ReplacementTargetDeprecatedDuringMigration(expected bool) DeclarationExpectation {
	e := flagMigration{
		flag:       l,
		deprecated: expected,
	}
	return e
}

// Flag returns a locator for the uniquely resolved flag named name under the located command.
func (l CommandLocator) Flag(name string) FlagLocator {
	coordinate := flagByName{
		command: l,
		name:    name,
	}
	locator := FlagLocator{
		coordinate: coordinate,
	}
	return locator
}

// FlagAt returns a locator for the flag at index in the located command's authoritative public
// flag order.
func (l CommandLocator) FlagAt(index int) FlagLocator {
	coordinate := flagByIndex{
		command: l,
		index:   index,
	}
	locator := FlagLocator{
		coordinate: coordinate,
	}
	return locator
}

// FlagsExactly returns an expectation that checks the located command's flags are exactly the
// supplied locators in authoritative public order. Exactness is not inferred from an incomplete
// observation.
func (l CommandLocator) FlagsExactly(values ...FlagLocator) DeclarationExpectation {
	values = slices.Clone(values)
	expectation := commandFlags{
		command: l,
		items:   values,
	}
	return expectation
}

type commandFlags struct {
	command CommandLocator
	items   []FlagLocator
}

// Exact declaration identity cannot coexist with command-relative name or order.
type flagCoordinate interface{ flagCoordinate() }

type (
	flagByID   struct{ id cli.FlagID }
	flagByName struct {
		command CommandLocator
		name    string
	}
	flagByIndex struct {
		command CommandLocator
		index   int
	}
)

func (flagByID) flagCoordinate()    {}
func (flagByName) flagCoordinate()  {}
func (flagByIndex) flagCoordinate() {}

func (l FlagLocator) valid() bool {
	if l.coordinate == nil {
		return false
	}
	switch c := l.coordinate.(type) {
	case flagByID:
		return c.id != 0
	case flagByName:
		return c.command.valid()
	case flagByIndex:
		return c.index >= 0 && c.command.valid()
	default:
		return false
	}
}

func (l FlagLocator) parent() CommandLocator {
	if l.coordinate == nil {
		return CommandLocator{}
	}
	switch coordinate := l.coordinate.(type) {
	case flagByName:
		return coordinate.command
	case flagByIndex:
		return coordinate.command
	default:
		return CommandLocator{}
	}
}

func (l FlagLocator) exactID() (cli.FlagID, bool) {
	c, ok := l.coordinate.(flagByID)
	return c.id, ok
}

type (
	flagRequired  struct{ flag FlagLocator }
	flagHidden    struct{ flag FlagLocator }
	flagSensitive struct{ flag FlagLocator }
	flagLifecycle struct {
		flag     FlagLocator
		expected cli.LifecycleState
	}
)

type flagReplacement struct {
	flag     FlagLocator
	expected DeclarationIdentityLocator
}

type flagPresence struct {
	flag     FlagLocator
	expected bool
}

type flagLocaleSelector struct {
	flag FlagLocator
}

type flagOccurrences struct {
	flag  FlagLocator
	count cli.CountRange
}

type flagValuesPerOccurrence struct {
	flag  FlagLocator
	count cli.CountRange
}

type flagPlacement struct {
	flag      FlagLocator
	placement cli.FlagPlacement
}

type flagValueName struct {
	flag FlagLocator
	text string
}

type flagDescription struct {
	flag FlagLocator
	text string
}

func (l FlagLocator) label() evaluationField {
	if l.coordinate == nil {
		return subjectFlag
	}
	switch coordinate := l.coordinate.(type) {
	case flagByID:
		field := locatorIDField{
			noun:   subjectFlag,
			prefix: "flag id",
			value:  uint64(coordinate.id),
		}
		return field
	case flagByName:
		command := coordinate.command.label()
		name := evaluationText("flag")
		member := subjectNamed(name, coordinate.name)
		return qualifySubject(command, member)
	case flagByIndex:
		command := coordinate.command.label()
		text := fmt.Sprintf("flag %d", coordinate.index)
		name := evaluationText(text)
		return qualifySubject(command, name)
	default:
		return subjectFlag
	}
}

func (l FlagLocator) schema(schema *cli.Schema) resolution[cli.FlagSchema] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.FlagSchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.schemaRecord(schema)
}

func (l FlagLocator) schemaRecord(schema *cli.Schema) resolution[cli.FlagSchema] {
	label := l.label()
	if schema == nil {
		detail := observed(subjectFlag, observationInvalidLocator)
		r := resolution[cli.FlagSchema]{
			subject: label,
			detail:  detail,
		}
		return r
	}
	if coordinate, ok := l.coordinate.(flagByID); ok {
		return declaredRecord(schema.Flags, coordinate.id, label, subjectFlag)
	}
	commandLocator := l.parent()
	command := commandLocator.schemaRecord(schema)
	if command.status != resolutionFound {
		return command.project(cli.FlagSchema{}, label)
	}
	selected := l.selectSchema(command.value.Flags, schema)
	missing := evaluationText("flag relationship points to missing detail")
	return relatedRecord(schema.Flags, selected, missing)
}

func (l FlagLocator) reference(reference cli.Reference) resolution[cli.FlagReference] {
	if invalidSubject, invalidDetail := l.invalid(); invalidDetail != nil {
		r := resolution[cli.FlagReference]{
			status:  resolutionInvalid,
			subject: invalidSubject,
			detail:  invalidDetail,
		}
		return r
	}
	return l.referenceRecord(reference)
}

func (l FlagLocator) referenceRecord(reference cli.Reference) resolution[cli.FlagReference] {
	label := l.label()
	if coordinate, ok := l.coordinate.(flagByID); ok {
		return declaredRecord(reference.Flags, coordinate.id, label, subjectFlag)
	}
	commandLocator := l.parent()
	command := commandLocator.referenceRecord(reference)
	if command.status != resolutionFound {
		return command.project(cli.FlagReference{}, label)
	}
	selected := l.selectReference(command.value.Flags, reference)
	missing := evaluationText("flag relationship points to missing detail")
	return relatedRecord(reference.Flags, selected, missing)
}

func (l FlagLocator) inspection(i cli.Inspection) resolution[cli.FlagInspection] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.FlagInspection]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.inspectionRecord(i)
}

func (l FlagLocator) inspectionRecord(i cli.Inspection) resolution[cli.FlagInspection] {
	var r resolution[cli.FlagInspection]
	label := l.label()
	if coordinate, ok := l.coordinate.(flagByID); ok {
		value, ok := i.Flags[coordinate.id]
		if ok {
			r = resolution[cli.FlagInspection]{
				status:  resolutionFound,
				value:   value,
				subject: label,
			}
			return r
		}
		if detail := catalogGap(i); detail != nil {
			r = resolution[cli.FlagInspection]{
				status:  resolutionNotProvable,
				subject: label,
				detail:  detail,
			}
			return r
		}
		detail := observed(subjectFlag, observationAbsent)
		r = resolution[cli.FlagInspection]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	}
	parent := l.parent()
	command := parent.inspectionRecord(i)
	if command.status != resolutionFound {
		return command.project(cli.FlagInspection{}, label)
	}
	complete := bodyRetained(command.value.ID, i)
	selected := l.selectInspection(command.value.Flags, i, complete)
	missing := evaluationText("flag relationship points to missing detail")
	return relatedRecord(i.Flags, selected, missing)
}

func (l FlagLocator) selectMember(ids []cli.FlagID, gap evaluationField, spellings func(cli.FlagID) ([]cli.FlagSpellingID, bool), lookup func(cli.FlagSpellingID) (string, bool)) resolution[cli.FlagID] {
	subject := l.label()
	switch c := l.coordinate.(type) {
	case flagByIndex:
		return ordinal(ids, c.index, subject, subjectFlag, gap)
	case flagByName:
		var first cli.FlagID
		var count int
		for _, id := range ids {
			members, ok := spellings(id)
			if !ok {
				gap = evaluationText("flag lookup domain is incomplete")
				continue
			}
			for _, member := range members {
				text, ok := lookup(member)
				if !ok {
					gap = evaluationText("flag lookup domain is incomplete")
					continue
				}
				if text != c.name {
					continue
				}
				if count == 0 {
					first = id
				}
				count++
				break
			}
		}
		absent := observed(subjectFlag, observationAbsent)
		ambiguous := cardinalityField{
			name:  flagAmbiguityDetail,
			count: count,
		}
		return retainedMatch(first, count, subject, absent, gap, ambiguous)
	default:
		detail := observed(subjectFlag, observationInvalidLocator)
		r := resolution[cli.FlagID]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
}

func (l FlagLocator) selectSchema(ids []cli.FlagID, s *cli.Schema) resolution[cli.FlagID] {
	spellings := func(id cli.FlagID) ([]cli.FlagSpellingID, bool) {
		flag, ok := s.Flags[id]
		return flag.Spellings, ok
	}
	lookup := func(id cli.FlagSpellingID) (string, bool) {
		spelling, ok := s.FlagSpellings[id]
		return spelling.Spelling.Text, ok
	}
	return l.selectMember(ids, nil, spellings, lookup)
}

func (l FlagLocator) selectReference(ids []cli.FlagID, ref cli.Reference) resolution[cli.FlagID] {
	spellings := func(id cli.FlagID) ([]cli.FlagSpellingID, bool) {
		flag, ok := ref.Flags[id]
		return flag.Spellings, ok
	}
	lookup := func(id cli.FlagSpellingID) (string, bool) {
		spelling, ok := ref.FlagSpellings[id]
		return spelling.Spelling.Text, ok
	}
	return l.selectMember(ids, nil, spellings, lookup)
}

func (l FlagLocator) selectInspection(ids []cli.FlagID, i cli.Inspection, complete bool) resolution[cli.FlagID] {
	spellings := func(id cli.FlagID) ([]cli.FlagSpellingID, bool) {
		flag, ok := i.Flags[id]
		return flag.Spellings, ok
	}
	lookup := func(id cli.FlagSpellingID) (string, bool) {
		spelling, ok := i.FlagSpellings[id]
		return spelling.Spelling.Text, ok
	}
	var gap evaluationField
	if !complete {
		gap = evaluationText("flag lookup domain is incomplete")
	}
	return l.selectMember(ids, gap, spellings, lookup)
}

func (l FlagLocator) schemaID(a *cli.Schema) resolution[cli.FlagID] {
	subject := l.label()
	if a == nil {
		detail := observed(subjectFlag, observationInvalidLocator)
		r := resolution[cli.FlagID]{
			status:  resolutionInvalid,
			subject: subject,
			detail:  detail,
		}
		return r
	}
	if id, exact := l.exactID(); exact {
		r := resolution[cli.FlagID]{
			status:  resolutionFound,
			value:   id,
			subject: subject,
		}
		return r
	}
	r := l.schemaRecord(a)
	return r.project(r.value.ID, subject)
}

func (l FlagLocator) referenceID(a cli.Reference) resolution[cli.FlagID] {
	subject := l.label()
	if id, exact := l.exactID(); exact {
		r := resolution[cli.FlagID]{
			status:  resolutionFound,
			value:   id,
			subject: subject,
		}
		return r
	}
	r := l.referenceRecord(a)
	return r.project(r.value.ID, subject)
}

func (commandFlags) schemaExpectation() {}

func (commandFlags) referenceExpectation() {}

func (commandFlags) inspectionExpectation() {}

func (e commandFlags) evaluateSchema(schema *cli.Schema) evaluationResult {
	command := e.command.schemaRecord(schema)
	if command.status != resolutionFound {
		expected := evaluationText("flags exactly")
		return command.failure(expected)
	}
	flags := evaluationText("flags")
	label := qualifySubject(command.subject, flags)
	resolve := func(locator FlagLocator) resolution[cli.FlagID] {
		r := locator.schemaRecord(schema)
		return r.identity(r.value.ID)
	}
	return proveRetainedOrder(label, "flags", command.value.Flags, schema.Flags, e.items, resolve)
}

func (e commandFlags) evaluateReference(reference cli.Reference) evaluationResult {
	command := e.command.referenceRecord(reference)
	if command.status != resolutionFound {
		expected := evaluationText("flags exactly")
		return command.failure(expected)
	}
	flags := evaluationText("flags")
	label := qualifySubject(command.subject, flags)
	resolve := func(locator FlagLocator) resolution[cli.FlagID] {
		r := locator.referenceRecord(reference)
		return r.identity(r.value.ID)
	}
	return proveRetainedOrder(label, "flags", command.value.Flags, reference.Flags, e.items, resolve)
}

func (e commandFlags) evaluateInspection(inspection cli.Inspection) evaluationResult {
	c := e.command.localCollection(inspection, "flags")
	if failure, failed := c.failure(); failed {
		return failure
	}
	resolve := func(locator FlagLocator) resolution[cli.FlagID] {
		r := locator.inspectionRecord(inspection)
		return r.identity(r.value.ID)
	}
	subject := c.subject()
	return proveRetainedOrder(subject, c.name, c.command.value.Flags, inspection.Flags, e.items, resolve)
}

func (e commandFlags) invalid() (evaluationResult, bool) {
	return e.command.collectionFailure("flags", subjectFlag, e.items)
}

func (flagRequired) schemaExpectation() {}

func (flagRequired) referenceExpectation() {}

func (flagRequired) inspectionExpectation() {}

func (e flagRequired) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.flag.schemaRecord(s)
	if r.status == resolutionFound && r.value.Required {
		return provedResult
	}
	requirement := evaluationText("required")
	if r.status != resolutionFound {
		return r.failure(requirement)
	}
	actual := evaluationBool(false)
	return disprovedResult(r.subject, requirement, actual)
}

func (e flagRequired) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.flag.referenceRecord(ref)
	if r.status == resolutionFound && r.value.Required {
		return provedResult
	}
	requirement := evaluationText("required")
	if r.status != resolutionFound {
		return r.failure(requirement)
	}
	actual := evaluationBool(false)
	return disprovedResult(r.subject, requirement, actual)
}

func (e flagRequired) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.flag.inspectionRecord(i)
	if r.status == resolutionFound && r.value.Required {
		return provedResult
	}
	requirement := evaluationText("required")
	if r.status != resolutionFound {
		return r.failure(requirement)
	}
	actual := evaluationBool(false)
	return disprovedResult(r.subject, requirement, actual)
}

func (e flagRequired) invalid() (evaluationResult, bool) {
	requirement := evaluationText("required")
	return coordinateFailure(e.flag, requirement)
}

func (flagHidden) schemaExpectation() {}

func (flagHidden) referenceExpectation() {}

func (flagHidden) inspectionExpectation() {}

func (e flagHidden) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.flag.schemaRecord(s)
	if r.status == resolutionFound && r.value.Hidden {
		return provedResult
	}
	requirement := evaluationText("hidden")
	if r.status != resolutionFound {
		return r.failure(requirement)
	}
	actual := evaluationBool(false)
	return disprovedResult(r.subject, requirement, actual)
}

func (e flagHidden) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.flag.referenceRecord(ref)
	if r.status == resolutionFound && r.value.Hidden {
		return provedResult
	}
	requirement := evaluationText("hidden")
	if r.status != resolutionFound {
		return r.failure(requirement)
	}
	actual := evaluationBool(false)
	return disprovedResult(r.subject, requirement, actual)
}

func (e flagHidden) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.flag.inspectionRecord(i)
	if r.status == resolutionFound && r.value.Hidden {
		return provedResult
	}
	requirement := evaluationText("hidden")
	if r.status != resolutionFound {
		return r.failure(requirement)
	}
	actual := evaluationBool(false)
	return disprovedResult(r.subject, requirement, actual)
}

func (e flagHidden) invalid() (evaluationResult, bool) {
	requirement := evaluationText("hidden")
	return coordinateFailure(e.flag, requirement)
}

func (flagSensitive) schemaExpectation() {}

func (flagSensitive) referenceExpectation() {}

func (flagSensitive) inspectionExpectation() {}

func (e flagSensitive) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.flag.schemaRecord(s)
	if r.status == resolutionFound && r.value.Sensitive {
		return provedResult
	}
	requirement := requirementSensitive
	if r.status != resolutionFound {
		return r.failure(requirement)
	}
	actual := evaluationBool(false)
	return disprovedResult(r.subject, requirement, actual)
}

func (e flagSensitive) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.flag.referenceRecord(ref)
	if r.status == resolutionFound && r.value.Sensitive {
		return provedResult
	}
	requirement := requirementSensitive
	if r.status != resolutionFound {
		return r.failure(requirement)
	}
	actual := evaluationBool(false)
	return disprovedResult(r.subject, requirement, actual)
}

func (e flagSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.flag.inspectionRecord(i)
	if r.status == resolutionFound && r.value.Sensitive {
		return provedResult
	}
	requirement := requirementSensitive
	if r.status != resolutionFound {
		return r.failure(requirement)
	}
	actual := evaluationBool(false)
	return disprovedResult(r.subject, requirement, actual)
}

func (e flagSensitive) invalid() (evaluationResult, bool) {
	requirement := requirementSensitive
	return coordinateFailure(e.flag, requirement)
}

func (flagLifecycle) schemaExpectation() {}

func (flagLifecycle) referenceExpectation() {}

func (flagLifecycle) inspectionExpectation() {}

func (e flagLifecycle) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.flag.schema(schema)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e flagLifecycle) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.flag.reference(reference)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e flagLifecycle) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.flag.inspection(inspection)
	value := r.project(r.value.LifecycleState, r.subject)
	return compareEnum(value, "lifecycle", e.expected)
}

func (e flagLifecycle) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (flagReplacement) schemaExpectation() {}

func (flagReplacement) referenceExpectation() {}

func (flagReplacement) inspectionExpectation() {}

func (e flagReplacement) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.flag.schemaRecord(schema)
	replacement := r.project(r.value.Replacement, r.subject)
	return schemaReplacement(replacement, e.expected, schema)
}

func (e flagReplacement) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.flag.referenceRecord(reference)
	replacement := r.project(r.value.Replacement, r.subject)
	return referenceReplacement(replacement, e.expected, reference)
}

func (e flagReplacement) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.flag.inspectionRecord(inspection)
	replacement := r.project(r.value.Replacement, r.subject)
	return inspectionReplacement(replacement, e.expected, inspection)
}

func (flagPresence) inspectionExpectation() {}

func (e flagPresence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.flag.inspection(inspection)
	return invocationPresence(r, inspection, e.expected, r.value.Present)
}

func (e flagPresence) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (flagLocaleSelector) schemaExpectation() {}

func (e flagLocaleSelector) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.flag.schema(s)
	expected := evaluationText("locale-selector")
	actual := r.value.LocaleSelector
	return r.boolValue(expected, true, actual)
}

func (flagLocaleSelector) referenceExpectation() {}

func (e flagLocaleSelector) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.flag.reference(ref)
	expected := evaluationText("locale-selector")
	actual := r.value.LocaleSelector
	return r.boolValue(expected, true, actual)
}

func (flagLocaleSelector) inspectionExpectation() {}

func (e flagLocaleSelector) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.flag.inspection(i)
	expected := evaluationText("locale-selector")
	actual := r.value.LocaleSelector
	return r.boolValue(expected, true, actual)
}

func (flagLocaleSelector) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (flagOccurrences) schemaExpectation() {}

func (e flagOccurrences) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.flag.schema(s)
	name := evaluationText("occurrences")
	value := r.project(r.value.Occurrences, r.subject)
	return compareRange(value, name, e.count)
}

func (flagOccurrences) referenceExpectation() {}

func (e flagOccurrences) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.flag.reference(ref)
	name := evaluationText("occurrences")
	value := r.project(r.value.Occurrences, r.subject)
	return compareRange(value, name, e.count)
}

func (flagOccurrences) inspectionExpectation() {}

func (e flagOccurrences) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.flag.inspection(i)
	name := evaluationText("occurrences")
	value := r.project(r.value.Occurrences, r.subject)
	return compareRange(value, name, e.count)
}

func (flagOccurrences) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (flagValuesPerOccurrence) schemaExpectation() {}

func (e flagValuesPerOccurrence) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.flag.schema(s)
	name := evaluationText("values-per-occurrence")
	value := r.project(r.value.ValuesPerOccurrence, r.subject)
	return compareRange(value, name, e.count)
}

func (flagValuesPerOccurrence) referenceExpectation() {}

func (e flagValuesPerOccurrence) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.flag.reference(ref)
	name := evaluationText("values-per-occurrence")
	value := r.project(r.value.ValuesPerOccurrence, r.subject)
	return compareRange(value, name, e.count)
}

func (flagValuesPerOccurrence) inspectionExpectation() {}

func (e flagValuesPerOccurrence) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.flag.inspection(i)
	name := evaluationText("values-per-occurrence")
	value := r.project(r.value.ValuesPerOccurrence, r.subject)
	return compareRange(value, name, e.count)
}

func (flagValuesPerOccurrence) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (flagPlacement) schemaExpectation() {}

func (e flagPlacement) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.flag.schema(s)
	name := evaluationText("placement")
	value := r.project(r.value.Placement, r.subject)
	return compareNamed(value, name, e.placement)
}

func (flagPlacement) referenceExpectation() {}

func (e flagPlacement) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.flag.reference(ref)
	name := evaluationText("placement")
	value := r.project(r.value.Placement, r.subject)
	return compareNamed(value, name, e.placement)
}

func (flagPlacement) inspectionExpectation() {}

func (e flagPlacement) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.flag.inspection(i)
	name := evaluationText("placement")
	value := r.project(r.value.Placement, r.subject)
	return compareNamed(value, name, e.placement)
}

func (flagPlacement) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (flagValueName) schemaExpectation() {}

func (e flagValueName) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.flag.schema(s)
	name := evaluationText("value-name")
	value := r.project(r.value.ValueName, r.subject)
	return compareQuoted(value, name, e.text)
}

func (flagValueName) referenceExpectation() {}

func (e flagValueName) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.flag.reference(ref)
	name := evaluationText("value-name")
	value := r.project(r.value.ValueName, r.subject)
	return compareQuoted(value, name, e.text)
}

func (flagValueName) inspectionExpectation() {}

func (e flagValueName) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.flag.inspection(i)
	name := evaluationText("value-name")
	value := r.project(r.value.ValueName, r.subject)
	return compareQuoted(value, name, e.text)
}

func (flagValueName) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (flagDescription) schemaExpectation() {}

func (e flagDescription) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.flag.schema(s)
	name := evaluationText("description")
	value := r.project(r.value.Description, r.subject)
	return compareQuoted(value, name, e.text)
}

func (flagDescription) referenceExpectation() {}

func (e flagDescription) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.flag.reference(ref)
	name := evaluationText("description")
	value := r.project(r.value.Description, r.subject)
	return compareQuoted(value, name, e.text)
}

func (flagDescription) inspectionExpectation() {}

func (e flagDescription) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.flag.inspection(i)
	name := evaluationText("description")
	value := r.project(r.value.Description, r.subject)
	return compareQuoted(value, name, e.text)
}

func (flagDescription) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (helpFlagExistence) helpPresentationExpectation() {}

func (e helpFlagExistence) evaluateHelp(page cli.HelpPage) evaluationResult {
	r := e.locator.resolve(page)
	return helpExistence(r, e.exists)
}

type flagAvailability struct {
	flag      FlagLocator
	available bool
}

func (flagAvailability) referenceExpectation() {}

func (e flagAvailability) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.flag.referenceRecord(ref)
	actual := r.value.Available
	return r.boolean("available", e.available, actual)
}

func (flagAvailability) inspectionExpectation() {}

func (e flagAvailability) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.flag.inspectionRecord(i)
	actual := r.value.Available
	return r.boolean("available", e.available, actual)
}

func (e flagAvailability) invalid() (evaluationResult, bool) {
	requirement := booleanField("available", e.available)
	return coordinateFailure(e.flag, requirement)
}

type flagVisibility struct {
	flag    FlagLocator
	visible bool
}

func (flagVisibility) referenceExpectation() {}

func (e flagVisibility) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.flag.referenceRecord(ref)
	actual := r.value.Visible
	return r.boolean("visible", e.visible, actual)
}

func (flagVisibility) inspectionExpectation() {}

func (e flagVisibility) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.flag.inspectionRecord(i)
	actual := r.value.Visible
	return r.boolean("visible", e.visible, actual)
}

func (e flagVisibility) invalid() (evaluationResult, bool) {
	requirement := booleanField("visible", e.visible)
	return coordinateFailure(e.flag, requirement)
}

func (l FlagLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectFlag, observationInvalidLocator)
	return label, detail
}

func (e flagReplacement) invalid() (evaluationResult, bool) {
	subject := e.flag.label()
	requirement := operandRequirement(requirementRequestedReplacement, e.expected)
	missing := observed(subjectFlag, observationInvalidLocator)
	if outcome, invalid := operandFailure(subject, requirement, missing, e.flag); invalid {
		return outcome, true
	}
	if !validDeclaration(e.expected) {
		actual := observed(subjectDeclaration, observationLocatorDoesNotIdentify)
		outcome := disprovedResult(subject, requirement, actual)
		return outcome, true
	}
	return evaluationResult{}, false
}

type flagExistence struct {
	flag     FlagLocator
	expected bool
}

func (flagExistence) schemaExpectation() {}

func (flagExistence) referenceExpectation() {}

func (flagExistence) inspectionExpectation() {}

func (e flagExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.flag.schemaRecord(schema)
	return r.existence(e.expected)
}

func (e flagExistence) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.flag.referenceRecord(reference)
	return r.existence(e.expected)
}

func (e flagExistence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.flag.inspectionRecord(inspection)
	return r.existence(e.expected)
}

func (e flagExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.flag, requirement)
}

type flagOrigin struct {
	flag   FlagLocator
	origin cli.DeclarationOrigin
}

func (flagOrigin) schemaExpectation()     {}
func (flagOrigin) referenceExpectation()  {}
func (flagOrigin) inspectionExpectation() {}

func (flagOrigin) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e flagOrigin) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.flag.schema(s)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

func (e flagOrigin) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.flag.reference(ref)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

func (e flagOrigin) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.flag.inspection(i)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.origin)
}

type flagRelease struct {
	flag    FlagLocator
	release cli.ReleaseLifecycle
}

func (flagRelease) schemaExpectation()     {}
func (flagRelease) referenceExpectation()  {}
func (flagRelease) inspectionExpectation() {}

func (flagRelease) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e flagRelease) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.flag.schema(s)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

func (e flagRelease) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.flag.reference(ref)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

func (e flagRelease) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.flag.inspection(i)
	value := r.project(r.value.Release, r.subject)
	return compareLifecycle(value, e.release)
}

type flagNoReplacement struct {
	flag FlagLocator
}

func (flagNoReplacement) schemaExpectation()     {}
func (flagNoReplacement) referenceExpectation()  {}
func (flagNoReplacement) inspectionExpectation() {}

func (flagNoReplacement) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e flagNoReplacement) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.flag.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

func (e flagNoReplacement) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.flag.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

func (e flagNoReplacement) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.flag.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return noReplacement(value)
}

type flagReplacementPresentation struct {
	flag         FlagLocator
	presentation string
}

func (flagReplacementPresentation) schemaExpectation()     {}
func (flagReplacementPresentation) referenceExpectation()  {}
func (flagReplacementPresentation) inspectionExpectation() {}

func (flagReplacementPresentation) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e flagReplacementPresentation) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.flag.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

func (e flagReplacementPresentation) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.flag.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

func (e flagReplacementPresentation) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.flag.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return compareReplacementPresentation(value, e.presentation)
}

type flagMigration struct {
	flag       FlagLocator
	deprecated bool
}

func (flagMigration) schemaExpectation()     {}
func (flagMigration) referenceExpectation()  {}
func (flagMigration) inspectionExpectation() {}

func (flagMigration) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e flagMigration) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.flag.schema(s)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func (e flagMigration) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.flag.reference(ref)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

func (e flagMigration) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.flag.inspection(i)
	value := r.project(r.value.Replacement, r.subject)
	return compareMigration(value, e.deprecated)
}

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
