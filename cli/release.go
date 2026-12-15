package cli

import "cmp"

// Release attaches lifecycle to this exact flag-spelling declaration and returns the declaration
// for continued fluent authoring; lifecycle belongs to the declaration rather than the destination
// or replacement relation.
func (d FlagSpellingDeclaration[C, T]) Release(lifecycle ReleaseLifecycle) FlagSpellingDeclaration[C, T] {
	return configureFlagSpellingRelease(d, lifecycle)
}

// Release attaches lifecycle to this exact environment-input declaration and returns it for
// continued fluent authoring; lifecycle does not alter environment provenance or destination
// identity.
func (d EnvironmentInputDeclaration[C, T]) Release(lifecycle ReleaseLifecycle) EnvironmentInputDeclaration[C, T] {
	stageEnvironmentLifecycle(d.state, d.producer, lifecycle)
	return d
}

// Release attaches lifecycle to this prefix environment-input declaration.
func (d EnvironmentPrefixDeclaration[C, K, V]) Release(lifecycle ReleaseLifecycle) EnvironmentPrefixDeclaration[C, K, V] {
	stageEnvironmentLifecycle(d.state, d.producer, lifecycle)
	return d
}

// Release attaches lifecycle to this exact argument-form declaration and returns it for continued
// fluent authoring.
func (d ArgumentFormDeclaration[C]) Release(lifecycle ReleaseLifecycle) ArgumentFormDeclaration[C] {
	stageArgumentFormLifecycle(d.state, d.form, lifecycle)
	return d
}

// Release attaches lifecycle to this exact argument-literal declaration and returns it for
// continued fluent authoring.
func (d ArgumentLiteralDeclaration[C]) Release(lifecycle ReleaseLifecycle) ArgumentLiteralDeclaration[C] {
	stageArgumentTermLifecycle(d.state, d.term, lifecycle)
	return d
}

// Release attaches lifecycle to this exact finite-domain value declaration and returns it for
// continued fluent authoring.
func (d DomainValueDeclaration[T]) Release(lifecycle ReleaseLifecycle) DomainValueDeclaration[T] {
	d.use(func(_ *valueDomainState, entry *valueDomainEntry) { entry.lifecycle = lifecycle })
	return d
}

// Release attaches lifecycle to this exact finite-domain alias declaration and returns it for
// continued fluent authoring.
func (d DomainAliasDeclaration[T]) Release(lifecycle ReleaseLifecycle) DomainAliasDeclaration[T] {
	d.use(func(_ *valueDomainState, entry *valueDomainEntry) { entry.lifecycle = lifecycle })
	return d
}

// ReleaseScheme is the immutable reusable application authority for comparing release identifiers.
// Its zero value means lifecycle comparison is unavailable.
type ReleaseScheme struct {
	_     [0]func()
	state *releaseSchemeImpl
}

type releaseSchemes struct{}

// Release provides constructors for application release-comparison schemes.
var Release releaseSchemes

// SemVer returns a release scheme using strict semantic-version precedence; build metadata does not
// affect precedence and invalid versions are rejected when the scheme is validated.
func (releaseSchemes) SemVer(current string) ReleaseScheme {
	return compileSemVerReleaseScheme(current)
}

// Ordered returns a finite release scheme whose first argument is the current release and whose
// remaining arguments define the complete strict order by list position, not lexical comparison.
// The caller-owned order slice is copied.
func (releaseSchemes) Ordered(current string, order ...string) ReleaseScheme {
	return compileOrderedReleaseScheme(current, order)
}

// ReleaseLifecycle declares introduction, deprecation, and removal boundaries on one exact
// declaration. Reason is ordinary source-first localizable text and replacement identity is a
// separate relationship.
type ReleaseLifecycle struct {
	IntroducedIn string
	DeprecatedIn string
	RemovedIn    string
	Reason       string
}

// LifecycleState is the evaluated state of one declaration at a release selected by the applicable
// ReleaseScheme.
type LifecycleState uint8

const (
	// LifecycleStateUnknown means no evaluated lifecycle state is available.
	LifecycleStateUnknown LifecycleState = iota
	// LifecycleStateNotIntroduced applies before the declaration's IntroducedIn boundary.
	LifecycleStateNotIntroduced
	// LifecycleStateCurrent applies after introduction and before deprecation or removal.
	LifecycleStateCurrent
	// LifecycleStateDeprecated applies at or after DeprecatedIn and before RemovedIn.
	LifecycleStateDeprecated
	// LifecycleStateRemoved applies at or after RemovedIn.
	LifecycleStateRemoved
)

