package cli

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
)

var errInvalidValueDomainDeclaration = errors.New("cli: invalid value-domain declaration")

func (s *staticAcceptance) stageDomain(value *valueDomainState, origin DeclarationOrigin) (valueDomainRef, error) {
	if !validValueDomainState(value) {
		return valueDomainRef{}, errInvalidValueDomainDeclaration
	}
	if value.dynamic != nil {
		return s.stageDynamicDomain(value.dynamic, origin)
	}
	entries, err := prepareDomainEntries(s.candidate, value, s.metadata)
	if err != nil {
		return valueDomainRef{}, err
	}
	presentation := domainPresentation{
		origin: origin,
	}
	result := s.candidate.ValueDomain(entries, presentation)
	return result, nil
}

func (s *staticAcceptance) stageDynamicDomain(domain *dynamicDomainDraft, origin DeclarationOrigin) (valueDomainRef, error) {
	ownerIndex := domain.ownerCommandIndex
	if domain.ownerCommand.valid() {
		var ok bool
		ownerIndex, ok = s.authoredCommandIndex(domain.ownerCommand)
		if !ok {
			return valueDomainRef{}, errInvalidValueDomainDeclaration
		}
	}
	owner, ok := s.command(ownerIndex)
	if !ok {
		return valueDomainRef{}, errInvalidValueDomainDeclaration
	}
	ownerID := owner.id
	if !ownerID.present() {
		return valueDomainRef{}, errInvalidValueDomainDeclaration
	}
	resolved, ok := resolveDestinationDependencies(domain.dependencies, s)
	if !ok {
		return valueDomainRef{}, errInvalidValueDomainDeclaration
	}
	callback := func(ctx context.Context, configuration any, dependencies Dependencies) (*valueDomainState, error) {
		return domain.evaluate(ctx, configuration, dependencies)
	}
	definition := acceptDynamicDomainDefinition(ownerID, resolved)
	presentation := domainPresentation{
		origin: origin,
	}
	result := s.candidate.DynamicValueDomain(definition, callback, presentation)
	return result, nil
}

type domainEntrySemantics struct {
	kind        domainDeclarationKind
	name        string
	value       any
	target      int
	description string
	hidden      bool
	lifecycle   ReleaseLifecycle
	replacement int
}

func freezeDomainEntrySemantics(entry valueDomainEntry) domainEntrySemantics {
	semantics := domainEntrySemantics{
		kind:        entry.kind,
		name:        entry.name,
		value:       entry.value,
		target:      entry.target,
		description: entry.description,
		hidden:      entry.hidden,
		lifecycle:   entry.lifecycle,
		replacement: entry.replacement,
	}
	return semantics
}

func prepareDomainEntries(draft *declarationCandidate, state *valueDomainState, metadata applicationMetadata) ([]domainEntryRef, error) {
	entries := freezeDomainEntries(state)
	return draft.domainEntries(entries, metadata)
}

func prepareBatchDomainEntries(draft *declarationCandidate, domain batchValueDomain, metadata applicationMetadata) ([]domainEntryRef, error) {
	if domain.dynamic != nil {
		return nil, errInvalidValueDomainDeclaration
	}

	return draft.domainEntries(domain.entries, metadata)
}

// freezeDomainEntries freezes the validated authored semantics of one domain
// evaluation. The result depends only on the callback state, not on a branch's
// identity allocation or publication.
func freezeDomainEntries(state *valueDomainState) []domainEntrySemantics {
	entries := make([]domainEntrySemantics, len(state.entries))
	for index, entry := range state.entries {
		entries[index] = freezeDomainEntrySemantics(entry)
	}
	return entries
}

// validateDomainEntrySemantics checks the metadata-relative relationships of an
// already frozen semantic snapshot. It is deterministic and branch-independent.
func validateDomainEntrySemantics(entries []domainEntrySemantics, metadata applicationMetadata) error {
	effective := make([]bool, len(entries))
	for index, entry := range entries {
		LifecycleState, err := evaluateLifecycle(metadata.release, entry.lifecycle, "")
		if err != nil {
			return errInvalidValueDomainDeclaration
		}
		effective[index] = LifecycleState == LifecycleStateCurrent || LifecycleState == LifecycleStateDeprecated
	}
	for index, entry := range entries {
		if entry.kind != domainDeclarationAlias || !effective[index] {
			continue
		}
		if entry.target < 0 || entry.target >= len(entries) {
			return errInvalidValueDomainDeclaration
		}
		if !effective[entry.target] {
			return errInvalidValueDomainDeclaration
		}
		if entries[entry.target].kind != domainDeclarationValue {
			return errInvalidValueDomainDeclaration
		}
	}
	return nil
}

// domainEntries validates a semantic snapshot and allocates one
// branch's accepted entry identities.
func (c *declarationCandidate) domainEntries(entries []domainEntrySemantics, metadata applicationMetadata) ([]domainEntryRef, error) {
	if err := validateDomainEntrySemantics(entries, metadata); err != nil {
		return nil, err
	}
	return c.stageDomainEntries(entries)
}

