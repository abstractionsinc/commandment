package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// These are caller-held public structures, not claims about the combinations
// a CLI producer emits.
func TestHelpSpellingStructuralEqualityAcceptsEquivalentContributions(t *testing.T) {
	t.Parallel()
	literal := cli.ValueLiteral{
		Type: cli.ValueType{
			Kind: cli.ValueKindString,
		},
		Text: "one",
	}
	contribution := func() *cli.ValueDefault {
		value := cli.ValueDefault{
			HasRepresentation: true,
			Scalar: &cli.ValueLiteral{
				Type: literal.Type,
				Text: literal.Text,
			},
			Sequence: &cli.ValueSequenceLiteral{
				ElementType: literal.Type,
				Elements: []cli.ValueLiteral{literal, {
					Type: literal.Type,
					Text: "two",
				}},
			},
			Keyed: &cli.ValueKeyedLiteral{
				KeyType:   literal.Type,
				ValueType: literal.Type,
				Entries: []cli.ValueKeyedEntry{{
					Key:   literal,
					Value: literal,
				}, {
					Key: cli.ValueLiteral{
						Type: literal.Type,
						Text: "two",
					},
					Value: literal,
				}},
			},
		}
		return &value
	}

	require := func(expected, actual cli.FlagSpelling) {
		expected.Text, actual.Text = "--mode", "--mode"
		page := cli.HelpPage{
			FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{1: {
				ID:       1,
				Spelling: actual,
			}},
		}
		clitest.RequireHelpPresentation(t, page, clitest.HelpFlagSpelling("--mode").Spelling(expected))
	}
	left := cli.FlagSpelling{
		FixedValue: &cli.ValueDefault{
			Sequence: &cli.ValueSequenceLiteral{},
			Keyed:    &cli.ValueKeyedLiteral{},
		},
	}
	right := cli.FlagSpelling{
		FixedValue: &cli.ValueDefault{
			Sequence: &cli.ValueSequenceLiteral{
				Elements: []cli.ValueLiteral{},
			},
			Keyed: &cli.ValueKeyedLiteral{
				Entries: []cli.ValueKeyedEntry{},
			},
		},
		ValueForms: []cli.FlagValueForm{},
	}
	require(cli.FlagSpelling{
		FixedValue: contribution(),
	}, cli.FlagSpelling{
		FixedValue: contribution(),
	})
	require(cli.FlagSpelling{
		ImplicitValue: contribution(),
	}, cli.FlagSpelling{
		ImplicitValue: contribution(),
	})
	require(left, right)
}

func TestHelpSpellingProtectedSequenceEquality(t *testing.T) {
	t.Parallel()
	const expected = "expected-guess-canary"
	makeSequence := func(text string, secret bool) *cli.ValueDefault {
		literal := cli.ValueLiteral{
			Text:      text,
			Sensitive: secret,
		}
		return &cli.ValueDefault{
			HasRepresentation: true,
			Sequence: &cli.ValueSequenceLiteral{
				Elements: []cli.ValueLiteral{literal},
			},
		}
	}
	// Protection does not change the truth of structural equality.
	page := cli.HelpPage{
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{1: {
			ID: 1,
			Spelling: cli.FlagSpelling{
				Text:       "--mode",
				FixedValue: makeSequence(expected, true),
			},
		}},
	}
	clitest.RequireHelpPresentation(t, page, clitest.HelpFlagSpelling("--mode").Spelling(cli.FlagSpelling{
		Text:       "--mode",
		FixedValue: makeSequence(expected, true),
	}))
}
