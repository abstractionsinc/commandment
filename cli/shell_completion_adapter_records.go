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

const (
	shellCompletionAdapterTokenInput           = "input"
	shellCompletionAdapterTokenShell           = "shell"
	shellCompletionAdapterTokenEnd             = "end"
	shellCompletionAdapterWordRecordFieldCount = 3
	shellCompletionAdapterHexNibbleShift       = 4
	shellCompletionAdapterHexUpperLetterOffset = 10
)

func decodeShellCompletionAdapterRecordsRequest(reader io.Reader) (shellCompletionAdapterRequest, error) {
	request := shellCompletionAdapterRequest{
		matching: shellCompletionAdapterMatchingPrefix,
	}
	var shellSeen, inputSeen, matchingSeen, responseSeen bool
	words := make(map[int]CompletionObservedWord)
	capabilities := make([]string, 0)
	nativeCapabilities := make([]string, 0)
	err := readShellCompletionAdapterRecords(reader, func(kind string, fields []string) error {
		switch kind {
		case "response-encoding":
			if responseSeen || len(fields) != 1 {
				return errInvalidShellCompletionAdapter
			}
			responseSeen = true
			codec, ok := shellCompletionAdapterCodecFromToken(fields[0])
			if !ok {
				return errInvalidShellCompletionAdapter
			}
			request.responseCodec = codec
		case shellCompletionAdapterTokenShell:
			if shellSeen || len(fields) != 2 {
				return errInvalidShellCompletionAdapter
			}
			shellSeen = true
			request.shellFamily, request.shellVersion = fields[0], fields[1]
		case shellCompletionAdapterTokenInput:
			if inputSeen || len(fields) != 5 {
				return errInvalidShellCompletionAdapter
			}
			inputSeen = true
			var ok bool
			request.input.Topology, ok = shellCompletionAdapterTopologyFromToken(fields[0])
			if !ok {
				return errInvalidShellCompletionAdapter
			}
			request.input.ExactArgvPrefix, ok = shellCompletionAdapterParseInt(fields[1])
			if !ok {
				return errInvalidShellCompletionAdapter
			}
			request.input.Cursor.Word, ok = shellCompletionAdapterParseInt(fields[2])
			if !ok {
				return errInvalidShellCompletionAdapter
			}
			request.input.Cursor.Byte, ok = shellCompletionAdapterParseInt(fields[3])
			if !ok {
				return errInvalidShellCompletionAdapter
			}
			request.input.Cursor.Space, ok = shellCompletionAdapterCursorSpaceFromToken(fields[4])
			if !ok {
				return errInvalidShellCompletionAdapter
			}
		case "word":
			if len(fields) != shellCompletionAdapterWordRecordFieldCount {
				return errInvalidShellCompletionAdapter
			}
			index, ok := shellCompletionAdapterParseInt(fields[0])
			if !ok || index < 0 {
				return errInvalidShellCompletionAdapter
			}
			if _, duplicate := words[index]; duplicate {
				return errInvalidShellCompletionAdapter
			}
			fidelity, ok := shellCompletionAdapterFidelityFromToken(fields[2])
			if !ok {
				return errInvalidShellCompletionAdapter
			}
			words[index] = CompletionObservedWord{
				Value:    fields[1],
				Fidelity: fidelity,
			}
		case "matching":
			if matchingSeen || len(fields) != 1 {
				return errInvalidShellCompletionAdapter
			}
			matchingSeen = true
			var ok bool
			request.matching, ok = shellCompletionAdapterMatchingFromToken(fields[0])
			if !ok {
				return errInvalidShellCompletionAdapter
			}
		case "capability":
			if len(fields) != 1 {
				return errInvalidShellCompletionAdapter
			}
			capabilities = append(capabilities, fields[0])
		case "native-capability":
			if len(fields) != 1 {
				return errInvalidShellCompletionAdapter
			}
			nativeCapabilities = append(nativeCapabilities, fields[0])
		default:
			return errInvalidShellCompletionAdapter
		}
		return nil
	})
	if err != nil {
		return shellCompletionAdapterRequest{}, err
	}
	if !shellSeen || !inputSeen || len(words) == 0 {
		return shellCompletionAdapterRequest{}, errInvalidShellCompletionAdapter
	}
	request.input.Words = make([]CompletionObservedWord, len(words))
	for index := range len(words) {
		word, ok := words[index]
		if !ok {
			return shellCompletionAdapterRequest{}, errInvalidShellCompletionAdapter
		}
		request.input.Words[index] = word
	}
	applyShellCompletionAdapterCapabilities(&request.capabilities, capabilities, nativeCapabilities)
	return request, nil
}

