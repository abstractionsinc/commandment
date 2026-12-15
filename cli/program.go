package cli

import (
	"cmp"
	"slices"
)

// program is the immutable application-lifetime semantic substrate
// published by successful static compilation. It contains accepted canonical
// records plus private derived indexes. It owns no declaration-staging state.
type program struct {
	staticRecords

	application applicationMetadata
	baseline    staticIdentityBaseline
	grammar     grammarModel

	commands          map[CommandID]commandRecord
	destinations      map[ValueID]destinationRecord
	flags             map[FlagID]flagRecord
	flagSpellings     map[FlagSpellingID]flagSpellingRecord
	argumentForms     map[ArgumentFormID]argumentFormRecord
	argumentTerms     map[ArgumentTermID]argumentTermRecord
	commandEntries    map[CommandEntryID]commandEntryRecord
	actionEntries     map[ActionEntryID]actionEntryRecord
	defaults          map[CommandDefaultID]defaultRecord
	providers         map[CommandProviderID]providerRecord
	rules             map[RuleID]ruleRecord
	advisories        map[advisoryID]advisoryRecord
	signalPolicies    map[SignalPolicyID]signalPolicyRecord
	domainEntries     map[ValueDomainEntryID]domainEntryRecord
	environmentInputs map[EnvironmentInputID]environmentInputRecord
	grammarProfiles   map[GrammarProfileID]grammarProfileRecord
	signalEndpoints   map[SignalEndpointID]signalEndpointRecord
	signalCounters    map[SignalCounterID]signalCounterRecord

	childrenByCommand       map[CommandID][]CommandID
	destinationsByCommand   map[CommandID][]destinationRecord
	flagsByCommand          map[CommandID][]flagRecord
	flagSpellingsByFlag     map[FlagID][]flagSpellingRecord
	formsByCommand          map[CommandID][]argumentFormRecord
	termsByForm             map[ArgumentFormID][]argumentTermRecord
	entriesByParent         map[CommandID][]commandEntryRecord
	actionsByParent         map[CommandID][]actionEntryRecord
	defaultsByParent        map[CommandID][]defaultRecord
	providersByParent       map[CommandID][]providerRecord
	rulesByCommand          map[CommandID][]ruleRecord
	advisoriesByCommand     map[CommandID][]advisoryRecord
	signalPoliciesByCommand map[CommandID][]signalPolicyRecord
	environmentByCommand    map[CommandID][]environmentInputRecord
	profilesByCommand       map[CommandID][]grammarProfileRecord
	endpointsByCommand      map[CommandID][]signalEndpointRecord
	countersByPolicy        map[SignalPolicyID][]signalCounterRecord
	conditionsByCommand     map[CommandID][]staticConditionPolicyRecord
	noticeByCommand         map[CommandID][]noticeSuppressionRecord
	signalScopesByCommand   map[CommandID][]signalPolicyScope
	helpGroupsByCommand     map[CommandID][]helpGroupRecord
	domainsByDestination    map[ValueID][]int
	replacementsByCommand   map[CommandID][]declarationReplacementRecord
}

