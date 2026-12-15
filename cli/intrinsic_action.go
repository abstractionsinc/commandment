package cli

import (
	"context"
	"strings"
	"sync"
)

// HelpConfig configures the built-in Help action. Its zero value supplies standard Help entries, with
// --help and -h authored for subtree placement, the default renderer, and automatic structural Help;
// disabling it removes the CLI routes without removing direct structured Help/rendering capability.
type HelpConfig struct {
	Disabled  bool
	WhenEmpty bool
	Renderer  HelpRenderer

	ReplaceEntries func(*HelpActionEntries)
}

// VersionConfig configures the built-in Version action. Definition.Release is the sole release/version
// authority; Commit optionally adds single-line build metadata and CommitLength limits its displayed
// Unicode-code-point prefix.
type VersionConfig struct {
	Disabled     bool
	WhenEmpty    bool
	Commit       string
	CommitLength int

	ReplaceEntries func(*VersionActionEntries)
}

type actionFlag struct {
	long        string
	short       rune
	literal     string
	placement   FlagPlacement
	description Description
	hidden      bool
	release     ReleaseLifecycle
}

type actionCommand struct {
	name        string
	description Description
	hidden      bool
	release     ReleaseLifecycle
}

// HelpActionEntries declares the replacement entry set for the built-in Help action. Entries are staged
// in callback order; returned private handles own their entry-local presentation/lifecycle methods.
// The zero value and retained, concurrent, or post-callback use are invalid.
type HelpActionEntries struct{ session *actionEntrySession }

// VersionActionEntries declares the replacement entry set for the built-in Version action. Help and
// Version entry target families are intentionally distinct so cross-action replacement cannot type
// check.
type VersionActionEntries struct{ session *actionEntrySession }

type helpEntryTarget interface {
	helpEntryTarget() *actionEntryDeclarationState
}

type (
	helpFlagEntry    struct{ state *actionEntryDeclarationState }
	helpCommandEntry struct{ state *actionEntryDeclarationState }
)

type versionEntryTarget interface {
	versionEntryTarget() *actionEntryDeclarationState
}

type (
	versionFlagEntry    struct{ state *actionEntryDeclarationState }
	versionCommandEntry struct{ state *actionEntryDeclarationState }
)

func (e *HelpActionEntries) Long(name string) helpFlagEntry {
	if e == nil {
		panicBuilderMisuse()
	}
	flag := actionFlag{
		long: name,
	}
	state := declareActionFlag(e.session, flag)
	entry := helpFlagEntry{
		state: state,
	}
	return entry
}

func (e *HelpActionEntries) Short(name rune) helpFlagEntry {
	if e == nil {
		panicBuilderMisuse()
	}
	flag := actionFlag{
		short: name,
	}
	state := declareActionFlag(e.session, flag)
	entry := helpFlagEntry{
		state: state,
	}
	return entry
}

func (e *HelpActionEntries) Literal(spelling string) helpFlagEntry {
	if e == nil {
		panicBuilderMisuse()
	}
	flag := actionFlag{
		literal: spelling,
	}
	state := declareActionFlag(e.session, flag)
	entry := helpFlagEntry{
		state: state,
	}
	return entry
}

func (e *HelpActionEntries) Command(name string) helpCommandEntry {
	if e == nil {
		panicBuilderMisuse()
	}
	command := actionCommand{
		name: name,
	}
	state := declareActionCommand(e.session, command)
	entry := helpCommandEntry{
		state: state,
	}
	return entry
}

func (e helpFlagEntry) helpEntryTarget() *actionEntryDeclarationState { return e.state }

func (e helpCommandEntry) helpEntryTarget() *actionEntryDeclarationState { return e.state }

func (e versionFlagEntry) versionEntryTarget() *actionEntryDeclarationState { return e.state }

func (e versionCommandEntry) versionEntryTarget() *actionEntryDeclarationState {
	return e.state
}

func (e helpFlagEntry) Hidden() helpFlagEntry {
	setActionFlagHidden(e.state)
	return e
}

func (e helpFlagEntry) Description(description Description) helpFlagEntry {
	setActionFlagDescription(e.state, description)
	return e
}

