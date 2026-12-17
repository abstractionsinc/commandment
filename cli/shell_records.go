package cli

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// shellCompletionRecordsReadError retains a failed field read independently
// of whether the protocol boundary classifies it as malformed framing.
type shellCompletionRecordsReadError struct{ cause error }

func (e shellCompletionRecordsReadError) Error() string {
	return "read Records field: " + e.cause.Error()
}

func (e shellCompletionRecordsReadError) Unwrap() error { return e.cause }

const (
	shellTokenInput       = "input"
	shellTokenShell       = "shell"
	shellTokenEnd         = "end"
	shellRecordFieldCount = 2
	inputRecordFieldCount = 5
	wordRecordFieldCount  = 3
	hexNibbleShift        = 4
	hexUpperLetterOffset  = 10
)

func decodeRecords(reader io.Reader) (shellRequest, error) {
	request := shellRequest{
		matching: shellMatchingPrefix,
	}
	const (
		responseRecord = iota + 1
		shellRecord
		inputRecord
		wordRecord
		matchingRecord
		capabilityRecord
		nativeRecord
	)
	stage := 0
	var capabilities []string
	var nativeCapabilities []string
	accept := func(kind string, fields []string) error {
		switch kind {
		case "response-encoding":
			if stage != 0 {
				return errInvalidShellCompletionAdapter
			}
			if len(fields) != 1 {
				return errInvalidShellCompletionAdapter
			}
			stage = responseRecord
			codec, ok := parseShellCodec(fields[0])
			if !ok {
				return errInvalidShellCompletionAdapter
			}
			request.responseCodec = codec
		case shellTokenShell:
			if stage != 0 && stage != responseRecord {
				return errInvalidShellCompletionAdapter
			}
			if len(fields) != shellRecordFieldCount {
				return errInvalidShellCompletionAdapter
			}
			stage = shellRecord
			request.shellFamily, request.shellVersion = fields[0], fields[1]
		case shellTokenInput:
			if stage != shellRecord {
				return errInvalidShellCompletionAdapter
			}
			if len(fields) != inputRecordFieldCount {
				return errInvalidShellCompletionAdapter
			}
			stage = inputRecord
			var ok bool
			request.input.Topology, ok = parseTopology(fields[0])
			if !ok {
				return errInvalidShellCompletionAdapter
			}
			request.input.ExactArgvPrefix, ok = parseRecordInt(fields[1])
			if !ok {
				return errInvalidShellCompletionAdapter
			}
			request.input.Cursor.Word, ok = parseRecordInt(fields[2])
			if !ok {
				return errInvalidShellCompletionAdapter
			}
			request.input.Cursor.Byte, ok = parseRecordInt(fields[3])
			if !ok {
				return errInvalidShellCompletionAdapter
			}
			request.input.Cursor.Space, ok = parseCursorSpace(fields[4])
			if !ok {
				return errInvalidShellCompletionAdapter
			}
		case "word":
			if stage != inputRecord && stage != wordRecord {
				return errInvalidShellCompletionAdapter
			}
			if len(fields) != wordRecordFieldCount {
				return errInvalidShellCompletionAdapter
			}
			index, ok := parseRecordInt(fields[0])
			if !ok {
				return errInvalidShellCompletionAdapter
			}
			if index != len(request.input.Words) {
				return errInvalidShellCompletionAdapter
			}
			stage = wordRecord
			fidelity, ok := parseFidelity(fields[2])
			if !ok {
				return errInvalidShellCompletionAdapter
			}
			request.input.Words = append(request.input.Words, CompletionObservedWord{
				Value:    fields[1],
				Fidelity: fidelity,
			})
		case "matching":
			if stage != wordRecord {
				return errInvalidShellCompletionAdapter
			}
			if len(fields) != 1 {
				return errInvalidShellCompletionAdapter
			}
			stage = matchingRecord
			var ok bool
			request.matching, ok = parseMatching(fields[0])
			if !ok {
				return errInvalidShellCompletionAdapter
			}
		case "capability":
			if stage < wordRecord || stage > capabilityRecord {
				return errInvalidShellCompletionAdapter
			}
			if len(fields) != 1 {
				return errInvalidShellCompletionAdapter
			}
			stage = capabilityRecord
			capabilities = append(capabilities, fields[0])
		case "native-capability":
			if stage < wordRecord || stage > nativeRecord {
				return errInvalidShellCompletionAdapter
			}
			if len(fields) != 1 {
				return errInvalidShellCompletionAdapter
			}
			stage = nativeRecord
			nativeCapabilities = append(nativeCapabilities, fields[0])
		default:
			return errInvalidShellCompletionAdapter
		}
		return nil
	}
	err := readRecords(reader, accept)
	if err != nil {
		return shellRequest{}, err
	}
	if stage < wordRecord {
		return shellRequest{}, errInvalidShellCompletionAdapter
	}
	applyShellCapabilities(&request.capabilities, capabilities, nativeCapabilities)
	return request, nil
}

