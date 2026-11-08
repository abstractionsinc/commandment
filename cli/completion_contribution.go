package cli

import (
	"context"
	"errors"
	"slices"
)

const completionHeapBranchingFactor = 2

var errInvalidCompletionContribution = errors.New("cli: invalid completion contribution")

func (operation *completionOperation) completionCallbackDependencies(ctx context.Context, model *effectiveModel, prefix grammarPrefixResult, requirements []dependencyRequirement) (Dependencies, valueAnalysis, bool) {
	values := analyzeValues(ctx, operation.invocation, prefix.Grammar)
	if values.Unsupported || len(values.Issues) != 0 {
		return Dependencies{}, values, false
	}
	for _, requirement := range requirements {
		resolution, ok := values.Destinations[requirement.Destination()]
		if !dependencyRequirementReady(requirement, resolution, ok) {
			return Dependencies{}, values, false
		}
	}
	return stateOnlyDependencies(operation.invocation.scope, model, requirements, values), values, true
}

func completionDependencyFailure(operation *invocation, model *effectiveModel, values valueAnalysis, dependencies []dependencyRequirement) error {
	return completionBlockedDependencyFailure(operation, model, values, blockedDependencyIDs(dependencies, values))
}

func completionBlockedDependencyFailure(operation *invocation, model *effectiveModel, values valueAnalysis, blocked []ValueID) error {
	diagnostics, valueTruncated := runValueDiagnostics(operation, model, values)
	if len(diagnostics) != 0 {
		return valueDiagnosticFailure(operation, model, values, diagnostics, valueTruncated)
	}
	if len(blocked) == 0 {
		return nil
	}
	return blockedDependencyFailure(operation, model, values, blocked)
}

func applyValueCompletionContribution(result Completion, operation *completionOperation, contribution CompletionContribution, declaration completionDeclaration) (Completion, error) {
	staged := stageCompletion(result)
	if contribution.Replace != nil {
		current := operation.invocation.Args()[operation.input.analysisCursorArgument]
		if contribution.Replace.Start < 0 || contribution.Replace.End < contribution.Replace.Start ||
			contribution.Replace.End > len(current) {
			return result, errInvalidCompletionContribution
		}
		staged.Replace.Start = contribution.Replace.Start
		staged.Replace.End = contribution.Replace.End
	}
	if contribution.Spacing > CompletionSpacingNoSpace {
		return result, errInvalidCompletionContribution
	}

	groups, ordinary, fallback, ok := completionContributionCandidates(operation.input, contribution, completionMatchQuery(operation))
	if !ok {
		return result, errInvalidCompletionContribution
	}
	selected := ordinary
	if len(selected) == 0 && len(staged.Items) == 0 {
		selected = fallback
	}
	staged.Items = append(staged.Items, selected...)
	staged.Groups = groups
	staged.Spacing = contribution.Spacing
	staged.Truncated = result.Truncated || contribution.Truncated
	if operation.input.client.Capabilities.Messages {
		messages, ok := normalizeCompletionMessages(contribution.Messages)
		if !ok {
			return result, errInvalidCompletionContribution
		}
		staged.Messages = messages
	}
	if contribution.RefreshOnInput && operation.input.client.Capabilities.RefreshOnInput {
		staged.RefreshOnInput = true
	}

	declaredKind, declaredMode, hasDeclaredNative := declaration.Native()
	if contribution.Native != nil && hasDeclaredNative {
		// Native intent has one semantic home. A callback contribution cannot
		// add a second Native request to a declaration that already owns one.
		return result, errInvalidCompletionContribution
	}
	if contribution.Native != nil {
		kind := contribution.Native.Kind
		mode := contribution.Native.Mode
		if !kind.valid() || !mode.valid() {
			return result, errInvalidCompletionContribution
		}
		if completionNativeSupported(operation.input.client.Capabilities.Native, kind) &&
			nativeCompletionTierActive(mode, len(staged.Items)+len(ordinary), len(fallback)) {
			request := CompletionNativeRequest{
				Kind:        contribution.Native.Kind,
				Mode:        contribution.Native.Mode,
				TargetIndex: 0,
			}
			staged.NativeRequests = append(staged.NativeRequests, request)
		}
	} else if hasDeclaredNative && completionNativeSupported(operation.input.client.Capabilities.Native, declaredKind) && nativeCompletionTierActive(declaredMode, len(staged.Items)+len(ordinary), len(fallback)) {
		request2 := CompletionNativeRequest{
			Kind:        declaredKind,
			Mode:        declaredMode,
			TargetIndex: 0,
		}
		staged.NativeRequests = append(staged.NativeRequests, request2)
	}

	return staged, nil
}

