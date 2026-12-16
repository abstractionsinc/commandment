package cli

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"
)

// Release attaches lifecycle to this exact flag-spelling declaration and returns the declaration
// for continued fluent authoring; lifecycle belongs to the declaration rather than the destination
// or replacement relation.
func (d FlagSpellingDeclaration[C, T]) Release(lifecycle ReleaseLifecycle) FlagSpellingDeclaration[C, T] {
	return configureFlagSpellingRelease(d, lifecycle)
}

// Release attaches lifecycle to this exact environment-input declaration and returns it for
// continued fluent authoring; lifecycle does not alter environment provenance or destination
// identity.
func (d EnvironmentInputDeclaration[C, T]) Release(lifecycle ReleaseLifecycle) EnvironmentInputDeclaration[C, T] {
	stageEnvironmentLifecycle(d.state, d.producer, lifecycle)
	return d
}

// Release attaches lifecycle to this prefix environment-input declaration.
func (d EnvironmentPrefixDeclaration[C, K, V]) Release(lifecycle ReleaseLifecycle) EnvironmentPrefixDeclaration[C, K, V] {
	stageEnvironmentLifecycle(d.state, d.producer, lifecycle)
	return d
}

// Release attaches lifecycle to this exact argument-form declaration and returns it for continued
// fluent authoring.
func (d ArgumentFormDeclaration[C]) Release(lifecycle ReleaseLifecycle) ArgumentFormDeclaration[C] {
	stageArgumentFormLifecycle(d.state, d.form, lifecycle)
	return d
}

// Release attaches lifecycle to this exact argument-literal declaration and returns it for
// continued fluent authoring.
func (d ArgumentLiteralDeclaration[C]) Release(lifecycle ReleaseLifecycle) ArgumentLiteralDeclaration[C] {
	stageArgumentTermLifecycle(d.state, d.term, lifecycle)
	return d
}

// Release attaches lifecycle to this exact finite-domain value declaration and returns it for
// continued fluent authoring.
func (d DomainValueDeclaration[T]) Release(lifecycle ReleaseLifecycle) DomainValueDeclaration[T] {
	d.use(func(_ *valueDomainState, entry *valueDomainEntry) { entry.lifecycle = lifecycle })
	return d
}

// Release attaches lifecycle to this exact finite-domain alias declaration and returns it for
// continued fluent authoring.
func (d DomainAliasDeclaration[T]) Release(lifecycle ReleaseLifecycle) DomainAliasDeclaration[T] {
	d.use(func(_ *valueDomainState, entry *valueDomainEntry) { entry.lifecycle = lifecycle })
	return d
}

// ReleaseScheme is the immutable reusable application authority for comparing release identifiers.
// Its zero value means lifecycle comparison is unavailable.
type ReleaseScheme struct {
	_     [0]func()
	state *releaseSchemeImpl
}

type releaseSchemes struct{}

// Release provides constructors for application release-comparison schemes.
var Release releaseSchemes

// SemVer returns a release scheme using strict semantic-version precedence; build metadata does not
// affect precedence and invalid versions are rejected when the scheme is validated.
func (releaseSchemes) SemVer(current string) ReleaseScheme {
	return compileSemVerReleaseScheme(current)
}

// Ordered returns a finite release scheme whose first argument is the current release and whose
// remaining arguments define the complete strict order by list position, not lexical comparison.
// The caller-owned order slice is copied.
func (releaseSchemes) Ordered(current string, order ...string) ReleaseScheme {
	return compileOrderedReleaseScheme(current, order)
}

// ReleaseLifecycle declares introduction, deprecation, and removal boundaries on one exact
// declaration. Reason is ordinary source-first localizable text and replacement identity is a
// separate relationship.
type ReleaseLifecycle struct {
	IntroducedIn string
	DeprecatedIn string
	RemovedIn    string
	Reason       string
}

// LifecycleState is the evaluated state of one declaration at a release selected by the applicable
// ReleaseScheme.
type LifecycleState uint8

