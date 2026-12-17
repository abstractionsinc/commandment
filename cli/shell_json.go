package cli

import (
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"io"
	"strconv"
	"unicode/utf8"
)

const shellJSONReadSubject = "read JSON request"

// shellJSONReadError preserves the reader cause independently of
// the adapter's invalid-protocol classification. Syntax errors are classified
// as protocol failures by the request boundary, not by the decoder.
type shellJSONReadError struct {
	cause error
}

func (e shellJSONReadError) Error() string {
	return shellJSONReadSubject + ": " + e.cause.Error()
}

func (e shellJSONReadError) Unwrap() error { return e.cause }

type shellJSONRequest struct {
	ResponseEncoding   string          `json:"response_encoding,omitempty"`
	Shell              *shellJSONShell `json:"shell"`
	Input              *shellJSONInput `json:"input"`
	Matching           string          `json:"matching,omitempty"`
	Capabilities       []string        `json:"capabilities,omitempty"`
	NativeCapabilities []string        `json:"native_capabilities,omitempty"`
}

type shellJSONShell struct {
	Family  *string `json:"family"`
	Version *string `json:"version"`
}

type shellJSONInput struct {
	Topology        string           `json:"topology,omitempty"`
	ExactArgvPrefix int              `json:"exact_argv_prefix,omitempty"`
	Words           []shellJSONWord  `json:"words"`
	Cursor          *shellJSONCursor `json:"cursor"`
}

type shellJSONWord struct {
	Value    *string `json:"value"`
	Fidelity string  `json:"fidelity,omitempty"`
}

type shellJSONCursor struct {
	Word  *int   `json:"word"`
	Byte  *int   `json:"byte"`
	Space string `json:"space,omitempty"`
}

// Requests are acquired in schema order without first retaining the entire
// transport. jsontext owns UTF-8 validation, duplicate member detection, and
// JSON nesting; the private request schema owns exact member spelling.
func decodeJSON(reader io.Reader) (shellRequest, error) {
	decoder := jsontext.NewDecoder(reader)
	wire, err := readShellJSONRequest(decoder)
	if err != nil {
		return shellRequest{}, shellJSONRequestError(err)
	}
	if _, err := decoder.ReadToken(); !errors.Is(err, io.EOF) {
		return shellRequest{}, shellJSONRequestError(err)
	}
	return shellRequestFromJSON(wire)
}

// Preserve reader errors as causes while rejecting malformed JSON as a protocol
// mismatch. jsontext exposes lexical failures as SyntacticError, and returns
// transport errors separately.
func shellJSONRequestError(err error) error {
	if err == nil {
		return errInvalidShellCompletionAdapter
	}
	if errors.Is(err, io.EOF) {
		return errInvalidShellCompletionAdapter
	}
	if errors.Is(err, errInvalidShellCompletionAdapter) {
		return errInvalidShellCompletionAdapter
	}
	if _, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
		return errInvalidShellCompletionAdapter
	}
	failure := &shellProtocolError{
		operation: shellReadRequest,
		cause:     err,
	}
	return failure
}

func readShellJSONRequest(decoder *jsontext.Decoder) (shellJSONRequest, error) {
	var wire shellJSONRequest
	readField := func(name string) error {
		switch name {
		case "response_encoding":
			value, err := readShellJSONString(decoder)
			if err == nil && value == "" {
				return errInvalidShellCompletionAdapter
			}
			wire.ResponseEncoding = value
			return err
		case "shell":
			value, err := readShellJSONShellObject(decoder)
			wire.Shell = value
			return err
		case "input":
			value, err := readShellJSONInputObject(decoder)
			wire.Input = value
			return err
		case "matching":
			value, err := readShellJSONString(decoder)
			if err == nil && value == "" {
				return errInvalidShellCompletionAdapter
			}
			wire.Matching = value
			return err
		case "capabilities":
			value, err := readShellJSONStrings(decoder)
			wire.Capabilities = value
			return err
		case "native_capabilities":
			value, err := readShellJSONStrings(decoder)
			wire.NativeCapabilities = value
			return err
		default:
			return errInvalidShellCompletionAdapter
		}
	}
	err := readShellJSONObject(decoder, readField)
	return wire, err
}

func readShellJSONShellObject(decoder *jsontext.Decoder) (*shellJSONShell, error) {
	wire := &shellJSONShell{}
	readField := func(name string) error {
		value, err := readShellJSONString(decoder)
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
	}
	err := readShellJSONObject(decoder, readField)
	return wire, err
}

