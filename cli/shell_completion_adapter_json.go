package cli

import (
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"io"
	"strconv"
	"unicode/utf8"
)

const shellCompletionAdapterJSONReadSubject = "read JSON request"

type shellCompletionAdapterJSONRequest struct {
	ResponseEncoding   string                           `json:"response_encoding,omitempty"`
	Shell              *shellCompletionAdapterJSONShell `json:"shell"`
	Input              *shellCompletionAdapterJSONInput `json:"input"`
	Matching           string                           `json:"matching,omitempty"`
	Capabilities       []string                         `json:"capabilities,omitempty"`
	NativeCapabilities []string                         `json:"native_capabilities,omitempty"`
}

type shellCompletionAdapterJSONShell struct {
	Family  *string `json:"family"`
	Version *string `json:"version"`
}

type shellCompletionAdapterJSONInput struct {
	Topology        string                            `json:"topology,omitempty"`
	ExactArgvPrefix int                               `json:"exact_argv_prefix,omitempty"`
	Words           []shellCompletionAdapterJSONWord  `json:"words"`
	Cursor          *shellCompletionAdapterJSONCursor `json:"cursor"`
}

type shellCompletionAdapterJSONWord struct {
	Value    *string `json:"value"`
	Fidelity string  `json:"fidelity,omitempty"`
}

type shellCompletionAdapterJSONCursor struct {
	Word  *int   `json:"word"`
	Byte  *int   `json:"byte"`
	Space string `json:"space,omitempty"`
}

// Requests are acquired in schema order without first retaining the entire
// transport. jsontext owns UTF-8 validation, duplicate member detection, and
// JSON nesting; the private request schema owns exact member spelling.
func decodeShellCompletionAdapterJSONRequest(reader io.Reader) (shellCompletionAdapterRequest, error) {
	decoder := jsontext.NewDecoder(reader)
	wire, err := readShellCompletionAdapterJSONRequest(decoder)
	if err != nil {
		return shellCompletionAdapterRequest{}, shellCompletionAdapterJSONRequestError(err)
	}
	if _, err := decoder.ReadToken(); !errors.Is(err, io.EOF) {
		return shellCompletionAdapterRequest{}, shellCompletionAdapterJSONRequestError(err)
	}
	return shellCompletionAdapterRequestFromJSON(wire)
}

// Preserve reader errors as causes while rejecting malformed JSON as a protocol
// mismatch. jsontext exposes lexical failures as SyntacticError, and returns
// transport errors separately.
func shellCompletionAdapterJSONRequestError(err error) error {
	var syntax *jsontext.SyntacticError
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, errInvalidShellCompletionAdapter) || errors.As(err, &syntax) {
		return errInvalidShellCompletionAdapter
	}
	failure := &shellCompletionAdapterError{
		detail: "read request",
		cause:  err,
	}
	return failure
}

func readShellCompletionAdapterJSONRequest(decoder *jsontext.Decoder) (shellCompletionAdapterJSONRequest, error) {
	var wire shellCompletionAdapterJSONRequest
	err := readShellCompletionAdapterJSONObject(decoder, func(name string) error {
		switch name {
		case "response_encoding":
			value, err := readShellCompletionAdapterJSONString(decoder)
			wire.ResponseEncoding = value
			return err
		case "shell":
			value, err := readShellCompletionAdapterJSONShellObject(decoder)
			wire.Shell = value
			return err
		case "input":
			value, err := readShellCompletionAdapterJSONInputObject(decoder)
			wire.Input = value
			return err
		case "matching":
			value, err := readShellCompletionAdapterJSONString(decoder)
			wire.Matching = value
			return err
		case "capabilities":
			value, err := readShellCompletionAdapterJSONStrings(decoder)
			wire.Capabilities = value
			return err
		case "native_capabilities":
			value, err := readShellCompletionAdapterJSONStrings(decoder)
			wire.NativeCapabilities = value
			return err
		default:
			return errInvalidShellCompletionAdapter
		}
	})
	return wire, err
}

func readShellCompletionAdapterJSONShellObject(decoder *jsontext.Decoder) (*shellCompletionAdapterJSONShell, error) {
	wire := &shellCompletionAdapterJSONShell{}
	err := readShellCompletionAdapterJSONObject(decoder, func(name string) error {
		value, err := readShellCompletionAdapterJSONString(decoder)
		if err != nil {
			return err
		}
		switch name {
		case "family":
			wire.Family = &value
		case "version":
			wire.Version = &value
		default:
			return errInvalidShellCompletionAdapter
		}
		return nil
	})
	return wire, err
}

