package cli

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
)

// This file owns the declaration-time lexical acceptance proof shared by
// static compilation and provider settlement. A lexical owner is one effective
// declaration that can recognize a complete input token in one command scope.
// Its conditions retain the profile selections and active lifecycle interval
// that make the declaration reachable. Two owners conflict only when their
// complete token languages intersect under a jointly reachable state.
//
// Runtime recognition remains authoritative for token interpretation. The
// proof consumes the same private recognition primitives (normalization,
// attached-value forms, short-cluster progression and argument frontiers); it
// does not execute providers, value conversion or application callbacks.

type profileCaseSet []GrammarProfileID

type profileRestriction struct {
	command CommandID
	cases   profileCaseSet
}

func (s profileCaseSet) clone() profileCaseSet {
	return append(profileCaseSet(nil), s...)
}

func (s profileCaseSet) allows(profile GrammarProfileID) bool {
	if !profile.present() {
		return true
	}
	return slices.Contains(s, profile)
}

func (s profileCaseSet) intersect(right profileCaseSet) profileCaseSet {
	result := make(profileCaseSet, 0, min(len(s), len(right)))
	for _, leftCase := range s {
		if slices.Contains(right, leftCase) {
			result = append(result, leftCase)
		}
	}
	return result
}

func (s profileCaseSet) subtract(right profileCaseSet) profileCaseSet {
	result := make(profileCaseSet, 0, len(s))
	for _, leftCase := range s {
		if !slices.Contains(right, leftCase) {
			result = append(result, leftCase)
		}
	}
	return result
}

// ownershipConditions is one exact product region: an active lifecycle
// interval and, for each restricted command, an allowed set of profile cases.
// A missing profile axis means its complete legal domain. Alternative profile
// cases are retained as sets; they are never flattened into one assignment.
type ownershipConditions struct {
	profiles  []profileRestriction
	lifecycle lifecycleInterval
}

func (c ownershipConditions) clone() ownershipConditions {
	result := c
	result.profiles = make([]profileRestriction, len(c.profiles))
	for index, restriction := range c.profiles {
		cases := restriction.cases.clone()
		result.profiles[index] = profileRestriction{
			command: restriction.command,
			cases:   cases,
		}
	}
	return result
}

func (r profileRestriction) compare(other profileRestriction) int {
	return cmp.Compare(r.command, other.command)
}

func (c ownershipConditions) withProfile(command CommandID, profile GrammarProfileID) (ownershipConditions, bool) {
	if !profile.present() {
		return c, true
	}
	for _, restriction := range c.profiles {
		if restriction.command != command {
			continue
		}
		if !restriction.cases.allows(profile) {
			return c, false
		}
		return c, true
	}
	result := c.clone()
	result.profiles = append(result.profiles, profileRestriction{
		command: command,
		cases:   profileCaseSet{profile},
	})
	slices.SortFunc(result.profiles, profileRestriction.compare)
	return result, true
}

func (c ownershipConditions) satisfies(selected map[CommandID]GrammarProfileID) bool {
	if selected == nil {
		return true
	}
	for _, restriction := range c.profiles {
		if !restriction.cases.allows(selected[restriction.command]) {
			return false
		}
	}
	return true
}

func (c ownershipConditions) intersect(right ownershipConditions) (ownershipConditions, bool) {
	if !lifecycleIntervalsOverlap(c.lifecycle, right.lifecycle) {
		return ownershipConditions{}, false
	}
	result := c.clone()
	for _, incoming := range right.profiles {
		matches := func(existing profileRestriction) bool {
			return existing.command == incoming.command
		}
		index := slices.IndexFunc(result.profiles, matches)
		if index < 0 {
			cases := incoming.cases.clone()
			result.profiles = append(result.profiles, profileRestriction{
				command: incoming.command,
				cases:   cases,
			})
			continue
		}
		cases := result.profiles[index].cases.intersect(incoming.cases)
		if len(cases) == 0 {
			return ownershipConditions{}, false
		}
		result.profiles[index].cases = cases
	}
	slices.SortFunc(result.profiles, profileRestriction.compare)
	result.lifecycle = intersectLifecycleIntervals(c.lifecycle, right.lifecycle)
	return result, true
}

// intersectLifecycleIntervals returns the joint half-open interval. An absent
// boundary is unbounded; an empty result is rejected by the caller.
func intersectLifecycleIntervals(left, right lifecycleInterval) lifecycleInterval {
	result := left
	if right.HasStart && (!result.HasStart || right.Start > result.Start) {
		result.Start, result.HasStart = right.Start, true
	}
	if right.HasEnd && (!result.HasEnd || right.End < result.End) {
		result.End, result.HasEnd = right.End, true
	}
	return result
}

// subtractLifecycleIntervals returns the at-most-two intervals in left that are
// outside right. It is only called with a nonempty left/right intersection.
func subtractLifecycleIntervals(left, right lifecycleInterval) []lifecycleInterval {
	var result []lifecycleInterval
	if right.HasStart && (!left.HasStart || left.Start < right.Start) {
		part := lifecycleInterval{
			Start:    left.Start,
			HasStart: left.HasStart,
			End:      right.Start,
			HasEnd:   true,
		}
		if part.Valid() {
			result = append(result, part)
		}
	}
	if right.HasEnd && (!left.HasEnd || right.End < left.End) {
		part := lifecycleInterval{
			Start:    right.End,
			HasStart: true,
			End:      left.End,
			HasEnd:   left.HasEnd,
		}
		if part.Valid() {
			result = append(result, part)
		}
	}
	return result
}

type lexicalGroup uint8

const (
	lexicalGroupCommand lexicalGroup = iota
	lexicalGroupFlag
	lexicalGroupArgument
)

type lexicalOwnerKind uint8

const (
	lexicalOwnerCommandEntry lexicalOwnerKind = iota
	lexicalOwnerActionCommand
	lexicalOwnerFlag
	lexicalOwnerActionFlag
	lexicalOwnerArgumentLiteral
)

