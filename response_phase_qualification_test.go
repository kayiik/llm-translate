package translate

import (
	"encoding/json"
	"strings"
	"testing"
)

func finalAnswerFixture(phase, status string) map[string]any {
	return map[string]any{
		"id": "fixture-response", "object": "response", "status": status,
		"output": []any{map[string]any{
			"id": "fixture-message", "type": "message", "role": "assistant", "status": "completed", "phase": phase,
			"content": []any{map[string]any{"type": "output_text", "text": "CAPTURE_OK", "annotations": []any{}}},
		}},
		"usage": map[string]any{"input_tokens": 2, "output_tokens": 3, "total_tokens": 5},
	}
}

func TestFinalAnswerDisplayRejectsAdditionalPhasedMessagesAndNonemptyLogprobs(t *testing.T) {
	response := finalAnswerFixture("final_answer", "completed")
	item := response["output"].([]any)[0].(map[string]any)
	part := item["content"].([]any)[0].(map[string]any)
	part["logprobs"] = []any{}
	if got := AssessConversion(ConversionChatToResponses, PhaseResponse, response, FidelityRequirements{}); got.Feasibility != FeasibilitySupported {
		t.Fatalf("empty optional log probabilities rejected: %+v", got)
	}
	part["logprobs"] = []any{map[string]any{"token": "CAPTURE_OK", "logprob": -0.1}}
	if got := AssessConversion(ConversionChatToResponses, PhaseResponse, response, FidelityRequirements{}); got.Feasibility == FeasibilitySupported {
		t.Fatalf("nonempty log probabilities disappeared: %+v", got)
	}
	delete(part, "logprobs")
	response["output"] = append(response["output"].([]any), map[string]any{
		"type": "message", "role": "assistant", "status": "completed", "phase": "commentary",
		"content": []any{map[string]any{"type": "output_text", "text": "unrelated"}},
	})
	if got := AssessConversion(ConversionChatToResponses, PhaseResponse, response, FidelityRequirements{}); got.Feasibility == FeasibilitySupported {
		t.Fatalf("multiple phased messages were collapsed into a final answer: %+v", got)
	}
}

func TestResponsesStreamModerationMetadataIsOnlyDisplayAdvisoryWhenUnblocked(t *testing.T) {
	metadata := map[string]any{"openai_chatgpt_moderation_metadata": map[string]any{
		"generation": map[string]any{}, "tool_call": map[string]any{}, "tool_response": map[string]any{},
		"prompt": map[string]any{"omnimod": map[string]any{
			"protection_type": "fixture", "outputs": []any{map[string]any{"is_blocked": false, "results": []any{}}},
		}},
	}}
	for _, tc := range []struct {
		name    string
		change  func()
		allowed bool
	}{
		{"unblocked", func() {}, true},
		{"blocked", func() {
			metadata["openai_chatgpt_moderation_metadata"].(map[string]any)["prompt"].(map[string]any)["omnimod"].(map[string]any)["outputs"].([]any)[0].(map[string]any)["is_blocked"] = true
		}, false},
		{"unknown extra field", func() { metadata["extra"] = "future" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			metadata["openai_chatgpt_moderation_metadata"].(map[string]any)["prompt"].(map[string]any)["omnimod"].(map[string]any)["outputs"].([]any)[0].(map[string]any)["is_blocked"] = false
			delete(metadata, "extra")
			tc.change()
			raw, err := json.Marshal(map[string]any{"type": "response.metadata", "metadata": metadata})
			if err != nil {
				t.Fatal(err)
			}
			events := []string{
				`{"type":"response.created","response":{"id":"fixture","object":"response","status":"in_progress","output":[]}}`,
				string(raw),
				`{"type":"response.completed","response":{"id":"fixture","object":"response","status":"completed","output":[],"usage":{"input_tokens":1,"output_tokens":0,"total_tokens":1}}}`,
			}
			result := ResponsesSSEToOpenAIChunksObserved(pullItems(events), "fixture", func(string) {}, StreamObservationOptions{})
			if result.Completed != tc.allowed || (result.Err == nil) != tc.allowed {
				t.Fatalf("moderation %s: completed=%t err=%v, want supported=%t", tc.name, result.Completed, result.Err, tc.allowed)
			}
		})
	}
}

