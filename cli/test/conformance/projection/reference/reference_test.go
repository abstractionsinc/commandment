package conformance

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type referenceNameVerboseConfig struct {
	Name    string
	Verbose bool
}

type referenceNameEventsConfig struct {
	Name   string
	Events <-chan cli.SignalEvent
}

type referenceConfig struct{}

type referenceNameSecretItemsEventsConfig struct {
	Name   string
	Secret string
	Items  []string
	Events <-chan cli.SignalEvent
}

func declareReferenceProjectionFixture(root *cli.CommandBuilder[referenceNameSecretItemsEventsConfig]) {
	name := root.Values.String(&root.Config.Name)
	root.Values.Default(name, "guest")
	secret := root.Values.String(&root.Config.Secret).Sensitive()
	root.Flags.ValueFor(secret).Description("secret").Long("secret").Hidden().Sensitive()
	items := root.Values.Sequence(&root.Config.Items, cli.Value.String())
	root.Arguments.Form(func(form *cli.ArgumentFormBuilder[referenceNameSecretItemsEventsConfig]) {
		form.Sequence(items, "item", cli.Count.ZeroOrMore()).Description("items")
	})
	root.AvailableWhen(root.When.Resolved(name))
	root.Rule.Require(name)
	root.Advisory.Always(cli.Advisory{
		Code:     "a",
		Severity: cli.NoticeSeverityInformation,
		Message:  "m",
	})
	events := root.Signals.Endpoint(&root.Config.Events)
	root.Signals.Policy(root.Signals.Match.Interrupt().Each(), root.Signals.Action.Emit(events))
	root.Subcommands.Command(cli.Command[struct{}]{
		Name: "child",
		Description: cli.Description{
			Short: "child",
		},
	})
}

func TestReferenceRemainsStaticAcrossProviderAndDomainOperations(t *testing.T) {
	t.Parallel()
	type config struct{ Mode string }
	providerCalls := 0
	domainCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				providerCalls++
				batch.Command(cli.Command[config]{
					Name: "remote",
				})
				return nil
			})
			domain := root.Values.Domain(
				func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
					domainCalls++
					builder.Value("prod", "production")
					return nil
				},
			)
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Flags.ValueFor(mode).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)

	clitest.Reference(app, cli.ReferenceOptions{}).Require(t, clitest.CommandsExactly(clitest.RootCommand()), clitest.Command("remote").DoesNotExist())
	if providerCalls != 0 || domainCalls != 0 {
		t.Fatalf("Reference() executed dynamic callbacks: providers=%d domains=%d", providerCalls, domainCalls)
	}

	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"remote"},
	}).Require(t, clitest.InspectionReady(), clitest.Command("remote").Exists())
	if providerCalls != 1 || domainCalls != 0 {
		t.Fatalf("provider Inspect calls: providers=%d domains=%d", providerCalls, domainCalls)
	}

	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--mode", "prod"},
	}).Require(t, clitest.InspectionReady())
	if providerCalls != 2 || domainCalls != 1 {
		t.Fatalf("domain Inspect calls: providers=%d domains=%d", providerCalls, domainCalls)
	}

	clitest.Reference(app, cli.ReferenceOptions{}).Require(t, clitest.CommandsExactly(clitest.RootCommand()), clitest.Command("remote").DoesNotExist())
	if providerCalls != 2 || domainCalls != 1 {
		t.Fatalf("second Reference() executed dynamic callbacks: providers=%d domains=%d", providerCalls, domainCalls)
	}
}

