package clitest_test

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestValueRepresentationAndRelationshipAuthority(t *testing.T) {
	t.Parallel()

	type opaque struct{ N int }
	type config struct {
		Opaque opaque
		Text   string
		Tokens string
		Seq    []string
		Labels map[string]string
		Secret []string
		A, B   int
		Mode   string
	}
	const inputCanary = "private-observation-canary"
	domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) { b.Value("alpha", "alpha") })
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
			root.Values.Default(root.Values.Destination(&root.Config.Opaque, cli.Value.Assign[opaque]()), opaque{
				N: 7,
			})
			textValue := root.Values.String(&root.Config.Text)
			root.Values.Default(textValue, "hello")
			destination := root.Values.String(&root.Config.Tokens)
			parse := func(_ context.Context, v []string) (string, error) {
				text := strings.Join(v, ":")
				return text, nil
			}
			format := func(v string) []string { return strings.Split(v, ":") }
			language := cli.TokenLanguage[string]{
				Name:   "word-pair",
				Count:  cli.Count.Exactly(2),
				Parse:  parse,
				Format: format,
			}
			root.Flags.Tokens(destination, language).Long("tokens")
			sequence := root.Values.Sequence(&root.Config.Seq, cli.Value.String())
			root.Flags.Sequence(sequence).Long("seq")
			labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			root.Flags.Keyed(labels).Long("label")
			protectedSequence := root.Values.Sequence(&root.Config.Secret, cli.Value.String()).Sensitive()
			root.Flags.Sequence(protectedSequence).Long("secret")
			root.Flags.Int(&root.Config.A).Long("a")
			root.Flags.Int(&root.Config.B).Long("b")
			root.Flags.Value(&root.Config.Mode, domain).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	args := []string{"--tokens", "one", "two", "--seq", "a", "--label", "k=v", "--secret", inputCanary, "--mode", "alpha"}
	schema := clitest.Schema(app)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: args,
	}
	inspection := clitest.Inspect(ctx, app, request)
	rawInspection, inspectionErr := inspection.Inspection()
	if inspectionErr != nil {
		t.Fatal("ready values (check 1): inspectionErr is non-nil, want nil")
	}
	if rawInspection.Truncated {
		t.Fatal("ready values (check 2): rawInspection.Truncated = true, want false")
	}

	rawSchema := schema.Schema()
	root := clitest.RootCommand()
	opaqueValue := root.ValueAt(0)
	tokens := root.Flag("--tokens").Value()
	secretValue := root.Flag("--secret").Value()
	mode := root.Flag("--mode").Value()
	valueDomain := mode.Domain(cli.ValueDomainUseDestination)
	valueIDs := rawSchema.Commands[rawSchema.Root].Values
	if len(valueIDs) != 9 {
		t.Fatal("value inventory (check 1): len(valueIDs) != 9 = true, want false")
	}
	if rawInspection.Values[valueIDs[0]].State != cli.ResolutionStateResolved {
		t.Fatal("value inventory (check 2): rawInspection.Values[valueIDs[0]].State != cli.ResolutionStateResolved = true, want false")
	}
	if rawInspection.Values[valueIDs[0]].Representation != nil {
		t.Fatal("value inventory (check 3): rawInspection.Values[valueIDs[0]].Representation is non-nil, want nil")
	}
	if len(rawInspection.Values[valueIDs[1]].Producers) != 1 {
		t.Fatal("value inventory (check 4): len(rawInspection.Values[valueIDs[1]].Producers) != 1 = true, want false")
	}

	if rawInspection.Values[valueIDs[2]].Representation == nil || rawInspection.Values[valueIDs[2]].Representation.Kind != cli.ValueRepresentationText {
		t.Fatal("token representation: rawInspection.Values[valueIDs[2]].Representation == nil || rawInspection.Values[valueIDs[2]].Representation.Kind != cli.ValueRepresentationText = true, want false")
	}
	if rawInspection.Values[valueIDs[2]].Representation.Text != "one:two" {
		t.Fatal("token representation: rawInspection.Values[valueIDs[2]].Representation.Text != \"one:two\" = true, want false")
	}

	if len(rawInspection.Values[valueIDs[4]].Entries) != 1 {
		t.Fatal("aggregate premise (check 1): len(rawInspection.Values[valueIDs[4]].Entries) != 1 = true, want false")
	}
	if len(rawInspection.Values[valueIDs[3]].Elements) != 1 {
		t.Fatal("aggregate premise (check 2): len(rawInspection.Values[valueIDs[3]].Elements) != 1 = true, want false")
	}

	truncatedRequest := cli.InspectionRequest{
		Args: append(append([]string{}, args...), "--a", "x", "--b", "y"),
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	truncated := clitest.Inspect(ctx, app, truncatedRequest)
	rawTruncated, truncatedErr := truncated.Inspection()
	if truncatedErr == nil {
		t.Fatal("partial values (check 1): truncatedErr is nil, want non-nil")
	}
	if !rawTruncated.Truncated {
		t.Fatal("partial values (check 2): rawTruncated.Truncated = false, want true")
	}

	t.Run("opaque-no-representation", func(t *testing.T) {
		t.Parallel()
		inspection.Require(t, opaqueValue.NoRepresentation())
	})
	t.Run("exact-candidate-tokens", func(t *testing.T) {
		t.Parallel()
		inspection.Require(t, tokens.CandidateAt(0).Tokens("one", "two"))
	})
	t.Run("sensitive-element-redacted", func(t *testing.T) {
		t.Parallel()
		inspection.Require(t, secretValue.CandidateAt(0).ElementAt(0).Redacted())
	})
	t.Run("sensitive-element", func(t *testing.T) {
		t.Parallel()
		inspection.Require(t, secretValue.CandidateAt(0).ElementAt(0).Sensitive())
	})
	t.Run("schema-domain-uses", func(t *testing.T) {
		t.Parallel()
		schema.Require(t, valueDomain.UsesExactly(valueDomain))
	})
}
