package cli

// CommandAlias describes one lexical alternate spelling for its owning canonical command. It has
// no independent command identity or behavior. A zero Description inherits canonical presentation;
// Hidden and Release may narrow the alias without broadening the canonical command.
type CommandAlias struct {
	Name string

	Description Description

	Hidden bool

	Release ReleaseLifecycle
}

// CommandAliases is an ordered collection of lexical aliases for one canonical command.
type CommandAliases []CommandAlias

// Aliases returns a CommandAliases value containing names in caller order.
func Aliases(names ...string) CommandAliases {
	aliases := make(CommandAliases, len(names))
	for i, name := range names {
		aliases[i] = CommandAlias{
			Name: name,
		}
	}
	return aliases
}

// CommandBuilder is the callback-scoped declaration surface for one command. Config points at the
// command configuration instance, and the capability fields stage declarations for that command.
// Its zero value is invalid; retaining the builder or a capability derived from it, using one
// concurrently, or using one after the declaration callback returns is builder lifecycle misuse.
type CommandBuilder[C any] struct {
	Config *C

	Access      accessCapability[C]
	Dialect     Dialect
	Flags       Flags[C]
	Facts       Facts[C]
	Arguments   Arguments[C]
	Values      Values[C]
	When        Conditions
	Rule        ruleCapability[C]
	Advisory    advisoryCapability[C]
	Notice      noticeCapability[C]
	Profiles    GrammarProfiles[C]
	Signals     Signals[C]
	Subcommands Subcommands[C]

	session *declarationSession
	profile grammarProfileCaseRef
}

// AvailableWhen makes the command structurally available only when condition holds.
func (c *CommandBuilder[C]) AvailableWhen(condition Condition) *CommandBuilder[C] {
	if c == nil || c.session == nil {
		panicBuilderMisuse()
	}
	target := authoringCommandConditionTarget{
		reference: c.session.command,
	}
	stageAvailabilityCondition(c.session, c.profile, target, condition)
	return c
}

// VisibleWhen makes the command visible only when condition holds.
func (c *CommandBuilder[C]) VisibleWhen(condition Condition) *CommandBuilder[C] {
	if c == nil || c.session == nil {
		panicBuilderMisuse()
	}
	target := authoringCommandConditionTarget{
		reference: c.session.command,
	}
	stageVisibilityCondition(c.session, c.profile, target, condition)
	return c
}

// Shortcut declares a static shortcut in the current command scope and returns its declaration for
// defaults or replacement.
func (c *CommandBuilder[C]) Shortcut(shortcut CommandShortcut) CommandShortcutDeclaration[C] {
	return declareCommandShortcut(c, shortcut)
}

type commandDeclaration interface {
	commandDeclaration()
	declareInto(session *declarationSession)
}

// Commands is a heterogeneous list of command declarations that can be added to a Subcommands
// surface in order.
type Commands []commandDeclaration

func (Command[C]) commandDeclaration() {}

func (c Command[C]) declareInto(session *declarationSession) {
	if session == nil {
		return
	}
	subcommands := Subcommands[struct{}]{
		session: session,
	}
	declareSubcommand(&subcommands, c)
}

// Subcommands declares child commands, dynamic command providers, and subcommand help groups for
// one command. It is a callback-scoped declaration capability; its zero value and retained,
// concurrent, or post-callback use are invalid.
type Subcommands[C any] struct {
	Config *C

	session   *declarationSession
	profile   grammarProfileCaseRef
	helpGroup helpGroupRef
}

// Command declares one child command and returns its declaration handle in the owning parent
// declaration scope.
func (s *Subcommands[C]) Command[T any](cmd Command[T]) CommandDeclaration[C] {
	return declareSubcommand(s, cmd)
}

// Commands declares each non-nil command in the slice in slice order.
func (s *Subcommands[C]) Commands(commands Commands) {
	if s == nil || s.session == nil {
		panicBuilderMisuse()
	}
	for _, command := range commands {
		if command == nil {
			continue
		}
		command.declareInto(s.session)
	}
}

// CommandsFrom declares a dynamic command provider evaluated with the supplied dependencies.
func (s *Subcommands[C]) CommandsFrom(provider CommandProvider[C], dependencies ...Dependency) {
	declareCommandProvider(s, provider, dependencies)
}

