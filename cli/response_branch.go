package cli

import (
	"errors"
	"maps"
	"slices"
)

func (b *branch) forkResponse(operation *invocation) *branch {
	if b == nil || operation == nil {
		panic("cli: invalid response analysis parent")
	}
	if operation.analysis != b {
		panic("cli: response fork lost current analysis authority")
	}

	b.work.freezeForResponse()
	return b.forkDetached()
}

// Retain a quiescent accepted prefix without transferring authority.
func (b *branch) forkDetached() *branch {
	b.assertSettledResponseFork()

	ids := b.ids.fork()
	model := b.model.fork()
	callbacks := cloneDeclarationCallbacks(b.callbacks)
	provenance := b.provenance.fork()
	responses := b.responses.fork()
	shortcuts := b.shortcuts.fork()
	child := &branch{
		ids:              ids,
		model:            model,
		callbacks:        callbacks,
		provenance:       provenance,
		responses:        responses,
		shortcuts:        shortcuts,
		args:             append([]string(nil), b.args...),
		valueSupplies:    append([]valueSupply(nil), b.valueSupplies...),
		dependencyValues: valueAnalysis{},
		candidateIDs:     b.candidateIDs,
		conversions:      b.conversions,
		producers:        b.producers,
		supplyErr:        b.supplyErr,
	}
	child.supplies = b.supplies.fork()
	b.providers.forkInto(&child.providers)
	b.domains.forkInto(&child.domains)
	child.dependencyValues = cloneValueAnalysis(b.dependencyValues)
	child.valueFailures = b.valueFailures.fork()
	// Grammar indexes are derived from the accepted model; a branch builds its own.

	return child
}

func (b *branch) assertSettledResponseFork() {
	if b == nil || !b.work.quiescent() {
		panic("cli: response fork requires settled analysis")
	}
	if len(b.pendingDestinationAcceptances) != 0 {
		panic("cli: authoritative response parent has unpublished destination acceptance")
	}
	b.providers.assertSettledForResponse()
	b.domains.assertSettledForResponse()
}

// publishResponse makes one fully settled child authoritative and publishes its
// deferred destination bindings as part of the same operation transition.
func (op *invocation) publishResponse(parent, child *branch) {
	if op == nil {
		panic("cli: invalid response commit")
	}
	if parent == nil {
		panic("cli: invalid response commit")
	}
	if child == nil {
		panic("cli: invalid response commit")
	}
	if parent == child {
		panic("cli: invalid response commit")
	}
	if !child.work.quiescent() {
		panic("cli: invalid response commit")
	}

	if op.analysis != parent {
		panic("cli: response publication lost its parent authority")
	}

	destinations := child.pendingDestinationAcceptances
	for _, destination := range destinations {
		destination.validate()
	}
	child.pendingDestinationAcceptances = nil
	op.analysis = child
	for _, acceptance := range destinations {
		acceptance.publish()
	}
}

func (id operationIDs) fork() operationIDs {
	declaration := *id.mustState()
	inputs := *id.inputs

	identities := &declaration
	ds := operationIDs{
		declarationIdentities: identities,
		inputs:                &inputs,
	}
	return ds
}

