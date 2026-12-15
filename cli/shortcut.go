package cli

import (
	"errors"
	"slices"
)

var (
	errInvalidShortcutArgumentSplice = errors.New("invocation: invalid shortcut argument splice")
	errInvalidShortcut               = errors.New("invocation: invalid shortcut")
	errUnknownShortcutEntry          = errors.New("invocation: unknown shortcut entry")
	errUnknownShortcutTarget         = errors.New("invocation: unknown shortcut target")
	errInvalidShortcutDefault        = errors.New("invocation: invalid shortcut default")
)

type selectedShortcut struct {
	entry         CommandEntryID
	target        CommandID
	definition    *shortcutDefinition
	input         InputOriginID
	selectorIndex int
	occurrence    inputOccurrenceIdentity
}

// selectedShortcut reads only the steps established by the latest scanner
// advance. No input beyond the selecting occurrence may settle before the
// shortcut's fixed prefix is available.
func (s *grammarScanner) selectedShortcut(before int) (selectedShortcut, bool) {
	selection := s.result.Selection
	if selection.ActionKind == intrinsicActionHelp {
		return selectedShortcut{}, false
	}
	for _, step := range selection.Steps[before:] {
		if !step.Entry.present() {
			continue
		}
		if !step.Input.present() {
			continue
		}
		record, ok := s.analysis.model.CommandEntry(step.Entry)
		if !ok {
			panic("cli: accepted shortcut selection has no command entry")
		}
		if record.shortcut == nil {
			continue
		}
		index := len(s.args) - 1
		if index < 0 {
			panic("cli: shortcut selection escaped its input frontier")
		}
		if s.bindings[index].origin.id != step.Input {
			panic("cli: shortcut selection escaped its input frontier")
		}
		selected := selectedShortcut{
			entry:         record.meta.id,
			target:        record.target,
			definition:    record.shortcut,
			input:         step.Input,
			selectorIndex: index,
			occurrence:    s.bindings[index].occurrence,
		}
		return selected, true
	}
	return selectedShortcut{}, false
}

// shortcutInput retains generated argv with its established source origins.
// It is not yet recognized; the logical frontier consumes it in order.
type shortcutInput struct {
	args     []string
	bindings []scannerInputBinding
}

func (b *branch) shortcutInput(operation *invocation, selection selectedShortcut) (shortcutInput, shortcutInput, error) {
	entry := selection.entry
	target := selection.target
	if !entry.present() {
		return shortcutInput{}, shortcutInput{}, errInvalidShortcut
	}
	if !target.present() {
		return shortcutInput{}, shortcutInput{}, errInvalidShortcut
	}
	if selection.definition == nil {
		return shortcutInput{}, shortcutInput{}, errInvalidShortcut
	}
	if _, ok := b.model.CommandEntry(entry); !ok {
		return shortcutInput{}, shortcutInput{}, errUnknownShortcutEntry
	}
	if _, ok := b.model.Command(target); !ok {
		return shortcutInput{}, shortcutInput{}, errUnknownShortcutTarget
	}
	defaults := selection.definition.defaults
	for _, value := range defaults {
		if !value.Valid() {
			return shortcutInput{}, shortcutInput{}, errInvalidShortcutDefault
		}
	}
	parent, ok := b.argumentOrigin(selection.selectorIndex)
	if !ok || parent.id != selection.input {
		return shortcutInput{}, shortcutInput{}, errInvalidShortcutArgumentSplice
	}
	if !selection.occurrence.valid() {
		panic("invocation: unknown shortcut default entry or occurrence")
	}
	for index, value := range defaults {
		owned := value.snapshot()
		contribution := shortcutDefaultContribution{
			occurrence: shortcutDefaultOccurrence{
				definition: selection.definition,
				selector:   selection.occurrence,
				index:      index,
			},
			Entry:   entry,
			Target:  target,
			Default: owned,
			Order:   uint64(len(b.shortcuts.defaults) + 1),
		}
		b.shortcuts.defaults = append(b.shortcuts.defaults, contribution)
	}
	prepend := selection.definition.args
	appendArgs := selection.definition.appendArgs
	if len(prepend) == 0 && len(appendArgs) == 0 {
		return shortcutInput{}, shortcutInput{}, nil
	}
	tokens := slices.Concat(prepend, appendArgs)
	sensitive := selection.definition.sensitive
	source := b.addShortcutSource(operation, entry, tokens, sensitive)
	bindings := make([]scannerInputBinding, len(tokens))
	for i, token := range tokens {
		span := spanRef{
			Source: source,
			Entry:  i,
			Start:  0,
			End:    len(token),
		}
		origin := b.addOrigin(operation, span, []originRef{parent}, sensitive)
		bindings[i] = admittedScannerBinding(origin)
	}
	prefixArgs := slices.Clone(prepend)
	prefix := shortcutInput{
		args:     prefixArgs,
		bindings: bindings[:len(prepend)],
	}
	suffixArgs := slices.Clone(appendArgs)
	suffix := shortcutInput{
		args:     suffixArgs,
		bindings: bindings[len(prepend):],
	}
	return prefix, suffix, nil
}

