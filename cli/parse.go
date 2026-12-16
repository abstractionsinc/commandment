package cli

import (
	"context"
	"maps"
	"slices"
	"strings"
)

type grammarTokenIndex struct {
	index int
	set   bool
}

func grammarTokenAt(index int) grammarTokenIndex {
	if index < 0 {
		panic("invocation: negative grammar token index")
	}
	token := grammarTokenIndex{
		index: index,
		set:   true,
	}
	return token
}

func (i grammarTokenIndex) present() bool { return i.set }

func (i grammarTokenIndex) value() (int, bool) { return i.index, i.set }

type grammarScanMode uint8

const (
	grammarScanComplete grammarScanMode = iota
	grammarScanPrefix
	grammarScanStreaming
)

type tokenScanFlow uint8

const (
	tokenScanFallThrough tokenScanFlow = iota
	tokenScanContinue
	tokenScanStop
)

type grammarDemands struct {
	namespace grammarNamespaceDemandFunc
	condition grammarConditionDemandFunc
	defaults  grammarDefaultDemandFunc
}

// standardGrammarDemands is immutable package data; callers copy it before customization.
var standardGrammarDemands = grammarDemands{ //nolint:gochecknoglobals // Intentional immutable package data.
	namespace: (*branch).namespace,
	condition: (*branch).evaluateGrammarCondition,
	defaults:  (*branch).evaluateDefaultCondition,
}

func analyzeCommittedGrammar(ctx context.Context, operation *invocation) (grammarResult, error) {
	if operation == nil || operation.analysis == nil {
		panic("invocation: nil committed grammar operation")
	}
	settled, err := settleInputRange(ctx, operation, 0, len(operation.analysis.args), grammarTokenIndex{}, true)
	if err != nil {
		return grammarResult{}, err
	}
	if settled.supplyBlocked != nil {
		return *settled.supplyBlocked, nil
	}
	input := ownedGrammarInput(operation.analysis, len(operation.analysis.args))
	result := operation.analysis.analyze(ctx, operation, input, standardGrammarDemands, (*branch).language)
	operation.EnableShortcutDefaults()
	return result, nil
}

func analyzeGrammarPrefix(ctx context.Context, operation *invocation, argument int, demands grammarDemands) grammarPrefixResult {
	if operation == nil {
		panic("invocation: nil operation")
	}
	args := operation.Args()
	if argument < 0 || argument > len(args) {
		panic("invocation: grammar prefix argument out of range")
	}
	input := ownedGrammarInput(operation.analysis, argument)
	return analyzeGrammarPrefixArguments(ctx, operation, input, grammarTokenIndex{}, demands)
}

// analyzeGrammarArgumentsPrefix evaluates a detached provisional argument
// prefix. Completion may supply skipArgument when one cursor-owned incomplete
// token must remain structurally unowned while later fixed input is settled.
func analyzeGrammarArgumentsPrefix(ctx context.Context, operation *invocation, input scannerInput, skipArgument grammarTokenIndex, demands grammarDemands) grammarPrefixResult {
	if operation == nil {
		panic("invocation: nil operation")
	}
	seed := operation.analysis.dependencySnapshot()
	defer operation.analysis.replaceDependencyValues(seed)
	if skipped, present := skipArgument.value(); present && skipped >= len(input.args) {
		skipArgument = grammarTokenIndex{}
	}
	return analyzeGrammarPrefixArguments(ctx, operation, input, skipArgument, demands)
}

// analyzeGrammarCompletionTail consumes the complete operation argument stream
// while leaving one incomplete cursor argument unowned. It exists so Completion
// can settle fixed input that follows the cursor through the ordinary recognizer
// without relocating that fixed input ahead of residual user input. Final
// positional allocation remains deferred.
func analyzeGrammarCompletionTail(ctx context.Context, operation *invocation, cursorArgument int, demands grammarDemands) grammarPrefixResult {
	if operation == nil {
		panic("invocation: nil operation")
	}
	seed := operation.analysis.dependencySnapshot()
	defer operation.analysis.replaceDependencyValues(seed)
	args := operation.Args()
	if cursorArgument < 0 || cursorArgument >= len(args) {
		panic("invocation: completion cursor argument out of range")
	}
	input := ownedGrammarInput(operation.analysis, len(args))
	cursorToken := grammarTokenAt(cursorArgument)
	return analyzeGrammarPrefixArguments(ctx, operation, input, cursorToken, demands)
}

func analyzeGrammarPrefixArguments(ctx context.Context, operation *invocation, input scannerInput, skipArgument grammarTokenIndex, demands grammarDemands) grammarPrefixResult {
	scanner := newScanner(ctx, operation, operation.analysis, input, skipArgument, demands)
	scanner.scan(grammarScanPrefix)
	return scanner.snapshot()
}

func terminalMissingFlagValue(issues []grammarIssue) bool {
	for _, issue := range issues {
		if issue.Kind == grammarIssueMissingFlagValue {
			return true
		}
	}
	return false
}

type grammarRescan struct {
	token        grammarTokenIndex
	conditionLen int
}

// scannerInput binds the recognition sequence to actual input occurrences.
// A zero origin denotes synthetic recognition text, not an argv position.
type inputOccurrenceIdentity struct {
	serial   uint64
	response bool
}

func (id inputOccurrenceIdentity) valid() bool { return id.serial != 0 }

type scannerInputBinding struct {
	origin     originRef
	occurrence inputOccurrenceIdentity
}

func admittedScannerBinding(origin originRef) scannerInputBinding {
	if !origin.id.present() || !origin.occurrence.valid() {
		panic("cli: admitted input lacks identity")
	}
	binding := scannerInputBinding{
		origin:     origin,
		occurrence: origin.occurrence,
	}
	return binding
}

func (op *invocation) allocateInputOccurrence() inputOccurrenceIdentity {
	id := op.inputOccurrence.Add(1)
	if id == 0 {
		panic("cli: input occurrence identity exhausted")
	}
	occurrence := inputOccurrenceIdentity{
		serial: id,
	}
	return occurrence
}

func (op *invocation) syntheticScannerBinding() scannerInputBinding {
	occurrence := op.allocateInputOccurrence()
	binding := scannerInputBinding{
		occurrence: occurrence,
	}
	return binding
}

type scannerInput struct {
	args     []string
	bindings []scannerInputBinding
}

func ownedGrammarInput(analysis *branch, count int) scannerInput {
	if count < 0 || count > len(analysis.args) {
		panic("cli: invalid owned grammar input")
	}
	if count > len(analysis.provenance.argumentBindings) {
		panic("cli: invalid owned grammar input")
	}
	bindings := slices.Clone(analysis.provenance.argumentBindings[:count])
	args := slices.Clone(analysis.args[:count])
	input := scannerInput{
		args:     args,
		bindings: bindings,
	}
	return input
}

func (in *scannerInput) origin(index int) (originRef, bool) {
	if index < 0 || index >= len(in.bindings) {
		return originRef{}, false
	}
	origin := in.bindings[index].origin
	return origin, origin.id.present()
}

func (in *scannerInput) prefix(count int) scannerInput {
	args := slices.Clone(in.args[:count])
	bindings := slices.Clone(in.bindings[:count])
	owned := scannerInput{
		args:     args,
		bindings: bindings,
	}
	return owned
}

func (in *scannerInput) substitute(index int, text string, binding scannerInputBinding) {
	in.args[index] = text
	in.bindings[index] = binding
}

type grammarScanner struct {
	grammarSettlement

	scannerInput

	model  grammarView
	result grammarResult

	current             CommandID
	flagsEnabled        bool
	delegated           bool
	dashlessClosed      bool
	genericEndOfOptions grammarTokenIndex
	route               grammarRoute
	occurrences         map[FlagID]int
	argumentFrontier    argumentFrontier
	actionIncompatible  grammarTokenIndex
	ownershipCertain    bool
	pendingFlagValue    *flagOccurrence
	demandedNamespaces  map[CommandID]struct{}
	demandedDiscoveries map[discoverySlotKey]struct{}
	index               int
	rescan              grammarRescan
	skipArgument        grammarTokenIndex

	rootAvailabilityPending bool
	frontendExport          CommandID
	frontendPrefixCommitted bool
	frontendSelector        grammarTokenIndex
	frontendProfile         GrammarProfileID
	frontendProfileBoundary grammarTokenIndex
	frontendProfileInput    *flagOccurrence
	flagFrontier            selectedPathFlagFrontier
	flagFrontierValid       bool
}

func newScanner(ctx context.Context, operation *invocation, analysis *branch, input scannerInput, skipArgument grammarTokenIndex, demands grammarDemands) *grammarScanner {
	if operation == nil {
		panic("invocation: invalid grammar scanner input")
	}
	if analysis == nil {
		panic("invocation: invalid grammar scanner input")
	}
	if len(input.args) != len(input.bindings) {
		panic("invocation: invalid grammar scanner input")
	}
	model, ok := analysis.model.EffectiveGrammar()
	if !ok {
		panic("invocation: application model has no grammar")
	}
	settlement := grammarSettlement{
		ctx:       ctx,
		operation: operation,
		analysis:  analysis,
		demands:   demands,
	}
	root := model.Root()
	selection := commandSelection{
		Root:     root,
		Selected: root,
		Path:     []CommandID{root},
	}
	result := grammarResult{
		Selection: selection,
	}
	scanner := &grammarScanner{
		grammarSettlement: settlement,
		scannerInput:      input,
		model:             model,
		result:            result,
		current:           root,
		flagsEnabled:      true,
		route:             grammarRouteSelecting,
		ownershipCertain:  true,
		skipArgument:      skipArgument,
		frontendExport:    operation.input.frontendExport,
	}
	scanner.grammar = &scanner.result
	scanner.ensureOwnership()
	if operation.input.frontendExport.present() {
		// Recognize the root route before ordinary availability or profile
		// demand. A syntactic flag prefix does not select an application route.
		scanner.rootAvailabilityPending = true
	} else {
		scanner.settleRootAvailability()
		scanner.enterDelegationIfApplicable(model)
	}
	return scanner
}

func delegatedTermFor(view grammarView, command CommandID) (argumentTermGrammar, bool) {
	forms := view.ArgumentForms(command)
	if len(forms) != 1 {
		return argumentTermGrammar{}, false
	}
	terms := forms[0].Terms()
	if len(terms) != 1 || !terms[0].Delegated() {
		return argumentTermGrammar{}, false
	}
	return terms[0], true
}

func (s *grammarScanner) enterDelegationIfApplicable(view grammarView) {
	term, ok := delegatedTermFor(view, s.current)
	if !ok {
		return
	}
	s.flagsEnabled = false
	s.dashlessClosed = true
	if !term.PreferSubcommands() {
		s.delegated = true
		s.route = grammarRouteArguments
	}
}

func (s *grammarScanner) settleRootAvailability() {
	s.rootAvailabilityPending = false
	conditionTarget := commandConditionTarget(s.current)
	if enabled, settled := s.structuralAvailability(conditionTarget, grammarTokenIndex{}); !settled {
		s.ownershipCertain = false
	} else if !enabled {
		issue := grammarIssue{
			Kind: grammarIssueUnavailableCommand,

			Command:         s.current,
			ConditionTarget: conditionTarget,
		}
		s.appendIssue(issue)
		s.ownershipCertain = false
	}
}

// appendIssue applies the scanner-owned result and diagnostic limit together.
// The lower-level result helper remains for availability/settlement operations
// that legitimately own a different result or limit.
func (s *grammarScanner) appendIssue(issue grammarIssue) bool {
	return s.result.appendIssue(s.operation, issue)
}

func (s *grammarScanner) ensureOwnership() {
	s.result.input = s.scannerInput
	if len(s.result.Ownership) >= len(s.args) {
		return
	}
	start := len(s.result.Ownership)
	s.result.Ownership = append(s.result.Ownership, make([]tokenOwnership, len(s.args)-start)...)
	for index := start; index < len(s.args); index++ {
		s.result.Ownership[index].Origin = s.bindings[index].origin.id
	}
}

func cloneGrammarScannerResult(result grammarResult) grammarResult {
	cloned := grammarDemandSnapshot(result)
	if len(result.tokenOverrides) != 0 {
		cloned.tokenOverrides = make(map[int][]tokenObservation, len(result.tokenOverrides))
		for index, observations := range result.tokenOverrides {
			cloned.tokenOverrides[index] = append([]tokenObservation(nil), observations...)
		}
	}
	return cloned
}

func (s *grammarScanner) clone() *grammarScanner {
	cloned := *s
	cloned.scannerInput = s.scannerInput.prefix(len(s.args))
	cloned.result = cloneGrammarScannerResult(s.result)
	cloned.result.input = cloned.scannerInput
	if len(s.occurrences) != 0 {
		cloned.occurrences = make(map[FlagID]int, len(s.occurrences))
		maps.Copy(cloned.occurrences, s.occurrences)
	}
	cloned.argumentFrontier = s.argumentFrontier.clone()
	cloned.pendingFlagValue = cloneFlagOccurrence(s.pendingFlagValue)
	cloned.frontendProfileInput = cloneFlagOccurrence(s.frontendProfileInput)
	cloned.flagFrontier = s.flagFrontier.clone()
	if len(s.demandedNamespaces) != 0 {
		cloned.demandedNamespaces = make(map[CommandID]struct{}, len(s.demandedNamespaces))
		for command := range s.demandedNamespaces {
			cloned.demandedNamespaces[command] = struct{}{}
		}
	}
	if len(s.demandedDiscoveries) != 0 {
		cloned.demandedDiscoveries = maps.Clone(s.demandedDiscoveries)
	}
	// The fork must settle against its own copied result, not the source
	// scanner's result and not a value-copy of this local scanner.
	cloned.grammar = &cloned.result
	return &cloned
}

type namespaceDemandPolicy uint8

const (
	namespaceDemandOrdinary namespaceDemandPolicy = iota
	namespaceDemandDeclared
)

func selectorNamespaceDemand(authored bool) namespaceDemandPolicy {
	if authored {
		return namespaceDemandDeclared
	}
	return namespaceDemandOrdinary
}

type commandNamespaceSettlement struct {
	view              grammarView
	dialect           dialect
	match             childMatch
	namespaceComplete bool
	settled           bool
}

func (s *grammarScanner) settleCurrentCommandNamespace(view grammarView, dialect dialect, token string, matchChildPolicy func(grammarView, CommandID, dialect, string) childMatch, demand namespaceDemandPolicy) commandNamespaceSettlement {
	settlement := commandNamespaceSettlement{
		view:              view,
		dialect:           dialect,
		namespaceComplete: true,
		settled:           true,
	}
	tokenIndex := grammarTokenAt(s.index)
	settlement.view, settlement.settled = s.commandAvailability(settlement.view, s.current, settlement.dialect, token, tokenIndex)
	if !settlement.settled {
		return settlement
	}
	settlement.match = matchChildPolicy(settlement.view, s.current, settlement.dialect, token)
	if demand == namespaceDemandDeclared || s.demands.namespace == nil {
		return settlement
	}
	parentProviders := s.analysis.model.ProvidersForParent(s.current)
	providers := effectiveProviderRecords(parentProviders, s.current, s.result.SelectedProfiles)
	var hasOrdinary, hasDiscovery bool
	for _, provider := range providers {
		if provider.definition.discovery {
			hasDiscovery = true
		} else {
			hasOrdinary = true
		}
	}
	if hasOrdinary && !s.settleOrdinaryNamespace(&settlement, token, matchChildPolicy) {
		return settlement
	}
	exactMatch := settlement.match.found && settlement.match.match == nameMatchKindExact
	if !exactMatch && hasDiscovery && !s.genericEndOfOptions.present() && token != "" && !isHyphenLeadingToken(token) && !settlement.dialect.isEndOfOptions(token) {
		s.settleDiscoveryNamespace(&settlement, token, matchChildPolicy)
	}
	return settlement
}

