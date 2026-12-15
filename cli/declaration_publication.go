package cli

import (
	"cmp"
	"maps"
	"slices"
)

// records holds frozen typed declaration payloads shared by two distinct
// publication owners: staticRecords and declarationDelta.
type records struct {
	commands           []commandRecord
	destinations       []destinationRecord
	flags              []flagRecord
	flagSpellings      []flagSpellingRecord
	argumentForms      []argumentFormRecord
	argumentTerms      []argumentTermRecord
	commandEntries     []commandEntryRecord
	actionEntries      []actionEntryRecord
	defaults           []defaultRecord
	providers          []providerRecord
	rules              []ruleRecord
	advisories         []advisoryRecord
	signalPolicies     []signalPolicyRecord
	domainEntries      []domainEntryRecord
	valueDomains       []valueDomainRecord
	environmentInputs  []environmentInputRecord
	grammarProfiles    []grammarProfileRecord
	signalEndpoints    []signalEndpointRecord
	signalCounters     []signalCounterRecord
	conditionPolicies  []conditionPolicyRecord
	noticeSuppressions []noticeSuppressionRecord
	signalPolicyScopes []signalPolicyScope
	helpGroups         []helpGroupRecord
	replacements       []declarationReplacementRecord
}

type declarationDelta struct{ records }

// freezeDeclarationDelta snapshots only the supplied declaration records. The
// input carrier is reused to keep the canonical family list in one place; the
// resulting delta is not StaticRecords and builds no whole-model indexes.
func freezeDeclarationDelta(input declarationRecordInput) declarationDelta {
	frozen := freezeRecords(input)
	delta := declarationDelta{
		records: frozen,
	}
	return delta
}

func freezeRecords(input declarationRecordInput) records {
	commands := cloneCommandRecords(input.Commands)
	destinations := cloneDestinationRecords(input.Destinations)
	flags := cloneFlagRecords(input.Flags)
	argumentForms := cloneArgumentFormRecords(input.ArgumentForms)
	argumentTerms := cloneArgumentTermRecords(input.ArgumentTerms)
	commandEntries := cloneCommandEntryRecords(input.CommandEntries)
	actionEntries := cloneActionEntryRecords(input.ActionEntries)
	defaults := cloneDefaultRecords(input.Defaults)
	providers := cloneProviderRecords(input.Providers)
	rules := cloneRuleRecords(input.Rules)
	advisories := cloneAdvisoryRecords(input.Advisories)
	signalPolicies := cloneSignalPolicyRecords(input.SignalPolicies)
	domainEntries := cloneDomainEntryRecords(input.DomainEntries)
	valueDomains := cloneValueDomainRecords(input.ValueDomains)
	grammarProfiles := cloneGrammarProfileRecords(input.GrammarProfiles)
	conditionPolicies := cloneConditionPolicyRecords(input.ConditionPolicies)
	noticeSuppressions := cloneNoticeSuppressionRecords(input.NoticeSuppressions)
	helpGroups := cloneHelpGroupRecords(input.HelpGroups)
	result := records{
		commands:           commands,
		destinations:       destinations,
		flags:              flags,
		flagSpellings:      append([]flagSpellingRecord(nil), input.FlagSpellings...),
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
		valueDomains:       valueDomains,
		environmentInputs:  append([]environmentInputRecord(nil), input.EnvironmentInputs...),
		grammarProfiles:    grammarProfiles,
		signalEndpoints:    append([]signalEndpointRecord(nil), input.SignalEndpoints...),
		signalCounters:     append([]signalCounterRecord(nil), input.SignalCounters...),
		conditionPolicies:  conditionPolicies,
		noticeSuppressions: noticeSuppressions,
		signalPolicyScopes: append([]signalPolicyScope(nil), input.SignalPolicyScopes...),
		helpGroups:         helpGroups,
		replacements:       append([]declarationReplacementRecord(nil), input.Replacements...),
	}

	return result
}

