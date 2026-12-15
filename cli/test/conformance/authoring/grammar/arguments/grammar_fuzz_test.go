package conformance

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestPositionalFormSelectionClassificationIsOrderIndependent(t *testing.T) {
	t.Parallel()

	outcomes := []grammarFuzzPositionalFormOutcome{
		grammarFuzzPositionalFormAccept,
		grammarFuzzPositionalFormReject,
		grammarFuzzPositionalFormFail,
	}
	for _, a := range outcomes {
		for _, b := range outcomes {
			var priorOutcome cli.ArgumentFormSelectionOutcome
			var priorWinner uint8
			for order, reverse := range []bool{false, true} {
				fixture := grammarFuzzNewFormSelectionFixture(t, a, b, reverse)
				inspection, err := fixture.app.Inspect(t.Context(), cli.InspectionRequest{
					Args: []string{"value"},
				})
				selection := inspection.Commands[inspection.Selection.Command.Selected].ArgumentFormSelection
				if fixture.callsA.Load() != 1 || fixture.callsB.Load() != 1 {
					t.Fatalf("outcomes %d/%d order %d conversion calls = A:%d B:%d", a, b, order, fixture.callsA.Load(), fixture.callsB.Load())
				}
				formA := argumentFormForDestination(t, inspection, fixture.valueAID)
				formB := argumentFormForDestination(t, inspection, fixture.valueBID)
				failed := a == grammarFuzzPositionalFormFail || b == grammarFuzzPositionalFormFail
				accepted := 0
				if a == grammarFuzzPositionalFormAccept {
					accepted++
				}
				if b == grammarFuzzPositionalFormAccept {
					accepted++
				}
				switch {
				case failed:
					if selection.Outcome != cli.ArgumentFormSelectionFailed || err == nil {
						t.Fatalf("outcomes %d/%d order %d failed classification = %#v err %v", a, b, order, selection, err)
					}
					if inspectionResolvedText(inspection, fixture.valueAID) {
						t.Fatalf("outcomes %d/%d order %d failed form A leaked a resolved value", a, b, order)
					}
					if inspectionResolvedText(inspection, fixture.valueBID) {
						t.Fatalf("outcomes %d/%d order %d failed form B leaked a resolved value", a, b, order)
					}
				case accepted == 1:
					wantForm := formA
					wantDestination := fixture.valueAID
					loseDestination := fixture.valueBID
					winner := uint8(1)
					if b == grammarFuzzPositionalFormAccept {
						wantForm = formB
						wantDestination, loseDestination = fixture.valueBID, fixture.valueAID
						winner = 2
					}
					if selection.Outcome != cli.ArgumentFormSelectionSelected || err != nil ||
						selection.Selected != wantForm {
						t.Fatalf(
							"outcomes %d/%d order %d unique classification = %#v err %v want form %v",
							a,
							b,
							order,
							selection,
							err,
							wantForm,
						)
					}
					if !inspectionResolvedText(inspection, wantDestination) {
						t.Fatalf("outcomes %d/%d order %d selected destination %v was not published", a, b, order, wantDestination)
					}
					if inspectionResolvedText(inspection, loseDestination) {
						t.Fatalf("outcomes %d/%d order %d losing destination %v leaked a resolved value", a, b, order, loseDestination)
					}
					if order == 0 {
						priorWinner = winner
					} else if winner != priorWinner {
						t.Fatalf(
							"outcomes %d/%d declaration order changed selected semantic form: forward=%d reverse=%d",
							a,
							b,
							priorWinner,
							winner,
						)
					}
				case accepted > 1:
					if selection.Outcome != cli.ArgumentFormSelectionAmbiguous || err == nil {
						t.Fatalf("outcomes %d/%d order %d ambiguity classification = %#v err %v", a, b, order, selection, err)
					}
				default:
					if selection.Outcome != cli.ArgumentFormSelectionRejected || err == nil {
						t.Fatalf("outcomes %d/%d order %d rejection classification = %#v err %v", a, b, order, selection, err)
					}
				}
				if order == 0 {
					priorOutcome = selection.Outcome
				} else if selection.Outcome != priorOutcome {
					t.Fatalf(
						"outcomes %d/%d declaration order changed semantic classification: forward=%v reverse=%v",
						a,
						b,
						priorOutcome,
						selection.Outcome,
					)
				}
			}
		}
	}
}

