package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Base URLs of the OpenAI-compatible services with a preset.
const (
	GeminiBaseURL = "https://generativelanguage.googleapis.com/v1beta/openai"
	OpenAIBaseURL = "https://api.openai.com/v1"
)

// OpenAICompat grades through the OpenAI Chat Completions API, which OpenAI
// itself, Google Gemini (free tier, no card needed), Groq, OpenRouter and
// local servers such as Ollama all speak.
type OpenAICompat struct {
	baseURL string
	apiKey  string
	// pdfAsFile sends PDFs as OpenAI "file" parts; other services get them as
	// an inline data URL, which Gemini reads like an image.
	pdfAsFile bool
	http      *http.Client

	mu    sync.Mutex
	model string // empty until chosen from the service's model list
	// auto is true when the model is chosen from the service's list (no
	// AI_MODEL): a chosen model the key cannot use is then swapped for the
	// next candidate instead of failing every marking.
	auto bool
	bad  map[string]bool
	ids  []string // the service's model list, once fetched
}

// NewOpenAICompat builds a grader. model may be empty: the first marking
// then picks a suitable model from the service's model list.
func NewOpenAICompat(baseURL, apiKey, model string) *OpenAICompat {
	baseURL = strings.TrimRight(baseURL, "/")
	return &OpenAICompat{
		baseURL:   baseURL,
		apiKey:    apiKey,
		model:     model,
		auto:      model == "",
		bad:       map[string]bool{},
		pdfAsFile: strings.HasPrefix(baseURL, OpenAIBaseURL),
		http:      &http.Client{Timeout: 5 * time.Minute},
	}
}

func (o *OpenAICompat) Model() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.model == "" {
		return "auto"
	}
	return o.model
}

// ChooseModel resolves the model now (it is otherwise chosen on first use),
// so startup can log it. It returns the model in use.
func (o *OpenAICompat) ChooseModel(ctx context.Context) (string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.model != "" {
		return o.model, nil
	}
	ids := o.ids
	if ids == nil {
		var err error
		if ids, err = o.listModels(ctx); err != nil {
			return "", err
		}
		o.ids = ids
	}
	m := pickModelExcept(ids, o.bad)
	if m == "" {
		return "", errors.New("no suitable model found; set AI_MODEL")
	}
	o.model = m
	return m, nil
}

func (o *OpenAICompat) listModels(ctx context.Context) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.baseURL+"/models", nil)
	if err != nil {
		return nil, err
	}
	o.auth(req)
	resp, err := o.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach the AI service: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, statusError(resp.StatusCode, body)
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("unreadable model list: %w", err)
	}
	ids := make([]string, 0, len(list.Data))
	for _, m := range list.Data {
		ids = append(ids, strings.TrimPrefix(m.ID, "models/"))
	}
	return ids, nil
}

// dropModel forgets an automatically chosen model the key cannot use, so the
// next marking picks another. It reports whether another may be tried.
func (o *OpenAICompat) dropModel(model string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.auto {
		return false
	}
	o.bad[model] = true
	if o.model == model {
		o.model = ""
	}
	return true
}

// modelUnusable reports an error meaning this model, not the request, is the
// problem: it was retired (404) or has no free-tier quota at all.
func modelUnusable(err error) bool {
	var se *serviceError
	if !errors.As(err, &se) {
		return false
	}
	return se.status == http.StatusNotFound || (se.status == http.StatusTooManyRequests && noFreeTier(se.body))
}

// noFreeTier spots Gemini's "limit: 0" quota error: the model is not offered
// on the free tier, so waiting will not help.
func noFreeTier(body string) bool {
	return strings.Contains(body, "limit: 0")
}

// pickModel chooses a fast general model that reads images: the newest
// stable Gemini "flash" or OpenAI "mini" model, else any non-specialised one.
func pickModel(ids []string) string { return pickModelExcept(ids, nil) }