// DiscoverFrom declares a candidate-driven command discovery provider evaluated when an unresolved
// command name candidate is encountered in this command's namespace.
func (s *Subcommands[C]) DiscoverFrom(discover CommandDiscovery[C], dependencies ...Dependency) {
	declareCommandDiscovery(s, discover, dependencies)
}

// HelpGroup declares a titled group of subcommands through the callback.
func (s *Subcommands[C]) HelpGroup(title string, declare func(*Subcommands[C])) helpGroupDeclaration {
	return declareSubcommandHelpGroup(s, title, declare)
}

// CommandTarget is the set of values that can identify a command when authoring aliases,
// shortcuts, and related contributions.
type CommandTarget interface {
	commandTarget()
}

// CommandPath names a command target by an ordered root-relative sequence of command names, from
// the root toward the target.
type CommandPath []string

func (CommandPath) commandTarget() {}

func commandBuilder[C any](config *C, session *declarationSession, profile grammarProfileCaseRef) *CommandBuilder[C] {
	var profileSession *declarationSession
	if !profile.valid() {
		profileSession = session
	}

	argumentAuthoring := &argumentAuthoringState{}

	builder := CommandBuilder[C]{
		Config: config,
		Access: accessCapability[C]{
			config:  config,
			session: session,
			profile: profile,
		},
		Dialect: Dialect{
			session: session,
			profile: profile,
		},
		Flags: Flags[C]{
			Config:  config,
			session: session,
			profile: profile,
		},
		Facts: Facts[C]{
			Config:  config,
			session: session,
			profile: profile,
		},
		Arguments: Arguments[C]{
			Config:    config,
			session:   session,
			profile:   profile,
			authoring: argumentAuthoring,
		},
		Values: Values[C]{
			Config:  config,
			session: session,
			profile: profile,
		},
		When: Conditions{
			session: session,
			profile: profile,
		},
		Rule: ruleCapability[C]{
			ruleScope: ruleScope[C]{
				Compare: ruleComparisons[C]{
					ruleAuthoringState: &ruleAuthoringState{
						session: session,
						profile: profile,
					},
				},
			},
		},
		Advisory: advisoryCapability[C]{
			session: session,
			profile: profile,
		},
		Notice: noticeCapability[C]{
			session: session,
			profile: profile,
		},
		Profiles: GrammarProfiles[C]{
			Config:  config,
			session: profileSession,
		},
		Signals: Signals[C]{
			Config: config,
			Match: signalMatches[C]{
				session: session,
				profile: profile,
			},
			Action: signalActions[C]{
				config:  config,
				session: session,
				profile: profile,
			},
			session: session,
			profile: profile,
		},
		Subcommands: Subcommands[C]{
			Config:  config,
			session: session,
			profile: profile,
		},
		session: session,
		profile: profile,
	}

	return &builder
}

func declareSubcommand[C, T any](subcommands *Subcommands[C], command Command[T]) CommandDeclaration[C] {
	if subcommands == nil || subcommands.session == nil {
		panicBuilderMisuse()
	}

	draft, parentCommand, resume := subcommands.session.suspend()
	defer resume()

	contribution := draft.beginContribution(subcommands.session.application)
	defer contribution.rollback()

	parent := commandParent{
		staged: parentCommand,
	}
	child := stageCommand(draft, parent, command)
	staged := draft.commands.mustResolve(draft, child)
	staged.profile = subcommands.profile
	staged.helpGroup = subcommands.helpGroup
	declaration := CommandDeclaration[C]{
		session: subcommands.session,
		command: child,
	}

	if command.Declare != nil {
		childSession := subcommands.session.prepareChild(child)
		builder := commandBuilder(new(T), childSession, grammarProfileCaseRef{})
		if cause := childSession.invoke(func() {
			command.Declare(builder)
		}); cause != nil {
			abortBuilder(cause)
		}
	}

	if contribution.rejected() {
		declaration.command = commandRef{}
		return declaration
	}

	contribution.commit()
	return declaration
}

