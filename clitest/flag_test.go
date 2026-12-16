package clitest_test

import (
	"context"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDeclarationFlagsSpellingsAndDomains(t *testing.T) {
	t.Parallel()
	app := declarationApplication(t)
	schemaResult := clitest.Schema(app)
	schema := schemaResult.Schema()
	rootID := schema.Root
	profileID := declarationFlagID(t, schema, rootID, "--profile")
	profileSpellingID := declarationSpellingID(t, schema, profileID, "--profile")
	if schema.Commands[rootID].Flags[0] != profileID || len(schema.Commands[rootID].Flags) != 5 {
		t.Fatalf("compiled flag oracle = %v, want profile first among five flags", schema.Commands[rootID].Flags)
	}
	root := clitest.RootCommand()
	profile := root.Flag("--profile")
	profileLong := profile.Spelling("--profile")
	profileShort := profile.Spelling("-p")
	mode := root.Flag("--mode")
	modeDomain := mode.Value().Domain(cli.ValueDomainUseDestination)
	token := root.Flag("--token")
	oldFlag := root.Flag("--old")
	newFlag := root.Flag("--new")
	schemaExpectations := []clitest.SchemaExpectation{
		root.FlagsExactly(profile, mode, token, oldFlag, newFlag),
		root.FlagAt(0).Description("profile selector"),
		root.FlagAt(99).DoesNotExist(),
		clitest.FlagByID(profileID).Exists(),
		clitest.FlagByID(profileID).Required(),
		profile.Required(),
		profile.Placement(cli.FlagPlacementSubtree),
		profile.Description("profile selector"),
		profile.ValueName("profile"),
		profile.Occurrences(cli.Count.Exactly(1)),
		profile.SpellingsExactly(profileLong, profileShort),
		clitest.FlagSpellingByID(profileSpellingID).Kind(cli.FlagSpellingLong),
		profileLong.Kind(cli.FlagSpellingLong),
		profileLong.Origin(cli.DeclarationOriginApplication),
		profileLong.Lifecycle(cli.LifecycleStateCurrent),
		profileLong.NotReplaced(),
		profileShort.Kind(cli.FlagSpellingShort),
		profileShort.Lifecycle(cli.LifecycleStateCurrent),
		profileShort.NotReplaced(),
		token.Hidden(),
		token.Spelling("--token").Sensitive(),
		token.Spelling("--token").NotReplaced(),
		oldFlag.Lifecycle(cli.LifecycleStateDeprecated),
		oldFlag.ReleaseLifecycle(cli.ReleaseLifecycle{
			DeprecatedIn: "1.5.0",
		}),
		oldFlag.ReplacedBy(newFlag),
		oldFlag.ReplacementPresentation("--new"),
		newFlag.Lifecycle(cli.LifecycleStateCurrent),
		newFlag.ReleaseLifecycle(cli.ReleaseLifecycle{
			IntroducedIn: "1.5.0",
		}),
		newFlag.NotReplaced(),
		mode.Value().Type(cli.ValueType{
			Kind: cli.ValueKindCustom,
		}),
		modeDomain.EntriesExactly(modeDomain.Entry("safe"), modeDomain.Entry("fast")),
		modeDomain.Entry("safe").Origin(cli.DeclarationOriginApplication),
	}
	schemaResult.Require(t, schemaExpectations...)
	options := cli.ReferenceOptions{
		Visibility: cli.ReferenceVisibilityAll,
	}
	reference := clitest.Reference(app, options)
	referenceExpectations := []clitest.ReferenceExpectation{
		profile.Required(),
		profile.Placement(cli.FlagPlacementSubtree),
		oldFlag.Lifecycle(cli.LifecycleStateDeprecated),
		oldFlag.ReplacedBy(newFlag),
		token.Hidden(),
	}
	reference.Require(t, referenceExpectations...)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--profile", "prod"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	inspectionExpectations := []clitest.InspectionExpectation{
		profile.Present(),
		profile.Visible(),
		profileLong.Present(),
		profileLong.Visible(),
		profileShort.Absent(),
		token.Absent(),
		token.Hidden(),
		mode.Absent(),
		oldFlag.Absent(),
		newFlag.Absent(),
	}
	inspection.Require(t, inspectionExpectations...)
}

