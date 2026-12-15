package cli

import "slices"

type lexicalFrontierTokenKind uint8

const (
	lexicalFrontierOrdinary lexicalFrontierTokenKind = iota
	lexicalFrontierGenericEndOfOptions
	lexicalFrontierKnownFlag
	lexicalFrontierUnknownHyphen
)

type lexicalFrontierAction uint8

const (
	lexicalFrontierActionNone lexicalFrontierAction = iota
	lexicalFrontierActionPositional
	lexicalFrontierActionPassThrough
	lexicalFrontierActionFlag
	lexicalFrontierActionMisplacedFlag
	lexicalFrontierActionEndOfOptions
	lexicalFrontierActionUnknownFlag
)

type lexicalFrontierDecision struct {
	actions     map[lexicalFrontierAction]struct{}
	transitions map[lexicalFrontierAction][]argumentPath
}

func (d *lexicalFrontierDecision) add(action lexicalFrontierAction, target *argumentPath) {
	if d.actions == nil {
		d.actions = make(map[lexicalFrontierAction]struct{})
	}
	d.actions[action] = struct{}{}
	if target == nil {
		return
	}
	if d.transitions == nil {
		d.transitions = make(map[lexicalFrontierAction][]argumentPath)
	}
	d.transitions[action] = appendUniqueArgumentPath(d.transitions[action], *target)
}

func (d *lexicalFrontierDecision) only() (lexicalFrontierAction, bool) {
	if len(d.actions) != 1 {
		return lexicalFrontierActionNone, false
	}
	for action := range d.actions {
		return action, true
	}
	return lexicalFrontierActionNone, false
}

func (f *argumentFrontier) lexicalDecision(args []string, index int, genericEndOfOptions grammarTokenIndex, global flagRecognitionWindow, tokenKind lexicalFrontierTokenKind) lexicalFrontierDecision {
	var decision lexicalFrontierDecision
	variants := f.variants()
	if len(variants) == 0 {
		switch tokenKind {
		case lexicalFrontierGenericEndOfOptions:
			if global != flagRecognitionTransferred {
				decision.add(lexicalFrontierActionEndOfOptions, nil)
			}
		case lexicalFrontierKnownFlag:
			switch global {
			case flagRecognitionEligible:
				decision.add(lexicalFrontierActionFlag, nil)
			case flagRecognitionPlacementClosed:
				decision.add(lexicalFrontierActionMisplacedFlag, nil)
			case flagRecognitionTransferred:
			}
		case lexicalFrontierUnknownHyphen:
			if global == flagRecognitionEligible {
				decision.add(lexicalFrontierActionUnknownFlag, nil)
			}
		case lexicalFrontierOrdinary:
		}
		return decision
	}
	for _, path := range variants {
		window := path.flagWindow(global)
		switch tokenKind {
		case lexicalFrontierOrdinary:
		case lexicalFrontierGenericEndOfOptions:
			if window != flagRecognitionTransferred {
				decision.add(lexicalFrontierActionEndOfOptions, &path)
				continue
			}
		case lexicalFrontierKnownFlag:
			switch window {
			case flagRecognitionEligible:
				decision.add(lexicalFrontierActionFlag, &path)
				continue
			case flagRecognitionPlacementClosed:
				decision.add(lexicalFrontierActionMisplacedFlag, &path)
				continue
			case flagRecognitionTransferred:
			}
		case lexicalFrontierUnknownHyphen:
			if window == flagRecognitionEligible {
				ownsUnknownHyphen := func(_ argumentPath, term argumentTermGrammar) bool {
					return term.ownsUnknownHyphen(args[index])
				}
				transition, ok := path.transition(ArgumentTermID(0), args, index, genericEndOfOptions, ownsUnknownHyphen)
				if !ok {
					decision.add(lexicalFrontierActionUnknownFlag, &path)
					continue
				}
				action := lexicalFrontierActionPositional
				if transition.term.Kind() == ArgumentTermPassThrough {
					action = lexicalFrontierActionPassThrough
				}
				decision.add(action, &transition.target)
				continue
			}
		}
		transition, ok := path.transition(ArgumentTermID(0), args, index, genericEndOfOptions, nil)
		if !ok {
			continue
		}
		action := lexicalFrontierActionPositional
		if transition.term.Kind() == ArgumentTermPassThrough {
			action = lexicalFrontierActionPassThrough
		}
		decision.add(action, &transition.target)
	}
	return decision
}

