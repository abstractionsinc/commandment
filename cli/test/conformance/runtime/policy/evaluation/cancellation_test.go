package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestPolicyCancellationDoesNotPublishCompletedInspection(t *testing.T) {
	t.Parallel()
	type config struct{ Gate string }
	for _, operation := range []string{"inspect", "run"} {
		t.Run(operation, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			cause := errors.New("stop after first advisory")
			var handled, delivered bool
			definition := cli.Definition[config]{Name: "phase", Run: func(context.Context, *config) error { handled = true; return nil }, Declare: func(b *cli.CommandBuilder[config]) {
				gate := b.Values.String(&b.Config.Gate)
				b.Values.Default(gate, "yes")
				b.Advisory.Detect(func(context.Context, *config, cli.Dependencies) (bool, error) { cancel(cause); return true, nil }, cli.Advisory{Code: "first", Severity: cli.NoticeSeverityWarning, Message: "first"})
				b.Advisory.Always(cli.Advisory{Code: "second", Severity: cli.NoticeSeverityWarning, Message: "second"})
				b.Notice.SuppressWhen(b.When.Resolved(gate), cli.NoticeMatch{AdvisoryCode: "first"})
			}}
			app := clitest.Compile(t, definition)
			if operation == "run" {
				request := cli.RunRequest{Notify: func(context.Context, cli.Notice) error { delivered = true; return nil }}
				err := app.Run(ctx, request)
				if !errors.Is(err, cause) || handled || delivered {
					t.Fatalf("canceled policy reached execution or delivery: %v, handled=%v, delivered=%v", err, handled, delivered)
				}
				return
			}
			raw, err := app.Inspect(ctx, cli.InspectionRequest{})
			if !errors.Is(err, cause) || raw.Status != cli.InspectionStatusIncomplete || raw.ExecutionAdmission.Status != cli.ExecutionAdmissionUnknown || raw.SignalSource.Status != cli.SignalIntegrationStatusUnknown || raw.Truncated || len(raw.Notices) != 1 || raw.Notices[0].AdvisoryCode != "first" || raw.Notices[0].Suppression != cli.NoticeSuppressionUnknown {
				t.Fatalf("canceled policy prefix: status=%v admission=%v integration=%v notices=%v err=%v", raw.Status, raw.ExecutionAdmission.Status, raw.SignalSource.Status, raw.Notices, err)
			}
			root := raw.Commands[raw.Selection.Command.Root]
			if len(root.Advisories) != 2 || root.Advisories[0].Outcome != cli.AdvisoryOutcomeMatched || root.Advisories[1].Outcome != cli.AdvisoryOutcomeNotEvaluated || len(root.NoticeSuppressions) != 1 || root.NoticeSuppressions[0].ConditionOutcome != cli.EvaluationOutcomeUnknown {
				t.Fatalf("wrong retained policy outcomes: %v %v", root.Advisories, root.NoticeSuppressions)
			}
		})
	}
}
