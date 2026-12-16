package clitest

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/abstractionsinc/commandment/cli"
)

// CommandLocator identifies one canonical command for clitest semantic expectation.
// Its zero value is invalid.
type CommandLocator struct {
	_          [0]func()
	coordinate commandCoordinate
}

// InvocationActionLocator identifies one command action for clitest semantic expectation. Its
// zero value is invalid.
type InvocationActionLocator struct {
	_      [0]func()
	action cli.InvocationAction
	valid  bool
}

// RootCommand returns a locator for the application root command.
func RootCommand() CommandLocator {
	state := &commandByPath{}
	locator := CommandLocator{
		coordinate: state,
	}
	return locator
}

// Command returns a locator for the command identified by the exact semantic path.
// Human-coordinate resolution never silently chooses the first ambiguous match.
func Command(path ...string) CommandLocator {
	path = slices.Clone(path)
	state := &commandByPath{
		path: path,
	}
	result := CommandLocator{
		coordinate: state,
	}
	return result
}

// CommandByID returns a locator for the command with the exact public CommandID within the
// observation being evaluated.
func CommandByID(id cli.CommandID) CommandLocator {
	state := &commandByID{
		id: id,
	}
	result := CommandLocator{
		coordinate: state,
	}
	return result
}

// InvocationAction returns a locator for the exact InvocationAction selection subject.
func InvocationAction(action cli.InvocationAction) InvocationActionLocator {
	l := InvocationActionLocator{
		action: action,
		valid:  true,
	}
	return l
}

// CommandsExactly checks the complete authoritative command collection for the
// applicable Schema, Reference, or Inspection observation.
func CommandsExactly(commands ...CommandLocator) DeclarationExpectation {
	commands = slices.Clone(commands)
	value := commandsExactly{
		states: commands,
	}
	return value
}

func (CommandLocator) diagnosticSubject() {}

func (CommandLocator) noticeSubject() {}

func (CommandLocator) tokenOwner() {}

func (CommandLocator) completionTargetSubject() {}

// Command returns a locator for the uniquely resolved child command named name under the located
// command.
func (l CommandLocator) Command(name string) CommandLocator {
	state := &commandByChild{
		parent: l,
		name:   name,
	}
	result := CommandLocator{
		coordinate: state,
	}
	return result
}

// Exists returns an expectation that checks the located command exists. Positive existence may be
// satisfied by truthful partial output when the subject is present.
func (l CommandLocator) Exists() DeclarationExpectation {
	e := commandExistence{
		locator:  l,
		expected: true,
	}
	return e
}

// DoesNotExist returns an expectation that checks the located command does not exist; an
// incomplete observation cannot establish absence.
func (l CommandLocator) DoesNotExist() DeclarationExpectation {
	e := commandExistence{
		locator:  l,
		expected: false,
	}
	return e
}

// Hidden returns an expectation that checks the located command is marked hidden by the public
// Commandment observation.
func (l CommandLocator) Hidden() DeclarationExpectation {
	value := commandHidden{
		locator: l,
	}
	return value
}

// Runnable returns an expectation that checks the located command is declared runnable.
func (l CommandLocator) Runnable() DeclarationExpectation {
	value := commandRunnable{
		locator:  l,
		runnable: true,
	}
	return value
}

// NotRunnable returns an expectation that checks the located command is not declared runnable.
func (l CommandLocator) NotRunnable() DeclarationExpectation {
	value := commandRunnable{
		locator:  l,
		runnable: false,
	}
	return value
}

// Lifecycle returns an expectation that checks the located command has the expected effective
// lifecycle state; this is distinct from release-lifecycle metadata.
func (l CommandLocator) Lifecycle(state cli.LifecycleState) DeclarationExpectation {
	value := commandLifecycle{
		locator:   l,
		lifecycle: state,
	}
	return value
}

// ChildrenExactly returns an expectation that checks the located command's child commands are
// exactly the supplied locators in authoritative public order. Exactness is not inferred from an
// incomplete observation.
func (l CommandLocator) ChildrenExactly(values ...CommandLocator) DeclarationExpectation {
	values = slices.Clone(values)
	expectation := commandChildren{
		command: l,
		items:   values,
	}
	return expectation
}

// SignalPoliciesExactly returns an expectation that checks the located command's signal policies
// are exactly the supplied locators in authoritative public order. Exactness is not inferred from
// an incomplete observation.
func (l CommandLocator) SignalPoliciesExactly(values ...SignalPolicyLocator) DeclarationExpectation {
	states := slices.Clone(values)
	expectation := commandSignalPolicies{
		command: l,
		items:   states,
	}
	return expectation
}

// Available returns an expectation that checks the located command is available in the applicable
// public observation.
func (l CommandLocator) Available() InspectionExpectation {
	value := commandAvailability{
		locator:   l,
		available: true,
	}
	return value
}

// Unavailable returns an expectation that checks the located command is unavailable in the
// applicable public observation.
func (l CommandLocator) Unavailable() InspectionExpectation {
	value := commandAvailability{
		locator:   l,
		available: false,
	}
	return value
}

// Visible returns an expectation that checks the located command is visible in the applicable
// public observation.
func (l CommandLocator) Visible() InspectionExpectation {
	value := commandVisibility{
		locator: l,
		visible: true,
	}
	return value
}

// NotVisible returns an expectation that checks the located command is not visible in the
// applicable public observation.
func (l CommandLocator) NotVisible() InspectionExpectation {
	value := commandVisibility{
		locator: l,
		visible: false,
	}
	return value
}

// NamespaceCompleteness returns an expectation that checks the located command has the expected
// invocation-time CommandNamespaceCompleteness.
func (l CommandLocator) NamespaceCompleteness(state cli.CommandNamespaceCompleteness) InspectionExpectation {
	value := commandNamespace{
		locator:   l,
		namespace: state,
	}
	return value
}

// EffectiveDialect checks the exact effective command dialect exposed by the
// public Schema, Reference, or Inspection observation for this command.
func (l CommandLocator) EffectiveDialect(expected cli.CommandDialect) DeclarationExpectation {
	expected = snapshotCommandDialect(expected)
	value := commandDialect{
		locator:  l,
		expected: expected,
	}
	return value
}

// Origin checks the framework-established declaration origin projected for this
// command. It observes the public artifact; it does not infer origin from names
// or caller-provided metadata.
func (l CommandLocator) Origin(expected cli.DeclarationOrigin) DeclarationExpectation {
	value := commandOrigin{
		locator: l,
		origin:  expected,
	}
	return value
}

// Name returns a reusable declaration expectation that checks the public name exposed by the
// located command.
func (l CommandLocator) Name(expected string) DeclarationExpectation {
	value := commandName{
		locator: l,
		name:    expected,
	}
	return value
}

// ActionEntries returns a locator that follows the public action entries relationship from the
// located command. The returned locator carries locator coordinates, not observed state.
func (l CommandLocator) ActionEntries(action cli.InvocationAction) ActionEntriesLocator {
	entries := ActionEntriesLocator{
		command: l,
		action:  action,
	}
	return entries
}