func (s *grammarScanner) settleOrdinaryNamespace(settlement *commandNamespaceSettlement, token string, matchChildPolicy func(grammarView, CommandID, dialect, string) childMatch) bool {
	if _, alreadyDemanded := s.demandedNamespaces[s.current]; alreadyDemanded {
		return true
	}
	if s.establishedOnly {
		settlement.settled = false
		return false
	}
	if s.demandedNamespaces == nil {
		s.demandedNamespaces = make(map[CommandID]struct{})
	}
	s.demandedNamespaces[s.current] = struct{}{}
	grammar := grammarDemandSnapshot(s.result)
	namespaceRequest := grammarNamespaceDemand{
		Command: s.current,
		Grammar: grammar,
	}
	materialization := s.demands.namespace(s.analysis, s.ctx, s.operation, namespaceRequest)
	settlement.namespaceComplete = materialization.Complete
	if !materialization.Complete {
		s.result.IncompleteNamespaces = appendUniqueCommandID(s.result.IncompleteNamespaces, s.current)
	}
	if !materialization.Changed {
		return true
	}
	return s.refreshAfterNamespaceMaterialization(settlement, token, matchChildPolicy)
}

func (s *grammarScanner) settleDiscoveryNamespace(settlement *commandNamespaceSettlement, token string, matchChildPolicy func(grammarView, CommandID, dialect, string) childMatch) {
	key := discoverySlotKey{
		owner:   s.current,
		name:    token,
		partial: false,
	}
	if _, alreadyDemanded := s.demandedDiscoveries[key]; alreadyDemanded {
		return
	}
	if s.establishedOnly {
		settlement.settled = false
		return
	}
	if s.demandedDiscoveries == nil {
		s.demandedDiscoveries = make(map[discoverySlotKey]struct{})
	}
	s.demandedDiscoveries[key] = struct{}{}
	grammar := grammarDemandSnapshot(s.result)
	discoveryRequest := grammarNamespaceDemand{
		Command: s.current,
		Grammar: grammar,
		Candidate: CommandCandidate{
			Name:    token,
			Partial: false,
		},
		Discovery: true,
	}
	materialization := s.demands.namespace(s.analysis, s.ctx, s.operation, discoveryRequest)
	settlement.namespaceComplete = settlement.namespaceComplete && materialization.Complete
	if !materialization.Complete {
		s.result.IncompleteNamespaces = appendUniqueCommandID(s.result.IncompleteNamespaces, s.current)
	}
	if materialization.Changed {
		s.refreshAfterNamespaceMaterialization(settlement, token, matchChildPolicy)
	}
}

func (s *grammarScanner) refreshAfterNamespaceMaterialization(settlement *commandNamespaceSettlement, token string, matchChildPolicy func(grammarView, CommandID, dialect, string) childMatch) bool {
	refreshed, ok := s.analysis.model.EffectiveGrammar()
	if !ok {
		missingDialectToken := grammarTokenAt(s.index)
		issue := grammarIssue{
			Kind:       grammarIssueMissingDialect,
			TokenIndex: missingDialectToken,
			Command:    s.current,
		}
		s.appendIssue(issue)
		settlement.settled = false
		return false
	}
	s.model = refreshed
	s.flagFrontierValid = false
	settlement.view = effectiveGrammarScope(s.operation, s.analysis, refreshed, s.result.SelectedProfiles)
	settlement.dialect, ok = settlement.view.Dialect(s.current)
	if !ok {
		missingDialectToken := grammarTokenAt(s.index)
		issue := grammarIssue{
			Kind:       grammarIssueMissingDialect,
			TokenIndex: missingDialectToken,
			Command:    s.current,
		}
		s.appendIssue(issue)
		settlement.settled = false
		return false
	}
	tokenIndex := grammarTokenAt(s.index)
	settlement.view, settlement.settled = s.commandAvailability(settlement.view, s.current, settlement.dialect, token, tokenIndex)
	if !settlement.settled {
		return false
	}
	settlement.match = matchChildPolicy(settlement.view, s.current, settlement.dialect, token)
	return true
}

// initialCluster is a command-scope lexical window, not a separate parser.
func (s *grammarScanner) initialCluster() bool {
	return s.flagsEnabled && !s.dashlessClosed && s.route == grammarRouteSelecting
}

func (s *grammarScanner) matchCluster(view grammarView, dialect dialect, token string) shortClusterMatch {
	initialCluster := s.initialCluster()
	cluster := matchShortClusterFrontier(view, s.flagFrontier, dialect, token, initialCluster)
	if !cluster.recognized {
		return cluster
	}
	if isHyphenLeadingToken(token) {
		return cluster
	}
	if !s.dashlessCompetingOwner(view, dialect, token) {
		return cluster
	}
	for _, member := range cluster.members {
		if flagSpellingLifecycleIssue(s.analysis, member.flag.id, member.spelling.id) != grammarIssueNone {
			return shortClusterMatch{}
		}
	}
	return cluster
}

// dashlessCompetingOwner recognizes coactive competing declarations without
// conversion or provider execution. Disjoint release intervals do not compete.
func (s *grammarScanner) dashlessCompetingOwner(view grammarView, dialect dialect, token string) bool {
	child := matchChild(view, s.current, dialect, token)
	// An ambiguous abbreviation does not select a child owner. It remains a
	// command rejection when no active flag owns the token.
	if child.found && !child.ambiguous {
		if commandMatchLifecycleIssue(s.analysis, child) == grammarIssueNone {
			return true
		}
	}
	flag := matchFlagSetsFrontier(view, s.flagFrontier, dialect, token)
	if flag.found {
		if flag.ambiguous {
			return true
		}
		if flagMatchLifecycleIssue(s.analysis, flag) == grammarIssueNone {
			return true
		}
	}
	argumentForms := view.ArgumentForms(s.current)
	arguments := newArgumentFrontier(argumentForms)
	literal := func(path argumentPath, term argumentTermGrammar) bool {
		if term.Kind() != ArgumentTermLiteral {
			return false
		}
		formState := argumentFormLifecycleState(s.analysis, path.form.id)
		if !lifecycleAdmitsInitialOwner(formState) {
			return false
		}
		termState := argumentTermLifecycleState(s.analysis, term.id)
		return lifecycleAdmitsInitialOwner(termState)
	}
	transitions := arguments.tokenTransitions([]string{token}, 0, grammarTokenIndex{}, literal)
	return len(transitions) != 0
}

func lifecycleAdmitsInitialOwner(state LifecycleState) bool {
	return state == LifecycleStateCurrent || state == LifecycleStateDeprecated
}

func (s *grammarScanner) scanFlagToken(view grammarView, dialect dialect, mode grammarScanMode, conditionLenBeforeToken int) tokenScanFlow {
	cluster := s.matchCluster(view, dialect, s.args[s.index])
	if cluster.recognized {
		allowIncomplete := mode != grammarScanComplete
		plan, certain := s.planShortCluster(view, dialect, cluster, allowIncomplete)
		if !certain {
			if plan.issue.Kind != grammarIssueNone {
				s.appendIssue(plan.issue)
			}
			s.ownershipCertain = false
			return tokenScanStop
		}
		last := plan.members[len(plan.members)-1]
		if mode == grammarScanStreaming && (plan.pending || (plan.next == len(s.args) && flagOccurrenceMayContinue(last.member.flag, last.member.spelling, last.occurrence))) {
			rescanToken := grammarTokenAt(s.index)
			s.rescan = grammarRescan{
				token:        rescanToken,
				conditionLen: conditionLenBeforeToken,
			}
			return tokenScanStop
		}
		s.commitShortCluster(plan)
		return tokenScanContinue
	}

	match := matchFlagSetsFrontier(view, s.flagFrontier, dialect, s.args[s.index])
	if match.ambiguous {
		tokenIndex := grammarTokenAt(s.index)
		issue := grammarIssue{
			Kind:       grammarIssueAmbiguousFlag,
			TokenIndex: tokenIndex,
			Command:    s.current,
			Flags:      match.candidates,
			Actions:    match.actions,
		}
		s.appendIssue(issue)
		s.ownershipCertain = false
		return tokenScanStop
	}
	if !match.found {
		return tokenScanFallThrough
	}
	if kind := flagMatchLifecycleIssue(s.analysis, match); kind != grammarIssueNone {
		tokenIndex := grammarTokenAt(s.index)
		issue := grammarIssue{
			Kind:       kind,
			TokenIndex: tokenIndex,
			Command:    s.current,
			Flags:      match.candidates,
			Actions:    match.actions,
		}
		s.appendIssue(issue)
		s.ownershipCertain = false
		return tokenScanStop
	}
	if !match.enabled {
		tokenIndex := grammarTokenAt(s.index)
		issue := grammarIssue{
			Kind:       grammarIssueUnavailableFlag,
			TokenIndex: tokenIndex,
			Command:    s.current,
			Flags:      match.candidates,
			Actions:    match.actions,
		}
		s.appendIssue(issue)
		s.ownershipCertain = false
		return tokenScanStop
	}
	if match.action.id.present() {
		ownership := tokenOwnership{
			Role:        tokenRoleAction,
			Command:     s.current,
			ActionEntry: match.action.id,
			Match:       match.match,
		}
		claimToken(&s.result, s.index, ownership)
		s.result.Selection.Action = match.action.id
		s.result.Selection.ActionKind = match.action.action
		firstPositional := firstIndex(s.argumentFrontier.indices)
		if s.route == grammarRouteArguments && firstPositional.present() && !s.actionIncompatible.present() {
			s.actionIncompatible = firstPositional
		}
		s.route = grammarRouteTerminalAction
		s.dashlessClosed = true
		s.index++
		return tokenScanContinue
	}

	count := s.occurrences[match.flag.id]
	if maximum, bounded := match.flag.occurrences.Maximum(); bounded && count >= maximum {
		tokenIndex := grammarTokenAt(s.index)
		issue := grammarIssue{
			Kind:       grammarIssueTooManyFlagOccurrences,
			TokenIndex: tokenIndex,
			Command:    s.current,
			Flags:      []FlagSpellingID{match.spelling.id},
		}
		s.appendIssue(issue)
		s.ownershipCertain = false
		return tokenScanStop
	}
	occurrence, next, issue, issueIndex := s.planFlagOccurrence(view, dialect, match)
	occurrence.SelectionOrigin = s.bindings[s.index].origin.id
	if mode == grammarScanStreaming {
		if issue == grammarIssueNone && next == len(s.args) {
			if flagOccurrenceMayContinue(match.flag, match.spelling, occurrence) {
				rescanToken := grammarTokenAt(s.index)
				s.rescan = grammarRescan{
					token:        rescanToken,
					conditionLen: conditionLenBeforeToken,
				}
				return tokenScanStop
			}
		}
	}
	if issue == grammarIssueMissingFlagValue && mode != grammarScanComplete && next == len(s.args) {
		if mode == grammarScanStreaming {
			rescanToken := grammarTokenAt(s.index)
			s.rescan = grammarRescan{
				token:        rescanToken,
				conditionLen: conditionLenBeforeToken,
			}
			return tokenScanStop
		}
		occurrence.Occurrence = count
		s.claimFlagOccurrence(match, occurrence, count)
		s.pendingFlagValue = cloneFlagOccurrence(&occurrence)
		s.index = next
		return tokenScanContinue
	}
	if issue != grammarIssueNone {
		occurrenceIssue := grammarIssue{
			Kind:       issue,
			TokenIndex: issueIndex,
			Command:    s.current,
			Flags:      []FlagSpellingID{match.spelling.id},
		}
		if !s.appendIssue(occurrenceIssue) {
			s.ownershipCertain = false
			return tokenScanStop
		}
		if s.recoverableFlagOccurrenceIssue(view, dialect, issue, next) {
			s.dashlessClosed = true
			s.claimRejectedFlagOccurrence(match, occurrence, count)
			s.index = next
			return tokenScanContinue
		}
		s.ownershipCertain = false
		return tokenScanStop
	}

	occurrence.Occurrence = count
	s.claimFlagOccurrence(match, occurrence, count)
	if occurrence.TerminatorIndex.present() {
		ownership := tokenOwnership{
			Role:         tokenRoleFlagTerminator,
			Command:      s.current,
			Flag:         match.flag.id,
			FlagSpelling: match.spelling.id,
			Destination:  match.flag.destination,
			Form:         match.form,
			Occurrence:   count,
		}
		if terminatorIndex, present := occurrence.TerminatorIndex.value(); present {
			claimToken(&s.result, terminatorIndex, ownership)
		}
	}
	if s.occurrences == nil {
		s.occurrences = make(map[FlagID]int)
	}
	s.occurrences[match.flag.id] = count + 1
	s.result.Occurrences = append(s.result.Occurrences, occurrence)
	selector := s.analysis.model.profileSelector(s.current)
	if selector != match.flag.destination {
		s.dashlessClosed = true
	}
	s.index = next
	if s.frontendSelector.present() {
		return tokenScanContinue
	}
	if selector != match.flag.destination {
		return tokenScanContinue
	}
	if !s.analysis.model.profilePending(s.current, s.result.SelectedProfiles) {
		return tokenScanContinue
	}
	occurrenceToken := grammarTokenAt(occurrence.TokenIndex)
	if !s.resolveProfile(view, s.current, occurrenceToken) {
		s.ownershipCertain = false
		return tokenScanStop
	}
	s.flagFrontierValid = false
	return tokenScanContinue
}

// A detached syntax probe has no authority to create physical provenance for
// invented text. A committed token uses the scanner's own branch and source.
func (s *grammarScanner) clusterMemberOrigin(index int, member shortClusterMember) originRef {
	if s.establishedOnly {
		return originRef{}
	}
	if index < 0 || index >= len(s.bindings) {
		return originRef{}
	}
	parent := s.bindings[index].origin
	parentID := parent.id
	if !parentID.present() {
		return originRef{}
	}
	id := parentID

	record, ok := s.analysis.originRecord(id)
	if !ok || record.occurrence != s.bindings[index].occurrence {
		return originRef{}
	}
	physical, ok := physicalInputSpan(record, member.start, member.end)
	if !ok {
		return originRef{}
	}
	// A lexical rewrite can change the logical interval's physical mapping
	// while retaining its parent. Reuse only the established derivation.
	key := clusterOriginKey{
		parent: id,
		span:   physical,
	}
	if retained, ok := s.analysis.provenance.clusterOrigins[key]; ok {
		return retained
	}

	source := sourceRef{
		operation: s.operation,
		id:        physical.Source,
	}
	span := spanRef{
		Source: source,
		Entry:  physical.Entry,
		Start:  physical.Start,
		End:    physical.End,
	}
	origin := s.analysis.addOrigin(s.operation, span, []originRef{parent}, record.sensitive)
	if s.analysis.provenance.clusterOrigins == nil {
		s.analysis.provenance.clusterOrigins = make(map[clusterOriginKey]originRef)
	}
	s.analysis.provenance.clusterOrigins[key] = origin
	return origin
}

