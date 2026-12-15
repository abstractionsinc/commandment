package conformance

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type lifecycleNoticeOldConfig2 struct{ Old int }

type lifecycleNoticeItemsConfig struct{ Items []string }

type lifecycleNoticeOldConfig struct{ Old bool }

type lifecycleNoticeModeConfig struct{ Mode string }

type lifecycleNoticeLabelsConfig struct{ Labels map[string]string }

// A failed fallible Notice delivery attempt remains observable without
// aborting later independent Notice delivery or the application pipeline.
func TestNoticeDeliveryContinuesAfterEarlierFailureAndExecutionIsPreserved(t *testing.T) {
	t.Parallel()
	type config struct{}
	cause := errors.New("first notice delivery failed")
	var delivered []string
	ran := 0
	definition := cli.Definition[config]{
		Name: "notice-continue",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Advisory.Always(cli.Advisory{Code: "first", Severity: cli.NoticeSeverityWarning, Message: "first"})
			root.Advisory.Always(cli.Advisory{Code: "second", Severity: cli.NoticeSeverityWarning, Message: "second"})
		},
		Run: func(context.Context, *config) error {
			ran++
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Notify: func(_ context.Context, notice cli.Notice) error {
			delivered = append(delivered, string(notice.AdvisoryCode))
			if notice.AdvisoryCode == "first" {
				return cause
			}
			return nil
		},
	}
	err := app.Run(t.Context(), request)
	if got, want := delivered, []string{"first", "second"}; !slices.Equal(got, want) {
		t.Fatalf("delivery attempts = %v, want %v despite first failure", got, want)
	}
	if ran != 1 {
		t.Fatalf("application execution calls = %d, want 1", ran)
	}
	if !errors.Is(err, cause) {
		t.Fatalf("Run() error = %v, want first delivery cause", err)
	}
	report := cli.Diagnostics(err)
	if len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != cli.DiagnosticNoticeDeliveryFailure {
		t.Fatalf("delivery diagnostics = %#v, want one notice-delivery failure", report.Diagnostics)
	}
	failure := report.Diagnostics[0].NoticeDelivery
	if failure == nil || failure.Index != 0 || failure.Code != cli.NoticeAdvisory {
		t.Fatalf("delivery failure slot = %#v, want index 0 advisory", failure)
	}
	if code := cli.ExitCode(err); code != 1 {
		t.Fatalf("integration exit code = %d, want 1", code)
	}
}

// Notice construction, suppression disposition, and host delivery are three
// separate operations. A suppressed Notice exists semantically while its
// delivery counter stays zero.
func TestNoticeConstructionSuppressionAndDeliveryRemainSeparateStates(t *testing.T) {
	t.Parallel()
	type config struct{ Quiet bool }
	definition := cli.Definition[config]{
		Name: "notice-semantic",
		Declare: func(root *cli.CommandBuilder[config]) {
			quiet := root.Flags.Bool(&root.Config.Quiet)
			quiet.Long("quiet")
			root.Advisory.Always(cli.Advisory{Code: "suppressed", Severity: cli.NoticeSeverityWarning, Message: "suppressed"})
			root.Advisory.Always(cli.Advisory{Code: "delivered", Severity: cli.NoticeSeverityWarning, Message: "delivered"})
			root.Notice.SuppressWhen(root.When.Equal(quiet, true), cli.NoticeMatch{AdvisoryCode: "suppressed"})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--quiet"}})
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	if len(inspection.Notices) != 2 {
		t.Fatalf("inspection notices = %#v, want both semantic Notices", inspection.Notices)
	}
	states := map[cli.AdvisoryCode]cli.NoticeSuppressionDisposition{}
	for _, notice := range inspection.Notices {
		if notice.Code != cli.NoticeAdvisory {
			t.Fatalf("notice code = %v, want advisory", notice.Code)
		}
		states[notice.AdvisoryCode] = notice.Suppression
	}
	if states["suppressed"] != cli.NoticeSuppressionSuppressed {
		t.Fatalf("suppressed construction state = %v, want suppressed", states["suppressed"])
	}
	if states["delivered"] != cli.NoticeSuppressionNotSuppressed {
		t.Fatalf("delivered construction state = %v, want not suppressed", states["delivered"])
	}

	counts := map[cli.AdvisoryCode]int{}
	request := cli.RunRequest{
		Args: []string{"--quiet"},
		Notify: func(_ context.Context, notice cli.Notice) error {
			counts[notice.AdvisoryCode]++
			return nil
		},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if counts["suppressed"] != 0 {
		t.Fatalf("suppressed delivery count = %d, want zero", counts["suppressed"])
	}
	if counts["delivered"] != 1 {
		t.Fatalf("unsuppressed delivery count = %d, want one", counts["delivered"])
	}
}

func TestLifecycleNoticeInspectionsPreservesLifecycleSemantics(t *testing.T) {
	t.Parallel()
	type config = lifecycleNoticeOldConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Release: cli.Release.SemVer("2.0.0"),
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.Old).Long("old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2.0.0",
				Reason:       "retired",
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--old"},
	}
	proof := clitest.Inspect(t.Context(), app, request)
	proof.Require(t, clitest.Notice(cli.NoticeDeprecatedFlag).Present())
}

func TestLifecycleNoticeDeliveryAttemptsPreservesLifecycleSemantics(t *testing.T) {
	t.Parallel()
	type config = lifecycleNoticeOldConfig
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Run:     func(context.Context, *config) error { return nil },
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.Old).Long("old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2.0.0",
			})
		},
	}
	app := clitest.Compile(t, definition)
	var got []cli.Notice
	request := cli.RunRequest{
		Args:   []string{"--old"},
		Notify: func(_ context.Context, n cli.Notice) error { got = append(got, n); return nil },
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Code != cli.NoticeDeprecatedFlag {
		t.Fatalf("delivered = %#v", got)
	}
}