// ObservedDoesNotExist returns an Inspection expectation that no matching command is present in the returned
// Inspection.Commands snapshot.
// This is observed-snapshot absence and may succeed even when a namespace is incomplete; unlike complete-domain
// nonexistence expectation, it makes no claim about commands omitted from the observation.
func (l CommandLocator) ObservedDoesNotExist() InspectionExpectation {
	expectation := observedCommandAbsent{
		locator: l,
	}
	return expectation
}

// SourceDescription returns a Schema expectation that checks the located
// command's source description.
func (l CommandLocator) SourceDescription(expected cli.Description) SchemaExpectation {
	expectation := commandSourceDescription{
		locator:  l,
		expected: expected,
	}
	return expectation
}

// PresentedDescription returns a Reference and Inspection expectation that
// checks the located command's resolved description.
func (l CommandLocator) PresentedDescription(expected cli.Description) PresentedDeclarationExpectation {
	expectation := commandPresentedDescription{
		locator:  l,
		expected: expected,
	}
	return expectation
}

// SourceExamplesExactly returns a Schema expectation that checks the located
// command's complete ordered source examples.
func (l CommandLocator) SourceExamplesExactly(expected ...cli.Example) SchemaExpectation {
	expected = slices.Clone(expected)
	expectation := commandSourceExamples{
		locator:  l,
		expected: expected,
	}
	return expectation
}

// PresentedExamplesExactly returns a Reference and Inspection expectation that
// checks the located command's complete ordered resolved examples. Exactness is
// not provable from a truncated Inspection.
func (l CommandLocator) PresentedExamplesExactly(expected ...cli.Example) PresentedDeclarationExpectation {
	expected = slices.Clone(expected)
	expectation := commandPresentedExamples{
		locator:  l,
		expected: expected,
	}
	return expectation
}

type commandSourceDescription struct {
	locator  CommandLocator
	expected cli.Description
}

type commandPresentedDescription struct {
	locator  CommandLocator
	expected cli.Description
}

type commandSourceExamples struct {
	locator  CommandLocator
	expected []cli.Example
}

type commandPresentedExamples struct {
	locator  CommandLocator
	expected []cli.Example
}

type commandChildren struct {
	command CommandLocator
	items   []CommandLocator
}

type commandEntries struct {
	command CommandLocator
	items   []CommandEntryLocator
}

type commandValues struct {
	command CommandLocator
	items   []ValueLocator
}

type commandsExactly struct{ states []CommandLocator }

type observedCommandAbsent struct {
	locator CommandLocator
}

type commandCoordinate interface {
	commandCoordinate()
}

type commandByPath struct{ path []string }

func (*commandByPath) commandCoordinate() {}

type commandByID struct{ id cli.CommandID }

func (*commandByID) commandCoordinate() {}

type commandByChild struct {
	parent CommandLocator
	name   string
}

func (*commandByChild) commandCoordinate() {}

type commandDialect struct {
	locator  CommandLocator
	expected cli.CommandDialect
}

type commandHidden struct {
	locator CommandLocator
}

type commandRunnable struct {
	locator  CommandLocator
	runnable bool
}

type commandLifecycle struct {
	locator   CommandLocator
	lifecycle cli.LifecycleState
}

type commandName struct {
	locator CommandLocator
	name    string
}

type commandOrigin struct {
	locator CommandLocator
	origin  cli.DeclarationOrigin
}

type commandAvailability struct {
	locator   CommandLocator
	available bool
}

type commandVisibility struct {
	locator CommandLocator
	visible bool
}

type commandNamespace struct {
	locator   CommandLocator
	namespace cli.CommandNamespaceCompleteness
}

type commandSignalPolicies struct {
	command CommandLocator
	items   []SignalPolicyLocator
}

func (l CommandLocator) label() evaluationField {
	return l.labelAtDepth(0)
}

func (l CommandLocator) relationLabel() evaluationField {
	label := l.label()
	return relationCoordinate(label)
}

func (l CommandLocator) labelAtDepth(depth int) evaluationField {
	if l.coordinate == nil {
		return evaluationText("")
	}
	if depth >= maxLocatorDepth {
		return evaluationText("nested locator")
	}

	switch c := l.coordinate.(type) {
	case *commandByPath:
		if len(c.path) == 0 {
			return evaluationText("root command")
		}
		return commandPathField(c.path)
	case *commandByID:
		return commandIDField(c.id)
	case *commandByChild:
		parent := c.parent.labelAtDepth(depth + 1)
		if emptyEvaluationField(parent) {
			parent = evaluationText("command")
		}
		child := subjectNamed(subjectChildCommand, c.name)
		return qualifySubject(parent, child)
	default:
		return evaluationText("")
	}
}

type commandCollection struct {
	command resolution[cli.CommandInspection]
	name    string
	gap     evaluationField
}

func (l CommandLocator) localCollection(i cli.Inspection, name string) commandCollection {
	r := l.inspectionRecord(i)
	c := commandCollection{
		command: r,
		name:    name,
	}
	if r.status != resolutionFound {
		return c
	}
	if !bodyRetained(r.value.ID, i) {
		c.gap = evaluationText("command is not an effective owner of the collection")
	}
	return c
}

func (l CommandLocator) namespaceCollection(i cli.Inspection, name string) commandCollection {
	c := l.localCollection(i, name)
	if c.command.status != resolutionFound {
		return c
	}
	if c.gap != nil {
		return c
	}
	if c.command.value.NamespaceCompleteness != cli.CommandNamespaceComplete {
		text := fmt.Sprintf("command namespace is %v", c.command.value.NamespaceCompleteness)
		c.gap = evaluationText(text)
	}
	return c
}

func (c commandCollection) subject() evaluationField {
	name := evaluationText(c.name)
	return qualifySubject(c.command.subject, name)
}

func (c commandCollection) failure() (evaluationResult, bool) {
	if c.command.status != resolutionFound {
		requirement := evaluationText(c.name + " exactly")
		result := c.command.failure(requirement)
		return result, true
	}
	if c.gap != nil {
		subject := c.subject()
		result := collectionClosureFailure(subject, c.name, c.gap)
		return result, true
	}
	return evaluationResult{}, false
}

func (l CommandLocator) collectionFailure[C authoredCoordinate](name string, kind semanticSubject, items []C) (evaluationResult, bool) {
	requirement := evaluationText(name + " exact ordered collection")
	if subject, detail := l.invalid(); detail != nil {
		result := disprovedResult(subject, requirement, detail)
		return result, true
	}
	command := l.label()
	collection := evaluationText(name)
	subject := qualifySubject(command, collection)
	missing := observed(kind, observationInvalidLocator)
	return listFailure(subject, requirement, missing, items)
}

func (l CommandLocator) schema(s *cli.Schema) resolution[cli.CommandSchema] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.CommandSchema]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.schemaRecord(s)
}