func (s *grammarScanner) commitShortCluster(plan shortClusterPlan) {
	s.dashlessClosed = true
	index := s.index
	observations := make([]tokenObservation, 0, len(plan.members))
	s.pendingFlagValue = nil
	lastMemberIndex := len(plan.members) - 1
	for memberIndex, planned := range plan.members {
		member := planned.member
		occurrence := planned.occurrence
		origin := s.clusterMemberOrigin(index, member)
		originID := origin.id
		occurrence.SelectionOrigin = originID
		occurrence.MemberStart = member.start
		occurrence.MemberEnd = member.end
		memberPending := plan.pending && memberIndex == lastMemberIndex
		if memberPending {
			pendingOccurrence := occurrence
			s.pendingFlagValue = cloneFlagOccurrence(&pendingOccurrence)
		}

		ownership := tokenOwnership{
			Role:         tokenRoleFlag,
			Command:      occurrence.Command,
			Flag:         member.flag.id,
			FlagSpelling: member.spelling.id,
			Destination:  member.flag.destination,
			Match:        nameMatchKindExact,
			Form:         occurrence.Form,
			Occurrence:   occurrence.Occurrence,
		}
		ownership.Origin = originID
		observation := tokenObservation{
			Text:          member.spelling.text,
			Origin:        originID,
			PhysicalIndex: index,
			Start:         member.start,
			End:           member.end,
			Ownership:     ownership,
		}
		observations = append(observations, observation)
		if !memberPending {
			if s.occurrences == nil {
				s.occurrences = make(map[FlagID]int)
			}
			s.occurrences[member.flag.id] = occurrence.Occurrence + 1
			s.result.Occurrences = append(s.result.Occurrences, occurrence)
		}
		if memberIndex == 0 {
			physical := ownership
			physical.Origin = s.result.Ownership[index].Origin
			s.result.Ownership[index] = physical
		}
	}

	if s.result.tokenOverrides == nil {
		s.result.tokenOverrides = make(map[int][]tokenObservation)
	}
	s.result.tokenOverrides[index] = observations
	last := plan.members[len(plan.members)-1]
	if last.member.spelling.mode != FlagValueModeNone {
		occurrence := last.occurrence
		elementOffset := occurrence.separateValueElementOffset()
		for element, valueIndex := range occurrence.ValueIndices {
			ownership := tokenOwnership{
				Role:         tokenRoleFlagValue,
				Command:      occurrence.Command,
				Flag:         last.member.flag.id,
				FlagSpelling: last.member.spelling.id,
				Destination:  last.member.flag.destination,
				Form:         occurrence.Form,
				Occurrence:   occurrence.Occurrence,
				Element:      elementOffset + element,
			}
			claimToken(&s.result, valueIndex, ownership)
		}
		if occurrence.TerminatorIndex.present() {
			ownership := tokenOwnership{
				Role:         tokenRoleFlagTerminator,
				Command:      occurrence.Command,
				Flag:         last.member.flag.id,
				FlagSpelling: last.member.spelling.id,
				Destination:  last.member.flag.destination,
				Form:         occurrence.Form,
				Occurrence:   occurrence.Occurrence,
			}
			if terminatorIndex, present := occurrence.TerminatorIndex.value(); present {
				claimToken(&s.result, terminatorIndex, ownership)
			}
		}
	}
	s.index = plan.next
}

func (s *grammarScanner) claimFlagOccurrence(match flagMatch, occurrence flagOccurrence, count int) {
	ownership := tokenOwnership{
		Role:         tokenRoleFlag,
		Command:      s.current,
		Flag:         match.flag.id,
		FlagSpelling: match.spelling.id,
		Destination:  match.flag.destination,
		Match:        match.match,
		Form:         match.form,
		Occurrence:   count,
	}
	claimToken(&s.result, occurrence.TokenIndex, ownership)
	elementOffset := occurrence.separateValueElementOffset()
	for element, valueIndex := range occurrence.ValueIndices {
		valueOwnership := tokenOwnership{
			Role:         tokenRoleFlagValue,
			Command:      s.current,
			Flag:         match.flag.id,
			FlagSpelling: match.spelling.id,
			Destination:  match.flag.destination,
			Form:         match.form,
			Occurrence:   count,
			Element:      elementOffset + element,
		}
		claimToken(&s.result, valueIndex, valueOwnership)
	}
}

func (s *grammarScanner) claimRejectedFlagOccurrence(match flagMatch, occurrence flagOccurrence, count int) {
	ownership := tokenOwnership{
		Role:         tokenRoleFlag,
		Command:      s.current,
		Flag:         match.flag.id,
		FlagSpelling: match.spelling.id,
		Destination:  match.flag.destination,
		Match:        match.match,
		Occurrence:   count,
	}
	claimToken(&s.result, s.index, ownership)
	elementOffset := occurrence.separateValueElementOffset()
	for element, valueIndex := range occurrence.ValueIndices {
		valueOwnership := tokenOwnership{
			Role:         tokenRoleFlagValue,
			Command:      s.current,
			Flag:         match.flag.id,
			FlagSpelling: match.spelling.id,
			Destination:  match.flag.destination,
			Occurrence:   count,
			Element:      elementOffset + element,
		}
		claimToken(&s.result, valueIndex, valueOwnership)
	}
	if occurrence.TerminatorIndex.present() {
		terminatorOwnership := tokenOwnership{
			Role:         tokenRoleFlagTerminator,
			Command:      s.current,
			Flag:         match.flag.id,
			FlagSpelling: match.spelling.id,
			Destination:  match.flag.destination,
			Occurrence:   count,
		}
		terminatorIndex, _ := occurrence.TerminatorIndex.value()
		claimToken(&s.result, terminatorIndex, terminatorOwnership)
	}
}

func (s *grammarScanner) scanHelpPathToken(view grammarView, dialect dialect, token string) tokenScanFlow {
	authored := s.shortcutAuthoredSelector()
	namespaceDemand := selectorNamespaceDemand(authored)
	settlement := s.settleCurrentCommandNamespace(view, dialect, token, matchCommandChild, namespaceDemand)
	if !settlement.settled {
		s.ownershipCertain = false
		return tokenScanStop
	}
	match := settlement.match
	if authored && match.found {
		if !s.validFixedSelectorMatch(match) {
			tokenIndex := grammarTokenAt(s.index)
			issue := grammarIssue{
				Kind:       grammarIssueUnknownCommand,
				TokenIndex: tokenIndex,
				Command:    s.current,
			}
			s.appendIssue(issue)
			s.ownershipCertain = false
			return tokenScanStop
		}
	}
	if match.ambiguous {
		tokenIndex := grammarTokenAt(s.index)
		issue := grammarIssue{
			Kind:       grammarIssueAmbiguousName,
			TokenIndex: tokenIndex,
			Command:    s.current,
			Entries:    match.entries,
		}
		s.appendIssue(issue)
		s.ownershipCertain = false
		return tokenScanStop
	}
	if !match.found {
		if !settlement.namespaceComplete {
			s.ownershipCertain = false
			return tokenScanStop
		}
		tokenIndex := grammarTokenAt(s.index)
		issue := grammarIssue{
			Kind:       grammarIssueUnexpectedInput,
			TokenIndex: tokenIndex,
			Command:    s.current,
		}
		s.appendIssue(issue)
		s.ownershipCertain = false
		return tokenScanStop
	}
	if kind := commandMatchLifecycleIssue(s.analysis, match); kind != grammarIssueNone {
		tokenIndex := grammarTokenAt(s.index)
		issue := grammarIssue{
			Kind:       kind,
			TokenIndex: tokenIndex,
			Command:    s.current,
			Entries:    match.entries,
			Actions:    match.actions,
		}
		s.appendIssue(issue)
		s.ownershipCertain = false
		return tokenScanStop
	}
	if !match.enabled {
		tokenIndex := grammarTokenAt(s.index)
		issue := grammarIssue{
			Kind:       grammarIssueBlockedExplicitEntry,
			TokenIndex: tokenIndex,
			Command:    s.current,
			Entries:    match.entries,
		}
		s.appendIssue(issue)
		s.ownershipCertain = false
		return tokenScanStop
	}
	if s.rejectsLeadingFlags(match.entry.id) {
		first := s.result.Occurrences[0]
		issue := grammarIssue{
			Kind:       grammarIssueMisplacedFlag,
			TokenIndex: grammarTokenAt(first.TokenIndex),
			Command:    s.current,
			Flags:      []FlagSpellingID{first.Spelling},
		}
		s.appendIssue(issue)
		s.ownershipCertain = false
		return tokenScanStop
	}
	s.recordUnevaluatedDefaults()
	ownership := tokenOwnership{
		Role:         tokenRoleCommand,
		Command:      s.current,
		CommandEntry: match.entry.id,
		Match:        match.match,
	}
	claimToken(&s.result, s.index, ownership)
	previous := s.current
	contribution, ok := s.analysis.model.entrySelectionCommands(settlement.view, s.current, match.entry)
	if !ok {
		tokenIndex := grammarTokenAt(s.index)
		issue := grammarIssue{
			Kind:       grammarIssueBlockedExplicitEntry,
			TokenIndex: tokenIndex,
			Command:    s.current,
			Entries:    match.entries,
		}
		s.appendIssue(issue)
		s.ownershipCertain = false
		return tokenScanStop
	}
	s.current = match.entry.target
	s.result.Selection.Selected = s.current
	s.result.Selection.Path = append(s.result.Selection.Path, contribution...)
	if s.flagFrontierValid {
		for _, command := range contribution {
			s.flagFrontier.extend(settlement.view, command)
		}
	}
	stepCommands := make([]CommandID, 1, len(contribution)+1)
	stepCommands[0] = previous
	stepCommands = append(stepCommands, contribution...)
	step := selectionStep{
		Entry:    match.entry.id,
		Input:    s.result.Ownership[s.index].Origin,
		Commands: stepCommands,
	}
	s.result.Selection.Steps = append(s.result.Selection.Steps, step)
	s.index++
	s.enterDelegationIfApplicable(view)
	return tokenScanContinue
}

func (s *grammarScanner) scanSelectingToken(view grammarView, dialect dialect, token string) tokenScanFlow {
	authored := s.shortcutAuthoredSelector()
	namespaceDemand := selectorNamespaceDemand(authored)
	settlement := s.settleCurrentCommandNamespace(view, dialect, token, matchChild, namespaceDemand)
	if !settlement.settled {
		s.ownershipCertain = false
		return tokenScanStop
	}
	match := settlement.match
	if authored && match.found {
		if !s.validFixedSelectorMatch(match) {
			tokenIndex := grammarTokenAt(s.index)
			issue := grammarIssue{
				Kind:       grammarIssueUnknownCommand,
				TokenIndex: tokenIndex,
				Command:    s.current,
			}
			s.appendIssue(issue)
			s.ownershipCertain = false
			return tokenScanStop
		}
	}

	if match.ambiguous {
		tokenIndex := grammarTokenAt(s.index)
		issue := grammarIssue{
			Kind:       grammarIssueAmbiguousName,
			TokenIndex: tokenIndex,
			Command:    s.current,
			Entries:    match.entries,
			Actions:    match.actions,
		}
		s.appendIssue(issue)
		s.ownershipCertain = false
		return tokenScanStop
	}
	if match.found {
		flow := s.acceptSelectingMatch(settlement.view, match)
		if s.frontendExport.present() && s.current == s.frontendExport {
			s.flagFrontierValid = false
		}
		return flow
	}
	if !settlement.namespaceComplete {
		s.ownershipCertain = false
		return tokenScanStop
	}
	tokenIndex := grammarTokenAt(s.index)
	next, selected := s.selectDefaultCommand(settlement.view, s.current, tokenIndex)
	if !selected {
		s.ownershipCertain = false
		return tokenScanStop
	}
	if next == s.current {
		return tokenScanFallThrough
	}
	s.current = next
	s.dashlessClosed = false
	if s.flagFrontierValid {
		s.flagFrontier.extend(settlement.view, s.current)
	}
	s.enterDelegationIfApplicable(settlement.view)
	return tokenScanContinue
}

// validFixedSelectorMatch admits an authored selector only for exact canonical matches of declared entries.
func (s *grammarScanner) validFixedSelectorMatch(match childMatch) bool {
	if match.ambiguous {
		return false
	}
	if !s.fixedSelectorDeclared(match.entry) {
		return false
	}
	if match.match != nameMatchKindExact {
		return false
	}
	return match.entry.kind == CommandEntryCanonical
}

// fixedSelectorDeclared distinguishes direct canonical structure from output
// of another provider, even when the latter has already been materialized.
func (s *grammarScanner) fixedSelectorDeclared(entry commandEntryGrammar) bool {
	_, static := s.operation.program.CommandEntry(entry.id)
	if static {
		return true
	}
	model := s.analysis.model
	provider, ok := model.ProviderForCommandEntry(entry.id)
	if !ok {
		return false
	}
	parent, ok := model.Command(s.current)
	if !ok || !parent.parent.present() {
		return false
	}
	for _, canonical := range s.model.CommandEntries(parent.parent) {
		if canonical.kind != CommandEntryCanonical || canonical.target != s.current {
			continue
		}
		owner, known := model.ProviderForCommandEntry(canonical.id)
		return known && owner == provider
	}
	return false
}

// shortcutAuthoredSelector recognizes the provenance of a fixed shortcut
// selector, including tokens produced by response-file expansion. Residual
// user arguments retain their normal command-matching dialect.
func (s *grammarScanner) shortcutAuthoredSelector() bool {
	if s.index < 0 || s.index >= len(s.result.Ownership) {
		return false
	}
	start := s.result.Ownership[s.index].Origin
	if !start.present() {
		return false
	}
	pending := []InputOriginID{start}
	seen := make(map[InputOriginID]struct{})
	for len(pending) != 0 {
		id := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if _, visited := seen[id]; visited {
			continue
		}
		seen[id] = struct{}{}
		origin, ok := s.analysis.originRecord(id)
		if !ok || !origin.span.Source.present() {
			continue
		}
		if source, ok := s.analysis.sourceRecord(origin.span.Source); ok && source.Kind() == InputKindShortcut {
			return true
		}
		pending = append(pending, origin.parents...)
	}
	return false
}

func (s *grammarScanner) rejectsLeadingFlags(entry CommandEntryID) bool {
	if len(s.result.Occurrences) == 0 {
		return false
	}
	provider, ok := s.analysis.model.ProviderForCommandEntry(entry)
	if !ok {
		return false
	}
	namespace := s.analysis.providers.outcomes()[s.current]
	for _, result := range namespace.results {
		if result.provider == provider && result.status == providerOutcomeReady {
			return result.batch.entriesFirst
		}
	}
	return false
}

