package shelltest

import (
	"bytes"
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
	"time"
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

const (
	probeSubject         = "probe runtime version"
	probeOutputLimit     = 1 << 20
	probeTimeout         = 10 * time.Second
	probeDrainDelay      = 250 * time.Millisecond
	probeSettlementLimit = 5 * time.Second
	probeRetryLimit      = 2 * time.Second
	probeRetryDelay      = 10 * time.Millisecond
)

func probeVersion(parent context.Context, resolved string, args []string, workspace string, env []string) (string, error) {
	ctx, cancel := context.WithTimeout(parent, probeTimeout)
	defer cancel()

	var output boundedOutput
	// The probe owns its output transport independently of Cmd.Wait so a
	// failed drain remains visible alongside a nonzero native status.
	reader, writer, pipeErr := os.Pipe()
	if pipeErr != nil {
		failure := probeResourceError{
			operation: acquireProbePipe,
			cause:     pipeErr,
		}
		return "", failure
	}
	var writerCloseAttempted bool
	readDone := make(chan error, 1)
	go func() {
		_, err := io.Copy(&output, reader)
		readDone <- err
	}()
	// A parallel fork can briefly inherit a write descriptor for a newly
	// materialized test fixture, so exec may return transient ETXTBSY. Retry
	// only that platform-classified start condition with a fresh command and
	// bounded budget.
	now := time.Now()
	deadline := now.Add(probeRetryLimit)
	var probe runtimeProbe
	var startFailure, runErr error
	var cleanupFailures []error
	for {
		if cause := context.Cause(ctx); cause != nil {
			startFailure = cause
			break
		}
		// The native owner, not exec.Cmd's hidden cancellation watcher,
		// releases the started child before its sole waiter consumes status.
		command := exec.Command(resolved, args...) //nolint:gosec,noctx // Explicit native lifetime owner.
		command.Dir = workspace
		command.Env = env
		command.Stdout = writer
		command.Stderr = writer
		configureProbeCommand(command)
		if cause := context.Cause(ctx); cause != nil {
			startFailure = cause
			break
		}
		if startErr := command.Start(); startErr != nil {
			if retryableProcessStart(startErr) {
				now := time.Now()
				if now.Before(deadline) {
					time.Sleep(probeRetryDelay)
					continue
				}
			}
			startFailure = startErr
			state := ctx.Err()
			if state != nil && errors.Is(startErr, state) {
				startFailure = context.Cause(ctx)
			}
			break
		}
		closeErr := writer.Close()
		writerCloseAttempted = true
		if closeErr != nil {
			closeErr = probeResourceError{
				operation: releaseProbeWriter,
				cause:     closeErr,
			}
		}
		if startErr := probe.adopt(ctx, command); startErr != nil {
			startFailure = startErr
			abortErr := probe.abort(ctx)
			cleanupFailures = append(cleanupFailures, closeErr, abortErr)
			break
		}
		var settleErr error
		runErr, settleErr = probe.settle(ctx)
		cleanupFailures = append(cleanupFailures, closeErr, settleErr)
		break
	}
	if !writerCloseAttempted {
		closeErr := writer.Close()
		if closeErr != nil {
			closeErr = probeResourceError{
				operation: releaseProbeWriter,
				cause:     closeErr,
			}
		}
		cleanupFailures = append(cleanupFailures, closeErr)
	}
	outputErr := settleProbeOutput(reader, readDone)
	cleanupFailures = append(cleanupFailures, outputErr)
	cleanupErr := errors.Join(cleanupFailures...)
	overflowErr := output.overflowFailure()
	if startFailure != nil {
		primary := probeStartError{
			cause: startFailure,
		}
		if overflowErr == nil && cleanupErr == nil {
			return "", primary
		}
		return "", errors.Join(primary, overflowErr, cleanupErr)
	}
	if runErr != nil && probe.cancellationEstablished(ctx, runErr) {
		cancelErr := context.Cause(ctx)
		cause := errors.Join(cancelErr, overflowErr, cleanupErr)
		failure := &probeError{
			cause: cause,
		}
		return "", failure
	}

	var cause error
	switch {
	case runErr != nil:
		cause = errors.Join(runErr, overflowErr, cleanupErr)
	case cleanupErr != nil:
		cause = errors.Join(cleanupErr, overflowErr)
	case overflowErr != nil:
		return "", overflowErr
	default:
		transcript := output.String()
		return transcript, nil
	}
	transcript := output.String()
	quoted := strconv.Quote(transcript)
	detail := boundedFailureDetail("output=" + quoted)
	failure := &probeError{
		outputDetail: detail,
		cause:        cause,
	}
	return "", failure
}

// The output owner closes its read endpoint exactly once on every outcome.
// A completed transcript does not establish successful resource release.
func settleProbeOutput(reader *os.File, readDone <-chan error) error {
	timer := time.NewTimer(probeDrainDelay)
	defer timer.Stop()
	var readErr error
	var completed bool
	select {
	case readErr = <-readDone:
		completed = true
	case <-timer.C:
		// Prefer completion observed at the deadline.
		select {
		case readErr = <-readDone:
			completed = true
		default:
		}
	}
	closeErr := reader.Close()
	if closeErr != nil {
		closeErr = probeResourceError{
			operation: releaseProbeReader,
			cause:     closeErr,
		}
	}
	if completed {
		if readErr != nil {
			readErr = probeResourceError{
				operation: readProbeOutput,
				cause:     readErr,
			}
		}
		return errors.Join(readErr, closeErr)
	}
	readErr = <-readDone
	if errors.Is(readErr, os.ErrClosed) {
		readErr = nil
	}
	if readErr != nil {
		readErr = probeResourceError{
			operation: readProbeOutput,
			cause:     readErr,
		}
	}
	return errors.Join(errProbeDrain, closeErr, readErr)
}

// boundedOutput retains the bounded probe transcript assembled by the
// independent reader.
type boundedOutput struct {
	buffer   bytes.Buffer
	exceeded bool
}

var _ io.Writer = (*boundedOutput)(nil)

func (o *boundedOutput) Write(data []byte) (int, error) {
	used := o.buffer.Len()
	remaining := probeOutputLimit - used
	written := len(data)
	if len(data) > remaining {
		o.exceeded = true
		data = data[:remaining]
	}
	_, _ = o.buffer.Write(data)
	return written, nil
}

func (o *boundedOutput) String() string {
	return o.buffer.String()
}

// overflowFailure retains the bounded-output overflow fact independently
// of other probe settlement outcomes.
func (o *boundedOutput) overflowFailure() error {
	if !o.exceeded {
		return nil
	}
	return errProbeOverflow
}

type probeError struct {
	outputDetail string
	cause        error
}

func (e *probeError) Error() string {
	return failureText(probeSubject, e.outputDetail, e.cause)
}

func (e *probeError) Unwrap() error { return e.cause }

type probeStartError struct {
	cause error
}

func (e probeStartError) Error() string {
	return failureText("start runtime version probe", "", e.cause)
}

func (e probeStartError) Unwrap() error { return e.cause }

type probeResourceOperation string

const (
	acquireProbePipe    probeResourceOperation = "acquire runtime probe output pipe"
	releaseProbeWriter  probeResourceOperation = "release runtime probe output writer"
	releaseProbeReader  probeResourceOperation = "release runtime probe output reader"
	readProbeOutput     probeResourceOperation = "read runtime probe output"
	waitProbeSettlement probeResourceOperation = "wait for runtime version probe settlement"
	createProbeJob      probeResourceOperation = "create runtime version-probe job"
	assignProbeJob      probeResourceOperation = "assign runtime version-probe job"
	terminateProbeJob   probeResourceOperation = "terminate runtime version-probe job"
	releaseProbeJob     probeResourceOperation = "release runtime version-probe job"
	resumeProbe         probeResourceOperation = "resume runtime version probe"
)

type probeResourceError struct {
	operation probeResourceOperation
	cause     error
}

func (e probeResourceError) Error() string {
	return failureText(string(e.operation), "", e.cause)
}

func (e probeResourceError) Unwrap() error { return e.cause }

var (
	errProbeDrain    = errors.New("shelltest: drain runtime version probe output: " + probeDrainDelay.String())
	errProbeOverflow = errors.New("shelltest: probe runtime version output exceeded byte limit: " + strconv.Itoa(probeOutputLimit))
)
