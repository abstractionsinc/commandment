package cli

type commandEntryProjection struct {
	lifecycle LifecycleState
	available bool
	visible   bool
}

type commandPathProjection struct {
	lifecycle ReleaseLifecycle
	visible   bool
}

func projectCommandEntryState(scheme ReleaseScheme, release string, visibility ReferenceVisibility, record commandEntryRecord, parent commandPathProjection, target *commandPathProjection) (commandEntryProjection, error) {
	parentState, err := referenceLifecycleState(scheme, parent.lifecycle, release)
	if err != nil {
		return commandEntryProjection{}, err
	}

	lifecycle := record.lifecycle
	targetVisible := true
	if target != nil {
		lifecycle = intersectEffectiveReleaseLifecycles(scheme, lifecycle, target.lifecycle)
		targetVisible = target.visible
	}
	state, err := referenceLifecycleState(scheme, lifecycle, release)
	if err != nil {
		return commandEntryProjection{}, err
	}
	available := referenceAvailable(parentState)
	if available {
		available = referenceAvailable(state)
	}
	entryVisible := available && parent.visible && targetVisible
	included := visibility == ReferenceVisibilityAll || !record.presentation.hidden
	visible := entryVisible && included
	result := commandEntryProjection{
		lifecycle: state,
		available: available,
		visible:   visible,
	}
	return result, nil
}

func (m *model) projectCommandEntry(grammar grammarView, scheme ReleaseScheme, release string, visibility ReferenceVisibility, record commandEntryRecord, entry commandEntryGrammar) (commandEntryProjection, error) {
	root := grammar.Root()
	parentPath, err := m.commandPath(grammar, root, record.parent)
	if err != nil {
		return commandEntryProjection{}, err
	}

	parent := parentPath.projectionState(scheme, visibility)

	var target *commandPathProjection
	if entry.kind == CommandEntryAlias || entry.kind == CommandEntryShortcut {
		targetPath, err := m.commandPath(grammar, root, entry.target)
		if err != nil {
			return commandEntryProjection{}, err
		}

		state := targetPath.projectionState(scheme, visibility)
		target = new(state)
	}

	return projectCommandEntryState(scheme, release, visibility, record, parent, target)
}

func (m *model) pathNames(command CommandID) []string {
	grammar, ok := m.EffectiveGrammar()
	if !ok {
		panic("cli: command path projection cannot resolve required declaration state")
	}
	root := grammar.Root()
	path, err := m.commandPath(grammar, root, command)
	if err != nil {
		panic("cli: command path projection cannot resolve required declaration state")
	}
	return path.names()
}
