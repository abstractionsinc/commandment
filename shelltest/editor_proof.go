package shelltest

import (
	"context"
	"errors"
	"strings"
	"time"
)

// editorProof retains the projection and the last independently verified
// insertion. Generation invalidation revokes that observation, not the
// projection or the established fact that the input write has completed.
// The controller may re-establish the full actual navigation proof without
// typing the input again or dispatching completion twice.
type editorProof struct {
	edit       editorEdit
	point      editorInsertion
	generation uint64
}

func (c completion) enter(ctx context.Context, input Input) (*editorProof, error) {
	bound := checkpointBound(input)
	data := input.BeforeCursor + input.AfterCursor
	split := len(input.BeforeCursor)
	for {
		origin, err := c.terminal.startupFrame(ctx)
		if err != nil {
			return nil, err
		}
		edit, ok := origin.projectInput(data, split)
		if !ok {
			return nil, errUnprovableEditorInput
		}
		if len(edit.checkpoints) > bound {
			return nil, errEditorWorkBound
		}
		generation := origin.generation
		authorize := func() error {
			return c.verifyEditorLocked(generation)
		}
		err = c.writeEditor(ctx, enterEditorInput, data, authorize)
		if err == errEditorCheckpointChanged { //nolint:err113,errorlint // No input was issued.
			continue
		}
		if err != nil {
			return nil, err
		}
		end := edit.checkpoints[len(edit.checkpoints)-1]
		proof := &editorProof{
			edit:  edit,
			point: end.insertion,
		}
		if err := c.proveEditor(ctx, proof, waitInputQuiet); err != nil {
			return nil, err
		}
		return proof, nil
	}
}

// proveEditor verifies the current insertion and re-establishes the complete
// navigation extent. Matching visible cells alone cannot refresh a proof:
// changed trailing spaces and wide-wrap padding can be indistinguishable.
// A retry is allowed only when the next actual movement was not granted.
// All work remains subject to the existing operation and step deadlines.
func (c completion) proveEditor(ctx context.Context, proof *editorProof, step proofStep) error {
	for {
		if err := proof.verify(ctx, c.terminal, step, proof.point); err != nil {
			return err
		}
		err := c.proveExtent(ctx, proof)
		if err != errEditorCheckpointChanged { //nolint:err113,errorlint // Only a pre-write refusal permits a new proof.
			return err
		}
	}
}

func (c completion) proveExtent(ctx context.Context, proof *editorProof) error {
	edit := proof.edit
	start := edit.checkpoints[0]
	end := edit.checkpoints[len(edit.checkpoints)-1]
	pastStart := end.steps + 1
	if err := c.moveCursor(ctx, proof, start.insertion, "\x1b[D", pastStart); err != nil {
		return err
	}
	var steps int
	for _, checkpoint := range edit.checkpoints[1:] {
		distance := checkpoint.steps - steps
		if err := c.moveCursor(ctx, proof, checkpoint.insertion, "\x1b[C", distance); err != nil {
			return err
		}
		steps = checkpoint.steps
	}
	if err := c.moveCursor(ctx, proof, end.insertion, "\x1b[C", 1); err != nil {
		return err
	}
	if edit.split.steps == end.steps {
		return nil
	}
	distance := end.steps - edit.split.steps
	return c.moveCursor(ctx, proof, edit.split.insertion, "\x1b[D", distance)
}

func (c completion) moveCursor(ctx context.Context, proof *editorProof, cursor editorInsertion, key string, steps int) error {
	if steps < 0 || steps > terminalRows*terminalColumns+1 {
		return errInvalidNavigationExtent
	}
	data := strings.Repeat(key, steps)
	authorize := func() error {
		return c.verifyEditorLocked(proof.generation)
	}
	if err := c.writeEditor(ctx, moveEditorCursor, data, authorize); err != nil {
		return err
	}
	return proof.verify(ctx, c.terminal, settleEditorCursor, cursor)
}

func (p *editorProof) verify(ctx context.Context, term *terminal, step proofStep, cursor editorInsertion) error {
	frame, err := term.editorFrame(ctx, step)
	if err != nil {
		return err
	}
	if !p.matches(frame, cursor) {
		return term.placementFailure()
	}
	p.point = cursor
	p.generation = frame.generation
	return nil
}

// matches compares actual visible cells and cursor with the projected
// edit. A preexisting right-edge display, separated by blank cells from the
// complete edit, can redraw in its existing extent (for example, a clock).
// Newly occupied cells in the intervening gap are still contradictory.
func (p *editorProof) matches(frame *editorFrame, cursor editorInsertion) bool {
	text := p.edit.text
	if !cursor.matches(frame, text) {
		return false
	}

	for row := range terminalRows {
		if !frame.grid.rowConsistent(row) {
			return false
		}
	}
	for row := range terminalRows {
		limit := terminalColumns
		if row == p.edit.redrawRow {
			limit = p.edit.redrawStart
		}
		for column := range limit {
			got := frame.grid.cells[row][column]
			want := text.grid.cells[row][column]
			if got.continuation != want.continuation {
				return false
			}
			if got.text == want.text {
				continue
			}
			if !got.blank() || !want.blank() {
				return false
			}
		}
	}
	return true
}