func (m *model) fork() *model {
	if m == nil {
		panic("cli: nil effective model")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	// Both sides of the fork share the same indexed maps. Either side must
	// detach before its next publication, not only the child.
	m.sharedIndexes = true
	// Accepted publication records are immutable. Share their existing prefix,
	// but fence capacity on both sides so an append cannot modify that prefix.
	m.providers = slices.Clip(m.providers)
	m.domains = slices.Clip(m.domains)
	child := &model{
		base:          m.base,
		providers:     m.providers,
		domains:       m.domains,
		sharedIndexes: true,
		indexes:       m.indexes,
	}
	return child
}

func (p invocationProvenance) fork() invocationProvenance {
	clusterOrigins := maps.Clone(p.clusterOrigins)
	argumentBindings := slices.Clone(p.argumentBindings)
	child := invocationProvenance{
		clusterOrigins:       clusterOrigins,
		sources:              append([]inputSourceRecord(nil), p.sources...),
		origins:              append([]inputOriginRecord(nil), p.origins...),
		argumentSource:       p.argumentSource,
		environmentSource:    p.environmentSource,
		argumentBindings:     argumentBindings,
		environmentOrigins:   append([]originRef(nil), p.environmentOrigins...),
		responseIncludes:     append([]responseIncludeObservation(nil), p.responseIncludes...),
		shortcutInputEntries: make(map[InputSourceID][]string, len(p.shortcutInputEntries)),
	}
	for index := range child.origins {
		child.origins[index].parents = append([]InputOriginID(nil), p.origins[index].parents...)
	}
	for source, entries := range p.shortcutInputEntries {
		child.shortcutInputEntries[source] = append([]string(nil), entries...)
	}
	if p.shortcutInputEntries == nil {
		child.shortcutInputEntries = nil
	}

	return child
}

func (s *responseFileSession) fork() *responseFileSession {
	if s == nil {
		panic("cli: nil response-file session")
	}

	provenance := maps.Clone(s.provenance)
	child := &responseFileSession{
		limits:       s.limits,
		acquisitions: s.acquisitions,
		provenance:   provenance,
	}

	return child
}

func (s shortcutState) fork() shortcutState {
	child := shortcutState{
		defaults: make([]shortcutDefaultContribution, len(s.defaults)),
		enabled:  s.enabled,
	}
	for index, contribution := range s.defaults {
		child.defaults[index] = contribution
		child.defaults[index].Default = contribution.Default.snapshot()
	}
	if s.defaults == nil {
		child.defaults = nil
	}

	return child
}

func (s *supplies) fork() supplies {
	child := supplies{
		defaults:     append([]DefaultProvider(nil), s.defaults...),
		facts:        append([]FactProvider(nil), s.facts...),
		factDone:     make(map[CommandID]struct{}, len(s.factDone)),
		defaultsDone: s.defaultsDone,
		order:        s.order,
	}
	maps.Copy(child.factDone, s.factDone)
	if s.factDone == nil {
		child.factDone = nil
	}

	return child
}

//nolint:dupl // Provider and dynamic-domain slots are distinct typed semantic owners with intentionally parallel fork rules.
func (s *providerState) forkInto(child *providerState) {
	if s == nil || child == nil {
		panic("cli: invalid provider response-fork state")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.namespaces != nil {
		child.namespaces = make(map[CommandID]*providerNamespaceSlot, len(s.namespaces))
	}
	for command, slot := range s.namespaces {
		if slot == nil {
			panic("cli: nil provider response-fork slot")
		}
		slot.mu.Lock()
		switch slot.phase {
		case providerSlotUnstarted:
			child.namespaces[command] = &providerNamespaceSlot{}
		case providerSlotSettled:
			done := make(chan struct{})
			close(done)
			outcome := slot.outcome.clone()
			child.namespaces[command] = &providerNamespaceSlot{
				phase:      providerSlotSettled,
				done:       done,
				outcome:    outcome,
				panicked:   slot.panicked,
				panicValue: slot.panicValue,
			}
		case providerSlotRunning:
			slot.mu.Unlock()
			panic("cli: running provider slot during response fork")
		default:
			slot.mu.Unlock()
			panic("cli: invalid provider slot during response fork")
		}
		slot.mu.Unlock()
	}
}

func (s *providerState) assertSettledForResponse() {
	if s == nil {
		panic("cli: nil provider response-fork state")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, slot := range s.namespaces {
		if slot == nil {
			panic("cli: nil provider response-fork slot")
		}
		slot.mu.Lock()
		phase := slot.phase
		slot.mu.Unlock()
		if phase == providerSlotRunning {
			panic("cli: running provider slot during response fork")
		}
	}
}

//nolint:dupl // Provider and dynamic-domain slots are distinct typed semantic owners with intentionally parallel fork rules.
func (s *dynamicDomainState) forkInto(child *dynamicDomainState) {
	if s == nil || child == nil {
		panic("cli: invalid dynamic-domain response-fork state")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.slots != nil {
		child.slots = make(map[int]*dynamicDomainSlot, len(s.slots))
	}
	for index, slot := range s.slots {
		if slot == nil {
			panic("cli: nil dynamic-domain response-fork slot")
		}
		slot.mu.Lock()
		switch slot.phase {
		case dynamicDomainSlotUnstarted:
			child.slots[index] = &dynamicDomainSlot{}
		case dynamicDomainSlotSettled:
			done := make(chan struct{})
			close(done)
			outcome := slot.outcome.clone()
			child.slots[index] = &dynamicDomainSlot{
				phase:      dynamicDomainSlotSettled,
				done:       done,
				outcome:    outcome,
				panicked:   slot.panicked,
				panicValue: slot.panicValue,
			}
		case dynamicDomainSlotRunning:
			slot.mu.Unlock()
			panic("cli: running dynamic-domain slot during response fork")
		default:
			slot.mu.Unlock()
			panic("cli: invalid dynamic-domain slot during response fork")
		}
		slot.mu.Unlock()
	}
}

func (s *dynamicDomainState) assertSettledForResponse() {
	if s == nil {
		panic("cli: nil dynamic-domain response-fork state")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, slot := range s.slots {
		if slot == nil {
			panic("cli: nil dynamic-domain response-fork slot")
		}
		slot.mu.Lock()
		phase := slot.phase
		slot.mu.Unlock()
		if phase == dynamicDomainSlotRunning {
			panic("cli: running dynamic-domain slot during response fork")
		}
	}
}

var errInvalidArgumentRewrite = errors.New("invocation: invalid argument rewrite")

// responseIncludeObservation is an operation-local lexical observation for one
// successfully recognized include directive. BeforeArgument is the position in
// the current flattened grammar-input view immediately before which the include
// occurred; it is projection metadata, not a flattened-argv public artifact.
type responseIncludeObservation struct {
	Spelling       string
	Origin         originRef
	BeforeArgument int
}

// rewriteArgument changes one prepared lexical entry without changing its
// provenance. The selected command dialect must already permit the rewrite.
func (b *branch) rewriteArgument(index int, text string) error {
	if b == nil {
		return errInvalidArgumentRewrite
	}
	if index < 0 || index >= len(b.args) {
		return errInvalidArgumentRewrite
	}
	previous := b.args[index]
	skip := len(previous) - len(text)
	if skip < 0 || previous[skip:] != text {
		return errInvalidArgumentRewrite
	}
	binding := b.provenance.argumentBindings[index]
	origin := binding.origin
	record := &b.provenance.origins[int(origin.id.value)-1]
	if record.occurrence != binding.occurrence {
		b.args[index] = text
		return nil
	}
	if record.decoded != nil {
		prior := *record.decoded
		prior.text = text
		prior.skip += skip
		record.decoded = &prior
	} else {
		var coordinates inputByteMap
		coordinates.append(0, record.span.Start, len(previous))
		record.decoded = &decodedInputOrigin{
			text:  text,
			skip:  skip,
			bytes: coordinates,
		}
	}
	b.args[index] = text
	return nil
}

// responsePrefixPublication admits accepted lexical entries into an isolated
// branch before recognition can demand their values. It holds the untouched
// suffix outside the visible prefix until the complete frame is accepted.
type responsePrefixPublication struct {
	operation        *invocation
	branch           *branch
	index            int
	originalIncludes int
	suffix           []string
	suffixBindings   []scannerInputBinding
	admittedSources  int
}

func prepareResponsePrefixPublication(operation *invocation, branch *branch, index int, spelling string, parent originRef) *responsePrefixPublication {
	result := &responsePrefixPublication{
		operation:        operation,
		branch:           branch,
		index:            index,
		originalIncludes: len(branch.provenance.responseIncludes),
		suffix:           branch.args[index+1:],
		suffixBindings:   branch.provenance.argumentBindings[index+1:],
	}
	branch.args = branch.args[:index:index]
	branch.provenance.argumentBindings = branch.provenance.argumentBindings[:index:index]
	observation := responseIncludeObservation{
		Spelling:       spelling,
		Origin:         parent,
		BeforeArgument: index,
	}
	branch.provenance.responseIncludes = append(branch.provenance.responseIncludes, observation)
	return result
}

func (p *responsePrefixPublication) admitSources(sources []responseExpansionSource) {
	for index := p.admittedSources; index < len(sources); index++ {
		source := &sources[index]
		if source.identity.scope == nil {
			source.identity = p.branch.addResponseSource(*source)
			continue
		}
		id := InputSourceID{
			value: source.identity.id,
		}
		record, ok := p.branch.sourceRecord(id)
		if !ok || record.scope != source.identity.scope {
			panic("invocation: foreign response source identity")
		}
	}
	p.admittedSources = len(sources)
}

func (p *responsePrefixPublication) accept(sources []responseExpansionSource, parent originRef, entry responseExpansionEntry) originRef {
	p.admitSources(sources)
	branch := p.branch
	source := sources[entry.sourceIndex]
	sensitive := source.snapshot.Sensitive
	if !sensitive {
		sensitive = branch.originSensitive(parent.id)
	}
	ref := sourceRef{
		operation: p.operation,
		id: InputSourceID{
			value: source.identity.id,
		},
	}
	span := spanRef{
		Source: ref,
		Entry:  -1,
		Start:  entry.start,
		End:    entry.end,
	}
	origin := branch.addOriginForOccurrence(p.operation, span, []originRef{parent}, sensitive, entry.occurrence)
	if entry.include {
		observation := responseIncludeObservation{
			Spelling:       entry.spelling,
			Origin:         origin,
			BeforeArgument: len(branch.args),
		}
		branch.provenance.responseIncludes = append(branch.provenance.responseIncludes, observation)
		return origin
	}
	record := &branch.provenance.origins[int(origin.id.value)-1]
	record.decoded = &decodedInputOrigin{
		text:  entry.text,
		skip:  entry.decodedSkip,
		bytes: entry.coordinates,
	}
	branch.args = append(branch.args, entry.text)
	scannerBinding := admittedScannerBinding(origin)
	branch.provenance.argumentBindings = append(branch.provenance.argumentBindings, scannerBinding)
	return origin
}

func (p *responsePrefixPublication) finish(sources []responseExpansionSource) int {
	p.admitSources(sources)
	branch := p.branch
	produced := len(branch.args) - p.index
	delta := produced - 1
	for index := range p.originalIncludes {
		observation := &branch.provenance.responseIncludes[index]
		if observation.BeforeArgument > p.index {
			observation.BeforeArgument += delta
		}
	}
	branch.args = append(branch.args, p.suffix...)
	branch.provenance.argumentBindings = append(branch.provenance.argumentBindings, p.suffixBindings...)
	return produced
}

// ResponseIncludes returns the successful include observations in lexical commit
// order. The returned slice is detached from operation mutation.
func (op *invocation) ResponseIncludes() []responseIncludeObservation {
	if op == nil {
		return nil
	}
	return append([]responseIncludeObservation(nil), op.analysis.provenance.responseIncludes...)
}
