package cli

// GrammarProfiles declares grammar-profile switches for one command, selected by typed
// destinations. It is a callback-scoped declaration capability; its zero value and retained,
// concurrent, or post-callback use are invalid.
type GrammarProfiles[C any] struct {
	Config *C

	session *declarationSession
}

// GrammarProfileCases declares the cases of one grammar-profile switch. Config is the owning
// command configuration. The value is callback-scoped; its zero value and retained, concurrent,
// or post-callback use are invalid.
type GrammarProfileCases[C any, T comparable] struct {
	Config *C

	session   *declarationSession
	switchRef grammarProfileSwitchRef
}

// Switch declares a grammar-profile switch selected by destination and populates its cases through
// the callback.
func (p *GrammarProfiles[C]) Switch[T comparable](selector destinationLike[C, T], declare func(*GrammarProfileCases[C, T])) {
	if p == nil || p.session == nil {
		panicBuilderMisuse()
	}

	selectorHandle := destinationHandleOf(selector)
	equality := comparableValueEquality[T]()
	switchRef, valid := p.session.stageProfileSwitch(selectorHandle, equality, declare != nil)
	if !valid || declare == nil {
		return
	}

	cases := GrammarProfileCases[C, T]{
		Config:    p.Config,
		session:   p.session,
		switchRef: switchRef,
	}
	declare(&cases)
}

// Case declares a profile selected when the switch destination equals value.
func (c *GrammarProfileCases[C, T]) Case(value T, declare func(*CommandBuilder[C])) {
	record := grammarProfileCaseDraft{
		value: value,
	}
	c.declareCase(record, declare)
}

// Default declares the fallback profile used when no explicit case matches.
func (c *GrammarProfileCases[C, T]) Default(declare func(*CommandBuilder[C])) {
	record := grammarProfileCaseDraft{
		defaultCase: true,
	}
	c.declareCase(record, declare)
}

func (c *GrammarProfileCases[C, T]) declareCase(record grammarProfileCaseDraft, declare func(*CommandBuilder[C])) {
	if c == nil {
		panicBuilderMisuse()
	}
	if c.session == nil {
		panicBuilderMisuse()
	}
	if !c.switchRef.valid() {
		panicBuilderMisuse()
	}
	session := c.session
	draft, command, resume := session.suspend()
	defer resume()

	contribution := draft.beginContribution(session.application)
	defer contribution.rollback()

	_, switchOK := draft.grammarProfileSwitches.resolve(draft, c.switchRef)
	record.command = command
	record.switchRef = c.switchRef
	record.position = draft.nextPosition()
	record.valid = declare != nil
	if !switchOK {
		record.valid = false
	}
	profile := draft.grammarProfileCases.append(draft, record)
	if !record.valid {
		draft.reject(record.position, errInvalidAuthoringTransaction)
		return
	}

	child := session.prepareChild(command)
	builder := commandBuilder(c.Config, child, profile)
	invoke := func() {
		declare(builder)
	}
	if cause := child.invoke(invoke); cause != nil {
		abortBuilder(cause)
	}
	if contribution.rejected() {
		return
	}
	contribution.commit()
}

func (s *declarationSession) stageProfileSwitch(selector *destinationHandle, equal valueEquality, callbackPresent bool) (grammarProfileSwitchRef, bool) {
	if s == nil {
		panicBuilderMisuse()
	}
	if selector == nil {
		return grammarProfileSwitchRef{}, false
	}

	draft, command, release := s.acquire()
	defer release()
	relation, relationOK := draft.captureDestination(selector)
	valid := callbackPresent
	if valid {
		valid = relationOK
	}
	if valid {
		valid = equal != nil
	}
	position := draft.nextPosition()
	record := grammarProfileSwitchDraft{
		position: position,
		command:  command,
		selector: relation,
		equal:    equal,
		valid:    valid,
	}
	ref := draft.grammarProfileSwitches.append(draft, record)
	if !valid {
		draft.reject(record.position, errInvalidAuthoringTransaction)
	}

	return ref, valid
}