// spliceShortcutInput preserves the consumed prefix. The enclosing append
// suffix stays after the new shortcut's residual input and append suffix.
func (b *branch) spliceShortcutInput(index, residualEnd int, prepend, suffix shortcutInput) {
	b.args = slices.Insert(b.args, index, prepend.args...)
	b.provenance.argumentBindings = slices.Insert(b.provenance.argumentBindings, index, prepend.bindings...)
	end := residualEnd + len(prepend.args)
	b.args = slices.Insert(b.args, end, suffix.args...)
	b.provenance.argumentBindings = slices.Insert(b.provenance.argumentBindings, end, suffix.bindings...)
}

// shortcutHelpPreview uses the canonical scanner with established facts only.
// It never admits an input occurrence, settles an unresolved dependency, or
// opens a response source. Lexical escape intent is retained for decoded text.
func (s *grammarScanner) shortcutHelpPreview() *grammarScanner {
	preview := s.clone()
	preview.establishedOnly = true
	return preview
}

func (s *grammarScanner) previewHelpToken(text string) bool {
	_, literal, include := s.recognizeResponseInput(text, false, false)
	if include {
		return false
	}
	return s.advanceHelpPreview(literal)
}

func (s *grammarScanner) advanceHelpPreview(text string) bool {
	if !s.ready() {
		return false
	}
	// The preview has no input admission or conversion authority. It needs
	// neither a physical origin nor an allocated synthetic occurrence.
	s.append(text, scannerInputBinding{})
	return s.ready()
}

func (s *grammarScanner) helpSelected() bool {
	if !s.ready() || s.route != grammarRouteTerminalAction {
		return false
	}
	return s.result.Selection.ActionKind == intrinsicActionHelp
}

func (s *grammarScanner) residualSelectsHelp(residual []string) bool {
	if len(residual) == 0 {
		return false
	}
	preview := s.shortcutHelpPreview()
	for _, token := range residual {
		if !preview.previewHelpToken(token) {
			return false
		}
		if preview.helpSelected() {
			return true
		}
	}
	return false
}

// ShortcutInputEntries returns the detached fixed-token snapshot for one
// shortcut source. Other source kinds have no entries here.
func (op *invocation) ShortcutInputEntries(id InputSourceID) []string {
	if op == nil || op.analysis.provenance.shortcutInputEntries == nil {
		return nil
	}
	return append([]string(nil), op.analysis.provenance.shortcutInputEntries[id]...)
}

// CommandShortcutDeclaration identifies one staged static command shortcut. It supports typed
// defaults and replacement while its authoring scope is active. The zero value is invalid; copies
// identify the same declaration, and retained, concurrent, or cross-scope use is builder lifecycle
// misuse.
type CommandShortcutDeclaration[C any] struct {
	state    *declarationSession
	shortcut shortcutDraftRef
}