type grammarFuzzTokenLanguageRuntimeABConfig struct {
	A string
	B string
}

type grammarFuzzPositionalFormOutcome uint8

const (
	grammarFuzzPositionalFormAccept grammarFuzzPositionalFormOutcome = iota
	grammarFuzzPositionalFormReject
	grammarFuzzPositionalFormFail
)

func grammarFuzzFormSelectionCodec(name string, outcome grammarFuzzPositionalFormOutcome, failure error, calls *atomic.Int32) cli.ValueCodec[string] {
	codec := cli.ValueCodec[string]{
		Name: name,
		Parse: func(text string) (string, error) {
			calls.Add(1)
			switch outcome {
			case grammarFuzzPositionalFormAccept:
				return name + "=" + text, nil
			case grammarFuzzPositionalFormReject:
				return "", cli.Rejection.Message(
					"form-reject",
					"form rejected input",
					cli.Rejection.At(0, 0, len(text)),
				)
			case grammarFuzzPositionalFormFail:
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

type grammarFuzzFormSelectionFixture struct {
	app      cli.Application
	valueAID cli.ValueID
	valueBID cli.ValueID
	callsA   *atomic.Int32
	callsB   *atomic.Int32
	failure  error
}

func grammarFuzzNewFormSelectionFixture(t *testing.T, a, b grammarFuzzPositionalFormOutcome, reverse bool) grammarFuzzFormSelectionFixture {
	t.Helper()
	type config = grammarFuzzTokenLanguageRuntimeABConfig
	callsA := &atomic.Int32{}
	callsB := &atomic.Int32{}
	failure := errors.New("form-b operational failure")
	var valueA cli.Destination[config, string]
	var valueB cli.Destination[config, string]
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			valueA = root.Values.Value(&root.Config.A, grammarFuzzFormSelectionCodec("A", a, failure, callsA))
			valueB = root.Values.Value(&root.Config.B, grammarFuzzFormSelectionCodec("B", b, failure, callsB))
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
	fixture := grammarFuzzFormSelectionFixture{
		app:      app,
		valueAID: valueAID,
		valueBID: valueBID,
		callsA:   callsA,
		callsB:   callsB,
		failure:  failure,
	}
	return fixture
}

func inspectionResolvedText(inspection cli.Inspection, id cli.ValueID) bool {
	value, ok := inspection.Values[id]
	return ok && value.State == cli.ResolutionStateResolved && value.Representation != nil
}

func argumentFormForDestination(t *testing.T, inspection cli.Inspection, destination cli.ValueID) cli.ArgumentFormID {
	t.Helper()
	var matched cli.ArgumentFormID
	for formID, form := range inspection.ArgumentForms {
		for _, termID := range form.Terms {
			term, ok := inspection.ArgumentTerms[termID]
			if !ok || term.Destination != destination {
				continue
			}
			if matched != cli.ArgumentFormID(0) && matched != formID {
				t.Fatalf("destination %v appears in multiple argument forms: %v and %v", destination, matched, formID)
			}
			matched = formID
		}
	}
	if matched == cli.ArgumentFormID(0) {
		t.Fatalf("destination %v has no argument-form term in inspection", destination)
	}
	return matched
}

func boundedFuzzToken(value string) string {
	if len(value) > 24 {
		value = value[:24]
	}
	return value
}

func positionalFuzzToken(value string) string {
	value = boundedFuzzToken(value)
	if strings.HasPrefix(value, "-") {
		return "value" + value
	}
	return value
}

func fuzzNameSuffix(value string) string {
	var b strings.Builder
	for _, r := range boundedFuzzToken(value) {
		if r >= 'A' && r <= 'Z' {
			r = r - 'A' + 'a'
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
		if b.Len() >= 8 {
			break
		}
	}
	if b.Len() == 0 {
		return "x"
	}
	return b.String()
}

func inspectSnapshot(t *testing.T, app cli.Application, args ...string) (cli.Inspection, error) {
	t.Helper()
	request := cli.InspectionRequest{
		Args: args,
	}
	return clitest.Inspect(t.Context(), app, request).Inspection() //nolint:wrapcheck // Preserve the exact public operation error for property assertions.
}

func argumentTermByName(t *testing.T, inspection cli.Inspection, name string) cli.ArgumentTermInspection {
	t.Helper()
	for _, term := range inspection.ArgumentTerms {
		if term.Name == name {
			return term
		}
	}
	t.Fatalf("argument term %q not found", name)
	return cli.ArgumentTermInspection{}
}

// FuzzPositionalAllocationAndFormProperties extends positional allocation and form selection across bounded payload spellings.
//
// Input domain: arbitrary strings normalized to bounded non-flag positional tokens and derived literal names.
// Property: greedy/minimal allocation, ambiguity, bounded cardinality, and literal-form selection depend on declared grammar rather than payload spelling.
// Fuzz value: the same structural grammar crosses many lexical payloads and generated literal identities that deterministic examples cannot enumerate usefully.
// Violation: payload text changes allocation preference, ambiguity, arity enforcement, or selected literal form.
// Mandatory seeds: "x", empty, and "tail".
func FuzzPositionalAllocationAndFormProperties(f *testing.F) {
	type allocationConfig struct{ First, Second []string }
	definition := cli.Definition[allocationConfig]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[allocationConfig]) {
			root.Dialect.FlagOrder(cli.FlagOrderBeforeArguments)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[allocationConfig]) {
				form.Strings(&form.Config.First, "first", cli.Count.Optional()).Greedy()
				form.Strings(&form.Config.Second, "second", cli.Count.Optional())
			})
		},
	}
	greedy := clitest.Compile(f, definition)
	definitionUnderTest := cli.Definition[allocationConfig]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[allocationConfig]) {
			root.Dialect.FlagOrder(cli.FlagOrderBeforeArguments)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[allocationConfig]) {
				form.Strings(&form.Config.First, "first", cli.Count.Optional()).Minimal()
				form.Strings(&form.Config.Second, "second", cli.Count.Optional())
			})
		},
	}
	minimal := clitest.Compile(f, definitionUnderTest)
	definitionUnderTest2 := cli.Definition[allocationConfig]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[allocationConfig]) {
			root.Dialect.FlagOrder(cli.FlagOrderBeforeArguments)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[allocationConfig]) {
				form.Strings(&form.Config.First, "first", cli.Count.ZeroOrMore())
				form.Strings(&form.Config.Second, "second", cli.Count.ZeroOrMore())
			})
		},
	}
	ambiguous := clitest.Compile(f, definitionUnderTest2)
	type boundedConfig struct{ Values []string }
	definitionUnderTest3 := cli.Definition[boundedConfig]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[boundedConfig]) {
			root.Dialect.FlagOrder(cli.FlagOrderBeforeArguments)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[boundedConfig]) {
				form.Strings(&form.Config.Values, "value", cli.Count.Between(0, 2))
			})
		},
	}
	bounded := clitest.Compile(f, definitionUnderTest3)
	f.Add("x")
	f.Add("")
	f.Add("tail")
	f.Fuzz(func(t *testing.T, raw string) {
		payload := positionalFuzzToken(raw)
		gi, err := inspectSnapshot(t, greedy, payload)
		if err != nil {
			t.Fatalf("greedy inspect: %v", err)
		}
		mi, err := inspectSnapshot(t, minimal, payload)
		if err != nil {
			t.Fatalf("minimal inspect: %v", err)
		}
		if got := len(argumentTermByName(t, gi, "first").InputOrigins); got != 1 {
			t.Fatalf("greedy first origins=%d, want 1", got)
		}
		if got := len(argumentTermByName(t, mi, "first").InputOrigins); got != 0 {
			t.Fatalf("minimal first origins=%d, want 0", got)
		}
		ai, aerr := inspectSnapshot(t, ambiguous, payload)
		if aerr == nil {
			t.Fatalf("ambiguous allocation accepted: %#v", ai)
		}
		clitest.Diagnostics(aerr).Require(t, clitest.Diagnostic(cli.DiagnosticAmbiguousArgumentForm).Present())
		if len(ai.Tokens) != 1 || ai.Tokens[0].Role != cli.TokenRoleUnknown {
			t.Fatalf("ambiguous token ownership=%#v", ai.Tokens)
		}
		bi, err := inspectSnapshot(t, bounded, payload, payload)
		if err != nil {
			t.Fatalf("bounded two rejected: status=%v err=%v", bi.Status, err)
		}
		oi, oerr := inspectSnapshot(t, bounded, payload, payload, payload)
		if oerr == nil {
			t.Fatalf("bounded overflow accepted: %#v", oi)
		}
		clitest.Diagnostics(oerr).Require(t, clitest.Diagnostic(cli.DiagnosticUnexpectedArgument).Present())

		firstLiteral := "alpha" + fuzzNameSuffix(payload)
		secondLiteral := "beta" + fuzzNameSuffix(payload)
		definition := cli.Definition[struct{}]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[struct{}]) {
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[struct{}]) { form.Literal(firstLiteral) })
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[struct{}]) { form.Literal(secondLiteral) })
			},
		}
		formApp := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), formApp, cli.InspectionRequest{
			Args: []string{firstLiteral},
		}).Require(t, clitest.RootCommand().ArgumentFormAt(0).Selected())
		clitest.Inspect(t.Context(), formApp, cli.InspectionRequest{
			Args: []string{secondLiteral},
		}).Require(t, clitest.RootCommand().ArgumentFormAt(1).Selected())
	})
}