func TestCompletedFinalAnswerPhaseIsDisplayOnlyButNotReplayable(t *testing.T) {
	response := finalAnswerFixture("final_answer", "completed")
	assessment := AssessConversion(ConversionChatToResponses, PhaseResponse, response, FidelityRequirements{})
	if assessment.Feasibility != FeasibilitySupported || assessment.Report.HasMaterialLoss() {
		t.Fatalf("final Chat display should be supported: %+v", assessment)
	}
	if got := ResponsesToChatWithReport("fixture", response).Value["choices"]; got == nil {
		t.Fatal("final Chat display has no choice")
	}
	for _, tc := range []struct {
		name         string
		phase, state string
		replay       bool
	}{
		{"commentary", "commentary", "completed", false},
		{"future phase", "future_phase", "completed", false},
		{"incomplete final", "final_answer", "incomplete", false},
		{"native replay", "final_answer", "completed", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := AssessConversion(ConversionChatToResponses, PhaseResponse, finalAnswerFixture(tc.phase, tc.state), FidelityRequirements{Replay: tc.replay})
			if got.Feasibility == FeasibilitySupported {
				t.Fatalf("lost phase was accepted: %+v", got)
			}
		})
	}
}

func TestCompletedProviderResponseMetadataDoesNotHideMaterialOutput(t *testing.T) {
	response := finalAnswerFixture("final_answer", "completed")
	response["completed_at"] = 12
	response["frequency_penalty"] = 0
	response["presence_penalty"] = 0
	response["prompt_cache_key"] = "synthetic-cache"
	response["prompt_cache_retention"] = "24h"
	response["safety_identifier"] = "synthetic-id"
	response["tool_usage"] = map[string]any{"web_search": map[string]any{"num_requests": 0}}
	response["copilot_usage"] = map[string]any{"token_details": []any{map[string]any{"token_count": 3}}}
	if a := AssessConversion(ConversionChatToResponses, PhaseResponse, response, FidelityRequirements{}); a.Feasibility != FeasibilitySupported {
		t.Fatalf("provider's display metadata rejected: %+v", a)
	}
	response["tool_usage"] = map[string]any{"web_search": map[string]any{"num_requests": 1}}
	if a := AssessConversion(ConversionChatToResponses, PhaseResponse, response, FidelityRequirements{}); a.Feasibility == FeasibilitySupported {
		t.Fatalf("nonempty tool usage disappeared: %+v", a)
	}
}

func TestFinalAnswerPhaseOnResponsesStreamDoesNotDropText(t *testing.T) {
	input := []string{
		`{"type":"response.created","response":{"id":"fixture-response","object":"response","status":"in_progress","output":[]}}`,
		`{"type":"response.output_item.added","output_index":0,"item":{"id":"fixture-message","type":"message","role":"assistant","status":"in_progress","phase":"final_answer","content":[]}}`,
		`{"type":"response.content_part.added","output_index":0,"content_index":0,"item_id":"fixture-message","part":{"type":"output_text","text":"","annotations":[]}}`,
		`{"type":"response.output_text.delta","output_index":0,"content_index":0,"item_id":"fixture-message","delta":"CAPTURE_OK"}`,
		`{"type":"response.output_item.done","output_index":0,"item":{"id":"fixture-message","type":"message","role":"assistant","status":"completed","phase":"final_answer","content":[{"type":"output_text","text":"CAPTURE_OK","annotations":[]}]}}`,
		`{"type":"response.completed","response":{"id":"fixture-response","object":"response","status":"completed","output":[{"id":"fixture-message","type":"message","role":"assistant","status":"completed","phase":"final_answer","content":[{"type":"output_text","text":"CAPTURE_OK","annotations":[]}]}],"usage":{"input_tokens":2,"output_tokens":3,"total_tokens":5}}}`,
	}
	var output []string
	result := ResponsesSSEToOpenAIChunksObserved(pullItems(input), "fixture", func(value string) { output = append(output, value) }, StreamObservationOptions{IncludeUsage: true})
	if result.Err != nil || !result.Completed || !strings.Contains(strings.Join(output, ""), "CAPTURE_OK") {
		t.Fatalf("final-answer stream failed: err=%v completed=%t chunks=%d", result.Err, result.Completed, len(output))
	}
}

