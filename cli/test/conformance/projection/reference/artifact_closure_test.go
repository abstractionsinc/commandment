package conformance

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// referenceIdentityCloses reports whether one public declaration identity names
// a record present in the same detached Reference artifact.
func referenceIdentityCloses(reference cli.Reference, identity cli.DeclarationIdentity) bool {
	switch identity.Kind {
	case cli.DeclarationKindCommand:
		_, ok := reference.Commands[identity.Command]
		return ok
	case cli.DeclarationKindCommandEntry:
		_, ok := reference.CommandEntries[identity.CommandEntry]
		return ok
	case cli.DeclarationKindActionEntry:
		_, ok := reference.ActionEntries[identity.ActionEntry]
		return ok
	case cli.DeclarationKindFlag:
		_, ok := reference.Flags[identity.Flag]
		return ok
	case cli.DeclarationKindFlagSpelling:
		_, ok := reference.FlagSpellings[identity.FlagSpelling]
		return ok
	case cli.DeclarationKindArgumentForm:
		_, ok := reference.ArgumentForms[identity.ArgumentForm]
		return ok
	case cli.DeclarationKindArgumentTerm:
		_, ok := reference.ArgumentTerms[identity.ArgumentTerm]
		return ok
	case cli.DeclarationKindEnvironmentInput:
		_, ok := reference.EnvironmentInputs[identity.EnvironmentInput]
		return ok
	case cli.DeclarationKindValueDomainEntry:
		_, ok := reference.ValueDomainEntries[identity.ValueDomainEntry]
		return ok
	default:
		return identity.Kind == cli.DeclarationKindUnknown
	}
}

func assertReferenceConditionExpression(t *testing.T, label string, reference cli.Reference, expression cli.ConditionExpression) {
	t.Helper()
	if expression.Destination != 0 {
		if _, ok := reference.Values[expression.Destination]; !ok {
			t.Errorf("%s: condition destination %d missing from Reference.Values", label, expression.Destination)
		}
	}
	for index, child := range expression.Children {
		assertReferenceConditionExpression(t, label+"/child", reference, child)
		_ = index
	}
}

func assertReferenceDeclaration(t *testing.T, label string, reference cli.Reference, identity cli.DeclarationIdentity) {
	t.Helper()
	if identity.Kind == cli.DeclarationKindUnknown {
		return
	}
	if !referenceIdentityCloses(reference, identity) {
		t.Errorf("%s: declaration identity does not close in the same Reference: %#v", label, identity)
	}
}

func assertReferenceReplacement(t *testing.T, label string, reference cli.Reference, replacement *cli.DeclarationReplacement) {
	t.Helper()
	if replacement == nil {
		return
	}
	assertReferenceDeclaration(t, label+"/replacement", reference, replacement.Target)
}

