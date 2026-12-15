package cli

import (
	"context"
	"errors"
	"slices"
	"sync"
)

// DefaultProvider supplies invocation-scoped default candidates during analysis. Providers are
// created with DefaultsFor and are applied only to matching command configuration scopes;
// provider failure is reported as a Commandment default-supply failure.
type DefaultProvider interface{ defaultProvider() }

// FactProvider supplies invocation-scoped fact candidates during analysis. Providers are
// created with FactsFor and are applied only to matching command configuration scopes;
// provider failure is reported as a Commandment fact-supply failure.
type FactProvider interface{ factProvider() }

type typedDefaultProvider[C any] struct {
	provide func(context.Context, *DefaultSupply[C]) error
}

func (typedDefaultProvider[C]) defaultProvider() {}

type typedFactProvider[C any] struct {
	provide func(context.Context, *FactSupply[C]) error
}

func (typedFactProvider[C]) factProvider() {}

// DefaultsFor creates a typed DefaultProvider whose callback receives the matching
// command configuration and selection for the current invocation.
func DefaultsFor[C any](provide func(context.Context, *DefaultSupply[C]) error) DefaultProvider {
	provider := typedDefaultProvider[C]{
		provide: provide,
	}
	return provider
}

// FactsFor creates a typed FactProvider whose callback receives the matching
// command configuration for the current invocation.
func FactsFor[C any](provide func(context.Context, *FactSupply[C]) error) FactProvider {
	provider := typedFactProvider[C]{
		provide: provide,
	}
	return provider
}

// DefaultSupply is the callback-local surface for contributing invocation defaults.
// Config is the matching command configuration and Selection is a detached view
// of the selected command path for this invocation.
type DefaultSupply[C any] struct {
	Config    *C
	Selection CommandSelection
	state     *supplySession
}

// Set contributes value as an invocation default for destination. Mutable values
// are snapshotted when staged; source options control producer metadata such as
// sensitivity.
func (d *DefaultSupply[C]) Set[T any](destination destinationLike[C, T], value T, options ...SourceOption) {
	handle := destinationHandleOf(destination)
	d.state.set(handle, value, options)
}

// Load contributes a lazily evaluated invocation default for destination. The
// loader runs with the operation context, and a returned value must satisfy the
// destination's accepted type/value contract.
func (d *DefaultSupply[C]) Load[T any](destination destinationLike[C, T], load func(context.Context) (T, error), options ...SourceOption) {
	handle := destinationHandleOf(destination)
	if load == nil {
		d.state.set(handle, nil, options)
		return
	}
	erased := func(ctx context.Context) (any, error) {
		return load(ctx)
	}
	d.state.load(handle, erased, options)
}

// FactSupply is the callback-local surface for supplying required or resolved facts.
// Config is the matching command configuration for the current invocation.
type FactSupply[C any] struct {
	Config *C
	state  *supplySession
}

// Set supplies value for a fact destination in the current command scope. The
// contributed value is snapshotted and participates in normal provenance and
// sensitivity tracking.
func (s *FactSupply[C]) Set[T any](destination destinationLike[C, T], value T, options ...SourceOption) {
	handle := destinationHandleOf(destination)
	s.state.set(handle, value, options)
}

var errInvalidInvocationSupply = errors.New("cli: invalid invocation supply")

type supplySession struct {
	scope    identityScope
	analysis *branch
	command  CommandID
	kind     valueSupplyKind
	staged   []valueSupply
	invalid  bool
}

func (s *supplySession) close() {
	*s = supplySession{}
}