// stageDomainEntries allocates branch-local entry identities
// for a semantic snapshot that was already validated at the domain owner.
func (c *declarationCandidate) stageDomainEntries(entries []domainEntrySemantics) ([]domainEntryRef, error) {
	accepted := make([]domainEntryRef, len(entries))
	for index, entry := range entries {
		position := declarationPosition(index + 1)
		lifecycle := entry.lifecycle
		switch entry.kind {
		case domainDeclarationValue:
			accepted[index] = c.DomainValue(position, entry.name, entry.value, entry.description, entry.hidden, lifecycle)
		case domainDeclarationAlias:
			if entry.target < 0 || entry.target >= index {
				return nil, errInvalidValueDomainDeclaration
			}
			if !accepted[entry.target].id.present() {
				return nil, errInvalidValueDomainDeclaration
			}
			accepted[index] = c.DomainAlias(position, entry.name, accepted[entry.target], entry.hidden, lifecycle)
		default:
			return nil, errInvalidValueDomainDeclaration
		}
	}
	for index, entry := range entries {
		if entry.replacement < 0 {
			continue
		}
		if entry.replacement >= len(accepted) {
			return nil, errInvalidValueDomainDeclaration
		}
		if entry.replacement == index {
			return nil, errInvalidValueDomainDeclaration
		}
		if entries[entry.replacement].kind != domainDeclarationValue {
			return nil, errInvalidValueDomainDeclaration
		}
		if !accepted[index].id.present() {
			return nil, errInvalidValueDomainDeclaration
		}
		if !accepted[entry.replacement].id.present() {
			return nil, errInvalidValueDomainDeclaration
		}
		c.DomainReplacement(accepted[index], accepted[entry.replacement], declarationPosition(index+1))
	}

	return accepted, nil
}

func (s *staticAcceptance) stageDomains(destinationValue destinationAcceptanceInput, destination acceptanceDestinationRef, position declarationPosition, origin DeclarationOrigin) error {
	for _, use := range destinationValue.domainUses {
		if use.state == nil {
			return errInvalidValueDomainDeclaration
		}
		if use.kind == ValueDomainUseUnknown {
			return errInvalidValueDomainDeclaration
		}
		domain, ok := s.domains[use.state]
		if !ok {
			var err error
			domain, err = s.stageDomain(use.state, origin)
			if err != nil {
				return err
			}
			s.domains[use.state] = domain
		}
		s.candidate.ValueDomainUse(domain, destination, use.kind, position)
	}
	return nil
}

// validDeclaredContribution rejects known typed invalidity at acceptance.
// Canonical key text is required only when its language is available.
func validDeclaredContribution(definition destinationDefinition, value any) bool {
	if typedContributionValidity(definition, value) != nil {
		return false
	}
	language, ok := definition.KeyedLanguage()
	if !ok {
		return true
	}
	if language.key.DynamicDomain() {
		return true
	}
	_, err := definition.canonicalKeyedEntries(value)
	return err == nil
}

// DomainValueDeclaration identifies one staged canonical value in a ValueDomain. The zero value is
// invalid; copies identify the same declaration, and retained, concurrent, or cross-scope use is
// builder lifecycle misuse.
type DomainValueDeclaration[T comparable] struct {
	session *valueDomainSession[T]
	index   int
}

// DomainAliasDeclaration identifies one staged ValueDomain alias and its relationship to a
// canonical value. The zero value is invalid; copies identify the same declaration, and retained,
// concurrent, or cross-scope use is builder lifecycle misuse.
type DomainAliasDeclaration[T comparable] struct {
	session *valueDomainSession[T]
	index   int
}

// ValueDomain is a finite value language over comparable values constructed by Value.Domain. The declaration
// callback fixes its canonical values, aliases, visibility, release lifecycle, and replacements.
// Its zero value is not a valid value language.
type ValueDomain[T comparable] struct {
	_     [0]func()
	state *valueDomainState
}

type valueDomainState struct {
	entries  []valueDomainEntry
	issues   []string
	dynamic  *dynamicDomainDraft
	snapshot func(any) (any, bool)
	equal    valueEquality
}

type domainDeclarationKind uint8

const (
	domainDeclarationUnknown domainDeclarationKind = iota
	domainDeclarationValue
	domainDeclarationAlias
)

type valueDomainEntry struct {
	kind        domainDeclarationKind
	name        string
	value       any
	target      int
	description string
	hidden      bool
	lifecycle   ReleaseLifecycle
	replacement int
	valid       bool
}

type valueDomainSessionState uint8

const (
	valueDomainSessionPrepared valueDomainSessionState = iota
	valueDomainSessionActive
	valueDomainSessionClosed
)

type valueDomainSession[T comparable] struct {
	mu   sync.Mutex
	uses sync.WaitGroup

	draft *valueDomainState

	state valueDomainSessionState
	inUse bool
}

func (s *valueDomainSession[T]) activate() {
	if s == nil {
		panic("cli: nil value-domain session")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != valueDomainSessionPrepared {
		panic("cli: invalid value-domain session transition")
	}
	if s.draft == nil {
		panic("cli: prepared value-domain session has no draft")
	}
	s.state = valueDomainSessionActive
}

func (s *valueDomainSession[T]) close() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	retainedUse := s.inUse
	s.state = valueDomainSessionClosed
	s.mu.Unlock()

	s.uses.Wait()

	s.mu.Lock()
	s.inUse = false
	s.draft = nil
	s.mu.Unlock()

	return retainedUse
}

