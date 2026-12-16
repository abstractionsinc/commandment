//go:build linux

package shelltest_test

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

// Each selected native fault has a separate controller root and independent
// oracle. Only the actual native endpoint acquisition and settlement are shared.
func TestNativeHeldCaptureCompletes(t *testing.T) {
	t.Parallel()
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("native syscall filter requires a supported little-endian architecture")
	}
	fixture := newHeldCaptureFixture(t, "")
	got := fixture.run(t, completeHeldCapture)
	if !strings.Contains(got, "remote") {
		t.Fatalf("unexpected held capture interpretation: %q", got)
	}
}

// Presentation can be unavailable while native capture is still mandatory.
func TestNativeUnavailableHeldCaptureRequiresAcquisition(t *testing.T) {
	t.Parallel()
	// Leave an unfinished private control sequence in the actual stream.
	fixture := newHeldCaptureFixture(t, "printf '\033]0;unfinished'\n")
	fixture.target.Interpret = func(o shelltest.Observation) (string, error) {
		if lines := o.ScreenLines(); lines != nil {
			return "", fmt.Errorf("expected unavailable screen, got %q", lines)
		}
		return "unavailable", nil
	}
	observe := func(ctx context.Context, held *heldCapture) error {
		if err := held.observeBeforeRelease(ctx); err != nil {
			return err
		}
		if err := held.resume(); err != nil {
			return err
		}
		return held.acknowledge()
	}
	got := fixture.run(t, observe)
	if got != "unavailable" {
		t.Fatalf("unexpected held capture interpretation: %q", got)
	}
}

type heldCaptureFixture struct {
	ctx                     context.Context //nolint:containedctx // The fixture owns its independent observer watchdog.
	cancel                  context.CancelFunc
	target                  shelltest.Target[string]
	record, permit, wrapper string
}

//go:embed testdata/held_capture_gate.sh
var heldCaptureGateSource string

func newHeldCaptureFixture(t *testing.T, prefix string) *heldCaptureFixture {
	t.Helper()
	dir := t.TempDir()
	record := filepath.Join(dir, "record")
	permit := filepath.Join(dir, "permit")
	wrapper := filepath.Join(dir, "gate")
	// The wrapper is invoked synchronously from the real Readline binding.
	// Do not let the native editor resume before the test peer finishes.
	quotedRecord := shellQuote(record)
	quotedPermit := shellQuote(permit)
	replace := strings.NewReplacer("@RECORD@", quotedRecord, "@PERMIT@", quotedPermit)
	gateSource := replace.Replace(heldCaptureGateSource)
	script := prefix + gateSource
	writeNativeExecutable(t, wrapper, script)
	executable := bashRuntime(t)
	target := bashTarget(t, executable, cli.Shell.Bash)
	parent := t.Context()
	watchdog := errors.New("held capture fixture watchdog")
	ctx, cancel := context.WithTimeoutCause(parent, 35*time.Second, watchdog)
	fixture := &heldCaptureFixture{
		ctx:     ctx,
		cancel:  cancel,
		target:  target,
		record:  record,
		permit:  permit,
		wrapper: wrapper,
	}
	return fixture
}

func (f *heldCaptureFixture) run(t *testing.T, observe func(context.Context, *heldCapture) error) string {
	t.Helper()
	defer f.cancel()
	result := make(chan error, 1)
	var started bool
	f.target.Prepare = func(setup shelltest.Setup) error {
		integration := setup.IntegrationFile("completion.bash")
		gate := setup.CompletionBoundary("\x1d")
		setup.Env("SHELLTEST_BOUNDARY_HELPER", f.wrapper)
		quoted := shellQuote(integration)
		boundary := bashBoundary(t)
		script := "source " + quoted + "\nPS1='audit> '\n" + boundary
		startup := setup.File("bashrc", script)
		setup.Args("--noprofile", "--rcfile", startup, "-i")
		started = true
		go func() {
			result <- withHeldCapture(f.ctx, gate, f.record, f.permit, observe)
		}()
		return nil
	}
	defer func() {
		if !started {
			t.Error("held capture fixture failure: peer never started")
			return
		}
		if err := <-result; err != nil {
			t.Errorf("held capture fixture failure: %v", err)
			return
		}
		t.Log("held capture peer completed")
	}()
	app := completionApplication(t)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	return shelltest.Complete(t, app, f.target, input)
}

// The peer owns the suspended slave and actual gate for the selected
// observation. No scenario can release these resources before its oracle.
type heldCapture struct {
	conn   net.Conn
	tty    string
	fd     int
	permit string
}

func withHeldCapture(ctx context.Context, gate, record, permit string, observe func(context.Context, *heldCapture) error) error {
	data, err := awaitNativeFile(ctx, record)
	if err != nil {
		return err
	}
	tty := strings.TrimSpace(string(data))
	if !strings.HasPrefix(tty, "/dev/pts/") {
		return fmt.Errorf("unexpected native slave %q", tty)
	}
	fd, err := unix.Open(tty, unix.O_RDWR|unix.O_NOCTTY|unix.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("retain native slave: %w", err)
	}
	defer func() { _ = unix.Close(fd) }()
	// TCXONC 0 stops output; 1 resumes it (Linux termios TCOOFF/TCOON).
	if err := unix.IoctlSetInt(fd, unix.TCXONC, 0); err != nil {
		return fmt.Errorf("stop slave output: %w", err)
	}
	defer func() { _ = unix.IoctlSetInt(fd, unix.TCXONC, 1) }()
	conn, err := admitHeldCapturePeer(ctx, gate)
	if err != nil {
		return err
	}
	held := &heldCapture{
		conn:   conn,
		tty:    tty,
		fd:     fd,
		permit: permit,
	}
	defer func() {
		if held.conn != nil {
			_ = held.conn.Close()
		}
	}()
	return observe(ctx, held)
}