const (
	// LifecycleStateUnknown means no evaluated lifecycle state is available.
	LifecycleStateUnknown LifecycleState = iota
	// LifecycleStateNotIntroduced applies before the declaration's IntroducedIn boundary.
	LifecycleStateNotIntroduced
	// LifecycleStateCurrent applies after introduction and before deprecation or removal.
	LifecycleStateCurrent
	// LifecycleStateDeprecated applies at or after DeprecatedIn and before RemovedIn.
	LifecycleStateDeprecated
	// LifecycleStateRemoved applies at or after RemovedIn.
	LifecycleStateRemoved
)

type releaseSchemeKind uint8

const (
	releaseSchemeInvalid releaseSchemeKind = iota
	releaseSchemeSemVer
	releaseSchemeOrdered
)

type releaseSchemeImpl struct {
	kind    releaseSchemeKind
	current string
	order   []string
	index   map[string]int
}

func compileSemVerReleaseScheme(current string) ReleaseScheme {
	impl := &releaseSchemeImpl{
		kind:    releaseSchemeSemVer,
		current: current,
	}
	scheme := ReleaseScheme{
		state: impl,
	}
	return scheme
}

func compileOrderedReleaseScheme(current string, order []string) ReleaseScheme {
	impl := &releaseSchemeImpl{
		kind:    releaseSchemeOrdered,
		current: current,
		order:   append([]string(nil), order...),
	}
	scheme := ReleaseScheme{
		state: impl,
	}
	return scheme
}

func compileRelease(scheme ReleaseScheme) (ReleaseScheme, error) {
	if scheme.state == nil {
		return ReleaseScheme{}, nil
	}

	switch scheme.state.kind {
	case releaseSchemeSemVer:
		if _, ok := parseSemVer(scheme.state.current); !ok {
			return ReleaseScheme{}, errInvalidReleaseScheme
		}

		impl := &releaseSchemeImpl{
			kind:    releaseSchemeSemVer,
			current: scheme.state.current,
		}
		releaseScheme := ReleaseScheme{
			state: impl,
		}
		return releaseScheme, nil

	case releaseSchemeOrdered:
		current := scheme.state.current
		order := append([]string(nil), scheme.state.order...)
		if current == "" {
			return ReleaseScheme{}, errInvalidReleaseScheme
		}
		if len(order) == 0 {
			return ReleaseScheme{}, errInvalidReleaseScheme
		}

		index := make(map[string]int, len(order))
		for position, release := range order {
			if release == "" {
				return ReleaseScheme{}, errInvalidReleaseScheme
			}
			if _, duplicate := index[release]; duplicate {
				return ReleaseScheme{}, errInvalidReleaseScheme
			}
			index[release] = position
		}
		if _, ok := index[current]; !ok {
			return ReleaseScheme{}, errInvalidReleaseScheme
		}

		impl := &releaseSchemeImpl{
			kind:    releaseSchemeOrdered,
			current: current,
			order:   order,
			index:   index,
		}
		releaseScheme := ReleaseScheme{
			state: impl,
		}
		return releaseScheme, nil

	default:
		return ReleaseScheme{}, errInvalidReleaseScheme
	}
}

func (s ReleaseScheme) valid() bool {
	if s.state == nil {
		return false
	}
	return s.state.kind == releaseSchemeSemVer || s.state.kind == releaseSchemeOrdered
}

func (s ReleaseScheme) current() string {
	if !s.valid() {
		return ""
	}
	return s.state.current
}

func (s *releaseSchemeImpl) resolveOrder(release string) (releaseOrderValue, error) {
	if release == "" {
		return releaseOrderValue{}, errInvalidRelease
	}
	switch s.kind {
	case releaseSchemeSemVer:
		version, ok := parseSemVer(release)
		if !ok {
			return releaseOrderValue{}, errInvalidRelease
		}
		result := releaseOrderValue{
			version: version,
		}
		return result, nil
	case releaseSchemeOrdered:
		ordinal, ok := s.index[release]
		if !ok {
			return releaseOrderValue{}, errInvalidRelease
		}
		result := releaseOrderValue{
			ordinal: ordinal,
		}
		return result, nil
	default:
		return releaseOrderValue{}, errInvalidRelease
	}
}

func (s ReleaseScheme) compareOrder(left, right releaseOrderValue) int {
	switch s.state.kind {
	case releaseSchemeOrdered:
		return cmp.Compare(left.ordinal, right.ordinal)
	case releaseSchemeSemVer:
		return compareSemVer(left.version, right.version)
	default:
		return 0
	}
}