func (s *valueDomainSession[T]) invoke(callback func()) (cause error) {
	s.activate()
	defer func() {
		recovered := recover()
		retainedUse := s.close()

		switch recovered := recovered.(type) {
		case nil:
		case builderAbort:
			cause = recovered.cause
		default:
			panic(recovered)
		}

		if cause == nil && retainedUse {
			cause = errBuilderMisuse
		}
	}()

	callback()
	return nil
}

func (s *valueDomainSession[T]) acquire() (*valueDomainState, func()) {
	if s == nil {
		panicBuilderMisuse()
	}
	s.mu.Lock()
	if s.state != valueDomainSessionActive || s.inUse {
		s.mu.Unlock()
		panicBuilderMisuse()
	}
	if s.draft == nil {
		s.mu.Unlock()
		panic("cli: active value-domain session has no draft")
	}
	s.inUse = true
	s.uses.Add(1)
	draft := s.draft
	s.mu.Unlock()

	release := func() {
		s.mu.Lock()
		s.inUse = false
		s.mu.Unlock()
		s.uses.Done()
	}

	return draft, release
}

func (s *valueDomainSession[T]) use(callback func(*valueDomainState)) {
	draft, release := s.acquire()
	defer release()
	callback(draft)
}

func (ValueDomain[T]) valueLanguageFor(*T) {}

// ValueDomainBuilder declares the canonical values and aliases of one ValueDomain. It is valid only
// while the Value.Domain callback is active; its zero value and retained, concurrent, or
// post-callback use are invalid.
type ValueDomainBuilder[T comparable] struct {
	session *valueDomainSession[T]
}

// Value declares a canonical named value in the domain.
func (d *ValueDomainBuilder[T]) Value(name string, value T) DomainValueDeclaration[T] {
	return declareDomainValue(d, name, value)
}

// Alias declares name as an alias of target in the same domain.
func (d *ValueDomainBuilder[T]) Alias(name string, target DomainValueDeclaration[T]) DomainAliasDeclaration[T] {
	return declareDomainAlias(d, name, target)
}

func (d ValueDomain[T]) valueDomainStateFor() *valueDomainState {
	return d.state
}

func (ValueDomain[T]) valueDomainFor(*T) {}

func captureValueDomain[T comparable](snapshot func(T) T, declare func(*ValueDomainBuilder[T])) (ValueDomain[T], error) {
	equality := safeComparableValueEquality[T]()
	state := &valueDomainState{
		equal: equality,
	}
	if snapshot == nil {
		state.issues = append(state.issues, "missing snapshot policy")
	} else {
		state.snapshot = func(value any) (any, bool) {
			typed, ok := value.(T)
			if !ok {
				return nil, false
			}
			return snapshot(typed), true
		}
	}
	if declare == nil {
		state.issues = append(state.issues, "missing declaration callback")
		domain := ValueDomain[T]{
			state: state,
		}
		return domain, nil
	}
	session := valueDomainSession[T]{
		draft: state,
		state: valueDomainSessionPrepared,
	}
	builder := &ValueDomainBuilder[T]{
		session: &session,
	}
	cause := session.invoke(func() { declare(builder) })
	domain := ValueDomain[T]{
		state: state,
	}
	return domain, cause
}

func stageValueDomain[T comparable](snapshot func(T) T, declare func(*ValueDomainBuilder[T])) ValueDomain[T] {
	domain, cause := captureValueDomain(snapshot, declare)
	if cause != nil {
		abortBuilder(cause)
	}
	return domain
}

func declareDomainValue[T comparable](builder *ValueDomainBuilder[T], name string, value T) DomainValueDeclaration[T] {
	if builder == nil || builder.session == nil {
		panicBuilderMisuse()
	}
	declaration := DomainValueDeclaration[T]{
		session: builder.session,
		index:   -1,
	}
	builder.session.use(func(state *valueDomainState) {
		if state.snapshot != nil {
			var valid bool
			value, valid = snapshotDomainValue(state.snapshot, value)
			if !valid {
				state.issues = append(state.issues, "invalid snapshot result")
			}
		}
		entry := valueDomainEntry{
			kind:        domainDeclarationValue,
			name:        name,
			value:       value,
			target:      -1,
			replacement: -1,
			valid:       true,
		}
		if !validDomainName(name) {
			entry.valid = false
			state.issues = append(state.issues, "invalid canonical value name")
		}
		if !state.equal.Equal(value, value) {
			entry.valid = false
			state.issues = append(state.issues, "unstable canonical typed value")
		}
		for _, prior := range state.entries {
			if prior.name == name {
				entry.valid = false
				state.issues = append(state.issues, "duplicate domain name")
			}
			if prior.kind == domainDeclarationValue && state.equal.Equal(prior.value, value) {
				entry.valid = false
				state.issues = append(state.issues, "duplicate canonical typed value")
			}
		}
		declaration.index = len(state.entries)
		state.entries = append(state.entries, entry)
	})
	return declaration
}