func cloneValueDomainRecords(records []valueDomainRecord) []valueDomainRecord {
	result := make([]valueDomainRecord, len(records))
	for i, record := range records {
		result[i] = record.snapshot()
	}
	return result
}

func (d records) Commands() []commandRecord {
	return cloneCommandRecords(d.commands)
}

func (d records) Destinations() []destinationRecord {
	return cloneDestinationRecords(d.destinations)
}

func (d records) Flags() []flagRecord { return cloneFlagRecords(d.flags) }

func (d records) FlagSpellings() []flagSpellingRecord {
	return append([]flagSpellingRecord(nil), d.flagSpellings...)
}

func (d records) ArgumentForms() []argumentFormRecord {
	return cloneArgumentFormRecords(d.argumentForms)
}

func (d records) ArgumentTerms() []argumentTermRecord {
	return cloneArgumentTermRecords(d.argumentTerms)
}

func (d records) CommandEntries() []commandEntryRecord {
	return cloneCommandEntryRecords(d.commandEntries)
}

func (d records) ActionEntries() []actionEntryRecord {
	return cloneActionEntryRecords(d.actionEntries)
}

func (d records) Defaults() []defaultRecord {
	return cloneDefaultRecords(d.defaults)
}

func (d records) Providers() []providerRecord {
	return cloneProviderRecords(d.providers)
}

func (d records) Rules() []ruleRecord { return cloneRuleRecords(d.rules) }

func (d records) Advisories() []advisoryRecord {
	return cloneAdvisoryRecords(d.advisories)
}

func (d records) SignalPolicies() []signalPolicyRecord {
	return cloneSignalPolicyRecords(d.signalPolicies)
}

func (d records) DomainEntries() []domainEntryRecord {
	return cloneDomainEntryRecords(d.domainEntries)
}

func (d records) ValueDomains() []valueDomainRecord {
	return cloneValueDomainRecords(d.valueDomains)
}

func (d declarationDelta) ValueDomain(index int) (valueDomainRecord, bool) {
	if index < 0 || index >= len(d.valueDomains) {
		return valueDomainRecord{}, false
	}
	return d.valueDomains[index].snapshot(), true
}

func (d records) EnvironmentInputs() []environmentInputRecord {
	return append([]environmentInputRecord(nil), d.environmentInputs...)
}

// flagSubject reads one diagnostic label at the caller's locked grammar frontier.
func (d records) flagSubject(grammar effectiveGrammar, destination ValueID) (string, bool) {
	for _, flag := range d.flags {
		if flag.destination != destination {
			continue
		}
		if text, ok := grammar.firstSpellingLocked(flag.command, flag.meta.id); ok {
			return text, true
		}
	}
	return "", false
}

func (d records) argumentSubject(destination ValueID) (string, bool) {
	for _, term := range d.argumentTerms {
		if term.destination != destination {
			continue
		}
		if term.name == "" {
			continue
		}
		return "<" + term.name + ">", true
	}
	return "", false
}

func (d records) hasEarlySelector(id ValueID) bool {
	for i := range d.grammarProfiles {
		if d.grammarProfiles[i].selector == id {
			return true
		}
	}
	for i := range d.flags {
		flag := &d.flags[i]
		if flag.localeSelector && flag.destination == id {
			return true
		}
	}
	return false
}

func (d records) GrammarProfiles() []grammarProfileRecord {
	return cloneGrammarProfileRecords(d.grammarProfiles)
}

func (d records) SignalEndpoints() []signalEndpointRecord {
	return append([]signalEndpointRecord(nil), d.signalEndpoints...)
}

func (d records) SignalCounters() []signalCounterRecord {
	return append([]signalCounterRecord(nil), d.signalCounters...)
}

func (d records) ConditionPolicies() []conditionPolicyRecord {
	return cloneConditionPolicyRecords(d.conditionPolicies)
}

func (d records) NoticeSuppressions() []noticeSuppressionRecord {
	return cloneNoticeSuppressionRecords(d.noticeSuppressions)
}