func pickModelExcept(ids []string, exclude map[string]bool) string {
	skip := []string{"omni", "image", "tts", "audio", "live", "embed", "realtime", "transcribe",
		"search", "moderation", "dall-e", "whisper", "vision-preview", "native", "robotics", "computer-use", "deep-research"}
	var usable []string
outer:
	for _, id := range ids {
		if exclude[id] {
			continue
		}
		l := strings.ToLower(id)
		for _, s := range skip {
			if strings.Contains(l, s) {
				continue outer
			}
		}
		usable = append(usable, id)
	}
	// Newest first: version numbers sort higher as strings within a family.
	sort.Sort(sort.Reverse(sort.StringSlice(usable)))
	prefer := []func(string) bool{
		// Google's stable alias for its current Flash model, free-tier friendly.
		func(l string) bool { return l == "gemini-flash-latest" },
		func(l string) bool {
			return strings.HasPrefix(l, "gemini-") && strings.Contains(l, "flash") && !strings.Contains(l, "lite") && !strings.Contains(l, "preview") && !strings.Contains(l, "exp")
		},
		func(l string) bool {
			return strings.HasPrefix(l, "gemini-") && strings.Contains(l, "flash") && !strings.Contains(l, "exp")
		},
		func(l string) bool { return strings.HasPrefix(l, "gpt-") && strings.HasSuffix(l, "-mini") },
		func(l string) bool {
			return strings.HasPrefix(l, "gpt-") && strings.Contains(l, "mini") && !strings.Contains(l, "preview")
		},
	}
	for _, ok := range prefer {
		for _, id := range usable {
			if ok(strings.ToLower(id)) {
				return id
			}
		}
	}
	return ""
}

func (o *OpenAICompat) auth(req *http.Request) {
	if o.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+o.apiKey)
	}
}

// jsonInstruction backs up structured output on services that ignore it.
const jsonInstruction = `

Reply with only a JSON object, no other text, in exactly this shape:
{"score": <number>, "feedback": "<text for the student>", "needs_human_review": <true|false>, "review_reason": "<text, empty if false>"}`

func (o *OpenAICompat) attachmentPart(a *Attachment) (map[string]any, error) {
	data := base64.StdEncoding.EncodeToString(a.Data)
	switch a.MediaType {
	case "application/pdf":
		if o.pdfAsFile {
			return map[string]any{"type": "file", "file": map[string]any{
				"filename": "document.pdf", "file_data": "data:application/pdf;base64," + data,
			}}, nil
		}
		return map[string]any{"type": "image_url", "image_url": map[string]any{"url": "data:application/pdf;base64," + data}}, nil
	case "image/png", "image/jpeg", "image/webp", "image/gif":
		return map[string]any{"type": "image_url", "image_url": map[string]any{"url": "data:" + a.MediaType + ";base64," + data}}, nil
	}
	return nil, fmt.Errorf("unsupported attachment type %q", a.MediaType)
}

func text(s string) map[string]any { return map[string]any{"type": "text", "text": s} }

// Retry policy for one marking. A busy service (Gemini's free tier often
// answers 503 "high demand") is retried with backoff; in auto mode the
// marking then moves on to other suitable models of the same service.
var (
	attemptTimeout = 2 * time.Minute
	triesPerModel  = 2
	maxFallbacks   = 3
	retryBackoff   = []time.Duration{3 * time.Second, 8 * time.Second, 15 * time.Second}
	sleep          = sleepCtx
)

// Grade marks one answer.
func (o *OpenAICompat) Grade(ctx context.Context, in Input) (*Result, error) {
	primary, err := o.ChooseModel(ctx)
	if err != nil {
		return nil, err
	}
	candidates := []string{primary}
	fallbacksAdded := false
	var lastErr error
	wait := 0
	for i := 0; i < len(candidates); i++ {
		model := candidates[i]
		for try := 0; try < triesPerModel; try++ {
			if lastErr != nil {
				if err := sleep(ctx, retryBackoff[min(wait, len(retryBackoff)-1)]); err != nil {
					return nil, lastErr
				}
				wait++
			}
			actx, cancel := context.WithTimeout(ctx, attemptTimeout)
			r, err := o.grade(actx, in, model)
			cancel()
			if err == nil {
				o.keepModel(model)
				return r, nil
			}
			if ctx.Err() != nil {
				return nil, err
			}
			lastErr = err
			if modelUnusable(err) {
				o.dropModel(model)
				break // no point retrying this model
			}
			if errors.Is(err, context.DeadlineExceeded) {
				break // too slow right now: move on to another model
			}
			if !transient(err) {
				return nil, err
			}
		}
		// This model is busy or unusable: in auto mode try others.
		if !fallbacksAdded && o.auto {
			fallbacksAdded = true
			candidates = append(candidates, o.fallbackModels(ctx, candidates)...)
		}
	}
	return nil, lastErr
}

