package cli

import "sync"

type destinationAcceptanceInput struct {
	kind               destinationDeclarationKind
	sensitive          bool
	computation        authoringValueComputation
	binding            configurationBinding
	bindingRequired    bool
	domainUses         []authoringDomainUse
	definition         destinationDefinition
	definitionComplete bool
	definitionFinal    bool
}

func (d destinationDraft) acceptance() (destinationAcceptanceInput, bool) {
	if !d.valid {
		return destinationAcceptanceInput{}, false
	}
	if !d.intrinsic && d.storage == nil {
		return destinationAcceptanceInput{}, false
	}
	input := destinationAcceptanceInput{
		kind:               d.kind,
		sensitive:          d.sensitive,
		computation:        d.computation,
		binding:            d.binding,
		bindingRequired:    !d.intrinsic,
		domainUses:         d.domainUses,
		definition:         d.definition,
		definitionComplete: d.definitionComplete,
	}

	return input, true
}

func (d destinationAcceptanceInput) forRelease(scheme ReleaseScheme) (destinationDefinition, bool) {
	definition, valid := d.prepareDefinition()
	if !valid {
		return definition, false
	}
	if d.definitionFinal || len(d.domainUses) == 0 {
		return definition, true
	}

	switch definition.Kind() {
	case destinationKindScalar, destinationKindSequence:
		if len(d.domainUses) != 1 {
			return destinationDefinition{}, false
		}
		use := d.domainUses[0]
		want := ValueDomainUseDestination
		if definition.Kind() == destinationKindSequence {
			want = ValueDomainUseSequenceElement
		}
		if use.kind != want {
			return destinationDefinition{}, false
		}
		language, ok := eraseEffectiveDomainValueLanguage(use.state, scheme)
		if !ok {
			return destinationDefinition{}, false
		}
		return definition.rebindLanguage(language), true

	case destinationKindKeyed:
		keyed, ok := definition.KeyedLanguage()
		if !ok {
			return destinationDefinition{}, false
		}
		key := keyed.key
		value := keyed.value
		var seenKey bool
		var seenValue bool
		for _, use := range d.domainUses {
			language, ok := eraseEffectiveDomainValueLanguage(use.state, scheme)
			if !ok {
				return destinationDefinition{}, false
			}
			switch use.kind {
			case ValueDomainUseMapKey:
				if seenKey {
					return destinationDefinition{}, false
				}
				seenKey = true
				key = language
			case ValueDomainUseMapValue:
				if seenValue {
					return destinationDefinition{}, false
				}
				seenValue = true
				value = language
			default:
				return destinationDefinition{}, false
			}
		}
		effective, ok := keyed.rebind(key, value)
		if !ok {
			return destinationDefinition{}, false
		}
		return definition.rebindKeyedLanguage(effective), true
	default:
		return destinationDefinition{}, false
	}
}

func (d destinationAcceptanceInput) prepareDefinition() (destinationDefinition, bool) {
	if !d.definition.Valid() {
		return destinationDefinition{}, false
	}
	if !d.definitionComplete {
		return destinationDefinition{}, false
	}
	return d.definition, true
}

func (d destinationAcceptanceInput) signedInteger() bool {
	definition, ok := d.prepareDefinition()
	if !ok {
		return false
	}
	language, ok := definition.Language()
	if !ok {
		return false
	}
	if language.kind != valueLanguageKindBuiltin {
		return false
	}
	return language.name == builtinValueLanguageNameInt
}

func destinationHandleOf[C, T any](destination destinationLike[C, T]) *destinationHandle {
	if destination == nil {
		return nil
	}
	return destination.destinationHandle()
}

// Destination is the typed callback-scoped handle for a Commandment-managed configuration value.
// C is the owning command configuration type and T is the complete value type. Its zero value is
// invalid; copies identify the same staged destination, and retained, concurrent, or cross-scope
// use is builder lifecycle misuse.
type Destination[C, T any] struct {
	handle *destinationHandle
}

type destinationLike[C, T any] interface {
	destinationFor(config *C, value *T)
	destinationHandle() *destinationHandle
}

func (d Destination[C, T]) destinationFor(*C, *T) {}

func (d Destination[C, T]) destinationHandle() *destinationHandle {
	return d.handle
}

// Sensitive marks this destination as sensitive without changing producer provenance.
func (d Destination[C, T]) Sensitive() Destination[C, T] {
	setDestinationSensitive(d.handle, true)
	return d
}