func declareDomainAlias[T comparable](builder *ValueDomainBuilder[T], name string, target DomainValueDeclaration[T]) DomainAliasDeclaration[T] {
	if builder == nil || builder.session == nil {
		panicBuilderMisuse()
	}
	declaration := DomainAliasDeclaration[T]{
		session: builder.session,
		index:   -1,
	}
	builder.session.use(func(state *valueDomainState) {
		entry := valueDomainEntry{
			kind:        domainDeclarationAlias,
			name:        name,
			target:      -1,
			replacement: -1,
			valid:       true,
		}
		if !validDomainName(name) {
			entry.valid = false
			state.issues = append(state.issues, "invalid alias name")
		}
		if target.session != builder.session || target.index < 0 || target.index >= len(state.entries) ||
			state.entries[target.index].kind != domainDeclarationValue {
			entry.valid = false
			state.issues = append(state.issues, "invalid alias target")
		} else {
			entry.target = target.index
		}
		for _, prior := range state.entries {
			if prior.name == name {
				entry.valid = false
				state.issues = append(state.issues, "duplicate domain name")
			}
		}
		declaration.index = len(state.entries)
		state.entries = append(state.entries, entry)
	})
	return declaration
}

func validDomainName(name string) bool {
	return name != "" && !strings.ContainsRune(name, '\x00')
}

func snapshotDomainValue[T comparable](snapshot func(any) (any, bool), value T) (T, bool) {
	snap, ok := snapshot(value)
	if !ok {
		return value, false
	}
	typed, ok := snap.(T)
	if !ok {
		return value, false
	}
	return typed, true
}

func safeComparableValueEquality[T comparable]() valueEquality {
	return func(left, right any) bool {
		leftTyped, leftOK := left.(T)
		rightTyped, rightOK := right.(T)
		if !leftOK || !rightOK {
			return false
		}
		var equal bool
		func() {
			defer func() { _ = recover() }()
			equal = leftTyped == rightTyped
		}()
		return equal
	}
}

func validValueDomainState(state *valueDomainState) bool {
	if state == nil || len(state.issues) != 0 {
		return false
	}
	if state.dynamic != nil {
		return state.dynamic.evaluate != nil && state.dynamic.ownerCommandIndex >= -1 && len(state.entries) == 0
	}
	if state.equal == nil {
		return false
	}
	for _, entry := range state.entries {
		if !entry.valid {
			return false
		}
	}
	return true
}

func (d DomainValueDeclaration[T]) Description(text string) DomainValueDeclaration[T] {
	d.use(func(_ *valueDomainState, entry *valueDomainEntry) { entry.description = text })
	return d
}

func (d DomainValueDeclaration[T]) Hidden() DomainValueDeclaration[T] {
	d.use(func(_ *valueDomainState, entry *valueDomainEntry) { entry.hidden = true })
	return d
}

func (d DomainAliasDeclaration[T]) Hidden() DomainAliasDeclaration[T] {
	d.use(func(_ *valueDomainState, entry *valueDomainEntry) { entry.hidden = true })
	return d
}

func (d DomainValueDeclaration[T]) use(callback func(*valueDomainState, *valueDomainEntry)) {
	if d.session == nil {
		panicBuilderMisuse()
	}
	d.session.use(func(state *valueDomainState) {
		if d.index < 0 || d.index >= len(state.entries) {
			panic("cli: issued value-domain reference cannot resolve")
		}
		entry := &state.entries[d.index]
		if entry.kind != domainDeclarationValue {
			panic("cli: issued value-domain reference has wrong kind")
		}
		callback(state, entry)
	})
}

func (d DomainAliasDeclaration[T]) use(callback func(*valueDomainState, *valueDomainEntry)) {
	if d.session == nil {
		panicBuilderMisuse()
	}
	d.session.use(func(state *valueDomainState) {
		if d.index < 0 || d.index >= len(state.entries) {
			panic("cli: issued value-domain reference cannot resolve")
		}
		entry := &state.entries[d.index]
		if entry.kind != domainDeclarationAlias {
			panic("cli: issued value-domain reference has wrong kind")
		}
		callback(state, entry)
	})
}

func contributionResult[T any](contribution ValueContribution[T]) (T, bool, bool) {
	switch contribution.state {
	case contributionValue:
		return contribution.value, true, true
	case contributionOmitted:
		var zero T
		return zero, false, true
	default:
		var zero T
		return zero, false, false
	}
}

func validateDynamicValueDomain(domainIndex int, domain valueDomainRecord, commands map[CommandID]commandRecord, destinations map[ValueID]destinationRecord, flags map[FlagID]flagRecord, profiles map[GrammarProfileID]grammarProfileRecord) []rejection {
	definition, dynamic := domain.DynamicDefinition()
	if !dynamic {
		return nil
	}
	order := dependencyOrdinal(domainIndex)
	reject := func(rejections []rejection) []rejection {
		candidateRejection := rejection{
			Kind:  rejectionStructuralInvalidity,
			Order: order,
		}
		return append(rejections, candidateRejection)
	}
	var rejections []rejection
	if _, ok := commands[definition.owner]; !ok {
		rejections = reject(rejections)
	}
	for _, dependency := range definition.dependencies {
		destination, ok := destinations[dependency.destination]
		if !ok || !commandSameOrAncestor(commands, destination.command, definition.owner) {
			rejections = reject(rejections)
		}
	}
	uses := domain.uses
	dynamicDestinations := make(map[ValueID]struct{}, len(uses))
	for _, use := range uses {
		dynamicDestinations[use.destination] = struct{}{}
	}
	for _, flag := range flags {
		if flag.localeSelector {
			if _, dynamicDestination := dynamicDestinations[flag.destination]; dynamicDestination {
				rejections = reject(rejections)
			}
		}
	}
	for _, profile := range profiles {
		selector, present := profile.Selector()
		if !present {
			continue
		}
		if _, dynamicDestination := dynamicDestinations[selector]; dynamicDestination {
			rejections = reject(rejections)
		}
	}
	return rejections
}

