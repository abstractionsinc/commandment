package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// GrammarProfileLocator identifies one grammar profile for clitest semantic
// expectation. Its zero value is invalid.
type GrammarProfileLocator struct {
	_          [0]func()
	coordinate grammarProfileCoordinate
}

// GrammarProfileByID returns a locator for the grammar profile with the exact public
// GrammarProfileID within the observation being evaluated.
func GrammarProfileByID(id cli.GrammarProfileID) GrammarProfileLocator {
	coordinate := grammarProfileByID{
		id: id,
	}
	state := GrammarProfileLocator{
		coordinate: coordinate,
	}
	return state
}

// GrammarProfile returns a locator for the uniquely resolved grammar profile whose public value is
// value under the located command.
func (l CommandLocator) GrammarProfile(value string) GrammarProfileLocator {
	coordinate := grammarProfileByValue{
		command: l,
		value:   value,
	}
	state := GrammarProfileLocator{
		coordinate: coordinate,
	}
	return state
}

// GrammarProfileAt returns a locator for the grammar profile at index in the located command's
// authoritative public profile order.
func (l CommandLocator) GrammarProfileAt(index int) GrammarProfileLocator {
	coordinate := grammarProfileByIndex{
		command: l,
		index:   index,
	}
	state := GrammarProfileLocator{
		coordinate: coordinate,
	}
	return state
}

// GrammarProfilesExactly returns a static declaration expectation that checks the command's
// complete grammar-profile sequence by public profile identity and authoritative order.
func (l CommandLocator) GrammarProfilesExactly(expected ...GrammarProfileLocator) StaticDeclarationExpectation {
	profiles := slices.Clone(expected)
	expectation := commandProfiles{
		command:  l,
		profiles: profiles,
	}
	return expectation
}

