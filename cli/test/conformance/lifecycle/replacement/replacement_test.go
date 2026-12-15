package conformance

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type authoringReplacementNameLegacyModeConfig struct{ Name, Legacy, Mode, Gate, OldFlag, NewFlag string }

type authoringReplacementLegacyCommandConfig struct{ Name string }

type authoringReplacementCurrentCommandConfig struct{ Verbose bool }

func TestReplacementAuthoringProjectsDeclaredSemantics(t *testing.T) {
	t.Parallel()
	type config struct{ Name, Legacy, Current string }
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.Ordered("2", "1", "2"),
		Declare: func(root *cli.CommandBuilder[config]) {
			flag := root.Flags.String(&root.Config.Name)
			old := flag.Long("old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2",
			})
			current := flag.Long("new").Release(cli.ReleaseLifecycle{
				IntroducedIn: "1",
			})
			old.ReplacedBy(current).Hidden()
			oldEnv := root.Values.Environment(root.Values.String(&root.Config.Legacy), "OLD").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2",
			})
			newEnv := root.Values.Environment(root.Values.String(&root.Config.Current), "NEW").Release(cli.ReleaseLifecycle{
				IntroducedIn: "1",
			})
			oldEnv.ReplacedBy(newEnv)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				a := form.Literal("old").Release(cli.ReleaseLifecycle{
					DeprecatedIn: "2",
				})
				b := form.Literal("new").Release(cli.ReleaseLifecycle{
					IntroducedIn: "1",
				})
				a.ReplacedBy(b).EndOfOptions()
			})
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).Require(t,
		clitest.RootCommand().FlagAt(0).Spelling("--old").ReplacedBy(clitest.RootCommand().FlagAt(0).Spelling("--new")),
		clitest.RootCommand().FlagAt(0).Spelling("--old").Hidden(),
		clitest.RootCommand().Environment("OLD").ReplacedBy(clitest.RootCommand().Environment("NEW")),
		clitest.RootCommand().
			ArgumentFormAt(0).
			Literal("old").
			ReplacedBy(clitest.RootCommand().ArgumentFormAt(0).Literal("new")),
		clitest.RootCommand().ArgumentFormAt(0).Literal("old").EndOfOptions(),
	)

	// A direct chain must retain both authored edges. An implementation that
	// flattens old->middle->latest into old->latest loses exact replacement
	// identity even though all three declarations remain in Schema.
	t.Run("nontransitive direct flag chain", func(t *testing.T) {
		t.Parallel()
		type chainConfig struct{ Old, Middle, Latest string }
		definition := cli.Definition[chainConfig]{
			Name: "tool", Release: cli.Release.Ordered("3", "1", "2", "3"),
			Declare: func(root *cli.CommandBuilder[chainConfig]) {
				oldFlag := root.Flags.String(&root.Config.Old).Release(cli.ReleaseLifecycle{DeprecatedIn: "2"})
				oldFlag.Long("old")
				middleFlag := root.Flags.String(&root.Config.Middle).Release(cli.ReleaseLifecycle{IntroducedIn: "1", DeprecatedIn: "3"})
				middleFlag.Long("middle")
				latestFlag := root.Flags.String(&root.Config.Latest).Release(cli.ReleaseLifecycle{IntroducedIn: "2"})
				latestFlag.Long("latest")
				oldFlag.ReplacedBy(middleFlag)
				middleFlag.ReplacedBy(latestFlag)
			},
		}
		chained := clitest.Compile(t, definition)
		root := clitest.RootCommand()
		clitest.Schema(chained).Require(t,
			root.Flag("--old").ReplacedBy(root.Flag("--middle")),
			root.Flag("--middle").ReplacedBy(root.Flag("--latest")),
		)
	})
}

