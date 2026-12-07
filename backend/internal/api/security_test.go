package api

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/istiyak/exam-evaluation/internal/auth"
)

// Security regression tests: authentication, throttling, injection and
// data-access rules of the API.

// A password reset or change must end every existing session: a stolen
// refresh token must stop working once the password is changed.
func TestPasswordChangeRevokesSessions(t *testing.T) {
	h := newHarness(t)
	_, adminTok := h.user(auth.RoleAdmin)
	email := "victim-" + h.sfx + "@uni.test"
	hash, _ := auth.HashPassword("correct-horse-battery")
	u, err := h.api.DB.CreateUser(context.Background(), email, hash, "Victim", "EVALUATOR")
	if err != nil {
		t.Fatal(err)
	}

	// Admin resets the password: the old refresh token must die.
	_, b := h.login(email, "correct-horse-battery")
	stolen := b["refresh_token"].(string)
	if st, _ := h.do("PATCH", "/api/users/"+u.ID, adminTok, map[string]any{"password": "brand-new-password-1"}); st != 200 {
		t.Fatalf("reset: %d", st)
	}
	if st, _ := h.do("POST", "/api/auth/refresh", "", map[string]any{"refresh_token": stolen}); st != 401 {
		t.Fatalf("refresh token survived an admin password reset: %d", st)
	}

	// The user changes their own password: other sessions must die too.
	_, b = h.login(email, "brand-new-password-1")
	stolen = b["refresh_token"].(string)
	access := b["access_token"].(string)
	if st, _ := h.do("POST", "/api/auth/password", access, map[string]any{
		"current_password": "brand-new-password-1", "new_password": "another-password-22"}); st != 200 {
		t.Fatalf("change: %d", st)
	}
	if st, _ := h.do("POST", "/api/auth/refresh", "", map[string]any{"refresh_token": stolen}); st != 401 {
		t.Fatalf("refresh token survived a password change: %d", st)
	}
}

