package clitest

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/abstractionsinc/commandment/cli"
)

// LocalizationPolicy configures the whole-application localization audit.
// RequireCompleteLocales permits normal locale fallback while requiring every
// known application source to resolve without source-text fallback;
// RequireExactLocales requires a direct translation in each canonical target
// locale. RuntimeSources adds exact application-owned strings that static
// declarations cannot reveal. The rejection fields optionally flag
// unreferenced translations and shared static sources, with AllowedSharedSources
// serving as the explicit exception set.
type LocalizationPolicy struct {
	// RequireCompleteLocales lists target locales that must resolve every known
	// application source without falling back to source text; normal locale fallback
	// remains allowed.
	RequireCompleteLocales []cli.Locale
	// RequireExactLocales lists canonical target locales that must contain a direct
	// translation for every known application source.
	RequireExactLocales []cli.Locale

	// RuntimeSources adds exact application-owned source strings that are not
	// statically discoverable. Entries must be unique, nonempty, valid UTF-8, and
	// absent from the static source inventory.
	RuntimeSources []string

	// RejectUnreferencedTranslations reports translations whose source is absent
	// from the combined static and RuntimeSources inventory.
	RejectUnreferencedTranslations bool
	// RejectSharedSources reports static source strings used by more than one
	// presentation slot unless allowed by AllowedSharedSources.
	RejectSharedSources bool
	// AllowedSharedSources lists currently shared static source strings exempted
	// from RejectSharedSources. Naming a source that is not currently shared is
	// itself an audit issue.
	AllowedSharedSources []string
}

// LocalizationExactly returns a Schema expectation that checks the complete
// public static localization snapshot. It snapshots expected so later caller
// mutation cannot change expectation evaluation.
func LocalizationExactly(expected cli.Localization) SchemaExpectation {
	expected = snapshotLocalization(expected)
	expectation := localizationSchema{
		expected: expected,
	}
	return expectation
}

// RequireLocalization audits app against policy using Commandment's public
// localization artifacts. It counts every discovered issue and reports the
// bounded ordered prefix through t. It marks itself as a testing helper and
// does not introduce a localization-specific
// application operation or alternate localization semantics.
func RequireLocalization(t testing.TB, app cli.Application, policy LocalizationPolicy) {
	t.Helper()
	outcomes := auditLocalization(app, policy)
	reportFailures(t, outcomes)
}

type localizationSchema struct{ expected cli.Localization }

// A key identifies a known source. Its positive count is the number of
// static presentation slots; zero identifies an admitted runtime source.
type localizationSourceInventory map[string]int

type effectiveLocale struct{ locale cli.Locale }

func compareLocalization(expected, actual cli.Localization) evaluationField {
	if actual.DefaultLocale != expected.DefaultLocale {
		subject := evaluationText("source locale")
		return subjectNamed(subject, string(actual.DefaultLocale))
	}
	if len(actual.Bundles) != len(expected.Bundles) {
		text := fmt.Sprintf("%d bundles", len(actual.Bundles))
		return evaluationText(text)
	}
	for i := range expected.Bundles {
		want, got := expected.Bundles[i], actual.Bundles[i]
		if got.Locale != want.Locale {
			return localizationBundleSubject(i, got.Locale)
		}
		if len(got.Translations) != len(want.Translations) {
			bundle := localizationBundleSubject(i, got.Locale)
			text := fmt.Sprintf("has %d translations", len(got.Translations))
			detail := evaluationText(text)
			return qualifySubject(bundle, detail)
		}
		// Map iteration is unordered. Retain only the lexically first
		// difference, which is the same witness as a sorted traversal.
		var first string
		var differs bool
		for source, wantTarget := range want.Translations {
			gotTarget, ok := got.Translations[source]
			if ok && gotTarget == wantTarget {
				continue
			}
			if differs && source >= first {
				continue
			}
			first, differs = source, true
		}
		if differs {
			bundle := localizationBundleSubject(i, got.Locale)
			gotTarget, ok := got.Translations[first]
			if !ok {
				name := evaluationText("missing source")
				missing := subjectNamed(name, first)
				return qualifySubject(bundle, missing)
			}
			sourceName := evaluationText("source")
			source := subjectNamed(sourceName, first)
			targetName := evaluationText("target")
			target := subjectNamed(targetName, gotTarget)
			sourceTarget := qualifySubject(source, target)
			return qualifySubject(bundle, sourceTarget)
		}
	}
	return nil
}

func localizationBundleSubject(index int, locale cli.Locale) evaluationField {
	text := fmt.Sprintf("bundle[%d] locale", index)
	subject := evaluationText(text)
	return subjectNamed(subject, string(locale))
}