func (s *staticAcceptance) stageProfiles(rootInitial dialectInput) error {
	rootDialect, err := s.plan.dialect(rootInitial, -1, -1)
	if err != nil {
		return err
	}
	s.rootDialect = rootDialect
	s.candidate.Dialect(s.root, rootDialect)
	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		kind := record.kind
		if kind == declarationRecordGrammarProfileSwitch && !s.plan.draft.grammarProfileSwitches.entries[record.familyIndex].value.valid {
			panic("cli: validated grammar profile switch is invalid")
		}
		if kind == declarationRecordGrammarProfileCase && !s.plan.draft.grammarProfileCases.entries[record.familyIndex].value.valid {
			panic("cli: validated grammar profile case is invalid")
		}
	}
	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		position := s.plan.positionFor(index)
		switch record.kind {
		case declarationRecordGrammarProfileCase:
			var base dialectInput
			if record.commandIndex == -1 {
				base = s.rootDialect
			} else {
				ownerSlot := s.mustSlot(record.commandIndex)
				base = ownerSlot.dialect
			}
			owner := s.mustCommand(record.commandIndex)
			dialect, err := s.plan.dialect(base, record.commandIndex, index)
			if err != nil {
				return err
			}
			s.slots[index].profile = s.candidate.GrammarProfile(owner, position)
			s.slots[index].dialect = dialect
		case declarationRecordCommand:
			var base dialectInput
			switch {
			case record.profileIndex >= 0:
				profileSlot := s.mustSlot(record.profileIndex)
				base = profileSlot.dialect
			case record.commandIndex == -1:
				base = s.rootDialect
			default:
				parentSlot := s.mustSlot(record.commandIndex)
				base = parentSlot.dialect
			}
			dialect, err := s.plan.dialect(base, index, -1)
			if err != nil {
				return err
			}
			s.slots[index].dialect = dialect
			command := s.mustCommand(index)
			s.candidate.Dialect(command, dialect)
			if record.profileIndex >= 0 {
				profile := s.mustProfile(record.profileIndex)
				for _, entry := range s.slots[index].commandEntries {
					s.candidate.CommandEntryProfile(entry, profile, position)
				}
				def := s.slots[index].defaultRef
				if def.id.present() {
					s.candidate.DefaultProfile(def, profile, position)
				}
			}
		default:
			continue
		}
	}

	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		if record.kind != declarationRecordShortcut || record.profileIndex < 0 {
			continue
		}
		entry := s.slots[index].shortcutEntry
		profile := s.mustProfile(record.profileIndex)
		if !entry.id.present() {
			panic("cli: accepted shortcut entry identity is unavailable")
		}
		position := s.plan.positionFor(index)
		s.candidate.CommandEntryProfile(entry, profile, position)
	}
	return nil
}

func (c *declarationCandidate) GrammarProfileCase(profile grammarProfileRef, selector acceptanceDestinationRef, value any, equal valueEquality, dialect dialectInput, position declarationPosition) {
	c.mustOpen()
	if !profile.OwnedBy(c.owner) || !selector.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	profileIndex, profileRecord, profileOK := c.grammarProfileRecord(profile)
	_, selectorRecord, selectorOK := c.destinationRecord(selector)
	if !profileOK || !selectorOK || profileRecord.command != selectorRecord.command {
		c.reject(position)
		return
	}
	if equal == nil {
		panic("semantic: invalid grammar-profile case")
	}
	profileRecord.selector = selector.id
	profileRecord.value = value
	profileRecord.equal = equal
	profileRecord.dialect = acceptDialect(dialect)
	c.input.GrammarProfiles[profileIndex] = profileRecord
}

func (c *declarationCandidate) GrammarProfileDefaultCase(profile grammarProfileRef, selector acceptanceDestinationRef, value any, equal valueEquality, dialect dialectInput, position declarationPosition) {
	c.mustOpen()
	if !profile.OwnedBy(c.owner) || !selector.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	profileIndex, profileRecord, profileOK := c.grammarProfileRecord(profile)
	_, selectorRecord, selectorOK := c.destinationRecord(selector)
	if !profileOK || !selectorOK || profileRecord.command != selectorRecord.command {
		c.reject(position)
		return
	}
	if equal == nil {
		panic("semantic: invalid grammar-profile case")
	}
	profileRecord.selector = selector.id
	profileRecord.value = value
	profileRecord.equal = equal
	profileRecord.defaultCase = true
	profileRecord.dialect = acceptDialect(dialect)
	c.input.GrammarProfiles[profileIndex] = profileRecord
}

