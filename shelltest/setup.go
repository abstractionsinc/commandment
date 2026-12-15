package shelltest

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

// PrepareFunc declares provider-owned shell setup before the real shell starts.
type PrepareFunc func(Setup) error

// Setup is a callback-scoped declarative capability supplied to PrepareFunc. Its zero value is
// invalid. Setup values are noncomparable, must not be retained after PrepareFunc returns, and
// must not be used concurrently.
type Setup struct {
	_       [0]func()
	session *setupSession
}

type setupSession struct {
	mu   sync.Mutex
	uses sync.WaitGroup

	workspace   string
	executable  string
	version     string
	integration string
	reserved    []string

	plan    setupPlan
	failure error

	active bool
	inUse  bool
}

type setupPlan struct {
	boundary    completionBoundary
	files       []setupFile
	environment []setupEnvironment
	args        []string
}

type setupFile struct {
	name    string
	content string
}

type setupEnvironment struct {
	name  string
	value string
}

func runSetup(prepare PrepareFunc, workspace string, verified verifiedRuntime, generated generatedIntegration) (setupPlan, error) {
	reserved := []string{
		generated.helper,
		generated.bootstrap,
		generated.armMarker,
		frameworkInputFile,
		frameworkHistoryFile,
		frameworkStartupFile,
		boundaryDirectory,
	}
	session := &setupSession{
		workspace:   workspace,
		executable:  verified.executable,
		version:     verified.version,
		integration: generated.script,
		reserved:    reserved,
		active:      true,
	}

	setup := Setup{
		session: session,
	}
	var err error
	func() {
		defer session.close()
		err = prepare(setup)
	}()
	if err != nil {
		failure := &prepareError{
			cause: err,
		}
		return setupPlan{}, failure
	}
	if session.failure != nil {
		return setupPlan{}, session.failure
	}

	if session.plan.boundary.probe == "" {
		return setupPlan{}, errBoundaryRequired
	}
	return session.plan, nil
}

func (s *setupSession) close() {
	s.mu.Lock()
	crossedBoundary := s.inUse
	s.active = false
	s.mu.Unlock()

	s.uses.Wait()
	if crossedBoundary && s.failure == nil {
		s.failure = errSetupCrossedBoundary
	}
	s.integration = ""
	s.reserved = nil
}

// Executable returns the exact resolved executable used for both the version probe and the real shell process.
func (s Setup) Executable() string {
	session := s.acquire()
	defer session.release()
	return session.executable
}

// Version returns the verified semantic runtime version derived from the exact probe.
func (s Setup) Version() string {
	session := s.acquire()
	defer session.release()
	return session.version
}

// IntegrationFile declares materialization of the exact production-generated completion integration at name and returns its future absolute path.
func (s Setup) IntegrationFile(name string) string {
	session := s.acquire()
	defer session.release()
	return session.declareFile(name, session.integration)
}

// File declares one case-local test-owned text file and returns its future absolute path. The file is materialized only after PrepareFunc returns.
func (s Setup) File(name, contents string) string {
	session := s.acquire()
	defer session.release()
	if !utf8.ValidString(contents) {
		session.recordFailure(errInvalidFileText)
		return ""
	}
	return session.declareFile(name, contents)
}

// Env declares one shell-runtime environment binding. Repeating the same value is idempotent; a conflicting duplicate invalidates setup.
func (s Setup) Env(name, value string) {
	session := s.acquire()
	defer session.release()
	if !validEnvironmentName(name) {
		failure := &setupDeclarationError{
			condition: invalidSetupEnvironment,
			name:      name,
		}
		session.recordFailure(failure)
		return
	}
	if strings.IndexByte(value, 0) >= 0 {
		failure := &setupDeclarationError{
			condition: invalidSetupEnvironment,
			name:      name,
		}
		session.recordFailure(failure)
		return
	}
	key := environmentKey(name)
	for _, existing := range session.plan.environment {
		existingKey := environmentKey(existing.name)
		if existingKey != key {
			continue
		}
		if existing.value != value {
			failure := &setupDeclarationError{
				condition: conflictingSetupEnvironment,
				name:      name,
			}
			session.recordFailure(failure)
		}
		return
	}
	entry := setupEnvironment{
		name:  name,
		value: value,
	}
	session.plan.environment = append(session.plan.environment, entry)
}

// Args appends provider-owned shell startup arguments. It cannot replace argv[0].
func (s Setup) Args(args ...string) {
	session := s.acquire()
	defer session.release()
	for _, arg := range args {
		if strings.IndexByte(arg, 0) >= 0 {
			session.recordFailure(errStartupArgumentNUL)
			return
		}
	}
	session.plan.args = append(session.plan.args, args...)
}

