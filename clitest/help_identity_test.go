package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A row-scoped spelling match is authoritative even when an unrelated
// spelling detail is missing.
func TestHelpRowIdentityDoesNotRequireGlobalSpellingClosure(t *testing.T) {
	t.Parallel()
	page := helpReplacementPage()
	delete(page.FlagSpellings, 2) // --new is the replacement target of --old.
	group := clitest.HelpFlagGroup("flags")

	clitest.RequireHelpPresentation(t, page, group.Flag("--old").Exists())
}

// HelpPage.FlagSpellings is a global identity map; ordered spelling
// traversal belongs to a HelpFlag row. A retained but unreferenced spelling
// detail is therefore visible by exact text while remaining absent from every
// row-scoped lookup.
func TestHelpSpellingIdentityDistinguishesGlobalAndRowCoordinates(t *testing.T) {
	t.Parallel()
	page := helpReplacementPage()
	page.FlagSpellings[3] = cli.HelpFlagSpelling{
		ID: 3,
		Spelling: cli.FlagSpelling{
			Text: "--orphan",
		},
	}
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		clitest.HelpFlagSpelling("--orphan").Exists(),
		clitest.HelpFlagGroup("flags").Flag("--orphan").DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
}

// an index beyond the complete presentation collection is definite
// absence, not an invalid coordinate and not an unresolved one.
func TestHelpCommandGroupIndexBeyondPageIsDefinitelyAbsent(t *testing.T) {
	t.Parallel()
	page := helpRenderedPage(t)
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		clitest.HelpCommandGroupAt(0).Exists(),
		clitest.HelpCommandGroupAt(99).DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
}