func TestChatToResponsesStreamUsageIsSatisfiedAtTheTerminal(t *testing.T) {
	for _, test := range []struct {
		name   string
		option any
		want   bool
	}{
		{"include final usage", map[string]any{"include_usage": true}, true},
		{"no optional usage", map[string]any{"include_usage": false}, true},
		{"unknown option", map[string]any{"include_usage": true, "future": true}, false},
		{"invalid option", map[string]any{"include_usage": "true"}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := map[string]any{"model": "fixture", "stream": true, "stream_options": test.option, "messages": []any{map[string]any{"role": "user", "content": "hi"}}}
			a := AssessConversion(ConversionChatToResponses, PhaseRequest, body, FidelityRequirements{})
			if supported := a.Feasibility == FeasibilitySupported; supported != test.want {
				t.Fatalf("stream usage option assessment=%+v, want support=%t", a, test.want)
			}
		})
	}
}

// chatResponseWithGenerationID mirrors the chat-completion shape Kilo's
// router returns for reflection/beam-contributor: a top-level generationId
// (a gen_<ULID> string, equal to id) beside the documented fields.
func chatResponseWithGenerationID(generationID any) map[string]any {
	return map[string]any{
		"id": "gen_01M9CAM3SBJQTTF4RWWJ4DKJBN", "object": "chat.completion",
		"created": 1796783874, "model": "reflection/beam-contributor",
		"choices": []any{map[string]any{
			"index":         0,
			"message":       map[string]any{"role": "assistant", "content": "CAPTURE_OK"},
			"finish_reason": "stop",
		}},
		"usage":              map[string]any{"prompt_tokens": 54, "completion_tokens": 16, "total_tokens": 70},
		"system_fingerprint": "fp_fixture",
		"generationId":       generationID,
	}
}

func TestChatResponseGenerationIDIsAssessedDisplayMetadata(t *testing.T) {
	for _, edge := range []ConversionID{ConversionMessagesToChat, ConversionResponsesToChat} {
		t.Run(string(edge), func(t *testing.T) {
			response := chatResponseWithGenerationID("gen_01M9CAM3SBJQTTF4RWWJ4DKJBN")
			if a := AssessConversion(edge, PhaseResponse, response, FidelityRequirements{}); a.Feasibility != FeasibilitySupported {
				t.Fatalf("string generationId rejected: %+v", a)
			}
			response["generationId"] = 42
			if a := AssessConversion(edge, PhaseResponse, response, FidelityRequirements{}); a.Feasibility == FeasibilitySupported || !containsString(a.UnknownPaths, "generationId") {
				t.Fatalf("non-string generationId was assessed: %+v", a)
			}
		})
	}
	// The conversions build the target from id, choices, and usage only, so
	// the tracking identifier must not leak into the converted response.
	anthropic := OpenAIResponseToAnthropicWithReport(chatResponseWithGenerationID("gen_01M9CAM3SBJQTTF4RWWJ4DKJBN"), "").Value
	raw, err := json.Marshal(anthropic)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "CAPTURE_OK") || strings.Contains(string(raw), "generationId") {
		t.Fatalf("converted Anthropic response lost text or kept generationId: %s", raw)
	}
	responses := ChatResponseToResponsesWithReport("", chatResponseWithGenerationID("gen_01M9CAM3SBJQTTF4RWWJ4DKJBN")).Value
	raw, err = json.Marshal(responses)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "CAPTURE_OK") || strings.Contains(string(raw), "generationId") {
		t.Fatalf("converted Responses response lost text or kept generationId: %s", raw)
	}
}

func TestChatStreamGenerationIDOnTerminalChunkIsNotUnknown(t *testing.T) {
	// Kilo SSE chunks carry generationId only on the terminal usage chunk;
	// the observed-stream path assesses delta keys, never top-level chunk
	// keys, so it must stay supported. This test pins that behaviour.
	chunks := []string{
		`{"id":"gen_01M9CAM7WFMKE87ZDPXD45A5Y2","object":"chat.completion.chunk","created":1796783874,"model":"reflection/beam-contributor","choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}`,
		`{"id":"gen_01M9CAM7WFMKE87ZDPXD45A5Y2","object":"chat.completion.chunk","created":1796783874,"model":"reflection/beam-contributor","choices":[{"index":0,"delta":{"content":"CAPTURE_OK"},"finish_reason":null}]}`,
		`{"id":"gen_01M9CAM7WFMKE87ZDPXD45A5Y2","object":"chat.completion.chunk","created":1796783874,"model":"reflection/beam-contributor","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":54,"completion_tokens":16,"total_tokens":70},"generationId":"gen_01M9CAM7WFMKE87ZDPXD45A5Y2"}`,
		"[DONE]",
	}
	var output []string
	result := OpenAIStreamToAnthropicSSEObserved(pullItems(chunks), "reflection/beam-contributor", func(s string) { output = append(output, s) }, StreamObservationOptions{})
	if result.Err != nil || !result.Completed {
		t.Fatalf("generationId chunk stream failed: err=%v completed=%t", result.Err, result.Completed)
	}
	if result.Assessment.Feasibility != FeasibilitySupported {
		t.Fatalf("generationId chunk stream not supported: %+v", result.Assessment)
	}
	for _, path := range result.Assessment.UnknownPaths {
		if strings.Contains(path, "generationId") {
			t.Fatalf("generationId became unknown on the stream path: %+v", result.Assessment)
		}
	}
	if !strings.Contains(strings.Join(output, ""), "CAPTURE_OK") {
		t.Fatalf("stream lost text: %v", output)
	}
}

