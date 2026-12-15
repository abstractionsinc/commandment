package conformance

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// taggedIdentityArms returns the public identity arm names in declaration order
// together with the value observed for each arm.
func taggedIdentityArms(identity cli.DeclarationIdentity) []struct {
	name  string
	value uint32
} {
	return []struct {
		name  string
		value uint32
	}{
		{"Command", uint32(identity.Command)},
		{"CommandEntry", uint32(identity.CommandEntry)},
		{"ActionEntry", uint32(identity.ActionEntry)},
		{"Flag", uint32(identity.Flag)},
		{"FlagSpelling", uint32(identity.FlagSpelling)},
		{"ArgumentForm", uint32(identity.ArgumentForm)},
		{"ArgumentTerm", uint32(identity.ArgumentTerm)},
		{"EnvironmentInput", uint32(identity.EnvironmentInput)},
		{"ValueDomainEntry", uint32(identity.ValueDomainEntry)},
	}
}

func assertTaggedDeclarationIdentity(t *testing.T, label string, identity cli.DeclarationIdentity) {
	t.Helper()
	arms := taggedIdentityArms(identity)
	var nonzero []string
	for _, arm := range arms {
		if arm.value != 0 {
			nonzero = append(nonzero, arm.name)
		}
	}
	if identity.Kind == cli.DeclarationKindUnknown {
		if len(nonzero) != 0 {
			t.Errorf("%s: unknown identity carries nonzero arms %v: %#v", label, nonzero, identity)
		}
		return
	}
	if len(nonzero) != 1 {
		t.Fatalf("%s: kind %v carries nonzero arms %v, want exactly one: %#v", label, identity.Kind, nonzero, identity)
	}
	want := map[cli.DeclarationKind]string{
		cli.DeclarationKindCommand:          "Command",
		cli.DeclarationKindCommandEntry:     "CommandEntry",
		cli.DeclarationKindActionEntry:      "ActionEntry",
		cli.DeclarationKindFlag:             "Flag",
		cli.DeclarationKindFlagSpelling:     "FlagSpelling",
		cli.DeclarationKindArgumentForm:     "ArgumentForm",
		cli.DeclarationKindArgumentTerm:     "ArgumentTerm",
		cli.DeclarationKindEnvironmentInput: "EnvironmentInput",
		cli.DeclarationKindValueDomainEntry: "ValueDomainEntry",
	}[identity.Kind]
	if want == "" {
		t.Fatalf("%s: identity kind %v has no known arm: %#v", label, identity.Kind, identity)
	}
	if nonzero[0] != want {
		t.Fatalf("%s: kind %v populated arm %s, want %s: %#v", label, identity.Kind, nonzero[0], want, identity)
	}
}

