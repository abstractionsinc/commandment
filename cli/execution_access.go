package cli

import (
	"errors"
	"io"
	"iter"
)

func prepareExecutionAccess(declarations []accessDefinition, resolver destinationAcceptanceResolver) (executionAccess, bool) {
	var access executionAccess
	for _, declaration := range declarations {
		if !declaration.target.Valid() {
			return executionAccess{}, false
		}
		if !declaration.kind.isValue() {
			continue
		}
		if resolver == nil {
			return executionAccess{}, false
		}
		source, ok := resolver.ValueID(declaration.source)
		if !ok || !source.present() {
			return executionAccess{}, false
		}
		if access.overlaps(declaration.target) {
			access.invalid = true
		}
		binding := acceptExecutionAccessValue(source, declaration.target, declaration.prepare)
		switch declaration.kind {
		case accessDeclarationValue:
			access.values = append(access.values, binding)
		case accessDeclarationOptionalValue:
			access.optionalValues = append(access.optionalValues, binding)
		case accessDeclarationValueState:
			access.valueStates = append(access.valueStates, binding)
		case accessDeclarationInvalid,
			accessDeclarationLocale,
			accessDeclarationCommandSelection,
			accessDeclarationWorkingDirectory,
			accessDeclarationStdin,
			accessDeclarationStdout,
			accessDeclarationStderr:
		}
	}
	for _, declaration := range declarations {
		if declaration.kind.isFacility() {
			access = access.bindFacility(declaration.kind, declaration.target)
		}
	}
	return access, true
}

type accessDefinition struct {
	kind    accessDeclarationKind
	source  destinationIdentity
	target  configurationBinding
	prepare executionAccessPrepare
}

// OptionalValue distinguishes a present value from semantic absence; Present remains true even when
// Value is a Go zero value or nil.
type OptionalValue[T any] struct {
	Value   T
	Present bool
}

// ExecutionAccess is the detached declaration summary of passive access a command requires before
// application execution. Value ID slices retain deterministic canonical order within their
// categories; its zero value means no declared access.
type ExecutionAccess struct {
	Values         []ValueID
	OptionalValues []ValueID
	ValueStates    []ValueID

	Locale           bool
	CommandSelection bool
	WorkingDirectory bool

	Stdin  bool
	Stdout bool
	Stderr bool
}

// accessCapability is the command-scoped fluent surface behind CommandBuilder.Access. Its methods
// declare values or invocation facilities to populate into the command configuration atomically
// before middleware or handlers begin.
type accessCapability[C any] struct {
	config  *C
	session *declarationSession
	profile grammarProfileCaseRef
}

type accessDeclarationKind uint8

const (
	accessDeclarationInvalid accessDeclarationKind = iota
	accessDeclarationValue
	accessDeclarationOptionalValue
	accessDeclarationValueState
	accessDeclarationLocale
	accessDeclarationCommandSelection
	accessDeclarationWorkingDirectory
	accessDeclarationStdin
	accessDeclarationStdout
	accessDeclarationStderr
)

func (k accessDeclarationKind) valid() bool {
	return k.isValue() || k.isFacility()
}

func (k accessDeclarationKind) isValue() bool {
	switch k {
	case accessDeclarationValue, accessDeclarationOptionalValue, accessDeclarationValueState:
		return true
	case accessDeclarationInvalid,
		accessDeclarationLocale,
		accessDeclarationCommandSelection,
		accessDeclarationWorkingDirectory,
		accessDeclarationStdin,
		accessDeclarationStdout,
		accessDeclarationStderr:
		return false
	default:
		return false
	}
}

func (k accessDeclarationKind) isFacility() bool {
	switch k {
	case accessDeclarationLocale,
		accessDeclarationCommandSelection,
		accessDeclarationWorkingDirectory,
		accessDeclarationStdin,
		accessDeclarationStdout,
		accessDeclarationStderr:
		return true
	case accessDeclarationInvalid,
		accessDeclarationValue,
		accessDeclarationOptionalValue,
		accessDeclarationValueState:
		return false
	default:
		return false
	}
}

