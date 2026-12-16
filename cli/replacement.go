package cli

import (
	"slices"
	"strings"
)

// ReplacementTarget is the statically compatible flag/argument declaration family for C.
type ReplacementTarget[C any] interface {
	replacementTarget(config *C)
	authoringReplacementCarrier
}

func (FlagDeclaration[C, T]) replacementTarget(*C) {}

func (ArgumentDeclaration[C, T]) replacementTarget(*C) {}

// ReplacedBy declares that this command is replaced by target in the same owning parent
// declaration scope.
func (d CommandDeclaration[C]) ReplacedBy(target CommandDeclaration[C]) CommandDeclaration[C] {
	replaceDeclaration(d, target)
	return d
}

// ReplacedBy declares that this flag declaration is replaced by a compatible flag/argument target.
func (d FlagDeclaration[C, T]) ReplacedBy(target ReplacementTarget[C]) FlagDeclaration[C, T] {
	replaceDeclaration(d, target)
	return d
}

// ReplacedBy declares that this positional argument is replaced by a compatible flag/argument target.
func (d ArgumentDeclaration[C, T]) ReplacedBy(target ReplacementTarget[C]) ArgumentDeclaration[C, T] {
	replaceDeclaration(d, target)
	return d
}

// ReplacedBy declares that this spelling is replaced by target for the same typed flag value.
func (d FlagSpellingDeclaration[C, T]) ReplacedBy(target FlagSpellingDeclaration[C, T]) FlagSpellingDeclaration[C, T] {
	replaceDeclaration(d, target)
	return d
}

// ReplacedBy declares that this exact environment-input declaration is replaced by a target with
// the same configuration and value type. Prefix inputs join this private family in their owner wave.
func (d EnvironmentInputDeclaration[C, T]) ReplacedBy(target environmentReplacementTarget[C, T]) EnvironmentInputDeclaration[C, T] {
	replaceDeclaration(d, target)
	return d
}

func (d EnvironmentPrefixDeclaration[C, K, V]) ReplacedBy(target environmentReplacementTarget[C, map[K]V]) EnvironmentPrefixDeclaration[C, K, V] {
	replaceDeclaration(d, target)
	return d
}

// ReplacedBy declares that this argument form is replaced by target in the same configuration scope.
func (d ArgumentFormDeclaration[C]) ReplacedBy(target ArgumentFormDeclaration[C]) ArgumentFormDeclaration[C] {
	replaceDeclaration(d, target)
	return d
}

// ReplacedBy declares that this literal argument is replaced by target in the same configuration scope.
func (d ArgumentLiteralDeclaration[C]) ReplacedBy(target ArgumentLiteralDeclaration[C]) ArgumentLiteralDeclaration[C] {
	replaceDeclaration(d, target)
	return d
}

// ReplacedBy declares that this canonical domain value is replaced by target in the same value domain.
func (d DomainValueDeclaration[T]) ReplacedBy(target DomainValueDeclaration[T]) DomainValueDeclaration[T] {
	d.use(func(domain *valueDomainState, entry *valueDomainEntry) {
		if target.session != d.session || target.index < 0 || target.index >= len(domain.entries) ||
			target.index == d.index || domain.entries[target.index].kind != domainDeclarationValue {
			entry.valid = false
			domain.issues = append(domain.issues, "invalid domain replacement target")
			return
		}
		entry.replacement = target.index
	})
	return d
}

// ReplacedBy declares that this domain alias is replaced by the canonical target value in the same value domain.
func (d DomainAliasDeclaration[T]) ReplacedBy(target DomainValueDeclaration[T]) DomainAliasDeclaration[T] {
	d.use(func(domain *valueDomainState, entry *valueDomainEntry) {
		if target.session != d.session || target.index < 0 || target.index >= len(domain.entries) ||
			domain.entries[target.index].kind != domainDeclarationValue {
			entry.valid = false
			domain.issues = append(domain.issues, "invalid domain replacement target")
			return
		}
		entry.replacement = target.index
	})
	return d
}

func (s *staticAcceptance) replacementRef(target authoringReplacementTarget) (replacementRef, bool) {
	index, indexed := declarationReplacementTargetIndex(target, s.plan.indexes)
	if !indexed {
		return replacementRef{}, false
	}
	slot, ok := s.slot(index)
	if !ok {
		return replacementRef{}, false
	}
	return replacementRefForAcceptedSlot(target.kind, slot)
}

