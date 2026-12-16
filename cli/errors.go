package cli

import "fmt"

// errorBranchCursor owns one lazy child sequence. A large aggregate must not
// consume the traversal allowance merely by exposing its immediate children.
type errorBranchCursor struct {
	children []error
	next     int
	parent   int
}

func (c *errorBranchCursor) take() error {
	for c.next < len(c.children) {
		err := c.children[c.next]
		c.next++
		if err != nil {
			return err
		}
	}
	return nil
}

type errorVisit uint8

const (
	errorVisitDescend errorVisit = iota
	errorVisitSkip
	errorVisitStop
)

type errorTraversalPurpose uint8

const (
	errorTraversalProof errorTraversalPurpose = iota
	errorTraversalDiscovery
)

// walkErrorBranches visits occurrences in bounded canonical bursts, with a
// FIFO of lazy sibling and descent continuations. A finite short canonical
// prefix is explored before its wide siblings; a long/cyclic branch yields
// to other branches. Each occurrence is visited at most once. The caller
// owns interpretation, deduplication and any canonical result ordering.
// The returned bool reports omitted traversal work, not a policy frontier.
func walkErrorBranches(root error, maximum int, purpose errorTraversalPurpose, visit func(error, int) errorVisit) bool {
	if root == nil {
		return false
	}
	const branchQuantum = 64
	first := errorBranchCursor{
		children: []error{root},
	}
	pending := []errorBranchCursor{first}
	var count int
	for head := 0; head < len(pending); head++ {
		cursor := pending[head]
		pending[head] = errorBranchCursor{}
		for range branchQuantum {
			current := cursor.take()
			if current == nil {
				break
			}
			if count == maximum {
				return true
			}
			if cursor.next < len(cursor.children) {
				pending = append(pending, cursor)
			}
			count++
			decision := visit(current, cursor.parent)
			if decision == errorVisitStop {
				return false
			}
			if count == maximum && purpose == errorTraversalProof {
				return false
			}
			cursor = errorBranchCursor{
				parent: count,
			}
			if decision == errorVisitDescend {
				if many, ok := current.(interface{ Unwrap() []error }); ok {
					cursor.children = many.Unwrap()
				} else if one, ok := current.(interface{ Unwrap() error }); ok {
					cursor.children = []error{one.Unwrap()}
				}
			}
		}
		if cursor.next < len(cursor.children) {
			pending = append(pending, cursor)
		}
	}
	return false
}

// WithExitCode wraps a non-nil error with an explicit application exit status while
// preserving the original error for errors.Is and errors.As. A nil error remains nil.
// Application errors do not opt into exit policy through their own method sets.
func WithExitCode(err error, code int) error {
	if err == nil {
		return nil
	}
	failure := &exitCodeError{
		err:  err,
		code: code,
	}
	return failure
}

// ExitCode selects the process status represented by err. Nil maps to 0; terminal
// Abort policy or application policy attached by WithExitCode supplies its code;
// otherwise a returned failure maps to 1. The host retains authority over
// whether to exit the process. Policy eligibility is limited to the first 65,536
// non-nil error occurrences enrolled breadth first, in aggregate child order.
// Repeated occurrences count; terminal Abort and integration boundaries are not
// expanded. Among eligible policies, Abort precedes application policy, and
// canonical aggregate order breaks ties. The returned error is not modified.
// Once eligibility is sealed, policy selection uses retained occurrence
// relationships and does not invoke further application-owned methods.
// This limit does not bound Unwrap execution needed to establish eligibility.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	if code, ok := findExitCode(err); ok {
		return code
	}
	return genericFailureExitCode
}

type abortError struct {
	code int
}

// Error reports the terminal abort outcome.
func (e abortError) Error() string {
	return abortErrorText(e)
}

const genericFailureExitCode = 1

type exitCodeError struct {
	err  error
	code int
}

// integrationFailureError is a private cause-preserving presentation and exit-policy boundary.
// Structured Commandment identity belongs to Diagnostics; this carrier exists only to keep the
// original integration cause reachable without publishing a duplicate machine identity.
type integrationFailureError struct {
	message string
	err     error
}

func (e *integrationFailureError) Error() string {
	if e == nil {
		return "commandment integration failed"
	}
	return e.message
}