func TestDeclarationIdentityTagsExactlyOneSubjectMatchingKind(t *testing.T) {
	t.Parallel()
	type config struct {
		Name string
		Mode string
	}
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.Ordered("2", "1", "2"),
		Declare: func(root *cli.CommandBuilder[config]) {
			name := root.Values.String(&root.Config.Name)
			mode := root.Values.String(&root.Config.Mode)
			flag := root.Flags.ValueFor(name)
			flag.Long("name")
			flag.AvailableWhen(root.When.Matches(mode, "^[a-z]+$"))
			form := root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("literal")
			})
			form.AvailableWhen(root.When.Resolved(name))
		},
	}
	app, compileErr := cli.Compile(definition)
	if compileErr != nil {
		t.Fatalf("Compile() error = %v", compileErr)
	}
	schema := app.Schema()
	observed := map[cli.DeclarationKind]bool{}
	record := func(label string, identity cli.DeclarationIdentity) {
		assertTaggedDeclarationIdentity(t, label, identity)
		if identity.Kind != cli.DeclarationKindUnknown {
			observed[identity.Kind] = true
		}
	}
	appDefinition := cli.Definition[struct{ Name string }]{
		Name: "condition-command",
		Declare: func(root *cli.CommandBuilder[struct{ Name string }]) {
			name := root.Values.String(&root.Config.Name)
			root.AvailableWhen(root.When.Resolved(name))
		},
	}
	commandConditionApp, conditionErr := cli.Compile(appDefinition)
	if conditionErr != nil {
		t.Fatalf("command-condition Compile() error = %v", conditionErr)
	}
	conditionSchema := commandConditionApp.Schema()
	for index, condition := range conditionSchema.Commands[conditionSchema.Root].Conditions {
		record(fmt.Sprintf("command-condition app condition %d", index), condition.Target)
	}
	for commandID, command := range schema.Commands {
		for index, condition := range command.Conditions {
			record(fmt.Sprintf("schema command %d condition %d", commandID, index), condition.Target)
		}
	}
	for id, entry := range schema.CommandEntries {
		if entry.Replacement == nil {
			continue
		}
		record(fmt.Sprintf("schema command entry %d replacement", id), entry.Replacement.Target)
		if _, ok := schema.CommandEntries[entry.Replacement.Target.CommandEntry]; !ok {
			t.Errorf("command-entry replacement target %d missing from schema", entry.Replacement.Target.CommandEntry)
		}
	}
	for id, spelling := range schema.FlagSpellings {
		if spelling.Replacement == nil {
			continue
		}
		record(fmt.Sprintf("schema flag spelling %d replacement", id), spelling.Replacement.Target)
		if _, ok := schema.FlagSpellings[spelling.Replacement.Target.FlagSpelling]; !ok {
			t.Errorf("flag-spelling replacement target %d missing from schema", spelling.Replacement.Target.FlagSpelling)
		}
	}
	for id, term := range schema.ArgumentTerms {
		if term.Replacement == nil {
			continue
		}
		record(fmt.Sprintf("schema argument term %d replacement", id), term.Replacement.Target)
		if _, ok := schema.ArgumentTerms[term.Replacement.Target.ArgumentTerm]; !ok {
			t.Errorf("argument-term replacement target %d missing from schema", term.Replacement.Target.ArgumentTerm)
		}
	}

	// Completion projects independently tagged declaration identities for
	// action entries, command entries, and flag spellings.
	completion, err := app.Complete(t.Context(), cli.CompletionRequest{Args: []string{"--mode", "x", "--"}})
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	for index, item := range completion.Items {
		record(fmt.Sprintf("completion item %d", index), item.Declaration)
		switch item.Declaration.Kind {
		case cli.DeclarationKindCommandEntry:
			if _, ok := schema.CommandEntries[item.Declaration.CommandEntry]; !ok {
				t.Errorf("completion command-entry identity %d missing from schema", item.Declaration.CommandEntry)
			}
		case cli.DeclarationKindActionEntry:
			if _, ok := schema.ActionEntries[item.Declaration.ActionEntry]; !ok {
				t.Errorf("completion action-entry identity %d missing from schema", item.Declaration.ActionEntry)
			}
		case cli.DeclarationKindFlagSpelling:
			if _, ok := schema.FlagSpellings[item.Declaration.FlagSpelling]; !ok {
				t.Errorf("completion flag-spelling identity %d missing from schema", item.Declaration.FlagSpelling)
			}
		default:
			t.Fatalf("unexpected completion declaration kind %v", item.Declaration.Kind)
		}
	}

	replacementAppDefinition := cli.Definition[struct{ Name string }]{
		Name:    "replacement-identity",
		Release: cli.Release.Ordered("2", "1", "2"),
		Declare: func(root *cli.CommandBuilder[struct{ Name string }]) {
			name := root.Values.String(&root.Config.Name)
			flag := root.Flags.ValueFor(name)
			flag.Long("name")
			oldSpelling := flag.Long("old-name").Release(cli.ReleaseLifecycle{DeprecatedIn: "2"})
			newSpelling := flag.Long("new-name").Release(cli.ReleaseLifecycle{IntroducedIn: "1"})
			oldSpelling.ReplacedBy(newSpelling)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[struct{ Name string }]) {
				old := form.Literal("old").Release(cli.ReleaseLifecycle{DeprecatedIn: "2"})
				newer := form.Literal("new").Release(cli.ReleaseLifecycle{IntroducedIn: "1"})
				old.ReplacedBy(newer)
			})
			oldCommand := root.Subcommands.Command(cli.Command[struct{}]{
				Name:    "old",
				Release: cli.ReleaseLifecycle{DeprecatedIn: "2"},
			})
			newCommand := root.Subcommands.Command(cli.Command[struct{}]{
				Name:    "new",
				Release: cli.ReleaseLifecycle{IntroducedIn: "1"},
			})
			oldCommand.ReplacedBy(newCommand)
		},
	}
	replacementApp, replacementErr := cli.Compile(replacementAppDefinition)
	if replacementErr != nil {
		t.Fatalf("replacement-identity Compile() error = %v", replacementErr)
	}
	replacementSchema := replacementApp.Schema()
	for id, entry := range replacementSchema.CommandEntries {
		if entry.Replacement == nil {
			continue
		}
		record(fmt.Sprintf("replacement-schema command entry %d replacement", id), entry.Replacement.Target)
		if _, ok := replacementSchema.CommandEntries[entry.Replacement.Target.CommandEntry]; !ok {
			t.Errorf("replacement command-entry target %d missing from schema", entry.Replacement.Target.CommandEntry)
		}
	}
	for id, spelling := range replacementSchema.FlagSpellings {
		if spelling.Replacement == nil {
			continue
		}
		record(fmt.Sprintf("replacement-schema flag spelling %d replacement", id), spelling.Replacement.Target)
		if _, ok := replacementSchema.FlagSpellings[spelling.Replacement.Target.FlagSpelling]; !ok {
			t.Errorf("replacement flag-spelling target %d missing from schema", spelling.Replacement.Target.FlagSpelling)
		}
	}
	for id, term := range replacementSchema.ArgumentTerms {
		if term.Replacement == nil {
			continue
		}
		record(fmt.Sprintf("replacement-schema argument term %d replacement", id), term.Replacement.Target)
		if _, ok := replacementSchema.ArgumentTerms[term.Replacement.Target.ArgumentTerm]; !ok {
			t.Errorf("replacement argument-term target %d missing from schema", term.Replacement.Target.ArgumentTerm)
		}
	}

	wantKinds := []cli.DeclarationKind{
		cli.DeclarationKindCommand,
		cli.DeclarationKindCommandEntry,
		cli.DeclarationKindActionEntry,
		cli.DeclarationKindFlag,
		cli.DeclarationKindFlagSpelling,
		cli.DeclarationKindArgumentTerm,
		cli.DeclarationKindArgumentForm,
	}
	for _, kind := range wantKinds {
		if !observed[kind] {
			t.Errorf("representative declaration identity kind %v was not observed", kind)
		}
	}
}