func TestLifecycleNoticeCandidatesPreservesLifecycleSemantics(t *testing.T) {
	t.Parallel()
	type config = lifecycleNoticeOldConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Release: cli.Release.SemVer("2.0.0"),
		Declare: func(root *cli.CommandBuilder[config]) {
			flag := root.Flags.Bool(&root.Config.Old)
			old := flag.Long("old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2.0.0",
			})
			old.ReplacedBy(flag.Long("new"))
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	old, current := root.Flag("--old").Spelling("--old"), root.Flag("--new").Spelling("--new")
	notice := clitest.Notice(cli.NoticeDeprecatedFlag).On(old)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--old"},
	}).Require(t, clitest.InspectionReady(), clitest.NoticesExactly(notice), notice.ReplacedBy(current))
}

func TestAcceptedDeprecatedDomainEntriesPreservesLifecycleSemantics(t *testing.T) {
	t.Parallel()
	type config = lifecycleNoticeModeConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Release: cli.Release.SemVer("2.0.0"),
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) {
				b.Value("old", "old").Release(cli.ReleaseLifecycle{
					DeprecatedIn: "2.0.0",
				})
				b.Value("new", "new")
			})
			root.Flags.Value(&root.Config.Mode, domain).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--mode", "old"},
	}).Require(t, clitest.Notice(cli.NoticeDeprecatedValue).Present())
}

func TestAcceptedDomainInputsPreservesLifecycleSemantics(t *testing.T) {
	t.Parallel()
	type config = lifecycleNoticeModeConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Release: cli.Release.SemVer("2.0.0"),
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) {
				b.Value("old", "old").Release(cli.ReleaseLifecycle{
					DeprecatedIn: "2.0.0",
				})
			})
			root.Flags.Value(&root.Config.Mode, domain).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	entry := clitest.RootCommand().Flag("--mode").Value().Domain(cli.ValueDomainUseDestination).Entry("old")
	notice := clitest.Notice(cli.NoticeDeprecatedValue).On(entry)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--mode", "old"},
	}).Require(t, clitest.InspectionReady(), clitest.NoticesExactly(notice))
}

func TestLifecycleNoticeSuppressionsPreservesLifecycleSemantics(t *testing.T) {
	t.Parallel()
	type config = lifecycleNoticeModeConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Release: cli.Release.SemVer("2.0.0"),
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) {
				b.Value("old", "old").Release(cli.ReleaseLifecycle{
					DeprecatedIn: "2.0.0",
				})
			})
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Flags.ValueFor(mode).Long("mode")
			root.Notice.SuppressWhen(root.When.Resolved(mode), cli.NoticeMatch{
				Code: cli.NoticeDeprecatedValue,
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	entry := root.Flag("--mode").Value().Domain(cli.ValueDomainUseDestination).Entry("old")
	notice := clitest.Notice(cli.NoticeDeprecatedValue).On(entry)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--mode", "old"},
	}).Require(t,
		clitest.InspectionReady(),
		clitest.NoticesExactly(notice),
		notice.Suppression(cli.NoticeSuppressionSuppressed),
		notice.SuppressedByExactly(root.NoticeSuppressionAt(0)),
	)
}

func TestLifecycleNoticeMatchesPreservesLifecycleSemantics(t *testing.T) {
	t.Parallel()
	type config = lifecycleNoticeOldConfig
	match := cli.NoticeMatch{
		Severity: cli.NoticeSeverityWarning,
		Code:     cli.NoticeDeprecatedFlag,
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Release: cli.Release.SemVer("2.0.0"),
		Declare: func(root *cli.CommandBuilder[config]) {
			old := root.Flags.Bool(&root.Config.Old)
			old.Long("old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2.0.0",
			})
			root.Notice.SuppressWhen(root.When.Resolved(old), match)
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	notice := clitest.Notice(cli.NoticeDeprecatedFlag).On(root.Flag("--old").Spelling("--old"))
	clitest.Schema(app).Require(t, root.NoticeSuppressionAt(0).Match(match))
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--old"},
	}).Require(t,
		clitest.InspectionReady(),
		clitest.NoticesExactly(notice),
		notice.Suppression(cli.NoticeSuppressionSuppressed),
		notice.SuppressedByExactly(root.NoticeSuppressionAt(0)),
	)
}