func (s ReleaseScheme) compare(left, right string) (int, error) {
	if !s.valid() {
		return 0, errInvalidRelease
	}
	leftOrder, err := s.state.resolveOrder(left)
	if err != nil {
		return 0, err
	}
	rightOrder, err := s.state.resolveOrder(right)
	if err != nil {
		return 0, err
	}
	return s.compareOrder(leftOrder, rightOrder), nil
}

type releaseOrderValue struct {
	version semVer
	ordinal int
}

type lifecycleOrder struct {
	introduced releaseOrderValue
	deprecated releaseOrderValue
	removed    releaseOrderValue
}

type authoringLifecycleTarget interface {
	authoringLifecycleTarget()
}

type authoringEnvironmentLifecycleTarget struct {
	reference valueDirectiveRef
}

type authoringArgumentFormLifecycleTarget struct {
	reference argumentFormDraftRef
}

type authoringArgumentTermLifecycleTarget struct {
	reference argumentTermDraftRef
}

func (authoringEnvironmentLifecycleTarget) authoringLifecycleTarget() {}

func (authoringArgumentFormLifecycleTarget) authoringLifecycleTarget() {}

func (authoringArgumentTermLifecycleTarget) authoringLifecycleTarget() {}

func (s *staticAcceptance) stageLifecycles() error {
	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		if record.kind != declarationRecordLifecycleDirective {
			continue
		}
		directive := s.plan.draft.lifecycleDirectives.entries[record.familyIndex].value
		position := s.plan.positionFor(index)
		lifecycle := directive.lifecycle
		targetIndex, indexed := s.plan.lifecycleTargetIndex(directive.target)
		if !indexed {
			return errStaticDeclarationRejected
		}
		switch directive.target.(type) {
		case authoringEnvironmentLifecycleTarget:
			slot := s.mustSlot(targetIndex)
			if !slot.environment.id.present() {
				panic("cli: lifecycle target environment identity is unavailable")
			}
			s.candidate.EnvironmentInputLifecycle(slot.environment, lifecycle, position)
		case authoringArgumentFormLifecycleTarget:
			slot := s.mustSlot(targetIndex)
			if !slot.argumentForm.id.present() {
				panic("cli: lifecycle target argument-form identity is unavailable")
			}
			s.candidate.ArgumentFormLifecycle(slot.argumentForm, lifecycle, position)
		case authoringArgumentTermLifecycleTarget:
			slot := s.mustSlot(targetIndex)
			if !slot.argumentTerm.id.present() {
				panic("cli: lifecycle target argument-term identity is unavailable")
			}
			s.candidate.ArgumentTermLifecycle(slot.argumentTerm, lifecycle, position)
		default:
			return errStaticDeclarationRejected
		}
	}
	return nil
}

// validateLifecycleLexicalCollisions joins declaration lifecycle authority to
// the shared complete-token ownership proof. The proof retains the canonical
// declaration path, effective profile branches and active lifecycle intervals,
// so inherited declarations are not flattened into a descendant profile.
func validateLifecycleLexicalCollisions(scheme ReleaseScheme, input declarationRecordInput, model grammarModel, deferredNamespace CommandID) []rejection {
	ranks, rankRejections := lifecycleBoundaryRanks(scheme, input)
	if len(rankRejections) != 0 {
		return rankRejections
	}
	rejections := validateDeclaredLifecycleIntervals(scheme, input, model, ranks)
	index := newOwnershipIndex(model, input, scheme, ranks)
	lexicalRejections := validateLexicalOwnership(index, nil, deferredNamespace)
	rejections = append(rejections, lexicalRejections...)
	clusterRejections := validateInitialClusterOwnership(index, deferredNamespace)
	rejections = append(rejections, clusterRejections...)
	return normalizeRejections(rejections)
}