func (k accessDeclarationKind) requiresStrictAncestor() bool {
	return k == accessDeclarationValue || k == accessDeclarationOptionalValue
}

// Value declares a required execution dependency on source and snapshots its finalized value into
// target before application execution.
func (a accessCapability[C]) Value[O, T any](source destinationLike[O, T], target *T) {
	prepare := func(raw any, present bool) (any, bool) {
		if !present {
			return nil, false
		}
		typed, ok := raw.(T)
		if !ok {
			return nil, false
		}
		return snapshotMutableValue(typed), true
	}
	handle := destinationHandleOf(source)
	a.stageValue(accessDeclarationValue, handle, target, prepare)
}

// OptionalValue declares absence-tolerant access to source. Resolved absence produces Present
// false; a real value produces Present true, while source failure or blocking remains failure or
// blocking.
func (a accessCapability[C]) OptionalValue[O, T any](source destinationLike[O, T], target *OptionalValue[T]) {
	prepare := func(raw any, present bool) (any, bool) {
		if !present {
			return OptionalValue[T]{}, true
		}
		typed, ok := raw.(T)
		if !ok {
			return nil, false
		}
		snapshot, ok := snapshotMutableValue(typed).(T)
		if !ok {
			return nil, false
		}
		value := OptionalValue[T]{
			Value:   snapshot,
			Present: true,
		}
		return value, true
	}
	handle := destinationHandleOf(source)
	a.stageValue(accessDeclarationOptionalValue, handle, target, prepare)
}

// ValueState declares observational access to the finalized state of source without creating a
// resolution dependency or changing scheduling.
func (a accessCapability[C]) ValueState[O, T any](source destinationLike[O, T], target *OptionalValue[ValueState]) {
	prepare := func(raw any, present bool) (any, bool) {
		if !present {
			return OptionalValue[ValueState]{}, true
		}
		state, ok := raw.(ValueState)
		if !ok {
			return nil, false
		}
		value := OptionalValue[ValueState]{
			Value:   state,
			Present: true,
		}
		return value, true
	}
	handle := destinationHandleOf(source)
	a.stageValue(accessDeclarationValueState, handle, target, prepare)
}

// Locale populates target with the finalized effective invocation locale before application
// execution.
func (a accessCapability[C]) Locale(target *Locale) {
	a.stageFacility(accessDeclarationLocale, target)
}

// CommandSelection populates target with a detached snapshot of the finalized effective command
// selection.
func (a accessCapability[C]) CommandSelection(target *CommandSelection) {
	a.stageFacility(accessDeclarationCommandSelection, target)
}

// WorkingDirectory populates target with the effective invocation-relative working directory.
func (a accessCapability[C]) WorkingDirectory(target *string) {
	a.stageFacility(accessDeclarationWorkingDirectory, target)
}

// Stdin populates target with the effective borrowed invocation input facility; it does not
// strengthen the facility's existing nil or lifetime guarantees.
func (a accessCapability[C]) Stdin(target *io.Reader) {
	a.stageFacility(accessDeclarationStdin, target)
}

// Stdout populates target with the effective borrowed invocation output facility; it does not
// strengthen the facility's existing nil or lifetime guarantees.
func (a accessCapability[C]) Stdout(target *io.Writer) {
	a.stageFacility(accessDeclarationStdout, target)
}

// Stderr populates target with the effective borrowed invocation error-output facility; it does not
// strengthen the facility's existing nil or lifetime guarantees.
func (a accessCapability[C]) Stderr(target *io.Writer) {
	a.stageFacility(accessDeclarationStderr, target)
}

func (a accessCapability[C]) stageValue[T any](kind accessDeclarationKind, source *destinationHandle, target *T, prepare executionAccessPrepare) {
	binding, ok := bindConfigurationStorage(a.config, target)
	valid := ok
	if valid {
		valid = source != nil
	}
	if valid {
		valid = prepare != nil
	}
	access := accessDraft{
		kind:    kind,
		target:  binding,
		prepare: prepare,
		valid:   valid,
	}
	a.session.stageAccess(a.profile, access, source)
}