// lexicalLanguage is one complete-token language. Fixed command and flag names
// use name matching; attached value forms extend a literal/long spelling with a
// non-empty joined suffix or an assigned suffix.
type lexicalLanguage struct {
	text          string
	normalization NameNormalization
	matching      NameMatching
	plain         bool
	joined        bool
	assigned      bool
}

func fixedNameLanguage(text string, normalization NameNormalization, matching NameMatching) lexicalLanguage {
	language := lexicalLanguage{
		text:          text,
		normalization: normalization,
		matching:      matching,
		plain:         true,
	}
	return language
}

// lexicalWord describes a closed complete-token language. The prefix constrains
// each byte of its base. A negative maxLength is unbounded. Proper command
// prefixes are constructed as separate fixed claims. Both normalization modes
// preserve byte length and constrain only ASCII letter case.
type lexicalWord struct {
	prefix        string
	normalization NameNormalization
	minLength     int
	maxLength     int
}

func lexicalWords(language lexicalLanguage) []lexicalWord {
	if language.text == "" {
		return nil
	}
	var words []lexicalWord
	n := len(language.text)
	add := func(prefix string, minLength, maxLength int) {
		words = append(words, lexicalWord{
			prefix:        prefix,
			normalization: language.normalization,
			minLength:     minLength,
			maxLength:     maxLength,
		})
	}
	if language.plain {
		add(language.text, n, n)
	}
	if language.joined {
		add(language.text, n+1, -1)
	}
	if language.assigned {
		add(language.text+"=", n+1, -1)
	}
	return words
}

func lexicalByteEqual(mode NameNormalization, a, b byte) bool {
	if mode == NameNormalizationASCIICaseFold {
		if a >= 'A' && a <= 'Z' {
			a += 'a' - 'A'
		}
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
	}
	return a == b
}

// lexicalByteClass is exactly one byte, an ASCII upper/lower pair, or
// the complete byte alphabet. Those are the only classes the two supported
// name normalizations and an unrestricted attached suffix can produce.
type lexicalByteClass struct {
	first, last, step int
}

func lexicalByte(value int) byte {
	if value < 0 || value > math.MaxUint8 {
		panic("cli: lexical byte outside the byte alphabet")
	}
	return byte(value)
}

func (w lexicalWord) byteClass(i int) lexicalByteClass {
	if i >= len(w.prefix) {
		class := lexicalByteClass{
			first: 0,
			last:  math.MaxUint8,
			step:  1,
		}
		return class
	}
	b := int(w.prefix[i])
	if w.normalization == NameNormalizationASCIICaseFold {
		if b >= 'a' && b <= 'z' {
			b -= 'a' - 'A'
		}
		if b >= 'A' && b <= 'Z' {
			class := lexicalByteClass{
				first: b,
				last:  b + 'a' - 'A',
				step:  'a' - 'A',
			}
			return class
		}
	}
	class := lexicalByteClass{
		first: b,
		last:  b,
		step:  1,
	}
	return class
}

func (c lexicalByteClass) contains(b int) bool {
	return b >= c.first && b <= c.last && (b-c.first)%c.step == 0
}

func intersectLexicalBytes(a, b lexicalByteClass) (lexicalByteClass, bool) {
	switch {
	case a.first == 0 && a.last == 255:
		return b, true
	case b.first == 0 && b.last == 255:
		return a, true
	case a.first == a.last:
		return a, b.contains(a.first)
	case b.first == b.last:
		return b, a.contains(b.first)
	default:
		return a, a == b
	}
}

func intersectLexicalWords(left, right lexicalWord) (string, bool) {
	return intersectLexicalWordsOutside(left, right, nil)
}

// Intersect length intervals and per-byte classes. The first valid word is
// sufficient unless a structural delimiter owns it. Successor enumeration is
// bounded by the number of excluded words, not by the number of case variants.
func intersectLexicalWordsOutside(left, right lexicalWord, excluded []string) (string, bool) {
	n := max(left.minLength, right.minLength)
	for (left.maxLength < 0 || n <= left.maxLength) && (right.maxLength < 0 || n <= right.maxLength) {
		word := make([]byte, n)
		classes := make([]lexicalByteClass, n)
		for i := range word {
			leftClass := left.byteClass(i)
			rightClass := right.byteClass(i)
			c, ok := intersectLexicalBytes(leftClass, rightClass)
			if !ok {
				return "", false
			}
			classes[i] = c
			word[i] = lexicalByte(c.first)
		}
		for {
			if !slices.Contains(excluded, string(word)) {
				return string(word), true
			}
			i := len(word) - 1
			for ; i >= 0; i-- {
				c := classes[i]
				next := int(word[i]) + c.step
				if next <= c.last {
					word[i] = lexicalByte(next)
					break
				}
				word[i] = lexicalByte(c.first)
			}
			if i < 0 {
				break
			}
		}
		n++
	}
	return "", false
}

func intersectExactLexicalLanguages(left, right lexicalLanguage) (string, bool) {
	for _, a := range lexicalWords(left) {
		for _, b := range lexicalWords(right) {
			if word, ok := intersectLexicalWords(a, b); ok {
				return word, true
			}
		}
	}
	return "", false
}

// sameNormalizedLexicalIdentity is the namespace coexistence rule, distinct
// from complete-token language intersection. Two declarations with the same
// normalized base spelling conflict even when their bare/attached forms differ.
func sameNormalizedLexicalIdentity(left, right lexicalLanguage) bool {
	mode := NameNormalizationExact
	if left.normalization == NameNormalizationASCIICaseFold || right.normalization == NameNormalizationASCIICaseFold {
		mode = NameNormalizationASCIICaseFold
	}
	leftName, aok := normalizeName(mode, left.text)
	rightName, bok := normalizeName(mode, right.text)
	return aok && bok && leftName == rightName
}

// lexicalOwner is one effective declaration in one recognition scope.
type lexicalOwner struct {
	subject         uint64
	order           declarationPosition
	position        declarationPosition
	provider        CommandProviderID
	command         CommandID // declaration owner
	scope           CommandID // recognition namespace
	group           lexicalGroup
	kind            lexicalOwnerKind
	language        lexicalLanguage
	conditions      ownershipConditions
	canonical       bool
	ordinary        bool // participates in undashed complete-token competition
	initial         bool // positional literal reachable at the initial argument frontier
	shadowInherited bool
}