// freezeStaticProgram publishes accepted static records, grammar, and application metadata
// as one immutable application-lifetime semantic view. Zero grammar or metadata means that
// optional accepted partition was not declared.
func freezeStaticProgram(records staticRecords, baseline staticIdentityBaseline, grammar grammarModel, application applicationMetadata) program {
	if !baseline.valid {
		panic("semantic: invalid static identity baseline")
	}
	idOfCommand := func(record commandRecord) CommandID { return record.meta.id }
	idOfDestination := func(record destinationRecord) ValueID { return record.meta.id }
	idOfFlag := func(record flagRecord) FlagID { return record.meta.id }
	idOfFlagSpelling := func(record flagSpellingRecord) FlagSpellingID { return record.meta.id }
	idOfArgumentForm := func(record argumentFormRecord) ArgumentFormID { return record.meta.id }
	idOfArgumentTerm := func(record argumentTermRecord) ArgumentTermID { return record.meta.id }
	idOfCommandEntry := func(record commandEntryRecord) CommandEntryID { return record.meta.id }
	idOfActionEntry := func(record actionEntryRecord) ActionEntryID { return record.meta.id }
	idOfDefault := func(record defaultRecord) CommandDefaultID { return record.meta.id }
	idOfProvider := func(record providerRecord) CommandProviderID { return record.meta.id }
	idOfRule := func(record ruleRecord) RuleID { return record.meta.id }
	idOfAdvisory := func(record advisoryRecord) advisoryID { return record.meta.id }
	idOfSignalPolicy := func(record signalPolicyRecord) SignalPolicyID { return record.meta.id }
	idOfDomainEntry := func(record domainEntryRecord) ValueDomainEntryID { return record.meta.id }
	idOfEnvironmentInput := func(record environmentInputRecord) EnvironmentInputID { return record.meta.id }
	idOfGrammarProfile := func(record grammarProfileRecord) GrammarProfileID { return record.meta.id }
	idOfSignalEndpoint := func(record signalEndpointRecord) SignalEndpointID { return record.meta.id }
	idOfSignalCounter := func(record signalCounterRecord) SignalCounterID { return record.meta.id }
	indexedCommands := indexRecords(records.commands, idOfCommand)
	indexedDestinations := indexRecords(records.destinations, idOfDestination)
	indexedFlags := indexRecords(records.flags, idOfFlag)
	indexedFlagSpellings := indexRecords(records.flagSpellings, idOfFlagSpelling)
	indexedArgumentForms := indexRecords(records.argumentForms, idOfArgumentForm)
	indexedArgumentTerms := indexRecords(records.argumentTerms, idOfArgumentTerm)
	indexedCommandEntries := indexRecords(records.commandEntries, idOfCommandEntry)
	indexedActionEntries := indexRecords(records.actionEntries, idOfActionEntry)
	indexedDefaults := indexRecords(records.defaults, idOfDefault)
	indexedProviders := indexRecords(records.providers, idOfProvider)
	indexedRules := indexRecords(records.rules, idOfRule)
	indexedAdvisories := indexRecords(records.advisories, idOfAdvisory)
	indexedSignalPolicies := indexRecords(records.signalPolicies, idOfSignalPolicy)
	indexedDomainEntries := indexRecords(records.domainEntries, idOfDomainEntry)
	indexedEnvironmentInputs := indexRecords(records.environmentInputs, idOfEnvironmentInput)
	indexedGrammarProfiles := indexRecords(records.grammarProfiles, idOfGrammarProfile)
	indexedSignalEndpoints := indexRecords(records.signalEndpoints, idOfSignalEndpoint)
	indexedSignalCounters := indexRecords(records.signalCounters, idOfSignalCounter)
	model := program{
		application:       application,
		staticRecords:     records,
		baseline:          baseline,
		grammar:           grammar,
		commands:          indexedCommands,
		destinations:      indexedDestinations,
		flags:             indexedFlags,
		flagSpellings:     indexedFlagSpellings,
		argumentForms:     indexedArgumentForms,
		argumentTerms:     indexedArgumentTerms,
		commandEntries:    indexedCommandEntries,
		actionEntries:     indexedActionEntries,
		defaults:          indexedDefaults,
		providers:         indexedProviders,
		rules:             indexedRules,
		advisories:        indexedAdvisories,
		signalPolicies:    indexedSignalPolicies,
		domainEntries:     indexedDomainEntries,
		environmentInputs: indexedEnvironmentInputs,
		grammarProfiles:   indexedGrammarProfiles,
		signalEndpoints:   indexedSignalEndpoints,
		signalCounters:    indexedSignalCounters,
	}
	buildDeclarationScopeIndexes(&model)
	return model
}

func indexRecords[I comparable, R any](records []R, identity func(R) I) map[I]R {
	result := make(map[I]R, len(records))
	for _, record := range records {
		id := identity(record)
		if _, exists := result[id]; exists {
			panic("semantic: duplicate record identity")
		}
		result[id] = record
	}
	return result
}

func (p program) Application() applicationMetadata { return p.application }

func (p program) Valid() bool { return p.baseline.valid }

func (p program) Grammar() (grammarModel, bool) {
	return p.grammar, p.grammar.Valid()
}

// EffectiveGrammar returns the immutable grammar visible at this reader's
// current frontier. A static view has no operation-local additions, so its
// compiled GrammarModel is already the effective reader.
func (p program) EffectiveGrammar() (grammarView, bool) {
	grammar, ok := p.Grammar()
	if !ok {
		return nil, false
	}
	return grammar, true
}

func (p program) Command(id CommandID) (commandRecord, bool) {
	record, ok := p.commands[id]
	return record, ok
}

func (p program) Destination(id ValueID) (destinationRecord, bool) {
	record, ok := p.destinations[id]
	return record, ok
}