func readShellCompletionAdapterJSONInputObject(decoder *jsontext.Decoder) (*shellCompletionAdapterJSONInput, error) {
	wire := &shellCompletionAdapterJSONInput{}
	err := readShellCompletionAdapterJSONObject(decoder, func(name string) error {
		switch name {
		case "topology":
			value, err := readShellCompletionAdapterJSONString(decoder)
			wire.Topology = value
			return err
		case "exact_argv_prefix":
			value, err := readShellCompletionAdapterJSONInt(decoder)
			wire.ExactArgvPrefix = value
			return err
		case "words":
			return readShellCompletionAdapterJSONArray(decoder, func() error {
				word, err := readShellCompletionAdapterJSONWordObject(decoder)
				if err == nil {
					wire.Words = append(wire.Words, word)
				}
				return err
			})
		case "cursor":
			value, err := readShellCompletionAdapterJSONCursorObject(decoder)
			wire.Cursor = value
			return err
		default:
			return errInvalidShellCompletionAdapter
		}
	})
	return wire, err
}

func readShellCompletionAdapterJSONWordObject(decoder *jsontext.Decoder) (shellCompletionAdapterJSONWord, error) {
	var wire shellCompletionAdapterJSONWord
	err := readShellCompletionAdapterJSONObject(decoder, func(name string) error {
		value, err := readShellCompletionAdapterJSONString(decoder)
		if err != nil {
			return err
		}
		switch name {
		case "value":
			wire.Value = &value
		case "fidelity":
			wire.Fidelity = value
		default:
			return errInvalidShellCompletionAdapter
		}
		return nil
	})
	return wire, err
}

func readShellCompletionAdapterJSONCursorObject(decoder *jsontext.Decoder) (*shellCompletionAdapterJSONCursor, error) {
	wire := &shellCompletionAdapterJSONCursor{}
	err := readShellCompletionAdapterJSONObject(decoder, func(name string) error {
		switch name {
		case "word":
			value, err := readShellCompletionAdapterJSONInt(decoder)
			wire.Word = &value
			return err
		case "byte":
			value, err := readShellCompletionAdapterJSONInt(decoder)
			wire.Byte = &value
			return err
		case "space":
			value, err := readShellCompletionAdapterJSONString(decoder)
			wire.Space = value
			return err
		default:
			return errInvalidShellCompletionAdapter
		}
	})
	return wire, err
}

func readShellCompletionAdapterJSONStrings(decoder *jsontext.Decoder) ([]string, error) {
	var values []string
	err := readShellCompletionAdapterJSONArray(decoder, func() error {
		value, err := readShellCompletionAdapterJSONString(decoder)
		if err == nil {
			values = append(values, value)
		}
		return err
	})
	return values, err
}

func readShellCompletionAdapterJSONObject(decoder *jsontext.Decoder, field func(string) error) error {
	token, err := decoder.ReadToken()
	if err != nil {
		failure := &shellCompletionAdapterReadError{
			subject: shellCompletionAdapterJSONReadSubject,
			cause:   err,
		}
		return failure
	}
	if token.Kind() != jsontext.KindBeginObject {
		return errInvalidShellCompletionAdapter
	}
	for decoder.PeekKind() != jsontext.KindEndObject {
		name, err := decoder.ReadToken()
		if err != nil {
			failure := &shellCompletionAdapterReadError{
				subject: shellCompletionAdapterJSONReadSubject,
				cause:   err,
			}
			return failure
		}
		if name.Kind() != jsontext.KindString {
			return errInvalidShellCompletionAdapter
		}
		if err := field(name.String()); err != nil {
			return err
		}
	}
	if _, err := decoder.ReadToken(); err != nil {
		failure := &shellCompletionAdapterReadError{
			subject: shellCompletionAdapterJSONReadSubject,
			cause:   err,
		}
		return failure
	}
	return nil
}