func validateValueDomains(commands map[CommandID]commandRecord, destinations map[ValueID]destinationRecord, flags map[FlagID]flagRecord, profiles map[GrammarProfileID]grammarProfileRecord, entries []domainEntryRecord, domains []valueDomainRecord) []rejection {
	entryByID := make(map[ValueDomainEntryID]domainEntryRecord, len(entries))
	for _, entry := range entries {
		entryByID[entry.meta.id] = entry
	}
	membership := make(map[ValueDomainEntryID]int, len(entries))
	var rejections []rejection
	for domainIndex, domain := range domains {
		domainRejections := validateDynamicValueDomain(domainIndex, domain, commands, destinations, flags, profiles)
		rejections = append(rejections, domainRejections...)
		seenEntries := make(map[ValueDomainEntryID]struct{})
		for _, id := range domain.entries() {
			entry, ok := entryByID[id]
			if !ok {
				rejections = append(rejections, rejection{
					Kind:  rejectionStructuralInvalidity,
					Order: uint64(domainIndex + 1),
				})
				continue
			}
			if _, duplicate := seenEntries[id]; duplicate {
				duplicateRejection := semanticRejection(entry.meta.position)
				rejections = append(rejections, duplicateRejection)
				continue
			}
			seenEntries[id] = struct{}{}
			if prior, exists := membership[id]; exists && prior != domainIndex {
				membershipRejection := semanticRejection(entry.meta.position)
				rejections = append(rejections, membershipRejection)
				continue
			}
			membership[id] = domainIndex
		}
		type domainUseKey struct {
			destination ValueID
			kind        ValueDomainUseKind
		}
		seenUses := make(map[domainUseKey]struct{})
		for _, use := range domain.uses {
			destination, ok := destinations[use.destination]
			if !ok || use.kind == ValueDomainUseUnknown {
				rejections = append(rejections, rejection{
					Kind:  rejectionStructuralInvalidity,
					Order: uint64(domainIndex + 1),
				})
				continue
			}
			definition, dynamic := domain.DynamicDefinition()
			if dynamic {
				if !commandSameOrAncestor(commands, definition.owner, destination.command) {
					rejections = append(rejections, rejection{
						Kind:  rejectionStructuralInvalidity,
						Order: uint64(domainIndex + 1),
					})
					continue
				}
			}
			key := domainUseKey(use)
			if _, duplicate := seenUses[key]; duplicate {
				rejections = append(rejections, rejection{
					Kind:  rejectionStructuralInvalidity,
					Order: uint64(domainIndex + 1),
				})
				continue
			}
			seenUses[key] = struct{}{}
		}
	}
	for _, entry := range entries {
		if entry.Kind() == domainEntryKindAlias {
			canonical, ok := entryByID[entry.Canonical()]
			entryDomain, entryMember := membership[entry.meta.id]
			canonicalDomain, canonicalMember := membership[entry.Canonical()]
			if !ok || canonical.Kind() != domainEntryKindCanonical || !entryMember || !canonicalMember ||
				canonicalDomain != entryDomain {
				canonicalRejection := semanticRejection(entry.meta.position)
				rejections = append(rejections, canonicalRejection)
			}
		}
		if replacement, ok := entry.Replacement(); ok {
			_, exists := entryByID[replacement]
			entryDomain, entryMember := membership[entry.meta.id]
			targetDomain, targetMember := membership[replacement]
			if !exists || !entryMember || !targetMember || targetDomain != entryDomain {
				replacementRejection := semanticRejection(entry.meta.position)
				rejections = append(rejections, replacementRejection)
			}
		}
	}
	return rejections
}

// dynamicDomainEvaluator is the accepted callback for one invocation-scoped
// dynamic domain. Only the application configuration remains erased; the
// dependency contract and captured domain state are statically typed.
type dynamicDomainEvaluator func(context.Context, any, Dependencies) (*valueDomainState, error)

// domainEvaluationIdentity names one accepted domain declaration birth. A
// dynamic publication that introduces a new declaration receives a new
// identity, so distinct births never share a frozen evaluation.
type domainEvaluationIdentity struct{ _ byte }

type dynamicDomainDefinition struct {
	evaluationIdentity *domainEvaluationIdentity
	owner              CommandID
	dependencies       []dependencyRequirement
}

func acceptDynamicDomainDefinition(owner CommandID, dependencies []dependencyRequirement) dynamicDomainDefinition {
	mustCommand(owner)
	definition := dynamicDomainDefinition{
		evaluationIdentity: &domainEvaluationIdentity{},
		owner:              owner,
		dependencies:       append([]dependencyRequirement(nil), dependencies...),
	}

	return definition
}

func (d dynamicDomainDefinition) Valid() bool {
	return d.owner.present()
}

type domainEntryKind uint8

const (
	domainEntryKindUnknown domainEntryKind = iota
	domainEntryKindCanonical
	domainEntryKindAlias
)

// Domain entries are accepted as either canonical values or aliases. Their
// common identity, lifecycle and replacement relationship remain one record.
type domainEntryPayload interface{ domainEntryPayload() }

type canonicalDomainEntry struct {
	value       any
	description string
}
type aliasDomainEntry struct{ target ValueDomainEntryID }

func (canonicalDomainEntry) domainEntryPayload() {}
func (aliasDomainEntry) domainEntryPayload()     {}

