package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type inspectionRootConfig struct{}

type inspectionGateProviderConfig struct{ Gate string }

type inspectionConfig struct{}

func TestProviderAdvisoryNoticeUsesProviderLocalizationAcrossInspectionAndRun(t *testing.T) {
	t.Parallel()
	type rootConfig = inspectionRootConfig
	type providerConfig = inspectionGateProviderConfig
	const (
		message = "provider message"
		reason  = "provider reason"
		hint    = "provider hint"
	)
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{{
				Locale: "fr",
				Translations: cli.Translations{
					message: "application message must not win",
					reason:  "application reason must not win",
					hint:    "application hint must not win",
				},
			}},
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[rootConfig]) error {
				batch.Localization(cli.Localization{
					DefaultLocale: "en",
					Bundles: []cli.TranslationBundle{{
						Locale: "fr",
						Translations: cli.Translations{
							message: "message fournisseur",
							reason:  "raison fournisseur",
							hint:    "indice fournisseur",
						},
					}},
				})
				batch.Command(cli.Command[providerConfig]{
					Name: "remote",
					Declare: func(remote *cli.CommandBuilder[providerConfig]) {
						gate := remote.Values.String(&remote.Config.Gate)
						remote.Values.Default(gate, "ready")
						remote.Advisory.Always(cli.Advisory{
							Code:     "localized",
							Severity: cli.NoticeSeverityWarning,
							Message:  message,
							Reason:   reason,
							Hint:     hint,
						})
						remote.Advisory.Always(cli.Advisory{
							Code:     "suppressed",
							Severity: cli.NoticeSeverityInformation,
							Message:  "suppressed message",
						})
						remote.Notice.SuppressWhen(remote.When.Resolved(gate), cli.NoticeMatch{
							AdvisoryCode: "suppressed",
						})
						remote.Notice.SuppressWhen(remote.When.Equal(gate, "ready"), cli.NoticeMatch{
							AdvisoryCode: "suppressed",
						})
					},
					Run: func(context.Context, *providerConfig) error { return nil },
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	remote := root.Command("remote")
	localized := clitest.Notice(cli.NoticeAdvisory).Advisory("localized").On(remote)
	suppressed := clitest.Notice(cli.NoticeAdvisory).Advisory("suppressed").On(remote)

	assertInspection := func(_ string, locale cli.Locale, wantMessage, wantReason, wantHint string) cli.Inspection {
		t.Helper()
		request := cli.InspectionRequest{
			Args:   []string{"remote"},
			Locale: locale,
		}
		proof := clitest.Inspect(t.Context(), app, request)
		proof.Require(
			t,
			clitest.InspectionReady(),
			clitest.SelectionPathExactly(root, remote),
			clitest.NoticesExactly(localized, suppressed),
			localized.Severity(
				cli.NoticeSeverityWarning,
			),
			localized.Message(wantMessage),
			localized.Reason(wantReason),
			localized.Hint(wantHint),
			localized.Suppression(cli.NoticeSuppressionNotSuppressed),
			localized.SuppressedByExactly(),
			suppressed.Severity(
				cli.NoticeSeverityInformation,
			),
			suppressed.Suppression(cli.NoticeSuppressionSuppressed),
			suppressed.SuppressedByExactly(remote.NoticeSuppressionAt(0), remote.NoticeSuppressionAt(1)),
		)
		inspection, _ := proof.Inspection()
		return inspection
	}

	first := assertInspection("target locale", "fr", "message fournisseur", "raison fournisseur", "indice fournisseur")
	var remoteInspection cli.CommandInspection
	foundRemote := false
	for _, command := range first.Commands {
		if len(command.Path) != 0 && command.Path[len(command.Path)-1] == "remote" {
			remoteInspection = command
			foundRemote = true
			break
		}
	}
	if !foundRemote || len(remoteInspection.NoticeSuppressions) != 2 {
		t.Fatalf("remote suppression observations = %#v, want two", remoteInspection.NoticeSuppressions)
	}
	if remoteInspection.NoticeSuppressions[0].DeclarationIndex != remoteInspection.NoticeSuppressions[1].DeclarationIndex {
		t.Fatalf(
			"provider suppression declaration indexes = %d/%d, want shared provider position",
			remoteInspection.NoticeSuppressions[0].DeclarationIndex,
			remoteInspection.NoticeSuppressions[1].DeclarationIndex,
		)
	}
	if got := first.Notices[1].SuppressedBy; len(got) != 2 || got[0].Index != 0 || got[1].Index != 1 || got[0].Command != got[1].Command {
		t.Fatalf("suppression locators = %#v, want exact command-local indexes 0 and 1", got)
	}
	first.Notices[0].Message = "mutated result"
	first.Notices[0].CommandPath[0] = "mutated path"
	first.Notices[1].SuppressedBy[0].Index = 99
	_ = assertInspection(
		"detached target locale",
		"fr",
		"message fournisseur",
		"raison fournisseur",
		"indice fournisseur",
	)
	_ = assertInspection("source presentation", "C", message, reason, hint)

	assertRun := func(label string, locale cli.Locale, wantMessage, wantReason, wantHint string) cli.Notice {
		t.Helper()
		var delivered []cli.Notice
		runRequest := cli.RunRequest{
			Args:   []string{"remote"},
			Locale: locale,
			Notify: func(_ context.Context, notice cli.Notice) error { delivered = append(delivered, notice); return nil },
		}
		err := app.Run(t.Context(), runRequest)
		if err != nil {
			t.Fatalf("%s Run() error = %v", label, err)
		}
		if len(delivered) != 1 {
			t.Fatalf("%s delivered Notices = %#v", label, delivered)
		}
		notice := delivered[0]
		if notice.Code != cli.NoticeAdvisory || notice.AdvisoryCode != "localized" ||
			notice.Severity != cli.NoticeSeverityWarning ||
			notice.Message != wantMessage ||
			notice.Reason != wantReason ||
			notice.Hint != wantHint {
			t.Fatalf("%s delivered Notice = %#v", label, notice)
		}
		return notice
	}
	delivered := assertRun("target locale", "fr", "message fournisseur", "raison fournisseur", "indice fournisseur")
	delivered.Message = "mutated delivery"
	delivered.CommandPath[0] = "mutated delivery path"
	_ = assertRun("source presentation", "C", message, reason, hint)
}

func TestInspectionPlansExplicitSignalRequirementsWithoutSubscribing(t *testing.T) {
	t.Parallel()
	type config = inspectionConfig
	opens := 0
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{
			{
				Signal:   inspectionSignalNativeInterrupt,
				Fidelity: cli.SignalSourceDeliveryFidelityExact,
			},
		},
		Open: func(context.Context) (cli.SignalStream[string], error) {
			opens++
			panic("Inspect opened signal source")
		},
	}
	var interrupt cli.Signal
	definition := cli.Definition[config]{
		Name: "commandment",
		Run:  func(context.Context, *config) error { return nil },
		Declare: func(root *cli.CommandBuilder[config]) {
			interrupt = root.Signals.Source(source).Signal(inspectionSignalNativeInterrupt)
			root.Signals.Policy(
				root.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Abort(17),
			)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}

	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		SignalHostCapabilities: cli.SignalHostCapabilityAbort,
	}).Require(t,
		clitest.InspectionReady(),
		clitest.SignalIntegration().Status(cli.SignalIntegrationStatusReady),
		clitest.SignalIntegration().Required(),
		clitest.SignalIntegration().Supplied(),
		clitest.SignalIntegration().ResolvedSignalsExactly(interrupt),
		clitest.ExecutionAdmission().SignalPolicyAt(0).Status(cli.SignalPolicyStatusReady),
	)
	if opens != 0 {
		t.Fatalf("Inspect opened signal source %d times", opens)
	}
}

