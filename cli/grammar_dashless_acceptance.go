package cli

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"
)

// This file owns the constrained initial-dashless frontier. A competing
// complete-token language is refined against exact ownership regions and an
// exact-exclusion trie. Recognition states are merged by region, exclusion node
// and lexical phase; concrete case permutations are not part of a state key.

type clusterMember struct {
	owner    lexicalOwner
	flag     flagGrammar
	spelling flagSpellingGrammar
}

func clusterScopeMembers(index ownershipIndex, scope CommandID, branch scopeBranch, base ownershipConditions) []clusterMember {
	grammar := index.grammar
	var members []clusterMember
	for current := scope; current.present(); {
		parent := index.parents[current]
		for _, flag := range grammar.flagsByCommand[current] {
			if current != scope && flag.placement != FlagPlacementSubtree {
				continue
			}
			if flag.profile.present() && current == scope && flag.profile != branch.profile {
				continue
			}
			flagLife, ok := index.flagLife[flag.id]
			if !ok {
				continue
			}
			for _, spelling := range flag.spellings {
				if spelling.kind != FlagSpellingShort || spelling.text == "" {
					continue
				}
				spellingLife, ok := index.spellingLife[spelling.id]
				if !ok {
					continue
				}
				conditions := base
				var compatible bool
				conditions, compatible = conditions.withProfile(flag.command, flag.profile)
				if !compatible {
					continue
				}
				conditions, compatible = index.conditionsWithLife(conditions, flagLife, spellingLife)
				if !compatible {
					continue
				}
				provider := index.spellingProviders[spelling.id]
				if !provider.present() {
					provider = index.flagProviders[flag.id]
				}
				subject := subjectForFlag(spelling.id)
				owner := lexicalOwner{
					subject:    subject,
					order:      spelling.position,
					position:   spelling.position,
					provider:   provider,
					command:    flag.command,
					scope:      scope,
					group:      lexicalGroupFlag,
					kind:       lexicalOwnerFlag,
					conditions: conditions,
					canonical:  true,
				}
				members = append(members, clusterMember{
					owner:    owner,
					flag:     flag,
					spelling: spelling,
				})
			}
		}
		current = parent
	}
	return members
}

// exclusionTrie is a finite exact transfer-token language. The outside state
// absorbs because no extension of a prefix that already left every excluded
// word can become that exact word.
type exclusionTrie struct {
	children []map[byte]exclusionNodeID
	terminal []bool
	outside  exclusionNodeID
}

type exclusionNodeID int

func newExclusionTrie(tokens []string) *exclusionTrie {
	trie := &exclusionTrie{
		children: []map[byte]exclusionNodeID{make(map[byte]exclusionNodeID)},
		terminal: []bool{false},
		outside:  exclusionNodeID(1),
	}
	trie.children = append(trie.children, nil)
	trie.terminal = append(trie.terminal, false)
	for _, token := range tokens {
		node := exclusionNodeID(0)
		for i := range len(token) {
			r := token[i]
			if trie.children[node] == nil {
				trie.children[node] = make(map[byte]exclusionNodeID)
			}
			next, ok := trie.children[node][r]
			if !ok {
				next = exclusionNodeID(len(trie.children))
				trie.children = append(trie.children, nil)
				trie.terminal = append(trie.terminal, false)
				trie.children[node][r] = next
			}
			node = next
		}
		trie.terminal[node] = true
	}
	return trie
}

func (t *exclusionTrie) advance(node exclusionNodeID, r byte) exclusionNodeID {
	if t == nil {
		return exclusionNodeID(0)
	}
	if node == t.outside {
		return t.outside
	}
	next, ok := t.children[node][r]
	if !ok {
		return t.outside
	}
	return next
}

func (t *exclusionTrie) excludes(node exclusionNodeID) bool {
	return t != nil && node != t.outside && t.terminal[node]
}

func clusterRuneVariants(r rune, mode NameNormalization) []rune {
	if mode != NameNormalizationASCIICaseFold {
		return []rune{r}
	}
	if r >= 'a' && r <= 'z' {
		return []rune{r, r - ('a' - 'A')}
	}
	if r >= 'A' && r <= 'Z' {
		return []rune{r, r + ('a' - 'A')}
	}
	return []rune{r}
}

func clusterMemberKey(mode NameNormalization, r rune) string {
	normalized, _ := normalizeName(mode, "-"+string(r))
	return normalized
}

type clusterMemberGroup struct {
	id             FlagSpellingID
	order          declarationPosition
	representative clusterMember
	guards         []ownershipConditions
}