// lexicalConflict is one attributed complete-token conflict. Participants are
// the declarations whose languages intersect in the witness. Reject identifies
// the declaration reported by static declaration acceptance; provider
// settlement rejects every provider-owned participant.
type lexicalConflict struct {
	scope           CommandID
	participants    []lexicalOwner
	direct          []lexicalOwner
	reject          lexicalOwner
	witness         string
	supportProvider CommandProviderID
	cluster         bool
}

// ownershipIndex retains the declaration records used to derive effective
// ownership facts. It is acceptance-local and not a persistent registry.
type ownershipIndex struct {
	grammar           grammarModel
	scheme            ReleaseScheme
	ranks             map[string]int64
	parents           map[CommandID]CommandID
	canonical         map[CommandID]commandEntryGrammar
	entryLife         map[CommandEntryID]ReleaseLifecycle
	actionLife        map[ActionEntryID]ReleaseLifecycle
	flagLife          map[FlagID]ReleaseLifecycle
	spellingLife      map[FlagSpellingID]ReleaseLifecycle
	formLife          map[ArgumentFormID]ReleaseLifecycle
	termLife          map[ArgumentTermID]ReleaseLifecycle
	entryProviders    map[CommandEntryID]CommandProviderID
	flagProviders     map[FlagID]CommandProviderID
	spellingProviders map[FlagSpellingID]CommandProviderID
	profileDomain     map[CommandID]profileCaseSet
}

func newOwnershipIndex(grammar grammarModel, input declarationRecordInput, scheme ReleaseScheme, ranks map[string]int64) ownershipIndex {
	index := ownershipIndex{
		grammar:           grammar,
		scheme:            scheme,
		ranks:             ranks,
		parents:           make(map[CommandID]CommandID, len(input.Commands)),
		canonical:         make(map[CommandID]commandEntryGrammar),
		entryLife:         make(map[CommandEntryID]ReleaseLifecycle, len(input.CommandEntries)),
		actionLife:        make(map[ActionEntryID]ReleaseLifecycle, len(input.ActionEntries)),
		flagLife:          make(map[FlagID]ReleaseLifecycle, len(input.Flags)),
		spellingLife:      make(map[FlagSpellingID]ReleaseLifecycle, len(input.FlagSpellings)),
		formLife:          make(map[ArgumentFormID]ReleaseLifecycle, len(input.ArgumentForms)),
		termLife:          make(map[ArgumentTermID]ReleaseLifecycle, len(input.ArgumentTerms)),
		entryProviders:    make(map[CommandEntryID]CommandProviderID),
		flagProviders:     make(map[FlagID]CommandProviderID),
		spellingProviders: make(map[FlagSpellingID]CommandProviderID),
		profileDomain:     make(map[CommandID]profileCaseSet, len(grammar.profilesByCommand)),
	}
	for command, profiles := range grammar.profilesByCommand {
		domain := append(profileCaseSet(nil), profiles...)
		slices.Sort(domain)
		index.profileDomain[command] = domain
	}
	for _, record := range input.Commands {
		index.parents[record.meta.id] = record.parent
	}
	for _, record := range input.CommandEntries {
		index.entryLife[record.meta.id] = record.lifecycle
	}
	for _, entry := range grammar.commandEntries {
		if entry.kind == CommandEntryCanonical {
			index.canonical[entry.target] = entry
		}
	}
	for _, record := range input.ActionEntries {
		index.actionLife[record.meta.id] = record.lifecycle
	}
	for _, record := range input.Flags {
		index.flagLife[record.meta.id] = record.lifecycle
	}
	for _, record := range input.FlagSpellings {
		index.spellingLife[record.meta.id] = record.lifecycle
	}
	for _, record := range input.ArgumentForms {
		index.formLife[record.meta.id] = record.lifecycle
	}
	for _, record := range input.ArgumentTerms {
		index.termLife[record.meta.id] = record.lifecycle
	}
	return index
}

func (i ownershipIndex) interval(life ReleaseLifecycle) (lifecycleInterval, bool) {
	return acceptanceLifecycleInterval(life, i.ranks)
}

func (i ownershipIndex) combineIntervals(lives ...ReleaseLifecycle) (lifecycleInterval, bool) {
	life := ReleaseLifecycle{}
	for _, value := range lives {
		life = intersectReleaseLifecycles(i.scheme, life, value)
	}
	return i.interval(life)
}

// conditionsWithLife intersects a live owner condition set with the active
// intervals of one effective declaration. An empty interval is not a witness.
func (i ownershipIndex) conditionsWithLife(base ownershipConditions, lives ...ReleaseLifecycle) (ownershipConditions, bool) {
	interval, ok := i.combineIntervals(lives...)
	if !ok {
		return ownershipConditions{}, false
	}
	conditions := ownershipConditions{
		lifecycle: interval,
	}
	return base.intersect(conditions)
}

func (i ownershipIndex) profileCasesFor(region ownershipConditions, command CommandID) profileCaseSet {
	for _, restriction := range region.profiles {
		if restriction.command == command {
			return restriction.cases
		}
	}
	return i.profileDomain[command]
}

func (c ownershipConditions) setProfile(command CommandID, cases profileCaseSet) ownershipConditions {
	owned := cases.clone()
	for i := range c.profiles {
		if c.profiles[i].command == command {
			c.profiles[i].cases = owned
			return c
		}
	}
	restriction := profileRestriction{
		command: command,
		cases:   owned,
	}
	c.profiles = append(c.profiles, restriction)
	slices.SortFunc(c.profiles, profileRestriction.compare)
	return c
}