func TestInspectionReportsMissingSignalHostCapability(t *testing.T) {
	t.Parallel()
	type config = inspectionConfig
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{
			{
				Signal:   inspectionSignalNativeInterrupt,
				Fidelity: cli.SignalSourceDeliveryFidelityExact,
			},
		},
		Open: func(context.Context) (cli.SignalStream[string], error) { panic("Inspect opened signal source") },
	}
	definition := cli.Definition[config]{
		Name: "commandment",
		Run:  func(context.Context, *config) error { return nil },
		Declare: func(root *cli.CommandBuilder[config]) {
			interrupt := root.Signals.Source(source).Signal(inspectionSignalNativeInterrupt)
			root.Signals.Policy(
				root.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Abort(17),
			)
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticIncompatibleSignalSource).Present()),
		clitest.SignalIntegration().
			Status(cli.SignalIntegrationStatusIncompatible),
		clitest.SignalIntegration().MissingHostCapabilities(cli.SignalHostCapabilityAbort),
	)
}

func TestInspectionClearInheritedRemovesOnlyStrictAncestorPolicies(t *testing.T) {
	t.Parallel()
	type config = inspectionConfig
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{
			{
				Signal:   inspectionSignalNativeInterrupt,
				Fidelity: cli.SignalSourceDeliveryFidelityExact,
			},
		},
		Open: func(context.Context) (cli.SignalStream[string], error) { panic("Inspect opened signal source") },
	}
	definition := cli.Definition[config]{
		Name: "commandment",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			interrupt := root.Signals.Source(source).Signal(inspectionSignalNativeInterrupt)
			root.Signals.Policy(
				root.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Ignore(),
			)
			root.Subcommands.Command(cli.Command[config]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[config]) {
					child.Signals.Policy(
						child.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each(),
						child.Signals.Action.Ignore(),
					)
					child.Signals.ClearInherited()
					child.Signals.Policy(
						child.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each(),
						child.Signals.Action.Ignore(),
					)
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	child := root.Command("child")
	p0, p1 := child.SignalPolicyAt(0), child.SignalPolicyAt(1)
	clitest.Schema(app).
		Require(t, root.SignalPoliciesExactly(root.SignalPolicyAt(0)), child.SignalPoliciesExactly(p0, p1))
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"child"},
	}).Require(t,
		clitest.InspectionReady(),
		clitest.SelectionPathExactly(root, child),
		clitest.ExecutionAdmission().
			SignalPoliciesExactly(p0, p1),
		p0.Status(cli.SignalPolicyStatusReady), p1.Status(cli.SignalPolicyStatusReady),
	)
}

