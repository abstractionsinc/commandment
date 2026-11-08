package cli

// HelpGroupOrder selects the deterministic order used for entries within a help group.
type HelpGroupOrder uint8

const (
	// HelpGroupOrderDeclaration keeps help-group entries in declaration order.
	HelpGroupOrderDeclaration HelpGroupOrder = iota

	// HelpGroupOrderName orders help-group entries by name.
	HelpGroupOrderName
)

type helpGroupDeclaration struct {
	session *declarationSession
	group   helpGroupRef
}

func (declaration helpGroupDeclaration) OrderByName() helpGroupDeclaration {
	if declaration.session == nil || !declaration.group.valid() {
		panicBuilderMisuse()
	}
	declaration.session.use(func(draft *declarationDraft, _ commandRef) {
		record, ok := draft.helpGroups.resolve(draft, declaration.group)
		if !ok {
			panic("cli: issued help-group draft cannot resolve")
		}
		record.order = HelpGroupOrderName
	})
	return declaration
}

func stageHelpGroup(session *declarationSession, profile grammarProfileCaseRef, current helpGroupRef, family helpGroupFamily, title string, callbackPresent bool) (helpGroupRef, bool) {
	if session == nil {
		panicBuilderMisuse()
	}

	var ref helpGroupRef
	valid := false
	session.use(func(draft *declarationDraft, command commandRef) {
		valid = callbackPresent && family.Valid() && title != "" && !current.valid()
		record := helpGroupDraft{
			position: draft.nextPosition(),
			command:  command,
			profile:  profile,
			family:   family,
			title:    title,
			order:    HelpGroupOrderDeclaration,
			valid:    valid,
		}
		ref = draft.helpGroups.append(draft, record)
		if !valid {
			draft.reject(record.position, errInvalidAuthoringTransaction)
		}
	})
	return ref, valid
}

func declareSubcommandHelpGroup[C any](subcommands *Subcommands[C], title string, declare func(*Subcommands[C])) helpGroupDeclaration {
	if subcommands == nil || subcommands.session == nil {
		panicBuilderMisuse()
	}
	group, valid := stageHelpGroup(subcommands.session, subcommands.profile, subcommands.helpGroup, helpGroupFamilyCommand, title, declare != nil)
	if valid && declare != nil {
		grouped := *subcommands
		grouped.helpGroup = group
		declare(&grouped)
	}
	declaration := helpGroupDeclaration{
		session: subcommands.session,
		group:   group,
	}
	return declaration
}

func declareFlagHelpGroup[C any](flags *Flags[C], title string, declare func(*Flags[C])) helpGroupDeclaration {
	if flags == nil || flags.session == nil {
		panicBuilderMisuse()
	}
	group, valid := stageHelpGroup(flags.session, flags.profile, flags.helpGroup, helpGroupFamilyFlag, title, declare != nil)
	if valid && declare != nil {
		grouped := *flags
		grouped.helpGroup = group
		declare(&grouped)
	}
	declaration := helpGroupDeclaration{
		session: flags.session,
		group:   group,
	}
	return declaration
}

type helpGroupAcceptanceKey struct {
	command CommandID
	profile GrammarProfileID
	family  helpGroupFamily
	title   string
}

type helpGroupAcceptanceState struct {
	order    HelpGroupOrder
	position declarationPosition
	entries  []helpCommandGroupEntry
	flags    []FlagID
}

func publishHelpGroups(draft *declarationCandidate, order []helpGroupAcceptanceKey, groups map[helpGroupAcceptanceKey]*helpGroupAcceptanceState) {
	for _, key := range order {
		group := groups[key]
		if group == nil {
			panic("cli: accepted help group is unavailable")
		}
		record := helpGroupRecord{
			command:  key.command,
			profile:  key.profile,
			title:    key.title,
			order:    group.order,
			position: group.position,
		}
		switch key.family {
		case helpGroupFamilyCommand:
			mustCommand(key.command)
			record.payload = commandHelpGroupPayload{
				entries: append([]helpCommandGroupEntry(nil), group.entries...),
			}
		case helpGroupFamilyFlag:
			mustCommand(key.command)
			record.payload = flagHelpGroupPayload{
				flags: append([]FlagID(nil), group.flags...),
			}
		default:
			panic("cli: accepted help group has invalid family")
		}
		draft.HelpGroup(record)
	}
}

