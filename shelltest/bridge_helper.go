package shelltest

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"time"
)

const (
	bootstrapSuffix        = ".shelltest-bootstrap"
	captureBootstrap       = "commandment-shelltest-capture-v1\n"
	helperSidecarLimit     = 256
	helperUsageExitCode    = 2
	bridgeDialTimeout      = 5 * time.Second
	bridgeAdmissionTimeout = 2 * time.Second
	bridgeRequestTimeout   = 10 * time.Second
	bridgeResponseTimeout  = 60 * time.Second
	bridgeAckTimeout       = 5 * time.Second
)

const (
	bridgeHost             = "127.0.0.1"
	bridgeBootstrapVersion = "commandment-shelltest-bridge-v1"
)

type bridgeBootstrap struct {
	endpoint   string
	capability bridgeCapability
}

func (b *bridge) materializeHelper(workspace string, generated generatedIntegration) error {
	executable, err := os.Executable()
	if err != nil {
		failure := bridgeHelperError{
			operation: resolveBridgeHelper,
			cause:     err,
		}
		return failure
	}
	if err := copyWorkspaceExecutable(workspace, generated.helper, executable); err != nil {
		failure := bridgeHelperError{
			operation: copyBridgeHelper,
			cause:     err,
		}
		return failure
	}
	bootstrap := b.bootstrap.encode()
	if len(bootstrap) > helperSidecarLimit {
		return errBridgeBootstrapLimit
	}
	source := bytes.NewReader(bootstrap)
	if err := createWorkspaceFile(workspace, generated.bootstrap, source); err != nil {
		failure := bridgeHelperError{
			operation: createBridgeBootstrap,
			cause:     err,
		}
		return failure
	}
	b.workspace = workspace
	b.armMarker = generated.armMarker
	return nil
}

func (b bridgeBootstrap) encode() []byte {
	const bootstrapNewlines = 3
	capabilitySize := hex.EncodedLen(len(b.capability))
	encoded := make([]byte, 0, len(bridgeBootstrapVersion)+len(b.endpoint)+capabilitySize+bootstrapNewlines)
	encoded = append(encoded, bridgeBootstrapVersion...)
	encoded = append(encoded, '\n')
	encoded = append(encoded, b.endpoint...)
	encoded = append(encoded, '\n')
	encoded = hex.AppendEncode(encoded, b.capability[:])
	return append(encoded, '\n')
}

func decodeBridgeBootstrap(data []byte) (bridgeBootstrap, error) {
	version, rest, ok := bytes.Cut(data, []byte{'\n'})
	if !ok {
		return bridgeBootstrap{}, errInvalidBridgeBootstrap
	}
	if !bytes.Equal(version, []byte(bridgeBootstrapVersion)) {
		return bridgeBootstrap{}, errInvalidBridgeBootstrap
	}
	endpointBytes, rest, ok := bytes.Cut(rest, []byte{'\n'})
	if !ok {
		return bridgeBootstrap{}, errInvalidBridgeBootstrap
	}
	encoded, trailing, ok := bytes.Cut(rest, []byte{'\n'})
	if !ok {
		return bridgeBootstrap{}, errInvalidBridgeBootstrap
	}
	if len(trailing) != 0 {
		return bridgeBootstrap{}, errInvalidBridgeBootstrap
	}
	endpoint := string(endpointBytes)
	address, err := netip.ParseAddrPort(endpoint)
	if err != nil {
		return bridgeBootstrap{}, errInvalidBridgeEndpoint
	}
	host := address.Addr()
	if host.String() != bridgeHost {
		return bridgeBootstrap{}, errInvalidBridgeEndpoint
	}
	if address.Port() == 0 {
		return bridgeBootstrap{}, errInvalidBridgeEndpoint
	}
	var capability bridgeCapability
	size := hex.EncodedLen(len(capability))
	if len(encoded) != size {
		return bridgeBootstrap{}, errInvalidBridgeCapability
	}
	for _, value := range encoded {
		if value >= 'A' && value <= 'F' {
			return bridgeBootstrap{}, errInvalidBridgeCapability
		}
	}
	if _, err := hex.Decode(capability[:], encoded); err != nil {
		return bridgeBootstrap{}, errInvalidBridgeCapability
	}
	bootstrap := bridgeBootstrap{
		endpoint:   endpoint,
		capability: capability,
	}
	return bootstrap, nil
}