func formatLocalization(localization cli.Localization) evaluationField {
	source := evaluationText("source locale")
	locale := subjectNamed(source, string(localization.DefaultLocale))
	text := fmt.Sprintf("with %d bundles", len(localization.Bundles))
	bundles := evaluationText(text)
	return qualifySubject(locale, bundles)
}

func auditLocalization(app cli.Application, policy LocalizationPolicy) evaluationSummary {
	schema := app.Schema()
	inventory := collectLocalizationSources(schema)
	var outcomes evaluationSummary
	addIssue := func(issue evaluationField) {
		subject := evaluationText("localization")
		expected := evaluationText("policy satisfied")
		outcome := disprovedResult(subject, expected, issue)
		outcomes.add(outcome)
	}
	for i, source := range policy.RuntimeSources {
		if source == "" {
			text := fmt.Sprintf("RuntimeSources[%d] is empty", i)
			detail := evaluationText(text)
			addIssue(detail)
			continue
		}
		if !utf8.ValidString(source) {
			text := fmt.Sprintf("RuntimeSources[%d] is not valid UTF-8", i)
			detail := evaluationText(text)
			addIssue(detail)
			continue
		}
		count, exists := inventory[source]
		if count != 0 {
			noun := evaluationText("runtime source")
			base := subjectNamed(noun, source)
			member := evaluationText("is already statically discoverable")
			detail := qualifySubject(base, member)
			addIssue(detail)
			continue
		}
		if exists {
			noun := evaluationText("runtime source")
			base := subjectNamed(noun, source)
			member := evaluationText("is duplicated")
			detail := qualifySubject(base, member)
			addIssue(detail)
			continue
		}
		inventory[source] = 0
	}

	bundles := make(map[string]cli.Translations, len(schema.Localization.Bundles))
	for _, bundle := range schema.Localization.Bundles {
		bundles[string(bundle.Locale)] = bundle.Translations
	}
	sourceLocale := string(schema.Localization.DefaultLocale)

	for _, requested := range policy.RequireCompleteLocales {
		canonical, valid := canonicalAuditLocale(app, requested)
		if !valid {
			noun := evaluationText("required complete locale")
			base := subjectNamed(noun, string(requested))
			member := evaluationText("is invalid")
			detail := qualifySubject(base, member)
			addIssue(detail)
			continue
		}
		missing := missingCompleteSources(canonical, sourceLocale, bundles, inventory)
		if len(missing) != 0 {
			missingTranslations := stringsField(missing)
			missingDetail := withDetail("is incomplete; missing translations for ", missingTranslations)
			name := evaluationText("locale")
			parent := subjectNamed(name, canonical)
			issue := qualifySubject(parent, missingDetail)
			addIssue(issue)
		}
	}

	for _, requested := range policy.RequireExactLocales {
		canonical, valid := canonicalAuditLocale(app, requested)
		if !valid {
			noun := evaluationText("required exact locale")
			base := subjectNamed(noun, string(requested))
			member := evaluationText("is invalid")
			detail := qualifySubject(base, member)
			addIssue(detail)
			continue
		}
		if canonical == sourceLocale && canonical != "" {
			noun := evaluationText("source locale")
			base := subjectNamed(noun, canonical)
			member := evaluationText("cannot be required as an exact target locale")
			detail := qualifySubject(base, member)
			addIssue(detail)
			continue
		}
		translations := bundles[canonical]
		missing := missingDirectSources(translations, inventory)
		if len(missing) != 0 {
			missingTranslations := stringsField(missing)
			missingDetail := withDetail("is not exact; missing direct translations for ", missingTranslations)
			name := evaluationText("locale")
			parent := subjectNamed(name, canonical)
			issue := qualifySubject(parent, missingDetail)
			addIssue(issue)
		}
	}

	if policy.RejectUnreferencedTranslations {
		type unreferencedTranslation struct{ locale, source string }
		var unreferenced []unreferencedTranslation
		for locale, translations := range bundles {
			for source := range translations {
				if _, ok := inventory[source]; !ok {
					item := unreferencedTranslation{
						locale: locale,
						source: source,
					}
					unreferenced = append(unreferenced, item)
				}
			}
		}
		compare := func(a, b unreferencedTranslation) int {
			order := cmp.Compare(a.locale, b.locale)
			if order != 0 {
				return order
			}
			return cmp.Compare(a.source, b.source)
		}
		slices.SortFunc(unreferenced, compare)
		for _, item := range unreferenced {
			noun := evaluationText("locale")
			base := subjectNamed(noun, item.locale)
			propertyName := evaluationText("contains unreferenced translation")
			member := subjectNamed(propertyName, item.source)
			detail := qualifySubject(base, member)
			addIssue(detail)
		}
	}

	allowed := make(map[string]struct{}, len(policy.AllowedSharedSources))
	for _, source := range policy.AllowedSharedSources {
		if inventory[source] <= 1 {
			noun := evaluationText("allowed shared source")
			base := subjectNamed(noun, source)
			member := evaluationText("is not currently shared")
			detail := qualifySubject(base, member)
			addIssue(detail)
			continue
		}
		allowed[source] = struct{}{}
	}
	if policy.RejectSharedSources {
		var rejected []string
		for source, count := range inventory {
			if _, ok := allowed[source]; count > 1 && !ok {
				rejected = append(rejected, source)
			}
		}
		slices.Sort(rejected)
		for _, source := range rejected {
			noun := evaluationText("source")
			base := subjectNamed(noun, source)
			text := fmt.Sprintf("is shared by %d static presentation slots", inventory[source])
			member := evaluationText(text)
			detail := qualifySubject(base, member)
			addIssue(detail)
		}
	}
	return outcomes
}