func setDestinationSensitive(handle *destinationHandle, sensitive bool) {
	if handle == nil || handle.session == nil {
		panicBuilderMisuse()
	}

	handle.session.use(func(draft *declarationDraft, _ commandRef) {
		identity, ok := handle.currentIdentity().(stagedDestinationIdentity)
		if !ok {
			return
		}
		if !identity.ref.ownedBy(draft.identity) {
			panic("cli: issued destination reference changed owner")
		}

		record, ok := draft.destinations.resolve(draft, identity.ref)
		if !ok || record.handle != handle {
			panic("cli: issued destination draft cannot resolve")
		}
		record.sensitive = sensitive
	})
}

type destinationDeclarationKind uint8

const (
	destinationDeclarationInvalid destinationDeclarationKind = iota
	destinationDeclarationValue
	destinationDeclarationSequence
	destinationDeclarationKeyed
	destinationDeclarationOpaque
	destinationDeclarationDerived
	destinationDeclarationOptionalDerived
	destinationDeclarationFactRequired
	destinationDeclarationFactResolved
)

// stageDestinationAt requires an acquired session use.
func (s *declarationSession) stageDestinationAt(profile grammarProfileCaseRef, position declarationPosition, destination destinationDraft) (destinationRef, *destinationHandle) {
	draft := s.draft
	if draft == nil {
		panic("cli: active declaration session has no draft")
	}
	frozen, ok := destination.computation.freeze(draft)
	if ok {
		destination.computation = frozen
	} else {
		destination.valid = false
	}
	handle := &destinationHandle{
		session:  s,
		snapshot: destination.definition.snapshot,
	}
	destination.position = position
	destination.command = s.command
	destination.profile = profile
	destination.handle = handle
	destination.domainUses = append([]authoringDomainUse(nil), destination.domainUses...)
	destination.intrinsic = false
	ref := draft.destinations.append(draft, destination)
	handle.setStagedIdentity(ref)
	return ref, handle
}

func (s *declarationSession) stageDestination(profile grammarProfileCaseRef, destination destinationDraft) *destinationHandle {
	if s == nil {
		panicBuilderMisuse()
	}

	var handle *destinationHandle
	s.use(func(draft *declarationDraft, _ commandRef) {
		position := draft.nextPosition()
		_, handle = s.stageDestinationAt(profile, position, destination)
	})
	return handle
}

func (d *declarationDraft) stagedDestinationRef(destination *destinationHandle) (destinationRef, bool) {
	if destination == nil {
		return destinationRef{}, false
	}
	identity, ok := destination.currentIdentity().(stagedDestinationIdentity)
	if !ok || !identity.ref.ownedBy(d.identity) {
		return destinationRef{}, false
	}
	return identity.ref, true
}

func (s *staticAcceptance) stageDestination(index int, destinationValue destinationAcceptanceInput) (acceptanceDestinationRef, error) {
	if index < 0 || index >= len(s.plan.records) {
		panic("cli: static destination record index is invalid")
	}
	record := s.plan.records[index]
	owner := s.mustCommand(record.commandIndex)
	definition, valid := destinationValue.forRelease(s.metadata.release)
	if !valid {
		return acceptanceDestinationRef{}, errStaticDeclarationRejected
	}
	if destinationValue.bindingRequired && !destinationValue.binding.Valid() {
		panic("cli: validated static destination has no configuration binding")
	}
	position := s.plan.positionFor(index)
	destination := s.candidate.Destination(s.plan.destinationRefs[index], owner, position, definition, destinationValue.binding)
	s.candidate.DestinationSensitive(destination, destinationValue.sensitive, position)
	s.slots[index].destination = destination
	if staged, ok := s.plan.destinationRefs[index]; ok {
		s.destinations[staged] = destination
	}
	if profile, profiled := s.profileForIndex(record.profileIndex); profiled {
		s.candidate.DestinationProfile(destination, profile, position)
	}
	origin := s.candidate.commandOrigin(owner.id)
	if err := s.stageDomains(destinationValue, destination, position, origin); err != nil {
		return acceptanceDestinationRef{}, err
	}
	return destination, nil
}

// destinationRecord owns one exact typed semantic destination independently
// from any declaration that contributes grammar or presentation for it.
type destinationRecord struct {
	birth      destinationRef
	meta       recordMeta[ValueID]
	command    CommandID
	definition destinationDefinition
	binding    configurationBinding
	producers  []valueProducerRecord
	sensitive  bool
}

