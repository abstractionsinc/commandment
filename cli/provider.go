package cli

import (
	"context"
	"slices"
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