// Read each Records field as it arrives. A request retains its semantic words
// and capabilities, not a second copy of every encoded physical line or record.
func readRecords(reader io.Reader, accept func(string, []string) error) error {
	buffered := bufio.NewReader(reader)
	for {
		kind, delimiter, err := readRecordField(buffered, false)
		if err != nil {
			return recordsReadFailure(err)
		}
		var fields []string
		for delimiter == '\t' {
			var field string
			field, delimiter, err = readRecordField(buffered, true)
			if err != nil {
				return recordsReadFailure(err)
			}
			fields = append(fields, field)
		}
		if kind == shellTokenEnd {
			if len(fields) != 0 {
				return errInvalidShellCompletionAdapter
			}
			if _, err := buffered.ReadByte(); err != io.EOF {
				return recordsReadFailure(err)
			}
			return nil
		}
		if kind == "" {
			return errInvalidShellCompletionAdapter
		}
		if err := accept(kind, fields); err != nil {
			return err
		}
	}
}

func recordsReadFailure(err error) error {
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, errInvalidShellCompletionAdapter) {
		return errInvalidShellCompletionAdapter
	}
	failure := &shellProtocolError{
		operation: shellReadRequest,
		cause:     err,
	}
	return failure
}

func readRecordField(reader *bufio.Reader, escaped bool) (string, byte, error) {
	var value []byte
	for {
		character, err := reader.ReadByte()
		if err != nil {
			failure := shellCompletionRecordsReadError{
				cause: err,
			}
			return "", 0, failure
		}
		if character == '\t' || character == '\n' {
			return string(value), character, nil
		}
		if character == 0 {
			return "", 0, errInvalidShellCompletionAdapter
		}
		if !escaped {
			value = append(value, character)
			continue
		}
		if character < 0x20 || character > 0x7e {
			return "", 0, errInvalidShellCompletionAdapter
		}
		if character != '\\' {
			value = append(value, character)
			continue
		}
		escape, err := reader.ReadByte()
		if err != nil {
			return "", 0, errInvalidShellCompletionAdapter
		}
		switch escape {
		case '\\':
			value = append(value, '\\')
		case 't':
			value = append(value, '\t')
		case 'n':
			value = append(value, '\n')
		case 'r':
			value = append(value, '\r')
		case 'x':
			highByte, err := reader.ReadByte()
			if err != nil {
				return "", 0, errInvalidShellCompletionAdapter
			}
			lowByte, err := reader.ReadByte()
			if err != nil {
				return "", 0, errInvalidShellCompletionAdapter
			}
			high, highOK := upperHexDigit(highByte)
			low, lowOK := upperHexDigit(lowByte)
			if !highOK {
				return "", 0, errInvalidShellCompletionAdapter
			}
			if !lowOK {
				return "", 0, errInvalidShellCompletionAdapter
			}
			decoded := high<<hexNibbleShift | low
			if decoded == 0 {
				return "", 0, errInvalidShellCompletionAdapter
			}
			value = append(value, decoded)
		default:
			return "", 0, errInvalidShellCompletionAdapter
		}
	}
}