func TestLifecycleNoticeDeliveryAttempts(t *testing.T) {
	t.Parallel()
	type config = lifecycleNoticeOldConfig
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Run:     func(context.Context, *config) error { return nil },
		Declare: func(root *cli.CommandBuilder[config]) {
			old := root.Flags.Bool(&root.Config.Old)
			old.Long("old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2.0.0",
			})
			root.Notice.SuppressWhen(root.When.Resolved(old), cli.NoticeMatch{
				Code: cli.NoticeDeprecatedFlag,
			})
		},
	}
	app := clitest.Compile(t, definition)
	var delivered []cli.Notice
	request := cli.RunRequest{
		Args: []string{"--old"},
		Notify: func(_ context.Context, notice cli.Notice) error {
			delivered = append(delivered, notice)
			return nil
		},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if len(delivered) != 0 {
		t.Fatalf("suppressed lifecycle notices delivered = %#v", delivered)
	}
}

func TestLifecycleNoticeCandidates(t *testing.T) {
	t.Parallel()
	t.Run("duplicate flag occurrence", func(t *testing.T) {
		t.Parallel()
		type config = lifecycleNoticeOldConfig2
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Release: cli.Release.SemVer("2.0.0"),
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.Count(&root.Config.Old).Occurrences(cli.Count.ZeroOrMore()).
					Long("old").
					Release(cli.ReleaseLifecycle{
						DeprecatedIn: "2.0.0",
					})
			},
		}
		app := clitest.Compile(t, definition)
		old := clitest.RootCommand().Flag("--old").Spelling("--old")
		notice := clitest.Notice(cli.NoticeDeprecatedFlag).On(old)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--old", "--old"},
		}).Require(t, clitest.InspectionReady(), clitest.NoticesExactly(notice))
	})

	t.Run("duplicate domain entry", func(t *testing.T) {
		t.Parallel()
		type config = lifecycleNoticeLabelsConfig
		domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
			values.Value("old", "old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2.0.0",
			})
		})
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Release: cli.Release.SemVer("2.0.0"),
			Declare: func(root *cli.CommandBuilder[config]) {
				labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(domain, domain))
				root.Flags.Keyed(labels).Long("label")
			},
		}
		app := clitest.Compile(t, definition)
		entry := clitest.RootCommand().Flag("--label").Value().Domain(cli.ValueDomainUseMapKey).Entry("old")
		notice := clitest.Notice(cli.NoticeDeprecatedValue).On(entry)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--label", "old=old"},
		}).Require(t, clitest.InspectionReady(), clitest.NoticesExactly(notice))
	})

	t.Run("sensitive value", func(t *testing.T) {
		t.Parallel()
		type config = lifecycleNoticeModeConfig
		domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
			values.Value("old", "old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2.0.0",
			})
		})
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Release: cli.Release.SemVer("2.0.0"),
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.Value(&root.Config.Mode, domain).Long("mode").Sensitive()
			},
		}
		app := clitest.Compile(t, definition)
		entry := clitest.RootCommand().Flag("--mode").Value().Domain(cli.ValueDomainUseDestination).Entry("old")
		notice := clitest.Notice(cli.NoticeDeprecatedValue).On(entry)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--mode", "old"},
		}).Require(t,
			clitest.InspectionReady(), clitest.NoticesExactly(notice), notice.Sensitive(), notice.SubjectRedacted(),
		)
	})
}

func TestAcceptedDomainInputs(t *testing.T) {
	t.Parallel()
	t.Run("sequence element", func(t *testing.T) {
		t.Parallel()
		type config = lifecycleNoticeItemsConfig
		domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
			values.Value("old", "old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2.0.0",
			})
		})
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Release: cli.Release.SemVer("2.0.0"),
			Declare: func(root *cli.CommandBuilder[config]) {
				items := root.Values.Sequence(&root.Config.Items, domain)
				root.Flags.Sequence(items).Long("item")
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--item", "old"},
		}).Require(t, clitest.Notice(cli.NoticeDeprecatedValue).Present())
	})

	t.Run("key", func(t *testing.T) {
		t.Parallel()
		type config = lifecycleNoticeLabelsConfig
		domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
			values.Value("old", "old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2.0.0",
			})
		})
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Release: cli.Release.SemVer("2.0.0"),
			Declare: func(root *cli.CommandBuilder[config]) {
				labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(domain, cli.Value.String()))
				root.Flags.Keyed(labels).Long("label")
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--label", "old=value"},
		}).Require(t, clitest.Notice(cli.NoticeDeprecatedValue).Present())
	})

	t.Run("value", func(t *testing.T) {
		t.Parallel()
		type config = lifecycleNoticeLabelsConfig
		domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
			values.Value("old", "old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2.0.0",
			})
		})
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Release: cli.Release.SemVer("2.0.0"),
			Declare: func(root *cli.CommandBuilder[config]) {
				labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), domain))
				root.Flags.Keyed(labels).Long("label")
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--label", "key=old"},
		}).Require(t, clitest.Notice(cli.NoticeDeprecatedValue).Present())
	})
}

