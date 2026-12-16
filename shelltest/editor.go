package shelltest

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"runtime"
	"strings"
	"time"
	"unicode"

	"github.com/clipperhouse/uax29/v2/graphemes"
)

// editorFrame is a detached view of one settled terminal generation. It
// retains the cell and position facts needed to project a literal edit, not
// another live parser or a logical editor buffer.
type editorFrame struct {
	terminalGeometry

	generation uint64
	grid       terminalGrid
	alternate  bool
}

type editorPosition struct {
	row, column int
	pendingWrap bool
	alternate   bool
}

// editorInsertion retains the projected physical position and whether the
// following glyph must wrap over a non-input padding cell.
type editorInsertion struct {
	position    editorPosition
	widePadding bool
}

// observeFrame distinguishes a stale generation from a current but
// unavailable frame. Pending text is resolved only on the detached grid.
func (o *terminalOutput) observeFrame(generation uint64) (*editorFrame, bool) {
	frame, pending, current := o.snapshotFrame(generation)
	if frame == nil {
		return nil, current
	}
	if pending != "" {
		width, ok := frame.admitGrapheme(pending)
		if ok {
			frame.writeCluster(&frame.grid, pending, width)
		}
	}
	if !frame.available {
		return nil, true
	}
	return frame, true
}

// snapshotFrame owns the coherent live observation; grapheme projection is detached.
func (o *terminalOutput) snapshotFrame(generation uint64) (*editorFrame, string, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.generation != generation {
		return nil, "", false
	}
	if o.repliesPending {
		return nil, "", false
	}
	if o.replyFailure != nil {
		return nil, "", true
	}
	if !o.available {
		return nil, "", true
	}
	if o.state != terminalGround {
		return nil, "", true
	}
	if len(o.pendingUTF8) != 0 {
		return nil, "", true
	}
	grid := *o.active()
	frame := &editorFrame{
		terminalGeometry: o.terminalGeometry,
		generation:       generation,
		grid:             grid,
		alternate:        o.alternateActive,
	}
	return frame, o.pendingGrapheme, true
}

func (f *editorFrame) position() editorPosition {
	result := editorPosition{
		row:         f.grid.row,
		column:      f.grid.column,
		pendingWrap: f.pendingWrap,
		alternate:   f.alternate,
	}
	return result
}

// editorCheckpoint relates a count of grapheme movements to a physical
// insertion boundary. A terminal column alone cannot establish this count.
type editorCheckpoint struct {
	steps     int
	insertion editorInsertion
}

// editorEdit retains only the checkpoints needed to verify the edit's extent,
// possible wide-wrap padding, and requested split. It owns no live state.
type editorEdit struct {
	text        *editorFrame
	checkpoints []editorCheckpoint
	split       editorCheckpoint
	redrawRow   int
	redrawStart int
}

// projectInput derives the visible edit and navigation checkpoints in one
// grapheme traversal. A split inside a cluster, ambiguous width, overwrite,
// or scroll that loses evidence makes the edit unprovable.
func (f *editorFrame) projectInput(text string, split int) (editorEdit, bool) {
	projection := *f
	var edit editorEdit
	position := f.position()
	insertion := editorInsertion{
		position: position,
	}
	point := editorCheckpoint{
		insertion: insertion,
	}
	var previous editorCheckpoint
	var previousSpace, afterPadding, boundary bool
	var consumed int

	iterator := graphemes.FromString(text)
	for iterator.Next() {
		cluster := iterator.Value()
		width, ok := graphemeWidth(cluster)
		if !ok {
			return editorEdit{}, false
		}
		if strings.ContainsFunc(cluster, unicode.IsControl) {
			return editorEdit{}, false
		}
		if !projection.canPlace(width) {
			return editorEdit{}, false
		}
		// A literal last-column space and an unused padding cell before a
		// wide glyph can produce identical visible frames. Verify the
		// navigation count after a glyph that wraps over padding or before a
		// wide glyph preceded by a literal last-column space.
		position := point.insertion.position
		var widePadding, spaceWrap bool
		if width == terminalDoubleCellWidth {
			if position.pendingWrap {
				spaceWrap = previousSpace
			} else {
				widePadding = position.column == terminalColumns-1
			}
		}
		point.insertion.widePadding = widePadding
		if point.steps == 0 || spaceWrap || afterPadding {
			edit.checkpoints = append(edit.checkpoints, point)
		}
		if consumed == split {
			edit.split = point
			boundary = true
		}
		previous = point
		owned := strings.Clone(cluster)
		projection.writeCluster(&projection.grid, owned, width)
		consumed += len(cluster)
		position = projection.position()
		insertion = editorInsertion{
			position: position,
		}
		point = editorCheckpoint{
			steps:     point.steps + 1,
			insertion: insertion,
		}
		previousSpace = cluster == " "
		afterPadding = widePadding
	}
	if consumed == split {
		edit.split = point
		boundary = true
	}
	if !boundary {
		return editorEdit{}, false
	}
	// The penultimate point distinguishes a shorter edit that saturates
	// early at the end. The final point establishes the exact expected end.
	if point.steps != 0 && edit.checkpoints[len(edit.checkpoints)-1].steps != previous.steps {
		edit.checkpoints = append(edit.checkpoints, previous)
	}
	edit.checkpoints = append(edit.checkpoints, point)
	edit.text = &projection
	edit.redrawRow = f.grid.row
	edit.redrawStart = f.rightDisplayStart(&projection)
	return edit, true
}