type domainEntryRecord struct {
	meta        recordMeta[ValueDomainEntryID]
	name        string
	payload     domainEntryPayload
	hidden      bool
	lifecycle   ReleaseLifecycle
	replacement ValueDomainEntryID
}

func (r domainEntryRecord) Kind() domainEntryKind {
	switch r.payload.(type) {
	case canonicalDomainEntry:
		return domainEntryKindCanonical
	case aliasDomainEntry:
		return domainEntryKindAlias
	default:
		return domainEntryKindUnknown
	}
}

func (r domainEntryRecord) Canonical() ValueDomainEntryID {
	if alias, ok := r.payload.(aliasDomainEntry); ok {
		return alias.target
	}
	if r.Kind() == domainEntryKindCanonical {
		return r.meta.id
	}
	return 0
}

func (r domainEntryRecord) Description() string {
	if canonical, ok := r.payload.(canonicalDomainEntry); ok {
		return canonical.description
	}
	return ""
}

func (r domainEntryRecord) Value() (any, bool) {
	canonical, ok := r.payload.(canonicalDomainEntry)
	if !ok {
		return nil, false
	}
	return canonical.value, true
}

func (r domainEntryRecord) Replacement() (ValueDomainEntryID, bool) {
	return r.replacement, r.replacement.present()
}

type valueDomainUseRecord struct {
	destination ValueID
	kind        ValueDomainUseKind
}

func acceptValueDomainUseRecord(destination ValueID, kind ValueDomainUseKind) valueDomainUseRecord {
	mustDestination(destination)
	switch kind {
	case ValueDomainUseDestination,
		ValueDomainUseSequenceElement,
		ValueDomainUseMapKey,
		ValueDomainUseMapValue:
	default:
		panic("semantic: invalid value domain use")
	}
	record := valueDomainUseRecord{
		destination: destination,
		kind:        kind,
	}
	return record
}

// Published static and dynamic domains are distinct accepted sources. A dynamic
// domain may legitimately contain a materialized entry snapshot after publish.
type (
	valueDomainPayload   interface{ valueDomainPayload() }
	staticDomainPayload  struct{ entries []ValueDomainEntryID }
	dynamicDomainPayload struct {
		definition dynamicDomainDefinition
		entries    []ValueDomainEntryID
	}
)

func (staticDomainPayload) valueDomainPayload()  {}
func (dynamicDomainPayload) valueDomainPayload() {}

// domainPresentation is the immutable presentation authority captured when a
// domain is authored or published. It is independent of the commands that
// consume the domain: a shared provider domain keeps its provider catalog and
// Origin instead of becoming application-owned through use composition.
type domainPresentation struct {
	localization localizationSnapshot
	origin       DeclarationOrigin
}

func (p domainPresentation) localizationOr(application localizationSnapshot) localizationSnapshot {
	if p.localization.enabled {
		return p.localization
	}
	return application
}

func (p domainPresentation) originOr(fallback DeclarationOrigin) DeclarationOrigin {
	if p.origin == DeclarationOriginApplication || p.origin == DeclarationOriginFrontend || p.origin == DeclarationOriginProvider {
		return p.origin
	}
	return fallback
}

type valueDomainRecord struct {
	payload      valueDomainPayload
	uses         []valueDomainUseRecord
	presentation domainPresentation
}

func acceptDynamicValueDomainRecord(definition dynamicDomainDefinition, uses []valueDomainUseRecord) valueDomainRecord {
	if !definition.Valid() {
		panic("semantic: invalid dynamic value domain")
	}
	record := acceptValueDomainRecord(nil, uses)
	record.payload = dynamicDomainPayload{
		definition: definition,
	}
	return record
}

func acceptValueDomainRecord(entries []ValueDomainEntryID, uses []valueDomainUseRecord) valueDomainRecord {
	for _, entry := range entries {
		if !entry.present() {
			panic("semantic: invalid value domain entry")
		}
	}
	for _, use := range uses {
		if !use.destination.present() {
			panic("semantic: invalid value domain use")
		}
		if use.kind == ValueDomainUseUnknown {
			panic("semantic: invalid value domain use")
		}
	}
	record := valueDomainRecord{
		payload: staticDomainPayload{
			entries: append([]ValueDomainEntryID(nil), entries...),
		},
		uses: append([]valueDomainUseRecord(nil), uses...),
	}
	return record
}

// withEntries returns the same domain source after its currently accepted
// materialized-entry view changes. It never converts its source kind.
func (r valueDomainRecord) withEntries(entries []ValueDomainEntryID) valueDomainRecord {
	for _, entry := range entries {
		if !entry.present() {
			panic("semantic: invalid value domain entry")
		}
	}
	copied := append([]ValueDomainEntryID(nil), entries...)
	switch payload := r.payload.(type) {
	case staticDomainPayload:
		payload.entries = copied
		r.payload = payload
	case dynamicDomainPayload:
		payload.entries = copied
		r.payload = payload
	default:
		panic("semantic: invalid domain payload")
	}
	return r
}