func replacementRefForAcceptedSlot(kind authoringReplacementKind, slot *declarationAcceptanceSlot) (replacementRef, bool) {
	if slot == nil {
		return replacementRef{}, false
	}
	switch kind {
	case authoringReplacementInvalid:
		return replacementRef{}, false
	case authoringReplacementCommand:
		if len(slot.commandEntries) == 0 {
			return replacementRef{}, false
		}
		if !slot.commandEntries[0].id.present() {
			return replacementRef{}, false
		}
		return replacementCommandEntry(slot.commandEntries[0]), true
	case authoringReplacementFlag:
		if !slot.flag.id.present() {
			return replacementRef{}, false
		}
		return replacementFlag(slot.flag), true
	case authoringReplacementArgument:
		if !slot.argumentTerm.id.present() {
			return replacementRef{}, false
		}
		return replacementArgumentTerm(slot.argumentTerm), true
	case authoringReplacementFlagSpelling:
		if !slot.spelling.id.present() {
			return replacementRef{}, false
		}
		return replacementFlagSpelling(slot.spelling), true
	case authoringReplacementEnvironment:
		if !slot.environment.id.present() {
			return replacementRef{}, false
		}
		return replacementEnvironmentInput(slot.environment), true
	case authoringReplacementArgumentForm:
		if !slot.argumentForm.id.present() {
			return replacementRef{}, false
		}
		return replacementArgumentForm(slot.argumentForm), true
	case authoringReplacementArgumentLiteral:
		if !slot.argumentTerm.id.present() {
			return replacementRef{}, false
		}
		return replacementArgumentTerm(slot.argumentTerm), true
	default:
		return replacementRef{}, false
	}
}

type authoringReplacementKind uint8

const (
	authoringReplacementInvalid authoringReplacementKind = iota
	authoringReplacementCommand
	authoringReplacementFlag
	authoringReplacementArgument
	authoringReplacementFlagSpelling
	authoringReplacementEnvironment
	authoringReplacementArgumentForm
	authoringReplacementArgumentLiteral
)

// A replacement target is a staged, unaccepted reference. Kind selects the
// declaration namespace; session, draft identity, index and generation reject
// other owners and stale entries before accepted IDs can exist.
type authoringReplacementTarget struct {
	kind       authoringReplacementKind
	session    *declarationSession
	draft      *draftIdentity
	index      int
	generation uint64
}

// The draft reference is typed until the authoring boundary chooses its kind.
func targetForDraft[T any](kind authoringReplacementKind, session *declarationSession, ref draftRef[T]) authoringReplacementTarget {
	target := authoringReplacementTarget{
		kind:       kind,
		session:    session,
		draft:      ref.draft,
		index:      ref.index,
		generation: ref.generation,
	}
	return target
}

func replacementDraftRef[T any](target authoringReplacementTarget) draftRef[T] {
	ref := draftRef[T]{
		draft:      target.draft,
		index:      target.index,
		generation: target.generation,
	}
	return ref
}

func (t authoringReplacementTarget) valid() bool {
	if t.session == nil {
		return false
	}
	if t.draft == nil {
		return false
	}
	if t.index < 0 {
		return false
	}
	if t.generation == 0 {
		return false
	}
	switch t.kind {
	case authoringReplacementCommand,
		authoringReplacementFlag,
		authoringReplacementArgument,
		authoringReplacementFlagSpelling,
		authoringReplacementEnvironment,
		authoringReplacementArgumentForm,
		authoringReplacementArgumentLiteral:
		return true
	default:
		return false
	}
}

type authoringReplacementCarrier interface {
	authoringReplacementTarget() authoringReplacementTarget
}

type environmentReplacementTarget[C, T any] interface {
	authoringReplacementCarrier
	environmentReplacementTarget(config *C, value *T)
}

func (EnvironmentInputDeclaration[C, T]) environmentReplacementTarget(*C, *T) {}

func (EnvironmentPrefixDeclaration[C, K, V]) environmentReplacementTarget(*C, *map[K]V) {}

func (d CommandDeclaration[C]) authoringReplacementTarget() authoringReplacementTarget {
	return targetForDraft(authoringReplacementCommand, d.session, d.command)
}