func (e helpFlagEntry) Placement(placement FlagPlacement) helpFlagEntry {
	setActionFlagPlacement(e.state, placement)
	return e
}

func (e helpFlagEntry) Release(release ReleaseLifecycle) helpFlagEntry {
	setActionFlagRelease(e.state, release)
	return e
}

func (e helpFlagEntry) ReplacedBy(target helpEntryTarget) helpFlagEntry {
	targetState := actionTargetState(target)
	replaceActionEntry(e.state, targetState)
	return e
}

func (e helpCommandEntry) Hidden() helpCommandEntry {
	setActionCommandHidden(e.state)
	return e
}

func (e helpCommandEntry) Description(description Description) helpCommandEntry {
	setActionCommandDescription(e.state, description)
	return e
}

func (e helpCommandEntry) Release(release ReleaseLifecycle) helpCommandEntry {
	setActionCommandRelease(e.state, release)
	return e
}

func (e helpCommandEntry) ReplacedBy(target helpEntryTarget) helpCommandEntry {
	targetState := actionTargetState(target)
	replaceActionEntry(e.state, targetState)
	return e
}

func (e *VersionActionEntries) Long(name string) versionFlagEntry {
	if e == nil {
		panicBuilderMisuse()
	}
	flag := actionFlag{
		long: name,
	}
	state := declareActionFlag(e.session, flag)
	entry := versionFlagEntry{
		state: state,
	}
	return entry
}

func (e *VersionActionEntries) Short(name rune) versionFlagEntry {
	if e == nil {
		panicBuilderMisuse()
	}
	flag := actionFlag{
		short: name,
	}
	state := declareActionFlag(e.session, flag)
	entry := versionFlagEntry{
		state: state,
	}
	return entry
}

func (e *VersionActionEntries) Literal(spelling string) versionFlagEntry {
	if e == nil {
		panicBuilderMisuse()
	}
	flag := actionFlag{
		literal: spelling,
	}
	state := declareActionFlag(e.session, flag)
	entry := versionFlagEntry{
		state: state,
	}
	return entry
}

func (e *VersionActionEntries) Command(name string) versionCommandEntry {
	if e == nil {
		panicBuilderMisuse()
	}
	command := actionCommand{
		name: name,
	}
	state := declareActionCommand(e.session, command)
	entry := versionCommandEntry{
		state: state,
	}
	return entry
}

func (e versionFlagEntry) Hidden() versionFlagEntry {
	setActionFlagHidden(e.state)
	return e
}

func (e versionFlagEntry) Description(description Description) versionFlagEntry {
	setActionFlagDescription(e.state, description)
	return e
}

func (e versionFlagEntry) Placement(placement FlagPlacement) versionFlagEntry {
	setActionFlagPlacement(e.state, placement)
	return e
}

func (e versionFlagEntry) Release(release ReleaseLifecycle) versionFlagEntry {
	setActionFlagRelease(e.state, release)
	return e
}

func (e versionFlagEntry) ReplacedBy(target versionEntryTarget) versionFlagEntry {
	targetState := versionActionTargetState(target)
	replaceActionEntry(e.state, targetState)
	return e
}

func (e versionCommandEntry) Hidden() versionCommandEntry {
	setActionCommandHidden(e.state)
	return e
}

func (e versionCommandEntry) Description(description Description) versionCommandEntry {
	setActionCommandDescription(e.state, description)
	return e
}

func (e versionCommandEntry) Release(release ReleaseLifecycle) versionCommandEntry {
	setActionCommandRelease(e.state, release)
	return e
}

func (e versionCommandEntry) ReplacedBy(target versionEntryTarget) versionCommandEntry {
	targetState := versionActionTargetState(target)
	replaceActionEntry(e.state, targetState)
	return e
}

func actionTargetState(target helpEntryTarget) *actionEntryDeclarationState {
	if target == nil {
		return nil
	}
	return target.helpEntryTarget()
}

func versionActionTargetState(target versionEntryTarget) *actionEntryDeclarationState {
	if target == nil {
		return nil
	}
	return target.versionEntryTarget()
}

type authoringActionEntryKind uint8

const (
	authoringActionEntryInvalid authoringActionEntryKind = iota
	authoringActionEntryFlag
	authoringActionEntryCommand
)