// artifactOwnershipShape is a stable, caller-comparable summary of the
// identity-bearing Schema collections used to prove map/slice agreement and
// caller detachment without relying on formatting of the whole schema.
type artifactOwnershipShape struct {
	Root             cli.CommandID
	CommandOrder     []cli.CommandID
	Commands         int
	CommandEntries   int
	ActionEntries    int
	CommandDefaults  int
	CommandProviders int
	Flags            int
	FlagSpellings    int
	ArgumentForms    int
	ArgumentTerms    int
	Values           int
	Facts            int
	Environment      int
	ValueDomains     int
	ValueDomainEntry int
	SignalPolicies   int
	SignalEndpoints  int
	Names            []string
}

func schemaOwnershipShape(schema cli.Schema) artifactOwnershipShape {
	shape := artifactOwnershipShape{
		Root:             schema.Root,
		CommandOrder:     append([]cli.CommandID(nil), schema.CommandOrder...),
		Commands:         len(schema.Commands),
		CommandEntries:   len(schema.CommandEntries),
		ActionEntries:    len(schema.ActionEntries),
		CommandDefaults:  len(schema.CommandDefaults),
		CommandProviders: len(schema.CommandProviders),
		Flags:            len(schema.Flags),
		FlagSpellings:    len(schema.FlagSpellings),
		ArgumentForms:    len(schema.ArgumentForms),
		ArgumentTerms:    len(schema.ArgumentTerms),
		Values:           len(schema.Values),
		Facts:            len(schema.Facts),
		Environment:      len(schema.EnvironmentInputs),
		ValueDomains:     len(schema.ValueDomains),
		ValueDomainEntry: len(schema.ValueDomainEntries),
		SignalPolicies:   len(schema.SignalPolicies),
		SignalEndpoints:  len(schema.SignalEndpoints),
	}
	for _, id := range schema.CommandOrder {
		shape.Names = append(shape.Names, schema.Commands[id].Path...)
	}
	return shape
}

