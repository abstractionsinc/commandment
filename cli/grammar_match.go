package cli

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"
)

// shortClusterMinimumLength is the smallest byte length that can contain a
// leading dash and two short-cluster members.
const shortClusterMinimumLength = 3

type shortClusterMember struct {
	flag     flagGrammar
	spelling flagSpellingGrammar
	start    int
	end      int
	suffix   string
}

// attachedFlagValue interprets a suffix for one exact spelling. Assignment
// takes precedence over joined input only for that same spelling.
func attachedFlagValue(spelling flagSpellingGrammar, suffix string) (flagValueForm, string) {
	if value, assigned := strings.CutPrefix(suffix, "="); assigned {
		if spelling.Allows(flagValueFormAssigned) {
			return flagValueFormAssigned, value
		}
	}
	if suffix != "" && spelling.Allows(flagValueFormJoined) {
		return flagValueFormJoined, suffix
	}
	return flagValueFormInvalid, ""
}

func clusterMemberContinues(spelling flagSpellingGrammar, suffix string) bool {
	return spelling.mode == FlagValueModeNone || (spelling.mode == FlagValueModeOptional &&
		len(spelling.forms) == 1 && spelling.Allows(flagValueFormAssigned) && !strings.HasPrefix(suffix, "="))
}

type shortClusterMatch struct {
	recognized     bool
	members        []shortClusterMember
	invalid        bool
	ambiguous      []FlagSpellingID
	candidateFlags []FlagID
}

func matchShortCluster(model grammarView, path []CommandID, dialect dialect, token string, initial bool) shortClusterMatch {
	frontier := buildSelectedPathFlagFrontier(model, path)
	return matchShortClusterFrontier(model, frontier, dialect, token, initial)
}

func matchShortClusterFlags(flags []flagGrammar, current CommandID, dialect dialect, token string, initial bool) shortClusterMatch {
	shadowed := shadowedFlagNames(flags, current, dialect)
	lookup := func(name string, accept func(flagLexicalCandidate)) {
		lookupShortClusterFlags(flags, current, dialect, shadowed, name, accept)
	}
	return recognizeShortCluster(dialect, token, initial, lookup)
}

func lookupShortClusterFlags(flags []flagGrammar, current CommandID, dialect dialect, shadowed map[string]struct{}, name string, accept func(flagLexicalCandidate)) {
	_, hidden := shadowed[name]
	for _, flag := range flags {
		if hidden && flag.command != current {
			continue
		}
		for _, spelling := range flag.spellings {
			if spelling.kind != FlagSpellingShort {
				continue
			}
			normalized, valid := normalizeName(dialect.flagNormalization, spelling.text)
			if valid && normalized == name {
				candidate := flagLexicalCandidate{
					flag:     flag,
					spelling: spelling,
					name:     normalized,
				}
				accept(candidate)
			}
		}
	}
}

// A terminal dashless member must own its entire suffix. Value conversion
// and separate-value allocation belong to the occurrence planner.
func dashlessTerminalSuffix(spelling flagSpellingGrammar, suffix string) bool {
	if suffix == "" {
		return true
	}
	form, _ := attachedFlagValue(spelling, suffix)
	return form != flagValueFormInvalid
}

// recognizeShortCluster owns member boundaries independently of whether the
// active namespace has an index. The lookup supplies exact spelling owners;
// only this recognizer interprets suffixes and progression.
func recognizeShortCluster(dialect dialect, token string, initial bool, lookup func(string, func(flagLexicalCandidate))) shortClusterMatch {
	var start int
	if strings.HasPrefix(token, "-") {
		if dialect.shortClustering != ShortFlagClusteringEnabled {
			return shortClusterMatch{}
		}
		if len(token) < shortClusterMinimumLength {
			return shortClusterMatch{}
		}
		if token[1] == '-' {
			return shortClusterMatch{}
		}
		start = 1
	} else if !initial || dialect.dashlessFlags != DashlessFlagModeInitialCluster || token == "" {
		return shortClusterMatch{}
	}
	var result shortClusterMatch
	for cursor := start; cursor < len(token); {
		r, size := utf8.DecodeRuneInString(token[cursor:])
		name, ok := normalizeName(dialect.flagNormalization, "-"+string(r))
		if !ok {
			result.recognized = start != 0 && len(result.members) != 0
			result.invalid = true
			return result
		}
		var first flagLexicalCandidate
		admit := func(candidate flagLexicalCandidate) {
			if !first.spelling.id.present() {
				first = candidate
				return
			}
			if len(result.ambiguous) == 0 {
				result.ambiguous = append(result.ambiguous, first.spelling.id)
				result.candidateFlags = append(result.candidateFlags, first.flag.id)
			}
			result.ambiguous = append(result.ambiguous, candidate.spelling.id)
			result.candidateFlags = append(result.candidateFlags, candidate.flag.id)
		}
		lookup(name, admit)
		if len(result.ambiguous) != 0 {
			result.recognized, result.invalid = true, true
			return result
		}
		if !first.spelling.id.present() {
			result.recognized = start != 0 && len(result.members) != 0
			result.invalid = result.recognized
			return result
		}
		end := cursor + size
		member := shortClusterMember{
			flag:     first.flag,
			spelling: first.spelling,
			start:    cursor,
			end:      end,
		}
		if !clusterMemberContinues(member.spelling, token[end:]) {
			member.suffix = token[end:]
			if start == 0 && !dashlessTerminalSuffix(member.spelling, member.suffix) {
				return shortClusterMatch{}
			}
			result.members = append(result.members, member)
			result.recognized = true
			return result
		}
		result.members = append(result.members, member)
		cursor = end
	}
	result.recognized = start == 0 || len(result.members) > 1
	return result
}

type shortClusterPlannedMember struct {
	member     shortClusterMember
	occurrence flagOccurrence
}

type shortClusterPlan struct {
	members []shortClusterPlannedMember
	next    int
	pending bool
	issue   grammarIssue
}