func TestLifecycleNoticeMatches(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		match      cli.NoticeMatch
		suppressed bool
	}{
		{
			name: "all",
			match: cli.NoticeMatch{
				All: true,
			},
			suppressed: true,
		},
		{
			name: "matched severity and code",
			match: cli.NoticeMatch{
				Severity: cli.NoticeSeverityWarning,
				Code:     cli.NoticeDeprecatedFlag,
			},
			suppressed: true,
		},
		{
			name: "matched severity but different code",
			match: cli.NoticeMatch{
				Severity: cli.NoticeSeverityWarning,
				Code:     cli.NoticeDeprecatedValue,
			},
		},
		{
			name: "matched code but different severity",
			match: cli.NoticeMatch{
				Severity: cli.NoticeSeverityInformation,
				Code:     cli.NoticeDeprecatedFlag,
			},
		},
		{
			name: "matched severity and code but unrelated advisory",
			match: cli.NoticeMatch{
				Severity:     cli.NoticeSeverityWarning,
				Code:         cli.NoticeDeprecatedFlag,
				AdvisoryCode: "other",
			},
		},
		{
			name: "severity mismatch",
			match: cli.NoticeMatch{
				Severity: cli.NoticeSeverityInformation,
			},
		},
		{
			name: "code mismatch",
			match: cli.NoticeMatch{
				Code: cli.NoticeDeprecatedValue,
			},
		},
		{
			name: "advisory mismatch",
			match: cli.NoticeMatch{
				AdvisoryCode: "other",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			type config = lifecycleNoticeOldConfig
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{
					Disabled: true,
				},
				Release: cli.Release.SemVer("2.0.0"),
				Declare: func(root *cli.CommandBuilder[config]) {
					old := root.Flags.Bool(&root.Config.Old)
					old.Long("old").Release(cli.ReleaseLifecycle{
						DeprecatedIn: "2.0.0",
					})
					root.Notice.SuppressWhen(root.When.Resolved(old), tc.match)
				},
			}
			app := clitest.Compile(t, definition)
			root := clitest.RootCommand()
			notice := clitest.Notice(cli.NoticeDeprecatedFlag).On(root.Flag("--old").Spelling("--old"))
			want := cli.NoticeSuppressionNotSuppressed
			if tc.suppressed {
				want = cli.NoticeSuppressionSuppressed
			}
			clitest.Schema(app).Require(t, root.NoticeSuppressionAt(0).Match(tc.match))
			clitest.Inspect(t.Context(), app, cli.InspectionRequest{
				Args: []string{"--old"},
			}).Require(t, clitest.InspectionReady(), clitest.NoticesExactly(notice), notice.Suppression(want))
		})
	}

	// All is a universal match, not a bypass for contradictory criteria.
	// The zero-match invalidity has a separate accepted compiler witness.
	t.Run("All cannot combine with narrower criteria", func(t *testing.T) {
		t.Parallel()
		type config = lifecycleNoticeOldConfig
		clitest.CompileFails(t, cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				old := root.Flags.Bool(&root.Config.Old)
				old.Long("old")
				root.Notice.SuppressWhen(root.When.Resolved(old), cli.NoticeMatch{
					All:  true,
					Code: cli.NoticeDeprecatedFlag,
				})
			},
		}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	})
}

type noticeDeliveryConfig struct{}

func declareNoticeDeliveryFixture(root *cli.CommandBuilder[noticeDeliveryConfig]) {
	root.Advisory.Always(cli.Advisory{
		Code:     "warning",
		Severity: cli.NoticeSeverityWarning,
		Message:  "warning",
	})
}

func TestDeliverNoticesPreservesNoticeSemantics(t *testing.T) {
	t.Parallel()
	type config = noticeDeliveryConfig
	cause := errors.New("delivery failed")
	definition := cli.Definition[config]{
		Name:    "tool",
		Declare: declareNoticeDeliveryFixture,
		Run:     func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	calls := 0
	request := cli.RunRequest{
		Notify: func(_ context.Context, n cli.Notice) error {
			calls++
			if n.AdvisoryCode != "warning" {
				t.Fatalf("notice=%#v", n)
			}
			return cause
		},
	}
	err := app.Run(t.Context(), request)
	if calls != 1 || !errors.Is(err, cause) {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}

func TestDiagnosticNoticePhasePreservesNoticeSemantics(t *testing.T) {
	t.Parallel()
	type config = noticeDeliveryConfig
	cause := errors.New("delivery failed")
	definition := cli.Definition[config]{
		Name:    "tool",
		Declare: declareNoticeDeliveryFixture,
		Run:     func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Notify: func(context.Context, cli.Notice) error { return cause },
	}
	err := app.Run(t.Context(), request)
	if !errors.Is(err, cause) {
		t.Fatalf("delivery cause not preserved: %v", err)
	}
	diagnostic := clitest.Diagnostic(cli.DiagnosticNoticeDeliveryFailure)
	clitest.Diagnostics(err).
		Require(t, diagnostic.Present(), diagnostic.NoticeDelivery().Phase(cli.NoticePhaseAnalysis))
}

func TestValidNoticePhasePreservesNoticeSemantics(t *testing.T) {
	t.Parallel()
	type config = noticeDeliveryConfig
	definition := cli.Definition[config]{
		Name:    "tool",
		Declare: declareNoticeDeliveryFixture,
		Run:     func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Notify: func(context.Context, cli.Notice) error { return nil },
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
}

type noticeNoticeFixtureConfig struct{}

func noticeNoticeDeliveryApp(t testing.TB, run func(), codes ...cli.AdvisoryCode) cli.Application {
	t.Helper()
	type config = noticeNoticeFixtureConfig
	definition := cli.Definition[config]{
		Name: "notices",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "child",
				Run: func(context.Context, *config) error {
					if run != nil {
						run()
					}
					return nil
				},
				Declare: func(child *cli.CommandBuilder[config]) {
					for _, code := range codes {
						child.Advisory.Always(cli.Advisory{
							Code:     code,
							Severity: cli.NoticeSeverityWarning,
							Message:  string(code),
						})
					}
				},
			})
		},
	}
	return clitest.Compile(t, definition)
}