type clusterMemberSelection struct {
	member clusterMember
	region ownershipConditions
}

// uniqueClusterMembers partitions the incoming exact region into cells where
// one distinct spelling identity owns the normalized rune. Repetition of one
// declaration identity is a guard union, not two competing owners.
func uniqueClusterMembers(index ownershipIndex, region ownershipConditions, candidates []clusterMember) []clusterMemberSelection {
	groups := make([]clusterMemberGroup, 0, len(candidates))
	byID := make(map[FlagSpellingID]int, len(candidates))
	for _, candidate := range candidates {
		id := candidate.spelling.id
		if existing, ok := byID[id]; ok {
			groups[existing].guards = append(groups[existing].guards, candidate.owner.conditions)
			continue
		}
		byID[id] = len(groups)
		groups = append(groups, clusterMemberGroup{
			id:             id,
			order:          candidate.spelling.position,
			representative: candidate,
			guards:         []ownershipConditions{candidate.owner.conditions},
		})
	}
	compare := func(left, right clusterMemberGroup) int {
		order := cmp.Compare(left.order, right.order)
		if order != 0 {
			return order
		}
		return cmp.Compare(left.id, right.id)
	}
	slices.SortFunc(groups, compare)
	var result []clusterMemberSelection
	for groupIndex := range groups {
		eligible := index.intersectRegionList([]ownershipConditions{region}, groups[groupIndex].guards)
		if len(eligible) == 0 {
			continue
		}
		for otherIndex := range groups {
			if otherIndex == groupIndex {
				continue
			}
			eligible = index.subtractRegionList(eligible, groups[otherIndex].guards)
			if len(eligible) == 0 {
				break
			}
		}
		for _, region := range eligible {
			result = append(result, clusterMemberSelection{
				member: groups[groupIndex].representative,
				region: region,
			})
		}
	}
	return result
}

// Exact byte constraints for a malformed leading byte. A RuneError of size
// one is valid only when its remaining bytes cannot complete a valid UTF-8
// encoding. The debt accepts end-of-input (an incomplete encoding) or the
// first incompatible continuation. It rejects a complete valid encoding.
type clusterDecodeDebt struct {
	remaining uint8
	low, high byte
}

// UTF-8 lead bytes with a constrained continuation range. They exclude
// overlong encodings, surrogates and code points above U+10FFFF.
const (
	utf8ConstrainedThreeByteLead byte = 0xE0
	utf8SurrogateLead            byte = 0xED
	utf8ConstrainedFourByteLead  byte = 0xF0
	utf8MaximumFourByteLead      byte = 0xF4
)

const (
	utf8ContLow              = 0x80
	utf8ContHigh             = 0xbf
	utf8ContThreeByteLow     = 0xa0
	utf8ContSurrogateHigh    = 0x9f
	utf8ContFourByteLow      = 0x90
	utf8ContFourByteHigh     = 0x8f
	utf8ThreeByteTrailLength = 2
	utf8FourByteTrailLength  = 3
)

func malformedLeadDebt(b byte) clusterDecodeDebt {
	switch {
	case b >= 0xc2 && b <= 0xdf:
		debt := clusterDecodeDebt{
			remaining: 1,
			low:       utf8ContLow,
			high:      utf8ContHigh,
		}
		return debt
	case b == utf8ConstrainedThreeByteLead:
		debt := clusterDecodeDebt{
			remaining: utf8ThreeByteTrailLength,
			low:       utf8ContThreeByteLow,
			high:      utf8ContHigh,
		}
		return debt
	case b == utf8SurrogateLead:
		debt := clusterDecodeDebt{
			remaining: utf8ThreeByteTrailLength,
			low:       utf8ContLow,
			high:      utf8ContSurrogateHigh,
		}
		return debt
	case b >= 0xe1 && b <= 0xef:
		debt := clusterDecodeDebt{
			remaining: utf8ThreeByteTrailLength,
			low:       utf8ContLow,
			high:      utf8ContHigh,
		}
		return debt
	case b == utf8ConstrainedFourByteLead:
		debt := clusterDecodeDebt{
			remaining: utf8FourByteTrailLength,
			low:       utf8ContFourByteLow,
			high:      utf8ContHigh,
		}
		return debt
	case b == utf8MaximumFourByteLead:
		debt := clusterDecodeDebt{
			remaining: utf8FourByteTrailLength,
			low:       utf8ContLow,
			high:      utf8ContFourByteHigh,
		}
		return debt
	case b >= 0xf1 && b <= 0xf3:
		debt := clusterDecodeDebt{
			remaining: utf8FourByteTrailLength,
			low:       utf8ContLow,
			high:      utf8ContHigh,
		}
		return debt
	default:
		return clusterDecodeDebt{}
	}
}

