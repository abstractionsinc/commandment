//go:build linux

package shelltest_test

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

//go:embed testdata/held_session_member.sh
var heldSessionMemberSource string

//go:embed testdata/session_members.bash
var sessionMembersSource string

//go:embed testdata/runtime_session_member.sh
var runtimeSessionMemberSource string

// Observe the native identities before the framework terminates them. A
// pidfd proves release without mistaking a reused numeric PID for the child.
func openNativeMembers(record string) ([]int, int, error) {
	data, err := os.ReadFile(record) //nolint:gosec // Test-owned native process record.
	if err != nil {
		return nil, 0, fmt.Errorf("observe native identity: %w", err)
	}
	fields := strings.Fields(string(data))
	if len(fields) != 3 {
		return nil, 0, fmt.Errorf("invalid member record %q", data)
	}
	var ids [3]int
	for i, field := range fields {
		ids[i], err = strconv.Atoi(field)
		if err != nil || ids[i] <= 0 {
			return nil, 0, fmt.Errorf("invalid process identity %q: %w", field, err)
		}
	}
	sid, err := unix.Getsid(ids[0])
	if err != nil || sid != ids[0] {
		return nil, 0, fmt.Errorf("observe native session leader: %d: %w", sid, err)
	}
	group, err := unix.Getpgid(ids[0])
	if err != nil {
		return nil, 0, fmt.Errorf("observe native identity: %w", err)
	}
	var handles []int
	for index, id := range ids {
		memberSession, err := unix.Getsid(id)
		if err != nil || memberSession != sid {
			closeNativeMembers(handles)
			return nil, 0, fmt.Errorf("member %d not in session %d: %w", id, sid, err)
		}
		memberGroup, err := unix.Getpgid(id)
		if err != nil || (index < 2) != (memberGroup == group) {
			closeNativeMembers(handles)
			return nil, 0, fmt.Errorf("member %d incorrect group %d: %w", id, memberGroup, err)
		}
		handle, err := unix.PidfdOpen(id, 0)
		if err != nil {
			closeNativeMembers(handles)
			return nil, 0, fmt.Errorf("observe native identity: %w", err)
		}
		handles = append(handles, handle)
	}
	return handles, sid, nil
}

func closeNativeMembers(handles []int) {
	for _, handle := range handles {
		_ = unix.Close(handle)
	}
}

// Observe exit through the retained identity. A signal may interrupt ppoll
// without establishing whether the member exited. Recheck without extending
// the original wait budget; a zero budget remains a nonblocking observation.
func observeNativeMemberExit(handle int, limit time.Duration) error {
	exited, err := nativeMemberExited(handle, limit)
	if err != nil {
		return err
	}
	if !exited {
		return fmt.Errorf("native member exit not observed: fd=%d", handle)
	}
	return nil
}

func nativeMemberExited(handle int, limit time.Duration) (bool, error) {
	now := time.Now()
	deadline := now.Add(limit)
	poll := [1]unix.PollFd{
		{
			Fd:     int32(handle), //nolint:gosec // Native pidfd is a valid int32 file descriptor.
			Events: unix.POLLIN,
		},
	}
	for {
		remaining := time.Until(deadline)
		milliseconds := max(0, int((remaining+time.Millisecond-1)/time.Millisecond))
		n, err := unix.Poll(poll[:], milliseconds)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return false, fmt.Errorf("observe native member exit: %w", err)
		}
		if n == 0 {
			return false, nil
		}
		if n != 1 || poll[0].Revents&unix.POLLIN == 0 {
			return false, fmt.Errorf("unexpected native member observation: fd=%d ready=%d flags=%d", handle, n, poll[0].Revents)
		}
		return true, nil
	}
}

func requireNativeMembersExited(handles []int) error {
	for _, handle := range handles {
		if err := observeNativeMemberExit(handle, 0); err != nil {
			return err
		}
	}
	return nil
}

// The member owns both ends of its FIFO. No timed exit or ordinary pipe EOF
// can explain its disappearance. A non-product release of read (including
// one between callback entry and a later sample) publishes an escape marker.
// The test's independent rescue is allowed only after the product outcome.
type heldNativeMember struct {
	executable, ready, escaped string
}

