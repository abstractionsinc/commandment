package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"
)

const wireRecordsRequest = "records\nshell\tbash\t5.2\ninput\texact\t1\t0\t2\targument-bytes\nword\t0\tre\texact\n"

type peerResult struct {
	ResponseText string `json:"response_text"`
	AckWritten   bool   `json:"ack_written"`
	NoiseChecked bool   `json:"noise_checked"`
	NoiseBytes   int    `json:"noise_bytes"`
	NoiseEOF     bool   `json:"noise_eof"`
}

func main() {
	if err := run(context.Background()); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	scenario := os.Getenv("SHELLTEST_APPLICATION_PEER")
	if scenario == "" {
		return errors.New("missing SHELLTEST_APPLICATION_PEER")
	}
	bootstrap, err := readBootstrap()
	if err != nil {
		return err
	}

	var result peerResult
	request := wireRecordsRequest
	switch scenario {
	case "valid":
	case "empty-shell-version":
		request = strings.Replace(request, "shell\tbash\t5.2", "shell\tbash\t", 1)
	case "noise":
		noiseBytes, noiseEOF, noiseErr := sendRejectedNoise(ctx, bootstrap.endpoint, bootstrap.capability)
		if noiseErr != nil {
			return noiseErr
		}
		result.NoiseChecked = true
		result.NoiseBytes = noiseBytes
		result.NoiseEOF = noiseEOF
	default:
		return fmt.Errorf("unexpected application peer scenario %q", scenario)
	}

	args := []string{bootstrap.helper}
	payload := buildPayload(bootstrap, args, bootstrap.activation, request)
	frame := buildFrame(bootstrap.capability, payload)

	conn, err := dialPeer(ctx, bootstrap.endpoint)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()

	if err := writeFragmentedFrame(conn, frame); err != nil {
		return err
	}
	response, err := readResponse(conn)
	if err != nil {
		return err
	}
	result.ResponseText = string(response)

	ackHeader := appendCount(nil, 1)
	ackPacket := append(ackHeader, 1)
	if _, err := conn.Write(ackPacket); err != nil {
		return fmt.Errorf("write acknowledgement: %w", err)
	}
	result.AckWritten = true

	if resultPath := os.Getenv("SHELLTEST_PEER_RESULT"); resultPath != "" {
		encoded, err := json.Marshal(result)
		if err != nil {
			return fmt.Errorf("marshal peer result: %w", err)
		}
		if err := os.WriteFile(resultPath, encoded, 0o600); err != nil {
			return fmt.Errorf("write peer result: %w", err)
		}
	}
	return nil
}

type peerBootstrap struct {
	endpoint   string
	helper     string
	dir        string
	activation string
	capability []byte
	epoch      []byte
}

func readBootstrap() (peerBootstrap, error) {
	helper := os.Getenv("SHELLTEST_REAL_HELPER")
	if helper == "" {
		return peerBootstrap{}, errors.New("missing SHELLTEST_REAL_HELPER")
	}
	data, err := os.ReadFile(helper + ".shelltest-bootstrap")
	if err != nil {
		return peerBootstrap{}, fmt.Errorf("read bootstrap: %w", err)
	}
	lines := strings.Split(string(data), "\n")
	if len(lines) != 4 || lines[0] != "commandment-shelltest-bridge-v1" || lines[3] != "" || !strings.HasPrefix(lines[1], "127.0.0.1:") {
		return peerBootstrap{}, errors.New("malformed bootstrap file")
	}
	capability, err := hex.DecodeString(lines[2])
	if err != nil || len(capability) != 32 || hex.EncodeToString(capability) != lines[2] {
		return peerBootstrap{}, fmt.Errorf("invalid bootstrap capability: %w", err)
	}
	epoch, err := os.ReadFile(helper + ".shelltest-bootstrap.arm")
	if err != nil || len(epoch) == 0 {
		return peerBootstrap{}, fmt.Errorf("read bootstrap arm: %w", err)
	}
	dir, err := os.Getwd()
	if err != nil {
		return peerBootstrap{}, fmt.Errorf("read working directory: %w", err)
	}
	activation := os.Getenv("SHELLTEST_ACTIVATION")
	return peerBootstrap{
		endpoint:   lines[1],
		helper:     helper,
		dir:        dir,
		activation: activation,
		capability: capability,
		epoch:      epoch,
	}, nil
}

func dialPeer(ctx context.Context, endpoint string) (net.Conn, error) {
	dialer := &net.Dialer{
		Timeout: time.Second,
	}
	conn, err := dialer.DialContext(ctx, "tcp4", endpoint)
	if err != nil {
		return nil, fmt.Errorf("dial peer endpoint: %w", err)
	}
	deadline := time.Now().Add(15 * time.Second)
	if err := conn.SetDeadline(deadline); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("set peer deadline: %w", err)
	}
	return conn, nil
}

func sendRejectedNoise(ctx context.Context, endpoint string, capability []byte) (int, bool, error) {
	dialer := &net.Dialer{
		Timeout: time.Second,
	}
	conn, err := dialer.DialContext(ctx, "tcp4", endpoint)
	if err != nil {
		return 0, false, fmt.Errorf("dial noise endpoint: %w", err)
	}
	defer func() { _ = conn.Close() }()
	wrong := bytes.Clone(capability)
	wrong[0] ^= 0xff
	if _, err := conn.Write(wrong); err != nil {
		return 0, false, fmt.Errorf("write noise capability: %w", err)
	}
	if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		return 0, false, fmt.Errorf("set noise read deadline: %w", err)
	}
	var buf [1]byte
	n, readErr := conn.Read(buf[:])
	return n, errors.Is(readErr, io.EOF), nil
}

func appendCount(payload []byte, size int) []byte {
	return binary.BigEndian.AppendUint32(payload, uint32(size))
}

func appendString(payload []byte, value string) []byte {
	frame := appendCount(payload, len(value))
	return append(frame, value...)
}

func buildPayload(bootstrap peerBootstrap, args []string, activation, request string) []byte {
	payload := appendCount([]byte{1}, len(args))
	for _, arg := range args {
		payload = appendString(payload, arg)
	}
	name, _, _ := strings.Cut(activation, "=")
	payload = appendCount(payload, 3)
	for _, value := range []string{name + "=old", "EXCHANGE_CANARY=peer", activation} {
		payload = appendString(payload, value)
	}
	payload = appendString(payload, bootstrap.dir)
	payload = appendString(payload, string(bootstrap.epoch))
	payload = appendString(payload, request+"end\n")
	return payload
}

func buildFrame(capability, payload []byte) []byte {
	frameCapability := bytes.Clone(capability)
	payloadCount := appendCount(nil, len(payload))
	frame := append(frameCapability, payloadCount...)
	return append(frame, payload...)
}

func writeFragmentedFrame(conn net.Conn, frame []byte) error {
	for len(frame) > 0 {
		n := min(3, len(frame))
		reader := bytes.NewReader(frame[:n])
		if _, err := io.Copy(conn, reader); err != nil {
			return fmt.Errorf("write fragmented frame: %w", err)
		}
		frame = frame[n:]
	}
	return nil
}

func readResponse(conn net.Conn) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		return nil, fmt.Errorf("read response header: %w", err)
	}
	length := binary.BigEndian.Uint32(header[:])
	if length > 8<<20 {
		return nil, fmt.Errorf("response length %d exceeds limit", length)
	}
	response := make([]byte, int(length))
	if _, err := io.ReadFull(conn, response); err != nil {
		return nil, fmt.Errorf("read response payload: %w", err)
	}
	return response, nil
}