func writeRecord(staged *bytes.Buffer, kind string, fields ...string) error {
	if kind == "" {
		return errInvalidShellCompletionAdapter
	}
	if strings.ContainsAny(kind, "\t\r\n") {
		return errInvalidShellCompletionAdapter
	}
	staged.WriteString(kind)
	for _, field := range fields {
		encoded, err := escapeRecordField(field)
		if err != nil {
			return errInvalidShellCompletionAdapter
		}
		staged.WriteByte('\t')
		staged.WriteString(encoded)
	}
	staged.WriteByte('\n')
	return nil
}

func parseRecordInt(value string) (int, bool) {
	if !canonicalDecimal(value) {
		return 0, false
	}
	parsed, err := strconv.ParseInt(value, 10, 0)
	if err != nil {
		return 0, false
	}
	return int(parsed), true
}

func writeRecords(writer io.Writer, response shellResponse) error {
	encoded, err := encodeRecords(response)
	if err != nil {
		return err
	}
	n, err := writer.Write(encoded)
	if err == nil && n != len(encoded) {
		err = io.ErrShortWrite
	}
	if err != nil {
		failure := &shellProtocolError{
			operation: shellWriteRecords,
			cause:     err,
		}
		return failure
	}
	return nil
}

func encodeRecords(response shellResponse) ([]byte, error) {
	var staged bytes.Buffer
	spacing, ok := spacingToken(response.Spacing)
	if !ok {
		return nil, errInvalidShellCompletionAdapter
	}
	failed := strconv.FormatBool(response.Failed)
	if err := writeRecord(&staged, "result", failed); err != nil {
		return nil, err
	}
	argument := strconv.Itoa(response.Replace.Argument)
	start := strconv.Itoa(response.Replace.Start)
	end := strconv.Itoa(response.Replace.End)
	if err := writeRecord(&staged, "replace", argument, start, end); err != nil {
		return nil, err
	}
	if err := writeRecord(&staged, "spacing", spacing); err != nil {
		return nil, err
	}
	for index, item := range response.Items {
		itemSpacing, ok := spacingToken(item.Spacing)
		if !ok {
			return nil, errInvalidShellCompletionAdapter
		}
		if item.Replacement != nil && len(item.Replacement) == 0 {
			return nil, errInvalidShellCompletionAdapter
		}
		itemIndex := strconv.Itoa(index)
		replacement := strconv.FormatBool(item.Replacement != nil)
		if err := writeRecord(&staged, "item", itemIndex, item.Value, replacement, itemSpacing); err != nil {
			return nil, err
		}
		if item.Replacement != nil {
			for replacementIndex, value := range item.Replacement {
				coordinate := strconv.Itoa(replacementIndex)
				if err := writeRecord(&staged, "item-replacement", itemIndex, coordinate, value); err != nil {
					return nil, err
				}
			}
		}
		if item.DisplayText != "" {
			if err := writeRecord(&staged, "item-display", itemIndex, item.DisplayText); err != nil {
				return nil, err
			}
		}
		if item.Description != "" {
			if err := writeRecord(&staged, "item-description", itemIndex, item.Description); err != nil {
				return nil, err
			}
		}
		if item.Detail != "" {
			if err := writeRecord(&staged, "item-detail", itemIndex, item.Detail); err != nil {
				return nil, err
			}
		}
		if item.Kind != CompletionCandidateUnknown {
			kind, ok := candidateKindToken(item.Kind)
			if !ok {
				return nil, errInvalidShellCompletionAdapter
			}
			if err := writeRecord(&staged, "item-kind", itemIndex, kind); err != nil {
				return nil, err
			}
		}
		if item.Group != "" {
			if err := writeRecord(&staged, "item-group", itemIndex, item.Group); err != nil {
				return nil, err
			}
		}
		for rangeIndex, matchRange := range item.MatchRanges {
			coordinate := strconv.Itoa(rangeIndex)
			start := strconv.Itoa(matchRange.Start)
			end := strconv.Itoa(matchRange.End)
			if err := writeRecord(&staged, "item-match-range", itemIndex, coordinate, start, end); err != nil {
				return nil, err
			}
		}
		for characterIndex, character := range item.CommitCharacters {
			if utf8.RuneCountInString(character) != 1 {
				return nil, errInvalidShellCompletionAdapter
			}
			coordinate := strconv.Itoa(characterIndex)
			if err := writeRecord(&staged, "item-commit-character", itemIndex, coordinate, character); err != nil {
				return nil, err
			}
		}
	}
	for index, group := range response.Groups {
		coordinate := strconv.Itoa(index)
		if err := writeRecord(&staged, "group", coordinate, group.ID, group.Label); err != nil {
			return nil, err
		}
	}
	for index, message := range response.Messages {
		kind, ok := messageKindToken(message.Kind)
		if !ok {
			return nil, errInvalidShellCompletionAdapter
		}
		if kind == shellTokenUnknown {
			return nil, errInvalidShellCompletionAdapter
		}
		coordinate := strconv.Itoa(index)
		if err := writeRecord(&staged, "message", coordinate, kind, message.Text); err != nil {
			return nil, err
		}
	}
	for index, native := range response.Native {
		kind, ok := nativeKindToken(native.Kind)
		if !ok {
			return nil, errInvalidShellCompletionAdapter
		}
		if kind == shellTokenUnknown {
			return nil, errInvalidShellCompletionAdapter
		}
		coordinate := strconv.Itoa(index)
		if err := writeRecord(&staged, "native", coordinate, kind); err != nil {
			return nil, err
		}
		for _, extension := range native.Extensions {
			if err := writeRecord(&staged, "native-extension", coordinate, extension); err != nil {
				return nil, err
			}
		}
		if native.Directory != "" {
			if err := writeRecord(&staged, "native-directory", coordinate, native.Directory); err != nil {
				return nil, err
			}
		}
	}
	if response.Delegation != nil {
		argument := strconv.Itoa(response.Delegation.Cursor.Argument)
		offset := strconv.Itoa(response.Delegation.Cursor.Byte)
		if err := writeRecord(&staged, shellTokenDelegation, argument, offset); err != nil {
			return nil, err
		}
		for index, arg := range response.Delegation.Args {
			coordinate := strconv.Itoa(index)
			if err := writeRecord(&staged, "delegation-arg", coordinate, arg); err != nil {
				return nil, err
			}
		}
	}
	if err := writeRecord(&staged, shellTokenEnd); err != nil {
		return nil, err
	}
	return staged.Bytes(), nil
}

func escapeRecordField(value string) (string, error) {
	var builder strings.Builder
	for index := range len(value) {
		character := value[index]
		if character == 0 {
			return "", errInvalidShellCompletionAdapter
		}
		switch character {
		case '\\':
			builder.WriteString("\\\\")
		case '\t':
			builder.WriteString("\\t")
		case '\n':
			builder.WriteString("\\n")
		case '\r':
			builder.WriteString("\\r")
		default:
			if character >= 0x20 && character <= 0x7e {
				builder.WriteByte(character)
				continue
			}
			builder.WriteString("\\x")
			builder.WriteByte("0123456789ABCDEF"[character>>4])
			builder.WriteByte("0123456789ABCDEF"[character&0x0f])
		}
	}
	return builder.String(), nil
}

func upperHexDigit(value byte) (byte, bool) {
	switch {
	case value >= '0' && value <= '9':
		digit := value - '0'
		return digit, true
	case value >= 'A' && value <= 'F':
		digit := value - 'A' + hexUpperLetterOffset
		return digit, true
	default:
		return 0, false
	}
}