func grammarDataFuzzToken(value string) string {
	value = boundedFuzzToken(value)
	var b strings.Builder
	b.WriteByte('v')
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// FuzzPositionalOwnershipAcrossRemainderAndEndOfOptions extends positional ownership across remainder and end-of-options boundaries.
//
// Input domain: arbitrary strings normalized to bounded ASCII positional payloads.
// Property: remainder ownership suppresses later command/action recognition, while end-of-options and positional allocation keep following tokens positional.
// Fuzz value: varied payload spellings probe lexical collisions with command/action-shaped text beyond fixed examples.
// Violation: a positional/remainder token is reinterpreted as command, action, flag, or another owner.
// Mandatory seeds: "value", empty, "MiXeD", and "a,b,,c".
func FuzzPositionalOwnershipAcrossRemainderAndEndOfOptions(f *testing.F) {
	type remainderConfig struct {
		Rest []string
		Pos  []string
	}
	definition := cli.Definition[remainderConfig]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[remainderConfig]) {
			root.Dialect.FlagOrder(cli.FlagOrderBeforeArguments)
			root.Subcommands.Command(cli.Command[remainderConfig]{
				Name: "child",
			})
			rest := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[remainderConfig]) {
				form.Remainder(rest, "rest", cli.Count.ZeroOrMore())
			})
		},
	}
	remainderApp := clitest.Compile(f, definition)
	appDefinition := cli.Definition[remainderConfig]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[remainderConfig]) {
			root.Dialect.FlagOrder(cli.FlagOrderBeforeArguments)
			root.Subcommands.Command(cli.Command[remainderConfig]{
				Name: "child",
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[remainderConfig]) {
				form.Strings(&form.Config.Pos, "arg", cli.Count.Between(1, 2))
			})
		},
	}
	positionalApp := clitest.Compile(f, appDefinition)
	f.Add("value")
	f.Add("")
	f.Add("MiXeD")
	f.Add("a,b,,c")
	f.Fuzz(func(t *testing.T, raw string) {
		payload := grammarDataFuzzToken(raw)
		clitest.Inspect(t.Context(), remainderApp, cli.InspectionRequest{
			Args: []string{payload, "child", "--help"},
		}).Require(t,
			clitest.SelectionPathExactly(clitest.RootCommand()),
			clitest.TokenAt(0).Role(cli.TokenRoleRemainder),
			clitest.TokenAt(1).Role(cli.TokenRoleRemainder),
			clitest.TokenAt(2).Role(cli.TokenRoleRemainder),
		)
		clitest.Inspect(t.Context(), positionalApp, cli.InspectionRequest{
			Args: []string{"--", payload},
		}).Require(t,
			clitest.TokenAt(0).Role(cli.TokenRoleEndOfOptions),
			clitest.TokenAt(1).Role(cli.TokenRolePositional),
		)
		if payload != "child" {
			clitest.Inspect(t.Context(), positionalApp, cli.InspectionRequest{
				Args: []string{payload, "child"},
			}).Require(t,
				clitest.SelectionPathExactly(clitest.RootCommand()),
				clitest.TokenAt(0).Role(cli.TokenRolePositional),
				clitest.TokenAt(1).Role(cli.TokenRolePositional),
			)
		}
	})
}