// normalizeRegion removes redundant full-domain axes and rejects an
// empty lifecycle or empty profile case set. The result is a canonical region.
func (i ownershipIndex) normalizeRegion(region ownershipConditions) (ownershipConditions, bool) {
	if !region.lifecycle.Valid() {
		return ownershipConditions{}, false
	}
	var kept []profileRestriction
	for _, restriction := range region.profiles {
		if len(restriction.cases) == 0 {
			return ownershipConditions{}, false
		}
		domain := i.profileDomain[restriction.command]
		if len(domain) != 0 && slices.Equal(restriction.cases, domain) {
			continue
		}
		restrictionCases := restriction.cases.clone()
		keptRestriction := profileRestriction{
			command: restriction.command,
			cases:   restrictionCases,
		}
		kept = append(kept, keptRestriction)
	}
	slices.SortFunc(kept, profileRestriction.compare)
	result := ownershipConditions{
		lifecycle: region.lifecycle,
		profiles:  kept,
	}
	return result, true
}

// subtractRegion returns disjoint canonical regions whose union is
// left minus right. It splits rectangles in stable axis order: lifecycle first,
// then command axes. The final residual equals the intersection and is omitted.
func (i ownershipIndex) subtractRegion(left, right ownershipConditions) []ownershipConditions {
	leftRegion, ok := i.normalizeRegion(left)
	if !ok {
		return nil
	}
	intersection, ok := leftRegion.intersect(right)
	if !ok {
		return []ownershipConditions{leftRegion}
	}
	residual := leftRegion.clone()
	var result []ownershipConditions
	for _, part := range subtractLifecycleIntervals(residual.lifecycle, intersection.lifecycle) {
		emitted := residual.clone()
		emitted.lifecycle = part
		if normalized, ok := i.normalizeRegion(emitted); ok {
			result = append(result, normalized)
		}
	}
	residual.lifecycle = intersection.lifecycle

	var commands []CommandID
	for _, restriction := range residual.profiles {
		commands = append(commands, restriction.command)
	}
	for _, restriction := range intersection.profiles {
		if !slices.Contains(commands, restriction.command) {
			commands = append(commands, restriction.command)
		}
	}
	slices.Sort(commands)
	for _, command := range commands {
		residualCases := i.profileCasesFor(residual, command)
		intersectionCases := i.profileCasesFor(intersection, command)
		if difference := residualCases.subtract(intersectionCases); len(difference) != 0 {
			emitted := residual.clone()
			emitted = emitted.setProfile(command, difference)
			if normalized, ok := i.normalizeRegion(emitted); ok {
				result = append(result, normalized)
			}
		}
		residual = residual.setProfile(command, intersectionCases)
	}
	return dedupeOwnershipRegions(result)
}

func dedupeOwnershipRegions(regions []ownershipConditions) []ownershipConditions {
	byKey := make(map[string]ownershipConditions, len(regions))
	for _, region := range regions {
		key := ownershipRegionKey(region)
		if _, duplicate := byKey[key]; duplicate {
			continue
		}
		byKey[key] = region
	}
	keySequence := maps.Keys(byKey)
	keys := slices.Sorted(keySequence)
	result := make([]ownershipConditions, len(keys))
	for i, key := range keys {
		result[i] = byKey[key]
	}
	return result
}

func ownershipRegionKey(region ownershipConditions) string {
	var builder strings.Builder
	startText := strconv.FormatInt(region.lifecycle.Start, 10)
	builder.WriteString(startText)
	builder.WriteByte(':')
	endText := strconv.FormatInt(region.lifecycle.End, 10)
	builder.WriteString(endText)
	builder.WriteByte(':')
	hasStartText := strconv.FormatBool(region.lifecycle.HasStart)
	builder.WriteString(hasStartText)
	builder.WriteByte(':')
	hasEndText := strconv.FormatBool(region.lifecycle.HasEnd)
	builder.WriteString(hasEndText)
	for _, restriction := range region.profiles {
		builder.WriteByte('|')
		commandText := strconv.FormatUint(uint64(restriction.command), 10)
		builder.WriteString(commandText)
		builder.WriteByte('=')
		for _, profile := range restriction.cases {
			profileText := strconv.FormatUint(uint64(profile), 10)
			builder.WriteString(profileText)
			builder.WriteByte(',')
		}
	}
	return builder.String()
}

// intersectRegionList intersects every region of one list with every guard of
// another, preserving the exact union. Duplicates are removed canonically.
func (i ownershipIndex) intersectRegionList(regions, guards []ownershipConditions) []ownershipConditions {
	var result []ownershipConditions
	for _, region := range regions {
		for _, guard := range guards {
			if intersection, ok := region.intersect(guard); ok {
				if normalized, ok := i.normalizeRegion(intersection); ok {
					result = append(result, normalized)
				}
			}
		}
	}
	return dedupeOwnershipRegions(result)
}

func (i ownershipIndex) subtractRegionList(regions, guards []ownershipConditions) []ownershipConditions {
	result := append([]ownershipConditions(nil), regions...)
	for _, guard := range guards {
		if len(result) == 0 {
			break
		}
		next := make([]ownershipConditions, 0, len(result))
		for _, region := range result {
			remainingParts := i.subtractRegion(region, guard)
			next = append(next, remainingParts...)
		}
		result = next
	}
	return dedupeOwnershipRegions(result)
}

// pathConditions returns profile selections and the active lifecycle for the
// canonical path from the root through scope. A command reached only inside a
// profile carries that canonical-entry requirement.
func (i ownershipIndex) pathConditions(scope CommandID) (ownershipConditions, bool) {
	var profiles []profileRestriction
	life := ReleaseLifecycle{}
	for current := scope; current.present(); {
		parent := i.parents[current]
		if !parent.present() {
			break
		}
		entry, ok := i.canonical[current]
		if !ok {
			return ownershipConditions{}, false
		}
		recordLife, exists := i.entryLife[entry.id]
		if !exists {
			return ownershipConditions{}, false
		}
		if entry.profile.present() {
			profiles = append(profiles, profileRestriction{
				command: entry.parent,
				cases:   profileCaseSet{entry.profile},
			})
		}
		life = intersectReleaseLifecycles(i.scheme, life, recordLife)
		current = parent
	}
	interval, ok := i.interval(life)
	if !ok {
		return ownershipConditions{}, false
	}
	slices.SortFunc(profiles, profileRestriction.compare)
	conditions := ownershipConditions{
		profiles:  profiles,
		lifecycle: interval,
	}
	return conditions, true
}