// Exists returns an expectation that checks the located grammar profile exists. Positive existence
// may be satisfied by truthful partial output when the subject is present.
func (l GrammarProfileLocator) Exists() StaticDeclarationExpectation {
	e := grammarProfileExistence{
		locator:  l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located grammar profile does not exist; an
// incomplete observation cannot establish absence.
func (l GrammarProfileLocator) DoesNotExist() StaticDeclarationExpectation {
	e := grammarProfileExistence{
		locator:  l,
		expected: false,
	}
	return e
}

// Reachability returns an expectation that checks the located grammar profile has the expected
// public reachability state.
func (l GrammarProfileLocator) Reachability(v cli.Reachability) StaticDeclarationExpectation {
	value := grammarProfileReachability{
		locator:  l,
		expected: v,
	}
	return value
}

// Origin returns an expectation that checks the located grammar profile has the
// framework-established DeclarationOrigin expected.
func (l GrammarProfileLocator) Origin(expected cli.DeclarationOrigin) StaticDeclarationExpectation {
	value := grammarProfileOrigin{
		locator:  l,
		expected: expected,
	}
	return value
}

// Exact ID, command-relative profile value and order are exclusive coordinates.
type grammarProfileCoordinate interface{ grammarProfileCoordinate() }

type (
	grammarProfileByID    struct{ id cli.GrammarProfileID }
	grammarProfileByValue struct {
		command CommandLocator
		value   string
	}
	grammarProfileByIndex struct {
		command CommandLocator
		index   int
	}
)

func (grammarProfileByID) grammarProfileCoordinate()    {}
func (grammarProfileByValue) grammarProfileCoordinate() {}
func (grammarProfileByIndex) grammarProfileCoordinate() {}

func (l GrammarProfileLocator) parent() CommandLocator {
	if l.coordinate == nil {
		return CommandLocator{}
	}
	switch coordinate := l.coordinate.(type) {
	case grammarProfileByValue:
		return coordinate.command
	case grammarProfileByIndex:
		return coordinate.command
	default:
		return CommandLocator{}
	}
}

type formGrammarProfile struct {
	form    ArgumentFormLocator
	profile GrammarProfileLocator
}

type commandDefaultGrammarProfile struct {
	command CommandLocator
	profile GrammarProfileLocator
}

type commandProfiles struct {
	command  CommandLocator
	profiles []GrammarProfileLocator
}

type grammarProfileReachability struct {
	locator  GrammarProfileLocator
	expected cli.Reachability
}

type grammarProfileOrigin struct {
	locator  GrammarProfileLocator
	expected cli.DeclarationOrigin
}

func (l GrammarProfileLocator) label() evaluationField {
	if l.coordinate == nil {
		return subjectGrammarProfile
	}
	switch coordinate := l.coordinate.(type) {
	case grammarProfileByID:
		field := locatorIDField{
			noun:   subjectGrammarProfile,
			prefix: "grammar profile id",
			value:  uint64(coordinate.id),
		}
		return field
	case grammarProfileByValue:
		command := coordinate.command.label()
		name := evaluationText("grammar profile")
		member := subjectNamed(name, coordinate.value)
		return qualifySubject(command, member)
	case grammarProfileByIndex:
		command := coordinate.command.label()
		text := fmt.Sprintf("grammar profile %d", coordinate.index)
		name := evaluationText(text)
		return qualifySubject(command, name)
	default:
		return subjectGrammarProfile
	}
}

// Relationship requirements retain relative coordinates without exposing raw identities.
func (l GrammarProfileLocator) safeLabel() evaluationField {
	if l.coordinate != nil {
		if _, direct := l.coordinate.(grammarProfileByID); direct {
			return subjectGrammarProfile
		}
	}
	return l.label()
}

func (l GrammarProfileLocator) schema(schema *cli.Schema) resolution[cli.GrammarProfile] {
	label := l.label()
	if schema == nil {
		detail := observed(subjectGrammarProfile, observationInvalidLocator)
		r := resolution[cli.GrammarProfile]{
			subject: label,
			detail:  detail,
		}
		return r
	}
	if coordinate, ok := l.coordinate.(grammarProfileByID); ok {
		for _, command := range schema.Commands {
			if command.Profiles == nil {
				continue
			}
			if profile, ok := command.Profiles.Profiles[coordinate.id]; ok {
				r := resolution[cli.GrammarProfile]{
					status:  resolutionFound,
					value:   profile,
					subject: label,
				}
				return r
			}
		}
		detail := observed(subjectGrammarProfile, observationAbsent)
		r := resolution[cli.GrammarProfile]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	}
	commandLocator := l.parent()
	command := commandLocator.schemaRecord(schema)
	if command.status != resolutionFound {
		return command.project(cli.GrammarProfile{}, label)
	}
	return l.resolveSet(command.value.Profiles, label)
}

func (l GrammarProfileLocator) reference(reference cli.Reference) resolution[cli.GrammarProfile] {
	label := l.label()
	if coordinate, ok := l.coordinate.(grammarProfileByID); ok {
		for _, command := range reference.Commands {
			if command.Profiles == nil {
				continue
			}
			if profile, ok := command.Profiles.Profiles[coordinate.id]; ok {
				r := resolution[cli.GrammarProfile]{
					status:  resolutionFound,
					value:   profile,
					subject: label,
				}
				return r
			}
		}
		detail := observed(subjectGrammarProfile, observationAbsent)
		r := resolution[cli.GrammarProfile]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	}
	commandLocator := l.parent()
	command := commandLocator.referenceRecord(reference)
	if command.status != resolutionFound {
		return command.project(cli.GrammarProfile{}, label)
	}
	return l.resolveSet(command.value.Profiles, label)
}

func (l GrammarProfileLocator) resolveSet(set *cli.GrammarProfileSet, label evaluationField) resolution[cli.GrammarProfile] {
	var r resolution[cli.GrammarProfile]
	if set == nil {
		detail := observed(subjectGrammarProfileSet, observationAbsent)
		r = resolution[cli.GrammarProfile]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	}
	var id cli.GrammarProfileID
	switch coordinate := l.coordinate.(type) {
	case grammarProfileByIndex:
		if coordinate.index >= len(set.Cases) {
			detail := observed(subjectGrammarProfile, observationAbsent)
			r = resolution[cli.GrammarProfile]{
				status:  resolutionAbsent,
				subject: label,
				detail:  detail,
			}
			return r
		}
		id = set.Cases[coordinate.index]
	case grammarProfileByValue:
		var count int
		var matchedID cli.GrammarProfileID
		for candidate, profile := range set.Profiles {
			if profile.Value == coordinate.value {
				count++
				matchedID = candidate
			}
		}
		if count == 0 {
			detail := observed(subjectGrammarProfile, observationAbsent)
			r = resolution[cli.GrammarProfile]{
				status:  resolutionAbsent,
				subject: label,
				detail:  detail,
			}
			return r
		}
		if count > 1 {
			detail := cardinalityField{
				name:  "matches profile-value IDs",
				count: count,
			}
			r = resolution[cli.GrammarProfile]{
				status:  resolutionAmbiguous,
				subject: label,
				detail:  detail,
			}
			return r
		}
		id = matchedID
	default:
		detail := observed(subjectGrammarProfile, observationInvalidLocator)
		r = resolution[cli.GrammarProfile]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
	profile, ok := set.Profiles[id]
	if !ok {
		r = resolution[cli.GrammarProfile]{
			status:  resolutionNotProvable,
			subject: label,
			detail:  evaluationText("grammar-profile order points to missing detail"),
		}
		return r
	}
	r = resolution[cli.GrammarProfile]{
		status:  resolutionFound,
		value:   profile,
		subject: label,
	}
	return r
}

// inspectionID resolves one
// grammar-profile locator against Inspection. Inspection exposes exact profile identity only; a
// command-relative coordinate is not provable here, and ID zero never identifies a profile.
func (l GrammarProfileLocator) inspectionID() resolution[cli.GrammarProfileID] {
	label := l.label()
	if coordinate, ok := l.coordinate.(grammarProfileByID); ok {
		r := resolution[cli.GrammarProfileID]{
			status:  resolutionFound,
			subject: label,
			value:   coordinate.id,
		}
		return r
	}
	r := resolution[cli.GrammarProfileID]{
		status:  resolutionNotProvable,
		subject: label,
		detail:  evaluationText("inspection does not expose the grammar-profile lookup domain"),
	}
	return r
}

func (l GrammarProfileLocator) schemaID(a *cli.Schema) resolution[cli.GrammarProfileID] {
	subject := l.safeLabel()
	if id, exact := l.exactID(); exact {
		r := resolution[cli.GrammarProfileID]{
			status:  resolutionFound,
			value:   id,
			subject: subject,
		}
		return r
	}
	r := l.schema(a)
	return r.project(r.value.ID, subject)
}

func (l GrammarProfileLocator) referenceID(a cli.Reference) resolution[cli.GrammarProfileID] {
	subject := l.safeLabel()
	if id, exact := l.exactID(); exact {
		r := resolution[cli.GrammarProfileID]{
			status:  resolutionFound,
			value:   id,
			subject: subject,
		}
		return r
	}
	r := l.reference(a)
	return r.project(r.value.ID, subject)
}

func (formGrammarProfile) schemaExpectation() {}

func (formGrammarProfile) referenceExpectation() {}

func (e formGrammarProfile) evaluateSchema(schema *cli.Schema) evaluationResult {
	form := e.form.schemaRecord(schema)
	if form.status != resolutionFound {
		requirement := evaluationText("grammar profile")
		return form.failure(requirement)
	}
	profile := e.profile.schemaID(schema)
	name := evaluationText("grammar profile")
	value := e.profile.safeLabel()
	expected := property(name, value)
	if profile.status != resolutionFound {
		profile.subject = form.subject
		return profile.failure(expected)
	}
	if form.value.Profile == profile.value {
		return provedResult
	}
	actual := evaluationText("grammar profile has different identity")
	return disprovedResult(form.subject, expected, actual)
}

func (e formGrammarProfile) evaluateReference(reference cli.Reference) evaluationResult {
	form := e.form.referenceRecord(reference)
	if form.status != resolutionFound {
		requirement := evaluationText("grammar profile")
		return form.failure(requirement)
	}
	profile := e.profile.referenceID(reference)
	name := evaluationText("grammar profile")
	value := e.profile.safeLabel()
	expected := property(name, value)
	if profile.status != resolutionFound {
		profile.subject = form.subject
		return profile.failure(expected)
	}
	if form.value.Profile == profile.value {
		return provedResult
	}
	actual := evaluationText("grammar profile has different identity")
	return disprovedResult(form.subject, expected, actual)
}

func (e formGrammarProfile) invalid() (evaluationResult, bool) {
	if subject, detail := e.form.invalid(); detail != nil {
		expected := evaluationText("grammar profile")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	if subject, detail := e.profile.invalid(); detail != nil {
		expected := evaluationText("grammar profile")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (commandProfiles) schemaExpectation() {}

func (commandProfiles) referenceExpectation() {}

func (e commandProfiles) evaluateSchema(schema *cli.Schema) evaluationResult {
	command := e.command.schemaRecord(schema)
	if command.status != resolutionFound {
		expected := evaluationText("grammar profiles")
		return command.failure(expected)
	}
	resolve := func(profile GrammarProfileLocator) resolution[cli.GrammarProfileID] {
		return profile.schemaID(schema)
	}
	return compareGrammarProfiles(command.subject, command.value.Profiles, e.profiles, resolve)
}

func (e commandProfiles) evaluateReference(reference cli.Reference) evaluationResult {
	command := e.command.referenceRecord(reference)
	if command.status != resolutionFound {
		expected := evaluationText("grammar profiles")
		return command.failure(expected)
	}
	resolve := func(profile GrammarProfileLocator) resolution[cli.GrammarProfileID] {
		return profile.referenceID(reference)
	}
	return compareGrammarProfiles(command.subject, command.value.Profiles, e.profiles, resolve)
}

func (e commandProfiles) invalid() (evaluationResult, bool) {
	if subject, detail := e.command.invalid(); detail != nil {
		expected := evaluationText("grammar profiles exact ordered collection")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	witness := evaluationText("grammar profiles")
	expected := evaluationText("grammar profiles exact ordered collection")
	missing := observed(subjectGrammarProfile, observationInvalidLocator)
	return listFailure(witness, expected, missing, e.profiles)
}

func compareGrammarProfiles(subject evaluationField, set *cli.GrammarProfileSet, profiles []GrammarProfileLocator, resolve func(GrammarProfileLocator) resolution[cli.GrammarProfileID]) evaluationResult {
	var actual []cli.GrammarProfileID
	if set != nil {
		actual = set.Cases
	}

	comparison := compareOrder(actual, profiles, resolve)
	if comparison.unresolved == nil && !comparison.matches() {
		return comparison.difference(subject, "grammar profiles different identity sequence")
	}
	return comparison.result(subject, "grammar profiles")
}

func (grammarProfileReachability) schemaExpectation() {}

func (grammarProfileReachability) referenceExpectation() {}

func (e grammarProfileReachability) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	name := evaluationText("reachability")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Reachability, subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e grammarProfileReachability) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	name := evaluationText("reachability")
	subject := qualifySubject(r.subject, name)
	value := r.project(r.value.Reachability, subject)
	return compareEnum(value, "reachability", e.expected)
}

func (e grammarProfileReachability) invalid() (evaluationResult, bool) {
	if subject, detail := e.locator.invalid(); detail != nil {
		expected := evaluationText("grammar profile reachability")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (grammarProfileOrigin) schemaExpectation() {}

func (grammarProfileOrigin) referenceExpectation() {}

func (e grammarProfileOrigin) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.expected)
}

func (e grammarProfileOrigin) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	value := r.project(r.value.Origin, r.subject)
	return compareOrigin(value, e.expected)
}

func (e grammarProfileOrigin) invalid() (evaluationResult, bool) {
	if subject, detail := e.locator.invalid(); detail != nil {
		expected := evaluationText("grammar profile origin")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (grammarProfileSelection) inspectionExpectation() {}

func (e grammarProfileSelection) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspectionID()
	text := selectionPresenceWord(e.selected)
	expected := evaluationText(text)
	if resolved.status == resolutionNotProvable {
		return notProvableResult(resolved.subject, expected, resolved.detail)
	}
	if resolved.status != resolutionFound {
		return disprovedResult(resolved.subject, expected, resolved.detail)
	}
	id := resolved.value
	var found bool
	for _, commandID := range inspection.Selection.Command.Path {
		if command, ok := inspection.Commands[commandID]; ok && command.Profile == id {
			found = true
			break
		}
	}
	if !found {
		lookup := inspectionSelection{
			value: inspection,
		}
		if !lookup.complete() {
			actual := evaluationText("command selection is unresolved")
			return notProvableResult(resolved.subject, expected, actual)
		}
	}
	if found == e.selected {
		return provedResult
	}
	if found {
		seen := fmt.Sprintf("profile %v is in selected command path", id)
		actual := evaluationText(seen)
		return disprovedResult(resolved.subject, expected, actual)
	}
	seen := fmt.Sprintf("profile %v not in selected command path", id)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (l GrammarProfileLocator) invalid() (evaluationField, evaluationField) {
	if l.coordinate == nil {
		detail := observed(subjectGrammarProfile, observationInvalidLocator)
		return subjectGrammarProfile, detail
	}
	switch coordinate := l.coordinate.(type) {
	case grammarProfileByID:
		if coordinate.id == 0 {
			label := l.label()
			detail := observed(subjectGrammarProfile, observationInvalidLocator)
			return label, detail
		}
	case grammarProfileByValue:
		if !coordinate.command.valid() {
			label := l.label()
			detail := observed(subjectGrammarProfile, observationInvalidLocator)
			return label, detail
		}
	case grammarProfileByIndex:
		if coordinate.index < 0 || !coordinate.command.valid() {
			label := l.label()
			detail := observed(subjectGrammarProfile, observationInvalidLocator)
			return label, detail
		}
	default:
		label := l.label()
		detail := observed(subjectGrammarProfile, observationInvalidLocator)
		return label, detail
	}
	return nil, nil
}

func (e commandDefaultGrammarProfile) invalid() (evaluationResult, bool) {
	if subject, detail := e.command.invalid(); detail != nil {
		expected := evaluationText("default grammar profile")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	if subject, detail := e.profile.invalid(); detail != nil {
		expected := evaluationText("default grammar profile")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

type grammarProfileExistence struct {
	locator  GrammarProfileLocator
	expected bool
}

func (grammarProfileExistence) schemaExpectation() {}

func (grammarProfileExistence) referenceExpectation() {}

func (e grammarProfileExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schema(schema)
	return r.existence(e.expected)
}

func (e grammarProfileExistence) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.reference(reference)
	return r.existence(e.expected)
}

func (e grammarProfileExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.locator, requirement)
}

func (l GrammarProfileLocator) exactID() (cli.GrammarProfileID, bool) {
	c, ok := l.coordinate.(grammarProfileByID)
	return c.id, ok
}