func (a accessCapability[C]) stageFacility[T any](kind accessDeclarationKind, target *T) {
	binding, ok := bindConfigurationStorage(a.config, target)
	access := accessDraft{
		kind:   kind,
		target: binding,
		valid:  ok,
	}
	a.session.stageAccess(a.profile, access, nil)
}

func (s *declarationSession) stageAccess(profile grammarProfileCaseRef, access accessDraft, source *destinationHandle) {
	draft, command, release := s.acquire()
	defer release()
	if source != nil {
		identity, ok := draft.captureDestination(source)
		access.source = identity
		if access.valid {
			access.valid = ok
		}
	}
	access.position = draft.nextPosition()
	access.command = command
	access.profile = profile
	draft.accesses.append(draft, access)
}

func (d *declarationDraft) captureDestination(destination *destinationHandle) (destinationIdentity, bool) {
	if d == nil || destination == nil {
		return nil, false
	}
	identity := destination.currentIdentity()
	switch identity := identity.(type) {
	case stagedDestinationIdentity:
		if _, ok := d.destinations.resolve(d, identity.ref); ok {
			return identity, true
		}
		if id, ok := d.localBindings.resolve(identity.ref); ok {
			binding := destinationBinding{
				birth: identity.ref,
				scope: d.scope,
				id:    id,
			}
			return binding, true
		}
		return nil, false
	case acceptedDestinationIdentity:
		if !identity.id.present() || !d.scope.includes(identity.scope) {
			return nil, false
		}
		if d.localBindings != nil {
			if !d.localBindings.contains(destinationBinding(identity)) {
				return nil, false
			}
			binding := destinationBinding{
				birth: identity.birth,
				scope: d.scope,
				id:    identity.id,
			}
			return binding, true
		}
		return destinationBinding(identity), true
	default:
		return nil, false
	}
}

// executionAccessPrepare adapts one exact erased execution-access value relationship.
// Source semantic identity and target typed storage binding are both fixed at
// compilation; no runtime lookup rediscovers either relationship.
type executionAccessPrepare func(value any, present bool) (any, bool)

type executionAccessValue struct {
	source  ValueID
	target  configurationBinding
	prepare executionAccessPrepare
}

func acceptExecutionAccessValue(source ValueID, target configurationBinding, prepare executionAccessPrepare) executionAccessValue {
	result := executionAccessValue{
		source:  source,
		target:  target,
		prepare: prepare,
	}
	if !result.Valid() {
		panic("semantic: invalid execution access value")
	}
	return result
}

func (v executionAccessValue) Prepare(raw any, present bool) (any, bool) {
	if !v.Valid() {
		return nil, false
	}
	return v.prepare(raw, present)
}

func (v executionAccessValue) Valid() bool {
	if !v.source.present() {
		return false
	}
	if !v.target.Valid() {
		return false
	}
	return v.prepare != nil
}

// executionAccess is the immutable private declaration/realization plan for one
// command. Facility bindings intentionally remain separate because no public
// heterogeneous declaration order exists across access categories.
type executionAccess struct {
	values         []executionAccessValue
	optionalValues []executionAccessValue
	valueStates    []executionAccessValue

	locale           configurationBinding
	commandSelection configurationBinding
	workingDirectory configurationBinding
	stdin            configurationBinding
	stdout           configurationBinding
	stderr           configurationBinding
	invalid          bool
}

func (a executionAccess) snapshot() executionAccess {
	a.values = append([]executionAccessValue(nil), a.values...)
	a.optionalValues = append([]executionAccessValue(nil), a.optionalValues...)
	a.valueStates = append([]executionAccessValue(nil), a.valueStates...)
	return a
}

// bindFacility selects the actual facility slot and applies the one overlap
// invariant to that declaration before replacing its staged binding.
func (a executionAccess) bindFacility(kind accessDeclarationKind, binding configurationBinding) executionAccess {
	var slot *configurationBinding
	switch kind {
	case accessDeclarationLocale:
		slot = &a.locale
	case accessDeclarationCommandSelection:
		slot = &a.commandSelection
	case accessDeclarationWorkingDirectory:
		slot = &a.workingDirectory
	case accessDeclarationStdin:
		slot = &a.stdin
	case accessDeclarationStdout:
		slot = &a.stdout
	case accessDeclarationStderr:
		slot = &a.stderr
	default:
		panic("cli: invalid execution facility")
	}
	if slot.Valid() || a.overlaps(binding) {
		a.invalid = true
	}
	*slot = binding
	return a
}