// FuzzVariableOccurrenceTerminatorMinimum extends terminated variable-occurrence parsing across bounded payload spellings.
//
// Input domain: arbitrary strings normalized to bounded ASCII values inside one terminated flag occurrence.
// Property: the terminator cannot close an occurrence below its minimum value count, but closes the occurrence once the minimum is satisfied without consuming the next flag.
// Fuzz value: arbitrary value spellings probe terminator/value ownership without relying on one representative payload.
// Violation: an underfilled occurrence closes, a valid occurrence rejects, or the following flag is consumed.
// Mandatory seeds: "value", empty, "MiXeD", and "a,b,,c".
func FuzzVariableOccurrenceTerminatorMinimum(f *testing.F) {
	type config struct {
		Items   []string
		Verbose bool
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
			root.Flags.Strings(&root.Config.Items).
				Occurrences(cli.Count.Between(0, 2)).
				ValuesPerOccurrence(cli.Count.Between(2, 3)).
				TerminatedBy(";").
				Long("item").
				ValueForms(cli.FlagValueFormSeparate)
			root.Flags.Bool(&root.Config.Verbose).Long("verbose")
		},
	}
	app := clitest.Compile(f, definition)
	f.Add("value")
	f.Add("")
	f.Add("MiXeD")
	f.Add("a,b,,c")
	f.Fuzz(func(t *testing.T, raw string) {
		payload := grammarDataFuzzToken(raw)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--item", payload, ";", "--verbose"},
		}).Require(t,
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticMissingValue).Present()),
			clitest.TokenAt(3).Role(cli.TokenRoleFlag),
		)
		request := cli.InspectionRequest{
			Args: []string{"--item", payload, payload, ";"},
		}
		closed := clitest.Inspect(t.Context(), app, request)
		if _, err := closed.Inspection(); err != nil {
			t.Fatalf("closed variable occurrence rejected: %v", err)
		}
	})
}