func (d clusterDecodeDebt) advance(b byte) (clusterDecodeDebt, bool) {
	if d.remaining == 0 || b < d.low || b > d.high {
		return clusterDecodeDebt{}, true
	}
	if d.remaining == 1 {
		return clusterDecodeDebt{}, false
	}
	debt := clusterDecodeDebt{
		remaining: d.remaining - 1,
		low:       utf8ContLow,
		high:      utf8ContHigh,
	}
	return debt, true
}

type clusterProgress uint8

const (
	clusterContinue clusterProgress = 1 << iota
	clusterJoined
	clusterAssigned
	clusterAttached
)

func clusterProgressAfter(spelling flagSpellingGrammar) clusterProgress {
	var progress clusterProgress
	if clusterMemberContinues(spelling, "") {
		progress |= clusterContinue
	}
	if spelling.Allows(flagValueFormJoined) {
		progress |= clusterJoined
	}
	if spelling.Allows(flagValueFormAssigned) {
		progress |= clusterAssigned
	}
	return progress
}

type clusterTokenClaim struct {
	name                     string
	mode                     NameNormalization
	region                   ownershipConditions
	tailJoined, tailAssigned bool
}

// A cursor counts base bytes, then saturates at one consumed suffix byte.
// Its accepted suffix has no maximum length. This also admits a base ending
// inside the encoded bytes of a short member.
func (c clusterTokenClaim) advance(offset int, b byte) (int, bool) {
	if offset < len(c.name) {
		next := offset + 1
		matches := lexicalByteEqual(c.mode, c.name[offset], b)
		return next, matches
	}
	if !c.tailJoined && !c.tailAssigned {
		return offset, false
	}
	if offset == len(c.name) {
		if !c.tailJoined && b != '=' {
			return offset, false
		}
		next := offset + 1
		return next, true
	}
	return offset, true
}

func (c clusterTokenClaim) acceptsEnd(offset int) bool {
	if c.tailJoined || c.tailAssigned {
		return offset == len(c.name)+1
	}
	return offset == len(c.name)
}

type clusterEncoding struct {
	bytes      string
	malformed  bool
	candidates []clusterMember
}

func clusterEncodings(membersByKey map[string][]clusterMember, mode NameNormalization) []clusterEncoding {
	var encodings []clusterEncoding
	for key, candidates := range membersByKey {
		r := lastRune(key)
		for _, variant := range clusterRuneVariants(r, mode) {
			encodings = append(encodings, clusterEncoding{
				bytes:      string(variant),
				candidates: candidates,
			})
		}
		if r == utf8.RuneError {
			for b := 128; b < 256; b++ {
				encodings = append(encodings, clusterEncoding{
					bytes:      string([]byte{byte(b)}),
					malformed:  true,
					candidates: candidates,
				})
			}
		}
	}
	compare := func(a, b clusterEncoding) int { return strings.Compare(a.bytes, b.bytes) }
	slices.SortFunc(encodings, compare)
	return encodings
}

type clusterStateKey struct {
	offset, region int
	provider       CommandProviderID
	exclusion      exclusionNodeID
	debt           clusterDecodeDebt
	progress       clusterProgress
}
type clusterProofNode struct {
	key   clusterStateKey
	prior int
	bytes string
}

type clusterProofGraph struct {
	index     ownershipIndex
	regions   []ownershipConditions
	regionIDs map[string]int
	nodes     []clusterProofNode
	stateIDs  map[clusterStateKey]int
}

func (g *clusterProofGraph) internRegion(region ownershipConditions) (int, bool) {
	normalized, ok := g.index.normalizeRegion(region)
	if !ok {
		return 0, false
	}
	key := ownershipRegionKey(normalized)
	if id, ok := g.regionIDs[key]; ok {
		return id, true
	}
	id := len(g.regions)
	g.regionIDs[key] = id
	g.regions = append(g.regions, normalized)
	return id, true
}

// A proof scope has at most one newly staged flag-owning provider. Each batch
// introduces disjoint canonical subtrees beneath the common staging owner.
func clusterSupportProvider(current, member CommandProviderID) CommandProviderID {
	if !member.present() {
		return current
	}
	if current.present() && current != member {
		panic("cli: multiple staged flag providers on one canonical path")
	}
	return member
}

