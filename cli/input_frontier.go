package cli

import (
	"context"
	"slices"
)

// inputFrontier owns the ordering of response acquisition and shortcut
// application. Only the canonical grammar cursor recognizes tokens. The
// frontier does not maintain a second command, profile or ownership state.
type inputFrontier struct {
	cursor         *grammarScanner
	trailingAppend int
	complete       bool
	helpLookup     bool
	detached       bool
}

type settledInputRange struct {
	stop           int
	trailingAppend int
	// A failed supply is terminal. Retain the accepted scanner observations
	// rather than replaying them through a globally failed supply gate.
	supplyBlocked *grammarResult
}

func settleInputRange(ctx context.Context, operation *invocation, start, stop int, skip grammarTokenIndex, complete bool) (settledInputRange, error) {
	ownedInput := ownedGrammarInput(operation.analysis, start)
	cursorScanner := newPrefixScanner(ctx, operation, operation.analysis, ownedInput, skip, standardGrammarDemands)
	frontier := inputFrontier{
		cursor:   cursorScanner,
		complete: complete,
	}
	return frontier.settleRange(operation, start, stop)
}

// Research challenger: the same ordered input transition operates on the
// cursor's world; publication policy belongs to the enclosing operation.
func (f *inputFrontier) settleRange(operation *invocation, start, stop int) (settledInputRange, error) {
	for index := start; index < stop && f.cursor.ready(); {
		branch := f.cursor.analysis
		argument := branch.args[index]
		path, literal, include := f.responseArgument(argument)
		if include {
			priorAppend := f.trailingAppend
			produced, err := f.include(index, argument, path)
			if err != nil {
				settled := settledInputRange{
					stop:           stop,
					trailingAppend: f.trailingAppend,
				}
				return settled, err
			}
			stop += produced - 1
			if f.complete {
				stop += f.trailingAppend - priorAppend
			}
			index += produced
			continue
		}
		if literal != argument {
			if err := branch.rewriteArgument(index, literal); err != nil {
				failure := &responseArgumentExpansionError{
					argument: index,
					err:      err,
				}
				settled := settledInputRange{
					stop:           stop,
					trailingAppend: f.trailingAppend,
				}
				return settled, failure
			}
		}
		binding := branch.provenance.argumentBindings[index]
		selection, selected := f.advance(literal, binding)
		index++
		if !selected {
			continue
		}
		residualEnd := len(branch.args) - f.trailingAppend
		if f.complete && f.cursor.residualSelectsHelp(branch.args[index:residualEnd]) {
			f.helpLookup = true
			continue
		}
		prepend, appendArgs, err := branch.shortcutInput(operation, selection)
		if err != nil {
			settled := settledInputRange{
				stop:           stop,
				trailingAppend: f.trailingAppend,
			}
			return settled, err
		}
		branch.spliceShortcutInput(index, residualEnd, prepend, appendArgs)
		stop += len(prepend.args)
		if f.complete {
			stop += len(appendArgs.args)
		}
		f.trailingAppend += len(appendArgs.args)
	}
	settled := settledInputRange{
		stop:           stop,
		trailingAppend: f.trailingAppend,
	}
	if err := f.cursor.analysis.supplyErr; err != nil {
		scanner := f.cursor
		// Retain unowned input without admitting another token or callback.
		scanner.scannerInput = ownedGrammarInput(scanner.analysis, stop)
		scanner.ensureOwnership()
		grammar := finalizedGrammarResult(scanner.args, scanner.result)
		settled.supplyBlocked = &grammar
	}
	return settled, nil
}

func (f *inputFrontier) responseArgument(argument string) (string, string, bool) {
	return f.cursor.recognizeResponseInput(argument, false, false)
}

func (f *inputFrontier) advance(text string, binding scannerInputBinding) (selectedShortcut, bool) {
	before := len(f.cursor.result.Selection.Steps)
	f.cursor.append(text, binding)
	if f.helpLookup || f.cursor.analysis.supplyErr != nil {
		return selectedShortcut{}, false
	}
	return f.cursor.selectedShortcut(before)
}