func TestReplacementAuthoringProjectsDistinctReplacementCarriers(t *testing.T) {
	t.Parallel()
	type config = authoringReplacementNameLegacyModeConfig
	domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) {
		modern := b.Value("modern", "modern")
		legacyValue := b.Value("legacy-value", "legacy-value")
		legacyValue.ReplacedBy(modern).Hidden()
		legacy := b.Alias("legacy", modern)
		legacy.ReplacedBy(modern).Hidden()
	})
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.Ordered("2", "1", "2"),
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Value(&root.Config.Mode, domain).Long("mode")
			oldFlag := root.Flags.String(&root.Config.OldFlag).Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2",
			})
			oldFlag.Long("old-value")
			newFlag := root.Flags.String(&root.Config.NewFlag).Release(cli.ReleaseLifecycle{
				IntroducedIn: "1",
			})
			newFlag.Long("new-value")
			oldFlag.ReplacedBy(newFlag).Hidden()
			gate := root.Values.String(&root.Config.Gate)
			root.Values.Default(gate, "visible")
			visible := root.When.Resolved(gate)
			oldCommand := root.Subcommands.Command(cli.Command[authoringReplacementLegacyCommandConfig]{
				Name: "old",
				Release: cli.ReleaseLifecycle{
					DeprecatedIn: "2",
				},
				Declare: func(child *cli.CommandBuilder[authoringReplacementLegacyCommandConfig]) {
					child.Flags.String(&child.Config.Name).Long("name")
				},
			})
			newCommand := root.Subcommands.Command(cli.Command[authoringReplacementCurrentCommandConfig]{
				Name: "new",
				Release: cli.ReleaseLifecycle{
					IntroducedIn: "1",
				},
			})
			oldCommand.ReplacedBy(newCommand).VisibleWhen(visible)
			var oldArg, newArg cli.ArgumentDeclaration[config, string]
			oldForm := root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				oldArg = form.String(&form.Config.Legacy, "old").Release(cli.ReleaseLifecycle{
					DeprecatedIn: "2",
				})
				newArg = form.String(&form.Config.Name, "new").Release(cli.ReleaseLifecycle{
					IntroducedIn: "1",
				})
				oldArg.ReplacedBy(newArg).Hidden()
			}).Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2",
			})
			newForm := root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.Literal("replacement") }).
				Release(cli.ReleaseLifecycle{
					IntroducedIn: "1",
				})
			oldForm.ReplacedBy(newForm).VisibleWhen(visible)
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	oldForm, newForm := root.ArgumentFormAt(0), root.ArgumentFormAt(1)
	domainLocator := root.Flag("--mode").Value().Domain(cli.ValueDomainUseDestination)
	clitest.Schema(app).Require(t,
		root.ArgumentFormsExactly(oldForm, newForm),
		oldForm.ReplacedBy(newForm),
		oldForm.Term("old").ReplacedBy(oldForm.Term("new")),
		oldForm.Term("old").Hidden(),
		root.Command("old").CanonicalEntry().ReplacedBy(root.Command("new").CanonicalEntry()),
		domainLocator.Entry("legacy").ReplacedBy(domainLocator.Entry("modern")),
		domainLocator.Entry("legacy-value").ReplacedBy(domainLocator.Entry("modern")),
		domainLocator.Entry("legacy-value").Hidden(),
		root.Flag("--old-value").ReplacedBy(root.Flag("--new-value")),
		root.Flag("--old-value").Hidden(),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		root.Command("old").Visible(),
		root.ArgumentFormAt(0).Visible(),
	)
}

