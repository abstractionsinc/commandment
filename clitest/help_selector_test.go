package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestHelpSelectorsResolveUniqueAndAbsentCoordinates(t *testing.T) {
	t.Parallel()
	page := cli.HelpPage{
		CommandGroups: []cli.HelpCommandGroup{
			{
				Title: "one",
				Commands: []cli.HelpCommand{{
					Name: "only",
					Description: cli.Description{
						Short: "first",
					},
				}},
			},
			{
				Title: "duplicate",
				Commands: []cli.HelpCommand{{
					Name: "same",
				}},
			},
			{
				Title: "duplicate",
				Commands: []cli.HelpCommand{{
					Name: "same",
				}},
			},
			{
				Title: "dupcommands",
				Commands: []cli.HelpCommand{{
					Name: "same",
				}, {
					Name: "same",
				}},
			},
		},
		FlagGroups: []cli.HelpFlagGroup{
			{
				Title: "flags",
				Flags: []cli.HelpFlag{{
					FlagSpellings: []cli.FlagSpellingID{1},
				}, {
					FlagSpellings: []cli.FlagSpellingID{2},
				}, {
					FlagSpellings: []cli.FlagSpellingID{3},
				}},
			},
			{
				Title: "duplicate",
			},
			{
				Title: "duplicate",
			},
		},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{
			1: {
				ID: 1,
				Spelling: cli.FlagSpelling{
					Text: "--one",
				},
			},
			2: {
				ID: 2,
				Spelling: cli.FlagSpelling{
					Text: "--duplicate",
				},
			},
			3: {
				ID: 3,
				Spelling: cli.FlagSpelling{
					Text: "--duplicate",
				},
			},
		},
		ValueDomainEntries: map[cli.ValueDomainEntryID]cli.HelpValueDomainEntry{1: {
			ID:          1,
			Name:        "one",
			Description: "first",
		}, 2: {
			ID:   2,
			Name: "duplicate",
		}, 3: {
			ID:   3,
			Name: "duplicate",
		}},
	}
	group := clitest.HelpCommandGroup("one")
	flags := clitest.HelpFlagGroup("flags")
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		group.Exists(),
		group.CommandCount(1),
		group.Command("only").Description(cli.Description{
			Short: "first",
		}),
		group.Command("absent").DoesNotExist(),
		clitest.HelpCommandGroup("absent").DoesNotExist(),
		flags.Exists(),
		flags.FlagCount(3),
		flags.Flag("--one").SpellingCount(1),
		flags.Flag("--absent").DoesNotExist(),
		clitest.HelpFlagGroup("absent").DoesNotExist(),
		clitest.HelpFlagSpelling("--one").Spelling(cli.FlagSpelling{
			Text: "--one",
		}),
		clitest.HelpFlagSpelling("--absent").DoesNotExist(),
		clitest.HelpValueDomainEntry("one").Description("first"),
		clitest.HelpValueDomainEntry("absent").DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
	clitest.RequireHelpPresentation(t, cli.HelpPage{}, clitest.HelpValueDomainEntry("").DoesNotExist())
}
