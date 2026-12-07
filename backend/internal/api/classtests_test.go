package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/istiyak/exam-evaluation/internal/ai"
	"github.com/istiyak/exam-evaluation/internal/auth"
)

// fakeGrader stands in for Claude: it records what it was sent and returns a
// fixed mark, so the tests never call the network.
type fakeGrader struct {
	mu    sync.Mutex
	seen  []ai.Input
	score float64
	fail  bool
}

func (f *fakeGrader) Model() string { return "fake-model" }
func (f *fakeGrader) Grade(_ context.Context, in ai.Input) (*ai.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen = append(f.seen, in)
	if f.fail {
		return nil, errors.New("boom")
	}
	return &ai.Result{Score: f.score, Feedback: "Good method in part (a).", NeedsReview: true,
		ReviewReason: "handwriting unclear", Model: "fake-model"}, nil
}

// pngBytes is a minimal PNG header, enough for content sniffing.
var pngBytes = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 64)...)

func (h *harness) multipart(method, path, token string, fields map[string]string, file []byte, name string) (int, map[string]any) {
	h.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	if file != nil {
		fw, _ := mw.CreateFormFile("file", name)
		_, _ = fw.Write(file)
	}
	mw.Close()
	req, _ := http.NewRequest(method, h.srv.URL+path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	raw, _ := io.ReadAll(res.Body)
	_ = decodeJSON(raw, &out)
	return res.StatusCode, out
}

func TestClassTestWorkflow(t *testing.T) {
	h := newHarness(t)
	grader := &fakeGrader{score: 14}
	h.api.AI = grader
	ctx := context.Background()

	_, adminTok := h.user(auth.RoleAdmin)
	teacher, teacherTok := h.user(auth.RoleEvaluator)
	_, otherEvalTok := h.user(auth.RoleEvaluator)
	stuUser, stuTok := h.user(auth.RoleStudent)
	studentID, courseID := h.fixtures(adminTok)
	if st, _ := h.do("POST", "/api/students/"+studentID+"/link-user", adminTok, map[string]any{"user_id": stuUser}); st != 200 {
		t.Fatalf("link: %d", st)
	}

	// Only the appointed course teacher (or an admin) may set tests.
	fields := map[string]string{"course_id": courseID, "title": "CT-1", "total_marks": "20",
		"question_text": "Explain LR(1) parsing.", "model_answer": "SECRET SCHEME"}
	if st, _ := h.multipart("POST", "/api/class-tests", teacherTok, fields, nil, ""); st != 403 {
		t.Fatalf("unappointed teacher created a test: %d", st)
	}
	if st, _ := h.do("PATCH", "/api/courses/"+courseID, adminTok, map[string]any{"instructor_id": stuUser}); st != 422 {
		t.Fatalf("student appointed as teacher: %d", st)
	}
	if st, b := h.do("PATCH", "/api/courses/"+courseID, adminTok, map[string]any{"instructor_id": teacher}); st != 200 {
		t.Fatalf("appoint teacher: %d %v", st, b)
	}
	if st, _ := h.multipart("POST", "/api/class-tests", otherEvalTok, fields, nil, ""); st != 403 {
		t.Fatalf("another evaluator created a test: %d", st)
	}
	if st, _ := h.multipart("POST", "/api/class-tests", teacherTok, map[string]string{
		"course_id": courseID, "title": "Empty", "total_marks": "10"}, nil, ""); st != 422 {
		t.Fatalf("test without a question accepted: %d", st)
	}
	if st, _ := h.multipart("POST", "/api/class-tests", teacherTok, fields, []byte("plain text"), "q.txt"); st != 422 {
		t.Fatalf("non-PDF question paper accepted: %d", st)
	}
	st, body := h.multipart("POST", "/api/class-tests", teacherTok, fields, []byte(testPDF), "q.pdf")
	if st != 201 {
		t.Fatalf("create test: %d %v", st, body)
	}
	testID := body["id"].(string)
	if body["status"] != "DRAFT" || body["has_question_file"] != true {
		t.Fatalf("new test: %v", body)
	}

	// Drafts are invisible to students.
	if _, b := h.do("GET", "/api/class-tests", stuTok, nil); len(b["tests"].([]any)) != 0 {
		t.Fatalf("student saw a draft: %v", b)
	}
	if st, _ := h.do("GET", "/api/class-tests/"+testID, stuTok, nil); st != 404 {
		t.Fatalf("student opened a draft: %d", st)
	}
	if st, _ := h.do("PATCH", "/api/class-tests/"+testID, teacherTok, map[string]any{"status": "OPEN"}); st != 200 {
		t.Fatalf("open: %d", st)
	}

	// The student sees the test but never the model answer.
	st, body = h.do("GET", "/api/class-tests/"+testID, stuTok, nil)
	if st != 200 || body["can_submit"] != true {
		t.Fatalf("student view: %d %v", st, body)
	}
	if tb := body["test"].(map[string]any); tb["model_answer"] != nil {
		t.Fatalf("model answer leaked to student: %v", tb)
	}

	// The question paper is reachable through a scoped token.
	st, body = h.do("POST", "/api/class-tests/"+testID+"/question-token", stuTok, nil)
	if st != 200 {
		t.Fatalf("question token: %d %v", st, body)
	}
	res, err := http.Get(h.srv.URL + body["url"].(string))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !bytes.HasPrefix(got, []byte("%PDF-")) {
		t.Fatalf("question fetch: %d", res.StatusCode)
	}

	// The student answers; the AI marks it in the background.
	if st, _ := h.multipart("POST", "/api/class-tests/"+testID+"/submissions", stuTok, nil, nil, ""); st != 422 {
		t.Fatalf("empty answer accepted: %d", st)
	}
	st, body = h.multipart("POST", "/api/class-tests/"+testID+"/submissions", stuTok,
		map[string]string{"answer_text": "An LR(1) parser uses one lookahead token."}, pngBytes, "page1.png")
	if st != 201 {
		t.Fatalf("submit: %d %v", st, body)
	}
	subID := body["id"].(string)
	if body["ai_score"] != nil {
		t.Fatalf("student saw an AI mark before publication: %v", body)
	}
	h.api.WaitForAI()

	grader.mu.Lock()
	if len(grader.seen) != 1 {
		t.Fatalf("grader calls: %d", len(grader.seen))
	}
	in := grader.seen[0]
	grader.mu.Unlock()
	if in.ModelAnswer != "SECRET SCHEME" || in.QuestionFile == nil || in.QuestionFile.MediaType != "application/pdf" ||
		in.AnswerFile == nil || in.AnswerFile.MediaType != "image/png" || in.TotalMarks != 20 {
		t.Fatalf("grader input incomplete: %+v", in)
	}

	// The teacher sees the AI mark and the review flag.
	st, body = h.do("GET", "/api/class-tests/"+testID, teacherTok, nil)
	if st != 200 {
		t.Fatalf("teacher view: %d %v", st, body)
	}
	sub := body["submissions"].([]any)[0].(map[string]any)
	if sub["ai_status"] != "DONE" || sub["ai_score"].(float64) != 14 || sub["ai_flagged"] != true ||
		sub["final_source"] != "AI" || sub["student_name"] == "" {
		t.Fatalf("teacher submission view: %v", sub)
	}
	if st, _ := h.do("GET", "/api/class-tests/"+testID, otherEvalTok, nil); st != 403 {
		t.Fatalf("other evaluator read submissions: %d", st)
	}

	// Still unpublished: the student sees nothing.
	_, body = h.do("GET", "/api/class-tests/"+testID, stuTok, nil)
	my := body["test"].(map[string]any)["my_submission"].(map[string]any)
	if my["final_score"] != nil || my["ai_feedback"] != nil {
		t.Fatalf("marks leaked before publication: %v", my)
	}

	// An AI mark the AI flagged for a check cannot be published unreviewed:
	// that is how an answer that talks the AI into a mark would reach students.
	if st, b := h.do("PATCH", "/api/class-tests/"+testID, teacherTok, map[string]any{"results_published": true}); st != 409 {
		t.Fatalf("published a flagged AI mark nobody checked: %d %v", st, b)
	}

	// The teacher overrides the AI; out-of-range marks are refused.
	if st, _ := h.do("POST", "/api/class-submissions/"+subID+"/grade", teacherTok, map[string]any{"score": 21}); st != 422 {
		t.Fatalf("score above total: %d", st)
	}
	st, body = h.do("POST", "/api/class-submissions/"+subID+"/grade", teacherTok,
		map[string]any{"score": 16.5, "feedback": "Well argued."})
	if st != 200 || body["final_score"].(float64) != 16.5 || body["final_source"] != "TEACHER" {
		t.Fatalf("teacher grade: %d %v", st, body)
	}
	// Total marks cannot drop below an existing mark.
	if st, _ := h.do("PATCH", "/api/class-tests/"+testID, teacherTok, map[string]any{"total_marks": 10}); st != 422 {
		t.Fatalf("total lowered below a mark: %d", st)
	}

	// Publishing stops students replacing their answer, even while the test is open.
	if st, _ := h.do("PATCH", "/api/class-tests/"+testID, teacherTok, map[string]any{"results_published": true}); st != 200 {
		t.Fatalf("publish while open: %d", st)
	}
	if st, _ := h.multipart("POST", "/api/class-tests/"+testID+"/submissions", stuTok,
		map[string]string{"answer_text": "changed my mind"}, nil, ""); st != 409 {
		t.Fatalf("answer replaced after publication: %d", st)
	}

	// Publish: the student sees the teacher's mark and feedback, not the AI's.
	if st, _ := h.do("PATCH", "/api/class-tests/"+testID, teacherTok, map[string]any{"results_published": true, "status": "CLOSED"}); st != 200 {
		t.Fatalf("publish: %d", st)
	}
	_, body = h.do("GET", "/api/class-tests", stuTok, nil)
	my = body["tests"].([]any)[0].(map[string]any)["my_submission"].(map[string]any)
	if my["final_score"].(float64) != 16.5 || my["teacher_feedback"] != "Well argued." || my["ai_score"] != nil || my["ai_feedback"] != nil {
		t.Fatalf("published view: %v", my)
	}

	// Closed: no more answers from the student, but the teacher can still enter a paper script.
	if st, _ := h.multipart("POST", "/api/class-tests/"+testID+"/submissions", stuTok,
		map[string]string{"answer_text": "late"}, nil, ""); st != 409 {
		t.Fatalf("answer after close: %d", st)
	}
	st, body = h.multipart("POST", "/api/class-tests/"+testID+"/submissions", teacherTok,
		map[string]string{"student_id": studentID}, []byte(testPDF), "paper.pdf")
	if st != 201 {
		t.Fatalf("teacher upload on behalf: %d %v", st, body)
	}
	h.api.WaitForAI()
	// A resubmission wipes the earlier marks, which no longer apply.
	sub2, err := h.api.DB.SubmissionByID(ctx, subID)
	if err != nil {
		t.Fatal(err)
	}
	if sub2.TeacherScore != nil || sub2.AIStatus != "DONE" {
		t.Fatalf("resubmission kept stale marks: teacher=%v ai=%s", sub2.TeacherScore, sub2.AIStatus)
	}
	// The results are published, but this new AI mark was flagged and nobody
	// has checked it: the student does not see it.
	_, body = h.do("GET", "/api/class-tests/"+testID, stuTok, nil)
	my = body["test"].(map[string]any)["my_submission"].(map[string]any)
	if my["final_score"] != nil || my["ai_score"] != nil || my["ai_feedback"] != nil {
		t.Fatalf("unchecked flagged AI mark shown after publication: %v", my)
	}

	// Another student's answer file is off limits.
	_, otherStuTok := h.user(auth.RoleStudent)
	if st, _ := h.do("POST", "/api/class-submissions/"+subID+"/file-token", otherStuTok, nil); st != 403 {
		t.Fatalf("foreign answer token: %d", st)
	}

	// A failing AI call is recorded, not lost.
	grader.mu.Lock()
	grader.fail = true
	grader.mu.Unlock()
	if st, _ := h.do("POST", "/api/class-submissions/"+subID+"/ai-evaluate", teacherTok, nil); st != 202 {
		t.Fatalf("ai rerun: %d", st)
	}
	h.api.WaitForAI()
	sub2, _ = h.api.DB.SubmissionByID(ctx, subID)
	if sub2.AIStatus != "FAILED" || sub2.AIError == nil {
		t.Fatalf("failure not recorded: %s %v", sub2.AIStatus, sub2.AIError)
	}

	// Without AI configured the teacher still marks by hand.
	h.api.AI = nil
	if st, _ := h.do("POST", "/api/class-tests/"+testID+"/ai-evaluate", teacherTok, nil); st != 503 {
		t.Fatalf("ai without configuration: %d", st)
	}
	if st, _ := h.do("POST", "/api/class-submissions/"+subID+"/grade", teacherTok, map[string]any{"score": 12}); st != 200 {
		t.Fatalf("manual mark: %d", st)
	}

	// Deleting the test takes its submissions with it.
	if st, _ := h.do("DELETE", "/api/class-tests/"+testID, teacherTok, nil); st != 200 {
		t.Fatalf("delete test: %d", st)
	}
	var n int
	_ = h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM class_test_submissions WHERE test_id = ?`, testID).Scan(&n)
	if n != 0 {
		t.Fatalf("submissions survived the test: %d", n)
	}
}

// Students of another session never see the course's tests.
func TestClassTestSessionScope(t *testing.T) {
	h := newHarness(t)
	h.api.AI = nil
	_, adminTok := h.user(auth.RoleAdmin)
	_, courseID := h.fixtures(adminTok)
	_, body := h.multipart("POST", "/api/class-tests", adminTok, map[string]string{
		"course_id": courseID, "title": "CT", "total_marks": "10", "question_text": "Q"}, nil, "")
	testID := body["id"].(string)
	h.do("PATCH", "/api/class-tests/"+testID, adminTok, map[string]any{"status": "OPEN"})

	_, ses2 := h.do("POST", "/api/sessions", adminTok, map[string]any{"name": "Other " + h.sfx})
	_, other := h.do("POST", "/api/students", adminTok, map[string]any{
		"student_no": "OTH" + h.sfx, "registration_no": "OR" + h.sfx, "full_name": "Other", "session_id": ses2["id"]})
	u, tok := h.user(auth.RoleStudent)
	h.do("POST", "/api/students/"+other["id"].(string)+"/link-user", adminTok, map[string]any{"user_id": u})

	if st, _ := h.do("GET", "/api/class-tests/"+testID, tok, nil); st != 404 {
		t.Fatalf("student of another session opened the test: %d", st)
	}
	if st, _ := h.multipart("POST", "/api/class-tests/"+testID+"/submissions", tok,
		map[string]string{"answer_text": "x"}, nil, ""); st != 404 {
		t.Fatalf("student of another session answered: %d", st)
	}
	if st, _ := h.multipart("POST", "/api/class-tests/"+testID+"/submissions", adminTok,
		map[string]string{"student_id": other["id"].(string), "answer_text": "x"}, nil, ""); st != 422 {
		t.Fatalf("upload on behalf of a student outside the session: %d", st)
	}
}

func decodeJSON(raw []byte, v any) error {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}
	return json.Unmarshal(raw, v)
}
