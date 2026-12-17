package cli

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

var errInvalidCompletionContribution = errors.New("cli: invalid completion contribution")

const (
	completionCallbackFailedMessage      = "completion callback failed"
	invalidCompletionContributionMessage = "invalid completion contribution"
)

// invalidContribution reports a rejected proposal with its original cause.
// The caller still owns partial results and final diagnostic admission.
func (op *completionOperation) invalidContribution(cause error) *diagnosticFailureError {
	presentation := op.invocation.FrameworkPresentation()
	diagnostics := []diagnostic{
		{
			Code:             string(DiagnosticInvalidCompletionContribution),
			Message:          invalidCompletionContributionMessage,
			FrameworkMessage: true,
		},
	}
	report := payload{
		Presentation: presentation,
		Diagnostics:  diagnostics,
	}
	return retainDiagnosticFailure(report, cause)
}

// dependencies demands only the domains in the callback's
// prerequisite closure, then settles the committed prefix. Prefix diagnostics
// remain independent of the narrower callback observation authority.
func (op *completionOperation) dependencies(ctx context.Context, prefix grammarPrefixResult, requirements []dependencyRequirement) (Dependencies, valueAnalysis, bool, error) {
	invocation := op.invocation
	state := invocation.analysis
	grammar := prefix.Grammar
	// A dependency-free callback observes no prerequisite value. Unrelated
	// prefix/computed-default issues are not its readiness authority.
	if len(requirements) == 0 {
		return Dependencies{}, valueAnalysis{}, true, nil
	}
	model := state.model
	var demanded []int
	if len(grammar.Issues) == 0 {
		facts := state.suppliedFactDestinations()
		_, demanded = dependencyDemandClosure(model, grammar, requirements, facts)
	}
	// Dependency analysis owns both materialization and value settlement.
	settled := invocation.analysis.dependencies(ctx, invocation, grammar, requirements)
	outcomes := state.domains.settledOutcomes(demanded)
	if len(outcomes) != len(demanded) {
		panic("cli: demanded completion dependency domain has no outcome")
	}
	blocked := domainBlockers(outcomes)
	for _, id := range settled.BlockedBy {
		blocked = appendUniqueDestination(blocked, id)
	}
	failure := settled.failure()
	if !settled.Ready || failure != nil || len(blocked) != 0 {
		blockedFailure := op.blocked(model, blocked)
		combined := joinOrdered(failure, blockedFailure)
		return Dependencies{}, settled.Values, false, combined
	}
	requireDependencyScope(invocation.scope, model)
	dependencies := settled.Values.dependencyHistories(invocation.scope, model, requirements)
	return dependencies, settled.Values, true, nil
}

// Completion can retain failed and independently blocked prerequisites in the
// same result. Read the settled dependency graph, without demanding values or
// treating a failed destination (or a deferred domain consumer) as missing.
// The originating settlement already owns failed and invalid diagnostics.
func (op *completionOperation) blocked(model *model, blocked []ValueID) error {
	if len(blocked) == 0 {
		return nil
	}
	state := op.invocation.analysis
	outcomes := state.domains.outcomes()
	state.dependencyMu.Lock()
	missing := missingDependencyLeaves(model, state.dependencyValues, outcomes, blocked)
	state.dependencyMu.Unlock()
	return op.missing(model, missing)
}

func missingDependencyLeaves(model *model, values valueAnalysis, outcomes map[int]dynamicDomainOutcome, blocked []ValueID) []ValueID {
	seen := make(map[ValueID]struct{})
	var missing []ValueID
	var visit func(ValueID)
	visit = func(id ValueID) {
		if _, duplicate := seen[id]; duplicate {
			return
		}
		seen[id] = struct{}{}
		resolution, ok := values.Destinations[id]
		if ok {
			switch resolution.State {
			case destinationStateResolved, destinationStateFailed, destinationStateInvalid:
				return
			case destinationStateBlocked:
				if len(resolution.BlockedBy) != 0 {
					for _, upstream := range resolution.BlockedBy {
						visit(upstream)
					}
					return
				}
				// Deferred conversion has no value-level BlockedBy list.
				// Its domain outcome owns the causal prerequisites instead.
				if record, present := model.Destination(id); present {
					if definition, defined := record.Definition(); defined && destinationHasDeferredDomain(definition) {
						for _, index := range model.domainIndexes(id) {
							for _, upstream := range outcomes[index].blockedBy {
								visit(upstream)
							}
						}
						return
					}
				}
			case destinationStateAbsent, destinationStateInactive:
			default:
				panic("cli: blocked completion dependency has invalid destination state")
			}
		}
		missing = append(missing, id)
	}
	for _, id := range blocked {
		visit(id)
	}
	return missing
}