type lexicalFrontierAlternative struct {
	action lexicalFrontierAction
	path   argumentPath
}

// resolve uses fixed remaining input only to
// discard structural histories that provably cannot complete. Allocation
// preference is then applied within each argument form before incompatible
// external lexical actions are exposed to the scanner.
func (d *lexicalFrontierDecision) resolve(args []string, index int, genericEndOfOptions grammarTokenIndex) lexicalFrontierDecision {
	if len(d.actions) <= 1 || len(d.transitions) == 0 {
		return *d
	}

	byForm := make(map[ArgumentFormID][]lexicalFrontierAlternative)
	var order []ArgumentFormID
	for action, paths := range d.transitions {
		for _, path := range paths {
			postBoundary := genericEndOfOptions
			if action == lexicalFrontierActionEndOfOptions {
				postBoundary = grammarTokenAt(index)
			}
			if !path.mayComplete(args, index+1, postBoundary) {
				continue
			}
			if _, ok := byForm[path.form.id]; !ok {
				order = append(order, path.form.id)
			}
			byForm[path.form.id] = append(byForm[path.form.id], lexicalFrontierAlternative{
				action: action,
				path:   path,
			})
		}
	}
	if len(byForm) == 0 {
		return *d
	}

	var hasStructuralOwner bool
	for _, form := range order {
		alternatives := byForm[form]
		if alternativesDiverge(alternatives) {
			paths := make([]argumentPath, 0, len(alternatives))
			for _, alternative := range alternatives {
				paths = append(paths, alternative.path)
			}
			preferred := preferArgumentPaths(paths)
			filtered := alternatives[:0]
			for _, alternative := range alternatives {
				if slices.ContainsFunc(preferred, alternative.path.equal) {
					filtered = append(filtered, alternative)
				}
			}
			clear(alternatives[len(filtered):])
			alternatives = filtered
			byForm[form] = alternatives
		}
		for _, alternative := range alternatives {
			if alternative.action == lexicalFrontierActionPositional || alternative.action == lexicalFrontierActionPassThrough {
				hasStructuralOwner = true
				break
			}
		}
	}

	var resolved lexicalFrontierDecision
	for _, form := range order {
		for _, alternative := range byForm[form] {
			if hasStructuralOwner && (alternative.action == lexicalFrontierActionMisplacedFlag || alternative.action == lexicalFrontierActionUnknownFlag) {
				continue
			}
			path := alternative.path
			resolved.add(alternative.action, &path)
		}
	}
	if len(resolved.actions) == 0 {
		return *d
	}
	return resolved
}

func alternativesDiverge(alternatives []lexicalFrontierAlternative) bool {
	if len(alternatives) <= 1 {
		return false
	}
	action := alternatives[0].action
	for _, alternative := range alternatives[1:] {
		if alternative.action != action {
			return true
		}
	}
	return false
}

func (t argumentTermGrammar) ownsUnknownHyphen(token string) bool {
	switch t.Kind() {
	case ArgumentTermLiteral:
		return t.Literal() == token
	case ArgumentTermRemainder, ArgumentTermPassThrough:
		return true
	case ArgumentTermValue, ArgumentTermTokens:
		hyphenValues := t.HyphenValues()
		return hyphenValueAllowed(hyphenValues, token)
	case ArgumentTermUnknown, ArgumentTermSequence:
		return false
	}
	return false
}

func (s *grammarScanner) ensureArgumentFrontier(view grammarView, tokenIndex grammarTokenIndex) (grammarView, bool) {
	available, settled := s.argumentAvailability(view, s.current, tokenIndex)
	if !settled {
		return view, false
	}
	forms := available.ArgumentForms(s.current)
	if !s.argumentFrontier.matches(forms) {
		s.argumentFrontier.rebuild(forms, s.args, s.genericEndOfOptions)
	}
	return available, true
}
