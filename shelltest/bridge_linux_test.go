//go:build linux

package shelltest_test

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

//go:embed testdata/frontier_completion.bash
var frontierCompletionSource string

//go:embed testdata/frontier_startup.bash
var frontierStartupSource string

// The actual accepted connection and arm epoch are independent witness facts.
func TestNativeApplicationAcceptanceFrontier(t *testing.T) {
	t.Parallel()
	f := newFrontierFixture(t)
	target := f.target(t, f.exchangeAfterArm)
	target.Interpret = f.interpretReleased
	assertFrontierSuccess(t, target)
}

func TestNativeBoundaryDrainsAdmittedExchanges(t *testing.T) {
	t.Parallel()
	f := newFrontierFixture(t)
	target := f.target(t, f.drainAdmittedExchange)
	target.Interpret = f.interpretReleased
	assertFrontierSuccess(t, target)
}

func assertFrontierSuccess(t *testing.T, target shelltest.Target[string]) {
	t.Helper()
	app := applicationPeerApplication(t)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	got := shelltest.Complete(t, app, target, input)
	if !strings.Contains(got, "remote") {
		t.Fatalf("frontier completion: %q", got)
	}
}

type frontierFixture struct {
	t           *testing.T
	ctx         context.Context //nolint:containedctx // The fixture owns its bounded frontier context.
	cancel      context.CancelFunc
	result      chan frontierPeerResult
	listener    string
	readResult  bool
	peerStarted bool
	permit      string
	tab         string
	done        string
	helper      string
	gate        string
	dir         string
	generation  cli.ShellCompletionGeneration
}

type frontierPeerResult struct {
	listener string
	err      error
}

type frontierBootstrap struct {
	endpoint   string
	local      string
	listener   string
	capability []byte
}

func newFrontierFixture(t *testing.T) *frontierFixture {
	t.Helper()
	dir := t.TempDir()
	permit := filepath.Join(dir, "permit")
	tab := filepath.Join(dir, "tab")
	done := filepath.Join(dir, "done")
	parent := t.Context()
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	t.Cleanup(cancel)
	return &frontierFixture{
		t:      t,
		ctx:    ctx,
		cancel: cancel,
		result: make(chan frontierPeerResult, 1),
		permit: permit,
		tab:    tab,
		done:   done,
		dir:    dir,
	}
}

func (f *frontierFixture) newTarget(t *testing.T) shelltest.Target[string] {
	t.Helper()
	generate := func(g cli.ShellCompletionGeneration) (string, error) {
		f.generation = g
		quotedTab := shellQuote(f.tab)
		quotedDone := shellQuote(f.done)
		quotedApplication := shellQuote(g.ApplicationName)
		pairs := []string{
			"@SHELLTEST_TAB@", quotedTab,
			"@SHELLTEST_DONE@", quotedDone,
			"@SHELLTEST_APPLICATION@", quotedApplication,
		}
		replacer := strings.NewReplacer(pairs...)
		script := replacer.Replace(frontierCompletionSource)
		return script, nil
	}
	provider := cli.Shell.Custom("frontier-peer", generate)
	bash := bashRuntime(t)
	return bashTarget(t, bash, provider)
}

func (f *frontierFixture) prepareFrontierShell(t *testing.T, setup shelltest.Setup, gate string) {
	t.Helper()
	integration := setup.IntegrationFile("completion.bash")
	quotedIntegration := shellQuote(integration)
	quotedPermit := shellQuote(f.permit)
	boundary := bashBoundary(t)
	pairs := []string{
		"@SHELLTEST_INTEGRATION@", quotedIntegration,
		"@SHELLTEST_PERMIT@", quotedPermit,
		"@SHELLTEST_BOUNDARY@", boundary,
	}
	replacer := strings.NewReplacer(pairs...)
	script := replacer.Replace(frontierStartupSource)
	setup.Env("SHELLTEST_BOUNDARY_HELPER", gate)
	startupValue := setup.File("bashrc", script)
	setup.Args("--noprofile", "--rcfile", startupValue, "-i")
	directory := filepath.Dir(integration)
	f.helper = filepath.Join(directory, "bin", f.generation.ApplicationName)
}

func (f *frontierFixture) startPeer(exchange func() (string, error)) {
	f.peerStarted = true
	go func() {
		listener, err := exchange()
		f.result <- frontierPeerResult{
			listener: listener,
			err:      err,
		}
	}()
}