// A destination accepted in this semantic world need not have a publicly
// committed handle yet. The pending acceptance is exact local authority;
// neither its numeric ID nor an unrelated staged reference is sufficient.
func (b *branch) supplyRecord(scope identityScope, command CommandID, handle *destinationHandle) (destinationRecord, bool) {
	if handle == nil {
		return destinationRecord{}, false
	}
	if b.model == nil {
		return destinationRecord{}, false
	}
	switch identity := handle.currentIdentity().(type) {
	case acceptedDestinationIdentity:
		if !scope.includes(identity.scope) {
			break
		}
		if !identity.birth.valid() {
			break
		}
		record, ok := b.model.Destination(identity.id)
		if !ok {
			break
		}
		if !record.matches(destinationBinding(identity)) {
			break
		}
		if record.command == command {
			return record, true
		}
	case stagedDestinationIdentity:
		if !identity.ref.valid() {
			break
		}
		for _, record := range b.model.DestinationsForCommand(command) {
			if record.birth == identity.ref {
				return record, true
			}
		}
	}
	return destinationRecord{}, false
}

// supplyDestination is the accepted destination and source for one contribution.
type supplyDestination struct {
	id         ValueID
	definition destinationDefinition
	binding    configurationBinding
	sensitive  bool
}

func (s *supplySession) prepare(destination *destinationHandle, options []SourceOption) (supplyDestination, bool) {
	if s == nil {
		return supplyDestination{}, false
	}
	if s.invalid {
		return supplyDestination{}, false
	}
	if s.analysis == nil {
		s.invalid = true
		return supplyDestination{}, false
	}
	if !s.scope.valid() {
		s.invalid = true
		return supplyDestination{}, false
	}
	record, ok := s.analysis.supplyRecord(s.scope, s.command, destination)
	if !ok {
		s.invalid = true
		return supplyDestination{}, false
	}
	id := record.meta.id
	if record.meta.profile.present() {
		s.invalid = true
		return supplyDestination{}, false
	}
	definition, ok := record.Definition()
	if !ok {
		s.invalid = true
		return supplyDestination{}, false
	}
	destinationKind := definition.Kind()
	if s.kind == valueSupplyFact {
		if destinationKind != destinationKindFactRequired && destinationKind != destinationKindFactResolved {
			s.invalid = true
			return supplyDestination{}, false
		}
	} else if destinationKind == destinationKindFactRequired || destinationKind == destinationKindFactResolved || destinationKind == destinationKindDerived || destinationKind == destinationKindOptionalDerived {
		s.invalid = true
		return supplyDestination{}, false
	}
	// An invocation default is always admitted after the early selection
	// frontier. It cannot become a second producer for a grammar-profile or
	// locale selector whose value already owns that selection decision.
	if s.kind == valueSupplyDefault && s.analysis.model.earlySelectorDestination(id) {
		s.invalid = true
		return supplyDestination{}, false
	}
	source, ok := producerSource(options)
	if !ok {
		s.invalid = true
		return supplyDestination{}, false
	}
	binding, ok := record.Binding()
	if !ok {
		s.invalid = true
		return supplyDestination{}, false
	}
	target := supplyDestination{
		id:         id,
		definition: definition,
		binding:    binding,
		sensitive:  source.sensitive,
	}
	return target, true
}

func (s *supplySession) set(destination *destinationHandle, value any, options []SourceOption) {
	target, ok := s.prepare(destination, options)
	if !ok {
		return
	}
	evaluate, ok := snapshotSupply(target.definition, target.binding, value)
	if !ok {
		s.invalid = true
		return
	}
	supplied := &suppliedValue{
		Kind:        s.kind,
		Destination: target.id,
		Sensitive:   target.sensitive,
		Evaluate:    evaluate,
	}
	s.add(supplied)
}

func (s *supplySession) load(destination *destinationHandle, loader func(context.Context) (any, error), options []SourceOption) {
	target, ok := s.prepare(destination, options)
	if !ok {
		return
	}
	evaluate := deferredSupply(target.definition, target.binding, loader)
	supplied := &suppliedValue{
		Deferred:    true,
		Kind:        s.kind,
		Destination: target.id,
		Sensitive:   target.sensitive,
		Evaluate:    evaluate,
	}
	s.add(supplied)
}