func TestRunLoadsTransactionalResponseReferenceThroughCanonicalGrammar(t *testing.T) {
	t.Parallel()
	type config = referenceConfig
	called, loads := 0, 0
	definition := cli.Definition[config]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
		},
		Run: func(context.Context, *config) error {
			called++
			return nil
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	semanticFiles := clitest.ResponseFiles{
		Loads: map[cli.ResponseFileRequest]cli.ResponseFile{
			{
				Path: "args",
			}: {
				Key:      "args",
				Revision: cli.Revision("r1"),
			},
		},
	}
	inspectionRequest := cli.InspectionRequest{
		Args:          []string{"@args"},
		ResponseFiles: semanticFiles.Access(),
	}
	responseProof := clitest.Inspect(t.Context(), app, inspectionRequest)
	responseProof.Require(t, clitest.InspectionReady())
	runRequest := cli.RunRequest{
		Args: []string{"@args"},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				if request.Path != "args" {
					t.Fatalf("load path = %q", request.Path)
				}
				file := cli.ResponseFile{
					Key:      "args",
					Revision: cli.Revision("r1"),
					Content:  nil,
				}
				return file, nil
			},
		},
	}
	err = app.Run(t.Context(), runRequest)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if loads != 1 || called != 1 {
		t.Fatalf("loads=%d handler calls=%d", loads, called)
	}
}

func TestCompiledApplicationPublishesLocalizedReleaseFilteredReference(t *testing.T) {
	t.Parallel()
	type config = referenceConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Description: cli.Description{
			Short: "tool short",
		},
		Release: cli.Release.Ordered("2", "1", "2", "3"),
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{{
				Locale: "fr",
				Translations: cli.Translations{
					"tool short":   "outil court",
					"alpha short":  "alpha fr",
					"hidden short": "cache fr",
				},
			}},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name:   "hidden",
				Hidden: true,
				Description: cli.Description{
					Short: "hidden short",
				},
			})
			root.Subcommands.Command(cli.Command[config]{
				Name: "old",
				Release: cli.ReleaseLifecycle{
					RemovedIn: "2",
				},
			})
			root.Subcommands.Command(cli.Command[config]{
				Name: "alpha",
				Description: cli.Description{
					Short: "alpha short",
				},
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}

	referenceOptions := cli.ReferenceOptions{
		Locale:     "fr",
		Visibility: cli.ReferenceVisibilityPublic,
		Order:      cli.ReferenceOrderName,
		Release:    "1",
	}
	publicProof := clitest.Reference(app, referenceOptions)
	publicExpectations := []clitest.ReferenceExpectation{
		clitest.EffectiveLocale("fr"),
		clitest.EvaluatedRelease("1"),
		clitest.CommandsExactly(clitest.RootCommand(), clitest.Command("alpha"), clitest.Command("completion"), clitest.Command("old")),
		clitest.RootCommand().PresentedDescription(cli.Description{
			Short: "outil court",
		}),
		clitest.Command("old").Lifecycle(cli.LifecycleStateCurrent),
		clitest.Command("hidden").Exists(),
		clitest.Command("hidden").Hidden(),
		clitest.Command("hidden").PresentedDescription(cli.Description{
			Short: "cache fr",
		}),
	}
	publicProof.Require(t, publicExpectations...)

	referenceOptionsUnderTest := cli.ReferenceOptions{
		Locale:     "fr",
		Visibility: cli.ReferenceVisibilityAll,
		Order:      cli.ReferenceOrderDeclaration,
		Release:    "2",
	}
	allProof := clitest.Reference(app, referenceOptionsUnderTest)
	allExpectations := []clitest.ReferenceExpectation{
		clitest.EffectiveLocale("fr"),
		clitest.EvaluatedRelease("2"),
		clitest.CommandsExactly(clitest.RootCommand(), clitest.Command("hidden"), clitest.Command("alpha"), clitest.Command("completion")),
		clitest.Command("old").Exists(),
		clitest.Command("old").Lifecycle(cli.LifecycleStateRemoved),
		clitest.Command("hidden").Hidden(),
		clitest.Command("hidden").PresentedDescription(cli.Description{
			Short: "cache fr",
		}),
	}
	allProof.Require(t, allExpectations...)
	if t.Failed() {
		return
	}

	all, _ := allProof.Reference()
	all.CommandOrder[0] = 0

	referenceOptionsUnderTest2 := cli.ReferenceOptions{
		Locale:     "fr",
		Visibility: cli.ReferenceVisibilityAll,
		Order:      cli.ReferenceOrderDeclaration,
		Release:    "2",
	}
	secondReferenceExpectations := []clitest.ReferenceExpectation{
		clitest.EffectiveLocale("fr"),
		clitest.EvaluatedRelease("2"),
		clitest.CommandsExactly(clitest.RootCommand(), clitest.Command("hidden"), clitest.Command("alpha"), clitest.Command("completion")),
		clitest.Command("old").Lifecycle(cli.LifecycleStateRemoved),
		clitest.Command("hidden").PresentedDescription(cli.Description{
			Short: "cache fr",
		}),
	}
	clitest.Reference(app, referenceOptionsUnderTest2).Require(t, secondReferenceExpectations...)

	options := cli.ReferenceOptions{
		Release: "missing",
	}
	if _, err := app.Reference(options); err == nil {
		t.Fatal("Reference(invalid release) error = nil")
	}
}