// assertReferenceRelationshipClosure walks every emitted nonzero relationship
// in one dense Reference artifact. It deliberately uses only public fields and
// checks every target against the same artifact, so a dangling edge or a hidden
// alternate index cannot satisfy both sides of the check.
func assertReferenceRelationshipClosure(t *testing.T, reference cli.Reference) {
	t.Helper()
	if reference.Root == 0 {
		t.Fatal("Reference.Root is zero")
	}
	if _, ok := reference.Commands[reference.Root]; !ok {
		t.Fatalf("Reference.Root %d missing from Commands", reference.Root)
	}
	if len(reference.CommandOrder) == 0 || reference.CommandOrder[0] != reference.Root {
		t.Fatalf("CommandOrder = %v, want root %d first", reference.CommandOrder, reference.Root)
	}
	seenOrder := map[cli.CommandID]bool{}
	for _, id := range reference.CommandOrder {
		if seenOrder[id] {
			t.Errorf("CommandOrder contains duplicate command %d", id)
		}
		seenOrder[id] = true
		if _, ok := reference.Commands[id]; !ok {
			t.Errorf("CommandOrder command %d missing from Commands", id)
		}
	}

	for id, command := range reference.Commands {
		if command.ID != id {
			t.Errorf("command map key %d record ID %d", id, command.ID)
		}
		if command.Parent != 0 {
			if _, ok := reference.Commands[command.Parent]; !ok {
				t.Errorf("command %d parent %d missing", id, command.Parent)
			}
		}
		for _, child := range command.Children {
			record, ok := reference.Commands[child]
			if !ok {
				t.Errorf("command %d child %d missing", id, child)
				continue
			}
			if record.Parent != id {
				t.Errorf("command %d child %d parent = %d", id, child, record.Parent)
			}
		}
		if command.CanonicalEntry != 0 {
			entry, ok := reference.CommandEntries[command.CanonicalEntry]
			if !ok {
				t.Errorf("command %d canonical entry %d missing", id, command.CanonicalEntry)
			} else if len(entry.TargetPath) == 0 || entry.TargetPath[len(entry.TargetPath)-1] != id {
				t.Errorf("command %d canonical entry %d targets %v", id, command.CanonicalEntry, entry.TargetPath)
			}
		}
		for _, flagID := range command.Flags {
			flag, ok := reference.Flags[flagID]
			if !ok {
				t.Errorf("command %d flag %d missing", id, flagID)
				continue
			}
			if flag.Command != id {
				t.Errorf("command %d flag %d owner = %d", id, flagID, flag.Command)
			}
		}
		for _, valueID := range command.Values {
			value, ok := reference.Values[valueID]
			if !ok {
				t.Errorf("command %d value %d missing", id, valueID)
				continue
			}
			if value.Command != id {
				t.Errorf("command %d value %d owner = %d", id, valueID, value.Command)
			}
		}
		for _, factID := range command.Facts {
			if _, ok := reference.Facts[factID]; !ok {
				t.Errorf("command %d fact %d missing", id, factID)
			}
		}
		for _, formID := range command.ArgumentForms {
			form, ok := reference.ArgumentForms[formID]
			if !ok {
				t.Errorf("command %d argument form %d missing", id, formID)
				continue
			}
			if form.Command != id {
				t.Errorf("command %d argument form %d owner = %d", id, formID, form.Command)
			}
		}
		for _, entryID := range command.CommandEntries {
			entry, ok := reference.CommandEntries[entryID]
			if !ok || entry.Parent != id {
				t.Errorf("command %d entry %d missing or foreign: %#v", id, entryID, entry)
			}
		}
		for _, entryID := range command.ActionEntries {
			entry, ok := reference.ActionEntries[entryID]
			if !ok || entry.Parent != id {
				t.Errorf("command %d action entry %d missing or foreign: %#v", id, entryID, entry)
			}
		}
		for _, defaultID := range command.CommandDefaults {
			entry, ok := reference.CommandDefaults[defaultID]
			if !ok || entry.Parent != id {
				t.Errorf("command %d default %d missing or foreign: %#v", id, defaultID, entry)
			}
		}
		for _, providerID := range command.CommandProviders {
			entry, ok := reference.CommandProviders[providerID]
			if !ok || entry.Parent != id {
				t.Errorf("command %d provider %d missing or foreign: %#v", id, providerID, entry)
			}
		}
		for _, policyID := range command.SignalPolicies {
			if _, ok := reference.SignalPolicies[policyID]; !ok {
				t.Errorf("command %d signal policy %d missing", id, policyID)
			}
		}
		for index, condition := range command.Conditions {
			assertReferenceDeclaration(t, "command condition target", reference, condition.Target)
			assertReferenceConditionExpression(t, "command condition", reference, condition.Expression)
			_ = index
		}
		for _, rule := range command.Rules {
			for _, subject := range rule.Subjects {
				if _, ok := reference.Values[subject]; !ok {
					t.Errorf("command %d rule subject %d missing", id, subject)
				}
			}
			for _, dependency := range rule.Dependencies {
				if _, ok := reference.Values[dependency]; !ok {
					t.Errorf("command %d rule dependency %d missing", id, dependency)
				}
			}
			if rule.Activation != nil {
				assertReferenceConditionExpression(t, "rule activation", reference, *rule.Activation)
			}
		}
		for _, advisory := range command.Advisories {
			for _, subject := range advisory.Subjects {
				if _, ok := reference.Values[subject]; !ok {
					t.Errorf("command %d advisory subject %d missing", id, subject)
				}
			}
			for _, dependency := range advisory.Dependencies {
				if _, ok := reference.Values[dependency]; !ok {
					t.Errorf("command %d advisory dependency %d missing", id, dependency)
				}
			}
			if advisory.Activation != nil {
				assertReferenceConditionExpression(t, "advisory activation", reference, *advisory.Activation)
			}
		}
		for _, suppression := range command.NoticeSuppressions {
			assertReferenceConditionExpression(t, "notice suppression", reference, suppression.Condition)
		}
		for _, dependency := range command.Completion.Dependencies {
			if _, ok := reference.Values[dependency]; !ok {
				t.Errorf("command %d completion dependency %d missing", id, dependency)
			}
		}
	}

	for id, entry := range reference.CommandEntries {
		if entry.ID != id {
			t.Errorf("command entry map key %d record ID %d", id, entry.ID)
		}
		if _, ok := reference.Commands[entry.Parent]; !ok {
			t.Errorf("command entry %d parent %d missing", id, entry.Parent)
		}
		for _, target := range entry.TargetPath {
			if _, ok := reference.Commands[target]; !ok {
				t.Errorf("command entry %d target path command %d missing", id, target)
			}
		}
		for index, def := range entry.Defaults {
			if def.Destination != 0 {
				if _, ok := reference.Values[def.Destination]; !ok {
					t.Errorf("command entry %d default %d destination %d missing", id, index, def.Destination)
				}
			}
		}
		assertReferenceReplacement(t, "command entry", reference, entry.Replacement)
	}

	for id, entry := range reference.ActionEntries {
		if entry.ID != id {
			t.Errorf("action entry map key %d record ID %d", id, entry.ID)
		}
		if _, ok := reference.Commands[entry.Parent]; !ok {
			t.Errorf("action entry %d parent %d missing", id, entry.Parent)
		}
		assertReferenceReplacement(t, "action entry", reference, entry.Replacement)
	}

	for id, entry := range reference.CommandDefaults {
		if entry.ID != id {
			t.Errorf("command default map key %d record ID %d", id, entry.ID)
		}
		if _, ok := reference.Commands[entry.Parent]; !ok {
			t.Errorf("command default %d parent %d missing", id, entry.Parent)
		}
		if _, ok := reference.Commands[entry.Target]; !ok {
			t.Errorf("command default %d target %d missing", id, entry.Target)
		}
		if entry.Condition != nil {
			assertReferenceConditionExpression(t, "command default condition", reference, *entry.Condition)
		}
	}

	for id, provider := range reference.CommandProviders {
		if provider.ID != id {
			t.Errorf("command provider map key %d record ID %d", id, provider.ID)
		}
		if _, ok := reference.Commands[provider.Parent]; !ok {
			t.Errorf("command provider %d parent %d missing", id, provider.Parent)
		}
		for _, dependency := range provider.Dependencies {
			if _, ok := reference.Values[dependency]; !ok {
				t.Errorf("command provider %d dependency %d missing", id, dependency)
			}
		}
	}

	for id, flag := range reference.Flags {
		if flag.ID != id {
			t.Errorf("flag map key %d record ID %d", id, flag.ID)
		}
		if _, ok := reference.Commands[flag.Command]; !ok {
			t.Errorf("flag %d owner command %d missing", id, flag.Command)
		}
		if flag.Destination != 0 {
			if _, ok := reference.Values[flag.Destination]; !ok {
				t.Errorf("flag %d destination %d missing", id, flag.Destination)
			}
		}
		for _, spellingID := range flag.Spellings {
			spelling, ok := reference.FlagSpellings[spellingID]
			if !ok {
				t.Errorf("flag %d spelling %d missing", id, spellingID)
				continue
			}
			if spelling.Flag != id {
				t.Errorf("flag %d spelling %d owner = %d", id, spellingID, spelling.Flag)
			}
		}
		for _, dependency := range flag.Completion.Dependencies {
			if _, ok := reference.Values[dependency]; !ok {
				t.Errorf("flag %d completion dependency %d missing", id, dependency)
			}
		}
		assertReferenceReplacement(t, "flag", reference, flag.Replacement)
	}

	for id, spelling := range reference.FlagSpellings {
		if spelling.ID != id {
			t.Errorf("flag spelling map key %d record ID %d", id, spelling.ID)
		}
		if _, ok := reference.Flags[spelling.Flag]; !ok {
			t.Errorf("flag spelling %d flag %d missing", id, spelling.Flag)
		}
		assertReferenceReplacement(t, "flag spelling", reference, spelling.Replacement)
	}

	for id, form := range reference.ArgumentForms {
		if form.ID != id {
			t.Errorf("argument form map key %d record ID %d", id, form.ID)
		}
		if _, ok := reference.Commands[form.Command]; !ok {
			t.Errorf("argument form %d owner command %d missing", id, form.Command)
		}
		for _, termID := range form.Terms {
			term, ok := reference.ArgumentTerms[termID]
			if !ok {
				t.Errorf("argument form %d term %d missing", id, termID)
				continue
			}
			if term.Form != id {
				t.Errorf("argument form %d term %d owner = %d", id, termID, term.Form)
			}
		}
		assertReferenceReplacement(t, "argument form", reference, form.Replacement)
	}

	for id, term := range reference.ArgumentTerms {
		if term.ID != id {
			t.Errorf("argument term map key %d record ID %d", id, term.ID)
		}
		if _, ok := reference.ArgumentForms[term.Form]; !ok {
			t.Errorf("argument term %d form %d missing", id, term.Form)
		}
		if term.Destination != 0 {
			if _, ok := reference.Values[term.Destination]; !ok {
				t.Errorf("argument term %d destination %d missing", id, term.Destination)
			}
		}
		for _, dependency := range term.Completion.Dependencies {
			if _, ok := reference.Values[dependency]; !ok {
				t.Errorf("argument term %d completion dependency %d missing", id, dependency)
			}
		}
		assertReferenceReplacement(t, "argument term", reference, term.Replacement)
	}

	for id, value := range reference.Values {
		if value.ID != id {
			t.Errorf("value map key %d record ID %d", id, value.ID)
		}
		if _, ok := reference.Commands[value.Command]; !ok {
			t.Errorf("value %d owner command %d missing", id, value.Command)
		}
		for _, environmentID := range value.EnvironmentInputs {
			input, ok := reference.EnvironmentInputs[environmentID]
			if !ok {
				t.Errorf("value %d environment %d missing", id, environmentID)
				continue
			}
			if input.Destination != id {
				t.Errorf("value %d environment %d destination = %d", id, environmentID, input.Destination)
			}
		}
		for _, dependency := range value.Dependencies {
			if _, ok := reference.Values[dependency]; !ok {
				t.Errorf("value %d dependency %d missing", id, dependency)
			}
		}
	}

	for _, fact := range reference.Facts {
		for _, dependency := range fact.Dependencies {
			if _, ok := reference.Values[dependency]; !ok {
				t.Errorf("fact %d dependency %d missing", fact.ID, dependency)
			}
		}
	}

	for id, input := range reference.EnvironmentInputs {
		if input.ID != id {
			t.Errorf("environment input map key %d record ID %d", id, input.ID)
		}
		if _, ok := reference.Values[input.Destination]; !ok {
			t.Errorf("environment input %d destination %d missing", id, input.Destination)
		}
		if _, ok := reference.Commands[input.Command]; !ok {
			t.Errorf("environment input %d owner command %d missing", id, input.Command)
		}
		assertReferenceReplacement(t, "environment input", reference, input.Replacement)
	}

	for index, domain := range reference.ValueDomains {
		for _, use := range domain.Uses {
			if _, ok := reference.Values[use.Destination]; !ok {
				t.Errorf("value domain %d use destination %d missing", index, use.Destination)
			}
		}
		for _, entryID := range domain.Entries {
			entry, ok := reference.ValueDomainEntries[entryID]
			if !ok {
				t.Errorf("value domain %d entry %d missing", index, entryID)
				continue
			}
			if entry.Kind == cli.ValueDomainEntryAlias {
				canonical, ok := reference.ValueDomainEntries[entry.Canonical]
				if !ok || canonical.Kind != cli.ValueDomainEntryCanonical {
					t.Errorf("value domain %d alias %d canonical %d missing or not canonical", index, entryID, entry.Canonical)
				}
			}
		}
	}

	for id, entry := range reference.ValueDomainEntries {
		if entry.ID != id {
			t.Errorf("value domain entry map key %d record ID %d", id, entry.ID)
		}
		assertReferenceReplacement(t, "value domain entry", reference, entry.Replacement)
	}

	for id, policy := range reference.SignalPolicies {
		if policy.ID != id {
			t.Errorf("signal policy map key %d record ID %d", id, policy.ID)
		}
		if _, ok := reference.Commands[policy.Command]; !ok {
			t.Errorf("signal policy %d owner command %d missing", id, policy.Command)
		}
		for index, action := range policy.Actions {
			if action.EndpointID != 0 {
				endpoint, ok := reference.SignalEndpoints[action.EndpointID]
				if !ok || !slices.Contains(endpoint.Policies, id) {
					t.Errorf("signal policy %d action %d endpoint %d missing or does not list policy", id, index, action.EndpointID)
				}
			}
			if action.SignalValueID != 0 {
				if _, ok := reference.Values[action.SignalValueID]; !ok {
					t.Errorf("signal policy %d action %d signal value %d missing", id, index, action.SignalValueID)
				}
			}
			if action.DelayValueID != 0 {
				if _, ok := reference.Values[action.DelayValueID]; !ok {
					t.Errorf("signal policy %d action %d delay value %d missing", id, index, action.DelayValueID)
				}
			}
		}
		if policy.Activation != nil {
			assertReferenceConditionExpression(t, "signal policy activation", reference, *policy.Activation)
		}
	}

	for id, endpoint := range reference.SignalEndpoints {
		if endpoint.ID != id {
			t.Errorf("signal endpoint map key %d record ID %d", id, endpoint.ID)
		}
		if _, ok := reference.Commands[endpoint.Command]; !ok {
			t.Errorf("signal endpoint %d owner command %d missing", id, endpoint.Command)
		}
		for _, policyID := range endpoint.Policies {
			if _, ok := reference.SignalPolicies[policyID]; !ok {
				t.Errorf("signal endpoint %d policy %d missing", id, policyID)
			}
		}
	}
}