// completionContributionCandidates owns candidate normalization for both value
// and response-file completion. Their replacement and native-request policies
// remain separate because they belong to different input contexts.
func completionContributionCandidates(input completionInput, contribution CompletionContribution, query string) ([]CompletionGroup, []CompletionItem, []CompletionItem, bool) {
	groups, groupIDs, ok := normalizeCompletionGroups(contribution.Groups, input.client.Capabilities.Groups)
	if !ok {
		return nil, nil, nil, false
	}
	ordinary := make([]CompletionItem, 0, len(contribution.Candidates))
	fallback := make([]CompletionItem, 0, len(contribution.Candidates))
	matcher := prepareCompletionMatcher(input, query)
	scratch := completionMatchScratch{}
	for _, candidate := range contribution.Candidates {
		match, matched := matcher.matchCandidate(candidate, &scratch)
		if !matched {
			continue
		}
		item, valid := normalizeValueCompletionCandidate(candidate, input.client, groupIDs)
		if !valid {
			return nil, nil, nil, false
		}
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

func stageCompletion(result Completion) Completion {
	staged := result
	staged.Items = append([]CompletionItem(nil), result.Items...)
	staged.Groups = append([]CompletionGroup(nil), result.Groups...)
	staged.Messages = append([]CompletionMessage(nil), result.Messages...)
	staged.NativeRequests = append([]CompletionNativeRequest(nil), result.NativeRequests...)
	return staged
}

func finalizeCompletionItems(result *Completion, input completionInput) {
	if result == nil {
		return
	}
	if input.client.Ranking == CompletionRankingModeRelevance {
		result.RankingAlgorithm = CompletionRankingAlgorithmRelevance
	}
	limit := input.limit
	if input.client.Ranking == CompletionRankingModeSource ||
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
		applyStaticCompletionRanking(result.Items, input.client.Ranking)
		return
	}
	result.Items = stableCompletionTopK(result.Items, input.client.Ranking, limit)
	result.Truncated = true
}

func stableCompletionTopK(items []CompletionItem, mode CompletionRankingMode, limit int) []CompletionItem {
	if limit <= 0 || limit >= len(items) {
		result := append([]CompletionItem(nil), items...)
		applyStaticCompletionRanking(result, mode)
		return result
	}
	heap := make([]int, 0, limit)
	for index := range items {
		if len(heap) < limit {
			heap = append(heap, index)
			for child := len(heap) - 1; child > 0; {
				parent := (child - 1) / completionHeapBranchingFactor
				if !completionItemIndexLess(items, mode, heap[parent], heap[child]) {
					break
				}
				heap[parent], heap[child] = heap[child], heap[parent]
				child = parent
			}
			continue
		}
		if !completionItemIndexLess(items, mode, index, heap[0]) {
			continue
		}
		heap[0] = index
		completionTopKSiftDown(items, mode, heap, 0)
	}
	slices.SortFunc(heap, func(left, right int) int { return completionItemIndexCompare(items, mode, left, right) })
	result := make([]CompletionItem, limit)
	for i, index := range heap {
		result[i] = items[index]
	}
	return result
}

func completionTopKSiftDown(items []CompletionItem, mode CompletionRankingMode, heap []int, parent int) {
	for {
		left := parent*completionHeapBranchingFactor + 1
		if left >= len(heap) {
			return
		}
		worst := left
		right := left + 1
		if right < len(heap) && completionItemIndexLess(items, mode, heap[left], heap[right]) {
			worst = right
		}
		if !completionItemIndexLess(items, mode, heap[parent], heap[worst]) {
			return
		}
		heap[parent], heap[worst] = heap[worst], heap[parent]
		parent = worst
	}
}

func applyResponseFileCompletionContribution(result Completion, operation *completionOperation, contribution CompletionContribution, path string) (Completion, error) {
	staged := stageCompletion(result)
	if contribution.Replace != nil {
		if contribution.Replace.Start < 0 || contribution.Replace.End < contribution.Replace.Start ||
			contribution.Replace.End > len(path) {
			return result, errInvalidCompletionContribution
		}
		staged.Replace.Start = contribution.Replace.Start + 1
		staged.Replace.End = contribution.Replace.End + 1
	}
	if contribution.Spacing > CompletionSpacingNoSpace {
		return result, errInvalidCompletionContribution
	}

	groups, ordinary, fallback, ok := completionContributionCandidates(operation.input, contribution, path)
	if !ok {
		return result, errInvalidCompletionContribution
	}
	selected := ordinary
	if len(selected) == 0 {
		selected = fallback
	}
	staged.Items = append(staged.Items, selected...)
	staged.Groups = groups
	staged.Spacing = contribution.Spacing
	staged.Truncated = result.Truncated || contribution.Truncated
	if operation.input.client.Capabilities.Messages {
		messages, ok := normalizeCompletionMessages(contribution.Messages)
		if !ok {
			return result, errInvalidCompletionContribution
		}
		staged.Messages = messages
	}
	if contribution.RefreshOnInput && operation.input.client.Capabilities.RefreshOnInput {
		staged.RefreshOnInput = true
	}
	if contribution.Native != nil {
		kind := contribution.Native.Kind
		mode := contribution.Native.Mode
		if !kind.valid() || !mode.valid() {
			return result, errInvalidCompletionContribution
		}
		if completionNativeSupported(operation.input.client.Capabilities.Native, kind) &&
			nativeCompletionTierActive(mode, len(ordinary), len(fallback)) {
			request := CompletionNativeRequest{
				Kind:        contribution.Native.Kind,
				Mode:        contribution.Native.Mode,
				TargetIndex: 0,
			}
			staged.NativeRequests = append(staged.NativeRequests, request)
		}
	}

	return staged, nil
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

func normalizeCompletionGroups(groups []CompletionGroup, expose bool) ([]CompletionGroup, map[string]struct{}, bool) {
	ids := make(map[string]struct{}, len(groups))
	result := make([]CompletionGroup, 0, len(groups))
	for _, group := range groups {
		if group.ID == "" {
			return nil, nil, false
		}
		if _, duplicate := ids[group.ID]; duplicate {
			return nil, nil, false
		}
		ids[group.ID] = struct{}{}
		if group.Sensitive {
			group.Label = ""
		}
		if expose {
			result = append(result, group)
		}
	}
	return result, ids, true
}

func normalizeValueCompletionCandidate(candidate CompletionCandidate, client CompletionClient, groups map[string]struct{}) (CompletionItem, bool) {
	if !validCompletionCandidateKind(candidate.Kind) || candidate.Spacing > CompletionSpacingNoSpace {
		return CompletionItem{}, false
	}
	if candidate.GroupID != "" {
		if _, ok := groups[candidate.GroupID]; !ok {
			return CompletionItem{}, false
		}
		if !client.Capabilities.Groups {
			candidate.GroupID = ""
		}
	}
	candidate.Replacement = append([]string(nil), candidate.Replacement...)
	candidate.SearchTerms = append([]string(nil), candidate.SearchTerms...)
	candidate.CommitCharacters = append([]rune(nil), candidate.CommitCharacters...)
	if candidate.Sensitive {
		candidate.Value = ""
		candidate.Replacement = nil
		candidate.DisplayText = ""
		candidate.Description = ""
		candidate.Detail = ""
		candidate.SearchTerms = nil
		candidate.SortText = ""
		candidate.CommitCharacters = nil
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
	return item, true
}

func validCompletionCandidateKind(kind CompletionCandidateKind) bool {
	switch kind {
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

func normalizeCompletionMessages(messages []CompletionMessage) ([]CompletionMessage, bool) {
	result := make([]CompletionMessage, len(messages))
	for i, message := range messages {
		if message.Kind < CompletionMessageInformation || message.Kind > CompletionMessageError {
			return nil, false
		}
		if message.Sensitive {
			message.Text = ""
		}
		result[i] = message
	}
	return result, true
}
