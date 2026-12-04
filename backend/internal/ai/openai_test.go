package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPickModel(t *testing.T) {
	gem := []string{"gemini-embedding-001", "gemini-2.5-flash", "gemini-3-flash", "gemini-3-flash-lite",
		"gemini-3-flash-image", "gemini-3-pro-preview", "gemini-4-live", "gemini-3.8-flash-preview"}
	if got := pickModel(gem); got != "gemini-3-flash" {
		t.Fatalf("gemini pick: %s", got)
	}
	oai := []string{"gpt-4o-mini", "gpt-5-mini", "gpt-5", "gpt-4o-mini-tts", "gpt-5-mini-realtime", "whisper-1"}
	if got := pickModel(oai); got != "gpt-5-mini" {
		t.Fatalf("openai pick: %s", got)
	}
	if got := pickModel([]string{"llama3"}); got != "" {
		t.Fatalf("unknown family should need AI_MODEL: %s", got)
	}
}

func TestParseResultTolerant(t *testing.T) {
	r, err := parseResult("```json\n{\"score\": \"6.5\", \"feedback\": \"ok\", \"needs_human_review\": false, \"review_reason\": \"\"}\n```")
	if err != nil || r.Score != 6.5 || r.Feedback != "ok" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := parseResult("I think 7/10"); err == nil {
		t.Fatal("non-JSON accepted")
	}
}

// fakeService mimics an OpenAI-compatible API (Gemini's, in this test).
type fakeService struct {
	rejectSchema bool
	status       int
	requests     []map[string]any
	auth         string
}

func (f *fakeService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.auth = r.Header.Get("Authorization")
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/models" {
		_, _ = io.WriteString(w, `{"data":[{"id":"models/gemini-3-flash"},{"id":"models/gemini-embedding-001"}]}`)
		return
	}
	var body map[string]any
	raw, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(raw, &body)
	f.requests = append(f.requests, body)
	if f.status != 0 {
		w.WriteHeader(f.status)
		_, _ = io.WriteString(w, `{"error":{"message":"quota exceeded"}}`)
		return
	}
	if _, ok := body["response_format"]; ok && f.rejectSchema {
		w.WriteHeader(400)
		_, _ = io.WriteString(w, `{"error":{"message":"response_format json_schema is not supported"}}`)
		return
	}
	out, _ := json.Marshal(`Here you go: {"score": 12, "feedback": "Good.", "needs_human_review": false, "review_reason": ""}`)
	_, _ = io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":`+string(out)+`}}]}`)
}

func TestOpenAICompatGrade(t *testing.T) {
	f := &fakeService{rejectSchema: true}
	srv := httptest.NewServer(f)
	defer srv.Close()

	g := NewOpenAICompat(srv.URL+"/", "free-key", "")
	res, err := g.Grade(context.Background(), Input{
		TestTitle: "CT-1", Question: "Q?", TotalMarks: 10,
		QuestionFile: &Attachment{MediaType: "application/pdf", Data: []byte("%PDF")},
		AnswerFile:   &Attachment{MediaType: "image/png", Data: []byte{0x89}},
		AnswerText:   "answer",
	})
	if err != nil {
		t.Fatal(err)
	}
	// 12 out of 10 is capped and flagged for the teacher.
	if res.Score != 10 || !res.NeedsReview || res.Model != "gemini-3-flash" || g.Model() != "gemini-3-flash" {
		t.Fatalf("result: %+v", res)
	}
	if f.auth != "Bearer free-key" {
		t.Fatalf("auth header: %q", f.auth)
	}
	if len(f.requests) != 2 {
		t.Fatalf("expected a retry without structured output, got %d requests", len(f.requests))
	}
	if _, ok := f.requests[1]["response_format"]; ok {
		t.Fatal("retry still asked for structured output")
	}
	first := f.requests[0]
	if first["model"] != "gemini-3-flash" {
		t.Fatalf("model: %v", first["model"])
	}
	parts := first["messages"].([]any)[1].(map[string]any)["content"].([]any)
	urls := []string{}
	for _, p := range parts {
		if iu, ok := p.(map[string]any)["image_url"]; ok {
			urls = append(urls, iu.(map[string]any)["url"].(string))
		}
	}
	if len(urls) != 2 || !strings.HasPrefix(urls[0], "data:application/pdf;base64,") || !strings.HasPrefix(urls[1], "data:image/png;base64,") {
		t.Fatalf("attachments: %v", urls)
	}

	f.status = 429
	if _, err := g.Grade(context.Background(), Input{TotalMarks: 10, AnswerText: "x"}); err == nil || !strings.Contains(err.Error(), "free-tier limit") {
		t.Fatalf("429: %v", err)
	}
	f.status = 401
	if _, err := g.Grade(context.Background(), Input{TotalMarks: 10, AnswerText: "x"}); err == nil || !strings.Contains(err.Error(), "rejected the API key") {
		t.Fatalf("401: %v", err)
	}
}

func TestOpenAIPDFAsFile(t *testing.T) {
	g := NewOpenAICompat(OpenAIBaseURL, "k", "gpt-5-mini")
	p, err := g.attachmentPart(&Attachment{MediaType: "application/pdf", Data: []byte("%PDF")})
	if err != nil || p["type"] != "file" {
		t.Fatalf("%v %v", p, err)
	}
}
