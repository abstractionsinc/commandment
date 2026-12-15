package shelltest

import "strings"

const (
	failureDetailLimit = 4096
	truncationMarker   = "\u2026[truncated]"
)

func failureText(subject, detail string, cause error) string {
	const prefix = "shelltest: "
	size := len(prefix) + len(subject)
	if detail != "" {
		size += len(": ") + len(detail)
	}
	var causeText string
	if cause != nil {
		causeText = cause.Error()
		size += len(": ") + len(causeText)
	}
	var message strings.Builder
	message.Grow(size)
	message.WriteString(prefix)
	message.WriteString(subject)
	if detail != "" {
		message.WriteString(": ")
		message.WriteString(detail)
	}
	if cause != nil {
		message.WriteString(": ")
		message.WriteString(causeText)
	}
	return message.String()
}

func boundedFailureDetail(detail string) string {
	if len(detail) <= failureDetailLimit {
		return detail
	}
	const limit = failureDetailLimit - len(truncationMarker)
	return detail[:limit] + truncationMarker
}