//nolint:dupl // Schema owns direct typed command resolution; sharing with Reference would require semantic projection callbacks.
func (l CommandLocator) schemaRecord(s *cli.Schema) resolution[cli.CommandSchema] {
	label := l.label()
	if s == nil {
		detail := evaluationText("invalid schema")
		r := resolution[cli.CommandSchema]{
			subject: label,
			detail:  detail,
		}
		return r
	}

	switch c := l.coordinate.(type) {
	case *commandByID:
		command, ok := s.Commands[c.id]
		if ok {
			r := resolution[cli.CommandSchema]{
				status:  resolutionFound,
				value:   command,
				subject: label,
			}
			return r
		}

		detail := observed(subjectCommand, observationAbsent)
		r := resolution[cli.CommandSchema]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	case *commandByPath:
		var first cli.CommandSchema
		var count int
		for _, command := range s.Commands {
			if slices.Equal(command.Path, c.path) {
				if count == 0 {
					first = command
				}
				count++
			}
		}

		absent := observed(subjectCommand, observationAbsent)
		ambiguous := evaluationText("command path is ambiguous")
		return retainedMatch(first, count, label, absent, nil, ambiguous)
	case *commandByChild:
		parent := c.parent.schemaRecord(s)
		if parent.status != resolutionFound {
			return parent.project(cli.CommandSchema{}, label)
		}

		var first cli.CommandSchema
		var count int
		for _, id := range parent.value.Children {
			command, ok := s.Commands[id]
			if ok && command.Name == c.name {
				if count == 0 {
					first = command
				}
				count++
			}
		}

		absent := observed(subjectChildCommand, observationAbsent)
		ambiguous := evaluationText("child command is ambiguous")
		return retainedMatch(first, count, label, absent, nil, ambiguous)
	default:
		panic("clitest: invalid admitted command coordinate")
	}
}

func (l CommandLocator) reference(ref cli.Reference) resolution[cli.CommandReference] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.CommandReference]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.referenceRecord(ref)
}

//nolint:dupl // Reference owns direct typed command resolution; sharing with Schema would require semantic projection callbacks.
func (l CommandLocator) referenceRecord(ref cli.Reference) resolution[cli.CommandReference] {
	label := l.label()
	switch c := l.coordinate.(type) {
	case *commandByID:
		command, ok := ref.Commands[c.id]
		if ok {
			r := resolution[cli.CommandReference]{
				status:  resolutionFound,
				value:   command,
				subject: label,
			}
			return r
		}

		detail := observed(subjectCommand, observationAbsent)
		r := resolution[cli.CommandReference]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	case *commandByPath:
		var first cli.CommandReference
		var count int
		for _, command := range ref.Commands {
			if slices.Equal(command.Path, c.path) {
				if count == 0 {
					first = command
				}
				count++
			}
		}

		absent := observed(subjectCommand, observationAbsent)
		ambiguous := evaluationText("command path is ambiguous")
		return retainedMatch(first, count, label, absent, nil, ambiguous)
	case *commandByChild:
		parent := c.parent.referenceRecord(ref)
		if parent.status != resolutionFound {
			return parent.project(cli.CommandReference{}, label)
		}

		var first cli.CommandReference
		var count int
		for _, id := range parent.value.Children {
			command, ok := ref.Commands[id]
			if ok && command.Name == c.name {
				if count == 0 {
					first = command
				}
				count++
			}
		}

		absent := observed(subjectChildCommand, observationAbsent)
		ambiguous := evaluationText("child command is ambiguous")
		return retainedMatch(first, count, label, absent, nil, ambiguous)
	default:
		panic("clitest: invalid admitted command coordinate")
	}
}

// valid checks intrinsic identity without requiring an artifact.
// Selection on Completion has no command lookup domain, but malformed command
// coordinates remain invalid there.
func (l CommandLocator) valid() bool {
	for {
		switch coordinate := l.coordinate.(type) {
		case *commandByPath:
			return true
		case *commandByID:
			return coordinate.id != 0
		case *commandByChild:
			l = coordinate.parent
		default:
			return false
		}
	}
}

func (l CommandLocator) admittedID(i cli.Inspection) resolution[cli.CommandID] {
	subject := l.label()

	switch c := l.coordinate.(type) {
	case *commandByID:
		r := resolution[cli.CommandID]{
			status:  resolutionFound,
			value:   c.id,
			subject: subject,
		}
		return r
	case *commandByChild:
		if i.Commands == nil {
			detail := evaluationText("this operation exposes command IDs but not the command relationship domain")
			r := resolution[cli.CommandID]{
				status:  resolutionNotProvable,
				subject: subject,
				detail:  detail,
			}
			return r
		}
		parent := c.parent.admittedID(i)
		if parent.status != resolutionFound {
			parent.subject = subject
			return parent
		}
		r := inspectionChild(parent.value, c.name, i)
		r.subject = subject
		return r
	case *commandByPath:
		if i.Commands == nil {
			detail := evaluationText("this operation exposes command IDs but not the command-path lookup domain")
			r := resolution[cli.CommandID]{
				status:  resolutionNotProvable,
				subject: subject,
				detail:  detail,
			}
			return r
		}
		var first cli.CommandID
		var count int
		for id, command := range i.Commands {
			equal := slices.Equal(command.Path, c.path)
			if !equal {
				continue
			}
			if count == 0 {
				first = id
			}
			count++
		}
		if count == 1 {
			r := resolution[cli.CommandID]{
				status:  resolutionFound,
				value:   first,
				subject: subject,
			}
			return r
		}
		if count > 1 {
			detail := cardinalityField{
				name:  "matches command-path IDs",
				count: count,
			}
			r := resolution[cli.CommandID]{
				status:  resolutionAmbiguous,
				subject: subject,
				detail:  detail,
			}
			return r
		}
		r := inspectionPath(c.path, i)
		r.subject = subject
		return r
	default:
		panic("clitest: invalid admitted command coordinate")
	}
}

func inspectionChild(parentID cli.CommandID, name string, inspection cli.Inspection) resolution[cli.CommandID] {
	commands := inspection.Commands
	parent, ok := commands[parentID]
	if !ok {
		detail := evaluationText("parent command details are absent")
		r := resolution[cli.CommandID]{
			status: resolutionNotProvable,
			detail: detail,
		}
		return r
	}

	var first cli.CommandID
	var count int
	var missingDetail bool
	for _, id := range parent.Children {
		command, exists := commands[id]
		if !exists {
			missingDetail = true
			continue
		}
		if command.Name == name {
			if count == 0 {
				first = id
			}
			count++
		}
	}
	if count == 1 {
		r := resolution[cli.CommandID]{
			status: resolutionFound,
			value:  first,
		}
		return r
	}
	if count > 1 {
		field := cardinalityField{
			name:  "matches child-command IDs",
			count: count,
		}
		r := resolution[cli.CommandID]{
			status: resolutionAmbiguous,
			detail: field,
		}
		return r
	}
	if missingDetail {
		detail := evaluationText("child command details needed for name lookup are absent")
		r := resolution[cli.CommandID]{
			status: resolutionNotProvable,
			detail: detail,
		}
		return r
	}
	if bodyRetained(parentID, inspection) && parent.NamespaceCompleteness == cli.CommandNamespaceComplete {
		detail := observed(subjectChildCommand, observationAbsent)
		r := resolution[cli.CommandID]{
			status: resolutionAbsent,
			detail: detail,
		}
		return r
	}
	text := fmt.Sprintf("parent command namespace is %v", parent.NamespaceCompleteness)
	detail := evaluationText(text)
	r := resolution[cli.CommandID]{
		status: resolutionNotProvable,
		detail: detail,
	}
	return r
}

