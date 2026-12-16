package cli

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
)

// CommandProvider materializes one operation-scoped batch of child-command contributions from the
// current command configuration and declared dependencies. The supplied CommandBatch is valid only
// for that evaluation; callback failure or invalid output rejects the complete batch rather than
// publishing a partial contribution.
type CommandProvider[C any] func(context.Context, *CommandBatch[C]) error

// CommandBatch is the callback-scoped declaration surface for one CommandProvider evaluation.
// Config and Dependencies describe that evaluation. Entries, placement, defaults, warnings and
// localization commit together. Callback failure or invalid output discards the batch.
// The zero value and retained, concurrent, or post-callback use are invalid. CommandBatch
// values are noncomparable.
type CommandBatch[C any] struct {
	Config       *C
	Dependencies Dependencies

	session *declarationSession
}

// Command contributes cmd to the active provider batch and returns its declaration handle in the
// owning parent declaration scope.
func (b *CommandBatch[C]) Command[T any](cmd Command[T], source ...SourceOption) CommandDeclaration[C] {
	return providerBatchCommand(b, cmd, source)
}

// Localization contributes localization data to the active provider batch.
func (b *CommandBatch[C]) Localization(localization Localization) {
	providerBatchLocalization(b, localization)
}

// Alias contributes alias for target to the active provider batch.
func (b *CommandBatch[C]) Alias(target CommandTarget, alias CommandAlias, source ...SourceOption) {
	providerBatchAlias(b, target, alias, source)
}

// Shortcut contributes shortcut for target and returns a batch-scoped binding for defaults or
// replacement.
func (b *CommandBatch[C]) Shortcut(target CommandTarget, shortcut CommandShortcut, source ...SourceOption) CommandShortcutBinding {
	return providerBatchShortcut(b, target, shortcut, source)
}

// EntriesBeforeFlags requires entries supplied by this batch to precede
// explicit flags. Built-ins and other providers keep their own placement.
func (b *CommandBatch[C]) EntriesBeforeFlags() {
	if b == nil || b.session == nil {
		panicBuilderMisuse()
	}
	b.session.useProvider(func(_ *declarationDraft, batch *providerBatchDraft, _ commandRef) {
		batch.entriesFirst = true
	})
}

// Warning stages an unconditional warning Notice with application code and safe message text
// delivered only if this provider batch is accepted.
func (b *CommandBatch[C]) Warning(code, message string) {
	providerBatchWarning(b, "", code, message, false)
}

// WarningFor stages a conditional warning Notice delivered only if this provider batch is accepted
// and the exact lexical entry in this batch owner's namespace is selected.
func (b *CommandBatch[C]) WarningFor(entry, code, message string) {
	providerBatchWarning(b, entry, code, message, true)
}

// DefaultFlag stages a flag default for the canonical command target, resolved at invocation
// default precedence only when that command is selected.
func (b *CommandBatch[C]) DefaultFlag(target CommandPath, spelling string, values []string, options ...SourceOption) {
	providerBatchDefaultFlag(b, target, spelling, values, options)
}

// CommandCandidate describes an unresolved command name candidate presented to a
// Subcommands.DiscoverFrom callback while command selection is open.
type CommandCandidate struct {
	Name    string
	Partial bool
}

// CommandDiscovery contributes dynamic commands for one unresolved candidate name in the owning
// command namespace.
type CommandDiscovery[C any] func(context.Context, *CommandBatch[C], CommandCandidate) error

func declareCommandProvider[C any](subcommands *Subcommands[C], provider CommandProvider[C], dependencies []Dependency) {
	var provide commandProviderFunc
	if provider != nil {
		provide = func(ctx context.Context, call providerCall) (providerBatch, error) {
			return captureProviderBatch(ctx, call, provider)
		}
	}
	stageCommandProvider(subcommands, provide, dependencies, false)
}

func declareCommandDiscovery[C any](subcommands *Subcommands[C], discover CommandDiscovery[C], dependencies []Dependency) {
	var provide commandProviderFunc
	if discover != nil {
		provide = func(ctx context.Context, call providerCall) (providerBatch, error) {
			adapted := func(ctx context.Context, batch *CommandBatch[C]) error {
				return discover(ctx, batch, call.candidate)
			}
			return captureProviderBatch(ctx, call, adapted)
		}
	}
	stageCommandProvider(subcommands, provide, dependencies, true)
}

func stageCommandProvider[C any](subcommands *Subcommands[C], provide commandProviderFunc, dependencies []Dependency, discovery bool) {
	if subcommands == nil || subcommands.session == nil {
		panicBuilderMisuse()
	}
	pending, valid := dependencyDescriptors(dependencies)
	if provide == nil || !valid {
		valid = false
		pending = nil
	}
	subcommands.session.use(func(draft *declarationDraft, command commandRef) {
		frozen, ok := draft.freezeDependencies(pending)
		position := draft.nextPosition()
		record := commandProviderDraft{
			position:     position,
			command:      command,
			profile:      subcommands.profile,
			helpGroup:    subcommands.helpGroup,
			dependencies: frozen,
			provide:      provide,
			discovery:    discovery,
			valid:        valid && ok,
		}
		draft.providers.append(draft, record)
	})
}

func (s *staticAcceptance) stageProviders() error {
	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		if record.kind != declarationRecordProvider {
			continue
		}
		provider := s.slots[index].provider
		value := s.plan.draft.providers.entries[record.familyIndex].value
		if !provider.id.present() {
			panic("cli: validated provider has unavailable accepted state")
		}
		if !value.valid {
			panic("cli: validated provider has unavailable accepted state")
		}
		if value.provide == nil {
			panic("cli: validated provider has unavailable accepted state")
		}
		dependencies := make([]dependencyRequirement, 0, len(value.dependencies))
		for _, dependency := range value.dependencies {
			id := s.mustValueID(dependency.destination)
			requirement := acceptDependencyRequirement(id, dependency.optional)
			dependencies = append(dependencies, requirement)
		}
		provide := value.provide
		definition := acceptProviderDefinition(dependencies, value.discovery)
		position := s.plan.positionFor(index)
		s.candidate.ProviderDefinition(provider, definition, provide, position)
	}
	return nil
}

type providerCall struct {
	provider      CommandProviderID
	parent        CommandID
	scope         identityScope
	release       ReleaseScheme
	localBindings *destinationMembership

	config       any
	dependencies Dependencies
	candidate    CommandCandidate
}

type commandProviderFunc func(context.Context, providerCall) (providerBatch, error)

type providerDefinition struct {
	dependencies []dependencyRequirement
	discovery    bool
	valid        bool
}

func acceptProviderDefinition(dependencies []dependencyRequirement, discovery bool) providerDefinition {
	definition := providerDefinition{
		dependencies: append([]dependencyRequirement(nil), dependencies...),
		discovery:    discovery,
		valid:        true,
	}

	return definition
}

func (d providerDefinition) Valid() bool { return d.valid }

// providerLexicalDisposition is the acceptance result for one provider batch
// at the shared lexical-namespace boundary. Missing targets, intrinsic
// invalidity and conflicts with static authority remove batches before peer
// collision analysis. The caller rebuilds staged grammar after each removal.
// This status is separate from the final callback/publication outcome.
type providerLexicalDisposition uint8

const (
	providerLexicalAccepted providerLexicalDisposition = iota
	providerLexicalRejectedInvalid
	providerLexicalRejectedTarget
	providerLexicalRejectedStatic
	providerLexicalRejectedPeer
)

// providerTargetDependencies records the provisional canonical suppliers of
// every explicit path. Ambiguous paths cannot contribute relationship spellings
// until their canonical authority has settled.
type providerTargetDependencies struct {
	missing     []providerContributionRef
	ambiguities []providerTargetAmbiguity
	suppliers   map[CommandProviderID][]providerTargetSupplier
}

// providerTargetAmbiguity is one unresolved explicit relationship. The same
// provider may own several independent relationships. Each slice occurrence
// retains its own removable-peer frontier; never merge unrelated facts.
type providerTargetAmbiguity struct {
	contribution providerContributionRef
	removable    []CommandProviderID
}

// Each supplier edge belongs to the exact relationship that requires it.
type providerTargetSupplier struct {
	provider     CommandProviderID
	contribution providerContributionRef
}

// A pending rejection is either one ambiguous target or a genuine shared
// conflict between two batches. Neither is final while an earlier rejection
// could remove its prerequisite. Independent rejections settle together;
// mutually dependent rejections settle as a unit. The caller then rebuilds
// from the surviving frozen batches before considering dependent spellings.
type providerSettlementRejection struct {
	left                    CommandProviderID
	right                   CommandProviderID // absent for an ambiguous target
	leftOutput, rightOutput providerContributionRef
	canonical               bool
	staticConflict          bool
	ambiguousSuppliers      []CommandProviderID
}

func providerSupplierClosure(roots []CommandProviderID, suppliers map[CommandProviderID][]providerTargetSupplier, excluded CommandProviderID) map[CommandProviderID]struct{} {
	pending := append([]CommandProviderID(nil), roots...)
	seen := make(map[CommandProviderID]struct{})
	for len(pending) != 0 {
		provider := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if provider == excluded {
			continue
		}
		if _, ok := seen[provider]; ok {
			continue
		}
		seen[provider] = struct{}{}
		for _, supplier := range suppliers[provider] {
			pending = append(pending, supplier.provider)
		}
	}
	return seen
}

// providerRejectionPrerequisites finds pending rejections that could change
// this fact. For a conflict, the two conflicting batches themselves do not
// supply external prerequisites. For an ambiguous path, any possible root
// supplier other than its owner may disappear. An own canonical conflict
// against a possible supplier is allowed to settle that ambiguity.
func providerRejectionPrerequisites(index int, rejections []providerSettlementRejection, byProvider map[CommandProviderID][]int, suppliers map[CommandProviderID][]providerTargetSupplier) []int {
	rejection := rejections[index]
	if rejection.staticConflict {
		return nil
	}
	var dependencies map[CommandProviderID]struct{}
	if rejection.right.present() {
		dependencies = providerSupplierClosure([]CommandProviderID{rejection.left, rejection.right}, suppliers, CommandProviderID(0))
	} else {
		dependencies = providerSupplierClosure(rejection.ambiguousSuppliers, suppliers, rejection.left)
		for _, provider := range rejection.ambiguousSuppliers {
			if provider != rejection.left {
				dependencies[provider] = struct{}{}
			}
		}
	}
	delete(dependencies, rejection.left)
	delete(dependencies, rejection.right)
	var required []int
	for provider := range dependencies {
		required = append(required, byProvider[provider]...)
	}
	if !rejection.right.present() {
		slices.Sort(required)
		return required
	}
	for _, owner := range []CommandProviderID{rejection.left, rejection.right} {
		other := rejection.left
		if owner == rejection.left {
			other = rejection.right
		}
		for _, candidate := range byProvider[owner] {
			if candidate == index {
				continue
			}
			prior := rejections[candidate]
			if !prior.right.present() {
				if !rejection.canonical || !slices.Contains(prior.ambiguousSuppliers, other) {
					required = append(required, candidate)
				}
			}
		}
	}
	slices.Sort(required)
	return required
}