// expandContinuation interns every short-cluster continuation of one state.
func (g *clusterProofGraph) expandContinuation(key clusterStateKey, prior int, claim clusterTokenClaim, trie *exclusionTrie, encodings []clusterEncoding) {
	for _, encoding := range encodings {
		next, ok := advanceClusterBytes(key, claim, trie, encoding.bytes)
		if !ok {
			continue
		}
		if encoding.malformed {
			// If a new leading byte begins a debt, the old debt necessarily ended:
			// a valid lead is never a continuation byte. An invalid continuation
			// does not start a debt and may continue the previous one.
			if debt := malformedLeadDebt(encoding.bytes[0]); debt.remaining != 0 {
				next.debt = debt
			}
		}
		for _, selection := range uniqueClusterMembers(g.index, g.regions[key.region], encoding.candidates) {
			region, ok := g.internRegion(selection.region)
			if !ok {
				continue
			}
			member := next
			member.region = region
			member.provider = clusterSupportProvider(key.provider, selection.member.owner.provider)
			member.progress = clusterProgressAfter(selection.member.spelling)
			g.addState(member, prior, encoding.bytes)
		}
	}
}

func (g *clusterProofGraph) addState(key clusterStateKey, prior int, bytes string) {
	if _, ok := g.stateIDs[key]; ok {
		return
	}
	g.stateIDs[key] = len(g.nodes)
	g.nodes = append(g.nodes, clusterProofNode{
		key:   key,
		prior: prior,
		bytes: bytes,
	})
}

func (g *clusterProofGraph) witness(node int) string {
	var chunks []string
	for node >= 0 {
		n := g.nodes[node]
		chunks = append(chunks, n.bytes)
		node = n.prior
	}
	slices.Reverse(chunks)
	return strings.Join(chunks, "")
}

func advanceClusterBytes(key clusterStateKey, claim clusterTokenClaim, trie *exclusionTrie, bytes string) (clusterStateKey, bool) {
	for i := range len(bytes) {
		b := bytes[i]
		var ok bool
		key.offset, ok = claim.advance(key.offset, b)
		if !ok {
			return key, false
		}
		key.debt, ok = key.debt.advance(b)
		if !ok {
			return key, false
		}
		key.exclusion = trie.advance(key.exclusion, b)
	}
	return key, true
}

type clusterProofWitness struct {
	token    string
	provider CommandProviderID
}

// proveClusterClaim intersects the concrete short-member language, the
// competitor's byte language, exact transfer exclusions and coactivity cells.
// The finite product is explored to a fixed point, not an authored tail bound.
// Optional staged provider identity is part of the state because settlement
// distinguishes a static witness from a provider-supported witness.
func proveClusterClaim(index ownershipIndex, membersByKey map[string][]clusterMember, dialect dialect, trie *exclusionTrie, claim clusterTokenClaim) []clusterProofWitness {
	if claim.name == "" || isHyphenLeadingToken(claim.name) {
		return nil
	}
	graph := clusterProofGraph{
		index:     index,
		regionIDs: make(map[string]int),
		stateIDs:  make(map[clusterStateKey]int),
	}
	region, ok := graph.internRegion(claim.region)
	if !ok {
		return nil
	}
	stateKey := clusterStateKey{
		region:   region,
		progress: clusterContinue,
	}
	graph.addState(stateKey, -1, "")
	encodings := clusterEncodings(membersByKey, dialect.flagNormalization)
	accepted := make(map[CommandProviderID]struct{})
	var witnesses []clusterProofWitness
	// Exploration interns new states into graph.nodes, so the bound is re-read.
	for head := 0; ; head++ {
		if head >= len(graph.nodes) {
			break
		}
		key := graph.nodes[head].key
		if claim.acceptsEnd(key.offset) && !trie.excludes(key.exclusion) {
			if _, seen := accepted[key.provider]; !seen {
				accepted[key.provider] = struct{}{}
				witnessToken := graph.witness(head)
				witness := clusterProofWitness{
					token:    witnessToken,
					provider: key.provider,
				}
				witnesses = append(witnesses, witness)
			}
		}
		if key.progress&clusterContinue != 0 {
			graph.expandContinuation(key, head, claim, trie, encodings)
		}
		if key.progress&(clusterJoined|clusterAssigned|clusterAttached) != 0 {
			for b := range 256 {
				if key.progress&(clusterJoined|clusterAttached) == 0 && byte(b) != '=' {
					continue
				}
				next, ok := advanceClusterBytes(key, claim, trie, string([]byte{byte(b)}))
				if !ok {
					continue
				}
				next.progress = clusterAttached
				graph.addState(next, head, string([]byte{byte(b)}))
			}
		}
	}
	return witnesses
}

