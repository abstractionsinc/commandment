package clitest_test

import (
	"context"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Tokens, sources, origins, and environment declarations are separate public
// coordinates. Response-file expansion also creates real child origin ancestry
// rather than a flattened argument source.
func TestDiagnosticInputTokenSourceOriginAndEnvironment(t *testing.T) {
	t.Parallel()
	app := diagnosticInputApplication(t)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"approach", "--reckless", "earth"},
		Env: cli.Env{{
			Name:  "APPROACH_MODE",
			Value: "safe",
		}},
	}
	inspection := clitest.Inspect(ctx, app, request)
	report, err := inspection.Inspection()
	if err != nil {
		t.Fatal("expected command, flag, positional tokens and argument/environment sources (check 1): err is non-nil, want nil")
	}
	if len(report.Tokens) != 3 {
		t.Fatal("expected command, flag, positional tokens and argument/environment sources (check 2): len(report.Tokens) != 3 = true, want false")
	}
	if len(report.Sources) < 2 {
		t.Fatal("expected command, flag, positional tokens and argument/environment sources (check 3): len(report.Sources) < 2 = true, want false")
	}

	var commandToken, flagToken, positionalToken int
	for index, token := range report.Tokens {
		switch token.Text {
		case "approach":
			commandToken = index
		case "--reckless":
			flagToken = index
		case "earth":
			positionalToken = index
		}
	}
	var flagID cli.FlagID
	for _, spelling := range report.FlagSpellings {
		if spelling.Spelling.Text == "--reckless" {
			flagID = spelling.Flag
		}
	}
	if flagID == 0 {
		t.Fatalf("flag token spelling did not resolve to a flag: %+v", report.FlagSpellings)
	}
	flagOrigin := report.Origins[report.Tokens[flagToken].Origin]
	commandOwner := report.Tokens[commandToken].Declaration
	flagOwner := report.Tokens[flagToken].Declaration
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.TokenAt(commandToken).Text("approach"),
		clitest.TokenAt(commandToken).Role(cli.TokenRoleCommand),
		clitest.TokenAt(commandToken).OwnedBy(clitest.CommandEntryByID(commandOwner.CommandEntry)),
		clitest.TokenAt(flagToken).Text("--reckless"),
		clitest.TokenAt(flagToken).Role(cli.TokenRoleFlag),
		clitest.TokenAt(flagToken).MatchedSpelling("--reckless"),
		clitest.TokenAt(flagToken).Match(cli.NameMatchKindExact),
		clitest.TokenAt(flagToken).OwnedBy(clitest.FlagSpellingByID(flagOwner.FlagSpelling)),
		clitest.TokenAt(flagToken).Origin().Present(),
		clitest.TokenAt(flagToken).Origin().Span(flagOrigin.Span),
		clitest.TokenAt(flagToken).Origin().Source().Kind(cli.InputKindArguments),
		clitest.TokenAt(flagToken).Origin().ParentsExactly(),
		clitest.TokenAt(positionalToken).Text("earth"),
		clitest.TokenAt(positionalToken).Role(cli.TokenRolePositional),
		clitest.TokenAt(positionalToken).ElementIndex(0),
		clitest.InspectionObservedInputSourcesExactly(cli.InputKindArguments, clitest.InputSource(cli.InputKindArguments)),
		clitest.InspectionObservedInputSourcesExactly(cli.InputKindEnvironment, clitest.InputSource(cli.InputKindEnvironment)),
		clitest.InputSource(cli.InputKindArguments).Kind(cli.InputKindArguments),
		clitest.InputSource(cli.InputKindEnvironment).Kind(cli.InputKindEnvironment),
	}
	inspection.Require(t, inspectionExpectations...)

	schema := clitest.Schema(app)
	mode := clitest.Command("approach").Environment("APPROACH_MODE")
	first := clitest.Command("approach").Environment("FIRST")
	second := clitest.Command("approach").Environment("SECOND")
	schemaExpectations := []clitest.SchemaExpectation{
		mode.Exists(),
		first.Exists(),
		first.NotPrefix(),
		first.Delimiter(""),
		first.Origin(cli.DeclarationOriginApplication),
		first.NotReplaced(),
		first.Lifecycle(cli.LifecycleStateCurrent),
		second.Exists(),
		clitest.Command("approach").EnvironmentInputsExactly(mode, first, second),
	}
	schema.Require(t, schemaExpectations...)
	inspection.Require(t, first.Available(), second.Available())

	response := diagnosticResponseFileInspection(t)
	responseReport, err := response.Inspection()
	if err != nil {
		t.Fatal("expected real response-file tokens and origin ancestry (check 1): err is non-nil, want nil")
	}
	if len(responseReport.Tokens) < 3 {
		t.Fatal("expected real response-file tokens and origin ancestry (check 2): len(responseReport.Tokens) < 3 = true, want false")
	}
	if len(responseReport.Origins) < 3 {
		t.Fatal("expected real response-file tokens and origin ancestry (check 3): len(responseReport.Origins) < 3 = true, want false")
	}

	var responseSourceID cli.InputSourceID
	var responseOrigin, parentOrigin cli.InputOriginID
	for id, source := range responseReport.Sources {
		if source.Kind == cli.InputKindResponseFile {
			responseSourceID = id
		}
	}
	for id, origin := range responseReport.Origins {
		if origin.Span.Source == responseSourceID {
			responseOrigin = id
		}
		if len(origin.Parents) > 0 {
			parentOrigin = origin.Parents[0]
		}
	}
	if responseSourceID == (cli.InputSourceID{}) {
		t.Fatal("producer did not expose response source and parent/child origins (check 1): responseSourceID == (cli.InputSourceID{}) = true, want false")
	}
	if responseOrigin == (cli.InputOriginID{}) {
		t.Fatal("producer did not expose response source and parent/child origins (check 2): responseOrigin == (cli.InputOriginID{}) = true, want false")
	}
	if parentOrigin == (cli.InputOriginID{}) {
		t.Fatal("producer did not expose response source and parent/child origins (check 3): parentOrigin == (cli.InputOriginID{}) = true, want false")
	}

	inspectionExpectations2 := []clitest.InspectionExpectation{
		clitest.InputSource(cli.InputKindResponseFile).Kind(cli.InputKindResponseFile),
		clitest.InputSource(cli.InputKindResponseFile).Key("response-input"),
		clitest.InputSource(cli.InputKindResponseFile).Location("response-location"),
		clitest.InputSourceByID(responseSourceID).Present(),
		clitest.InspectionObservedInputSourcesExactly(cli.InputKindResponseFile, clitest.InputSource(cli.InputKindResponseFile)),
		clitest.TokenAt(0).Text("@resp"),
		clitest.TokenAt(0).Role(cli.TokenRoleResponseFile),
		clitest.InputOriginByID(responseOrigin).Present(),
		clitest.InputOriginByID(responseOrigin).Source().Kind(cli.InputKindResponseFile),
		clitest.InputOriginByID(responseOrigin).Span(responseReport.Origins[responseOrigin].Span),
		clitest.InputOriginByID(responseOrigin).ParentsExactly(clitest.InputOriginByID(parentOrigin)),
		clitest.InputOriginByID(responseOrigin).ParentsExactly(clitest.InputOriginByID(responseOrigin).ParentAt(0)),
		clitest.InputOriginByID(parentOrigin).Source().Kind(cli.InputKindArguments),
		clitest.TokenAt(1).Origin().ParentsExactly(clitest.InputOriginByID(parentOrigin)),
	}
	response.Require(t, inspectionExpectations2...)

	duplicateRequest := cli.InspectionRequest{
		Args: []string{"approach", "earth"},
		Env: cli.Env{{
			Name:  "FIRST",
			Value: "one",
		}, {
			Name:  "FIRST",
			Value: "two",
		}},
	}
	duplicate := clitest.Inspect(ctx, app, duplicateRequest)
	duplicateReport, duplicateErr := duplicate.Inspection()
	if duplicateErr == nil {
		t.Fatal("duplicate environment snapshot did not produce the real invalid-value diagnostic (check 1): duplicateErr is nil, want non-nil")
	}
	if len(duplicateReport.Diagnostics) == 0 {
		t.Fatal("duplicate environment snapshot did not produce the real invalid-value diagnostic (check 2): len(duplicateReport.Diagnostics) == 0 = true, want false")
	}
	if duplicateReport.Diagnostics[0].Code != cli.DiagnosticInvalidValue {
		t.Fatalf("duplicate environment snapshot did not produce the real invalid-value diagnostic (check 3): duplicateReport.Diagnostics[0].Code = %v, want %v", duplicateReport.Diagnostics[0].Code, cli.DiagnosticInvalidValue)
	}

	// Derive the intended destination from the static FIRST declaration, not
	// from the diagnostic or its origin list.
	var destination cli.ValueID
	var environmentID cli.EnvironmentInputID
	static := schema.Schema()
	for id, env := range static.EnvironmentInputs {
		command, ok := static.Commands[env.Command]
		if ok && command.Name == "approach" && env.Name == "FIRST" {
			if destination != 0 {
				t.Fatal("ambiguous FIRST fixture declaration")
			}
			destination, environmentID = env.Destination, id
		}
	}
	if destination == 0 {
		t.Fatal("FIRST destination missing")
	}
	value, ok := duplicateReport.Values[destination]
	if !ok {
		t.Fatal("incomplete destination evidence (check 1): ok = false, want true")
	}
	if duplicateReport.Truncated {
		t.Fatal("incomplete destination evidence (check 2): duplicateReport.Truncated = true, want false")
	}

	var ids []cli.ValueCandidateID
	var origins []cli.InputOriginID
	var spans []cli.InputSpan
	for _, id := range value.Candidates {
		candidate, ok := duplicateReport.ValueCandidates[id]
		if !ok {
			t.Fatal("missing candidate detail")
		}
		if candidate.Declaration.EnvironmentInput != environmentID {
			continue
		}
		if candidate.Destination != destination || candidate.Disposition != cli.ValueCandidateDispositionConflicting || len(candidate.Origins) != 1 || candidate.ProducerIndex < 0 || candidate.ProducerIndex >= len(value.Producers) {
			t.Fatalf("invalid conflict participant: %+v", candidate)
		}
		producer := value.Producers[candidate.ProducerIndex]
		if producer.Kind != cli.ValueProducerKindEnvironment || producer.Tier != cli.ResolutionTierEnvironment {
			t.Fatal("wrong conflict producer")
		}
		origin, ok := duplicateReport.Origins[candidate.Origins[0]]
		if !ok {
			t.Fatal("wrong independently expected environment origin (check 1): ok = false, want true")
		}
		if duplicateReport.Sources[origin.Span.Source].Kind != cli.InputKindEnvironment {
			t.Fatalf("wrong independently expected environment origin (check 2): duplicateReport.Sources[origin.Span.Source].Kind = %v, want %v", duplicateReport.Sources[origin.Span.Source].Kind, cli.InputKindEnvironment)
		}
		if origin.Span.Entry != len(ids) {
			t.Fatal("wrong independently expected environment origin (check 3): origin.Span.Entry != len(ids) = true, want false")
		}
		if origin.Span.Start.Offset != 0 {
			t.Fatalf("wrong independently expected environment origin (check 4): origin.Span.Start.Offset = %v, want %v", origin.Span.Start.Offset, 0)
		}
		if origin.Span.End.Offset != 9 {
			t.Fatalf("wrong independently expected environment origin (check 5): origin.Span.End.Offset = %v, want %v", origin.Span.End.Offset, 9)
		}
		if len(origin.Parents) != 0 {
			t.Fatalf("wrong independently expected environment origin (check 6): len(origin.Parents) = %d, want %d", len(origin.Parents), 0)
		}

		ids = append(ids, id)
		origins = append(origins, origin.ID)
		spans = append(spans, cli.InputSpan{
			Source: origin.Span.Source,
			Entry:  len(ids) - 1,
			Start: cli.InputPosition{
				Offset: 0,
			},
			End: cli.InputPosition{
				Offset: 9,
			},
		})
	}
	if len(ids) != 2 {
		t.Fatalf("want two ordered conflict participants; got (check 1): len(ids) = %d, want %d", len(ids), 2)
	}
	if ids[0] == ids[1] {
		t.Fatal("want two ordered conflict participants; got (check 2): ids[0] == ids[1] = true, want false")
	}
	if origins[0] == origins[1] {
		t.Fatal("want two ordered conflict participants; got (check 3): origins[0] == origins[1] = true, want false")
	}

	firstConflict, secondConflict := clitest.ValueCandidateByID(ids[0]), clitest.ValueCandidateByID(ids[1])
	firstOrigin, secondOrigin := clitest.InputOriginByID(origins[0]), clitest.InputOriginByID(origins[1])
	diagnostic := clitest.Diagnostic(cli.DiagnosticInvalidValue)
	inspectionExpectations3 := []clitest.InspectionExpectation{
		clitest.FailsWith(diagnostic.Present(), diagnostic.ProducerKind(cli.ValueProducerKindEnvironment), diagnostic.Tier(cli.ResolutionTierEnvironment), diagnostic.Disposition(cli.ValueCandidateDispositionConflicting), diagnostic.InputSource(clitest.InputSource(cli.InputKindEnvironment))),
		clitest.ValueByID(destination).CandidatesExactly(firstConflict, secondConflict),
		firstConflict.Disposition(cli.ValueCandidateDispositionConflicting),
		secondConflict.Disposition(cli.ValueCandidateDispositionConflicting),
		firstConflict.OriginsExactly(firstOrigin),
		secondConflict.OriginsExactly(secondOrigin),
		firstConflict.ConflictsWithExactly(secondConflict),
		secondConflict.ConflictsWithExactly(firstConflict),
		firstOrigin.Span(spans[0]),
		secondOrigin.Span(spans[1]),
		diagnostic.OriginsExactly(firstOrigin, secondOrigin),
		diagnostic.RepairCount(0),
	}
	duplicate.Require(t, inspectionExpectations3...)
	// Independently acquired report has its own source/origin IDs. Select by
	// expected source kind and original environment entry/span, not diagnostic.
	failureReport := clitest.Diagnostics(duplicateErr)
	failure := failureReport.Report()
	var failureOrigins [2]cli.InputOriginID
	for id, origin := range failure.Origins {
		span := origin.Span
		if failure.Sources[span.Source].Kind != cli.InputKindEnvironment || span.Entry < 0 || span.Entry >= len(failureOrigins) || span.Start.Offset != 0 || span.End.Offset != len("FIRST=one") || len(origin.Parents) != 0 {
			continue
		}
		if failureOrigins[span.Entry] != (cli.InputOriginID{}) {
			t.Fatal("ambiguous report-local origin")
		}
		failureOrigins[span.Entry] = id
	}
	if failureOrigins[0] == (cli.InputOriginID{}) || failureOrigins[1] == (cli.InputOriginID{}) || failureOrigins[0] == failureOrigins[1] {
		t.Fatal("missing report-local conflict origins")
	}
	firstReportOrigin, secondReportOrigin := clitest.InputOriginByID(failureOrigins[0]), clitest.InputOriginByID(failureOrigins[1])
	expectations := []clitest.DiagnosticReportExpectation{
		diagnostic.OriginsExactly(firstReportOrigin, secondReportOrigin),
		firstReportOrigin.Source().Kind(cli.InputKindEnvironment),
		secondReportOrigin.Source().Kind(cli.InputKindEnvironment),
		diagnostic.RepairCount(0),
	}
	failureReport.Require(t, expectations...)
	overlayRequest := cli.InspectionRequest{
		Args: []string{"approach", "earth"},
		Env: cli.Env{{
			Name:  "FIRST",
			Value: "one",
		}, {
			Name:  "SECOND",
			Value: "two",
		}},
	}
	overlay := clitest.Inspect(ctx, app, overlayRequest)
	inspectionExpectations4 := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidValue).Present()),
		clitest.Command("approach").Environment("FIRST").Exists(),
		clitest.Command("approach").Environment("SECOND").Exists(),
	}
	overlay.Require(t, inspectionExpectations4...)

	truncatedInspection := diagnosticTruncatedInspection(t)
	truncatedInspection.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()), clitest.Command("approach").EnvironmentInputsExactly(first, second))
}