func TestProfileFlagIdentity(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile, First string
		Second         bool
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
				values.Value("one", "one")
				values.Value("two", "two")
			})
			profile := root.Values.Value(&root.Config.Profile, domain)
			root.Values.Default(profile, "one")
			root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
			root.VisibleWhen(root.When.Equal(profile, "one"))
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("one", func(active *cli.CommandBuilder[config]) {
					active.Flags.String(&active.Config.First).Long("same")
				})
				cases.Case("two", func(active *cli.CommandBuilder[config]) {
					active.Flags.Bool(&active.Config.Second).Long("same")
				})
			})
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	root := clitest.RootCommand()
	first := clitest.ResolveDeclaration(t, schema, root.FlagAt(1))
	second := clitest.ResolveDeclaration(t, schema, root.FlagAt(2))
	again := clitest.ResolveDeclaration(t, schema, root.FlagAt(1))
	byName := root.Flag("--same")
	text := cli.ValueType{
		Kind: cli.ValueKindString,
	}
	boolean := cli.ValueType{
		Kind: cli.ValueKindBool,
	}
	condition := root.ConditionAt(0).Expression()
	expectations := []clitest.SchemaExpectation{
		first.Value().Type(text),
		second.Value().Type(boolean),
		again.Value().Type(text),
		condition.Destination(root.Flag("--profile").Value()),
	}
	schema.Require(t, expectations...)
	referenceExpectations := []clitest.ReferenceExpectation{
		first.Value().Type(text),
		second.Value().Type(boolean),
		condition.Destination(root.Flag("--profile").Value()),
	}
	reference.Require(t, referenceExpectations...)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--profile", "one", "--same", "first"},
	}
	one := clitest.Inspect(ctx, app, request)
	twoRequest := cli.InspectionRequest{
		Args: []string{"--profile", "two", "--same"},
	}
	two := clitest.Inspect(ctx, app, twoRequest)
	catalog := schema.Schema()
	flags := catalog.Commands[catalog.Root].Flags
	if len(flags) != 3 || flags[1] == flags[2] {
		t.Fatal("invalid distinct profile flag identities")
	}
	assertEffectiveFlagValue(t, one, catalog.Root, "--same", flags[1])
	assertEffectiveFlagValue(t, two, catalog.Root, "--same", flags[2])
	one.Require(t, byName.Value().Observed(), byName.Value().StateIfObserved(cli.ResolutionStateResolved), byName.Value().Text("first"))
	two.Require(t, byName.Value().Observed(), byName.Value().StateIfObserved(cli.ResolutionStateResolved), byName.Value().Text("true"))
	inspectionExpectations := []clitest.InspectionExpectation{
		first.Value().Type(text),
		second.DoesNotExist(),
		byName.Value().Type(text),
		condition.Destination(root.Flag("--profile").Value()),
	}
	one.Require(t, inspectionExpectations...)
	valueExpectations := []clitest.InspectionExpectation{
		first.DoesNotExist(),
		second.Value().Type(boolean),
		again.DoesNotExist(),
		byName.Value().Type(boolean),
		root.FlagAt(1).Value().Type(boolean),
		condition.Destination(root.Flag("--profile").Value()),
	}
	two.Require(t, valueExpectations...)
}

func TestLifecycleFlagIdentity(t *testing.T) {
	t.Parallel()
	type config struct {
		First  string
		Second bool
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.SemVer("1.0.0"),
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			first := root.Flags.String(&root.Config.First)
			first.Long("same").Release(cli.ReleaseLifecycle{
				RemovedIn: "2.0.0",
			})
			root.Flags.Bool(&root.Config.Second).Long("same").Release(cli.ReleaseLifecycle{
				IntroducedIn: "2.0.0",
			})
			root.VisibleWhen(root.When.Equal(first, ""))
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--same", "first"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	catalog := schema.Schema()
	flags := catalog.Commands[catalog.Root].Flags
	if len(flags) != 2 || flags[0] == flags[1] {
		t.Fatal("invalid distinct lifecycle flag identities")
	}
	assertEffectiveFlagValue(t, inspection, catalog.Root, "--same", flags[0])
	root := clitest.RootCommand()
	first := root.FlagAt(0)
	second := root.FlagAt(1)
	name := root.Flag("--same")
	condition := root.ConditionAt(0).Expression()
	text := cli.ValueType{
		Kind: cli.ValueKindString,
	}
	boolean := cli.ValueType{
		Kind: cli.ValueKindBool,
	}
	schema.Require(t, first.Value().Type(text), second.Value().Type(boolean), condition.Destination(first.Value()))
	reference.Require(t, name.Value().Type(text), second.Value().Type(boolean), condition.Destination(name.Value()))
	inspectionExpectations := []clitest.InspectionExpectation{
		name.Value().Type(text),
		second.Value().Type(boolean),
		condition.Destination(name.Value()),
		name.Value().Observed(),
		name.Value().StateIfObserved(cli.ResolutionStateResolved),
		name.Value().Text("first"),
	}
	inspection.Require(t, inspectionExpectations...)
}

// Check command membership rather than the global support-record map. The
// latter can retain a declaration that is not in the effective namespace.
func assertEffectiveFlagValue(t *testing.T, proof clitest.InspectionResult, command cli.CommandID, spelling string, want cli.FlagID) {
	t.Helper()
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid effective flag premise: error (check 1): err is non-nil, want nil")
	}
	if inspection.Truncated {
		t.Fatal("invalid effective flag premise: error (check 2): inspection.Truncated = true, want false")
	}

	var matching []cli.FlagID
	for _, id := range inspection.Commands[command].Flags {
		flag, present := inspection.Flags[id]
		if !present {
			t.Fatalf("missing flag detail for %v", id)
		}
		for _, spellingID := range flag.Spellings {
			item, present := inspection.FlagSpellings[spellingID]
			if !present {
				t.Fatalf("missing spelling detail for %v", spellingID)
			}
			if item.Spelling.Text == spelling {
				matching = append(matching, id)
				break
			}
		}
	}
	if len(matching) != 1 || matching[0] != want {
		t.Fatalf("effective flag matches %v, want %v", matching, want)
	}
	destination := inspection.Flags[want].Destination
	value, present := inspection.Values[destination]
	if !present || value.State != cli.ResolutionStateResolved {
		t.Fatalf("invalid resolved destination premise: present=%t value=%+v", present, value)
	}
}