func TestReplacementAuthoringRejectsDuplicateAndCyclicRelations(t *testing.T) {
	t.Parallel()
	t.Run("duplicate source", func(t *testing.T) {
		t.Parallel()
		type config struct{ Old, Current, Other string }
		definition := cli.Definition[config]{
			Name:    "tool",
			Release: cli.Release.Ordered("2", "1", "2"),
			Declare: func(root *cli.CommandBuilder[config]) {
				old := root.Flags.String(&root.Config.Old).Release(cli.ReleaseLifecycle{
					DeprecatedIn: "2",
				})
				old.Long("old")
				current := root.Flags.String(&root.Config.Current).Release(cli.ReleaseLifecycle{
					IntroducedIn: "1",
				})
				current.Long("current")
				other := root.Flags.String(&root.Config.Other).Release(cli.ReleaseLifecycle{
					IntroducedIn: "1",
				})
				other.Long("other")
				old.ReplacedBy(current).ReplacedBy(other)
			},
		}
		clitest.CompileFails(t, definition).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	})
	t.Run("cycle", func(t *testing.T) {
		t.Parallel()
		type config struct{ First, Second string }
		definition := cli.Definition[config]{
			Name:    "tool",
			Release: cli.Release.Ordered("2", "1", "2"),
			Declare: func(root *cli.CommandBuilder[config]) {
				first := root.Flags.String(&root.Config.First).Release(cli.ReleaseLifecycle{
					IntroducedIn: "1",
					DeprecatedIn: "2",
				})
				first.Long("first")
				second := root.Flags.String(&root.Config.Second).Release(cli.ReleaseLifecycle{
					IntroducedIn: "1",
					DeprecatedIn: "2",
				})
				second.Long("second")
				first.ReplacedBy(second)
				second.ReplacedBy(first)
			},
		}
		clitest.CompileFails(t, definition).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	})
}

type replacementProjectionPresentationConfig struct {
	OldFlag, NewFlag string
	OldArg, NewArg   string
	OldEnv, NewEnv   string
	OldMap, NewMap   map[string]string
}

type replacementProjectionValuesConfig struct{ Values [10]string }

func TestReplacementPresentation(t *testing.T) {
	t.Parallel()
	type config = replacementProjectionPresentationConfig
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.Ordered("2", "1", "2", "3"),
		Declare: func(root *cli.CommandBuilder[config]) {
			oldFlag := root.Flags.String(&root.Config.OldFlag).Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2",
			})
			oldFlag.Long("old")
			newFlag := root.Flags.String(&root.Config.NewFlag)
			newFlag.Short('n')
			newFlag.Long("new")
			oldFlag.ReplacedBy(newFlag)

			oldForm := root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.String(&form.Config.OldArg, "old") }).
				Release(cli.ReleaseLifecycle{
					DeprecatedIn: "2",
				})
			newForm := root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.String(&form.Config.NewArg, "replacement") }).
				Release(cli.ReleaseLifecycle{
					IntroducedIn: "1",
				})
			oldForm.ReplacedBy(newForm)

			oldEnv := root.Values.Environment(root.Values.String(&root.Config.OldEnv), "OLD").
				Release(cli.ReleaseLifecycle{
					DeprecatedIn: "2",
				})
			newEnv := root.Values.Environment(root.Values.String(&root.Config.NewEnv), "NEW").
				Release(cli.ReleaseLifecycle{
					IntroducedIn: "1",
				})
			oldEnv.ReplacedBy(newEnv)

			oldMap := root.Values.Keyed(&root.Config.OldMap, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			newMap := root.Values.Keyed(&root.Config.NewMap, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			oldPrefix := root.Values.EnvironmentPrefix(oldMap, "OLD_").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2",
			})
			newPrefix := root.Values.EnvironmentPrefix(newMap, "NEW_").Release(cli.ReleaseLifecycle{
				IntroducedIn: "1",
			})
			oldPrefix.ReplacedBy(newPrefix)
		},
	}
	app := clitest.Compile(t, definition)

	clitest.Schema(app).Require(t,
		clitest.RootCommand().Flag("--old").ReplacementPresentation("-n"),
		clitest.RootCommand().ArgumentFormAt(0).ReplacementPresentation("(replacement)"),
		clitest.RootCommand().Environment("OLD").ReplacementPresentation("NEW"),
		clitest.RootCommand().Environment("OLD_").ReplacementPresentation("NEW_*"),
	)
}