// CommandDeclaration identifies one staged command entry and may be used as a command target or
// replacement source. C is the configuration type of the owning parent declaration scope, not the
// child command. It is callback-scoped: the zero value is invalid, copies identify the same
// declaration, and retained, concurrent, or cross-scope use is builder lifecycle misuse.
type CommandDeclaration[C any] struct {
	session *declarationSession
	command commandRef
}

func (CommandDeclaration[C]) commandTarget() {}

type commandDefaultState uint8

const (
	commandDefaultUnspecified commandDefaultState = iota
	commandDefaultUnconditional
	commandDefaultConditional
)

type commandDefaultDraft struct {
	condition Condition
	state     commandDefaultState
}

// Default declares this exact staged child as an unconditional default of its owning parent scope
// and returns the same declaration.
func (d CommandDeclaration[C]) Default() CommandDeclaration[C] {
	value := commandDefaultDraft{
		state: commandDefaultUnconditional,
	}
	return stageCommandDefault(d, value)
}

// DefaultWhen declares this exact staged child as a default of its owning parent scope when
// condition holds and returns the same declaration.
func (d CommandDeclaration[C]) DefaultWhen(condition Condition) CommandDeclaration[C] {
	value := commandDefaultDraft{
		condition: condition,
		state:     commandDefaultConditional,
	}
	return stageCommandDefault(d, value)
}

func stageCommandDefault[C any](declaration CommandDeclaration[C], value commandDefaultDraft) CommandDeclaration[C] {
	if !declaration.command.valid() {
		panicBuilderMisuse()
	}
	declaration.session.use(func(draft *declarationDraft, _ commandRef) {
		command, ok := draft.commands.resolve(draft, declaration.command)
		if !ok {
			position := draft.nextPosition()
			draft.reject(position, errInvalidAuthoringTransaction)
			return
		}
		if command.defaults.state != commandDefaultUnspecified {
			// The rejection belongs to the command even when the handle is
			// configured after a later batch contribution was authored.
			draft.reject(command.position, errInvalidAuthoringTransaction)
			return
		}
		command.defaults = value
	})
	return declaration
}

// AvailableWhen makes the command declaration structurally available only when condition holds.
func (d CommandDeclaration[C]) AvailableWhen(condition Condition) CommandDeclaration[C] {
	if !d.command.valid() {
		panicBuilderMisuse()
	}
	target := authoringCommandConditionTarget{
		reference: d.command,
	}
	stageAvailabilityCondition(d.session, grammarProfileCaseRef{}, target, condition)
	return d
}

// VisibleWhen makes the command declaration visible only when condition holds.
func (d CommandDeclaration[C]) VisibleWhen(condition Condition) CommandDeclaration[C] {
	if !d.command.valid() {
		panicBuilderMisuse()
	}
	target := authoringCommandConditionTarget{
		reference: d.command,
	}
	stageVisibilityCondition(d.session, grammarProfileCaseRef{}, target, condition)
	return d
}