// uint32IDs converts one public ID slice into the normalized identity form used
// by the ownership comparisons above.
func uint32IDs[T ~uint32](values []T) []uint32 {
	result := make([]uint32, len(values))
	for index, value := range values {
		result[index] = uint32(value)
	}
	return result
}

func assertSchemaIdentityCollectionsAgree(t *testing.T, schema cli.Schema) {
	t.Helper()
	if schema.Root == 0 {
		t.Fatal("schema root identity is zero")
	}
	if len(schema.CommandOrder) != len(schema.Commands) {
		t.Fatalf("CommandOrder length %d != Commands length %d", len(schema.CommandOrder), len(schema.Commands))
	}
	if len(schema.CommandOrder) == 0 || schema.CommandOrder[0] != schema.Root {
		t.Fatalf("CommandOrder = %v, want root %d first", schema.CommandOrder, schema.Root)
	}
	seenCommands := map[cli.CommandID]bool{}
	for _, id := range schema.CommandOrder {
		if id == 0 || seenCommands[id] {
			t.Fatalf("CommandOrder contains zero or duplicate command %d: %v", id, schema.CommandOrder)
		}
		seenCommands[id] = true
		if _, ok := schema.Commands[id]; !ok {
			t.Fatalf("CommandOrder command %d missing from Commands", id)
		}
	}

	// Each ordered ownership slice must name exactly the map records it owns.
	owned := func(name string, ids []uint32, total int, exists func(uint32) bool) {
		t.Helper()
		seen := map[uint32]bool{}
		for _, id := range ids {
			if id == 0 || seen[id] {
				t.Fatalf("%s contains zero or duplicate identity %d: %v", name, id, ids)
			}
			seen[id] = true
			if !exists(id) {
				t.Fatalf("%s identity %d missing from its map", name, id)
			}
		}
		if len(seen) != total {
			t.Fatalf("%s owns %d unique identities, map has %d records", name, len(seen), total)
		}
	}

	commandEntries := make([]uint32, 0, len(schema.CommandEntries))
	actionEntries := make([]uint32, 0, len(schema.ActionEntries))
	defaults := make([]uint32, 0, len(schema.CommandDefaults))
	providers := make([]uint32, 0, len(schema.CommandProviders))
	flags := make([]uint32, 0, len(schema.Flags))
	forms := make([]uint32, 0, len(schema.ArgumentForms))
	values := make([]uint32, 0, len(schema.Values))
	facts := make([]uint32, 0, len(schema.Facts))
	signals := make([]uint32, 0, len(schema.SignalPolicies))
	for id, command := range schema.Commands {
		if command.ID != id {
			t.Fatalf("command map key %d record ID %d", id, command.ID)
		}
		if command.Parent != 0 {
			parent, ok := schema.Commands[command.Parent]
			if !ok || !slices.Contains(parent.Children, command.ID) {
				t.Fatalf("command %d parent %d missing or does not list child: %#v", id, command.Parent, parent)
			}
		}
		for _, child := range command.Children {
			record, ok := schema.Commands[child]
			if !ok || record.Parent != id {
				t.Fatalf("command %d child %d missing or wrong parent: %#v", id, child, record)
			}
		}
		if command.CanonicalEntry != 0 {
			entry, ok := schema.CommandEntries[command.CanonicalEntry]
			if !ok || len(entry.TargetPath) == 0 || entry.TargetPath[len(entry.TargetPath)-1] != id {
				t.Fatalf("command %d canonical entry %d missing or targets another command: %#v", id, command.CanonicalEntry, entry)
			}
		}
		commandEntries = append(commandEntries, uint32IDs(command.CommandEntries)...)
		actionEntries = append(actionEntries, uint32IDs(command.ActionEntries)...)
		defaults = append(defaults, uint32IDs(command.CommandDefaults)...)
		providers = append(providers, uint32IDs(command.CommandProviders)...)
		flags = append(flags, uint32IDs(command.Flags)...)
		forms = append(forms, uint32IDs(command.ArgumentForms)...)
		values = append(values, uint32IDs(command.Values)...)
		facts = append(facts, uint32IDs(command.Facts)...)
		signals = append(signals, uint32IDs(command.SignalPolicies)...)
		for _, id := range command.Flags {
			flag, ok := schema.Flags[id]
			if !ok || flag.Command != command.ID {
				t.Fatalf("command %d flag %d missing or foreign: %#v", command.ID, id, flag)
			}
		}
		for _, id := range command.Values {
			value, ok := schema.Values[id]
			if !ok || value.Command != command.ID {
				t.Fatalf("command %d value %d missing or foreign: %#v", command.ID, id, value)
			}
		}
		for _, id := range command.ArgumentForms {
			form, ok := schema.ArgumentForms[id]
			if !ok || form.Command != command.ID {
				t.Fatalf("command %d form %d missing or foreign: %#v", command.ID, id, form)
			}
		}
	}
	owned("command entries", commandEntries, len(schema.CommandEntries), func(id uint32) bool {
		_, ok := schema.CommandEntries[cli.CommandEntryID(id)]
		return ok
	})
	owned("action entries", actionEntries, len(schema.ActionEntries), func(id uint32) bool {
		_, ok := schema.ActionEntries[cli.ActionEntryID(id)]
		return ok
	})
	owned("command defaults", defaults, len(schema.CommandDefaults), func(id uint32) bool {
		_, ok := schema.CommandDefaults[cli.CommandDefaultID(id)]
		return ok
	})
	owned("command providers", providers, len(schema.CommandProviders), func(id uint32) bool {
		_, ok := schema.CommandProviders[cli.CommandProviderID(id)]
		return ok
	})
	owned("flags", flags, len(schema.Flags), func(id uint32) bool {
		_, ok := schema.Flags[cli.FlagID(id)]
		return ok
	})
	owned("argument forms", forms, len(schema.ArgumentForms), func(id uint32) bool {
		_, ok := schema.ArgumentForms[cli.ArgumentFormID(id)]
		return ok
	})
	owned("values", values, len(schema.Values), func(id uint32) bool {
		_, ok := schema.Values[cli.ValueID(id)]
		return ok
	})
	owned("facts", facts, len(schema.Facts), func(id uint32) bool {
		_, ok := schema.Facts[cli.ValueID(id)]
		return ok
	})
	owned("signal policies", signals, len(schema.SignalPolicies), func(id uint32) bool {
		_, ok := schema.SignalPolicies[cli.SignalPolicyID(id)]
		return ok
	})

	spellings := make([]uint32, 0, len(schema.FlagSpellings))
	terms := make([]uint32, 0, len(schema.ArgumentTerms))
	entries := make([]uint32, 0, len(schema.ValueDomainEntries))
	for id, flag := range schema.Flags {
		if flag.ID != id {
			t.Fatalf("flag map key %d record ID %d", id, flag.ID)
		}
		for _, spellingID := range flag.Spellings {
			spelling, ok := schema.FlagSpellings[spellingID]
			if !ok || spelling.Flag != id {
				t.Fatalf("flag %d spelling %d missing or foreign: %#v", id, spellingID, spelling)
			}
		}
		spellings = append(spellings, uint32IDs(flag.Spellings)...)
	}
	for id, form := range schema.ArgumentForms {
		if form.ID != id {
			t.Fatalf("argument form map key %d record ID %d", id, form.ID)
		}
		for _, termID := range form.Terms {
			term, ok := schema.ArgumentTerms[termID]
			if !ok || term.Form != id {
				t.Fatalf("form %d term %d missing or foreign: %#v", id, termID, term)
			}
		}
		terms = append(terms, uint32IDs(form.Terms)...)
	}
	owned("flag spellings", spellings, len(schema.FlagSpellings), func(id uint32) bool {
		_, ok := schema.FlagSpellings[cli.FlagSpellingID(id)]
		return ok
	})
	owned("argument terms", terms, len(schema.ArgumentTerms), func(id uint32) bool {
		_, ok := schema.ArgumentTerms[cli.ArgumentTermID(id)]
		return ok
	})

	for _, domain := range schema.ValueDomains {
		for _, use := range domain.Uses {
			if _, ok := schema.Values[use.Destination]; !ok {
				t.Fatalf("value domain use names missing destination %d", use.Destination)
			}
		}
		for _, entryID := range domain.Entries {
			entry, ok := schema.ValueDomainEntries[entryID]
			if !ok {
				t.Fatalf("value domain entry %d missing from ValueDomainEntries", entryID)
			}
			if entry.Kind == cli.ValueDomainEntryAlias {
				canonical, ok := schema.ValueDomainEntries[entry.Canonical]
				if !ok || canonical.Kind != cli.ValueDomainEntryCanonical {
					t.Fatalf("alias domain entry %d canonical %d missing or not canonical", entryID, entry.Canonical)
				}
			}
		}
		entries = append(entries, uint32IDs(domain.Entries)...)
	}
	owned("value domain entries", entries, len(schema.ValueDomainEntries), func(id uint32) bool {
		_, ok := schema.ValueDomainEntries[cli.ValueDomainEntryID(id)]
		return ok
	})

	var environment []uint32
	for id, value := range schema.Values {
		if value.ID != id {
			t.Fatalf("value map key %d record ID %d", id, value.ID)
		}
		for _, environmentID := range value.EnvironmentInputs {
			input, ok := schema.EnvironmentInputs[environmentID]
			if !ok || input.Destination != id {
				t.Fatalf("value %d environment %d missing or foreign: %#v", id, environmentID, input)
			}
			environment = append(environment, uint32(environmentID))
		}
		for _, dependency := range value.Dependencies {
			if _, ok := schema.Values[dependency]; !ok {
				t.Fatalf("value %d dependency %d missing", id, dependency)
			}
		}
	}
	for id, input := range schema.EnvironmentInputs {
		if input.ID != id {
			t.Fatalf("environment map key %d record ID %d", id, input.ID)
		}
	}
	owned("environment inputs", environment, len(schema.EnvironmentInputs), func(id uint32) bool {
		_, ok := schema.EnvironmentInputs[cli.EnvironmentInputID(id)]
		return ok
	})

	var endpoints []uint32
	for id, policy := range schema.SignalPolicies {
		if policy.ID != id || policy.Command == 0 {
			t.Fatalf("signal policy map key %d record %#v", id, policy)
		}
		if _, ok := schema.Commands[policy.Command]; !ok {
			t.Fatalf("signal policy %d owner command %d missing", id, policy.Command)
		}
		for _, action := range policy.Actions {
			if action.EndpointID == 0 {
				continue
			}
			endpoint, ok := schema.SignalEndpoints[action.EndpointID]
			if !ok || !slices.Contains(endpoint.Policies, id) {
				t.Fatalf("signal policy %d action endpoint %d missing or does not list policy: %#v", id, action.EndpointID, endpoint)
			}
			endpoints = append(endpoints, uint32(action.EndpointID))
		}
	}
	for id, endpoint := range schema.SignalEndpoints {
		if endpoint.ID != id {
			t.Fatalf("signal endpoint map key %d record ID %d", id, endpoint.ID)
		}
		if _, ok := schema.Commands[endpoint.Command]; !ok {
			t.Fatalf("signal endpoint %d owner command %d missing", id, endpoint.Command)
		}
		for _, policyID := range endpoint.Policies {
			if _, ok := schema.SignalPolicies[policyID]; !ok {
				t.Fatalf("signal endpoint %d policy %d missing", id, policyID)
			}
		}
	}
	owned("signal endpoints", endpoints, len(schema.SignalEndpoints), func(id uint32) bool {
		_, ok := schema.SignalEndpoints[cli.SignalEndpointID(id)]
		return ok
	})
}