func (a executionAccess) project() ExecutionAccess {
	localeValid := a.locale.Valid()
	commandSelectionValid := a.commandSelection.Valid()
	workingDirectoryValid := a.workingDirectory.Valid()
	stdinValid := a.stdin.Valid()
	stdoutValid := a.stdout.Valid()
	stderrValid := a.stderr.Valid()
	result := ExecutionAccess{
		Locale:           localeValid,
		CommandSelection: commandSelectionValid,
		WorkingDirectory: workingDirectoryValid,
		Stdin:            stdinValid,
		Stdout:           stdoutValid,
		Stderr:           stderrValid,
	}
	if len(a.values) > 0 {
		result.Values = make([]ValueID, len(a.values))
		for i, value := range a.values {
			result.Values[i] = value.source
		}
	}
	if len(a.optionalValues) > 0 {
		result.OptionalValues = make([]ValueID, len(a.optionalValues))
		for i, value := range a.optionalValues {
			result.OptionalValues[i] = value.source
		}
	}
	if len(a.valueStates) > 0 {
		result.ValueStates = make([]ValueID, len(a.valueStates))
		for i, value := range a.valueStates {
			result.ValueStates[i] = value.source
		}
	}
	return result
}

func (a executionAccess) Valid() bool { return !a.invalid }

// bindings streams the canonical category order; a scalar overlap query
// does not need a detached binding population.
func (a executionAccess) bindings() iter.Seq[configurationBinding] {
	iterate := func(yield func(configurationBinding) bool) {
		for _, values := range [][]executionAccessValue{a.values, a.optionalValues, a.valueStates} {
			for _, value := range values {
				if !yield(value.target) {
					return
				}
			}
		}
		for _, binding := range []configurationBinding{a.locale, a.commandSelection, a.workingDirectory, a.stdin, a.stdout, a.stderr} {
			if binding.Valid() && !yield(binding) {
				return
			}
		}
	}
	return iterate
}

func (a executionAccess) overlaps(binding configurationBinding) bool {
	for existing := range a.bindings() {
		if existing.overlaps(binding) {
			return true
		}
	}
	return false
}

func (a executionAccess) Empty() bool {
	if len(a.values) != 0 || len(a.optionalValues) != 0 || len(a.valueStates) != 0 {
		return false
	}
	if a.locale.Valid() || a.commandSelection.Valid() || a.workingDirectory.Valid() {
		return false
	}
	if a.stdin.Valid() || a.stdout.Valid() || a.stderr.Valid() {
		return false
	}
	return true
}

var errExecutionAccessPreparation = errors.New("cli: execution access preparation failed")

type executionAccessWrite struct {
	configuration any
	binding       configurationBinding
	value         any
}