func (f *frontierFixture) target(t *testing.T, exchange func() (string, error)) shelltest.Target[string] {
	t.Helper()
	target := f.newTarget(t)
	target.Prepare = func(setup shelltest.Setup) error {
		f.gate = setup.CompletionBoundary("\x1d")
		f.prepareFrontierShell(t, setup, f.gate)
		f.startPeer(exchange)
		return nil
	}
	target.Interpret = f.rejectInterpret
	t.Cleanup(func() {
		f.cancel()
		f.settlePeer(t)
	})
	return target
}

func (f *frontierFixture) settlePeer(t *testing.T) {
	t.Helper()
	if f.readResult {
		return
	}
	if !f.peerStarted {
		t.Error("frontier fixture failure: peer never started")
		return
	}
	f.readResult = true
	r := <-f.result
	if r.err != nil {
		t.Errorf("frontier fixture failure: %v", r.err)
		return
	}
	f.listener = r.listener
	owned, err := ownsNativeSocket(f.listener)
	if err != nil {
		t.Errorf("listener release not observed: %v", err)
		return
	}
	if f.listener == "" {
		t.Errorf("listener release not observed: %v", err)
		return
	}
	if owned {
		t.Errorf("listener release not observed: %v", err)
		return
	}
	t.Log("frontier peer completed")
}

func (f *frontierFixture) releasedListenerError() error {
	owned, err := ownsNativeSocket(f.listener)
	if err != nil {
		return errors.New("listener release not observed")
	}
	if f.listener == "" {
		return errors.New("listener release not observed")
	}
	if owned {
		return errors.New("listener release not observed")
	}
	return nil
}

func (f *frontierFixture) rejectInterpret(_ shelltest.Observation) (string, error) {
	f.t.Error("unexpected frontier interpretation")
	f.settlePeer(f.t)
	if err := f.releasedListenerError(); err != nil {
		return "", err
	}
	return "", errors.New("unexpected frontier interpretation")
}

func (f *frontierFixture) interpretReleased(o shelltest.Observation) (string, error) {
	f.settlePeer(f.t)
	if err := f.releasedListenerError(); err != nil {
		return "", err
	}
	lines := o.ScreenLines()
	text := strings.Join(lines, "\n")
	return text, nil
}

func (f *frontierFixture) bootstrap() (frontierBootstrap, error) {
	bootstrap, err := awaitNativeFile(f.ctx, f.helper+".shelltest-bootstrap")
	if err != nil {
		return frontierBootstrap{}, err
	}
	lines := strings.Split(string(bootstrap), "\n")
	if len(lines) != 4 {
		return frontierBootstrap{}, errors.New("bad bootstrap")
	}
	if lines[0] != "commandment-shelltest-bridge-v1" {
		return frontierBootstrap{}, errors.New("bad bootstrap")
	}
	if lines[3] != "" {
		return frontierBootstrap{}, errors.New("bad bootstrap")
	}
	address, err := net.ResolveTCPAddr("tcp4", lines[1])
	if err != nil {
		return frontierBootstrap{}, fmt.Errorf("resolve bridge address: %w", err)
	}
	local := fmt.Sprintf("0100007F:%04X", address.Port)
	identifyListener := func() (string, bool) { return nativeSocketIdentity(local, "00000000:0000", "0A") }
	listener, err := awaitNativeFact(f.ctx, identifyListener)
	if err != nil {
		return frontierBootstrap{}, fmt.Errorf("listen socket: %w", err)
	}
	capability, err := hex.DecodeString(lines[2])
	if err != nil {
		return frontierBootstrap{}, fmt.Errorf("bad capability: %w", err)
	}
	if len(capability) != 32 {
		return frontierBootstrap{}, fmt.Errorf("bad capability: %w", err)
	}
	return frontierBootstrap{
		endpoint:   lines[1],
		local:      local,
		listener:   listener,
		capability: capability,
	}, nil
}

func (f *frontierFixture) publishStartup() error {
	if err := os.WriteFile(f.permit, []byte("ready"), 0o600); err != nil {
		return fmt.Errorf("publish startup permit: %w", err)
	}
	return nil
}

func (f *frontierFixture) awaitTab() error {
	if _, err := awaitNativeFile(f.ctx, f.tab); err != nil {
		return err
	}
	return nil
}

