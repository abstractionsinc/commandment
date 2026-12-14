package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func groupedCompletionProof(t *testing.T, limit int) clitest.CompletionResult {
	t.Helper()
	type configuration struct{ Value string }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			complete := func(context.Context, *configuration, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value:   "alpha",
						GroupID: "group",
					}, {
						Value:   "beta",
						GroupID: "group",
					}},
					Groups: []cli.CompletionGroup{{
						ID:    "group",
						Label: "Group",
					}},
				}
				return contribution, nil
			}
			flag := root.Flags.String(&root.Config.Value)
			completion := flag.CompleteBy(complete)
			completion.Long("value")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{"--value", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Groups: true,
			},
		},
		Limit: limit,
	}
	result := clitest.Complete(ctx, app, request)
	return result
}

func TestIncompleteCompletionCollectionAuthority(t *testing.T) {
	t.Parallel()
	complete := groupedCompletionProof(t, 0)
	full, err := complete.Completion()
	if err != nil {
		t.Fatal("invalid complete premise (check 1): err is non-nil, want nil")
	}
	if full.Partial {
		t.Fatal("invalid complete premise (check 2): full.Partial = true, want false")
	}
	if full.Truncated {
		t.Fatal("invalid complete premise (check 3): full.Truncated = true, want false")
	}
	if len(full.Items) != 2 {
		t.Fatalf("invalid complete premise (check 4): len(full.Items) = %d, want %d", len(full.Items), 2)
	}
	if len(full.Groups) != 1 {
		t.Fatalf("invalid complete premise (check 5): len(full.Groups) = %d, want %d", len(full.Groups), 1)
	}
	if len(full.Targets) != 1 {
		t.Fatalf("invalid complete premise (check 6): len(full.Targets) = %d, want %d", len(full.Targets), 1)
	}

	partial := groupedCompletionProof(t, 1)
	observed, err := partial.Completion()
	if err != nil {
		t.Fatal("invalid truncated premise (check 1): err is non-nil, want nil")
	}
	if !observed.Truncated {
		t.Fatal("invalid truncated premise (check 2): observed.Truncated = false, want true")
	}
	if len(observed.Items) != 1 {
		t.Fatalf("invalid truncated premise (check 3): len(observed.Items) = %d, want %d", len(observed.Items), 1)
	}
	if observed.Items[0].Value != "alpha" {
		t.Fatal("invalid truncated premise (check 4): observed.Items[0].Value != \"alpha\" = true, want false")
	}
	if len(observed.Groups) != 1 {
		t.Fatalf("invalid truncated premise (check 5): len(observed.Groups) = %d, want %d", len(observed.Groups), 1)
	}
	if observed.Groups[0].ID != "group" {
		t.Fatal("invalid truncated premise (check 6): observed.Groups[0].ID != \"group\" = true, want false")
	}
	if len(observed.Targets) != 1 {
		t.Fatalf("invalid truncated premise (check 7): len(observed.Targets) = %d, want %d", len(observed.Targets), 1)
	}
	if observed.Targets[0].Kind != cli.CompletionTargetFlagValue {
		t.Fatalf("invalid truncated premise (check 8): observed.Targets[0].Kind = %v, want %v", observed.Targets[0].Kind, cli.CompletionTargetFlagValue)
	}

	item := clitest.CompletionItem("alpha")
	group := clitest.CompletionGroup("group")
	target := clitest.CompletionTarget(cli.CompletionTargetFlagValue)
	expectations := []clitest.CompletionExpectation{
		clitest.CompletionNotPartial(),
		clitest.CompletionNotTruncated(),
		clitest.CompletionNoRefreshOnInput(),
		item.Present(),
		group.Present(),
		target.Present(),
		clitest.CompletionMessagesExactly(),
		clitest.CompletionDelegation().Absent(),
		clitest.CompletionItemsExactly(item, clitest.CompletionItem("beta")),
		clitest.CompletionGroupsExactly(group),
		clitest.CompletionTargetsExactly(target),
	}
	complete.Require(t, expectations...)
	partialExpectations := []clitest.CompletionExpectation{
		clitest.CompletionNotPartial(),
		clitest.CompletionTruncated(),
		clitest.CompletionNoRefreshOnInput(),
		clitest.CompletionItemAt(0).Value("alpha"),
		clitest.CompletionGroupAt(0).Present(),
		clitest.CompletionTargetAt(0).Present(),
		clitest.CompletionObservedItemsExactly(item),
		clitest.CompletionObservedGroupsExactly(group),
		clitest.CompletionObservedTargetsExactly(target),
	}
	partial.Require(t, partialExpectations...)
}

func TestIncompleteDiagnosticCollectionAuthority(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--unknown"},
	}
	_, err := app.Inspect(ctx, request)
	if err == nil {
		t.Fatal("expected unknown flag failure")
	}
	complete := clitest.Diagnostics(err)
	complete.Require(t, clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present())
	chain := errors.New("terminal cause")
	for range 4096 {
		chain = &diagnosticDiscoveryError{
			next: chain,
		}
	}
	joinedFailure := errors.Join(err, chain)
	partial := clitest.Diagnostics(joinedFailure)
	report := partial.Report()
	if !report.Truncated {
		t.Fatal("invalid retained diagnostic premise (check 1): report.Truncated = false, want true")
	}
	if len(report.Diagnostics) != 1 {
		t.Fatalf("invalid retained diagnostic premise (check 2): len(report.Diagnostics) = %d, want %d", len(report.Diagnostics), 1)
	}
	if report.Diagnostics[0].Code != cli.DiagnosticUnknownFlag {
		t.Fatalf("invalid retained diagnostic premise (check 3): report.Diagnostics[0].Code = %v, want %v", report.Diagnostics[0].Code, cli.DiagnosticUnknownFlag)
	}

	partial.Require(t, clitest.DiagnosticAt(0).Code(cli.DiagnosticUnknownFlag), clitest.DiagnosticsTruncated())
}