func (s *grammarScanner) acceptSelectingMatch(view grammarView, match childMatch) tokenScanFlow {
	if kind := commandMatchLifecycleIssue(s.analysis, match); kind != grammarIssueNone {
		tokenIndex := grammarTokenAt(s.index)
		issue := grammarIssue{
			Kind:       kind,
			TokenIndex: tokenIndex,
			Command:    s.current,
			Entries:    match.entries,
			Actions:    match.actions,
		}
		s.appendIssue(issue)
		s.ownershipCertain = false
		return tokenScanStop
	}
	if !match.enabled {
		tokenIndex := grammarTokenAt(s.index)
		issue := grammarIssue{
			Kind:       grammarIssueBlockedExplicitEntry,
			TokenIndex: tokenIndex,
			Command:    s.current,
			Entries:    match.entries,
			Actions:    match.actions,
		}
		s.appendIssue(issue)
		s.ownershipCertain = false
		return tokenScanStop
	}
	if match.action.present() {
		s.recordUnevaluatedDefaults()
		ownership := tokenOwnership{
			Role:        tokenRoleAction,
			Command:     s.current,
			ActionEntry: match.action,
			Match:       match.match,
		}
		claimToken(&s.result, s.index, ownership)
		s.result.Selection.Action = match.action
		s.result.Selection.ActionKind = match.actionKind
		s.index++
		s.route = grammarRouteTerminalAction
		if match.actionKind == intrinsicActionHelp {
			s.route = grammarRouteHelpPath
		}
		return tokenScanContinue
	}
	if s.rejectsLeadingFlags(match.entry.id) {
		first := s.result.Occurrences[0]
		issue := grammarIssue{
			Kind:       grammarIssueMisplacedFlag,
			TokenIndex: grammarTokenAt(first.TokenIndex),
			Command:    s.current,
			Flags:      []FlagSpellingID{first.Spelling},
		}
		s.appendIssue(issue)
		s.ownershipCertain = false
		return tokenScanStop
	}
	s.recordUnevaluatedDefaults()
	ownership := tokenOwnership{
		Role:         tokenRoleCommand,
		Command:      s.current,
		CommandEntry: match.entry.id,
		Match:        match.match,
	}
	claimToken(&s.result, s.index, ownership)
	previous := s.current
	contribution, ok := s.analysis.model.entrySelectionCommands(view, s.current, match.entry)
	if !ok {
		tokenIndex := grammarTokenAt(s.index)
		issue := grammarIssue{
			Kind:       grammarIssueBlockedExplicitEntry,
			TokenIndex: tokenIndex,
			Command:    s.current,
			Entries:    match.entries,
		}
		s.appendIssue(issue)
		s.ownershipCertain = false
		return tokenScanStop
	}
	s.current = match.entry.target
	s.dashlessClosed = false
	s.result.Selection.Selected = s.current
	s.result.Selection.Path = append(s.result.Selection.Path, contribution...)
	if s.flagFrontierValid {
		for _, command := range contribution {
			s.flagFrontier.extend(view, command)
		}
	}
	stepCommands := make([]CommandID, 1, len(contribution)+1)
	stepCommands[0] = previous
	stepCommands = append(stepCommands, contribution...)
	step := selectionStep{
		Entry:    match.entry.id,
		Input:    s.result.Ownership[s.index].Origin,
		Commands: stepCommands,
	}
	s.result.Selection.Steps = append(s.result.Selection.Steps, step)
	s.index++
	s.enterDelegationIfApplicable(view)
	return tokenScanContinue
}

// exactFrontendMatch uses the canonical recognizer before ordinary root
// demand. Any possible flag competitor leaves ownership to the regular scan.
func (s *grammarScanner) exactFrontendMatch(view grammarView, dialect dialect, token string) (childMatch, bool) {
	match := matchChild(view, s.current, dialect, token)
	if !match.found {
		return childMatch{}, false
	}
	if match.ambiguous {
		return childMatch{}, false
	}
	if match.match != nameMatchKindExact {
		return childMatch{}, false
	}
	if match.entry.kind != CommandEntryCanonical {
		return childMatch{}, false
	}
	if match.entry.target != s.frontendExport {
		return childMatch{}, false
	}
	frontier := buildSelectedPathFlagFrontier(s.model, s.result.Selection.Path)
	if dialect.isEndOfOptions(token) || matchFlagSetsFrontier(s.model, frontier, dialect, token).found {
		return childMatch{}, false
	}
	initialCluster := s.initialCluster()
	if matchShortClusterFrontier(s.model, frontier, dialect, token, initialCluster).recognized {
		return childMatch{}, false
	}
	return match, true
}

// probeFrontendFlag advances only lexical syntax. It does not claim input,
// allocate derived origins, evaluate conditions, select profiles, or demand a
// provider. The route decision commits or replays this prefix exactly once.
func (s *grammarScanner) probeFrontendFlag(view grammarView, dialect dialect, mode grammarScanMode) tokenScanFlow {
	if dialect.isEndOfOptions(s.args[s.index]) {
		return tokenScanFallThrough
	}
	if !s.flagFrontierValid {
		s.flagFrontier = s.selectedFlagFrontier(view)
		s.flagFrontierValid = true
	}
	if s.initialCluster() && !isHyphenLeadingToken(s.args[s.index]) && s.matchCluster(view, dialect, s.args[s.index]).recognized && s.dashlessCompetingOwner(view, dialect, s.args[s.index]) {
		return tokenScanFallThrough
	}
	if flow, recognized := s.probeFrontendCluster(view, dialect, mode); recognized {
		return flow
	}
	match := matchFlagSetsFrontier(view, s.flagFrontier, dialect, s.args[s.index])
	if !match.found {
		return tokenScanFallThrough
	}
	if match.ambiguous {
		return tokenScanFallThrough
	}
	if match.action.id.present() {
		return tokenScanFallThrough
	}
	if !match.enabled {
		return tokenScanFallThrough
	}
	if flagMatchLifecycleIssue(s.analysis, match) != grammarIssueNone {
		return tokenScanFallThrough
	}
	if maximum, bounded := match.flag.occurrences.Maximum(); bounded && s.occurrences[match.flag.id] >= maximum {
		return tokenScanFallThrough
	}
	occurrence, next, issue, _ := s.planFlagOccurrence(view, dialect, match)
	if mode != grammarScanComplete && next == len(s.args) && (issue == grammarIssueMissingFlagValue || (issue == grammarIssueNone && flagOccurrenceMayContinue(match.flag, match.spelling, occurrence))) {
		return tokenScanStop
	}
	if issue != grammarIssueNone {
		return tokenScanFallThrough
	}
	s.countFrontendFlag(match.flag.id)
	selector := s.analysis.model.profileSelector(s.current)
	if selector != match.flag.destination {
		s.dashlessClosed = true
	}
	if selector == match.flag.destination && s.analysis.model.profilePending(s.current, s.result.SelectedProfiles) {
		s.frontendProfileInput = &occurrence
	}
	s.index = next
	return tokenScanContinue
}

func (s *grammarScanner) probeFrontendCluster(view grammarView, dialect dialect, mode grammarScanMode) (tokenScanFlow, bool) {
	cluster := s.matchCluster(view, dialect, s.args[s.index])
	if !cluster.recognized {
		return tokenScanFallThrough, false
	}
	plan, valid := s.planShortCluster(view, dialect, cluster, mode != grammarScanComplete)
	if !valid {
		return tokenScanFallThrough, true
	}
	last := plan.members[len(plan.members)-1]
	if mode != grammarScanComplete && (plan.pending || (plan.next == len(s.args) && flagOccurrenceMayContinue(last.member.flag, last.member.spelling, last.occurrence))) {
		return tokenScanStop, true
	}
	for _, member := range plan.members {
		s.countFrontendFlag(member.member.flag.id)
	}
	s.dashlessClosed = true
	s.index = plan.next
	return tokenScanContinue, true
}

// commitFrontendPrefix claims the previously recognized prefix without
// evaluating business values or conditions.
func (s *grammarScanner) commitFrontendPrefix(view grammarView, dialect dialect, mode grammarScanMode, token string, selector int) tokenScanFlow {
	if s.index == selector {
		match, exact := s.exactFrontendMatch(view, dialect, token)
		if !exact {
			panic("cli: frontend route changed after lexical recognition")
		}
		s.frontendSelector = grammarTokenIndex{}
		s.frontendPrefixCommitted = true
		if s.acceptSelectingMatch(view, match) == tokenScanStop {
			return tokenScanStop
		}
		s.flagFrontierValid = false
		return tokenScanContinue
	}
	if !s.flagFrontierValid {
		s.flagFrontier = s.selectedFlagFrontier(view)
		s.flagFrontierValid = true
	}
	return s.scanFlagToken(view, dialect, mode, len(s.result.Conditions))
}

func (s *grammarScanner) countFrontendFlag(id FlagID) {
	if s.occurrences == nil {
		s.occurrences = make(map[FlagID]int)
	}
	s.occurrences[id]++
}

// A profile selector is restricted to finite, prefix-decidable grammar and
// early producers. Resolve only that grammar fact when the next token requires
// its dialect. Do not retain tentative value observations or allocate public
// provenance for a route that has not been committed.
func (s *grammarScanner) probeFrontendProfile(view grammarView) bool {
	if s.establishedOnly {
		return false
	}
	preview := cloneGrammarScannerResult(s.result)
	if s.frontendProfileInput != nil {
		preview.Occurrences = append(preview.Occurrences, *s.frontendProfileInput)
	}
	seed := s.analysis.dependencySnapshot()
	settlement := s.grammarSettlement
	settlement.grammar = &preview
	tokenIndex := grammarTokenAt(s.index)
	ok := settlement.resolveProfile(view, s.current, tokenIndex)
	s.analysis.replaceDependencyValues(seed)
	if !ok {
		return false
	}
	s.result.SelectedProfiles = preview.SelectedProfiles
	s.frontendProfile = preview.SelectedProfiles[s.current]
	s.frontendProfileBoundary = grammarTokenAt(s.index)
	s.flagFrontierValid = false
	return true
}

func (s *grammarScanner) rewindRoutePrefix() {
	s.index = 0
	s.dashlessClosed = false
	s.occurrences = nil
	s.result.SelectedProfiles = nil
	s.frontendProfileInput = nil
	s.flagFrontierValid = false
	if !s.frontendSelector.present() {
		s.frontendProfile = 0
		s.frontendProfileBoundary = grammarTokenIndex{}
	}
}

func (s *grammarScanner) requiredFlagPath() []CommandID {
	if s.frontendExport.present() && s.current == s.frontendExport {
		return []CommandID{s.current}
	}
	return s.result.Selection.Path
}

func (s *grammarScanner) selectedFlagFrontier(view grammarView) selectedPathFlagFrontier {
	frontier := buildSelectedPathFlagFrontier(view, s.result.Selection.Path)
	if s.frontendExport.present() && s.current == s.frontendExport {
		// Preserve inherited frontend actions (Help, Version), not ordinary
		// application flags that could demand business values or conditions.
		local := buildSelectedPathFlagFrontier(view, []CommandID{s.current})
		local.actions = frontier.actions
		local.snapshot = nil
		return local
	}
	return frontier
}

// scanUnknownFlag permits recovery only for an owned, single-token rejection.
// A full budget stops later recovery, but does not itself prove truncation at
// the established end boundary.
func (s *grammarScanner) scanUnknownFlag(token string) tokenScanFlow {
	tokenIndex := grammarTokenAt(s.index)
	issue := grammarIssue{
		Kind:       grammarIssueUnknownFlag,
		TokenIndex: tokenIndex,
		Command:    s.current,
	}
	if !s.appendIssue(issue) || !isUnknownAssignedFlagToken(token) {
		s.ownershipCertain = false
		return tokenScanStop
	}
	s.index++
	return tokenScanContinue
}