func (d FlagDeclaration[C, T]) authoringReplacementTarget() authoringReplacementTarget {
	return targetForDraft(authoringReplacementFlag, d.state, d.flag)
}

func (d ArgumentDeclaration[C, T]) authoringReplacementTarget() authoringReplacementTarget {
	return targetForDraft(authoringReplacementArgument, d.state, d.term)
}

func (d FlagSpellingDeclaration[C, T]) authoringReplacementTarget() authoringReplacementTarget {
	return targetForDraft(authoringReplacementFlagSpelling, d.state, d.spelling)
}

func (d EnvironmentInputDeclaration[C, T]) authoringReplacementTarget() authoringReplacementTarget {
	return targetForDraft(authoringReplacementEnvironment, d.state, d.producer)
}

func (d EnvironmentPrefixDeclaration[C, K, V]) authoringReplacementTarget() authoringReplacementTarget {
	return targetForDraft(authoringReplacementEnvironment, d.state, d.producer)
}

func (d ArgumentFormDeclaration[C]) authoringReplacementTarget() authoringReplacementTarget {
	return targetForDraft(authoringReplacementArgumentForm, d.state, d.form)
}

func (d ArgumentLiteralDeclaration[C]) authoringReplacementTarget() authoringReplacementTarget {
	return targetForDraft(authoringReplacementArgumentLiteral, d.state, d.term)
}

func replaceDeclaration(source, target authoringReplacementCarrier) {
	sourceTarget := source.authoringReplacementTarget()
	targetTarget := target.authoringReplacementTarget()
	valid := sourceTarget.valid() && targetTarget.valid()
	replacement := replacementDraft{
		source: sourceTarget,
		target: targetTarget,
		valid:  valid,
	}
	stageDeclarationReplacement(sourceTarget.session, replacement)
}

func stageDeclarationReplacement(session *declarationSession, replacement replacementDraft) {
	if session == nil {
		panicBuilderMisuse()
	}

	session.use(func(draft *declarationDraft, command commandRef) {
		if !replacementTargetOwnedBy(replacement.source, draft.identity) ||
			!replacementTargetOwnedBy(replacement.target, draft.identity) {
			replacement.valid = false
		}

		profile := replacementTargetProfile(draft, replacement.source)
		position := draft.nextPosition()
		record := replacementDraft{
			position: position,
			command:  command,
			profile:  profile,
			source:   replacement.source,
			target:   replacement.target,
			valid:    replacement.valid,
		}
		draft.replacements.append(draft, record)
	})
}

func replacementTargetOwnedBy(target authoringReplacementTarget, owner *draftIdentity) bool {
	belongs := target.valid() && owner != nil && target.draft == owner
	return belongs
}

func replacementTargetProfile(draft *declarationDraft, target authoringReplacementTarget) grammarProfileCaseRef {
	if draft == nil {
		return grammarProfileCaseRef{}
	}

	switch target.kind {
	case authoringReplacementInvalid:
		return grammarProfileCaseRef{}
	case authoringReplacementCommand:
		reference := replacementDraftRef[commandDraft](target)
		if record, ok := draft.commands.resolve(draft, reference); ok {
			return record.profile
		}
	case authoringReplacementFlag:
		reference := replacementDraftRef[flagDraft](target)
		if record, ok := draft.flags.resolve(draft, reference); ok {
			return record.profile
		}
	case authoringReplacementArgument, authoringReplacementArgumentLiteral:
		reference := replacementDraftRef[argumentTermDraft](target)
		if record, ok := draft.argumentTerms.resolve(draft, reference); ok {
			return record.profile
		}
	case authoringReplacementFlagSpelling:
		reference := replacementDraftRef[flagSpellingDraft](target)
		if spelling, ok := draft.flagSpellings.resolve(draft, reference); ok {
			if flag, ok := draft.flags.resolve(draft, spelling.flag); ok {
				return flag.profile
			}
		}
	case authoringReplacementEnvironment:
		reference := replacementDraftRef[valueDirectiveDraft](target)
		if record, ok := draft.valueDirectives.resolve(draft, reference); ok {
			return record.profile
		}
	case authoringReplacementArgumentForm:
		reference := replacementDraftRef[argumentFormDraft](target)
		if record, ok := draft.argumentForms.resolve(draft, reference); ok {
			return record.profile
		}
	}

	return grammarProfileCaseRef{}
}