// Guessing the current password through the change-password endpoint must be
// throttled like login.
func TestChangePasswordThrottled(t *testing.T) {
	h := newHarness(t)
	h.api.Limiter = NewLimiter(5, time.Minute)
	_, tok := h.user(auth.RoleEvaluator)
	limited := false
	for i := 0; i < 10; i++ {
		st, _ := h.do("POST", "/api/auth/password", tok, map[string]any{
			"current_password": fmt.Sprintf("guess-%d-xxxxx", i), "new_password": "whatever-password-1"})
		if st == 429 {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("current-password guessing is not rate limited")
	}
}

// Spraying one password across many accounts from one address must be
// throttled, not only repeated guesses at one account.
func TestLoginSprayThrottledPerIP(t *testing.T) {
	h := newHarness(t)
	// Per-address cap is loginIPFactor times this: 2*20 = 40 attempts.
	h.api.Limiter = NewLimiter(2, time.Minute)
	limited := false
	for i := 0; i < 60; i++ {
		st, _ := h.login(fmt.Sprintf("user%d-%s@uni.test", i, h.sfx), "Password123!")
		if st == 429 {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("60 logins to different accounts from one IP were never throttled")
	}
}

// A script code is used in the storage path, so it must not be able to steer
// the file out of the scripts folder (e.g. over a class-test answer).
func TestScriptCodePathTraversal(t *testing.T) {
	h := newHarness(t)
	_, adminTok := h.user(auth.RoleAdmin)
	studentID, courseID := h.fixtures(adminTok)
	for _, code := range []string{"../../class-tests/answers/x", "a/b", "..", "x\\y", "<b>"} {
		if st, b := h.uploadScript(adminTok, courseID, studentID, code); st != 422 {
			t.Fatalf("script code %q accepted: %d %v", code, st, b)
		}
	}
}

// Student names go into the CSV export; a name starting with = + - @ would run
// as a formula when the file is opened in Excel or LibreOffice.
func TestCSVExportFormulaInjection(t *testing.T) {
	h := newHarness(t)
	_, adminTok := h.user(auth.RoleAdmin)
	_, courseID := h.fixtures(adminTok)
	var ses string
	if err := h.db.QueryRow(`SELECT session_id FROM courses WHERE id = ?`, courseID).Scan(&ses); err != nil {
		t.Fatal(err)
	}
	st, b := h.do("POST", "/api/students", adminTok, map[string]any{
		"student_no": "EVIL" + h.sfx, "full_name": `=HYPERLINK("http://evil.example","x")`, "session_id": ses})
	if st != 201 {
		t.Fatalf("student: %d %v", st, b)
	}
	if st, b := h.uploadScript(adminTok, courseID, b["id"].(string), ""); st != 201 {
		t.Fatalf("upload: %d %v", st, b)
	}
	req, _ := http.NewRequest("GET", h.srv.URL+"/api/export/results.csv", nil)
	req.Header.Set("Authorization", "Bearer "+adminTok)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	rows, err := csv.NewReader(strings.NewReader(string(raw))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		for _, cell := range row {
			if cell != "" && strings.ContainsRune("=+-@\t\r", rune(cell[0])) {
				t.Fatalf("CSV cell starts a formula: %q", cell)
			}
		}
	}
}

// Linking a new student account by a shortened number must not silently pick
// one of several matching records: that would hand one student's results to
// another student's account.
func TestStudentAccountAmbiguousMatch(t *testing.T) {
	h := newHarness(t)
	_, adminTok := h.user(auth.RoleAdmin)
	_, courseID := h.fixtures(adminTok)
	var ses string
	if err := h.db.QueryRow(`SELECT session_id FROM courses WHERE id = ?`, courseID).Scan(&ses); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"A", "B"} {
		if st, b := h.do("POST", "/api/students", adminTok, map[string]any{
			"student_no": p + "/2026/" + h.sfx + "/0101", "registration_no": p + "R/" + h.sfx + "/55",
			"full_name": "Student " + p, "session_id": ses}); st != 201 {
			t.Fatalf("student %s: %d %v", p, st, b)
		}
	}
	st, b := h.do("POST", "/api/users", adminTok, map[string]any{
		"email": "amb-" + h.sfx + "@uni.test", "full_name": "Someone", "role": "STUDENT",
		"password": "longenough-123", "student_no": "0101", "registration_no": "55"})
	if st == 201 {
		t.Fatalf("an ambiguous student number was linked to an arbitrary record: %v", b)
	}
}

// Every answer a student submits is sent to the paid/free-tier AI; endless
// resubmission must be throttled so one student cannot burn the quota.
func TestAnswerResubmissionThrottled(t *testing.T) {
	h := newHarness(t)
	h.api.AI = &fakeGrader{score: 1}
	_, adminTok := h.user(auth.RoleAdmin)
	stuUser, stuTok := h.user(auth.RoleStudent)
	studentID, courseID := h.fixtures(adminTok)
	if st, _ := h.do("POST", "/api/students/"+studentID+"/link-user", adminTok, map[string]any{"user_id": stuUser}); st != 200 {
		t.Fatal("link")
	}
	st, b := h.multipart("POST", "/api/class-tests", adminTok, map[string]string{
		"course_id": courseID, "title": "CT", "total_marks": "10", "question_text": "Q"}, nil, "")
	if st != 201 {
		t.Fatalf("test: %d %v", st, b)
	}
	testID := b["id"].(string)
	if st, _ := h.do("PATCH", "/api/class-tests/"+testID, adminTok, map[string]any{"status": "OPEN"}); st != 200 {
		t.Fatal("open")
	}
	limited := false
	for i := 0; i < 30; i++ {
		st, _ := h.multipart("POST", "/api/class-tests/"+testID+"/submissions", stuTok,
			map[string]string{"answer_text": fmt.Sprintf("answer %d", i)}, nil, "")
		if st == 429 {
			limited = true
			break
		}
		h.api.WaitForAI()
	}
	if !limited {
		t.Fatal("30 resubmissions in a row were all accepted and sent to the AI")
	}
}

// A student may raise one challenge per script, even with parallel requests.
func TestChallengeRace(t *testing.T) {
	h := newHarness(t)
	_, adminTok := h.user(auth.RoleAdmin)
	e1, e1Tok := h.user(auth.RoleEvaluator)
	e2, e2Tok := h.user(auth.RoleEvaluator)
	stuUser, stuTok := h.user(auth.RoleStudent)
	studentID, courseID := h.fixtures(adminTok)
	h.do("POST", "/api/students/"+studentID+"/link-user", adminTok, map[string]any{"user_id": stuUser})
	_, b := h.uploadScript(adminTok, courseID, studentID, "")
	sid := b["script"].(map[string]any)["id"].(string)
	h.do("POST", "/api/scripts/"+sid+"/assign", adminTok, map[string]any{"first_evaluator_id": e1, "second_evaluator_id": e2})
	h.do("POST", "/api/scripts/"+sid+"/marks", e1Tok, map[string]any{"score": 60})
	if st, b := h.do("POST", "/api/scripts/"+sid+"/marks", e2Tok, map[string]any{"score": 62}); st != 201 {
		t.Fatalf("mark: %d %v", st, b)
	}
	done := make(chan int, 8)
	for i := 0; i < 8; i++ {
		go func() {
			st, _ := h.do("POST", "/api/challenges", stuTok, map[string]any{"script_id": sid, "reason": "please recheck question 3"})
			done <- st
		}()
	}
	for i := 0; i < 8; i++ {
		<-done
	}
	var n int
	if err := h.db.QueryRow(`SELECT COUNT(*) FROM grade_challenges WHERE script_id = ?`, sid).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("%d challenges recorded for one script", n)
	}
}