// chatResponseWithUserTier mirrors the chat-completion shape Pollinations
// returns for openai-fast: a top-level user_tier (the caller's tier —
// "anonymous" on no-key calls; documented tiers are anonymous, seed,
// flower, nectar) beside the documented fields.
func chatResponseWithUserTier(userTier any) map[string]any {
	return map[string]any{
		"id": "pllns_fixture", "object": "chat.completion",
		"created": 1796783874, "model": "gpt-oss-20b",
		"choices": []any{map[string]any{
			"index":         0,
			"message":       map[string]any{"role": "assistant", "content": "CAPTURE_OK"},
			"finish_reason": "stop",
		}},
		"usage":     map[string]any{"prompt_tokens": 54, "completion_tokens": 16, "total_tokens": 70},
		"user_tier": userTier,
	}
}

func TestChatResponseUserTierIsAssessedDisplayMetadata(t *testing.T) {
	for _, edge := range []ConversionID{ConversionMessagesToChat, ConversionResponsesToChat} {
		t.Run(string(edge), func(t *testing.T) {
			response := chatResponseWithUserTier("anonymous")
			if a := AssessConversion(edge, PhaseResponse, response, FidelityRequirements{}); a.Feasibility != FeasibilitySupported {
				t.Fatalf("string user_tier rejected: %+v", a)
			}
			response["user_tier"] = 42
			if a := AssessConversion(edge, PhaseResponse, response, FidelityRequirements{}); a.Feasibility == FeasibilitySupported || !containsString(a.UnknownPaths, "user_tier") {
				t.Fatalf("non-string user_tier was assessed: %+v", a)
			}
		})
	}
	// The conversions build the target from id, choices, and usage only, so
	// the caller-tier marker must not leak into the converted response.
	anthropic := OpenAIResponseToAnthropicWithReport(chatResponseWithUserTier("anonymous"), "").Value
	raw, err := json.Marshal(anthropic)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "CAPTURE_OK") || strings.Contains(string(raw), "user_tier") {
		t.Fatalf("converted Anthropic response lost text or kept user_tier: %s", raw)
	}
	responses := ChatResponseToResponsesWithReport("", chatResponseWithUserTier("anonymous")).Value
	raw, err = json.Marshal(responses)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "CAPTURE_OK") || strings.Contains(string(raw), "user_tier") {
		t.Fatalf("converted Responses response lost text or kept user_tier: %s", raw)
	}
}

func TestChatStreamUserTierOnTerminalChunkIsNotUnknown(t *testing.T) {
	// Pollinations SSE chunks carry user_tier at the top level of the
	// terminal usage chunk (as in the non-stream response); the
	// observed-stream path assesses delta keys, never top-level chunk keys,
	// so it must stay supported. This test pins that behaviour.
	chunks := []string{
		`{"id":"pllns_fixture","object":"chat.completion.chunk","created":1796783874,"model":"gpt-oss-20b","choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}`,
		`{"id":"pllns_fixture","object":"chat.completion.chunk","created":1796783874,"model":"gpt-oss-20b","choices":[{"index":0,"delta":{"content":"CAPTURE_OK"},"finish_reason":null}]}`,
		`{"id":"pllns_fixture","object":"chat.completion.chunk","created":1796783874,"model":"gpt-oss-20b","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":54,"completion_tokens":16,"total_tokens":70},"user_tier":"anonymous"}`,
		"[DONE]",
	}
	var output []string
	result := OpenAIStreamToAnthropicSSEObserved(pullItems(chunks), "gpt-oss-20b", func(s string) { output = append(output, s) }, StreamObservationOptions{})
	if result.Err != nil || !result.Completed {
		t.Fatalf("user_tier chunk stream failed: err=%v completed=%t", result.Err, result.Completed)
	}
	if result.Assessment.Feasibility != FeasibilitySupported {
		t.Fatalf("user_tier chunk stream not supported: %+v", result.Assessment)
	}
	for _, path := range result.Assessment.UnknownPaths {
		if strings.Contains(path, "user_tier") {
			t.Fatalf("user_tier became unknown on the stream path: %+v", result.Assessment)
		}
	}
	if !strings.Contains(strings.Join(output, ""), "CAPTURE_OK") {
		t.Fatalf("stream lost text: %v", output)
	}
}

