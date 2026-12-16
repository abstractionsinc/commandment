package cli

import (
	"cmp"
	"maps"
	"slices"
	"sync"
)

func (op *invocation) ProviderPublications() []providerPublication {
	if op == nil || op.analysis == nil || op.analysis.model == nil {
		return nil
	}
	return op.analysis.model.ProviderPublications()
}

// LocalizationForCommand resolves presentation ownership from the nearest
// independently localized provider scope, falling back to application-owned
// localization.
func (op *invocation) LocalizationForCommand(command CommandID) localizationSnapshot {
	if op == nil {
		return localizationSnapshot{}
	}
	if op.analysis.model == nil {
		return localizationSnapshot{}
	}
	if !command.present() {
		return localizationSnapshot{}
	}
	if localization := op.analysis.model.ProviderLocalizationForCommand(command); localization.enabled {
		return localization
	}
	application := op.program.Application()
	return application.localization
}

// LocalizationForCommandEntry preserves provider ownership for alias/shortcut
// presentation contributed directly into an existing command namespace.
func (op *invocation) LocalizationForCommandEntry(entry CommandEntryID) localizationSnapshot {
	if op == nil {
		return localizationSnapshot{}
	}
	if op.analysis.model == nil {
		return localizationSnapshot{}
	}
	if !entry.present() {
		return localizationSnapshot{}
	}
	if localization := op.analysis.model.ProviderLocalizationForCommandEntry(entry); localization.enabled {
		return localization
	}
	application := op.program.Application()
	return application.localization
}

type providerValueDomainLocator struct {
	publication int
	domain      int
}

type providerConditionPolicyRecord struct {
	record      conditionPolicyRecord
	publication int
	declaration int
}

type providerNoticeSuppressionRecord struct {
	record      noticeSuppressionRecord
	publication int
	declaration int
}

// model is the operation-local read authority for effective semantic
// state. Canonical truth is the immutable base model plus accepted immutable
// provider and dynamic-domain publications. All operation-local maps below are
// delta/override accelerators and are rebuildable from those facts. Grammar
// reads compose the immutable base grammar with accepted provider deltas only
// at the bounded namespace requested by the caller.
type model struct {
	indexes

	mu            sync.RWMutex
	sharedIndexes bool
	base          program
	providers     []providerPublication
	domains       []dynamicDomainPublication
}

type indexes struct {
	grammar              providerGrammarIndex
	providerValueDomains []providerValueDomainLocator

	commands             map[CommandID]commandRecord
	destinations         map[ValueID]destinationRecord
	flags                map[FlagID]flagRecord
	flagSpellings        map[FlagSpellingID]flagSpellingRecord
	argumentForms        map[ArgumentFormID]argumentFormRecord
	argumentTerms        map[ArgumentTermID]argumentTermRecord
	commandEntries       map[CommandEntryID]commandEntryRecord
	actionEntries        map[ActionEntryID]actionEntryRecord
	defaults             map[CommandDefaultID]defaultRecord
	providerRecords      map[CommandProviderID]providerRecord
	rules                map[RuleID]ruleRecord
	advisories           map[advisoryID]advisoryRecord
	signalPolicies       map[SignalPolicyID]signalPolicyRecord
	domainEntries        map[ValueDomainEntryID]domainEntryRecord
	environmentInputs    map[EnvironmentInputID]environmentInputRecord
	grammarProfiles      map[GrammarProfileID]grammarProfileRecord
	signalEndpoints      map[SignalEndpointID]signalEndpointRecord
	signalCounters       map[SignalCounterID]signalCounterRecord
	valueDomainOverrides map[int]valueDomainRecord

	providersByOwner          map[CommandID][]providerRecord
	domainsByDestination      map[ValueID][]int
	childrenByCommand         map[CommandID][]CommandID
	destinationsByCommand     map[CommandID][]ValueID
	flagsByCommand            map[CommandID][]flagRecord
	flagSpellingsByFlag       map[FlagID][]flagSpellingRecord
	formsByCommand            map[CommandID][]argumentFormRecord
	termsByForm               map[ArgumentFormID][]argumentTermRecord
	entriesByParent           map[CommandID][]commandEntryRecord
	actionsByParent           map[CommandID][]actionEntryRecord
	defaultsByParent          map[CommandID][]defaultRecord
	rulesByCommand            map[CommandID][]ruleRecord
	advisoriesByCommand       map[CommandID][]advisoryRecord
	signalPoliciesByCommand   map[CommandID][]signalPolicyRecord
	environmentByCommand      map[CommandID][]environmentInputRecord
	profilesByCommand         map[CommandID][]grammarProfileRecord
	endpointsByCommand        map[CommandID][]signalEndpointRecord
	countersByPolicy          map[SignalPolicyID][]signalCounterRecord
	conditionsByCommand       map[CommandID][]providerConditionPolicyRecord
	noticeByCommand           map[CommandID][]providerNoticeSuppressionRecord
	signalScopesByCommand     map[CommandID][]signalPolicyScope
	helpGroupsByCommand       map[CommandID][]helpGroupRecord
	replacementsByCommand     map[CommandID][]declarationReplacementRecord
	providerLocalization      map[CommandID]localizationSnapshot
	providerEntryLocalization map[CommandEntryID]localizationSnapshot
	providerByCommandEntry    map[CommandEntryID]CommandProviderID
}

func newModel(base program) *model {
	if !base.Valid() {
		panic("application: invalid semantic view base")
	}
	model := &model{
		base: base,
	}
	model.rebuildIndexesLocked()
	return model
}

func (m *model) Application() applicationMetadata {
	return m.base.Application()
}

func (m *model) Valid() bool { return m != nil && m.base.Valid() }

func (m *model) schemaSnapshot() (staticRecords, grammarView, bool) {
	if m == nil {
		return staticRecords{}, nil, false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	grammar, ok := m.effectiveGrammarLocked()
	if !ok {
		return staticRecords{}, nil, false
	}
	snapshot := m.recordsSnapshotLocked()
	return snapshot, grammar, true
}

func (m *model) recordsSnapshotLocked() staticRecords {
	intrinsicActions, _ := m.base.IntrinsicActions()
	commands := m.base.Commands()
	flags := m.base.Flags()
	flagSpellings := m.base.FlagSpellings()
	argumentForms := m.base.ArgumentForms()
	argumentTerms := m.base.ArgumentTerms()
	commandEntries := m.base.CommandEntries()
	actionEntries := m.base.ActionEntries()
	defaults := m.base.Defaults()
	providers := m.base.Providers()
	rules := m.base.Rules()
	advisories := m.base.Advisories()
	signalPolicies := m.base.SignalPolicies()
	domainEntries := m.base.DomainEntries()
	environmentInputs := m.base.EnvironmentInputs()
	grammarProfiles := m.base.GrammarProfiles()
	signalEndpoints := m.base.SignalEndpoints()
	signalCounters := m.base.SignalCounters()
	conditionPolicies := m.base.ConditionPolicies()
	noticeSuppressions := m.base.NoticeSuppressions()
	signalPolicyScopes := m.base.SignalPolicyScopes()
	helpGroups := m.base.HelpGroups()
	replacements := m.base.Replacements()
	owned := records{
		commands:           commands,
		flags:              flags,
		flagSpellings:      flagSpellings,
		argumentForms:      argumentForms,
		argumentTerms:      argumentTerms,
		commandEntries:     commandEntries,
		actionEntries:      actionEntries,
		defaults:           defaults,
		providers:          providers,
		rules:              rules,
		advisories:         advisories,
		signalPolicies:     signalPolicies,
		domainEntries:      domainEntries,
		environmentInputs:  environmentInputs,
		grammarProfiles:    grammarProfiles,
		signalEndpoints:    signalEndpoints,
		signalCounters:     signalCounters,
		conditionPolicies:  conditionPolicies,
		noticeSuppressions: noticeSuppressions,
		signalPolicyScopes: signalPolicyScopes,
		helpGroups:         helpGroups,
		replacements:       replacements,
	}
	snapshot := staticRecords{
		records:          owned,
		intrinsicActions: intrinsicActions,
	}
	snapshot.destinations = m.destinationsLocked()
	for _, publication := range m.providers {
		delta := publication.declarations
		deltaCommands := delta.Commands()
		snapshot.commands = append(snapshot.commands, deltaCommands...)
		deltaFlags := delta.Flags()
		snapshot.flags = append(snapshot.flags, deltaFlags...)
		snapshot.flagSpellings = append(snapshot.flagSpellings, delta.flagSpellings...)
		deltaArgumentForms := delta.ArgumentForms()
		snapshot.argumentForms = append(snapshot.argumentForms, deltaArgumentForms...)
		deltaArgumentTerms := delta.ArgumentTerms()
		snapshot.argumentTerms = append(snapshot.argumentTerms, deltaArgumentTerms...)
		deltaCommandEntries := delta.CommandEntries()
		snapshot.commandEntries = append(snapshot.commandEntries, deltaCommandEntries...)
		deltaActionEntries := delta.ActionEntries()
		snapshot.actionEntries = append(snapshot.actionEntries, deltaActionEntries...)
		deltaDefaults := delta.Defaults()
		snapshot.defaults = append(snapshot.defaults, deltaDefaults...)
		deltaProviders := delta.Providers()
		snapshot.providers = append(snapshot.providers, deltaProviders...)
		deltaRules := delta.Rules()
		snapshot.rules = append(snapshot.rules, deltaRules...)
		deltaAdvisories := delta.Advisories()
		snapshot.advisories = append(snapshot.advisories, deltaAdvisories...)
		deltaSignalPolicies := delta.SignalPolicies()
		snapshot.signalPolicies = append(snapshot.signalPolicies, deltaSignalPolicies...)
		deltaDomainEntries := delta.DomainEntries()
		snapshot.domainEntries = append(snapshot.domainEntries, deltaDomainEntries...)
		snapshot.environmentInputs = append(snapshot.environmentInputs, delta.environmentInputs...)
		deltaGrammarProfiles := delta.GrammarProfiles()
		snapshot.grammarProfiles = append(snapshot.grammarProfiles, deltaGrammarProfiles...)
		snapshot.signalEndpoints = append(snapshot.signalEndpoints, delta.signalEndpoints...)
		snapshot.signalCounters = append(snapshot.signalCounters, delta.signalCounters...)
		deltaConditionPolicies := delta.ConditionPolicies()
		snapshot.conditionPolicies = append(snapshot.conditionPolicies, deltaConditionPolicies...)
		deltaNoticeSuppressions := delta.NoticeSuppressions()
		snapshot.noticeSuppressions = append(snapshot.noticeSuppressions, deltaNoticeSuppressions...)
		snapshot.signalPolicyScopes = append(snapshot.signalPolicyScopes, delta.signalPolicyScopes...)
		deltaHelpGroups := delta.HelpGroups()
		snapshot.helpGroups = append(snapshot.helpGroups, deltaHelpGroups...)
		snapshot.replacements = append(snapshot.replacements, delta.replacements...)
	}
	for _, publication := range m.domains {
		domainEntries := cloneDomainEntryRecords(publication.entries)
		snapshot.domainEntries = append(snapshot.domainEntries, domainEntries...)
	}
	count := m.valueDomainCountLocked()
	snapshot.valueDomains = make([]valueDomainRecord, 0, count)
	for index := range count {
		record, ok := m.valueDomainLocked(index)
		if ok {
			snapshot.valueDomains = append(snapshot.valueDomains, record)
		}
	}

	return snapshot
}

func (m *model) ProviderPublications() []providerPublication {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]providerPublication(nil), m.providers...)
}

