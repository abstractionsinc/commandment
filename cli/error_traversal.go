package cli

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