func (s *staticAcceptance) stageReplacements() error {
	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		if record.kind != declarationRecordReplacement {
			continue
		}
		replacement := s.plan.draft.replacements.entries[record.familyIndex].value
		if !replacement.valid {
			panic("cli: validated replacement is invalid")
		}
		sourceRef, ok := s.replacementRef(replacement.source)
		if !ok {
			panic("cli: validated replacement source identity is unavailable")
		}
		targetRef, ok := s.replacementRef(replacement.target)
		if !ok {
			panic("cli: validated replacement target identity is unavailable")
		}
		source, target := sourceRef, targetRef
		position := s.plan.positionFor(index)
		s.candidate.DeclarationReplacement(source, target, position)
	}
	return nil
}

// declarationReplacementKind is the bounded private identity family used only
// for exact declaration replacement relationships. It is not a universal
// declaration registry or lookup key.
type declarationReplacementKind uint8

const (
	declarationReplacementKindUnknown declarationReplacementKind = iota
	declarationReplacementKindCommandEntry
	declarationReplacementKindFlag
	declarationReplacementKindFlagSpelling
	declarationReplacementKindArgumentForm
	declarationReplacementKindArgumentTerm
	declarationReplacementKindEnvironmentInput
)

// A replacement identity carries one declaration kind and one ID in that
// namespace. Both fields are part of equality and map identity; zero is invalid.
// Typed constructors keep cross-namespace IDs from being mixed at call sites.
type declarationReplacementIdentity struct {
	kind declarationReplacementKind
	id   uint32
}

func commandEntryReplacementIdentity(id CommandEntryID) declarationReplacementIdentity {
	if !id.present() {
		panic("semantic: invalid commandEntry replacement identity")
	}
	identity := declarationReplacementIdentity{
		kind: declarationReplacementKindCommandEntry,
		id:   uint32(id),
	}
	return identity
}

func flagReplacementIdentity(id FlagID) declarationReplacementIdentity {
	if !id.present() {
		panic("semantic: invalid flag replacement identity")
	}
	identity := declarationReplacementIdentity{
		kind: declarationReplacementKindFlag,
		id:   uint32(id),
	}
	return identity
}

func flagSpellingReplacementIdentity(id FlagSpellingID) declarationReplacementIdentity {
	if !id.present() {
		panic("semantic: invalid flagSpelling replacement identity")
	}
	identity := declarationReplacementIdentity{
		kind: declarationReplacementKindFlagSpelling,
		id:   uint32(id),
	}
	return identity
}

func argumentFormReplacementIdentity(id ArgumentFormID) declarationReplacementIdentity {
	if !id.present() {
		panic("semantic: invalid argumentForm replacement identity")
	}
	identity := declarationReplacementIdentity{
		kind: declarationReplacementKindArgumentForm,
		id:   uint32(id),
	}
	return identity
}

func argumentTermReplacementIdentity(id ArgumentTermID) declarationReplacementIdentity {
	if !id.present() {
		panic("semantic: invalid argumentTerm replacement identity")
	}
	identity := declarationReplacementIdentity{
		kind: declarationReplacementKindArgumentTerm,
		id:   uint32(id),
	}
	return identity
}

func environmentInputReplacementIdentity(id EnvironmentInputID) declarationReplacementIdentity {
	if !id.present() {
		panic("semantic: invalid environmentInput replacement identity")
	}
	identity := declarationReplacementIdentity{
		kind: declarationReplacementKindEnvironmentInput,
		id:   uint32(id),
	}
	return identity
}

func (i declarationReplacementIdentity) Valid() bool {
	if i.id == 0 {
		return false
	}
	switch i.kind {
	case declarationReplacementKindCommandEntry,
		declarationReplacementKindFlag,
		declarationReplacementKindFlagSpelling,
		declarationReplacementKindArgumentForm,
		declarationReplacementKindArgumentTerm,
		declarationReplacementKindEnvironmentInput:
		return true
	default:
		return false
	}
}

func (i declarationReplacementIdentity) Kind() declarationReplacementKind {
	if !i.Valid() {
		return declarationReplacementKindUnknown
	}
	return i.kind
}

func (i declarationReplacementIdentity) CommandEntry() CommandEntryID {
	if i.Kind() != declarationReplacementKindCommandEntry {
		return 0
	}
	return CommandEntryID(i.id)
}