// validateDeclaredLifecycleIntervals retains the established rejection for an
// invalid normalization or an empty declaration interval. Ownership facts are
// derived only from valid declarations; these rejections close the acceptance
// decision before collision proof is observed.
func validateDeclaredLifecycleIntervals(scheme ReleaseScheme, input declarationRecordInput, model grammarModel, ranks map[string]int64) []rejection {
	var rejections []rejection
	add := func(life ReleaseLifecycle, position declarationPosition, subject uint64) {
		if _, ok := acceptanceLifecycleInterval(life, ranks); ok {
			return
		}
		rejections = append(rejections, rejection{
			Kind:    rejectionInvalidLifecycleInterval,
			Order:   uint64(position),
			Subject: subject,
		})
	}
	index := newOwnershipIndex(model, input, scheme, ranks)
	canonical := make(map[CommandID]ReleaseLifecycle)
	for target, entry := range index.canonical {
		if life, ok := index.entryLife[entry.id]; ok {
			canonical[target] = life
		}
	}
	for _, entry := range model.commandEntries {
		life, ok := index.entryLife[entry.id]
		if !ok {
			continue
		}
		if entry.kind != CommandEntryCanonical {
			life = commandTargetRecognitionLifecycle(scheme, entry.parent, entry.target, life, canonical, index.parents)
		}
		add(life, entry.position, 1<<32|uint64(entry.id))
	}
	for _, record := range input.ActionEntries {
		add(record.lifecycle, record.meta.position, 2<<32|uint64(record.meta.id))
	}
	for _, record := range input.Flags {
		add(record.lifecycle, record.meta.position, 3<<32|uint64(record.meta.id))
	}
	for _, record := range input.FlagSpellings {
		add(record.lifecycle, record.meta.position, 4<<32|uint64(record.meta.id))
	}
	flagLife := make(map[FlagID]ReleaseLifecycle, len(input.Flags))
	for _, record := range input.Flags {
		flagLife[record.meta.id] = record.lifecycle
	}
	for _, record := range input.FlagSpellings {
		if life, ok := flagLife[record.flag]; ok {
			combined := intersectReleaseLifecycles(scheme, life, record.lifecycle)
			add(combined, record.meta.position, 4<<32|uint64(record.meta.id))
		}
	}
	for _, record := range input.ArgumentForms {
		add(record.lifecycle, record.meta.position, 5<<32|uint64(record.meta.id))
	}
	for _, record := range input.ArgumentTerms {
		add(record.lifecycle, record.meta.position, 6<<32|uint64(record.meta.id))
	}
	for _, command := range inputCommands(model, index) {
		for _, branch := range index.scopeBranches(command) {
			if !branch.dialect.commandNormalization.valid() {
				rejections = append(rejections, rejection{
					Kind: rejectionInvalidNormalization,
				})
			}
			if !branch.dialect.flagNormalization.valid() {
				rejections = append(rejections, rejection{
					Kind: rejectionInvalidNormalization,
				})
			}
		}
	}
	return normalizeRejections(rejections)
}

func lifecycleBoundaryRanks(scheme ReleaseScheme, input declarationRecordInput) (map[string]int64, []rejection) {
	set := make(map[string]struct{})
	add := func(l ReleaseLifecycle) {
		if l.IntroducedIn != "" {
			set[l.IntroducedIn] = struct{}{}
		}
		if l.RemovedIn != "" {
			set[l.RemovedIn] = struct{}{}
		}
	}
	for _, r := range input.CommandEntries {
		add(r.lifecycle)
	}
	for _, r := range input.ActionEntries {
		add(r.lifecycle)
	}
	for _, r := range input.Flags {
		add(r.lifecycle)
	}
	for _, r := range input.FlagSpellings {
		add(r.lifecycle)
	}
	for _, r := range input.ArgumentForms {
		add(r.lifecycle)
	}
	for _, r := range input.ArgumentTerms {
		add(r.lifecycle)
	}
	if len(set) == 0 {
		return map[string]int64{}, nil
	}
	if !scheme.valid() {
		failure := rejection{
			Kind: rejectionInvalidLifecycleInterval,
		}
		return nil, []rejection{failure}
	}
	values := make([]string, 0, len(set))
	orders := make(map[string]releaseOrderValue, len(set))
	for value := range set {
		order, err := scheme.state.resolveOrder(value)
		if err != nil {
			failure := rejection{
				Kind: rejectionInvalidLifecycleInterval,
			}
			return nil, []rejection{failure}
		}
		orders[value] = order
		values = append(values, value)
	}
	compareValues := func(left, right string) int {
		leftOrder := orders[left]
		rightOrder := orders[right]
		return scheme.compareOrder(leftOrder, rightOrder)
	}
	slices.SortFunc(values, compareValues)
	ranks := make(map[string]int64, len(values))
	var rank int64
	for i, value := range values {
		if i == 0 {
			rank = 1
		} else if scheme.compareOrder(orders[values[i-1]], orders[value]) != 0 {
			rank++
		}
		ranks[value] = rank
	}
	return ranks, nil
}