// CommitProvider installs one previously frozen publication. Indexing consists
// only of package-private map and slice updates: it has no callback, external
// effect or validation step after accepted state is changed. A fork detaches
// all shared indexes before it publishes its first delta.
func (m *model) CommitProvider(publication providerPublication) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.detachIndexesLocked()
	m.providers = append(m.providers, publication)
	m.indexProviderLocked(publication, len(m.providers))
}

func (m *model) indexProviderLocked(publication providerPublication, frontier int) {
	delta := publication.declarations
	domains := delta.ValueDomains()
	domainBase := m.valueDomainCountLocked()
	publicationIndex := frontier - 1
	m.applyDeclarationDeltaLocked(delta)
	m.grammar.add(publication.grammar, frontier)
	m.indexDeclarationDeltaScopesLocked(delta, publicationIndex)
	for command, localization := range publication.commandLocalization {
		if localization.enabled {
			if m.providerLocalization == nil {
				m.providerLocalization = make(map[CommandID]localizationSnapshot)
			}
			m.providerLocalization[command] = localization
		}
	}
	for entry, localization := range publication.entryLocalization {
		if localization.enabled {
			if m.providerEntryLocalization == nil {
				m.providerEntryLocalization = make(map[CommandEntryID]localizationSnapshot)
			}
			m.providerEntryLocalization[entry] = localization
		}
	}
	for provider, entries := range publication.providerEntries {
		for _, entry := range entries {
			if m.providerByCommandEntry == nil {
				m.providerByCommandEntry = make(map[CommandEntryID]CommandProviderID)
			}
			m.providerByCommandEntry[entry] = provider
		}
	}
	for _, record := range delta.Providers() {
		if m.providersByOwner == nil {
			m.providersByOwner = make(map[CommandID][]providerRecord)
		}
		m.providersByOwner[record.parent] = append(m.providersByOwner[record.parent], record)
	}
	m.indexValueDomainsLocked(domains, domainBase)
	for domain := range domains {
		m.providerValueDomains = append(m.providerValueDomains, providerValueDomainLocator{
			publication: publicationIndex,
			domain:      domain,
		})
	}
}

// CommitDynamicDomain binds the frozen effective definitions to the current
// semantic view before publishing its immutable indexes.
func (m *model) CommitDynamicDomain(publication dynamicDomainPublication) {
	m.mu.Lock()
	defer m.mu.Unlock()
	index := publication.domain
	if index < 0 || index >= m.valueDomainCountLocked() {
		panic("application: dynamic-domain publication outside semantic view")
	}
	domain, ok := m.valueDomainLocked(index)
	if !ok {
		panic("application: dynamic-domain publication missing canonical domain")
	}
	ids := make([]ValueDomainEntryID, len(publication.entries))
	for i, entry := range publication.entries {
		ids[i] = entry.meta.id
	}
	preparedValue := domain.withEntries(ids)
	prepared := &preparedDomain{
		receipt: publication.receipt,
		value:   preparedValue,
	}
	for _, use := range domain.uses {
		record, ok := m.destinationLocked(use.destination)
		if !ok {
			panic("application: dynamic-domain destination missing from semantic view")
		}
		effective, ok := publication.effective[use.destination]
		if !ok {
			panic("application: invalid accepted dynamic-domain destination derivation")
		}
		if prepared.destinations == nil {
			prepared.destinations = make(map[ValueID]destinationRecord)
		}
		record.definition = effective
		prepared.destinations[record.meta.id] = record
	}
	m.detachIndexesLocked()
	publication.prepared = prepared
	m.domains = append(m.domains, publication)
	m.applyDomainLocked(publication, *prepared)
}

type preparedDomain struct {
	receipt      *domainPreparation
	value        valueDomainRecord
	destinations map[ValueID]destinationRecord
}

// applyDomainLocked cannot reject an already prepared publication or invoke
// any callback. Reconstruction reuses the accepted immutable preparation.
func (m *model) applyDomainLocked(publication dynamicDomainPublication, prepared preparedDomain) {
	for _, entry := range publication.entries {
		if m.domainEntries == nil {
			m.domainEntries = make(map[ValueDomainEntryID]domainEntryRecord)
		}
		m.domainEntries[entry.meta.id] = entry
	}
	if m.valueDomainOverrides == nil {
		m.valueDomainOverrides = make(map[int]valueDomainRecord)
	}
	m.valueDomainOverrides[publication.domain] = prepared.value
	if len(prepared.destinations) != 0 && m.destinations == nil {
		m.destinations = make(map[ValueID]destinationRecord, len(prepared.destinations))
	}
	maps.Copy(m.destinations, prepared.destinations)
}

func (m *model) indexDomainLocked(publication dynamicDomainPublication) {
	if publication.prepared == nil {
		panic("application: replay of unprepared dynamic-domain publication")
	}
	m.applyDomainLocked(publication, *publication.prepared)
}

func (m *model) ProviderForCommandEntry(entry CommandEntryID) (CommandProviderID, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	provider, ok := m.providerByCommandEntry[entry]
	return provider, ok
}

func (m *model) ProvidersForParent(owner CommandID) []providerRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := m.base.ProvidersForParent(owner)
	return append(result, m.providersByOwner[owner]...)
}

// hasApplicableProvider answers the scanner's existence question without
// copying the static or invocation-local provider population.
func (m *model) hasApplicableProvider(owner CommandID, selected map[CommandID]GrammarProfileID) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, record := range m.base.providersByParent[owner] {
		if grammarProfileApplies(selected, owner, record.meta.profile) {
			return true
		}
	}
	for _, record := range m.providersByOwner[owner] {
		if grammarProfileApplies(selected, owner, record.meta.profile) {
			return true
		}
	}
	return false
}

func (m *model) DestinationsForCommand(command CommandID) []destinationRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.destinationsForCommandLocked(command)
}

func (m *model) destinationsForCommandsOrdered(commands []CommandID) []destinationRecord {
	m.mu.RLock()
	var result []destinationRecord
	for _, command := range commands {
		for _, record := range m.base.destinationsByCommand[command] {
			if effective, ok := m.destinations[record.meta.id]; ok {
				record = effective
			}
			result = append(result, record)
		}
		for _, id := range m.destinationsByCommand[command] {
			if record, ok := m.destinationLocked(id); ok {
				result = append(result, record)
			}
		}
	}
	m.mu.RUnlock()

	compareResult := func(left, right destinationRecord) int {
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortStableFunc(result, compareResult)
	return result
}

func (m *model) destinationDefinition(destination ValueID) (destinationDefinition, bool) {
	record, ok := m.Destination(destination)
	if !ok {
		return destinationDefinition{}, false
	}
	return record.Definition()
}

func (m *model) hasValueDomain(destination ValueID) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.base.domainsByDestination[destination]) != 0 || len(m.domainsByDestination[destination]) != 0
}

func (m *model) ValueDomainIndexesForDestination(destination ValueID) []int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.valueDomainIndexesForDestinationLocked(destination)
}

func (m *model) ValueDomain(index int) (valueDomainRecord, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.valueDomainLocked(index)
}

func (m *model) ProviderLocalizationForCommand(command CommandID) localizationSnapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	current := command
	for current.present() {
		if localization, ok := m.providerLocalization[current]; ok {
			return localization
		}
		record, ok := m.commandLocked(current)
		if !ok {
			break
		}
		parent, ok := record.Parent()
		if !ok {
			break
		}
		current = parent
	}
	return localizationSnapshot{}
}

func (m *model) ProviderLocalizationForCommandEntry(entry CommandEntryID) localizationSnapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if localization, ok := m.providerEntryLocalization[entry]; ok {
		return localization
	}
	record, ok := m.commandEntryLocked(entry)
	if !ok {
		return localizationSnapshot{}
	}
	current := record.parent
	for current.present() {
		if localization, ok := m.providerLocalization[current]; ok {
			return localization
		}
		command, ok := m.commandLocked(current)
		if !ok {
			break
		}
		parent, ok := command.Parent()
		if !ok {
			break
		}
		current = parent
	}
	return localizationSnapshot{}
}

func appendProviderFamily[T any](base []T, publications []providerPublication, extract func(declarationDelta) []T) []T {
	result := base
	for _, publication := range publications {
		extracted := extract(publication.declarations)
		result = append(result, extracted...)
	}
	return result
}

func (m *model) IntrinsicActions() (intrinsicActions, bool) {
	return m.base.IntrinsicActions()
}

func (m *model) Commands() []commandRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deltaCommands := func(delta declarationDelta) []commandRecord { return delta.Commands() }
	baseCommands := m.base.Commands()
	return appendProviderFamily(baseCommands, m.providers, deltaCommands)
}

func (m *model) Destinations() []destinationRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.destinationsLocked()
}

// destinationsLocked detaches the selected effective records in publication
// order. The caller holds the model read lock.
func (m *model) destinationsLocked() []destinationRecord {
	var result []destinationRecord
	appendDestinations := func(declared []destinationRecord) {
		for _, record := range declared {
			if effective, ok := m.destinations[record.meta.id]; ok {
				record = effective
			}
			owned := record.snapshot()
			result = append(result, owned)
		}
	}
	appendDestinations(m.base.records.destinations)
	for _, publication := range m.providers {
		appendDestinations(publication.declarations.destinations)
	}
	return result
}

func (m *model) Flags() []flagRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deltaFlags := func(delta declarationDelta) []flagRecord { return delta.Flags() }
	baseFlags := m.base.Flags()
	return appendProviderFamily(baseFlags, m.providers, deltaFlags)
}

func (m *model) FlagsForCommand(id CommandID) []flagRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.flagsForCommandLocked(id)
}

func (m *model) FlagSpellings() []flagSpellingRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deltaFlagSpellings := func(delta declarationDelta) []flagSpellingRecord { return delta.flagSpellings }
	baseFlagSpellings := m.base.FlagSpellings()
	return appendProviderFamily(baseFlagSpellings, m.providers, deltaFlagSpellings)
}

func (m *model) ArgumentForms() []argumentFormRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deltaArgumentForms := func(delta declarationDelta) []argumentFormRecord { return delta.ArgumentForms() }
	baseArgumentForms := m.base.ArgumentForms()
	return appendProviderFamily(baseArgumentForms, m.providers, deltaArgumentForms)
}

func (m *model) ArgumentTerms() []argumentTermRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deltaArgumentTerms := func(delta declarationDelta) []argumentTermRecord { return delta.ArgumentTerms() }
	baseArgumentTerms := m.base.ArgumentTerms()
	return appendProviderFamily(baseArgumentTerms, m.providers, deltaArgumentTerms)
}

func (m *model) CommandEntries() []commandEntryRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deltaCommandEntries := func(delta declarationDelta) []commandEntryRecord { return delta.CommandEntries() }
	baseCommandEntries := m.base.CommandEntries()
	return appendProviderFamily(baseCommandEntries, m.providers, deltaCommandEntries)
}