func (op *completionOperation) missing(model *model, missing []ValueID) error {
	failures := make([]error, 0, len(missing))
	for _, destination := range missing {
		failure := op.missingFailures[destination]
		if failure == nil {
			presentation := op.invocation.FrameworkPresentation()
			failureDiagnostic := missingDependencyDiagnostic(model, destination)
			failurePayload := payload{
				Presentation: presentation,
				Diagnostics:  []diagnostic{failureDiagnostic},
			}
			failure = retainDiagnosticFailure(failurePayload, nil)
			if op.missingFailures == nil {
				op.missingFailures = make(map[ValueID]error)
			}
			op.missingFailures[destination] = failure
		}
		failures = append(failures, failure)
	}
	return joinOrdered(failures...)
}

// completionProposal is a producer-local set of independently authored edits
// and presentation. Only the operation can admit it to the public result.
type completionProposal struct {
	Replace                            CompletionSpan
	Items                              []CompletionItem
	Groups                             []CompletionGroup
	Spacing                            CompletionSpacing
	Messages                           []CompletionMessage
	NativeRequests                     []CompletionNativeRequest
	Delegation                         *CompletionDelegation
	Partial, Truncated, RefreshOnInput bool
	PreserveOrder                      bool
}

func (op *completionOperation) valueProposal(local completionProposal, contribution CompletionContribution, declaration completionDeclaration, priorOrdinary int) (completionProposal, error) {
	args := op.invocation.Args()
	current := args[op.input.analysisCursorArgument]
	kind, mode, declared := declaration.Native()
	if declared && contribution.Native != nil {
		return local, errInvalidCompletionContribution
	}
	native := contribution.Native
	if declared {
		native = &CompletionNativeIntent{
			Kind: kind,
			Mode: mode,
		}
	}
	query := op.query()
	return op.proposal(local, contribution, query, len(current), 0, priorOrdinary, native, declaration.kind == completionDeclarationKindDelegatedResult)
}

func (op *completionOperation) proposal(local completionProposal, contribution CompletionContribution, query string, textLength, offset, priorOrdinary int, native *CompletionNativeIntent, authoritative bool) (completionProposal, error) {
	input := op.input
	// All callers create an empty producer proposal. No previously admitted
	// items, groups, messages or requests are mutable here.
	staged := local
	if contribution.PreserveOrder && !authoritative {
		return local, errInvalidCompletionContribution
	}
	staged.PreserveOrder = contribution.PreserveOrder
	if contribution.Replace != nil {
		if contribution.Replace.Start < 0 || contribution.Replace.End < contribution.Replace.Start || contribution.Replace.End > textLength {
			return local, errInvalidCompletionContribution
		}
		staged.Replace.Start = contribution.Replace.Start + offset
		staged.Replace.End = contribution.Replace.End + offset
	}
	if contribution.Spacing > CompletionSpacingNoSpace {
		return local, errInvalidCompletionContribution
	}
	groups, ordinary, fallback, ok := completionContributionCandidates(input, contribution, query)
	if !ok {
		return local, errInvalidCompletionContribution
	}
	selected := ordinary
	if len(ordinary) == 0 && priorOrdinary == 0 {
		selected = fallback
	}
	messages, ok := projectCompletionMessages(contribution.Messages, input.client.Capabilities.Messages)
	if !ok {
		return local, errInvalidCompletionContribution
	}
	if native != nil {
		if !native.Kind.valid() {
			return local, errInvalidCompletionContribution
		}
		if !native.Mode.valid() || !validNativeFilters(*native) {
			return local, errInvalidCompletionContribution
		}
		if completionNativeSupported(input.client.Capabilities.Native, native.Kind) &&
			nativeFiltersSupported(input.client.Capabilities.Native, native.Extensions, native.Directory) && nativeCompletionTierActive(native.Mode, priorOrdinary+len(ordinary), len(fallback)) {
			staged.NativeRequests = []CompletionNativeRequest{{
				Kind:       native.Kind,
				Mode:       native.Mode,
				Extensions: slices.Clone(native.Extensions),
				Directory:  native.Directory,
			}}
		}
	}
	staged.Items = selected
	staged.Groups = groups
	staged.Spacing = contribution.Spacing
	staged.Messages = messages
	staged.Truncated = contribution.Truncated
	staged.RefreshOnInput = contribution.RefreshOnInput && input.client.Capabilities.RefreshOnInput
	return staged, nil
}

