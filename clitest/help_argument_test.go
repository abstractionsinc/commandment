package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestHelpArgumentPresentationProperties(t *testing.T) {
	t.Parallel()
	valueType := cli.ValueType{
		Kind: cli.ValueKindString,
		Name: "path",
	}
	page := cli.HelpPage{
		ArgumentForms: []cli.HelpArgumentForm{{
			Terms: []cli.HelpArgumentTerm{
				{
					ID:      1,
					Kind:    cli.ArgumentTermLiteral,
					Literal: "into",
					Count:   cli.Count.Exactly(1),
					Hidden:  true,
				},
				{
					ID:        2,
					Kind:      cli.ArgumentTermTokens,
					Name:      "path",
					Type:      valueType,
					Count:     cli.Count.Exactly(2),
					Sensitive: true,
					TokenLanguage: &cli.TokenLanguageSyntax{
						Fragments: []string{"start", "end"},
					},
				},
			},
		}},
	}
	literal, tokens := clitest.HelpArgumentFormAt(0).TermAt(0), clitest.HelpArgumentFormAt(0).TermAt(1)
	cases := []struct {
		name string
		good clitest.HelpPresentationExpectation
	}{
		{
			name: "kind",
			good: literal.Kind(cli.ArgumentTermLiteral),
		},
		{
			name: "literal",
			good: literal.Literal("into"),
		},
		{
			name: "type",
			good: tokens.Type(valueType),
		},
		{
			name: "count",
			good: tokens.Count(cli.Count.Exactly(2)),
		},
		{
			name: "hidden",
			good: literal.Hidden(),
		},
		{
			name: "visible",
			good: tokens.Visible(),
		},
		{
			name: "sensitive",
			good: tokens.Sensitive(),
		},
		{
			name: "not-sensitive",
			good: literal.NotSensitive(),
		},
		{
			name: "fragments",
			good: tokens.TokenLanguageFragmentCount(2),
		},
		{
			name: "no-language",
			good: literal.TokenLanguageFragmentCount(0),
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			clitest.RequireHelpPresentation(t, page, c.good)
		})
	}
}