func stageStaticHelpGroups(draft *declarationCandidate, input declarationPlan, source *declarationDraft, state *staticAcceptanceState) error {
	groups := make(map[helpGroupAcceptanceKey]*helpGroupAcceptanceState)
	groupOrder := make([]helpGroupAcceptanceKey, 0)
	for index := range len(input.records) {
		record := input.records[index]
		if record.kind != declarationRecordHelpGroup {
			continue
		}
		if !source.helpGroups.entries[record.familyIndex].value.valid {
			panic("cli: validated help group is invalid")
		}
		command := state.mustCommand(record.commandIndex)
		profileID := GrammarProfileID(0)
		if record.profileIndex >= 0 {
			profileID = state.mustProfile(record.profileIndex).ID()
		}
		key := helpGroupAcceptanceKey{
			command: command.ID(),
			profile: profileID,
			family:  source.helpGroups.entries[record.familyIndex].value.family,
			title:   source.helpGroups.entries[record.familyIndex].value.title,
		}
		state.slots[index].helpGroupKey = key
		state.slots[index].helpGroupSet = true
		if existing := groups[key]; existing != nil {
			if existing.order != source.helpGroups.entries[record.familyIndex].value.order {
				return errStaticDeclarationRejected
			}
			continue
		}
		groups[key] = &helpGroupAcceptanceState{
			order:    source.helpGroups.entries[record.familyIndex].value.order,
			position: input.positionFor(index),
		}
		groupOrder = append(groupOrder, key)
	}

	for index := range len(input.records) {
		record := input.records[index]
		if err := stageStaticCommandHelpGroupMembership(index, record, input, state, groups); err != nil {
			return err
		}
		if err := stageStaticFlagHelpGroupMembership(index, record, input, state, groups); err != nil {
			return err
		}
	}

	publishHelpGroups(draft, groupOrder, groups)
	return nil
}

func stageStaticCommandHelpGroupMembership(index int, record declarationPlanRecord, input declarationPlan, state *staticAcceptanceState, groups map[helpGroupAcceptanceKey]*helpGroupAcceptanceState) error {
	if record.commandHelpGroupIndex < 0 {
		return nil
	}
	groupIndex := record.commandHelpGroupIndex
	if groupIndex >= len(input.records) || !state.slots[groupIndex].helpGroupSet {
		panic("cli: command help-group coordinate is unavailable")
	}
	key := state.slots[groupIndex].helpGroupKey
	group := groups[key]
	if group == nil || key.family != helpGroupFamilyCommand {
		panic("cli: command help-group coordinate has invalid family")
	}
	switch record.kind {
	case declarationRecordCommand:
		entries := state.slots[index].commandEntries
		if len(entries) == 0 {
			panic("cli: accepted command has no help entry identity")
		}
		for _, entry := range entries {
			if !entry.ID().present() {
				panic("cli: accepted command help entry identity is unavailable")
			}
			group.entries = append(group.entries, acceptHelpCommandEntry(entry.ID()))
		}
	case declarationRecordProvider:
		provider := state.slots[index].provider
		if !provider.ID().present() {
			panic("cli: accepted provider identity is unavailable")
		}
		group.entries = append(group.entries, acceptHelpProviderEntry(provider.ID()))
	case declarationRecordHelpGroup:
	default:
		panic("cli: declaration cannot belong to a command help group")
	}
	return nil
}

func stageStaticFlagHelpGroupMembership(index int, record declarationPlanRecord, input declarationPlan, state *staticAcceptanceState, groups map[helpGroupAcceptanceKey]*helpGroupAcceptanceState) error {
	if record.flagHelpGroupIndex < 0 {
		return nil
	}
	groupIndex := record.flagHelpGroupIndex
	if groupIndex >= len(input.records) || !state.slots[groupIndex].helpGroupSet {
		panic("cli: flag help-group coordinate is unavailable")
	}
	key := state.slots[groupIndex].helpGroupKey
	group := groups[key]
	if group == nil || key.family != helpGroupFamilyFlag {
		panic("cli: flag help-group coordinate has invalid family")
	}
	switch record.kind {
	case declarationRecordFlag:
		flag := state.slots[index].flag
		if !flag.ID().present() {
			panic("cli: accepted flag identity is unavailable")
		}
		group.flags = append(group.flags, flag.ID())
	case declarationRecordFlagSpelling, declarationRecordFlagSpellingDirective, declarationRecordHelpGroup:
	default:
		panic("cli: declaration cannot belong to a flag help group")
	}
	return nil
}

type helpGroupFamily uint8