func settledProviderRejections(rejections []providerSettlementRejection, suppliers map[CommandProviderID][]providerTargetSupplier) []int {
	byProvider := make(map[CommandProviderID][]int)
	for index, rejection := range rejections {
		byProvider[rejection.left] = append(byProvider[rejection.left], index)
		if rejection.right.present() {
			byProvider[rejection.right] = append(byProvider[rejection.right], index)
		}
	}
	prerequisites := make([][]int, len(rejections))
	var ready []int
	for index := range rejections {
		prerequisites[index] = providerRejectionPrerequisites(index, rejections, byProvider, suppliers)
		if len(prerequisites[index]) == 0 {
			ready = append(ready, index)
		}
	}
	if len(ready) != 0 {
		return ready
	}
	return closedRejectionComponents(prerequisites)
}

// closedRejectionComponents finds the prerequisite components with no outgoing
// prerequisites. These are precisely the mutually dependent rejections that
// can settle together. Use two ordered traversals, rather than repeating a
// reachability proof for every rejection in a stable prerequisite graph.
func closedRejectionComponents(prerequisites [][]int) []int {
	dependents := make([][]int, len(prerequisites))
	for index, required := range prerequisites {
		for _, prerequisite := range required {
			dependents[prerequisite] = append(dependents[prerequisite], index)
		}
	}
	type frame struct{ node, next int }
	var order []int
	seen := make([]bool, len(prerequisites))
	for root := range prerequisites {
		if seen[root] {
			continue
		}
		seen[root] = true
		stack := []frame{{
			node: root,
		}}
		for len(stack) > 0 {
			top := &stack[len(stack)-1]
			if top.next == len(prerequisites[top.node]) {
				order = append(order, top.node)
				stack = stack[:len(stack)-1]
				continue
			}
			next := prerequisites[top.node][top.next]
			top.next++
			if !seen[next] {
				seen[next] = true
				stack = append(stack, frame{
					node: next,
				})
			}
		}
	}
	component := make([]int, len(prerequisites))
	var count int
	for _, root := range slices.Backward(order) {
		if component[root] != 0 {
			continue
		}
		count++
		component[root] = count
		pending := []int{root}
		for len(pending) > 0 {
			node := pending[len(pending)-1]
			pending = pending[:len(pending)-1]
			for _, next := range dependents[node] {
				if component[next] == 0 {
					component[next] = count
					pending = append(pending, next)
				}
			}
		}
	}
	open := make([]bool, count+1)
	for node, edges := range prerequisites {
		for _, next := range edges {
			if component[node] != component[next] {
				open[component[node]] = true
			}
		}
	}
	var ready []int
	for node, id := range component {
		if !open[id] {
			ready = append(ready, node)
		}
	}
	return ready
}

type providerRecord struct {
	meta       recordMeta[CommandProviderID]
	parent     CommandID
	definition providerDefinition
}

func acceptProviderRecord(id CommandProviderID, parent CommandID, position declarationPosition) providerRecord {
	mustCommand(parent)
	recordMeta := acceptRecordMeta(id, position)
	record := providerRecord{
		meta:   recordMeta,
		parent: parent,
	}
	return record
}

type providerPublicationPhase uint8

const (
	providerPreview providerPublicationPhase = iota + 1
	providerCheckContext
	providerAccept
)

// providerPublicationError identifies whether the provider batch failed
// preview, cancellation check, or final acceptance.
type providerPublicationError struct {
	phase providerPublicationPhase
	cause error
}

func (e providerPublicationError) Error() string {
	var operation string
	switch e.phase {
	case providerPreview:
		operation = "invocation: preview provider publication"
	case providerCheckContext:
		operation = "cli: provider context"
	case providerAccept:
		operation = "invocation: accept provider publication"
	default:
		panic("cli: invalid provider publication failure phase")
	}
	return operation + ": " + e.cause.Error()
}

func (e providerPublicationError) Unwrap() error { return e.cause }

var errProviderBatchRejected = errors.New("cli: provider batch rejected")

type providerOutcomeStatus uint8

const (
	providerOutcomeUnknown providerOutcomeStatus = iota
	providerOutcomeReady
	providerOutcomeFailed
	providerOutcomeCanceled
	providerOutcomeBuilderMisuse
	providerOutcomeInvalid
	providerOutcomeRejected
	providerOutcomeBlocked
)

type providerOutcome struct {
	provider CommandProviderID
	status   providerOutcomeStatus
	// Raw during evaluation; exact owned diagnostic failure once settled.
	err       error
	batch     providerBatch
	blockedBy []ValueID
	output    *diagnosticProviderOutput
}

type providerNamespaceOutcome struct {
	// changed records whether the accepted publication for this namespace added
	// at least one provider-owned command entry to operation-effective grammar.
	changed           bool
	complete          bool
	results           []providerOutcome
	dependencyFailure error
}

type providerSlotPhase uint8

const (
	providerSlotUnstarted providerSlotPhase = iota
	providerSlotRunning
	providerSlotSettled
)

type providerNamespaceSlot struct {
	mu sync.Mutex

	phase      providerSlotPhase
	done       chan struct{}
	outcome    providerNamespaceOutcome
	panicked   bool
	panicValue any
}

type discoverySlotKey struct {
	owner   CommandID
	name    string
	partial bool
}

type providerState struct {
	mu sync.Mutex

	namespaces  map[CommandID]*providerNamespaceSlot
	discoveries map[discoverySlotKey]*providerNamespaceSlot
}

func (s *providerState) namespace(owner CommandID) *providerNamespaceSlot {
	if s == nil {
		panic("cli: nil provider state")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.namespaces == nil {
		s.namespaces = make(map[CommandID]*providerNamespaceSlot)
	}
	slot := s.namespaces[owner]
	if slot == nil {
		slot = &providerNamespaceSlot{}
		s.namespaces[owner] = slot
	}
	return slot
}

func (s *providerState) discovery(key discoverySlotKey) *providerNamespaceSlot {
	if s == nil {
		panic("cli: nil provider state")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.discoveries == nil {
		s.discoveries = make(map[discoverySlotKey]*providerNamespaceSlot)
	}
	slot := s.discoveries[key]
	if slot == nil {
		slot = &providerNamespaceSlot{}
		s.discoveries[key] = slot
	}
	return slot
}

func (b *branch) materializeNamespace(ctx context.Context, op *invocation, demand grammarNamespaceDemand) providerNamespaceOutcome {
	if op == nil || b == nil {
		panic("cli: invalid provider demand")
	}
	release := b.work.enter()
	defer release()

	var slot *providerNamespaceSlot
	if demand.Discovery {
		key := discoverySlotKey{
			owner:   demand.Command,
			name:    demand.Candidate.Name,
			partial: demand.Candidate.Partial,
		}
		slot = b.providers.discovery(key)
	} else {
		slot = b.providers.namespace(demand.Command)
	}

	slot.mu.Lock()
	var leader bool
	switch slot.phase {
	case providerSlotUnstarted:
		slot.phase = providerSlotRunning
		slot.done = make(chan struct{})
		leader = true
	case providerSlotRunning:
	case providerSlotSettled:
	default:
		slot.mu.Unlock()
		panic("cli: invalid provider slot phase")
	}
	done := slot.done
	slot.mu.Unlock()

	if leader {
		var outcome providerNamespaceOutcome
		var commit *providerCommit
		var panicked bool
		var panicValue any
		func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					panicked = true
					panicValue = recovered
				}
			}()
			outcome, commit = b.evaluateNamespace(ctx, op, demand)
		}()

		switch {
		case panicked:
			slot.settle(outcome, true, panicValue)
		case commit != nil && b == op.analysis:
			op.publishProvider(slot, *commit)
		case commit != nil:
			b.publishProvider(slot, *commit)
		default:
			slot.settle(outcome, false, nil)
		}
	} else if done != nil {
		<-done
	}

	slot.mu.Lock()
	outcome := slot.outcome.clone()
	panicked := slot.panicked
	panicValue := slot.panicValue
	slot.mu.Unlock()
	if panicked {
		panic(panicValue)
	}
	return outcome
}