func (d records) SignalPolicyScopes() []signalPolicyScope {
	return append([]signalPolicyScope(nil), d.signalPolicyScopes...)
}

func (d records) HelpGroups() []helpGroupRecord {
	return cloneHelpGroupRecords(d.helpGroups)
}

func (d records) Replacements() []declarationReplacementRecord {
	return append([]declarationReplacementRecord(nil), d.replacements...)
}

func (d declarationDelta) Empty() bool {
	return len(d.commands) == 0 && len(d.destinations) == 0 && len(d.flags) == 0 &&
		len(d.flagSpellings) == 0 && len(d.argumentForms) == 0 && len(d.argumentTerms) == 0 &&
		len(d.commandEntries) == 0 && len(d.actionEntries) == 0 && len(d.defaults) == 0 &&
		len(d.providers) == 0 && len(d.rules) == 0 && len(d.advisories) == 0 &&
		len(d.signalPolicies) == 0 && len(d.domainEntries) == 0 && len(d.valueDomains) == 0 &&
		len(d.environmentInputs) == 0 && len(d.grammarProfiles) == 0 && len(d.signalEndpoints) == 0 &&
		len(d.signalCounters) == 0 && len(d.conditionPolicies) == 0 && len(d.noticeSuppressions) == 0 &&
		len(d.signalPolicyScopes) == 0 && len(d.helpGroups) == 0 && len(d.replacements) == 0
}

func cloneDialectMap[K comparable](source map[K]dialect) map[K]dialect {
	cloned := make(map[K]dialect, len(source))
	for id, dialect := range source {
		cloned[id] = cloneDialect(dialect)
	}
	return cloned
}

// grammarDelta is the immutable grammar contribution carried by an accepted
// provider publication. Grammar objects are retained verbatim, including the
// executable TokenLanguage carriers.
type grammarDelta struct {
	dialects        map[CommandID]dialect
	profileDialects map[GrammarProfileID]dialect
	profileCommands map[GrammarProfileID]CommandID
	profileOrder    []GrammarProfileID
	commandEntries  []commandEntryGrammar
	actionCommands  []actionCommandGrammar
	actionFlags     []semanticActionFlagGrammar
	flags           []flagGrammar
	argumentForms   []argumentFormGrammar
}

func freezeGrammarDelta(input grammarInput) grammarDelta {
	dialects := cloneDialectMap(input.Dialects)
	profileDialects := cloneDialectMap(input.ProfileDialects)
	flags := cloneFlagGrammars(input.Flags)
	argumentForms := cloneArgumentFormGrammars(input.ArgumentForms)
	delta := grammarDelta{
		dialects:        dialects,
		profileDialects: profileDialects,
		profileCommands: make(map[GrammarProfileID]CommandID, len(input.ProfileCommands)),
		profileOrder:    append([]GrammarProfileID(nil), input.ProfileOrder...),
		commandEntries:  append([]commandEntryGrammar(nil), input.CommandEntries...),
		actionCommands:  append([]actionCommandGrammar(nil), input.ActionCommands...),
		actionFlags:     append([]semanticActionFlagGrammar(nil), input.ActionFlags...),
		flags:           flags,
		argumentForms:   argumentForms,
	}
	maps.Copy(delta.profileCommands, input.ProfileCommands)
	return delta
}

func (d grammarDelta) Input() grammarInput {
	dialects := cloneDialectMap(d.dialects)
	profileDialects := cloneDialectMap(d.profileDialects)
	input := grammarInput{
		Dialects:        dialects,
		ProfileDialects: profileDialects,
		ProfileCommands: make(map[GrammarProfileID]CommandID, len(d.profileCommands)),
		ProfileOrder:    append([]GrammarProfileID(nil), d.profileOrder...),
		CommandEntries:  append([]commandEntryGrammar(nil), d.commandEntries...),
		ActionCommands:  append([]actionCommandGrammar(nil), d.actionCommands...),
		ActionFlags:     append([]semanticActionFlagGrammar(nil), d.actionFlags...),
		Flags:           append([]flagGrammar(nil), d.flags...),
		ArgumentForms:   append([]argumentFormGrammar(nil), d.argumentForms...),
	}
	maps.Copy(input.ProfileCommands, d.profileCommands)
	return input
}