func TestReferenceClosesEveryEmittedStaticRelationship(t *testing.T) {
	t.Parallel()
	type config struct {
		Name   string
		Secret string
		Items  []string
		Mode   string
		Events <-chan cli.SignalEvent
	}
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.Ordered("2", "1", "2", "3"),
		Declare: func(root *cli.CommandBuilder[config]) {
			name := root.Values.String(&root.Config.Name)
			root.Values.Default(name, "guest")
			secret := root.Values.String(&root.Config.Secret).Sensitive()
			root.Flags.ValueFor(secret).Description("secret").Long("secret").Hidden().Sensitive()
			items := root.Values.Sequence(&root.Config.Items, cli.Value.String())
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Sequence(items, "item", cli.Count.ZeroOrMore()).Description("items")
			})
			mode := root.Values.String(&root.Config.Mode)
			root.Flags.ValueFor(mode).Long("mode")
			root.Values.Environment(mode, "TOOL_MODE")
			root.AvailableWhen(root.When.Resolved(name))
			root.Rule.Require(name)
			root.Advisory.Always(cli.Advisory{
				Code:     "a",
				Severity: cli.NoticeSeverityInformation,
				Message:  "m",
			}).Subject(name)
			events := root.Signals.Endpoint(&root.Config.Events)
			root.Signals.Policy(root.Signals.Match.Interrupt().Each(), root.Signals.Action.Emit(events))
			root.Subcommands.Command(cli.Command[struct{}]{
				Name:    "child",
				Aliases: cli.Aliases("kid"),
				Description: cli.Description{
					Short: "child",
				},
			})
			old := root.Subcommands.Command(cli.Command[struct{}]{
				Name:   "hidden-old",
				Hidden: true,
				Release: cli.ReleaseLifecycle{
					DeprecatedIn: "2",
					RemovedIn:    "3",
				},
			})
			newer := root.Subcommands.Command(cli.Command[struct{}]{
				Name:    "new",
				Release: cli.ReleaseLifecycle{IntroducedIn: "1"},
			})
			old.ReplacedBy(newer)
		},
	}
	app := clitest.Compile(t, definition)
	for _, options := range []cli.ReferenceOptions{
		{Visibility: cli.ReferenceVisibilityPublic, Order: cli.ReferenceOrderDeclaration},
		{Visibility: cli.ReferenceVisibilityAll, Order: cli.ReferenceOrderName, Release: "1"},
		{Visibility: cli.ReferenceVisibilityAll, Order: cli.ReferenceOrderDeclaration, Release: "3"},
	} {
		reference, err := app.Reference(options)
		if err != nil {
			t.Fatalf("Reference(%#v) error = %v", options, err)
		}
		assertReferenceRelationshipClosure(t, reference)
	}
}