func collectLocalizationSources(schema cli.Schema) localizationSourceInventory {
	inventory := make(localizationSourceInventory)
	for _, command := range schema.Commands {
		if command.Origin != cli.DeclarationOriginApplication {
			continue
		}
		inventory.addDescription(command.Description)
		inventory.addExamples(command.Examples)
		for _, group := range command.Help.CommandGroups {
			if group.Kind == cli.HelpGroupDeclared {
				inventory.add(group.Title)
			}
		}
		for _, group := range command.Help.FlagGroups {
			if group.Kind == cli.HelpGroupDeclared {
				inventory.add(group.Title)
			}
		}
		for _, advisory := range command.Advisories {
			if advisory.Origin != cli.DeclarationOriginApplication {
				continue
			}
			inventory.add(advisory.Message)
			inventory.add(advisory.Reason)
			inventory.add(advisory.Hint)
		}
	}
	for _, entry := range schema.CommandEntries {
		if entry.Origin != cli.DeclarationOriginApplication {
			continue
		}
		// Canonical command presentation is stored on CommandSchema as the
		// canonical source slot. The canonical entry repeats that presentation
		// for entry projection and must not become a second localization owner.
		if entry.Kind != cli.CommandEntryCanonical {
			inventory.addDescription(entry.Description)
			inventory.addExamples(entry.Examples)
		}
		inventory.addRelease(entry.Release)
	}
	for _, entry := range schema.ActionEntries {
		if entry.Origin != cli.DeclarationOriginApplication {
			continue
		}
		inventory.addDescription(entry.Description)
		inventory.addRelease(entry.Release)
	}
	for _, flag := range schema.Flags {
		if flag.Origin != cli.DeclarationOriginApplication {
			continue
		}
		inventory.add(flag.Description)
		inventory.addRelease(flag.Release)
	}
	for _, spelling := range schema.FlagSpellings {
		if spelling.Origin == cli.DeclarationOriginApplication {
			inventory.addRelease(spelling.Release)
		}
	}
	for _, form := range schema.ArgumentForms {
		if form.Origin == cli.DeclarationOriginApplication {
			inventory.addRelease(form.Release)
		}
	}
	for _, term := range schema.ArgumentTerms {
		if term.Origin != cli.DeclarationOriginApplication {
			continue
		}
		inventory.add(term.Description)
		inventory.addRelease(term.Release)
	}
	for _, input := range schema.EnvironmentInputs {
		if input.Origin == cli.DeclarationOriginApplication {
			inventory.addRelease(input.Release)
		}
	}
	for _, entry := range schema.ValueDomainEntries {
		if entry.Origin != cli.DeclarationOriginApplication {
			continue
		}
		inventory.addDescription(entry.Description)
		inventory.addRelease(entry.Release)
	}
	for _, policy := range schema.SignalPolicies {
		if policy.Origin == cli.DeclarationOriginApplication {
			inventory.add(policy.Hint)
		}
	}
	return inventory
}

func canonicalAuditLocale(app cli.Application, locale cli.Locale) (string, bool) {
	options := cli.ReferenceOptions{
		Locale:     locale,
		Visibility: cli.ReferenceVisibilityAll,
		Order:      cli.ReferenceOrderDeclaration,
	}
	reference, err := app.Reference(options)
	if err != nil {
		return "", false
	}
	return string(reference.Locale), true
}