func (m *model) ActionEntries() []actionEntryRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deltaActionEntries := func(delta declarationDelta) []actionEntryRecord { return delta.ActionEntries() }
	baseActionEntries := m.base.ActionEntries()
	return appendProviderFamily(baseActionEntries, m.providers, deltaActionEntries)
}

func (m *model) Defaults() []defaultRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deltaDefaults := func(delta declarationDelta) []defaultRecord { return delta.Defaults() }
	baseDefaults := m.base.Defaults()
	return appendProviderFamily(baseDefaults, m.providers, deltaDefaults)
}

func (m *model) DefaultsForParent(id CommandID) []defaultRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.defaultsForParentLocked(id)
}

// maySelectShortcut reports whether the accepted model or an unresolved
// provider namespace could require shortcut-aware input settlement.
func (m *model) maySelectShortcut() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if len(m.base.providers) != 0 || len(m.providerRecords) != 0 {
		return true
	}
	for _, entry := range m.base.commandEntries {
		if entry.shortcut != nil {
			return true
		}
	}
	for _, entry := range m.commandEntries {
		if entry.shortcut != nil {
			return true
		}
	}
	return false
}

func (m *model) hasProviders() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.base.providers) != 0 || len(m.providerRecords) != 0
}

func (m *model) Providers() []providerRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deltaProviders := func(delta declarationDelta) []providerRecord { return delta.Providers() }
	baseProviders := m.base.Providers()
	return appendProviderFamily(baseProviders, m.providers, deltaProviders)
}

func (m *model) Rules() []ruleRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deltaRules := func(delta declarationDelta) []ruleRecord { return delta.Rules() }
	baseRules := m.base.Rules()
	return appendProviderFamily(baseRules, m.providers, deltaRules)
}

func (m *model) Advisories() []advisoryRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deltaAdvisories := func(delta declarationDelta) []advisoryRecord { return delta.Advisories() }
	baseAdvisories := m.base.Advisories()
	return appendProviderFamily(baseAdvisories, m.providers, deltaAdvisories)
}

func (m *model) RulesForCommand(id CommandID) []ruleRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.rulesForCommandLocked(id)
}

func (m *model) AdvisoriesForCommand(id CommandID) []advisoryRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.advisoriesForCommandLocked(id)
}

func (m *model) SignalPolicies() []signalPolicyRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deltaSignalPolicies := func(delta declarationDelta) []signalPolicyRecord { return delta.SignalPolicies() }
	baseSignalPolicies := m.base.SignalPolicies()
	return appendProviderFamily(baseSignalPolicies, m.providers, deltaSignalPolicies)
}

func (m *model) SignalPoliciesForCommand(id CommandID) []signalPolicyRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.signalPoliciesForCommandLocked(id)
}

func (m *model) ValueDomains() []valueDomainRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	count := m.valueDomainCountLocked()
	result := make([]valueDomainRecord, 0, count)
	for i := range count {
		record, ok := m.valueDomainLocked(i)
		if ok {
			result = append(result, record)
		}
	}
	return result
}

func (m *model) EnvironmentInputs() []environmentInputRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deltaEnvironmentInputs := func(delta declarationDelta) []environmentInputRecord { return delta.environmentInputs }
	baseEnvironmentInputs := m.base.EnvironmentInputs()
	return appendProviderFamily(baseEnvironmentInputs, m.providers, deltaEnvironmentInputs)
}

func (m *model) GrammarProfilesForCommand(id CommandID) []grammarProfileRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.profilesForCommandLocked(id)
}

// earlySelectorDestination reports whether id is a grammar-profile selector or
// the invocation locale selector. Those values are resolved once at the early
// selection frontier; later invocation defaults are not lawful producers.
func (m *model) earlySelectorDestination(id ValueID) bool {
	if m == nil {
		return false
	}
	if !id.present() {
		return false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.base.hasEarlySelector(id) {
		return true
	}
	for i := range m.providers {
		if m.providers[i].declarations.hasEarlySelector(id) {
			return true
		}
	}
	return false
}

func (m *model) EnvironmentInputsForCommand(id CommandID) []environmentInputRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.environmentForCommandLocked(id)
}

func (m *model) SignalEndpoints() []signalEndpointRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deltaSignalEndpoints := func(delta declarationDelta) []signalEndpointRecord { return delta.signalEndpoints }
	baseSignalEndpoints := m.base.SignalEndpoints()
	return appendProviderFamily(baseSignalEndpoints, m.providers, deltaSignalEndpoints)
}

func (m *model) SignalCounters() []signalCounterRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deltaSignalCounters := func(delta declarationDelta) []signalCounterRecord { return delta.signalCounters }
	baseSignalCounters := m.base.SignalCounters()
	return appendProviderFamily(baseSignalCounters, m.providers, deltaSignalCounters)
}

func (m *model) ConditionPolicies() []conditionPolicyRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deltaConditionPolicies := func(delta declarationDelta) []conditionPolicyRecord { return delta.ConditionPolicies() }
	baseConditionPolicies := m.base.ConditionPolicies()
	return appendProviderFamily(baseConditionPolicies, m.providers, deltaConditionPolicies)
}

func (m *model) ConditionPoliciesForCommand(id CommandID) []conditionPolicyRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.conditionsForCommandLocked(id)
}

// ConditionPoliciesForCommandsOrdered projects only the selected command
// scopes while preserving the same base-then-provider observable order as the
// complete operation-effective condition-policy family. The immutable model
// retains the canonical static full-family ordinal in its scoped index.
// Provider declaration positions are provider-local, so the existing scoped
// overlay retains each accepted publication/declaration coordinate needed for
// cross-owner order.
func (m *model) ConditionPoliciesForCommandsOrdered(ids []CommandID) []conditionPolicyRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()

	base := m.base.ConditionPoliciesForCommandsOrdered(ids)
	selected := make(map[CommandID]struct{}, len(ids))
	var overlay []providerConditionPolicyRecord
	for _, id := range ids {
		if _, duplicate := selected[id]; duplicate {
			continue
		}
		selected[id] = struct{}{}
		overlay = append(overlay, m.conditionsByCommand[id]...)
	}

	compareOverlay := func(left, right providerConditionPolicyRecord) int {
		publicationOrder := cmp.Compare(left.publication, right.publication)
		declarationOrder := cmp.Compare(left.declaration, right.declaration)
		return cmp.Or(publicationOrder, declarationOrder)
	}
	slices.SortStableFunc(overlay, compareOverlay)

	result := base
	for _, indexed := range overlay {
		result = append(result, indexed.record)
	}
	return result
}

func (m *model) HelpGroupsForCommand(id CommandID) []helpGroupRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.helpGroupsForCommandLocked(id)
}

func (m *model) ReplacementsForCommand(id CommandID) []declarationReplacementRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.replacementsForCommandLocked(id)
}

func (m *model) NoticeSuppressions() []noticeSuppressionRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deltaNoticeSuppressions := func(delta declarationDelta) []noticeSuppressionRecord { return delta.NoticeSuppressions() }
	baseNoticeSuppressions := m.base.NoticeSuppressions()
	return appendProviderFamily(baseNoticeSuppressions, m.providers, deltaNoticeSuppressions)
}

func (m *model) NoticeSuppressionsForCommand(id CommandID) []noticeSuppressionRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.noticeForCommandLocked(id)
}

// NoticeSuppressionsForCommandsOrdered projects only the selected command
// scopes while preserving the same base-then-provider observable order as the
// complete operation-effective suppression family.
func (m *model) NoticeSuppressionsForCommandsOrdered(ids []CommandID) []noticeSuppressionRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()

	selected := make(map[CommandID]struct{}, len(ids))
	var overlay []providerNoticeSuppressionRecord
	var result []noticeSuppressionRecord
	for _, id := range ids {
		if _, duplicate := selected[id]; duplicate {
			continue
		}
		selected[id] = struct{}{}
		result = append(result, m.base.noticeByCommand[id]...)
		overlay = append(overlay, m.noticeByCommand[id]...)
	}
	compareResult := func(left, right noticeSuppressionRecord) int { return cmp.Compare(left.position, right.position) }
	slices.SortStableFunc(result, compareResult)
	compareOverlay := func(left, right providerNoticeSuppressionRecord) int {
		publicationOrder := cmp.Compare(left.publication, right.publication)
		declarationOrder := cmp.Compare(left.declaration, right.declaration)
		return cmp.Or(publicationOrder, declarationOrder)
	}
	slices.SortStableFunc(overlay, compareOverlay)
	for _, indexed := range overlay {
		result = append(result, indexed.record)
	}
	return result
}

func (m *model) SignalPolicyScopes() []signalPolicyScope {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deltaScopes := func(delta declarationDelta) []signalPolicyScope { return delta.signalPolicyScopes }
	baseScopes := m.base.SignalPolicyScopes()
	return appendProviderFamily(baseScopes, m.providers, deltaScopes)
}

func (m *model) SignalPolicyScopesForCommand(id CommandID) []signalPolicyScope {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.signalScopesForCommandLocked(id)
}

func (m *model) HelpGroups() []helpGroupRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deltaHelpGroups := func(delta declarationDelta) []helpGroupRecord { return delta.HelpGroups() }
	baseHelpGroups := m.base.HelpGroups()
	return appendProviderFamily(baseHelpGroups, m.providers, deltaHelpGroups)
}

func (d records) replacementFor(source declarationReplacementIdentity) (declarationReplacementRecord, bool) {
	for _, relation := range d.replacements {
		if relation.source == source {
			return relation, true
		}
	}
	return declarationReplacementRecord{}, false
}

func (m *model) hasReplacement(source declarationReplacementIdentity) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if _, present := m.base.replacementFor(source); present {
		return true
	}
	for _, publication := range m.providers {
		if _, present := publication.declarations.replacementFor(source); present {
			return true
		}
	}
	return false
}