func acceptanceLifecycleInterval(l ReleaseLifecycle, ranks map[string]int64) (lifecycleInterval, bool) {
	var interval lifecycleInterval
	if l.IntroducedIn != "" {
		interval.Start, interval.HasStart = ranks[l.IntroducedIn], true
	}
	if l.RemovedIn != "" {
		interval.End, interval.HasEnd = ranks[l.RemovedIn], true
	}
	return interval, interval.Valid()
}

// commandTargetRecognitionLifecycle narrows a lexical entry by every
// canonical command on its target path. For an alias that path has one step.
func commandTargetRecognitionLifecycle(scheme ReleaseScheme, owner, target CommandID, life ReleaseLifecycle, canonical map[CommandID]ReleaseLifecycle, parents map[CommandID]CommandID) ReleaseLifecycle {
	for current := target; current.present() && current != owner; current = parents[current] {
		life = intersectReleaseLifecycles(scheme, life, canonical[current])
	}
	return life
}

func intersectReleaseLifecycles(scheme ReleaseScheme, left, right ReleaseLifecycle) ReleaseLifecycle {
	if right == (ReleaseLifecycle{}) {
		return left
	}
	if left == (ReleaseLifecycle{}) {
		return right
	}
	result := left
	if result.IntroducedIn == "" {
		result.IntroducedIn = right.IntroducedIn
	} else if right.IntroducedIn != "" && releaseAfter(scheme, right.IntroducedIn, result.IntroducedIn) {
		result.IntroducedIn = right.IntroducedIn
	}
	if result.RemovedIn == "" {
		result.RemovedIn = right.RemovedIn
	} else if right.RemovedIn != "" && releaseBefore(scheme, right.RemovedIn, result.RemovedIn) {
		result.RemovedIn = right.RemovedIn
	}
	// Deprecation is presentation state, not active-interval ownership. Preserve
	// the later applicable marker when both declarations carry one.
	if result.DeprecatedIn == "" {
		result.DeprecatedIn = right.DeprecatedIn
	} else if right.DeprecatedIn != "" && releaseAfter(scheme, right.DeprecatedIn, result.DeprecatedIn) {
		result.DeprecatedIn = right.DeprecatedIn
	}
	return result
}

func releaseAfter(scheme ReleaseScheme, left, right string) bool {
	if right == "" {
		return left != ""
	}
	cmp, err := scheme.compare(left, right)
	return err == nil && cmp > 0
}

func releaseBefore(scheme ReleaseScheme, left, right string) bool {
	if right == "" {
		return false
	}
	cmp, err := scheme.compare(left, right)
	return err == nil && cmp < 0
}

var (
	errInvalidReleaseScheme = errors.New("semantic: invalid release scheme")
	errInvalidRelease       = errors.New("semantic: invalid release")
	errInvalidLifecycle     = errors.New("semantic: invalid release lifecycle")
)

const semVerCorePartCount = 3

func resolveLifecycle(scheme ReleaseScheme, lifecycle ReleaseLifecycle) (lifecycleOrder, error) {
	if lifecycle == (ReleaseLifecycle{}) {
		return lifecycleOrder{}, nil
	}
	if !scheme.valid() {
		return lifecycleOrder{}, errInvalidLifecycle
	}
	var order lifecycleOrder
	if lifecycle.IntroducedIn != "" {
		introduced, err := scheme.state.resolveOrder(lifecycle.IntroducedIn)
		if err != nil {
			return lifecycleOrder{}, errInvalidLifecycle
		}
		order.introduced = introduced
	}
	if lifecycle.DeprecatedIn != "" {
		deprecated, err := scheme.state.resolveOrder(lifecycle.DeprecatedIn)
		if err != nil {
			return lifecycleOrder{}, errInvalidLifecycle
		}
		order.deprecated = deprecated
	}
	if lifecycle.RemovedIn != "" {
		removed, err := scheme.state.resolveOrder(lifecycle.RemovedIn)
		if err != nil {
			return lifecycleOrder{}, errInvalidLifecycle
		}
		order.removed = removed
	}
	if lifecycle.IntroducedIn != "" && lifecycle.DeprecatedIn != "" {
		if scheme.compareOrder(order.introduced, order.deprecated) > 0 {
			return lifecycleOrder{}, errInvalidLifecycle
		}
	}
	if lifecycle.IntroducedIn != "" && lifecycle.RemovedIn != "" {
		if scheme.compareOrder(order.introduced, order.removed) >= 0 {
			return lifecycleOrder{}, errInvalidLifecycle
		}
	}
	if lifecycle.DeprecatedIn != "" && lifecycle.RemovedIn != "" {
		if scheme.compareOrder(order.deprecated, order.removed) >= 0 {
			return lifecycleOrder{}, errInvalidLifecycle
		}
	}
	return order, nil
}