func (s *grammarScanner) scan(mode grammarScanMode) {
	s.ensureOwnership()
scanLoop:
	for s.ownershipCertain && s.index < len(s.args) {
		if rescanIndex, pending := s.rescan.token.value(); pending && s.index == rescanIndex {
			if s.rescan.conditionLen <= len(s.result.Conditions) {
				s.result.Conditions = s.result.Conditions[:s.rescan.conditionLen]
			}
			s.rescan = grammarRescan{}
		}
		if skipped, present := s.skipArgument.value(); present && s.index == skipped {
			s.index++
			continue
		}
		// Admit no further recovery token after exhaustion. Check here rather
		// than at the preceding rejection: a streaming cursor can acquire
		// more input after reaching its current end.
		diagnosticLimit := s.operation.DiagnosticLimit()
		if grammarDiagnosticLimitReached(&s.result, diagnosticLimit) {
			s.result.Truncated = true
			s.ownershipCertain = false
			break
		}
		if s.frontendSelector.present() && s.frontendProfileBoundary == grammarTokenAt(s.index) {
			s.result.SelectedProfiles = map[CommandID]GrammarProfileID{s.current: s.frontendProfile}
			s.frontendProfileBoundary = grammarTokenIndex{}
			s.flagFrontierValid = false
		}
		view := effectiveGrammarScope(s.operation, s.analysis, s.model, s.result.SelectedProfiles)
		dialect, ok := view.Dialect(s.current)
		if !ok {
			tokenIndex := grammarTokenAt(s.index)
			issue := grammarIssue{
				Kind:       grammarIssueMissingDialect,
				TokenIndex: tokenIndex,
				Command:    s.current,
			}
			s.appendIssue(issue)
			s.ownershipCertain = false
			break
		}
		token := s.args[s.index]
		if s.delegated {
			if !s.scanDelegatedToken(view) {
				break
			}
			continue
		}
		if term, isDelegated := delegatedTermFor(view, s.current); isDelegated && term.PreferSubcommands() {
			if !s.scanPreferSubcommands(view, mode) {
				break
			}
			continue
		}
		if s.rootAvailabilityPending {
			if _, exact := s.exactFrontendMatch(view, dialect, token); exact {
				s.frontendSelector = grammarTokenAt(s.index)
				s.rootAvailabilityPending = false
				s.rewindRoutePrefix()
				continue
			}
			if s.analysis.model.profilePending(s.current, s.result.SelectedProfiles) &&
				(s.frontendProfileInput != nil || !s.analysis.model.prefixConsumes(view, s.result.Selection.Path, dialect, token)) {
				if s.probeFrontendProfile(view) {
					continue
				}
				s.rewindRoutePrefix()
				s.settleRootAvailability()
				continue
			}
			switch s.probeFrontendFlag(view, dialect, mode) {
			case tokenScanContinue:
				continue
			case tokenScanStop:
				break scanLoop
			case tokenScanFallThrough:
				s.rewindRoutePrefix()
				s.settleRootAvailability()
				continue
			}
		}
		if selector, frontend := s.frontendSelector.value(); frontend {
			if s.commitFrontendPrefix(view, dialect, mode, token, selector) != tokenScanContinue {
				break
			}
			continue
		}
		conditionLenBeforeToken := len(s.result.Conditions)
		if !s.flagFrontierValid {
			s.flagFrontier = s.selectedFlagFrontier(view)
			s.flagFrontierValid = true
		}
		var settled bool
		if s.initialCluster() && dialect.dashlessFlags == DashlessFlagModeInitialCluster && !isHyphenLeadingToken(token) && s.analysis.model.profilePending(s.current, s.result.SelectedProfiles) && !s.analysis.model.prefixConsumes(view, s.result.Selection.Path, dialect, token) {
			profileToken := grammarTokenAt(s.index)
			if !s.resolveProfile(view, s.current, profileToken) {
				s.ownershipCertain = false
				break
			}
			s.flagFrontierValid = false
			continue
		}
		availabilityToken := grammarTokenAt(s.index)
		initialCluster := s.initialCluster()
		view, settled = s.flagAvailability(view, s.flagFrontier, dialect, token, availabilityToken, initialCluster)
		if !settled {
			s.ownershipCertain = false
			break
		}
		if s.analysis.model.profilePending(s.current, s.result.SelectedProfiles) && !s.analysis.model.prefixConsumes(view, s.result.Selection.Path, dialect, token) {
			profileToken := grammarTokenAt(s.index)
			if !s.resolveProfile(view, s.current, profileToken) {
				s.ownershipCertain = false
				break
			}
			s.flagFrontierValid = false
			continue
		}
		if s.route == grammarRouteTerminalAction {
			if action, match, ok := s.terminalAction(view, dialect, token); ok {
				if s.result.Selection.ActionSelected() {
					actionInput := firstActionInput(s.result.Ownership, s.result.Selection.Action)
					s.result.appendActionConflictIssue(s.operation, s.current, actionInput, s.result.Selection.Action)
					s.result.Selection.Action = 0
					s.result.Selection.ActionKind = intrinsicActionInvalid
					s.result.Selection.ActionTrigger = actionTriggerNone
				}
				ownership := tokenOwnership{
					Role:        tokenRoleAction,
					Command:     s.current,
					ActionEntry: action,
					Match:       match,
				}
				claimToken(&s.result, s.index, ownership)
				actionToken := grammarTokenAt(s.index)
				s.result.appendActionConflictIssue(s.operation, s.current, actionToken, action)
			} else if !s.actionIncompatible.present() {
				s.actionIncompatible = grammarTokenAt(s.index)
			}
			s.index++
			continue
		}
		if s.route == grammarRouteHelpPath {
			if s.scanHelpPathToken(view, dialect, token) == tokenScanContinue {
				continue
			}
			break
		}
		if s.route == grammarRouteArguments { //nolint:nestif // Argument-route scanning keeps flag-window, frontier adjudication, and terminal transfer in one scanner-owned decision path.
			var frontierSettled bool
			tokenIndex := grammarTokenAt(s.index)
			view, frontierSettled = s.ensureArgumentFrontier(view, tokenIndex)
			if !frontierSettled {
				s.ownershipCertain = false
				break
			}

			globalWindow := globalFlagRecognitionWindow(s.flagsEnabled, s.route, dialect)
			tokenKind := lexicalFrontierOrdinary
			if globalWindow != flagRecognitionTransferred && dialect.isEndOfOptions(token) {
				tokenKind = lexicalFrontierGenericEndOfOptions
			} else {
				var knownFlag bool
				switch globalWindow {
				case flagRecognitionEligible:
					knownFlag = s.matchCluster(view, dialect, token).recognized
					if !knownFlag {
						knownFlag = matchFlagSetsFrontier(view, s.flagFrontier, dialect, token).found
					}
				case flagRecognitionPlacementClosed:
					knownFlag = matchSelectedFlagsFrontier(view, s.flagFrontier, dialect, token).found
				case flagRecognitionTransferred:
				}
				if knownFlag {
					tokenKind = lexicalFrontierKnownFlag
				} else if isHyphenLeadingToken(token) {
					tokenKind = lexicalFrontierUnknownHyphen
				}
			}

			decision := s.argumentFrontier.lexicalDecision(s.args, s.index, s.genericEndOfOptions, globalWindow, tokenKind)
			if mode == grammarScanComplete {
				decision = decision.resolve(s.args, s.index, s.genericEndOfOptions)
			}
			action, single := decision.only()
			if !single && len(decision.actions) != 0 {
				issueToken := grammarTokenAt(s.index)
				issue := grammarIssue{
					Kind:       grammarIssueAmbiguousOwnership,
					TokenIndex: issueToken,
					Command:    s.current,
				}
				s.appendIssue(issue)
				s.ownershipCertain = false
				break
			}
			if !single {
				action = lexicalFrontierActionPositional
			}

			switch action {
			case lexicalFrontierActionEndOfOptions:
				paths := decision.transitions[lexicalFrontierActionEndOfOptions]
				s.argumentFrontier.retainActive(paths)
				ownership := tokenOwnership{
					Role:    tokenRoleEndOfOptions,
					Command: s.current,
				}
				claimToken(&s.result, s.index, ownership)
				s.flagsEnabled = false
				s.genericEndOfOptions = grammarTokenAt(s.index)
				s.index++
				continue
			case lexicalFrontierActionFlag:
				paths := decision.transitions[lexicalFrontierActionFlag]
				s.argumentFrontier.retainActive(paths)
				flow := s.scanFlagToken(view, dialect, mode, conditionLenBeforeToken)
				if s.route == grammarRouteTerminalAction {
					s.argumentFrontier = argumentFrontier{}
				}
				if flow == tokenScanStop {
					break scanLoop
				}
				if flow == tokenScanContinue {
					continue
				}
			case lexicalFrontierActionMisplacedFlag:
				known := matchSelectedFlagsFrontier(view, s.flagFrontier, dialect, token)
				issueToken := grammarTokenAt(s.index)
				if known.ambiguous {
					issue := grammarIssue{
						Kind:       grammarIssueAmbiguousFlag,
						TokenIndex: issueToken,
						Command:    s.current,
						Flags:      known.candidates,
					}
					s.appendIssue(issue)
				} else {
					issue := grammarIssue{
						Kind:       grammarIssueMisplacedFlag,
						TokenIndex: issueToken,
						Command:    s.current,
						Flags:      []FlagSpellingID{known.spelling.id},
					}
					s.appendIssue(issue)
				}
				s.ownershipCertain = false
				break scanLoop
			case lexicalFrontierActionUnknownFlag:
				if s.scanUnknownFlag(token) == tokenScanContinue {
					continue
				}
				break scanLoop
			case lexicalFrontierActionPositional:
				if transitions := decision.transitions[lexicalFrontierActionPositional]; len(transitions) != 0 {
					s.argumentFrontier.paths = transitions
				} else {
					s.argumentFrontier.paths = nil
				}
				s.argumentFrontier.indices = append(s.argumentFrontier.indices, s.index)
				s.index++
				continue
			case lexicalFrontierActionPassThrough:
				paths := decision.transitions[lexicalFrontierActionPassThrough]
				s.passThrough(paths)
				continue
			case lexicalFrontierActionNone:
			}
		}

		if s.flagsEnabled && dialect.isEndOfOptions(token) {
			ownership := tokenOwnership{
				Role:    tokenRoleEndOfOptions,
				Command: s.current,
			}
			claimToken(&s.result, s.index, ownership)
			s.flagsEnabled = false
			s.genericEndOfOptions = grammarTokenAt(s.index)
			s.index++
			continue
		}

		flagAllowed := s.flagsEnabled && (s.route != grammarRouteArguments || dialect.flagOrder == FlagOrderInterspersed)
		if flagAllowed {
			if s.initialCluster() && !isHyphenLeadingToken(token) && s.matchCluster(view, dialect, token).recognized && s.dashlessCompetingOwner(view, dialect, token) {
				issueToken := grammarTokenAt(s.index)
				issue := grammarIssue{
					Kind:       grammarIssueAmbiguousOwnership,
					TokenIndex: issueToken,
					Command:    s.current,
				}
				s.appendIssue(issue)
				s.ownershipCertain = false
				break
			}
			flow := s.scanFlagToken(view, dialect, mode, conditionLenBeforeToken)
			if flow == tokenScanStop {
				break scanLoop
			}
			if flow == tokenScanContinue {
				continue
			}
		}

		if s.flagsEnabled {
			known := matchSelectedFlagsFrontier(view, s.flagFrontier, dialect, token)
			if known.ambiguous {
				tokenIndex := grammarTokenAt(s.index)
				issue := grammarIssue{
					Kind:       grammarIssueAmbiguousFlag,
					TokenIndex: tokenIndex,
					Command:    s.current,
					Flags:      known.candidates,
				}
				s.appendIssue(issue)
				s.ownershipCertain = false
				break
			}
			if known.found {
				tokenIndex := grammarTokenAt(s.index)
				issue := grammarIssue{
					Kind:       grammarIssueMisplacedFlag,
					TokenIndex: tokenIndex,
					Command:    s.current,
					Flags:      []FlagSpellingID{known.spelling.id},
				}
				s.appendIssue(issue)
				s.ownershipCertain = false
				break
			}
		}

		if s.route == grammarRouteSelecting {
			flow := s.scanSelectingToken(view, dialect, token)
			if flow == tokenScanStop {
				break
			}
			if flow == tokenScanContinue {
				continue
			}
		}

		s.route = grammarRouteArguments
		s.dashlessClosed = true
		argumentView := effectiveGrammarScope(s.operation, s.analysis, s.model, s.result.SelectedProfiles)
		frontierToken := grammarTokenAt(s.index)
		_, settled = s.ensureArgumentFrontier(argumentView, frontierToken)
		if !settled {
			s.ownershipCertain = false
			break
		}
		tokenKind := lexicalFrontierOrdinary
		if isHyphenLeadingToken(token) {
			tokenKind = lexicalFrontierUnknownHyphen
		}
		globalWindow := globalFlagRecognitionWindow(s.flagsEnabled, grammarRouteSelecting, dialect)
		decision := s.argumentFrontier.lexicalDecision(s.args, s.index, s.genericEndOfOptions, globalWindow, tokenKind)
		if mode == grammarScanComplete {
			decision = decision.resolve(s.args, s.index, s.genericEndOfOptions)
		}
		action, single := decision.only()
		if !single && len(decision.actions) != 0 {
			issueToken := grammarTokenAt(s.index)
			issue := grammarIssue{
				Kind:       grammarIssueAmbiguousOwnership,
				TokenIndex: issueToken,
				Command:    s.current,
			}
			s.appendIssue(issue)
			s.ownershipCertain = false
			break
		}
		if !single {
			action = lexicalFrontierActionPositional
		}
		switch action {
		case lexicalFrontierActionUnknownFlag:
			if s.scanUnknownFlag(token) == tokenScanContinue {
				continue
			}
			break scanLoop
		case lexicalFrontierActionPassThrough:
			paths := decision.transitions[lexicalFrontierActionPassThrough]
			s.passThrough(paths)
			continue
		default:
			if transitions := decision.transitions[lexicalFrontierActionPositional]; len(transitions) != 0 {
				s.argumentFrontier.paths = transitions
			} else {
				s.argumentFrontier.paths = nil
			}
			s.argumentFrontier.indices = append(s.argumentFrontier.indices, s.index)
			s.index++
		}
	}
}

func (s *grammarScanner) passThrough(paths []argumentPath) {
	frontier := &s.argumentFrontier
	frontier.paths = paths
	frontier.indices = append(frontier.indices, s.index)
	accept := func(_ argumentPath, term argumentTermGrammar) bool {
		return term.Kind() == ArgumentTermPassThrough
	}
	for next := s.index + 1; next < len(s.args); next++ {
		if !frontier.consume(s.args, next, s.genericEndOfOptions, accept) {
			break
		}
	}
	s.flagsEnabled = false
	s.index = len(s.args)
}

func (s *grammarScanner) scanDelegatedToken(view grammarView) bool {
	tokenIndex := grammarTokenAt(s.index)
	_, settled := s.ensureArgumentFrontier(view, tokenIndex)
	if !settled {
		s.ownershipCertain = false
		return false
	}
	accept := func(_ argumentPath, term argumentTermGrammar) bool {
		return term.Kind() == ArgumentTermPassThrough
	}
	if !s.argumentFrontier.consume(s.args, s.index, s.genericEndOfOptions, accept) {
		s.ownershipCertain = false
		return false
	}
	s.index++
	return true
}

func (s *grammarScanner) scanPreferSubcommands(view grammarView, mode grammarScanMode) bool {
	type probeStep struct {
		parent CommandID
		entry  commandEntryGrammar
		index  int
	}
	commitSteps := func(steps []probeStep) {
		for _, step := range steps {
			s.recordUnevaluatedDefaults()
			ownership := tokenOwnership{
				Role:         tokenRoleCommand,
				Command:      step.parent,
				CommandEntry: step.entry.id,
				Match:        nameMatchKindExact,
			}
			claimToken(&s.result, step.index, ownership)
			s.current = step.entry.target
			s.result.Selection.Selected = s.current
			s.result.Selection.Path = append(s.result.Selection.Path, s.current)
			if s.flagFrontierValid {
				s.flagFrontier.extend(view, s.current)
			}
			selection := selectionStep{
				Entry:    step.entry.id,
				Input:    s.result.Ownership[step.index].Origin,
				Commands: []CommandID{step.parent, s.current},
			}
			s.result.Selection.Steps = append(s.result.Selection.Steps, selection)
			s.index = step.index + 1
		}
	}

	probeCmd := s.current
	probeIdx := s.index
	var tentative []probeStep
	var bestSteps []probeStep
	for probeIdx < len(s.args) {
		word := s.args[probeIdx]
		probeDialect, ok := view.Dialect(probeCmd)
		if !ok || isHyphenLeadingToken(word) || probeDialect.isEndOfOptions(word) {
			break
		}
		match := matchCommandChild(view, probeCmd, probeDialect, word)
		if !match.found || match.ambiguous || match.match != nameMatchKindExact || match.entry.kind != CommandEntryCanonical || !match.enabled || commandMatchLifecycleIssue(s.analysis, match) != grammarIssueNone {
			break
		}
		tentative = append(tentative, probeStep{
			parent: probeCmd,
			entry:  match.entry,
			index:  probeIdx,
		})
		probeCmd = match.entry.target
		probeIdx++
		if childTerm, childDelegated := delegatedTermFor(view, probeCmd); childDelegated {
			bestSteps = slices.Clone(tentative)
			if !childTerm.PreferSubcommands() {
				break
			}
		}
	}

	if mode == grammarScanStreaming && probeIdx == len(s.args) && len(tentative) != 0 {
		// Wait for complete input or a breaking token before committing a tentative prefix.
		return false
	}
	if mode == grammarScanPrefix && probeIdx == len(s.args) && len(tentative) != 0 {
		commitSteps(tentative)
		s.flagsEnabled = false
		s.dashlessClosed = true
		s.enterDelegationIfApplicable(view)
		return true
	}

	commitSteps(bestSteps)
	s.delegated = true
	s.flagsEnabled = false
	s.dashlessClosed = true
	s.route = grammarRouteArguments
	return true
}

func (s *grammarScanner) terminalAction(view grammarView, dialect dialect, token string) (ActionEntryID, nameMatchKind, bool) {
	flag := matchActionFlagsFrontier(s.flagFrontier, dialect, token)
	if flag.found && !flag.ambiguous && flag.enabled && flagMatchLifecycleIssue(s.analysis, flag) == grammarIssueNone {
		return flag.action.id, flag.match, true
	}
	command := matchChild(view, s.current, dialect, token)
	if command.found && !command.ambiguous && command.action.present() && command.enabled && commandMatchLifecycleIssue(s.analysis, command) == grammarIssueNone {
		return command.action, command.match, true
	}
	return 0, nameMatchKindNone, false
}

func firstActionInput(tokens []tokenOwnership, action ActionEntryID) grammarTokenIndex {
	for index, token := range tokens {
		if token.ActionEntry == action {
			tokenIndex := grammarTokenAt(index)
			return tokenIndex
		}
	}
	return grammarTokenIndex{}
}

func (r *grammarResult) appendActionConflictIssue(operation *invocation, command CommandID, input grammarTokenIndex, action ActionEntryID) {
	if !input.present() || !action.present() {
		return
	}
	issue := grammarIssue{
		Kind:       grammarIssueActionConflict,
		TokenIndex: input,
		Command:    command,
		Actions:    []ActionEntryID{action},
	}
	r.appendIssue(operation, issue)
}

func (m *model) entrySelectionCommands(grammar grammarView, parent CommandID, entry commandEntryGrammar) ([]CommandID, bool) {
	if entry.kind != CommandEntryShortcut {
		return []CommandID{entry.target}, true
	}
	path, err := m.commandPath(grammar, parent, entry.target)
	if err != nil || len(path.steps) == 0 {
		return nil, false
	}
	return path.commands(), true
}

func (s *grammarScanner) snapshot() grammarPrefixResult {
	cloned := cloneGrammarScannerResult(s.result)
	result := finalizedGrammarResult(s.args, cloned)
	var occurrences map[FlagID]int
	if len(s.occurrences) != 0 {
		occurrences = make(map[FlagID]int, len(s.occurrences))
		maps.Copy(occurrences, s.occurrences)
	}
	pendingFlagValue := cloneFlagOccurrence(s.pendingFlagValue)
	frontier := s.argumentFrontier.clone()
	value := grammarPrefixResult{
		Grammar:             result,
		Current:             s.current,
		FlagsEnabled:        s.flagsEnabled,
		delegated:           s.delegated,
		dashlessClosed:      s.dashlessClosed,
		GenericEndOfOptions: s.genericEndOfOptions,
		FlagOccurrences:     occurrences,
		PendingFlagValue:    pendingFlagValue,
		argumentFrontier:    frontier,
		route:               s.route,
		actionIncompatible:  s.actionIncompatible,
	}

	return value
}