func inspectionPath(path []string, inspection cli.Inspection) resolution[cli.CommandID] {
	commands := inspection.Commands
	var root cli.CommandID
	var roots int
	for id, command := range commands {
		if len(command.Path) == 0 {
			if roots == 0 {
				root = id
			}
			roots++
		}
	}
	if roots == 0 {
		detail := evaluationText("root command is not observable")
		r := resolution[cli.CommandID]{
			status: resolutionNotProvable,
			detail: detail,
		}
		return r
	}
	if roots > 1 {
		field := cardinalityField{
			name:  "matches root-command IDs",
			count: roots,
		}
		r := resolution[cli.CommandID]{
			status: resolutionAmbiguous,
			detail: field,
		}
		return r
	}
	if len(path) == 0 {
		r := resolution[cli.CommandID]{
			status: resolutionFound,
			value:  root,
		}
		return r
	}

	current := root
	prefix := make([]string, 0, len(path))
	for _, segment := range path {
		next := inspectionChild(current, segment, inspection)
		if next.status != resolutionFound {
			return next
		}
		prefix = append(prefix, segment)
		command := commands[next.value]
		if !slices.Equal(command.Path, prefix) {
			detail := evaluationText("command relationship topology contradicts observed command path")
			r := resolution[cli.CommandID]{
				status: resolutionNotProvable,
				detail: detail,
			}
			return r
		}
		current = next.value
	}
	r := resolution[cli.CommandID]{
		status: resolutionFound,
		value:  current,
	}
	return r
}

// Catalog closure covers every retained declaration namespace, not just the
// commands in effective traversal order.
func catalogGap(inspection cli.Inspection) evaluationField {
	root, ok := inspection.Commands[inspection.Selection.Command.Root]
	if !ok {
		return evaluationText("declaration catalog root is not observable")
	}
	if len(root.Path) != 0 {
		return evaluationText("declaration catalog root is not observable")
	}
	if root.Parent != 0 {
		return evaluationText("declaration catalog root is not observable")
	}
	if root.ID == 0 {
		return evaluationText("declaration catalog root is not observable")
	}

	for id, command := range inspection.Commands {
		if id != command.ID {
			return evaluationText("declaration catalog namespace is incomplete")
		}
		if command.NamespaceCompleteness != cli.CommandNamespaceComplete {
			return evaluationText("declaration catalog namespace is incomplete")
		}
	}
	return nil
}

// commandOrderComplete establishes exhaustive effective traversal and detail.
// Supporting command details outside the traversal prevent exactness.
// Diagnostic truncation does not remove records from this catalog.
func commandOrderGap(inspection cli.Inspection) evaluationField {
	if len(inspection.CommandOrder) != len(inspection.Commands) {
		return evaluationText("command order and command details are not exhaustive peers")
	}
	seen := make(map[cli.CommandID]struct{}, len(inspection.CommandOrder))
	var roots int

	for _, id := range inspection.CommandOrder {
		if _, duplicate := seen[id]; duplicate {
			text := fmt.Sprintf("command order contains duplicate command %v", id)
			return evaluationText(text)
		}
		seen[id] = struct{}{}

		command, ok := inspection.Commands[id]
		if !ok {
			text := fmt.Sprintf("command order references missing command details for %v", id)
			return evaluationText(text)
		}
		if command.ID != id {
			text := fmt.Sprintf("command detail identity %v disagrees with command order identity %v", command.ID, id)
			return evaluationText(text)
		}
		if command.NamespaceCompleteness != cli.CommandNamespaceComplete {
			text := fmt.Sprintf("command %v namespace is %v", id, command.NamespaceCompleteness)
			return evaluationText(text)
		}
		if len(command.Path) == 0 {
			roots++
		}
		for _, childID := range command.Children {
			if _, ok := inspection.Commands[childID]; !ok {
				text := fmt.Sprintf("command %v references missing child details for %v", id, childID)
				return evaluationText(text)
			}
		}
	}

	for _, id := range inspection.CommandOrder {
		command := inspection.Commands[id]
		for _, childID := range command.Children {
			if _, ok := seen[childID]; !ok {
				text := fmt.Sprintf("command %v references child %v outside effective command order", id, childID)
				return evaluationText(text)
			}
		}
	}
	if roots != 1 {
		text := fmt.Sprintf("command topology has %d observable roots", roots)
		return evaluationText(text)
	}

	return nil
}

// compareTarget compares the published command identity with its authored target.
func compareTarget(actual, target resolution[cli.CommandID]) evaluationResult {
	requirement := evaluationText("resolvable target command")
	if actual.status != resolutionFound {
		return actual.failure(requirement)
	}
	if target.status != resolutionFound {
		target.subject = actual.subject
		return target.failure(requirement)
	}
	if actual.value == target.value {
		return provedResult
	}
	expected := evaluationText("requested target command")
	detail := evaluationText("entry targets a different command identity")
	return disprovedResult(actual.subject, expected, detail)
}

// A retained body is profile-effective, independently of lifecycle traversal.
// The canonical entry carries the profile of each parent-to-child edge.
func bodyRetained(id cli.CommandID, inspection cli.Inspection) bool {
	for remaining := len(inspection.Commands); remaining > 0; remaining-- {
		command, ok := inspection.Commands[id]
		if !ok {
			return false
		}
		if id == 0 {
			return false
		}
		if command.ID != id {
			return false
		}

		if command.Parent == 0 {
			return id == inspection.Selection.Command.Root && len(command.Path) == 0
		}
		parent, ok := inspection.Commands[command.Parent]
		entry, present := inspection.CommandEntries[command.CanonicalEntry]
		if !ok {
			return false
		}
		if !present {
			return false
		}
		if entry.Parent != parent.ID {
			return false
		}
		if len(entry.TargetPath) == 0 || entry.TargetPath[len(entry.TargetPath)-1] != id {
			return false
		}
		if entry.Profile != 0 && entry.Profile != parent.Profile {
			return false
		}
		id = command.Parent
	}
	return false
}

func (l CommandLocator) resolveObserved(commands map[cli.CommandID]cli.CommandInspection) resolution[cli.CommandInspection] {
	label := l.label()
	r := resolution[cli.CommandInspection]{
		subject: label,
	}
	if l.coordinate == nil {
		r.status = resolutionInvalid
		r.subject = subjectCommand
		r.detail = observed(subjectCommand, observationInvalidLocator)
		return r
	}

	switch state := l.coordinate.(type) {
	case *commandByID:
		if state.id == 0 {
			r.status = resolutionInvalid
			r.detail = observed(subjectCommand, observationInvalidLocator)
			return r
		}
		command, ok := commands[state.id]
		if !ok {
			r.status = resolutionAbsent
			r.detail = observed(subjectCommand, observationAbsent)
			return r
		}
		r.status = resolutionFound
		r.value = command
		return r

	case *commandByPath:
		var first cli.CommandInspection
		var count int
		for _, command := range commands {
			if slices.Equal(command.Path, state.path) {
				if count == 0 {
					first = command
				}
				count++
			}
		}
		absent := observed(subjectCommand, observationAbsent)
		ambiguous := evaluationText("command path is ambiguous")
		return retainedMatch(first, count, label, absent, nil, ambiguous)

	case *commandByChild:
		parent := state.parent.resolveObserved(commands)
		if parent.status != resolutionFound {
			r.status = parent.status
			r.detail = parent.detail
			return r
		}

		var first cli.CommandInspection
		var count int
		for _, id := range parent.value.Children {
			command, ok := commands[id]
			if ok && command.Name == state.name {
				if count == 0 {
					first = command
				}
				count++
			}
		}
		absent := observed(subjectChildCommand, observationAbsent)
		ambiguous := evaluationText("child command is ambiguous")
		return retainedMatch(first, count, label, absent, nil, ambiguous)

	default:
		r.status = resolutionInvalid
		r.detail = observed(subjectCommand, observationInvalidLocator)
		return r
	}
}