func TestIdentityMapsAndOrderedSlicesDescribeTheSameDeclarations(t *testing.T) {
	t.Parallel()
	type config struct {
		Name   string
		Tags   []string
		Mode   string
		Choice string
		Events <-chan cli.SignalEvent
	}
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.Ordered("2", "1", "2"),
		Declare: func(root *cli.CommandBuilder[config]) {
			name := root.Values.String(&root.Config.Name)
			flag := root.Flags.ValueFor(name)
			flag.Long("name")
			flag.Short('n')
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("literal")
			})
			tags := root.Values.Sequence(&root.Config.Tags, cli.Value.String())
			root.Flags.Sequence(tags).Long("tag")
			mode := root.Values.String(&root.Config.Mode)
			root.Values.Environment(mode, "TOOL_MODE")
			root.Flags.ValueFor(mode).Long("mode")
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
				prod := values.Value("prod", "production")
				values.Alias("production", prod)
			})
			choice := root.Values.Value(&root.Config.Choice, domain)
			root.Flags.ValueFor(choice).Long("choice")
			events := root.Signals.Endpoint(&root.Config.Events)
			root.Signals.Policy(root.Signals.Match.Interrupt().Hint("first").Each(), root.Signals.Action.Emit(events))
			root.Subcommands.Command(cli.Command[struct{}]{Name: "child"})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[struct{}]{Name: "remote"})
				return nil
			})
		},
	}
	app, compileErr := cli.Compile(definition)
	if compileErr != nil {
		t.Fatalf("Compile() error = %v", compileErr)
	}
	before := schemaOwnershipShape(app.Schema())
	assertSchemaIdentityCollectionsAgree(t, app.Schema())

	// The ordered slices and identity maps are caller-mutable detached data.
	// Mutating both must not alter a newly obtained static artifact.
	schema := app.Schema()
	schema.CommandOrder[0] = 0
	schema.Commands[schema.Root] = cli.CommandSchema{}
	schema.Flags = nil
	if after := schemaOwnershipShape(app.Schema()); !reflect.DeepEqual(before, after) {
		t.Fatalf("caller mutation changed a later Schema projection: before=%#v after=%#v", before, after)
	}
	assertSchemaIdentityCollectionsAgree(t, app.Schema())
}