func validateLifecycle(scheme ReleaseScheme, lifecycle ReleaseLifecycle) error {
	_, err := resolveLifecycle(scheme, lifecycle)
	return err
}

type commandPathStep struct {
	command   CommandID
	name      string
	lifecycle ReleaseLifecycle
	hidden    bool
}

type commandPath struct {
	rootHidden bool
	steps      []commandPathStep
}

func (p commandPath) lifecycle(scheme ReleaseScheme) ReleaseLifecycle {
	var lifecycle ReleaseLifecycle
	for _, step := range p.steps {
		lifecycle = intersectEffectiveReleaseLifecycles(scheme, lifecycle, step.lifecycle)
	}
	return lifecycle
}

func (p commandPath) visible(visibility ReferenceVisibility) bool {
	if visibility != ReferenceVisibilityPublic {
		return true
	}
	if p.rootHidden {
		return false
	}
	for _, step := range p.steps {
		if step.hidden {
			return false
		}
	}
	return true
}

func (p commandPath) projectionState(scheme ReleaseScheme, visibility ReferenceVisibility) commandPathProjection {
	lifecycle := p.lifecycle(scheme)
	visible := p.visible(visibility)
	state := commandPathProjection{
		lifecycle: lifecycle,
		visible:   visible,
	}
	return state
}

func (p commandPath) names() []string {
	if len(p.steps) == 0 {
		return nil
	}
	names := make([]string, len(p.steps))
	for i, step := range p.steps {
		names[i] = step.name
	}
	return names
}

func (p commandPath) commands() []CommandID {
	if len(p.steps) == 0 {
		return nil
	}
	commands := make([]CommandID, len(p.steps))
	for i, step := range p.steps {
		commands[i] = step.command
	}
	return commands
}

func canonicalGrammarEntry(grammar grammarView, parent, target CommandID) (commandEntryGrammar, bool) {
	var canonical commandEntryGrammar
	var found bool
	for _, entry := range grammar.CommandEntries(parent) {
		if entry.kind != CommandEntryCanonical || entry.target != target {
			continue
		}
		if found {
			return commandEntryGrammar{}, false
		}
		canonical = entry
		found = true
	}
	return canonical, found
}

func walkCommandPath(ancestor, target CommandID, lookupCommand func(CommandID) (commandRecord, bool), lookupCanonical func(parent, target CommandID) (commandEntryGrammar, bool), lookupEntry func(CommandEntryID) (commandEntryRecord, bool)) (commandPath, error) {
	if !ancestor.present() || !target.present() {
		return commandPath{}, errInvalidModelTopology
	}
	ancestorRecord, ok := lookupCommand(ancestor)
	if !ok {
		return commandPath{}, errInvalidModelTopology
	}
	path := commandPath{
		rootHidden: ancestorRecord.presentation.hidden,
	}
	if ancestor == target {
		return path, nil
	}

	seen := make(map[CommandID]struct{})
	var steps []commandPathStep
	current := target
	for current != ancestor {
		if _, duplicate := seen[current]; duplicate {
			return commandPath{}, errInvalidModelTopology
		}
		seen[current] = struct{}{}

		command, ok := lookupCommand(current)
		if !ok {
			return commandPath{}, errInvalidModelTopology
		}
		parent, ok := command.Parent()
		if !ok {
			return commandPath{}, errInvalidModelTopology
		}

		canonical, found := lookupCanonical(parent, current)
		if !found {
			return commandPath{}, errInvalidModelTopology
		}
		entry, ok := lookupEntry(canonical.id)
		if !ok {
			return commandPath{}, errInvalidModelTopology
		}
		step := commandPathStep{
			command:   current,
			name:      canonical.name,
			lifecycle: entry.lifecycle,
			hidden:    command.presentation.hidden,
		}
		steps = append(steps, step)
		current = parent
	}
	slices.Reverse(steps)
	path.steps = steps
	return path, nil
}