func (c *declarationCandidate) DestinationProfile(destination acceptanceDestinationRef, profile grammarProfileRef, position declarationPosition) {
	c.mustOpen()
	if !destination.OwnedBy(c.owner) || !profile.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.destinationRecord(destination)
	if !ok || record.command != c.grammarProfileCommand(profile) {
		c.reject(position)
		return
	}
	record.meta.profile = profile.id
	c.input.Destinations[index] = record
}

func (c *declarationCandidate) FlagProfile(flag acceptanceFlagRef, profile grammarProfileRef, position declarationPosition) {
	c.mustOpen()
	if !flag.OwnedBy(c.owner) || !profile.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.flagRecord(flag)
	if !ok || record.command != c.grammarProfileCommand(profile) {
		c.reject(position)
		return
	}
	record.meta.profile = profile.id
	c.input.Flags[index] = record
}

func (c *declarationCandidate) ArgumentFormProfile(form argumentFormRef, profile grammarProfileRef, position declarationPosition) {
	c.mustOpen()
	if !form.OwnedBy(c.owner) || !profile.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.argumentFormRecord(form)
	if !ok || record.command != c.grammarProfileCommand(profile) {
		c.reject(position)
		return
	}
	record.meta.profile = profile.id
	c.input.ArgumentForms[index] = record
}

func (c *declarationCandidate) CommandEntryProfile(entry commandEntryRef, profile grammarProfileRef, position declarationPosition) {
	c.mustOpen()
	if !entry.OwnedBy(c.owner) || !profile.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.commandEntryRecord(entry)
	if !ok || record.parent != c.grammarProfileCommand(profile) {
		c.reject(position)
		return
	}
	record.meta.profile = profile.id
	c.input.CommandEntries[index] = record
}

func (c *declarationCandidate) DefaultProfile(def defaultRef, profile grammarProfileRef, position declarationPosition) {
	c.mustOpen()
	if !def.OwnedBy(c.owner) || !profile.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.defaultRecord(def)
	if !ok || record.parent != c.grammarProfileCommand(profile) {
		c.reject(position)
		return
	}
	record.meta.profile = profile.id
	c.input.Defaults[index] = record
}

func (c *declarationCandidate) EnvironmentInputProfile(input environmentInputRef, profile grammarProfileRef, position declarationPosition) {
	c.mustOpen()
	if !input.OwnedBy(c.owner) || !profile.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.environmentInputRecord(input)
	if !ok || record.command != c.grammarProfileCommand(profile) {
		c.reject(position)
		return
	}
	record.meta.profile = profile.id
	c.input.EnvironmentInputs[index] = record
}

func (c *declarationCandidate) grammarProfileCommand(profile grammarProfileRef) CommandID {
	_, record, ok := c.grammarProfileRecord(profile)
	if !ok {
		return CommandID(0)
	}
	return record.command
}

func (c *declarationCandidate) ConditionPolicyCount() int {
	c.mustOpen()
	return len(c.input.ConditionPolicies)
}

func (c *declarationCandidate) ProviderProfile(provider providerRef, profile grammarProfileRef, position declarationPosition) {
	c.mustOpen()
	if !provider.OwnedBy(c.owner) || !profile.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.providerRecord(provider)
	if !ok || record.parent != c.grammarProfileCommand(profile) {
		c.reject(position)
		return
	}
	record.meta.profile = profile.id
	c.input.Providers[index] = record
}

func (c *declarationCandidate) RuleProfile(rule ruleRef, profile grammarProfileRef, position declarationPosition) {
	c.mustOpen()
	if !rule.OwnedBy(c.owner) || !profile.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.ruleRecord(rule)
	if !ok || record.command != c.grammarProfileCommand(profile) {
		c.reject(position)
		return
	}
	record.meta.profile = profile.id
	c.input.Rules[index] = record
}