type noticeNameLimitConfig struct {
	Name  string
	Limit int
}

type noticeContextKey struct{}

type noticeReferenceModeConfig struct {
	Reference bool
	Mode      string
}

type noticeConfig struct{}

func TestDefinitionAuthoringLowersRulesAdvisoriesAndNoticeSuppression(t *testing.T) {
	t.Parallel()
	type config = noticeNameLimitConfig
	ruleCalled, advisoryCalled := false, false
	definition := cli.Definition[config]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[config]) {
			name := root.Values.String(&root.Config.Name)
			limit := root.Values.Int(&root.Config.Limit)
			root.Rule.Require(name)
			root.Rule.When(root.Rule.ContributedBy(name, cli.ValueProducerKindFlag)).Between(limit, 1, 10)
			root.Rule.Check("custom-rule", func(context.Context, *config, cli.Dependencies) (bool, error) { ruleCalled = true; return true, nil }).
				Subject(name).
				DependsOn(limit.OptionalDependency())
			root.Advisory.Always(cli.Advisory{
				Code:     "always",
				Severity: cli.NoticeSeverityInformation,
				Message:  "always message",
			}).Subject(name)
			root.Advisory.Detect(func(context.Context, *config, cli.Dependencies) (bool, error) {
				advisoryCalled = true
				return true, nil
			}, cli.Advisory{
				Code:     "dynamic",
				Severity: cli.NoticeSeverityWarning,
				Message:  "dynamic message",
			}).DependsOn(limit)
			root.Notice.SuppressWhen(root.When.Resolved(name), cli.NoticeMatch{
				AdvisoryCode: "dynamic",
			})
		},
	}
	app := clitest.Compile(t, definition)
	if ruleCalled || advisoryCalled {
		t.Fatal("analysis callbacks executed during Compile")
	}
	root := clitest.RootCommand()
	clitest.Schema(app).Require(t,
		root.RulesExactly(root.RuleAt(0), root.RuleAt(1), root.RuleAt(2)),
		root.AdvisoriesExactly(root.AdvisoryAt(0), root.AdvisoryAt(1)),
		root.NoticeSuppressionsExactly(root.NoticeSuppressionAt(0)),
	)
}

func TestDeliverNoticesWithoutHandlerMakesNoDeliveryAttempt(t *testing.T) {
	t.Parallel()
	ran := false
	app := noticeNoticeDeliveryApp(t, func() { ran = true }, "one")
	request := cli.InspectionRequest{
		Args: []string{"child"},
	}
	inspection, err := app.Inspect(t.Context(), request)
	if err != nil || len(inspection.Notices) != 1 || inspection.Notices[0].AdvisoryCode != "one" {
		t.Fatalf("Inspect before no-handler Run: err=%v notices=%#v", err, inspection.Notices)
	}
	runRequest := cli.RunRequest{
		Args: []string{"child"},
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("Run without Notify: %v", err)
	}
	if !ran {
		t.Fatal("Run without Notify did not execute application after Notice construction")
	}
}

func TestDeliverNoticesPreservesStructuredFailuresAndContinues(t *testing.T) {
	t.Parallel()
	ran := false
	app := noticeNoticeDeliveryApp(t, func() { ran = true }, "first", "second", "third")
	firstErr := errors.New("first Notice delivery failed")
	thirdErr := errors.New("third Notice delivery failed")
	var calls []cli.AdvisoryCode
	var originalPaths [][]string
	request := cli.RunRequest{
		Args: []string{"child"},
		Notify: func(_ context.Context, notice cli.Notice) error {
			calls = append(calls, notice.AdvisoryCode)
			originalPaths = append(originalPaths, append([]string(nil), notice.CommandPath...))
			if len(notice.CommandPath) == 0 {
				t.Fatalf("nested delivered Notice has empty CommandPath: %#v", notice)
			}
			// The handler owns only its delivered snapshot. Mutation must not alter
			// retained delivery-failure metadata.
			notice.CommandPath[0] = "host-mutated"
			switch notice.AdvisoryCode {
			case "first":
				return firstErr
			case "third":
				return thirdErr
			default:
				return nil
			}
		},
	}
	err := app.Run(
		t.Context(),
		request,
	)
	if !slices.Equal(calls, []cli.AdvisoryCode{"first", "second", "third"}) {
		t.Fatalf("delivery order = %#v", calls)
	}
	if !ran {
		t.Fatal("Notice delivery failures stopped the application execution pipeline")
	}
	if err == nil || !errors.Is(err, firstErr) || !errors.Is(err, thirdErr) {
		t.Fatalf("Run error = %v, want both delivery causes", err)
	}
	report := cli.Diagnostics(err)
	var deliveries []cli.NoticeDeliveryFailure
	for _, diagnostic := range report.Diagnostics {
		if diagnostic.Code == cli.DiagnosticNoticeDeliveryFailure && diagnostic.NoticeDelivery != nil {
			deliveries = append(deliveries, *diagnostic.NoticeDelivery)
		}
	}
	if len(deliveries) != 2 {
		t.Fatalf("notice delivery diagnostics = %#v", report.Diagnostics)
	}
	wantIndexes := []int{0, 2}
	wantPaths := [][]string{originalPaths[0], originalPaths[2]}
	for i, delivery := range deliveries {
		if delivery.Index != wantIndexes[i] || delivery.Phase != cli.NoticePhaseAnalysis ||
			delivery.Code != cli.NoticeAdvisory ||
			!slices.Equal(delivery.CommandPath, wantPaths[i]) {
			t.Fatalf(
				"delivery[%d] = %#v, want index %d analysis advisory path %#v",
				i,
				delivery,
				wantIndexes[i],
				wantPaths[i],
			)
		}
	}
}