func missingCompleteSources(locale, sourceLocale string, bundles map[string]cli.Translations, sources localizationSourceInventory) []string {
	if locale == sourceLocale && locale != "" {
		return nil
	}
	parents := canonicalLocaleParents(locale)
	var missing []string
	for source := range sources {
		var translated bool
		for _, parent := range parents {
			if parent == sourceLocale && sourceLocale != "" {
				break
			}
			if translations := bundles[parent]; translations != nil {
				if _, ok := translations[source]; ok {
					translated = true
					break
				}
			}
		}
		if !translated {
			missing = append(missing, source)
		}
	}
	slices.Sort(missing)
	return missing
}

func missingDirectSources(translations cli.Translations, sources localizationSourceInventory) []string {
	var missing []string
	for source := range sources {
		if _, ok := translations[source]; !ok {
			missing = append(missing, source)
		}
	}
	slices.Sort(missing)
	return missing
}

// canonicalLocaleParents operates only on the canonical effective locale
// returned by the public Reference operation. It removes lookup-irrelevant
// extension/private-use suffixes and then walks the structural BCP-47 parent
// chain without inventing sibling-region fallback. Extended language subtags
// remain part of the base language identity.
func canonicalLocaleParents(locale string) []string {
	if locale == "" || locale == "C" || locale == "POSIX" {
		return nil
	}
	parts := strings.Split(locale, "-")
	baseEnd := len(parts)
	for index := 1; index < len(parts); index++ {
		if len(parts[index]) == 1 {
			baseEnd = index
			break
		}
	}
	parts = parts[:baseEnd]
	const extlangLength = 3
	minimum := 1
	if len(parts[0]) <= extlangLength {
		for minimum < len(parts) && minimum <= extlangLength {
			part := parts[minimum]
			if len(part) != extlangLength {
				break
			}
			if !asciiLetters(part) {
				break
			}
			minimum++
		}
	}
	parents := make([]string, len(parts)-minimum+1)
	for index := range parents {
		end := len(parts) - index
		parents[index] = strings.Join(parts[:end], "-")
	}
	return parents
}

func asciiLetters(value string) bool {
	for i := range len(value) {
		if (value[i] < 'A' || value[i] > 'Z') && (value[i] < 'a' || value[i] > 'z') {
			return false
		}
	}
	return value != ""
}

func (localizationSchema) schemaExpectation() {}

func (e localizationSchema) evaluateSchema(s *cli.Schema) evaluationResult {
	subject := evaluationText("schema localization")
	if s == nil {
		expected := evaluationText("complete localization snapshot")
		actual := evaluationText("schema is nil")
		return disprovedResult(subject, expected, actual)
	}
	if actual := compareLocalization(e.expected, s.Localization); actual != nil {
		expected := formatLocalization(e.expected)
		return disprovedResult(subject, expected, actual)
	}
	return provedResult
}

func (e localizationSchema) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (i localizationSourceInventory) add(source string) {
	if source != "" {
		i[source]++
	}
}

func (i localizationSourceInventory) addDescription(description cli.Description) {
	i.add(description.Short)
	i.add(description.Long)
}

func (i localizationSourceInventory) addExamples(examples []cli.Example) {
	for _, example := range examples {
		i.add(example.Description)
	}
}

func (i localizationSourceInventory) addRelease(release cli.ReleaseLifecycle) {
	i.add(release.Reason)
}

// EffectiveLocale checks the authoritative effective locale on each operation to which
// the returned expectation is applicable.
func EffectiveLocale(locale cli.Locale) EffectiveLocaleExpectation {
	value := effectiveLocale{
		locale: locale,
	}
	return value
}

func compareLocale(subject string, expected, actual cli.Locale) evaluationResult {
	if actual == expected {
		return provedResult
	}
	label := evaluationText(subject)
	requirement := quotedTextField(expected)
	detail := quotedTextField(actual)
	return disprovedResult(label, requirement, detail)
}

func (effectiveLocale) referenceExpectation() {}

func (effectiveLocale) inspectionExpectation() {}

func (effectiveLocale) completionExpectation() {}

func (effectiveLocale) helpPresentationExpectation() {}

func (e effectiveLocale) evaluateReference(reference cli.Reference) evaluationResult {
	return compareLocale("reference locale", e.locale, reference.Locale)
}

func (e effectiveLocale) evaluateInspection(inspection cli.Inspection) evaluationResult {
	return compareLocale("inspection locale", e.locale, inspection.Locale)
}

func (e effectiveLocale) evaluateCompletion(result cli.Completion) evaluationResult {
	return compareLocale("completion locale", e.locale, result.Locale)
}

func (e effectiveLocale) evaluateHelp(page cli.HelpPage) evaluationResult {
	return compareLocale("help locale", e.locale, page.Locale)
}

func (e effectiveLocale) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}