// newPrefixScanner starts incremental recognition without finalizing the prefix.
func newPrefixScanner(ctx context.Context, op *invocation, b *branch, input scannerInput, skip grammarTokenIndex, demands grammarDemands) *grammarScanner {
	s := newScanner(ctx, op, b, input, skip, demands)
	s.scan(grammarScanStreaming)
	return s
}

func (s *grammarScanner) prefix() grammarPrefixResult {
	if s.index == len(s.args) {
		return s.snapshot()
	}
	preview := s.clone()
	preview.scan(grammarScanPrefix)
	return preview.snapshot()
}

func (s *grammarScanner) append(text string, binding scannerInputBinding) {
	s.args = append(s.args, text)
	s.bindings = append(s.bindings, binding)
	s.scan(grammarScanStreaming)
}

// ready reports whether the settled prefix permits response recognition.
func (s *grammarScanner) ready() bool {
	if s == nil {
		return false
	}
	if !s.ownershipCertain {
		return false
	}
	if len(s.result.Issues) != 0 {
		return false
	}
	if len(s.result.IncompleteNamespaces) != 0 {
		return false
	}
	diagnosticLimit := s.operation.DiagnosticLimit()
	return !grammarDiagnosticLimitReached(&s.result, diagnosticLimit)
}

// responseRecognitionEnabled establishes only the dialect fact needed for
// response marker recognition. Common response acquisition must not close the
// scope-entry selector window when every possible profile agrees on it.
func (s *grammarScanner) responseRecognitionEnabled(next string) bool {
	if !s.ready() || s.route == grammarRouteTerminalAction || s.delegated {
		return false
	}
	grammar, ok := operationGrammarScope(s.operation, s.analysis, s.result.SelectedProfiles)
	if !ok {
		return false
	}
	if _, isDelegated := delegatedTermFor(grammar, s.current); isDelegated {
		return false
	}
	current, ok := grammar.Dialect(s.current)
	if !ok {
		return false
	}
	if s.index != len(s.args) {
		return current.responseFiles
	}
	if !s.analysis.model.profilePending(s.current, s.result.SelectedProfiles) {
		return current.responseFiles
	}
	if s.analysis.model.prefixConsumes(grammar, s.result.Selection.Path, current, next) {
		return current.responseFiles
	}
	if current.responseFiles {
		common := true
		for _, profile := range grammar.Profiles(s.current) {
			alternative, valid := grammar.ProfileDialect(profile)
			if !valid || !alternative.responseFiles {
				common = false
				break
			}
		}
		if common {
			return true
		}
	}
	// A profile-dependent response marker requires the established selector.
	// Do not close the selector merely to examine an ordinary non-marker token.
	if s.establishedOnly {
		s.ownershipCertain = false
		return false
	}
	if s.rootAvailabilityPending {
		if !s.probeFrontendProfile(grammar) {
			return false
		}
	} else {
		tokenIndex := grammarTokenAt(s.index)
		if !s.resolveProfile(grammar, s.current, tokenIndex) {
			s.ownershipCertain = false
			return false
		}
	}
	s.flagFrontierValid = false
	grammar, ok = operationGrammarScope(s.operation, s.analysis, s.result.SelectedProfiles)
	if !ok {
		return false
	}
	current, ok = grammar.Dialect(s.current)
	return ok && current.responseFiles
}

func (s *grammarScanner) completeSelection() {
	s.scan(grammarScanComplete)
	if s.rootAvailabilityPending {
		s.rewindRoutePrefix()
		s.settleRootAvailability()
		s.scan(grammarScanComplete)
	}

	boundary := grammarTokenAt(len(s.args))
	if s.ownershipCertain && s.analysis.model.profilePending(s.current, s.result.SelectedProfiles) {
		view := effectiveGrammarScope(s.operation, s.analysis, s.model, s.result.SelectedProfiles)
		if !s.resolveProfile(view, s.current, boundary) {
			s.ownershipCertain = false
		}
	}
	if s.ownershipCertain && !s.result.Selection.Action.present() && s.route == grammarRouteSelecting {
		if !s.settleDefaults(boundary) {
			s.ownershipCertain = false
		}
		if s.ownershipCertain {
			s.automaticHelp()
		}
	}
	s.result.ActionRecognitionClosed = s.ownershipCertain && s.index >= len(s.args) &&
		len(s.result.IncompleteNamespaces) == 0
}

func (b *branch) analyze(ctx context.Context, operation *invocation, input scannerInput, demands grammarDemands, valueLanguages grammarValueLanguageDemandFunc) grammarResult {
	args := input.args
	scanner := newScanner(ctx, operation, b, input, grammarTokenIndex{}, demands)
	scanner.completeSelection()
	if scanner.frontendPrefixCommitted && scanner.result.Selection.ActionSelected() {
		// The exact exporter lane excludes business namespace demand only for
		// export. A Help or Version action must use ordinary recognition. The
		// response inputs are already committed; early selector settlement is
		// reused through the invocation's dependency seed.
		scanner = newScanner(ctx, operation, b, input, grammarTokenIndex{}, demands)
		scanner.frontendExport = 0
		scanner.settleRootAvailability()
		scanner.completeSelection()
	}
	boundary := grammarTokenAt(len(args))

	if scanner.route == grammarRouteTerminalAction && (scanner.ownershipCertain || scanner.result.Truncated) {
		if scanner.actionIncompatible.present() {
			issue := grammarIssue{
				Kind:       grammarIssueUnexpectedInput,
				TokenIndex: scanner.actionIncompatible,
				Command:    scanner.current,
			}
			scanner.appendIssue(issue)
		}
		return finalizedGrammarResult(args, scanner.result)
	}
	if !scanner.ownershipCertain {
		return finalizedGrammarResult(args, scanner.result)
	}
	if terminalMissingFlagValue(scanner.result.Issues) {
		return finalizedGrammarResult(args, scanner.result)
	}
	if scanner.result.Selection.ActionSelected() {
		return finalizedGrammarResult(args, scanner.result)
	}

	view := effectiveGrammarScope(operation, b, scanner.model, scanner.result.SelectedProfiles)
	var settled bool
	initialArgumentIndex := firstIndex(scanner.argumentFrontier.indices)
	view, settled = scanner.ensureArgumentFrontier(view, initialArgumentIndex)
	if !settled {
		scanner.ownershipCertain = false
		return finalizedGrammarResult(args, scanner.result)
	}
	scanner.result.ArgumentFormAllocationReached = true
	argumentForms := view.ArgumentForms(scanner.current)
	allocation, formEvaluations, issue := scanner.allocateArgumentFrontier(valueLanguages, argumentForms)
	scanner.result.ArgumentForms = formEvaluations
	issueIndex, issuePresent := issue.TokenIndex.value()
	if issue.Kind == grammarIssueNoArgumentForm && !issue.ArgumentTerm.present() && issue.TokenIndex == firstIndex(scanner.argumentFrontier.indices) && issuePresent && issueIndex < len(args) && commandHasSelectableChildren(b.model, view, scanner.current) {
		probeForms := view.ArgumentForms(scanner.current)
		probe := newArgumentFrontier(probeForms)
		tokenKind := lexicalFrontierOrdinary
		if isHyphenLeadingToken(args[issueIndex]) {
			tokenKind = lexicalFrontierUnknownHyphen
		}
		global := flagRecognitionEligible
		if endOfOptions, present := scanner.genericEndOfOptions.value(); present && endOfOptions < issueIndex {
			global = flagRecognitionTransferred
		}
		decision := probe.lexicalDecision(args, issueIndex, scanner.genericEndOfOptions, global, tokenKind)
		decision = decision.resolve(args, issueIndex, scanner.genericEndOfOptions)
		_, positionalOwner := decision.actions[lexicalFrontierActionPositional]
		_, passThroughOwner := decision.actions[lexicalFrontierActionPassThrough]
		if !positionalOwner && !passThroughOwner {
			issue.Kind = grammarIssueUnknownCommand
		}
	}
	if issue.Kind == grammarIssueUnavailableArgument {
		unavailableForms := view.ArgumentForms(scanner.current)
		if lifecycleKind, term := unavailableArgumentLifecycleIssue(b, unavailableForms, issue.Forms); lifecycleKind != grammarIssueNone {
			issue.Kind = lifecycleKind
			issue.ArgumentTerm = term
		}
	}
	if issue.Kind != grammarIssueNone {
		issue.Command = scanner.current
		scanner.appendIssue(issue)
		return finalizedGrammarResult(args, scanner.result)
	}
	scanner.result.Arguments = allocation
	claimArgumentAllocation(&scanner.result, view, allocation)
	view, settled = scanner.applyRequiredFlagAvailability(view, boundary)
	if !settled {
		scanner.ownershipCertain = false
		return finalizedGrammarResult(args, scanner.result)
	}
	requiredPath := scanner.requiredFlagPath()
	appendMissingFlagOccurrences(&scanner.result, operation, view, requiredPath, scanner.occurrences)
	return finalizedGrammarResult(args, scanner.result)
}

func commandHasSelectableChildren(model *model, view grammarView, command CommandID) bool {
	for _, entry := range view.CommandEntries(command) {
		target, ok := model.Command(entry.target)
		if !ok {
			continue
		}
		if target.origin != DeclarationOriginFrontend {
			return true
		}
	}
	return false
}

type tokenRole uint8

const (
	tokenRoleUnowned tokenRole = iota
	tokenRoleCommand
	tokenRoleAction
	tokenRoleFlag
	tokenRoleFlagValue
	tokenRoleFlagTerminator
	tokenRolePositional
	tokenRoleLiteral
	tokenRoleTokenLanguage
	tokenRoleEndOfOptions
	tokenRoleResponseFile
	tokenRoleRemainder
	tokenRolePassThrough
)

type nameMatchKind uint8

const (
	nameMatchKindNone nameMatchKind = iota
	nameMatchKindExact
	nameMatchKindUniquePrefix
)

// tokenOwnership is the private single-assignment ownership result for one
// invocation argument token. Attached flag values remain owned by the flag
// token; separate flag values receive TokenRoleFlagValue.
type tokenOwnership struct {
	Role         tokenRole
	Command      CommandID
	CommandEntry CommandEntryID
	ActionEntry  ActionEntryID
	Flag         FlagID
	FlagSpelling FlagSpellingID
	ArgumentForm ArgumentFormID
	ArgumentTerm ArgumentTermID
	Destination  ValueID
	Origin       InputOriginID
	Match        nameMatchKind
	Form         flagValueForm
	Occurrence   int
	Element      int
}

// tokenObservation is the smallest lexical unit that receives independent
// semantic ownership. Physical input entries remain separate so compound
// entries such as short-flag clusters can project several authoritative token
// observations without fabricating one owner for the original argv entry.
type tokenObservation struct {
	Text          string
	Origin        InputOriginID
	PhysicalIndex int
	Start         int
	End           int
	Ownership     tokenOwnership
}

type selectionStep struct {
	Entry    CommandEntryID
	Default  CommandDefaultID
	Input    InputOriginID
	Commands []CommandID
}

type actionTrigger uint8

const (
	actionTriggerNone actionTrigger = iota
	actionTriggerEmpty
	actionTriggerStructural
)

type commandSelection struct {
	Root          CommandID
	Selected      CommandID
	Path          []CommandID
	Steps         []selectionStep
	Action        ActionEntryID
	ActionKind    intrinsicAction
	ActionTrigger actionTrigger
}

func (s commandSelection) ActionSelected() bool {
	return s.ActionKind != intrinsicActionInvalid
}

type flagOccurrenceForm uint8

const (
	flagOccurrenceFormNone flagOccurrenceForm = iota
	flagOccurrenceFormImplicit
	flagOccurrenceFormSeparate
	flagOccurrenceFormJoined
	flagOccurrenceFormAssigned
)

type flagOccurrence struct {
	SelectionOrigin InputOriginID
	MemberStart     int
	MemberEnd       int
	Occurrence      int
	Flag            FlagID
	Spelling        FlagSpellingID
	Command         CommandID
	Destination     ValueID
	TokenIndex      int
	ValueIndices    []int
	TerminatorIndex grammarTokenIndex
	Attached        string
	Form            flagValueForm
	OccurrenceForm  flagOccurrenceForm
}

func (o flagOccurrence) attachedValue() (string, bool) {
	switch o.OccurrenceForm {
	case flagOccurrenceFormJoined, flagOccurrenceFormAssigned:
		return o.Attached, true
	case flagOccurrenceFormNone, flagOccurrenceFormImplicit, flagOccurrenceFormSeparate:
		return "", false
	default:
		return "", false
	}
}

func (o flagOccurrence) separateValueElementOffset() int {
	if _, ok := o.attachedValue(); ok {
		return 1
	}
	return 0
}

type argumentAllocation struct {
	Form  ArgumentFormID
	Terms []termAllocation
}

type formStatus uint8

const (
	formUnknown formStatus = iota
	formNoMatch
	formRejected
	formAccepted
	formAmbiguousAllocation
	formFailed
	formBlocked
)

type argumentFormEvaluation struct {
	Form   ArgumentFormID
	Status formStatus
}

type termAllocation struct {
	Term    ArgumentTermID
	Indices []int
}

type grammarIssueKind uint8

const (
	grammarIssueNone grammarIssueKind = iota
	grammarIssueMissingDialect
	grammarIssueAmbiguousName
	grammarIssueBlockedExplicitEntry
	grammarIssueAmbiguousFlag
	grammarIssueMisplacedFlag
	grammarIssueUnknownFlag
	grammarIssueUnknownCommand
	grammarIssueMissingFlagValue
	grammarIssuePrematureFlagTerminator
	grammarIssueTooManyFlagOccurrences
	grammarIssueMissingFlagOccurrence
	grammarIssueAmbiguousOwnership
	grammarIssueNoArgumentForm
	grammarIssueAmbiguousArgumentForm
	grammarIssueAmbiguousFormAllocation
	grammarIssueRejectedArgumentForm
	grammarIssueArgumentFormFailure
	grammarIssueUnexpectedInput
	grammarIssueActionConflict
	grammarIssueProfileSelection
	grammarIssueUnavailableCommand
	grammarIssueUnavailableFlag
	grammarIssueUnavailableArgument
	grammarIssueNotIntroducedCommand
	grammarIssueNotIntroducedFlag
	grammarIssueNotIntroducedArgument
	grammarIssueRemovedCommand
	grammarIssueRemovedFlag
	grammarIssueRemovedArgument
	grammarIssueConditionEvaluation
	grammarIssueAmbiguousDefault
	grammarIssueBlockedDefault
)

type grammarIssue struct {
	Kind             grammarIssueKind
	TokenIndex       grammarTokenIndex
	Command          CommandID
	Entries          []CommandEntryID
	Actions          []ActionEntryID
	Flags            []FlagSpellingID
	Members          []FlagSpellingID
	FlagDeclarations []FlagID
	Forms            []ArgumentFormID
	ArgumentTerm     ArgumentTermID
	Defaults         []CommandDefaultID
	ConditionTarget  conditionTarget
	parserFailures   []argumentFailureObservation
	blockedBy        []ValueID
	Err              error
}

// grammarNamespaceMaterialization reports the result of one demand for a
// command's dynamic child namespace. Changed means the operation-effective
// application model may have advanced and grammar must refresh its model.
// Complete means no provider output capable of changing this namespace remains
// unresolved for this operation.
type grammarNamespaceMaterialization struct {
	Changed  bool
	Complete bool
}

// grammarNamespaceDemand is the authoritative structural prefix available at
// the instant one dynamic child namespace becomes demanded. Grammar contains
// only ownership already committed before the unresolved child token; it does
// not include or guess ownership for that token or later input.
type grammarNamespaceDemand struct {
	Command   CommandID
	Grammar   grammarResult
	Candidate CommandCandidate
	Discovery bool
}

