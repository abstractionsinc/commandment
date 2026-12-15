package cli

import (
	"cmp"
	"math"
)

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