func admitContribution(result *Completion, local completionProposal, targetIndex int, baseReplace CompletionSpan) error {
	replace := result.Replace
	edits := len(local.Items) != 0 || len(local.NativeRequests) != 0
	if edits || local.Replace != baseReplace {
		var err error
		replace, err = admitCompletionReplace(*result, local.Replace, edits)
		if err != nil {
			return err
		}
	}
	spacing, ok := compatibleCompletionSpacing(*result, local)
	if !ok {
		return errInvalidCompletionContribution
	}
	// Group identity remains shared across targets. Preserve the first
	// established presentation for that identity.
	var groups []CompletionGroup
	for _, group := range local.Groups {
		var found bool
		for _, existing := range result.Groups {
			if existing.ID == group.ID {
				found = true
				break
			}
		}
		if !found {
			groups = append(groups, group)
		}
	}
	// Keep explicitly authored item overrides. Rebase inherited spacing only
	// when changing the result-level representation would change its intent.
	if result.Spacing != spacing {
		for i := range result.Items {
			if result.Items[i].Spacing == CompletionSpacingDefault {
				result.Items[i].Spacing = result.Spacing
			}
		}
	}
	result.Replace = replace
	result.Spacing = spacing
	for _, item := range local.Items {
		if item.Spacing == CompletionSpacingDefault && local.Spacing != spacing {
			item.Spacing = local.Spacing
		}
		item.TargetIndexes = []int{targetIndex}
		result.Items = append(result.Items, item)
	}
	for _, request := range local.NativeRequests {
		request.TargetIndex = targetIndex
		result.NativeRequests = append(result.NativeRequests, request)
	}
	result.Groups = append(result.Groups, groups...)
	result.Messages = append(result.Messages, local.Messages...)
	result.Truncated = result.Truncated || local.Truncated
	result.PreserveOrder = result.PreserveOrder || local.PreserveOrder
	result.RefreshOnInput = result.RefreshOnInput || local.RefreshOnInput
	return nil
}

// Independently authored contributions must retain their spacing intent. A public
// default override inherits the result, so it cannot encode client-default
// intent when the result has explicit spacing. Native uses the result only.
func compatibleCompletionSpacing(result Completion, local completionProposal) (CompletionSpacing, bool) {
	if len(local.Items) == 0 && len(local.NativeRequests) == 0 {
		return result.Spacing, true
	}
	requiresDefault := requiresClientDefaultSpacing(result.Spacing, result.Items) || requiresClientDefaultSpacing(local.Spacing, local.Items)
	spacing := result.Spacing
	switch {
	case len(result.NativeRequests) != 0:
		if len(local.NativeRequests) != 0 && local.Spacing != spacing {
			return spacing, false
		}
	case len(local.NativeRequests) != 0:
		spacing = local.Spacing
	case requiresDefault:
		spacing = CompletionSpacingDefault
	case len(result.Items) == 0 || spacing == CompletionSpacingDefault:
		spacing = local.Spacing
	}
	return spacing, !requiresDefault || spacing == CompletionSpacingDefault
}