func (s *grammarScanner) planClusterMember(model grammarView, dialect dialect, member shortClusterMember) (flagOccurrence, int, grammarIssueKind, grammarTokenIndex) {
	occurrence := flagOccurrence{
		Flag:        member.flag.id,
		Spelling:    member.spelling.id,
		Command:     s.current,
		Destination: member.flag.destination,
		TokenIndex:  s.index,
	}
	nextIndex := s.index + 1
	if member.spelling.mode == FlagValueModeNone {
		return occurrence, nextIndex, grammarIssueNone, grammarTokenIndex{}
	}
	if member.suffix != "" {
		form, attached := attachedFlagValue(member.spelling, member.suffix)
		if form == flagValueFormInvalid {
			tokenIndex := grammarTokenAt(s.index)
			return occurrence, nextIndex, grammarIssueMissingFlagValue, tokenIndex
		}
		match := flagMatch{
			flag:     member.flag,
			spelling: member.spelling,
			form:     form,
			attached: attached,
			match:    nameMatchKindExact,
		}
		return s.planFlagOccurrence(model, dialect, match)
	}
	if member.spelling.mode == FlagValueModeOptional {
		occurrence.OccurrenceForm = flagOccurrenceFormImplicit
		return occurrence, nextIndex, grammarIssueNone, grammarTokenIndex{}
	}
	if member.spelling.Allows(flagValueFormSeparate) {
		match := flagMatch{
			flag:     member.flag,
			spelling: member.spelling,
			form:     flagValueFormSeparate,
			match:    nameMatchKindExact,
		}
		return s.planFlagOccurrence(model, dialect, match)
	}
	tokenIndex := grammarTokenAt(s.index)
	return occurrence, nextIndex, grammarIssueMissingFlagValue, tokenIndex
}

func (s *grammarScanner) planShortCluster(model grammarView, dialect dialect, cluster shortClusterMatch, allowIncomplete bool) (shortClusterPlan, bool) {
	plan := shortClusterPlan{
		next: s.index + 1,
	}
	memberSpellings := make([]FlagSpellingID, 0, len(cluster.members))
	for _, member := range cluster.members {
		memberSpellings = append(memberSpellings, member.spelling.id)
	}
	if len(cluster.ambiguous) != 0 {
		tokenIndex := grammarTokenAt(s.index)
		plan.issue = grammarIssue{
			Kind:       grammarIssueAmbiguousFlag,
			TokenIndex: tokenIndex,
			Command:    s.current,
			Flags:      cluster.ambiguous,
			Members:    memberSpellings,
		}
		return plan, false
	}
	if cluster.invalid {
		tokenIndex := grammarTokenAt(s.index)
		plan.issue = grammarIssue{
			Kind:       grammarIssueUnknownFlag,
			TokenIndex: tokenIndex,
			Command:    s.current,
			Members:    memberSpellings,
		}
		return plan, false
	}
	if len(cluster.members) == 0 {
		return plan, false
	}

	plannedCounts := make(map[FlagID]int)
	plan.members = make([]shortClusterPlannedMember, 0, len(cluster.members))
	for _, member := range cluster.members {
		if kind := flagSpellingLifecycleIssue(s.analysis, member.flag.id, member.spelling.id); kind != grammarIssueNone {
			tokenIndex := grammarTokenAt(s.index)
			plan.issue = grammarIssue{
				Kind:       kind,
				TokenIndex: tokenIndex,
				Command:    s.current,
				Flags:      []FlagSpellingID{member.spelling.id},
				Members:    memberSpellings,
			}
			return plan, false
		}
		if !member.flag.Enabled() {
			tokenIndex := grammarTokenAt(s.index)
			plan.issue = grammarIssue{
				Kind:       grammarIssueUnavailableFlag,
				TokenIndex: tokenIndex,
				Command:    s.current,
				Flags:      []FlagSpellingID{member.spelling.id},
				Members:    memberSpellings,
			}
			return plan, false
		}

		count := s.occurrences[member.flag.id] + plannedCounts[member.flag.id]
		maximum, bounded := member.flag.occurrences.Maximum()
		if bounded && count >= maximum {
			tokenIndex := grammarTokenAt(s.index)
			plan.issue = grammarIssue{
				Kind:       grammarIssueTooManyFlagOccurrences,
				TokenIndex: tokenIndex,
				Command:    s.current,
				Flags:      []FlagSpellingID{member.spelling.id},
				Members:    memberSpellings,
			}
			return plan, false
		}

		occurrence, next, issue, issueIndex := s.planClusterMember(model, dialect, member)
		occurrence.Occurrence = count
		planned := shortClusterPlannedMember{
			member:     member,
			occurrence: occurrence,
		}
		if issue != grammarIssueNone {
			canAwaitInput := member.suffix == "" && member.spelling.Allows(flagValueFormSeparate)
			if form, _ := attachedFlagValue(member.spelling, member.suffix); form != flagValueFormInvalid {
				canAwaitInput = true
			}
			if allowIncomplete && canAwaitInput && issue == grammarIssueMissingFlagValue && next == len(s.args) {
				plan.pending = true
				plan.members = append(plan.members, planned)
				plan.next = next
				return plan, true
			}
			plan.issue = grammarIssue{
				Kind:       issue,
				TokenIndex: issueIndex,
				Command:    s.current,
				Flags:      []FlagSpellingID{member.spelling.id},
				Members:    memberSpellings,
			}
			return plan, false
		}

		plan.members = append(plan.members, planned)
		plannedCounts[member.flag.id]++
		plan.next = next
	}
	return plan, true
}

type childMatch struct {
	found          bool
	ambiguous      bool
	enabled        bool
	match          nameMatchKind
	entry          commandEntryGrammar
	action         ActionEntryID
	actionKind     intrinsicAction
	entries        []CommandEntryID
	actions        []ActionEntryID
	targets        []CommandID
	lifecycle      LifecycleState
	lifecycleKnown bool
}