// realizeExecutionAccess prepares every declared passive execution projection
// from finalized invocation truth before mutating application-visible
// configuration storage. Only after the complete selected-path plan is
// prepared successfully are the staged writes committed.
func realizeExecutionAccess(snapshot *runState, model *model, grammar grammarResult, values valueAnalysis) (Locale, error) {
	selection := grammar.Selection.public()
	selector, err := resolvedLocaleSelector(model, grammar, values)
	if err != nil {
		return "", errExecutionAccessPreparation
	}
	application := model.Application()
	locale, err := selectEffectiveLocale(string(snapshot.invocation.input.locale), string(selector), application.localization.source)
	if err != nil {
		return "", errExecutionAccessPreparation
	}

	workingDirectory := snapshot.invocation.input.workingDirectory

	var writes []executionAccessWrite
	for _, command := range grammar.Selection.Path {
		record, ok := model.Command(command)
		if !ok {
			return "", errExecutionAccessPreparation
		}
		configuration, ok := snapshot.configurations.configuration(command)
		if !ok {
			return "", errExecutionAccessPreparation
		}

		for _, destination := range model.DestinationsForCommand(command) {
			resolution, resolved := values.Destinations[destination.meta.id]
			if !resolved || resolution.State != destinationStateResolved {
				continue
			}
			binding, ok := destination.Binding()
			if !ok {
				return "", errExecutionAccessPreparation
			}
			definition, ok := destination.Definition()
			if !ok {
				return "", errExecutionAccessPreparation
			}
			value, ok := definition.Snapshot(resolution.Value)
			if !ok {
				return "", errExecutionAccessPreparation
			}
			write := executionAccessWrite{
				configuration: configuration,
				binding:       binding,
				value:         value,
			}
			writes = append(writes, write)
		}

		access := record.access
		if access.Empty() {
			continue
		}

		for _, item := range access.values {
			resolution, ok := values.Destinations[item.source]
			if !ok || resolution.State != destinationStateResolved {
				return "", errExecutionAccessPreparation
			}
			value, ok := item.Prepare(resolution.Value, true)
			if !ok {
				return "", errExecutionAccessPreparation
			}
			writes = appendExecutionFacilityWrite(writes, configuration, item.target, value)
		}

		for _, item := range access.optionalValues {
			resolution, ok := values.Destinations[item.source]
			if !ok {
				return "", errExecutionAccessPreparation
			}
			var raw any
			var present bool
			switch resolution.State {
			case destinationStateResolved:
				raw, present = resolution.Value, true
			case destinationStateAbsent, destinationStateInactive:
				// Resolved semantic absence is the only tolerated missing value.
			case destinationStateFailed,
				destinationStateBlocked,
				destinationStateInvalid:
				return "", errExecutionAccessPreparation
			default:
				return "", errExecutionAccessPreparation
			}
			value, ok := item.Prepare(raw, present)
			if !ok {
				return "", errExecutionAccessPreparation
			}
			writes = appendExecutionFacilityWrite(writes, configuration, item.target, value)
		}

		for _, item := range access.valueStates {
			record, ok := model.Destination(item.source)
			if !ok {
				return "", errExecutionAccessPreparation
			}
			state, ok := prepareValueState(record, values)
			if !ok {
				return "", errExecutionAccessPreparation
			}
			value, ok := item.Prepare(state, true)
			if !ok {
				return "", errExecutionAccessPreparation
			}
			writes = appendExecutionFacilityWrite(writes, configuration, item.target, value)
		}

		if access.locale.Valid() {
			writes = appendExecutionFacilityWrite(writes, configuration, access.locale, Locale(locale))
		}
		if access.commandSelection.Valid() {
			selectionCopy := cloneCommandSelection(selection)
			writes = appendExecutionFacilityWrite(writes, configuration, access.commandSelection, selectionCopy)
		}
		if access.workingDirectory.Valid() {
			writes = appendExecutionFacilityWrite(writes, configuration, access.workingDirectory, workingDirectory)
		}
		if access.stdin.Valid() {
			writes = appendExecutionFacilityWrite(writes, configuration, access.stdin, snapshot.stdin)
		}
		if access.stdout.Valid() {
			writes = appendExecutionFacilityWrite(writes, configuration, access.stdout, snapshot.stdout)
		}
		if access.stderr.Valid() {
			writes = appendExecutionFacilityWrite(writes, configuration, access.stderr, snapshot.stderr)
		}
	}

	for _, write := range writes {
		if !write.binding.Accepts(write.configuration, write.value) {
			return "", errExecutionAccessPreparation
		}
	}
	for _, write := range writes {
		if !write.binding.Write(write.configuration, write.value) {
			panic("cli: validated execution access write failed")
		}
	}
	return Locale(locale), nil
}

func appendExecutionFacilityWrite(writes []executionAccessWrite, configuration any, binding configurationBinding, value any) []executionAccessWrite {
	write := executionAccessWrite{
		configuration: configuration,
		binding:       binding,
		value:         value,
	}
	return append(writes, write)
}