func requiresClientDefaultSpacing(spacing CompletionSpacing, items []CompletionItem) bool {
	if spacing != CompletionSpacingDefault {
		return false
	}
	for _, item := range items {
		if item.Spacing == CompletionSpacingDefault {
			return true
		}
	}
	return false
}

// admitCompletionReplace preserves the span of already admitted edits. A
// contribution with no selected items or active native requests cannot change
// that span, but its independently valid presentation may still be admitted.
func admitCompletionReplace(result Completion, replace CompletionSpan, edits bool) (CompletionSpan, error) {
	if len(result.Items) == 0 && len(result.NativeRequests) == 0 {
		return replace, nil
	}
	if edits && result.Replace != replace {
		return result.Replace, errInvalidCompletionContribution
	}
	return result.Replace, nil
}

// completionContributionCandidates owns candidate admission and projection for value
// and response-file completion. Their replacement and native-request policies
// remain separate because they belong to different input contexts.
func completionContributionCandidates(input completionInput, contribution CompletionContribution, query string) ([]CompletionGroup, []CompletionItem, []CompletionItem, bool) {
	groups, groupIDs, ok := projectCompletionGroups(contribution.Groups, input.client.Capabilities.Groups)
	if !ok {
		return nil, nil, nil, false
	}
	ordinary := make([]CompletionItem, 0, len(contribution.Candidates))
	fallback := make([]CompletionItem, 0, len(contribution.Candidates))
	matcher := prepareMatcher(input, query)
	scratch := matchScratch{}
	for _, candidate := range contribution.Candidates {
		if !candidate.valid(groupIDs) {
			return nil, nil, nil, false
		}
		match, matched := matcher.matchCandidate(candidate, &scratch)
		if !matched {
			continue
		}
		item := projectCompletionCandidate(candidate, input.client)
		item.TargetIndexes = []int{0}
		item.Match = match
		if item.FallbackOnly {
			fallback = append(fallback, item)
		} else {
			ordinary = append(ordinary, item)
		}
	}
	return groups, ordinary, fallback, true
}

func finalizeCompletionItems(result *Completion, input completionInput) {
	if result == nil {
		return
	}
	if !result.PreserveOrder && input.client.Ranking == CompletionRankingModeRelevance {
		result.RankingAlgorithm = CompletionRankingAlgorithmRelevance
	}
	limit := input.limit
	if result.PreserveOrder || input.client.Ranking == CompletionRankingModeSource ||
		input.client.Ranking == CompletionRankingModeUnranked {
		if limit > 0 && len(result.Items) > limit {
			items := make([]CompletionItem, limit)
			copy(items, result.Items[:limit])
			result.Items = items
			result.Truncated = true
		}
		return
	}
	if limit <= 0 || limit >= len(result.Items) {
		rankCompletionItems(result.Items, input.client.Ranking)
		return
	}
	result.Items = topCompletionItems(result.Items, input.client.Ranking, limit)
	result.Truncated = true
}

func (op *completionOperation) admitResponseFile(result Completion, contribution CompletionContribution, path string) (Completion, error) {
	local := completionProposal{
		Replace: result.Replace,
	}
	local, err := op.proposal(local, contribution, path, len(path), 1, 0, contribution.Native, false)
	if err != nil {
		return result, err
	}
	err = admitContribution(&result, local, 0, result.Replace)
	return result, err
}

func nativeCompletionTierActive(mode CompletionNativeMode, ordinary, fallback int) bool {
	switch mode {
	case CompletionNativeAlways:
		return true
	case CompletionNativeOnNoMatch:
		return ordinary == 0 && fallback == 0
	default:
		return false
	}
}

func projectCompletionGroups(groups []CompletionGroup, expose bool) ([]CompletionGroup, map[string]struct{}, bool) {
	ids := make(map[string]struct{}, len(groups))
	for _, group := range groups {
		if group.ID == "" {
			return nil, nil, false
		}
		if _, duplicate := ids[group.ID]; duplicate {
			return nil, nil, false
		}
		ids[group.ID] = struct{}{}
	}
	if !expose {
		return nil, ids, true
	}
	result := make([]CompletionGroup, 0, len(groups))
	for _, group := range groups {
		if group.Sensitive {
			group.Label = ""
		}
		result = append(result, group)
	}
	return result, ids, true
}