func (observedCommandAbsent) inspectionExpectation() {}

func (e observedCommandAbsent) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.resolveObserved(inspection.Commands)
	switch resolved.status {
	case resolutionAbsent:
		return provedResult
	case resolutionFound:
		witness := evaluationText("observed command")
		expected := evaluationText("no observed match")
		actual := evaluationText("matching command is observed")
		return disprovedResult(witness, expected, actual)
	case resolutionAmbiguous:
		witness := evaluationText("observed command")
		expected := evaluationText("no observed match")
		return disprovedResult(witness, expected, resolved.detail)
	default:
		witness := evaluationText("observed command")
		expected := evaluationText("valid command locator")
		return disprovedResult(witness, expected, resolved.detail)
	}
}

func (e observedCommandAbsent) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (l CommandLocator) inspection(i cli.Inspection) resolution[cli.CommandInspection] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.CommandInspection]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.inspectionRecord(i)
}

func (l CommandLocator) inspectionRecord(i cli.Inspection) resolution[cli.CommandInspection] {
	id := l.admittedID(i)
	subject := id.subject

	if id.status != resolutionFound {
		return id.project(cli.CommandInspection{}, subject)
	}

	if command, ok := i.Commands[id.value]; ok {
		r := resolution[cli.CommandInspection]{
			status:  resolutionFound,
			value:   command,
			subject: subject,
		}
		return r
	}

	if gap := catalogGap(i); gap != nil {
		r := resolution[cli.CommandInspection]{
			status:  resolutionNotProvable,
			subject: subject,
			detail:  gap,
		}
		return r
	}

	detail := observed(subjectCommand, observationAbsent)
	r := resolution[cli.CommandInspection]{
		status:  resolutionAbsent,
		subject: subject,
		detail:  detail,
	}
	return r
}

func compareCommandDialect(label evaluationField, expected cli.CommandDialect, actual *cli.CommandDialect) evaluationResult {
	if actual == nil {
		member := evaluationText("effective dialect")
		witness := qualifySubject(label, member)
		requirement := evaluationText("present")
		return disprovedResult(witness, requirement, requirementAbsent)
	}
	member := evaluationText("effective dialect")
	base := qualifySubject(label, member)
	if expected.FlagOrder != actual.FlagOrder {
		name := evaluationText("FlagOrder")
		subject := qualifySubject(base, name)
		want := fmt.Sprint(expected.FlagOrder)
		seen := fmt.Sprint(actual.FlagOrder)
		requirement := evaluationText(want)
		detail := evaluationText(seen)
		return disprovedResult(subject, requirement, detail)
	}
	if expected.ShortFlagClustering != actual.ShortFlagClustering {
		name := evaluationText("ShortFlagClustering")
		subject := qualifySubject(base, name)
		want := fmt.Sprint(expected.ShortFlagClustering)
		seen := fmt.Sprint(actual.ShortFlagClustering)
		requirement := evaluationText(want)
		detail := evaluationText(seen)
		return disprovedResult(subject, requirement, detail)
	}
	if expected.FlagMatching != actual.FlagMatching {
		name := evaluationText("FlagMatching")
		subject := qualifySubject(base, name)
		want := fmt.Sprint(expected.FlagMatching)
		seen := fmt.Sprint(actual.FlagMatching)
		requirement := evaluationText(want)
		detail := evaluationText(seen)
		return disprovedResult(subject, requirement, detail)
	}
	if expected.CommandMatching != actual.CommandMatching {
		name := evaluationText("CommandMatching")
		subject := qualifySubject(base, name)
		want := fmt.Sprint(expected.CommandMatching)
		seen := fmt.Sprint(actual.CommandMatching)
		requirement := evaluationText(want)
		detail := evaluationText(seen)
		return disprovedResult(subject, requirement, detail)
	}
	if expected.FlagNormalization != actual.FlagNormalization {
		name := evaluationText("FlagNormalization")
		subject := qualifySubject(base, name)
		want := fmt.Sprint(expected.FlagNormalization)
		seen := fmt.Sprint(actual.FlagNormalization)
		requirement := evaluationText(want)
		detail := evaluationText(seen)
		return disprovedResult(subject, requirement, detail)
	}
	if expected.CommandNormalization != actual.CommandNormalization {
		name := evaluationText("CommandNormalization")
		subject := qualifySubject(base, name)
		want := fmt.Sprint(expected.CommandNormalization)
		seen := fmt.Sprint(actual.CommandNormalization)
		requirement := evaluationText(want)
		detail := evaluationText(seen)
		return disprovedResult(subject, requirement, detail)
	}
	if expected.DashlessFlags != actual.DashlessFlags {
		name := evaluationText("DashlessFlags")
		subject := qualifySubject(base, name)
		want := fmt.Sprint(expected.DashlessFlags)
		seen := fmt.Sprint(actual.DashlessFlags)
		requirement := evaluationText(want)
		detail := evaluationText(seen)
		return disprovedResult(subject, requirement, detail)
	}
	qualifier := evaluationText("EndOfOptions")
	witness := qualifySubject(base, qualifier)
	if outcome := compareSequence(witness, "end-of-options", expected.EndOfOptions, actual.EndOfOptions); outcome.status != evaluationProved {
		return outcome
	}
	if expected.ResponseFiles != actual.ResponseFiles {
		name := evaluationText("ResponseFiles")
		subject := qualifySubject(base, name)
		want := strconv.FormatBool(expected.ResponseFiles)
		seen := strconv.FormatBool(actual.ResponseFiles)
		requirement := evaluationText(want)
		detail := evaluationText(seen)
		return disprovedResult(subject, requirement, detail)
	}
	return provedResult
}

func (l CommandLocator) pathCoordinate() ([]string, bool) {
	if l.coordinate == nil {
		return nil, false
	}
	switch state := l.coordinate.(type) {
	case *commandByPath:
		path := slices.Clone(state.path)
		return path, true
	case *commandByChild:
		parent, ok := state.parent.pathCoordinate()
		if !ok {
			return nil, false
		}
		path := parent
		path = append(path, state.name)
		return path, true
	default:
		return nil, false
	}
}

func (commandChildren) schemaExpectation() {}

func (commandChildren) referenceExpectation() {}

func (commandChildren) inspectionExpectation() {}

func (e commandChildren) evaluateSchema(schema *cli.Schema) evaluationResult {
	command := e.command.schemaRecord(schema)
	if command.status != resolutionFound {
		expected := evaluationText("children exactly")
		return command.failure(expected)
	}
	children := evaluationText("children")
	label := qualifySubject(command.subject, children)
	resolve := func(locator CommandLocator) resolution[cli.CommandID] {
		r := locator.schemaRecord(schema)
		return r.identity(r.value.ID)
	}
	return proveRetainedOrder(label, "children", command.value.Children, schema.Commands, e.items, resolve)
}