func (e *integrationFailureError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

// Error delegates presentation to the wrapped application error.
func (e *exitCodeError) Error() string {
	if e == nil || e.err == nil {
		return ""
	}
	return e.err.Error()
}

// Unwrap returns the application error whose cause identity is preserved.
func (e *exitCodeError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

// exitNode is one admitted error occurrence. Only the breadth-first enrollment
// head appends children; each parent owns a fixed contiguous child range.
type exitNode struct {
	err      error
	parent   int
	first    int
	count    int
	expanded bool
}

// maximumExitPolicyOccurrences bounds policy discovery across application-owned error graphs.
// Its eligibility effect is a product-semantic decision, not a tuning constant.
const maximumExitPolicyOccurrences = 1 << 16

type exitTraversal struct {
	nodes  []exitNode
	max    int
	head   int
	cursor int
}

func newExitTraversal(err error) *exitTraversal {
	traversal := &exitTraversal{
		nodes: []exitNode{{
			err:    err,
			parent: -1,
		}},
		max: maximumExitPolicyOccurrences,
	}
	return traversal
}

// expand is owned by the enrollment head. It admits direct children in
// aggregate child order until the occurrence capacity is full.
func (t *exitTraversal) expand(index int) {
	if index < 0 || index >= len(t.nodes) {
		return
	}
	node := &t.nodes[index]
	if node.expanded {
		return
	}
	node.expanded = true
	node.first = len(t.nodes)
	switch node.err.(type) { //nolint:errorlint // Only the current node controls descent and barriers.
	case abortError, *integrationFailureError, *signalSourceFailureError, *signalDispatchActionFailureError, *signalPolicyMatchFailureError:
		node.count = 0
		return
	}
	if len(t.nodes) >= t.max {
		node.count = 0
		return
	}
	if many, ok := node.err.(interface{ Unwrap() []error }); ok {
		for _, child := range many.Unwrap() {
			if len(t.nodes) >= t.max {
				break
			}
			if child != nil {
				t.nodes = append(t.nodes, exitNode{
					err:    child,
					parent: index,
				})
			}
		}
	} else if one, ok := node.err.(interface{ Unwrap() error }); ok {
		if child := one.Unwrap(); child != nil && len(t.nodes) < t.max {
			t.nodes = append(t.nodes, exitNode{
				err:    child,
				parent: index,
			})
		}
	}
	node = &t.nodes[index]
	node.count = len(t.nodes) - node.first
}

// advance returns the next canonical preorder node after a fully visited node.
func (t *exitTraversal) advance(index int) int {
	for index >= 0 {
		node := &t.nodes[index]
		if node.parent < 0 {
			return -1
		}
		parent := &t.nodes[node.parent]
		if index+1 < parent.first+parent.count {
			return index + 1
		}
		index = node.parent
	}
	return -1
}

func findExitCode(err error) (int, bool) {
	if err == nil {
		return 0, false
	}
	if policy, ok := err.(abortError); ok { //nolint:errorlint // The root is eligible and canonically decisive.
		return policy.code, true
	}
	t := newExitTraversal(err)
	applicationCode, applicationFound := 0, false
	for t.cursor >= 0 {
		node := &t.nodes[t.cursor]
		switch policy := node.err.(type) { //nolint:errorlint // Exact canonical policy classification.
		case abortError:
			return policy.code, true
		case *exitCodeError:
			if policy != nil && policy.err != nil && !applicationFound {
				applicationCode, applicationFound = policy.code, true
			}
		}
		if node.expanded {
			if node.count > 0 {
				t.cursor = node.first
				continue
			}
			t.cursor = t.advance(t.cursor)
			continue
		}
		// Only the breadth-first head admits descendants. Once capacity is
		// sealed, every unexpanded node is a leaf for eligibility purposes.
		if t.head < len(t.nodes) && len(t.nodes) < t.max {
			t.expand(t.head)
			t.head++
			continue
		}
		node = &t.nodes[t.cursor]
		node.expanded = true
		node.first = len(t.nodes)
		node.count = 0
		t.cursor = t.advance(t.cursor)
	}
	return applicationCode, applicationFound
}

func noticeDeliveryErrorText(index int) string {
	return fmt.Sprintf("notice delivery failed at index %d", index)
}

func abortErrorText(err abortError) string {
	return fmt.Sprintf("execution aborted with exit code %d", err.code)
}

func signalActionErrorText(index int) string {
	return fmt.Sprintf("signal action failed at index %d", index)
}

func signalEndpointOverflowErrorText(capacity, buffered int) string {
	return fmt.Sprintf("signal endpoint overflow: buffered %d exceeds capacity %d", buffered, capacity)
}
