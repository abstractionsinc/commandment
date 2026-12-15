package shelltest

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
)

const (
	bridgeRequestFrameLimit   = 16 << 20
	bridgeResponseFrameLimit  = 8 << 20
	bridgeAckFrameLimit       = 1
	bridgeStdinLimit          = 8 << 20
	bridgeRequestElementLimit = 65_536
	bridgeStringLimit         = 1 << 20
)

type helperRequest struct {
	args             []string
	environ          []string
	workingDirectory string
	stdin            []byte
	encodedEpoch     string
}

// observePeerClose reports the actual read cause independently of whether
// the peer closed without trailing bytes. Each caller owns its operation error.
func observePeerClose(connection net.Conn) (bool, error) {
	var trailing [1]byte
	count, err := connection.Read(trailing[:])
	if count != 0 {
		return false, err //nolint:wrapcheck // Each caller owns the close-observation operation context.
	}
	return errors.Is(err, io.EOF), err
}

func writeBridgeFrame(connection net.Conn, payload []byte, limit int) error {
	size := len(payload)
	if size > limit {
		return errBridgeFrameLimit
	}
	// #nosec G115 -- fixed caller limits fit uint32 and size <= limit.
	length := uint32(size)
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], length)
	if err := writeAll(connection, header[:]); err != nil {
		failure := bridgeFrameError{
			operation: writeFrameHeader,
			cause:     err,
		}
		return failure
	}
	if err := writeAll(connection, payload); err != nil {
		failure := bridgeFrameError{
			operation: writeFramePayload,
			cause:     err,
		}
		return failure
	}
	return nil
}

// readBridgeFrame reads a fixed-limit response or acknowledgement frame.
func readBridgeFrame(connection net.Conn, limit int) ([]byte, error) {
	length, err := readFrameLength(connection, limit)
	if err != nil {
		return nil, err
	}
	if length == 0 {
		return nil, nil
	}
	payload := make([]byte, length)
	if err := readFrameBody(connection, payload); err != nil {
		return nil, err
	}
	return payload, nil
}

// readRequestFrame admits the actual request discriminator before allocating its body.
func readRequestFrame(connection net.Conn) ([]byte, error) {
	length, err := readFrameLength(connection, bridgeRequestFrameLimit)
	if err != nil {
		return nil, err
	}
	if length == 0 {
		return nil, nil
	}
	var version [1]byte
	if _, err := io.ReadFull(connection, version[:]); err != nil {
		failure := bridgeFrameError{
			operation: readFrameVersion,
			cause:     err,
		}
		return nil, failure
	}
	if version[0] == boundaryGateVersion {
		if length > boundaryGateFrameLimit {
			return nil, errBridgeVersionLimit
		}
	}
	payload := make([]byte, length)
	payload[0] = version[0]
	if err := readFrameBody(connection, payload[1:]); err != nil {
		return nil, err
	}
	return payload, nil
}

func readFrameLength(connection net.Conn, limit int) (int, error) {
	var header [4]byte
	if _, err := io.ReadFull(connection, header[:]); err != nil {
		failure := bridgeFrameError{
			operation: readFrameHeader,
			cause:     err,
		}
		return 0, failure
	}
	length := binary.BigEndian.Uint32(header[:])
	if int64(length) > int64(limit) {
		return 0, errBridgeFrameLimit
	}
	// #nosec G115 -- length fits the admitted int limit.
	return int(length), nil
}

func readFrameBody(connection net.Conn, payload []byte) error {
	if _, err := io.ReadFull(connection, payload); err != nil {
		failure := bridgeFrameError{
			operation: readFramePayload,
			cause:     err,
		}
		return failure
	}
	return nil
}

// encode validates the complete extent before allocation.
// Encoding cannot encounter an external writer failure: only the subsequent
// framed transport owns partial writes and transport errors.
func (r helperRequest) encode() ([]byte, error) {
	if len(r.args) > bridgeRequestElementLimit {
		return nil, errBridgeRequestLimit
	}
	if len(r.environ) > bridgeRequestElementLimit {
		return nil, errBridgeRequestLimit
	}
	const uint32Size = 4
	const fixedSize = 1 + 5*uint32Size // Version, two collection counts, cwd, epoch, stdin lengths.
	size := int64(fixedSize + len(r.stdin))
	collections := [][]string{r.args, r.environ}
	scalars := []string{r.workingDirectory, r.encodedEpoch}
	for _, values := range collections {
		for _, value := range values {
			if len(value) > bridgeStringLimit {
				return nil, errBridgeValueLimit
			}
			size += int64(len(value))
		}
	}
	for _, value := range scalars {
		if len(value) > bridgeStringLimit {
			return nil, errBridgeValueLimit
		}
		size += int64(len(value))
	}
	size += uint32Size * int64(len(r.args)+len(r.environ))
	if size > bridgeRequestFrameLimit {
		return nil, errBridgeRequestFrameLimit
	}
	encoded := make([]byte, 1, int(size))
	encoded[0] = 1
	for _, values := range collections {
		// #nosec G115 -- the collection counts were bounded before allocation.
		encoded = binary.BigEndian.AppendUint32(encoded, uint32(len(values)))
		for _, value := range values {
			encoded = appendString(encoded, value)
		}
	}
	for _, value := range scalars {
		encoded = appendString(encoded, value)
	}
	// #nosec G115 -- the stdin length was bounded before allocation.
	encoded = binary.BigEndian.AppendUint32(encoded, uint32(len(r.stdin)))
	return append(encoded, r.stdin...), nil
}