type releaseSchemeKind uint8

const (
	releaseSchemeInvalid releaseSchemeKind = iota
	releaseSchemeSemVer
	releaseSchemeOrdered
)

type releaseSchemeImpl struct {
	kind    releaseSchemeKind
	current string
	order   []string
	index   map[string]int
}

func compileSemVerReleaseScheme(current string) ReleaseScheme {
	impl := &releaseSchemeImpl{
		kind:    releaseSchemeSemVer,
		current: current,
	}
	scheme := ReleaseScheme{
		state: impl,
	}
	return scheme
}

func compileOrderedReleaseScheme(current string, order []string) ReleaseScheme {
	impl := &releaseSchemeImpl{
		kind:    releaseSchemeOrdered,
		current: current,
		order:   append([]string(nil), order...),
	}
	scheme := ReleaseScheme{
		state: impl,
	}
	return scheme
}

func compileRelease(scheme ReleaseScheme) (ReleaseScheme, error) {
	if scheme.state == nil {
		return ReleaseScheme{}, nil
	}

	switch scheme.state.kind {
	case releaseSchemeSemVer:
		if _, ok := parseSemVer(scheme.state.current); !ok {
			return ReleaseScheme{}, errInvalidReleaseScheme
		}

		impl := &releaseSchemeImpl{
			kind:    releaseSchemeSemVer,
			current: scheme.state.current,
		}
		releaseScheme := ReleaseScheme{
			state: impl,
		}
		return releaseScheme, nil

	case releaseSchemeOrdered:
		current := scheme.state.current
		order := append([]string(nil), scheme.state.order...)
		if current == "" {
			return ReleaseScheme{}, errInvalidReleaseScheme
		}
		if len(order) == 0 {
			return ReleaseScheme{}, errInvalidReleaseScheme
		}

		index := make(map[string]int, len(order))
		for position, release := range order {
			if release == "" {
				return ReleaseScheme{}, errInvalidReleaseScheme
			}
			if _, duplicate := index[release]; duplicate {
				return ReleaseScheme{}, errInvalidReleaseScheme
			}
			index[release] = position
		}
		if _, ok := index[current]; !ok {
			return ReleaseScheme{}, errInvalidReleaseScheme
		}

		impl := &releaseSchemeImpl{
			kind:    releaseSchemeOrdered,
			current: current,
			order:   order,
			index:   index,
		}
		releaseScheme := ReleaseScheme{
			state: impl,
		}
		return releaseScheme, nil

	default:
		return ReleaseScheme{}, errInvalidReleaseScheme
	}
}

func (s ReleaseScheme) valid() bool {
	if s.state == nil {
		return false
	}
	return s.state.kind == releaseSchemeSemVer || s.state.kind == releaseSchemeOrdered
}

func (s ReleaseScheme) current() string {
	if !s.valid() {
		return ""
	}
	return s.state.current
}

func (s *releaseSchemeImpl) resolveOrder(release string) (releaseOrderValue, error) {
	if release == "" {
		return releaseOrderValue{}, errInvalidRelease
	}
	switch s.kind {
	case releaseSchemeSemVer:
		version, ok := parseSemVer(release)
		if !ok {
			return releaseOrderValue{}, errInvalidRelease
		}
		result := releaseOrderValue{
			version: version,
		}
		return result, nil
	case releaseSchemeOrdered:
		ordinal, ok := s.index[release]
		if !ok {
			return releaseOrderValue{}, errInvalidRelease
		}
		result := releaseOrderValue{
			ordinal: ordinal,
		}
		return result, nil
	default:
		return releaseOrderValue{}, errInvalidRelease
	}
}

func (s ReleaseScheme) compareOrder(left, right releaseOrderValue) int {
	switch s.state.kind {
	case releaseSchemeOrdered:
		return cmp.Compare(left.ordinal, right.ordinal)
	case releaseSchemeSemVer:
		return compareSemVer(left.version, right.version)
	default:
		return 0
	}
}

func (s ReleaseScheme) compare(left, right string) (int, error) {
	if !s.valid() {
		return 0, errInvalidRelease
	}
	leftOrder, err := s.state.resolveOrder(left)
	if err != nil {
		return 0, err
	}
	rightOrder, err := s.state.resolveOrder(right)
	if err != nil {
		return 0, err
	}
	return s.compareOrder(leftOrder, rightOrder), nil
}