const (
	helpGroupFamilyUnknown helpGroupFamily = iota
	helpGroupFamilyCommand
	helpGroupFamilyFlag
)

func (family helpGroupFamily) Valid() bool {
	return family == helpGroupFamilyCommand || family == helpGroupFamilyFlag
}

func (order HelpGroupOrder) valid() bool {
	return order == HelpGroupOrderDeclaration || order == HelpGroupOrderName
}

type (
	helpCommandGroupIdentity  interface{ isHelpCommandGroupIdentity() }
	helpCommandEntryIdentity  struct{ id CommandEntryID }
	helpProviderEntryIdentity struct{ id CommandProviderID }
)

func (helpCommandEntryIdentity) isHelpCommandGroupIdentity()  {}
func (helpProviderEntryIdentity) isHelpCommandGroupIdentity() {}

type helpCommandGroupEntry struct{ identity helpCommandGroupIdentity }

func acceptHelpCommandEntry(entry CommandEntryID) helpCommandGroupEntry {
	if !entry.present() {
		panic("semantic: invalid help command-entry identity")
	}
	result := helpCommandGroupEntry{
		identity: helpCommandEntryIdentity{
			id: entry,
		},
	}
	return result
}

func acceptHelpProviderEntry(provider CommandProviderID) helpCommandGroupEntry {
	if !provider.present() {
		panic("semantic: invalid help provider identity")
	}
	result := helpCommandGroupEntry{
		identity: helpProviderEntryIdentity{
			id: provider,
		},
	}
	return result
}

func (entry helpCommandGroupEntry) Kind() HelpCommandGroupEntryKind {
	switch entry.identity.(type) {
	case helpCommandEntryIdentity:
		return HelpCommandGroupEntryCommandEntry
	case helpProviderEntryIdentity:
		return HelpCommandGroupEntryCommandProvider
	default:
		return HelpCommandGroupEntryUnknown
	}
}

func (entry helpCommandGroupEntry) CommandEntry() CommandEntryID {
	value, ok := entry.identity.(helpCommandEntryIdentity)
	if ok {
		return value.id
	}
	return 0
}

func (entry helpCommandGroupEntry) Provider() CommandProviderID {
	value, ok := entry.identity.(helpProviderEntryIdentity)
	if ok {
		return value.id
	}
	return 0
}

func (entry helpCommandGroupEntry) Valid() bool {
	switch value := entry.identity.(type) {
	case helpCommandEntryIdentity:
		return value.id.present()
	case helpProviderEntryIdentity:
		return value.id.present()
	default:
		return false
	}
}

// A published Help group has exactly one membership language. The authoring
// accumulation state remains separate until group publication.
type (
	helpGroupPayload        interface{ isHelpGroupPayload() }
	commandHelpGroupPayload struct{ entries []helpCommandGroupEntry }
	flagHelpGroupPayload    struct{ flags []FlagID }
)

func (commandHelpGroupPayload) isHelpGroupPayload() {}
func (flagHelpGroupPayload) isHelpGroupPayload()    {}

type helpGroupRecord struct {
	command  CommandID
	profile  GrammarProfileID
	title    string
	order    HelpGroupOrder
	payload  helpGroupPayload
	position declarationPosition
}

func (record helpGroupRecord) Family() helpGroupFamily {
	switch record.payload.(type) {
	case commandHelpGroupPayload:
		return helpGroupFamilyCommand
	case flagHelpGroupPayload:
		return helpGroupFamilyFlag
	default:
		return helpGroupFamilyUnknown
	}
}

func (record helpGroupRecord) Valid() bool {
	if !record.command.present() || !record.Family().Valid() || !record.order.valid() || record.title == "" {
		return false
	}
	switch payload := record.payload.(type) {
	case commandHelpGroupPayload:
		for _, entry := range payload.entries {
			if !entry.Valid() {
				return false
			}
		}
	case flagHelpGroupPayload:
		for _, flag := range payload.flags {
			if !flag.present() {
				return false
			}
		}
	default:
		return false
	}
	return true
}

func (record helpGroupRecord) CommandEntries() []helpCommandGroupEntry {
	payload, ok := record.payload.(commandHelpGroupPayload)
	if !ok {
		return nil
	}
	return append([]helpCommandGroupEntry(nil), payload.entries...)
}

func (record helpGroupRecord) Flags() []FlagID {
	payload, ok := record.payload.(flagHelpGroupPayload)
	if !ok {
		return nil
	}
	return append([]FlagID(nil), payload.flags...)
}