func authenticateFrontierPeer(ctx context.Context, endpoint string, capability []byte, allowance time.Duration) (net.Conn, error) {
	connection, err := (&net.Dialer{}).DialContext(ctx, "tcp4", endpoint)
	if err != nil {
		return nil, fmt.Errorf("dial bridge: %w", err)
	}
	now := time.Now()
	readDeadline := now.Add(allowance)
	if err := connection.SetDeadline(readDeadline); err != nil {
		_ = connection.Close()
		return nil, fmt.Errorf("set peer deadline: %w", err)
	}
	// Complete authentication while the startup gate is held. The short
	// admission deadline is not a request-body allowance.
	capabilityReader := bytes.NewReader(capability)
	if _, err := io.Copy(connection, capabilityReader); err != nil {
		_ = connection.Close()
		return nil, fmt.Errorf("authenticate peer: %w", err)
	}
	return connection, nil
}

func (f *frontierFixture) connect(b frontierBootstrap) (net.Conn, error) {
	return authenticateFrontierPeer(f.ctx, b.endpoint, b.capability, 30*time.Second)
}

func (f *frontierFixture) connectDrain(b frontierBootstrap) (net.Conn, error) {
	return authenticateFrontierPeer(f.ctx, b.endpoint, b.capability, 15*time.Second)
}

func (f *frontierFixture) awaitEpoch() ([]byte, error) {
	return awaitNativeFile(f.ctx, f.helper+".shelltest-bootstrap.arm")
}

func (f *frontierFixture) requestFrame(epoch []byte) []byte {
	argumentCount := peerCount([]byte{1}, 1)
	payload := peerString(argumentCount, f.helper)
	payload = peerCount(payload, 2)
	payload = peerString(payload, f.generation.ActivationEnvironment+"="+f.generation.ActivationValue)
	payload = peerString(payload, "EXCHANGE_CANARY=peer")
	directoryValue := filepath.Dir(f.helper)
	directory := filepath.Dir(directoryValue)
	payload = peerString(payload, directory)
	payload = peerString(payload, string(epoch))
	payload = peerString(payload, wireRecordsRequest+"end\n")
	payloadCount := peerCount(nil, len(payload))
	return append(payloadCount, payload...)
}

func (f *frontierFixture) awaitSeal(listener string) error {
	observeRelease := func() (bool, bool) {
		owned, err := ownsNativeSocket(listener)
		return true, err == nil && !owned
	}
	if _, err := awaitNativeFact(f.ctx, observeRelease); err != nil {
		return fmt.Errorf("held boundary did not seal: %w", err)
	}
	return nil
}

func openFrontierExchange(f *frontierFixture) (frontierBootstrap, net.Conn, []byte, error) {
	b, err := f.bootstrap()
	if err != nil {
		return frontierBootstrap{}, nil, nil, err
	}
	if err := f.publishStartup(); err != nil {
		return b, nil, nil, err
	}
	if err := f.awaitTab(); err != nil {
		return b, nil, nil, err
	}
	connection, err := f.connect(b)
	if err != nil {
		return b, nil, nil, err
	}
	epoch, err := f.awaitEpoch()
	if err != nil {
		_ = connection.Close()
		return b, nil, nil, err
	}
	frame := f.requestFrame(epoch)
	if err := nativeFrontierResponse(connection, frame); err != nil {
		_ = connection.Close()
		return b, nil, nil, err
	}
	return b, connection, frame, nil
}

func openFrontierDrain(f *frontierFixture) (frontierBootstrap, net.Conn, net.Conn, error) {
	b, first, frame, err := openFrontierExchange(f)
	if err != nil {
		return frontierBootstrap{}, nil, nil, err
	}
	second, err := f.connectDrain(b)
	if err != nil {
		_ = first.Close()
		return b, nil, nil, err
	}
	if err := nativeFrontierResponse(second, frame); err != nil {
		_ = first.Close()
		_ = second.Close()
		return b, nil, nil, err
	}
	return b, first, second, nil
}

func sealFrontierDrain(f *frontierFixture, b frontierBootstrap, first net.Conn) error {
	if err := finishFrontierExchange(first, f.done); err != nil {
		return err
	}
	return f.awaitSeal(b.listener)
}

func (f *frontierFixture) exchangeAfterArm() (string, error) {
	b, connection, _, err := openFrontierExchange(f)
	if err != nil {
		return "", err
	}
	defer func() { _ = connection.Close() }()
	return b.listener, finishFrontierExchange(connection, f.done)
}