func readShellCompletionAdapterJSONArray(decoder *jsontext.Decoder, element func() error) error {
	token, err := decoder.ReadToken()
	if err != nil {
		failure := &shellCompletionAdapterReadError{
			subject: shellCompletionAdapterJSONReadSubject,
			cause:   err,
		}
		return failure
	}
	if token.Kind() != jsontext.KindBeginArray {
		return errInvalidShellCompletionAdapter
	}
	for decoder.PeekKind() != jsontext.KindEndArray {
		if err := element(); err != nil {
			return err
		}
	}
	if _, err := decoder.ReadToken(); err != nil {
		failure := &shellCompletionAdapterReadError{
			subject: shellCompletionAdapterJSONReadSubject,
			cause:   err,
		}
		return failure
	}
	return nil
}

func readShellCompletionAdapterJSONString(decoder *jsontext.Decoder) (string, error) {
	token, err := decoder.ReadToken()
	if err != nil {
		failure := &shellCompletionAdapterReadError{
			subject: shellCompletionAdapterJSONReadSubject,
			cause:   err,
		}
		return "", failure
	}
	if token.Kind() != jsontext.KindString {
		return "", errInvalidShellCompletionAdapter
	}
	return token.String(), nil
}

func readShellCompletionAdapterJSONInt(decoder *jsontext.Decoder) (int, error) {
	token, err := decoder.ReadToken()
	if err != nil {
		failure := &shellCompletionAdapterReadError{
			subject: shellCompletionAdapterJSONReadSubject,
			cause:   err,
		}
		return 0, failure
	}
	if token.Kind() != jsontext.KindNumber || !canonicalShellCompletionAdapterDecimal(token.String()) {
		return 0, errInvalidShellCompletionAdapter
	}
	value, err := strconv.Atoi(token.String())
	if err != nil {
		return 0, errInvalidShellCompletionAdapter
	}
	return value, nil
}

func shellCompletionAdapterRequestFromJSON(wire shellCompletionAdapterJSONRequest) (shellCompletionAdapterRequest, error) {
	if wire.Shell == nil || wire.Shell.Family == nil || wire.Shell.Version == nil ||
		wire.Input == nil || wire.Input.Cursor == nil || wire.Input.Cursor.Word == nil || wire.Input.Cursor.Byte == nil ||
		len(wire.Input.Words) == 0 {
		return shellCompletionAdapterRequest{}, errInvalidShellCompletionAdapter
	}
	request := shellCompletionAdapterRequest{
		shellFamily:  *wire.Shell.Family,
		shellVersion: *wire.Shell.Version,
		input: CompletionInputObservation{
			Topology:        CompletionArgvTopologyUncertain,
			ExactArgvPrefix: wire.Input.ExactArgvPrefix,
			Cursor: CompletionObservedCursor{
				Word:  *wire.Input.Cursor.Word,
				Byte:  *wire.Input.Cursor.Byte,
				Space: CompletionCursorSpaceObservedWordBytes,
			},
		},
		matching: shellCompletionAdapterMatchingPrefix,
	}
	if wire.ResponseEncoding != "" {
		codec, ok := shellCompletionAdapterCodecFromToken(wire.ResponseEncoding)
		if !ok {
			return shellCompletionAdapterRequest{}, errInvalidShellCompletionAdapter
		}
		request.responseCodec = codec
	}
	if wire.Input.Topology != "" {
		var ok bool
		request.input.Topology, ok = shellCompletionAdapterTopologyFromToken(wire.Input.Topology)
		if !ok {
			return shellCompletionAdapterRequest{}, errInvalidShellCompletionAdapter
		}
	}
	if wire.Input.Cursor.Space != "" {
		var ok bool
		request.input.Cursor.Space, ok = shellCompletionAdapterCursorSpaceFromToken(wire.Input.Cursor.Space)
		if !ok {
			return shellCompletionAdapterRequest{}, errInvalidShellCompletionAdapter
		}
	}
	request.input.Words = make([]CompletionObservedWord, len(wire.Input.Words))
	for index, word := range wire.Input.Words {
		if word.Value == nil {
			return shellCompletionAdapterRequest{}, errInvalidShellCompletionAdapter
		}
		fidelity := CompletionInputFidelityLexical
		if word.Fidelity != "" {
			var ok bool
			fidelity, ok = shellCompletionAdapterFidelityFromToken(word.Fidelity)
			if !ok {
				return shellCompletionAdapterRequest{}, errInvalidShellCompletionAdapter
			}
		}
		request.input.Words[index] = CompletionObservedWord{
			Value:    *word.Value,
			Fidelity: fidelity,
		}
	}
	if wire.Matching != "" {
		var ok bool
		request.matching, ok = shellCompletionAdapterMatchingFromToken(wire.Matching)
		if !ok {
			return shellCompletionAdapterRequest{}, errInvalidShellCompletionAdapter
		}
	}
	applyShellCompletionAdapterCapabilities(&request.capabilities, wire.Capabilities, wire.NativeCapabilities)
	return request, nil
}