// The only callers establish the string limit and complete frame extent.
func appendString(encoded []byte, value string) []byte {
	// #nosec G115 -- helperRequest.encode bounds every string.
	encoded = binary.BigEndian.AppendUint32(encoded, uint32(len(value)))
	return append(encoded, value...)
}

func decodeHelperRequest(payload []byte) (helperRequest, error) {
	reader := bytes.NewReader(payload)
	version, err := reader.ReadByte()
	if err != nil {
		failure := bridgeFrameError{
			operation: readRequestVersion,
			cause:     err,
		}
		return helperRequest{}, failure
	}
	if version != 1 {
		return helperRequest{}, errInvalidBridgeRequestVersion
	}
	args, err := readStrings(reader)
	if err != nil {
		return helperRequest{}, err
	}
	environ, err := readStrings(reader)
	if err != nil {
		return helperRequest{}, err
	}
	workingDirectory, err := readString(reader)
	if err != nil {
		return helperRequest{}, err
	}
	encodedEpoch, err := readString(reader)
	if err != nil {
		return helperRequest{}, err
	}
	stdin, err := readBytes(reader, bridgeStdinLimit)
	if err != nil {
		return helperRequest{}, err
	}
	if reader.Len() != 0 {
		return helperRequest{}, errTrailingBridgeRequest
	}
	request := helperRequest{
		args:             args,
		environ:          environ,
		workingDirectory: workingDirectory,
		stdin:            stdin,
		encodedEpoch:     encodedEpoch,
	}
	return request, nil
}

func readStrings(reader *bytes.Reader) ([]string, error) {
	count, err := readUint32(reader)
	if err != nil {
		return nil, err
	}
	if count > bridgeRequestElementLimit {
		return nil, errBridgeElementLimit
	}
	// #nosec G115 -- the element-limit check above proves count fits in int on supported targets.
	n := int(count)
	const encodedLengthBytes = 4
	if n > reader.Len()/encodedLengthBytes {
		return nil, errInvalidBridgeCollectionLength
	}
	if n == 0 {
		return nil, nil
	}
	values := make([]string, n)
	for index := range values {
		values[index], err = readString(reader)
		if err != nil {
			return nil, err
		}
	}
	return values, nil
}

func readString(reader *bytes.Reader) (string, error) {
	value, err := readBytes(reader, bridgeStringLimit)
	return string(value), err
}

func readBytes(reader *bytes.Reader, limit int) ([]byte, error) {
	length, err := readUint32(reader)
	if err != nil {
		return nil, err
	}
	remaining := reader.Len()
	if int64(length) > int64(limit) {
		return nil, errInvalidBridgeValueLength
	}
	if int64(length) > int64(remaining) {
		return nil, errInvalidBridgeValueLength
	}
	if length == 0 {
		return nil, nil
	}
	// #nosec G115 -- length fits the int limit and acquired extent.
	value := make([]byte, int(length))
	_, _ = io.ReadFull(reader, value)
	return value, nil
}

func readUint32(reader *bytes.Reader) (uint32, error) {
	var encoded [4]byte
	if _, err := io.ReadFull(reader, encoded[:]); err != nil {
		failure := bridgeFrameError{
			operation: readFrameInteger,
			cause:     err,
		}
		return 0, failure
	}
	value := binary.BigEndian.Uint32(encoded[:])
	return value, nil
}

var (
	errBridgeFrameLimit              = errors.New("shelltest: application bridge frame exceeds limit")
	errBridgeVersionLimit            = errors.New("shelltest: application bridge frame exceeds version limit")
	errBridgeRequestLimit            = errors.New("shelltest: application bridge request exceeds limit")
	errBridgeValueLimit              = errors.New("shelltest: application bridge value exceeds limit")
	errBridgeRequestFrameLimit       = errors.New("shelltest: application bridge request exceeds frame limit")
	errTrailingBridgeRequest         = errors.New("shelltest: trailing application bridge request data")
	errBridgeElementLimit            = errors.New("shelltest: application bridge request element count exceeds limit")
	errInvalidBridgeCollectionLength = errors.New("shelltest: invalid application bridge collection length")
	errInvalidBridgeValueLength      = errors.New("shelltest: invalid application bridge value length")
	errInvalidBridgeRequestVersion   = errors.New("shelltest: invalid application bridge request version")
)

type bridgeFrameOperation string

const (
	writeFrameHeader   bridgeFrameOperation = "write application bridge frame header"
	writeFramePayload  bridgeFrameOperation = "write application bridge frame payload"
	readFrameHeader    bridgeFrameOperation = "read application bridge frame header"
	readFrameVersion   bridgeFrameOperation = "read application bridge frame version"
	readFramePayload   bridgeFrameOperation = "read application bridge frame payload"
	readRequestVersion bridgeFrameOperation = "invalid application bridge request version"
	readFrameInteger   bridgeFrameOperation = "read application bridge integer"
)

type bridgeFrameError struct {
	operation bridgeFrameOperation
	cause     error
}

func (e bridgeFrameError) Error() string {
	return failureText(string(e.operation), "", e.cause)
}

func (e bridgeFrameError) Unwrap() error { return e.cause }