func (m *model) commandPath(grammar grammarView, ancestor, target CommandID) (commandPath, error) {
	if m == nil {
		return commandPath{}, errInvalidModelTopology
	}
	if !m.Valid() {
		return commandPath{}, errInvalidModelTopology
	}
	if grammar == nil {
		return commandPath{}, errInvalidModelTopology
	}
	lookupCanonical := func(parent, target CommandID) (commandEntryGrammar, bool) {
		return canonicalGrammarEntry(grammar, parent, target)
	}
	return walkCommandPath(ancestor, target, m.Command, lookupCanonical, m.CommandEntry)
}

func intersectEffectiveReleaseLifecycles(scheme ReleaseScheme, left, right ReleaseLifecycle) ReleaseLifecycle {
	result := ReleaseLifecycle{}
	result.IntroducedIn = laterReleaseBoundary(scheme, left.IntroducedIn, right.IntroducedIn)
	result.RemovedIn = earlierReleaseEndBoundary(scheme, left.RemovedIn, right.RemovedIn)
	result.DeprecatedIn = laterReleaseBoundary(scheme, left.DeprecatedIn, right.DeprecatedIn)
	if result.DeprecatedIn != "" && result.RemovedIn != "" {
		if cmp, err := scheme.compare(result.DeprecatedIn, result.RemovedIn); err == nil && cmp >= 0 {
			result.DeprecatedIn = ""
		}
	}
	return result
}

func laterReleaseBoundary(scheme ReleaseScheme, left, right string) string {
	if left == "" {
		return right
	}
	if right == "" {
		return left
	}
	if cmp, err := scheme.compare(left, right); err == nil && cmp < 0 {
		return right
	}
	return left
}

func earlierReleaseEndBoundary(scheme ReleaseScheme, left, right string) string {
	if left == "" {
		return right
	}
	if right == "" {
		return left
	}
	if cmp, err := scheme.compare(left, right); err == nil && cmp > 0 {
		return right
	}
	return left
}

func evaluateLifecycle(scheme ReleaseScheme, lifecycle ReleaseLifecycle, release string) (LifecycleState, error) {
	boundaries, err := resolveLifecycle(scheme, lifecycle)
	if err != nil {
		return LifecycleStateUnknown, err
	}
	valid := scheme.valid()
	if release == "" {
		switch {
		case valid:
			release = scheme.state.current
		case lifecycle == (ReleaseLifecycle{}):
			return LifecycleStateCurrent, nil
		default:
			return LifecycleStateUnknown, errInvalidLifecycle
		}
	}
	if !valid {
		return LifecycleStateUnknown, errInvalidReleaseScheme
	}
	resolved, err := scheme.state.resolveOrder(release)
	if err != nil {
		return LifecycleStateUnknown, err
	}
	if lifecycle.IntroducedIn != "" {
		comparison := scheme.compareOrder(resolved, boundaries.introduced)
		if comparison < 0 {
			return LifecycleStateNotIntroduced, nil
		}
	}
	if lifecycle.RemovedIn != "" {
		comparison := scheme.compareOrder(resolved, boundaries.removed)
		if comparison >= 0 {
			return LifecycleStateRemoved, nil
		}
	}
	if lifecycle.DeprecatedIn != "" {
		comparison := scheme.compareOrder(resolved, boundaries.deprecated)
		if comparison >= 0 {
			return LifecycleStateDeprecated, nil
		}
	}
	return LifecycleStateCurrent, nil
}

type semVer struct {
	major uint64
	minor uint64
	patch uint64
	pre   []semVerIdentifier
}

type semVerIdentifier struct {
	text    string
	numeric bool
	number  uint64
}