type shellCompletionAdapterJSONResponse struct {
	Failed     bool                                  `json:"failed"`
	Replace    shellCompletionAdapterJSONReplace     `json:"replace"`
	Spacing    string                                `json:"spacing"`
	Items      []shellCompletionAdapterJSONItem      `json:"items"`
	Groups     []shellCompletionAdapterJSONGroup     `json:"groups,omitempty"`
	Messages   []shellCompletionAdapterJSONMessage   `json:"messages,omitempty"`
	Native     []string                              `json:"native,omitempty"`
	Delegation *shellCompletionAdapterJSONDelegation `json:"delegation,omitempty"`
}

type shellCompletionAdapterJSONReplace struct {
	Argument int `json:"argument"`
	Start    int `json:"start"`
	End      int `json:"end"`
}

type shellCompletionAdapterJSONRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type shellCompletionAdapterJSONItem struct {
	Value            string                            `json:"value"`
	Replacement      []string                          `json:"replacement,omitempty"`
	Spacing          string                            `json:"spacing"`
	DisplayText      string                            `json:"display_text,omitempty"`
	Description      string                            `json:"description,omitempty"`
	Detail           string                            `json:"detail,omitempty"`
	Kind             string                            `json:"kind,omitempty"`
	Group            string                            `json:"group,omitempty"`
	MatchRanges      []shellCompletionAdapterJSONRange `json:"match_ranges,omitempty"`
	CommitCharacters []string                          `json:"commit_characters,omitempty"`
}

type shellCompletionAdapterJSONGroup struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type shellCompletionAdapterJSONMessage struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

type shellCompletionAdapterJSONDelegation struct {
	Args   []string                                   `json:"args"`
	Cursor shellCompletionAdapterJSONDelegationCursor `json:"cursor"`
}

type shellCompletionAdapterJSONDelegationCursor struct {
	Argument int `json:"argument"`
	Byte     int `json:"byte"`
}

func encodeShellCompletionAdapterJSONResponse(writer io.Writer, response shellCompletionAdapterResponse) error {
	spacing, ok := shellCompletionAdapterSpacingToken(response.Spacing)
	if !ok {
		return errInvalidShellCompletionAdapter
	}
	wire := shellCompletionAdapterJSONResponse{
		Failed: response.Failed,
		Replace: shellCompletionAdapterJSONReplace{
			Argument: response.Replace.Argument,
			Start:    response.Replace.Start,
			End:      response.Replace.End,
		},
		Spacing: spacing,
		Items:   make([]shellCompletionAdapterJSONItem, 0, len(response.Items)),
	}
	for _, item := range response.Items {
		itemSpacing, ok := shellCompletionAdapterSpacingToken(item.Spacing)
		if !ok || item.ReplacementSet && len(item.Replacement) == 0 {
			return errInvalidShellCompletionAdapter
		}
		kind := ""
		if item.Kind != CompletionCandidateUnknown {
			kind, ok = shellCompletionAdapterCandidateKindToken(item.Kind)
			if !ok {
				return errInvalidShellCompletionAdapter
			}
		}
		wireItem := shellCompletionAdapterJSONItem{
			Value:            item.Value,
			Spacing:          itemSpacing,
			DisplayText:      item.DisplayText,
			Description:      item.Description,
			Detail:           item.Detail,
			Kind:             kind,
			Group:            item.Group,
			CommitCharacters: append([]string(nil), item.CommitCharacters...),
		}
		if item.ReplacementSet {
			wireItem.Replacement = append([]string(nil), item.Replacement...)
		}
		wireItem.MatchRanges = make([]shellCompletionAdapterJSONRange, len(item.MatchRanges))
		for index, matchRange := range item.MatchRanges {
			wireItem.MatchRanges[index] = shellCompletionAdapterJSONRange(matchRange)
		}
		wire.Items = append(wire.Items, wireItem)
	}
	wire.Groups = make([]shellCompletionAdapterJSONGroup, len(response.Groups))
	for index, group := range response.Groups {
		wire.Groups[index] = shellCompletionAdapterJSONGroup{
			ID:    group.ID,
			Label: group.Label,
		}
	}
	wire.Messages = make([]shellCompletionAdapterJSONMessage, 0, len(response.Messages))
	for _, message := range response.Messages {
		kind, ok := shellCompletionAdapterMessageKindToken(message.Kind)
		if !ok || kind == shellCompletionAdapterTokenUnknown {
			return errInvalidShellCompletionAdapter
		}
		wire.Messages = append(wire.Messages, shellCompletionAdapterJSONMessage{
			Kind: kind,
			Text: message.Text,
		})
	}
	for _, native := range response.Native {
		token, ok := shellCompletionAdapterNativeKindToken(native)
		if !ok || token == shellCompletionAdapterTokenUnknown {
			return errInvalidShellCompletionAdapter
		}
		wire.Native = append(wire.Native, token)
	}
	if response.Delegation != nil {
		wire.Delegation = &shellCompletionAdapterJSONDelegation{
			Args: append([]string(nil), response.Delegation.Args...),
			Cursor: shellCompletionAdapterJSONDelegationCursor{
				Argument: response.Delegation.Cursor.Argument,
				Byte:     response.Delegation.Cursor.Byte,
			},
		}
	}
	return encodeShellCompletionAdapterJSONResponseValue(writer, wire)
}