func (i ownershipIndex) targetConditions(owner, target CommandID) (ownershipConditions, bool) {
	var profiles []profileRestriction
	life := ReleaseLifecycle{}
	for current := target; current.present() && current != owner; {
		parent := i.parents[current]
		if !parent.present() {
			break
		}
		entry, ok := i.canonical[current]
		if !ok {
			return ownershipConditions{}, false
		}
		recordLife, exists := i.entryLife[entry.id]
		if !exists {
			return ownershipConditions{}, false
		}
		if entry.profile.present() {
			profiles = append(profiles, profileRestriction{
				command: entry.parent,
				cases:   profileCaseSet{entry.profile},
			})
		}
		life = intersectReleaseLifecycles(i.scheme, life, recordLife)
		current = parent
	}
	interval, ok := i.interval(life)
	if !ok {
		return ownershipConditions{}, false
	}
	slices.SortFunc(profiles, profileRestriction.compare)
	conditions := ownershipConditions{
		profiles:  profiles,
		lifecycle: interval,
	}
	return conditions, true
}

type scopeBranch struct {
	profile GrammarProfileID
	dialect dialect
}

func (i ownershipIndex) scopeBranches(scope CommandID) []scopeBranch {
	profiles := i.grammar.profilesByCommand[scope]
	if len(profiles) == 0 {
		dialect, ok := i.grammar.Dialect(scope)
		if !ok {
			return nil
		}
		branches := []scopeBranch{{
			dialect: dialect,
		}}
		return branches
	}
	result := make([]scopeBranch, 0, len(profiles))
	for _, profile := range profiles {
		dialect, ok := i.grammar.ProfileDialect(profile)
		if !ok {
			continue
		}
		result = append(result, scopeBranch{
			profile: profile,
			dialect: dialect,
		})
	}
	return result
}

func subjectForEntry(id CommandEntryID) uint64        { return 1<<56 | uint64(id) }
func subjectForFlag(id FlagSpellingID) uint64         { return 2<<56 | uint64(id) }
func subjectForActionCommand(id ActionEntryID) uint64 { return 3<<56 | uint64(id) }
func subjectForActionFlag(id ActionEntryID) uint64    { return 4<<56 | uint64(id) }
func subjectForArgument(id ArgumentTermID) uint64     { return 5<<56 | uint64(id) }

func flagSpellingLanguage(spelling flagSpellingGrammar, normalization NameNormalization, matching NameMatching) lexicalLanguage {
	if spelling.kind != FlagSpellingLong {
		matching = NameMatchingExact
	}
	language := lexicalLanguage{
		text:          spelling.text,
		normalization: normalization,
		matching:      matching,
	}
	switch spelling.mode {
	case FlagValueModeNone, FlagValueModeOptional:
		language.plain = true
	default:
		language.plain = spelling.Allows(flagValueFormSeparate)
	}
	language.joined = spelling.Allows(flagValueFormJoined)
	language.assigned = spelling.Allows(flagValueFormAssigned)
	return language
}

// collectLexicalOwners derives effective complete-token ownership facts. It
// emits one fact per concrete profile branch of each recognition scope, so a
// common declaration and a profile-local declaration are compared only inside
// the branches where both are reachable.
func collectLexicalOwners(index ownershipIndex, selected map[CommandID]GrammarProfileID, deferred CommandID) []lexicalOwner {
	grammar := index.grammar
	var owners []lexicalOwner
	for _, commandRecord := range inputCommands(grammar, index) {
		scope := commandRecord
		if scope == deferred {
			continue
		}
		base, ok := index.pathConditions(scope)
		if !ok {
			continue
		}
		branches := index.scopeBranches(scope)
		for _, branch := range branches {
			conditions, ok := base.withProfile(scope, branch.profile)
			if !ok || !conditions.satisfies(selected) {
				continue
			}
			if len(grammar.profilesByCommand[scope]) != 0 && !branch.profile.present() {
				continue
			}
			commandOwners := scopeCommandOwners(index, scope, branch, conditions)
			owners = append(owners, commandOwners...)
			flagOwners := scopeFlagOwners(index, scope, branch, conditions)
			owners = append(owners, flagOwners...)
			argumentOwners := scopeArgumentOwners(index, scope, branch, conditions)
			owners = append(owners, argumentOwners...)
		}
	}
	return owners
}

// inputCommands reconstructs the command set from grammar entries and flags.
// The root is always included; every parent that owns a lexical declaration is
// included, which covers all recognition scopes in this proof.
func inputCommands(grammar grammarModel, index ownershipIndex) []CommandID {
	seen := map[CommandID]struct{}{grammar.Root(): {}}
	add := func(command CommandID) {
		if command.present() {
			seen[command] = struct{}{}
		}
	}
	for _, entry := range grammar.commandEntries {
		add(entry.parent)
	}
	for _, action := range grammar.actionCommands {
		add(action.parent)
	}
	for _, flag := range grammar.flags {
		add(flag.command)
	}
	for _, action := range grammar.actionFlags {
		add(action.parent)
	}
	for _, form := range grammar.argumentForms {
		add(form.command)
	}
	for command := range index.parents {
		add(command)
	}
	result := make([]CommandID, 0, len(seen))
	for command := range seen {
		result = append(result, command)
	}
	slices.SortFunc(result, cmp.Compare)
	return result
}