func parseSemVer(value string) (semVer, bool) {
	var result semVer
	if value == "" || strings.HasPrefix(value, "v") {
		return result, false
	}
	coreAndPre, build, hasBuild := strings.Cut(value, "+")
	if hasBuild {
		if build == "" || !validDotIdentifiers(build) {
			return result, false
		}
	}
	core, pre, hasPre := strings.Cut(coreAndPre, "-")
	if hasPre && pre == "" {
		return result, false
	}
	parts := strings.Split(core, ".")
	if len(parts) != semVerCorePartCount {
		return result, false
	}
	var ok bool
	if result.major, ok = parseCoreNumber(parts[0]); !ok {
		return semVer{}, false
	}
	if result.minor, ok = parseCoreNumber(parts[1]); !ok {
		return semVer{}, false
	}
	if result.patch, ok = parseCoreNumber(parts[2]); !ok {
		return semVer{}, false
	}
	if pre == "" {
		return result, true
	}
	for part := range strings.SplitSeq(pre, ".") {
		if part == "" || !validIdentifier(part) {
			return semVer{}, false
		}
		identifier := semVerIdentifier{
			text: part,
		}
		if allDigits(part) {
			if len(part) > 1 && part[0] == '0' {
				return semVer{}, false
			}
			n, err := strconv.ParseUint(part, 10, 64)
			if err != nil {
				return semVer{}, false
			}
			identifier.numeric = true
			identifier.number = n
		}
		result.pre = append(result.pre, identifier)
	}
	return result, true
}

func parseCoreNumber(value string) (uint64, bool) {
	if value == "" {
		return 0, false
	}
	if len(value) > 1 && value[0] == '0' {
		return 0, false
	}
	if !allDigits(value) {
		return 0, false
	}
	n, err := strconv.ParseUint(value, 10, 64)
	return n, err == nil
}

func validDotIdentifiers(value string) bool {
	for part := range strings.SplitSeq(value, ".") {
		if part == "" || !validIdentifier(part) {
			return false
		}
	}
	return true
}

func validIdentifier(value string) bool {
	for i := range len(value) {
		b := value[i]
		digit := b >= '0' && b <= '9'
		upper := b >= 'A' && b <= 'Z'
		lower := b >= 'a' && b <= 'z'
		if !digit && !upper && !lower && b != '-' {
			return false
		}
	}
	return value != ""
}

func allDigits(value string) bool {
	if value == "" {
		return false
	}
	for i := range len(value) {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

func compareSemVer(left, right semVer) int {
	if cmp := cmp.Compare(left.major, right.major); cmp != 0 {
		return cmp
	}
	if cmp := cmp.Compare(left.minor, right.minor); cmp != 0 {
		return cmp
	}
	if cmp := cmp.Compare(left.patch, right.patch); cmp != 0 {
		return cmp
	}
	if len(left.pre) == 0 && len(right.pre) == 0 {
		return 0
	}
	if len(left.pre) == 0 {
		return 1
	}
	if len(right.pre) == 0 {
		return -1
	}
	limit := min(len(right.pre), len(left.pre))
	for i := range limit {
		l, r := left.pre[i], right.pre[i]
		if l.numeric && r.numeric {
			if cmp := cmp.Compare(l.number, r.number); cmp != 0 {
				return cmp
			}
			continue
		}
		if l.numeric != r.numeric {
			if l.numeric {
				return -1
			}
			return 1
		}
		if l.text < r.text {
			return -1
		}
		if l.text > r.text {
			return 1
		}
	}
	return cmp.Compare(len(left.pre), len(right.pre))
}

// targetDeprecatedDuringMigration classifies one shared release-lifecycle
// interval relation used by schema, reference and inspection projections.
func targetDeprecatedDuringMigration(scheme ReleaseScheme, source, target ReleaseLifecycle) bool {
	if !scheme.valid() || target.DeprecatedIn == "" {
		return false
	}
	start := source.DeprecatedIn
	if start == "" {
		start = source.RemovedIn
	}
	if start == "" {
		return false
	}
	cmpStart, err := scheme.compare(target.DeprecatedIn, start)
	if err != nil || cmpStart < 0 {
		return false
	}
	if source.RemovedIn == "" {
		return true
	}
	cmpEnd, err := scheme.compare(target.DeprecatedIn, source.RemovedIn)
	return err == nil && cmpEnd <= 0
}
