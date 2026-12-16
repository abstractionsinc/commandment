package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type advisorySnapshotRootConfig struct{ Verb string }

func TestInspectionSnapshotDetachesAdvisorySubjects(t *testing.T) {
	t.Parallel()

	run := func(context.Context, *advisorySnapshotRootConfig) error { return nil }
	definition := cli.Definition[advisorySnapshotRootConfig]{
		Name: "tool",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[advisorySnapshotRootConfig]) {
			verb := root.Values.String(&root.Config.Verb)
			root.Flags.ValueFor(verb).Long("verb")
			root.Advisory.Always(cli.Advisory{
				Code:     "unknown-verb",
				Severity: cli.NoticeSeverityWarning,
				Message:  "verb is not a known verb",
			}).Subject(verb)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--verb", "frobnicate"},
	}
	result := clitest.Inspect(ctx, app, request)

	inspection, err := result.Inspection()
	if err != nil {
		t.Fatalf("Inspection() error = %v", err)
	}
	if len(inspection.Notices) != 1 || len(inspection.Notices[0].AdvisorySubjects) != 1 {
		t.Fatalf("inspection notices = %#v, want one advisory subject", inspection.Notices)
	}
	retained := inspection.Notices[0].AdvisorySubjects[0]
	if retained.Destination == 0 {
		t.Fatalf("advisory subject destination = %v, want a resolved value identity", retained.Destination)
	}

	inspection.Notices[0].AdvisorySubjects[0] = cli.AdvisorySubject{
		Destination: cli.ValueID(9999),
	}
	retainedInspection, err := result.Inspection()
	if err != nil {
		t.Fatalf("retained Inspection() error = %v", err)
	}
	if len(retainedInspection.Notices) != 1 || len(retainedInspection.Notices[0].AdvisorySubjects) != 1 {
		t.Fatalf("retained inspection notices = %#v, want one advisory subject", retainedInspection.Notices)
	}
	if got := retainedInspection.Notices[0].AdvisorySubjects[0].Destination; got != retained.Destination {
		t.Fatalf("retained advisory subject destination = %v, want %v", got, retained.Destination)
	}
}
