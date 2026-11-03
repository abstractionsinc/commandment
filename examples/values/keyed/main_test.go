package main

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestLabelsOccurrenceContributesKeyedEntries(t *testing.T) {
	t.Parallel()

	app := clitest.Compile(t, definition)
	labels := clitest.RootCommand().Flag("--labels").Value()
	first := labels.CandidateAt(0)
	second := labels.CandidateAt(1)
	request := cli.InspectionRequest{
		Args: []string{"--labels", "app=web,tier=frontend"},
	}
	inspection := clitest.Inspect(t.Context(), app, request)

	inspection.Require(t,
		clitest.InspectionReady(),
		labels.CandidatesExactly(first, second),
		labels.EntriesExactly(first.EntryAt(0), second.EntryAt(0)),
		first.EntryCount(1),
		first.EntryAt(0).Key().Text("app"),
		first.EntryAt(0).Value().Text("web"),
		second.EntryCount(1),
		second.EntryAt(0).Key().Text("tier"),
		second.EntryAt(0).Value().Text("frontend"),
	)
}