func (f *frontierFixture) drainAdmittedExchange() (string, error) {
	b, first, second, err := openFrontierDrain(f)
	if err != nil {
		if b.listener != "" {
			return b.listener, err
		}
		return "", err
	}
	defer func() { _ = first.Close() }()
	defer func() { _ = second.Close() }()
	if err := sealFrontierDrain(f, b, first); err != nil {
		return b.listener, err
	}
	if err := finishFrontierExchange(second, f.done); err != nil {
		return b.listener, err
	}
	return b.listener, nil
}

func awaitNativeFact[T any](ctx context.Context, read func() (T, bool)) (T, error) {
	for {
		if value, ok := read(); ok {
			return value, nil
		}
		select {
		case <-ctx.Done():
			var zero T
			cause := context.Cause(ctx)
			return zero, fmt.Errorf("await native fact: %w", cause)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func awaitNativeFile(ctx context.Context, path string) ([]byte, error) {
	read := func() ([]byte, bool) {
		data, err := os.ReadFile(path) //nolint:gosec // Independent test-owned native file.
		return data, err == nil && len(data) > 0
	}
	return awaitNativeFact(ctx, read)
}

func ownsNativeSocket(inode string) (bool, error) {
	fd, err := nativeSocketDescriptor(inode)
	return fd >= 0, err
}

func nativeSocketDescriptor(inode string) (int, error) {
	pid := os.Getpid()
	return nativeSocketDescriptorFor(pid, inode)
}

func nativeSocketDescriptorFor(controller int, inode string) (int, error) {
	text := strconv.Itoa(controller)
	base := filepath.Join("/proc", text, "fd")
	entries, err := os.ReadDir(base)
	if err != nil {
		return -1, fmt.Errorf("enumerate native descriptors: %w", err)
	}
	want := "socket:[" + inode + "]"
	for _, entry := range entries {
		name := entry.Name()
		path := filepath.Join(base, name)
		if target, err := os.Readlink(path); err == nil && target == want {
			nameValue := entry.Name()
			fd, err := strconv.Atoi(nameValue)
			if err != nil {
				return -1, fmt.Errorf("parse native socket descriptor: %w", err)
			}
			return fd, nil
		}
	}
	return -1, nil
}

func nativeSocketIdentity(local, remote, state string) (string, bool) {
	pid := os.Getpid()
	return nativeSocketIdentityFor(pid, local, remote, state)
}

func nativeSocketIdentityFor(controller int, local, remote, state string) (string, bool) {
	controllerName := strconv.Itoa(controller)
	path := filepath.Join("/proc", controllerName, "net/tcp")
	data, err := os.ReadFile(path) //nolint:gosec // Read only the selected test-owned native identity or record.
	if err != nil {
		return "", false
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 10 && fields[1] == local && fields[2] == remote && fields[3] == state && fields[9] != "0" {
			if fd, err := nativeSocketDescriptorFor(controller, fields[9]); err == nil && fd >= 0 {
				return fields[9], true
			}
		}
	}
	return "", false
}

func nativeFrontierResponse(connection net.Conn, frame []byte) error {
	reader := bytes.NewReader(frame)
	if _, err := io.Copy(connection, reader); err != nil {
		return fmt.Errorf("send request: %w", err)
	}
	var header [4]byte
	if _, err := io.ReadFull(connection, header[:]); err != nil {
		return fmt.Errorf("read response header: %w", err)
	}
	length := binary.BigEndian.Uint32(header[:])
	if length > 8<<20 {
		return errors.New("bad response length")
	}
	response := make([]byte, int(length))
	_, err := io.ReadFull(connection, response)
	if err != nil {
		return fmt.Errorf("response %q: %w", response, err)
	}
	if !bytes.Contains(response, []byte("item\t0\tremote\t")) {
		return fmt.Errorf("response %q: %w", response, err)
	}
	return nil
}

func finishFrontierExchange(connection net.Conn, done string) error {
	frame := peerCount(nil, 1)
	reader := bytes.NewReader(append(frame, 1))
	if _, err := io.Copy(connection, reader); err != nil {
		return fmt.Errorf("send acknowledgement: %w", err)
	}
	if err := connection.Close(); err != nil {
		return fmt.Errorf("close peer connection: %w", err)
	}
	if err := os.WriteFile(done, []byte("completed"), 0o600); err != nil {
		return fmt.Errorf("publish completed exchange: %w", err)
	}
	return nil
}