//nolint:gochecknoinits // The copied helper must branch before testing package startup; the adjacent sidecar is its only discriminator.
func init() {
	executable, err := os.Executable()
	if err != nil {
		return
	}
	path := executable + bootstrapSuffix
	// #nosec G304 -- the sidecar path is derived only from os.Executable().
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		helperDiagnostic("bootstrap", err)
		os.Exit(helperUsageExitCode)
	}
	reader := io.LimitReader(file, helperSidecarLimit+1)
	data, readErr := io.ReadAll(reader)
	closeErr := file.Close()
	if readErr != nil {
		helperDiagnostic("bootstrap read", readErr)
	}
	if closeErr != nil {
		helperDiagnostic("bootstrap close", closeErr)
	}
	if readErr != nil || closeErr != nil {
		os.Exit(helperUsageExitCode)
	}
	if len(data) > helperSidecarLimit {
		helperDiagnostic("bootstrap exceeds limit", nil)
		os.Exit(helperUsageExitCode)
	}
	if bytes.Equal(data, []byte(captureBootstrap)) {
		status := runNativeCapture()
		os.Exit(status)
	}
	if payload, ok := bytes.CutPrefix(data, []byte(boundaryBootstrapPrefix)); ok {
		status := runBoundaryHelper(payload)
		os.Exit(status)
	}
	bootstrap, err := decodeBridgeBootstrap(data)
	if err != nil {
		helperDiagnostic("bootstrap decode", err)
		os.Exit(helperUsageExitCode)
	}
	status := runBridgeHelper(bootstrap)
	os.Exit(status)
}

func runBridgeHelper(bootstrap bridgeBootstrap) int {
	workingDirectory, err := os.Getwd()
	if err != nil {
		helperDiagnostic("working directory", err)
		return helperUsageExitCode
	}
	executable, err := os.Executable()
	if err != nil {
		helperDiagnostic("helper executable", err)
		return helperUsageExitCode
	}
	markerFile, err := os.Open(executable + bootstrapSuffix + ".arm") //nolint:gosec // helper-owned private sidecar path.
	var encodedEpoch []byte
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			helperDiagnostic("arm marker open", err)
			return helperUsageExitCode
		}
	} else {
		var ok bool
		encodedEpoch, ok = readHelperMarker(markerFile)
		if !ok {
			return helperUsageExitCode
		}
	}
	reader := io.LimitReader(os.Stdin, bridgeStdinLimit+1)
	stdin, err := io.ReadAll(reader)
	if err != nil {
		helperDiagnostic("stdin", err)
		return helperUsageExitCode
	}
	if len(stdin) > bridgeStdinLimit {
		helperDiagnostic("stdin", nil)
		return helperUsageExitCode
	}

	environment := os.Environ()
	epoch := string(encodedEpoch)
	request := helperRequest{
		args:             os.Args,
		environ:          environment,
		workingDirectory: workingDirectory,
		stdin:            stdin,
		encodedEpoch:     epoch,
	}
	payload, err := request.encode()
	if err != nil {
		helperDiagnostic("request", err)
		return helperUsageExitCode
	}
	parent := context.Background()
	ctx, cancel := context.WithTimeout(parent, bridgeDialTimeout)
	defer cancel()
	var dialer net.Dialer
	connection, err := dialer.DialContext(ctx, "tcp4", bootstrap.endpoint)
	if err != nil {
		helperDiagnostic("connect", err)
		return helperUsageExitCode
	}
	defer func() { _ = connection.Close() }()
	admissionTime := time.Now()
	admissionDeadline := admissionTime.Add(bridgeAdmissionTimeout)
	if err := connection.SetWriteDeadline(admissionDeadline); err != nil {
		return helperUsageExitCode
	}
	if err := writeAll(connection, bootstrap.capability[:]); err != nil {
		helperDiagnostic("capability", err)
		return helperUsageExitCode
	}
	requestTime := time.Now()
	requestDeadline := requestTime.Add(bridgeRequestTimeout)
	if err := connection.SetWriteDeadline(requestDeadline); err != nil {
		return helperUsageExitCode
	}
	if err := writeBridgeFrame(connection, payload, bridgeRequestFrameLimit); err != nil {
		helperDiagnostic("request", err)
		return helperUsageExitCode
	}
	responseTime := time.Now()
	responseDeadline := responseTime.Add(bridgeResponseTimeout)
	if err := connection.SetReadDeadline(responseDeadline); err != nil {
		return helperUsageExitCode
	}
	response, err := readBridgeFrame(connection, bridgeResponseFrameLimit)
	if err != nil {
		helperDiagnostic("response", err)
		return helperUsageExitCode
	}
	if err := writeAll(os.Stdout, response); err != nil {
		helperDiagnostic("stdout", err)
		return helperUsageExitCode
	}
	ackTime := time.Now()
	ackDeadline := ackTime.Add(bridgeAckTimeout)
	if err := connection.SetWriteDeadline(ackDeadline); err != nil {
		return helperUsageExitCode
	}
	if err := writeBridgeFrame(connection, []byte{1}, bridgeAckFrameLimit); err != nil {
		helperDiagnostic("acknowledgement", err)
		return helperUsageExitCode
	}
	return 0
}