func TestPositionalFormSelectionClassifiesFixedAllocationsWithoutDeclarationOrderPreference(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		a          referencePositionalFormOutcome
		b          referencePositionalFormOutcome
		wantStatus cli.ArgumentFormSelectionOutcome
		wantMode   string
		wantCode   cli.DiagnosticCode
		wantFail   bool
	}{
		{
			name:       "only A accepts",
			a:          referencePositionalFormAccept,
			b:          referencePositionalFormReject,
			wantStatus: cli.ArgumentFormSelectionSelected,
			wantMode:   "A",
		},
		{
			name:       "only B accepts",
			a:          referencePositionalFormReject,
			b:          referencePositionalFormAccept,
			wantStatus: cli.ArgumentFormSelectionSelected,
			wantMode:   "B",
		},
		{
			name:       "both accept",
			a:          referencePositionalFormAccept,
			b:          referencePositionalFormAccept,
			wantStatus: cli.ArgumentFormSelectionAmbiguous,
			wantCode:   cli.DiagnosticAmbiguousArgumentForm,
		},
		{
			name:       "both reject",
			a:          referencePositionalFormReject,
			b:          referencePositionalFormReject,
			wantStatus: cli.ArgumentFormSelectionRejected,
			wantCode:   cli.DiagnosticInvalidValue,
		},
		{
			name:       "accept and operational failure",
			a:          referencePositionalFormAccept,
			b:          referencePositionalFormFail,
			wantStatus: cli.ArgumentFormSelectionFailed,
			wantCode:   cli.DiagnosticInputParserFailure,
			wantFail:   true,
		},
	}
	for _, tc := range cases {
		for _, reverse := range []bool{false, true} {
			name := tc.name + "/forward"
			if reverse {
				name = tc.name + "/reverse"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				fixture := referenceNewFormSelectionFixture(t, tc.a, tc.b, reverse)
				request := cli.InspectionRequest{
					Args: []string{"x"},
				}
				inspectProof := clitest.Inspect(t.Context(), fixture.app, request)
				expectations := []clitest.InspectionExpectation{
					clitest.RootCommand().ArgumentFormSelectionOutcome(tc.wantStatus),
					clitest.SelectionPathExactly(clitest.RootCommand()),
				}
				if tc.wantCode != "" {
					expectations = append(expectations, clitest.FailsWith(clitest.Diagnostic(tc.wantCode).Present()))
				} else {
					expectations = append(expectations, clitest.InspectionReady())
				}

				formA := clitest.RootCommand().ArgumentFormAt(0)
				formB := clitest.RootCommand().ArgumentFormAt(1)
				if reverse {
					formA, formB = formB, formA
				}
				unresolvedValueIDs := []cli.ValueID{fixture.valueAID, fixture.valueBID}
				if tc.wantMode != "" {
					wantForm, loseForm := formA, formB
					wantValue, loseValue := fixture.valueAID, fixture.valueBID
					if tc.wantMode == "B" {
						wantForm, loseForm = formB, formA
						wantValue, loseValue = fixture.valueBID, fixture.valueAID
					}
					expectations = append(expectations, wantForm.Selected(), loseForm.NotSelected(), clitest.ValueByID(wantValue).Resolved())
					unresolvedValueIDs = []cli.ValueID{loseValue}
				}
				inspectProof.Require(t, expectations...)

				inspection, err := inspectProof.Inspection()
				// A failed or ambiguous form-selection stage can leave value
				// observation incomplete. Check already-published value records
				// without treating missing records as proof of semantic absence.
				for _, id := range unresolvedValueIDs {
					value, observed := inspection.Values[id]
					if !observed {
						continue
					}
					switch value.State {
					case cli.ResolutionStateUnknown, cli.ResolutionStateInactive,
						cli.ResolutionStateAbsent, cli.ResolutionStateFailed,
						cli.ResolutionStateBlocked:
					default:
						t.Errorf("value %d published state %v, want a non-resolved state", id, value.State)
					}
				}
				if fixture.callsA.Load() != 1 || fixture.callsB.Load() != 1 {
					t.Fatalf("conversion calls = A:%d B:%d, want each structurally viable form evaluated once", fixture.callsA.Load(), fixture.callsB.Load())
				}
				if tc.wantFail {
					if err == nil || !errors.Is(err, fixture.failure) {
						t.Fatalf("Inspect() error = %v, want operational failure %v", err, fixture.failure)
					}
				} else if tc.wantStatus == cli.ArgumentFormSelectionSelected && err != nil {
					t.Fatalf("Inspect() error = %v", err)
				}
			})
		}
	}
}