func (d grammarDelta) Dialect(command CommandID) (dialect, bool) {
	dialect, ok := d.dialects[command]
	return cloneDialect(dialect), ok
}

func (d grammarDelta) ProfileDialect(profile GrammarProfileID) (dialect, bool) {
	dialect, ok := d.profileDialects[profile]
	return cloneDialect(dialect), ok
}

func (d grammarDelta) Profiles(command CommandID) []GrammarProfileID {
	var result []GrammarProfileID
	for _, profile := range d.profileOrder {
		if d.profileCommands[profile] == command {
			result = append(result, profile)
		}
	}
	return result
}

func (d grammarDelta) CommandEntries(parent CommandID) []commandEntryGrammar {
	var result []commandEntryGrammar
	for _, entry := range d.commandEntries {
		if entry.parent == parent {
			result = append(result, entry)
		}
	}
	return result
}

func (d grammarDelta) ActionCommands(parent CommandID) []actionCommandGrammar {
	var result []actionCommandGrammar
	for _, action := range d.actionCommands {
		if action.parent == parent {
			result = append(result, action)
		}
	}
	return result
}

func (d grammarDelta) ActionFlags(command CommandID) []semanticActionFlagGrammar {
	var result []semanticActionFlagGrammar
	for _, action := range d.actionFlags {
		if action.parent == command {
			result = append(result, action)
		}
	}
	return result
}

func (d grammarDelta) Flags(command CommandID) []flagGrammar {
	var result []flagGrammar
	for _, flag := range d.flags {
		if flag.command == command {
			result = append(result, flag)
		}
	}
	return result
}

func (d grammarDelta) ArgumentForms(command CommandID) []argumentFormGrammar {
	var result []argumentFormGrammar
	for _, form := range d.argumentForms {
		if form.command == command {
			result = append(result, form)
		}
	}
	return result
}

func (d grammarDelta) Empty() bool {
	return len(d.dialects) == 0 && len(d.profileDialects) == 0 && len(d.profileOrder) == 0 &&
		len(d.commandEntries) == 0 && len(d.actionCommands) == 0 && len(d.actionFlags) == 0 &&
		len(d.flags) == 0 && len(d.argumentForms) == 0
}

// providerPublication is one immutable accepted provider settlement wave. The
// declaration and grammar deltas, provider-owned localization, and provider
// batch ownership are committed as one operation-local fact.
type providerPublication struct {
	declarations        declarationDelta
	grammar             grammarDelta
	commandLocalization map[CommandID]localizationSnapshot
	entryLocalization   map[CommandEntryID]localizationSnapshot
	providerEntries     map[CommandProviderID][]CommandEntryID
}

func freezeProviderPublication(declarations declarationDelta, grammar grammarDelta, commandLocalization map[CommandID]localizationSnapshot, entryLocalization map[CommandEntryID]localizationSnapshot, providerEntries map[CommandProviderID][]CommandEntryID) providerPublication {
	publication := providerPublication{
		declarations:        declarations,
		grammar:             grammar,
		commandLocalization: make(map[CommandID]localizationSnapshot, len(commandLocalization)),
		entryLocalization:   make(map[CommandEntryID]localizationSnapshot, len(entryLocalization)),
		providerEntries:     make(map[CommandProviderID][]CommandEntryID, len(providerEntries)),
	}
	maps.Copy(publication.commandLocalization, commandLocalization)
	maps.Copy(publication.entryLocalization, entryLocalization)
	for provider, owned := range providerEntries {
		publication.providerEntries[provider] = append([]CommandEntryID(nil), owned...)
	}
	return publication
}