func (f *editorFrame) canPlace(width int) bool {
	row, column := f.grid.row, f.grid.column
	wrap := f.pendingWrap
	if !wrap {
		wrap = width == terminalDoubleCellWidth && column == terminalColumns-1
	}
	if wrap {
		if !f.autowrap {
			return false
		}
		if row >= f.scrollBottom {
			return false
		}
		row++
		column = 0
	}
	if !f.autowrap && column+width >= terminalColumns {
		return false
	}
	for index := column; index < column+width; index++ {
		if !f.grid.cells[row][index].blank() {
			return false
		}
	}
	return true
}

// insertionPoint identifies a deferred wrap with its realized next-row
// position only when the transition does not scroll away visible evidence.
// An ordinary cursor on the last cell is not a deferred wrap.
func (p editorPosition) insertionPoint(scrollBottom int) editorPosition {
	if !p.pendingWrap {
		return p
	}
	if p.column != terminalColumns-1 {
		return p
	}
	if p.row >= scrollBottom {
		return p
	}
	p.row++
	p.column = 0
	p.pendingWrap = false
	return p
}

func (i editorInsertion) matches(actual, projected *editorFrame) bool {
	got, want := actual.position(), i.position
	if got == want {
		return true
	}
	// Only the projected edit can authorize a wrap equivalence. An ordinary
	// next-row position (for example, after the startup prompt) cannot make
	// a deferred wrap on the preceding row an acceptable substitute.
	if !want.pendingWrap && !i.widePadding {
		return false
	}
	// The following glyph may leave the final cell unused. Only the
	// projection's literal suffix boundary can establish that padding;
	// an actual input space at the edge is not interchangeable with it.
	if i.widePadding {
		want.pendingWrap = true
	}
	observed := got.insertionPoint(actual.scrollBottom)
	expected := want.insertionPoint(projected.scrollBottom)
	return observed == expected
}

func (f *editorFrame) rightDisplayStart(text *editorFrame) int {
	row := f.grid.row
	if row != text.grid.row {
		return terminalColumns
	}
	if text.pendingWrap {
		return terminalColumns
	}
	if f.grid.cells[row][terminalColumns-1].blank() {
		return terminalColumns
	}
	for column := f.grid.column; column < terminalColumns; column++ {
		if !f.grid.cells[row][column].blank() {
			if column > text.grid.column {
				return column
			}
			break
		}
	}
	return terminalColumns
}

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

// heldEditor retains the established gate while the controller owns release.
type heldEditor struct {
	control completion
	gate    net.Conn
}

func (c completion) holdEditor(ctx context.Context) (*heldEditor, error) {
	bridge, terminal := c.bridge, c.terminal
	if err := bridge.prepareBoundary(); err != nil {
		return nil, err
	}
	if err := c.writeEditor(ctx, sendBoundaryProbe, terminal.output.boundary.probe, bridge.armBoundaryLocked); err != nil {
		return nil, err
	}
	if err := bridge.wait(ctx, terminal, waitCompletionBoundary, bridge.gateReadyLocked); err != nil {
		return nil, err
	}
	if err := c.awaitAuthorization(ctx, sealBridgeAdmission, bridge.sealLocked); err != nil {
		return nil, err
	}
	if err := bridge.sealListener(); err != nil {
		return nil, err
	}
	if err := bridge.waitAcceptDone(ctx); err != nil {
		return nil, err
	}
	if err := bridge.wait(ctx, terminal, drainHeldExchanges, bridge.onlyGateLocked); err != nil {
		return nil, err
	}
	gate, err := bridge.heldGate()
	if err != nil {
		return nil, err
	}
	held := &heldEditor{
		control: c,
		gate:    gate,
	}
	return held, nil
}

