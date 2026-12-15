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

func (d helpGroupDeclaration) OrderByName() helpGroupDeclaration {
	if d.session == nil || !d.group.valid() {
		panicBuilderMisuse()
	}
	d.session.use(func(draft *declarationDraft, _ commandRef) {
		record, ok := draft.helpGroups.resolve(draft, d.group)
		if !ok {
			panic("cli: issued help-group draft cannot resolve")
		}
		record.order = HelpGroupOrderName
	})
	return d
}

func stageHelpGroup(session *declarationSession, profile grammarProfileCaseRef, current helpGroupRef, family helpGroupFamily, title string, callbackPresent bool) (helpGroupRef, bool) {
	if session == nil {
		panicBuilderMisuse()
	}

	var ref helpGroupRef
	var valid bool
	session.use(func(draft *declarationDraft, command commandRef) {
		valid = callbackPresent && family.Valid() && title != "" && !current.valid()
		position := draft.nextPosition()
		record := helpGroupDraft{
			position: position,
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
	if valid {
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
	if valid {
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

func (s *staticAcceptance) stageHelpGroups() error {
	groups := make(map[helpGroupAcceptanceKey]*helpGroupAcceptanceState)
	var groupOrder []helpGroupAcceptanceKey
	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		if record.kind != declarationRecordHelpGroup {
			continue
		}
		if !s.plan.draft.helpGroups.entries[record.familyIndex].value.valid {
			panic("cli: validated help group is invalid")
		}
		command := s.mustCommand(record.commandIndex)
		var profileID GrammarProfileID
		if record.profileIndex >= 0 {
			profile := s.mustProfile(record.profileIndex)
			profileID = profile.id
		}
		key := helpGroupAcceptanceKey{
			command: command.id,
			profile: profileID,
			family:  s.plan.draft.helpGroups.entries[record.familyIndex].value.family,
			title:   s.plan.draft.helpGroups.entries[record.familyIndex].value.title,
		}
		s.slots[index].helpGroupKey = key
		s.slots[index].helpGroupSet = true
		if existing := groups[key]; existing != nil {
			if existing.order != s.plan.draft.helpGroups.entries[record.familyIndex].value.order {
				return errStaticDeclarationRejected
			}
			continue
		}
		position := s.plan.positionFor(index)
		groups[key] = &helpGroupAcceptanceState{
			order:    s.plan.draft.helpGroups.entries[record.familyIndex].value.order,
			position: position,
		}
		groupOrder = append(groupOrder, key)
	}

	for index := range len(s.plan.records) {
		s.commandHelp(index, groups)
		s.flagHelp(index, groups)
	}

	publishHelpGroups(s.candidate, groupOrder, groups)
	return nil
}

func (s *staticAcceptance) commandHelp(index int, groups map[helpGroupAcceptanceKey]*helpGroupAcceptanceState) {
	record := s.plan.records[index]
	if record.commandHelpGroupIndex < 0 {
		return
	}
	groupIndex := record.commandHelpGroupIndex
	if groupIndex >= len(s.plan.records) || !s.slots[groupIndex].helpGroupSet {
		panic("cli: command help-group coordinate is unavailable")
	}
	key := s.slots[groupIndex].helpGroupKey
	group := groups[key]
	if group == nil || key.family != helpGroupFamilyCommand {
		panic("cli: command help-group coordinate has invalid family")
	}
	switch record.kind {
	case declarationRecordCommand:
		entries := s.slots[index].commandEntries
		if len(entries) == 0 {
			panic("cli: accepted command has no help entry identity")
		}
		for _, entry := range entries {
			id := entry.id
			if !id.present() {
				panic("cli: accepted command help entry identity is unavailable")
			}
			member := acceptHelpCommandEntry(id)
			group.entries = append(group.entries, member)
		}
	case declarationRecordProvider:
		provider := s.slots[index].provider
		id := provider.id
		if !id.present() {
			panic("cli: accepted provider identity is unavailable")
		}
		member := acceptHelpProviderEntry(id)
		group.entries = append(group.entries, member)
	case declarationRecordHelpGroup:
	default:
		panic("cli: declaration cannot belong to a command help group")
	}
}

func (s *staticAcceptance) flagHelp(index int, groups map[helpGroupAcceptanceKey]*helpGroupAcceptanceState) {
	record := s.plan.records[index]
	if record.flagHelpGroupIndex < 0 {
		return
	}
	groupIndex := record.flagHelpGroupIndex
	if groupIndex >= len(s.plan.records) || !s.slots[groupIndex].helpGroupSet {
		panic("cli: flag help-group coordinate is unavailable")
	}
	key := s.slots[groupIndex].helpGroupKey
	group := groups[key]
	if group == nil || key.family != helpGroupFamilyFlag {
		panic("cli: flag help-group coordinate has invalid family")
	}
	switch record.kind {
	case declarationRecordFlag:
		flag := s.slots[index].flag
		flagID := flag.id
		if !flagID.present() {
			panic("cli: accepted flag identity is unavailable")
		}
		group.flags = append(group.flags, flagID)
	case declarationRecordFlagSpelling, declarationRecordFlagSpellingDirective, declarationRecordHelpGroup:
	default:
		panic("cli: declaration cannot belong to a flag help group")
	}
}

type helpGroupFamily uint8

const (
	helpGroupFamilyUnknown helpGroupFamily = iota
	helpGroupFamilyCommand
	helpGroupFamilyFlag
)

func (f helpGroupFamily) Valid() bool {
	return f == helpGroupFamilyCommand || f == helpGroupFamilyFlag
}

func (o HelpGroupOrder) valid() bool {
	return o == HelpGroupOrderDeclaration || o == HelpGroupOrderName
}

// A help command-group member identifies one accepted command spelling or
// one provider slot. The other identity must be absent.
type helpCommandGroupEntry struct {
	kind     HelpCommandGroupEntryKind
	command  CommandEntryID
	provider CommandProviderID
}

func acceptHelpCommandEntry(entry CommandEntryID) helpCommandGroupEntry {
	if !entry.present() {
		panic("semantic: invalid help command-entry identity")
	}
	groupEntry := helpCommandGroupEntry{
		kind:    HelpCommandGroupEntryCommandEntry,
		command: entry,
	}
	return groupEntry
}

func acceptHelpProviderEntry(provider CommandProviderID) helpCommandGroupEntry {
	if !provider.present() {
		panic("semantic: invalid help provider identity")
	}
	groupEntry := helpCommandGroupEntry{
		kind:     HelpCommandGroupEntryCommandProvider,
		provider: provider,
	}
	return groupEntry
}

func (e helpCommandGroupEntry) CommandEntry() CommandEntryID {
	if e.kind == HelpCommandGroupEntryCommandEntry {
		return e.command
	}
	return 0
}

func (e helpCommandGroupEntry) Provider() CommandProviderID {
	if e.kind == HelpCommandGroupEntryCommandProvider {
		return e.provider
	}
	return 0
}

func (e helpCommandGroupEntry) Valid() bool {
	switch e.kind {
	case HelpCommandGroupEntryCommandEntry:
		commandPresent := e.command.present()
		providerPresent := e.provider.present()
		return commandPresent && !providerPresent
	case HelpCommandGroupEntryCommandProvider:
		commandPresent := e.command.present()
		providerPresent := e.provider.present()
		return providerPresent && !commandPresent
	default:
		return false
	}
}

// A published Help group has exactly one membership language. The authoring
// accumulation state remains separate until group publication.
type (
	helpGroupPayload        interface{ helpGroupPayload() }
	commandHelpGroupPayload struct{ entries []helpCommandGroupEntry }
	flagHelpGroupPayload    struct{ flags []FlagID }
)

func (commandHelpGroupPayload) helpGroupPayload() {}
func (flagHelpGroupPayload) helpGroupPayload()    {}

type helpGroupRecord struct {
	command  CommandID
	profile  GrammarProfileID
	title    string
	order    HelpGroupOrder
	payload  helpGroupPayload
	position declarationPosition
}

func (r helpGroupRecord) Family() helpGroupFamily {
	switch r.payload.(type) {
	case commandHelpGroupPayload:
		return helpGroupFamilyCommand
	case flagHelpGroupPayload:
		return helpGroupFamilyFlag
	default:
		return helpGroupFamilyUnknown
	}
}

func (r helpGroupRecord) Valid() bool {
	if !r.command.present() {
		return false
	}
	family := r.Family()
	if !family.Valid() {
		return false
	}
	if !r.order.valid() {
		return false
	}
	if r.title == "" {
		return false
	}
	switch payload := r.payload.(type) {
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

func (r helpGroupRecord) commandEntries() []helpCommandGroupEntry {
	payload, ok := r.payload.(commandHelpGroupPayload)
	if !ok {
		return nil
	}
	return payload.entries
}

func (r helpGroupRecord) flags() []FlagID {
	payload, ok := r.payload.(flagHelpGroupPayload)
	if !ok {
		return nil
	}
	return payload.flags
}