func (h *heldCapture) observe(ctx context.Context) (int, error) {
	// With slave output suspended, the distinct write-only capture endpoint
	// cannot complete its native write.
	descriptor := func() (int, bool) { return heldCaptureDescriptor(h.tty) }
	fd, err := awaitNativeFact(ctx, descriptor)
	if err != nil {
		return -1, fmt.Errorf("observe controller capture endpoint: %w", err)
	}
	return fd, nil
}

func (h *heldCapture) observeBeforeRelease(ctx context.Context) error {
	var earlyRelease error
	descriptor := func() (int, bool) {
		if fd, ok := heldCaptureDescriptor(h.tty); ok {
			return fd, true
		}
		// A release byte before native capture is the real omitted-capture
		// alternative, not a timing assumption.
		now := time.Now()
		deadline := now.Add(10 * time.Millisecond)
		if err := h.conn.SetReadDeadline(deadline); err != nil {
			earlyRelease = err
			return 0, true
		}
		var first [1]byte
		n, readErr := h.conn.Read(first[:])
		if n != 0 {
			earlyRelease = errors.New("native release byte received before capture endpoint acquisition")
			return 0, true
		}
		if readErr != nil {
			timeout, ok := errors.AsType[net.Error](readErr)
			if !ok {
				earlyRelease = fmt.Errorf("gate ended before capture endpoint acquisition: %w", readErr)
				return 0, true
			}
			if !timeout.Timeout() {
				earlyRelease = fmt.Errorf("gate ended before capture endpoint acquisition: %w", readErr)
				return 0, true
			}
		}
		return 0, false
	}
	_, err := awaitNativeFact(ctx, descriptor)
	if earlyRelease != nil {
		return earlyRelease
	}
	if err != nil {
		return fmt.Errorf("observe controller capture endpoint: %w", err)
	}
	if err := h.conn.SetReadDeadline(time.Time{}); err != nil {
		return fmt.Errorf("clear native release observation deadline: %w", err)
	}
	return nil
}

func (h *heldCapture) resume() error {
	if err := unix.IoctlSetInt(h.fd, unix.TCXONC, 1); err != nil {
		return fmt.Errorf("resume slave output: %w", err)
	}
	return nil
}

func (h *heldCapture) acknowledge() error {
	var token [16]byte
	if _, err := io.ReadFull(h.conn, token[:]); err != nil {
		return fmt.Errorf("read capture release: %w", err)
	}
	if _, err := h.conn.Write(token[:]); err != nil {
		return fmt.Errorf("acknowledge capture release: %w", err)
	}
	err := h.conn.Close()
	h.conn = nil
	if err != nil {
		return fmt.Errorf("close acknowledged gate: %w", err)
	}
	if err := os.WriteFile(h.permit, []byte("released"), 0o600); err != nil {
		return fmt.Errorf("resume native editor: %w", err)
	}
	return nil
}

func completeHeldCapture(ctx context.Context, held *heldCapture) error {
	if _, err := held.observe(ctx); err != nil {
		return err
	}
	if err := held.resume(); err != nil {
		return err
	}
	return held.acknowledge()
}

func admitHeldCapturePeer(ctx context.Context, gate string) (net.Conn, error) {
	data, err := awaitNativeFile(ctx, gate+".shelltest-bootstrap")
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(data), "\n")
	if len(lines) != 6 {
		return nil, errors.New("unexpected boundary bootstrap")
	}
	if lines[0] != "commandment-shelltest-boundary-v1" {
		return nil, errors.New("unexpected boundary bootstrap")
	}
	if lines[2] != "commandment-shelltest-bridge-v1" {
		return nil, errors.New("unexpected boundary bootstrap")
	}
	capability, err := hex.DecodeString(lines[4])
	if err != nil {
		return nil, errors.New("invalid boundary capability")
	}
	if len(capability) != 32 {
		return nil, errors.New("invalid boundary capability")
	}
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp4", lines[3])
	if err != nil {
		return nil, fmt.Errorf("dial held gate: %w", err)
	}
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("bound held gate: %w", err)
	}
	payload := append([]byte{2}, lines[1]...)
	length := peerCount(nil, len(payload))
	frame := capability
	frame = append(frame, length...)
	frame = append(frame, payload...)
	reader := bytes.NewReader(frame)
	if _, err := io.Copy(conn, reader); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("announce held gate: %w", err)
	}
	return conn, nil
}

func heldCaptureDescriptor(tty string) (int, bool) {
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return -1, false
	}
	for _, entry := range entries {
		name := entry.Name()
		fd, err := strconv.Atoi(name)
		if err != nil {
			continue
		}
		link := filepath.Join("/proc/self/fd", name)
		path, err := os.Readlink(link)
		if err != nil {
			continue
		}
		if path != tty {
			continue
		}
		flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFL, 0)
		if err != nil {
			continue
		}
		if flags&unix.O_ACCMODE == unix.O_WRONLY {
			return fd, true
		}
	}
	return -1, false
}