func (e commandChildren) evaluateReference(reference cli.Reference) evaluationResult {
	command := e.command.referenceRecord(reference)
	if command.status != resolutionFound {
		expected := evaluationText("children exactly")
		return command.failure(expected)
	}
	children := evaluationText("children")
	label := qualifySubject(command.subject, children)
	resolve := func(locator CommandLocator) resolution[cli.CommandID] {
		r := locator.referenceRecord(reference)
		return r.identity(r.value.ID)
	}
	return proveRetainedOrder(label, "children", command.value.Children, reference.Commands, e.items, resolve)
}

func (e commandChildren) evaluateInspection(inspection cli.Inspection) evaluationResult {
	c := e.command.namespaceCollection(inspection, "children")
	if failure, failed := c.failure(); failed {
		return failure
	}
	resolve := func(locator CommandLocator) resolution[cli.CommandID] {
		r := locator.inspectionRecord(inspection)
		return r.identity(r.value.ID)
	}
	witness := c.subject()
	return proveRetainedOrder(witness, c.name, c.command.value.Children, inspection.Commands, e.items, resolve)
}

func (e commandChildren) invalid() (evaluationResult, bool) {
	return e.command.collectionFailure("children", subjectCommand, e.items)
}

func (commandEntries) schemaExpectation() {}

func (commandEntries) referenceExpectation() {}

func (commandEntries) inspectionExpectation() {}

func (e commandEntries) evaluateSchema(schema *cli.Schema) evaluationResult {
	command := e.command.schemaRecord(schema)
	if command.status != resolutionFound {
		expected := evaluationText("command entries exactly")
		return command.failure(expected)
	}
	name := evaluationText("command entries")
	label := qualifySubject(command.subject, name)
	resolve := func(locator CommandEntryLocator) resolution[cli.CommandEntryID] {
		r := locator.schemaRecord(schema)
		return r.identity(r.value.ID)
	}
	return proveRetainedOrder(label, "command entries", command.value.CommandEntries, schema.CommandEntries, e.items, resolve)
}

func (e commandEntries) evaluateReference(reference cli.Reference) evaluationResult {
	command := e.command.referenceRecord(reference)
	if command.status != resolutionFound {
		expected := evaluationText("command entries exactly")
		return command.failure(expected)
	}
	name := evaluationText("command entries")
	label := qualifySubject(command.subject, name)
	resolve := func(locator CommandEntryLocator) resolution[cli.CommandEntryID] {
		r := locator.referenceRecord(reference)
		return r.identity(r.value.ID)
	}
	return proveRetainedOrder(label, "command entries", command.value.CommandEntries, reference.CommandEntries, e.items, resolve)
}

func (e commandEntries) evaluateInspection(inspection cli.Inspection) evaluationResult {
	c := e.command.localCollection(inspection, "command entries")
	if failure, failed := c.failure(); failed {
		return failure
	}
	resolve := func(locator CommandEntryLocator) resolution[cli.CommandEntryID] {
		r := locator.inspectionRecord(inspection)
		return r.identity(r.value.ID)
	}
	witness := c.subject()
	return proveRetainedOrder(witness, c.name, c.command.value.CommandEntries, inspection.CommandEntries, e.items, resolve)
}

func (e commandEntries) invalid() (evaluationResult, bool) {
	return e.command.collectionFailure("command entries", subjectCommandEntry, e.items)
}

func (commandValues) schemaExpectation() {}

func (commandValues) referenceExpectation() {}

func (commandValues) inspectionExpectation() {}

func (e commandValues) evaluateSchema(schema *cli.Schema) evaluationResult {
	command := e.command.schemaRecord(schema)
	if command.status != resolutionFound {
		expected := evaluationText("values exactly")
		return command.failure(expected)
	}
	name := evaluationText("values")
	label := qualifySubject(command.subject, name)
	resolve := func(locator ValueLocator) resolution[cli.ValueID] {
		r := locator.schemaRecord(schema)
		r.subject = locator.label()
		return r.identity(r.value.ID)
	}
	return proveRetainedOrder(label, "values", command.value.Values, schema.Values, e.items, resolve)
}

func (e commandValues) evaluateReference(reference cli.Reference) evaluationResult {
	command := e.command.referenceRecord(reference)
	if command.status != resolutionFound {
		expected := evaluationText("values exactly")
		return command.failure(expected)
	}
	name := evaluationText("values")
	label := qualifySubject(command.subject, name)
	resolve := func(locator ValueLocator) resolution[cli.ValueID] {
		r := locator.referenceRecord(reference)
		r.subject = locator.label()
		return r.identity(r.value.ID)
	}
	return proveRetainedOrder(label, "values", command.value.Values, reference.Values, e.items, resolve)
}

func (e commandValues) evaluateInspection(inspection cli.Inspection) evaluationResult {
	c := e.command.localCollection(inspection, "values")
	if failure, failed := c.failure(); failed {
		return failure
	}
	resolve := func(locator ValueLocator) resolution[cli.ValueID] {
		r := locator.inspectionRecord(inspection)
		return r.identity(r.value.ID)
	}
	witness := c.subject()
	return proveRetainedOrder(witness, c.name, c.command.value.Values, inspection.Values, e.items, resolve)
}

func (e commandValues) invalid() (evaluationResult, bool) {
	return e.command.collectionFailure("values", subjectValue, e.items)
}

func (commandsExactly) schemaExpectation() {}

func (commandsExactly) referenceExpectation() {}

func (commandsExactly) inspectionExpectation() {}

func (e commandsExactly) evaluateSchema(schema *cli.Schema) evaluationResult {
	label := evaluationText("commands")
	for _, id := range schema.CommandOrder {
		if _, ok := schema.Commands[id]; !ok {
			text := fmt.Sprintf("command order references missing command %v", id)
			detail := evaluationText(text)
			return collectionClosureFailure(label, "commands", detail)
		}
	}
	resolve := func(locator CommandLocator) resolution[cli.CommandID] {
		r := locator.schemaRecord(schema)
		return r.identity(r.value.ID)
	}
	comparison := compareOrder(schema.CommandOrder, e.states, resolve)
	return comparison.result(label, "commands")
}

func (e commandsExactly) evaluateReference(reference cli.Reference) evaluationResult {
	label := evaluationText("commands")
	for _, id := range reference.CommandOrder {
		if _, ok := reference.Commands[id]; !ok {
			text := fmt.Sprintf("command order references missing command %v", id)
			detail := evaluationText(text)
			return collectionClosureFailure(label, "commands", detail)
		}
	}
	resolve := func(locator CommandLocator) resolution[cli.CommandID] {
		r := locator.referenceRecord(reference)
		return r.identity(r.value.ID)
	}
	comparison := compareOrder(reference.CommandOrder, e.states, resolve)
	return comparison.result(label, "commands")
}

func (e commandsExactly) evaluateInspection(inspection cli.Inspection) evaluationResult {
	label := evaluationText("commands")
	if detail := commandOrderGap(inspection); detail != nil {
		return collectionClosureFailure(label, "commands", detail)
	}
	resolve := func(locator CommandLocator) resolution[cli.CommandID] {
		r := locator.inspectionRecord(inspection)
		return r.identity(r.value.ID)
	}
	comparison := compareOrder(inspection.CommandOrder, e.states, resolve)
	return comparison.result(label, "commands")
}