// A sensitive response file is a real producer of a sensitive InputSource and
// a sensitive child InputOrigin. The diagnostic that rejects its token carries
// that source, so positive identity and property facts are observable while a
// mismatch must withhold the protected source/origin detail.
func TestSensitiveResponseSourceAndOriginFacts(t *testing.T) {
	t.Parallel()

	proof, report, diagnostic := sensitiveResponseRejection(t)
	if diagnostic.InputSource == (cli.InputSourceID{}) {
		t.Fatalf("sensitive rejection lacks an input source: %+v", diagnostic)
	}
	source := report.Sources[diagnostic.InputSource]
	if source.Kind != cli.InputKindResponseFile {
		t.Fatalf("sensitive rejection source premise (check 1): source.Kind = %v, want %v", source.Kind, cli.InputKindResponseFile)
	}
	if !source.Sensitive {
		t.Fatal("sensitive rejection source premise (check 2): source.Sensitive = false, want true")
	}

	var originID cli.InputOriginID
	for _, id := range diagnostic.Origins {
		origin, ok := report.Origins[id]
		if ok && origin.Span.Source == diagnostic.InputSource {
			originID = id
			break
		}
	}
	if originID == (cli.InputOriginID{}) {
		t.Fatalf("sensitive rejection lacks its response origin: %+v", diagnostic.Origins)
	}
	origin := report.Origins[originID]
	if !origin.Sensitive {
		t.Fatal("sensitive response origin premise (check 1): origin.Sensitive = false, want true")
	}
	if len(origin.Parents) != 1 {
		t.Fatalf("sensitive response origin premise (check 2): len(origin.Parents) = %d, want %d", len(origin.Parents), 1)
	}

	parent := report.Origins[origin.Parents[0]]
	if parent.Sensitive {
		t.Fatalf("response include parent was unexpectedly sensitive: %+v", parent)
	}
	var argumentSourceID cli.InputSourceID
	for id, candidate := range report.Sources {
		if candidate.Kind == cli.InputKindArguments {
			argumentSourceID = id
			break
		}
	}
	if argumentSourceID == (cli.InputSourceID{}) || argumentSourceID == diagnostic.InputSource {
		t.Fatalf("sensitive rejection lacks a distinct argument source: %+v", report.Sources)
	}

	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidValue).Present()),
		clitest.DiagnosticAt(0).InputSource(clitest.InputSourceByID(diagnostic.InputSource)),
		clitest.InputSourceByID(diagnostic.InputSource).Present(),
		clitest.InputSourceByID(diagnostic.InputSource).Kind(cli.InputKindResponseFile),
		clitest.InputSourceByID(diagnostic.InputSource).Sensitive(),
		clitest.InputSourceByID(diagnostic.InputSource).Key("private-response-source"),
		clitest.InputSourceByID(diagnostic.InputSource).Location("private-response-location"),
		clitest.InputOriginByID(originID).Present(),
		clitest.InputOriginByID(originID).Sensitive(),
		clitest.InputOriginByID(originID).Source().Kind(cli.InputKindResponseFile),
		clitest.InputOriginByID(originID).Span(origin.Span),
		clitest.InputOriginByID(originID).ParentsExactly(clitest.InputOriginByID(origin.Parents[0])),
		clitest.DiagnosticAt(0).OriginsExactly(clitest.InputOriginByID(originID)),
		clitest.InputOriginByID(origin.Parents[0]).Present(),
		clitest.InputSourceByID(argumentSourceID).Present(),
	}
	proof.Require(t, inspectionExpectations...)
}

