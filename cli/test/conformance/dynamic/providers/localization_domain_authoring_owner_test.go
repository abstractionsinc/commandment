package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Lifecycle and presentation text resolve at the actual declaration authoring
// owner. Schema keeps the canonical source slot.
func TestLifecyclePresentationResolvesAtAuthoredApplicationOwner(t *testing.T) {
	t.Parallel()
	type config struct {
		Old  bool
		Mode string
	}
	definition := cli.Definition[config]{
		Name:    "localized-owner",
		Help:    cli.HelpConfig{Disabled: true},
		Release: cli.Release.SemVer("2.0.0"),
		Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
			Locale: "fr",
			Translations: cli.Translations{
				"flag reason":   "application flag",
				"domain reason": "application domain",
				"entry source":  "application entry",
			},
		}}},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.Old).Long("old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2.0.0",
				Reason:       "flag reason",
			})
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
				builder.Value("old", "old").Description("entry source").Release(cli.ReleaseLifecycle{
					DeprecatedIn: "2.0.0",
					Reason:       "domain reason",
				})
			})
			root.Flags.Value(&root.Config.Mode, domain).Long("mode")
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)

	spelling := clitest.RootCommand().Flag("--old").Spelling("--old")
	entry := clitest.RootCommand().Flag("--mode").Value().Domain(cli.ValueDomainUseDestination).Entry("old")
	flagNotice := clitest.Notice(cli.NoticeDeprecatedFlag).On(spelling)
	valueNotice := clitest.Notice(cli.NoticeDeprecatedValue).On(entry)

	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--old", "--mode", "old"}, Locale: "fr",
	}).Require(t,
		clitest.InspectionReady(),
		clitest.NoticesExactly(flagNotice, valueNotice),
		flagNotice.Reason("application flag"),
		valueNotice.Reason("application domain"),
		spelling.ReleaseLifecycle(cli.ReleaseLifecycle{DeprecatedIn: "2.0.0", Reason: "application flag"}),
		entry.ReleaseLifecycle(cli.ReleaseLifecycle{DeprecatedIn: "2.0.0", Reason: "application domain"}),
		entry.PresentedDescription(cli.Description{Short: "application entry"}),
	)

	clitest.Reference(app, cli.ReferenceOptions{Locale: "fr"}).Require(t,
		spelling.ReleaseLifecycle(cli.ReleaseLifecycle{DeprecatedIn: "2.0.0", Reason: "application flag"}),
		entry.ReleaseLifecycle(cli.ReleaseLifecycle{DeprecatedIn: "2.0.0", Reason: "application domain"}),
		entry.PresentedDescription(cli.Description{Short: "application entry"}),
	)

	// Schema remains the canonical source projection and never consumes the
	// effective operation locale.
	clitest.Schema(app).Require(t,
		spelling.ReleaseLifecycle(cli.ReleaseLifecycle{DeprecatedIn: "2.0.0", Reason: "flag reason"}),
		entry.ReleaseLifecycle(cli.ReleaseLifecycle{DeprecatedIn: "2.0.0", Reason: "domain reason"}),
		entry.SourceDescription(cli.Description{Short: "entry source"}),
	)
}

// One provider-authored domain may be shared by several commands. Its
// presentation owner is the authoring publication, not a representative
// consumer, so a second consumer cannot turn it into application-owned text.
func TestSharedProviderDomainKeepsAuthoredPresentationOwner(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                     string
		localized, sourceOnly    bool
		wantDescription, wantWhy string
	}{
		{name: "independent provider catalog", localized: true, wantDescription: "provider entry", wantWhy: "provider reason"},
		{name: "provider source only", localized: true, sourceOnly: true, wantDescription: "entry source", wantWhy: "reason source"},
		{name: "provider without catalog", wantDescription: "application entry", wantWhy: "application reason"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			type config struct{ Word string }
			definition := cli.Definition[config]{
				Name:    "shared-provider-owner",
				Help:    cli.HelpConfig{Disabled: true},
				Release: cli.Release.SemVer("2.0.0"),
				Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
					Locale: "fr",
					Translations: cli.Translations{
						"entry source":  "application entry",
						"reason source": "application reason",
					},
				}}},
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
						if tc.localized {
							localization := cli.Localization{DefaultLocale: "en"}
							if !tc.sourceOnly {
								localization.Bundles = []cli.TranslationBundle{{
									Locale: "fr",
									Translations: cli.Translations{
										"entry source":  "provider entry",
										"reason source": "provider reason",
									},
								}}
							}
							batch.Localization(localization)
						}
						domain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
							builder.Value("old", "old").Description("entry source").Release(cli.ReleaseLifecycle{
								DeprecatedIn: "2.0.0",
								Reason:       "reason source",
							})
						})
						declare := func(command *cli.CommandBuilder[config]) {
							command.Flags.Value(&command.Config.Word, domain).Long("word")
						}
						run := func(context.Context, *config) error { return nil }
						batch.Command(cli.Command[config]{Name: "one", Declare: declare, Run: run})
						batch.Command(cli.Command[config]{Name: "two", Declare: declare, Run: run})
						return nil
					})
				},
			}
			app := clitest.Compile(t, definition)

			for _, command := range []string{"one", "two"} {
				entry := clitest.Command(command).Flag("--word").Value().Domain(cli.ValueDomainUseDestination).Entry("old")
				notice := clitest.Notice(cli.NoticeDeprecatedValue).On(entry)
				clitest.Inspect(t.Context(), app, cli.InspectionRequest{
					Args: []string{command, "--word", "old"}, Locale: "fr",
				}).Require(t,
					clitest.InspectionReady(),
					clitest.NoticesExactly(notice),
					notice.Reason(tc.wantWhy),
					entry.Origin(cli.DeclarationOriginProvider),
					entry.ReleaseLifecycle(cli.ReleaseLifecycle{DeprecatedIn: "2.0.0", Reason: tc.wantWhy}),
					entry.PresentedDescription(cli.Description{Short: tc.wantDescription}),
				)
			}
		})
	}
}
