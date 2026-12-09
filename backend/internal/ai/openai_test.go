package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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
	errBody      string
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
		if f.errBody != "" {
			_, _ = io.WriteString(w, f.errBody)
		} else {
			_, _ = io.WriteString(w, `{"error":{"message":"slow down"}}`)
		}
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
	f.status, f.errBody = 429, `{"error":{"code":"credit_balance_exhausted","type":"insufficient_quota","message":"You have no credits remaining."}}`
	if _, err := g.Grade(context.Background(), Input{TotalMarks: 10, AnswerText: "x"}); err == nil || !strings.Contains(err.Error(), "no credit left") {
		t.Fatalf("no credit: %v", err)
	}
	f.status, f.errBody = 401, ""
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

func TestPickModelPrefersFlashLatestAndSkipsOmni(t *testing.T) {
	ids := []string{"gemini-omni-1.2-flash", "gemini-3.8-flash", "gemini-flash-latest", "gemini-2.5-flash"}
	if got := pickModel(ids); got != "gemini-flash-latest" {
		t.Fatalf("pick: %s", got)
	}
	if got := pickModelExcept(ids, map[string]bool{"gemini-flash-latest": true}); got != "gemini-3.8-flash" {
		t.Fatalf("pick without flash-latest: %s", got)
	}
}

func TestStatusErrorGeminiArray(t *testing.T) {
	body := `[{"error":{"code":429,"message":"Quota exceeded for metric: x, limit: 0, model: m","status":"RESOURCE_EXHAUSTED"}}]`
	err := statusError(429, []byte(body))
	if !strings.Contains(err.Error(), "free tier") || !modelUnusable(err) {
		t.Fatalf("limit 0: %v", err)
	}
	err = statusError(500, []byte(`[{"error":{"code":500,"message":"boom"}}]`))
	if !strings.Contains(err.Error(), "boom") {
		t.Fatalf("array message: %v", err)
	}
}

// An automatically chosen model the key cannot use is swapped for the next.
func TestGradeFallsBackFromUnusableModel(t *testing.T) {
	var models []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			_, _ = io.WriteString(w, `{"data":[{"id":"models/gemini-flash-latest"},{"id":"models/gemini-3-flash"}]}`)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		m := body["model"].(string)
		models = append(models, m)
		if m == "gemini-flash-latest" {
			w.WriteHeader(429)
			_, _ = io.WriteString(w, `[{"error":{"code":429,"message":"limit: 0, model: gemini-flash-latest"}}]`)
			return
		}
		_, _ = io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"content":"{\"score\":4,\"feedback\":\"ok\",\"needs_human_review\":false,\"review_reason\":\"\"}"}}]}`)
	}))
	defer srv.Close()
	g := NewOpenAICompat(srv.URL, "k", "")
	r, err := g.Grade(context.Background(), Input{TotalMarks: 5, AnswerText: "x"})
	if err != nil || r.Score != 4 || r.Model != "gemini-3-flash" {
		t.Fatalf("%+v %v (tried %v)", r, err, models)
	}
	if g.Model() != "gemini-3-flash" {
		t.Fatalf("model kept: %s", g.Model())
	}

	// A model set by AI_MODEL is never swapped.
	fixed := NewOpenAICompat(srv.URL, "k", "gemini-flash-latest")
	if _, err := fixed.Grade(context.Background(), Input{TotalMarks: 5, AnswerText: "x"}); err == nil {
		t.Fatal("fixed model should fail, not fall back")
	}
}

func init() {
	// Retries in tests do not wait.
	sleep = func(context.Context, time.Duration) error { return nil }
}

// A busy model (503 "high demand") is retried, then the marking moves on to
// another model of the same service, preferring the lite alias.
func TestGradeRetriesBusyModelThenFallsBack(t *testing.T) {
	var models []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			_, _ = io.WriteString(w, `{"data":[{"id":"models/gemini-flash-latest"},{"id":"models/gemini-flash-lite-latest"},{"id":"models/gemini-3-flash"}]}`)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		m := body["model"].(string)
		models = append(models, m)
		if m == "gemini-flash-latest" {
			w.WriteHeader(503)
			_, _ = io.WriteString(w, `[{"error":{"code":503,"message":"This model is currently experiencing high demand.","status":"UNAVAILABLE"}}]`)
			return
		}
		_, _ = io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"content":"{\"score\":3,\"feedback\":\"ok\",\"needs_human_review\":false,\"review_reason\":\"\"}"}}]}`)
	}))
	defer srv.Close()
	g := NewOpenAICompat(srv.URL, "k", "")
	r, err := g.Grade(context.Background(), Input{TotalMarks: 5, AnswerText: "x"})
	if err != nil || r.Score != 3 || r.Model != "gemini-flash-lite-latest" {
		t.Fatalf("%+v %v (tried %v)", r, err, models)
	}
	if want := []string{"gemini-flash-latest", "gemini-flash-latest", "gemini-flash-lite-latest"}; strings.Join(models, ",") != strings.Join(want, ",") {
		t.Fatalf("tried %v, want %v", models, want)
	}
	// The busy model stays the first choice: busy is not broken.
	if g.Model() != "gemini-flash-latest" {
		t.Fatalf("model: %s", g.Model())
	}

	// With a fixed model that stays busy, the error says so plainly.
	models = nil
	fixed := NewOpenAICompat(srv.URL, "k", "gemini-flash-latest")
	_, err = fixed.Grade(context.Background(), Input{TotalMarks: 5, AnswerText: "x"})
	if err == nil || !strings.Contains(err.Error(), "busy") || len(models) != triesPerModel {
		t.Fatalf("fixed busy: %v (tried %v)", err, models)
	}
}