// GrammarSnapshot returns the operation-local bounded grammar read facet and
// the matching accepted-provider generation. The facet owns no semantic state:
// every answer is derived from the immutable base GrammarModel plus accepted
// ProviderPublication GrammarDelta facts.
func (m *model) GrammarSnapshot() (effectiveGrammar, int, bool) {
	if m == nil {
		return effectiveGrammar{}, 0, false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	grammar, ok := m.effectiveGrammarLocked()
	if !ok {
		return effectiveGrammar{}, 0, false
	}
	return grammar, len(m.providers), true
}

func (m *model) EffectiveGrammar() (grammarView, bool) {
	grammar, _, ok := m.GrammarSnapshot()
	if !ok {
		return nil, false
	}
	return grammar, true
}

func (m *model) Command(id CommandID) (commandRecord, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.commandLocked(id)
}

// destinationMembership retains the static membership and the immutable
// prefix of accepted provider publications, not mutable effective indexes.
// Domain preparation can change definitions but cannot change a birth.
type destinationMembership struct {
	base      map[ValueID]destinationRecord
	providers []providerPublication
}

func (m *model) destinationMembership() *destinationMembership {
	m.mu.RLock()
	defer m.mu.RUnlock()
	membership := &destinationMembership{
		base:      m.base.destinations,
		providers: m.providers,
	}
	return membership
}

func (v *destinationMembership) destination(id ValueID) (destinationRecord, bool) {
	if record, ok := v.base[id]; ok {
		return record, true
	}
	for _, provider := range slices.Backward(v.providers) {
		for _, record := range provider.declarations.destinations {
			if record.meta.id == id {
				return record, true
			}
		}
	}
	return destinationRecord{}, false
}

func (v *destinationMembership) contains(binding destinationBinding) bool {
	record, ok := v.destination(binding.id)
	return ok && record.matches(binding)
}

func (r destinationRecord) matches(binding destinationBinding) bool {
	return binding.birth.valid() && r.meta.id == binding.id && r.birth == binding.birth
}

func (v *destinationMembership) resolve(birth destinationRef) (ValueID, bool) {
	if v == nil || !birth.valid() {
		return 0, false
	}
	for _, provider := range slices.Backward(v.providers) {
		for _, record := range provider.declarations.destinations {
			if record.birth == birth {
				return record.meta.id, true
			}
		}
	}
	for id, record := range v.base {
		if record.birth == birth {
			return id, true
		}
	}
	return 0, false
}

func (m *model) Destination(id ValueID) (destinationRecord, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if record, ok := m.destinations[id]; ok {
		return record, true
	}
	return m.base.Destination(id)
}

func (m *model) Flag(id FlagID) (flagRecord, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if record, ok := m.flags[id]; ok {
		return record, true
	}
	return m.base.Flag(id)
}

func (m *model) FlagSpelling(id FlagSpellingID) (flagSpellingRecord, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if record, ok := m.flagSpellings[id]; ok {
		return record, true
	}
	return m.base.FlagSpelling(id)
}

func (m *model) ArgumentForm(id ArgumentFormID) (argumentFormRecord, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if record, ok := m.argumentForms[id]; ok {
		return record, true
	}
	return m.base.ArgumentForm(id)
}

func (m *model) ArgumentTerm(id ArgumentTermID) (argumentTermRecord, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if record, ok := m.argumentTerms[id]; ok {
		return record, true
	}
	return m.base.ArgumentTerm(id)
}

func (m *model) CommandEntry(id CommandEntryID) (commandEntryRecord, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.commandEntryLocked(id)
}

func (m *model) ActionEntry(id ActionEntryID) (actionEntryRecord, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if record, ok := m.actionEntries[id]; ok {
		return record, true
	}
	return m.base.ActionEntry(id)
}

func (m *model) Default(id CommandDefaultID) (defaultRecord, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if record, ok := m.defaults[id]; ok {
		return record, true
	}
	return m.base.Default(id)
}

func (m *model) Provider(id CommandProviderID) (providerRecord, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if record, ok := m.providerRecords[id]; ok {
		return record, true
	}
	return m.base.Provider(id)
}

func (m *model) Rule(id RuleID) (ruleRecord, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if record, ok := m.rules[id]; ok {
		return record, true
	}
	return m.base.Rule(id)
}

func (m *model) Advisory(id advisoryID) (advisoryRecord, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if record, ok := m.advisories[id]; ok {
		return record, true
	}
	return m.base.Advisory(id)
}

func (m *model) SignalPolicy(id SignalPolicyID) (signalPolicyRecord, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if record, ok := m.signalPolicies[id]; ok {
		return record, true
	}
	return m.base.SignalPolicy(id)
}

func (m *model) DomainEntry(id ValueDomainEntryID) (domainEntryRecord, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if record, ok := m.domainEntries[id]; ok {
		return record, true
	}
	return m.base.DomainEntry(id)
}

func (m *model) EnvironmentInput(id EnvironmentInputID) (environmentInputRecord, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if record, ok := m.environmentInputs[id]; ok {
		return record, true
	}
	return m.base.EnvironmentInput(id)
}

func (m *model) GrammarProfile(id GrammarProfileID) (grammarProfileRecord, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if record, ok := m.grammarProfiles[id]; ok {
		return record, true
	}
	return m.base.GrammarProfile(id)
}

func (m *model) SignalEndpoint(id SignalEndpointID) (signalEndpointRecord, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if record, ok := m.signalEndpoints[id]; ok {
		return record, true
	}
	return m.base.SignalEndpoint(id)
}

func (m *model) SignalCounter(id SignalCounterID) (signalCounterRecord, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if record, ok := m.signalCounters[id]; ok {
		return record, true
	}
	return m.base.SignalCounter(id)
}

func (m *model) commandLocked(id CommandID) (commandRecord, bool) {
	if record, ok := m.commands[id]; ok {
		return record, true
	}
	return m.base.Command(id)
}

func (m *model) destinationLocked(id ValueID) (destinationRecord, bool) {
	if record, ok := m.destinations[id]; ok {
		return record, true
	}
	return m.base.Destination(id)
}

func (m *model) flagLocked(id FlagID) (flagRecord, bool) {
	if record, ok := m.flags[id]; ok {
		return record, true
	}
	return m.base.Flag(id)
}

func (m *model) argumentFormLocked(id ArgumentFormID) (argumentFormRecord, bool) {
	if record, ok := m.argumentForms[id]; ok {
		return record, true
	}
	return m.base.ArgumentForm(id)
}

func (m *model) argumentTermLocked(id ArgumentTermID) (argumentTermRecord, bool) {
	if record, ok := m.argumentTerms[id]; ok {
		return record, true
	}
	return m.base.ArgumentTerm(id)
}

func (m *model) commandEntryLocked(id CommandEntryID) (commandEntryRecord, bool) {
	if record, ok := m.commandEntries[id]; ok {
		return record, true
	}
	return m.base.CommandEntry(id)
}

// detachIndexesLocked makes private derived indexes at the first publication.
// The speculative parent is frozen; readers of this child remain synchronized
// through the child's own model mutex and stable model pointer.
func (m *model) detachIndexesLocked() {
	if !m.sharedIndexes {
		return
	}
	m.rebuildIndexesLocked()
	m.sharedIndexes = false
}

func (m *model) rebuildIndexesLocked() {
	m.indexes = indexes{}
	for index, publication := range m.providers {
		m.indexProviderLocked(publication, index+1)
	}
	for _, publication := range m.domains {
		m.indexDomainLocked(publication)
	}
}

func (m *model) indexDeclarationDeltaScopesLocked(delta declarationDelta, publication int) {
	for _, record := range delta.Commands() {
		if parent, ok := record.Parent(); ok {
			if m.childrenByCommand == nil {
				m.childrenByCommand = make(map[CommandID][]CommandID)
			}
			m.childrenByCommand[parent] = append(m.childrenByCommand[parent], record.meta.id)
		}
	}
	for _, record := range delta.Destinations() {
		if m.destinationsByCommand == nil {
			m.destinationsByCommand = make(map[CommandID][]ValueID)
		}
		m.destinationsByCommand[record.command] = append(m.destinationsByCommand[record.command], record.meta.id)
	}
	for _, record := range delta.Flags() {
		if m.flagsByCommand == nil {
			m.flagsByCommand = make(map[CommandID][]flagRecord)
		}
		m.flagsByCommand[record.command] = append(m.flagsByCommand[record.command], record)
	}
	for _, record := range delta.flagSpellings {
		if m.flagSpellingsByFlag == nil {
			m.flagSpellingsByFlag = make(map[FlagID][]flagSpellingRecord)
		}
		m.flagSpellingsByFlag[record.flag] = append(m.flagSpellingsByFlag[record.flag], record)
	}
	for _, record := range delta.ArgumentForms() {
		if m.formsByCommand == nil {
			m.formsByCommand = make(map[CommandID][]argumentFormRecord)
		}
		m.formsByCommand[record.command] = append(m.formsByCommand[record.command], record)
	}
	for _, record := range delta.ArgumentTerms() {
		if m.termsByForm == nil {
			m.termsByForm = make(map[ArgumentFormID][]argumentTermRecord)
		}
		m.termsByForm[record.form] = append(m.termsByForm[record.form], record)
	}
	for _, record := range delta.CommandEntries() {
		if m.entriesByParent == nil {
			m.entriesByParent = make(map[CommandID][]commandEntryRecord)
		}
		m.entriesByParent[record.parent] = append(m.entriesByParent[record.parent], record)
	}
	for _, record := range delta.ActionEntries() {
		if m.actionsByParent == nil {
			m.actionsByParent = make(map[CommandID][]actionEntryRecord)
		}
		m.actionsByParent[record.parent] = append(m.actionsByParent[record.parent], record)
	}
	for _, record := range delta.Defaults() {
		if m.defaultsByParent == nil {
			m.defaultsByParent = make(map[CommandID][]defaultRecord)
		}
		m.defaultsByParent[record.parent] = append(m.defaultsByParent[record.parent], record)
	}
	for _, record := range delta.Rules() {
		if m.rulesByCommand == nil {
			m.rulesByCommand = make(map[CommandID][]ruleRecord)
		}
		m.rulesByCommand[record.command] = append(m.rulesByCommand[record.command], record)
	}
	for _, record := range delta.Advisories() {
		if m.advisoriesByCommand == nil {
			m.advisoriesByCommand = make(map[CommandID][]advisoryRecord)
		}
		m.advisoriesByCommand[record.command] = append(m.advisoriesByCommand[record.command], record)
	}
	for _, record := range delta.SignalPolicies() {
		if m.signalPoliciesByCommand == nil {
			m.signalPoliciesByCommand = make(map[CommandID][]signalPolicyRecord)
		}
		m.signalPoliciesByCommand[record.command] = append(m.signalPoliciesByCommand[record.command], record)
	}
	for _, record := range delta.environmentInputs {
		if m.environmentByCommand == nil {
			m.environmentByCommand = make(map[CommandID][]environmentInputRecord)
		}
		m.environmentByCommand[record.command] = append(m.environmentByCommand[record.command], record)
	}
	for _, record := range delta.GrammarProfiles() {
		if m.profilesByCommand == nil {
			m.profilesByCommand = make(map[CommandID][]grammarProfileRecord)
		}
		m.profilesByCommand[record.command] = append(m.profilesByCommand[record.command], record)
	}
	for _, record := range delta.signalEndpoints {
		if m.endpointsByCommand == nil {
			m.endpointsByCommand = make(map[CommandID][]signalEndpointRecord)
		}
		m.endpointsByCommand[record.command] = append(m.endpointsByCommand[record.command], record)
	}
	for _, record := range delta.signalCounters {
		if m.countersByPolicy == nil {
			m.countersByPolicy = make(map[SignalPolicyID][]signalCounterRecord)
		}
		m.countersByPolicy[record.policy] = append(m.countersByPolicy[record.policy], record)
	}
	for declaration, record := range delta.ConditionPolicies() {
		if owner, ok := m.conditionOwnerLocked(record.target); ok {
			if m.conditionsByCommand == nil {
				m.conditionsByCommand = make(map[CommandID][]providerConditionPolicyRecord)
			}
			indexed := providerConditionPolicyRecord{
				record:      record,
				publication: publication,
				declaration: declaration,
			}
			m.conditionsByCommand[owner] = append(m.conditionsByCommand[owner], indexed)
		}
	}
	for declaration, record := range delta.NoticeSuppressions() {
		if m.noticeByCommand == nil {
			m.noticeByCommand = make(map[CommandID][]providerNoticeSuppressionRecord)
		}
		indexed := providerNoticeSuppressionRecord{
			record:      record,
			publication: publication,
			declaration: declaration,
		}
		m.noticeByCommand[record.command] = append(m.noticeByCommand[record.command], indexed)
	}
	for _, scope := range delta.signalPolicyScopes {
		if m.signalScopesByCommand == nil {
			m.signalScopesByCommand = make(map[CommandID][]signalPolicyScope)
		}
		m.signalScopesByCommand[scope.command] = append(m.signalScopesByCommand[scope.command], scope)
	}
	for _, record := range delta.HelpGroups() {
		if m.helpGroupsByCommand == nil {
			m.helpGroupsByCommand = make(map[CommandID][]helpGroupRecord)
		}
		m.helpGroupsByCommand[record.command] = append(m.helpGroupsByCommand[record.command], record)
	}
	for _, replacement := range delta.replacements {
		seen := make(map[CommandID]struct{})
		for _, identity := range []declarationReplacementIdentity{replacement.source, replacement.target} {
			if command, ok := m.replacementOwnerLocked(identity); ok {
				if _, duplicate := seen[command]; !duplicate {
					if m.replacementsByCommand == nil {
						m.replacementsByCommand = make(map[CommandID][]declarationReplacementRecord)
					}
					m.replacementsByCommand[command] = append(m.replacementsByCommand[command], replacement)
					seen[command] = struct{}{}
				}
			}
		}
	}
}

func (m *model) childrenForCommandLocked(id CommandID) []CommandID {
	children := m.base.Children(id)
	return append(children, m.childrenByCommand[id]...)
}

func (m *model) destinationsForCommandLocked(id CommandID) []destinationRecord {
	result := m.base.DestinationsForCommand(id)
	for i, record := range result {
		if effective, ok := m.destinations[record.meta.id]; ok {
			result[i] = effective
		}
	}
	for _, destination := range m.destinationsByCommand[id] {
		if record, ok := m.destinationLocked(destination); ok {
			result = append(result, record)
		}
	}
	return result
}

func (m *model) flagsForCommandLocked(id CommandID) []flagRecord {
	flags := m.base.FlagsForCommand(id)
	return append(flags, m.flagsByCommand[id]...)
}

func (m *model) flagSpellingsForFlagLocked(id FlagID) []flagSpellingRecord {
	flagSpellings := m.base.FlagSpellingsForFlag(id)
	return append(flagSpellings, m.flagSpellingsByFlag[id]...)
}

func (m *model) formsForCommandLocked(id CommandID) []argumentFormRecord {
	argumentForms := m.base.ArgumentFormsForCommand(id)
	return append(argumentForms, m.formsByCommand[id]...)
}

func (m *model) termsForFormLocked(id ArgumentFormID) []argumentTermRecord {
	argumentTerms := m.base.ArgumentTermsForForm(id)
	return append(argumentTerms, m.termsByForm[id]...)
}

func (m *model) commandEntriesForParentLocked(id CommandID) []commandEntryRecord {
	commandEntries := m.base.CommandEntriesForParent(id)
	return append(commandEntries, m.entriesByParent[id]...)
}

func (m *model) actionEntriesForParentLocked(id CommandID) []actionEntryRecord {
	actionEntries := m.base.ActionEntriesForParent(id)
	return append(actionEntries, m.actionsByParent[id]...)
}

func (m *model) defaultsForParentLocked(id CommandID) []defaultRecord {
	defaults := m.base.DefaultsForParent(id)
	return append(defaults, m.defaultsByParent[id]...)
}

func (m *model) providersForParentLocked(id CommandID) []providerRecord {
	providers := m.base.ProvidersForParent(id)
	return append(providers, m.providersByOwner[id]...)
}

func (m *model) rulesForCommandLocked(id CommandID) []ruleRecord {
	rules := m.base.RulesForCommand(id)
	return append(rules, m.rulesByCommand[id]...)
}

func (m *model) advisoriesForCommandLocked(id CommandID) []advisoryRecord {
	advisories := m.base.AdvisoriesForCommand(id)
	return append(advisories, m.advisoriesByCommand[id]...)
}

func (m *model) signalPoliciesForCommandLocked(id CommandID) []signalPolicyRecord {
	signalPolicies := m.base.SignalPoliciesForCommand(id)
	return append(signalPolicies, m.signalPoliciesByCommand[id]...)
}

func (m *model) environmentForCommandLocked(id CommandID) []environmentInputRecord {
	environmentInputs := m.base.EnvironmentInputsForCommand(id)
	return append(environmentInputs, m.environmentByCommand[id]...)
}

func (m *model) profilesForCommandLocked(id CommandID) []grammarProfileRecord {
	grammarProfiles := m.base.GrammarProfilesForCommand(id)
	return append(grammarProfiles, m.profilesByCommand[id]...)
}

func (m *model) endpointsForCommandLocked(id CommandID) []signalEndpointRecord {
	signalEndpoints := m.base.SignalEndpointsForCommand(id)
	return append(signalEndpoints, m.endpointsByCommand[id]...)
}

func (m *model) countersForPolicyLocked(id SignalPolicyID) []signalCounterRecord {
	signalCounters := m.base.SignalCountersForPolicy(id)
	return append(signalCounters, m.countersByPolicy[id]...)
}

func (m *model) conditionsForCommandLocked(id CommandID) []conditionPolicyRecord {
	base := m.base.ConditionPoliciesForCommand(id)
	overlay := m.conditionsByCommand[id]
	result := base
	for _, indexed := range overlay {
		result = append(result, indexed.record)
	}
	return result
}

func (m *model) noticeForCommandLocked(id CommandID) []noticeSuppressionRecord {
	result := m.base.NoticeSuppressionsForCommand(id)
	for _, indexed := range m.noticeByCommand[id] {
		result = append(result, indexed.record)
	}
	return result
}

func (m *model) signalScopesForCommandLocked(id CommandID) []signalPolicyScope {
	signalPolicyScopes := m.base.SignalPolicyScopesForCommand(id)
	return append(signalPolicyScopes, m.signalScopesByCommand[id]...)
}

func (m *model) helpGroupsForCommandLocked(id CommandID) []helpGroupRecord {
	helpGroups := m.base.HelpGroupsForCommand(id)
	return append(helpGroups, m.helpGroupsByCommand[id]...)
}

func (m *model) valueDomainIndexesForDestinationLocked(id ValueID) []int {
	valueDomainIndexes := m.base.ValueDomainIndexesForDestination(id)
	return append(valueDomainIndexes, m.domainsByDestination[id]...)
}

func (m *model) replacementsForCommandLocked(id CommandID) []declarationReplacementRecord {
	replacements := m.base.ReplacementsForCommand(id)
	return append(replacements, m.replacementsByCommand[id]...)
}

func (m *model) domainEntryLocked(id ValueDomainEntryID) (domainEntryRecord, bool) {
	if r, ok := m.domainEntries[id]; ok {
		return r, true
	}
	return m.base.DomainEntry(id)
}

func (m *model) flagSpellingLocked(id FlagSpellingID) (flagSpellingRecord, bool) {
	if r, ok := m.flagSpellings[id]; ok {
		return r, true
	}
	return m.base.FlagSpelling(id)
}

func (m *model) environmentInputLocked(id EnvironmentInputID) (environmentInputRecord, bool) {
	if r, ok := m.environmentInputs[id]; ok {
		return r, true
	}
	return m.base.EnvironmentInput(id)
}

func (m *model) replacementOwnerLocked(identity declarationReplacementIdentity) (CommandID, bool) {
	switch identity.Kind() {
	case declarationReplacementKindCommandEntry:
		id := identity.CommandEntry()
		r, ok := m.commandEntryLocked(id)
		if !ok {
			return CommandID(0), false
		}
		return r.parent, true
	case declarationReplacementKindFlag:
		id := identity.Flag()
		r, ok := m.flagLocked(id)
		if !ok {
			return CommandID(0), false
		}
		return r.command, true
	case declarationReplacementKindFlagSpelling:
		id := identity.FlagSpelling()
		r, ok := m.flagSpellingLocked(id)
		if !ok {
			return CommandID(0), false
		}
		f, ok := m.flagLocked(r.flag)
		if !ok {
			return CommandID(0), false
		}
		return f.command, true
	case declarationReplacementKindArgumentForm:
		id := identity.ArgumentForm()
		r, ok := m.argumentFormLocked(id)
		if !ok {
			return CommandID(0), false
		}
		return r.command, true
	case declarationReplacementKindArgumentTerm:
		id := identity.ArgumentTerm()
		r, ok := m.argumentTermLocked(id)
		if !ok {
			return CommandID(0), false
		}
		f, ok := m.argumentFormLocked(r.form)
		if !ok {
			return CommandID(0), false
		}
		return f.command, true
	case declarationReplacementKindEnvironmentInput:
		id := identity.EnvironmentInput()
		r, ok := m.environmentInputLocked(id)
		if !ok {
			return CommandID(0), false
		}
		return r.command, true
	default:
		return CommandID(0), false
	}
}

func (m *model) conditionOwner(target conditionTarget) CommandID {
	m.mu.RLock()
	defer m.mu.RUnlock()
	command, _ := m.conditionOwnerLocked(target)
	return command
}

func (m *model) conditionOwnerLocked(target conditionTarget) (CommandID, bool) {
	switch target.Kind() {
	case conditionTargetCommand:
		command := target.Command()
		return command, command.present()
	case conditionTargetFlag:
		id := target.Flag()
		record, ok := m.flagLocked(id)
		if !ok {
			return CommandID(0), false
		}
		return record.command, true
	case conditionTargetArgumentForm:
		id := target.ArgumentForm()
		record, ok := m.argumentFormLocked(id)
		if !ok {
			return CommandID(0), false
		}
		return record.command, true
	case conditionTargetArgumentTerm:
		id := target.ArgumentTerm()
		term, ok := m.argumentTermLocked(id)
		if !ok {
			return CommandID(0), false
		}
		form, ok := m.argumentFormLocked(term.form)
		if !ok {
			return CommandID(0), false
		}
		return form.command, true
	default:
		return CommandID(0), false
	}
}

func (m *model) applyDeclarationDeltaLocked(delta declarationDelta) {
	idOfCommand := func(r commandRecord) CommandID { return r.meta.id }
	commands := delta.Commands()
	m.commands = putAll(m.commands, commands, idOfCommand)
	idOfDestination := func(r destinationRecord) ValueID { return r.meta.id }
	destinations := delta.Destinations()
	m.destinations = putAll(m.destinations, destinations, idOfDestination)
	idOfFlag := func(r flagRecord) FlagID { return r.meta.id }
	flags := delta.Flags()
	m.flags = putAll(m.flags, flags, idOfFlag)
	idOfFlagSpelling := func(r flagSpellingRecord) FlagSpellingID { return r.meta.id }
	flagSpellings := delta.FlagSpellings()
	m.flagSpellings = putAll(m.flagSpellings, flagSpellings, idOfFlagSpelling)
	idOfArgumentForm := func(r argumentFormRecord) ArgumentFormID { return r.meta.id }
	argumentForms := delta.ArgumentForms()
	m.argumentForms = putAll(m.argumentForms, argumentForms, idOfArgumentForm)
	idOfArgumentTerm := func(r argumentTermRecord) ArgumentTermID { return r.meta.id }
	argumentTerms := delta.ArgumentTerms()
	m.argumentTerms = putAll(m.argumentTerms, argumentTerms, idOfArgumentTerm)
	idOfCommandEntry := func(r commandEntryRecord) CommandEntryID { return r.meta.id }
	commandEntries := delta.CommandEntries()
	m.commandEntries = putAll(m.commandEntries, commandEntries, idOfCommandEntry)
	idOfActionEntry := func(r actionEntryRecord) ActionEntryID { return r.meta.id }
	actionEntries := delta.ActionEntries()
	m.actionEntries = putAll(m.actionEntries, actionEntries, idOfActionEntry)
	idOfDefault := func(r defaultRecord) CommandDefaultID { return r.meta.id }
	defaults := delta.Defaults()
	m.defaults = putAll(m.defaults, defaults, idOfDefault)
	idOfProvider := func(r providerRecord) CommandProviderID { return r.meta.id }
	providers := delta.Providers()
	m.providerRecords = putAll(m.providerRecords, providers, idOfProvider)
	idOfRule := func(r ruleRecord) RuleID { return r.meta.id }
	rules := delta.Rules()
	m.rules = putAll(m.rules, rules, idOfRule)
	idOfAdvisory := func(r advisoryRecord) advisoryID { return r.meta.id }
	advisories := delta.Advisories()
	m.advisories = putAll(m.advisories, advisories, idOfAdvisory)
	idOfSignalPolicy := func(r signalPolicyRecord) SignalPolicyID { return r.meta.id }
	signalPolicies := delta.SignalPolicies()
	m.signalPolicies = putAll(m.signalPolicies, signalPolicies, idOfSignalPolicy)
	idOfDomainEntry := func(r domainEntryRecord) ValueDomainEntryID { return r.meta.id }
	domainEntries := delta.DomainEntries()
	m.domainEntries = putAll(m.domainEntries, domainEntries, idOfDomainEntry)
	idOfEnvironmentInput := func(r environmentInputRecord) EnvironmentInputID { return r.meta.id }
	environmentInputs := delta.EnvironmentInputs()
	m.environmentInputs = putAll(m.environmentInputs, environmentInputs, idOfEnvironmentInput)
	idOfGrammarProfile := func(r grammarProfileRecord) GrammarProfileID { return r.meta.id }
	grammarProfiles := delta.GrammarProfiles()
	m.grammarProfiles = putAll(m.grammarProfiles, grammarProfiles, idOfGrammarProfile)
	idOfSignalEndpoint := func(r signalEndpointRecord) SignalEndpointID { return r.meta.id }
	signalEndpoints := delta.SignalEndpoints()
	m.signalEndpoints = putAll(m.signalEndpoints, signalEndpoints, idOfSignalEndpoint)
	idOfSignalCounter := func(r signalCounterRecord) SignalCounterID { return r.meta.id }
	signalCounters := delta.SignalCounters()
	m.signalCounters = putAll(m.signalCounters, signalCounters, idOfSignalCounter)
}

func (m *model) valueDomainCountLocked() int {
	baseCount := m.base.ValueDomainCount()
	count := baseCount + len(m.providerValueDomains)
	return count
}

func (m *model) valueDomainLocked(index int) (valueDomainRecord, bool) {
	record, ok := m.borrowValueDomainLocked(index)
	if !ok {
		return valueDomainRecord{}, false
	}
	return record.snapshot(), true
}

// borrowValueDomainLocked returns an immutable record under the model read boundary.
func (m *model) borrowValueDomainLocked(index int) (valueDomainRecord, bool) {
	if record, ok := m.valueDomainOverrides[index]; ok {
		return record, true
	}
	baseCount := m.base.ValueDomainCount()
	if index >= 0 && index < baseCount {
		return m.base.valueDomains[index], true
	}
	offset := index - baseCount
	if offset < 0 || offset >= len(m.providerValueDomains) {
		return valueDomainRecord{}, false
	}
	locator := m.providerValueDomains[offset]
	if locator.publication < 0 || locator.publication >= len(m.providers) {
		return valueDomainRecord{}, false
	}
	declarations := m.providers[locator.publication].declarations
	if locator.domain < 0 || locator.domain >= len(declarations.valueDomains) {
		return valueDomainRecord{}, false
	}
	return declarations.valueDomains[locator.domain], true
}

func (m *model) indexValueDomainsLocked(domains []valueDomainRecord, base int) {
	for offset, domain := range domains {
		for _, use := range domain.uses {
			if m.domainsByDestination == nil {
				m.domainsByDestination = make(map[ValueID][]int)
			}
			m.domainsByDestination[use.destination] = append(m.domainsByDestination[use.destination], base+offset)
		}
	}
}

func putAll[I comparable, R any](dst map[I]R, records []R, id func(R) I) map[I]R {
	if len(records) == 0 {
		return dst
	}
	if dst == nil {
		dst = make(map[I]R, len(records))
	}
	for _, record := range records {
		dst[id(record)] = record
	}
	return dst
}

// Relevant immutable domain publications, not the global model revision,
// participate in the identity of a value-resolution recipe.
func (m *model) settlementDomainPublications(id ValueID) []*preparedDomain {
	indexes := m.ValueDomainIndexesForDestination(id)
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*preparedDomain, len(indexes))
	for i, index := range indexes {
		for _, publication := range m.domains {
			if publication.domain == index {
				result[i] = publication.prepared
				break
			}
		}
	}
	return result
}