// Validate authored facts before any client-specific discard or projection.
func (c CompletionCandidate) valid(groups map[string]struct{}) bool {
	if !c.Kind.valid() {
		return false
	}
	if c.Spacing > CompletionSpacingNoSpace {
		return false
	}
	if c.Replacement != nil && len(c.Replacement) == 0 {
		return false
	}
	if c.GroupID != "" {
		_, ok := groups[c.GroupID]
		return ok
	}
	return true
}

// Only admitted or framework-authored candidates reach this projection.
func projectCompletionCandidate(candidate CompletionCandidate, client CompletionClient) CompletionItem {
	if !client.Capabilities.Groups {
		candidate.GroupID = ""
	}
	if candidate.Sensitive {
		candidate.Value = ""
		candidate.Replacement = nil
		candidate.DisplayText = ""
		candidate.Description = ""
		candidate.Detail = ""
		candidate.SearchTerms = nil
		candidate.SortText = ""
		candidate.CommitCharacters = nil
	} else {
		candidate.Replacement = slices.Clone(candidate.Replacement)
		candidate.SearchTerms = append([]string(nil), candidate.SearchTerms...)
		if client.Capabilities.CommitCharacters {
			candidate.CommitCharacters = append([]rune(nil), candidate.CommitCharacters...)
		}
	}
	if !client.Capabilities.Descriptions {
		candidate.Description = ""
	}
	if !client.Capabilities.Details {
		candidate.Detail = ""
	}
	if !client.Capabilities.CandidateKinds {
		candidate.Kind = CompletionCandidateUnknown
	}
	if !client.Capabilities.CommitCharacters {
		candidate.CommitCharacters = nil
	}
	item := CompletionItem{
		CompletionCandidate: candidate,
	}
	return item
}

func (k CompletionCandidateKind) valid() bool {
	switch k {
	case CompletionCandidateUnknown,
		CompletionCandidateValue,
		CompletionCandidateCommand,
		CompletionCandidateCommandAlias,
		CompletionCandidateCommandShortcut,
		CompletionCandidateAction,
		CompletionCandidateFlag,
		CompletionCandidateKeyword,
		CompletionCandidateFile,
		CompletionCandidateDirectory,
		CompletionCandidateExecutable,
		CompletionCandidateResource,
		CompletionCandidateNamespace,
		CompletionCandidateUser,
		CompletionCandidateHost,
		CompletionCandidateEnvironmentVariable,
		CompletionCandidateURL:
		return true
	default:
		return false
	}
}

func projectCompletionMessages(messages []CompletionMessage, expose bool) ([]CompletionMessage, bool) {
	var result []CompletionMessage
	if expose {
		result = make([]CompletionMessage, len(messages))
	}
	for i, message := range messages {
		if message.Kind < CompletionMessageInformation || message.Kind > CompletionMessageError {
			return nil, false
		}
		if expose {
			if message.Sensitive {
				message.Text = ""
			}
			result[i] = message
		}
	}
	return result, true
}

func validNativeFilters(native CompletionNativeIntent) bool {
	if len(native.Extensions) != 0 && native.Kind != CompletionNativeFiles {
		return false
	}
	if native.Directory != "" && native.Kind != CompletionNativeDirectories {
		return false
	}
	if !utf8.ValidString(native.Directory) || strings.ContainsRune(native.Directory, 0) {
		return false
	}
	for _, extension := range native.Extensions {
		if len(extension) < 2 || extension[0] != '.' || strings.ContainsAny(extension, "/\\\x00") || !utf8.ValidString(extension) {
			return false
		}
	}
	return true
}

func nativeFiltersSupported(capabilities CompletionNativeCapabilities, extensions []string, directory string) bool {
	return (len(extensions) == 0 || capabilities.FileExtensions) && (directory == "" || capabilities.DirectoryRoot)
}