func TestSensitivePolicyPayloadRetainsStructureWhileRedactingSubjectRepresentation(t *testing.T) {
	t.Parallel()
	type config struct {
		Secret   string
		Selector string
		Tags     []string
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			secret := root.Values.String(&root.Config.Secret).Sensitive()
			secretFlag := root.Flags.ValueFor(secret)
			secretFlag.Long("secret").Sensitive()
			selector := root.Values.String(&root.Config.Selector).Sensitive()
			root.Flags.ValueFor(selector).Long("selector").Sensitive()
			secretFlag.AvailableWhen(root.When.Matches(selector, "^[a-z]+$"))
			tags := root.Values.Sequence(&root.Config.Tags, cli.Value.String()).Sensitive()
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Sequence(tags, "tag", cli.Count.ZeroOrMore())
			})
			root.Rule.Match(secret, "^[a-z]+$")
			root.Rule.ItemCount(tags, cli.Count.Between(1, 3))
			root.Rule.Equal(secret, "expected")
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	schema := app.Schema()
	root := schema.Commands[schema.Root]
	if len(root.Rules) != 3 || len(root.Conditions) != 1 {
		t.Fatalf("policy declarations: rules=%#v conditions=%#v", root.Rules, root.Conditions)
	}
	var matched, counted, equated bool
	for _, rule := range root.Rules {
		if rule.ID == 0 {
			t.Errorf("rule %#v has zero identity", rule)
		}
		switch rule.Kind {
		case cli.RuleMatch:
			matched = true
			if rule.Pattern != "^[a-z]+$" || !rule.Sensitive || len(rule.Subjects) != 1 {
				t.Fatalf("sensitive Match rule = %#v", rule)
			}
		case cli.RuleItemCount:
			counted = true
			if rule.Count != cli.Count.Between(1, 3) || !rule.Sensitive || len(rule.Subjects) != 1 {
				t.Fatalf("sensitive ItemCount rule = %#v", rule)
			}
		case cli.RuleEqual:
			equated = true
			if len(rule.Operands) != 1 || !rule.Sensitive || !rule.Operands[0].Sensitive ||
				rule.Operands[0].Literal == nil || !rule.Operands[0].Literal.Redacted ||
				rule.Operands[0].Literal.Text != "" {
				t.Fatalf("sensitive Equal operand = %#v", rule)
			}
		default:
			t.Fatalf("unexpected rule kind %v", rule.Kind)
		}
	}
	if !matched || !counted || !equated {
		t.Fatalf("rule kinds observed match=%t count=%t equal=%t", matched, counted, equated)
	}
	condition := root.Conditions[0]
	if condition.Target.Kind != cli.DeclarationKindFlag || condition.Target.Flag == 0 {
		t.Fatalf("condition target = %#v", condition.Target)
	}
	if condition.Expression.Kind != cli.ConditionExpressionMatch ||
		condition.Expression.Pattern != "^[a-z]+$" || !condition.Expression.Sensitive {
		t.Fatalf("sensitive Match condition expression = %#v", condition.Expression)
	}
}