func (s *supplySession) add(supplied *suppliedValue) {
	contribution := valueSupply{
		suppliedValue: supplied,
		Order:         uint64(len(s.staged) + 1),
	}
	s.staged = append(s.staged, contribution)
}

func snapshotSupply(definition destinationDefinition, binding configurationBinding, value any) (func(context.Context) (any, error), bool) {
	if !binding.AcceptsValue(value) {
		return nil, false
	}
	captured, ok := definition.Snapshot(value)
	if !ok {
		return nil, false
	}
	if !validDeclaredContribution(definition, captured) {
		return nil, false
	}
	evaluate := func(context.Context) (any, error) {
		snapshot, snapshotOK := definition.Snapshot(captured)
		if !snapshotOK {
			return nil, errInvalidInvocationSupply
		}
		return snapshot, nil
	}
	return evaluate, true
}

func deferredSupply(definition destinationDefinition, binding configurationBinding, load func(context.Context) (any, error)) func(context.Context) (any, error) {
	var initialize sync.Once
	var result func() (any, error)
	evaluate := func(ctx context.Context) (any, error) {
		captureFirstContext := func() {
			evaluate := load
			load = nil
			capture := func() (any, error) {
				resolved, err := evaluate(ctx)
				if err != nil {
					return nil, err
				}
				if !binding.AcceptsValue(resolved) {
					return nil, errInvalidInvocationSupply
				}
				snapshot, ok := definition.Snapshot(resolved)
				if !ok {
					return nil, errInvalidInvocationSupply
				}
				return snapshot, nil
			}
			result = sync.OnceValues(capture)
		}
		initialize.Do(captureFirstContext)
		retained, err := result()
		if err != nil {
			return nil, err
		}
		snapshot, ok := definition.Snapshot(retained)
		if !ok {
			return nil, errInvalidInvocationSupply
		}
		return snapshot, nil
	}
	return evaluate
}

type defaultProviderRunner interface {
	DefaultProvider
	validDefaultProvider() bool
	runDefaultProvider(ctx context.Context, scope identityScope, analysis *branch, command CommandID, selection CommandSelection) ([]valueSupply, bool, error)
}

type factProviderRunner interface {
	FactProvider
	validFactProvider() bool
	runFactProvider(ctx context.Context, scope identityScope, analysis *branch, command CommandID) ([]valueSupply, bool, error)
}

func (p typedDefaultProvider[C]) runDefaultProvider(ctx context.Context, scope identityScope, analysis *branch, command CommandID, selection CommandSelection) ([]valueSupply, bool, error) {
	seed := analysis.dependencySnapshot()
	configuration, ok := analysis.supplyConfiguration(command, seed.Destinations)
	if !ok {
		return nil, false, nil
	}
	typed, ok := configuration.(*C)
	if !ok {
		return nil, false, nil
	}
	state := &supplySession{
		scope:    scope,
		analysis: analysis,
		command:  command,
		kind:     valueSupplyDefault,
	}
	// Staging authority expires when the callback returns. A loader may
	// retain Config, but not the operation through the supply session.
	defer state.close()
	detached := cloneCommandSelection(selection)
	supply := &DefaultSupply[C]{
		Config:    typed,
		Selection: detached,
		state:     state,
	}
	if err := p.provide(ctx, supply); err != nil {
		return nil, true, err
	}
	if state.invalid {
		return nil, true, errInvalidInvocationSupply
	}
	return append([]valueSupply(nil), state.staged...), true, nil
}