type authoringActionEntry struct {
	kind        authoringActionEntryKind
	action      intrinsicAction
	origin      DeclarationOrigin
	flag        actionFlag
	command     actionCommand
	replacement int
	position    declarationPosition
}

type actionEntryDeclarationScope struct {
	action  intrinsicAction
	entries []authoringActionEntry
	valid   bool
}

type actionEntrySessionState uint8

const (
	actionEntrySessionPrepared actionEntrySessionState = iota
	actionEntrySessionActive
	actionEntrySessionClosed
)

type actionEntrySession struct {
	mu   sync.Mutex
	uses sync.WaitGroup

	draft *actionEntryDeclarationScope

	state actionEntrySessionState
	inUse bool
}

func (s *actionEntrySession) activate() {
	if s == nil {
		panic("cli: nil action-entry session")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != actionEntrySessionPrepared {
		panic("cli: invalid action-entry session transition")
	}
	if s.draft == nil {
		panic("cli: prepared action-entry session has no draft")
	}
	s.state = actionEntrySessionActive
}

func (s *actionEntrySession) close() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	retainedUse := s.inUse
	s.state = actionEntrySessionClosed
	s.mu.Unlock()

	s.uses.Wait()

	s.mu.Lock()
	s.inUse = false
	s.draft = nil
	s.mu.Unlock()

	return retainedUse
}