func acceptDestinationRecord(birth destinationRef, id ValueID, command CommandID, position declarationPosition, definition destinationDefinition, binding configurationBinding) destinationRecord {
	mustCommand(command)
	if !definition.Valid() {
		panic("semantic: invalid destination definition")
	}
	meta := acceptRecordMeta(id, position)
	record := destinationRecord{
		birth:      birth,
		meta:       meta,
		command:    command,
		definition: definition,
		binding:    binding,
	}
	return record
}

func (r destinationRecord) Definition() (destinationDefinition, bool) {
	return r.definition, r.definition.Valid()
}

func (r destinationRecord) Binding() (configurationBinding, bool) {
	return r.binding, r.binding.Valid()
}

type destinationIdentity interface{ destinationIdentity() }

type stagedDestinationIdentity struct{ ref destinationRef }

func (stagedDestinationIdentity) destinationIdentity() {}

type destinationBinding struct {
	birth destinationRef
	scope identityScope
	id    ValueID
}

func (destinationBinding) destinationIdentity() {}

type acceptedDestinationIdentity destinationBinding

func (acceptedDestinationIdentity) destinationIdentity() {}

type destinationHandle struct {
	mu       sync.RWMutex
	session  *declarationSession
	identity destinationIdentity
	snapshot func(any) (any, bool)
}

func (h *destinationHandle) currentIdentity() destinationIdentity {
	if h == nil {
		return nil
	}
	h.mu.RLock()
	identity := h.identity
	h.mu.RUnlock()
	return identity
}

func (h *destinationHandle) setStagedIdentity(ref destinationRef) {
	if h == nil || !ref.valid() {
		panic("cli: invalid staged destination")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.identity != nil {
		panic("cli: destination identity already initialized")
	}
	h.identity = stagedDestinationIdentity{
		ref: ref,
	}
}

func (h *destinationHandle) snapshotValue(value any) (any, bool) {
	if h == nil || h.snapshot == nil {
		return nil, false
	}
	return h.snapshot(value)
}

type destinationAcceptance struct {
	handle   *destinationHandle
	identity acceptedDestinationIdentity
}

func prepareDestinationAcceptance(handle *destinationHandle, identity acceptedDestinationIdentity) destinationAcceptance {
	if handle == nil {
		panic("cli: invalid destination acceptance")
	}
	if !identity.scope.valid() {
		panic("cli: invalid destination acceptance")
	}
	if !identity.id.present() {
		panic("cli: invalid destination acceptance")
	}
	if staged, ok := handle.currentIdentity().(stagedDestinationIdentity); !ok || staged.ref != identity.birth {
		panic("cli: destination identity is not staged")
	}
	acceptance := destinationAcceptance{
		handle:   handle,
		identity: identity,
	}
	return acceptance
}

// validate checks a deferred acceptance before any surrounding transaction
// advances. Publication itself is an infallible identity assignment.
func (a destinationAcceptance) validate() {
	if a.handle == nil {
		panic("cli: unprepared destination acceptance")
	}
	if !a.identity.scope.valid() {
		panic("cli: unprepared destination acceptance")
	}
	if !a.identity.id.present() {
		panic("cli: unprepared destination acceptance")
	}
	if staged, ok := a.handle.currentIdentity().(stagedDestinationIdentity); !ok || staged.ref != a.identity.birth {
		panic("cli: destination identity is not staged")
	}
}

func (a destinationAcceptance) publish() {
	if a.handle == nil {
		panic("cli: unprepared destination acceptance")
	}
	a.handle.mu.Lock()
	a.handle.identity = a.identity
	a.handle.mu.Unlock()
}

func stagedDestinationOwnedBy(handle *destinationHandle, owner *draftIdentity) bool {
	if handle == nil || owner == nil {
		return false
	}
	identity, ok := handle.currentIdentity().(stagedDestinationIdentity)
	return ok && identity.ref.ownedBy(owner)
}

func (r destinationRecord) snapshot() destinationRecord {
	producers := append([]valueProducerRecord(nil), r.producers...)
	for j := range producers {
		producers[j].source = producers[j].source.snapshot()
		if value, ok := producers[j].payload.(staticProducerValue); ok {
			value.value = snapshotMutableValue(value.value)
			producers[j].payload = value
		}
	}
	r.producers = producers
	return r
}