type capturedEditor struct {
	held  *heldEditor
	lines []string
}

// capture acquires presentation while the editor is held. The Unix marker
// belongs to this controller write, not the earlier editor probe. A completed
// capture, including unavailable presentation, is distinct from capture
// readiness.
func (h *heldEditor) capture(ctx context.Context) (*capturedEditor, error) {
	control := h.control
	bridge, terminal := control.bridge, control.terminal
	out := terminal.output
	readDone := terminal.readDone
	transition := func() error {
		if err := control.bridge.verifyHeldLocked(h.gate); err != nil {
			return err
		}
		if out.boundary.premature {
			return errPrematureBoundaryMarker
		}
		if out.boundary.armed {
			return errPrematureBoundaryMarker
		}
		if out.boundary.seen {
			return errPrematureBoundaryMarker
		}
		out.boundary.armed = true
		return nil
	}
	authorize := func(writeCtx context.Context) error {
		return control.awaitAuthorization(writeCtx, captureHeldEditor, transition)
	}
	var captured bool
	var nativeLines []string
	for {
		out.mu.Lock()
		ready := !out.repliesPending && out.replyFailure == nil
		seen, premature, lines := out.boundary.seen, out.boundary.premature, out.boundary.lines

		out.mu.Unlock()
		// Readiness authorizes an action only after the independent owners
		// settle the applicable failure. One bridge publication check follows
		// the terminal snapshot; a completed frame cannot bypass it.
		var fallback error
		if premature {
			fallback = errPrematureBoundaryMarker
		} else {
			fallback = terminal.waitFailure(ctx, captureHeldEditor)
		}
		bridge.mu.Lock()
		err := bridge.operationFailureLocked()
		bridge.mu.Unlock()
		if err != nil {
			return nil, err
		}
		if fallback != nil {
			return nil, fallback
		}
		if ready && !captured {
			nativeLines, err = terminal.process.captureHeld(ctx, out.boundary.frame, authorize)
			if err != nil {
				failure := boundaryGateError{
					operation: captureBoundary,
					cause:     err,
				}
				return nil, failure
			}
			captured = true
			continue
		}
		if ready {
			observed := seen
			if runtime.GOOS == windowsOS {
				observed = true
				lines = nativeLines
			}
			if observed {
				capture := &capturedEditor{
					held:  h,
					lines: lines,
				}
				return capture, nil
			}
		}
		select {
		case <-bridge.changed:
		case <-out.changed:
		case <-readDone:
			readDone = nil
		case <-terminal.faultReady:
		case <-terminal.process.observationDone:
		case <-ctx.Done():
		}
	}
}

func (c *capturedEditor) release(ctx context.Context) error {
	var release [boundaryReleaseSize]byte
	rand.Read(release[:])
	control := c.held.control
	gate := c.held.gate
	authorize := func() error {
		if err := control.bridge.verifyHeldLocked(gate); err != nil {
			return err
		}
		out := control.terminal.output
		if !out.boundary.armed {
			return errMissingCapture
		}
		if out.boundary.premature {
			return errMissingCapture
		}
		control.bridge.boundary.release = release
		control.bridge.boundary.released = true
		return nil
	}
	for {
		// A known failure does not authorize preparation. The final grant
		// still rechecks every owner after the potentially failing deadline.
		if err := control.bridge.operationFailure(); err != nil {
			return err
		}
		now := time.Now()
		deadline := now.Add(bridgeAckTimeout)
		if err := gate.SetDeadline(deadline); err != nil {
			// A held gate cannot close locally before release without an
			// already published handler failure or panic. The closed TCP
			// endpoint is then derivative, not another independent error.
			if errors.Is(err, net.ErrClosed) {
				if published := control.bridge.operationFailure(); published != nil {
					return published
				}
			}
			failure := boundaryGateError{
				operation: boundBoundaryRelease,
				cause:     err,
			}
			return failure
		}
		err := control.authorize(ctx, releaseHeldBoundary, authorize)
		if err == errTerminalRepliesPending { //nolint:err113,errorlint // Do not retry a compound failure.
			control.waitChange(ctx)
			continue
		}
		if err != nil {
			return stepFailure(releaseHeldBoundary, err)
		}
		if err := writeAll(gate, release[:]); err != nil {
			failure := boundaryGateError{
				operation: releaseBoundaryGate,
				cause:     err,
			}
			return failure
		}
		return nil
	}
}