func TestProjectOperationReferencePreservesReferenceProjectionSemantics(t *testing.T) {
	t.Parallel()
	type config = referenceNameSecretItemsEventsConfig
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.Ordered("2", "1", "2"),
		Declare: declareReferenceProjectionFixture,
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).Require(t, clitest.RootCommand().Exists(), clitest.Command("child").Exists())
	clitest.Reference(app, cli.ReferenceOptions{
		Visibility: cli.ReferenceVisibilityAll,
	}).Require(t, clitest.RootCommand().Exists(), clitest.Command("child").Exists())
}

func TestProjectReference(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	if _, err := clitest.Reference(app, cli.ReferenceOptions{
		Visibility: cli.ReferenceVisibility(255),
		Order:      cli.ReferenceOrderDeclaration,
	}).Reference(); err == nil {
		t.Fatal("invalid visibility accepted")
	}
	if _, err := clitest.Reference(app, cli.ReferenceOptions{
		Visibility: cli.ReferenceVisibilityPublic,
		Order:      cli.ReferenceOrder(255),
	}).Reference(); err == nil {
		t.Fatal("invalid order accepted")
	}
}

func TestProjectReferenceDeclarations(t *testing.T) {
	t.Parallel()
	type config = referenceNameVerboseConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			name := root.Values.String(&root.Config.Name)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.ValueFor(name, "name") })
			root.Flags.Bool(&root.Config.Verbose).Long("verbose")
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "child",
			})
		},
	}
	app := clitest.Compile(t, definition)

	clitest.Reference(app, cli.ReferenceOptions{
		Visibility: cli.ReferenceVisibilityAll,
		Order:      cli.ReferenceOrderDeclaration,
	}).Require(t, clitest.CommandsExactly(clitest.RootCommand(), clitest.Command("child"), clitest.Command("completion")), clitest.RootCommand().FlagsExactly(clitest.RootCommand().Flag("--verbose")), clitest.RootCommand().ArgumentFormAt(0).TermsExactly(clitest.RootCommand().Argument("name")))
}

