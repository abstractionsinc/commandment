package cli

type projectionSource struct {
	*staticTopology

	application applicationMetadata
	analysis    staticAnalysis
}

func (p *projectionSource) declarationOrigin(command CommandID) DeclarationOrigin {
	record, ok := p.command(command)
	if !ok {
		panic("cli: declaration owner command is unavailable")
	}
	return record.origin
}

func (p program) projectionSource() (*projectionSource, error) {
	grammar, available := p.EffectiveGrammar()
	if !available {
		return nil, errInvalidModelTopology
	}

	records := p.staticRecords
	valid := p.Valid()
	application := p.Application()
	analysis := analyzeRecordReachability(records, grammar)

	return prepareProjectionSource(valid, application, records, grammar, analysis)
}

func prepareProjectionSource(valid bool, application applicationMetadata, records staticRecords, grammar grammarView, analysis staticAnalysis) (*projectionSource, error) {
	if !valid {
		return nil, errInvalidModelTopology
	}
	topology, err := prepareStaticTopology(records, grammar)
	if err != nil {
		return nil, err
	}
	source := &projectionSource{
		staticTopology: topology,
		application:    application,
		analysis:       analysis,
	}
	return source, nil
}

// filterRetained retains order and returns an independently owned population.
func filterRetained[T any](items []T, keep func(T) bool) []T {
	var retained []T
	for _, item := range items {
		if keep(item) {
			retained = append(retained, item)
		}
	}
	return retained
}