func holdNativeMember(t *testing.T, directory, name string) heldNativeMember {
	t.Helper()
	fifo := filepath.Join(directory, name+".fifo")
	path := filepath.Join(directory, name)
	pathValue := filepath.Join(directory, name+".ready")
	pathResult := filepath.Join(directory, name+".escaped")
	member := heldNativeMember{
		executable: path,
		ready:      pathValue,
		escaped:    pathResult,
	}
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	quotedFifo := shellQuote(fifo)
	quotedReady := shellQuote(member.ready)
	quotedEscaped := shellQuote(member.escaped)
	pairs := []string{
		"@SHELLTEST_FIFO@", quotedFifo,
		"@SHELLTEST_READY@", quotedReady,
		"@SHELLTEST_ESCAPED@", quotedEscaped,
	}
	replacer := strings.NewReplacer(pairs...)
	script := replacer.Replace(heldSessionMemberSource)
	writeNativeExecutable(t, member.executable, script)
	return member
}

func (m heldNativeMember) requireProductRelease() error {
	if _, err := os.Stat(m.ready); err != nil {
		return fmt.Errorf("held native member did not reach its read: %w", err)
	}
	if _, err := os.Stat(m.escaped); err == nil {
		return errors.New("held native member escaped independently")
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect held member escape record: %w", err)
	}
	return nil
}

func releaseObservedMembers(t *testing.T, handles []int) {
	t.Helper()
	defer closeNativeMembers(handles)
	for _, fd := range handles {
		exited, err := nativeMemberExited(fd, 0)
		if err != nil {
			t.Error(err)
		}
		if exited {
			continue
		}
		// Rescue is a separate failure even if the product's operation
		// already reported the expected diagnostic.
		t.Error("independent native member rescue required")
		if err := unix.PidfdSendSignal(fd, unix.SIGKILL, nil, 0); err != nil && !errors.Is(err, unix.ESRCH) {
			t.Error(err)
		}
		if err := observeNativeMemberExit(fd, 5*time.Second); err != nil {
			t.Error(err)
		}
	}
}

func TestNativeOperationReleasesShellSessionBeforeInterpret(t *testing.T) {
	t.Parallel()
	pid := os.Getpid()
	testHandle, err := unix.PidfdOpen(pid, 0)
	if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EPERM) {
		t.Skipf("native identity handles unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	_ = unix.Close(testHandle)
	directory := t.TempDir()
	record := filepath.Join(directory, "native-members")
	same, separate := holdNativeMember(t, directory, "same-group"), holdNativeMember(t, directory, "separate-group")
	var handles []int
	t.Cleanup(func() {
		releaseObservedMembers(t, handles)
	})
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			discover := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				var memberErr error
				handles, _, memberErr = openNativeMembers(record)
				if memberErr != nil {
					return memberErr
				}
				batch.Command(cli.Command[struct{}]{
					Name: "remote",
				})
				return nil
			}
			root.Subcommands.CommandsFrom(discover)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	runtimePath := bashRuntime(t)
	target := bashTarget(t, runtimePath, cli.Shell.Bash)
	target.Prepare = func(setup shelltest.Setup) error {
		integration := setup.IntegrationFile("completion.bash")
		// Launch both ordinary group shapes within the real interactive
		// shell's session. They deliberately outlive completion.
		quotedIntegration := shellQuote(integration)
		quotedSameExecutable := shellQuote(same.executable)
		quotedSeparateExecutable := shellQuote(separate.executable)
		quotedSameReady := shellQuote(same.ready)
		quotedSeparateReady := shellQuote(separate.ready)
		quotedRecord := shellQuote(record)
		boundary := bashBoundary(t)
		pairs := []string{
			"@SHELLTEST_INTEGRATION@", quotedIntegration,
			"@SHELLTEST_SAME_EXECUTABLE@", quotedSameExecutable,
			"@SHELLTEST_SEPARATE_EXECUTABLE@", quotedSeparateExecutable,
			"@SHELLTEST_SAME_READY@", quotedSameReady,
			"@SHELLTEST_SEPARATE_READY@", quotedSeparateReady,
			"@SHELLTEST_RECORD@", quotedRecord,
			"@SHELLTEST_BOUNDARY@", boundary,
		}
		replacer := strings.NewReplacer(pairs...)
		script := replacer.Replace(sessionMembersSource)
		gate := setup.CompletionBoundary("\x1d")
		setup.Env("SHELLTEST_BOUNDARY_HELPER", gate)
		startup := setup.File("bashrc", script)
		setup.Args("--noprofile", "--rcfile", startup, "-i")
		return nil
	}
	target.Interpret = func(o shelltest.Observation) (string, error) {
		if len(handles) != 3 {
			return "", fmt.Errorf("native identity proof unavailable: %d handles", len(handles))
		}
		// The source's synchronous native release precedes callback entry.
		// These actual held subjects exclude a later independent or timed
		// exit as evidence of that release; emergency rescue cannot precede
		// this predicate or turn it into success.
		if err := requireNativeMembersExited(handles); err != nil {
			return "", err
		}
		sameRelease := same.requireProductRelease()
		separateRelease := separate.requireProductRelease()
		if err := errors.Join(sameRelease, separateRelease); err != nil {
			return "", err
		}
		lines := o.ScreenLines()
		text := strings.Join(lines, "\n")
		return text, nil
	}
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	if got := shelltest.Complete(t, app, target, input); !strings.Contains(got, "remote") {
		t.Fatalf("completion = %q", got)
	}
}