func sensitiveResponseRejection(t *testing.T) (clitest.InspectionResult, cli.Inspection, cli.Diagnostic) {
	t.Helper()
	type configuration struct{ Code string }
	parse := func(context.Context, []string) (string, error) {
		span2 := cli.Rejection.At(0, 0, 2)
		message := cli.Rejection.Message("dock-code", "invalid dock code", span2)
		return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
	}
	format := func(value string) []string { return []string{value} }
	language := cli.TokenLanguage[string]{
		Name:   "dock-code",
		Count:  cli.Count.Exactly(1),
		Parse:  parse,
		Format: format,
	}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Dialect.ResponseFiles(true)
			code := root.Values.String(&root.Config.Code)
			root.Flags.Tokens(code, language).Long("code")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	load := func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
		response := cli.ResponseFile{
			Key:       "private-response-source",
			Revision:  cli.Revision("r1"),
			Location:  "private-response-location",
			Content:   []byte("--code ZZ"),
			Sensitive: true,
		}
		return response, nil
	}
	request := cli.InspectionRequest{
		Args: []string{"@resp"},
		ResponseFiles: cli.ResponseFileAccess{
			Load: load,
		},
	}
	proof := clitest.Inspect(ctx, app, request)
	report, err := proof.Inspection()
	if err == nil {
		t.Fatal("sensitive response rejection premise (check 1): err is nil, want non-nil")
	}
	if len(report.Diagnostics) != 1 {
		t.Fatalf("sensitive response rejection premise (check 2): len(report.Diagnostics) = %d, want %d", len(report.Diagnostics), 1)
	}

	return proof, report, report.Diagnostics[0]
}

func diagnosticInputApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct {
		Target   string
		Reckless bool
		Mode     string
	}
	definition := cli.Definition[struct{}]{
		Name:    "alienctl",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			command := cli.Command[configuration]{
				Name: "approach",
				Declare: func(child *cli.CommandBuilder[configuration]) {
					child.Arguments.String(&child.Config.Target, "target")
					reckless := child.Flags.Bool(&child.Config.Reckless).Occurrences(cli.Count.Optional())
					reckless.Long("reckless")
					mode := child.Values.String(&child.Config.Mode)
					child.Values.Environment(mode, "APPROACH_MODE")
					child.Values.Environment(mode, "FIRST")
					child.Values.Environment(mode, "SECOND")
				},
			}
			root.Subcommands.Command(command)
		},
	}
	return clitest.Compile(t, definition)
}

func diagnosticResponseFileInspection(t *testing.T) clitest.InspectionResult {
	t.Helper()
	type configuration struct{ Count int }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Dialect.ResponseFiles(true)
			root.Flags.Int(&root.Config.Count).Long("count")
		},
	}
	app := clitest.Compile(t, definition)
	load := func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
		response := cli.ResponseFile{
			Key:      "response-input",
			Revision: cli.Revision("r1"),
			Location: "response-location",
			Content:  []byte("--count 7"),
		}
		return response, nil
	}
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"@resp"},
		ResponseFiles: cli.ResponseFileAccess{
			Load: load,
		},
	}
	return clitest.Inspect(ctx, app, request)
}