func TestIncompleteInspectionCollectionAuthority(t *testing.T) {
	t.Parallel()
	type configuration struct {
		Old  string
		A, B bool
	}
	definition := cli.Definition[configuration]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) { values.Value("ready", "ready") })
			old := root.Values.Value(&root.Config.Old, domain)
			root.Flags.ValueFor(old).Long("old")
			root.Flags.Bool(&root.Config.A).Occurrences(cli.Count.OneOrMore()).Long("a")
			root.Flags.Bool(&root.Config.B).Occurrences(cli.Count.OneOrMore()).Long("b")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--old", "ready"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, request)
	i, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid truncated Inspection premise (check 1): err is nil, want non-nil")
	}
	if !i.Truncated {
		t.Fatal("invalid truncated Inspection premise (check 2): i.Truncated = false, want true")
	}
	if len(i.ValueDomains) != 1 {
		t.Fatal("invalid truncated Inspection premise (check 3): len(i.ValueDomains) != 1 = true, want false")
	}

	domain := clitest.RootCommand().Flag("--old").Value().Domain(cli.ValueDomainUseDestination)
	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	if len(i.ValueDomains[0].Uses) != 1 || i.ValueDomains[0].Uses[0].Kind != cli.ValueDomainUseDestination {
		t.Fatal("missing published domain use")
	}
	proof.Require(t, failure, clitest.InspectionObservedValueDomainsExactly(domain), domain.Exists())
}

func TestProtectedCompletionRetainsAuthorizedMetadata(t *testing.T) {
	t.Parallel()
	type configuration struct{ Value string }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			complete := func(context.Context, *configuration, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value:     "private-value",
						Kind:      cli.CompletionCandidateValue,
						Sensitive: true,
					}},
					Groups: []cli.CompletionGroup{{
						ID:        "private-id",
						Label:     "private-label",
						Sensitive: true,
					}},
				}
				return contribution, nil
			}
			flag := root.Flags.String(&root.Config.Value)
			completion := flag.CompleteBy(complete)
			completion.Long("value")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{"--value", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Groups:         true,
				CandidateKinds: true,
			},
		},
	}
	proof := clitest.Complete(ctx, app, request)
	completion, err := proof.Completion()
	if err != nil {
		t.Fatal(err)
	}
	if len(completion.Items) != 1 {
		t.Fatalf("got %d completion items, want 1", len(completion.Items))
	}
	if !completion.Items[0].Sensitive {
		t.Fatal("completion item is not sensitive")
	}
	if completion.Items[0].Kind != cli.CompletionCandidateValue {
		t.Fatalf("protected item kind: got %v, want value", completion.Items[0].Kind)
	}
	if completion.Items[0].Declaration != (cli.DeclarationIdentity{}) {
		t.Fatal("protected value candidate has a declaration identity")
	}
	if len(completion.Groups) != 1 {
		t.Fatalf("got %d completion groups, want 1", len(completion.Groups))
	}
	if !completion.Groups[0].Sensitive {
		t.Fatal("completion group is not sensitive")
	}
	item := clitest.CompletionItemAt(0)
	metadata := []clitest.CompletionExpectation{
		item.Sensitive(),
		item.Kind(cli.CompletionCandidateValue),
	}
	proof.Require(t, metadata...)
}

func TestProtectedRejectionRetainsSensitivityAndAbsence(t *testing.T) {
	t.Parallel()
	type configuration struct{ Secret string }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) { values.Value("valid", "valid") })
			secret := root.Values.Value(&root.Config.Secret, domain).Sensitive()
			root.Flags.ValueFor(secret).Long("secret")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--secret", "OBSERVED_SECRET"},
	}
	_, err := app.Inspect(ctx, request)
	if err == nil {
		t.Fatal("expected domain rejection")
	}
	report := cli.Diagnostics(err)
	if len(report.Diagnostics) != 1 {
		t.Fatalf("invalid protected diagnostic premise (check 1): len(report.Diagnostics) = %d, want %d", len(report.Diagnostics), 1)
	}
	if !report.Diagnostics[0].Sensitive {
		t.Fatal("invalid protected diagnostic premise (check 2): report.Diagnostics[0].Sensitive = false, want true")
	}
	if report.Diagnostics[0].Rejection != nil {
		t.Fatal("invalid protected diagnostic premise (check 3): report.Diagnostics[0].Rejection is non-nil, want nil")
	}

	chain := errors.New("terminal cause")
	for range 4096 {
		chain = &diagnosticDiscoveryError{
			next: chain,
		}
	}
	joinedFailure := errors.Join(err, chain)
	proof := clitest.Diagnostics(joinedFailure)
	{
		raw := proof.Report()
		if !raw.Truncated {
			t.Fatal("invalid truncated report (check 1): raw.Truncated = false, want true")
		}
		if len(raw.Diagnostics) != 1 {
			t.Fatalf("invalid truncated report (check 2): len(raw.Diagnostics) = %d, want %d", len(raw.Diagnostics), 1)
		}
	}

	proof.Require(t, clitest.DiagnosticAt(0).Sensitive(), clitest.DiagnosticAt(0).Rejection().DoesNotExist())
}