func (i declarationReplacementIdentity) Flag() FlagID {
	if i.Kind() != declarationReplacementKindFlag {
		return 0
	}
	return FlagID(i.id)
}

func (i declarationReplacementIdentity) FlagSpelling() FlagSpellingID {
	if i.Kind() != declarationReplacementKindFlagSpelling {
		return 0
	}
	return FlagSpellingID(i.id)
}

func (i declarationReplacementIdentity) ArgumentForm() ArgumentFormID {
	if i.Kind() != declarationReplacementKindArgumentForm {
		return 0
	}
	return ArgumentFormID(i.id)
}

func (i declarationReplacementIdentity) ArgumentTerm() ArgumentTermID {
	if i.Kind() != declarationReplacementKindArgumentTerm {
		return 0
	}
	return ArgumentTermID(i.id)
}

func (i declarationReplacementIdentity) EnvironmentInput() EnvironmentInputID {
	if i.Kind() != declarationReplacementKindEnvironmentInput {
		return 0
	}
	return EnvironmentInputID(i.id)
}

type declarationReplacementRecord struct {
	source   declarationReplacementIdentity
	target   declarationReplacementIdentity
	position declarationPosition
}

func acceptDeclarationReplacementRecord(source, target declarationReplacementIdentity, position declarationPosition) declarationReplacementRecord {
	if !source.Valid() {
		panic("semantic: invalid declaration replacement")
	}
	if !target.Valid() {
		panic("semantic: invalid declaration replacement")
	}
	if source == target {
		panic("semantic: invalid declaration replacement")
	}
	record := declarationReplacementRecord{
		source:   source,
		target:   target,
		position: position,
	}

	return record
}

// Generic and explicit replacements share their artifact construction, but
// preserve each accepted representation's lookup and presentation order.
func (p *projectionSource) projectReplacement(identity declarationReplacementIdentity, sourceLifecycle ReleaseLifecycle) (*DeclarationReplacement, error) {
	var target DeclarationIdentity
	var targetLifecycle ReleaseLifecycle
	var presentation string
	var err error
	switch identity.Kind() {
	case declarationReplacementKindCommandEntry:
		id := identity.CommandEntry()
		record, ok := p.commandEntry(id)
		if !ok {
			return nil, errInvalidModelTopology
		}
		target = DeclarationIdentity{
			Kind:         DeclarationKindCommandEntry,
			CommandEntry: id,
		}
		targetLifecycle = record.lifecycle
		presentation, err = p.commandReplacementPresentation(record)
		if err != nil {
			return nil, err
		}
	case declarationReplacementKindFlag:
		id := identity.Flag()
		record, ok := p.flag(id)
		if !ok {
			return nil, errInvalidModelTopology
		}
		ids := p.spellingsByFlag[id]
		if len(ids) == 0 {
			return nil, errInvalidModelTopology
		}
		grammar, ok := p.spellingGrammar[ids[0]]
		if !ok {
			return nil, errInvalidModelTopology
		}
		target = DeclarationIdentity{
			Kind: DeclarationKindFlag,
			Flag: id,
		}
		targetLifecycle = record.lifecycle
		presentation = grammar.text
	case declarationReplacementKindFlagSpelling:
		id := identity.FlagSpelling()
		record, ok := p.flagSpelling(id)
		if !ok {
			return nil, errInvalidModelTopology
		}
		grammar, ok := p.spellingGrammar[id]
		if !ok {
			return nil, errInvalidModelTopology
		}
		target = DeclarationIdentity{
			Kind:         DeclarationKindFlagSpelling,
			FlagSpelling: id,
		}
		targetLifecycle = record.lifecycle
		presentation = grammar.text
	case declarationReplacementKindArgumentForm:
		id := identity.ArgumentForm()
		record, ok := p.argumentForm(id)
		if !ok {
			return nil, errInvalidModelTopology
		}
		terms := p.termsByForm[id]
		parts := make([]string, 0, len(terms))
		for _, termID := range terms {
			termRecord, _ := p.argumentTerm(termID)
			grammar := p.termGrammar[termID]
			if grammar.Kind() == ArgumentTermLiteral {
				text := grammar.Literal()
				parts = append(parts, text)
			} else {
				parts = append(parts, termRecord.name)
			}
		}
		target = DeclarationIdentity{
			Kind:         DeclarationKindArgumentForm,
			ArgumentForm: id,
		}
		targetLifecycle = record.lifecycle
		text := strings.Join(parts, " ")
		presentation = "(" + text + ")"
	case declarationReplacementKindArgumentTerm:
		id := identity.ArgumentTerm()
		record, ok := p.argumentTerm(id)
		if !ok {
			return nil, errInvalidModelTopology
		}
		grammar := p.termGrammar[record.meta.id]
		if grammar.Kind() == ArgumentTermLiteral {
			presentation = grammar.Literal()
		} else {
			presentation = record.name
		}
		target = DeclarationIdentity{
			Kind:         DeclarationKindArgumentTerm,
			ArgumentTerm: id,
		}
		targetLifecycle = record.lifecycle
	case declarationReplacementKindEnvironmentInput:
		id := identity.EnvironmentInput()
		record, ok := p.environmentInput(id)
		if !ok {
			return nil, errInvalidModelTopology
		}
		if record.prefix {
			presentation = record.selector + "*"
		} else {
			presentation = record.selector
		}
		target = DeclarationIdentity{
			Kind:             DeclarationKindEnvironmentInput,
			EnvironmentInput: id,
		}
		targetLifecycle = record.lifecycle
	default:
		return nil, errInvalidModelTopology
	}
	deprecated := targetDeprecatedDuringMigration(p.application.release, sourceLifecycle, targetLifecycle)
	replacement := &DeclarationReplacement{
		Target:                          target,
		Presentation:                    presentation,
		TargetDeprecatedDuringMigration: deprecated,
	}
	return replacement, nil
}