// publicationValidationScope is a disposable, bounded validation input for one
// runtime declaration transaction. It is not operation truth and cannot act as
// an effective-declarations or static-declarations replacement.
type publicationValidationScope struct {
	Records     declarationRecordInput
	Grammar     grammarModel
	Application applicationMetadata
}

// includeAncestorsLocked adds the exact command ancestry under the model read lock.
func (m *model) includeAncestorsLocked(commands map[CommandID]struct{}, command CommandID) {
	for command.present() {
		if _, exists := commands[command]; exists {
			return
		}
		commands[command] = struct{}{}
		record, exists := m.commandLocked(command)
		if !exists {
			return
		}
		parent, exists := record.Parent()
		if !exists {
			return
		}
		command = parent
	}
}

// ProviderPublicationScope selects only the effective command namespace and
// external relationships that can affect one provider publication.
func (m *model) ProviderPublicationScope(owner CommandID) (publicationValidationScope, bool) {
	if m == nil || !owner.present() {
		return publicationValidationScope{}, false
	}
	if grammar, ok := m.base.Grammar(); !ok || !grammar.Valid() {
		return publicationValidationScope{}, false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	selected := make(map[CommandID]struct{})
	var addDescendants func(CommandID)
	addDescendants = func(command CommandID) {
		if _, exists := selected[command]; !exists {
			selected[command] = struct{}{}
		}
		for _, child := range m.childrenForCommandLocked(command) {
			if _, exists := selected[child]; exists {
				continue
			}
			addDescendants(child)
		}
	}
	m.includeAncestorsLocked(selected, owner)
	addDescendants(owner)

	// The selected provider namespace owns the records that can collide with or
	// satisfy this publication. Entry/default targets outside that namespace are
	// validation references only: their command ancestry and exact referenced
	// relationships must resolve, but their owned descendants/records must not be
	// imported into this transaction.
	input := m.scopeRecordInputLocked(selected)
	input, referenced := m.expandReferencesLocked(input, selected)
	grammarInput := m.scopeGrammarInputLocked(selected, referenced, input.GrammarProfiles)
	grammarModel := acceptGrammarModel(grammarInput)
	application := m.base.Application()
	result := publicationValidationScope{
		Records:     input,
		Grammar:     grammarModel,
		Application: application,
	}
	return result, true
}

// DynamicDomainPublicationScope builds the bounded validation input for one
// demanded domain and returns its compact local domain coordinate.
func (m *model) DynamicDomainPublicationScope(index int) (publicationValidationScope, int, bool) {
	if m == nil {
		return publicationValidationScope{}, -1, false
	}
	if grammar, ok := m.base.Grammar(); !ok || !grammar.Valid() {
		return publicationValidationScope{}, -1, false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	domain, ok := m.valueDomainLocked(index)
	if !ok {
		return publicationValidationScope{}, -1, false
	}
	definition, dynamic := domain.DynamicDefinition()
	if !dynamic {
		return publicationValidationScope{}, -1, false
	}
	selected := make(map[CommandID]struct{})
	m.includeAncestorsLocked(selected, definition.owner)
	for _, use := range domain.uses {
		if destination, exists := m.destinationLocked(use.destination); exists {
			m.includeAncestorsLocked(selected, destination.command)
		}
	}
	for _, dependency := range definition.dependencies {
		if destination, exists := m.destinationLocked(dependency.destination); exists {
			m.includeAncestorsLocked(selected, destination.command)
		}
	}

	// Dynamic-domain publication mutates only the demanded domain and its use
	// destinations; it does not mutate command namespace structure. Keep owned
	// records bounded to the owner/use/dependency ancestry above, while adding
	// reference-only command context for command entries and exact destination
	// relationships required by that ancestry. This makes the disposable graph
	// without importing records or descendants owned by unrelated targets.
	input, validationCommands := m.domainRecordInputLocked(selected, domain)
	grammarInput := m.domainGrammarInputLocked(input, validationCommands)
	grammarModel := acceptGrammarModel(grammarInput)
	application := m.base.Application()
	result := publicationValidationScope{
		Records:     input,
		Grammar:     grammarModel,
		Application: application,
	}
	return result, 0, true
}

// validationClosure expands reference relationships under the caller's model
// read lock. The publication boundary supplies its own profile authority;
// reference-only command membership never imports command-owned records.
type validationClosure struct {
	model          *model
	input          *declarationRecordInput
	commands       map[CommandID]struct{}
	destinations   map[ValueID]struct{}
	includeProfile func(GrammarProfileID)
}

func (c *validationClosure) includeDestination(id ValueID) {
	if _, exists := c.destinations[id]; exists {
		return
	}
	record, exists := c.model.destinationLocked(id)
	if !exists {
		return
	}
	c.destinations[id] = struct{}{}
	c.input.Destinations = append(c.input.Destinations, record)
	c.model.includeAncestorsLocked(c.commands, record.command)
	c.includeProfile(record.meta.profile)
	for _, producer := range record.producers {
		c.includeProfile(producer.profile)
		for _, dependency := range producer.requirements() {
			c.includeDestination(dependency.destination)
		}
	}
}

func (c *validationClosure) includeCommandAccess() {
	processed := make(map[CommandID]struct{}, len(c.commands))
	for len(processed) != len(c.commands) {
		for command := range c.commands {
			if _, done := processed[command]; done {
				continue
			}
			processed[command] = struct{}{}
			record, exists := c.model.commandLocked(command)
			if !exists {
				continue
			}
			access := record.access
			for _, relationship := range access.values {
				c.includeDestination(relationship.source)
			}
			for _, relationship := range access.optionalValues {
				c.includeDestination(relationship.source)
			}
			for _, relationship := range access.valueStates {
				c.includeDestination(relationship.source)
			}
		}
	}
}

// domainRecordInputLocked builds the validation substrate for
// exactly one demanded dynamic domain. Unlike the generic provider scope, it
// does not import declaration families merely because a selected command owns
// them. It closes only relationships that can affect the demanded publication.
func (m *model) domainRecordInputLocked(selected map[CommandID]struct{}, domain valueDomainRecord) (declarationRecordInput, map[CommandID]struct{}) {
	actions, _ := m.base.IntrinsicActions()
	domainSnapshot := domain.snapshot()
	input := declarationRecordInput{
		IntrinsicActions: actions,
		ValueDomains:     []valueDomainRecord{domainSnapshot},
	}
	for _, id := range domain.entries() {
		if entry, ok := m.domainEntryLocked(id); ok {
			input.DomainEntries = append(input.DomainEntries, entry)
		}
	}

	validationCommands := maps.Clone(selected)

	destinationSet := make(map[ValueID]struct{})
	profileSet := make(map[GrammarProfileID]struct{})
	// A referenced profile is a case of an accepted finite switch, not an
	// independently valid declaration. Its selector proof needs the complete
	// case set and the selector's immutable domain. The demanded domain remains
	// at local index zero; these other domains are validation context only.
	selectorDomains := make(map[int]struct{})
	entrySet := make(map[ValueDomainEntryID]struct{})
	for _, entry := range input.DomainEntries {
		entrySet[entry.meta.id] = struct{}{}
	}
	var addSelector func(ValueID)
	addProfile := func(id GrammarProfileID) {
		if !id.present() {
			return
		}
		if _, exists := profileSet[id]; exists {
			return
		}
		record, exists := m.grammarProfiles[id]
		if !exists {
			record, exists = m.base.GrammarProfile(id)
		}
		if !exists {
			return
		}
		for _, member := range m.profilesForCommandLocked(record.command) {
			if _, exists := profileSet[member.meta.id]; !exists {
				profileSet[member.meta.id] = struct{}{}
				input.GrammarProfiles = append(input.GrammarProfiles, member)
			}
		}
		m.includeAncestorsLocked(validationCommands, record.command)
		if selector, ok := record.Selector(); ok {
			addSelector(selector)
		}
	}
	closure := validationClosure{
		model:          m,
		input:          &input,
		commands:       validationCommands,
		destinations:   destinationSet,
		includeProfile: addProfile,
	}
	addDestination := closure.includeDestination
	addSelector = func(selector ValueID) {
		addDestination(selector)
		for _, index := range m.valueDomainIndexesForDestinationLocked(selector) {
			if _, exists := selectorDomains[index]; exists {
				continue
			}
			context, exists := m.valueDomainLocked(index)
			if !exists {
				continue
			}
			// The selector cannot use a dynamic domain. Only its exact
			// scalar domain participates in coverage validation.
			uses := context.uses
			matches := func(use valueDomainUseRecord) bool {
				return use.destination == selector && use.kind == ValueDomainUseDestination
			}
			if !slices.ContainsFunc(uses, matches) {
				continue
			}
			selectorDomains[index] = struct{}{}
			domainValueSnapshot := context.snapshot()
			input.ValueDomains = append(input.ValueDomains, domainValueSnapshot)
			for _, entryID := range context.entries() {
				if _, exists := entrySet[entryID]; exists {
					continue
				}
				if entry, ok := m.domainEntryLocked(entryID); ok {
					input.DomainEntries = append(input.DomainEntries, entry)
					entrySet[entryID] = struct{}{}
				}
			}
			for _, use := range uses {
				addDestination(use.destination)
			}
		}
	}

	// Preserve the already-established command-entry reference closure for the
	// selected ancestry, but do not import records owned by reference-only targets.
	for command := range selected {
		for _, entry := range m.commandEntriesForParentLocked(command) {
			input.CommandEntries = append(input.CommandEntries, entry)
			m.includeAncestorsLocked(validationCommands, entry.target)
			addProfile(entry.meta.profile)
			if entry.shortcut != nil {
				for _, value := range entry.shortcut.defaults {
					if payload, ok := value.payload.(shortcutDestinationDefault); ok {
						addDestination(payload.destination)
					}
				}
			}
		}
	}
	definition, _ := domain.DynamicDefinition()
	for _, use := range domain.uses {
		addDestination(use.destination)
	}
	for _, dependency := range definition.dependencies {
		addDestination(dependency.destination)
	}

	// Command access relationships are validation inputs even when their source
	// destinations are outside the demanded domain's direct use/dependency set.
	closure.includeCommandAccess()

	// Retain only grammar declarations whose destinations participate in this
	// exact validation closure. This preserves selector/locale restrictions and
	// grammar validation without importing unrelated same-command values.
	for command := range selected {
		for _, flag := range m.flagsForCommandLocked(command) {
			if _, relevant := destinationSet[flag.destination]; !relevant {
				continue
			}
			input.Flags = append(input.Flags, flag)
			flagSpellings := m.flagSpellingsForFlagLocked(flag.meta.id)
			input.FlagSpellings = append(input.FlagSpellings, flagSpellings...)
			addProfile(flag.meta.profile)
			if completion, ok := flag.Completion(); ok {
				for _, dependency := range completion.dependencies {
					addDestination(dependency.destination)
				}
			}
		}
		for _, form := range m.formsForCommandLocked(command) {
			terms := m.termsForFormLocked(form.meta.id)
			var relevant bool
			for _, selection := range form.selections {
				if _, ok := destinationSet[selection.destination]; ok {
					relevant = true
					break
				}
			}
			if !relevant {
				for _, term := range terms {
					if destination, ok := term.Destination(); ok {
						if _, hit := destinationSet[destination]; hit {
							relevant = true
							break
						}
					}
				}
			}
			if !relevant {
				continue
			}
			input.ArgumentForms = append(input.ArgumentForms, form)
			input.ArgumentTerms = append(input.ArgumentTerms, terms...)
			addProfile(form.meta.profile)
			for _, selection := range form.selections {
				addDestination(selection.destination)
			}
			for _, term := range terms {
				if destination, ok := term.Destination(); ok {
					addDestination(destination)
				}
				if completion, ok := term.Completion(); ok {
					for _, dependency := range completion.dependencies {
						addDestination(dependency.destination)
					}
				}
			}
		}
		for _, environment := range m.environmentForCommandLocked(command) {
			if _, relevant := destinationSet[environment.destination]; !relevant {
				continue
			}
			input.EnvironmentInputs = append(input.EnvironmentInputs, environment)
			addProfile(environment.meta.profile)
		}
	}

	commands := make([]commandRecord, 0, len(validationCommands))
	for command := range validationCommands {
		if record, ok := m.commandLocked(command); ok {
			commands = append(commands, record)
		}
	}
	compareCommands := func(left, right commandRecord) int { return cmp.Compare(left.meta.position, right.meta.position) }
	slices.SortStableFunc(commands, compareCommands)
	input.Commands = commands
	sortRecordInput(&input)
	return input, validationCommands
}

func (m *model) domainGrammarInputLocked(input declarationRecordInput, validationCommands map[CommandID]struct{}) grammarInput {
	grammar, ok := m.effectiveGrammarLocked()
	if !ok {
		panic("invocation: semantic view base has no grammar")
	}
	root := grammar.Root()
	result := grammarInput{
		Root:            root,
		Dialects:        make(map[CommandID]dialect),
		ProfileDialects: make(map[GrammarProfileID]dialect),
		ProfileCommands: make(map[GrammarProfileID]CommandID),
	}
	for _, record := range input.Commands {
		command := record.meta.id
		if _, required := validationCommands[command]; !required {
			continue
		}
		if dialect, ok := grammar.Dialect(command); ok {
			result.Dialects[command] = dialect
		}
	}
	entrySet := make(map[CommandEntryID]struct{}, len(input.CommandEntries))
	for _, record := range input.CommandEntries {
		entrySet[record.meta.id] = struct{}{}
	}
	for _, record := range input.Commands {
		for _, entry := range grammar.CommandEntries(record.meta.id) {
			if _, ok := entrySet[entry.id]; ok {
				result.CommandEntries = append(result.CommandEntries, entry)
			}
		}
	}
	flagSet := make(map[FlagID]struct{}, len(input.Flags))
	for _, record := range input.Flags {
		flagSet[record.meta.id] = struct{}{}
	}
	for _, record := range input.Commands {
		for _, flag := range grammar.Flags(record.meta.id) {
			if _, ok := flagSet[flag.id]; ok {
				result.Flags = append(result.Flags, flag)
			}
		}
	}
	formSet := make(map[ArgumentFormID]struct{}, len(input.ArgumentForms))
	for _, record := range input.ArgumentForms {
		formSet[record.meta.id] = struct{}{}
	}
	for _, record := range input.Commands {
		for _, form := range grammar.ArgumentForms(record.meta.id) {
			if _, ok := formSet[form.id]; ok {
				result.ArgumentForms = append(result.ArgumentForms, form)
			}
		}
	}
	for _, profile := range input.GrammarProfiles {
		if dialect, ok := grammar.ProfileDialect(profile.meta.id); ok {
			result.ProfileDialects[profile.meta.id] = dialect
			result.ProfileCommands[profile.meta.id] = profile.command
			result.ProfileOrder = append(result.ProfileOrder, profile.meta.id)
		}
	}
	return result
}

// expandReferencesLocked expands only exact relationship
// context needed to validate records already owned by selected. Commands added
// here are reference-only: their owned declaration families never enter input.
func (m *model) expandReferencesLocked(input declarationRecordInput, selected map[CommandID]struct{}) (declarationRecordInput, map[CommandID]struct{}) {
	validationCommands := maps.Clone(selected)
	for _, entry := range input.CommandEntries {
		m.includeAncestorsLocked(validationCommands, entry.target)
	}
	for _, record := range input.Defaults {
		m.includeAncestorsLocked(validationCommands, record.target)
	}

	destinationSet := make(map[ValueID]struct{}, len(input.Destinations))
	for _, record := range input.Destinations {
		destinationSet[record.meta.id] = struct{}{}
	}
	profileSet := make(map[GrammarProfileID]struct{}, len(input.GrammarProfiles))
	for _, record := range input.GrammarProfiles {
		profileSet[record.meta.id] = struct{}{}
	}
	addValidationProfile := func(profile GrammarProfileID) {
		if !profile.present() {
			return
		}
		if _, exists := profileSet[profile]; exists {
			return
		}
		record, exists := m.grammarProfiles[profile]
		if !exists {
			record, exists = m.base.GrammarProfile(profile)
		}
		if !exists {
			return
		}
		profileSet[profile] = struct{}{}
		input.GrammarProfiles = append(input.GrammarProfiles, record)
		m.includeAncestorsLocked(validationCommands, record.command)
	}
	closure := validationClosure{
		model:          m,
		input:          &input,
		commands:       validationCommands,
		destinations:   destinationSet,
		includeProfile: addValidationProfile,
	}
	addValidationDestination := closure.includeDestination

	for _, entry := range input.CommandEntries {
		if entry.shortcut == nil {
			continue
		}
		for _, value := range entry.shortcut.defaults {
			if payload, ok := value.payload.(shortcutDestinationDefault); ok {
				addValidationDestination(payload.destination)
			}
		}
	}
	closure.includeCommandAccess()

	if len(validationCommands) != len(selected) {
		commands := make([]commandRecord, 0, len(validationCommands))
		for command := range validationCommands {
			if record, exists := m.commandLocked(command); exists {
				commands = append(commands, record)
			}
		}
		compareCommands := func(left, right commandRecord) int { return cmp.Compare(left.meta.position, right.meta.position) }
		slices.SortStableFunc(commands, compareCommands)
		input.Commands = commands
	}
	sortRecordInput(&input)
	return input, validationCommands
}

func (m *model) scopeRecordInputLocked(selected map[CommandID]struct{}) declarationRecordInput {
	actions, _ := m.base.IntrinsicActions()
	input := declarationRecordInput{
		IntrinsicActions: actions,
	}
	commands := make([]commandRecord, 0, len(selected))
	for command := range selected {
		if record, ok := m.commandLocked(command); ok {
			commands = append(commands, record)
		}
	}
	compareCommands := func(left, right commandRecord) int { return cmp.Compare(left.meta.position, right.meta.position) }
	slices.SortStableFunc(commands, compareCommands)
	input.Commands = commands

	flagSet := make(map[FlagID]struct{})
	formSet := make(map[ArgumentFormID]struct{})
	policySet := make(map[SignalPolicyID]struct{})
	destinationSet := make(map[ValueID]struct{})
	for _, command := range commands {
		id := command.meta.id
		for _, record := range m.destinationsForCommandLocked(id) {
			input.Destinations = append(input.Destinations, record)
			destinationSet[record.meta.id] = struct{}{}
		}
		for _, record := range m.flagsForCommandLocked(id) {
			input.Flags = append(input.Flags, record)
			flagSet[record.meta.id] = struct{}{}
		}
		for _, record := range m.formsForCommandLocked(id) {
			input.ArgumentForms = append(input.ArgumentForms, record)
			formSet[record.meta.id] = struct{}{}
		}
		commandEntries := m.commandEntriesForParentLocked(id)
		input.CommandEntries = append(input.CommandEntries, commandEntries...)
		actionEntries := m.actionEntriesForParentLocked(id)
		input.ActionEntries = append(input.ActionEntries, actionEntries...)
		defaults := m.defaultsForParentLocked(id)
		input.Defaults = append(input.Defaults, defaults...)
		providers := m.providersForParentLocked(id)
		input.Providers = append(input.Providers, providers...)
		rules := m.rulesForCommandLocked(id)
		input.Rules = append(input.Rules, rules...)
		advisories := m.advisoriesForCommandLocked(id)
		input.Advisories = append(input.Advisories, advisories...)
		for _, record := range m.signalPoliciesForCommandLocked(id) {
			input.SignalPolicies = append(input.SignalPolicies, record)
			policySet[record.meta.id] = struct{}{}
		}
		environmentInputs := m.environmentForCommandLocked(id)
		input.EnvironmentInputs = append(input.EnvironmentInputs, environmentInputs...)
		grammarProfiles := m.profilesForCommandLocked(id)
		input.GrammarProfiles = append(input.GrammarProfiles, grammarProfiles...)
		signalEndpoints := m.endpointsForCommandLocked(id)
		input.SignalEndpoints = append(input.SignalEndpoints, signalEndpoints...)
		conditionPolicies := m.conditionsForCommandLocked(id)
		input.ConditionPolicies = append(input.ConditionPolicies, conditionPolicies...)
		noticeSuppressions := m.noticeForCommandLocked(id)
		input.NoticeSuppressions = append(input.NoticeSuppressions, noticeSuppressions...)
		signalPolicyScopes := m.signalScopesForCommandLocked(id)
		input.SignalPolicyScopes = append(input.SignalPolicyScopes, signalPolicyScopes...)
		helpGroups := m.helpGroupsForCommandLocked(id)
		input.HelpGroups = append(input.HelpGroups, helpGroups...)
	}
	for flag := range flagSet {
		flagSpellings := m.flagSpellingsForFlagLocked(flag)
		input.FlagSpellings = append(input.FlagSpellings, flagSpellings...)
	}
	for form := range formSet {
		terms := m.termsForFormLocked(form)
		input.ArgumentTerms = append(input.ArgumentTerms, terms...)
	}
	for policy := range policySet {
		counters := m.countersForPolicyLocked(policy)
		input.SignalCounters = append(input.SignalCounters, counters...)
	}

	domainSet := make(map[int]struct{})
	for destination := range destinationSet {
		for _, index := range m.valueDomainIndexesForDestinationLocked(destination) {
			domainSet[index] = struct{}{}
		}
	}
	domainIndexes := make([]int, 0, len(domainSet))
	for index := range domainSet {
		domainIndexes = append(domainIndexes, index)
	}
	slices.Sort(domainIndexes)
	entrySet := make(map[ValueDomainEntryID]struct{})
	for _, index := range domainIndexes {
		domain, ok := m.valueDomainLocked(index)
		if !ok {
			continue
		}
		input.ValueDomains = append(input.ValueDomains, domain)
		for _, entry := range domain.entries() {
			entrySet[entry] = struct{}{}
		}
	}
	for entry := range entrySet {
		if record, ok := m.domainEntryLocked(entry); ok {
			input.DomainEntries = append(input.DomainEntries, record)
		}
	}

	seenReplacements := make(map[declarationReplacementRecord]struct{})
	for command := range selected {
		for _, replacement := range m.replacementsForCommandLocked(command) {
			if _, seen := seenReplacements[replacement]; seen {
				continue
			}
			seenReplacements[replacement] = struct{}{}
			input.Replacements = append(input.Replacements, replacement)
		}
	}
	sortRecordInput(&input)
	return input
}

func (m *model) scopeGrammarInputLocked(selected, referenced map[CommandID]struct{}, profiles []grammarProfileRecord) grammarInput {
	grammar, ok := m.effectiveGrammarLocked()
	if !ok {
		panic("invocation: semantic view base has no grammar")
	}
	root := grammar.Root()
	input := grammarInput{
		Root:            root,
		Dialects:        make(map[CommandID]dialect),
		ProfileDialects: make(map[GrammarProfileID]dialect),
		ProfileCommands: make(map[GrammarProfileID]CommandID),
	}
	commands := make([]CommandID, 0, len(selected))
	positions := make(map[CommandID]declarationPosition, len(selected))
	for command := range selected {
		record, _ := m.commandLocked(command)
		commands = append(commands, command)
		positions[command] = record.meta.position
	}
	compareCommands := func(left, right CommandID) int {
		return cmp.Compare(positions[left], positions[right])
	}
	slices.SortStableFunc(commands, compareCommands)
	for _, command := range commands {
		if dialect, ok := grammar.Dialect(command); ok {
			input.Dialects[command] = dialect
		}
		commandEntries := grammar.CommandEntries(command)
		input.CommandEntries = append(input.CommandEntries, commandEntries...)
		actionCommands := grammar.ActionCommands(command)
		input.ActionCommands = append(input.ActionCommands, actionCommands...)
		actionFlags := grammar.ActionFlags(command)
		input.ActionFlags = append(input.ActionFlags, actionFlags...)
		flags := grammar.Flags(command)
		input.Flags = append(input.Flags, flags...)
		argumentForms := grammar.ArgumentForms(command)
		input.ArgumentForms = append(input.ArgumentForms, argumentForms...)
	}
	compareProfiles := func(left, right grammarProfileRecord) int {
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortStableFunc(profiles, compareProfiles)
	for _, profile := range profiles {
		if dialect, ok := grammar.ProfileDialect(profile.meta.id); ok {
			input.ProfileDialects[profile.meta.id] = dialect
			input.ProfileCommands[profile.meta.id] = profile.command
			input.ProfileOrder = append(input.ProfileOrder, profile.meta.id)
		}
	}
	for command := range referenced {
		if _, owned := selected[command]; owned {
			continue
		}
		if dialect, ok := grammar.Dialect(command); ok {
			input.Dialects[command] = dialect
		}
	}
	return input
}

func sortRecordInput(input *declarationRecordInput) {
	compareDestinations := func(left, right destinationRecord) int {
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortStableFunc(input.Destinations, compareDestinations)
	compareFlags := func(left, right flagRecord) int {
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortStableFunc(input.Flags, compareFlags)
	compareFlagSpellings := func(left, right flagSpellingRecord) int {
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortStableFunc(input.FlagSpellings, compareFlagSpellings)
	compareArgumentForms := func(left, right argumentFormRecord) int {
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortStableFunc(input.ArgumentForms, compareArgumentForms)
	compareArgumentTerms := func(left, right argumentTermRecord) int {
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortStableFunc(input.ArgumentTerms, compareArgumentTerms)
	compareCommandEntries := func(left, right commandEntryRecord) int {
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortStableFunc(input.CommandEntries, compareCommandEntries)
	compareActionEntries := func(left, right actionEntryRecord) int {
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortStableFunc(input.ActionEntries, compareActionEntries)
	compareDefaults := func(left, right defaultRecord) int {
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortStableFunc(input.Defaults, compareDefaults)
	compareProviders := func(left, right providerRecord) int {
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortStableFunc(input.Providers, compareProviders)
	compareRules := func(left, right ruleRecord) int {
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortStableFunc(input.Rules, compareRules)
	compareAdvisories := func(left, right advisoryRecord) int {
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortStableFunc(input.Advisories, compareAdvisories)
	compareSignalPolicies := func(left, right signalPolicyRecord) int {
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortStableFunc(input.SignalPolicies, compareSignalPolicies)
	compareDomainEntries := func(left, right domainEntryRecord) int {
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortStableFunc(input.DomainEntries, compareDomainEntries)
	compareEnvironmentInputs := func(left, right environmentInputRecord) int {
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortStableFunc(input.EnvironmentInputs, compareEnvironmentInputs)
	compareGrammarProfiles := func(left, right grammarProfileRecord) int {
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortStableFunc(input.GrammarProfiles, compareGrammarProfiles)
	compareSignalEndpoints := func(left, right signalEndpointRecord) int {
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortStableFunc(input.SignalEndpoints, compareSignalEndpoints)
	compareSignalCounters := func(left, right signalCounterRecord) int {
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortStableFunc(input.SignalCounters, compareSignalCounters)
	compareConditionPolicies := func(left, right conditionPolicyRecord) int {
		return cmp.Compare(left.position, right.position)
	}
	slices.SortStableFunc(input.ConditionPolicies, compareConditionPolicies)
	compareNoticeSuppressions := func(left, right noticeSuppressionRecord) int {
		return cmp.Compare(left.position, right.position)
	}
	slices.SortStableFunc(input.NoticeSuppressions, compareNoticeSuppressions)
	compareSignalPolicyScopes := func(left, right signalPolicyScope) int {
		return cmp.Compare(left.position, right.position)
	}
	slices.SortStableFunc(input.SignalPolicyScopes, compareSignalPolicyScopes)
	compareHelpGroups := func(left, right helpGroupRecord) int {
		return cmp.Compare(left.position, right.position)
	}
	slices.SortStableFunc(input.HelpGroups, compareHelpGroups)
	compareReplacements := func(left, right declarationReplacementRecord) int {
		return cmp.Compare(left.position, right.position)
	}
	slices.SortStableFunc(input.Replacements, compareReplacements)
}

func (m *model) destinationSubject(destination ValueID) string {
	if m == nil {
		return ""
	}
	if !destination.present() {
		return ""
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	grammar, available := m.effectiveGrammarLocked()
	if available {
		if subject, ok := m.base.flagSubject(grammar, destination); ok {
			return subject
		}
		for _, publication := range m.providers {
			if subject, ok := publication.declarations.flagSubject(grammar, destination); ok {
				return subject
			}
		}
	}
	if subject, ok := m.base.argumentSubject(destination); ok {
		return subject
	}
	for _, publication := range m.providers {
		if subject, ok := publication.declarations.argumentSubject(destination); ok {
			return subject
		}
	}
	return ""
}