// readHelperMarker consumes the helper-owned arm sidecar and reports each
// independent read, close and limit failure before the helper proceeds.
func readHelperMarker(markerFile *os.File) ([]byte, bool) {
	reader := io.LimitReader(markerFile, helperSidecarLimit+1)
	encodedEpoch, readErr := io.ReadAll(reader)
	closeErr := markerFile.Close()
	if readErr != nil {
		helperDiagnostic("arm marker read", readErr)
	}
	if closeErr != nil {
		helperDiagnostic("arm marker close", closeErr)
	}
	if readErr != nil || closeErr != nil {
		return nil, false
	}
	if len(encodedEpoch) > helperSidecarLimit {
		helperDiagnostic("arm marker read", errArmMarkerLimit)
		return nil, false
	}
	return encodedEpoch, true
}

func helperDiagnostic(subject string, err error) {
	var detail string
	if err != nil {
		detail = err.Error()
	}
	writeHelperDiagnostic(subject, detail)
}

func writeHelperDiagnostic(subject, detail string) {
	detail = boundedFailureDetail(detail)
	if detail == "" {
		_, _ = fmt.Fprintf(os.Stderr, "shelltest helper: %s\n", subject)
		return
	}
	_, _ = fmt.Fprintf(os.Stderr, "shelltest helper: %s: %s\n", subject, detail)
}

var (
	errBridgeBootstrapLimit    = errors.New("shelltest: application bridge bootstrap exceeds limit")
	errInvalidBridgeBootstrap  = errors.New("shelltest: invalid application bridge bootstrap")
	errInvalidBridgeEndpoint   = errors.New("shelltest: invalid application bridge endpoint")
	errInvalidBridgeCapability = errors.New("shelltest: invalid application bridge capability")
	errArmMarkerLimit          = errors.New("shelltest: arm marker exceeds limit")
)

type bridgeHelperOperation string

const (
	resolveBridgeHelper   bridgeHelperOperation = "resolve shelltest helper executable"
	copyBridgeHelper      bridgeHelperOperation = "copy shelltest helper executable"
	createBridgeBootstrap bridgeHelperOperation = "create application bridge bootstrap"
)

type bridgeHelperError struct {
	operation bridgeHelperOperation
	cause     error
}

func (e bridgeHelperError) Error() string {
	return failureText(string(e.operation), "", e.cause)
}

func (e bridgeHelperError) Unwrap() error { return e.cause }