// Command matching requires an operation-effective namespace. An availability
// overlay preserves the lexical namespace of its base.
func commandLexicalNamespaceFor(model grammarView, command CommandID) *commandLexicalNamespace {
	switch grammar := model.(type) {
	case analysisOperationGrammarScope:
		return grammar.commandLexicalNamespace(command)
	case availabilityGrammar:
		return commandLexicalNamespaceFor(grammar.base, command)
	default:
		panic("cli: command matching requires an operation-effective grammar scope")
	}
}

func commandEntryEnabled(model grammarView, entry commandEntryGrammar) bool {
	enabled := entry.enabled
	for {
		grammar, ok := model.(availabilityGrammar)
		if !ok {
			return enabled
		}
		if available, exists := grammar.commands[entry.target]; exists && !available {
			enabled = false
		}
		model = grammar.base
	}
}

// Effective abbreviations compete only with lifecycle-active names. The
// exact-name index separately retains the temporal owner for rejection.
// When no active prefix exists, preserve the existing rejection candidates;
// this fallback does not admit a lifecycle-inactive command.
func lexicalPrefixIndices(members []commandLexicalMember, normalized string) []int {
	var active, inactive []int
	for index, member := range members {
		if !strings.HasPrefix(member.name, normalized) {
			continue
		}
		if lifecycleAdmitsInitialOwner(member.lifecycle) {
			active = append(active, index)
		} else {
			inactive = append(inactive, index)
		}
	}
	if len(active) != 0 {
		return active
	}
	return inactive
}

func matchCommandNamespace(model grammarView, members []commandLexicalMember, exact map[string][]int, normalized string, dialect dialect) childMatch {
	indices := exact[normalized]
	kind := nameMatchKindExact
	if len(indices) == 0 && dialect.commandMatching == NameMatchingUniquePrefix {
		kind = nameMatchKindUniquePrefix
		indices = lexicalPrefixIndices(members, normalized)
	}
	if len(indices) == 0 {
		return childMatch{}
	}
	if len(indices) > 1 {
		result := childMatch{
			found:     true,
			ambiguous: true,
			match:     kind,
		}
		for _, index := range indices {
			member := members[index]
			if member.entry.id.present() {
				result.entries = append(result.entries, member.entry.id)
				result.targets = append(result.targets, member.entry.target)
				continue
			}
			result.actions = append(result.actions, member.action.id)
		}
		return result
	}
	member := members[indices[0]]
	result := childMatch{
		found:          true,
		match:          kind,
		lifecycle:      member.lifecycle,
		lifecycleKnown: true,
	}
	if member.entry.id.present() {
		result.entry = member.entry
		result.entries = []CommandEntryID{member.entry.id}
		result.targets = []CommandID{member.entry.target}
		result.enabled = commandEntryEnabled(model, member.entry)
		return result
	}
	result.action = member.action.id
	result.actionKind = member.action.action
	result.actions = []ActionEntryID{member.action.id}
	result.enabled = member.action.enabled
	return result
}

func matchCommandChild(model grammarView, command CommandID, dialect dialect, token string) childMatch {
	normalized, ok := normalizeName(dialect.commandNormalization, token)
	if !ok {
		return childMatch{}
	}
	namespace := commandLexicalNamespaceFor(model, command)
	return matchCommandNamespace(model, namespace.entryMembers, namespace.exactEntries, normalized, dialect)
}

func matchChild(model grammarView, command CommandID, dialect dialect, token string) childMatch {
	normalized, ok := normalizeName(dialect.commandNormalization, token)
	if !ok {
		return childMatch{}
	}
	namespace := commandLexicalNamespaceFor(model, command)
	return matchCommandNamespace(model, namespace.members, namespace.exact, normalized, dialect)
}

type flagMatch struct {
	found          bool
	ambiguous      bool
	enabled        bool
	match          nameMatchKind
	form           flagValueForm
	attached       string
	flag           flagGrammar
	spelling       flagSpellingGrammar
	action         semanticActionFlagGrammar
	candidates     []FlagSpellingID
	candidateFlags []FlagID
	actions        []ActionEntryID
}

func matchFlag(model grammarView, path []CommandID, dialect dialect, token string) flagMatch {
	frontier := buildSelectedPathFlagFrontier(model, path)
	return matchFlagSetsFrontier(model, frontier, dialect, token)
}

func matchSelectedPathFlag(model grammarView, path []CommandID, dialect dialect, token string) flagMatch {
	flagSets := make([][]flagGrammar, len(path))
	var flagCount int
	for index, command := range path {
		flagSets[index] = model.Flags(command)
		flagCount += len(flagSets[index])
	}
	flags := make([]flagGrammar, 0, flagCount)
	for _, set := range flagSets {
		flags = append(flags, set...)
	}
	return matchFlags(flags, CommandID(0), dialect, token)
}

func shadowedFlagNames(flags []flagGrammar, current CommandID, dialect dialect) map[string]struct{} {
	if !current.present() {
		return nil
	}
	var localCounts map[string]int
	var marked map[string]int
	for _, flag := range flags {
		if flag.command != current {
			continue
		}
		for _, spelling := range flag.spellings {
			name, ok := normalizeName(dialect.flagNormalization, spelling.text)
			if !ok {
				continue
			}
			if localCounts == nil {
				localCounts = make(map[string]int)
			}
			localCounts[name]++
			if spelling.shadowInherited {
				if marked == nil {
					marked = make(map[string]int)
				}
				marked[name]++
			}
		}
	}
	if len(marked) == 0 {
		return nil
	}
	var shadowed map[string]struct{}
	for name, count := range marked {
		if count == 1 && localCounts[name] == 1 {
			if shadowed == nil {
				shadowed = make(map[string]struct{})
			}
			shadowed[name] = struct{}{}
		}
	}
	return shadowed
}