func (p typedFactProvider[C]) runFactProvider(ctx context.Context, scope identityScope, analysis *branch, command CommandID) ([]valueSupply, bool, error) {
	seed := analysis.dependencySnapshot()
	configuration, ok := analysis.supplyConfiguration(command, seed.Destinations)
	if !ok {
		return nil, false, nil
	}
	typed, ok := configuration.(*C)
	if !ok {
		return nil, false, nil
	}
	state := &supplySession{
		scope:    scope,
		analysis: analysis,
		command:  command,
		kind:     valueSupplyFact,
	}
	// Staging authority expires when the callback returns. A loader may
	// retain Config, but not the operation through the supply session.
	defer state.close()
	supply := &FactSupply[C]{
		Config: typed,
		state:  state,
	}
	if err := p.provide(ctx, supply); err != nil {
		return nil, true, err
	}
	if state.invalid {
		return nil, true, errInvalidInvocationSupply
	}
	return append([]valueSupply(nil), state.staged...), true, nil
}

// factEvaluationKey names one command-owned fact provider. The observation
// slice distinguishes evaluations permitted to read different settled facts.
type factEvaluationKey struct {
	command  *semanticCommandConfiguration
	provider int
}

type factObservation struct {
	id         ValueID
	population *settlementPopulation
}

type factEvaluation struct {
	observations  []factObservation
	contributions []valueSupply
	applicable    bool
	err           error
}

func (b *branch) factObservations(command CommandID) ([]factObservation, bool) {
	seed := b.dependencySnapshot()
	var result []factObservation
	for _, dest := range b.model.DestinationsForCommand(command) {
		id := dest.meta.id
		resolution, ok := seed.Destinations[id]
		if !ok || resolution.State != destinationStateResolved {
			continue
		}
		if resolution.population == nil {
			return nil, false
		}
		result = append(result, factObservation{
			id:         id,
			population: resolution.population,
		})
	}
	return result, true
}

func sameFactObservation(a, b factObservation) bool {
	return a.id == b.id && a.population.sameObservation(b.population)
}

// evaluateFact reuses one operation-frozen fact evaluation for the same exact
// command/provider observation. Branch-local contribution ordering remains the
// caller's responsibility after the immutable contributions are cloned.
func (op *invocation) evaluateFact(ctx context.Context, analysis *branch, command CommandID, index int, provider factProviderRunner) ([]valueSupply, bool, error) {
	record, present := analysis.model.Command(command)
	configuration := record.configuration
	var observations []factObservation
	var observable bool
	if present && configuration != nil && configuration.new != nil {
		observations, observable = analysis.factObservations(command)
	}
	if !observable {
		return op.runFact(ctx, analysis, command, provider)
	}
	key := factEvaluationKey{
		command:  configuration,
		provider: index,
	}
	for _, prior := range op.factEvaluations[key] {
		if slices.EqualFunc(prior.observations, observations, sameFactObservation) {
			return slices.Clone(prior.contributions), prior.applicable, prior.err
		}
	}
	contributions, applicable, err := op.runFact(ctx, analysis, command, provider)
	if op.factEvaluations == nil {
		op.factEvaluations = make(map[factEvaluationKey][]factEvaluation)
	}
	clonedContributions := slices.Clone(contributions)
	evaluation := factEvaluation{
		observations:  observations,
		contributions: clonedContributions,
		applicable:    applicable,
		err:           err,
	}
	op.factEvaluations[key] = append(op.factEvaluations[key], evaluation)
	return contributions, applicable, err
}

// runFact retains the originating supply failure before any observation is cached.
func (op *invocation) runFact(ctx context.Context, analysis *branch, command CommandID, provider factProviderRunner) ([]valueSupply, bool, error) {
	contributions, applicable, err := provider.runFactProvider(ctx, op.scope, analysis, command)
	if err != nil {
		err = op.supplyError(DiagnosticFactSupplyFailure, err)
	}
	return contributions, applicable, err
}

type supplies struct {
	defaults     []DefaultProvider
	facts        []FactProvider
	factDone     map[CommandID]struct{}
	defaultsDone bool
	order        uint64
}