func diagnosticTruncatedInspection(t *testing.T) clitest.InspectionResult {
	t.Helper()
	type configuration struct {
		A, B bool
		Path string
	}
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			command := cli.Command[configuration]{
				Name: "approach",
				Declare: func(child *cli.CommandBuilder[configuration]) {
					child.Flags.Bool(&child.Config.A).Occurrences(cli.Count.OneOrMore()).Long("required-a")
					child.Flags.Bool(&child.Config.B).Occurrences(cli.Count.OneOrMore()).Long("required-b")
					path := child.Values.String(&child.Config.Path)
					child.Values.Environment(path, "FIRST")
					child.Values.Environment(path, "SECOND")
				},
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"approach"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	result := clitest.Inspect(ctx, app, request)
	observed, err := result.Inspection()
	if err == nil {
		t.Fatal("expected genuinely truncated diagnostics (check 1): err is nil, want non-nil")
	}
	if !observed.Truncated {
		t.Fatal("expected genuinely truncated diagnostics (check 2): observed.Truncated = false, want true")
	}

	return result
}

// Empty acquisition and acquisition not started are different facts.
func TestTokenAcquisitionEmptyAndEarlyRejection(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		early bool
	}{
		{name: "empty", early: false},
		{name: "early", early: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			run := func(context.Context, *struct{}) error { return nil }
			definition := cli.Definition[struct{}]{
				Name: "tool",
				Help: cli.HelpConfig{
					Disabled: true,
				},
				ShellCompletion: cli.ShellCompletion{
					Disabled: true,
				},
				Run: run,
			}
			app := clitest.Compile(t, definition)
			request := cli.InspectionRequest{}
			if tc.early {
				request.Limits.Diagnostics = -1
			}
			ctx := t.Context()
			result := clitest.Inspect(ctx, app, request)
			i, err := result.Inspection()
			if i.Truncated {
				t.Fatal("unexpected token premise (check 1): i.Truncated = true, want false")
			}
			if len(i.Tokens) != 0 {
				t.Fatal("unexpected token premise (check 2): len(i.Tokens) != 0 = true, want false")
			}

			if tc.early {
				if err == nil {
					t.Fatal("invalid early rejection (check 1): err is nil, want non-nil")
				}
				if len(i.Commands) != 0 {
					t.Fatalf("invalid early rejection (check 2): len(i.Commands) = %d, want %d", len(i.Commands), 0)
				}
				if len(cli.Diagnostics(err).Diagnostics) == 0 {
					t.Fatal("invalid early rejection (check 3): len(cli.Diagnostics(err).Diagnostics) == 0 = true, want false")
				}
				result.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()))
				return
			}
			if err != nil {
				t.Fatal("invalid completed empty acquisition (check 1): err is non-nil, want nil")
			}
			if i.Status != cli.InspectionStatusReady {
				t.Fatalf("invalid completed empty acquisition (check 2): i.Status = %v, want %v", i.Status, cli.InspectionStatusReady)
			}
		})
	}
}

// A truncated Inspection retains the token prefix it observed. A property of a
// retained token remains provable.
func TestTruncatedInspectionRetainsObservedTokenPrefix(t *testing.T) {
	t.Parallel()

	truncated := boundedTokenInspection(t, true)
	truncatedReport, truncatedErr := truncated.Inspection()
	if truncatedErr == nil {
		t.Fatal("invalid truncated token premise (check 1): truncatedErr is nil, want non-nil")
	}
	if !truncatedReport.Truncated {
		t.Fatal("invalid truncated token premise (check 2): truncatedReport.Truncated = false, want true")
	}
	if len(truncatedReport.Tokens) < 2 {
		t.Fatal("invalid truncated token premise (check 3): len(truncatedReport.Tokens) < 2 = true, want false")
	}

	if truncatedReport.Tokens[0].Text != "--old" || truncatedReport.Tokens[0].Role != cli.TokenRoleFlag {
		t.Fatalf("invalid retained token premise: %+v", truncatedReport.Tokens[0])
	}
	missing := len(truncatedReport.Tokens)

	complete := boundedTokenInspection(t, false)
	completeReport, completeErr := complete.Inspection()
	if completeErr == nil {
		t.Fatal("invalid complete token premise (check 1): completeErr is nil, want non-nil")
	}
	if completeReport.Truncated {
		t.Fatal("invalid complete token premise (check 2): completeReport.Truncated = true, want false")
	}
	if len(completeReport.Tokens) != missing {
		t.Fatal("invalid complete token premise (check 3): len(completeReport.Tokens) != missing = true, want false")
	}

	prerequisite := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	inspectionExpectations := []clitest.InspectionExpectation{
		prerequisite,
		clitest.TokenAt(0).Text("--old"),
		clitest.TokenAt(0).Role(cli.TokenRoleFlag),
	}
	truncated.Require(t, inspectionExpectations...)
	complete.Require(t, prerequisite)
}

func boundedTokenInspection(t *testing.T, truncated bool) clitest.InspectionResult {
	t.Helper()

	type configuration struct {
		A, B bool
		Old  string
	}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Release: cli.Release.SemVer("2.0.0"),
		Run:     run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Flags.Bool(&root.Config.A).Occurrences(cli.Count.OneOrMore()).Long("required-a")
			root.Flags.Bool(&root.Config.B).Occurrences(cli.Count.OneOrMore()).Long("required-b")
			root.Flags.String(&root.Config.Old).Long("old").Release(cli.ReleaseLifecycle{
				IntroducedIn: "1.0.0",
				DeprecatedIn: "2.0.0",
			})
		},
	}
	request := cli.InspectionRequest{
		Args: []string{"--old", "value"},
	}
	if truncated {
		request.Limits = cli.AnalysisLimits{
			Diagnostics: 1,
		}
	}
	ctx := t.Context()
	app := clitest.Compile(t, definition)
	return clitest.Inspect(ctx, app, request)
}

func TestInputSourceShortcutIdentity(t *testing.T) {
	t.Parallel()

	proof, sourceID, shortcut := shortcutInspection(t)
	proof.Require(t, clitest.InputSourceByID(sourceID).CommandShortcut(clitest.CommandEntryByID(shortcut)))
}

