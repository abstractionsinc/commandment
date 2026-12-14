package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// This tests clitest's public contract for an already-observed HelpPage. The
// groups are supplied by a public caller; no CLI producer claim is inferred.
func TestHelpCommandScopeUsesGroupOwnership(t *testing.T) {
	t.Parallel()
	page := cli.HelpPage{
		CommandGroups: []cli.HelpCommandGroup{
			{
				Title: "first",
				Commands: []cli.HelpCommand{
					{
						Name: "shared",
					},
					{
						Name: "first-only",
					},
				},
			},
			{
				Title: "second",
				Commands: []cli.HelpCommand{
					{
						Name: "shared",
					},
					{
						Name: "second-only",
					},
				},
			},
		},
	}
	expectations := []clitest.HelpPresentationExpectation{
		clitest.HelpCommand("second-only").Exists(),
		clitest.HelpCommand("missing").DoesNotExist(),
		clitest.HelpCommandGroup("first").Command("shared").Exists(),
		clitest.HelpCommandGroupAt(1).Command("shared").Exists(),
		clitest.HelpCommandGroupAt(0).CommandAt(0).Exists(),
		clitest.HelpCommandGroup("first").Command("second-only").DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, page, expectations...)
}