// Default adds a typed default for destination to this statically declared shortcut and returns
// the same shortcut declaration for further authoring.
func (s CommandShortcutDeclaration[C]) Default[O, T any](destination destinationLike[O, T], value T, options ...SourceOption) CommandShortcutDeclaration[C] {
	return commandShortcutDefault(s, destination, value, options)
}

// ReplacedBy declares that this shortcut is replaced by target within the same authoring scope.
func (s CommandShortcutDeclaration[C]) ReplacedBy(target CommandShortcutDeclaration[C]) CommandShortcutDeclaration[C] {
	commandShortcutReplacement(s, target)
	return s
}

type commandShortcutDirectiveKind uint8

const (
	commandShortcutDirectiveInvalid commandShortcutDirectiveKind = iota
	commandShortcutDirectiveDefault
	commandShortcutDirectiveReplacement
)

// CommandShortcut describes a static shortcut for the current command. Its effective input is
// Args, then residual user input, then AppendArgs; each string is one decoded argument token. A
// shortcut must contribute fixed input or a typed default rather than acting as a name-only alias.
type CommandShortcut struct {
	Name string

	Description Description
	Examples    []Example

	Args       []string
	AppendArgs []string

	Hidden bool

	Release ReleaseLifecycle
}

// CommandShortcutBinding identifies one shortcut staged by the active provider batch. It may add
// destination or flag defaults and declare replacement while that batch is active. The zero value
// is invalid; copies identify the same staged shortcut and must not outlive the provider callback.
type CommandShortcutBinding struct {
	session  *declarationSession
	shortcut shortcutRef
}

// Default adds a typed destination default to the provider-contributed shortcut and returns the
// binding for further batch authoring.
func (b CommandShortcutBinding) Default[O, T any](destination destinationLike[O, T], value T, options ...SourceOption) CommandShortcutBinding {
	return providerShortcutTypedDefault(b, destination, value, options)
}

// DefaultFlag adds raw values for the named flag spelling to the provider-contributed shortcut and
// returns the binding for further batch authoring.
func (b CommandShortcutBinding) DefaultFlag(spelling string, values []string, options ...SourceOption) CommandShortcutBinding {
	return providerShortcutFlagDefault(b, spelling, values, options)
}

// ReplacedBy declares that this provider-contributed shortcut is replaced by target. Both bindings
// must belong to the same active provider batch.
func (b CommandShortcutBinding) ReplacedBy(target CommandShortcutBinding) CommandShortcutBinding {
	providerShortcutReplacedBy(b, target)
	return b
}

func declareCommandShortcut[C any](command *CommandBuilder[C], shortcut CommandShortcut) CommandShortcutDeclaration[C] {
	if command == nil || command.session == nil {
		panicBuilderMisuse()
	}
	staged := shortcutDraft{
		name:        shortcut.Name,
		description: shortcut.Description,
		examples:    shortcut.Examples,
		args:        shortcut.Args,
		appendArgs:  shortcut.AppendArgs,
		hidden:      shortcut.Hidden,
		release:     shortcut.Release,
		valid:       shortcut.Name != "",
	}
	state := stageCommandShortcut(command.session, command.profile, staged)
	declaration := CommandShortcutDeclaration[C]{
		state:    command.session,
		shortcut: state,
	}
	return declaration
}

func commandShortcutDefault[C, O, T any](shortcut CommandShortcutDeclaration[C], destination destinationLike[O, T], value T, options []SourceOption) CommandShortcutDeclaration[C] {
	if shortcut.state == nil || !shortcut.shortcut.valid() {
		panicBuilderMisuse()
	}
	if destination == nil {
		return shortcut
	}
	handle := destination.destinationHandle()
	stageCommandShortcutDefault(shortcut.state, shortcut.shortcut, handle, value, options)
	return shortcut
}