func TestTargetDeprecatedDuringMigration(t *testing.T) {
	t.Parallel()
	type config = replacementProjectionValuesConfig
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.Ordered("2", "1", "2", "3", "4"),
		Declare: func(root *cli.CommandBuilder[config]) {
			flag := root.Flags.String(&root.Config.Values[0])
			a := flag.Long("a").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2",
			})
			b := flag.Long("b").Release(cli.ReleaseLifecycle{
				IntroducedIn: "1",
				DeprecatedIn: "2",
			})
			a.ReplacedBy(b)
			flag2 := root.Flags.String(&root.Config.Values[1])
			c := flag2.Long("c").Release(cli.ReleaseLifecycle{
				RemovedIn: "3",
			})
			d := flag2.Long("d").Release(cli.ReleaseLifecycle{
				IntroducedIn: "1",
				DeprecatedIn: "2",
			})
			c.ReplacedBy(d)
			flag3 := root.Flags.String(&root.Config.Values[2])
			e := flag3.Long("e").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2",
			})
			f := flag3.Long("f").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2",
			})
			e.ReplacedBy(f)
			flag4 := root.Flags.String(&root.Config.Values[3])
			g := flag4.Long("g").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2",
				RemovedIn:    "3",
			})
			h := flag4.Long("h").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "4",
			})
			g.ReplacedBy(h)
		},
	}
	app := clitest.Compile(t, definition)

	clitest.Schema(app).Require(t,
		clitest.RootCommand().Flag("--a").Spelling("--a").ReplacementTargetDeprecatedDuringMigration(true),
		clitest.RootCommand().Flag("--c").Spelling("--c").ReplacementTargetDeprecatedDuringMigration(false),
	)
}

func TestReplacementTargetDeprecationRespectsMigrationInterval(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name           string
		source, target cli.ReleaseLifecycle
		want           bool
	}{
		{"same start", cli.ReleaseLifecycle{DeprecatedIn: "2"}, cli.ReleaseLifecycle{DeprecatedIn: "2"}, true},
		{"target before removal-only start", cli.ReleaseLifecycle{RemovedIn: "3"}, cli.ReleaseLifecycle{DeprecatedIn: "2"}, false},
		{"unbounded after start", cli.ReleaseLifecycle{DeprecatedIn: "2"}, cli.ReleaseLifecycle{DeprecatedIn: "3"}, true},
		{"after removal end", cli.ReleaseLifecycle{DeprecatedIn: "2", RemovedIn: "3"}, cli.ReleaseLifecycle{DeprecatedIn: "4"}, false},
		{"strictly inside", cli.ReleaseLifecycle{DeprecatedIn: "2", RemovedIn: "4"}, cli.ReleaseLifecycle{DeprecatedIn: "3"}, true},
		{"before first deprecated release", cli.ReleaseLifecycle{DeprecatedIn: "2", RemovedIn: "4"}, cli.ReleaseLifecycle{DeprecatedIn: "1"}, false},
		{"inclusive removal boundary", cli.ReleaseLifecycle{DeprecatedIn: "2", RemovedIn: "4"}, cli.ReleaseLifecycle{DeprecatedIn: "4"}, true},
		{"after inclusive removal boundary", cli.ReleaseLifecycle{DeprecatedIn: "2", RemovedIn: "4"}, cli.ReleaseLifecycle{DeprecatedIn: "5"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			type config struct{ Name string }
			definition := cli.Definition[config]{
				Name: "tool", Release: cli.Release.Ordered("2", "1", "2", "3", "4", "5"),
				Declare: func(root *cli.CommandBuilder[config]) {
					flag := root.Flags.String(&root.Config.Name)
					old := flag.Long("old").Release(tc.source)
					newSpelling := flag.Long("new").Release(tc.target)
					old.ReplacedBy(newSpelling)
				},
			}
			app := clitest.Compile(t, definition)
			schema := app.Schema()
			reference, err := app.Reference(cli.ReferenceOptions{Visibility: cli.ReferenceVisibilityAll})
			if err != nil {
				t.Fatalf("Reference: %v", err)
			}
			var oldID, newID cli.FlagSpellingID
			for id, spelling := range schema.FlagSpellings {
				switch spelling.Spelling.Text {
				case "--old":
					oldID = id
				case "--new":
					newID = id
				}
			}
			if oldID == 0 || newID == 0 || oldID == newID {
				t.Fatalf("old/new spelling IDs = %d/%d", oldID, newID)
			}
			old := schema.FlagSpellings[oldID]
			if old.Replacement == nil || old.Replacement.Target.FlagSpelling != newID ||
				old.Replacement.Presentation != "--new" || old.Replacement.TargetDeprecatedDuringMigration != tc.want {
				t.Fatalf("Schema replacement old=%#v newID=%d want deprecated=%v", old.Replacement, newID, tc.want)
			}
			refOld, exists := reference.FlagSpellings[oldID]
			if !exists || refOld.Replacement == nil || refOld.Replacement.Target.FlagSpelling != newID ||
				refOld.Replacement.Presentation != "--new" || refOld.Replacement.TargetDeprecatedDuringMigration != tc.want {
				t.Fatalf("Reference replacement old=%#v exists=%v newID=%d want deprecated=%v", refOld.Replacement, exists, newID, tc.want)
			}
			if _, exists := reference.FlagSpellings[newID]; !exists {
				t.Fatalf("replacement destination %d absent from Reference", newID)
			}
		})
	}
}