func shortcutInspection(t *testing.T) (clitest.InspectionResult, cli.InputSourceID, cli.CommandEntryID) {
	t.Helper()
	type childConfig struct{ Value string }
	definition := cli.Definition[struct{}]{
		Name: "def-shortcut",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			run := func(context.Context, *childConfig) error { return nil }
			command := cli.Command[childConfig]{
				Name: "child",
				Run:  run,
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					child.Flags.String(&child.Config.Value).Long("value")
					child.Shortcut(cli.CommandShortcut{
						Name: "quick",
						Args: []string{"--value", "x"},
					})
				},
			}
			root.Subcommands.Command(command)
		},
	}
	ctx := t.Context()
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"quick"},
	}
	proof := clitest.Inspect(ctx, app, request)
	raw, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid shortcut inspection premise (check 1): err is non-nil, want nil")
	}
	if raw.Truncated {
		t.Fatal("invalid shortcut inspection premise (check 2): raw.Truncated = true, want false")
	}

	for id, source := range raw.Sources {
		if source.CommandShortcut != 0 {
			return proof, id, source.CommandShortcut
		}
	}
	t.Fatal("fixture did not produce a shortcut source")
	return clitest.InspectionResult{}, cli.InputSourceID{}, 0
}

// Observed source membership does not close Diagnostic discovery. Inspection
// also owns token coordinates, which its report projection does not expose.
func TestObservedInputSourceCollectionPreservesInspectionAuthority(t *testing.T) {
	t.Parallel()
	type config struct{ First, Second int }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			parse := func(text string) (int, error) {
				value, err := strconv.Atoi(text)
				if err != nil {
					rejectionSpan := cli.Rejection.At(0, 0, len(text))
					message := cli.Rejection.Message("number", "invalid number", rejectionSpan)
					return 0, message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
				}
				return value, nil
			}
			codec := cli.ValueCodec[int]{
				Name:     "number",
				Parse:    parse,
				Format:   strconv.Itoa,
				Snapshot: cli.Value.Assign[int](),
			}
			root.Flags.Value(&root.Config.First, codec).Long("first")
			root.Flags.Value(&root.Config.Second, codec).Long("second")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--first", "bad", "--second", "bad"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, request)
	inspection, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid truncated diagnostic premise (check 1): err is nil, want non-nil")
	}
	if !inspection.Truncated {
		t.Fatal("invalid truncated diagnostic premise (check 2): inspection.Truncated = false, want true")
	}
	if len(inspection.Diagnostics) != 1 {
		t.Fatalf("invalid truncated diagnostic premise (check 3): len(inspection.Diagnostics) = %d, want %d", len(inspection.Diagnostics), 1)
	}

	diagnostic := inspection.Diagnostics[0]
	if diagnostic.Code != cli.DiagnosticInvalidValue {
		t.Fatalf("invalid argument rejection premise (check 1): diagnostic.Code = %v, want %v", diagnostic.Code, cli.DiagnosticInvalidValue)
	}
	if diagnostic.Span == nil {
		t.Fatal("invalid argument rejection premise (check 2): diagnostic.Span is nil, want non-nil")
	}

	sourceID := diagnostic.Span.Source
	if sourceID == (cli.InputSourceID{}) || inspection.Sources[sourceID].Kind != cli.InputKindArguments {
		t.Fatalf("invalid source premise: %+v", inspection.Sources)
	}
	var arguments int
	for _, source := range inspection.Sources {
		if source.Kind == cli.InputKindArguments {
			arguments++
		}
	}
	if arguments != 1 {
		t.Fatal("invalid observed input premise: arguments (check 1): arguments != 1 = true, want false")
	}
	if len(inspection.Tokens) < 2 {
		t.Fatal("invalid observed input premise: arguments (check 2): len(inspection.Tokens) < 2 = true, want false")
	}

	origin, exists := inspection.Origins[inspection.Tokens[1].Origin]
	if !exists || origin.Span.Source != sourceID {
		t.Fatalf("token origin did not establish argument source: %+v", origin)
	}
	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	named := clitest.Diagnostic(cli.DiagnosticInvalidValue).SpanSource()
	inspectionExpectations := []clitest.InspectionExpectation{
		failure,
		clitest.InspectionObservedInputSourcesExactly(cli.InputKindArguments, clitest.InputSourceByID(sourceID)),
		clitest.InspectionObservedInputSourcesExactly(cli.InputKindArguments, clitest.InputSource(cli.InputKindArguments)),
		clitest.InspectionObservedInputSourcesExactly(cli.InputKindArguments, clitest.DiagnosticAt(0).SpanSource()),
		clitest.InspectionObservedInputSourcesExactly(cli.InputKindArguments, clitest.TokenAt(1).Origin().Source()),
	}
	proof.Require(t, inspectionExpectations...)
	completeRequest := cli.InspectionRequest{
		Args: []string{"--first", "bad", "--second", "2"},
	}
	complete := clitest.Inspect(ctx, app, completeRequest)
	completeArtifact, err := complete.Inspection()
	if err == nil {
		t.Fatal("invalid complete diagnostic source premise (check 1): err is nil, want non-nil")
	}
	if completeArtifact.Truncated {
		t.Fatal("invalid complete diagnostic source premise (check 2): completeArtifact.Truncated = true, want false")
	}
	if len(completeArtifact.Diagnostics) != 1 {
		t.Fatalf("invalid complete diagnostic source premise (check 3): len(completeArtifact.Diagnostics) = %d, want %d", len(completeArtifact.Diagnostics), 1)
	}
	if completeArtifact.Diagnostics[0].Span == nil {
		t.Fatal("invalid complete diagnostic source premise (check 4): completeArtifact.Diagnostics[0].Span is nil, want non-nil")
	}

	complete.Require(t, failure, clitest.InspectionObservedInputSourcesExactly(cli.InputKindArguments, named))
}

