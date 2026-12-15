package cli

import (
	"regexp"
)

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
