package cli

import "sync"

// publicationBarrier serializes one invocation's prepare/commit composition.
// The model mutex protects derived index state, and per-key slots protect one
// demand; neither protects the declaration-identity fork from a concurrent
// prepare. Host callbacks never run while this barrier is held.
type publicationBarrier struct {
	mu sync.RWMutex
}

type providerCommit struct {
	analysis     *branch
	identities   operationIDs
	publication  providerPublication
	callbacks    declarationCallbacks
	destinations []destinationAcceptance
	outcome      providerNamespaceOutcome
}

type dynamicDomainCommit struct {
	analysis    *branch
	identities  operationIDs
	publication dynamicDomainPublication
	outcome     dynamicDomainOutcome
}

func (op *invocation) prepareProviderPublication(analysis *branch, owner CommandID) (operationIDs, *declarationCandidate, bool) {
	if op == nil {
		return operationIDs{}, nil, false
	}
	if analysis == nil {
		return operationIDs{}, nil, false
	}
	if analysis.model == nil {
		return operationIDs{}, nil, false
	}
	if !owner.present() {
		return operationIDs{}, nil, false
	}
	if analysis != op.analysis {
		return analysis.prepareProvider(owner)
	}
	op.publication.mu.RLock()
	defer op.publication.mu.RUnlock()
	if analysis != op.analysis {
		return operationIDs{}, nil, false
	}
	return analysis.prepareProvider(owner)
}

func (b *branch) prepareProvider(owner CommandID) (operationIDs, *declarationCandidate, bool) {
	identities := b.ids.ForkDeclarations()
	scope, ok := b.model.ProviderPublicationScope(owner)
	if !ok {
		return operationIDs{}, nil, false
	}
	draft := newPublicationCandidate(scope.Records, scope.Grammar, scope.Application, identities)
	return identities, draft, true
}

func (op *invocation) prepareDynamicDomainPublication(analysis *branch, index int) (operationIDs, *declarationCandidate, int, bool) {
	if op == nil {
		return operationIDs{}, nil, 0, false
	}
	if analysis == nil {
		return operationIDs{}, nil, 0, false
	}
	if analysis.model == nil {
		return operationIDs{}, nil, 0, false
	}
	if index < 0 {
		return operationIDs{}, nil, 0, false
	}
	if analysis != op.analysis {
		return analysis.prepareDomain(index)
	}
	op.publication.mu.RLock()
	defer op.publication.mu.RUnlock()
	if analysis != op.analysis {
		return operationIDs{}, nil, 0, false
	}
	return analysis.prepareDomain(index)
}

func (b *branch) prepareDomain(index int) (operationIDs, *declarationCandidate, int, bool) {
	identities := b.ids.ForkDeclarations()
	scope, localIndex, ok := b.model.DynamicDomainPublicationScope(index)
	if !ok {
		return operationIDs{}, nil, 0, false
	}
	draft := newPublicationCandidate(scope.Records, scope.Grammar, scope.Application, identities)
	return identities, draft, localIndex, true
}

// Publication slots are single-writer once claimed. Reject an invalid slot
// before changing the accepted model, identities, or public destinations.
func (s *providerNamespaceSlot) requireRunning() {
	if s == nil {
		panic("cli: nil provider slot")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.phase != providerSlotRunning || s.done == nil {
		panic("cli: provider slot is not running")
	}
}

func (s *dynamicDomainSlot) requireRunning() {
	if s == nil {
		panic("cli: nil dynamic-domain slot")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.phase != dynamicDomainSlotRunning || s.done == nil {
		panic("cli: dynamic-domain slot is not running")
	}
}

func (b *branch) applyProvider(commit providerCommit) {
	if b == nil {
		panic("invocation: invalid provider commit target")
	}
	if b != commit.analysis {
		panic("invocation: invalid provider commit target")
	}
	if b.model == nil {
		panic("invocation: invalid provider commit target")
	}
	// Validate identity scope and callback custody before any accepted write.
	b.ids.declarationCommitStates(commit.identities)
	callbacks := cloneDeclarationCallbacks(b.callbacks)
	callbacks.merge(commit.callbacks)
	for _, destination := range commit.destinations {
		destination.validate()
	}
	b.model.CommitProvider(commit.publication)
	b.ids.CommitDeclarations(commit.identities)
	b.callbacks = callbacks
}

func (b *branch) applyDomain(commit dynamicDomainCommit) {
	if b == nil {
		panic("invocation: invalid dynamic-domain commit target")
	}
	if b != commit.analysis {
		panic("invocation: invalid dynamic-domain commit target")
	}
	if b.model == nil {
		panic("invocation: invalid dynamic-domain commit target")
	}
	b.ids.declarationCommitStates(commit.identities)
	b.model.CommitDynamicDomain(commit.publication)
	b.ids.CommitDeclarations(commit.identities)
}

func (op *invocation) publishProvider(slot *providerNamespaceSlot, commit providerCommit) {
	if op == nil {
		panic("invocation: invalid provider commit")
	}
	if slot == nil {
		panic("invocation: invalid provider commit")
	}
	if commit.analysis == nil {
		panic("invocation: invalid provider commit")
	}
	op.publication.mu.Lock()
	defer op.publication.mu.Unlock()
	if op.analysis != commit.analysis {
		panic("invocation: provider commit parent is no longer current")
	}
	slot.requireRunning()
	commit.analysis.applyProvider(commit)
	for _, destination := range commit.destinations {
		destination.publish()
	}
	slot.settle(commit.outcome, false, nil)
}

func (op *invocation) publishDomain(slot *dynamicDomainSlot, commit dynamicDomainCommit) {
	if op == nil {
		panic("invocation: invalid dynamic-domain commit")
	}
	if slot == nil {
		panic("invocation: invalid dynamic-domain commit")
	}
	if commit.analysis == nil {
		panic("invocation: invalid dynamic-domain commit")
	}
	op.publication.mu.Lock()
	defer op.publication.mu.Unlock()
	if op.analysis != commit.analysis {
		panic("invocation: dynamic-domain commit parent is no longer current")
	}
	slot.requireRunning()
	commit.analysis.applyDomain(commit)
	slot.settle(commit.outcome, false, nil)
}

func (b *branch) publishProvider(slot *providerNamespaceSlot, commit providerCommit) {
	if b == nil {
		panic("invocation: invalid private provider commit")
	}
	if slot == nil {
		panic("invocation: invalid private provider commit")
	}
	slot.requireRunning()
	b.applyProvider(commit)
	b.pendingDestinationAcceptances = append(b.pendingDestinationAcceptances, commit.destinations...)
	slot.settle(commit.outcome, false, nil)
}

func (b *branch) publishDomain(slot *dynamicDomainSlot, commit dynamicDomainCommit) {
	if b == nil {
		panic("invocation: invalid private dynamic-domain commit")
	}
	if slot == nil {
		panic("invocation: invalid private dynamic-domain commit")
	}
	slot.requireRunning()
	b.applyDomain(commit)
	slot.settle(commit.outcome, false, nil)
}