// dynamicDomainPublication binds one validated frozen evaluation to local
// accepted entry identities. Prepared indexes replay that admission without
// invoking application code or deriving another effective definition.
type dynamicDomainPublication struct {
	domain    int
	entries   []domainEntryRecord
	receipt   *domainPreparation
	effective map[ValueID]destinationDefinition
	prepared  *preparedDomain
}

func freezeDynamicDomainPublication(domain int, receipt *domainPreparation, evaluation domainEvaluation, effective map[ValueID]destinationDefinition, entries []domainEntryRecord) dynamicDomainPublication {
	if domain < 0 {
		panic("semantic: invalid dynamic-domain publication")
	}
	if receipt == nil {
		panic("semantic: invalid dynamic-domain publication")
	}
	if evaluation.status != dynamicDomainOutcomeReady {
		panic("semantic: invalid dynamic-domain publication")
	}
	if !evaluation.language.Valid() {
		panic("semantic: invalid dynamic-domain publication")
	}
	if evaluation.language.DynamicDomain() {
		panic("semantic: invalid dynamic-domain publication")
	}
	result := dynamicDomainPublication{
		domain:    domain,
		entries:   append([]domainEntryRecord(nil), entries...),
		receipt:   receipt,
		effective: effective,
	}

	return result
}