func (s *actionEntrySession) invoke(callback func()) (cause error) {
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

func (s *actionEntrySession) acquire() (*actionEntryDeclarationScope, func()) {
	if s == nil {
		panicBuilderMisuse()
	}
	s.mu.Lock()
	if s.state != actionEntrySessionActive || s.inUse {
		s.mu.Unlock()
		panicBuilderMisuse()
	}
	if s.draft == nil {
		s.mu.Unlock()
		panic("cli: active action-entry session has no draft")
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

func (s *actionEntrySession) use(callback func(*actionEntryDeclarationScope)) {
	draft, release := s.acquire()
	defer release()
	callback(draft)
}

type actionEntryField uint8

const (
	actionEntryFieldHidden actionEntryField = iota + 1
	actionEntryFieldDescription
	actionEntryFieldPlacement
	actionEntryFieldRelease
	actionEntryFieldReplacement
)

type actionEntryDeclarationState struct {
	session    *actionEntrySession
	index      int
	configured map[actionEntryField]struct{}
}

type authoringIntrinsicActions struct {
	entries []authoringActionEntry

	helpDisabled  bool
	helpWhenEmpty bool
	helpRenderer  HelpRenderer

	versionText      string
	versionPresent   bool
	versionDisabled  bool
	versionWhenEmpty bool
}

func declareActionFlag(session *actionEntrySession, flag actionFlag) *actionEntryDeclarationState {
	if session == nil {
		panicBuilderMisuse()
	}
	var state *actionEntryDeclarationState
	session.use(func(draft *actionEntryDeclarationScope) {
		if !draft.valid || !validActionFlag(flag) {
			draft.valid = false
			return
		}
		index := len(draft.entries)
		entry := authoringActionEntry{
			kind:        authoringActionEntryFlag,
			action:      draft.action,
			origin:      DeclarationOriginApplication,
			flag:        flag,
			replacement: -1,
		}
		draft.entries = append(draft.entries, entry)
		state = &actionEntryDeclarationState{
			session:    session,
			index:      index,
			configured: make(map[actionEntryField]struct{}),
		}
	})
	return state
}

func declareActionCommand(session *actionEntrySession, command actionCommand) *actionEntryDeclarationState {
	if session == nil {
		panicBuilderMisuse()
	}
	var state *actionEntryDeclarationState
	session.use(func(draft *actionEntryDeclarationScope) {
		if !draft.valid || !validActionCommand(command) {
			draft.valid = false
			return
		}
		index := len(draft.entries)
		entry := authoringActionEntry{
			kind:        authoringActionEntryCommand,
			action:      draft.action,
			origin:      DeclarationOriginApplication,
			command:     command,
			replacement: -1,
		}
		draft.entries = append(draft.entries, entry)
		state = &actionEntryDeclarationState{
			session:    session,
			index:      index,
			configured: make(map[actionEntryField]struct{}),
		}
	})
	return state
}

func mutateActionEntry(state *actionEntryDeclarationState, field actionEntryField, mutate func(*authoringActionEntry) bool) {
	if state == nil {
		return
	}
	if state.session == nil {
		panicBuilderMisuse()
	}
	state.session.use(func(draft *actionEntryDeclarationScope) {
		if !draft.valid || state.index < 0 || state.index >= len(draft.entries) {
			return
		}
		if _, duplicate := state.configured[field]; duplicate {
			draft.valid = false
			return
		}
		entry := draft.entries[state.index]
		if !mutate(&entry) {
			draft.valid = false
			return
		}
		state.configured[field] = struct{}{}
		draft.entries[state.index] = entry
	})
}

func setActionFlagHidden(state *actionEntryDeclarationState) {
	hide := func(entry *authoringActionEntry) bool {
		if entry.kind != authoringActionEntryFlag {
			return false
		}
		entry.flag.hidden = true
		return true
	}
	mutateActionEntry(state, actionEntryFieldHidden, hide)
}

func setActionFlagDescription(state *actionEntryDeclarationState, description Description) {
	setDescription := func(entry *authoringActionEntry) bool {
		if entry.kind != authoringActionEntryFlag {
			return false
		}
		entry.flag.description = description
		return true
	}
	mutateActionEntry(state, actionEntryFieldDescription, setDescription)
}

func setActionFlagPlacement(state *actionEntryDeclarationState, placement FlagPlacement) {
	setPlacement := func(entry *authoringActionEntry) bool {
		if entry.kind != authoringActionEntryFlag {
			return false
		}
		if !placement.validOrUnspecified() {
			return false
		}
		entry.flag.placement = placement
		return true
	}
	mutateActionEntry(state, actionEntryFieldPlacement, setPlacement)
}

func setActionFlagRelease(state *actionEntryDeclarationState, release ReleaseLifecycle) {
	setRelease := func(entry *authoringActionEntry) bool {
		if entry.kind != authoringActionEntryFlag {
			return false
		}
		entry.flag.release = release
		return true
	}
	mutateActionEntry(state, actionEntryFieldRelease, setRelease)
}

func setActionCommandHidden(state *actionEntryDeclarationState) {
	hide := func(entry *authoringActionEntry) bool {
		if entry.kind != authoringActionEntryCommand {
			return false
		}
		entry.command.hidden = true
		return true
	}
	mutateActionEntry(state, actionEntryFieldHidden, hide)
}

func setActionCommandDescription(state *actionEntryDeclarationState, description Description) {
	setDescription := func(entry *authoringActionEntry) bool {
		if entry.kind != authoringActionEntryCommand {
			return false
		}
		entry.command.description = description
		return true
	}
	mutateActionEntry(state, actionEntryFieldDescription, setDescription)
}

func setActionCommandRelease(state *actionEntryDeclarationState, release ReleaseLifecycle) {
	setRelease := func(entry *authoringActionEntry) bool {
		if entry.kind != authoringActionEntryCommand {
			return false
		}
		entry.command.release = release
		return true
	}
	mutateActionEntry(state, actionEntryFieldRelease, setRelease)
}

func replaceActionEntry(source, target *actionEntryDeclarationState) {
	if source == nil {
		return
	}
	if source.session == nil {
		panicBuilderMisuse()
	}
	source.session.use(func(draft *actionEntryDeclarationScope) {
		if !draft.valid || source.index < 0 || source.index >= len(draft.entries) {
			return
		}
		if _, duplicate := source.configured[actionEntryFieldReplacement]; duplicate {
			draft.valid = false
			return
		}
		if target == nil || target.session != source.session || target.index < 0 || target.index >= len(draft.entries) ||
			target.index == source.index {
			draft.valid = false
			return
		}
		entry := draft.entries[source.index]
		entry.replacement = target.index
		source.configured[actionEntryFieldReplacement] = struct{}{}
		draft.entries[source.index] = entry
	})
}

func stageIntrinsicActionEntries(draft *declarationDraft, entries []authoringActionEntry) {
	if draft == nil {
		panic("cli: nil declaration draft")
	}
	offset := len(draft.actions.entries)
	for _, entry := range entries {
		staged := entry
		staged.position = draft.nextPosition()
		if staged.replacement >= 0 {
			staged.replacement += offset
		}
		draft.actions.entries = append(draft.actions.entries, staged)
	}
}

func intrinsicVersionText(version VersionConfig, release ReleaseScheme) (string, bool, error) {
	configured := version.Disabled || version.WhenEmpty || version.Commit != "" || version.CommitLength != 0 ||
		version.ReplaceEntries != nil
	negativeCommitLength := version.CommitLength < 0
	missingCommitText := version.CommitLength > 0 && version.Commit == ""
	if negativeCommitLength {
		return "", false, errInvalidAuthoringTransaction
	}
	if missingCommitText {
		return "", false, errInvalidAuthoringTransaction
	}
	if strings.ContainsAny(version.Commit, "\r\n") {
		return "", false, errInvalidAuthoringTransaction
	}
	if !release.valid() {
		if configured {
			return "", false, errInvalidAuthoringTransaction
		}
		return "", false, nil
	}
	text := release.current()
	if version.Commit == "" {
		return text, true, nil
	}
	commit := version.Commit
	if version.CommitLength > 0 {
		runes := []rune(commit)
		if len(runes) > version.CommitLength {
			commit = string(runes[:version.CommitLength])
		}
	}
	versionText := text + " (" + commit + ")"
	return versionText, true, nil
}

const (
	standardHelpActionDescription    = "Show help."
	standardVersionActionDescription = "Show version."
)

func captureHelpActionEntries(replace func(*HelpActionEntries)) ([]authoringActionEntry, error) {
	if replace == nil {
		description := Description{
			Short: standardHelpActionDescription,
		}
		flag := actionFlag{
			long:        "help",
			placement:   FlagPlacementSubtree,
			description: description,
		}
		returnedDescription := Description{
			Short: standardHelpActionDescription,
		}
		actionFlag := actionFlag{
			short:       'h',
			placement:   FlagPlacementSubtree,
			description: returnedDescription,
		}
		description2 := Description{
			Short: standardHelpActionDescription,
		}
		command := actionCommand{
			name:        "help",
			description: description2,
		}
		entries := []authoringActionEntry{
			{
				kind:        authoringActionEntryFlag,
				action:      intrinsicActionHelp,
				origin:      DeclarationOriginFrontend,
				flag:        flag,
				replacement: -1,
			},
			{
				kind:        authoringActionEntryFlag,
				action:      intrinsicActionHelp,
				origin:      DeclarationOriginFrontend,
				flag:        actionFlag,
				replacement: -1,
			},
			{
				kind:        authoringActionEntryCommand,
				action:      intrinsicActionHelp,
				origin:      DeclarationOriginFrontend,
				command:     command,
				replacement: -1,
			},
		}
		return entries, nil
	}
	scope := &actionEntryDeclarationScope{
		action: intrinsicActionHelp,
		valid:  true,
	}
	session := &actionEntrySession{
		draft: scope,
		state: actionEntrySessionPrepared,
	}
	cause := session.invoke(func() {
		entries := &HelpActionEntries{
			session: session,
		}
		replace(entries)
	})
	if cause != nil {
		return nil, cause
	}
	return closeActionEntryScope(scope)
}

func captureVersionActionEntries(replace func(*VersionActionEntries)) ([]authoringActionEntry, error) {
	if replace == nil {
		description := Description{
			Short: standardVersionActionDescription,
		}
		flag := actionFlag{
			long:        "version",
			description: description,
		}
		entry := authoringActionEntry{
			kind:        authoringActionEntryFlag,
			action:      intrinsicActionVersion,
			origin:      DeclarationOriginFrontend,
			flag:        flag,
			replacement: -1,
		}
		return []authoringActionEntry{entry}, nil
	}
	scope := &actionEntryDeclarationScope{
		action: intrinsicActionVersion,
		valid:  true,
	}
	session := &actionEntrySession{
		draft: scope,
		state: actionEntrySessionPrepared,
	}
	cause := session.invoke(func() {
		entries := &VersionActionEntries{
			session: session,
		}
		replace(entries)
	})
	if cause != nil {
		return nil, cause
	}
	return closeActionEntryScope(scope)
}

func closeActionEntryScope(scope *actionEntryDeclarationScope) ([]authoringActionEntry, error) {
	if scope == nil {
		return nil, errInvalidAuthoringTransaction
	}
	if !scope.valid {
		return nil, errInvalidAuthoringTransaction
	}
	if !validActionReplacementGraph(scope.entries) {
		return nil, errInvalidAuthoringTransaction
	}
	result := make([]authoringActionEntry, len(scope.entries))
	copy(result, scope.entries)
	return result, nil
}

func validActionReplacementGraph(entries []authoringActionEntry) bool {
	for source := range entries {
		target := entries[source].replacement
		if target < 0 {
			continue
		}
		if target >= len(entries) || target == source {
			return false
		}
		seen := map[int]struct{}{source: {}}
		for target >= 0 {
			if target >= len(entries) {
				return false
			}
			if _, duplicate := seen[target]; duplicate {
				return false
			}
			seen[target] = struct{}{}
			target = entries[target].replacement
		}
	}
	return true
}

func (p FlagPlacement) validOrUnspecified() bool {
	switch p {
	case FlagPlacementUnknown, FlagPlacementCommand, FlagPlacementSubtree:
		return true
	default:
		return false
	}
}

func validActionFlag(flag actionFlag) bool {
	var forms int
	if flag.long != "" {
		forms++
		if !validLongFlagName("--" + flag.long) {
			return false
		}
	}
	if flag.short != 0 {
		forms++
		if !validShortFlagText("-" + string(flag.short)) {
			return false
		}
	}
	if flag.literal != "" {
		forms++
		if !validLiteralFlagSpelling(flag.literal) {
			return false
		}
	}
	return forms == 1 && flag.placement.validOrUnspecified()
}

func validActionCommand(command actionCommand) bool {
	return command.name != "" && !containsForbiddenDeclarationText(command.name)
}

func containsForbiddenDeclarationText(text string) bool {
	for _, r := range text {
		if r == '\x00' || r == '\r' || r == '\n' {
			return true
		}
	}
	return false
}

func actionFlagGrammar(flag actionFlag) (FlagSpellingKind, string, bool) {
	switch {
	case flag.long != "":
		text := "--" + flag.long
		return FlagSpellingLong, text, true
	case flag.short != 0:
		text := "-" + string(flag.short)
		return FlagSpellingShort, text, true
	case flag.literal != "":
		return FlagSpellingLiteral, flag.literal, true
	default:
		return FlagSpellingUnknown, "", false
	}
}

func actionEnabled(actions authoringIntrinsicActions, action intrinsicAction) bool {
	switch action {
	case intrinsicActionHelp:
		return !actions.helpDisabled
	case intrinsicActionVersion:
		return actions.versionPresent && !actions.versionDisabled
	default:
		return false
	}
}

func (a authoringIntrinsicActions) semanticDefinition() (intrinsicActions, bool) {
	if a.helpRenderer == nil {
		return intrinsicActions{}, false
	}
	help := helpActionDefinition{
		disabled:  a.helpDisabled,
		whenEmpty: a.helpWhenEmpty,
		render:    a.helpRenderer,
	}
	version := versionActionDefinition{
		text:      a.versionText,
		present:   a.versionPresent,
		disabled:  a.versionDisabled,
		whenEmpty: a.versionWhenEmpty,
	}
	return acceptIntrinsicActions(help, version), true
}

func prepareIntrinsicActions(draft *declarationCandidate, root acceptanceCommandRef, rootDialect dialectInput, actions authoringIntrinsicActions) error {
	refs := make([]actionEntryRef, len(actions.entries))
	for index, entry := range actions.entries {
		position := entry.position
		ref := draft.ActionEntry(root, position)
		if !entry.origin.valid() {
			return errStaticDeclarationRejected
		}
		draft.ActionEntryOrigin(ref, entry.origin, position)
		refs[index] = ref
		enabled := actionEnabled(actions, entry.action)
		switch entry.kind {
		case authoringActionEntryFlag:
			kind, text, ok := actionFlagGrammar(entry.flag)
			if !ok {
				return errStaticDeclarationRejected
			}
			if entry.flag.placement == FlagPlacementUnknown {
				if rootDialect.DefaultFlagPlacement != FlagPlacementCommand &&
					rootDialect.DefaultFlagPlacement != FlagPlacementSubtree {
					return errStaticDeclarationRejected
				}
				draft.ActionFlagGrammarDefaulted(ref, entry.action, kind, text, rootDialect.DefaultFlagPlacement, enabled)
			} else {
				placement, ok := prepareFlagPlacement(entry.flag.placement)
				if !ok {
					return errStaticDeclarationRejected
				}
				draft.ActionFlagGrammar(ref, entry.action, kind, text, placement, enabled)
			}
			flagPresentation := snapshotPresentation(entry.flag.description, nil, entry.flag.hidden)
			draft.ActionEntryPresentation(ref, flagPresentation, position)
			draft.ActionEntryLifecycle(ref, entry.flag.release, position)
		case authoringActionEntryCommand:
			draft.ActionCommandGrammar(ref, entry.action, entry.command.name, enabled)
			commandPresentation := snapshotPresentation(entry.command.description, nil, entry.command.hidden)
			draft.ActionEntryPresentation(ref, commandPresentation, position)
			draft.ActionEntryLifecycle(ref, entry.command.release, position)
		default:
			return errStaticDeclarationRejected
		}
	}
	for source, entry := range actions.entries {
		if entry.replacement < 0 {
			continue
		}
		if entry.replacement >= len(refs) {
			return errStaticDeclarationRejected
		}
		draft.ActionEntryReplacement(refs[source], refs[entry.replacement], actions.entries[source].position)
	}
	return nil
}

type intrinsicAction uint8

const (
	intrinsicActionInvalid intrinsicAction = iota
	intrinsicActionHelp
	intrinsicActionVersion
)

type actionCommandGrammar struct {
	id       ActionEntryID
	parent   CommandID
	action   intrinsicAction
	name     string
	position declarationPosition
	enabled  bool
}

func (g actionCommandGrammar) valid() bool {
	return g.id.present() && g.parent.present() && g.action != intrinsicActionInvalid && g.name != ""
}

type semanticActionFlagGrammar struct {
	id               ActionEntryID
	parent           CommandID
	action           intrinsicAction
	kind             FlagSpellingKind
	text             string
	placement        FlagPlacement
	defaultPlacement bool
	position         declarationPosition
	enabled          bool
}

func (g semanticActionFlagGrammar) valid() bool {
	return g.id.present() && g.parent.present() && g.action != intrinsicActionInvalid && g.kind != FlagSpellingUnknown && g.text != "" && g.placement != FlagPlacementUnknown
}

type helpActionDefinition struct {
	disabled  bool
	whenEmpty bool
	render    HelpRenderer
}

func (d helpActionDefinition) Valid() bool { return d.render != nil }

func (d helpActionDefinition) Render(ctx context.Context, page HelpPage, format TextFormat) (string, error) {
	if d.render == nil {
		panic("semantic: invalid help action definition")
	}
	return d.render(ctx, page, format)
}

type versionActionDefinition struct {
	text      string
	present   bool
	disabled  bool
	whenEmpty bool
}

// intrinsicActions is the immutable static behavior retained for frontend-owned actions.
type intrinsicActions struct {
	help    helpActionDefinition
	version versionActionDefinition
	valid   bool
}

func acceptIntrinsicActions(help helpActionDefinition, version versionActionDefinition) intrinsicActions {
	if !help.Valid() {
		panic("semantic: invalid intrinsic help action")
	}
	result := intrinsicActions{
		help:    help,
		version: version,
		valid:   true,
	}

	return result
}

func (a intrinsicActions) Valid() bool { return a.valid && a.help.Valid() }

type actionEntryRecord struct {
	meta         recordMeta[ActionEntryID]
	parent       CommandID
	origin       DeclarationOrigin
	presentation presentation
	lifecycle    ReleaseLifecycle
	replacement  ActionEntryID
}

func acceptActionEntryRecord(id ActionEntryID, parent CommandID, position declarationPosition) actionEntryRecord {
	mustCommand(parent)
	meta := acceptRecordMeta(id, position)
	record := actionEntryRecord{
		meta:   meta,
		parent: parent,
	}
	return record
}

func (r actionEntryRecord) Replacement() (ActionEntryID, bool) {
	return r.replacement, r.replacement.present()
}