// Real response-file expansion creates parent/child origin identities and a
// value candidate. The test uses only those publicly produced coordinates.
func proofInputOrigins(t *testing.T) (clitest.InspectionResult, cli.InputOriginID, cli.ValueCandidateID, cli.InputOriginID) {
	t.Helper()
	type config struct{ Count int }
	definition := cli.Definition[config]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			root.Flags.Int(&root.Config.Count).Long("count")
		},
	}
	app := clitest.Compile(t, definition)
	load := func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
		response := cli.ResponseFile{
			Key:      "response-input",
			Revision: cli.Revision("r1"),
			Content:  []byte("--count 7"),
		}
		return response, nil
	}
	request := cli.InspectionRequest{
		Args: []string{"@input"},
		ResponseFiles: cli.ResponseFileAccess{
			Load: load,
		},
	}
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, request)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatal("expected a CLI-produced response-file candidate and parent origin (check 1): err is non-nil, want nil")
	}
	if len(inspection.ValueCandidates) != 1 {
		t.Fatal("expected a CLI-produced response-file candidate and parent origin (check 2): len(inspection.ValueCandidates) != 1 = true, want false")
	}
	if len(inspection.Origins) < 2 {
		t.Fatal("expected a CLI-produced response-file candidate and parent origin (check 3): len(inspection.Origins) < 2 = true, want false")
	}

	var candidateID cli.ValueCandidateID
	for id := range inspection.ValueCandidates {
		candidateID = id
	}
	var child, parent cli.InputOriginID
	for id, origin := range inspection.Origins {
		if len(origin.Parents) > 0 {
			child, parent = id, origin.Parents[0]
			break
		}
	}
	if child == (cli.InputOriginID{}) || parent == (cli.InputOriginID{}) {
		t.Fatalf("expected a nonzero parent/child origin relation: %+v", inspection.Origins)
	}
	return proof, child, candidateID, parent
}

func TestProofResponseOriginGraphAndKnownID(t *testing.T) {
	t.Parallel()
	proof, child, _, parent := proofInputOrigins(t)
	expectations := []clitest.InspectionExpectation{
		clitest.InputOriginByID(child).Present(),
		clitest.InputOriginByID(child).ParentsExactly(clitest.InputOriginByID(parent)),
		clitest.InputOriginByID(child).ParentsExactly(clitest.InputOriginByID(child).ParentAt(0)),
	}
	proof.Require(t, expectations...)
}

func TestPublicEmptyAndProtectedRedactedRawInput(t *testing.T) {
	t.Parallel()
	type config struct {
		Public, Secret string
		Tags           []string
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Public).Long("public")
			root.Flags.ValueFor(root.Values.String(&root.Config.Secret).Sensitive()).Long("secret")
			root.Flags.ValueFor(root.Values.Sequence(&root.Config.Tags, cli.Value.String()).Sensitive()).Long("tag")
		},
	}
	app := clitest.Compile(t, definition)
	const scalar = "protected-raw-scalar"
	const element = "protected-raw-element"
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--public", "", "--secret", scalar, "--tag", element},
	}
	proof := clitest.Inspect(ctx, app, request)
	i, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid raw-input premise: status (check 1): err is non-nil, want nil")
	}
	if i.Truncated {
		t.Fatal("invalid raw-input premise: status (check 2): i.Truncated = true, want false")
	}
	if i.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid raw-input premise: status (check 3): i.Status = %v, want %v", i.Status, cli.InspectionStatusReady)
	}
	if len(i.Tokens) != 6 {
		t.Fatal("invalid raw-input premise: status (check 4): len(i.Tokens) != 6 = true, want false")
	}
	if i.Tokens[1].Redacted {
		t.Fatal("invalid raw-input premise: status (check 5): i.Tokens[1].Redacted = true, want false")
	}
	if i.Tokens[1].Text != "" {
		t.Fatal("invalid raw-input premise: status (check 6): i.Tokens[1].Text != \"\" = true, want false")
	}
	if !i.Tokens[3].Redacted {
		t.Fatal("invalid raw-input premise: status (check 7): i.Tokens[3].Redacted = false, want true")
	}
	if !i.Tokens[5].Redacted {
		t.Fatal("invalid raw-input premise: status (check 8): i.Tokens[5].Redacted = false, want true")
	}

	root := clitest.RootCommand()
	public := root.Flag("--public").Value().CandidateAt(0)
	secret := root.Flag("--secret").Value().CandidateAt(0)
	expectations := []clitest.InspectionExpectation{
		clitest.TokenAt(1).Text(""),
		public.InputText(""),
		secret.InputRedacted(),
		clitest.TokenAt(3).Redacted(),
		clitest.TokenAt(5).Redacted(),
	}
	proof.Require(t, expectations...)
}