// snapshot detaches the materialized entry view and use population without
// reconstructing the accepted declaration or its executable identity.
func (r valueDomainRecord) snapshot() valueDomainRecord {
	r.uses = append([]valueDomainUseRecord(nil), r.uses...)
	switch payload := r.payload.(type) {
	case staticDomainPayload:
		payload.entries = append([]ValueDomainEntryID(nil), payload.entries...)
		r.payload = payload
	case dynamicDomainPayload:
		payload.entries = append([]ValueDomainEntryID(nil), payload.entries...)
		payload.definition.dependencies = append([]dependencyRequirement(nil), payload.definition.dependencies...)
		r.payload = payload
	default:
		panic("semantic: invalid domain payload")
	}
	return r
}

func (r valueDomainRecord) Entries() []ValueDomainEntryID {
	entries := r.entries()
	return slices.Clone(entries)
}

// entries borrows immutable accepted entry identities for internal readers.
func (r valueDomainRecord) entries() []ValueDomainEntryID {
	switch payload := r.payload.(type) {
	case staticDomainPayload:
		return payload.entries
	case dynamicDomainPayload:
		return payload.entries
	default:
		return nil
	}
}

func (r valueDomainRecord) entryAt(match domainEntryMatch) ValueDomainEntryID {
	entries := r.entries()
	if match < 1 || int(match) > len(entries) {
		panic("cli: accepted domain entry position is invalid")
	}
	return entries[int(match)-1]
}

func (r valueDomainRecord) DynamicDefinition() (dynamicDomainDefinition, bool) {
	payload, ok := r.payload.(dynamicDomainPayload)
	if !ok {
		return dynamicDomainDefinition{}, false
	}
	return payload.definition, payload.definition.Valid()
}

// domainEntryPresentationOwners reports the presentation authority captured
// with each accepted domain source. Consumers do not become owners merely by
// using the domain, so independent provider catalogs and Origin survive any
// number of shared or nested command uses.
func domainEntryPresentationOwners(domains []valueDomainRecord) map[ValueDomainEntryID]domainPresentation {
	owners := make(map[ValueDomainEntryID]domainPresentation)
	for _, domain := range domains {
		for _, entry := range domain.entries() {
			owners[entry] = domain.presentation
		}
	}
	return owners
}

// domainLifecycleRejection is established by the release-effective language.
// Binding resolves the exact authored position in the selected domain use to the
// accepted model identity; it never reevaluates lifecycle or other components.
type domainLifecycleRejection struct {
	match domainEntryMatch
	state LifecycleState
	entry ValueDomainEntryID
}

// The language establishes the exact authored entry position. Binding selects
// that entry in the accepted destination domain use, without another match.
func boundDomainEntry(model *model, destination ValueID, role componentRole, match domainEntryMatch) ValueDomainEntryID {
	if match == 0 || model == nil {
		return 0
	}
	var kind ValueDomainUseKind
	switch role {
	case componentScalar:
		kind = ValueDomainUseDestination
	case componentElement:
		kind = ValueDomainUseSequenceElement
	case componentKey:
		kind = ValueDomainUseMapKey
	case componentValue:
		kind = ValueDomainUseMapValue
	default:
		panic("cli: invalid domain component role")
	}
	for _, index := range model.ValueDomainIndexesForDestination(destination) {
		domain, ok := model.ValueDomain(index)
		if !ok {
			continue
		}
		use := valueDomainUseRecord{
			destination: destination,
			kind:        kind,
		}
		if !slices.Contains(domain.uses, use) {
			continue
		}
		return domain.entryAt(match)
	}
	panic("cli: effective domain match has no accepted entry")
}

func bindDomainLifecycleRejection(model *model, destination ValueID, role componentRole, outcome conversionOutcome) conversionOutcome {
	rejection, ok := outcome.err.(*inputRejectionError) //nolint:errorlint // Exact conversion-owned result.
	if !ok || rejection.domain.state == LifecycleStateUnknown {
		return outcome
	}
	bound := *rejection
	bound.domain.entry = boundDomainEntry(model, destination, role, rejection.domain.match)
	outcome.err = &bound
	return outcome
}

var errDomainContributionMembership = errors.New("cli: typed contribution is not an effective domain member")

// These failures reject an established typed contribution, not its producer.
func rejectedTypedContribution(err error) bool {
	if _, collision := err.(canonicalKeyCollisionError); collision { //nolint:errorlint // Exact validation outcome.
		return true
	}
	return exactErrorIdentity(err, errDomainContributionMembership)
}

// Typed membership establishes a canonical entry, never an alias. Static
// validation has no accepted model to bind; invocation settlement retains the
// exact match while doing the same membership work.
func evaluateTypedComponent(model *model, destination ValueID, role componentRole, language valueLanguage, value any) (evaluatedComponent, error) {
	result := evaluatedComponent{
		value: value,
	}
	if language.kind != valueLanguageKindDomain || language.DynamicDomain() {
		return result, nil
	}
	formatted, err := language.formatValue(value)
	if err != nil {
		return evaluatedComponent{}, errDomainContributionMembership
	}
	result.entry = boundDomainEntry(model, destination, role, formatted.match)
	return result, nil
}

func typedContributionValidity(definition destinationDefinition, value any) error {
	_, err := evaluateTypedContribution(nil, 0, definition, value)
	return err
}