func commandShortcutReplacement[C any](shortcut, target CommandShortcutDeclaration[C]) {
	if shortcut.state == nil || !shortcut.shortcut.valid() {
		panicBuilderMisuse()
	}
	if !target.shortcut.valid() {
		return
	}
	stageCommandShortcutReplacement(shortcut.state, shortcut.shortcut, target.shortcut)
}

func stageCommandShortcut(session *declarationSession, profile grammarProfileCaseRef, shortcut shortcutDraft) shortcutDraftRef {
	if session == nil {
		panicBuilderMisuse()
	}

	var ref shortcutDraftRef
	session.use(func(draft *declarationDraft, command commandRef) {
		position := draft.nextPosition()
		record := shortcutDraft{
			position:    position,
			command:     command,
			profile:     profile,
			name:        shortcut.name,
			description: shortcut.description,
			examples:    append([]Example(nil), shortcut.examples...),
			args:        append([]string(nil), shortcut.args...),
			appendArgs:  append([]string(nil), shortcut.appendArgs...),
			hidden:      shortcut.hidden,
			release:     shortcut.release,
			valid:       shortcut.valid,
		}
		ref = draft.shortcuts.append(draft, record)
	})
	return ref
}

func stageCommandShortcutDefault(session *declarationSession, shortcut shortcutDraftRef, destination *destinationHandle, value any, options []SourceOption) {
	if session == nil || !shortcut.valid() {
		panicBuilderMisuse()
	}
	if destination == nil {
		return
	}

	session.use(func(draft *declarationDraft, command commandRef) {
		relation, relationOK := draft.captureDestination(destination)
		owner, ownerOK := draft.shortcuts.resolve(draft, shortcut)
		profile := grammarProfileCaseRef{}
		if ownerOK {
			profile = owner.profile
		}
		position := draft.nextPosition()
		snapshotValue := snapshotMutableValue(value)
		record := shortcutDirectiveDraft{
			position:      position,
			command:       command,
			profile:       profile,
			shortcut:      shortcut,
			kind:          commandShortcutDirectiveDefault,
			destination:   relation,
			value:         snapshotValue,
			sourceOptions: append([]SourceOption(nil), options...),
			valid:         ownerOK && relationOK,
		}
		draft.shortcutDirectives.append(draft, record)
	})
}

func stageCommandShortcutReplacement(session *declarationSession, shortcut, replacement shortcutDraftRef) {
	if session == nil || !shortcut.valid() {
		panicBuilderMisuse()
	}
	if !replacement.valid() {
		return
	}

	session.use(func(draft *declarationDraft, command commandRef) {
		owner, ownerOK := draft.shortcuts.resolve(draft, shortcut)
		_, replacementOK := draft.shortcuts.resolve(draft, replacement)
		profile := grammarProfileCaseRef{}
		if ownerOK {
			profile = owner.profile
		}
		position := draft.nextPosition()
		record := shortcutDirectiveDraft{
			position:    position,
			command:     command,
			profile:     profile,
			shortcut:    shortcut,
			kind:        commandShortcutDirectiveReplacement,
			replacement: replacement,
			valid:       ownerOK && replacementOK,
		}
		draft.shortcutDirectives.append(draft, record)
	})
}