// proveClusterConflicts proves every ordinary competitor against every
// reachable initial dashless cluster branch. Distinct provider witness sets are
// retained so a later consequence cannot be substituted for another one.
func proveClusterConflicts(index ownershipIndex, owners []lexicalOwner) []lexicalConflict {
	byScope := make(map[CommandID][]lexicalOwner)
	for _, owner := range owners {
		if !owner.ordinary {
			continue
		}
		if owner.group == lexicalGroupArgument && !owner.initial {
			continue
		}
		byScope[owner.scope] = append(byScope[owner.scope], owner)
	}
	scopes := make([]CommandID, 0, len(byScope))
	for scope := range byScope {
		scopes = append(scopes, scope)
	}
	slices.SortFunc(scopes, cmp.Compare)
	var conflicts []lexicalConflict
	for _, scope := range scopes {
		branches := index.scopeBranches(scope)
		if len(branches) == 0 {
			continue
		}
		base, ok := index.pathConditions(scope)
		if !ok {
			continue
		}
		for _, branch := range branches {
			if branch.dialect.dashlessFlags != DashlessFlagModeInitialCluster {
				continue
			}
			branchBase, compatible := base.withProfile(scope, branch.profile)
			if !compatible {
				continue
			}
			members := clusterScopeMembers(index, scope, branch, branchBase)
			if len(members) == 0 {
				continue
			}
			membersByKey := make(map[string][]clusterMember)
			for _, member := range members {
				finalRune := lastRune(member.spelling.text)
				key := clusterMemberKey(branch.dialect.flagNormalization, finalRune)
				membersByKey[key] = append(membersByKey[key], member)
			}
			trie := newExclusionTrie(branch.dialect.endOfOptions)
			for _, competitor := range byScope[scope] {
				competitorRegion, compatible := competitor.conditions.intersect(branchBase)
				if !compatible {
					continue
				}
				claims := clusterCompetitorClaims(index, byScope[scope], competitorRegion, competitor)
				seenProviders := make(map[CommandProviderID]struct{})
				for _, claim := range claims {
					for _, witness := range proveClusterClaim(index, membersByKey, branch.dialect, trie, claim) {
						provider := witness.provider
						if _, duplicate := seenProviders[provider]; duplicate {
							continue
						}
						seenProviders[provider] = struct{}{}
						participants := []lexicalOwner{competitor}
						if provider.present() {
							participants = append(participants, lexicalOwner{
								provider: provider,
							})
						}
						conflicts = append(conflicts, lexicalConflict{
							scope:           scope,
							participants:    participants,
							direct:          []lexicalOwner{competitor},
							reject:          competitor,
							witness:         witness.token,
							supportProvider: provider,
							cluster:         true,
						})
					}
				}
			}
		}
	}
	return dedupeLexicalConflicts(conflicts)
}

func lastRune(value string) rune {
	r, _ := utf8.DecodeLastRuneInString(value)
	return r
}

// clusterCompetitorClaims returns the exact name and each unique-prefix token
// only in regions where the competitor actually owns it.
func clusterCompetitorClaims(index ownershipIndex, group []lexicalOwner, base ownershipConditions, competitor lexicalOwner) []clusterTokenClaim {
	var claims []clusterTokenClaim
	if competitor.group == lexicalGroupCommand {
		for _, claim := range effectiveCommandClaims(index, group, base, competitor) {
			claims = append(claims, clusterTokenClaim{
				name:   claim.language.text,
				mode:   claim.language.normalization,
				region: claim.region,
			})
		}
		return claims
	}
	if competitor.language.plain {
		claims = append(claims, clusterTokenClaim{
			name:   competitor.language.text,
			mode:   competitor.language.normalization,
			region: base,
		})
	}
	if competitor.language.joined || competitor.language.assigned {
		claims = append(claims, clusterTokenClaim{
			name:         competitor.language.text,
			mode:         competitor.language.normalization,
			region:       base,
			tailJoined:   competitor.language.joined,
			tailAssigned: competitor.language.assigned,
		})
	}
	return claims
}

func commandNameCompetes(owner lexicalLanguage, token string) bool {
	name, ok := normalizeName(owner.normalization, owner.text)
	normalized, valid := normalizeName(owner.normalization, token)
	return ok && valid && (name == normalized || (owner.matching == NameMatchingUniquePrefix && strings.HasPrefix(name, normalized)))
}

func validateInitialClusterOwnership(index ownershipIndex, deferred CommandID) []rejection {
	owners := collectLexicalOwners(index, nil, deferred)
	conflicts := proveClusterConflicts(index, owners)
	return rejectionsFromLexicalConflicts(conflicts, deferred)
}