func containsString(paths []string, want string) bool {
	for _, path := range paths {
		if path == want {
			return true
		}
	}
	return false
}

// chatResponseWithReasoningDetails mirrors the chat-completion shape Kilo's
// meta/muse-ember-1.1:free returns: an assistant message carrying
// reasoning_details entries beside the documented fields.
func chatResponseWithReasoningDetails(details any) map[string]any {
	return map[string]any{
		"id": "chatcmpl-ember", "object": "chat.completion",
		"created": 1796783874, "model": "meta/muse-ember-1.1:free",
		"choices": []any{map[string]any{
			"index":         0,
			"message":       map[string]any{"role": "assistant", "content": "CAPTURE_OK", "reasoning_details": details},
			"finish_reason": "stop",
		}},
		"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
	}
}

// emberReasoningDetails is the muse-ember shape: encrypted opaque blobs.
func emberReasoningDetails() []any {
	return []any{
		map[string]any{"type": "reasoning.encrypted", "data": "opaque-one"},
		map[string]any{"type": "reasoning.encrypted", "data": "opaque-two"},
	}
}

func TestChatResponseReasoningDetailsIsAssessedOpaqueMetadata(t *testing.T) {
	for _, edge := range []ConversionID{ConversionMessagesToChat, ConversionResponsesToChat} {
		t.Run(string(edge), func(t *testing.T) {
			response := chatResponseWithReasoningDetails(emberReasoningDetails())
			a := AssessConversion(edge, PhaseResponse, response, FidelityRequirements{})
			if a.Feasibility != FeasibilitySupported {
				t.Fatalf("muse-ember reasoning_details rejected: %+v", a)
			}
			if a.Report.HasMaterialLoss() {
				t.Fatalf("muse-ember reasoning_details kept a material loss: %+v", a)
			}
			requireLoss(t, a.Report, "choices.0.message.reasoning_details", LossAdvisory)
			for _, path := range a.UnknownPaths {
				if strings.Contains(path, "reasoning_details") {
					t.Fatalf("reasoning_details became unknown: %+v", a)
				}
			}
			// The same asymmetry holds for a reasoning.text entry carrying
			// a signature: opaque provider metadata dropped with the
			// advisory loss, not continuation state this conversion must
			// preserve.
			response = chatResponseWithReasoningDetails([]any{map[string]any{"type": "reasoning.text", "text": "hmm", "signature": "sig-r"}})
			if a := AssessConversion(edge, PhaseResponse, response, FidelityRequirements{}); a.Feasibility != FeasibilitySupported || a.Report.HasMaterialLoss() {
				t.Fatalf("reasoning.text reasoning_details rejected: %+v", a)
			}
			// Non-conforming shapes stay unassessed and fail closed.
			for _, tc := range []struct {
				name    string
				details any
				unknown string
			}{
				{"non-string data", []any{map[string]any{"type": "reasoning.encrypted", "data": 42}}, "choices.0.message.reasoning_details.0.data"},
				{"non-object entry", []any{"opaque"}, "choices.0.message.reasoning_details.0"},
				{"non-list value", "opaque", "choices.0.message.reasoning_details"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					response := chatResponseWithReasoningDetails(tc.details)
					a := AssessConversion(edge, PhaseResponse, response, FidelityRequirements{})
					if a.Feasibility == FeasibilitySupported || !containsString(a.UnknownPaths, tc.unknown) {
						t.Fatalf("non-conforming reasoning_details was assessed: %+v", a)
					}
				})
			}
		})
	}
	// The conversions build the target from id, choices, and usage only, so
	// the opaque blob must not leak into the converted response.
	anthropic := OpenAIResponseToAnthropicWithReport(chatResponseWithReasoningDetails(emberReasoningDetails()), "").Value
	raw, err := json.Marshal(anthropic)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "CAPTURE_OK") || strings.Contains(string(raw), "reasoning_details") || strings.Contains(string(raw), "opaque-one") {
		t.Fatalf("converted Anthropic response lost text or kept reasoning_details: %s", raw)
	}
	responses := ChatResponseToResponsesWithReport("", chatResponseWithReasoningDetails(emberReasoningDetails())).Value
	raw, err = json.Marshal(responses)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "CAPTURE_OK") || strings.Contains(string(raw), "reasoning_details") || strings.Contains(string(raw), "opaque-one") {
		t.Fatalf("converted Responses response lost text or kept reasoning_details: %s", raw)
	}
}