func (s *staticAcceptance) stageShortcuts() error {
	defaults := make([][]shortcutDefault, len(s.plan.records))
	replacements := make([]int, len(s.plan.records))
	for index := range replacements {
		replacements[index] = -1
	}
	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		if record.kind != declarationRecordShortcutDirective {
			continue
		}
		directive := s.plan.draft.shortcutDirectives.entries[record.familyIndex].value
		shortcutIndex, indexed := s.plan.indexes.shortcuts[directive.shortcut]
		if !indexed {
			panic("cli: validated shortcut directive has no shortcut record")
		}
		slot := s.mustSlot(shortcutIndex)
		if !slot.shortcutEntry.id.present() {
			panic("cli: accepted shortcut entry identity is unavailable")
		}
		switch directive.kind {
		case commandShortcutDirectiveDefault:
			id := s.mustValueID(directive.destination)
			definition, defined := s.candidate.ExistingDestinationDefinition(id)
			if !defined {
				return errStaticDeclarationRejected
			}
			if !validDeclaredContribution(definition, directive.value) {
				return errStaticDeclarationRejected
			}
			sensitive, ok := producerSensitivity(directive.sourceOptions)
			if !ok {
				return errStaticDeclarationRejected
			}
			defaultValue := shortcutDefault{
				payload: shortcutDestinationDefault{
					destination: id,
					value:       directive.value,
				},
				sensitive: sensitive,
			}
			defaults[shortcutIndex] = append(defaults[shortcutIndex], defaultValue)
		case commandShortcutDirectiveReplacement:
			targetIndex, indexed := s.plan.indexes.shortcuts[directive.replacement]
			if !indexed {
				panic("cli: validated shortcut replacement has no target record")
			}
			target := s.mustSlot(targetIndex)
			if !target.shortcutEntry.id.present() {
				panic("cli: accepted shortcut replacement identity is unavailable")
			}
			if replacements[shortcutIndex] >= 0 {
				return errStaticDeclarationRejected
			}
			replacements[shortcutIndex] = targetIndex
		default:
			return errStaticDeclarationRejected
		}
	}

	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		if record.kind != declarationRecordShortcut {
			continue
		}
		entry := s.slots[index].shortcutEntry
		if !entry.id.present() {
			panic("cli: accepted shortcut entry identity is unavailable")
		}
		shortcutDraft := s.plan.draft.shortcuts.entries[record.familyIndex].value
		definition := shortcutDefinition{
			args:       shortcutDraft.args,
			appendArgs: shortcutDraft.appendArgs,
			defaults:   defaults[index],
		}
		if !definition.HasContribution() {
			return errStaticDeclarationRejected
		}
		position := s.plan.positionFor(index)
		s.candidate.CommandEntryShortcut(entry, definition, position)
		if targetIndex := replacements[index]; targetIndex >= 0 {
			target := s.slots[targetIndex].shortcutEntry
			if !target.id.present() {
				panic("cli: accepted shortcut replacement identity is unavailable")
			}
			s.candidate.CommandEntryReplacement(entry, target, position)
		}
	}
	return nil
}

type shortcutDefaultPayload interface{ shortcutDefault() }

type shortcutDestinationDefault struct {
	destination ValueID
	value       any
}
type shortcutFlagDefault struct {
	spelling string
	values   []string
}

func (shortcutDestinationDefault) shortcutDefault() {}
func (shortcutFlagDefault) shortcutDefault()        {}

type shortcutDefault struct {
	payload   shortcutDefaultPayload
	sensitive bool
}

func (v shortcutDefault) Valid() bool {
	switch payload := v.payload.(type) {
	case shortcutDestinationDefault:
		return payload.destination.present()
	case shortcutFlagDefault:
		return payload.spelling != "" && len(payload.values) != 0
	default:
		return false
	}
}

func (v shortcutDefault) snapshot() shortcutDefault {
	switch payload := v.payload.(type) {
	case shortcutDestinationDefault:
		payload.value = snapshotMutableValue(payload.value)
		v.payload = payload
	case shortcutFlagDefault:
		payload.values = append([]string(nil), payload.values...)
		v.payload = payload
	}
	return v
}

type shortcutDefinition struct {
	args       []string
	appendArgs []string
	defaults   []shortcutDefault
	sensitive  bool
}

func (d shortcutDefinition) snapshot() shortcutDefinition {
	d.args = append([]string(nil), d.args...)
	d.appendArgs = append([]string(nil), d.appendArgs...)
	d.defaults = append([]shortcutDefault(nil), d.defaults...)
	for i := range d.defaults {
		d.defaults[i] = d.defaults[i].snapshot()
	}
	return d
}

func (d shortcutDefinition) HasContribution() bool {
	return len(d.args) != 0 || len(d.appendArgs) != 0 || len(d.defaults) != 0
}