// Validate actual typed shape before commitment. Retain the evaluated components
// only for an invocation. Keyed ordering is a separate existing proof; validate
// all key structure before membership so map iteration cannot affect failure.
func evaluateTypedContribution(model *model, destination ValueID, definition destinationDefinition, value any) (evaluatedWhole, error) {
	var result evaluatedWhole
	switch definition.Kind() {
	case destinationKindScalar:
		language, ok := definition.Language()
		if !ok {
			return result, errValueLanguageTypeMismatch
		}
		component, err := evaluateTypedComponent(model, destination, componentScalar, language, value)
		result.scalar = component
		return result, err
	case destinationKindSequence:
		language, ok := definition.Language()
		if !ok {
			return result, errValueLanguageTypeMismatch
		}
		values, ok := definition.UnpackSequence(value)
		if !ok {
			return result, errValueLanguageTypeMismatch
		}
		if model != nil {
			result.elements = make([]evaluatedComponent, 0, len(values))
		}
		for _, item := range values {
			component, err := evaluateTypedComponent(model, destination, componentElement, language, item)
			if err != nil {
				return evaluatedWhole{}, err
			}
			if model != nil {
				result.elements = append(result.elements, component)
			}
		}
	case destinationKindKeyed:
		language, ok := definition.KeyedLanguage()
		if !ok {
			return result, errValueLanguageTypeMismatch
		}
		entries, ok := definition.unpackKeyedEntries(value)
		if !ok {
			return result, errValueLanguageTypeMismatch
		}
		for _, entry := range entries {
			if !definition.EqualKey(entry.Key, entry.Key) {
				return result, errInvalidKeyedKey
			}
		}
		if model != nil {
			result.entries = make([]evaluatedEntry, 0, len(entries))
		}
		for _, entry := range entries {
			key, err := evaluateTypedComponent(model, destination, componentKey, language.key, entry.Key)
			if err != nil {
				return evaluatedWhole{}, err
			}
			component, err := evaluateTypedComponent(model, destination, componentValue, language.value, entry.Value)
			if err != nil {
				return evaluatedWhole{}, err
			}
			if model != nil {
				result.entries = append(result.entries, evaluatedEntry{
					key:   key,
					value: component,
				})
			}
		}
	case destinationKindOpaque, destinationKindDerived, destinationKindOptionalDerived,
		destinationKindFactRequired, destinationKindFactResolved:
		result.scalar.value = value
	default:
		panic("cli: typed contribution for an invalid destination")
	}
	return result, nil
}

func destinationHasDeferredDomain(definition destinationDefinition) bool {
	if language, ok := definition.Language(); ok {
		return language.DynamicDomain()
	}
	if language, ok := definition.KeyedLanguage(); ok {
		if language.key.DynamicDomain() {
			return true
		}
		return language.value.DynamicDomain()
	}
	return false
}

var errInvalidDynamicValueDomain = errors.New("cli: invalid dynamic value domain")

type dynamicDomainCallbackError struct{ cause error }

func (e dynamicDomainCallbackError) Error() string { return e.cause.Error() }
func (e dynamicDomainCallbackError) Unwrap() error { return e.cause }

type dynamicDomainDraft struct {
	ownerCommand      commandRef
	ownerCommandIndex int
	dependencies      []authoringDestinationDependency
	evaluate          func(context.Context, any, Dependencies) (*valueDomainState, error)
}

func stageDynamicValueDomain[C any, T comparable](values *Values[C], provide func(context.Context, *C, Dependencies, *ValueDomainBuilder[T]) error, dependencies []Dependency) ValueDomain[T] {
	snapshotValue := func(value any) (any, bool) {
		typed, ok := value.(T)
		return typed, ok
	}
	state := &valueDomainState{
		snapshot: snapshotValue,
	}
	if values == nil || values.session == nil {
		panicBuilderMisuse()
	}
	if provide == nil {
		state.issues = append(state.issues, "invalid dynamic domain declaration")
		domain := ValueDomain[T]{
			state: state,
		}
		return domain
	}
	descriptors, ok := dependencyDescriptors(dependencies)
	if !ok {
		state.issues = append(state.issues, "invalid dynamic domain dependency")
		domain := ValueDomain[T]{
			state: state,
		}
		return domain
	}
	var frozen []authoringDestinationDependency
	var frozenOK bool
	var owner commandRef
	values.session.use(func(draft *declarationDraft, command commandRef) {
		owner = command
		frozen, frozenOK = draft.freezeDependencies(descriptors)
	})
	if !frozenOK {
		state.issues = append(state.issues, "invalid dynamic domain dependency provenance")
		domain := ValueDomain[T]{
			state: state,
		}
		return domain
	}
	dynamic := &dynamicDomainDraft{
		ownerCommand: owner,
		dependencies: frozen,
	}
	dynamic.evaluate = func(ctx context.Context, raw any, resolved Dependencies) (*valueDomainState, error) {
		configuration, ok := raw.(*C)
		if !ok || configuration == nil {
			panic("cli: invalid dynamic value-domain configuration")
		}
		var callbackErr error
		domain, cause := captureValueDomain(func(value T) T { return value }, func(builder *ValueDomainBuilder[T]) {
			callbackErr = provide(ctx, configuration, resolved, builder)
		})
		if cause != nil {
			return nil, cause
		}
		if callbackErr != nil {
			failure := dynamicDomainCallbackError{
				cause: callbackErr,
			}
			return nil, failure
		}
		if !validValueDomainState(domain.state) {
			return nil, errInvalidDynamicValueDomain
		}
		return domain.state, nil
	}
	state.dynamic = dynamic
	domain := ValueDomain[T]{
		state: state,
	}
	return domain
}