// fork retains the already-recognized prefix and changes its analysis owner.
// The child model owns subsequent scope reads, including newly published
// providers. No callback is replayed merely to enter a response frame.
func (f *inputFrontier) fork(branch *branch) inputFrontier {
	child := *f
	scanner := f.cursor.clone()
	scanner.analysis = branch
	model, ok := branch.model.EffectiveGrammar()
	if !ok {
		panic("cli: response child has no grammar")
	}
	scanner.model = model
	scanner.flagFrontierValid = false
	child.cursor = scanner
	return child
}

func (f *inputFrontier) include(index int, spelling, path string) (int, error) {
	scanner := f.cursor
	operation := scanner.operation
	parent := scanner.analysis
	prefix := f.cursor.prefix()
	child := parent
	staged := *f
	if !f.detached {
		child = parent.forkResponse(operation)
		staged = f.fork(child)
	}
	origin, ok := child.argumentOrigin(index)
	if !ok {
		panic("cli: response include lacks input origin")
	}
	binding := child.provenance.argumentBindings[index]
	publication := prepareResponsePrefixPublication(operation, child, index, spelling, origin)
	produced, err := staged.expand(publication, path, binding)
	if err != nil {
		if !f.detached && operation.analysis != parent {
			panic("rejected response lost parent authority")
		}
		child.work.freezeForResponse()
		failure := &responseArgumentExpansionError{
			argument:  index,
			prefix:    prefix,
			hasPrefix: true,
			err:       err,
		}
		return 0, failure
	}
	if !f.detached {
		operation.publishResponse(parent, child)
	}
	*f = staged
	return produced, nil
}

// responseInputFrame owns the remaining lexical entries of one acquired
// source. A shortcut selected within it can insert decoded argv before the
// next entry. Generated argv is not charged as decoded response text.
type responseInputFrame struct {
	responseExpansionFrame

	parent  originRef
	pending shortcutInput
}

func (f *inputFrontier) expand(publication *responsePrefixPublication, path string, binding scannerInputBinding) (int, error) {
	parent := binding.origin
	scanner := f.cursor
	operation := scanner.operation
	ctx := scanner.ctx
	branch := publication.branch
	acquisitionLimit := responseFileAcquisitionLimit(operation.input.limits.ResponseFiles)
	load := responseFileLoad(operation.input.responseFiles, acquisitionLimit)
	reference := responseReference{
		Path: path,
		Base: operation.input.workingDirectory,
	}
	state, err := branch.responses.prepareExpansion(ctx, load, reference)
	if err != nil {
		return 0, err
	}
	state.occurrence = responseAcquisitionOccurrence{
		root: binding.occurrence,
	}
	root, err := state.openFrame(ctx, path, reference.Base, 1, -1)
	if err != nil {
		return 0, err
	}
	stack := []responseInputFrame{
		{
			responseExpansionFrame: root,
			parent:                 parent,
		},
	}
	for len(stack) != 0 {
		frame := &stack[len(stack)-1]
		if len(frame.pending.args) != 0 {
			child, included, err := f.consumeGenerated(state, frame, len(stack))
			if err != nil {
				return 0, err
			}
			if included {
				stack = append(stack, child)
			}
			continue
		}
		if frame.next == len(frame.lexemes) {
			delete(state.active, frame.key)
			stack = stack[:len(stack)-1]
			continue
		}
		entry, err := state.nextEntry(ctx, &frame.responseExpansionFrame, f.cursor)
		if err != nil {
			return 0, err
		}
		entryIndex := len(state.entries)
		state.entries = append(state.entries, entry)
		origin := publication.accept(state.sources, frame.parent, entry)
		if entry.include {
			child, err := state.openChild(ctx, frame.responseExpansionFrame, entry, len(stack), entryIndex)
			if err != nil {
				return 0, err
			}
			stack = append(stack, responseInputFrame{
				responseExpansionFrame: child,
				parent:                 origin,
			})
			continue
		}
		binding := admittedScannerBinding(origin)
		selection, selected := f.advance(entry.text, binding)
		if !selected {
			continue
		}
		if f.complete && f.responseResidualSelectsHelp(state, stack, publication) {
			f.helpLookup = true
			continue
		}
		prepend, appendArgs, err := branch.shortcutInput(operation, selection)
		if err != nil {
			return 0, err
		}
		frame.pending = prepend
		end := len(publication.suffix) - f.trailingAppend
		publication.suffix = slices.Insert(publication.suffix, end, appendArgs.args...)
		publication.suffixBindings = slices.Insert(publication.suffixBindings, end, appendArgs.bindings...)
		f.trailingAppend += len(appendArgs.args)
	}
	expansion := state.expansion()
	if err := validateResponseExpansion(expansion); err != nil {
		return 0, err
	}
	produced := publication.finish(expansion.sources)
	branch.responses.commit(expansion)
	return produced, nil
}