// Read each Records field as it arrives. A request retains its semantic words
// and capabilities, not a second copy of every encoded physical line or record.
func readShellCompletionAdapterRecords(reader io.Reader, accept func(string, []string) error) error {
	buffered := bufio.NewReader(reader)
	for {
		kind, delimiter, err := readShellCompletionAdapterRecordField(buffered, false)
		if err != nil {
			return shellCompletionAdapterRecordsReadError(err)
		}
		fields := make([]string, 0)
		for delimiter == '\t' {
			var field string
			field, delimiter, err = readShellCompletionAdapterRecordField(buffered, true)
			if err != nil {
				return shellCompletionAdapterRecordsReadError(err)
			}
			fields = append(fields, field)
		}
		if kind == shellCompletionAdapterTokenEnd {
			if len(fields) != 0 {
				return errInvalidShellCompletionAdapter
			}
			if _, err := buffered.ReadByte(); err != io.EOF {
				return shellCompletionAdapterRecordsReadError(err)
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

func shellCompletionAdapterRecordsReadError(err error) error {
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, errInvalidShellCompletionAdapter) {
		return errInvalidShellCompletionAdapter
	}
	failure := &shellCompletionAdapterError{
		detail: "read request",
		cause:  err,
	}
	return failure
}

func readShellCompletionAdapterRecordField(reader *bufio.Reader, escaped bool) (string, byte, error) {
	var value []byte
	for {
		character, err := reader.ReadByte()
		if err != nil {
			failure := &shellCompletionAdapterReadError{
				subject: "read Records field",
				cause:   err,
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
			high, highOK := shellCompletionAdapterHexUpper(highByte)
			low, lowOK := shellCompletionAdapterHexUpper(lowByte)
			decoded := high<<shellCompletionAdapterHexNibbleShift | low
			if !highOK || !lowOK || decoded == 0 {
				return "", 0, errInvalidShellCompletionAdapter
			}
			value = append(value, decoded)
		default:
			return "", 0, errInvalidShellCompletionAdapter
		}
	}
}

func writeShellCompletionAdapterRecord(staged *bytes.Buffer, kind string, fields ...string) error {
	if kind == "" || strings.ContainsAny(kind, "\t\r\n") {
		return errInvalidShellCompletionAdapter
	}
	staged.WriteString(kind)
	for _, field := range fields {
		encoded, err := escapeShellCompletionAdapterRecordField(field)
		if err != nil {
			return errInvalidShellCompletionAdapter
		}
		staged.WriteByte('\t')
		staged.WriteString(encoded)
	}
	staged.WriteByte('\n')
	return nil
}

func shellCompletionAdapterParseInt(value string) (int, bool) {
	if value == "" || (len(value) > 1 && value[0] == '0') || strings.HasPrefix(value, "+") || value == "-0" {
		return 0, false
	}
	parsed, err := strconv.ParseInt(value, 10, 0)
	if err != nil || strconv.FormatInt(parsed, 10) != value {
		return 0, false
	}
	return int(parsed), true
}

func encodeShellCompletionAdapterRecordsResponse(writer io.Writer, response shellCompletionAdapterResponse) error {
	encoded, err := encodeShellCompletionAdapterRecords(response)
	if err != nil {
		return err
	}
	n, err := writer.Write(encoded)
	if err == nil && n != len(encoded) {
		err = io.ErrShortWrite
	}
	if err != nil {
		failure := &shellCompletionAdapterError{
			detail: "write Records response",
			cause:  err,
		}
		return failure
	}
	return nil
}

func encodeShellCompletionAdapterRecords(response shellCompletionAdapterResponse) ([]byte, error) {
	var staged bytes.Buffer
	spacing, ok := shellCompletionAdapterSpacingToken(response.Spacing)
	if !ok {
		return nil, errInvalidShellCompletionAdapter
	}
	if err := writeShellCompletionAdapterRecord(&staged, "result", strconv.FormatBool(response.Failed)); err != nil {
		return nil, err
	}
	if err := writeShellCompletionAdapterRecord(&staged, "replace", strconv.Itoa(response.Replace.Argument), strconv.Itoa(response.Replace.Start), strconv.Itoa(response.Replace.End)); err != nil {
		return nil, err
	}
	if err := writeShellCompletionAdapterRecord(&staged, "spacing", spacing); err != nil {
		return nil, err
	}
	for index, item := range response.Items {
		itemSpacing, ok := shellCompletionAdapterSpacingToken(item.Spacing)
		if !ok || item.ReplacementSet && len(item.Replacement) == 0 {
			return nil, errInvalidShellCompletionAdapter
		}
		if err := writeShellCompletionAdapterRecord(&staged, "item", strconv.Itoa(index), item.Value, strconv.FormatBool(item.ReplacementSet), itemSpacing); err != nil {
			return nil, err
		}
		if item.ReplacementSet {
			for replacementIndex, value := range item.Replacement {
				if err := writeShellCompletionAdapterRecord(&staged, "item-replacement", strconv.Itoa(index), strconv.Itoa(replacementIndex), value); err != nil {
					return nil, err
				}
			}
		}
		if item.DisplayText != "" {
			if err := writeShellCompletionAdapterRecord(&staged, "item-display", strconv.Itoa(index), item.DisplayText); err != nil {
				return nil, err
			}
		}
		if item.Description != "" {
			if err := writeShellCompletionAdapterRecord(&staged, "item-description", strconv.Itoa(index), item.Description); err != nil {
				return nil, err
			}
		}
		if item.Detail != "" {
			if err := writeShellCompletionAdapterRecord(&staged, "item-detail", strconv.Itoa(index), item.Detail); err != nil {
				return nil, err
			}
		}
		if item.Kind != CompletionCandidateUnknown {
			kind, ok := shellCompletionAdapterCandidateKindToken(item.Kind)
			if !ok {
				return nil, errInvalidShellCompletionAdapter
			}
			if err := writeShellCompletionAdapterRecord(&staged, "item-kind", strconv.Itoa(index), kind); err != nil {
				return nil, err
			}
		}
		if item.Group != "" {
			if err := writeShellCompletionAdapterRecord(&staged, "item-group", strconv.Itoa(index), item.Group); err != nil {
				return nil, err
			}
		}
		for rangeIndex, matchRange := range item.MatchRanges {
			if err := writeShellCompletionAdapterRecord(&staged, "item-match-range", strconv.Itoa(index), strconv.Itoa(rangeIndex), strconv.Itoa(matchRange.Start), strconv.Itoa(matchRange.End)); err != nil {
				return nil, err
			}
		}
		for characterIndex, character := range item.CommitCharacters {
			if utf8.RuneCountInString(character) != 1 {
				return nil, errInvalidShellCompletionAdapter
			}
			if err := writeShellCompletionAdapterRecord(&staged, "item-commit-character", strconv.Itoa(index), strconv.Itoa(characterIndex), character); err != nil {
				return nil, err
			}
		}
	}
	for index, group := range response.Groups {
		if err := writeShellCompletionAdapterRecord(&staged, "group", strconv.Itoa(index), group.ID, group.Label); err != nil {
			return nil, err
		}
	}
	for index, message := range response.Messages {
		kind, ok := shellCompletionAdapterMessageKindToken(message.Kind)
		if !ok || kind == shellCompletionAdapterTokenUnknown {
			return nil, errInvalidShellCompletionAdapter
		}
		if err := writeShellCompletionAdapterRecord(&staged, "message", strconv.Itoa(index), kind, message.Text); err != nil {
			return nil, err
		}
	}
	for index, native := range response.Native {
		kind, ok := shellCompletionAdapterNativeKindToken(native)
		if !ok || kind == shellCompletionAdapterTokenUnknown {
			return nil, errInvalidShellCompletionAdapter
		}
		if err := writeShellCompletionAdapterRecord(&staged, "native", strconv.Itoa(index), kind); err != nil {
			return nil, err
		}
	}
	if response.Delegation != nil {
		if err := writeShellCompletionAdapterRecord(&staged, shellCompletionAdapterTokenDelegation, strconv.Itoa(response.Delegation.Cursor.Argument), strconv.Itoa(response.Delegation.Cursor.Byte)); err != nil {
			return nil, err
		}
		for index, arg := range response.Delegation.Args {
			if err := writeShellCompletionAdapterRecord(&staged, "delegation-arg", strconv.Itoa(index), arg); err != nil {
				return nil, err
			}
		}
	}
	if err := writeShellCompletionAdapterRecord(&staged, shellCompletionAdapterTokenEnd); err != nil {
		return nil, err
	}
	return staged.Bytes(), nil
}

func escapeShellCompletionAdapterRecordField(value string) (string, error) {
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

func shellCompletionAdapterHexUpper(value byte) (byte, bool) {
	switch {
	case value >= '0' && value <= '9':
		return value - '0', true
	case value >= 'A' && value <= 'F':
		return value - 'A' + shellCompletionAdapterHexUpperLetterOffset, true
	default:
		return 0, false
	}
}