// A relative expected locator must not be converted to the first matching
// identity by any of the relation-specific consumers. Profile partitions are
// a legal way to acquire static ambiguity and an effective unique counterpart.
func TestSignalAndShortcutValueRelationsAcrossCarriers(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile, First, Second, Shortcut string
		Signal                           cli.Signal
		Delay                            time.Duration
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			profile := root.Values.Value(&root.Config.Profile, cli.Value.Domain(cli.Value.Assign[string](), func(domain *cli.ValueDomainBuilder[string]) { domain.Value("one", "one"); domain.Value("two", "two") }))
			root.Values.Default(profile, "one")
			root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("one", func(active *cli.CommandBuilder[config]) { active.Flags.String(&active.Config.First).Long("same") })
				cases.Case("two", func(active *cli.CommandBuilder[config]) { active.Flags.String(&active.Config.Second).Long("same") })
			})
			signal := root.Values.Destination(&root.Config.Signal, cli.Value.Assign[cli.Signal]()).Sensitive()
			delay := root.Values.Destination(&root.Config.Delay, cli.Value.Assign[time.Duration]()).Sensitive()
			source := signalPolicyBreadthSource()
			registered := root.Signals.Source(source)
			deliver := func(context.Context, *config, cli.SignalDelivery) error { return nil }
			peer := cli.SignalTarget[config]{
				Name:    "peer",
				Deliver: deliver,
			}
			root.Signals.Policy(root.Signals.Match.On(registered.Signal("interrupt")).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.SendFrom(peer, signal).AfterFrom(delay).Abort(7))
			run := func(context.Context, *config) error { return nil }
			command := cli.Command[config]{
				Name: "child",
				Run:  run,
				Declare: func(child *cli.CommandBuilder[config]) {
					value := child.Values.String(&child.Config.Shortcut)
					child.Flags.ValueFor(value).Long("shortcut-value")
					child.Shortcut(cli.CommandShortcut{
						Name: "quick",
					}).Default(value, "fast")
				},
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	raw := schema.Schema()
	root := raw.Commands[raw.Root]
	if len(root.SignalPolicies) != 1 {
		t.Fatal("invalid policy premise")
	}
	policy := raw.SignalPolicies[root.SignalPolicies[0]]
	if len(policy.Actions) != 2 {
		t.Fatalf("invalid signal relationship premise (check 1): len(policy.Actions) = %d, want %d", len(policy.Actions), 2)
	}
	if policy.Actions[0].SignalValueID == 0 {
		t.Fatal("invalid signal relationship premise (check 2): policy.Actions[0].SignalValueID == 0 = true, want false")
	}
	if policy.Actions[1].DelayValueID == 0 {
		t.Fatal("invalid signal relationship premise (check 3): policy.Actions[1].DelayValueID == 0 = true, want false")
	}

	var shortcut cli.CommandEntrySchema
	for _, entry := range raw.CommandEntries {
		if entry.Name == "quick" {
			shortcut = entry
			break
		}
	}
	if shortcut.ID == 0 {
		t.Fatal("invalid shortcut premise (check 1): shortcut.ID == 0 = true, want false")
	}
	if len(shortcut.Defaults) != 1 {
		t.Fatalf("invalid shortcut premise (check 2): len(shortcut.Defaults) = %d, want %d", len(shortcut.Defaults), 1)
	}
	if shortcut.Defaults[0].Destination == 0 {
		t.Fatal("invalid shortcut premise (check 3): shortcut.Defaults[0].Destination == 0 = true, want false")
	}

	signal := clitest.SignalPolicyByID(policy.ID).ActionAt(0)
	delay := clitest.SignalPolicyByID(policy.ID).ActionAt(1)
	def := clitest.CommandEntryByID(shortcut.ID).ShortcutDefaultAt(0)
	correct := []clitest.DeclarationExpectation{signal.SignalValue(clitest.ValueByID(policy.Actions[0].SignalValueID)), delay.DelayValue(clitest.ValueByID(policy.Actions[1].DelayValueID)), def.Destination(clitest.ValueByID(shortcut.Defaults[0].Destination))}
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args:                   []string{"--profile", "one", "quick"},
		SignalHostCapabilities: cli.SignalHostCapabilityAbort,
	}
	inspection := clitest.Inspect(ctx, app, request)
	i, err := inspection.Inspection()
	if err != nil {
		t.Fatal("invalid effective relation premise (check 1): err is non-nil, want nil")
	}
	if i.Truncated {
		t.Fatal("invalid effective relation premise (check 2): i.Truncated = true, want false")
	}

	for _, check := range correct {
		schema.Require(t, check)
		reference.Require(t, check)
		inspection.Require(t, check)
	}
}