func TestDeliverNoticesPreservesCallerContextAndSynchronousAttemptOrder(t *testing.T) {
	t.Parallel()
	app := noticeNoticeDeliveryApp(t, nil, "first", "second")
	type contextKey = noticeContextKey
	ctx := context.WithValue(t.Context(), contextKey{}, "value")
	var order []cli.AdvisoryCode
	request := cli.RunRequest{
		Args: []string{"child"},
		Notify: func(callCtx context.Context, notice cli.Notice) error {
			if got := callCtx.Value(contextKey{}); got != "value" {
				t.Fatalf("context value = %#v", got)
			}
			order = append(order, notice.AdvisoryCode)
			return nil
		},
	}
	err := app.Run(ctx, request)
	if err != nil || !slices.Equal(order, []cli.AdvisoryCode{"first", "second"}) {
		t.Fatalf("Run err=%v order=%#v", err, order)
	}
}

func TestLifecycleNoticesAttributeDeprecatedSpellingAndDomainEntryExactly(t *testing.T) {
	t.Parallel()
	type config = noticeReferenceModeConfig
	definition := cli.Definition[config]{
		Name: "lifecycle",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Release: cli.Release.SemVer("2.0.0"),
		Run:     func(context.Context, *config) error { return nil },
		Declare: func(root *cli.CommandBuilder[config]) {
			flag := root.Flags.Bool(&root.Config.Reference)
			old := flag.Long("old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2.0.0",
				Reason:       "use --new",
			})
			newer := flag.Long("new")
			old.ReplacedBy(newer)

			domain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
				reference := builder.Value("reference", "reference").Description("reference mode").
					Release(cli.ReleaseLifecycle{
						DeprecatedIn: "2.0.0",
						Reason:       "use modern",
					})
				modern := builder.Value("modern", "modern").Description("modern mode")
				reference.ReplacedBy(modern)
			})
			root.Flags.Value(&root.Config.Mode, domain).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)

	oldSpelling := clitest.RootCommand().Flag("--old").Spelling("--old")
	newSpelling := clitest.RootCommand().Flag("--new").Spelling("--new")
	referenceEntry := clitest.RootCommand().
		Flag("--mode").
		Value().
		Domain(cli.ValueDomainUseDestination).
		Entry("reference")
	modernEntry := clitest.RootCommand().Flag("--mode").Value().Domain(cli.ValueDomainUseDestination).Entry("modern")
	deprecatedFlag := clitest.Notice(cli.NoticeDeprecatedFlag).On(oldSpelling)
	deprecatedValue := clitest.Notice(cli.NoticeDeprecatedValue).On(referenceEntry)
	request := cli.InspectionRequest{
		Args: []string{"--old", "--mode", "reference"},
	}
	clitest.Inspect(t.Context(), app, request).Require(t,
		clitest.NoticesExactly(deprecatedFlag, deprecatedValue),
		deprecatedFlag.ReplacedBy(newSpelling),
		deprecatedFlag.Reason("use --new"),
		deprecatedValue.ReplacedBy(modernEntry),
		deprecatedValue.Reason("use modern"),
	)

	// Runtime delivery remains an ordinary-Go application-effect assertion. IDs
	// are discovered only for that callback observation, not for Inspection proof.
	schema := app.Schema()
	var oldID cli.FlagSpellingID
	for id, spelling := range schema.FlagSpellings {
		if spelling.Spelling.Text == "--old" {
			oldID = id
		}
	}
	var referenceID cli.ValueDomainEntryID
	for id, entry := range schema.ValueDomainEntries {
		if entry.Name == "reference" {
			referenceID = id
		}
	}
	if oldID == 0 || referenceID == 0 {
		t.Fatalf("runtime delivery identities old=%v reference=%v", oldID, referenceID)
	}

	var delivered []cli.Notice
	runRequest := cli.RunRequest{
		Args: []string{"--old", "--mode", "reference"},
		Notify: func(_ context.Context, notice cli.Notice) error {
			delivered = append(delivered, notice)
			return nil
		},
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(delivered) != 2 || delivered[0].Declaration.FlagSpelling != oldID ||
		delivered[1].Declaration.ValueDomainEntry != referenceID {
		t.Fatalf("delivered lifecycle notices = %#v", delivered)
	}
}