func (p *projectionSource) projectRelation(relation declarationReplacementRecord) (*DeclarationReplacement, error) {
	lifecycle, err := p.replacementLifecycle(relation.source)
	if err != nil {
		return nil, err
	}
	return p.projectReplacement(relation.target, lifecycle)
}

func (p *projectionSource) genericReplacement(source declarationReplacementIdentity, lifecycle ReleaseLifecycle) (*DeclarationReplacement, bool, error) {
	relation, present := p.records.replacementFor(source)
	if !present {
		return nil, false, nil
	}
	replacement, err := p.projectReplacement(relation.target, lifecycle)
	if err != nil {
		return nil, false, err
	}
	return replacement, true, nil
}

func (p *projectionSource) commandEntryReplacement(record commandEntryRecord) (*DeclarationReplacement, bool, error) {
	if target, present := record.Replacement(); present {
		replacement, err := p.explicitCommandReplacement(record, target)
		if err != nil {
			return nil, false, err
		}
		return replacement, true, nil
	}
	identity := commandEntryReplacementIdentity(record.meta.id)
	return p.genericReplacement(identity, record.lifecycle)
}

func (p *projectionSource) explicitCommandReplacement(record commandEntryRecord, targetID CommandEntryID) (*DeclarationReplacement, error) {
	target, ok := p.commandEntry(targetID)
	if !ok {
		return nil, errInvalidModelTopology
	}
	presentation, err := p.commandReplacementPresentation(target)
	if err != nil {
		return nil, err
	}
	identity := DeclarationIdentity{
		Kind:         DeclarationKindCommandEntry,
		CommandEntry: targetID,
	}
	deprecated := targetDeprecatedDuringMigration(p.application.release, record.lifecycle, target.lifecycle)
	replacement := &DeclarationReplacement{
		Target:                          identity,
		Presentation:                    presentation,
		TargetDeprecatedDuringMigration: deprecated,
	}
	return replacement, nil
}

func (p *projectionSource) actionEntryReplacement(record actionEntryRecord) (*DeclarationReplacement, bool, error) {
	targetID, present := record.Replacement()
	if !present {
		return nil, false, nil
	}
	target, ok := p.actionEntry(targetID)
	if !ok {
		return nil, false, errInvalidModelTopology
	}
	presentation, err := p.actionEntryReplacementPresentation(target)
	if err != nil {
		return nil, false, err
	}
	identity := DeclarationIdentity{
		Kind:        DeclarationKindActionEntry,
		ActionEntry: targetID,
	}
	deprecatedDuringMigration := targetDeprecatedDuringMigration(p.application.release, record.lifecycle, target.lifecycle)
	replacement := &DeclarationReplacement{
		Target:                          identity,
		Presentation:                    presentation,
		TargetDeprecatedDuringMigration: deprecatedDuringMigration,
	}
	return replacement, true, nil
}

