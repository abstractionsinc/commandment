package cli

import (
	"regexp"
)

// destinationUniverse contains only phase-authoritative structured facts.
// DomainKnown means Domain is the complete finite member set for this
// destination; it never asserts that the destination is resolved.
type destinationUniverse struct {
	Destination ValueID
	Resolved    truth
	DomainKnown bool
	Domain      []any
}

// universe is an immutable acceptance-phase theorem universe. Canonical domain
// members retain their authored typed values, so exact membership is evaluated
// with the captured typed predicate rather than an erased scalar key.
type universe struct {
	destinations map[ValueID]semanticDestinationUniverse
}

type semanticDestinationUniverse struct {
	resolved    truth
	domainKnown bool
	members     []any
}

func prepareProofUniverse(destinations []destinationUniverse) universe {
	result := universe{
		destinations: make(map[ValueID]semanticDestinationUniverse, len(destinations)),
	}
	for _, destination := range destinations {
		mustProofDestination(destination.Destination)
		if _, exists := result.destinations[destination.Destination]; exists {
			panic("accept: duplicate proof destination")
		}
		result.destinations[destination.Destination] = semanticDestinationUniverse{
			resolved:    destination.Resolved,
			domainKnown: destination.DomainKnown,
			members:     append([]any(nil), destination.Domain...),
		}
	}
	return result
}

// satisfiable classifies whether the proof kernel can establish at least one
// state in universe for which condition is true, can establish that no such
// state exists, or cannot soundly decide existence. This is distinct from
// universal truth: an open condition may be neither universally true nor
// universally false while still having a constructible witness. Acceptance
// invariants such as conditional-default overlap use this existential result
// rather than treating mere non-disproof as proof of overlap.
func satisfiable(condition proofCondition, universe universe) truth {
	if !condition.valid() {
		panic("accept: malformed proof condition")
	}
	result := disproved
	visit := func(clause []literal) bool {
		switch clauseWitness(clause, universe) {
		case proved:
			result = proved
			return false
		case unknown:
			result = unknown
		case disproved:
		}
		return true
	}
	visitProofClauses(condition, false, nil, visit)
	return result
}

func (c proofCondition) valid() bool {
	switch node := c.node.(type) {
	case proofTrueNode, proofFalseNode, proofUnknownNode:
		return true
	case proofAtomNode:
		return node.atom.valid()
	case proofAllNode:
		return validProofChildren(node.children)
	case proofAnyNode:
		return validProofChildren(node.children)
	case proofNotNode:
		return node.child.valid()
	default:
		return false
	}
}

func validProofChildren(children []proofCondition) bool {
	if len(children) == 0 {
		return false
	}
	for _, child := range children {
		if !child.valid() {
			return false
		}
	}
	return true
}

func (a atom) valid() bool {
	if !a.destination.present() {
		return false
	}
	switch predicate := a.predicate.(type) {
	case resolvedAtom:
		return true
	case typedProofAtom:
		if predicate.test == nil {
			return false
		}
		switch predicate.operator {
		case atomEqual, atomNotEqual, atomGreaterThan, atomAtLeast, atomLessThan, atomAtMost:
			return len(predicate.operands) == 1
		case atomIn, atomNotIn:
			return true
		default:
			return false
		}
	case patternAtom:
		_, err := regexp.Compile(predicate.pattern)
		return err == nil
	default:
		return false
	}
}

type literal struct {
	atom    atom
	negated bool
}