func (s *staticAcceptance) stageCommands() error {
	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		if record.kind == declarationRecordShortcut {
			if record.commandIndex < 0 || record.commandIndex >= len(s.plan.records) {
				panic("cli: validated shortcut has invalid command index")
			}
			target := s.mustCommand(record.commandIndex)
			commandRecord := s.plan.records[record.commandIndex]
			if commandRecord.kind != declarationRecordCommand {
				panic("cli: validated shortcut owner is not a command")
			}
			parent := s.mustCommand(commandRecord.commandIndex)
			position := s.plan.positionFor(index)
			entry := s.candidate.CommandEntry(parent, target, position)
			s.candidate.CommandEntryGrammar(entry, CommandEntryShortcut, s.plan.draft.shortcuts.entries[record.familyIndex].value.name, true)
			shortcut := s.plan.draft.shortcuts.entries[record.familyIndex].value
			presentation := snapshotPresentation(shortcut.description, shortcut.examples, shortcut.hidden)
			s.candidate.CommandEntryPresentation(entry, presentation, position)
			s.candidate.CommandEntryLifecycle(entry, s.plan.draft.shortcuts.entries[record.familyIndex].value.release, position)
			s.slots[index].shortcutEntry = entry
			s.slots[record.commandIndex].commandEntries = append(s.slots[record.commandIndex].commandEntries, entry)
			continue
		}
		if record.kind != declarationRecordCommand {
			continue
		}
		parent := s.mustCommand(record.commandIndex)
		position := s.plan.positionFor(index)
		value := s.plan.draft.commands.entries[record.familyIndex].value
		var configuration *semanticCommandConfiguration
		if value.makeConfig != nil {
			configuration = acceptCommandConfiguration(value.makeConfig)
		}
		origin := DeclarationOriginApplication
		if value.intrinsic {
			origin = DeclarationOriginFrontend
		}
		command := s.candidate.Command(parent, position, configuration, value.requireSubcommand, origin)
		s.slots[index].command = command
		commandPresentation := snapshotPresentation(value.description, value.examples, value.hidden)
		s.candidate.CommandPresentation(command, commandPresentation, position)
		entry := s.candidate.CommandEntry(parent, command, position)
		s.candidate.CommandEntryGrammar(entry, CommandEntryCanonical, value.name, true)
		s.candidate.CommandEntryPresentation(entry, commandPresentation, position)
		s.candidate.CommandEntryLifecycle(entry, value.release, position)
		s.slots[index].commandEntries = append(s.slots[index].commandEntries, entry)
		for _, alias := range value.aliases {
			aliasEntry := s.candidate.CommandEntry(parent, command, position)
			s.candidate.CommandEntryGrammar(aliasEntry, CommandEntryAlias, alias.Name, true)
			aliasPresentation := snapshotPresentation(alias.Description, nil, alias.Hidden)
			s.candidate.CommandEntryPresentation(aliasEntry, aliasPresentation, position)
			s.candidate.CommandEntryLifecycle(aliasEntry, alias.Release, position)
			s.slots[index].commandEntries = append(s.slots[index].commandEntries, aliasEntry)
		}
		switch value.defaults.state {
		case commandDefaultUnspecified:
		case commandDefaultUnconditional, commandDefaultConditional:
			s.slots[index].defaultRef = s.candidate.Default(parent, command, position)
		default:
			return errStaticDeclarationRejected
		}
	}
	return nil
}

// commandEntryGrammar contains recognition facts only. Canonical topology and
// identity remain owned by CommandEntryRecord.
type commandEntryGrammar struct {
	id       CommandEntryID
	parent   CommandID
	target   CommandID
	kind     CommandEntryKind
	name     string
	profile  GrammarProfileID
	position declarationPosition
	enabled  bool
}

func (g commandEntryGrammar) valid() bool {
	if !g.id.present() {
		return false
	}
	if !g.parent.present() {
		return false
	}
	if !g.target.present() {
		return false
	}
	if g.kind == CommandEntryUnknown {
		return false
	}
	return g.name != ""
}

// commandRecord is the canonical static identity/topology record for one
// command. Product-specific grammar, policy, presentation, and execution facts
// attach to the same command identity in later semantic partitions.
type commandRecord struct {
	meta              recordMeta[CommandID]
	parent            CommandID
	origin            DeclarationOrigin
	configuration     *semanticCommandConfiguration
	requireSubcommand bool
	presentation      presentation
	execution         commandExecution
	access            executionAccess
}

func acceptRootCommandRecord(id CommandID, position declarationPosition, configuration *semanticCommandConfiguration, requireSubcommand bool) commandRecord {
	if configuration == nil {
		panic("semantic: invalid command configuration")
	}
	if configuration.new == nil {
		panic("semantic: invalid command configuration")
	}
	meta := acceptRecordMeta(id, position)
	record := commandRecord{
		meta:              meta,
		origin:            DeclarationOriginApplication,
		configuration:     configuration,
		requireSubcommand: requireSubcommand,
	}
	return record
}

func acceptCommandRecord(id, parent CommandID, position declarationPosition, configuration *semanticCommandConfiguration, requireSubcommand bool, origin DeclarationOrigin) commandRecord {
	if !parent.present() {
		panic("semantic: invalid parent command identity")
	}
	if !origin.valid() {
		panic("semantic: invalid parent command identity")
	}
	meta := acceptRecordMeta(id, position)
	record := commandRecord{
		meta:              meta,
		parent:            parent,
		origin:            origin,
		configuration:     configuration,
		requireSubcommand: requireSubcommand,
	}
	return record
}

func (r commandRecord) Parent() (CommandID, bool) {
	return r.parent, r.parent.present()
}