func (e commandsExactly) invalid() (evaluationResult, bool) {
	witness := evaluationText("commands")
	expected := evaluationText("exact command collection")
	missing := observed(subjectCommand, observationInvalidLocator)
	return listFailure(witness, expected, missing, e.states)
}

func (commandDialect) schemaExpectation() {}

func (commandDialect) referenceExpectation() {}

func (commandDialect) inspectionExpectation() {}

func (e commandDialect) evaluateSchema(schema *cli.Schema) evaluationResult {
	command := e.locator.schema(schema)
	if command.status != resolutionFound {
		expected := evaluationText("effective dialect")
		return command.failure(expected)
	}
	return compareCommandDialect(command.subject, e.expected, command.value.Dialect)
}

func (e commandDialect) evaluateReference(reference cli.Reference) evaluationResult {
	command := e.locator.reference(reference)
	if command.status != resolutionFound {
		expected := evaluationText("effective dialect")
		return command.failure(expected)
	}
	return compareCommandDialect(command.subject, e.expected, command.value.Dialect)
}

func (e commandDialect) evaluateInspection(inspection cli.Inspection) evaluationResult {
	command := e.locator.inspection(inspection)
	if command.status != resolutionFound {
		expected := evaluationText("effective dialect")
		return command.failure(expected)
	}
	return compareCommandDialect(command.subject, e.expected, command.value.Dialect)
}

func (e commandDialect) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandHidden) schemaExpectation() {}

func (commandHidden) referenceExpectation() {}

func (commandHidden) inspectionExpectation() {}

func (e commandHidden) evaluateSchema(schema *cli.Schema) evaluationResult {
	resolved := e.locator.schema(schema)
	expected := evaluationText("hidden=true")
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.Hidden {
		return provedResult
	}
	seen := fmt.Sprintf("hidden=%t", resolved.value.Hidden)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e commandHidden) evaluateReference(reference cli.Reference) evaluationResult {
	resolved := e.locator.reference(reference)
	expected := evaluationText("hidden=true")
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.Hidden {
		return provedResult
	}
	seen := fmt.Sprintf("hidden=%t", resolved.value.Hidden)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e commandHidden) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspection(inspection)
	expected := evaluationText("hidden=true")
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.Hidden {
		return provedResult
	}
	seen := fmt.Sprintf("hidden=%t", resolved.value.Hidden)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e commandHidden) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandRunnable) schemaExpectation() {}

func (commandRunnable) referenceExpectation() {}

func (commandRunnable) inspectionExpectation() {}

func (e commandRunnable) evaluateSchema(schema *cli.Schema) evaluationResult {
	resolved := e.locator.schema(schema)
	text := fmt.Sprintf("runnable=%t", e.runnable)
	expected := evaluationText(text)
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.Runnable == e.runnable {
		return provedResult
	}
	seen := fmt.Sprintf("runnable=%t", resolved.value.Runnable)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e commandRunnable) evaluateReference(reference cli.Reference) evaluationResult {
	resolved := e.locator.reference(reference)
	text := fmt.Sprintf("runnable=%t", e.runnable)
	expected := evaluationText(text)
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.Runnable == e.runnable {
		return provedResult
	}
	seen := fmt.Sprintf("runnable=%t", resolved.value.Runnable)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e commandRunnable) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspection(inspection)
	text := fmt.Sprintf("runnable=%t", e.runnable)
	expected := evaluationText(text)
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.Runnable == e.runnable {
		return provedResult
	}
	seen := fmt.Sprintf("runnable=%t", resolved.value.Runnable)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e commandRunnable) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandLifecycle) schemaExpectation() {}

func (commandLifecycle) referenceExpectation() {}

func (commandLifecycle) inspectionExpectation() {}

func (e commandLifecycle) evaluateSchema(schema *cli.Schema) evaluationResult {
	resolved := e.locator.schema(schema)
	text := fmt.Sprintf("lifecycle %v", e.lifecycle)
	expected := evaluationText(text)
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.LifecycleState == e.lifecycle {
		return provedResult
	}
	seen := fmt.Sprintf("lifecycle %v", resolved.value.LifecycleState)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e commandLifecycle) evaluateReference(reference cli.Reference) evaluationResult {
	resolved := e.locator.reference(reference)
	text := fmt.Sprintf("lifecycle %v", e.lifecycle)
	expected := evaluationText(text)
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.LifecycleState == e.lifecycle {
		return provedResult
	}
	seen := fmt.Sprintf("lifecycle %v", resolved.value.LifecycleState)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e commandLifecycle) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspection(inspection)
	text := fmt.Sprintf("lifecycle %v", e.lifecycle)
	expected := evaluationText(text)
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.LifecycleState == e.lifecycle {
		return provedResult
	}
	seen := fmt.Sprintf("lifecycle %v", resolved.value.LifecycleState)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e commandLifecycle) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandName) schemaExpectation() {}

func (commandName) referenceExpectation() {}

func (commandName) inspectionExpectation() {}

func (e commandName) evaluateSchema(schema *cli.Schema) evaluationResult {
	resolved := e.locator.schema(schema)
	name := evaluationText("name")
	expected := subjectNamed(name, e.name)
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.Name == e.name {
		return provedResult
	}
	actual := subjectNamed(name, resolved.value.Name)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e commandName) evaluateReference(reference cli.Reference) evaluationResult {
	resolved := e.locator.reference(reference)
	name := evaluationText("name")
	expected := subjectNamed(name, e.name)
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.Name == e.name {
		return provedResult
	}
	actual := subjectNamed(name, resolved.value.Name)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e commandName) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspection(inspection)
	name := evaluationText("name")
	expected := subjectNamed(name, e.name)
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.Name == e.name {
		return provedResult
	}
	actual := subjectNamed(name, resolved.value.Name)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e commandName) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandOrigin) schemaExpectation() {}

func (commandOrigin) referenceExpectation() {}

func (commandOrigin) inspectionExpectation() {}

func (e commandOrigin) evaluateSchema(schema *cli.Schema) evaluationResult {
	resolved := e.locator.schema(schema)
	text := fmt.Sprintf("origin %v", e.origin)
	expected := evaluationText(text)
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.Origin == e.origin {
		return provedResult
	}
	seen := fmt.Sprintf("origin %v", resolved.value.Origin)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e commandOrigin) evaluateReference(reference cli.Reference) evaluationResult {
	resolved := e.locator.reference(reference)
	text := fmt.Sprintf("origin %v", e.origin)
	expected := evaluationText(text)
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.Origin == e.origin {
		return provedResult
	}
	seen := fmt.Sprintf("origin %v", resolved.value.Origin)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e commandOrigin) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspection(inspection)
	text := fmt.Sprintf("origin %v", e.origin)
	expected := evaluationText(text)
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.Origin == e.origin {
		return provedResult
	}
	seen := fmt.Sprintf("origin %v", resolved.value.Origin)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e commandOrigin) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandAvailability) inspectionExpectation() {}

func (e commandAvailability) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspection(inspection)
	text := fmt.Sprintf("available=%t", e.available)
	expected := evaluationText(text)
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.Available == e.available {
		return provedResult
	}
	seen := fmt.Sprintf("available=%t", resolved.value.Available)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e commandAvailability) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandVisibility) inspectionExpectation() {}

