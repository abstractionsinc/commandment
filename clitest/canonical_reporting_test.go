package clitest_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestCanonicalValuesUseResolvedProtection(t *testing.T) {
	t.Parallel()
	type pair struct{ Left, Right string }
	type opaque struct{ N int }
	type config struct {
		Public, Secret, Long string
		Tags                 []string
		Labels               map[string]string
		Pair, SecretPair     pair
		Opaque               opaque
	}
	parse := func(s string) (pair, error) { return pair{}, fmt.Errorf("unexpected scalar parse %q", s) }
	format := func(p pair) string { return p.Left + ":" + p.Right }
	codec := cli.ValueCodec[pair]{
		Name:     "pair-value",
		Parse:    parse,
		Format:   format,
		Snapshot: cli.Value.Assign[pair](),
	}
	languageParse := func(_ context.Context, tokens []string) (pair, error) {
		pairValue := pair{
			Left:  tokens[0],
			Right: tokens[1],
		}
		return pairValue, nil
	}
	languageFormat := func(p pair) []string { return []string{"flag-" + p.Left, "flag-" + p.Right} }
	language := cli.TokenLanguage[pair]{
		Name:   "flag-pair",
		Count:  cli.Count.Exactly(2),
		Parse:  languageParse,
		Format: languageFormat,
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "reporting",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Public).Long("public")
			root.Flags.ValueFor(root.Values.String(&root.Config.Secret).Sensitive()).Long("secret")
			tags := root.Values.Sequence(&root.Config.Tags, cli.Value.String())
			root.Flags.ValueFor(tags).Occurrences(cli.Count.ZeroOrMore()).Long("tag")
			labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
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
			root.Flags.Tokens(root.Values.Value(&root.Config.Pair, codec), language).Long("pair")
			root.Flags.Tokens(root.Values.Value(&root.Config.SecretPair, codec).Sensitive(), language).Long("secret-pair")
			root.Values.Default(root.Values.String(&root.Config.Long), strings.Repeat("a", 1000)+"y")
			root.Values.Default(root.Values.Destination(&root.Config.Opaque, cli.Value.Assign[opaque]()), opaque{
				N: 7,
			})
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--public", "ordinary-observed-11", "--secret", "protected-observed-22", "--tag", "element-observed-33", "--label", "key-observed-44=value-observed-55", "--pair", "left", "right", "--secret-pair", "protected-left-77", "protected-right-88"},
	}
	result := clitest.Inspect(ctx, app, request)
	i, err := result.Inspection()
	if err != nil {
		t.Fatal("invalid fixture: status (check 1): err is non-nil, want nil")
	}
	if i.Truncated {
		t.Fatal("invalid fixture: status (check 2): i.Truncated = true, want false")
	}
	if i.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid fixture: status (check 3): i.Status = %v, want %v", i.Status, cli.InspectionStatusReady)
	}

	root := clitest.RootCommand()
	public := root.Flag("--public").Value()
	secret := root.Flag("--secret").Value()
	tag := root.Flag("--tag").Value().CandidateAt(0).ElementAt(0)
	entry := root.Flag("--label").Value().CandidateAt(0).EntryAt(0)
	tokens := root.Flag("--pair").Value().CandidateAt(0)
	protectedTokens := root.Flag("--secret-pair").Value().CandidateAt(0)
	long := root.ValueAt(6)
	opaqueValue := root.ValueAt(7)
	expectations := []clitest.InspectionExpectation{
		public.Text("ordinary-observed-11"),
		public.CandidateAt(0).Text("ordinary-observed-11"),
		secret.Sensitive(),
		secret.Redacted(),
		secret.CandidateAt(0).Sensitive(),
		tag.Text("element-observed-33"),
		entry.Key().Text("key-observed-44"),
		entry.Value().Text("value-observed-55"),
		tokens.Tokens("flag-left", "flag-right"),
		protectedTokens.Redacted(),
		protectedTokens.Sensitive(),
		long.Text(strings.Repeat("a", 1000) + "y"),
		opaqueValue.Resolved(),
	}
	result.Require(t, expectations...)
}