// keepModel makes a fallback that worked the model in use, when the one
// chosen before it was found unusable.
func (o *OpenAICompat) keepModel(model string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.auto && o.model == "" {
		o.model = model
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// transient reports a failure that may pass on a retry: the service is busy
// or down for a moment, the connection failed, or one attempt took too long.
// A spent quota or a rejected key is not transient.
func transient(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne *netError
	if errors.As(err, &ne) {
		return true
	}
	var se *serviceError
	if !errors.As(err, &se) {
		return errors.Is(err, errUnreadable)
	}
	switch se.status {
	case 500, 502, 503, 504, 529:
		return true
	case 429:
		return !noFreeTier(se.body) && !strings.Contains(se.body, "insufficient_quota") &&
			!strings.Contains(se.body, "credit")
	}
	return false
}

// fallbackModels lists other models of the same service worth trying when
// the chosen one is busy: Google's "lite" alias first (it has its own
// capacity), then the next best by the usual preference.
func (o *OpenAICompat) fallbackModels(ctx context.Context, have []string) []string {
	ids, err := o.modelIDs(ctx)
	if err != nil {
		return nil
	}
	o.mu.Lock()
	exclude := map[string]bool{}
	for k := range o.bad {
		exclude[k] = true
	}
	o.mu.Unlock()
	for _, m := range have {
		exclude[m] = true
	}
	var out []string
	for _, id := range ids {
		if id == "gemini-flash-lite-latest" && !exclude[id] {
			out = append(out, id)
			exclude[id] = true
		}
	}
	for len(out) < maxFallbacks {
		m := pickModelExcept(ids, exclude)
		if m == "" {
			break
		}
		out = append(out, m)
		exclude[m] = true
	}
	return out
}

// modelIDs returns the service's model list, fetched once.
func (o *OpenAICompat) modelIDs(ctx context.Context) ([]string, error) {
	o.mu.Lock()
	ids := o.ids
	o.mu.Unlock()
	if ids != nil {
		return ids, nil
	}
	ids, err := o.listModels(ctx)
	if err != nil {
		return nil, err
	}
	o.mu.Lock()
	o.ids = ids
	o.mu.Unlock()
	return ids, nil
}

func (o *OpenAICompat) grade(ctx context.Context, in Input, model string) (*Result, error) {
	var parts []map[string]any
	if in.QuestionFile != nil {
		p, err := o.attachmentPart(in.QuestionFile)
		if err != nil {
			return nil, err
		}
		parts = append(parts, p, text("The attachment above is the question paper."))
	}
	parts = append(parts, text(contextText(in)))
	if in.AnswerFile != nil {
		p, err := o.attachmentPart(in.AnswerFile)
		if err != nil {
			return nil, err
		}
		parts = append(parts, p, text("The attachment above is the student's answer script."))
	}
	if s := strings.TrimSpace(in.AnswerText); s != "" {
		parts = append(parts, text("<student_answer>\n"+s+"\n</student_answer>"))
	}
	if in.AnswerFile == nil && strings.TrimSpace(in.AnswerText) == "" {
		parts = append(parts, text("The student submitted nothing."))
	}
	parts = append(parts, text("Mark the student's answer."))

	body := map[string]any{
		"model": model,
		"messages": []map[string]any{
			{"role": "system", "content": systemPrompt + jsonInstruction},
			{"role": "user", "content": parts},
		},
		"response_format": map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name": "class_test_mark", "strict": true, "schema": resultSchema,
			},
		},
	}
	content, err := o.complete(ctx, body)
	var se *serviceError
	if errors.As(err, &se) && se.status == http.StatusBadRequest && mentionsFormat(se.body) {
		// Older or local models without structured output: ask for plain JSON.
		delete(body, "response_format")
		content, err = o.complete(ctx, body)
	}
	if err != nil {
		return nil, err
	}
	out, err := parseResult(content)
	if err != nil {
		return nil, err
	}
	return finish(out, in.TotalMarks, model), nil
}

func mentionsFormat(body string) bool {
	l := strings.ToLower(body)
	return strings.Contains(l, "response_format") || strings.Contains(l, "schema") || strings.Contains(l, "structured")
}