func TestInspectionSignalPolicyFollowsCanonicalCommandThroughAliasAndDefault(t *testing.T) {
	t.Parallel()
	type config = inspectionConfig
	newSource := func() cli.SignalSource[string] {
		source := cli.SignalSource[string]{
			Signals: []cli.SignalDescriptor[string]{
				{
					Signal:   inspectionSignalNativeInterrupt,
					Fidelity: cli.SignalSourceDeliveryFidelityExact,
				},
			},
			Open: func(context.Context) (cli.SignalStream[string], error) { panic("Inspect opened signal source") },
		}
		return source
	}
	definition := cli.Definition[config]{
		Name: "commandment",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			interrupt := root.Signals.Source(newSource()).Signal(inspectionSignalNativeInterrupt)
			root.Subcommands.Command(cli.Command[config]{
				Name:    "child",
				Aliases: cli.Aliases("alias"),
				Declare: func(child *cli.CommandBuilder[config]) {
					child.Signals.Policy(
						child.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each(),
						child.Signals.Action.Ignore(),
					)
				},
			}).Default()
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	child := root.Command("child")
	policy := child.SignalPolicyAt(0)
	for _, args := range [][]string{{"alias"}, {}} {
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: args,
		}).Require(t,
			clitest.InspectionReady(),
			clitest.SelectionPathExactly(root, child),
			clitest.ExecutionAdmission().SignalPoliciesExactly(policy), policy.Status(cli.SignalPolicyStatusReady),
		)
	}

	t.Run("provider policy is operation-local and rejected output is inert", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[config]{
			Name: "commandment",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(rootBuilder *cli.CommandBuilder[config]) {
				interrupt := rootBuilder.Signals.Source(newSource()).Signal(inspectionSignalNativeInterrupt)
				rootBuilder.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					batch.Command(cli.Command[config]{
						Name: "remote",
						Declare: func(remote *cli.CommandBuilder[config]) {
							remote.Signals.Policy(
								remote.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each(),
								remote.Signals.Action.Ignore(),
							)
						},
					})
					return nil
				})
			},
		}
		providerApp := clitest.Compile(t, definition)
		remote := root.Command("remote")
		remotePolicy := remote.SignalPolicyAt(0)
		for range 2 {
			clitest.Inspect(t.Context(), providerApp, cli.InspectionRequest{
				Args: []string{"remote"},
			}).
				Require(t,
					clitest.InspectionReady(),
					clitest.SelectionPathExactly(root, remote),
					clitest.ExecutionAdmission().SignalPoliciesExactly(remotePolicy),
					remotePolicy.Status(cli.SignalPolicyStatusReady),
				)
		}

		wantErr := errors.New("reject provider output")
		definitionUnderTest := cli.Definition[config]{
			Name: "commandment",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(rootBuilder *cli.CommandBuilder[config]) {
				interrupt := rootBuilder.Signals.Source(newSource()).Signal(inspectionSignalNativeInterrupt)
				rootBuilder.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					batch.Command(cli.Command[config]{
						Name: "rejected",
						Declare: func(rejected *cli.CommandBuilder[config]) {
							rejected.Signals.Policy(
								rejected.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each(),
								rejected.Signals.Action.Ignore(),
							)
						},
					})
					return wantErr
				})
			},
		}
		rejectedApp := clitest.Compile(t, definitionUnderTest)
		request := cli.InspectionRequest{
			Args: []string{"rejected"},
		}
		proof := clitest.Inspect(t.Context(), rejectedApp, request)
		proof.Require(
			t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()),
			root.Command("rejected").ObservedDoesNotExist(),
		)
		inspection, err := proof.Inspection()
		// Provider failure aborts signal planning. The observed output must
		// remain inert, but its empty plan cannot prove semantic absence.
		if len(inspection.ExecutionAdmission.SignalPolicies) != 0 || len(inspection.SignalPolicies) != 0 {
			t.Fatal("rejected provider published signal policies")
		}
		if err == nil || !errors.Is(err, wantErr) {
			t.Fatalf("rejected provider error = %v", err)
		}
	})
}

const (
	inspectionSignalNativeInterrupt        = "interrupt"
	inspectionSignalNativeMutated          = "mutated"
	inspectionSignalNativeDynamic          = "dynamic"
	inspectionSignalNativeTerminate        = "terminate"
	inspectionSignalNativeFirst            = "first"
	inspectionSignalAlienctlName           = "alienctl"
	inspectionSignalRunFromProcessChildEnv = "COMMANDMENT_SIGNAL_RUN_FROM_PROCESS_CHILD"
)