func readShellJSONInputObject(decoder *jsontext.Decoder) (*shellJSONInput, error) {
	wire := &shellJSONInput{}
	readField := func(name string) error {
		switch name {
		case "topology":
			value, err := readShellJSONString(decoder)
			if err == nil && value == "" {
				return errInvalidShellCompletionAdapter
			}
			wire.Topology = value
			return err
		case "exact_argv_prefix":
			value, err := readShellJSONInt(decoder)
			wire.ExactArgvPrefix = value
			return err
		case "words":
			readWord := func() error {
				word, err := readShellJSONWordObject(decoder)
				if err == nil {
					wire.Words = append(wire.Words, word)
				}
				return err
			}
			return readShellJSONArray(decoder, readWord)
		case "cursor":
			value, err := readShellJSONCursorObject(decoder)
			wire.Cursor = value
			return err
		default:
			return errInvalidShellCompletionAdapter
		}
	}
	err := readShellJSONObject(decoder, readField)
	return wire, err
}

func readShellJSONWordObject(decoder *jsontext.Decoder) (shellJSONWord, error) {
	var wire shellJSONWord
	readField := func(name string) error {
		value, err := readShellJSONString(decoder)
		if err != nil {
			return err
		}
		switch name {
		case "value":
			wire.Value = &value
		case "fidelity":
			if value == "" {
				return errInvalidShellCompletionAdapter
			}
			wire.Fidelity = value
		default:
			return errInvalidShellCompletionAdapter
		}
		return nil
	}
	err := readShellJSONObject(decoder, readField)
	return wire, err
}

func readShellJSONCursorObject(decoder *jsontext.Decoder) (*shellJSONCursor, error) {
	wire := &shellJSONCursor{}
	readField := func(name string) error {
		switch name {
		case "word":
			value, err := readShellJSONInt(decoder)
			wire.Word = &value
			return err
		case "byte":
			value, err := readShellJSONInt(decoder)
			wire.Byte = &value
			return err
		case "space":
			value, err := readShellJSONString(decoder)
			if err == nil && value == "" {
				return errInvalidShellCompletionAdapter
			}
			wire.Space = value
			return err
		default:
			return errInvalidShellCompletionAdapter
		}
	}
	err := readShellJSONObject(decoder, readField)
	return wire, err
}

func readShellJSONStrings(decoder *jsontext.Decoder) ([]string, error) {
	var values []string
	readElement := func() error {
		value, err := readShellJSONString(decoder)
		if err == nil {
			values = append(values, value)
		}
		return err
	}
	err := readShellJSONArray(decoder, readElement)
	return values, err
}

func readShellJSONObject(decoder *jsontext.Decoder, field func(string) error) error {
	token, err := decoder.ReadToken()
	if err != nil {
		failure := shellJSONReadError{
			cause: err,
		}
		return failure
	}
	if token.Kind() != jsontext.KindBeginObject {
		return errInvalidShellCompletionAdapter
	}
	for decoder.PeekKind() != jsontext.KindEndObject {
		name, err := decoder.ReadToken()
		if err != nil {
			failure := shellJSONReadError{
				cause: err,
			}
			return failure
		}
		if name.Kind() != jsontext.KindString {
			return errInvalidShellCompletionAdapter
		}
		fieldName := name.String()
		if err := field(fieldName); err != nil {
			return err
		}
	}
	if _, err := decoder.ReadToken(); err != nil {
		failure := shellJSONReadError{
			cause: err,
		}
		return failure
	}
	return nil
}

