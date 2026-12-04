package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

func TestFinishClampsScore(t *testing.T) {
	r := finish(rawResult{Score: 25, Feedback: " ok "}, 20, "m")
	if r.Score != 20 || !r.NeedsReview || r.Feedback != "ok" {
		t.Fatalf("over-total not capped/flagged: %+v", r)
	}
	if r := finish(rawResult{Score: -3}, 20, "m"); r.Score != 0 {
		t.Fatalf("negative not clamped: %+v", r)
	}
	if r := finish(rawResult{Score: 12.345}, 20, "m"); r.Score != 12.35 {
		t.Fatalf("not rounded: %+v", r)
	}
}

func TestAttachmentTypes(t *testing.T) {
	for _, typ := range []string{"application/pdf", "image/png", "image/jpeg", "image/webp", "image/gif"} {
		if _, err := attachmentBlock(&Attachment{MediaType: typ, Data: []byte("x")}); err != nil {
			t.Fatalf("%s rejected: %v", typ, err)
		}
	}
	if _, err := attachmentBlock(&Attachment{MediaType: "text/plain"}); err == nil {
		t.Fatal("text/plain accepted")
	}
}

// TestClaudeRequestShape runs the real SDK against a local stand-in for the
// API and checks the request we send and how the reply is read.
func TestClaudeRequestShape(t *testing.T) {
	var body map[string]any
	var beta string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		beta = r.Header.Get("anthropic-beta")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5",
			"stop_reason":"end_turn","usage":{"input_tokens":10,"output_tokens":20},
			"content":[{"type":"text","text":"{\"score\":7.5,\"feedback\":\"Part (a) correct.\",\"needs_human_review\":false,\"review_reason\":\"\"}"}]}`)
	}))
	defer srv.Close()

	g := NewClaude("test-key", "", "", option.WithBaseURL(srv.URL), option.WithMaxRetries(0))
	res, err := g.Grade(context.Background(), Input{
		CourseCode: "CSE 3103", TestTitle: "CT-1", Question: "Q?", ModelAnswer: "A.", TotalMarks: 10,
		QuestionFile: &Attachment{MediaType: "application/pdf", Data: []byte("%PDF-1.7")},
		AnswerFile:   &Attachment{MediaType: "image/jpeg", Data: []byte{0xff, 0xd8}},
		AnswerText:   "my answer",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Score != 7.5 || res.Feedback != "Part (a) correct." || res.NeedsReview {
		t.Fatalf("parsed result: %+v", res)
	}
	if body["model"] != "claude-opus-5-5" || !strings.Contains(beta, "server-side-fallback-2026-07-01") || body["fallbacks"] != "default" {
		t.Fatalf("model/fallbacks: %v %v %v", body["model"], beta, body["fallbacks"])
	}
	oc := body["output_config"].(map[string]any)
	if oc["effort"] != "high" || oc["format"].(map[string]any)["type"] != "json_schema" {
		t.Fatalf("output_config: %v", oc)
	}
	if _, ok := body["thinking"]; ok {
		t.Fatal("thinking must be left unset on this model")
	}
	content := body["messages"].([]any)[0].(map[string]any)["content"].([]any)
	var kinds []string
	for _, c := range content {
		kinds = append(kinds, c.(map[string]any)["type"].(string))
	}
	got := strings.Join(kinds, ",")
	if !strings.HasPrefix(got, "document,") || !strings.Contains(got, "image") {
		t.Fatalf("content blocks: %s", got)
	}
}
