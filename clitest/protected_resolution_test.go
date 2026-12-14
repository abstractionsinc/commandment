package clitest_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProtectedValuesAndTruncatedInspectionPremises(t *testing.T) {
	t.Parallel()
	type configuration struct {
		Secret, Public string
		First, Second  int
		Tags           []string
		Labels         map[string]string
	}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			secret := root.Values.String(&root.Config.Secret).Sensitive()
			root.Flags.ValueFor(secret).Long("secret")
			root.Flags.String(&root.Config.Public).Long("public")
			root.Flags.Int(&root.Config.First).Long("first")
			root.Flags.Int(&root.Config.Second).Long("second")
			tags := root.Values.Sequence(&root.Config.Tags, cli.Value.String()).Sensitive()
			root.Flags.ValueFor(tags).Occurrences(cli.Count.ZeroOrMore()).Long("tag")
			labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String())).Sensitive()
			parseEntries := func(text string) ([]cli.KeyedEntryText, error) {
				key, value, ok := strings.Cut(text, "=")
				if !ok {
					return nil, errors.New("missing equals")
				}
				return []cli.KeyedEntryText{{
					Key:      key,
					Value:    value,
					HasValue: true,
				}}, nil
			}
			root.Flags.KeyedEntries(labels, parseEntries).Long("label")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--public", "ordinary-observed", "--tag", "hidden-element", "--label", "hidden-key=hidden-value"},
	}
	result := clitest.Inspect(ctx, app, request)
	inspection, err := result.Inspection()
	if err != nil {
		t.Fatal("invalid fixture (check 1): err is non-nil, want nil")
	}
	if inspection.Truncated {
		t.Fatal("invalid fixture (check 2): inspection.Truncated = true, want false")
	}
	if inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid fixture (check 3): inspection.Status = %v, want %v", inspection.Status, cli.InspectionStatusReady)
	}

	root := clitest.RootCommand()
	secret := root.Flag("--secret").Value()
	tags := root.Flag("--tag").Value()
	labels := root.Flag("--label").Value()
	expectations := []clitest.InspectionExpectation{
		secret.Sensitive(),
		secret.CandidatesExactly(),
		secret.ContributorsExactly(),
		tags.Sensitive(),
		labels.Sensitive(),
		tags.CandidateAt(0).Sensitive(),
		labels.CandidateAt(0).Sensitive(),
		root.Flag("--public").Value().CandidateAt(0).InputText("ordinary-observed"),
	}
	result.Require(t, expectations...)

	truncatedRequest := cli.InspectionRequest{
		Args: []string{"--first", "bad", "--second", "bad"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	truncated := clitest.Inspect(ctx, app, truncatedRequest)
	observed, err := truncated.Inspection()
	if err == nil {
		t.Fatal("truncated inspection fixture did not truncate (check 1): err is nil, want non-nil")
	}
	if !observed.Truncated {
		t.Fatal("truncated inspection fixture did not truncate (check 2): observed.Truncated = false, want true")
	}
	truncated.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()))
}