func (p program) Flag(id FlagID) (flagRecord, bool) {
	record, ok := p.flags[id]
	return record, ok
}

func (p program) FlagSpelling(id FlagSpellingID) (flagSpellingRecord, bool) {
	record, ok := p.flagSpellings[id]
	return record, ok
}

func (p program) ArgumentForm(id ArgumentFormID) (argumentFormRecord, bool) {
	record, ok := p.argumentForms[id]
	return record, ok
}

func (p program) ArgumentTerm(id ArgumentTermID) (argumentTermRecord, bool) {
	record, ok := p.argumentTerms[id]
	return record, ok
}

func (p program) CommandEntry(id CommandEntryID) (commandEntryRecord, bool) {
	record, ok := p.commandEntries[id]
	return record, ok
}

func (p program) ActionEntry(id ActionEntryID) (actionEntryRecord, bool) {
	record, ok := p.actionEntries[id]
	return record, ok
}

func (p program) Default(id CommandDefaultID) (defaultRecord, bool) {
	record, ok := p.defaults[id]
	return record, ok
}

func (p program) Provider(id CommandProviderID) (providerRecord, bool) {
	record, ok := p.providers[id]
	return record, ok
}

func (p program) Rule(id RuleID) (ruleRecord, bool) {
	record, ok := p.rules[id]
	return record, ok
}

func (p program) Advisory(id advisoryID) (advisoryRecord, bool) {
	record, ok := p.advisories[id]
	return record, ok
}

func (p program) SignalPolicy(id SignalPolicyID) (signalPolicyRecord, bool) {
	record, ok := p.signalPolicies[id]
	return record, ok
}

func (p program) DomainEntry(id ValueDomainEntryID) (domainEntryRecord, bool) {
	record, ok := p.domainEntries[id]
	return record, ok
}

func (p program) EnvironmentInput(id EnvironmentInputID) (environmentInputRecord, bool) {
	record, ok := p.environmentInputs[id]
	return record, ok
}

func (p program) GrammarProfile(id GrammarProfileID) (grammarProfileRecord, bool) {
	record, ok := p.grammarProfiles[id]
	return record, ok
}

func (p program) SignalEndpoint(id SignalEndpointID) (signalEndpointRecord, bool) {
	record, ok := p.signalEndpoints[id]
	return record, ok
}

func (p program) SignalCounter(id SignalCounterID) (signalCounterRecord, bool) {
	record, ok := p.signalCounters[id]
	return record, ok
}

func (p program) ValueDomainCount() int { return len(p.valueDomains) }

func (p program) ValueDomain(index int) (valueDomainRecord, bool) {
	if index < 0 || index >= len(p.valueDomains) {
		return valueDomainRecord{}, false
	}
	return p.valueDomains[index].snapshot(), true
}

// present reports whether a CommandID contains a nonzero canonical identity;
// sibling semantic identity types use the same private representation rule.
func (id CommandID) present() bool { return id != 0 }

func (id ValueID) present() bool { return id != 0 }

func (id FlagID) present() bool { return id != 0 }

func (id FlagSpellingID) present() bool { return id != 0 }

func (id ArgumentFormID) present() bool { return id != 0 }

func (id ArgumentTermID) present() bool { return id != 0 }

func (id CommandEntryID) present() bool { return id != 0 }

func (id ActionEntryID) present() bool { return id != 0 }

func (id CommandDefaultID) present() bool { return id != 0 }

func (id CommandProviderID) present() bool { return id != 0 }

func (id RuleID) present() bool { return id != 0 }

func (id SignalPolicyID) present() bool { return id != 0 }

func (id ValueDomainEntryID) present() bool { return id != 0 }

func (id EnvironmentInputID) present() bool { return id != 0 }

func (id GrammarProfileID) present() bool { return id != 0 }

func (id SignalEndpointID) present() bool { return id != 0 }

func (id SignalCounterID) present() bool { return id != 0 }

func (id ValueCandidateID) present() bool { return id != 0 }

func (id InputSourceID) present() bool { return id.value != 0 }

func (id InputOriginID) present() bool { return id.value != 0 }

type advisoryID uint32

func (id advisoryID) present() bool { return id != 0 }

type identityCounter struct {
	last uint32
}

func (c *identityCounter) allocate() uint32 {
	if c.last == ^uint32(0) {
		panic("semantic: identity family exhausted")
	}
	c.last++
	return c.last
}