// visitProofClauses enumerates logical clauses without retaining a Cartesian
// product. The synchronous visitor may stop at a decisive witness, and it must
// not retain the borrowed clause slice.
func visitProofClauses(condition proofCondition, negated bool, prefix []literal, yield func([]literal) bool) bool {
	switch condition.kind() {
	case conditionTrue:
		if negated {
			return true
		}
		return yield(prefix)
	case conditionFalse:
		if !negated {
			return true
		}
		return yield(prefix)
	case conditionUnproved:
		clause := appendClause(prefix, literal{})
		return yield(clause)
	case conditionAtom:
		atom := condition.atom()
		item := literal{
			atom:    atom,
			negated: negated,
		}
		clause := appendClause(prefix, item)
		return yield(clause)
	case semanticConditionNot:
		children := condition.children()
		return visitProofClauses(children[0], !negated, prefix, yield)
	case semanticConditionAll, semanticConditionAny:
		children := condition.children()
		if (condition.kind() == semanticConditionAll) != negated {
			return visitProofConjunction(children, negated, prefix, yield)
		}
		for _, child := range children {
			if !visitProofClauses(child, negated, prefix, yield) {
				return false
			}
		}
		return true
	default:
		panic("accept: invalid condition kind")
	}
}

func appendClause(prefix []literal, item literal) []literal {
	result := make([]literal, len(prefix)+1)
	copy(result, prefix)
	result[len(prefix)] = item
	return result
}

func visitProofConjunction(children []proofCondition, negated bool, prefix []literal, yield func([]literal) bool) bool {
	if len(children) == 0 {
		return yield(prefix)
	}
	visit := func(clause []literal) bool {
		return visitProofConjunction(children[1:], negated, clause, yield)
	}
	return visitProofClauses(children[0], negated, prefix, visit)
}

type destinationLiterals struct {
	destination ValueID
	group       []literal
}

func clauseWitness(clause []literal, universe universe) truth {
	result := proved
	groups := make([]destinationLiterals, 0, len(clause))
	index := make(map[ValueID]int, len(clause))
	for _, item := range clause {
		if !item.atom.destination.present() {
			// An opaque proof leaf decides no destination. It leaves this
			// clause unknown unless another established destination disproves it.
			result = unknown
			continue
		}
		position, exists := index[item.atom.destination]
		if !exists {
			position = len(groups)
			index[item.atom.destination] = position
			groups = append(groups, destinationLiterals{
				destination: item.atom.destination,
			})
		}
		groups[position].group = append(groups[position].group, item)
	}
	for _, group := range groups {
		switch destinationWitness(group.group, universe.destinations[group.destination]) {
		case disproved:
			return disproved
		case unknown:
			result = unknown
		case proved:
		}
	}
	return result
}

// destinationWitness evaluates one conjunction of propositions about a single
// destination. Presence and resolved-value constraints are separate
// alternatives: a finite domain restricts resolved values but never asserts
// that a destination is resolved.
func destinationWitness(group []literal, fact semanticDestinationUniverse) truth {
	absent := fact.resolved != proved
	resolved := fact.resolved != disproved
	for _, item := range group {
		if item.atom.kind() == atomResolved {
			if item.negated {
				resolved = false
			} else {
				absent = false
			}
			continue
		}
		if !item.negated {
			absent = false
		}
	}
	if absent {
		return proved
	}
	if !resolved {
		return disproved
	}

	candidates, exact := resolvedCandidates(group, fact)
	if exact {
		var uncertain bool
		for _, candidate := range candidates {
			matched, known := matchesResolvedGroup(group, candidate)
			if !known {
				uncertain = true
				continue
			}
			if matched {
				return proved
			}
		}
		if uncertain {
			return unknown
		}
		return disproved
	}

	if patternContradicts(group) {
		return disproved
	}
	if hasProofUnknown(group) {
		return unknown
	}
	if !hasScalarLiteral(group) {
		// Resolved presence alone is a satisfiable open alternative.
		return proved
	}
	if hasPatternLiteral(group) {
		// General regexp intersection/complement over an open string universe
		// is deliberately outside the mandatory theorem vocabulary.
		return unknown
	}
	if authority := proofOrderedAuthority(group); authority != nil {
		return authority(group)
	}
	// An erased operand never establishes the complete destination domain.
	return unknown
}