func TestStaticSemanticIDsRemainStableAcrossSchemaReferenceAndInspection(t *testing.T) {
	t.Parallel()
	type config struct {
		Name   string
		Events <-chan cli.SignalEvent
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			name := root.Values.String(&root.Config.Name)
			root.Values.Default(name, "guest")
			flag := root.Flags.ValueFor(name)
			flag.Long("name")
			flag.Short('n')
			root.Rule.Require(name)
			source := root.Signals.Source(cli.SignalSource[string]{
				Signals: []cli.SignalDescriptor[string]{{Signal: "reload", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
				Open: func(context.Context) (cli.SignalStream[string], error) {
					return cli.SignalStream[string]{Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
						<-ctx.Done()
						return cli.SignalNotification[string]{}, ctx.Err()
					}}, nil
				},
			})
			events := root.Signals.Endpoint(&root.Config.Events)
			root.Signals.Policy(root.Signals.Match.On(source.Signal("reload")).Each(), root.Signals.Action.Emit(events))
			root.Subcommands.Command(cli.Command[struct{}]{Name: "child"})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[struct{}]{Name: "dynamic"})
				return nil
			})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	reference, err := app.Reference(cli.ReferenceOptions{Visibility: cli.ReferenceVisibilityAll})
	if err != nil {
		t.Fatalf("Reference() error = %v", err)
	}
	staticInspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--name", "x"}})
	if err != nil || staticInspection.Status != cli.InspectionStatusReady {
		t.Fatalf("static Inspect() status=%v error=%v", staticInspection.Status, err)
	}
	dynamicInspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--name", "x", "dynamic"}})
	if err != nil || dynamicInspection.Status != cli.InspectionStatusReady {
		t.Fatalf("dynamic Inspect() status=%v error=%v", dynamicInspection.Status, err)
	}

	if schema.Root == 0 || reference.Root != schema.Root ||
		staticInspection.Selection.Command.Root != schema.Root ||
		dynamicInspection.Selection.Command.Root != schema.Root {
		t.Fatalf("root identity: schema=%d reference=%d static=%d dynamic=%d", schema.Root, reference.Root,
			staticInspection.Selection.Command.Root, dynamicInspection.Selection.Command.Root)
	}
	staticRoot := schema.Commands[schema.Root]
	var childID cli.CommandID
	for _, id := range staticRoot.Children {
		if schema.Commands[id].Name == "child" {
			childID = id
		}
	}
	if childID == 0 {
		t.Fatal("static child command identity missing")
	}
	if _, ok := reference.Commands[childID]; !ok {
		t.Errorf("static child %d missing from Reference under the same identity", childID)
	}
	if command, ok := staticInspection.Commands[childID]; !ok || command.Name != "child" {
		t.Errorf("static child %d missing or changed in Inspection: %#v, present=%t", childID, command, ok)
	}

	var valueID cli.ValueID
	if len(staticRoot.Values) != 1 {
		t.Fatalf("static root value identities = %v", staticRoot.Values)
	}
	valueID = staticRoot.Values[0]
	if valueID == 0 {
		t.Fatal("static value identity is zero")
	}
	if _, ok := reference.Values[valueID]; !ok {
		t.Errorf("static value %d missing from Reference", valueID)
	}
	if _, ok := staticInspection.Values[valueID]; !ok {
		t.Errorf("static value %d missing from Inspection", valueID)
	}

	var flagID cli.FlagID
	var spellingID cli.FlagSpellingID
	for id, spelling := range schema.FlagSpellings {
		if spelling.Spelling.Text != "--name" {
			continue
		}
		spellingID = id
		flagID = spelling.Flag
	}
	if flagID == 0 || spellingID == 0 {
		t.Fatalf("static flag identity missing: flag=%d spelling=%d", flagID, spellingID)
	}
	if _, ok := reference.Flags[flagID]; !ok {
		t.Errorf("static flag %d missing from Reference", flagID)
	}
	if _, ok := reference.FlagSpellings[spellingID]; !ok {
		t.Errorf("static flag spelling %d missing from Reference", spellingID)
	}
	if _, ok := staticInspection.Flags[flagID]; !ok {
		t.Errorf("static flag %d missing from Inspection", flagID)
	}
	if _, ok := staticInspection.FlagSpellings[spellingID]; !ok {
		t.Errorf("static flag spelling %d missing from Inspection", spellingID)
	}

	if len(staticRoot.SignalPolicies) != 1 {
		t.Fatalf("static signal policy identities = %v", staticRoot.SignalPolicies)
	}
	policyID := staticRoot.SignalPolicies[0]
	policy, ok := schema.SignalPolicies[policyID]
	if !ok || len(policy.Actions) != 1 {
		t.Fatalf("static signal policy = %#v", policy)
	}
	endpointID := policy.Actions[0].EndpointID
	if endpointID == 0 {
		t.Fatal("static signal endpoint identity is zero")
	}
	if _, ok := reference.SignalPolicies[policyID]; !ok {
		t.Errorf("static signal policy %d missing from Reference", policyID)
	}
	if _, ok := reference.SignalEndpoints[endpointID]; !ok {
		t.Errorf("static signal endpoint %d missing from Reference", endpointID)
	}
	if _, ok := staticInspection.SignalPolicies[policyID]; !ok {
		t.Errorf("static signal policy %d missing from Inspection", policyID)
	}
	if _, ok := staticInspection.SignalEndpoints[endpointID]; !ok {
		t.Errorf("static signal endpoint %d missing from Inspection", endpointID)
	}

	// Provider output is operation-local. Its nonzero identity must not appear
	// as a static record in Schema/Reference, and it must not replace the static
	// child's canonical entry identity.
	var dynamicCommand, dynamicEntry cli.CommandID
	var dynamicEntryID cli.CommandEntryID
	for id, command := range dynamicInspection.Commands {
		if command.Name == "dynamic" {
			dynamicCommand = id
		}
	}
	for id, entry := range dynamicInspection.CommandEntries {
		if entry.Origin == cli.DeclarationOriginProvider && entry.Name == "dynamic" {
			dynamicEntryID = id
			if len(entry.TargetPath) != 0 {
				dynamicEntry = entry.TargetPath[len(entry.TargetPath)-1]
			}
		}
	}
	if dynamicCommand == 0 || dynamicEntry == 0 || dynamicEntryID == 0 {
		t.Fatalf("dynamic provider identities: command=%d entry-target=%d entry=%d", dynamicCommand, dynamicEntry, dynamicEntryID)
	}
	if dynamicCommand != dynamicEntry {
		t.Fatalf("dynamic command %d and entry target %d disagree", dynamicCommand, dynamicEntry)
	}
	if _, ok := schema.Commands[dynamicCommand]; ok {
		t.Errorf("dynamic command identity %d appears in static Schema", dynamicCommand)
	}
	if _, ok := reference.Commands[dynamicCommand]; ok {
		t.Errorf("dynamic command identity %d appears in static Reference", dynamicCommand)
	}
	if _, ok := schema.CommandEntries[dynamicEntryID]; ok {
		t.Errorf("dynamic command entry identity %d appears in static Schema", dynamicEntryID)
	}
	if _, ok := reference.CommandEntries[dynamicEntryID]; ok {
		t.Errorf("dynamic command entry identity %d appears in static Reference", dynamicEntryID)
	}
	if child, ok := schema.Commands[childID]; ok && child.CanonicalEntry == dynamicEntryID {
		t.Errorf("dynamic entry identity %d substituted for the static child canonical entry", dynamicEntryID)
	}
	if _, ok := dynamicInspection.Commands[childID]; !ok {
		t.Errorf("static child identity %d disappeared from an inspection containing dynamic output", childID)
	}
}