type declarationIdentities struct {
	sealed bool

	command          identityCounter
	destination      identityCounter
	flag             identityCounter
	flagSpelling     identityCounter
	argumentForm     identityCounter
	argumentTerm     identityCounter
	commandEntry     identityCounter
	actionEntry      identityCounter
	defaultCommand   identityCounter
	provider         identityCounter
	rule             identityCounter
	advisory         identityCounter
	signalPolicy     identityCounter
	domainEntry      identityCounter
	environmentInput identityCounter
	grammarProfile   identityCounter
	signalEndpoint   identityCounter
	signalCounter    identityCounter
}

func restoreDeclarationIdentities(baseline staticIdentityBaseline) *declarationIdentities {
	if !baseline.valid {
		panic("semantic: invalid static identity baseline")
	}
	state := baseline.state
	state.sealed = false
	return &state
}

func (id *declarationIdentities) mustState() *declarationIdentities {
	if id == nil {
		panic("semantic: invalid identity scope")
	}
	return id
}

func (id *declarationIdentities) mutableState() *declarationIdentities {
	state := id.mustState()
	if state.sealed {
		panic("semantic: sealed identity scope")
	}
	return state
}

// AllocateCommandID and the sibling allocation methods are serialized
// commit-time operations. Deterministic semantic commit order, not goroutine
// scheduling, decides final IDs.
func (id *declarationIdentities) AllocateCommandID() CommandID {
	state := id.mutableState()
	nextCommand := state.command.allocate()
	return CommandID(nextCommand)
}

func (id *declarationIdentities) AllocateDestinationID() ValueID {
	state := id.mutableState()
	nextDestination := state.destination.allocate()
	return ValueID(nextDestination)
}

func (id *declarationIdentities) AllocateFlagID() FlagID {
	state := id.mutableState()
	nextFlag := state.flag.allocate()
	return FlagID(nextFlag)
}

func (id *declarationIdentities) AllocateFlagSpellingID() FlagSpellingID {
	state := id.mutableState()
	nextFlagSpelling := state.flagSpelling.allocate()
	return FlagSpellingID(nextFlagSpelling)
}

func (id *declarationIdentities) AllocateArgumentFormID() ArgumentFormID {
	state := id.mutableState()
	nextArgumentForm := state.argumentForm.allocate()
	return ArgumentFormID(nextArgumentForm)
}

func (id *declarationIdentities) AllocateArgumentTermID() ArgumentTermID {
	state := id.mutableState()
	nextArgumentTerm := state.argumentTerm.allocate()
	return ArgumentTermID(nextArgumentTerm)
}

func (id *declarationIdentities) AllocateCommandEntryID() CommandEntryID {
	state := id.mutableState()
	nextCommandEntry := state.commandEntry.allocate()
	return CommandEntryID(nextCommandEntry)
}

func (id *declarationIdentities) AllocateActionEntryID() ActionEntryID {
	state := id.mutableState()
	nextActionEntry := state.actionEntry.allocate()
	return ActionEntryID(nextActionEntry)
}

func (id *declarationIdentities) AllocateDefaultID() CommandDefaultID {
	state := id.mutableState()
	nextDefault := state.defaultCommand.allocate()
	return CommandDefaultID(nextDefault)
}

func (id *declarationIdentities) AllocateProviderID() CommandProviderID {
	state := id.mutableState()
	nextProvider := state.provider.allocate()
	return CommandProviderID(nextProvider)
}

func (id *declarationIdentities) AllocateRuleID() RuleID {
	state := id.mutableState()
	nextRule := state.rule.allocate()
	return RuleID(nextRule)
}

func (id *declarationIdentities) AllocateAdvisoryID() advisoryID {
	state := id.mutableState()
	nextAdvisory := state.advisory.allocate()
	return advisoryID(nextAdvisory)
}

func (id *declarationIdentities) AllocateSignalPolicyID() SignalPolicyID {
	state := id.mutableState()
	nextSignalPolicy := state.signalPolicy.allocate()
	return SignalPolicyID(nextSignalPolicy)
}

func (id *declarationIdentities) AllocateDomainEntryID() ValueDomainEntryID {
	state := id.mutableState()
	nextDomainEntry := state.domainEntry.allocate()
	return ValueDomainEntryID(nextDomainEntry)
}