func (e commandVisibility) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspection(inspection)
	text := fmt.Sprintf("visible=%t", e.visible)
	expected := evaluationText(text)
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.Visible == e.visible {
		return provedResult
	}
	seen := fmt.Sprintf("visible=%t", resolved.value.Visible)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e commandVisibility) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandNamespace) inspectionExpectation() {}

func (e commandNamespace) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspection(inspection)
	text := fmt.Sprintf("namespace %v", e.namespace)
	expected := evaluationText(text)
	if resolved.status != resolutionFound {
		return resolved.failure(expected)
	}
	if resolved.value.NamespaceCompleteness == e.namespace {
		return provedResult
	}
	seen := fmt.Sprintf("namespace %v", resolved.value.NamespaceCompleteness)
	actual := evaluationText(seen)
	return disprovedResult(resolved.subject, expected, actual)
}

func (e commandNamespace) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandPathField) evaluationField() {}

func (commandIDField) evaluationField() {}

func (commandSourceDescription) schemaExpectation() {}

func (e commandSourceDescription) evaluateSchema(schema *cli.Schema) evaluationResult {
	resolved := e.locator.schema(schema)
	if resolved.status != resolutionFound {
		expected := descriptionField(e.expected)
		return resolved.failure(expected)
	}
	name := evaluationText("source description")
	witness := qualifySubject(resolved.subject, name)
	return compareDescription(witness, e.expected, resolved.value.Description)
}

func (e commandSourceDescription) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandPresentedDescription) referenceExpectation() {}

func (commandPresentedDescription) inspectionExpectation() {}

func (e commandPresentedDescription) evaluateReference(reference cli.Reference) evaluationResult {
	resolved := e.locator.reference(reference)
	if resolved.status != resolutionFound {
		expected := descriptionField(e.expected)
		return resolved.failure(expected)
	}
	name := evaluationText("presented description")
	witness := qualifySubject(resolved.subject, name)
	return compareDescription(witness, e.expected, resolved.value.Description)
}

func (e commandPresentedDescription) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspection(inspection)
	if resolved.status != resolutionFound {
		expected := descriptionField(e.expected)
		return resolved.failure(expected)
	}
	name := evaluationText("presented description")
	witness := qualifySubject(resolved.subject, name)
	return compareDescription(witness, e.expected, resolved.value.Description)
}

func (e commandPresentedDescription) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandSourceExamples) schemaExpectation() {}

func (e commandSourceExamples) evaluateSchema(schema *cli.Schema) evaluationResult {
	resolved := e.locator.schema(schema)
	if resolved.status != resolutionFound {
		field := cardinalityField{
			name:  examplesLabel,
			count: len(e.expected),
		}
		return resolved.failure(field)
	}
	name := evaluationText("source examples")
	witness := qualifySubject(resolved.subject, name)
	return compareSequence(witness, examplesLabel, e.expected, resolved.value.Examples)
}

func (e commandSourceExamples) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandPresentedExamples) referenceExpectation() {}

func (commandPresentedExamples) inspectionExpectation() {}

func (e commandPresentedExamples) evaluateReference(reference cli.Reference) evaluationResult {
	resolved := e.locator.reference(reference)
	if resolved.status != resolutionFound {
		field := cardinalityField{
			name:  examplesLabel,
			count: len(e.expected),
		}
		return resolved.failure(field)
	}
	name := evaluationText("presented examples")
	witness := qualifySubject(resolved.subject, name)
	return compareSequence(witness, examplesLabel, e.expected, resolved.value.Examples)
}

func (e commandPresentedExamples) evaluateInspection(inspection cli.Inspection) evaluationResult {
	resolved := e.locator.inspection(inspection)
	if resolved.status != resolutionFound {
		field := cardinalityField{
			name:  examplesLabel,
			count: len(e.expected),
		}
		return resolved.failure(field)
	}
	name := evaluationText("presented examples")
	witness := qualifySubject(resolved.subject, name)
	return compareSequence(witness, examplesLabel, e.expected, resolved.value.Examples)
}

func (e commandPresentedExamples) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (commandSignalPolicies) schemaExpectation() {}

func (commandSignalPolicies) referenceExpectation() {}

func (commandSignalPolicies) inspectionExpectation() {}

func (e commandSignalPolicies) evaluateSchema(schema *cli.Schema) evaluationResult {
	command := e.command.schemaRecord(schema)
	if command.status != resolutionFound {
		expected := evaluationText("signal policies exactly")
		return command.failure(expected)
	}
	name := evaluationText("signal policies")
	label := qualifySubject(command.subject, name)
	resolve := func(l SignalPolicyLocator) resolution[cli.SignalPolicyID] {
		return l.schemaID(schema)
	}
	comparison := compareOrder(command.value.SignalPolicies, e.items, resolve)
	return comparison.result(label, "signal policies")
}

func (e commandSignalPolicies) evaluateReference(reference cli.Reference) evaluationResult {
	command := e.command.referenceRecord(reference)
	if command.status != resolutionFound {
		expected := evaluationText("signal policies exactly")
		return command.failure(expected)
	}
	name := evaluationText("signal policies")
	label := qualifySubject(command.subject, name)
	resolve := func(l SignalPolicyLocator) resolution[cli.SignalPolicyID] {
		return l.referenceID(reference)
	}
	comparison := compareOrder(command.value.SignalPolicies, e.items, resolve)
	return comparison.result(label, "signal policies")
}

func (e commandSignalPolicies) evaluateInspection(inspection cli.Inspection) evaluationResult {
	c := e.command.localCollection(inspection, "signal policies")
	if failure, failed := c.failure(); failed {
		return failure
	}
	resolve := func(l SignalPolicyLocator) resolution[cli.SignalPolicyID] {
		return l.inspectionID(inspection)
	}
	comparison := compareOrder(c.command.value.SignalPolicies, e.items, resolve)
	witness := c.subject()
	return comparison.result(witness, c.name)
}

func (e commandSignalPolicies) invalid() (evaluationResult, bool) {
	return e.command.collectionFailure("signal policies", subjectSignalPolicy, e.items)
}

func (l CommandLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	label := l.label()
	detail := observed(subjectCommand, observationInvalidLocator)
	return label, detail
}

type commandExistence struct {
	locator  CommandLocator
	expected bool
}

func (commandExistence) schemaExpectation() {}

func (commandExistence) referenceExpectation() {}

func (commandExistence) inspectionExpectation() {}

func (e commandExistence) evaluateSchema(schema *cli.Schema) evaluationResult {
	r := e.locator.schemaRecord(schema)
	return r.existence(e.expected)
}

func (e commandExistence) evaluateReference(reference cli.Reference) evaluationResult {
	r := e.locator.referenceRecord(reference)
	return r.existence(e.expected)
}

func (e commandExistence) evaluateInspection(inspection cli.Inspection) evaluationResult {
	r := e.locator.inspectionRecord(inspection)
	return r.existence(e.expected)
}

func (e commandExistence) invalid() (evaluationResult, bool) {
	requirement := existenceRequirement(e.expected)
	return coordinateFailure(e.locator, requirement)
}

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