// grammarNamespaceDemandFunc materializes one dynamic namespace demand against
// the current grammar execution owners. Grammar invokes it while command
// selection is open whenever applicable providers must settle before
// authoritative recognition of the immediate namespace.
type grammarNamespaceDemandFunc func(*branch, context.Context, *invocation, grammarNamespaceDemand) grammarNamespaceMaterialization

// grammarConditionDemand identifies one structural availability condition at
// the exact grammar frontier before its target may influence recognition or
// ownership. The demand function must resolve only dependencies legal at that
// frontier; it must not reparse or revise already-owned input.
type grammarConditionDemand struct {
	Policy  conditionPolicyRecord
	Grammar grammarResult
}

// grammarConditionMaterialization carries one structural condition outcome and
// any causal semantic failure that prevented ordinary evaluation.
type grammarConditionMaterialization struct {
	Outcome       conditionOutcome
	Err           error
	SupplyBlocked bool
}

// grammarConditionDemandFunc evaluates one structural availability condition
// against the current grammar execution owners. Satisfied means the declaration
// participates, Unsatisfied means it is known but unavailable, and
// Blocked/Unsupported are analysis failures rather than false conditions.
type grammarConditionDemandFunc func(*branch, context.Context, *invocation, grammarConditionDemand) grammarConditionMaterialization

// grammarDefaultDemand identifies one effective command-default relationship at
// the exact selection point before parent positional ownership. The demand function
// may settle only the condition dependencies legal at that frontier.
type grammarDefaultDemand struct {
	Default defaultRecord
	Grammar grammarResult
}

// grammarDefaultDemandFunc evaluates a conditional default relationship against
// the current grammar execution owners. Unconditional defaults are handled
// directly by grammar and never call it.
type grammarDefaultDemandFunc func(*branch, context.Context, *invocation, grammarDefaultDemand) grammarConditionMaterialization

// grammarValueLanguageDemand identifies a destination whose invocation-scoped
// scalar language must be materialized after one positional form's structural
// allocation is frozen and before that allocation is classified by conversion.
type grammarValueLanguageDemand struct {
	Destination ValueID
	Grammar     grammarResult
}

// grammarValueLanguageDemandFunc realizes an invocation-scoped destination
// language against the current grammar execution owners without changing the
// already-frozen positional allocation.
type grammarValueLanguageDemandFunc func(*branch, context.Context, *invocation, grammarValueLanguageDemand) dynamicDomainOutcome

type defaultSelectionStatus uint8

const (
	defaultSelectionUnknown defaultSelectionStatus = iota
	defaultSelectionNotEvaluated
	defaultSelectionNone
	defaultSelectionSelected
	defaultSelectionAmbiguous
	defaultSelectionBlocked
)

type defaultSelection struct {
	// SupplyBlocked means all blocked candidates await the failed supply owner.
	SupplyBlocked bool
	Status        defaultSelectionStatus
	Candidates    []CommandDefaultID
	Applicable    []CommandDefaultID
	Blocked       []CommandDefaultID
	Selected      CommandDefaultID
	Failures      []error
}

type grammarConditionObservation struct {
	Target  conditionTarget
	Effect  ConditionEffect
	Outcome conditionOutcome
}

type grammarResult struct {
	input                scannerInput
	Selection            commandSelection
	Ownership            []tokenOwnership
	Tokens               []tokenObservation
	Occurrences          []flagOccurrence
	Arguments            argumentAllocation
	ArgumentForms        []argumentFormEvaluation
	Issues               []grammarIssue
	prerequisiteFailures []error
	diagnosticAdmission  diagnosticAdmission
	IncompleteNamespaces []CommandID
	SelectedProfiles     map[CommandID]GrammarProfileID
	Conditions           []grammarConditionObservation
	DefaultSelections    map[CommandID]defaultSelection
	DefaultConditions    map[CommandDefaultID]conditionOutcome
	Truncated            bool

	// ActionRecognitionClosed records that the complete admitted input was
	// consumed with certain ownership and no demanded namespace remains open.
	// It says nothing about argument-form allocation or operation success.
	ActionRecognitionClosed bool
	// ArgumentFormAllocationReached records that argument-form allocation was
	// actually invoked. A later conversion, policy or publication failure does
	// not clear it.
	ArgumentFormAllocationReached bool

	tokenOverrides map[int][]tokenObservation
}

type grammarRoute uint8

const (
	grammarRouteSelecting grammarRoute = iota
	grammarRouteHelpPath
	grammarRouteArguments
	grammarRouteTerminalAction
)

type flagRecognitionWindow uint8

const (
	flagRecognitionEligible flagRecognitionWindow = iota
	flagRecognitionPlacementClosed
	flagRecognitionTransferred
)

func globalFlagRecognitionWindow(flagsEnabled bool, route grammarRoute, dialect dialect) flagRecognitionWindow {
	if !flagsEnabled {
		return flagRecognitionTransferred
	}
	if route == grammarRouteArguments && dialect.flagOrder == FlagOrderBeforeArguments {
		return flagRecognitionPlacementClosed
	}
	return flagRecognitionEligible
}

func (p argumentPath) flagWindow(global flagRecognitionWindow) flagRecognitionWindow {
	if global == flagRecognitionTransferred || p.transferred() {
		return flagRecognitionTransferred
	}
	return global
}

// grammarPrefixResult is the structural state after consuming a strict argv
// prefix without applying end-of-invocation completeness requirements. It is
// used by incomplete-input operations such as Completion so they share the
// ordinary grammar recognizer rather than reconstructing command/flag state.
type grammarPrefixResult struct {
	Grammar             grammarResult
	Current             CommandID
	FlagsEnabled        bool
	delegated           bool
	dashlessClosed      bool
	GenericEndOfOptions grammarTokenIndex
	FlagOccurrences     map[FlagID]int
	PendingFlagValue    *flagOccurrence
	argumentFrontier    argumentFrontier

	route              grammarRoute
	actionIncompatible grammarTokenIndex
}

func (p grammarPrefixResult) Selecting() bool {
	return p.route == grammarRouteSelecting
}

func (p grammarPrefixResult) HelpPath() bool {
	return p.route == grammarRouteHelpPath
}

func (p grammarPrefixResult) Arguments() bool {
	return p.route == grammarRouteArguments
}

func (p grammarPrefixResult) TerminalAction() bool {
	return p.route == grammarRouteTerminalAction
}

func (p grammarPrefixResult) CommandPathOpen() bool {
	return p.Selecting() || p.HelpPath()
}

func adoptGrammarPrefixRoute(prefix, source grammarPrefixResult) grammarPrefixResult {
	prefix.route = source.route
	return prefix
}

func checkedUint32FromInt(value int) uint32 {
	if value < 0 {
		panic("invocation: negative integer conversion")
	}
	converted := uint64(value)
	if converted > uint64(^uint32(0)) {
		panic("invocation: integer conversion overflow")
	}
	return uint32(converted)
}

func checkedUint64FromInt(value int) uint64 {
	if value < 0 {
		panic("invocation: negative integer conversion")
	}
	return uint64(value)
}

type lexicalFrontierTokenKind uint8

const (
	lexicalFrontierOrdinary lexicalFrontierTokenKind = iota
	lexicalFrontierGenericEndOfOptions
	lexicalFrontierKnownFlag
	lexicalFrontierUnknownHyphen
)

type lexicalFrontierAction uint8

const (
	lexicalFrontierActionNone lexicalFrontierAction = iota
	lexicalFrontierActionPositional
	lexicalFrontierActionPassThrough
	lexicalFrontierActionFlag
	lexicalFrontierActionMisplacedFlag
	lexicalFrontierActionEndOfOptions
	lexicalFrontierActionUnknownFlag
)

type lexicalFrontierDecision struct {
	actions     map[lexicalFrontierAction]struct{}
	transitions map[lexicalFrontierAction][]argumentPath
}

func (d *lexicalFrontierDecision) add(action lexicalFrontierAction, target *argumentPath) {
	if d.actions == nil {
		d.actions = make(map[lexicalFrontierAction]struct{})
	}
	d.actions[action] = struct{}{}
	if target == nil {
		return
	}
	if d.transitions == nil {
		d.transitions = make(map[lexicalFrontierAction][]argumentPath)
	}
	d.transitions[action] = appendUniqueArgumentPath(d.transitions[action], *target)
}

func (d *lexicalFrontierDecision) only() (lexicalFrontierAction, bool) {
	if len(d.actions) != 1 {
		return lexicalFrontierActionNone, false
	}
	for action := range d.actions {
		return action, true
	}
	return lexicalFrontierActionNone, false
}

func (f *argumentFrontier) lexicalDecision(args []string, index int, genericEndOfOptions grammarTokenIndex, global flagRecognitionWindow, tokenKind lexicalFrontierTokenKind) lexicalFrontierDecision {
	var decision lexicalFrontierDecision
	variants := f.variants()
	if len(variants) == 0 {
		switch tokenKind {
		case lexicalFrontierGenericEndOfOptions:
			if global != flagRecognitionTransferred {
				decision.add(lexicalFrontierActionEndOfOptions, nil)
			}
		case lexicalFrontierKnownFlag:
			switch global {
			case flagRecognitionEligible:
				decision.add(lexicalFrontierActionFlag, nil)
			case flagRecognitionPlacementClosed:
				decision.add(lexicalFrontierActionMisplacedFlag, nil)
			case flagRecognitionTransferred:
			}
		case lexicalFrontierUnknownHyphen:
			if global == flagRecognitionEligible {
				decision.add(lexicalFrontierActionUnknownFlag, nil)
			}
		case lexicalFrontierOrdinary:
		}
		return decision
	}
	for _, path := range variants {
		window := path.flagWindow(global)
		switch tokenKind {
		case lexicalFrontierOrdinary:
		case lexicalFrontierGenericEndOfOptions:
			if window != flagRecognitionTransferred {
				decision.add(lexicalFrontierActionEndOfOptions, &path)
				continue
			}
		case lexicalFrontierKnownFlag:
			switch window {
			case flagRecognitionEligible:
				decision.add(lexicalFrontierActionFlag, &path)
				continue
			case flagRecognitionPlacementClosed:
				decision.add(lexicalFrontierActionMisplacedFlag, &path)
				continue
			case flagRecognitionTransferred:
			}
		case lexicalFrontierUnknownHyphen:
			if window == flagRecognitionEligible {
				ownsUnknownHyphen := func(_ argumentPath, term argumentTermGrammar) bool {
					return term.ownsUnknownHyphen(args[index])
				}
				transition, ok := path.transition(ArgumentTermID(0), args, index, genericEndOfOptions, ownsUnknownHyphen)
				if !ok {
					decision.add(lexicalFrontierActionUnknownFlag, &path)
					continue
				}
				action := lexicalFrontierActionPositional
				if transition.term.Kind() == ArgumentTermPassThrough {
					action = lexicalFrontierActionPassThrough
				}
				decision.add(action, &transition.target)
				continue
			}
		}
		transition, ok := path.transition(ArgumentTermID(0), args, index, genericEndOfOptions, nil)
		if !ok {
			continue
		}
		action := lexicalFrontierActionPositional
		if transition.term.Kind() == ArgumentTermPassThrough {
			action = lexicalFrontierActionPassThrough
		}
		decision.add(action, &transition.target)
	}
	return decision
}

type lexicalFrontierAlternative struct {
	action lexicalFrontierAction
	path   argumentPath
}

// resolve uses fixed remaining input only to
// discard structural histories that provably cannot complete. Allocation
// preference is then applied within each argument form before incompatible
// external lexical actions are exposed to the scanner.
func (d *lexicalFrontierDecision) resolve(args []string, index int, genericEndOfOptions grammarTokenIndex) lexicalFrontierDecision {
	if len(d.actions) <= 1 || len(d.transitions) == 0 {
		return *d
	}

	byForm := make(map[ArgumentFormID][]lexicalFrontierAlternative)
	var order []ArgumentFormID
	for action, paths := range d.transitions {
		for _, path := range paths {
			postBoundary := genericEndOfOptions
			if action == lexicalFrontierActionEndOfOptions {
				postBoundary = grammarTokenAt(index)
			}
			if !path.mayComplete(args, index+1, postBoundary) {
				continue
			}
			if _, ok := byForm[path.form.id]; !ok {
				order = append(order, path.form.id)
			}
			byForm[path.form.id] = append(byForm[path.form.id], lexicalFrontierAlternative{
				action: action,
				path:   path,
			})
		}
	}
	if len(byForm) == 0 {
		return *d
	}

	var hasStructuralOwner bool
	for _, form := range order {
		alternatives := byForm[form]
		if alternativesDiverge(alternatives) {
			paths := make([]argumentPath, 0, len(alternatives))
			for _, alternative := range alternatives {
				paths = append(paths, alternative.path)
			}
			preferred := preferArgumentPaths(paths)
			filtered := alternatives[:0]
			for _, alternative := range alternatives {
				if slices.ContainsFunc(preferred, alternative.path.equal) {
					filtered = append(filtered, alternative)
				}
			}
			clear(alternatives[len(filtered):])
			alternatives = filtered
			byForm[form] = alternatives
		}
		for _, alternative := range alternatives {
			if alternative.action == lexicalFrontierActionPositional || alternative.action == lexicalFrontierActionPassThrough {
				hasStructuralOwner = true
				break
			}
		}
	}

	var resolved lexicalFrontierDecision
	for _, form := range order {
		for _, alternative := range byForm[form] {
			if hasStructuralOwner && (alternative.action == lexicalFrontierActionMisplacedFlag || alternative.action == lexicalFrontierActionUnknownFlag) {
				continue
			}
			path := alternative.path
			resolved.add(alternative.action, &path)
		}
	}
	if len(resolved.actions) == 0 {
		return *d
	}
	return resolved
}

func alternativesDiverge(alternatives []lexicalFrontierAlternative) bool {
	if len(alternatives) <= 1 {
		return false
	}
	action := alternatives[0].action
	for _, alternative := range alternatives[1:] {
		if alternative.action != action {
			return true
		}
	}
	return false
}

func (t argumentTermGrammar) ownsUnknownHyphen(token string) bool {
	switch t.Kind() {
	case ArgumentTermLiteral:
		return t.Literal() == token
	case ArgumentTermRemainder, ArgumentTermPassThrough:
		return true
	case ArgumentTermValue, ArgumentTermTokens:
		hyphenValues := t.HyphenValues()
		return hyphenValueAllowed(hyphenValues, token)
	case ArgumentTermUnknown, ArgumentTermSequence:
		return false
	}
	return false
}

func (s *grammarScanner) ensureArgumentFrontier(view grammarView, tokenIndex grammarTokenIndex) (grammarView, bool) {
	available, settled := s.argumentAvailability(view, s.current, tokenIndex)
	if !settled {
		return view, false
	}
	forms := available.ArgumentForms(s.current)
	if !s.argumentFrontier.matches(forms) {
		s.argumentFrontier.rebuild(forms, s.args, s.genericEndOfOptions)
	}
	return available, true
}

func grammarResultFailure(operation *invocation, grammar grammarResult) error {
	diagnostics, projectionTruncated := grammarDiagnostics(operation, grammar)
	return grammarDiagnosticFailure(operation, grammar, diagnostics, grammar.Truncated || projectionTruncated)
}