func TestChatStreamReasoningDetailsDeltaIsKnown(t *testing.T) {
	// The observed-stream path assesses delta keys, never the response
	// shape, so reasoning_details on a delta is known there. A
	// reasoning.text entry converts with only the advisory loss. An
	// encrypted blob on a delta is still reported as a material loss —
	// the stream cannot emit it — exactly as the gateway's streaming
	// test expects. This test pins that behaviour; it does not change it.
	t.Run("text delta stays supported", func(t *testing.T) {
		chunks := []string{
			`{"id":"ember_fixture","object":"chat.completion.chunk","created":1796783874,"model":"meta/muse-ember-1.1:free","choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}`,
			`{"id":"ember_fixture","object":"chat.completion.chunk","created":1796783874,"model":"meta/muse-ember-1.1:free","choices":[{"index":0,"delta":{"content":"CAPTURE_OK","reasoning_details":[{"type":"reasoning.text","text":"hmm"}]},"finish_reason":null}]}`,
			`{"id":"ember_fixture","object":"chat.completion.chunk","created":1796783874,"model":"meta/muse-ember-1.1:free","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`,
			"[DONE]",
		}
		var output []string
		result := OpenAIStreamToAnthropicSSEObserved(pullItems(chunks), "meta/muse-ember-1.1:free", func(s string) { output = append(output, s) }, StreamObservationOptions{})
		if result.Err != nil || !result.Completed {
			t.Fatalf("reasoning.text chunk stream failed: err=%v completed=%t", result.Err, result.Completed)
		}
		if result.Assessment.Feasibility != FeasibilitySupported {
			t.Fatalf("reasoning.text chunk stream not supported: %+v", result.Assessment)
		}
		for _, path := range result.Assessment.UnknownPaths {
			if strings.Contains(path, "reasoning_details") {
				t.Fatalf("reasoning_details became unknown on the stream path: %+v", result.Assessment)
			}
		}
		if !strings.Contains(strings.Join(output, ""), "CAPTURE_OK") {
			t.Fatalf("stream lost text: %v", output)
		}
	})
	t.Run("encrypted delta stays a known material loss", func(t *testing.T) {
		chunks := []string{
			`{"id":"ember_fixture","object":"chat.completion.chunk","created":1796783874,"model":"meta/muse-ember-1.1:free","choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}`,
			`{"id":"ember_fixture","object":"chat.completion.chunk","created":1796783874,"model":"meta/muse-ember-1.1:free","choices":[{"index":0,"delta":{"content":"CAPTURE_OK","reasoning_details":[{"type":"reasoning.encrypted","data":"opaque"}]},"finish_reason":null}]}`,
			`{"id":"ember_fixture","object":"chat.completion.chunk","created":1796783874,"model":"meta/muse-ember-1.1:free","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`,
			"[DONE]",
		}
		var output []string
		result := OpenAIStreamToAnthropicSSEObserved(pullItems(chunks), "meta/muse-ember-1.1:free", func(s string) { output = append(output, s) }, StreamObservationOptions{})
		if result.Err != nil || !result.Completed {
			t.Fatalf("encrypted chunk stream failed: err=%v completed=%t", result.Err, result.Completed)
		}
		for _, path := range result.Assessment.UnknownPaths {
			if strings.Contains(path, "reasoning_details") {
				t.Fatalf("reasoning_details became unknown on the stream path: %+v", result.Assessment)
			}
		}
		requireLoss(t, result.Assessment.Report, "choices.0.delta.reasoning_details.0.data", LossMaterial)
		if !strings.Contains(strings.Join(output, ""), "CAPTURE_OK") {
			t.Fatalf("stream lost text: %v", output)
		}
	})
}