// An examiner's search is scoped in SQL: the row limit must not be spent on
// other examiners' scripts, and a name search must still reveal nothing.
func TestExaminerSearchScope(t *testing.T) {
	h := newHarness(t)
	_, adminTok := h.user(auth.RoleAdmin)
	e1, e1Tok := h.user(auth.RoleEvaluator)
	e2, _ := h.user(auth.RoleEvaluator)
	studentID, courseID := h.fixtures(adminTok)
	var ses string
	if err := h.db.QueryRow(`SELECT session_id FROM courses WHERE id = ?`, courseID).Scan(&ses); err != nil {
		t.Fatal(err)
	}
	// Another student whose script sorts first and is not the examiner's.
	_, other := h.do("POST", "/api/students", adminTok, map[string]any{
		"student_no": "AAA" + h.sfx, "full_name": "Aaron First " + h.sfx, "session_id": ses})
	if _, b := h.uploadScript(adminTok, courseID, other["id"].(string), ""); b["script"] == nil {
		t.Fatalf("upload other: %v", b)
	}
	_, b := h.uploadScript(adminTok, courseID, studentID, "")
	mine := b["script"].(map[string]any)
	h.do("POST", "/api/scripts/"+mine["id"].(string)+"/assign", adminTok,
		map[string]any{"first_evaluator_id": e1, "second_evaluator_id": e2})

	_, res := h.do("GET", "/api/results?limit=1", e1Tok, nil)
	if res["count"] != float64(1) {
		t.Fatalf("examiner's own script hidden by the row limit: %v", res)
	}
	row := res["results"].([]any)[0].(map[string]any)
	if row["student_name"] != "" && row["student_name"] != nil {
		t.Fatalf("student identity leaked to examiner: %v", row)
	}
	if _, res := h.do("GET", "/api/results?q=Lovelace", e1Tok, nil); res["count"] != float64(0) {
		t.Fatalf("name search matched for an examiner: %v", res)
	}
	if _, res := h.do("GET", "/api/results?q="+urlq(mine["script_code"].(string)), e1Tok, nil); res["count"] != float64(1) {
		t.Fatalf("code search: %v", res)
	}
}
