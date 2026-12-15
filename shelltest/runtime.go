package shelltest

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

// RuntimeVersionParser derives the semantic runtime version from bounded probe output.
type RuntimeVersionParser func(string) (string, error)

// Runtime declares one exact shell runtime and its version probe. Its zero value is invalid:
// Executable and VersionArgs must be nonempty and ParseVersion must be non-nil. VersionArgs is
// snapshotted when an operation retains the runtime declaration.
type Runtime struct {
	Executable   string
	VersionArgs  []string
	ParseVersion RuntimeVersionParser
}

type verifiedRuntime struct {
	executable  string
	version     string
	fingerprint executableFingerprint
}

type executableFingerprint struct {
	info   os.FileInfo
	digest [sha256.Size]byte
}

func (r Runtime) verify(parent context.Context, workspace string) (verifiedRuntime, error) {
	resolved, err := exec.LookPath(r.Executable)
	if err != nil {
		failure := &runtimeExecutableError{
			operation:  resolveExecutable,
			executable: r.Executable,
			cause:      err,
		}
		return verifiedRuntime{}, failure
	}
	absolute, err := filepath.Abs(resolved)
	if err != nil {
		failure := &runtimeExecutableError{
			operation:  resolveAbsoluteExecutable,
			executable: resolved,
			cause:      err,
		}
		return verifiedRuntime{}, failure
	}
	resolved = absolute

	before, err := fingerprintExecutable(resolved)
	if err != nil {
		return verifiedRuntime{}, err
	}

	if err := prepareFrameworkEnvironment(workspace); err != nil {
		return verifiedRuntime{}, err
	}
	env := frameworkEnvironment(workspace)
	output, err := probeVersion(parent, resolved, r.VersionArgs, workspace, env)
	if err != nil {
		return verifiedRuntime{}, err
	}

	after, err := fingerprintExecutable(resolved)
	if err != nil {
		return verifiedRuntime{}, err
	}
	if !before.equal(after) {
		return verifiedRuntime{}, errRuntimeChangedDuringProbe
	}

	version, err := r.parseVersion(output)
	if err != nil {
		return verifiedRuntime{}, err
	}

	verified := verifiedRuntime{
		executable:  resolved,
		version:     version,
		fingerprint: before,
	}
	return verified, nil
}

func fingerprintExecutable(path string) (_ executableFingerprint, result error) {
	flags := os.O_RDONLY
	if runtime.GOOS != windowsOS {
		// An executable must be a regular file. Do not block opening an
		// unadmitted FIFO if the verified path changes before launch.
		flags |= syscall.O_NONBLOCK
	}
	file, err := os.OpenFile(path, flags, 0) //nolint:gosec // Exact executable spelling selected by exec.LookPath.
	if err != nil {
		failure := &runtimeExecutableError{
			operation:  openExecutable,
			executable: path,
			cause:      err,
		}
		return executableFingerprint{}, failure
	}
	defer func() {
		if err := file.Close(); err != nil {
			failure := runtimeExecutableError{
				operation: closeExecutable,
				cause:     err,
			}
			result = errors.Join(result, failure)
		}
	}()

	info, err := file.Stat()
	if err != nil {
		failure := &runtimeExecutableError{
			operation:  statExecutable,
			executable: path,
			cause:      err,
		}
		return executableFingerprint{}, failure
	}
	mode := info.Mode()
	if !mode.IsRegular() {
		failure := &runtimeExecutableError{
			operation:  nonregularExecutable,
			executable: path,
		}
		return executableFingerprint{}, failure
	}

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		failure := &runtimeExecutableError{
			operation:  hashExecutable,
			executable: path,
			cause:      err,
		}
		return executableFingerprint{}, failure
	}
	var digest [sha256.Size]byte
	hash.Sum(digest[:0])

	fingerprint := executableFingerprint{
		info:   info,
		digest: digest,
	}
	return fingerprint, nil
}

func (f executableFingerprint) equal(right executableFingerprint) bool {
	if !os.SameFile(f.info, right.info) {
		return false
	}
	if f.info.Size() != right.info.Size() {
		return false
	}
	if f.info.Mode() != right.info.Mode() {
		return false
	}
	return f.digest == right.digest
}

func (r verifiedRuntime) verifyExecutable() error {
	fingerprint, err := fingerprintExecutable(r.executable)
	if err != nil {
		return err
	}
	if !r.fingerprint.equal(fingerprint) {
		return errRuntimeChanged
	}
	return nil
}

// awaitDone observes a lifetime-owned completion event. A waiting
// deadline never creates another native waiter.
func awaitDone(ctx context.Context, done <-chan struct{}) bool {
	select {
	case <-done:
		return true
	case <-ctx.Done():
		select {
		case <-done:
			return true
		default:
			return false
		}
	}
}

func (r Runtime) parseVersion(probeOutput string) (string, error) {
	version, err := r.ParseVersion(probeOutput)
	if err != nil {
		failure := &versionParserError{
			cause: err,
		}
		return "", failure
	}
	if version == "" {
		return "", errEmptyVersion
	}
	if !strings.Contains(probeOutput, version) {
		quoted := strconv.Quote(version)
		detail := boundedFailureDetail(quoted)
		failure := &unobservedVersionError{
			token: detail,
		}
		return "", failure
	}

	retained := strings.Clone(version)
	return retained, nil
}

var (
	errRuntimeChangedDuringProbe = errors.New("shelltest: runtime executable changed during version probe")
	errRuntimeChanged            = errors.New("shelltest: runtime executable changed after version verification")
	errEmptyVersion              = errors.New("shelltest: parse runtime version returned an empty token")
)

type runtimeExecutableOperation string

const (
	resolveExecutable         runtimeExecutableOperation = "resolve runtime executable"
	resolveAbsoluteExecutable runtimeExecutableOperation = "resolve absolute runtime executable"
	openExecutable            runtimeExecutableOperation = "open runtime executable"
	statExecutable            runtimeExecutableOperation = "stat runtime executable"
	nonregularExecutable      runtimeExecutableOperation = "runtime executable is not a regular file"
	hashExecutable            runtimeExecutableOperation = "hash runtime executable"
	closeExecutable           runtimeExecutableOperation = "close runtime executable"
)

type runtimeExecutableError struct {
	operation  runtimeExecutableOperation
	executable string
	cause      error
}

func (e runtimeExecutableError) Error() string {
	var detail string
	if e.operation != closeExecutable {
		detail = strconv.Quote(e.executable)
	}
	return failureText(string(e.operation), detail, e.cause)
}

func (e runtimeExecutableError) Unwrap() error { return e.cause }

type versionParserError struct {
	cause error
}

func (e *versionParserError) Error() string {
	return failureText("parse runtime version", "", e.cause)
}

func (e *versionParserError) Unwrap() error { return e.cause }

type unobservedVersionError struct {
	token string
}

func (e *unobservedVersionError) Error() string {
	return failureText("parsed runtime version was not observed verbatim in probe output", e.token, nil)
}