func (b *branch) acceptSupplies(contributions []valueSupply) {
	for i := range contributions {
		b.supplies.order++
		contributions[i].Order = b.supplies.order
	}
	b.addValueSupplies(contributions)
}

// settleFacts settles fact supply for newly selected scopes at most once.
// It is safe to call during grammar analysis before a scope's structural policy
// is evaluated; no default supply is run at this early frontier.
func (b *branch) settleFacts(ctx context.Context, operation *invocation, path []CommandID) error {
	if b == nil || operation == nil {
		panic("cli: invalid invocation fact supply")
	}
	release := b.work.enter()
	defer release()

	for _, command := range path {
		if _, ok := b.supplies.factDone[command]; ok {
			continue
		}
		for index, provider := range b.supplies.facts {
			providerRunner, ok := provider.(factProviderRunner)
			if !ok {
				return operation.supplyError(DiagnosticFactSupplyFailure, errInvalidInvocationSupply)
			}
			contributions, applicable, err := operation.evaluateFact(ctx, b, command, index, providerRunner)
			if err != nil {
				return err
			}
			if applicable {
				b.acceptSupplies(contributions)
			}
		}
		b.supplies.factDone[command] = struct{}{}
	}
	return nil
}

func (b *branch) settleDefaults(ctx context.Context, operation *invocation, selection commandSelection) error {
	if b == nil || operation == nil {
		panic("cli: invalid invocation default supply")
	}
	release := b.work.enter()
	defer release()

	if b.supplies.defaultsDone {
		return nil
	}
	publicSelection := selection.public()
	for _, provider := range b.supplies.defaults {
		providerRunner, ok := provider.(defaultProviderRunner)
		if !ok {
			return operation.supplyError(DiagnosticDefaultSupplyFailure, errInvalidInvocationSupply)
		}
		for _, command := range selection.Path {
			contributions, applicable, err := providerRunner.runDefaultProvider(ctx, operation.scope, b, command, publicSelection)
			if err != nil {
				return operation.supplyError(DiagnosticDefaultSupplyFailure, err)
			}
			if applicable {
				b.acceptSupplies(contributions)
			}
		}
	}
	b.supplies.defaultsDone = true
	return nil
}

// valueSupplyKind identifies one invocation-owned candidate source.
// These values are private implementation vocabulary; public projection uses
// the existing ValueProducerKind classifications.
type valueSupplyKind uint8

const (
	valueSupplyInvalid valueSupplyKind = iota
	valueSupplyDefault
	valueSupplyFact
)

// valueSupply is one atomically accepted invocation provider output.
// Evaluate is operation-local and invoked at most once by value analysis.
type valueSupply struct {
	*suppliedValue

	Order uint64
}

// suppliedValue is immutable after the supply callback stages it. The same
// accepted output can be ordered differently in different observing branches.
type suppliedValue struct {
	Deferred    bool
	Kind        valueSupplyKind
	Destination ValueID
	Sensitive   bool
	Evaluate    func(context.Context) (any, error)
}

func (c valueSupply) valid() bool {
	if c.suppliedValue == nil {
		return false
	}
	if c.Kind == valueSupplyInvalid {
		return false
	}
	if !c.Destination.present() {
		return false
	}
	if c.Order == 0 {
		return false
	}
	return c.Evaluate != nil
}

func (b *branch) addValueSupplies(contributions []valueSupply) {
	if b == nil {
		panic("cli: nil analysis")
	}
	for _, contribution := range contributions {
		if !contribution.valid() {
			panic("cli: invalid invocation contribution")
		}
		if _, ok := b.model.Destination(contribution.Destination); !ok {
			panic("cli: invocation contribution references unknown destination")
		}
	}
	b.valueSupplies = append(b.valueSupplies, contributions...)
}