func (p *projectionSource) domainEntryReplacement(record domainEntryRecord) (*DeclarationReplacement, bool, error) {
	targetID, present := record.Replacement()
	if !present {
		return nil, false, nil
	}
	target, ok := p.domainEntry(targetID)
	if !ok {
		return nil, false, errInvalidModelTopology
	}
	presentation, err := p.domainReplacementPresentation(target)
	if err != nil {
		return nil, false, err
	}
	identity := DeclarationIdentity{
		Kind:             DeclarationKindValueDomainEntry,
		ValueDomainEntry: targetID,
	}
	deprecatedDuringMigration := targetDeprecatedDuringMigration(p.application.release, record.lifecycle, target.lifecycle)
	replacement := &DeclarationReplacement{
		Target:                          identity,
		Presentation:                    presentation,
		TargetDeprecatedDuringMigration: deprecatedDuringMigration,
	}
	return replacement, true, nil
}

func (p *projectionSource) replacementLifecycle(identity declarationReplacementIdentity) (ReleaseLifecycle, error) {
	switch identity.Kind() {
	case declarationReplacementKindCommandEntry:
		id := identity.CommandEntry()
		record, ok := p.commandEntry(id)
		if !ok {
			return ReleaseLifecycle{}, errInvalidModelTopology
		}
		return record.lifecycle, nil
	case declarationReplacementKindFlag:
		id := identity.Flag()
		record, ok := p.flag(id)
		if !ok {
			return ReleaseLifecycle{}, errInvalidModelTopology
		}
		return record.lifecycle, nil
	case declarationReplacementKindFlagSpelling:
		id := identity.FlagSpelling()
		record, ok := p.flagSpelling(id)
		if !ok {
			return ReleaseLifecycle{}, errInvalidModelTopology
		}
		return record.lifecycle, nil
	case declarationReplacementKindArgumentForm:
		id := identity.ArgumentForm()
		record, ok := p.argumentForm(id)
		if !ok {
			return ReleaseLifecycle{}, errInvalidModelTopology
		}
		return record.lifecycle, nil
	case declarationReplacementKindArgumentTerm:
		id := identity.ArgumentTerm()
		record, ok := p.argumentTerm(id)
		if !ok {
			return ReleaseLifecycle{}, errInvalidModelTopology
		}
		return record.lifecycle, nil
	case declarationReplacementKindEnvironmentInput:
		id := identity.EnvironmentInput()
		record, ok := p.environmentInput(id)
		if !ok {
			return ReleaseLifecycle{}, errInvalidModelTopology
		}
		return record.lifecycle, nil
	default:
		return ReleaseLifecycle{}, errInvalidModelTopology
	}
}

func (p *projectionSource) actionEntryReplacementPresentation(record actionEntryRecord) (string, error) {
	if grammar, ok := p.actionCommandGrammar[record.meta.id]; ok {
		return grammar.name, nil
	}
	if grammar, ok := p.actionFlagGrammar[record.meta.id]; ok {
		return grammar.text, nil
	}
	return "", errInvalidModelTopology
}

func (p *projectionSource) domainReplacementPresentation(record domainEntryRecord) (string, error) {
	if record.Kind() == domainEntryKindCanonical {
		return record.name, nil
	}
	canonicalID := record.Canonical()
	canonical, ok := p.domainEntry(canonicalID)
	if !ok {
		return "", errInvalidModelTopology
	}
	if canonical.Kind() != domainEntryKindCanonical {
		return "", errInvalidModelTopology
	}
	return canonical.name, nil
}

func (p *projectionSource) commandReplacementPresentation(record commandEntryRecord) (string, error) {
	grammar := p.entryGrammar[record.meta.id]
	if grammar.kind == CommandEntryCanonical {
		path, ok := p.commandPaths[record.target]
		if !ok {
			return "", errInvalidModelTopology
		}
		return strings.Join(path, " "), nil
	}
	parent, ok := p.commandPaths[record.parent]
	if !ok {
		return "", errInvalidModelTopology
	}
	extendedPath := slices.Clone(parent)
	extendedPath = append(extendedPath, grammar.name)
	return strings.Join(extendedPath, " "), nil
}