func (o *OpenAICompat) complete(ctx context.Context, body map[string]any) (string, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.baseURL+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	o.auth(req)
	resp, err := o.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", &netError{err}
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		return "", statusError(resp.StatusCode, respBody)
	}
	var cc struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content json.RawMessage `json:"content"`
				Refusal string          `json:"refusal"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBody, &cc); err != nil || len(cc.Choices) == 0 {
		return "", errUnreadable
	}
	ch := cc.Choices[0]
	if ch.Message.Refusal != "" {
		return "", ErrRefused
	}
	if ch.FinishReason == "length" {
		return "", errors.New("the AI response was cut off; try again")
	}
	return messageText(ch.Message.Content), nil
}

// messageText reads content given as a string or as a list of text parts.
func messageText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Text string `json:"text"`
	}
	_ = json.Unmarshal(raw, &parts)
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
	}
	return b.String()
}

// errUnreadable: the service answered 200 with something that is not a
// chat completion, which a busy service sometimes does; worth a retry.
var errUnreadable = errors.New("the AI returned an unreadable response")

// netError is a failed connection to the AI service.
type netError struct{ err error }

func (e *netError) Error() string { return "could not reach the AI service: " + e.err.Error() }
func (e *netError) Unwrap() error { return e.err }

type serviceError struct {
	status int
	body   string
	msg    string
}

func (e *serviceError) Error() string { return e.msg }

func statusError(status int, body []byte) error {
	detail := string(body)
	type envelope struct {
		Error struct {
			Message string `json:"message"`
			// OpenAI sends a string code, Gemini a number.
			Code json.RawMessage `json:"code"`
			Type string          `json:"type"`
		} `json:"error"`
	}
	var env envelope
	if json.Unmarshal(body, &env) != nil {
		// Gemini wraps its error object in a one-element array.
		var list []envelope
		if json.Unmarshal(body, &list) == nil && len(list) > 0 {
			env = list[0]
		}
	}
	if env.Error.Message != "" {
		detail = env.Error.Message
	}
	code := strings.ToLower(string(env.Error.Code))
	if len(detail) > 200 {
		detail = detail[:200]
	}
	e := &serviceError{status: status, body: string(body)}
	switch status {
	case 401, 403:
		e.msg = "the AI service rejected the API key"
	case 404:
		e.msg = "the AI model was not found; check AI_MODEL"
	case 413:
		e.msg = "the files are too large for the AI to read"
	case 500, 502, 503, 504, 529:
		e.msg = fmt.Sprintf("the AI service is busy or briefly unavailable (error %d: %s); try again in a few minutes",
			status, strings.TrimSpace(detail))
	case 429:
		if noFreeTier(string(body)) {
			e.msg = "this AI model is not available on the key's free tier; set AI_MODEL (e.g. gemini-flash-latest) or enable billing"
		} else if env.Error.Type == "insufficient_quota" || strings.Contains(code, "credit") || strings.Contains(code, "quota") {
			e.msg = "the AI account has no credit left; add credit to it, or switch to a free GEMINI_API_KEY"
		} else {
			e.msg = "the AI service's rate or free-tier limit was reached; try again later"
		}
	default:
		e.msg = fmt.Sprintf("AI service error %d: %s", status, strings.TrimSpace(detail))
	}
	return e
}

// parseResult reads the JSON mark, tolerating code fences or text around it
// and a score sent as a string.
func parseResult(content string) (rawResult, error) {
	s := strings.TrimSpace(content)
	if i, j := strings.Index(s, "{"), strings.LastIndex(s, "}"); i >= 0 && j > i {
		s = s[i : j+1]
	}
	var loose struct {
		Score        json.RawMessage `json:"score"`
		Feedback     string          `json:"feedback"`
		NeedsReview  bool            `json:"needs_human_review"`
		ReviewReason string          `json:"review_reason"`
	}
	if err := json.Unmarshal([]byte(s), &loose); err != nil {
		return rawResult{}, fmt.Errorf("the AI returned an unreadable result: %w", err)
	}
	score, err := strconv.ParseFloat(strings.Trim(string(loose.Score), `" `), 64)
	if err != nil {
		return rawResult{}, errors.New("the AI returned a mark that is not a number")
	}
	return rawResult{Score: score, Feedback: loose.Feedback, NeedsReview: loose.NeedsReview, ReviewReason: loose.ReviewReason}, nil
}

// Explain returns the reason an AI service gave for a failed marking, in
// words fit for the teacher (busy, rate limited, no credit, bad key), or ""
// when the error came from elsewhere.
func Explain(err error) string {
	var se *serviceError
	if errors.As(err, &se) {
		if len(se.msg) > 300 {
			return se.msg[:300]
		}
		return se.msg
	}
	var ne *netError
	if errors.As(err, &ne) {
		return "could not reach the AI service"
	}
	return ""
}