func TestNativeVersionProbeReleasesDescendantBeforePrepare(t *testing.T) {
	t.Parallel()
	pidValue := os.Getpid()
	testHandle, err := unix.PidfdOpen(pidValue, 0)
	if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EPERM) {
		t.Skipf("native identity handles unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	_ = unix.Close(testHandle)
	bash := bashRuntime(t)
	dir := t.TempDir()
	path, record, permit := filepath.Join(dir, "runtime"), filepath.Join(dir, "child"), filepath.Join(dir, "permit")
	held := holdNativeMember(t, dir, "probe-member")
	quotedHeldExecutable := shellQuote(held.executable)
	quotedHeldReady := shellQuote(held.ready)
	quotedRecord := shellQuote(record)
	quotedPermit := shellQuote(permit)
	quotedBash := shellQuote(bash)
	pairs := []string{
		"@SHELLTEST_HELD_EXECUTABLE@", quotedHeldExecutable,
		"@SHELLTEST_HELD_READY@", quotedHeldReady,
		"@SHELLTEST_RECORD@", quotedRecord,
		"@SHELLTEST_PERMIT@", quotedPermit,
		"@SHELLTEST_BASH@", quotedBash,
	}
	replacer := strings.NewReplacer(pairs...)
	script := replacer.Replace(runtimeSessionMemberSource)
	writeNativeExecutable(t, path, script)
	type member struct {
		handle int
		err    error
	}
	observed := make(chan member, 1)
	var consumed bool
	parent := t.Context()
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer func() {
		cancel()
		if !consumed {
			acquired := <-observed
			if acquired.err == nil {
				releaseObservedMembers(t, []int{acquired.handle})
			}
		}
	}()
	go func() {
		for ctx.Err() == nil {
			data, err := os.ReadFile(record) //nolint:gosec // Test-owned native record.
			if err == nil && len(data) > 0 {
				pid, err := strconv.Atoi(string(data))
				if err != nil {
					observed <- member{
						handle: -1,
						err:    err,
					}
					return
				}
				fd, err := unix.PidfdOpen(pid, 0)
				if err != nil {
					observed <- member{
						handle: -1,
						err:    err,
					}
					return
				}
				if _, err := unix.Getsid(pid); err != nil {
					_ = unix.Close(fd)
					observed <- member{
						handle: -1,
						err:    err,
					}
					return
				}
				err = os.WriteFile(permit, nil, 0o600)
				if err != nil {
					_ = unix.Close(fd)
					observed <- member{
						handle: -1,
						err:    err,
					}
					return
				}
				observed <- member{
					handle: fd,
				}
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		state := ctx.Err()
		cause := context.Cause(ctx)
		if cause == nil {
			cause = state
		}
		observed <- member{
			handle: -1,
			err:    cause,
		}
	}()
	target := bashTarget(t, path, cli.Shell.Bash)
	prepare := target.Prepare
	target.Prepare = func(setup shelltest.Setup) error {
		acquired := <-observed
		consumed = true
		if acquired.err != nil {
			return acquired.err
		}
		// Retain the identity through the operation's final cleanup. A
		// failed release at this earlier boundary still requires rescue.
		t.Cleanup(func() { releaseObservedMembers(t, []int{acquired.handle}) })
		if err := requireNativeMembersExited([]int{acquired.handle}); err != nil {
			return err
		}
		if err := held.requireProductRelease(); err != nil {
			return err
		}
		return prepare(setup)
	}
	app := completionApplication(t)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	if got := shelltest.Complete(t, app, target, input); !strings.Contains(got, "remote") {
		t.Fatalf("completion = %q", got)
	}
}