// materializedValueDomainDefinition derives one effective destination
// definition from an accepted dynamic-domain language. It is deliberately pure:
// callers may discard and rebuild the result without changing semantic truth.
func materializedValueDomainDefinition(definition destinationDefinition, kind ValueDomainUseKind, language valueLanguage) (destinationDefinition, bool) {
	if !language.Valid() {
		return destinationDefinition{}, false
	}
	if language.DynamicDomain() {
		return destinationDefinition{}, false
	}
	switch definition.Kind() {
	case destinationKindScalar:
		if kind != ValueDomainUseDestination {
			return destinationDefinition{}, false
		}
		return definition.rebindLanguage(language), true
	case destinationKindSequence:
		if kind != ValueDomainUseSequenceElement {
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
		switch kind {
		case ValueDomainUseMapKey:
			key = language
		case ValueDomainUseMapValue:
			value = language
		default:
			return destinationDefinition{}, false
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

func snapshotPublicationInput(input declarationRecordInput) declarationRecordInput {
	commands := cloneCommandRecords(input.Commands)
	destinations := cloneDestinationRecords(input.Destinations)
	flags := cloneFlagRecords(input.Flags)
	argumentForms := cloneArgumentFormRecords(input.ArgumentForms)
	argumentTerms := cloneArgumentTermRecords(input.ArgumentTerms)
	commandEntries := cloneCommandEntryRecords(input.CommandEntries)
	actionEntries := cloneActionEntryRecords(input.ActionEntries)
	defaults := cloneDefaultRecords(input.Defaults)
	providers := cloneProviderRecords(input.Providers)
	rules := cloneRuleRecords(input.Rules)
	advisories := cloneAdvisoryRecords(input.Advisories)
	signalPolicies := cloneSignalPolicyRecords(input.SignalPolicies)
	domainEntries := cloneDomainEntryRecords(input.DomainEntries)
	grammarProfiles := cloneGrammarProfileRecords(input.GrammarProfiles)
	conditionPolicies := cloneConditionPolicyRecords(input.ConditionPolicies)
	noticeSuppressions := cloneNoticeSuppressionRecords(input.NoticeSuppressions)
	helpGroups := cloneHelpGroupRecords(input.HelpGroups)
	result := declarationRecordInput{
		IntrinsicActions:   input.IntrinsicActions,
		Commands:           commands,
		Destinations:       destinations,
		Flags:              flags,
		FlagSpellings:      append([]flagSpellingRecord(nil), input.FlagSpellings...),
		ArgumentForms:      argumentForms,
		ArgumentTerms:      argumentTerms,
		CommandEntries:     commandEntries,
		ActionEntries:      actionEntries,
		Defaults:           defaults,
		Providers:          providers,
		Rules:              rules,
		Advisories:         advisories,
		SignalPolicies:     signalPolicies,
		DomainEntries:      domainEntries,
		EnvironmentInputs:  append([]environmentInputRecord(nil), input.EnvironmentInputs...),
		GrammarProfiles:    grammarProfiles,
		SignalEndpoints:    append([]signalEndpointRecord(nil), input.SignalEndpoints...),
		SignalCounters:     append([]signalCounterRecord(nil), input.SignalCounters...),
		ConditionPolicies:  conditionPolicies,
		NoticeSuppressions: noticeSuppressions,
		SignalPolicyScopes: append([]signalPolicyScope(nil), input.SignalPolicyScopes...),
		HelpGroups:         helpGroups,
		Replacements:       append([]declarationReplacementRecord(nil), input.Replacements...),
	}
	result.ValueDomains = cloneValueDomainRecords(input.ValueDomains)
	return result
}

func publicationCounts(input declarationRecordInput) publicationRecordCounts {
	result := publicationRecordCounts{
		commands:           len(input.Commands),
		destinations:       len(input.Destinations),
		flags:              len(input.Flags),
		flagSpellings:      len(input.FlagSpellings),
		argumentForms:      len(input.ArgumentForms),
		argumentTerms:      len(input.ArgumentTerms),
		commandEntries:     len(input.CommandEntries),
		actionEntries:      len(input.ActionEntries),
		defaults:           len(input.Defaults),
		providers:          len(input.Providers),
		rules:              len(input.Rules),
		advisories:         len(input.Advisories),
		signalPolicies:     len(input.SignalPolicies),
		domainEntries:      len(input.DomainEntries),
		valueDomains:       len(input.ValueDomains),
		environmentInputs:  len(input.EnvironmentInputs),
		grammarProfiles:    len(input.GrammarProfiles),
		signalEndpoints:    len(input.SignalEndpoints),
		signalCounters:     len(input.SignalCounters),
		conditionPolicies:  len(input.ConditionPolicies),
		noticeSuppressions: len(input.NoticeSuppressions),
		signalPolicyScopes: len(input.SignalPolicyScopes),
		helpGroups:         len(input.HelpGroups),
		replacements:       len(input.Replacements),
	}

	return result
}

func publicationGrammarBaseCounts(grammar grammarModel) publicationGrammarCounts {
	result := publicationGrammarCounts{
		commandEntries: len(grammar.commandEntries),
		actionCommands: len(grammar.actionCommands),
		actionFlags:    len(grammar.actionFlags),
		flags:          len(grammar.flags),
		argumentForms:  len(grammar.argumentForms),
	}

	return result
}

func publicationTail[T any](values []T, offset int) []T {
	if offset < 0 || offset > len(values) {
		panic("application: invalid publication boundary")
	}
	return values[offset:]
}

func (c *declarationCandidate) declarationDelta() declarationDelta {
	base := c.base
	commands := publicationTail(c.input.Commands, base.commands)
	destinations := publicationTail(c.input.Destinations, base.destinations)
	flags := publicationTail(c.input.Flags, base.flags)
	flagSpellings := publicationTail(c.input.FlagSpellings, base.flagSpellings)
	argumentForms := publicationTail(c.input.ArgumentForms, base.argumentForms)
	argumentTerms := publicationTail(c.input.ArgumentTerms, base.argumentTerms)
	commandEntries := publicationTail(c.input.CommandEntries, base.commandEntries)
	actionEntries := publicationTail(c.input.ActionEntries, base.actionEntries)
	defaults := publicationTail(c.input.Defaults, base.defaults)
	providers := publicationTail(c.input.Providers, base.providers)
	rules := publicationTail(c.input.Rules, base.rules)
	advisories := publicationTail(c.input.Advisories, base.advisories)
	signalPolicies := publicationTail(c.input.SignalPolicies, base.signalPolicies)
	domainEntries := publicationTail(c.input.DomainEntries, base.domainEntries)
	valueDomains := publicationTail(c.input.ValueDomains, base.valueDomains)
	environmentInputs := publicationTail(c.input.EnvironmentInputs, base.environmentInputs)
	grammarProfiles := publicationTail(c.input.GrammarProfiles, base.grammarProfiles)
	signalEndpoints := publicationTail(c.input.SignalEndpoints, base.signalEndpoints)
	signalCounters := publicationTail(c.input.SignalCounters, base.signalCounters)
	conditionPolicies := publicationTail(c.input.ConditionPolicies, base.conditionPolicies)
	noticeSuppressions := publicationTail(c.input.NoticeSuppressions, base.noticeSuppressions)
	signalPolicyScopes := publicationTail(c.input.SignalPolicyScopes, base.signalPolicyScopes)
	helpGroups := publicationTail(c.input.HelpGroups, base.helpGroups)
	replacements := publicationTail(c.input.Replacements, base.replacements)
	input2 := declarationRecordInput{
		Commands:           commands,
		Destinations:       destinations,
		Flags:              flags,
		FlagSpellings:      flagSpellings,
		ArgumentForms:      argumentForms,
		ArgumentTerms:      argumentTerms,
		CommandEntries:     commandEntries,
		ActionEntries:      actionEntries,
		Defaults:           defaults,
		Providers:          providers,
		Rules:              rules,
		Advisories:         advisories,
		SignalPolicies:     signalPolicies,
		DomainEntries:      domainEntries,
		ValueDomains:       valueDomains,
		EnvironmentInputs:  environmentInputs,
		GrammarProfiles:    grammarProfiles,
		SignalEndpoints:    signalEndpoints,
		SignalCounters:     signalCounters,
		ConditionPolicies:  conditionPolicies,
		NoticeSuppressions: noticeSuppressions,
		SignalPolicyScopes: signalPolicyScopes,
		HelpGroups:         helpGroups,
		Replacements:       replacements,
	}
	return freezeDeclarationDelta(input2)
}

func (c *declarationCandidate) grammarDelta(grammar grammarModel) grammarDelta {
	base := c.baseGrammar
	commandEntries := publicationTail(grammar.commandEntries, base.commandEntries)
	actionCommands := publicationTail(grammar.actionCommands, base.actionCommands)
	actionFlags := publicationTail(grammar.actionFlags, base.actionFlags)
	flags := publicationTail(grammar.flags, base.flags)
	argumentForms := publicationTail(grammar.argumentForms, base.argumentForms)
	input := grammarInput{
		Dialects:        make(map[CommandID]dialect),
		ProfileDialects: make(map[GrammarProfileID]dialect),
		ProfileCommands: make(map[GrammarProfileID]CommandID),
		CommandEntries:  commandEntries,
		ActionCommands:  actionCommands,
		ActionFlags:     actionFlags,
		Flags:           flags,
		ArgumentForms:   argumentForms,
	}
	// Grammar mutation can target declarations that predate this publication.
	// Emit every command/profile dialect whose effective value differs from the
	// publication baseline, not only dialects belonging to newly declared rows.
	for _, command := range c.input.Commands {
		dialect, ok := grammar.Dialect(command.meta.id)
		if !ok {
			continue
		}
		baseDialect, baseOK := c.baseGrammarModel.Dialect(command.meta.id)
		if !baseOK || !baseDialect.Equal(dialect) {
			input.Dialects[command.meta.id] = dialect
		}
	}
	for _, profile := range c.input.GrammarProfiles {
		dialect, ok := grammar.ProfileDialect(profile.meta.id)
		if !ok {
			continue
		}
		baseDialect, baseOK := c.baseGrammarModel.ProfileDialect(profile.meta.id)
		if !baseOK || !baseDialect.Equal(dialect) {
			input.ProfileDialects[profile.meta.id] = dialect
			input.ProfileCommands[profile.meta.id] = profile.command
			input.ProfileOrder = append(input.ProfileOrder, profile.meta.id)
		}
	}
	return freezeGrammarDelta(input)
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