func matchFlags(flags []flagGrammar, current CommandID, dialect dialect, token string) flagMatch {
	type candidate struct {
		flag     flagGrammar
		spelling flagSpellingGrammar
		match    nameMatchKind
		form     flagValueForm
		attached string
	}
	shadowed := shadowedFlagNames(flags, current, dialect)
	var exactAttached, exactPlain, prefixPlain []candidate
	mode := dialect.flagNormalization
	normalizedToken, validNormalization := normalizeName(mode, token)
	// Accepted normalization modes preserve byte length, so token byte offsets
	// remain valid in normalizedToken for attached-value prefix equality.
	attachedCandidate := func(flag flagGrammar, spelling flagSpellingGrammar, normalizedSpelling string) (candidate, bool) {
		form, attached := attachedFlagValue(spelling, token[len(spelling.text):])
		if form == flagValueFormInvalid {
			return candidate{}, false
		}
		var normalizedBase string
		if validNormalization {
			normalizedBase = normalizedToken[:len(spelling.text)]
		} else {
			normalizedBase, _ = normalizeName(mode, token[:len(spelling.text)])
		}
		if normalizedBase != normalizedSpelling {
			return candidate{}, false
		}
		match := candidate{
			flag:     flag,
			spelling: spelling,
			match:    nameMatchKindExact,
			form:     form,
			attached: attached,
		}
		return match, true
	}
	for _, flag := range flags {
		for _, spelling := range flag.spellings {
			text := spelling.text
			normalizedSpelling, _ := normalizeName(mode, text)
			_, isShadowed := shadowed[normalizedSpelling]
			inheritedShadowed := isShadowed && flag.command != current
			if !inheritedShadowed && len(token) > len(text) {
				if attached, ok := attachedCandidate(flag, spelling, normalizedSpelling); ok {
					exactAttached = append(exactAttached, attached)
				}
			}
			if !inheritedShadowed && normalizedToken == normalizedSpelling {
				if spelling.mode == FlagValueModeNone || spelling.mode == FlagValueModeOptional ||
					spelling.Allows(flagValueFormSeparate) {
					exactCandidate := candidate{
						flag:     flag,
						spelling: spelling,
						match:    nameMatchKindExact,
						form:     flagValueFormSeparate,
					}
					exactPlain = append(exactPlain, exactCandidate)
				}
			} else if spelling.kind == FlagSpellingLong && dialect.flagMatching == NameMatchingUniquePrefix && strings.HasPrefix(normalizedSpelling, normalizedToken) {
				if spelling.mode == FlagValueModeNone || spelling.mode == FlagValueModeOptional ||
					spelling.Allows(flagValueFormSeparate) {
					prefixCandidate := candidate{
						flag:     flag,
						spelling: spelling,
						match:    nameMatchKindUniquePrefix,
						form:     flagValueFormSeparate,
					}
					prefixPlain = append(prefixPlain, prefixCandidate)
				}
			}
		}
	}
	candidates := exactAttached
	if len(candidates) == 0 {
		candidates = exactPlain
	}
	if len(candidates) == 0 {
		candidates = prefixPlain
	}
	if len(candidates) == 0 {
		return flagMatch{}
	}
	if len(candidates) > 1 {
		result := flagMatch{
			found:     true,
			ambiguous: true,
		}
		for _, candidate := range candidates {
			result.candidates = append(result.candidates, candidate.spelling.id)
			result.candidateFlags = append(result.candidateFlags, candidate.flag.id)
		}
		return result
	}
	selected := candidates[0]
	selectedEnabled := selected.flag.Enabled()
	value := flagMatch{
		found:          true,
		enabled:        selectedEnabled,
		match:          selected.match,
		form:           selected.form,
		attached:       selected.attached,
		flag:           selected.flag,
		spelling:       selected.spelling,
		candidates:     []FlagSpellingID{selected.spelling.id},
		candidateFlags: []FlagID{selected.flag.id},
	}

	return value
}

func matchActionFlags(actions []semanticActionFlagGrammar, dialect dialect, token string) flagMatch {
	mode := dialect.flagNormalization
	normalizedToken, _ := normalizeName(mode, token)
	var exact, prefix []semanticActionFlagGrammar
	for _, action := range actions {
		name, _ := normalizeName(mode, action.text)
		if normalizedToken == name {
			exact = append(exact, action)
		} else if action.kind == FlagSpellingLong && dialect.flagMatching == NameMatchingUniquePrefix && strings.HasPrefix(name, normalizedToken) {
			prefix = append(prefix, action)
		}
	}
	candidates := exact
	match := nameMatchKindExact
	if len(candidates) == 0 {
		candidates, match = prefix, nameMatchKindUniquePrefix
	}
	if len(candidates) == 0 {
		return flagMatch{}
	}
	if len(candidates) > 1 {
		result := flagMatch{
			found:     true,
			ambiguous: true,
		}
		for _, candidate := range candidates {
			result.actions = append(result.actions, candidate.id)
		}
		return result
	}
	selected := candidates[0]
	value := flagMatch{
		found:   true,
		enabled: selected.enabled,
		match:   match,
		action:  selected,
		actions: []ActionEntryID{selected.id},
	}

	return value
}

type flagLexicalCandidate struct {
	flag     flagGrammar
	spelling flagSpellingGrammar
	name     string
}

type flagMatchIndex struct {
	current    CommandID
	flags      []flagGrammar
	candidates []flagLexicalCandidate
	exactPlain map[string][]int
	attached   map[string][]int
	shortExact map[string][]int
}

type actionFlagLexicalCandidate struct {
	action semanticActionFlagGrammar
	name   string
}

type actionFlagMatchIndex struct {
	actions    []semanticActionFlagGrammar
	candidates []actionFlagLexicalCandidate
	exact      map[string][]int
}

type flagFrontierSnapshot struct {
	active        []flagGrammar
	actions       []semanticActionFlagGrammar
	selected      []flagGrammar
	activeIndex   flagMatchIndex
	actionIndex   actionFlagMatchIndex
	selectedIndex flagMatchIndex
}

type flagFrontierCacheKey struct {
	lexical lexicalNamespaceKey
	parent  *flagFrontierSnapshot
}

