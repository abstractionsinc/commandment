package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestNoticeSuppressionRelativeCoordinateAuthority(t *testing.T) {
	t.Parallel()

	proof, raw, localCommand, _ := noticeSuppressionFixture(t)
	first := clitest.NoticeAt(0)
	local := clitest.CommandByID(localCommand).NoticeSuppressionAt(raw.Notices[0].SuppressedBy[0].Index)

	inspectionExpectations := []clitest.InspectionExpectation{
		first.Present(),
		first.Suppression(cli.NoticeSuppressionSuppressed),
		first.SuppressedByExactly(local),
	}
	proof.Require(t, inspectionExpectations...)
}

func noticeSuppressionFixture(t *testing.T) (clitest.InspectionResult, cli.Inspection, cli.CommandID, cli.CommandID) {
	t.Helper()
	type rootConfig struct{ Gate string }
	type childConfig struct{ Gate string }
	run := func(context.Context, *rootConfig) error { return nil }
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			gate := root.Values.String(&root.Config.Gate)
			root.Values.Default(gate, "on")
			root.Advisory.Always(cli.Advisory{
				Code:     "advice",
				Severity: cli.NoticeSeverityWarning,
				Message:  "advice",
			})
			root.Notice.SuppressWhen(root.When.Resolved(gate), cli.NoticeMatch{
				AdvisoryCode: "advice",
			})
			run := func(context.Context, *childConfig) error { return nil }
			otherCommand := cli.Command[childConfig]{
				Name: "other",
				Run:  run,
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					otherGate := child.Values.String(&child.Config.Gate)
					child.Values.Default(otherGate, "on")
					child.Notice.SuppressWhen(child.When.Resolved(otherGate), cli.NoticeMatch{
						All: true,
					})
				},
			}
			root.Subcommands.Command(otherCommand)
		},
	}
	ctx := t.Context()
	app := clitest.Compile(t, definition)
	proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	raw, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid suppression observation premise (check 1): err is non-nil, want nil")
	}
	if raw.Truncated {
		t.Fatal("invalid suppression observation premise (check 2): raw.Truncated = true, want false")
	}
	if raw.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid suppression observation premise (check 3): raw.Status = %v, want %v", raw.Status, cli.InspectionStatusReady)
	}
	if len(raw.Notices) != 1 {
		t.Fatalf("invalid suppression observation premise (check 4): len(raw.Notices) = %d, want %d", len(raw.Notices), 1)
	}

	notice := raw.Notices[0]
	if notice.Suppression != cli.NoticeSuppressionSuppressed || len(notice.SuppressedBy) != 1 {
		t.Fatalf("fixture did not observe an exact suppression relationship: %+v", notice)
	}
	local := notice.SuppressedBy[0]
	var foreign cli.CommandID
	for id, command := range raw.Commands {
		if id != local.Command && len(command.NoticeSuppressions) > 0 {
			foreign = id
			break
		}
	}
	if local.Command == 0 {
		t.Fatal("missing local/foreign suppression declarations: local (check 1): local.Command == 0 = true, want false")
	}
	if foreign == 0 {
		t.Fatal("missing local/foreign suppression declarations: local (check 2): foreign == 0 = true, want false")
	}

	return proof, raw, local.Command, foreign
}

func TestNoticeSuppressionAndCollectionAuthority(t *testing.T) {
	t.Parallel()

	type config struct{ Gate string }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			gate := root.Values.String(&root.Config.Gate)
			root.Values.Default(gate, "on")
			root.Notice.SuppressWhen(root.When.Resolved(gate), cli.NoticeMatch{
				AdvisoryCode: "advice",
			})
			command := cli.Command[config]{
				Name: "remote",
				Declare: func(b *cli.CommandBuilder[config]) {
					provideCommands := func(context.Context, *cli.CommandBatch[config]) error { return errors.New("undemanded provider") }
					b.Subcommands.CommandsFrom(provideCommands)
				},
			}
			root.Subcommands.Command(command)
			root.Advisory.Always(cli.Advisory{
				Code:     "advice",
				Severity: cli.NoticeSeverityWarning,
				Message:  "advice",
			})
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	rawInspection, inspectionErr := inspection.Inspection()
	if inspectionErr != nil {
		t.Fatal("notice premise (check 1): inspectionErr is non-nil, want nil")
	}
	if rawInspection.Truncated {
		t.Fatal("notice premise (check 2): rawInspection.Truncated = true, want false")
	}
	if len(rawInspection.Notices) != 1 {
		t.Fatalf("notice premise (check 3): len(rawInspection.Notices) = %d, want %d", len(rawInspection.Notices), 1)
	}

	root := clitest.RootCommand()
	if rawInspection.Notices[0].Suppression != cli.NoticeSuppressionSuppressed || len(rawInspection.Notices[0].SuppressedBy) != 1 {
		t.Fatalf("actual suppression premise")
	}

	t.Run("actual-suppression", func(t *testing.T) {
		t.Parallel()
		inspection.Require(t, clitest.NoticeAt(0).SuppressedByExactly(root.NoticeSuppressionAt(0)))
	})
}