// FuzzNegativeNumberHyphenOwnership extends negative-number hyphen ownership across bounded invalid hyphen spellings.
//
// Input domain: arbitrary strings normalized into one valid negative integer and one nonnumeric hyphen-prefixed value.
// Property: declared negative numbers are accepted as flag values, while other hyphen-prefixed spellings remain outside that value language.
// Fuzz value: varied invalid hyphen spellings exercise the lexical frontier between numeric values and flag-like tokens.
// Violation: a valid negative number is rejected or a nonnumeric hyphen spelling is consumed as the value.
// Mandatory seeds: "value", empty, "MiXeD", and "a,b,,c".
func FuzzNegativeNumberHyphenOwnership(f *testing.F) {
	type config struct{ Number int }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
			root.Flags.Int(&root.Config.Number).
				HyphenValues(cli.HyphenValueNegativeNumbers).
				Long("number").
				ValueForms(cli.FlagValueFormSeparate)
		},
	}
	app := clitest.Compile(f, definition)
	f.Add("value")
	f.Add("")
	f.Add("MiXeD")
	f.Add("a,b,,c")
	f.Fuzz(func(t *testing.T, raw string) {
		payload := grammarDataFuzzToken(raw)
		number := "-" + string(rune('1'+len(payload)%8))
		if _, err := inspectSnapshot(t, app, "--number", number); err != nil {
			t.Fatalf("negative number rejected: %v", err)
		}
		bad := "-" + fuzzNameSuffix(payload) + "x"
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--number", bad},
		}).Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticMissingValue).Present()))
	})
}