func (r commandRecord) newConfiguration() (any, bool) {
	if r.configuration == nil {
		return nil, false
	}
	if r.configuration.new == nil {
		return nil, false
	}
	configuration := r.configuration.new()
	return configuration, configuration != nil
}

type commandEntryRecord struct {
	meta         recordMeta[CommandEntryID]
	parent       CommandID
	target       CommandID
	presentation presentation
	lifecycle    ReleaseLifecycle
	shortcut     *shortcutDefinition
	replacement  CommandEntryID
}

func acceptCommandEntryRecord(id CommandEntryID, parent, target CommandID, position declarationPosition) commandEntryRecord {
	mustCommand(parent)
	mustCommand(target)
	meta := acceptRecordMeta(id, position)
	record := commandEntryRecord{
		meta:   meta,
		parent: parent,
		target: target,
	}

	return record
}

func (r commandEntryRecord) Replacement() (CommandEntryID, bool) {
	return r.replacement, r.replacement.present()
}

// Command describes one child command before compilation. During compilation, Declare receives a
// fresh callback-scoped CommandBuilder whose Config belongs to that command. Name, aliases,
// presentation, release state, middleware, required-subcommand requirement, and Run belong to the
// reusable command declaration; an empty Name is invalid. Parent-relative default selection is
// authored on CommandDeclaration.
type Command[C any] struct {
	Name    string
	Aliases CommandAliases

	Description Description
	Examples    []Example

	Hidden  bool
	Release ReleaseLifecycle

	Declare func(*CommandBuilder[C])

	Middleware        []Middleware[C]
	RequireSubcommand bool
	Run               Handler[C]
}

type commandEntryProjection struct {
	lifecycle LifecycleState
	available bool
	visible   bool
}

type commandPathProjection struct {
	lifecycle ReleaseLifecycle
	visible   bool
}

func projectCommandEntryState(scheme ReleaseScheme, release string, visibility ReferenceVisibility, record commandEntryRecord, parent commandPathProjection, target *commandPathProjection) (commandEntryProjection, error) {
	parentState, err := referenceLifecycleState(scheme, parent.lifecycle, release)
	if err != nil {
		return commandEntryProjection{}, err
	}

	lifecycle := record.lifecycle
	targetVisible := true
	if target != nil {
		lifecycle = intersectEffectiveReleaseLifecycles(scheme, lifecycle, target.lifecycle)
		targetVisible = target.visible
	}
	state, err := referenceLifecycleState(scheme, lifecycle, release)
	if err != nil {
		return commandEntryProjection{}, err
	}
	available := referenceAvailable(parentState)
	if available {
		available = referenceAvailable(state)
	}
	entryVisible := available && parent.visible && targetVisible
	included := visibility == ReferenceVisibilityAll || !record.presentation.hidden
	visible := entryVisible && included
	result := commandEntryProjection{
		lifecycle: state,
		available: available,
		visible:   visible,
	}
	return result, nil
}

func (m *model) projectCommandEntry(grammar grammarView, scheme ReleaseScheme, release string, visibility ReferenceVisibility, record commandEntryRecord, entry commandEntryGrammar) (commandEntryProjection, error) {
	root := grammar.Root()
	parentPath, err := m.commandPath(grammar, root, record.parent)
	if err != nil {
		return commandEntryProjection{}, err
	}

	parent := parentPath.projectionState(scheme, visibility)

	var target *commandPathProjection
	if entry.kind == CommandEntryAlias || entry.kind == CommandEntryShortcut {
		targetPath, err := m.commandPath(grammar, root, entry.target)
		if err != nil {
			return commandEntryProjection{}, err
		}

		state := targetPath.projectionState(scheme, visibility)
		target = new(state)
	}

	return projectCommandEntryState(scheme, release, visibility, record, parent, target)
}

func (m *model) pathNames(command CommandID) []string {
	grammar, ok := m.EffectiveGrammar()
	if !ok {
		panic("cli: command path projection cannot resolve required declaration state")
	}
	root := grammar.Root()
	path, err := m.commandPath(grammar, root, command)
	if err != nil {
		panic("cli: command path projection cannot resolve required declaration state")
	}
	return path.names()
}