func TestProjectReferenceValuesAndSignals(t *testing.T) {
	t.Parallel()
	type config = referenceNameEventsConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
				values.Value("one", "one")
			})
			root.Values.Value(&root.Config.Name, domain)
			events := root.Signals.Endpoint(&root.Config.Events)
			root.Signals.Policy(root.Signals.Match.Interrupt().Each(), root.Signals.Action.Emit(events))
		},
	}
	app := clitest.Compile(t, definition)

	options := cli.ReferenceOptions{
		Visibility: cli.ReferenceVisibilityAll,
		Order:      cli.ReferenceOrderDeclaration,
	}
	clitest.Reference(app, options).Require(t,
		clitest.RootCommand().ValueAt(0).Domain(cli.ValueDomainUseDestination).Entry("one").Exists(),
		clitest.RootCommand().SignalPolicyAt(0).ActionAt(0).Kind(cli.SignalActionEmit),
		clitest.RootCommand().SignalPolicyAt(0).ActionAt(0).SignalEndpoint().Capacity(cli.SignalBacklogCapacity),
	)

	// Independent fixture expectations are necessary here: comparing a relationship
	// with a locator selected from the same artifact cannot detect a wrong edge.
	schema := app.Schema()
	reference, err := app.Reference(options)
	if err != nil {
		t.Fatalf("Reference() error = %v", err)
	}
	if reference.Root == 0 || schema.Root != reference.Root {
		t.Fatalf("static root identity differs: schema=%d reference=%d", schema.Root, reference.Root)
	}
	rootSchema := schema.Commands[schema.Root]
	rootReference := reference.Commands[reference.Root]
	if len(rootSchema.Values) != 1 || len(rootReference.Values) != 1 ||
		rootSchema.Values[0] == 0 || rootSchema.Values[0] != rootReference.Values[0] {
		t.Fatalf("static value identity: schema=%v reference=%v", rootSchema.Values, rootReference.Values)
	}
	valueID := rootReference.Values[0]
	wantUse := cli.ValueDomainUse{Destination: valueID, Kind: cli.ValueDomainUseDestination}
	var referenceEntryID cli.ValueDomainEntryID
	matchedReferenceDomains := 0
	for _, domain := range reference.ValueDomains {
		if len(domain.Uses) != 1 || domain.Uses[0] != wantUse {
			continue // Intrinsic domains are independent of the authored value.
		}
		matchedReferenceDomains++
		if len(domain.Entries) != 1 {
			t.Fatalf("authored Reference domain entries = %#v, want one", domain.Entries)
		}
		referenceEntryID = domain.Entries[0]
	}
	if matchedReferenceDomains != 1 || referenceEntryID == 0 {
		t.Fatalf("authored Reference domain use missing or duplicated: %#v", reference.ValueDomains)
	}
	entry, entryExists := reference.ValueDomainEntries[referenceEntryID]
	if !entryExists || entry.Name != "one" || entry.Kind != cli.ValueDomainEntryCanonical {
		t.Fatalf("authored domain entry = %#v, present=%t", entry, entryExists)
	}
	matchedSchemaDomains := 0
	for _, domain := range schema.ValueDomains {
		if len(domain.Uses) != 1 || domain.Uses[0] != wantUse {
			continue
		}
		matchedSchemaDomains++
		if len(domain.Entries) != 1 || domain.Entries[0] != referenceEntryID {
			t.Fatalf("Schema domain-entry closure differs from Reference: schema=%#v entry=%d", domain, referenceEntryID)
		}
	}
	if matchedSchemaDomains != 1 {
		t.Fatalf("authored Schema domain use missing or duplicated: %#v", schema.ValueDomains)
	}
	if len(rootSchema.SignalPolicies) != 1 || len(rootReference.SignalPolicies) != 1 ||
		rootSchema.SignalPolicies[0] == 0 || rootSchema.SignalPolicies[0] != rootReference.SignalPolicies[0] {
		t.Fatalf("static signal policy identity: schema=%v reference=%v", rootSchema.SignalPolicies, rootReference.SignalPolicies)
	}
	policyID := rootReference.SignalPolicies[0]
	policy, policyExists := reference.SignalPolicies[policyID]
	if !policyExists || policy.Selector.Kind != cli.SignalSelectorInterrupt ||
		len(policy.Actions) != 1 || policy.Actions[0].Kind != cli.SignalActionEmit {
		t.Fatalf("Reference signal policy = %#v, exists=%t", policy, policyExists)
	}
	endpointID := policy.Actions[0].EndpointID
	endpoint, endpointExists := reference.SignalEndpoints[endpointID]
	if endpointID == 0 || !endpointExists || endpoint.Command != reference.Root ||
		endpoint.Capacity != cli.SignalBacklogCapacity || len(endpoint.Policies) != 1 || endpoint.Policies[0] != policyID {
		t.Fatalf("Reference signal endpoint closure: id=%d endpoint=%#v exists=%t", endpointID, endpoint, endpointExists)
	}
	schemaPolicy, schemaPolicyExists := schema.SignalPolicies[policyID]
	schemaEndpoint, schemaEndpointExists := schema.SignalEndpoints[endpointID]
	if !schemaPolicyExists || len(schemaPolicy.Actions) != 1 || schemaPolicy.Actions[0].EndpointID != endpointID ||
		!schemaEndpointExists || schemaEndpoint.Capacity != cli.SignalBacklogCapacity {
		t.Fatalf("Schema signal relationship differs: policy=%#v endpoint=%#v", schemaPolicy, schemaEndpoint)
	}
}