// CompletionBoundary declares the required native editor probe and returns the
// future absolute path of the framework-owned gate executable. The probe must
// contain 1 to 64 bytes. Declare it exactly once during Prepare. Bind the probe
// to invoke the gate synchronously, without arguments, after the real completion
// action and rendering finish and before changing the presentation. The engine
// sends the probe, captures while the gate holds the editor, and releases it.
func (s Setup) CompletionBoundary(probe string) string {
	session := s.acquire()
	defer session.release()
	if len(probe) == 0 || len(probe) > boundaryProbeLimit {
		session.recordFailure(errInvalidBoundaryProbe)
		return ""
	}
	if session.plan.boundary.probe != "" {
		session.recordFailure(errDuplicateBoundary)
		return ""
	}
	var token [boundaryNonceSize]byte
	rand.Read(token[:])
	nonce := hex.EncodeToString(token[:])
	session.plan.boundary = completionBoundary{
		probe:  probe,
		marker: boundaryMarkerPrefix + nonce,
	}
	path := filepath.Join(session.workspace, boundaryHelperPath)
	return path
}

func (s Setup) acquire() *setupSession {
	if s.session == nil {
		panic("shelltest: invalid Setup")
	}
	session := s.session
	session.mu.Lock()
	if !session.active {
		session.mu.Unlock()
		panic("shelltest: Setup used outside Prepare callback")
	}
	if session.inUse {
		session.mu.Unlock()
		panic("shelltest: Setup used concurrently")
	}
	session.inUse = true
	session.uses.Add(1)
	session.mu.Unlock()
	return session
}

func (s *setupSession) release() {
	s.mu.Lock()
	s.inUse = false
	s.mu.Unlock()
	s.uses.Done()
}

func (s *setupSession) declareFile(name, content string) string {
	clean, ok := cleanSetupPath(name)
	if !ok {
		failure := &setupDeclarationError{
			condition: invalidSetupFile,
			name:      name,
		}
		s.recordFailure(failure)
		return ""
	}
	for _, existing := range s.plan.files {
		if pathsCollide(existing.name, clean) {
			failure := &setupDeclarationError{
				condition: collidingSetupFile,
				name:      existing.name,
				other:     clean,
			}
			s.recordFailure(failure)
			return ""
		}
	}
	for _, reserved := range s.reserved {
		if pathsCollide(reserved, clean) {
			failure := &setupDeclarationError{
				condition: reservedSetupFile,
				name:      clean,
			}
			s.recordFailure(failure)
			return ""
		}
	}

	absolute := filepath.Join(s.workspace, clean)
	file := setupFile{
		name:    clean,
		content: content,
	}
	s.plan.files = append(s.plan.files, file)
	return absolute
}

func (s *setupSession) recordFailure(err error) {
	if s.failure == nil {
		s.failure = err
	}
}

func cleanSetupPath(name string) (string, bool) {
	if name == "" {
		return "", false
	}
	if strings.IndexByte(name, 0) >= 0 {
		return "", false
	}
	if filepath.IsAbs(name) {
		return "", false
	}
	if filepath.VolumeName(name) != "" {
		return "", false
	}
	clean := filepath.Clean(name)
	if clean == "." || clean == ".." {
		return "", false
	}
	prefix := ".." + string(filepath.Separator)
	if strings.HasPrefix(clean, prefix) {
		return "", false
	}
	return clean, true
}

func pathsCollide(left, right string) bool {
	if left == right {
		return true
	}
	separator := string(filepath.Separator)
	return strings.HasPrefix(left, right+separator) || strings.HasPrefix(right, left+separator)
}

func (p setupPlan) materialize(workspace string) error {
	for _, file := range p.files {
		source := strings.NewReader(file.content)
		if err := createWorkspaceFile(workspace, file.name, source); err != nil {
			failure := &setupFileError{
				name:  file.name,
				cause: err,
			}
			return failure
		}
	}
	return nil
}

var (
	errBoundaryRequired     = errors.New("shelltest: completion boundary is required")
	errSetupCrossedBoundary = errors.New("shelltest: Setup operation crossed Prepare callback boundary")
	errInvalidFileText      = errors.New("shelltest: test file contents are not valid UTF-8")
	errStartupArgumentNUL   = errors.New("shelltest: shell startup argument contains NUL")
	errInvalidBoundaryProbe = errors.New("shelltest: invalid completion boundary probe")
	errDuplicateBoundary    = errors.New("shelltest: duplicate completion boundary declaration")
)

type prepareError struct {
	cause error
}

func (e *prepareError) Error() string {
	return failureText("prepare target", "", e.cause)
}

func (e *prepareError) Unwrap() error { return e.cause }

type setupCondition string

const (
	invalidSetupEnvironment     setupCondition = "invalid environment declaration"
	conflictingSetupEnvironment setupCondition = "conflicting environment declaration"
	collidingSetupFile          setupCondition = "setup file collision"
	reservedSetupFile           setupCondition = "setup file collides with framework path"
	invalidSetupFile            setupCondition = "invalid setup file name"
)

type setupDeclarationError struct {
	condition setupCondition
	name      string
	other     string
}

func (e *setupDeclarationError) Error() string {
	detail := strconv.Quote(e.name)
	if e.condition == collidingSetupFile {
		other := strconv.Quote(e.other)
		detail += " and " + other
	}
	return failureText(string(e.condition), detail, nil)
}

type setupFileError struct {
	name  string
	cause error
}

func (e *setupFileError) Error() string {
	detail := strconv.Quote(e.name)
	return failureText("materialize setup file", detail, e.cause)
}

func (e *setupFileError) Unwrap() error { return e.cause }