func scopeCommandOwners(index ownershipIndex, scope CommandID, branch scopeBranch, base ownershipConditions) []lexicalOwner {
	grammar := index.grammar
	dialect := branch.dialect
	var result []lexicalOwner
	for _, entry := range grammar.entriesByParent[scope] {
		if entry.profile.present() && entry.profile != branch.profile {
			continue
		}
		life, ok := index.entryLife[entry.id]
		if !ok {
			continue
		}
		conditions := base
		var compatible bool
		conditions, compatible = conditions.withProfile(scope, entry.profile)
		if !compatible {
			continue
		}
		if target, valid := index.targetConditions(scope, entry.target); valid {
			merged, compatible := conditions.intersect(target)
			if !compatible {
				continue
			}
			conditions = merged
		}
		conditions, compatible = index.conditionsWithLife(conditions, life)
		if !compatible {
			continue
		}
		language := fixedNameLanguage(entry.name, dialect.commandNormalization, dialect.commandMatching)
		subject := subjectForEntry(entry.id)
		ordinary := !isHyphenLeadingToken(entry.name)
		owner := lexicalOwner{
			subject:    subject,
			order:      entry.position,
			position:   entry.position,
			provider:   index.entryProviders[entry.id],
			command:    entry.parent,
			scope:      scope,
			group:      lexicalGroupCommand,
			kind:       lexicalOwnerCommandEntry,
			language:   language,
			conditions: conditions,
			canonical:  entry.kind == CommandEntryCanonical,
			ordinary:   ordinary,
		}
		result = append(result, owner)
	}
	for _, action := range grammar.actionsByParent[scope] {
		life, ok := index.actionLife[action.id]
		if !ok {
			continue
		}
		conditions, compatible := index.conditionsWithLife(base, life)
		if !compatible {
			continue
		}
		language := fixedNameLanguage(action.name, dialect.commandNormalization, dialect.commandMatching)
		subject := subjectForActionCommand(action.id)
		ordinary := !isHyphenLeadingToken(action.name)
		owner := lexicalOwner{
			subject:    subject,
			order:      action.position,
			position:   action.position,
			command:    scope,
			scope:      scope,
			group:      lexicalGroupCommand,
			kind:       lexicalOwnerActionCommand,
			language:   language,
			conditions: conditions,
			canonical:  true,
			ordinary:   ordinary,
		}
		result = append(result, owner)
	}
	return result
}

func scopeFlagOwners(index ownershipIndex, scope CommandID, branch scopeBranch, base ownershipConditions) []lexicalOwner {
	grammar := index.grammar
	dialect := branch.dialect
	var result []lexicalOwner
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
			baseConditions := base
			var profileCompatible bool
			baseConditions, profileCompatible = baseConditions.withProfile(flag.command, flag.profile)
			if !profileCompatible {
				continue
			}
			for _, spelling := range flag.spellings {
				spellingLife, ok := index.spellingLife[spelling.id]
				if !ok {
					continue
				}
				conditions, compatible := index.conditionsWithLife(baseConditions, flagLife, spellingLife)
				if !compatible {
					continue
				}
				provider := index.spellingProviders[spelling.id]
				if !provider.present() {
					provider = index.flagProviders[flag.id]
				}
				language := flagSpellingLanguage(spelling, dialect.flagNormalization, dialect.flagMatching)
				subject := subjectForFlag(spelling.id)
				ordinary := spelling.kind == FlagSpellingLiteral && !isHyphenLeadingToken(spelling.text)
				owner := lexicalOwner{
					subject:         subject,
					order:           spelling.position,
					position:        spelling.position,
					provider:        provider,
					command:         flag.command,
					scope:           scope,
					group:           lexicalGroupFlag,
					kind:            lexicalOwnerFlag,
					language:        language,
					conditions:      conditions,
					canonical:       true,
					ordinary:        ordinary,
					shadowInherited: spelling.shadowInherited,
				}
				result = append(result, owner)
			}
		}
		for _, action := range grammar.actionFlagsByCommand[current] {
			placements := actionPlacementBranches(index, action)
			seenPlacement := make(map[GrammarProfileID]struct{})
			for _, placement := range placements {
				if current != scope && placement.placement != FlagPlacementSubtree {
					continue
				}
				if _, duplicate := seenPlacement[placement.profile]; duplicate {
					continue
				}
				seenPlacement[placement.profile] = struct{}{}
				conditions := base
				if current != scope {
					merged, compatible := conditions.withProfile(action.parent, placement.profile)
					if !compatible {
						continue
					}
					conditions = merged
				}
				life, ok := index.actionLife[action.id]
				if !ok {
					continue
				}
				conditions, compatible := index.conditionsWithLife(conditions, life)
				if !compatible {
					continue
				}
				matching := NameMatchingExact
				if action.kind == FlagSpellingLong {
					matching = dialect.flagMatching
				}
				language := lexicalLanguage{
					text:          action.text,
					normalization: dialect.flagNormalization,
					matching:      matching,
					plain:         true,
				}
				subject := subjectForActionFlag(action.id)
				ordinary := action.kind == FlagSpellingLiteral && !isHyphenLeadingToken(action.text)
				owner := lexicalOwner{
					subject:    subject,
					order:      action.position,
					position:   action.position,
					command:    current,
					scope:      scope,
					group:      lexicalGroupFlag,
					kind:       lexicalOwnerActionFlag,
					language:   language,
					conditions: conditions,
					canonical:  true,
					ordinary:   ordinary,
				}
				result = append(result, owner)
			}
		}
		current = parent
	}
	return result
}

type actionPlacementBranch struct {
	profile   GrammarProfileID
	placement FlagPlacement
}

// actionPlacementBranches resolves a defaulted intrinsic action flag against
// the dialect of its declaring command. A profile switch on that command can
// change command-local placement into subtree recognition, so each possible
// declaring branch is retained as a separate conditional fact.
func actionPlacementBranches(index ownershipIndex, action semanticActionFlagGrammar) []actionPlacementBranch {
	if !action.defaultPlacement {
		branches := []actionPlacementBranch{{
			placement: action.placement,
		}}
		return branches
	}
	profiles := index.grammar.profilesByCommand[action.parent]
	if len(profiles) == 0 {
		dialect, ok := index.grammar.Dialect(action.parent)
		if !ok {
			return nil
		}
		branches := []actionPlacementBranch{{
			placement: dialect.defaultFlagPlacement,
		}}
		return branches
	}
	result := make([]actionPlacementBranch, 0, len(profiles))
	for _, profile := range profiles {
		dialect, ok := index.grammar.ProfileDialect(profile)
		if !ok {
			continue
		}
		branch := actionPlacementBranch{
			profile:   profile,
			placement: dialect.defaultFlagPlacement,
		}
		result = append(result, branch)
	}
	return result
}