type referenceTokenLanguageRuntimeABConfig struct {
	A string
	B string
}

type referencePositionalFormOutcome uint8

const (
	referencePositionalFormAccept referencePositionalFormOutcome = iota
	referencePositionalFormReject
	referencePositionalFormFail
)

func referenceFormSelectionCodec(name string, outcome referencePositionalFormOutcome, failure error, calls *atomic.Int32) cli.ValueCodec[string] {
	codec := cli.ValueCodec[string]{
		Name: name,
		Parse: func(text string) (string, error) {
			calls.Add(1)
			switch outcome {
			case referencePositionalFormAccept:
				return name + "=" + text, nil
			case referencePositionalFormReject:
				return "", cli.Rejection.Message("form-reject", "form rejected input", cli.Rejection.At(0, 0, len(text)))
			case referencePositionalFormFail:
				return "", failure
			default:
				panic("unknown form outcome")
			}
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	return codec
}

type referenceFormSelectionFixture struct {
	app      cli.Application
	valueAID cli.ValueID
	valueBID cli.ValueID
	callsA   *atomic.Int32
	callsB   *atomic.Int32
	failure  error
}

func referenceNewFormSelectionFixture(t *testing.T, a, b referencePositionalFormOutcome, reverse bool) referenceFormSelectionFixture {
	t.Helper()
	type config = referenceTokenLanguageRuntimeABConfig
	callsA := &atomic.Int32{}
	callsB := &atomic.Int32{}
	failure := errors.New("form-b operational failure")
	var valueA cli.Destination[config, string]
	var valueB cli.Destination[config, string]
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			valueA = root.Values.Value(&root.Config.A, referenceFormSelectionCodec("A", a, failure, callsA))
			valueB = root.Values.Value(&root.Config.B, referenceFormSelectionCodec("B", b, failure, callsB))
			declareA := func() {
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.ValueFor(valueA, "a") })
			}
			declareB := func() {
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.ValueFor(valueB, "b") })
			}
			if reverse {
				declareB()
				declareA()
			} else {
				declareA()
				declareB()
			}
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	schema := app.Schema()
	var valueAID, valueBID cli.ValueID
	for _, term := range schema.ArgumentTerms {
		switch term.Name {
		case "a":
			valueAID = term.Destination
		case "b":
			valueBID = term.Destination
		}
	}
	if valueAID == 0 || valueBID == 0 || valueAID == valueBID {
		t.Fatalf("argument destination identities a=%v b=%v terms=%#v", valueAID, valueBID, schema.ArgumentTerms)
	}
	if _, ok := schema.Values[valueAID]; !ok {
		t.Fatalf("argument a destination %v missing from schema values", valueAID)
	}
	if _, ok := schema.Values[valueBID]; !ok {
		t.Fatalf("argument b destination %v missing from schema values", valueBID)
	}
	fixture := referenceFormSelectionFixture{
		app:      app,
		valueAID: valueAID,
		valueBID: valueBID,
		callsA:   callsA,
		callsB:   callsB,
		failure:  failure,
	}
	return fixture
}