func (f *inputFrontier) consumeGenerated(state *responseExpansionState, frame *responseInputFrame, depth int) (responseInputFrame, bool, error) {
	scanner := f.cursor
	branch := scanner.analysis
	argument := frame.pending.args[0]
	binding := frame.pending.bindings[0]
	origin := binding.origin
	frame.pending.args[0] = ""
	frame.pending.bindings[0] = scannerInputBinding{}
	frame.pending.args = frame.pending.args[1:]
	frame.pending.bindings = frame.pending.bindings[1:]
	path, literal, include := f.responseArgument(argument)
	if include {
		observation := responseIncludeObservation{
			Spelling:       argument,
			Origin:         origin,
			BeforeArgument: len(branch.args),
		}
		branch.provenance.responseIncludes = append(branch.provenance.responseIncludes, observation)
		state.occurrence = responseAcquisitionOccurrence{
			root: binding.occurrence,
		}
		child, err := state.openFrame(scanner.ctx, path, scanner.operation.input.workingDirectory, depth+1, -1)
		if err != nil {
			return responseInputFrame{}, false, err
		}
		result := responseInputFrame{
			responseExpansionFrame: child,
			parent:                 origin,
		}
		return result, true, nil
	}
	index := len(branch.args)
	branch.args = append(branch.args, argument)
	branch.provenance.argumentBindings = append(branch.provenance.argumentBindings, binding)
	if literal != argument {
		if err := branch.rewriteArgument(index, literal); err != nil {
			return responseInputFrame{}, false, err
		}
	}
	// The scanner enforces canonical-only command selectors for authored input.
	if _, selected := f.advance(literal, binding); selected {
		panic("cli: authored shortcut input selected a shortcut")
	}
	return responseInputFrame{}, false, nil
}

func (f *inputFrontier) responseResidualSelectsHelp(state *responseExpansionState, stack []responseInputFrame, publication *responsePrefixPublication) bool {
	preview := f.cursor.shortcutHelpPreview()
	entries, tokens := len(state.entries), state.ledger.tokenCountValue()
	for _, frame := range slices.Backward(stack) {
		for _, token := range frame.pending.args {
			if !preview.previewHelpToken(token) {
				return false
			}
			if preview.helpSelected() {
				return true
			}
		}
		for _, lexeme := range frame.lexemes[frame.next:] {
			_, literal, include := preview.recognizeResponseInput(lexeme.Text, true, lexeme.escapedLeadingAt)
			if !preview.ready() || include || responseEntryAdmissionError(state.session.limits, frame.path, literal, false, entries, tokens) != nil {
				return false
			}
			entries++
			tokens++
			if !preview.advanceHelpPreview(literal) {
				return false
			}
			if preview.helpSelected() {
				return true
			}
		}
	}
	for _, token := range publication.suffix[:len(publication.suffix)-f.trailingAppend] {
		if !preview.previewHelpToken(token) {
			return false
		}
		if preview.helpSelected() {
			return true
		}
	}
	return false
}
