package clitest_test

import (
	"context"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A diagnostic limit does not invalidate a published domain use or a closed catalog.
func TestObservedDomainCollectionPreservesDestinationAuthority(t *testing.T) {
	t.Parallel()
	type config struct {
		Mode          string
		First, Second int
	}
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
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) { b.Value("one", "typed-one") })
			root.Flags.Value(&root.Config.Mode, domain).Long("mode")
			root.Flags.Int(&root.Config.First).Long("first")
			root.Flags.Int(&root.Config.Second).Long("second")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--mode", "one", "--first", "bad", "--second", "bad"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, request)
	inspection, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid truncated domain premise: error (check 1): err is nil, want non-nil")
	}
	if !inspection.Truncated {
		t.Fatal("invalid truncated domain premise: error (check 2): inspection.Truncated = false, want true")
	}
	if len(inspection.Diagnostics) != 1 {
		t.Fatalf("invalid truncated domain premise: error (check 3): len(inspection.Diagnostics) = %d, want %d", len(inspection.Diagnostics), 1)
	}
	if len(inspection.ValueDomains) != 1 {
		t.Fatal("invalid truncated domain premise: error (check 4): len(inspection.ValueDomains) != 1 = true, want false")
	}

	schema := app.Schema()
	values := schema.Commands[schema.Root].Values
	if len(values) != 3 {
		t.Fatal("unexpected domain identity or uses (check 1): len(values) != 3 = true, want false")
	}
	if len(inspection.ValueDomains[0].Uses) != 1 {
		t.Fatal("unexpected domain identity or uses (check 2): len(inspection.ValueDomains[0].Uses) != 1 = true, want false")
	}
	if inspection.ValueDomains[0].Uses[0].Destination != values[0] {
		t.Fatal("unexpected domain identity or uses (check 3): inspection.ValueDomains[0].Uses[0].Destination != values[0] = true, want false")
	}
	if inspection.ValueDomains[0].Uses[0].Kind != cli.ValueDomainUseDestination {
		t.Fatalf("unexpected domain identity or uses (check 4): inspection.ValueDomains[0].Uses[0].Kind = %v, want %v", inspection.ValueDomains[0].Uses[0].Kind, cli.ValueDomainUseDestination)
	}

	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	root := clitest.RootCommand()
	named := root.Flag("--mode").Value().Domain(cli.ValueDomainUseDestination)
	direct := clitest.ValueByID(values[0]).Domain(cli.ValueDomainUseDestination)
	expectations := []clitest.InspectionExpectation{
		failure,
		named.Exists(),
		clitest.InspectionObservedValueDomainsExactly(named),
		clitest.InspectionObservedValueDomainsExactly(direct),
	}
	proof.Require(t, expectations...)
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

// Closing the returned target slice does not close the item namespace.
func TestObservedCompletionTargetsPreserveItemAuthority(t *testing.T) {
	t.Parallel()
	partial := groupedCompletionProof(t, 1)
	artifact, err := partial.Completion()
	if err != nil {
		t.Fatal("invalid target relationship premise (check 1): err is non-nil, want nil")
	}
	if !artifact.Truncated {
		t.Fatal("invalid target relationship premise (check 2): artifact.Truncated = false, want true")
	}
	if len(artifact.Items) != 1 {
		t.Fatalf("invalid target relationship premise (check 3): len(artifact.Items) = %d, want %d", len(artifact.Items), 1)
	}
	if artifact.Items[0].Value != "alpha" {
		t.Fatal("invalid target relationship premise (check 4): artifact.Items[0].Value != \"alpha\" = true, want false")
	}
	if len(artifact.Items[0].TargetIndexes) != 1 {
		t.Fatalf("invalid target relationship premise (check 5): len(artifact.Items[0].TargetIndexes) = %d, want %d", len(artifact.Items[0].TargetIndexes), 1)
	}
	if artifact.Items[0].TargetIndexes[0] != 0 {
		t.Fatal("invalid target relationship premise (check 6): artifact.Items[0].TargetIndexes[0] != 0 = true, want false")
	}
	if len(artifact.Targets) != 1 {
		t.Fatalf("invalid target relationship premise (check 7): len(artifact.Targets) = %d, want %d", len(artifact.Targets), 1)
	}
	if artifact.Targets[0].Kind != cli.CompletionTargetFlagValue {
		t.Fatalf("invalid target relationship premise (check 8): artifact.Targets[0].Kind = %v, want %v", artifact.Targets[0].Kind, cli.CompletionTargetFlagValue)
	}

	named := clitest.CompletionItem("alpha").TargetAt(0)
	expectations := []clitest.CompletionExpectation{
		clitest.CompletionObservedTargetsExactly(clitest.CompletionItemAt(0).TargetAt(0)),
		clitest.CompletionObservedTargetsExactly(clitest.CompletionTarget(cli.CompletionTargetFlagValue)),
		clitest.CompletionObservedTargetsExactly(clitest.CompletionTargetAt(0)),
	}
	partial.Require(t, expectations...)
	complete := groupedCompletionProof(t, 0)
	full, err := complete.Completion()
	if err != nil {
		t.Fatal("invalid complete target premise (check 1): err is non-nil, want nil")
	}
	if full.Partial {
		t.Fatal("invalid complete target premise (check 2): full.Partial = true, want false")
	}
	if full.Truncated {
		t.Fatal("invalid complete target premise (check 3): full.Truncated = true, want false")
	}
	if len(full.Items) != 2 {
		t.Fatalf("invalid complete target premise (check 4): len(full.Items) = %d, want %d", len(full.Items), 2)
	}
	if len(full.Targets) != 1 {
		t.Fatalf("invalid complete target premise (check 5): len(full.Targets) = %d, want %d", len(full.Targets), 1)
	}

	complete.Require(t, clitest.CompletionObservedTargetsExactly(named))
}