func canonicalShellCompletionAdapterDecimal(value string) bool {
	if value == "0" {
		return true
	}
	if value == "" || value == "-0" || value[0] == '+' {
		return false
	}
	start := 0
	if value[0] == '-' {
		start = 1
		if len(value) == 1 {
			return false
		}
	}
	if value[start] == '0' {
		return false
	}
	for index := start; index < len(value); index++ {
		if value[index] < '0' || value[index] > '9' {
			return false
		}
	}
	return true
}

func encodeShellCompletionAdapterJSONResponseValue(writer io.Writer, response shellCompletionAdapterJSONResponse) error {
	if err := validateShellCompletionAdapterJSONResponseStrings(response); err != nil {
		return err
	}
	data, err := json.Marshal(response)
	if err != nil {
		failure := &shellCompletionAdapterError{
			detail: "encode JSON response",
			cause:  err,
		}
		return failure
	}
	n, err := writer.Write(data)
	if err == nil && n < len(data) {
		err = io.ErrShortWrite
	}
	if err != nil {
		failure := &shellCompletionAdapterError{
			detail: "write JSON response",
			cause:  err,
		}
		return failure
	}
	return nil
}

func validateShellCompletionAdapterJSONResponseStrings(response shellCompletionAdapterJSONResponse) error {
	if !utf8.ValidString(response.Spacing) {
		return errInvalidShellCompletionAdapter
	}
	for _, item := range response.Items {
		for _, value := range []string{item.Value, item.Spacing, item.DisplayText, item.Description, item.Detail, item.Kind, item.Group} {
			if !utf8.ValidString(value) {
				return errInvalidShellCompletionAdapter
			}
		}
		for _, value := range item.Replacement {
			if !utf8.ValidString(value) {
				return errInvalidShellCompletionAdapter
			}
		}
		for _, value := range item.CommitCharacters {
			if !utf8.ValidString(value) || utf8.RuneCountInString(value) != 1 {
				return errInvalidShellCompletionAdapter
			}
		}
	}
	for _, group := range response.Groups {
		if !utf8.ValidString(group.ID) || !utf8.ValidString(group.Label) {
			return errInvalidShellCompletionAdapter
		}
	}
	for _, message := range response.Messages {
		if !utf8.ValidString(message.Kind) || !utf8.ValidString(message.Text) {
			return errInvalidShellCompletionAdapter
		}
	}
	for _, native := range response.Native {
		if !utf8.ValidString(native) {
			return errInvalidShellCompletionAdapter
		}
	}
	if response.Delegation != nil {
		for _, arg := range response.Delegation.Args {
			if !utf8.ValidString(arg) {
				return errInvalidShellCompletionAdapter
			}
		}
	}
	return nil
}