func (id *declarationIdentities) AllocateEnvironmentInputID() EnvironmentInputID {
	state := id.mutableState()
	nextEnvironmentInput := state.environmentInput.allocate()
	return EnvironmentInputID(nextEnvironmentInput)
}

func (id *declarationIdentities) AllocateGrammarProfileID() GrammarProfileID {
	state := id.mutableState()
	nextGrammarProfile := state.grammarProfile.allocate()
	return GrammarProfileID(nextGrammarProfile)
}

func (id *declarationIdentities) AllocateSignalEndpointID() SignalEndpointID {
	state := id.mutableState()
	nextSignalEndpoint := state.signalEndpoint.allocate()
	return SignalEndpointID(nextSignalEndpoint)
}

func (id *declarationIdentities) AllocateSignalCounterID() SignalCounterID {
	state := id.mutableState()
	nextSignalCounter := state.signalCounter.allocate()
	return SignalCounterID(nextSignalCounter)
}

type staticIdentityScope struct {
	*declarationIdentities
}

func allocateStaticIdentityScope() staticIdentityScope {
	identities := new(declarationIdentities)
	scope := staticIdentityScope{
		declarationIdentities: identities,
	}
	return scope
}

type staticIdentityBaseline struct {
	valid bool
	state declarationIdentities
}

func (id staticIdentityScope) Seal() staticIdentityBaseline {
	state := id.mustState()
	state.sealed = true
	baseline := staticIdentityBaseline{
		valid: true,
		state: *state,
	}
	return baseline
}

// declarationPosition is the source-program position of one committed
// declaration contribution inside its owning declaration stream. Position is
// separate from semantic identity and does not encode precedence.
type declarationPosition uint32

type recordMeta[I interface{ present() bool }] struct {
	id       I
	position declarationPosition
	profile  GrammarProfileID
}

func acceptRecordMeta[I interface{ present() bool }](id I, position declarationPosition) recordMeta[I] {
	if !id.present() {
		panic("semantic: invalid record identity")
	}
	meta := recordMeta[I]{
		id:       id,
		position: position,
	}
	return meta
}

// declarationRecordInput is an acceptance-boundary carrier for exact typed record
// families. It is not semantic authority after construction; NewStaticRecords
// snapshots each slice into immutable canonical storage.
type declarationRecordInput struct {
	IntrinsicActions   intrinsicActions
	Commands           []commandRecord
	Destinations       []destinationRecord
	Flags              []flagRecord
	FlagSpellings      []flagSpellingRecord
	ArgumentForms      []argumentFormRecord
	ArgumentTerms      []argumentTermRecord
	CommandEntries     []commandEntryRecord
	ActionEntries      []actionEntryRecord
	Defaults           []defaultRecord
	Providers          []providerRecord
	Rules              []ruleRecord
	Advisories         []advisoryRecord
	SignalPolicies     []signalPolicyRecord
	DomainEntries      []domainEntryRecord
	ValueDomains       []valueDomainRecord
	EnvironmentInputs  []environmentInputRecord
	GrammarProfiles    []grammarProfileRecord
	SignalEndpoints    []signalEndpointRecord
	SignalCounters     []signalCounterRecord
	ConditionPolicies  []conditionPolicyRecord
	NoticeSuppressions []noticeSuppressionRecord
	SignalPolicyScopes []signalPolicyScope
	HelpGroups         []helpGroupRecord
	Replacements       []declarationReplacementRecord
}

// staticRecords is immutable canonical storage for accepted static semantic
// records. Exact typed families remain separate; there is no universal
// declaration ID, registry key, or string lookup authority.
type staticRecords struct {
	records

	intrinsicActions intrinsicActions
}

func freezeStaticRecords(input declarationRecordInput) staticRecords {
	frozen := freezeRecords(input)
	result := staticRecords{
		intrinsicActions: input.IntrinsicActions,
		records:          frozen,
	}
	return result
}

func (r staticRecords) IntrinsicActions() (intrinsicActions, bool) {
	return r.intrinsicActions, r.intrinsicActions.Valid()
}

func mustCommand(id CommandID) {
	if !id.present() {
		panic("semantic: invalid command identity")
	}
}

func mustDestination(id ValueID) {
	if !id.present() {
		panic("semantic: invalid destination identity")
	}
}

type staticConditionPolicyRecord struct {
	record  conditionPolicyRecord
	ordinal int
}

const replacementCommandCapacity = 2