func (c *declarationCandidate) AdvisoryProfile(advisory advisoryRef, profile grammarProfileRef, position declarationPosition) {
	c.mustOpen()
	if !advisory.OwnedBy(c.owner) || !profile.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.advisoryRecord(advisory)
	if !ok || record.command != c.grammarProfileCommand(profile) {
		c.reject(position)
		return
	}
	record.meta.profile = profile.id
	c.input.Advisories[index] = record
}

func (c *declarationCandidate) SignalPolicyProfile(policy signalPolicyRef, profile grammarProfileRef, position declarationPosition) {
	c.mustOpen()
	if !policy.OwnedBy(c.owner) || !profile.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.signalPolicyRecord(policy)
	if !ok || record.command != c.grammarProfileCommand(profile) {
		c.reject(position)
		return
	}
	record.meta.profile = profile.id
	c.input.SignalPolicies[index] = record
}

// replacementSubject is a bounded declaration-validation view over declaration
// families that participate in the generic replacement relationship. It is
// never published as semantic identity or used as a lookup authority.
type replacementSubject struct {
	identity  declarationReplacementIdentity
	command   CommandID
	flag      FlagID
	termKind  ArgumentTermKind
	profile   GrammarProfileID
	lifecycle ReleaseLifecycle
}

func validReplacementProfile(source, target GrammarProfileID) bool {
	if !source.present() {
		return !target.present()
	}
	return !target.present() || source == target
}

func validReplacementLifecycle(scheme ReleaseScheme, source, target ReleaseLifecycle) bool {
	if !scheme.valid() {
		return false
	}
	sourceOrders, err := resolveLifecycle(scheme, source)
	if err != nil {
		return false
	}
	targetOrders, err := resolveLifecycle(scheme, target)
	if err != nil {
		return false
	}
	var startOrder releaseOrderValue
	switch {
	case source.DeprecatedIn != "":
		startOrder = sourceOrders.deprecated
	case source.RemovedIn != "":
		startOrder = sourceOrders.removed
	default:
		return false
	}
	if target.IntroducedIn != "" {
		if scheme.compareOrder(targetOrders.introduced, startOrder) > 0 {
			return false
		}
	}
	if source.RemovedIn == "" {
		return target.RemovedIn == ""
	}
	if target.RemovedIn != "" {
		if scheme.compareOrder(targetOrders.removed, sourceOrders.removed) < 0 {
			return false
		}
	}
	return true
}

func subjectPosition(source declarationReplacementIdentity, relations []declarationReplacementRecord) declarationPosition {
	for _, relation := range relations {
		if relation.source == source {
			return relation.position
		}
	}
	return 0
}

type grammarProfileRecord struct {
	meta        recordMeta[GrammarProfileID]
	command     CommandID
	selector    ValueID
	value       any
	equal       valueEquality
	defaultCase bool
	dialect     dialect
}

func acceptGrammarProfileRecord(id GrammarProfileID, command CommandID, position declarationPosition) grammarProfileRecord {
	mustCommand(command)
	meta := acceptRecordMeta(id, position)
	record := grammarProfileRecord{
		meta:    meta,
		command: command,
	}
	return record
}

func (r grammarProfileRecord) Selector() (ValueID, bool) {
	return r.selector, r.selector.present()
}

func (r grammarProfileRecord) Value() (any, bool) {
	return r.value, !r.defaultCase && r.selector.present()
}

// ValuesEqual compares two erased selector values through the typed equality
// relation captured by this grammar profile.
func (r grammarProfileRecord) ValuesEqual(left, right any) bool {
	return r.equal.Equal(left, right)
}

// MatchesValue reports whether value matches one of this profile's cases using
// the same captured equality relation used at validation time.
func (r grammarProfileRecord) MatchesValue(value any) bool {
	return !r.defaultCase && r.selector.present() && r.equal.Equal(r.value, value)
}

func (r grammarProfileRecord) Dialect() (dialect, bool) {
	return r.dialect, r.dialect.commandMatching != NameMatchingUnknown
}