func readShellJSONArray(decoder *jsontext.Decoder, element func() error) error {
	token, err := decoder.ReadToken()
	if err != nil {
		failure := shellJSONReadError{
			cause: err,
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
		failure := shellJSONReadError{
			cause: err,
		}
		return failure
	}
	return nil
}

func readShellJSONString(decoder *jsontext.Decoder) (string, error) {
	token, err := decoder.ReadToken()
	if err != nil {
		failure := shellJSONReadError{
			cause: err,
		}
		return "", failure
	}
	if token.Kind() != jsontext.KindString {
		return "", errInvalidShellCompletionAdapter
	}
	return token.String(), nil
}

func readShellJSONInt(decoder *jsontext.Decoder) (int, error) {
	token, err := decoder.ReadToken()
	if err != nil {
		failure := shellJSONReadError{
			cause: err,
		}
		return 0, failure
	}
	if token.Kind() != jsontext.KindNumber {
		return 0, errInvalidShellCompletionAdapter
	}
	tokenText := token.String()
	if !canonicalDecimal(tokenText) {
		return 0, errInvalidShellCompletionAdapter
	}
	value, err := strconv.Atoi(tokenText)
	if err != nil {
		return 0, errInvalidShellCompletionAdapter
	}
	return value, nil
}

func shellRequestFromJSON(wire shellJSONRequest) (shellRequest, error) {
	if wire.Shell == nil {
		return shellRequest{}, errInvalidShellCompletionAdapter
	}
	if wire.Shell.Family == nil {
		return shellRequest{}, errInvalidShellCompletionAdapter
	}
	if wire.Shell.Version == nil {
		return shellRequest{}, errInvalidShellCompletionAdapter
	}
	if wire.Input == nil {
		return shellRequest{}, errInvalidShellCompletionAdapter
	}
	if wire.Input.Cursor == nil {
		return shellRequest{}, errInvalidShellCompletionAdapter
	}
	if wire.Input.Cursor.Word == nil {
		return shellRequest{}, errInvalidShellCompletionAdapter
	}
	if wire.Input.Cursor.Byte == nil {
		return shellRequest{}, errInvalidShellCompletionAdapter
	}
	if len(wire.Input.Words) == 0 {
		return shellRequest{}, errInvalidShellCompletionAdapter
	}
	cursor := CompletionObservedCursor{
		Word:  *wire.Input.Cursor.Word,
		Byte:  *wire.Input.Cursor.Byte,
		Space: CompletionCursorSpaceObservedWordBytes,
	}
	input := CompletionInputObservation{
		Topology:        CompletionArgvTopologyUncertain,
		ExactArgvPrefix: wire.Input.ExactArgvPrefix,
		Cursor:          cursor,
	}
	request := shellRequest{
		shellFamily:  *wire.Shell.Family,
		shellVersion: *wire.Shell.Version,
		input:        input,
		matching:     shellMatchingPrefix,
	}
	if wire.ResponseEncoding != "" {
		codec, ok := parseShellCodec(wire.ResponseEncoding)
		if !ok {
			return shellRequest{}, errInvalidShellCompletionAdapter
		}
		request.responseCodec = codec
	}
	if wire.Input.Topology != "" {
		var ok bool
		request.input.Topology, ok = parseTopology(wire.Input.Topology)
		if !ok {
			return shellRequest{}, errInvalidShellCompletionAdapter
		}
	}
	if wire.Input.Cursor.Space != "" {
		var ok bool
		request.input.Cursor.Space, ok = parseCursorSpace(wire.Input.Cursor.Space)
		if !ok {
			return shellRequest{}, errInvalidShellCompletionAdapter
		}
	}
	request.input.Words = make([]CompletionObservedWord, len(wire.Input.Words))
	for index, word := range wire.Input.Words {
		if word.Value == nil {
			return shellRequest{}, errInvalidShellCompletionAdapter
		}
		fidelity := CompletionInputFidelityLexical
		if word.Fidelity != "" {
			var ok bool
			fidelity, ok = parseFidelity(word.Fidelity)
			if !ok {
				return shellRequest{}, errInvalidShellCompletionAdapter
			}
		}
		request.input.Words[index] = CompletionObservedWord{
			Value:    *word.Value,
			Fidelity: fidelity,
		}
	}
	if wire.Matching != "" {
		var ok bool
		request.matching, ok = parseMatching(wire.Matching)
		if !ok {
			return shellRequest{}, errInvalidShellCompletionAdapter
		}
	}
	applyShellCapabilities(&request.capabilities, wire.Capabilities, wire.NativeCapabilities)
	return request, nil
}

type shellJSONResponse struct {
	Failed        bool                    `json:"failed"`
	Replace       shellJSONReplace        `json:"replace"`
	Spacing       string                  `json:"spacing"`
	Items         []shellJSONItem         `json:"items"`
	Groups        []shellJSONGroup        `json:"groups,omitempty"`
	Messages      []shellJSONMessage      `json:"messages,omitempty"`
	Native        []string                `json:"native,omitempty"`
	NativeFilters []shellJSONNativeFilter `json:"native_filters,omitempty"`
	Delegation    *shellJSONDelegation    `json:"delegation,omitempty"`
}

type shellJSONNativeFilter struct {
	Index      int      `json:"index"`
	Extensions []string `json:"extensions,omitempty"`
	Directory  string   `json:"directory,omitempty"`
}

type shellJSONReplace struct {
	Argument int `json:"argument"`
	Start    int `json:"start"`
	End      int `json:"end"`
}

type shellJSONRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type shellJSONItem struct {
	Value            string           `json:"value"`
	Replacement      []string         `json:"replacement,omitempty"`
	Spacing          string           `json:"spacing"`
	DisplayText      string           `json:"display_text,omitempty"`
	Description      string           `json:"description,omitempty"`
	Detail           string           `json:"detail,omitempty"`
	Kind             string           `json:"kind,omitempty"`
	Group            string           `json:"group,omitempty"`
	MatchRanges      []shellJSONRange `json:"match_ranges,omitempty"`
	CommitCharacters []string         `json:"commit_characters,omitempty"`
}

type shellJSONGroup struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type shellJSONMessage struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

type shellJSONDelegation struct {
	Args   []string                  `json:"args"`
	Cursor shellJSONDelegationCursor `json:"cursor"`
}

type shellJSONDelegationCursor struct {
	Argument int `json:"argument"`
	Byte     int `json:"byte"`
}

func encodeJSON(writer io.Writer, response shellResponse) error {
	spacing, ok := spacingToken(response.Spacing)
	if !ok {
		return errInvalidShellCompletionAdapter
	}
	wire := shellJSONResponse{
		Failed: response.Failed,
		Replace: shellJSONReplace{
			Argument: response.Replace.Argument,
			Start:    response.Replace.Start,
			End:      response.Replace.End,
		},
		Spacing: spacing,
		Items:   make([]shellJSONItem, 0, len(response.Items)),
	}
	for _, item := range response.Items {
		itemSpacing, ok := spacingToken(item.Spacing)
		if !ok {
			return errInvalidShellCompletionAdapter
		}
		if item.Replacement != nil && len(item.Replacement) == 0 {
			return errInvalidShellCompletionAdapter
		}
		var kind string
		if item.Kind != CompletionCandidateUnknown {
			kind, ok = candidateKindToken(item.Kind)
			if !ok {
				return errInvalidShellCompletionAdapter
			}
		}
		wireItem := shellJSONItem{
			Value:            item.Value,
			Spacing:          itemSpacing,
			DisplayText:      item.DisplayText,
			Description:      item.Description,
			Detail:           item.Detail,
			Kind:             kind,
			Group:            item.Group,
			CommitCharacters: item.CommitCharacters,
		}
		if item.Replacement != nil {
			wireItem.Replacement = item.Replacement
		}
		wireItem.MatchRanges = make([]shellJSONRange, len(item.MatchRanges))
		for index, matchRange := range item.MatchRanges {
			wireItem.MatchRanges[index] = shellJSONRange(matchRange)
		}
		wire.Items = append(wire.Items, wireItem)
	}
	wire.Groups = make([]shellJSONGroup, len(response.Groups))
	for index, group := range response.Groups {
		wire.Groups[index] = shellJSONGroup{
			ID:    group.ID,
			Label: group.Label,
		}
	}
	wire.Messages = make([]shellJSONMessage, 0, len(response.Messages))
	for _, message := range response.Messages {
		kind, ok := messageKindToken(message.Kind)
		if !ok || kind == shellTokenUnknown {
			return errInvalidShellCompletionAdapter
		}
		wire.Messages = append(wire.Messages, shellJSONMessage{
			Kind: kind,
			Text: message.Text,
		})
	}
	for index, native := range response.Native {
		token, ok := nativeKindToken(native.Kind)
		if !ok || token == shellTokenUnknown {
			return errInvalidShellCompletionAdapter
		}
		wire.Native = append(wire.Native, token)
		if len(native.Extensions) != 0 || native.Directory != "" {
			wire.NativeFilters = append(wire.NativeFilters, shellJSONNativeFilter{Index: index, Extensions: native.Extensions, Directory: native.Directory})
		}
	}
	if response.Delegation != nil {
		var args []string
		if len(response.Delegation.Args) != 0 {
			args = response.Delegation.Args
		}
		wire.Delegation = &shellJSONDelegation{
			Args: args,
			Cursor: shellJSONDelegationCursor{
				Argument: response.Delegation.Cursor.Argument,
				Byte:     response.Delegation.Cursor.Byte,
			},
		}
	}
	return writeAdapterJSONResponse(writer, wire)
}

func canonicalDecimal(value string) bool {
	if value == "0" {
		return true
	}
	if value == "" || value == "-0" || value[0] == '+' {
		return false
	}
	var start int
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

func writeAdapterJSONResponse(writer io.Writer, response shellJSONResponse) error {
	if err := validateAdapterJSONResponseText(response); err != nil {
		return err
	}
	data, err := json.Marshal(response)
	if err != nil {
		failure := &shellProtocolError{
			operation: shellEncodeJSON,
			cause:     err,
		}
		return failure
	}
	n, err := writer.Write(data)
	if err == nil && n < len(data) {
		err = io.ErrShortWrite
	}
	if err != nil {
		failure := &shellProtocolError{
			operation: shellWriteJSON,
			cause:     err,
		}
		return failure
	}
	return nil
}

func validateAdapterJSONResponseText(response shellJSONResponse) error {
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
			if !utf8.ValidString(value) {
				return errInvalidShellCompletionAdapter
			}
			if utf8.RuneCountInString(value) != 1 {
				return errInvalidShellCompletionAdapter
			}
		}
	}
	for _, group := range response.Groups {
		if !utf8.ValidString(group.ID) {
			return errInvalidShellCompletionAdapter
		}
		if !utf8.ValidString(group.Label) {
			return errInvalidShellCompletionAdapter
		}
	}
	for _, message := range response.Messages {
		if !utf8.ValidString(message.Kind) {
			return errInvalidShellCompletionAdapter
		}
		if !utf8.ValidString(message.Text) {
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