// buildDeclarationScopeIndexes derives immutable static scope indexes once when
// the application-lifetime declarations are published. Operation-local models
// use these indexes as their base and store only publication overlays.
func buildDeclarationScopeIndexes(model *program) {
	model.childrenByCommand = make(map[CommandID][]CommandID)
	model.destinationsByCommand = make(map[CommandID][]destinationRecord)
	model.flagsByCommand = make(map[CommandID][]flagRecord)
	model.flagSpellingsByFlag = make(map[FlagID][]flagSpellingRecord)
	model.formsByCommand = make(map[CommandID][]argumentFormRecord)
	model.termsByForm = make(map[ArgumentFormID][]argumentTermRecord)
	model.entriesByParent = make(map[CommandID][]commandEntryRecord)
	model.actionsByParent = make(map[CommandID][]actionEntryRecord)
	model.defaultsByParent = make(map[CommandID][]defaultRecord)
	model.providersByParent = make(map[CommandID][]providerRecord)
	model.rulesByCommand = make(map[CommandID][]ruleRecord)
	model.advisoriesByCommand = make(map[CommandID][]advisoryRecord)
	model.signalPoliciesByCommand = make(map[CommandID][]signalPolicyRecord)
	model.environmentByCommand = make(map[CommandID][]environmentInputRecord)
	model.profilesByCommand = make(map[CommandID][]grammarProfileRecord)
	model.endpointsByCommand = make(map[CommandID][]signalEndpointRecord)
	model.countersByPolicy = make(map[SignalPolicyID][]signalCounterRecord)
	model.conditionsByCommand = make(map[CommandID][]staticConditionPolicyRecord)
	model.noticeByCommand = make(map[CommandID][]noticeSuppressionRecord)
	model.signalScopesByCommand = make(map[CommandID][]signalPolicyScope)
	model.helpGroupsByCommand = make(map[CommandID][]helpGroupRecord)
	model.domainsByDestination = make(map[ValueID][]int)
	model.replacementsByCommand = make(map[CommandID][]declarationReplacementRecord)

	records := &model.staticRecords
	for _, r := range records.commands {
		if p, ok := r.Parent(); ok {
			model.childrenByCommand[p] = append(model.childrenByCommand[p], r.meta.id)
		}
	}
	for _, r := range records.destinations {
		model.destinationsByCommand[r.command] = append(model.destinationsByCommand[r.command], r)
	}
	for _, r := range records.flags {
		model.flagsByCommand[r.command] = append(model.flagsByCommand[r.command], r)
	}
	for _, r := range records.flagSpellings {
		model.flagSpellingsByFlag[r.flag] = append(model.flagSpellingsByFlag[r.flag], r)
	}
	for _, r := range records.argumentForms {
		model.formsByCommand[r.command] = append(model.formsByCommand[r.command], r)
	}
	for _, r := range records.argumentTerms {
		model.termsByForm[r.form] = append(model.termsByForm[r.form], r)
	}
	for _, r := range records.commandEntries {
		model.entriesByParent[r.parent] = append(model.entriesByParent[r.parent], r)
	}
	for _, r := range records.actionEntries {
		model.actionsByParent[r.parent] = append(model.actionsByParent[r.parent], r)
	}
	// Preserve authored declaration order in the immutable scope index.
	for _, r := range records.defaults {
		model.defaultsByParent[r.parent] = append(model.defaultsByParent[r.parent], r)
	}
	for _, r := range records.providers {
		model.providersByParent[r.parent] = append(model.providersByParent[r.parent], r)
	}
	for _, r := range records.rules {
		model.rulesByCommand[r.command] = append(model.rulesByCommand[r.command], r)
	}
	for _, r := range records.advisories {
		model.advisoriesByCommand[r.command] = append(model.advisoriesByCommand[r.command], r)
	}
	for _, r := range records.signalPolicies {
		model.signalPoliciesByCommand[r.command] = append(model.signalPoliciesByCommand[r.command], r)
	}
	for _, r := range records.environmentInputs {
		model.environmentByCommand[r.command] = append(model.environmentByCommand[r.command], r)
	}
	for _, r := range records.grammarProfiles {
		model.profilesByCommand[r.command] = append(model.profilesByCommand[r.command], r)
	}
	for _, r := range records.signalEndpoints {
		model.endpointsByCommand[r.command] = append(model.endpointsByCommand[r.command], r)
	}
	for _, r := range records.signalCounters {
		model.countersByPolicy[r.policy] = append(model.countersByPolicy[r.policy], r)
	}
	for ordinal, r := range model.conditionPolicies {
		if c, ok := model.conditionTargetCommand(r.target); ok {
			indexed := staticConditionPolicyRecord{
				record:  r,
				ordinal: ordinal,
			}
			model.conditionsByCommand[c] = append(model.conditionsByCommand[c], indexed)
		}
	}
	for _, r := range records.noticeSuppressions {
		model.noticeByCommand[r.command] = append(model.noticeByCommand[r.command], r)
	}
	for _, r := range records.signalPolicyScopes {
		model.signalScopesByCommand[r.command] = append(model.signalScopesByCommand[r.command], r)
	}
	for _, r := range records.helpGroups {
		model.helpGroupsByCommand[r.command] = append(model.helpGroupsByCommand[r.command], r)
	}
	for i, domain := range model.ValueDomains() {
		for _, use := range domain.uses {
			model.domainsByDestination[use.destination] = append(model.domainsByDestination[use.destination], i)
		}
	}
	for _, r := range records.replacements {
		seen := make(map[CommandID]struct{}, replacementCommandCapacity)
		for _, id := range []declarationReplacementIdentity{r.source, r.target} {
			if c, ok := model.replacementIdentityCommand(id); ok {
				if _, dup := seen[c]; !dup {
					model.replacementsByCommand[c] = append(model.replacementsByCommand[c], r)
					seen[c] = struct{}{}
				}
			}
		}
	}
}