func TestRunFailureSettlementPreservesPrimaryNoticeAndIndependentCallerCancellation(t *testing.T) {
	t.Parallel()
	type config = noticeConfig
	primary := errors.New("application primary")
	noticeCause := errors.New("notice delivery")
	callerCause := errors.New("caller cancellation")
	ctx, cancel := context.WithCancelCause(t.Context())

	definition := cli.Definition[config]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Advisory.Always(cli.Advisory{
				Code:     "settlement",
				Severity: cli.NoticeSeverityWarning,
				Message:  "settlement",
			})
		},
		Run: func(context.Context, *config) error {
			cancel(callerCause)
			return primary
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	request := cli.RunRequest{
		Notify: func(context.Context, cli.Notice) error { return noticeCause },
	}
	got := app.Run(ctx, request)
	if got == nil {
		t.Fatal("Run() error = nil")
	}
	if got.Error() != primary.Error() {
		t.Fatalf("highest-precedence error string = %q, want %q", got.Error(), primary.Error())
	}
	for _, branch := range []error{primary, noticeCause, callerCause} {
		if !errors.Is(got, branch) {
			t.Fatalf("Run() error lost branch %v: %v", branch, got)
		}
	}
	if report := cli.Diagnostics(
		got,
	); len(report.Diagnostics) != 1 ||
		report.Diagnostics[0].Code != cli.DiagnosticNoticeDeliveryFailure {
		t.Fatalf("Diagnostics(Run error) = %#v", report)
	}
}

func TestAcceptedDomainInputsProduceNoticesForEachSemanticComponent(t *testing.T) {
	t.Parallel()
	type config struct {
		Items       []string
		LabelsByKey map[string]string
		LabelsByVal map[string]string
	}
	deprecatedDomain := func() cli.ValueDomain[string] {
		return cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
			values.Value("old", "old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2.0.0",
			})
		})
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Release: cli.Release.SemVer("2.0.0"),
		Declare: func(root *cli.CommandBuilder[config]) {
			items := root.Values.Sequence(&root.Config.Items, deprecatedDomain())
			root.Flags.Sequence(items).Long("item")

			labelsByKey := root.Values.Keyed(&root.Config.LabelsByKey, cli.Value.Keyed(deprecatedDomain(), cli.Value.String()))
			root.Flags.Keyed(labelsByKey).Long("key-label")

			labelsByValue := root.Values.Keyed(&root.Config.LabelsByVal, cli.Value.Keyed(cli.Value.String(), deprecatedDomain()))
			root.Flags.Keyed(labelsByValue).Long("value-label")
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	item := root.Flag("--item").Value().Domain(cli.ValueDomainUseSequenceElement).Entry("old")
	key := root.Flag("--key-label").Value().Domain(cli.ValueDomainUseMapKey).Entry("old")
	value := root.Flag("--value-label").Value().Domain(cli.ValueDomainUseMapValue).Entry("old")
	itemNotice := clitest.Notice(cli.NoticeDeprecatedValue).On(item)
	keyNotice := clitest.Notice(cli.NoticeDeprecatedValue).On(key)
	valueNotice := clitest.Notice(cli.NoticeDeprecatedValue).On(value)
	request := cli.InspectionRequest{
		Args: []string{"--item", "old", "--key-label", "old=value", "--value-label", "key=old"},
	}
	proof := clitest.Inspect(t.Context(), app, request)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	if len(inspection.Notices) != 3 {
		t.Fatalf("notice count = %d, want 3", len(inspection.Notices))
	}
	proof.Require(t,
		clitest.InspectionReady(),
		itemNotice.Present(),
		keyNotice.Present(),
		valueNotice.Present(),
	)
}

// Delivery callbacks own their individual Notice snapshots, not the remaining queue.
func TestNoticeHandlerMutationDoesNotChangeLaterCandidates(t *testing.T) {
	t.Parallel()
	app := noticeNoticeDeliveryApp(t, nil, "first", "second")
	var delivered []cli.AdvisoryCode
	var paths [][]string
	request := cli.RunRequest{Args: []string{"child"}, Notify: func(_ context.Context, notice cli.Notice) error {
		delivered = append(delivered, notice.AdvisoryCode)
		paths = append(paths, append([]string(nil), notice.CommandPath...))
		if notice.AdvisoryCode == "first" {
			for i := range notice.CommandPath {
				notice.CommandPath[i] = "corrupted"
			}
			notice.Message = "corrupted"
		}
		return nil
	}}
	err := app.Run(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(delivered, []cli.AdvisoryCode{"first", "second"}) {
		t.Fatalf("delivery order/count = %v", delivered)
	}
	if !slices.Equal(paths[0], []string{"child"}) || !slices.Equal(paths[1], []string{"child"}) {
		t.Fatalf("independent delivery paths = %#v", paths)
	}
}

func TestDistinctIdenticalSuppressionDeclarationsRemainDistinct(t *testing.T) {
	t.Parallel()
	type config struct{ Mode string }
	definition := cli.Definition[config]{Name: "notice-suppress", Declare: func(root *cli.CommandBuilder[config]) {
		mode := root.Values.String(&root.Config.Mode)
		root.Flags.ValueFor(mode).Long("mode")
		root.Advisory.Always(cli.Advisory{Code: "quiet", Severity: cli.NoticeSeverityWarning, Message: "quiet"})
		for range 2 {
			root.Notice.SuppressWhen(root.When.Resolved(mode), cli.NoticeMatch{AdvisoryCode: "quiet"})
		}
	}, Run: func(context.Context, *config) error { return nil }}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	clitest.Schema(app).Require(t, root.NoticeSuppressionsExactly(root.NoticeSuppressionAt(0), root.NoticeSuppressionAt(1)))
	notice := clitest.Notice(cli.NoticeAdvisory).Advisory("quiet")
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--mode", "on"}}).Require(t,
		clitest.InspectionReady(), clitest.NoticesExactly(notice),
		notice.Suppression(cli.NoticeSuppressionSuppressed),
		notice.SuppressedByExactly(root.NoticeSuppressionAt(0), root.NoticeSuppressionAt(1)))
	calls := 0
	request := cli.RunRequest{Args: []string{"--mode", "on"}, Notify: func(context.Context, cli.Notice) error { calls++; return nil }}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("suppressed deliveries = %d, want zero", calls)
	}
}