func indexFlagMatches(flags []flagGrammar, current CommandID, dialect dialect) flagMatchIndex {
	index := flagMatchIndex{
		current:    current,
		flags:      flags,
		exactPlain: make(map[string][]int),
		attached:   make(map[string][]int),
		shortExact: make(map[string][]int),
	}
	shadowed := shadowedFlagNames(flags, current, dialect)
	mode := dialect.flagNormalization
	for _, flag := range flags {
		for _, spelling := range flag.spellings {
			name, valid := normalizeName(mode, spelling.text)
			if !valid {
				continue
			}
			candidateIndex := len(index.candidates)
			candidate := flagLexicalCandidate{
				flag:     flag,
				spelling: spelling,
				name:     name,
			}
			index.candidates = append(index.candidates, candidate)
			_, isShadowed := shadowed[name]
			inheritedShadowed := isShadowed && flag.command != current
			if !inheritedShadowed && (spelling.mode == FlagValueModeNone || spelling.mode == FlagValueModeOptional || spelling.Allows(flagValueFormSeparate)) {
				index.exactPlain[name] = append(index.exactPlain[name], candidateIndex)
			}
			if spelling.kind == FlagSpellingShort && !inheritedShadowed {
				index.shortExact[name] = append(index.shortExact[name], candidateIndex)
			}
			if !inheritedShadowed && (spelling.Allows(flagValueFormAssigned) || spelling.Allows(flagValueFormJoined)) {
				index.attached[name] = append(index.attached[name], candidateIndex)
			}
		}
	}
	return index
}

func indexActionFlagMatches(actions []semanticActionFlagGrammar, dialect dialect) actionFlagMatchIndex {
	index := actionFlagMatchIndex{
		actions: actions,
		exact:   make(map[string][]int),
	}
	mode := dialect.flagNormalization
	for _, action := range actions {
		name, valid := normalizeName(mode, action.text)
		if !valid {
			continue
		}
		candidateIndex := len(index.candidates)
		index.candidates = append(index.candidates, actionFlagLexicalCandidate{
			action: action,
			name:   name,
		})
		index.exact[name] = append(index.exact[name], candidateIndex)
	}
	return index
}

func flagGrammarEnabled(model grammarView, flag flagGrammar) bool {
	enabled := flag.Enabled()
	for {
		grammar, ok := model.(availabilityGrammar)
		if !ok {
			return enabled
		}
		if available, exists := grammar.flags[flag.id]; exists && !available {
			enabled = false
		}
		model = grammar.base
	}
}

func matchFlagsIndexed(model grammarView, index flagMatchIndex, dialect dialect, token string) flagMatch {
	normalizedToken, validNormalization := normalizeName(dialect.flagNormalization, token)
	if !validNormalization {
		result := matchFlags(index.flags, index.current, dialect, token)
		if result.found && !result.ambiguous && result.flag.id.present() {
			result.enabled = flagGrammarEnabled(model, result.flag)
		}
		return result
	}
	type attachedMatch struct {
		candidate int
		form      flagValueForm
		value     string
	}
	var attached []attachedMatch
	for end := 1; end < len(normalizedToken); end++ {
		for _, candidateIndex := range index.attached[normalizedToken[:end]] {
			form, value := attachedFlagValue(index.candidates[candidateIndex].spelling, token[end:])
			if form != flagValueFormInvalid {
				attached = append(attached, attachedMatch{
					candidate: candidateIndex,
					form:      form,
					value:     value,
				})
			}
		}
	}
	if len(attached) > 1 {
		compare := func(left, right attachedMatch) int {
			return cmp.Compare(left.candidate, right.candidate)
		}
		slices.SortFunc(attached, compare)
		result := flagMatch{
			found:     true,
			ambiguous: true,
		}
		for _, match := range attached {
			candidate := index.candidates[match.candidate]
			result.candidates = append(result.candidates, candidate.spelling.id)
			result.candidateFlags = append(result.candidateFlags, candidate.flag.id)
		}
		return result
	}
	if len(attached) == 1 {
		match := attached[0]
		candidate := index.candidates[match.candidate]
		candidateEnabled := flagGrammarEnabled(model, candidate.flag)
		result := flagMatch{
			found:          true,
			enabled:        candidateEnabled,
			match:          nameMatchKindExact,
			form:           match.form,
			attached:       match.value,
			flag:           candidate.flag,
			spelling:       candidate.spelling,
			candidates:     []FlagSpellingID{candidate.spelling.id},
			candidateFlags: []FlagID{candidate.flag.id},
		}
		return result
	}
	indices := index.exactPlain[normalizedToken]
	kind := nameMatchKindExact
	if len(indices) == 0 && dialect.flagMatching == NameMatchingUniquePrefix {
		kind = nameMatchKindUniquePrefix
		for candidateIndex, candidate := range index.candidates {
			if candidate.spelling.kind == FlagSpellingLong &&
				strings.HasPrefix(candidate.name, normalizedToken) &&
				(candidate.spelling.mode == FlagValueModeNone || candidate.spelling.mode == FlagValueModeOptional || candidate.spelling.Allows(flagValueFormSeparate)) {
				indices = append(indices, candidateIndex)
			}
		}
	}
	if len(indices) == 0 {
		return flagMatch{}
	}
	if len(indices) > 1 {
		result := flagMatch{
			found:     true,
			ambiguous: true,
		}
		for _, candidateIndex := range indices {
			candidate := index.candidates[candidateIndex]
			result.candidates = append(result.candidates, candidate.spelling.id)
			result.candidateFlags = append(result.candidateFlags, candidate.flag.id)
		}
		return result
	}
	candidate := index.candidates[indices[0]]
	candidateEnabled := flagGrammarEnabled(model, candidate.flag)
	value := flagMatch{
		found:          true,
		enabled:        candidateEnabled,
		match:          kind,
		form:           flagValueFormSeparate,
		flag:           candidate.flag,
		spelling:       candidate.spelling,
		candidates:     []FlagSpellingID{candidate.spelling.id},
		candidateFlags: []FlagID{candidate.flag.id},
	}

	return value
}