func (p program) conditionTargetCommand(target conditionTarget) (CommandID, bool) {
	switch target.Kind() {
	case conditionTargetCommand:
		command := target.Command()
		return command, command.present()
	case conditionTargetFlag:
		r, ok := p.flags[target.Flag()]
		if !ok {
			return CommandID(0), false
		}
		return r.command, true
	case conditionTargetArgumentForm:
		r, ok := p.argumentForms[target.ArgumentForm()]
		if !ok {
			return CommandID(0), false
		}
		return r.command, true
	case conditionTargetArgumentTerm:
		t, ok := p.argumentTerms[target.ArgumentTerm()]
		if !ok {
			return CommandID(0), false
		}
		f, ok := p.argumentForms[t.form]
		if !ok {
			return CommandID(0), false
		}
		return f.command, true
	default:
		return CommandID(0), false
	}
}

func (p program) replacementIdentityCommand(id declarationReplacementIdentity) (CommandID, bool) {
	switch id.Kind() {
	case declarationReplacementKindCommandEntry:
		r, ok := p.commandEntries[id.CommandEntry()]
		if !ok {
			return CommandID(0), false
		}
		return r.parent, true
	case declarationReplacementKindFlag:
		r, ok := p.flags[id.Flag()]
		if !ok {
			return CommandID(0), false
		}
		return r.command, true
	case declarationReplacementKindFlagSpelling:
		r, ok := p.flagSpellings[id.FlagSpelling()]
		if !ok {
			return CommandID(0), false
		}
		f, ok := p.flags[r.flag]
		if !ok {
			return CommandID(0), false
		}
		return f.command, true
	case declarationReplacementKindArgumentForm:
		r, ok := p.argumentForms[id.ArgumentForm()]
		if !ok {
			return CommandID(0), false
		}
		return r.command, true
	case declarationReplacementKindArgumentTerm:
		r, ok := p.argumentTerms[id.ArgumentTerm()]
		if !ok {
			return CommandID(0), false
		}
		f, ok := p.argumentForms[r.form]
		if !ok {
			return CommandID(0), false
		}
		return f.command, true
	case declarationReplacementKindEnvironmentInput:
		r, ok := p.environmentInputs[id.EnvironmentInput()]
		if !ok {
			return CommandID(0), false
		}
		return r.command, true
	default:
		return CommandID(0), false
	}
}

func (p program) Children(command CommandID) []CommandID {
	return append([]CommandID(nil), p.childrenByCommand[command]...)
}

func (p program) DestinationsForCommand(command CommandID) []destinationRecord {
	return append([]destinationRecord(nil), p.destinationsByCommand[command]...)
}

func (p program) FlagsForCommand(command CommandID) []flagRecord {
	return append([]flagRecord(nil), p.flagsByCommand[command]...)
}

func (p program) FlagSpellingsForFlag(flag FlagID) []flagSpellingRecord {
	return append([]flagSpellingRecord(nil), p.flagSpellingsByFlag[flag]...)
}