func (s *providerNamespaceSlot) settle(outcome providerNamespaceOutcome, panicked bool, panicValue any) {
	if s == nil {
		panic("cli: nil provider slot")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.phase != providerSlotRunning || s.done == nil {
		panic("cli: provider slot is not running")
	}
	s.outcome = outcome.clone()
	s.panicked = panicked
	s.panicValue = panicValue
	s.phase = providerSlotSettled
	close(s.done)
}

func (r providerNamespaceOutcome) clone() providerNamespaceOutcome {
	cloned := r
	cloned.results = make([]providerOutcome, len(r.results))
	for index := range r.results {
		cloned.results[index] = r.results[index]
		cloned.results[index].blockedBy = append([]ValueID(nil), r.results[index].blockedBy...)
	}
	return cloned
}

func (r providerNamespaceOutcome) matchesProviderSet(providers []providerRecord) bool {
	if len(r.results) != len(providers) {
		return false
	}
	for _, provider := range providers {
		var matched bool
		for _, settled := range r.results {
			if settled.provider == provider.meta.id {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func acceptedProviderEntries(publications []providerPublication) map[CommandProviderID][]CommandEntryID {
	result := make(map[CommandProviderID][]CommandEntryID)
	for _, publication := range publications {
		for provider, entries := range publication.providerEntries {
			result[provider] = append(result[provider], entries...)
		}
	}
	return result
}

func (s *providerState) outcomes() map[CommandID]providerNamespaceOutcome {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	slots := maps.Clone(s.namespaces)
	discoverySlots := maps.Clone(s.discoveries)
	s.mu.Unlock()

	outcomes := make(map[CommandID]providerNamespaceOutcome, len(slots))
	for owner, slot := range slots {
		slot.mu.Lock()
		if slot.phase == providerSlotSettled {
			outcomes[owner] = slot.outcome.clone()
		}
		slot.mu.Unlock()
	}
	mergeDiscoveryOutcomes(outcomes, discoverySlots)
	return outcomes
}

func compareDiscoverySlotKey(left, right discoverySlotKey) int {
	if left.owner != right.owner {
		return cmp.Compare(left.owner, right.owner)
	}
	if left.name != right.name {
		return cmp.Compare(left.name, right.name)
	}
	if left.partial == right.partial {
		return 0
	}
	if !left.partial {
		return -1
	}
	return 1
}

func mergeDiscoveryOutcomes(outcomes map[CommandID]providerNamespaceOutcome, discoverySlots map[discoverySlotKey]*providerNamespaceSlot) {
	if len(discoverySlots) == 0 {
		return
	}
	keys := make([]discoverySlotKey, 0, len(discoverySlots))
	for key := range discoverySlots {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, compareDiscoverySlotKey)
	for _, key := range keys {
		slot := discoverySlots[key]
		slot.mu.Lock()
		settled := slot.phase == providerSlotSettled
		var cloned providerNamespaceOutcome
		if settled {
			cloned = slot.outcome.clone()
		}
		slot.mu.Unlock()
		if !settled {
			continue
		}
		if existing, ok := outcomes[key.owner]; ok {
			existing.changed = existing.changed || cloned.changed
			existing.complete = existing.complete && cloned.complete
			existing.results = append(existing.results, cloned.results...)
			existing.dependencyFailure = joinOrdered(existing.dependencyFailure, cloned.dependencyFailure)
			outcomes[key.owner] = existing
		} else {
			outcomes[key.owner] = cloned
		}
	}
}

func providerBlockedDependencies(namespaces map[CommandID]providerNamespaceOutcome) []ValueID {
	owners := make([]CommandID, 0, len(namespaces))
	for owner := range namespaces {
		owners = append(owners, owner)
	}
	slices.Sort(owners)

	var blocked []ValueID
	for _, owner := range owners {
		for _, outcome := range namespaces[owner].results {
			if outcome.status != providerOutcomeBlocked {
				continue
			}
			for _, destination := range outcome.blockedBy {
				blocked = appendUniqueDestination(blocked, destination)
			}
		}
	}
	return blocked
}

func (b *branch) evaluateNamespace(ctx context.Context, op *invocation, demand grammarNamespaceDemand) (providerNamespaceOutcome, *providerCommit) {
	owner := demand.Command
	grammar := demand.Grammar
	model := b.model
	parentProviders := model.ProvidersForParent(owner)
	allProviders := effectiveProviderRecords(parentProviders, owner, grammar.SelectedProfiles)
	providers := make([]providerRecord, 0, len(allProviders))
	for _, record := range allProviders {
		if record.definition.discovery == demand.Discovery {
			providers = append(providers, record)
		}
	}
	if len(providers) == 0 {
		outcome := providerNamespaceOutcome{
			complete: true,
		}
		return outcome, nil
	}

	results := make([]providerOutcome, len(providers))
	allDependencies := providerDependencyUnion(providers)
	dependencyAnalysis := dependencyAnalysis{
		Ready: true,
		Values: valueAnalysis{
			Destinations: make(map[ValueID]destinationResolution),
			Candidates:   make(map[valueCandidateRef]valueCandidateObservation),
		},
	}
	if len(allDependencies) != 0 && ctx.Err() == nil {
		dependencyAnalysis = b.dependencies(ctx, op, grammar, allDependencies)
	}
	localBindings := model.destinationMembership()
	panics := make([]any, len(providers))
	var evaluations sync.WaitGroup
	for index, record := range providers {
		results[index] = providerOutcome{
			provider: record.meta.id,
			status:   providerOutcomeBlocked,
		}
		definition := record.definition
		if err := ctx.Err(); err != nil {
			results[index].status = providerOutcomeCanceled
			results[index].err = context.Cause(ctx)
			continue
		}
		providerDependencies := definition.dependencies
		requireDependencyScope(op.scope, model)
		if dependencyAnalysis.Values.Unsupported || !dependencyAnalysis.Values.requirementsReady(providerDependencies) {
			results[index].blockedBy = blockedDependencyIDs(providerDependencies, dependencyAnalysis.Values)
			if len(results[index].blockedBy) == 0 {
				panic("cli: provider dependency b is not ready without a blocking dependency")
			}
			continue
		}
		authorized := dependencyRequirementIDs(providerDependencies)
		dependencies := dependencyAnalysis.Values.dependencyView(op.scope, model, authorized)
		configuration, configurationReady := b.configurationForDestinations(owner, authorized, dependencyAnalysis.Values.Destinations)
		if !configurationReady {
			panic("cli: accepted provider command has no b configuration")
		}
		callback, callbackOK := b.callbacks.commandProvider(record.meta.id)
		if !callbackOK {
			panic("cli: accepted command provider has no callback")
		}

		// Provider callbacks are independent evaluations over the same settled
		// operation-local configuration/dependency snapshot. Execute eligible
		// callbacks concurrently, but retain each result in provider declaration
		// order so scheduling can never become contribution or diagnostic order.
		evaluations.Add(1)
		go func(index int, record providerRecord, callback commandProviderFunc, configuration any, dependencies Dependencies) {
			defer evaluations.Done()
			defer func() {
				if recovered := recover(); recovered != nil {
					panics[index] = recovered
				}
			}()
			release := model.Application().release
			call := providerCall{
				provider:      record.meta.id,
				parent:        record.parent,
				scope:         op.scope,
				release:       release,
				localBindings: localBindings,
				config:        configuration,
				dependencies:  dependencies,
				candidate:     demand.Candidate,
			}
			batch, err := callback(ctx, call)
			if err != nil {
				if callback, ok := err.(providerCallbackError); ok { //nolint:errorlint // Only the immediate callback channel has this meaning.
					results[index].status = providerOutcomeFailed
					if callbackReturnedCancellation(ctx, callback.cause) {
						results[index].status = providerOutcomeCanceled
					}
					results[index].err = callback.cause
					return
				}
				// Only the immediate internal capture rejection owns this
				// coordinate; never discover it through an application cause.
				if rejection, ok := err.(providerBatchRejectionError); ok { //nolint:errorlint // Exact callback boundary.
					results[index].output = rejection.output
				}
				switch {
				case errors.Is(err, errBuilderMisuse):
					results[index].status = providerOutcomeBuilderMisuse
				case errors.Is(err, errInvalidProviderBatch):
					results[index].status = providerOutcomeInvalid
				default:
					results[index].status = providerOutcomeFailed
				}
				results[index].err = err
				return
			}
			if output, valid := validateProviderAcceptedValues(batch, model); !valid {
				results[index].status = providerOutcomeInvalid
				results[index].err = errInvalidProviderBatch
				results[index].output = output
				return
			}
			if record, err := op.signalDescription.validateProviderPolicies(batch.declarations); err != nil {
				results[index].status = providerOutcomeRejected
				results[index].err = err
				results[index].output = batch.recordOutput(record)
				return
			}
			results[index].status = providerOutcomeReady
			results[index].batch = batch
		}(index, record, callback, configuration, dependencies)
	}
	evaluations.Wait()
	for _, recovered := range panics {
		if recovered != nil {
			// Callback completion order is not semantic order. Preserve the ordinary
			// provider panic contract by rethrowing the first panicking provider in
			// declaration order before any peer settlement or publication occurs.
			panic(recovered)
		}
	}

	active := make([]int, 0, len(results))
	for index := range results {
		if results[index].status == providerOutcomeReady {
			active = append(active, index)
		}
	}
	var changed bool
	var commit *providerCommit
	if len(active) != 0 {
		var err *providerPublicationError
		changed, commit, err = b.prepareProviderPrograms(ctx, op, owner, providers, results, active, grammar.SelectedProfiles)
		if err != nil {
			changed = false
			commit = nil
			rejectProviderPublication(results, err)
		}
	}

	complete := true
	for index := range results {
		result := &results[index]
		if result.status != providerOutcomeReady {
			complete = false
		}
		if item, failed := providerMaterializationDiagnostic(owner, *result); failed {
			result.err = op.materializationDiagnosticFailure(b.model, item, result.err)
		}
	}
	outcome := providerNamespaceOutcome{
		changed:           changed,
		complete:          complete,
		results:           results,
		dependencyFailure: dependencyAnalysis.ValueFailure,
	}
	if commit != nil {
		commit.outcome = outcome.clone()
	}

	return outcome, commit
}

// rejectProviderPublication attributes one publication failure to every
// provider result that reached the ready state.
func rejectProviderPublication(results []providerOutcome, err *providerPublicationError) {
	for index := range results {
		if results[index].status != providerOutcomeReady {
			continue
		}
		if err.phase == providerCheckContext {
			results[index].status = providerOutcomeCanceled
		} else {
			results[index].status = providerOutcomeRejected
		}
		results[index].err = err
	}
}

// validateProviderAcceptedValues closes the provider acceptance path for typed
// contributions targeting an already accepted destination. Local destinations
// have their own batch validation; the effective operation model owns the
// accepted definition. Use the same value-language validation as static
// defaults before any provider output acquires publication identity.
func validateProviderAcceptedValues(batch providerBatch, model *model) (*diagnosticProviderOutput, bool) {
	valid := func(identity destinationIdentity, value any) bool {
		accepted, ok := identity.(destinationBinding)
		if !ok {
			return true
		}
		record, ok := model.Destination(accepted.id)
		if !ok || record.birth != accepted.birth {
			return false
		}
		definition, ok := record.Definition()
		return ok && validDeclaredContribution(definition, value)
	}
	for index, selection := range batch.declarations.argumentFormSelections {
		if !valid(selection.destination, selection.value) {
			return batch.declarationOutput(declarationRecordArgumentFormSelection, index), false
		}
	}
	for index, directive := range batch.declarations.shortcutDirectives {
		if directive.kind == commandShortcutDirectiveDefault && !valid(directive.destination, directive.value) {
			return batch.declarationOutput(declarationRecordShortcutDirective, index), false
		}
	}
	for index, contribution := range batch.contributions {
		shortcut, ok := contribution.(shortcutContribution)
		if !ok {
			continue
		}
		for _, defaultValue := range shortcut.defaults {
			value, ok := defaultValue.(destinationDefault)
			if !ok {
				continue
			}
			if !valid(value.destination, value.value) {
				return batch.outputLocator(index), false
			}
		}
	}
	return nil, true
}

func providerDependencyUnion(providers []providerRecord) []dependencyRequirement {
	var requirements requirementSet
	for _, provider := range providers {
		for _, dependency := range provider.definition.dependencies {
			requirements.add(dependency)
		}
	}
	return requirements.items
}

func effectiveProviderRecords(providers []providerRecord, owner CommandID, selected map[CommandID]GrammarProfileID) []providerRecord {
	result := make([]providerRecord, 0, len(providers))
	for _, record := range providers {
		if grammarProfileApplies(selected, owner, record.meta.profile) {
			result = append(result, record)
		}
	}
	return result
}

func providerRecordsForOwner(model *model, owner CommandID) []providerRecord {
	result := model.ProvidersForParent(owner)
	compareResult := func(left, right providerRecord) int { return cmp.Compare(left.meta.position, right.meta.position) }
	slices.SortStableFunc(result, compareResult)
	return result
}

// validateProvider accepts the isolated declaration body using
// the same validator as publication. Explicit peer paths and the shared owner
// command namespace are deliberately left to settlement. The identity fork is
// discarded; neither callback custody nor declaration identities are published.
func (b *branch) validateProvider(op *invocation, owner CommandID, provider providerRecord, batch providerBatch, dialect dialectInput) (providerOutcomeStatus, *diagnosticProviderOutput) {
	_, draft, ok := op.prepareProviderPublication(b, owner)
	if !ok {
		panic("cli: accepted provider owner cannot begin publication")
	}
	root := draft.CommandByID(owner)
	metadata := b.model.Application()
	state := newBatchStaging(draft, &batch.declarations, root, provider.meta.position, metadata)
	state.presentation = providerBatchPresentation(batch)
	state.collectSpellings()
	if record, err := state.stage(dialect); err != nil {
		outputWitness := batch.recordOutput(record)
		return providerOutcomeRejected, outputWitness
	}
	decision := acceptAcceptanceDecision(acceptanceBoundaryProviderBatch, nil)
	grammar, err := draft.validateWithDeferredNamespace(decision, owner)
	if err != nil {
		rejected, ok := err.(rejectionError) //nolint:errorlint // Exact private acceptance boundary.
		if !ok {
			return providerOutcomeInvalid, nil
		}
		outputs := state.trialOutputs(provider.meta.id, batch)
		var output providerContributionRef
		for i, fact := range rejected.rejections {
			candidate := outputs.commands[fact.command]
			if i == 0 {
				output = candidate
			} else {
				output = commonProviderOutput(output, candidate)
			}
		}
		if output.provider.present() {
			outputWitness := batch.outputLocator(output.index)
			return providerOutcomeInvalid, outputWitness
		}
		return providerOutcomeInvalid, nil
	}
	frozenRecords := freezeStaticRecords(draft.input)
	if err := validateAcceptedTopology(frozenRecords, grammar); err != nil {
		return providerOutcomeInvalid, nil
	}
	// The isolated trial includes accepted static facts. A conflict between
	// two authored defaults is intrinsic; a conflict with an accepted
	// default is a shared acceptance rejection, not invalid authoring.
	proofRejections := draft.validateProofInvariants()
	if len(proofRejections) == 0 {
		return providerOutcomeReady, nil
	}
	outputs := state.trialOutputs(provider.meta.id, batch)
	authored := make(map[uint64]providerContributionRef, len(draft.input.Defaults)-draft.base.defaults)
	for _, record := range draft.input.Defaults[draft.base.defaults:] {
		authored[uint64(record.meta.id)] = outputs.commands[record.target]
	}
	status := providerOutcomeRejected
	var output providerContributionRef
	var seen bool
	for _, fact := range proofRejections {
		left, leftAuthored := authored[fact.Subject]
		right, rightAuthored := authored[fact.Related]
		if !leftAuthored && !rightAuthored {
			continue
		}
		candidate := left
		if !leftAuthored {
			candidate = right
		} else if rightAuthored {
			candidate = commonProviderOutput(left, right)
			if status != providerOutcomeInvalid {
				status = providerOutcomeInvalid
				seen = false
			}
		}
		if status == providerOutcomeInvalid && (!leftAuthored || !rightAuthored) {
			continue
		}
		if !seen {
			output = candidate
			seen = true
		} else {
			output = commonProviderOutput(output, candidate)
		}
	}
	if output.provider.present() {
		outputWitness := batch.outputLocator(output.index)
		return status, outputWitness
	}
	return status, nil
}

func (s *batchStaging) trialOutputs(provider CommandProviderID, batch providerBatch) providerOutputSubjects {
	outputs := providerOutputSubjects{
		entries:  make(map[uint64]providerContributionRef),
		commands: make(map[CommandID]providerContributionRef),
	}
	coordinates := s.coordinates()
	outputs.addCommands(provider, batch, coordinates)
	return outputs
}

// providerStaging owns one disposable collective publication trial. The
// attribution indexes describe only records introduced by the staged batches.
// Eliminating a batch discards the trial and all of its attribution indexes.
type providerStaging struct {
	candidate   *declarationCandidate
	root        acceptanceCommandRef
	coordinates map[CommandProviderID]providerPublicationCoordinates
	entries     map[CommandEntryID]CommandProviderID
	flags       map[FlagID]CommandProviderID
	spellings   map[FlagSpellingID]CommandProviderID
	defaults    map[uint64]CommandProviderID
}

func (s *providerStaging) stage(provider providerRecord, batch providerBatch, dialect dialectInput) (int, error) {
	state := newBatchStaging(s.candidate, &batch.declarations, s.root, provider.meta.position, s.candidate.application)
	state.presentation = providerBatchPresentation(batch)
	state.collectSpellings()
	entryStart := len(s.candidate.input.CommandEntries)
	flagStart := len(s.candidate.input.Flags)
	spellingStart := len(s.candidate.input.FlagSpellings)
	defaultStart := len(s.candidate.input.Defaults)
	record, err := state.stage(dialect)
	if err != nil {
		return record, err
	}
	id := provider.meta.id
	s.coordinates[id] = state.coordinates()
	for _, entry := range s.candidate.input.CommandEntries[entryStart:] {
		s.entries[entry.meta.id] = id
	}
	for _, flag := range s.candidate.input.Flags[flagStart:] {
		s.flags[flag.meta.id] = id
	}
	for _, spelling := range s.candidate.input.FlagSpellings[spellingStart:] {
		s.spellings[spelling.meta.id] = id
	}
	for _, record := range s.candidate.input.Defaults[defaultStart:] {
		s.defaults[uint64(record.meta.id)] = id
	}
	return record, nil
}

func (b *branch) prepareProviderPrograms(ctx context.Context, op *invocation, ownerID CommandID, providers []providerRecord, results []providerOutcome, active []int, selected map[CommandID]GrammarProfileID) (bool, *providerCommit, *providerPublicationError) {
	ownerDialect := b.providerDialect(op, ownerID, selected)
	for _, index := range active {
		status, output := b.validateProvider(op, ownerID, providers[index], results[index].batch, ownerDialect)
		if status != providerOutcomeReady {
			results[index].status = status
			results[index].err = errProviderBatchRejected
			results[index].output = output
		}
	}
	discard := func(index int) bool {
		return results[index].status != providerOutcomeReady
	}
	active = slices.DeleteFunc(active, discard)
	for len(active) != 0 {
		identities, staging, ok := op.prepareProviderPublication(b, ownerID)
		if !ok {
			panic("cli: accepted provider owner cannot begin publication")
		}
		root := staging.CommandByID(ownerID)
		round := providerStaging{
			candidate:   staging,
			root:        root,
			coordinates: make(map[CommandProviderID]providerPublicationCoordinates, len(active)),
			entries:     make(map[CommandEntryID]CommandProviderID),
			flags:       make(map[FlagID]CommandProviderID),
			spellings:   make(map[FlagSpellingID]CommandProviderID),
			defaults:    make(map[uint64]CommandProviderID),
		}
		var stagingRejected bool
		for _, index := range active {
			provider := providers[index]
			batch := results[index].batch
			record, err := round.stage(provider, batch, ownerDialect)
			if err != nil {
				if !errors.Is(err, errProviderBatchRejected) {
					panic("cli: validated provider batch cannot stage")
				}
				results[index].status = providerOutcomeRejected
				results[index].err = err
				results[index].output = batch.recordOutput(record)
				stagingRejected = true
				break
			}
		}
		if stagingRejected {
			active = active[:0]
			for index := range results {
				if results[index].status == providerOutcomeReady {
					active = append(active, index)
				}
			}
			continue
		}
		candidateGrammar, available, structuralRejections := staging.buildGrammarStructure()
		if !available || !candidateGrammar.Valid() || len(structuralRejections) != 0 {
			failure := providerPublicationError{
				phase: providerPreview,
				cause: errProviderBatchRejected,
			}
			return false, nil, &failure
		}
		if round.settleLexical(candidateGrammar, providers, results, active, selected) {
			active = active[:0]
			for index := range results {
				if results[index].status == providerOutcomeReady {
					active = append(active, index)
				}
			}
			continue
		}
		decision := acceptAcceptanceDecision(acceptanceBoundaryProviderBatch, nil)
		preview, err := staging.preview(decision)
		if err != nil {
			failure := providerPublicationError{
				phase: providerPreview,
				cause: err,
			}
			return false, nil, &failure
		}

		// Target settlement is provider-batch local even though targets may name
		// canonical commands contributed by peers. Reject only the batch whose
		// target/default relationship is invalid, then rebuild the canonical
		// preview so dependent peer targets see the surviving namespace.
		var rejected bool
		for _, index := range active {
			provider := providers[index]
			batch := results[index].batch
			coordinates := round.coordinates[provider.meta.id]
			for contributionIndex, raw := range batch.contributions {
				var target batchCommandTarget
				var shortcut *shortcutContribution
				switch contribution := raw.(type) {
				case commandContribution:
					continue
				case aliasContribution:
					target = contribution.target
				case shortcutContribution:
					target = contribution.target
					shortcut = &contribution
				default:
					panic("cli: validated provider contribution has invalid kind")
				}
				if rejected {
					break
				}
				targetCommand, ok := resolveProviderContributionTarget(preview, ownerID, coordinates, target, selected)
				if !ok {
					results[index].status = providerOutcomeRejected
					results[index].err = errProviderBatchRejected
					results[index].output = batch.outputLocator(contributionIndex)
					rejected = true
					break
				}
				if shortcut == nil {
					continue
				}
				if _, ok := shortcut.definition(preview, coordinates); !ok {
					results[index].status = providerOutcomeRejected
					results[index].err = errProviderBatchRejected
					results[index].output = batch.outputLocator(contributionIndex)
					rejected = true
					break
				}
				// A textual shortcut default names one flag spelling whose
				// recognition belongs to the shortcut target's canonical path.
				// Unknown scope is intrinsic authored invalidity, exactly like a
				// typed default outside the destination's authorized command.
				if !validProviderShortcutFlagDefaultScope(preview, targetCommand, *shortcut, selected) {
					results[index].status = providerOutcomeInvalid
					results[index].err = errInvalidProviderBatch
					results[index].output = batch.outputLocator(contributionIndex)
					rejected = true
					break
				}
			}
		}
		if rejected {
			active = active[:0]
			for index := range results {
				if results[index].status == providerOutcomeReady {
					active = append(active, index)
				}
			}
			continue
		}

		entryByContribution := make(map[providerContributionRef]commandEntryRef)
		for _, index := range active {
			provider := providers[index]
			entries, valid := stageProviderRelationships(staging, preview, ownerID, provider, results[index].batch, round.coordinates[provider.meta.id], selected)
			if !valid {
				panic("cli: settled provider relationships cannot stage")
			}
			for contributionIndex, entry := range entries {
				entryByContribution[providerContributionRef{
					provider: provider.meta.id,
					index:    contributionIndex,
				}] = entry
			}
		}

		commandLocalization, entryLocalization, providerEntries := providerPublicationMetadata(active, providers, results, round.coordinates, entryByContribution)
		callbacks := declarationCallbacks{}
		var acceptances []destinationAcceptance
		for _, index := range active {
			provider := providers[index]
			batch := results[index].batch
			coordinates := round.coordinates[provider.meta.id]
			providerCallbacks := batch.publishCallbacks(coordinates, preview)
			callbacks.merge(providerCallbacks)
			providerAcceptances := batch.acceptances(coordinates, preview)
			acceptances = append(acceptances, providerAcceptances...)
		}
		if err := ctx.Err(); err != nil {
			cause := context.Cause(ctx)
			failure := providerPublicationError{
				phase: providerCheckContext,
				cause: cause,
			}
			return false, nil, &failure
		}
		accepted, err := staging.acceptPublication(decision)
		if err != nil {
			failure := providerPublicationError{
				phase: providerAccept,
				cause: err,
			}
			return false, nil, &failure
		}
		declarations := accepted.declarations
		publicationGrammar := accepted.grammar
		providerPublication := freezeProviderPublication(declarations, publicationGrammar, commandLocalization, entryLocalization, providerEntries)
		commit := &providerCommit{
			analysis:     b,
			identities:   identities,
			publication:  providerPublication,
			callbacks:    callbacks,
			destinations: acceptances,
		}
		for _, entries := range providerEntries {
			if len(entries) != 0 {
				return true, commit, nil
			}
		}
		return false, commit, nil
	}
	return false, nil, nil
}

func providerPublicationMetadata(active []int, providers []providerRecord, results []providerOutcome, coordinatesByProvider map[CommandProviderID]providerPublicationCoordinates, entryByContribution map[providerContributionRef]commandEntryRef) (map[CommandID]localizationSnapshot, map[CommandEntryID]localizationSnapshot, map[CommandProviderID][]CommandEntryID) {
	commandLocalization := make(map[CommandID]localizationSnapshot)
	entryLocalization := make(map[CommandEntryID]localizationSnapshot)
	providerEntries := make(map[CommandProviderID][]CommandEntryID, len(active))
	for _, index := range active {
		provider := providers[index]
		batch := results[index].batch
		coordinates := coordinatesByProvider[provider.meta.id]
		var entries []CommandEntryID
		for recordIndex := range len(batch.declarations.order) {
			entries = append(entries, coordinates.commandEntries[recordIndex]...)
		}
		for contributionIndex := range batch.contributions {
			if entry, ok := entryByContribution[providerContributionRef{
				provider: provider.meta.id,
				index:    contributionIndex,
			}]; ok {
				entries = append(entries, entry.id)
			}
		}
		providerEntries[provider.meta.id] = entries
		if batch.localization == nil {
			continue
		}
		// Localization is validated after the complete declaration/contribution
		// candidate has been staged but before the no-fail effective-state commit.
		// Invalid localization can therefore consume neither visible declarations
		// nor the operation identity frontier.
		if !batch.localization.enabled {
			panic("cli: validated provider localization cannot be published")
		}
		localization := *batch.localization
		for recordIndex := range len(batch.declarations.order) {
			if command, ok := coordinates.command(recordIndex); ok {
				commandLocalization[command] = localization
			}
		}
		for _, entry := range entries {
			entryLocalization[entry] = localization
		}
	}
	return commandLocalization, entryLocalization, providerEntries
}

type providerContributionRef struct {
	provider CommandProviderID
	index    int
}

// providerOutputSubjects translates disposable lexical proof identities to
// authored batch contributions. It is rebuilt with the namespace proof and
// never assigns a committed ID to rejected output.
type providerOutputSubjects struct {
	entries  map[uint64]providerContributionRef
	commands map[CommandID]providerContributionRef
}

func (s providerOutputSubjects) addCommands(provider CommandProviderID, batch providerBatch, coordinates providerPublicationCoordinates) {
	for index, raw := range batch.contributions {
		if command, ok := raw.(commandContribution); ok {
			id := coordinates.mustBatchCommand(command.command)
			s.commands[id] = providerContributionRef{
				provider: provider,
				index:    index,
			}
		}
	}
	for index, record := range batch.declarations.order {
		if record.kind != declarationRecordCommand {
			continue
		}
		command := coordinates.commands[index]
		contribution := s.commands[command]
		if !contribution.provider.present() && record.commandIndex >= 0 {
			contribution = s.commands[coordinates.commands[record.commandIndex]]
			if contribution.provider.present() {
				s.commands[command] = contribution
			}
		}
		if !contribution.provider.present() {
			continue
		}
		for _, entry := range coordinates.commandEntries[index] {
			s.entries[subjectForEntry(entry)] = contribution
		}
	}
}

func (s providerOutputSubjects) forOwner(owner lexicalOwner) providerContributionRef {
	var contribution providerContributionRef
	if owner.kind == lexicalOwnerCommandEntry {
		contribution = s.entries[owner.subject]
	} else {
		contribution = s.commands[owner.command]
	}
	if contribution.provider != owner.provider {
		return providerContributionRef{}
	}
	return contribution
}

type providerLexicalDecision struct {
	disposition providerLexicalDisposition
	output      providerContributionRef
}

type providerLexicalDecisions map[CommandProviderID]providerLexicalDecision

// The public diagnostic has one optional output locator. Keep a coordinate
// only when every established rejecting fact identifies that same contribution.
func (d providerLexicalDecisions) reject(provider CommandProviderID, disposition providerLexicalDisposition, output providerContributionRef) {
	if prior := d[provider]; prior.disposition != providerLexicalAccepted {
		output = commonProviderOutput(prior.output, output)
	}
	d[provider] = providerLexicalDecision{
		disposition: disposition,
		output:      output,
	}
}

func commonProviderOutput(a, b providerContributionRef) providerContributionRef {
	if a == b {
		return a
	}
	return providerContributionRef{}
}

// stageProviderRelationships is shared by provisional validation and final
// publication. Unresolved paths remain unstaged; the namespace settlement
// owner must reject or resolve them before publication. Replacement edges are
// staged only when both endpoints have been established.
func stageProviderRelationships(draft *declarationCandidate, preview publicationPreview, owner CommandID, provider providerRecord, batch providerBatch, coordinates providerPublicationCoordinates, selected map[CommandID]GrammarProfileID) (map[int]commandEntryRef, bool) {
	entries := make(map[int]commandEntryRef)
	for index, raw := range batch.contributions {
		var target batchCommandTarget
		switch contribution := raw.(type) {
		case commandContribution:
			continue
		case aliasContribution:
			target = contribution.target
		case shortcutContribution:
			target = contribution.target
		default:
			panic("cli: validated provider contribution has invalid kind")
		}
		targetID, ok := resolveProviderContributionTarget(preview, owner, coordinates, target, selected)
		if !ok {
			continue
		}
		position := provider.meta.position
		ownerEntry := draft.CommandByID(owner)
		targetEntry := draft.CommandByID(targetID)
		entry := draft.CommandEntry(ownerEntry, targetEntry, position)
		switch contribution := raw.(type) {
		case aliasContribution:
			draft.CommandEntryGrammar(entry, CommandEntryAlias, contribution.alias.Name, true)
			presentation := snapshotPresentation(contribution.alias.Description, nil, contribution.alias.Hidden)
			draft.CommandEntryPresentation(entry, presentation, position)
			draft.CommandEntryLifecycle(entry, contribution.alias.Release, position)
		case shortcutContribution:
			definition, valid := contribution.definition(preview, coordinates)
			if !valid {
				return nil, false
			}
			draft.CommandEntryGrammar(entry, CommandEntryShortcut, contribution.shortcut.Name, true)
			presentation := snapshotPresentation(contribution.shortcut.Description, contribution.shortcut.Examples, contribution.shortcut.Hidden)
			draft.CommandEntryPresentation(entry, presentation, position)
			draft.CommandEntryLifecycle(entry, contribution.shortcut.Release, position)
			draft.CommandEntryShortcut(entry, definition, position)
		}
		entries[index] = entry
	}
	for index, raw := range batch.contributions {
		contribution, ok := raw.(shortcutContribution)
		if !ok || !contribution.replacement.valid() {
			continue
		}
		entry, entryOK := entries[index]
		replacement, replacementOK := entries[contribution.replacement.index()]
		if entryOK && replacementOK {
			draft.CommandEntryReplacement(entry, replacement, provider.meta.position)
		}
	}
	return entries, true
}

func validStagedProviderRelationships(draft *declarationCandidate, preview publicationPreview, owner CommandID, provider providerRecord, batch providerBatch, coordinates providerPublicationCoordinates, selected map[CommandID]GrammarProfileID) bool {
	// Canonical-only contributions were validated by the isolated declaration
	// trial. stageProviderRelationships does not create any records for them.
	// Avoid copying the entire canonical namespace merely to find no entries.
	relationship := func(raw batchContribution) bool {
		_, canonical := raw.(commandContribution)
		return !canonical
	}
	if !slices.ContainsFunc(batch.contributions, relationship) {
		return true
	}
	grammar, ok := preview.Grammar()
	if !ok {
		panic("cli: staged provider relationships have no grammar")
	}
	// The trial shares canonical target identities but owns all new identity
	// allocations. Only this provider's explicit relationships enter it.
	ids := operationIDs{
		declarationIdentities: draft.ids,
	}
	forkedDeclarations := ids.ForkDeclarations()
	trial := newPublicationCandidate(draft.input, grammar, draft.application, forkedDeclarations)
	entries, valid := stageProviderRelationships(trial, preview, owner, provider, batch, coordinates, selected)
	if !valid {
		return false
	}
	if len(entries) == 0 {
		return true
	}
	decision := acceptAcceptanceDecision(acceptanceBoundaryProviderBatch, nil)
	accepted, err := trial.validateWithDeferredNamespace(decision, owner)
	if err != nil {
		return false
	}
	frozenTrialRecords := freezeStaticRecords(trial.input)
	return validateAcceptedTopology(frozenTrialRecords, accepted) == nil
}

// settleLexical consumes the same effective lexical ownership
// facts as static declaration acceptance. Conflicts are attributed to the
// provider batches that introduce a rejectable declaration. Static authority
// remains settled, intrinsically invalid batches stay local, and genuine peer
// conflicts settle together. The caller rebuilds after each elimination.
func (s *providerStaging) settleLexical(grammar grammarModel, providers []providerRecord, results []providerOutcome, active []int, selected map[CommandID]GrammarProfileID) bool {
	owner := s.root.id
	// A resolved relationship must satisfy the common declaration validator
	// before its spelling participates in shared collision settlement. Target
	// paths that are still ambiguous are deferred until the next round.
	preview := s.candidate.candidateRelationships(grammar)
	var invalid bool
	for _, index := range active {
		provider := providers[index]
		if !validStagedProviderRelationships(s.candidate, preview, owner, provider, results[index].batch, s.coordinates[provider.meta.id], selected) {
			results[index].status = providerOutcomeInvalid
			results[index].err = errProviderBatchRejected
			invalid = true
		}
	}
	if invalid {
		return true
	}
	scheme := s.candidate.application.release
	ranks, rankRejections := lifecycleBoundaryRanks(scheme, s.candidate.input)
	if len(rankRejections) != 0 {
		panic("cli: validated provider lifecycle boundaries became invalid")
	}
	index := newOwnershipIndex(grammar, s.candidate.input, scheme, ranks)
	index.entryProviders = s.entries
	index.flagProviders = s.flags
	index.spellingProviders = s.spellings
	dialect := effectiveProviderDialect(grammar, owner, selected)

	targets := providerTargetDependencies{
		suppliers: make(map[CommandProviderID][]providerTargetSupplier),
	}
	var explicitOwners []lexicalOwner
	outputSubjects := providerOutputSubjects{
		entries:  make(map[uint64]providerContributionRef),
		commands: make(map[CommandID]providerContributionRef),
	}
	var relationshipOrdinal uint64
	for _, activeIndex := range active {
		provider := providers[activeIndex].meta.id
		providerRecord := providers[activeIndex]
		batch := results[activeIndex].batch
		outputSubjects.addCommands(provider, batch, s.coordinates[provider])
		for contributionIndex, raw := range batch.contributions {
			contributionRef := providerContributionRef{
				provider: provider,
				index:    contributionIndex,
			}
			var target batchCommandTarget
			var name string
			var life ReleaseLifecycle
			switch contribution := raw.(type) {
			case commandContribution:
				// Canonical commands and inline aliases are already staged and
				// attributed through the grammar record identities.
				continue
			case aliasContribution:
				target, name, life = contribution.target, contribution.alias.Name, contribution.alias.Release
			case shortcutContribution:
				target, name, life = contribution.target, contribution.shortcut.Name, contribution.shortcut.Release
			}
			relationshipOrdinal++
			match := resolveProviderTargetInGrammar(grammar, owner, s.coordinates[provider], target, selected)
			switch match.resolution {
			case providerTargetMissing:
				// Removal cannot create a canonical path that does not exist.
				// Discard the whole batch before it can poison a valid peer.
				targets.missing = append(targets.missing, contributionRef)
				continue
			case providerTargetAmbiguous:
				ambiguity, ok := classifyProviderTargetAmbiguity(grammar, contributionRef, match, target, selected, s.entries)
				if !ok {
					targets.missing = append(targets.missing, contributionRef)
					continue
				}
				targets.ambiguities = append(targets.ambiguities, ambiguity)
				continue
			case providerTargetResolved:
			}
			for _, entry := range match.roots {
				if supplier, staged := s.entries[entry]; staged {
					targets.suppliers[provider] = append(targets.suppliers[provider], providerTargetSupplier{
						provider:     supplier,
						contribution: contributionRef,
					})
				}
			}
			conditions, ok := index.pathConditions(owner)
			if !ok {
				continue
			}
			var compatible bool
			conditions, compatible = conditions.withProfile(owner, selected[owner])
			if !compatible {
				continue
			}
			if targetConditions, ok := index.targetConditions(owner, match.command); ok {
				merged, compatible := conditions.intersect(targetConditions)
				if !compatible {
					continue
				}
				conditions = merged
			}
			if interval, ok := index.interval(life); ok {
				restriction := ownershipConditions{
					lifecycle: interval,
				}
				merged, compatible := conditions.intersect(restriction)
				if !compatible {
					continue
				}
				conditions = merged
			}
			if !conditions.satisfies(selected) {
				continue
			}
			subject := providerRelationshipSubject(relationshipOrdinal)
			outputSubjects.entries[subject] = contributionRef
			language := fixedNameLanguage(name, dialect.commandNormalization, dialect.commandMatching)
			ordinary := !isHyphenLeadingToken(name)
			explicitOwner := lexicalOwner{
				subject:    subject,
				order:      providerRecord.meta.position,
				position:   providerRecord.meta.position,
				provider:   provider,
				command:    owner,
				scope:      owner,
				group:      lexicalGroupCommand,
				kind:       lexicalOwnerCommandEntry,
				language:   language,
				conditions: conditions,
				canonical:  false,
				ordinary:   ordinary,
			}
			explicitOwners = append(explicitOwners, explicitOwner)
		}
	}
	owners := collectLexicalOwners(index, selected, 0)
	owners = append(owners, explicitOwners...)
	conflicts := proveLexicalConflicts(index, owners)
	clusterConflicts := proveClusterConflicts(index, owners)
	conflicts = append(conflicts, clusterConflicts...)
	proofConflicts := proofConflictsFromDefaults(s.candidate, s.defaults, outputSubjects)
	rejections, invalidProviders := providerConflictSettlement(conflicts, proofConflicts, targets, outputSubjects)
	dispositions := make(providerLexicalDecisions, len(active))
	for provider := range invalidProviders {
		dispositions.reject(provider, providerLexicalRejectedInvalid, providerContributionRef{})
	}
	if len(targets.missing) != 0 {
		for _, contribution := range targets.missing {
			if _, invalid := invalidProviders[contribution.provider]; !invalid {
				dispositions.reject(contribution.provider, providerLexicalRejectedTarget, contribution)
			}
		}
		propagateProviderSupplierLoss(providers, active, dispositions, targets.suppliers)
		applyProviderDispositions(providers, results, active, dispositions)
		return true
	}
	var direct bool
	for _, rejection := range rejections {
		_, leftInvalid := invalidProviders[rejection.left]
		_, rightInvalid := invalidProviders[rejection.right]
		if leftInvalid || rightInvalid {
			continue
		}
		if rejection.staticConflict {
			dispositions.reject(rejection.left, providerLexicalRejectedStatic, rejection.leftOutput)
			direct = true
		}
	}
	if len(invalidProviders) != 0 || direct {
		propagateProviderSupplierLoss(providers, active, dispositions, targets.suppliers)
		applyProviderDispositions(providers, results, active, dispositions)
		return true
	}
	for _, rejectionIndex := range settledProviderRejections(rejections, targets.suppliers) {
		rejection := rejections[rejectionIndex]
		_, leftInvalid := invalidProviders[rejection.left]
		_, rightInvalid := invalidProviders[rejection.right]
		if leftInvalid || rightInvalid {
			continue
		}
		if rejection.right.present() {
			dispositions.reject(rejection.left, providerLexicalRejectedPeer, rejection.leftOutput)
			dispositions.reject(rejection.right, providerLexicalRejectedPeer, rejection.rightOutput)
			continue
		}
		if rejection.staticConflict {
			dispositions.reject(rejection.left, providerLexicalRejectedStatic, rejection.leftOutput)
			continue
		}
		dispositions.reject(rejection.left, providerLexicalRejectedTarget, rejection.leftOutput)
	}
	propagateProviderSupplierLoss(providers, active, dispositions, targets.suppliers)
	applyProviderDispositions(providers, results, active, dispositions)
	for _, activeIndex := range active {
		switch dispositions[providers[activeIndex].meta.id].disposition {
		case providerLexicalAccepted:
			continue
		default:
			return true
		}
	}
	return false
}

func providerRelationshipSubject(ordinal uint64) uint64 {
	if ordinal == 0 || ordinal >= 1<<56 {
		panic("cli: provider relationship ordinal exceeds proof identity space")
	}
	return 7<<56 | ordinal
}

func proofConflictsFromDefaults(draft *declarationCandidate, defaultOwners map[uint64]CommandProviderID, outputs providerOutputSubjects) []providerSettlementRejection {
	facts := draft.validateProofInvariants()
	if len(facts) == 0 {
		return nil
	}
	coordinates := make(map[uint64]providerContributionRef, len(defaultOwners))
	for _, record := range draft.input.Defaults[draft.base.defaults:] {
		id := uint64(record.meta.id)
		output := outputs.commands[record.target]
		if output.provider == defaultOwners[id] {
			coordinates[id] = output
		}
	}
	var proofConflicts []providerSettlementRejection
	for _, rejection := range facts {
		left, right := defaultOwners[rejection.Subject], defaultOwners[rejection.Related]
		if left.present() && right.present() && left != right {
			proofConflicts = append(proofConflicts, providerSettlementRejection{
				left:        left,
				right:       right,
				leftOutput:  coordinates[rejection.Subject],
				rightOutput: coordinates[rejection.Related],
			})
		}
	}
	return proofConflicts
}

// A root is either fixed in this round (static or from the relationship's
// own batch), or removable only with its entire supplying batch. A retained
// root must be the sole remaining root and have an exact unique suffix.
type providerRootAlternative struct {
	supplier CommandProviderID
	suffixOK bool
}

// providerAmbiguityFrontier returns the union of peer removals that occur
// in at least one feasible unique-root resolution. Settlement consumes this
// frontier only to wait for a possible change, and then rebuilds the namespace.
// It does not treat this union as mandatory suppliers or a resolved path.
// The bool distinguishes a missing unique suffix from an irreducible ambiguity.
func providerAmbiguityFrontier(owner CommandProviderID, alternatives []providerRootAlternative) ([]CommandProviderID, bool) {
	type supplierRoots struct {
		count    int
		suffixOK bool
	}
	peers := make(map[CommandProviderID]supplierRoots)
	fixed := supplierRoots{}
	var anyUnique bool
	for _, root := range alternatives {
		anyUnique = anyUnique || root.suffixOK
		if !root.supplier.present() || root.supplier == owner {
			fixed.count++
			fixed.suffixOK = fixed.suffixOK || root.suffixOK
			continue
		}
		group := peers[root.supplier]
		group.count++
		group.suffixOK = group.suffixOK || root.suffixOK
		peers[root.supplier] = group
	}
	if !anyUnique {
		return nil, false
	}
	if fixed.count > 1 || fixed.count == 1 && !fixed.suffixOK {
		return nil, true
	}
	var sole CommandProviderID
	if fixed.count == 0 {
		var candidates int
		for supplier, group := range peers {
			if group.count == 1 && group.suffixOK {
				candidates++
				sole = supplier
			}
		}
		if candidates == 0 {
			return nil, true
		}
		if candidates > 1 {
			sole = 0
		}
	}
	var frontier []CommandProviderID
	for supplier := range peers {
		if supplier != sole {
			frontier = append(frontier, supplier)
		}
	}
	slices.Sort(frontier)
	return frontier, true
}

func classifyProviderTargetAmbiguity(grammar grammarModel, contribution providerContributionRef, match providerTargetMatch, target batchCommandTarget, selected map[CommandID]GrammarProfileID, entryOwners map[CommandEntryID]CommandProviderID) (providerTargetAmbiguity, bool) {
	fact := providerTargetAmbiguity{
		contribution: contribution,
	}
	path, ok := providerTargetPath(target)
	if !ok || len(path) == 0 {
		return fact, false
	}
	alternatives := make([]providerRootAlternative, 0, len(match.roots))
	for _, root := range match.roots {
		suffixOK := providerRootUniqueSuffix(grammar, root, path[1:], selected)
		alternative := providerRootAlternative{
			supplier: entryOwners[root],
			suffixOK: suffixOK,
		}
		alternatives = append(alternatives, alternative)
	}
	fact.removable, ok = providerAmbiguityFrontier(contribution.provider, alternatives)
	return fact, ok
}

func providerTargetPath(target batchCommandTarget) (CommandPath, bool) {
	if path, ok := target.(pathTarget); ok {
		return path.path, true
	}
	return nil, false
}

func providerRootUniqueSuffix(grammar grammarModel, root CommandEntryID, suffix CommandPath, selected map[CommandID]GrammarProfileID) bool {
	if len(suffix) == 0 {
		return true
	}
	entry, ok := grammarEntryForID(grammar, root)
	if !ok {
		return false
	}
	match := resolveCanonicalProviderPath(grammar, entry.target, suffix, selected)
	return match.resolution == providerTargetResolved
}

func grammarEntryForID(grammar grammarModel, id CommandEntryID) (commandEntryGrammar, bool) {
	for _, entry := range grammar.commandEntries {
		if entry.id == id {
			return entry, true
		}
	}
	return commandEntryGrammar{}, false
}

func providerConflictSettlement(conflicts []lexicalConflict, proofConflicts []providerSettlementRejection, targets providerTargetDependencies, outputs providerOutputSubjects) ([]providerSettlementRejection, map[CommandProviderID]struct{}) {
	invalid := make(map[CommandProviderID]struct{})
	for _, conflict := range conflicts {
		roles := lexicalConflictRoles(conflict, outputs)
		seen := make(map[CommandProviderID]struct{})
		for _, role := range roles {
			if !role.provider.present() {
				continue
			}
			if _, duplicate := seen[role.provider]; duplicate {
				invalid[role.provider] = struct{}{}
			}
			seen[role.provider] = struct{}{}
		}
	}
	rejections := append([]providerSettlementRejection(nil), proofConflicts...)
	seen := make(map[providerSettlementKey]int)
	add := func(rejection providerSettlementRejection) {
		key := providerSettlementKey{
			left:   rejection.left,
			right:  rejection.right,
			static: rejection.staticConflict,
		}
		if index, duplicate := seen[key]; duplicate {
			// The canonical conflict has the same rejected participants and
			// weakens only the own-ambiguity prerequisite. It subsumes the
			// noncanonical conflict for this settlement round.
			prior := &rejections[index]
			switch {
			case prior.canonical == rejection.canonical:
				prior.leftOutput = commonProviderOutput(prior.leftOutput, rejection.leftOutput)
				prior.rightOutput = commonProviderOutput(prior.rightOutput, rejection.rightOutput)
			case rejection.canonical:
				*prior = rejection
			}
			return
		}
		seen[key] = len(rejections)
		rejections = append(rejections, rejection)
	}
	for _, conflict := range conflicts {
		roles := lexicalConflictRoles(conflict, outputs)
		var participatingInvalid bool
		for _, role := range roles {
			if _, exists := invalid[role.provider]; exists {
				participatingInvalid = true
			}
		}
		if participatingInvalid {
			continue
		}
		for leftIndex := range roles {
			for rightIndex := leftIndex + 1; rightIndex < len(roles); rightIndex++ {
				left, right := roles[leftIndex], roles[rightIndex]
				switch {
				case !left.provider.present() && !right.provider.present():
					continue
				case !left.provider.present():
					conflict := providerSettlementRejection{
						left:           right.provider,
						leftOutput:     right.output,
						staticConflict: true,
					}
					add(conflict)
				case !right.provider.present():
					conflict := providerSettlementRejection{
						left:           left.provider,
						leftOutput:     left.output,
						staticConflict: true,
					}
					add(conflict)
				default:
					a, b := left, right
					if a.provider > b.provider {
						a, b = b, a
					}
					conflict := providerSettlementRejection{
						left:        a.provider,
						right:       b.provider,
						leftOutput:  a.output,
						rightOutput: b.output,
						canonical:   left.canonical && right.canonical,
					}
					add(conflict)
				}
			}
		}
	}
	for _, ambiguity := range targets.ambiguities {
		if _, exists := invalid[ambiguity.contribution.provider]; exists {
			continue
		}
		// Each explicit relationship keeps its own fact. These facts are not
		// passed through the collision-pair deduplicator.
		rejections = append(rejections, providerSettlementRejection{
			left:               ambiguity.contribution.provider,
			leftOutput:         ambiguity.contribution,
			ambiguousSuppliers: ambiguity.removable,
		})
	}
	return rejections, invalid
}

type lexicalConflictRole struct {
	provider  CommandProviderID
	canonical bool
	output    providerContributionRef
}

func lexicalConflictRoles(conflict lexicalConflict, outputs providerOutputSubjects) []lexicalConflictRole {
	direct := conflict.direct
	if len(direct) == 0 {
		direct = conflict.participants
	}
	if !conflict.cluster {
		roles := make([]lexicalConflictRole, 0, len(direct))
		for _, owner := range direct {
			output := outputs.forOwner(owner)
			role := lexicalConflictRole{
				provider:  owner.provider,
				canonical: owner.canonical,
				output:    output,
			}
			roles = append(roles, role)
		}
		return roles
	}
	competitor := lexicalConflictRole{}
	if len(direct) != 0 {
		output := outputs.forOwner(direct[0])
		competitor = lexicalConflictRole{
			provider:  direct[0].provider,
			canonical: direct[0].canonical,
			output:    output,
		}
	}
	result := []lexicalConflictRole{
		competitor,
		{
			provider:  conflict.supportProvider,
			canonical: true,
		},
	}
	return result
}

type providerSettlementKey struct {
	left   CommandProviderID
	right  CommandProviderID
	static bool
}

// propagateProviderSupplierLoss applies the mandatory target dependency graph
// before a rebuild. A provider whose exact resolved target requires a supplier
// already rejected in this round cannot publish that target. Ambiguity
// frontiers are intentionally absent from the mandatory map; those facts still
// require namespace rederivation.
func propagateProviderSupplierLoss(providers []providerRecord, active []int, dispositions providerLexicalDecisions, suppliers map[CommandProviderID][]providerTargetSupplier) {
	var propagated []CommandProviderID
	for {
		var changed bool
		for _, index := range active {
			provider := providers[index].meta.id
			if dispositions[provider].disposition != providerLexicalAccepted {
				continue
			}
			for _, supplier := range suppliers[provider] {
				if supplier.provider.present() && dispositions[supplier.provider].disposition != providerLexicalAccepted {
					dispositions.reject(provider, providerLexicalRejectedTarget, supplier.contribution)
					propagated = append(propagated, provider)
					changed = true
					break
				}
			}
		}
		if !changed {
			break
		}
	}
	// Collect every established lost relationship after the closure, not merely
	// whichever supplier was visited first. Multiple distinct subjects have no
	// truthful singular locator.
	for _, provider := range propagated {
		for _, supplier := range suppliers[provider] {
			if supplier.provider != provider && dispositions[supplier.provider].disposition != providerLexicalAccepted {
				dispositions.reject(provider, providerLexicalRejectedTarget, supplier.contribution)
			}
		}
	}
}

func applyProviderDispositions(providers []providerRecord, results []providerOutcome, active []int, dispositions providerLexicalDecisions) {
	for _, index := range active {
		decision := dispositions[providers[index].meta.id]
		switch decision.disposition {
		case providerLexicalAccepted:
			continue
		case providerLexicalRejectedInvalid:
			results[index].status = providerOutcomeInvalid
		default:
			results[index].status = providerOutcomeRejected
		}
		results[index].err = errProviderBatchRejected
		if decision.output.provider.present() {
			results[index].output = results[index].batch.outputLocator(decision.output.index)
		}
	}
}

func effectiveProviderDialect(grammar grammarView, owner CommandID, selected map[CommandID]GrammarProfileID) dialect {
	if profile := selected[owner]; profile.present() {
		dialect, ok := grammar.ProfileDialect(profile)
		if !ok {
			panic("cli: provider owner profile has no effective dialect")
		}
		return dialect
	}
	dialect, ok := grammar.Dialect(owner)
	if !ok {
		panic("cli: provider owner has no effective dialect")
	}
	return dialect
}

func (b *branch) providerDialect(operation *invocation, owner CommandID, selected map[CommandID]GrammarProfileID) dialectInput {
	grammar, ok := operationGrammarScope(operation, b, selected)
	if !ok {
		panic("cli: provider publication has no effective grammar")
	}
	dialect := effectiveProviderDialect(grammar, owner, selected)
	endOfOptions := dialect.EndOfOptions()
	input := dialectInput{
		CommandMatching:      dialect.commandMatching,
		CommandNormalization: dialect.commandNormalization,
		FlagMatching:         dialect.flagMatching,
		FlagNormalization:    dialect.flagNormalization,
		FlagOrder:            dialect.flagOrder,
		ShortClustering:      dialect.shortClustering,
		DashlessFlags:        dialect.dashlessFlags,
		DefaultFlagPlacement: dialect.defaultFlagPlacement,
		EndOfOptions:         endOfOptions,
		ResponseFiles:        dialect.responseFiles,
	}
	if !validDialectInput(input) {
		panic("cli: provider publication owner has invalid dialect")
	}
	return input
}

func (s *batchStaging) coordinates() providerPublicationCoordinates {
	declarations := s.declarations
	coordinates := providerPublicationCoordinates{
		commands:          make([]CommandID, len(s.slots)),
		commandEntries:    make([][]CommandEntryID, len(s.slots)),
		batchCommands:     make(map[batchCommandRef]CommandID),
		batchDestinations: make(map[batchDestinationRef]ValueID),
		batchFlags:        make(map[batchFlagRef]FlagID),
		batchArguments:    make(map[batchArgumentTermRef]ArgumentTermID),
		batchProviders:    make(map[batchProviderRef]CommandProviderID),
	}
	for index, slot := range s.slots {
		commandID := slot.command.id
		if commandID.present() {
			coordinates.commands[index] = commandID
		}
		if len(slot.commandEntries) != 0 {
			entries := make([]CommandEntryID, 0, len(slot.commandEntries))
			for _, entry := range slot.commandEntries {
				entryID := entry.id
				if entryID.present() {
					entries = append(entries, entryID)
				}
			}
			coordinates.commandEntries[index] = entries
		}
	}
	for staged, accepted := range s.destinations {
		acceptedID := accepted.id
		if acceptedID.present() {
			coordinates.batchDestinations[staged] = acceptedID
		}
	}
	for recordIndex, entry := range declarations.order {
		slot := s.mustSlot(recordIndex)
		switch entry.kind {
		case declarationRecordCommand:
			commandID := slot.command.id
			if commandID.present() {
				coordinates.batchCommands[batchRefAt[batchCommand](entry.familyIndex)] = commandID
			}
		case declarationRecordFlag:
			flagID := slot.flag.id
			if flagID.present() {
				coordinates.batchFlags[batchRefAt[batchFlag](entry.familyIndex)] = flagID
			}
		case declarationRecordArgumentTerm:
			argumentTermID := slot.argumentTerm.id
			if argumentTermID.present() {
				coordinates.batchArguments[batchRefAt[batchArgumentTerm](entry.familyIndex)] = argumentTermID
			}
		case declarationRecordProvider:
			providerID := slot.provider.id
			if providerID.present() {
				coordinates.batchProviders[batchRefAt[batchProvider](entry.familyIndex)] = providerID
			}
		default:
		}
	}
	return coordinates
}

func (b providerBatch) publishCallbacks(coordinates providerPublicationCoordinates, preview publicationPreview) declarationCallbacks {
	if len(b.callbacks.valueDomains) != len(b.declarations.valueDomains) {
		panic("cli: validated provider value-domain callback custody is misaligned")
	}
	var expectedProducerCallbacks int
	for ref, id := range coordinates.batchDestinations {
		destination, ok := preview.Destination(id)
		if !ok || destination.meta.id != id {
			panic("cli: published provider destination cannot be resolved for callback custody")
		}
		for index, producer := range destination.producers {
			key := batchValueProducerKey{
				destination: ref,
				index:       index,
			}
			callback, exists := b.callbacks.valueProducers[key]
			if producer.kind == declaredProducerKindDefault {
				if exists {
					panic("cli: validated provider static producer has callback custody")
				}
				continue
			}
			expectedProducerCallbacks++
			if !exists || callback == nil {
				panic("cli: validated provider value-producer callback custody is incomplete")
			}
		}
	}
	if len(b.callbacks.valueProducers) != expectedProducerCallbacks {
		panic("cli: validated provider value-producer callback custody is misaligned")
	}

	callbacks := declarationCallbacks{
		valueProducers: make(map[valueProducerKey]valueProducer, len(b.callbacks.valueProducers)),
		completions: completionCallbacks{
			flags:     make(map[FlagID]completionCallback, len(b.callbacks.completions.flags)),
			arguments: make(map[ArgumentTermID]completionCallback, len(b.callbacks.completions.arguments)),
		},
		valueDomains:     append([]dynamicDomainEvaluator(nil), b.callbacks.valueDomains...),
		commandProviders: make(map[CommandProviderID]commandProviderFunc, len(b.callbacks.commandProviders)),
	}
	for key, callback := range b.callbacks.valueProducers {
		destination := coordinates.mustBatchDestination(key.destination)
		if callback == nil || key.index < 0 {
			panic("cli: validated provider value-producer callback cannot be published")
		}
		callbacks.valueProducers[valueProducerKey{
			destination: destination,
			index:       key.index,
		}] = callback
	}
	for ref, callback := range b.callbacks.completions.flags {
		id := coordinates.mustBatchFlag(ref)
		if !callback.present() {
			panic("cli: validated provider completion callback cannot be published")
		}
		callbacks.completions.flags[id] = callback
	}
	for ref, callback := range b.callbacks.completions.arguments {
		id := coordinates.mustBatchArgument(ref)
		if !callback.present() {
			panic("cli: validated provider completion callback cannot be published")
		}
		callbacks.completions.arguments[id] = callback
	}
	for ref, callback := range b.callbacks.commandProviders {
		id := coordinates.mustBatchProvider(ref)
		if callback == nil {
			panic("cli: validated provider callback cannot be published")
		}
		callbacks.commandProviders[id] = callback
	}
	return callbacks
}

func (b providerBatch) acceptances(coordinates providerPublicationCoordinates, preview publicationPreview) []destinationAcceptance {
	acceptances := make([]destinationAcceptance, 0, len(b.bindings))
	for _, binding := range b.bindings {
		id := coordinates.mustBatchDestination(binding.destination)
		if binding.handle == nil {
			panic("cli: validated provider destination binding cannot be published")
		}
		record, ok := preview.Destination(id)
		if !ok || record.meta.id != id {
			panic("cli: published provider destination cannot be resolved")
		}
		definition, ok := record.Definition()
		if !ok {
			panic("cli: published provider destination has no definition")
		}
		binding.handle.snapshot = definition.Snapshot
		identity := acceptedDestinationIdentity{
			birth: record.birth,
			scope: b.scope,
			id:    id,
		}
		acceptance := prepareDestinationAcceptance(binding.handle, identity)
		acceptances = append(acceptances, acceptance)
	}
	return acceptances
}

type providerTargetResolution uint8

const (
	providerTargetMissing providerTargetResolution = iota
	providerTargetAmbiguous
	providerTargetResolved
)

type providerTargetMatch struct {
	command    CommandID
	resolution providerTargetResolution
	// Root canonical entries identify the batch suppliers of the complete
	// candidate path, including ambiguous prefixes that may disappear.
	roots []CommandEntryID
}

func resolveProviderContributionTarget(preview publicationPreview, owner CommandID, coordinates providerPublicationCoordinates, target batchCommandTarget, selected map[CommandID]GrammarProfileID) (CommandID, bool) {
	grammar, ok := preview.Grammar()
	if !ok {
		return CommandID(0), false
	}
	match := resolveProviderTargetInGrammar(grammar, owner, coordinates, target, selected)
	return match.command, match.resolution == providerTargetResolved
}

func resolveProviderTargetInGrammar(grammar grammarModel, owner CommandID, coordinates providerPublicationCoordinates, target batchCommandTarget, selected map[CommandID]GrammarProfileID) providerTargetMatch {
	switch target := target.(type) {
	case localCommandTarget:
		command := coordinates.mustBatchCommand(target.command)
		match := providerTargetMatch{
			command:    command,
			resolution: providerTargetResolved,
		}
		return match
	case pathTarget:
		return resolveCanonicalProviderPath(grammar, owner, target.path, selected)
	default:
		panic("cli: validated provider contribution has invalid command target")
	}
}

// Authored paths use exact declared names, not invocation normalization.
// Examine every matching prefix: ambiguity cannot hide a missing descendant.
// Preserve the possible root suppliers so settlement can discard dependent
// batches before their other spellings enter peer conflict arbitration.
func resolveCanonicalProviderPath(grammar grammarModel, owner CommandID, path []string, selected map[CommandID]GrammarProfileID) providerTargetMatch {
	match := providerTargetMatch{
		resolution: providerTargetMissing,
	}
	if len(path) == 0 {
		return match
	}
	frontier := []CommandID{owner}
	var ambiguous bool
	for depth, part := range path {
		var next []CommandID
		for _, current := range frontier {
			for _, entry := range grammar.entriesByParent[current] {
				if entry.kind != CommandEntryCanonical {
					continue
				}
				if !grammarProfileApplies(selected, current, entry.profile) {
					continue
				}
				if entry.name != part {
					continue
				}
				next = append(next, entry.target)
				if depth == 0 {
					match.roots = append(match.roots, entry.id)
				}
			}
		}
		if len(next) == 0 {
			return match
		}
		ambiguous = ambiguous || len(next) > 1
		frontier = next
	}
	if ambiguous {
		match.resolution = providerTargetAmbiguous
	} else {
		match.command, match.resolution = frontier[0], providerTargetResolved
	}
	return match
}

func providerShortcutDestinationID(coordinates providerPublicationCoordinates, target batchDestinationTarget) ValueID {
	switch target := target.(type) {
	case localDestinationTarget:
		return coordinates.mustBatchDestination(target.destination)
	case destinationBinding:
		if !target.id.present() || !target.scope.valid() {
			panic("cli: validated provider shortcut destination has invalid identity")
		}
		return target.id
	default:
		panic("cli: validated provider shortcut destination has invalid kind")
	}
}

// validProviderShortcutFlagDefaultScope proves that every textual shortcut
// default names one exact flag spelling recognized on the target's canonical
// path. Recognition authority includes selected grammar profiles, so a default
// authored only for an inactive spelling is intrinsic batch invalidity rather
// than a later unsupported value analysis.
func validProviderShortcutFlagDefaultScope(preview publicationPreview, target CommandID, contribution shortcutContribution, selected map[CommandID]GrammarProfileID) bool {
	if len(contribution.defaults) == 0 {
		return true
	}
	grammar, ok := preview.Grammar()
	if !ok {
		return false
	}
	path, ok := providerCommandPath(grammar, target, selected)
	if !ok {
		return false
	}
	dialect, ok := grammar.Dialect(target)
	if !ok {
		return false
	}
	for _, raw := range contribution.defaults {
		value, ok := raw.(flagDefault)
		if !ok {
			continue
		}
		match := matchSelectedPathFlag(grammar, path, dialect, value.spelling)
		if !match.found {
			return false
		}
		if match.ambiguous {
			return false
		}
		if match.match != nameMatchKindExact {
			return false
		}
		if !match.flag.id.present() {
			return false
		}
		if !match.spelling.id.present() {
			return false
		}
	}
	return true
}

// providerCommandPath finds the exact canonical root-to-target command path for
// the currently selected profiles. Validation and resolution must use the same
// full path; a provider-local suffix would hide applicable ancestor flags.
// Command identity is a tree, so a visited set prevents provider-local cycles.
func providerCommandPath(grammar grammarModel, target CommandID, selected map[CommandID]GrammarProfileID) ([]CommandID, bool) {
	if !grammar.root.present() || !target.present() {
		return nil, false
	}
	if grammar.root == target {
		return []CommandID{grammar.root}, true
	}
	type frontier struct {
		command CommandID
		path    []CommandID
	}
	seen := map[CommandID]struct{}{grammar.root: {}}
	pending := []frontier{{
		command: grammar.root,
		path:    []CommandID{grammar.root},
	}}
	for len(pending) != 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for _, entry := range grammar.entriesByParent[current.command] {
			if entry.kind != CommandEntryCanonical || !grammarProfileApplies(selected, current.command, entry.profile) {
				continue
			}
			if _, duplicate := seen[entry.target]; duplicate {
				continue
			}
			seen[entry.target] = struct{}{}
			path := append(append(make([]CommandID, 0, len(current.path)+1), current.path...), entry.target)
			if entry.target == target {
				return path, true
			}
			pending = append(pending, frontier{
				command: entry.target,
				path:    path,
			})
		}
	}
	return nil, false
}

func (c shortcutContribution) definition(preview publicationPreview, coordinates providerPublicationCoordinates) (shortcutDefinition, bool) {
	defaults := make([]shortcutDefault, 0, len(c.defaults))
	for _, value := range c.defaults {
		switch value := value.(type) {
		case destinationDefault:
			sensitive, ok := producerSensitivity(value.source)
			if !ok {
				panic("cli: validated provider shortcut default has invalid source")
			}
			id := providerShortcutDestinationID(coordinates, value.destination)
			record, ok := preview.Destination(id)
			if bound, external := value.destination.(destinationBinding); external && (!ok || record.birth != bound.birth) {
				return shortcutDefinition{}, false
			}
			if !ok {
				panic("cli: validated provider shortcut destination is absent from publication")
			}
			definition, ok := record.Definition()
			if !ok {
				panic("cli: validated provider shortcut destination has no definition")
			}
			if !validDeclaredContribution(definition, value.value) {
				switch value.destination.(type) {
				case destinationBinding:
					return shortcutDefinition{}, false
				case localDestinationTarget:
					panic("cli: validated local provider shortcut default is outside its destination domain")
				default:
					panic("cli: validated provider shortcut default has invalid destination kind")
				}
			}
			defaultValue := shortcutDefault{
				payload: shortcutDestinationDefault{
					destination: id,
					value:       value.value,
				},
				sensitive: sensitive,
			}
			defaults = append(defaults, defaultValue)
		case flagDefault:
			sensitive, ok := producerSensitivity(value.source)
			if !ok {
				panic("cli: validated provider flag default is invalid")
			}
			if value.spelling == "" {
				panic("cli: validated provider flag default is invalid")
			}
			if len(value.values) == 0 {
				panic("cli: validated provider flag default is invalid")
			}
			clonedValues := slices.Clone(value.values)
			flagPayload := shortcutFlagDefault{
				spelling: value.spelling,
				values:   clonedValues,
			}
			defaultValue := shortcutDefault{
				payload:   flagPayload,
				sensitive: sensitive,
			}
			defaults = append(defaults, defaultValue)
		default:
			panic("cli: validated provider shortcut default has invalid kind")
		}
	}
	sensitive, ok := producerSensitivity(c.source)
	if !ok {
		panic("cli: validated provider shortcut has invalid source")
	}
	clonedArgs := slices.Clone(c.shortcut.Args)
	clonedAppendArgs := slices.Clone(c.shortcut.AppendArgs)
	definition := shortcutDefinition{
		args:       clonedArgs,
		appendArgs: clonedAppendArgs,
		defaults:   defaults,
		sensitive:  sensitive,
	}
	if !definition.HasContribution() {
		target, ok := c.target.(pathTarget)
		if !ok || len(target.path) < 2 {
			panic("cli: validated provider shortcut has no contribution")
		}
	}
	return definition, true
}

func (s providerOutcomeStatus) diagnosticCode() (DiagnosticCode, bool) {
	switch s {
	case providerOutcomeBuilderMisuse:
		return DiagnosticBuilderMisuse, true
	case providerOutcomeRejected, providerOutcomeInvalid:
		return DiagnosticInvalidCommandBatch, true
	case providerOutcomeFailed:
		return DiagnosticCommandProviderFailure, true
	case providerOutcomeCanceled:
		return DiagnosticCommandProviderCancellation, true
	default:
		return "", false
	}
}

func providerMaterializationDiagnostic(owner CommandID, outcome providerOutcome) (diagnostic, bool) {
	code, ok := outcome.status.diagnosticCode()
	if !ok {
		return diagnostic{}, false
	}
	item := diagnostic{
		Code:           string(code),
		Command:        owner,
		Provider:       outcome.provider,
		ProviderOutput: outcome.output,
	}
	return item, true
}

// Collect only settled failures. Namespace prerequisites belong to the union
// settlement, not to each blocked provider or the current value population.
func providerMaterializationFailures(namespaces map[CommandID]providerNamespaceOutcome) materializationFailures {
	owners := make([]CommandID, 0, len(namespaces))
	for owner := range namespaces {
		owners = append(owners, owner)
	}
	slices.Sort(owners)
	var failures materializationFailures
	for _, owner := range owners {
		namespace := namespaces[owner]
		for _, outcome := range namespace.results {
			failures.direct = appendError(failures.direct, outcome.err)
		}
		failures.prerequisites = appendError(failures.prerequisites, namespace.dependencyFailure)
	}
	return failures
}