func matchActionFlagsIndexed(index actionFlagMatchIndex, dialect dialect, token string) flagMatch {
	normalizedToken, valid := normalizeName(dialect.flagNormalization, token)
	if !valid {
		return matchActionFlags(index.actions, dialect, token)
	}
	indices := index.exact[normalizedToken]
	kind := nameMatchKindExact
	if len(indices) == 0 && dialect.flagMatching == NameMatchingUniquePrefix {
		kind = nameMatchKindUniquePrefix
		for candidateIndex, candidate := range index.candidates {
			if candidate.action.kind == FlagSpellingLong &&
				strings.HasPrefix(candidate.name, normalizedToken) {
				indices = append(indices, candidateIndex)
			}
		}
	}
	if len(indices) == 0 {
		return flagMatch{}
	}
	if len(indices) > 1 {
		result := flagMatch{
			found:     true,
			ambiguous: true,
		}
		for _, candidateIndex := range indices {
			result.actions = append(result.actions, index.candidates[candidateIndex].action.id)
		}
		return result
	}
	action := index.candidates[indices[0]].action
	value := flagMatch{
		found:   true,
		enabled: action.enabled,
		match:   kind,
		action:  action,
		actions: []ActionEntryID{action.id},
	}

	return value
}

func matchShortClusterIndexed(model grammarView, index flagMatchIndex, dialect dialect, token string, initial bool) shortClusterMatch {
	lookup := func(name string, accept func(flagLexicalCandidate)) {
		for _, candidateIndex := range index.shortExact[name] {
			candidate := index.candidates[candidateIndex]
			if !flagGrammarEnabled(model, candidate.flag) {
				candidate.flag.disabled = true
			}
			accept(candidate)
		}
	}
	return recognizeShortCluster(dialect, token, initial, lookup)
}

func operationGrammarScopeFor(model grammarView) (analysisOperationGrammarScope, bool) {
	for {
		switch grammar := model.(type) {
		case analysisOperationGrammarScope:
			return grammar, true
		case availabilityGrammar:
			model = grammar.base
		default:
			return analysisOperationGrammarScope{}, false
		}
	}
}

func inheritedActionFlagPlacement(scope analysisOperationGrammarScope, action semanticActionFlagGrammar) FlagPlacement {
	if !action.defaultPlacement {
		return action.placement
	}
	dialect, ok := scope.Dialect(action.parent)
	if !ok {
		return action.placement
	}
	return dialect.defaultFlagPlacement
}

func buildFlagFrontierSnapshot(scope analysisOperationGrammarScope, parent *flagFrontierSnapshot, command CommandID) *flagFrontierSnapshot {
	namespace := scope.flagLexicalNamespace(command)
	snapshot := &flagFrontierSnapshot{}
	if parent == nil {
		snapshot.active = namespace.flags
		snapshot.selected = namespace.flags
		snapshot.actions = namespace.actions
	} else {
		snapshot.selected = make([]flagGrammar, 0, len(parent.selected)+len(namespace.flags))
		snapshot.selected = append(snapshot.selected, parent.selected...)
		snapshot.selected = append(snapshot.selected, namespace.flags...)
		snapshot.active = make([]flagGrammar, 0, len(parent.active)+len(namespace.flags))
		for _, flag := range parent.active {
			if flag.placement == FlagPlacementSubtree {
				snapshot.active = append(snapshot.active, flag)
			}
		}
		snapshot.active = append(snapshot.active, namespace.flags...)
		snapshot.actions = make([]semanticActionFlagGrammar, 0, len(parent.actions)+len(namespace.actions))
		for _, action := range parent.actions {
			if inheritedActionFlagPlacement(scope, action) == FlagPlacementSubtree {
				snapshot.actions = append(snapshot.actions, action)
			}
		}
		snapshot.actions = append(snapshot.actions, namespace.actions...)
	}
	if dialect, ok := scope.Dialect(command); ok {
		snapshot.activeIndex = indexFlagMatches(snapshot.active, command, dialect)
		snapshot.selectedIndex = indexFlagMatches(snapshot.selected, CommandID(0), dialect)
		snapshot.actionIndex = indexActionFlagMatches(snapshot.actions, dialect)
	}
	return snapshot
}

func (s analysisOperationGrammarScope) cachedFlagFrontier(parent *flagFrontierSnapshot, command CommandID) *flagFrontierSnapshot {
	build := func() *flagFrontierSnapshot {
		return buildFlagFrontierSnapshot(s, parent, command)
	}
	lexicalKey := s.lexicalNamespaceKey(command)
	key := flagFrontierCacheKey{
		lexical: lexicalKey,
		parent:  parent,
	}
	return s.analysis.grammar.flagFrontier(key, build)
}

type selectedPathFlagFrontier struct {
	current  CommandID
	active   []flagGrammar
	actions  []semanticActionFlagGrammar
	selected []flagGrammar
	snapshot *flagFrontierSnapshot
}

func selectedPathFlagFrontierFromSnapshot(snapshot *flagFrontierSnapshot) selectedPathFlagFrontier {
	if snapshot == nil {
		return selectedPathFlagFrontier{}
	}
	result := selectedPathFlagFrontier{
		current:  snapshot.activeIndex.current,
		active:   snapshot.active,
		actions:  snapshot.actions,
		selected: snapshot.selected,
		snapshot: snapshot,
	}

	return result
}