func TestPublicFrontendsPreserveExpectedDynamicDemandFrontier(t *testing.T) {
	t.Parallel()
	type config struct{ Mode, Name string }
	var providerCalls, domainCalls, valueCalls, ruleCalls, signalOpens, middlewareCalls, handlerCalls int
	definition := cli.Definition[config]{
		Name:            "tool",
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Middleware: []cli.Middleware[config]{func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
			middlewareCalls++
			return next(ctx)
		}},
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
				domainCalls++
				builder.Value("prod", "production")
				return nil
			})
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Flags.ValueFor(mode).Long("mode")
			name := root.Values.String(&root.Config.Name)
			root.Values.ComputedDefault(name, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
				valueCalls++
				return "computed", nil
			}))
			root.Rule.Require(name)
			root.Rule.Check("demand", func(context.Context, *config, cli.Dependencies) (bool, error) {
				ruleCalls++
				return true, nil
			}).Subject(name)
			source := root.Signals.Source(cli.SignalSource[string]{
				Signals: []cli.SignalDescriptor[string]{{Signal: "reload", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
				Open: func(context.Context) (cli.SignalStream[string], error) {
					signalOpens++
					return cli.SignalStream[string]{Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
						<-ctx.Done()
						return cli.SignalNotification[string]{}, ctx.Err()
					}}, nil
				},
			})
			root.Signals.Policy(root.Signals.Match.On(source.Signal("reload")).Each(), root.Signals.Action.Ignore())
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				providerCalls++
				batch.Command(cli.Command[struct{}]{Name: "remote"})
				return nil
			})
			root.Subcommands.Command(cli.Command[struct{}]{Name: "child"})
		},
		Run: func(context.Context, *config) error {
			handlerCalls++
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	reset := func() {
		providerCalls, domainCalls, valueCalls, ruleCalls, signalOpens, middlewareCalls, handlerCalls = 0, 0, 0, 0, 0, 0, 0
	}
	assertCounts := func(t *testing.T, label string, provider, domain, value, rule, signal, middleware, handler int) {
		t.Helper()
		got := [7]int{providerCalls, domainCalls, valueCalls, ruleCalls, signalOpens, middlewareCalls, handlerCalls}
		want := [7]int{provider, domain, value, rule, signal, middleware, handler}
		if got != want {
			t.Fatalf("%s demand counts provider/domain/value/rule/signal/execution = %v, want %v", label, got, want)
		}
	}

	reset()
	_ = app.Schema()
	assertCounts(t, "Schema", 0, 0, 0, 0, 0, 0, 0)

	reset()
	if _, err := app.Reference(cli.ReferenceOptions{Visibility: cli.ReferenceVisibilityAll}); err != nil {
		t.Fatalf("Reference() error = %v", err)
	}
	assertCounts(t, "Reference", 0, 0, 0, 0, 0, 0, 0)

	reset()
	var help strings.Builder
	runRequest := cli.RunRequest{Args: []string{"--help"}, Stdout: &help}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("Run(--help) error = %v", err)
	}
	if help.Len() == 0 {
		t.Fatal("Run(--help) produced no help presentation")
	}
	assertCounts(t, "Help", 1, 0, 0, 0, 0, 0, 0)

	reset()
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--mode", "prod"}})
	if err != nil || inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("Inspect(value demand) status=%v error=%v", inspection.Status, err)
	}
	assertCounts(t, "Inspect value demand", 1, 1, 1, 1, 0, 0, 0)

	reset()
	inspection, err = app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"remote"}})
	if err != nil || inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("Inspect(provider demand) status=%v error=%v", inspection.Status, err)
	}
	assertCounts(t, "Inspect provider demand", 1, 0, 0, 0, 0, 0, 0)

	reset()
	request := cli.CompletionRequest{Args: []string{"--mode", ""}, Cursor: cli.CompletionCursor{Argument: 1}}
	completion, err := app.Complete(t.Context(), request)
	if err != nil {
		t.Fatalf("Complete(value demand) error = %v", err)
	}
	if len(completion.Items) == 0 {
		t.Fatal("Complete(value demand) produced no candidate")
	}
	assertCounts(t, "Complete value demand", 1, 1, 0, 0, 0, 0, 0)

	reset()
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--mode", "prod"}}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	assertCounts(t, "Run", 1, 1, 1, 1, 1, 1, 1)
}