func (b *branch) suppliedFactDestinations() map[ValueID]struct{} {
	var destinations map[ValueID]struct{}
	for _, supply := range b.valueSupplies {
		if supply.Kind != valueSupplyFact {
			continue
		}
		if destinations == nil {
			destinations = make(map[ValueID]struct{})
		}
		destinations[supply.Destination] = struct{}{}
	}
	return destinations
}

func (b *branch) valueSupplySnapshot() []valueSupply {
	if b == nil || len(b.valueSupplies) == 0 {
		return nil
	}
	return append([]valueSupply(nil), b.valueSupplies...)
}

// shortcutDefaultContribution is one operation-local fallback contribution
// activated by a selected command shortcut. It retains shortcut identity and
// the canonical target used to resolve provider textual flag defaults without
// creating synthetic grammar input.
type shortcutDefaultOccurrence struct {
	definition    *shortcutDefinition
	selector      inputOccurrenceIdentity
	batchProvider CommandProviderID
	index         int
}

func (o shortcutDefaultOccurrence) valid() bool {
	return (o.definition != nil && o.selector.valid()) || o.batchProvider.present()
}

type shortcutDefaultContribution struct {
	occurrence shortcutDefaultOccurrence
	Entry      CommandEntryID
	Target     CommandID
	Default    shortcutDefault
	Order      uint64
}

// EnableShortcutDefaults opens shortcut fallback contributions only after
// structural command/default selection and token ownership have settled.
// Shortcut defaults are resolution input; they must never influence grammar
// conditions or default-command selection.
func (op *invocation) EnableShortcutDefaults() {
	if op == nil {
		panic("invocation: nil operation")
	}
	op.analysis.shortcuts.enabled = true
}

func (b *branch) shortcutDefaultsActive() bool {
	return b != nil && b.shortcuts.enabled
}

func (b *branch) shortcutDefaultSnapshot() []shortcutDefaultContribution {
	if b == nil || len(b.shortcuts.defaults) == 0 {
		return nil
	}
	return append([]shortcutDefaultContribution(nil), b.shortcuts.defaults...)
}

// FactResolver resolves a fact from read-only configuration and explicitly declared dependencies
// during invocation analysis; returning an error is resolution failure.
type FactResolver[C, T any] func(context.Context, *C, Dependencies) (T, error)

type factResolution[C, T any] struct {
	resolve      FactResolver[C, T]
	dependencies []Dependency
	options      []SourceOption
}

// resolvedFactDeclaration is the inferred owner for a resolved fact.
type resolvedFactDeclaration[C, T any] struct {
	state       *declarationSession
	destination Destination[C, T]
	resolution  factResolution[C, T]
}

func (d resolvedFactDeclaration[C, T]) dependencyTarget() (*destinationHandle, bool) {
	return d.destination.destinationHandle(), false
}

func (d resolvedFactDeclaration[C, T]) destinationFor(*C, *T) {}

func (d resolvedFactDeclaration[C, T]) destinationHandle() *destinationHandle {
	return d.destination.destinationHandle()
}

func (d resolvedFactDeclaration[C, T]) Destination() Destination[C, T] {
	return d.destination
}

func (d resolvedFactDeclaration[C, T]) OptionalDependency() Dependency {
	handle := d.destination.destinationHandle()
	dependency := destinationDependency{
		handle:   handle,
		optional: true,
	}
	return dependency
}

func (d resolvedFactDeclaration[C, T]) Sensitive() resolvedFactDeclaration[C, T] {
	setDestinationSensitive(d.destination.handle, true)
	return d
}

