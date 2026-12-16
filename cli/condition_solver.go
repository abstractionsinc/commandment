package cli

import (
	"cmp"
	"math"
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

// truth is the private three-valued proof result. It is intentionally not a
// public semantic enum.
type truth uint8

const (
	unknown truth = iota
	proved
	disproved
)

func (t truth) Not() truth {
	switch t {
	case proved:
		return disproved
	case disproved:
		return proved
	default:
		return unknown
	}
}

type proofConditionKind uint8

const (
	conditionInvalid proofConditionKind = iota
	conditionTrue
	conditionFalse
	conditionUnproved
	conditionAtom
	semanticConditionAll
	semanticConditionAny
	semanticConditionNot
)

type atomKind uint8

const (
	atomInvalid atomKind = iota
	atomResolved
	atomEqual
	atomNotEqual
	atomIn
	atomNotIn
	atomGreaterThan
	atomAtLeast
	atomLessThan
	atomAtMost
	atomMatches
)

// Atomic predicates have a shared accepted destination. Presence is a distinct
// proposition from every resolved-value predicate: a negated scalar predicate
// also holds on an absent destination, while a direct scalar predicate does
// not. The typed payload keeps the exact authoring operations rather than an
// erased dynamic-type guess.
type atom struct {
	destination ValueID
	predicate   atomPayload
}

type atomPayload interface {
	atomKind() atomKind
}

type (
	resolvedAtom struct{}
	// typedProofAtom carries the exact frontend-owned predicate captured while
	// the authoring type was still known. operands retain the authored typed
	// values; test evaluates them with that same relation. ordered is present
	// only for ordered authoring and supplies exact representable-order facts.
	typedProofAtom struct {
		operator atomKind
		operands []any
		test     func(any) (bool, bool)
		ordered  orderedProofAuthority
	}
)

type patternAtom struct {
	pattern string
}

func (resolvedAtom) atomKind() atomKind     { return atomResolved }
func (a typedProofAtom) atomKind() atomKind { return a.operator }
func (patternAtom) atomKind() atomKind      { return atomMatches }

func (a atom) kind() atomKind {
	if a.predicate == nil {
		return atomInvalid
	}
	return a.predicate.atomKind()
}

func (a atom) pattern() string {
	if p, ok := a.predicate.(patternAtom); ok {
		return p.pattern
	}
	return ""
}

func (a atom) clone() atom {
	if p, ok := a.predicate.(typedProofAtom); ok {
		p.operands = append([]any(nil), p.operands...)
		a.predicate = p
	}
	return a
}

// proofCondition is a private immutable theorem input, represented by the
// unique accepted node variant rather than a kind plus inactive children.
// Opaque application behavior has no typed proof form; it stays an explicit
// unknown leaf so ordinary Boolean structure can still decide a proposition.
type proofCondition struct {
	node proofConditionNode
}

type proofConditionNode interface {
	conditionKind() proofConditionKind
}

type (
	proofTrueNode    struct{}
	proofFalseNode   struct{}
	proofUnknownNode struct{}
	proofAtomNode    struct{ atom atom }
	proofAllNode     struct{ children []proofCondition }
	proofAnyNode     struct{ children []proofCondition }
	proofNotNode     struct{ child proofCondition }
)

func (proofTrueNode) conditionKind() proofConditionKind    { return conditionTrue }
func (proofFalseNode) conditionKind() proofConditionKind   { return conditionFalse }
func (proofUnknownNode) conditionKind() proofConditionKind { return conditionUnproved }
func (proofAtomNode) conditionKind() proofConditionKind    { return conditionAtom }
func (proofAllNode) conditionKind() proofConditionKind     { return semanticConditionAll }
func (proofAnyNode) conditionKind() proofConditionKind     { return semanticConditionAny }
func (proofNotNode) conditionKind() proofConditionKind     { return semanticConditionNot }

func (c proofCondition) kind() proofConditionKind {
	if c.node == nil {
		return conditionInvalid
	}
	return c.node.conditionKind()
}

func (c proofCondition) atom() atom {
	if node, ok := c.node.(proofAtomNode); ok {
		return node.atom
	}
	return atom{}
}

func (c proofCondition) children() []proofCondition {
	switch node := c.node.(type) {
	case proofAllNode:
		return node.children
	case proofAnyNode:
		return node.children
	case proofNotNode:
		return []proofCondition{node.child}
	default:
		return nil
	}
}

//nolint:gochecknoglobals // Immutable unconditional proof condition.
var trueProofCondition = proofCondition{
	node: proofTrueNode{},
}

//nolint:gochecknoglobals // Immutable opaque proof leaf.
var unknownProofCondition = proofCondition{
	node: proofUnknownNode{},
}

func resolved(destination ValueID) proofCondition {
	mustProofDestination(destination)
	result := proofCondition{
		node: proofAtomNode{
			atom: atom{
				destination: destination,
				predicate:   resolvedAtom{},
			},
		},
	}
	return result
}

// typedPredicate builds one exact frontend predicate proposition. A nil test is
// an opaque leaf: the theorem keeps it unknown instead of inventing a concrete
// dynamic operand type. Operators retain their authored arity.
func typedPredicate(destination ValueID, kind atomKind, operands []any, test func(any) (bool, bool), ordered orderedProofAuthority) proofCondition {
	mustProofDestination(destination)
	if test == nil {
		return unknownProofCondition
	}
	switch kind {
	case atomEqual, atomNotEqual, atomGreaterThan, atomAtLeast, atomLessThan, atomAtMost:
		if len(operands) != 1 {
			panic("accept: scalar proposition requires one operand")
		}
	case atomIn, atomNotIn:
	default:
		panic("accept: invalid typed proof operator")
	}
	result := proofCondition{
		node: proofAtomNode{
			atom: atom{
				destination: destination,
				predicate: typedProofAtom{
					operator: kind,
					operands: append([]any(nil), operands...),
					test:     test,
					ordered:  ordered,
				},
			},
		},
	}
	return result
}

func matches(destination ValueID, pattern string) (proofCondition, bool) {
	mustProofDestination(destination)
	if _, err := regexp.Compile(pattern); err != nil {
		return proofCondition{}, false
	}
	predicate := atom{
		destination: destination,
		predicate: patternAtom{
			pattern: pattern,
		},
	}
	result := proofCondition{
		node: proofAtomNode{
			atom: predicate,
		},
	}
	return result, true
}

func all(first proofCondition, rest ...proofCondition) proofCondition {
	children := make([]proofCondition, 0, 1+len(rest))
	clonedFirst := cloneCondition(first)
	children = append(children, clonedFirst)
	for _, child := range rest {
		clonedChild := cloneCondition(child)
		children = append(children, clonedChild)
	}
	result := proofCondition{
		node: proofAllNode{
			children: children,
		},
	}
	return result
}

func anyCondition(first proofCondition, rest ...proofCondition) proofCondition {
	children := make([]proofCondition, 0, 1+len(rest))
	clonedFirst := cloneCondition(first)
	children = append(children, clonedFirst)
	for _, child := range rest {
		clonedChild := cloneCondition(child)
		children = append(children, clonedChild)
	}
	result := proofCondition{
		node: proofAnyNode{
			children: children,
		},
	}
	return result
}

func not(condition proofCondition) proofCondition {
	clonedCondition := cloneCondition(condition)
	result := proofCondition{
		node: proofNotNode{
			child: clonedCondition,
		},
	}
	return result
}

func cloneCondition(condition proofCondition) proofCondition {
	switch node := condition.node.(type) {
	case proofAtomNode:
		clonedAtom := node.atom.clone()
		result := proofCondition{
			node: proofAtomNode{
				atom: clonedAtom,
			},
		}
		return result
	case proofAllNode:
		children := make([]proofCondition, len(node.children))
		for i, child := range node.children {
			children[i] = cloneCondition(child)
		}
		result := proofCondition{
			node: proofAllNode{
				children: children,
			},
		}
		return result
	case proofAnyNode:
		children := make([]proofCondition, len(node.children))
		for i, child := range node.children {
			children[i] = cloneCondition(child)
		}
		result := proofCondition{
			node: proofAnyNode{
				children: children,
			},
		}
		return result
	case proofNotNode:
		clonedChild := cloneCondition(node.child)
		result := proofCondition{
			node: proofNotNode{
				child: clonedChild,
			},
		}
		return result
	default:
		return condition
	}
}

func mustProofDestination(destination ValueID) {
	if !destination.present() {
		panic("accept: invalid destination identity")
	}
}

// orderedTopologyValue is the exact mathematical family of one authoring type
// that was constrained to cmp.Ordered. It is derived while T is still typed;
// no reflection, nominal name, memory layout, formatter or application behavior
// participates.
type orderedTopologyValue struct {
	stringOrder     bool
	signed          bool
	width, fraction int
}

const (
	ieeeFloat32Width        = 32
	ieeeFloat32FractionBits = 23
	ieeeFloat32ExactShift   = 24
	ieeeFloat32ExponentBias = 127
	ieeeFloat64Width        = 64
	ieeeFloat64FractionBits = 52
	ieeeFloat64ExponentBias = 1023
	orderedSignCount        = 2
)

func orderedTopology[T cmp.Ordered]() orderedTopologyValue {
	zero, one, two := T(rune(0)), T(rune(1)), T(rune(orderedSignCount))
	if one+one != two {
		topology := orderedTopologyValue{
			stringOrder: true,
		}
		return topology
	}
	negative := rune(-1)
	signed := T(negative) < zero
	v := one
	for bits := 1; bits <= ieeeFloat64Width; bits++ {
		next := v + v
		if next <= v {
			if signed {
				bits++
			}
			topology := orderedTopologyValue{
				signed: signed,
				width:  bits,
			}
			return topology
		}
		v = next
	}
	exact := rune(1 << ieeeFloat32ExactShift)
	if T(exact) == T(exact+1) {
		topology := orderedTopologyValue{
			signed:   true,
			width:    ieeeFloat32Width,
			fraction: ieeeFloat32FractionBits,
		}
		return topology
	}
	topology := orderedTopologyValue{
		signed:   true,
		width:    ieeeFloat64Width,
		fraction: ieeeFloat64FractionBits,
	}
	return topology
}

// orderedMagnitude reconstructs a discrete magnitude from exact typed powers of
// two. unit is a nonzero signed unit, and every candidate sum belongs to the
// numeric type. A signed integer's minimum is terminal: adding a lower negative
// power after selecting it would wrap.
func orderedMagnitude[T cmp.Ordered](v, unit T, bits int, negative bool) uint64 {
	var powers [64]T
	powers[0] = unit
	for i := 1; i < bits; i++ {
		powers[i] = powers[i-1] + powers[i-1]
	}
	var sum T
	var magnitude uint64
	for i := bits - 1; i >= 0; i-- {
		if sum == v {
			break
		}
		candidate := sum + powers[i]
		if (!negative && candidate <= v) || (negative && candidate >= v) {
			sum = candidate
			magnitude |= uint64(1) << i
		}
	}
	return magnitude
}

// discreteRank maps a typed non-NaN numeric value to an exact monotone rank.
// Signed integer ranks begin at the type minimum, unsigned ranks at zero, and
// floating ranks run from negative infinity to positive infinity with both
// zeros collapsed into one predicate-equal rank.
func discreteRank[T cmp.Ordered](d orderedTopologyValue, v T) (uint64, bool) {
	if d.stringOrder || v != v { //nolint:gocritic // NaN self-inequality check for generic cmp.Ordered.
		return 0, false
	}
	zero := T(rune(0))
	negative := v < zero
	sign := rune(1)
	if negative {
		sign = -1
	}
	unit := T(sign)
	if d.fraction == 0 {
		bits := d.width
		if d.signed && !negative {
			bits--
		}
		magnitude := orderedMagnitude(v, unit, bits, negative)
		if !d.signed {
			return magnitude, true
		}
		center := uint64(1) << (d.width - 1)
		if negative {
			rank := center - magnitude
			return rank, true
		}
		rank := center + magnitude
		return rank, true
	}
	f := d.fraction
	bias := ieeeFloat32ExponentBias
	if f == ieeeFloat64FractionBits {
		bias = ieeeFloat64ExponentBias
	}
	infinity := uint64(orderedSignCount*bias+1) << f
	if v == zero {
		return infinity, true
	}
	if v+v == v {
		if negative {
			return 0, true
		}
		rank := orderedSignCount * infinity
		return rank, true
	}
	le := func(a, b T) bool {
		if negative {
			return a >= b
		}
		return a <= b
	}
	scaled := v
	var exponent int
	for !le(unit, scaled) {
		scaled += scaled
		exponent--
	}
	if exponent == 0 {
		power := unit
		for next := power + power; le(next, v); next = power + power {
			power = next
			exponent++
		}
	}
	observedExponent := max(exponent, 0)
	for observedExponent < f {
		scaled += scaled
		observedExponent++
	}
	for e := f; e < observedExponent; e++ {
		unit += unit
	}
	mantissa := orderedMagnitude(scaled, unit, f+1, negative)
	var positive uint64
	if exponent < 1-bias {
		positive = mantissa >> uint(1-bias-exponent)
	} else {
		positive = uint64(exponent+bias)<<f | (mantissa - uint64(1)<<f)
	}
	if negative {
		rank := infinity - positive
		return rank, true
	}
	rank := infinity + positive
	return rank, true
}

// orderedProofAuthority is captured at authoring, while T is still known. It
// answers the satisfiability of one conjunction of typed literals for a single
// destination. It never looks up a dynamic operand type or runs application
// callbacks.
type orderedProofAuthority func([]literal) truth

func orderedProofWitness[T cmp.Ordered](group []literal) truth {
	d := orderedTopology[T]()
	if d.stringOrder {
		return orderedStringWitness[T](group)
	}
	return orderedNumericWitness[T](group, d)
}

func orderedProofOperator(l literal) atomKind {
	kind := l.atom.kind()
	if !l.negated {
		return kind
	}
	switch kind {
	case atomGreaterThan:
		return atomAtMost
	case atomAtLeast:
		return atomLessThan
	case atomLessThan:
		return atomAtLeast
	case atomAtMost:
		return atomGreaterThan
	case atomEqual:
		return atomNotEqual
	case atomNotEqual:
		return atomEqual
	case atomIn:
		return atomNotIn
	case atomNotIn:
		return atomIn
	default:
		return kind
	}
}

func orderedNumericWitness[T cmp.Ordered](group []literal, d orderedTopologyValue) truth {
	high := uint64(math.MaxUint64) >> (ieeeFloat64Width - d.width)
	unordered := d.fraction != 0
	if unordered {
		bias := ieeeFloat32ExponentBias
		if d.fraction == ieeeFloat64FractionBits {
			bias = ieeeFloat64ExponentBias
		}
		high = orderedSignCount * (uint64(orderedSignCount*bias+1) << d.fraction)
	}
	var low uint64
	excluded := make(map[uint64]struct{})
	interval := true
	var uncertain bool
	for _, l := range group {
		if l.atom.kind() == atomResolved {
			continue
		}
		unordered = unordered && permitsUnordered(l)
		p, ok := l.atom.predicate.(typedProofAtom)
		if !ok {
			uncertain = true
			continue
		}
		kind := orderedProofOperator(l)
		for _, operand := range p.operands {
			typed, ok := operand.(T)
			if !ok {
				return unknown
			}
			rank, ordered := discreteRank(d, typed)
			if !ordered {
				// Direct ordered comparisons with NaN are false; their negations
				// impose no restriction. Equality with NaN is always false.
				if kind == atomNotEqual || kind == atomNotIn {
					continue
				}
				if l.negated && (l.atom.kind() == atomGreaterThan || l.atom.kind() == atomAtLeast || l.atom.kind() == atomLessThan || l.atom.kind() == atomAtMost) {
					continue
				}
				interval = false
				continue
			}
			switch kind {
			case atomGreaterThan:
				if rank == math.MaxUint64 {
					interval = false
				} else {
					low = max(low, rank+1)
				}
			case atomAtLeast:
				low = max(low, rank)
			case atomLessThan:
				if rank == 0 {
					interval = false
				} else {
					high = min(high, rank-1)
				}
			case atomAtMost:
				high = min(high, rank)
			case atomNotEqual, atomNotIn:
				excluded[rank] = struct{}{}
			default:
				return unknown // Positive sets use the exact finite witness lane.
			}
		}
	}
	if unordered {
		if uncertain {
			return unknown
		}
		return proved
	}
	if !interval || low > high {
		return disproved
	}
	// Cardinality comparison without overflow, including the full uint64 domain.
	if high-low >= uint64(len(excluded)) {
		if uncertain {
			return unknown
		}
		return proved
	}
	for r := low; ; r++ {
		if _, skip := excluded[r]; !skip {
			if uncertain {
				return unknown
			}
			return proved
		}
		if r == high {
			break
		}
	}
	return disproved
}

func orderedStringWitness[T cmp.Ordered](group []literal) truth {
	var low T // The known minimum of the string order is the empty string.
	var upper T
	upperPresent, upperInclusive := false, false
	excluded := make(map[T]struct{})
	var uncertain bool
	for _, l := range group {
		if l.atom.kind() == atomResolved {
			continue
		}
		p, ok := l.atom.predicate.(typedProofAtom)
		if !ok {
			uncertain = true
			continue
		}
		for _, operand := range p.operands {
			v, ok := operand.(T)
			if !ok {
				return unknown
			}
			switch orderedProofOperator(l) {
			case atomGreaterThan:
				low = max(low, v+T(rune(0)))
			case atomAtLeast:
				low = max(low, v)
			case atomLessThan, atomAtMost:
				inclusive := orderedProofOperator(l) == atomAtMost
				if !upperPresent || v < upper || (v == upper && !inclusive) {
					upper, upperInclusive, upperPresent = v, inclusive, true
				}
			case atomNotEqual, atomNotIn:
				excluded[v] = struct{}{}
			default:
				return unknown
			}
		}
	}
	for i := 0; i <= len(excluded); i++ {
		if upperPresent && (low > upper || (low == upper && !upperInclusive)) {
			return disproved
		}
		if _, skip := excluded[low]; !skip {
			if uncertain {
				return unknown
			}
			return proved
		}
		low += T(rune(0))
	}
	panic("finite exclusions cannot cover an infinite successor run")
}

// builtinProofAuthority selects the exact witness operation for a built-in
// authoring type. Opaque and arbitrary comparable types remain unknown rather
// than inheriting a universe from an operand's dynamic type.
func builtinProofAuthority[T any]() orderedProofAuthority {
	switch any((*T)(nil)).(type) {
	case *bool:
		return booleanProofWitness
	case *int:
		return orderedProofWitness[int]
	case *int8:
		return orderedProofWitness[int8]
	case *int16:
		return orderedProofWitness[int16]
	case *int32:
		return orderedProofWitness[int32]
	case *int64:
		return orderedProofWitness[int64]
	case *uint:
		return orderedProofWitness[uint]
	case *uint8:
		return orderedProofWitness[uint8]
	case *uint16:
		return orderedProofWitness[uint16]
	case *uint32:
		return orderedProofWitness[uint32]
	case *uint64:
		return orderedProofWitness[uint64]
	case *uintptr:
		return orderedProofWitness[uintptr]
	case *float32:
		return orderedProofWitness[float32]
	case *float64:
		return orderedProofWitness[float64]
	case *string:
		return orderedProofWitness[string]
	default:
		return nil
	}
}

func booleanProofWitness(group []literal) truth {
	var uncertain bool
	for _, v := range []bool{false, true} {
		matched := true
		for _, l := range group {
			answer, known := testProofLiteral(l, v)
			if !known {
				uncertain = true
				matched = false
				break
			}
			if !answer {
				matched = false
				break
			}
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

// phaseProofFacts is the explicit, invariant-relative context available to a
// default-relationship theorem. It contains only established declaration facts;
// it never materializes a universal activation predicate or executes a
// producer.
type phaseProofFacts struct {
	commands          map[CommandID]commandRecord
	destinations      []destinationRecord
	providers         []providerRecord
	flags             []flagRecord
	argumentTerms     []argumentTermRecord
	conditionPolicies []conditionPolicyRecord
	profiles          map[GrammarProfileID]grammarProfileRecord
	profilesByCommand map[CommandID][]grammarProfileRecord
	activation        map[CommandID][]GrammarProfileID
}

func phaseProofFactsFromCandidate(candidate *declarationCandidate, commands map[CommandID]commandRecord) phaseProofFacts {
	input := candidate.input
	activation := candidate.commandActivationProfiles(commands)
	facts := phaseProofFacts{
		commands:          commands,
		destinations:      input.Destinations,
		providers:         input.Providers,
		flags:             input.Flags,
		argumentTerms:     input.ArgumentTerms,
		conditionPolicies: input.ConditionPolicies,
		activation:        activation,
	}
	facts.indexProfiles(input.GrammarProfiles)
	return facts
}

func phaseProofFactsFromRecords(records staticRecords, grammar grammarView) phaseProofFacts {
	commands := make(map[CommandID]commandRecord, len(records.commands))
	var entries []commandEntryGrammar
	for _, command := range records.commands {
		commands[command.meta.id] = command
		commandEntries := grammar.CommandEntries(command.meta.id)
		entries = append(entries, commandEntries...)
	}
	activation := commandActivationProfiles(commands, entries, records.commandEntries)
	facts := phaseProofFacts{
		commands:          commands,
		destinations:      records.destinations,
		providers:         records.providers,
		flags:             records.flags,
		argumentTerms:     records.argumentTerms,
		conditionPolicies: records.conditionPolicies,
		activation:        activation,
	}
	facts.indexProfiles(records.grammarProfiles)
	return facts
}

func (f *phaseProofFacts) indexProfiles(profiles []grammarProfileRecord) {
	f.profiles = make(map[GrammarProfileID]grammarProfileRecord, len(profiles))
	f.profilesByCommand = make(map[CommandID][]grammarProfileRecord)
	for _, profile := range profiles {
		f.profiles[profile.meta.id] = profile
		f.profilesByCommand[profile.command] = append(f.profilesByCommand[profile.command], profile)
	}
}

// defaultContext constructs the theorem for one default relationship at
// its parent selection point. Ancestor profile activation is a stable,
// resolution-once fact. An ordinary earlier availability gate is included only
// when every destination it observes is provably unchanged at this frontier.
func (f *phaseProofFacts) defaultContext(parent CommandID) proofCondition {
	theorem := trueProofCondition
	for _, id := range f.activation[parent] {
		profile, ok := f.profiles[id]
		if !ok {
			continue
		}
		gate, ok := grammarProfileCondition(profile, f.profilesByCommand[profile.command])
		if ok {
			theorem = all(theorem, gate)
		}
	}
	active := make(map[GrammarProfileID]struct{}, len(f.activation[parent]))
	for _, id := range f.activation[parent] {
		active[id] = struct{}{}
	}
	for _, policy := range f.conditionPolicies {
		if policy.effect != ConditionEffectAvailability {
			continue
		}
		if policy.target.Kind() != conditionTargetCommand {
			continue
		}
		target := policy.target.Command()
		if !commandSameOrAncestor(f.commands, target, parent) {
			continue
		}
		if policy.profile.present() {
			if _, ok := active[policy.profile]; !ok {
				continue
			}
		}
		if !f.stableGate(policy.condition) {
			continue
		}
		gate, ok := semanticLowerCondition(policy.condition)
		if ok {
			theorem = all(theorem, gate)
		}
	}
	return theorem
}

// stableGate proves that every observed destination is still exactly
// as it was at the earlier parent-selection frontier. The proof is conservative:
// only a scalar destination whose complete declared producer population is a
// non-profile static default, and which has no later flag, positional or
// provider route, is admitted as a timeless antecedent.
func (f *phaseProofFacts) stableGate(condition condition) bool {
	if len(f.providers) != 0 {
		return false
	}
	for _, dependency := range condition.Dependencies() {
		record, ok := phaseDestination(f.destinations, dependency)
		if !ok {
			return false
		}
		definition, ok := record.Definition()
		if !ok {
			return false
		}
		if definition.Kind() != destinationKindScalar {
			return false
		}
		if destinationHasDeferredDomain(definition) {
			return false
		}
		producers := record.producers
		if len(producers) == 0 {
			return false
		}
		for _, producer := range producers {
			if producer.kind != declaredProducerKindDefault || producer.profile.present() {
				return false
			}
		}
		for _, flag := range f.flags {
			if flag.destination == dependency {
				return false
			}
		}
		for _, term := range f.argumentTerms {
			if id, present := term.Destination(); present && id == dependency {
				return false
			}
		}
	}
	return true
}

func phaseDestination(records []destinationRecord, id ValueID) (destinationRecord, bool) {
	for _, record := range records {
		if record.meta.id == id {
			return record, true
		}
	}
	return destinationRecord{}, false
}

// validateProofInvariants consumes the mandatory three-valued proof kernel only
// after ordinary referential/structural validation has established that every
// theorem input is a valid Draft-local semantic relationship. Consequence
// remains invariant-owned: today default overlap is the rejection-capable
// static/provider invariant that consumes proof satisfaction directly.
func (c *declarationCandidate) validateProofInvariants() []rejection {
	input := c.input
	commands := make(map[CommandID]commandRecord, len(input.Commands))
	for _, command := range input.Commands {
		commands[command.meta.id] = command
	}
	facts := phaseProofFactsFromCandidate(c, commands)
	universe := proofUniverseFromSlices(input.DomainEntries, input.ValueDomains)

	defaultsByParent := make(map[CommandID][]defaultRecord)
	for _, record := range input.Defaults {
		defaultsByParent[record.parent] = append(defaultsByParent[record.parent], record)
	}
	var rejections []rejection
	for _, defaults := range defaultsByParent {
		for index, current := range defaults {
			for _, prior := range defaults[:index] {
				if current.meta.profile.present() && prior.meta.profile.present() && current.meta.profile != prior.meta.profile {
					// Profile branches are structurally mutually exclusive.
					continue
				}
				left, leftOK := facts.defaultCondition(prior)
				right, rightOK := facts.defaultCondition(current)
				if !leftOK {
					// Unsupported theorem input is Unknown, never invalidity.
					continue
				}
				if !rightOK {
					continue
				}
				theorem := all(left, right)
				context := facts.defaultContext(current.parent)
				theorem = all(theorem, context)
				if satisfiable(theorem, universe) != proved {
					continue
				}
				rejected := rejection{
					Kind:    rejectionProvedInvariantViolation,
					Order:   uint64(current.meta.position),
					Subject: uint64(current.meta.id),
					Related: uint64(prior.meta.id),
				}
				rejections = append(rejections, rejected)
			}
		}
	}
	return rejections
}

func (f *phaseProofFacts) defaultCondition(record defaultRecord) (proofCondition, bool) {
	theorem := trueProofCondition
	var hasClause bool
	if profileID := record.meta.profile; profileID.present() {
		profile, ok := f.profiles[profileID]
		if !ok {
			return proofCondition{}, false
		}
		condition, ok := grammarProfileCondition(profile, f.profilesByCommand[profile.command])
		if !ok {
			return proofCondition{}, false
		}
		theorem = condition
		hasClause = true
	}
	if condition, conditional := record.Condition(); conditional {
		lowered, ok := semanticLowerCondition(condition)
		if !ok {
			return proofCondition{}, false
		}
		if hasClause {
			theorem = all(theorem, lowered)
		} else {
			theorem = lowered
		}
	}
	return theorem, true
}

func grammarProfileCondition(profile grammarProfileRecord, siblings []grammarProfileRecord) (proofCondition, bool) {
	selector, ok := profile.Selector()
	if !ok {
		return proofCondition{}, false
	}
	if !profile.defaultCase {
		value, ok := profile.Value()
		if !ok {
			return proofCondition{}, false
		}
		evaluate := func(observed any) (bool, bool) {
			return profile.ValuesEqual(observed, value), true
		}
		return typedPredicate(selector, atomEqual, []any{value}, evaluate, nil), true
	}
	values := make([]any, 0, len(siblings))
	for _, sibling := range siblings {
		if sibling.meta.id == profile.meta.id || sibling.defaultCase {
			continue
		}
		value, ok := sibling.Value()
		if !ok {
			return proofCondition{}, false
		}
		values = append(values, value)
	}
	evaluate := func(observed any) (bool, bool) {
		for _, value := range values {
			if profile.ValuesEqual(observed, value) {
				return false, true
			}
		}
		return true, true
	}
	ready := resolved(selector)
	predicate := typedPredicate(selector, atomNotIn, values, evaluate, nil)
	return all(ready, predicate), true
}

// semanticLowerCondition preserves the exact typed predicate operations
// captured at authoring. Opaque or unsupported leaves become explicit unknown
// nodes, so ordinary Boolean structure can still decide a proposition.
func semanticLowerCondition(c condition) (proofCondition, bool) {
	if !c.Valid() {
		return proofCondition{}, false
	}
	return lowerAdmittedCondition(c)
}

func lowerAdmittedCondition(c condition) (proofCondition, bool) {
	switch c.Kind() {
	case conditionKindResolved:
		destination := c.Destination()
		theorem := resolved(destination)
		return theorem, true
	case conditionKindAll, conditionKindAny:
		children := c.Children()
		parts := make([]proofCondition, 0, len(children))
		for _, child := range children {
			value, ok := lowerAdmittedCondition(child)
			if !ok {
				return proofCondition{}, false
			}
			parts = append(parts, value)
		}
		if c.Kind() == conditionKindAll {
			theorem := all(parts[0], parts[1:]...)
			return theorem, true
		}
		theorem := anyCondition(parts[0], parts[1:]...)
		return theorem, true
	case conditionKindNot:
		children := c.Children()
		child, ok := lowerAdmittedCondition(children[0])
		if !ok {
			return proofCondition{}, false
		}
		theorem := not(child)
		return theorem, true
	case conditionKindMatches:
		if !c.canEvaluateAdmitted() {
			return unknownProofCondition, true
		}
		// The compiled Go regexp relation is a frontend-owned string predicate.
		destination := c.Destination()
		pattern := c.Pattern()
		return matches(destination, pattern)
	case conditionKindUnknown:
		return unknownProofCondition, true
	case conditionKindEqual,
		conditionKindNotEqual,
		conditionKindIn,
		conditionKindNotIn,
		conditionKindGreaterThan,
		conditionKindAtLeast,
		conditionKindLessThan,
		conditionKindAtMost:
	}
	semanticKind := c.Kind()
	kind, ok := semanticKind.proofAtom()
	if !ok {
		return unknownProofCondition, true
	}
	if !c.canEvaluateAdmitted() {
		return unknownProofCondition, true
	}
	var authority orderedProofAuthority
	switch value := c.value.(type) {
	case comparisonConditionValue:
		authority = value.ordered
	case membershipConditionValue:
		authority = value.ordered
	}
	destination := c.Destination()
	operands := c.Operands()
	predicate := c.resolvedPredicate()
	adapted := func(observed any) (bool, bool) {
		return predicate(observed), true
	}
	theorem := typedPredicate(destination, kind, operands, adapted, authority)
	return theorem, true
}

func (k semanticConditionKind) proofAtom() (atomKind, bool) {
	switch k {
	case conditionKindEqual:
		return atomEqual, true
	case conditionKindNotEqual:
		return atomNotEqual, true
	case conditionKindIn:
		return atomIn, true
	case conditionKindNotIn:
		return atomNotIn, true
	case conditionKindGreaterThan:
		return atomGreaterThan, true
	case conditionKindAtLeast:
		return atomAtLeast, true
	case conditionKindLessThan:
		return atomLessThan, true
	case conditionKindAtMost:
		return atomAtMost, true
	default:
		return 0, false
	}
}

func proofUniverseFromSlices(domainEntries []domainEntryRecord, valueDomains []valueDomainRecord) universe {
	entries := make(map[ValueDomainEntryID]domainEntryRecord, len(domainEntries))
	for _, entry := range domainEntries {
		entries[entry.meta.id] = entry
	}
	type domainState struct {
		seen  bool
		known bool
		items []any
	}
	byDestination := make(map[ValueID]domainState)
	for _, domain := range valueDomains {
		if _, dynamic := domain.DynamicDefinition(); dynamic {
			continue
		}
		declared := domain.entries()
		values := make([]any, 0, len(declared))
		known := true
		for _, entryID := range declared {
			entry, ok := entries[entryID]
			if !ok {
				known = false
				break
			}
			if entry.Kind() == domainEntryKindAlias {
				entry, ok = entries[entry.Canonical()]
				if !ok {
					known = false
					break
				}
			}
			value, ok := entry.Value()
			if !ok {
				known = false
				break
			}
			values = append(values, value)
		}
		for _, use := range domain.uses {
			if use.kind != ValueDomainUseDestination {
				continue
			}
			state := byDestination[use.destination]
			if state.seen {
				// Multiple direct domains do not become theorem input by guessed
				// intersection semantics.
				state.known = false
				state.items = nil
				byDestination[use.destination] = state
				continue
			}
			state.seen = true
			state.known = known
			if known {
				state.items = append([]any(nil), values...)
			}
			byDestination[use.destination] = state
		}
	}
	facts := make([]destinationUniverse, 0, len(byDestination))
	for destination, state := range byDestination {
		if !state.known {
			continue
		}
		fact := destinationUniverse{
			Destination: destination,
			Resolved:    unknown,
			DomainKnown: true,
			Domain:      state.items,
		}
		facts = append(facts, fact)
	}
	return prepareProofUniverse(facts)
}