func TestTokenOwnershipRetainsProducerCoordinates(t *testing.T) {
	t.Parallel()
	type config struct {
		Tags   []string
		Number int
		Secret string
	}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			run := func(context.Context, *config) error { return nil }
			command := cli.Command[config]{
				Name: "serve",
				Run:  run,
				Declare: func(child *cli.CommandBuilder[config]) {
					child.Flags.Strings(&child.Config.Tags).Occurrences(cli.Count.ZeroOrMore()).ValuesPerOccurrence(cli.Count.Exactly(3)).Long("tag")
					child.Flags.Int(&child.Config.Number).Long("number")
					child.Flags.ValueFor(child.Values.String(&child.Config.Secret).Sensitive()).Long("secret")
				},
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.Command("serve")
	tag := root.Flag("--tag")
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"serve", "--tag", "a", "b", "c", "--tag", "d", "e", "two"},
	}
	proof := clitest.Inspect(ctx, app, request)
	observed, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid token premise (check 1): err is non-nil, want nil")
	}
	if len(observed.Tokens) != 9 {
		t.Fatal("invalid token premise (check 2): len(observed.Tokens) != 9 = true, want false")
	}

	last := observed.Tokens[8]
	if last.Role != cli.TokenRoleFlagValue {
		t.Fatal("invalid token ownership premise (check 1): last.Role != cli.TokenRoleFlagValue = true, want false")
	}
	if last.Text != "two" {
		t.Fatal("invalid token ownership premise (check 2): last.Text != \"two\" = true, want false")
	}
	if last.OccurrenceIndex != 1 {
		t.Fatalf("invalid token ownership premise (check 3): last.OccurrenceIndex = %v, want %v", last.OccurrenceIndex, 1)
	}
	if last.ElementIndex != 2 {
		t.Fatalf("invalid token ownership premise (check 4): last.ElementIndex = %v, want %v", last.ElementIndex, 2)
	}
	if last.DelegatedIndex != -1 {
		t.Fatal("invalid token ownership premise (check 5): last.DelegatedIndex != -1 = true, want false")
	}
	if last.Declaration.Kind != cli.DeclarationKindFlagSpelling {
		t.Fatalf("invalid token ownership premise (check 6): last.Declaration.Kind = %v, want %v", last.Declaration.Kind, cli.DeclarationKindFlagSpelling)
	}
	if observed.Tokens[5].Match != cli.NameMatchKindExact {
		t.Fatal("invalid token ownership premise (check 7): observed.Tokens[5].Match != cli.NameMatchKindExact = true, want false")
	}

	token := clitest.TokenAt(8)
	// The public TokenOwner grammar also accepts FlagByID, but the accepted
	// producer publishes flag tokens with a FlagSpelling declaration, never a
	// bare Flag declaration. Keep the raw premise so a future producer change
	// prompts a positive FlagByID owner control instead of silently passing.
	for _, observedToken := range observed.Tokens {
		if observedToken.Declaration.Kind == cli.DeclarationKindFlag {
			t.Fatal("producer now publishes a bare Flag declaration token; add the FlagByID token-owner positive")
		}
	}
	expectations := []clitest.InspectionExpectation{
		token.Text("two"),
		token.Role(cli.TokenRoleFlagValue),
		token.OwnedBy(root),
		token.OwnedBy(tag.Spelling("--tag")),
		token.OwnedBy(tag.Value()),
		token.MatchedSpelling("--tag"),
		clitest.TokenAt(5).Match(cli.NameMatchKindExact),
		token.FlagValueForm(cli.FlagValueFormSeparate),
		token.OccurrenceIndex(1),
		token.ElementIndex(2),
		token.DelegatedIndex(-1),
	}
	proof.Require(t, expectations...)
	invalidRequest := cli.InspectionRequest{
		Args: []string{"serve", "--unknown"},
	}
	invalid := clitest.Inspect(ctx, app, invalidRequest)
	invalidObserved, err := invalid.Inspection()
	if err == nil {
		t.Fatal("invalid rejection premise (check 1): err is nil, want non-nil")
	}
	if len(invalidObserved.Tokens) != 2 {
		t.Fatal("invalid rejection premise (check 2): len(invalidObserved.Tokens) != 2 = true, want false")
	}

	rejected := clitest.TokenAt(1)
	invalid.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()), rejected.RejectedWith(cli.DiagnosticUnknownFlag))
	protectedRequest := cli.InspectionRequest{
		Args: []string{"serve", "--secret", "token-observed-secret"},
	}
	protected := clitest.Inspect(ctx, app, protectedRequest)
	protectedArtifact, err := protected.Inspection()
	if err != nil {
		t.Fatal("invalid protected token premise: count (check 1): err is non-nil, want nil")
	}
	if len(protectedArtifact.Tokens) != 3 {
		t.Fatal("invalid protected token premise: count (check 2): len(protectedArtifact.Tokens) != 3 = true, want false")
	}
	if !protectedArtifact.Tokens[2].Redacted {
		t.Fatal("invalid protected token premise: count (check 3): protectedArtifact.Tokens[2].Redacted = false, want true")
	}
	if protectedArtifact.Tokens[2].Text != "" {
		t.Fatal("invalid protected token premise: count (check 4): protectedArtifact.Tokens[2].Text != \"\" = true, want false")
	}

	protectedToken := clitest.TokenAt(2)
	protected.Require(t, protectedToken.Redacted(), protectedToken.Role(cli.TokenRoleFlagValue), protectedToken.OwnedBy(root.Flag("--secret").Spelling("--secret")))
}

// Every supported produced token-owner kind resolves through its exact public
// identity. Action entries and argument terms are the two owner families not
// covered by the command/flag/spelling/destination fixture above.
func TestTokenOwnerResolvesActionEntryAndArgumentTerm(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Arguments.String(&root.Config.Value, "value")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--help"},
	}
	help := clitest.Inspect(ctx, app, request)
	helpInspection, err := help.Inspection()
	if err != nil {
		t.Fatalf("help action inspection: %v", err)
	}
	var actionFound bool
	for index, token := range helpInspection.Tokens {
		if token.Declaration.Kind != cli.DeclarationKindActionEntry || token.Declaration.ActionEntry == 0 {
			continue
		}
		actionFound = true
		help.Require(t, clitest.TokenAt(index).OwnedBy(clitest.ActionEntryByID(token.Declaration.ActionEntry)))
	}
	if !actionFound {
		t.Fatal("help invocation did not produce an action-entry owned token")
	}
	argumentRequest := cli.InspectionRequest{
		Args: []string{"value"},
	}
	argument := clitest.Inspect(ctx, app, argumentRequest)
	argumentInspection, err := argument.Inspection()
	if err != nil {
		t.Fatalf("argument inspection: %v", err)
	}
	var termFound bool
	for index, token := range argumentInspection.Tokens {
		if token.Declaration.Kind != cli.DeclarationKindArgumentTerm || token.Declaration.ArgumentTerm == 0 {
			continue
		}
		termFound = true
		argument.Require(t, clitest.TokenAt(index).OwnedBy(clitest.ArgumentTermByID(token.Declaration.ArgumentTerm)))
	}
	if !termFound {
		t.Fatal("positional invocation did not produce an argument-term owned token")
	}
}