func grammarDiagnostics(operation *invocation, grammar grammarResult) ([]Diagnostic, bool) {
	if operation == nil || operation.analysis == nil {
		panic("cli: grammar Diagnostic projection requires an invocation analysis")
	}
	limit := operation.DiagnosticLimit()
	result := make([]Diagnostic, 0, min(len(grammar.Issues), limit))
	model := operation.analysis.model
	var truncated bool
	for _, issue := range grammar.Issues {
		if !grammarIssueOwnsDiagnostic(issue) {
			continue
		}
		code := grammarIssueDiagnosticCode(issue)
		subject := grammarIssueSubject(model, issue)
		commandPath := model.pathNames(issue.Command)
		declaration := grammarIssueDeclaration(issue)
		suggestions := grammarIssueSuggestions(model, issue)
		base := Diagnostic{
			Code:        code,
			Subject:     subject,
			CommandPath: commandPath,
			Command:     issue.Command,
			Declaration: declaration,
			Suggestions: suggestions,
		}
		if issue.Kind == grammarIssueBlockedDefault && len(issue.Defaults) == 1 {
			base.Default = issue.Defaults[0]
		}
		if issue.Kind == grammarIssueRejectedArgumentForm {
			base.ProducerKind = ValueProducerKindArgument
			base.Tier = ResolutionTierExplicit
			base.Disposition = ValueCandidateDispositionRejected
		}
		if tokenIndex, present := issue.TokenIndex.value(); present {
			base.Origins, base.Span = grammarIssueInputContext(operation, tokenIndex)
		}
		if issue.Kind == grammarIssueArgumentFormFailure && len(issue.parserFailures) != 0 {
			base.Origins = nil
			base.Span = nil
			for _, observation := range issue.parserFailures {
				for _, origin := range observation.origins {
					if !slices.Contains(base.Origins, origin) {
						base.Origins = append(base.Origins, origin)
					}
				}
				base.Sensitive = base.Sensitive || argumentFailureSensitive(operation.analysis, observation)
			}
			base.InputSource = operation.analysis.commonOriginSource(base.Origins)
		}
		if issue.Kind == grammarIssueRejectedArgumentForm {
			if rejections, ok := normalizedInputRejections(issue.Err); ok {
				contextSensitive := grammarIssueInputSensitive(model, issue)
				remaining := max(limit-len(result), 0)
				retained := min(len(rejections), remaining)
				for _, rejection := range rejections[:retained] {
					diagnostic := base
					applyNormalizedInputRejection(operation, &diagnostic, rejection, contextSensitive)
					result = append(result, diagnostic)
				}
				if retained < len(rejections) {
					truncated = true
					break
				}
				continue
			}
		}
		if len(result) >= limit {
			truncated = true
			break
		}
		result = append(result, base)
	}
	return result, truncated
}

func grammarIssueInputContext(operation *invocation, tokenIndex int) ([]InputOriginID, *InputSpan) {
	origin, ok := operation.ArgumentOrigin(tokenIndex)
	if !ok {
		return nil, nil
	}
	origins := []InputOriginID{origin.id}
	record, ok := operation.originRecord(origin.id)
	if !ok {
		return origins, nil
	}
	span := &InputSpan{
		Source: record.span.Source,
		Entry:  record.span.Entry,
		Start: InputPosition{
			Offset: record.span.Start,
		},
		End: InputPosition{
			Offset: record.span.End,
		},
	}
	return origins, span
}

func grammarIssueSuggestions(model *model, issue grammarIssue) []string {
	if issue.Kind == grammarIssueMissingFlagValue || issue.Kind == grammarIssueActionConflict {
		return nil
	}
	grammar, ok := model.EffectiveGrammar()
	if !ok {
		return nil
	}
	var suggestions []string
	appendSuggestion := func(value string) {
		if value == "" {
			return
		}
		if slices.Contains(suggestions, value) {
			return
		}
		suggestions = append(suggestions, value)
	}
	for _, id := range issue.Entries {
		for _, entry := range grammar.CommandEntries(issue.Command) {
			if entry.id == id {
				appendSuggestion(entry.name)
				break
			}
		}
	}
	for _, id := range issue.Actions {
		for _, action := range grammar.ActionCommands(issue.Command) {
			if action.id == id {
				appendSuggestion(action.name)
				break
			}
		}
		for _, action := range grammar.ActionFlags(issue.Command) {
			if action.id == id {
				appendSuggestion(action.text)
				break
			}
		}
	}
	for _, id := range issue.Flags {
		for _, flag := range grammar.Flags(issue.Command) {
			for _, spelling := range flag.spellings {
				if spelling.id == id {
					appendSuggestion(spelling.text)
					break
				}
			}
		}
	}
	return suggestions
}

func argumentFailureSensitive(state *branch, observation argumentFailureObservation) bool {
	if state.originsSensitive(observation.origins) {
		return true
	}
	sensitive := func(term ArgumentTermID) bool { return argumentTermSensitive(state.model, term) }
	return slices.ContainsFunc(observation.terms, sensitive)
}

func grammarIssueInputSensitive(model *model, issue grammarIssue) bool {
	return argumentTermSensitive(model, issue.ArgumentTerm)
}

func argumentTermSensitive(model *model, id ArgumentTermID) bool {
	if model == nil || !id.present() {
		return false
	}
	term, ok := model.ArgumentTerm(id)
	if !ok {
		return false
	}
	if term.sourceSensitive {
		return true
	}
	destination, ok := term.Destination()
	if !ok {
		return false
	}
	record, ok := model.Destination(destination)
	return ok && record.sensitive
}

func grammarIssueSubject(model *model, issue grammarIssue) string {
	switch issue.Kind { //nolint:exhaustive // Only issue kinds with a consumer-facing declaration subject are projected here.
	case grammarIssueMissingFlagValue:
		if len(issue.Flags) != 1 {
			return ""
		}
		grammar, ok := model.EffectiveGrammar()
		if !ok {
			return ""
		}
		for _, flag := range grammar.Flags(issue.Command) {
			for _, spelling := range flag.spellings {
				if spelling.id == issue.Flags[0] {
					return spelling.text
				}
			}
		}
	case grammarIssueNoArgumentForm, grammarIssueRejectedArgumentForm:
		if !issue.ArgumentTerm.present() {
			return ""
		}
		term, ok := model.ArgumentTerm(issue.ArgumentTerm)
		if !ok || term.name == "" {
			return ""
		}
		return "<" + term.name + ">"
	case grammarIssueActionConflict:
		grammar, ok := model.EffectiveGrammar()
		if !ok {
			return ""
		}
		values := make([]string, 0, len(issue.Actions))
		for _, id := range issue.Actions {
			for _, action := range grammar.ActionCommands(issue.Command) {
				if action.id == id {
					values = append(values, action.name)
					break
				}
			}
			for _, action := range grammar.ActionFlags(issue.Command) {
				if action.id == id {
					values = append(values, action.text)
					break
				}
			}
		}
		return strings.Join(values, " and ")
	}
	return ""
}

func grammarIssueDeclaration(issue grammarIssue) DeclarationIdentity {
	declaration := privateGrammarIssueDeclaration(issue)
	return diagnosticDeclarationIdentity(declaration)
}

func privateGrammarIssueDeclaration(issue grammarIssue) diagnosticDeclaration {
	switch issue.Kind {
	case grammarIssueBlockedExplicitEntry, grammarIssueUnavailableCommand, grammarIssueNotIntroducedCommand, grammarIssueRemovedCommand:
		if len(issue.Entries) == 1 && len(issue.Actions) == 0 {
			declaration := diagnosticDeclaration{
				kind: DeclarationKindCommandEntry,
				id:   uint32(issue.Entries[0]),
			}
			return declaration
		}
		if len(issue.Actions) == 1 && len(issue.Entries) == 0 {
			declaration := diagnosticDeclaration{
				kind: DeclarationKindActionEntry,
				id:   uint32(issue.Actions[0]),
			}
			return declaration
		}
	case grammarIssueActionConflict:
		if len(issue.Actions) == 1 {
			declaration := diagnosticDeclaration{
				kind: DeclarationKindActionEntry,
				id:   uint32(issue.Actions[0]),
			}
			return declaration
		}
	case grammarIssueUnavailableFlag, grammarIssueNotIntroducedFlag, grammarIssueRemovedFlag,
		grammarIssueMissingFlagValue, grammarIssuePrematureFlagTerminator, grammarIssueTooManyFlagOccurrences, grammarIssueMisplacedFlag:
		if len(issue.Flags) == 1 && len(issue.Actions) == 0 && issue.Flags[0].present() {
			declaration := diagnosticDeclaration{
				kind: DeclarationKindFlagSpelling,
				id:   uint32(issue.Flags[0]),
			}
			return declaration
		}
		if len(issue.Actions) == 1 && len(issue.Flags) == 0 {
			declaration := diagnosticDeclaration{
				kind: DeclarationKindActionEntry,
				id:   uint32(issue.Actions[0]),
			}
			return declaration
		}
	case grammarIssueMissingFlagOccurrence:
		if len(issue.FlagDeclarations) == 1 {
			declaration := diagnosticDeclaration{
				kind: DeclarationKindFlag,
				id:   uint32(issue.FlagDeclarations[0]),
			}
			return declaration
		}
	case grammarIssueNoArgumentForm, grammarIssueRejectedArgumentForm, grammarIssueArgumentFormFailure,
		grammarIssueUnavailableArgument, grammarIssueNotIntroducedArgument, grammarIssueRemovedArgument:
		if issue.ArgumentTerm.present() {
			declaration := diagnosticDeclaration{
				kind: DeclarationKindArgumentTerm,
				id:   uint32(issue.ArgumentTerm),
			}
			return declaration
		}
		if len(issue.Forms) == 1 {
			declaration := diagnosticDeclaration{
				kind: DeclarationKindArgumentForm,
				id:   uint32(issue.Forms[0]),
			}
			return declaration
		}
	default:
		return diagnosticDeclaration{}
	}
	return diagnosticDeclaration{}
}

func grammarIssueDiagnosticCode(issue grammarIssue) DiagnosticCode {
	if issue.Kind == grammarIssueNoArgumentForm && issue.ArgumentTerm.present() {
		return DiagnosticMissingValue
	}
	return grammarDiagnosticCode(issue.Kind)
}

func grammarDiagnosticCode(kind grammarIssueKind) DiagnosticCode {
	switch kind {
	case grammarIssueAmbiguousName:
		return DiagnosticAmbiguousCommand
	case grammarIssueBlockedExplicitEntry, grammarIssueUnavailableCommand:
		return DiagnosticUnavailableCommand
	case grammarIssueUnavailableFlag:
		return DiagnosticUnavailableFlag
	case grammarIssueUnavailableArgument:
		return DiagnosticUnavailableArgument
	case grammarIssueNotIntroducedCommand:
		return DiagnosticNotIntroducedCommand
	case grammarIssueNotIntroducedFlag:
		return DiagnosticNotIntroducedFlag
	case grammarIssueNotIntroducedArgument:
		return DiagnosticNotIntroducedArgument
	case grammarIssueRemovedCommand:
		return DiagnosticRemovedCommand
	case grammarIssueRemovedFlag:
		return DiagnosticRemovedFlag
	case grammarIssueRemovedArgument:
		return DiagnosticRemovedArgument
	case grammarIssueConditionEvaluation:
		return DiagnosticInvalidValue
	case grammarIssueAmbiguousDefault:
		return DiagnosticAmbiguousCommandDefault
	case grammarIssueBlockedDefault:
		return DiagnosticBlockedCommandDefault
	case grammarIssueAmbiguousFlag:
		return DiagnosticAmbiguousFlag
	case grammarIssueMisplacedFlag:
		return DiagnosticMisplacedFlag
	case grammarIssueUnknownFlag:
		return DiagnosticUnknownFlag
	case grammarIssueUnknownCommand:
		return DiagnosticUnknownCommand
	case grammarIssueActionConflict:
		return DiagnosticActionConflict
	case grammarIssueMissingFlagValue, grammarIssuePrematureFlagTerminator:
		return DiagnosticMissingValue
	case grammarIssueTooManyFlagOccurrences, grammarIssueMissingFlagOccurrence:
		return DiagnosticRepeatedFlag
	case grammarIssueAmbiguousOwnership,
		grammarIssueAmbiguousArgumentForm,
		grammarIssueAmbiguousFormAllocation:
		return DiagnosticAmbiguousArgumentForm
	case grammarIssueRejectedArgumentForm:
		return DiagnosticInvalidValue
	case grammarIssueArgumentFormFailure:
		return DiagnosticInputParserFailure
	case grammarIssueNoArgumentForm, grammarIssueUnexpectedInput:
		return DiagnosticUnexpectedArgument
	default:
		return DiagnosticInvalidArgumentSyntax
	}
}

func grammarDiagnosticFailure(operation *invocation, grammar grammarResult, diagnostics []Diagnostic, truncated bool) error {
	payload := operation.analysis.diagnosticPayload(operation, truncated)
	payload.Diagnostics = make([]diagnostic, 0, len(diagnostics))
	var projectedIndex int
	for _, issue := range grammar.Issues {
		if !grammarIssueOwnsDiagnostic(issue) {
			continue
		}
		count := 1
		var rejections []normalizedInputRejection
		if issue.Kind == grammarIssueRejectedArgumentForm {
			if values, ok := normalizedInputRejections(issue.Err); ok {
				rejections = values
				count = len(values)
			}
		}
		for rejectionIndex := range count {
			if projectedIndex >= len(diagnostics) {
				break
			}
			item := diagnostics[projectedIndex]
			commandPath := slices.Clone(item.CommandPath)
			declaration := privateDiagnosticDeclaration(item.Declaration)
			origins := projectOriginIDs(item.Origins)
			suggestions := slices.Clone(item.Suggestions)
			usage := slices.Clone(item.Usage)
			projected := diagnostic{
				Code:          string(item.Code),
				Message:       item.Message,
				Reason:        item.Reason,
				Hint:          item.Hint,
				Subject:       item.Subject,
				CommandPath:   commandPath,
				Command:       issue.Command,
				Declaration:   declaration,
				Default:       item.Default,
				Source:        sourceID(item.InputSource.value),
				Origins:       origins,
				Input:         item.Input,
				InputRedacted: item.InputRedacted,
				Suggestions:   suggestions,
				Usage:         usage,
				Sensitive:     item.Sensitive,
			}
			projected.Replacement = diagnosticLifecycleReplacement(operation.analysis.model, item.Code, projected.Declaration)
			if item.Rejection != nil {
				projected.Rejection = privateInputRejectionDiagnostic(item.Rejection)
			}
			if item.Span != nil {
				projected.Span = &span{
					Source: sourceID(item.Span.Source.value),
					Entry:  item.Span.Entry,
					Start: analysisPosition{
						Offset: item.Span.Start.Offset,
						Line:   item.Span.Start.Line,
						Column: item.Span.Start.Column,
					},
					End: analysisPosition{
						Offset: item.Span.End.Offset,
						Line:   item.Span.End.Line,
						Column: item.Span.End.Column,
					},
				}
			}
			if issue.Kind == grammarIssueRejectedArgumentForm {
				projected.ProducerKind = projectDiagnosticProducerKind(ValueProducerKindArgument)
				projected.Tier = projectResolutionTier(ResolutionTierExplicit)
				projected.Disposition = projectCandidateDisposition(ValueCandidateDispositionRejected)
			}
			if rejectionIndex < len(rejections) {
				attachNormalizedInputRejectionRepair(&payload, &projected, rejections[rejectionIndex])
			}
			payload.Diagnostics = append(payload.Diagnostics, projected)
			projectedIndex++
		}
	}
	causes := slices.Clone(grammar.prerequisiteFailures)
	for _, issue := range grammar.Issues {
		if issue.Err != nil {
			causes = append(causes, issue.Err)
		}
	}
	if len(payload.Diagnostics) == 0 && !truncated {
		return joinOrdered(causes...)
	}
	joined := joinOrdered(causes...)
	return retainDiagnosticFailure(payload, joined)
}