// A profile-local flag may directly replace a flag in its own profile or a
// common flag. Replacement is authored while the profile callback owns the
// source capability; spelling-level replacement across distinct flags is illegal.
func TestProfileLocalFlagReplacementAcceptsCommonAndSameProfileTargets(t *testing.T) {
	t.Parallel()
	type config struct{ Profile, Common, Local, Sibling string }
	profileDomain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
		values.Value("first", "first")
		values.Value("second", "second")
	})
	for _, tc := range []struct {
		name   string
		target string
	}{
		{name: "local to common", target: "common"},
		{name: "local to same profile", target: "same"},
		{name: "control without replacement", target: "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{
				Name:    "tool",
				Release: cli.Release.Ordered("2", "1", "2"),
				Declare: func(root *cli.CommandBuilder[config]) {
					selector := root.Values.Value(&root.Config.Profile, profileDomain)
					root.Values.Default(selector, "first")
					root.Flags.ValueFor(selector).Occurrences(cli.Count.Optional()).Long("profile")
					common := root.Flags.String(&root.Config.Common)
					common.Long("common")
					root.Profiles.Switch(selector, func(cases *cli.GrammarProfileCases[config, string]) {
						cases.Case("first", func(first *cli.CommandBuilder[config]) {
							local := first.Flags.String(&first.Config.Local).Release(cli.ReleaseLifecycle{DeprecatedIn: "2"})
							local.Long("legacy")
							sibling := first.Flags.String(&first.Config.Sibling).Release(cli.ReleaseLifecycle{IntroducedIn: "1"})
							sibling.Long("same")
							switch tc.target {
							case "common":
								local.ReplacedBy(common)
							case "same":
								local.ReplacedBy(sibling)
							}
						})
						cases.Case("second", func(second *cli.CommandBuilder[config]) {
							second.Flags.String(&second.Config.Sibling).Long("second-only")
						})
					})
				},
			}
			app := clitest.Compile(t, definition)
			if tc.target == "none" {
				clitest.Schema(app).Require(t, clitest.RootCommand().Flag("--legacy").Exists())
				return
			}
			root := clitest.RootCommand()
			target := root.Flag("--common")
			if tc.target == "same" {
				target = root.Flag("--same")
			}
			clitest.Schema(app).Require(t, root.Flag("--legacy").ReplacedBy(target))
		})
	}
}