func scopeArgumentOwners(index ownershipIndex, scope CommandID, branch scopeBranch, base ownershipConditions) []lexicalOwner {
	grammar := index.grammar
	var result []lexicalOwner
	for _, form := range grammar.formsByCommand[scope] {
		if form.profile.present() && form.profile != branch.profile {
			continue
		}
		formLife, ok := index.formLife[form.id]
		if !ok {
			continue
		}
		conditions := base
		var compatible bool
		conditions, compatible = conditions.withProfile(scope, form.profile)
		if !compatible {
			continue
		}
		conditions, compatible = index.conditionsWithLife(conditions, formLife)
		if !compatible {
			continue
		}
		initialTerms := make(map[ArgumentTermID]struct{})
		frontier := newArgumentFrontier([]argumentFormGrammar{form})
		for _, path := range frontier.variants() {
			if path.term < len(path.terms) {
				initialTerms[path.terms[path.term].id] = struct{}{}
			}
		}
		seen := make(map[ArgumentTermID]struct{})
		for _, variant := range frontier.variants() {
			var transferred bool
			for _, term := range variant.terms {
				if transferred {
					continue
				}
				if term.EndOfOptions() || term.Kind() == ArgumentTermRemainder || term.Kind() == ArgumentTermPassThrough {
					transferred = true
					continue
				}
				if term.Kind() != ArgumentTermLiteral {
					continue
				}
				if _, duplicate := seen[term.id]; duplicate {
					continue
				}
				seen[term.id] = struct{}{}
				termLife, ok := index.termLife[term.id]
				if !ok {
					continue
				}
				termConditions, compatible := index.conditionsWithLife(conditions, termLife)
				if !compatible {
					continue
				}
				_, initial := initialTerms[term.id]
				literal := term.Literal()
				language := fixedNameLanguage(literal, NameNormalizationExact, NameMatchingExact)
				subject := subjectForArgument(term.id)
				ordinary := !isHyphenLeadingToken(literal)
				owner := lexicalOwner{
					subject:    subject,
					order:      term.position,
					position:   term.position,
					command:    scope,
					scope:      scope,
					group:      lexicalGroupArgument,
					kind:       lexicalOwnerArgumentLiteral,
					language:   language,
					conditions: termConditions,
					canonical:  true,
					ordinary:   ordinary,
					initial:    initial,
				}
				result = append(result, owner)
			}
		}
	}
	return result
}

// proveLexicalConflicts returns attributed complete-token conflicts. Fixed
// names are compared within their own lexical namespace; ordinary literal
// declarations also compete with undashed command, action and positional
// owners. Initial dashless clusters are proved by proveClusterConflicts.
func proveLexicalConflicts(index ownershipIndex, owners []lexicalOwner) []lexicalConflict {
	byScope := make(map[CommandID][]lexicalOwner)
	for _, owner := range owners {
		byScope[owner.scope] = append(byScope[owner.scope], owner)
	}
	scopes := make([]CommandID, 0, len(byScope))
	for scope := range byScope {
		scopes = append(scopes, scope)
	}
	slices.SortFunc(scopes, cmp.Compare)
	var conflicts []lexicalConflict
	for _, scope := range scopes {
		group := byScope[scope]
		for i := range group {
			for j := i + 1; j < len(group); j++ {
				left, right := group[i], group[j]
				if left.group != right.group || left.group == lexicalGroupArgument {
					continue
				}
				if conflict, ok := fixedConflict(scope, left, right); ok {
					conflicts = append(conflicts, conflict)
				}
			}
		}
		for i := range group {
			owner := group[i]
			if !owner.ordinaryFlag() {
				continue
			}
			for j := range group {
				other := group[j]
				if owner.subject == other.subject || other.group == lexicalGroupFlag {
					continue
				}
				if !other.ordinary {
					continue
				}
				conflict, ok := crossFamilyConflict(index, scope, group, owner, other)
				if ok {
					conflicts = append(conflicts, conflict)
				}
			}
		}
	}
	return dedupeLexicalConflicts(conflicts)
}

func (o lexicalOwner) ordinaryFlag() bool {
	switch o.kind {
	case lexicalOwnerFlag, lexicalOwnerActionFlag:
		return o.ordinary
	case lexicalOwnerCommandEntry, lexicalOwnerActionCommand, lexicalOwnerArgumentLiteral:
		return false
	default:
		panic("cli: invalid lexical owner kind")
	}
}

func shadowsInheritedFlag(scope CommandID, left, right lexicalOwner) bool {
	if left.kind != lexicalOwnerFlag || right.kind != lexicalOwnerFlag {
		return false
	}
	if !sameNormalizedLexicalIdentity(left.language, right.language) {
		return false
	}
	leftLocal := left.command == scope
	rightLocal := right.command == scope
	if leftLocal && !rightLocal && left.shadowInherited {
		return true
	}
	if rightLocal && !leftLocal && right.shadowInherited {
		return true
	}
	return false
}

func fixedConflict(scope CommandID, left, right lexicalOwner) (lexicalConflict, bool) {
	if left.subject == right.subject {
		return lexicalConflict{}, false
	}
	if shadowsInheritedFlag(scope, left, right) {
		return lexicalConflict{}, false
	}
	if _, ok := left.conditions.intersect(right.conditions); !ok {
		return lexicalConflict{}, false
	}
	witness, ok := intersectExactLexicalLanguages(left.language, right.language)
	if !ok {
		if !sameNormalizedLexicalIdentity(left.language, right.language) {
			return lexicalConflict{}, false
		}
		witness = left.language.text
	}
	reject := left
	if right.order > left.order || (right.order == left.order && right.subject > left.subject) {
		reject = right
	}
	conflict := lexicalConflict{
		scope:        scope,
		participants: []lexicalOwner{left, right},
		direct:       []lexicalOwner{left, right},
		reject:       reject,
		witness:      witness,
	}
	return conflict, true
}