func buildSelectedPathFlagFrontier(model grammarView, path []CommandID) selectedPathFlagFrontier {
	if scope, ok := operationGrammarScopeFor(model); ok && len(path) != 0 {
		var snapshot *flagFrontierSnapshot
		for _, command := range path {
			snapshot = scope.cachedFlagFrontier(snapshot, command)
		}
		return selectedPathFlagFrontierFromSnapshot(snapshot)
	}
	var frontier selectedPathFlagFrontier
	if len(path) != 0 {
		frontier.current = path[len(path)-1]
	}
	for index, command := range path {
		last := index == len(path)-1
		flags := model.Flags(command)
		frontier.selected = append(frontier.selected, flags...)
		for _, flag := range flags {
			if last || flag.placement == FlagPlacementSubtree {
				frontier.active = append(frontier.active, flag)
			}
		}
		dialect, hasDialect := model.Dialect(command)
		for _, action := range model.ActionFlags(command) {
			placement := action.placement
			if action.defaultPlacement && hasDialect {
				placement = dialect.defaultFlagPlacement
			}
			if last || placement == FlagPlacementSubtree {
				frontier.actions = append(frontier.actions, action)
			}
		}
	}
	return frontier
}

func (f *selectedPathFlagFrontier) extend(model grammarView, command CommandID) {
	if scope, ok := operationGrammarScopeFor(model); ok && f.snapshot != nil {
		cachedSnapshot := scope.cachedFlagFrontier(f.snapshot, command)
		*f = selectedPathFlagFrontierFromSnapshot(cachedSnapshot)
		return
	}
	f.current = command
	keptFlags := f.active[:0]
	for _, flag := range f.active {
		if flag.placement == FlagPlacementSubtree {
			keptFlags = append(keptFlags, flag)
		}
	}
	clear(f.active[len(keptFlags):])
	f.active = keptFlags
	flags := model.Flags(command)
	f.active = append(f.active, flags...)
	f.selected = append(f.selected, flags...)

	keptActions := f.actions[:0]
	for _, action := range f.actions {
		placement := action.placement
		if action.defaultPlacement {
			if dialect, ok := model.Dialect(action.parent); ok {
				placement = dialect.defaultFlagPlacement
			}
		}
		if placement == FlagPlacementSubtree {
			keptActions = append(keptActions, action)
		}
	}
	clear(f.actions[len(keptActions):])
	f.actions = keptActions
	actionFlags := model.ActionFlags(command)
	f.actions = append(f.actions, actionFlags...)
}

func (f *selectedPathFlagFrontier) clone() selectedPathFlagFrontier {
	if f.snapshot != nil {
		return *f
	}
	result := selectedPathFlagFrontier{
		current:  f.current,
		active:   append([]flagGrammar(nil), f.active...),
		actions:  append([]semanticActionFlagGrammar(nil), f.actions...),
		selected: append([]flagGrammar(nil), f.selected...),
	}

	return result
}

func matchFlagsFrontier(model grammarView, frontier selectedPathFlagFrontier, dialect dialect, token string) flagMatch {
	if frontier.snapshot != nil {
		return matchFlagsIndexed(model, frontier.snapshot.activeIndex, dialect, token)
	}
	return matchFlags(frontier.active, frontier.current, dialect, token)
}

func matchSelectedFlagsFrontier(model grammarView, frontier selectedPathFlagFrontier, dialect dialect, token string) flagMatch {
	if frontier.snapshot != nil {
		return matchFlagsIndexed(model, frontier.snapshot.selectedIndex, dialect, token)
	}
	return matchFlags(frontier.selected, CommandID(0), dialect, token)
}

func matchActionFlagsFrontier(frontier selectedPathFlagFrontier, dialect dialect, token string) flagMatch {
	if frontier.snapshot != nil {
		return matchActionFlagsIndexed(frontier.snapshot.actionIndex, dialect, token)
	}
	return matchActionFlags(frontier.actions, dialect, token)
}

func matchFlagSetsFrontier(model grammarView, frontier selectedPathFlagFrontier, dialect dialect, token string) flagMatch {
	regular := matchFlagsFrontier(model, frontier, dialect, token)
	action := matchActionFlagsFrontier(frontier, dialect, token)
	if !regular.found {
		return action
	}
	if !action.found {
		return regular
	}
	match := flagMatch{
		found:          true,
		ambiguous:      true,
		candidates:     append(append([]FlagSpellingID(nil), regular.candidates...), action.candidates...),
		candidateFlags: append([]FlagID(nil), regular.candidateFlags...),
		actions:        append(append([]ActionEntryID(nil), regular.actions...), action.actions...),
	}

	return match
}

func matchShortClusterFrontier(model grammarView, frontier selectedPathFlagFrontier, dialect dialect, token string, initial bool) shortClusterMatch {
	if frontier.snapshot != nil {
		return matchShortClusterIndexed(model, frontier.snapshot.activeIndex, dialect, token, initial)
	}
	return matchShortClusterFlags(frontier.active, frontier.current, dialect, token, initial)
}

func activeActionFlags(model grammarView, path []CommandID) []semanticActionFlagGrammar {
	var result []semanticActionFlagGrammar
	for index, command := range path {
		last := index == len(path)-1
		dialect, hasDialect := model.Dialect(command)
		for _, action := range model.ActionFlags(command) {
			placement := action.placement
			if action.defaultPlacement && hasDialect {
				placement = dialect.defaultFlagPlacement
			}
			if last || placement == FlagPlacementSubtree {
				result = append(result, action)
			}
		}
	}
	return result
}

func activeFlags(model grammarView, path []CommandID) []flagGrammar {
	var result []flagGrammar
	for index, command := range path {
		last := index == len(path)-1
		for _, flag := range model.Flags(command) {
			if last || flag.placement == FlagPlacementSubtree {
				result = append(result, flag)
			}
		}
	}
	return result
}

// flagOccurrenceMayContinue describes an admitted occurrence at the end of
// a streaming prefix. Fixed and implicit values are already closed.
func flagOccurrenceMayContinue(flag flagGrammar, spelling flagSpellingGrammar, occurrence flagOccurrence) bool {
	if spelling.mode == FlagValueModeNone {
		return false
	}
	if occurrence.OccurrenceForm == flagOccurrenceFormImplicit {
		return false
	}
	if occurrence.TerminatorIndex.present() {
		return false
	}
	maximum, bounded := flag.valuesPerOccurrence.Maximum()
	return !bounded || len(occurrence.ValueIndices)+occurrence.separateValueElementOffset() < maximum
}