func TestBestEffortNoticeHostConsumesItsOwnFailure(t *testing.T) {
	t.Parallel()
	type config struct{}
	calls := 0
	definition := cli.Definition[config]{
		Name: "best-effort-notice",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Advisory.Always(cli.Advisory{Code: "best", Severity: cli.NoticeSeverityInformation, Message: "best"})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{Notify: func(context.Context, cli.Notice) error {
		calls++
		return nil
	}}
	err := app.Run(t.Context(), request)
	if err != nil {
		t.Fatalf("Run() error = %v, want host-consumed best-effort success", err)
	}
	if calls != 1 {
		t.Fatalf("Notify calls = %d, want 1", calls)
	}
}

func TestBuriedNoticeExitCodeDoesNotControlInvocationExit(t *testing.T) {
	t.Parallel()
	type config struct{}
	cause := cli.WithExitCode(errors.New("notice delivery failure"), 17)
	definition := cli.Definition[config]{
		Name: "notice-exit-barrier",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Advisory.Always(cli.Advisory{Code: "delivery", Severity: cli.NoticeSeverityWarning, Message: "delivery"})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{Notify: func(context.Context, cli.Notice) error {
		return fmt.Errorf("delivery wrapper: %w", cause)
	}}
	err := app.Run(t.Context(), request)
	if !errors.Is(err, cause) {
		t.Fatalf("Run() error = %v, want buried delivery cause reachable", err)
	}
	if code := cli.ExitCode(err); code == 17 {
		t.Fatalf("buried Notice exit code leaked into invocation exit: %d", code)
	}
}

// Equivalent prepared inputs, deterministic callbacks and equivalent host
// behavior must publish one canonical Notice order. The settled-destination
// lookup must not let map iteration define semantic order.
func TestLifecycleValueNoticesUseDeclarationOrder(t *testing.T) {
	t.Parallel()
	type config struct{ A, B, C string }
	domain := func(name string) cli.ValueDomain[string] {
		return cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
			builder.Value(name, name).Release(cli.ReleaseLifecycle{DeprecatedIn: "2.0.0"})
		})
	}
	definition := cli.Definition[config]{
		Name:    "tool",
		Help:    cli.HelpConfig{Disabled: true},
		Release: cli.Release.SemVer("2.0.0"),
		Declare: func(builder *cli.CommandBuilder[config]) {
			builder.Flags.Value(&builder.Config.A, domain("old-a")).Long("a")
			builder.Flags.Value(&builder.Config.B, domain("old-b")).Long("b")
			builder.Flags.Value(&builder.Config.C, domain("old-c")).Long("c")
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	args := []string{"--a", "old-a", "--b", "old-b", "--c", "old-c"}
	want := []string{"old-a", "old-b", "old-c"}
	for operation := range 16 {
		proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: slices.Clone(args)})
		inspection, err := proof.Inspection()
		if err != nil || inspection.Status != cli.InspectionStatusReady || inspection.Truncated || len(inspection.Notices) != len(want) {
			t.Fatalf("operation %d premise: err=%v status=%v truncated=%v notices=%d", operation, err, inspection.Status, inspection.Truncated, len(inspection.Notices))
		}
		got := make([]string, 0, len(inspection.Notices))
		for _, notice := range inspection.Notices {
			if notice.Code != cli.NoticeDeprecatedValue || notice.Declaration.ValueDomainEntry == 0 || notice.Sensitive {
				t.Fatalf("operation %d notice = %#v", operation, notice)
			}
			got = append(got, notice.Subject)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("operation %d Notice order = %v, want %v", operation, got, want)
		}
		proof.Require(t,
			clitest.NoticesExactly(clitest.NoticeAt(0), clitest.NoticeAt(1), clitest.NoticeAt(2)),
			clitest.NoticeAt(0).Code(cli.NoticeDeprecatedValue),
			clitest.NoticeAt(1).Code(cli.NoticeDeprecatedValue),
			clitest.NoticeAt(2).Code(cli.NoticeDeprecatedValue),
		)
	}
}