func (d resolvedFactDeclaration[C, T]) From(dependencies ...Dependency) resolvedFactDeclaration[C, T] {
	d.resolution.dependencies = append([]Dependency(nil), dependencies...)
	handle := d.destination.handle
	if handle == nil || handle.session == nil {
		panicBuilderMisuse()
	}
	handle.session.use(func(draft *declarationDraft, _ commandRef) {
		computation, ok := eraseFactResolution(d.resolution)
		if ok {
			computation, ok = computation.freeze(draft)
		}
		identity, staged := handle.currentIdentity().(stagedDestinationIdentity)
		if !staged || !identity.ref.ownedBy(draft.identity) {
			panic("cli: issued destination reference changed owner")
		}
		record, resolved := draft.destinations.resolve(draft, identity.ref)
		if !resolved || record.handle != handle {
			panic("cli: issued destination draft cannot resolve")
		}
		record.computation = computation
		record.definitionComplete = ok
		record.valid = record.valid && ok
	})
	return d
}

// Facts declares required and resolved typed facts for the owning command configuration.
type Facts[C any] struct {
	Config *C

	session *declarationSession
	profile grammarProfileCaseRef
}

func (f *Facts[C]) Require[T any](storage *T) Destination[C, T] {
	binding, bindingOK := bindConfigurationStorage(f.Config, storage)
	definition := assignmentDefinition[T](destinationDeclarationFactRequired)
	destinationValue := destinationDraft{
		kind:               destinationDeclarationFactRequired,
		storage:            storage,
		binding:            binding,
		definition:         definition,
		definitionComplete: true,
		valid:              storage != nil && bindingOK,
	}
	state := f.session.stageDestination(f.profile, destinationValue)
	destination := Destination[C, T]{
		handle: state,
	}
	return destination
}

func (f *Facts[C]) Resolve[T any](storage *T, resolver FactResolver[C, T], options ...SourceOption) resolvedFactDeclaration[C, T] {
	binding, bindingOK := bindConfigurationStorage(f.Config, storage)
	resolution := factResolution[C, T]{
		resolve: resolver,
		options: append([]SourceOption(nil), options...),
	}
	computation, computationOK := eraseFactResolution(resolution)
	definition := assignmentDefinition[T](destinationDeclarationFactResolved)
	destinationValue := destinationDraft{
		kind:               destinationDeclarationFactResolved,
		storage:            storage,
		computation:        computation,
		binding:            binding,
		definition:         definition,
		definitionComplete: computationOK,
		valid:              storage != nil && bindingOK && resolver != nil && computationOK,
	}
	state := f.session.stageDestination(f.profile, destinationValue)
	result := resolvedFactDeclaration[C, T]{
		state: f.session,
		destination: Destination[C, T]{
			handle: state,
		},
		resolution: resolution,
	}

	return result
}

func eraseFactResolution[C, T any](resolution factResolution[C, T]) (authoringValueComputation, bool) {
	dependencies, ok := dependencyDescriptors(resolution.dependencies)
	source, sourceOK := producerSource(resolution.options)
	if !ok {
		return authoringValueComputation{}, false
	}
	if !sourceOK {
		return authoringValueComputation{}, false
	}
	if resolution.resolve == nil {
		return authoringValueComputation{}, false
	}
	evaluateComputation := func(ctx context.Context, raw any, dependencies Dependencies) (any, bool, error) {
		config, ok := raw.(*C)
		if !ok || config == nil {
			panic("cli: invalid value computation configuration")
		}
		value, err := resolution.resolve(ctx, config, dependencies)
		if err != nil {
			return nil, false, err
		}
		return value, true, nil
	}
	result := authoringValueComputation{
		pending:  dependencies,
		source:   source,
		evaluate: evaluateComputation,
	}
	return result, true
}

type defaultRecord struct {
	meta      recordMeta[CommandDefaultID]
	parent    CommandID
	target    CommandID
	condition condition
}

func acceptDefaultRecord(id CommandDefaultID, parent, target CommandID, position declarationPosition) defaultRecord {
	mustCommand(parent)
	mustCommand(target)
	recordMeta := acceptRecordMeta(id, position)
	record := defaultRecord{
		meta:   recordMeta,
		parent: parent,
		target: target,
	}

	return record
}

func (r defaultRecord) Condition() (condition, bool) {
	return r.condition, r.condition.Valid()
}