func (c completion) dispatchTab(ctx context.Context, proof *editorProof, epoch string) error {
	authorize := func() error {
		if err := c.verifyEditorLocked(proof.generation); err != nil {
			return err
		}
		c.bridge.armLocked(epoch)
		return nil
	}
	for {
		err := c.writeEditor(ctx, dispatchCompletion, "\t", authorize)
		if err != errEditorCheckpointChanged { //nolint:err113,errorlint // The bridge was not armed and Tab was not issued on this refusal.
			return err
		}
		if err := c.proveEditor(ctx, proof, refreshEditorProof); err != nil {
			return err
		}
	}
}

// startupFrame requires a settled nonempty visible frame before editor input.
// This avoids treating silence during startup as readiness. The visible text
// need not be a prompt; the subsequent editor and exchange proofs are required.
func (t *terminal) startupFrame(parent context.Context) (*editorFrame, error) {
	now := time.Now()
	deadline := now.Add(completionStartupAllowance)
	for {
		generation, err := t.waitQuiet(parent, waitStartupQuiet)
		if err != nil {
			// A process exit, terminal fault or caller cancellation is
			// terminal; retrying cannot establish a startup frame.
			if failure := t.waitFailure(parent, waitStartupQuiet); failure != nil {
				return nil, failure
			}
			now := time.Now()
			if now.After(deadline) {
				return nil, err
			}
			continue
		}
		frame, state := t.startupVisibleFrame(generation)
		if state == startupFrameUnavailable {
			detail := t.diagnostics()
			failure := editorPresentationError{
				condition: errUnprovablePresentation,
				tail:      detail,
			}
			return nil, failure
		}
		if state == startupFrameReady {
			return frame, nil
		}
		now := time.Now()
		if now.After(deadline) {
			detail := t.diagnostics()
			failure := editorPresentationError{
				condition: errEmptyStartup,
				tail:      detail,
			}
			return nil, failure
		}
	}
}

type startupFrameState uint8

const (
	startupFramePending startupFrameState = iota
	startupFrameUnavailable
	startupFrameReady
)

// startupVisibleFrame distinguishes a pending frame, an unavailable frame,
// and a current frame containing visible nonblank text.
func (t *terminal) startupVisibleFrame(generation uint64) (*editorFrame, startupFrameState) {
	frame, current := t.output.observeFrame(generation)
	if !current {
		return nil, startupFramePending
	}
	if frame == nil {
		return nil, startupFrameUnavailable
	}
	visible, available := frame.grid.visible()
	if !available {
		return nil, startupFrameUnavailable
	}
	if visible {
		return frame, startupFrameReady
	}
	return nil, startupFramePending
}

func (t *terminal) editorFrame(parent context.Context, step proofStep) (*editorFrame, error) {
	ctx, cancel := context.WithTimeout(parent, terminalStepTimeout)
	defer cancel()
	for {
		generation, err := t.waitQuiet(ctx, step)
		if err != nil {
			return nil, err
		}
		frame, _ := t.output.observeFrame(generation)
		if err := t.stepFailure(step); err != nil {
			return nil, err
		}
		if frame != nil {
			return frame, nil
		}
		if t.output.currentGeneration() == generation {
			detail := t.diagnostics()
			failure := editorPresentationError{
				condition: errUnprovablePresentation,
				tail:      detail,
			}
			return nil, failure
		}
	}
}

func (t *terminal) placementFailure() error {
	detail := t.diagnostics()
	failure := editorPresentationError{
		condition: errEditorPlacement,
		tail:      detail,
	}
	return failure
}

var (
	errUnprovableEditorInput   = errors.New("shelltest: editor input and cursor placement are not provable")
	errEditorWorkBound         = errors.New("shelltest: editor verification exceeds projected work bound")
	errInvalidNavigationExtent = errors.New("shelltest: invalid editor navigation extent")
)

var (
	errUnprovablePresentation = errors.New("editor input presentation is not provable")
	errEmptyStartup           = errors.New("shell startup presentation is empty")
	errEditorPlacement        = errors.New("editor ignored the completion cursor placement or changed the input")
)

type editorPresentationError struct {
	condition error
	tail      string
}

func (e editorPresentationError) Error() string {
	subject := e.condition.Error()
	return failureText(subject, e.tail, nil)
}

func (e editorPresentationError) Unwrap() error { return e.condition }