// resolvedCandidates returns an exact finite candidate set for the resolved
// alternative. A known canonical domain is exhausted by its typed members. A
// positive equality or membership predicate is also an exhaustive candidate
// set even for an open destination.
func resolvedCandidates(group []literal, fact semanticDestinationUniverse) ([]any, bool) {
	if fact.domainKnown {
		return fact.members, true
	}
	for _, item := range group {
		predicate, ok := item.atom.predicate.(typedProofAtom)
		if !ok || predicate.test == nil {
			continue
		}
		positive := (!item.negated && (predicate.operator == atomEqual || predicate.operator == atomIn)) ||
			(item.negated && (predicate.operator == atomNotEqual || predicate.operator == atomNotIn))
		if positive {
			return predicate.operands, true
		}
	}
	return nil, false
}

func matchesResolvedGroup(group []literal, candidate any) (bool, bool) {
	for _, item := range group {
		if item.atom.kind() == atomResolved {
			continue
		}
		matched, known := testProofLiteral(item, candidate)
		if !known {
			return false, false
		}
		if !matched {
			return false, true
		}
	}
	return true, true
}

// testProofLiteral evaluates one frontend-authored predicate against one typed
// candidate. The captured predicate is compiler-owned typed equality, order or
// regexp semantics; it is not an application callback. A dynamically
// uncomparable interface operand stays unknown and cannot support impossibility.
//
//nolint:nonamedreturns // Defer recover converts dynamic uncomparable panic to unknown.
func testProofLiteral(item literal, candidate any) (matched, known bool) {
	defer func() {
		if recover() != nil {
			matched = false
			known = false
		}
	}()
	switch predicate := item.atom.predicate.(type) {
	case resolvedAtom:
		matched, known = true, true
	case typedProofAtom:
		if predicate.test == nil {
			return false, false
		}
		matched, known = predicate.test(candidate)
	case patternAtom:
		text, ok := candidate.(string)
		if !ok {
			return false, false
		}
		re, err := regexp.Compile(predicate.pattern)
		if err != nil {
			return false, false
		}
		matched, known = re.MatchString(text), true
	default:
		return false, false
	}
	if item.negated {
		matched = !matched
	}
	return matched, known
}

func hasProofUnknown(group []literal) bool {
	for _, item := range group {
		if item.atom.kind() == atomInvalid {
			return true
		}
	}
	return false
}

func hasScalarLiteral(group []literal) bool {
	for _, item := range group {
		if item.atom.kind() != atomResolved && item.atom.kind() != atomInvalid {
			return true
		}
	}
	return false
}

func hasPatternLiteral(group []literal) bool {
	for _, item := range group {
		if item.atom.kind() == atomMatches {
			return true
		}
	}
	return false
}

func patternContradicts(group []literal) bool {
	for i, left := range group {
		if left.atom.kind() != atomMatches {
			continue
		}
		for _, right := range group[i+1:] {
			if right.atom.kind() == atomMatches && left.negated != right.negated &&
				left.atom.pattern() == right.atom.pattern() {
				return true
			}
		}
	}
	return false
}

func proofOrderedAuthority(group []literal) orderedProofAuthority {
	var authority orderedProofAuthority
	for _, item := range group {
		if item.atom.kind() == atomResolved {
			continue
		}
		predicate, ok := item.atom.predicate.(typedProofAtom)
		if !ok {
			return nil
		}
		if predicate.ordered == nil {
			continue
		}
		if authority == nil {
			authority = predicate.ordered
		}
	}
	return authority
}

// permitsUnordered reports whether one literal accepts a resolved but unordered
// floating value (NaN). Direct inequality and non-membership hold for NaN;
// negated false scalar predicates hold for NaN as well.
func permitsUnordered(item literal) bool {
	switch item.atom.kind() {
	case atomNotEqual, atomNotIn:
		return !item.negated
	default:
		return item.negated
	}
}