func (s *grammarScanner) planFlagOccurrence(model grammarView, dialect dialect, match flagMatch) (flagOccurrence, int, grammarIssueKind, grammarTokenIndex) {
	occurrence := flagOccurrence{
		Flag:        match.flag.id,
		Spelling:    match.spelling.id,
		Command:     s.current,
		Destination: match.flag.destination,
		TokenIndex:  s.index,
		Attached:    match.attached,
		Form:        match.form,
	}
	nextIndex := s.index + 1
	mode := match.spelling.mode
	if mode == FlagValueModeNone {
		return occurrence, nextIndex, grammarIssueNone, grammarTokenIndex{}
	}

	var initialValues int
	switch match.form {
	case flagValueFormAssigned:
		occurrence.OccurrenceForm = flagOccurrenceFormAssigned
		if !match.spelling.Allows(flagValueFormAssigned) {
			tokenIndex := grammarTokenAt(s.index)
			return occurrence, nextIndex, grammarIssueMissingFlagValue, tokenIndex
		}
		initialValues = 1
	case flagValueFormJoined:
		occurrence.OccurrenceForm = flagOccurrenceFormJoined
		if !match.spelling.Allows(flagValueFormJoined) {
			tokenIndex := grammarTokenAt(s.index)
			return occurrence, nextIndex, grammarIssueMissingFlagValue, tokenIndex
		}
		initialValues = 1
	case flagValueFormSeparate:
		occurrence.OccurrenceForm = flagOccurrenceFormSeparate
	case flagValueFormInvalid:
	}
	if initialValues == 0 && mode == FlagValueModeOptional {
		occurrence.Form = flagValueFormInvalid
		occurrence.OccurrenceForm = flagOccurrenceFormImplicit
		return occurrence, nextIndex, grammarIssueNone, grammarTokenIndex{}
	}

	count := match.flag.valuesPerOccurrence
	minimum := count.minimum
	maximum, bounded := count.Maximum()
	if bounded && maximum < initialValues {
		tokenIndex := grammarTokenAt(s.index)
		return occurrence, nextIndex, grammarIssueMissingFlagValue, tokenIndex
	}

	available := len(s.args) - s.index - 1
	remainingMaximum := available
	if bounded && maximum-initialValues < remainingMaximum {
		remainingMaximum = maximum - initialValues
	}
	terminator, hasTerminator := match.flag.Terminator()
	var consumed int
	for consumed < remainingMaximum {
		next := s.index + 1 + consumed
		if next >= len(s.args) {
			break
		}
		token := s.args[next]
		total := initialValues + consumed
		if hasTerminator && token == terminator {
			occurrence = occurrenceWithValues(occurrence, s.index, consumed)
			occurrence.TerminatorIndex = grammarTokenAt(next)
			following := next + 1
			if total < minimum {
				tokenIndex := grammarTokenAt(next)
				return occurrence, following, grammarIssuePrematureFlagTerminator, tokenIndex
			}
			return occurrence, following, grammarIssueNone, grammarTokenIndex{}
		}
		if lexicalBoundary(model, s.result.Selection.Path, dialect, token) {
			break
		}
		if isHyphenLeadingToken(token) && !hyphenValueAllowed(match.flag.hyphenValues, token) {
			break
		}
		consumed++
	}
	end := nextIndex + consumed
	total := initialValues + consumed
	if total < minimum {
		occurrence = occurrenceWithValues(occurrence, s.index, consumed)
		tokenIndex := grammarTokenAt(s.index)
		return occurrence, end, grammarIssueMissingFlagValue, tokenIndex
	}
	requiredSeparate := max(0, minimum-initialValues)
	if !bounded && !hasTerminator {
		argumentForms := model.ArgumentForms(s.current)
		if len(argumentForms) != 0 && consumed > requiredSeparate {
			tokenIndex := grammarTokenAt(s.index)
			return occurrence, nextIndex, grammarIssueAmbiguousOwnership, tokenIndex
		}
	}
	occurrence = occurrenceWithValues(occurrence, s.index, consumed)
	return occurrence, end, grammarIssueNone, grammarTokenIndex{}
}

func (s *grammarScanner) recoverableFlagOccurrenceIssue(model grammarView, dialect dialect, issue grammarIssueKind, next int) bool {
	switch issue {
	case grammarIssuePrematureFlagTerminator:
		return true
	case grammarIssueMissingFlagValue:
		if next >= len(s.args) {
			return true
		}
		token := s.args[next]
		if dialect.isEndOfOptions(token) {
			return true
		}
		match := matchFlag(model, s.result.Selection.Path, dialect, token)
		return match.found && !match.ambiguous
	default:
		return false
	}
}

func occurrenceWithValues(occurrence flagOccurrence, flagIndex, consumed int) flagOccurrence {
	for offset := range consumed {
		occurrence.ValueIndices = append(occurrence.ValueIndices, flagIndex+1+offset)
	}
	return occurrence
}

func lexicalBoundary(model grammarView, path []CommandID, dialect dialect, token string) bool {
	if dialect.isEndOfOptions(token) {
		return true
	}
	match := matchFlag(model, path, dialect, token)
	return match.found
}

func isHyphenLeadingToken(token string) bool {
	return len(token) > 1 && token[0] == '-'
}

func isUnknownAssignedFlagToken(token string) bool {
	separator := strings.IndexByte(token, '=')
	return separator > 1
}

func isNegativeNumberToken(token string) bool {
	if len(token) < 2 || token[0] != '-' {
		return false
	}
	for _, char := range token[1:] {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

func hyphenValueAllowed(mode HyphenValueMode, token string) bool {
	switch mode {
	case HyphenValueNegativeNumbers:
		return isNegativeNumberToken(token)
	case HyphenValueAllow:
		return true
	default:
		return false
	}
}
