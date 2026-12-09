package translate

import (
	"encoding/json"
	"strings"
	"testing"
)

// A text-only assistant message in Messages history must convert to a Chat
// message with NO tool_calls key at all. The translator used to emit
// "tool_calls": null unconditionally, which strict backends (Beam serving
// reflection/beam-contributor) reject with 400 param=messages.2.tool_calls
// — the Claude four-turn failure (live runs 48216536530, 48217937345,
// 48231747632, 48232805034: 6/9 lanes on Beam, 9/9 on Nemotron).
func TestAnthropicRequestToOpenAI_TextOnlyAssistantHasNoToolCallsKey(t *testing.T) {
	request := map[string]any{
		"model":      "claude-test",
		"max_tokens": 64,
		"system":     "be nice",
		"messages": []any{
			map[string]any{"role": "user", "content": "Remember this token alpha. Acknowledge briefly."},
			map[string]any{"role": "assistant", "content": []any{
				map[string]any{"type": "text", "text": "Got it, alpha."},
			}},
			map[string]any{"role": "user", "content": "Return the token I asked you to remember."},
		},
	}
	messages, _, incompatible := AnthropicRequestToOpenAI(request)
	if len(incompatible) != 0 {
		t.Fatalf("unexpected incompatible blocks: %v", incompatible)
	}
	if len(messages) != 4 {
		t.Fatalf("want 4 Chat messages (system + 3 history), got %d: %v", len(messages), messages)
	}
	assistant := messages[2]
	if assistant["role"] != "assistant" {
		t.Fatalf("messages[2] is not the assistant turn-1 reply: %v", assistant)
	}
	if _, ok := assistant["tool_calls"]; ok {
		t.Fatalf("text-only assistant message carries a tool_calls key: %v", assistant)
	}
	raw, err := json.Marshal(messages)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "tool_calls") {
		t.Fatalf("converted Chat body mentions tool_calls anywhere: %s", raw)
	}
}

// A valid tool_use block must still produce a real tool_calls array.
func TestAnthropicRequestToOpenAI_ValidToolUseStillEmitsToolCalls(t *testing.T) {
	request := map[string]any{
		"model":      "claude-test",
		"max_tokens": 64,
		"messages": []any{
			map[string]any{"role": "user", "content": "find go"},
			map[string]any{"role": "assistant", "content": []any{
				map[string]any{"type": "text", "text": "searching"},
				map[string]any{"type": "tool_use", "id": "toolu_fixture", "name": "search", "input": map[string]any{"q": "go"}},
			}},
		},
	}
	messages, _, incompatible := AnthropicRequestToOpenAI(request)
	if len(incompatible) != 0 {
		t.Fatalf("unexpected incompatible blocks: %v", incompatible)
	}
	if len(messages) != 2 {
		t.Fatalf("want 2 Chat messages, got %d: %v", len(messages), messages)
	}
	calls, ok := messages[1]["tool_calls"].([]any)
	if !ok || len(calls) != 1 {
		t.Fatalf("valid tool_use did not produce one tool_calls entry: %v", messages[1])
	}
	call, ok := calls[0].(map[string]any)
	if !ok || call["id"] != "toolu_fixture" {
		t.Fatalf("tool_calls entry wrong: %v", calls)
	}
}