func crossFamilyConflict(index ownershipIndex, scope CommandID, group []lexicalOwner, literal, other lexicalOwner) (lexicalConflict, bool) {
	if !literal.ordinary || !other.ordinary || literal.subject == other.subject {
		return lexicalConflict{}, false
	}
	pairConditions, ok := literal.conditions.intersect(other.conditions)
	if !ok {
		return lexicalConflict{}, false
	}
	for _, branch := range index.scopeBranches(scope) {
		region, ok := pairConditions.withProfile(scope, branch.profile)
		if !ok {
			continue
		}
		excluded := branch.dialect.endOfOptions
		var claims []lexicalClaim
		if other.group == lexicalGroupCommand {
			claims = effectiveCommandClaims(index, group, region, other)
		} else {
			claims = []lexicalClaim{{
				language: other.language,
				region:   region,
			}}
		}
		for _, claim := range claims {
			for _, a := range lexicalWords(literal.language) {
				for _, b := range lexicalWords(claim.language) {
					witness, ok := intersectLexicalWordsOutside(a, b, excluded)
					if ok {
						conflict := lexicalConflict{
							scope:        scope,
							participants: []lexicalOwner{literal, other},
							direct:       []lexicalOwner{literal, other},
							reject:       literal,
							witness:      witness,
						}
						return conflict, true
					}
				}
			}
		}
	}
	return lexicalConflict{}, false
}

// lexicalClaim couples one fixed complete-token language to the region in
// which that owner actually has precedence.
type lexicalClaim struct {
	language lexicalLanguage
	region   ownershipConditions
}

func effectiveCommandClaims(index ownershipIndex, group []lexicalOwner, base ownershipConditions, target lexicalOwner) []lexicalClaim {
	if !target.language.plain {
		return nil
	}
	exact := fixedNameLanguage(target.language.text, target.language.normalization, NameMatchingExact)
	claims := []lexicalClaim{{
		language: exact,
		region:   base,
	}}
	if target.language.matching != NameMatchingUniquePrefix {
		return claims
	}
	// Command matching is byte-prefix matching, even for a partial UTF-8 rune.
	for length := 1; length < len(target.language.text); length++ {
		prefix := target.language.text[:length]
		language := fixedNameLanguage(prefix, target.language.normalization, NameMatchingExact)
		regions := []ownershipConditions{base}
		for _, owner := range group {
			if owner.group != lexicalGroupCommand {
				continue
			}
			if !owner.language.plain {
				continue
			}
			if owner.subject == target.subject {
				continue
			}
			// Coactive command owners in one dialect use the same normalization;
			// disjoint dialect/profile branches cannot subtract a reachable cell.
			if commandNameCompetes(owner.language, prefix) {
				regions = index.subtractRegionList(regions, []ownershipConditions{owner.conditions})
				if len(regions) == 0 {
					break
				}
			}
		}
		for _, region := range regions {
			claims = append(claims, lexicalClaim{
				language: language,
				region:   region,
			})
		}
	}
	return claims
}

func dedupeLexicalConflicts(conflicts []lexicalConflict) []lexicalConflict {
	seen := make(map[string]struct{}, len(conflicts))
	result := make([]lexicalConflict, 0, len(conflicts))
	for _, conflict := range conflicts {
		key := lexicalConflictKey(conflict)
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, conflict)
	}
	compare := func(left, right lexicalConflict) int {
		order := cmp.Compare(left.reject.order, right.reject.order)
		subject := cmp.Compare(left.reject.subject, right.reject.subject)
		witness := cmp.Compare(left.witness, right.witness)
		return cmp.Or(order, subject, witness)
	}
	slices.SortFunc(result, compare)
	return result
}

func lexicalConflictKey(conflict lexicalConflict) string {
	var builder strings.Builder
	rejectSubjectText := strconv.FormatUint(conflict.reject.subject, 10)
	builder.WriteString(rejectSubjectText)
	builder.WriteByte('|')
	for _, owner := range conflict.direct {
		subjectText := strconv.FormatUint(owner.subject, 10)
		builder.WriteString(subjectText)
		builder.WriteByte(':')
		providerText := strconv.FormatUint(uint64(owner.provider), 10)
		builder.WriteString(providerText)
		builder.WriteByte(',')
	}
	builder.WriteByte('|')
	supportProviderText := strconv.FormatUint(uint64(conflict.supportProvider), 10)
	builder.WriteString(supportProviderText)
	builder.WriteByte('|')
	clusterText := strconv.FormatBool(conflict.cluster)
	builder.WriteString(clusterText)
	builder.WriteByte('|')
	for _, owner := range conflict.participants {
		subjectText := strconv.FormatUint(owner.subject, 10)
		builder.WriteString(subjectText)
		builder.WriteByte(':')
		providerText := strconv.FormatUint(uint64(owner.provider), 10)
		builder.WriteString(providerText)
		builder.WriteByte(',')
	}
	return builder.String()
}

// rejectionsFromLexicalConflicts maps shared conflict facts to static
// declaration rejection coordinates. Static authority rejects the declaration
// designated by the conflict, never every participant.
func rejectionsFromLexicalConflicts(conflicts []lexicalConflict, deferred CommandID) []rejection {
	seen := make(map[rejection]struct{}, len(conflicts))
	var result []rejection
	for _, conflict := range conflicts {
		if conflict.reject.position == 0 || deferred.present() && conflict.scope == deferred {
			continue
		}
		rejected := semanticRejection(conflict.reject.position)
		if deferred.present() {
			// A provider trial assigns a common publication position to
			// its declarations. Preserve the exact nested scope before
			// reducing the conflict to acceptance control.
			rejected.command = conflict.scope
		}
		if _, duplicate := seen[rejected]; duplicate {
			continue
		}
		seen[rejected] = struct{}{}
		result = append(result, rejected)
	}
	return normalizeRejections(result)
}

// validateLexicalOwnership is the single static acceptance entry point for
// fixed-name and ordinary-token ownership. Dashless cluster proof is appended
// by the caller because it requires the same effective facts.
func validateLexicalOwnership(index ownershipIndex, selected map[CommandID]GrammarProfileID, deferred CommandID) []rejection {
	owners := collectLexicalOwners(index, selected, deferred)
	conflicts := proveLexicalConflicts(index, owners)
	return rejectionsFromLexicalConflicts(conflicts, deferred)
}