func (p program) ArgumentFormsForCommand(command CommandID) []argumentFormRecord {
	return append([]argumentFormRecord(nil), p.formsByCommand[command]...)
}

func (p program) ArgumentTermsForForm(form ArgumentFormID) []argumentTermRecord {
	return append([]argumentTermRecord(nil), p.termsByForm[form]...)
}

func (p program) CommandEntriesForParent(command CommandID) []commandEntryRecord {
	return append([]commandEntryRecord(nil), p.entriesByParent[command]...)
}

func (p program) ActionEntriesForParent(command CommandID) []actionEntryRecord {
	return append([]actionEntryRecord(nil), p.actionsByParent[command]...)
}

func (p program) DefaultsForParent(command CommandID) []defaultRecord {
	return append([]defaultRecord(nil), p.defaultsByParent[command]...)
}

func (p program) ProvidersForParent(command CommandID) []providerRecord {
	return append([]providerRecord(nil), p.providersByParent[command]...)
}

func (p program) RulesForCommand(command CommandID) []ruleRecord {
	return append([]ruleRecord(nil), p.rulesByCommand[command]...)
}

func (p program) AdvisoriesForCommand(command CommandID) []advisoryRecord {
	return append([]advisoryRecord(nil), p.advisoriesByCommand[command]...)
}

func (p program) SignalPoliciesForCommand(command CommandID) []signalPolicyRecord {
	return append([]signalPolicyRecord(nil), p.signalPoliciesByCommand[command]...)
}

func (p program) EnvironmentInputsForCommand(command CommandID) []environmentInputRecord {
	return append([]environmentInputRecord(nil), p.environmentByCommand[command]...)
}

func (p program) GrammarProfilesForCommand(command CommandID) []grammarProfileRecord {
	return append([]grammarProfileRecord(nil), p.profilesByCommand[command]...)
}

func (p program) SignalEndpointsForCommand(command CommandID) []signalEndpointRecord {
	return append([]signalEndpointRecord(nil), p.endpointsByCommand[command]...)
}

func (p program) SignalCountersForPolicy(policy SignalPolicyID) []signalCounterRecord {
	return append([]signalCounterRecord(nil), p.countersByPolicy[policy]...)
}

func (p program) ConditionPoliciesForCommand(command CommandID) []conditionPolicyRecord {
	indexed := p.conditionsByCommand[command]
	result := make([]conditionPolicyRecord, 0, len(indexed))
	for _, entry := range indexed {
		result = append(result, entry.record)
	}
	return result
}

// ConditionPoliciesForCommandsOrdered returns only the requested command scopes
// in the canonical full-family ordinal established by StaticRecords. The
// ordinal is retained in the immutable scoped index so callers do not need to
// scan unrelated static conditions or infer cross-owner order from declaration
// positions.
func (p program) ConditionPoliciesForCommandsOrdered(commands []CommandID) []conditionPolicyRecord {
	selected := make(map[CommandID]struct{}, len(commands))
	var indexed []staticConditionPolicyRecord
	for _, command := range commands {
		if _, duplicate := selected[command]; duplicate {
			continue
		}
		selected[command] = struct{}{}
		indexed = append(indexed, p.conditionsByCommand[command]...)
	}
	compareIndexed := func(left, right staticConditionPolicyRecord) int { return cmp.Compare(left.ordinal, right.ordinal) }
	slices.SortFunc(indexed, compareIndexed)
	result := make([]conditionPolicyRecord, 0, len(indexed))
	for _, entry := range indexed {
		result = append(result, entry.record)
	}
	return result
}

func (p program) NoticeSuppressionsForCommand(command CommandID) []noticeSuppressionRecord {
	return append([]noticeSuppressionRecord(nil), p.noticeByCommand[command]...)
}

func (p program) SignalPolicyScopesForCommand(command CommandID) []signalPolicyScope {
	return append([]signalPolicyScope(nil), p.signalScopesByCommand[command]...)
}

func (p program) HelpGroupsForCommand(command CommandID) []helpGroupRecord {
	return append([]helpGroupRecord(nil), p.helpGroupsByCommand[command]...)
}

func (p program) ValueDomainIndexesForDestination(destination ValueID) []int {
	return append([]int(nil), p.domainsByDestination[destination]...)
}

func (p program) ReplacementsForCommand(command CommandID) []declarationReplacementRecord {
	return append([]declarationReplacementRecord(nil), p.replacementsByCommand[command]...)
}
