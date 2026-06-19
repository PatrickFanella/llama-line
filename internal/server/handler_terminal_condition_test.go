package server

import (
	"errors"
	"net/http"
	"testing"
)

func TestTerminalConditionFromResponseSemanticEmptyNoTool(t *testing.T) {
	got := terminalConditionFromResponse(nil, []byte(`{"choices":[{"message":{"content":"","tool_calls":[]}}]}`))
	if got != "" {
		t.Fatalf("terminalConditionFromResponse(nil, ...) = %q, want empty", got)
	}
	if !responseSemanticEmptyNoTool([]byte(`{"message":{"content":"","tool_calls":[]}}`)) {
		t.Fatal("responseSemanticEmptyNoTool() = false, want true")
	}
	if got := terminalConditionFromResponse(&http.Response{StatusCode: 200}, []byte(`{"message":{"content":"","tool_calls":[]}}`)); got != "empty_no_tool" {
		t.Fatalf("terminalConditionFromResponse() = %q, want empty_no_tool", got)
	}
}

func TestTerminalConditionFromResponseOpenAICompletionText(t *testing.T) {
	body := []byte(`{"choices":[{"text":"hello"}]}`)
	if responseSemanticEmptyNoTool(body) {
		t.Fatal("responseSemanticEmptyNoTool() = true for choices[].text, want false")
	}
	if !responseHasMessageContent(body) {
		t.Fatal("responseHasMessageContent() = false for choices[].text, want true")
	}
	if got := terminalConditionFromResponse(&http.Response{StatusCode: 200}, body); got != "success" {
		t.Fatalf("terminalConditionFromResponse() = %q, want success", got)
	}
}

func TestTerminalConditionFromResultErrorPreservesTypedCondition(t *testing.T) {
	err := terminalConditionError{Condition: "empty_no_tool"}
	if got := terminalConditionFromResultError(err); got != "empty_no_tool" {
		t.Fatalf("terminalConditionFromResultError() = %q, want empty_no_tool", got)
	}
	wrapped := errors.Join(errors.New("dedup primary failed"), err)
	if got := terminalConditionFromResultError(wrapped); got != "empty_no_tool" {
		t.Fatalf("terminalConditionFromResultError(wrapped) = %q, want empty_no_tool", got)
	}
}
