package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/istiyak/exam-evaluation/internal/auth"
)

// Security regression tests for access control and workflow integrity. Each
// reproduces one issue; its comment says what an attacker or a mistake could
// do before the fix.

// A failed sign-in for an unknown email took a few milliseconds and one with
// a wrong password took a full bcrypt check, so the response time told an
// attacker which emails have accounts.
func TestLoginTimingDoesNotRevealAccounts(t *testing.T) {
	h := newHarness(t)
	email := "known-" + h.sfx + "@uni.test"
	hash, _ := auth.HashPassword("correct-horse-battery")
	if _, err := h.api.DB.CreateUser(context.Background(), email, hash, "Known", "EVALUATOR"); err != nil {
		t.Fatal(err)
	}
	timeIt := func(addr string) time.Duration {
		best := time.Hour
		for i := 0; i < 3; i++ {
			start := time.Now()
			if st, _ := h.login(addr, "wrong-password-123"); st != 401 {
				t.Fatalf("login %s: %d", addr, st)
			}
			if d := time.Since(start); d < best {
				best = d
			}
		}
		return best
	}
	known, unknown := timeIt(email), timeIt("nobody-"+h.sfx+"@uni.test")
	if unknown < known/2 {
		t.Fatalf("unknown email answered in %v, known in %v: accounts can be enumerated", unknown, known)
	}
}

// A refresh token is single use. Presenting a used one again (after the short
// grace for two tabs racing) means it was copied: every session must end.
func TestRefreshTokenReuseEndsAllSessions(t *testing.T) {
	h := newHarness(t)
	email := "reuse-" + h.sfx + "@uni.test"
	hash, _ := auth.HashPassword("correct-horse-battery")
	u, err := h.api.DB.CreateUser(context.Background(), email, hash, "Reuse", "EVALUATOR")
	if err != nil {
		t.Fatal(err)
	}
	h.login(email, "correct-horse-battery")
	stolen := h.lastRefresh
	st, _ := h.refresh(stolen)
	if st != 200 {
		t.Fatalf("first refresh: %d", st)
	}
	current := h.lastRefresh

	// Within the grace period a second use is refused but harmless.
	if st, _ := h.refresh(stolen); st != 401 {
		t.Fatalf("reused token accepted: %d", st)
	}
	if st, _ := h.refresh(current); st != 200 {
		t.Fatalf("a tab race ended the session: %d", st)
	} else {
		current = h.lastRefresh
	}

	// Later, the old token coming back is theft: the owner's session ends too.
	if _, err := h.db.ExecContext(context.Background(),
		`UPDATE refresh_tokens SET revoked_at = NOW(6) - INTERVAL 5 MINUTE WHERE user_id = ? AND revoked_at IS NOT NULL`, u.ID); err != nil {
		t.Fatal(err)
	}
	if st, _ := h.refresh(stolen); st != 401 {
		t.Fatalf("stolen token accepted: %d", st)
	}
	if st, _ := h.refresh(current); st != 401 {
		t.Fatalf("session survived the reuse of a stolen refresh token: %d", st)
	}
}

// Registering a script with a code already in use overwrote the stored PDF of
// the existing script, and the clean-up after the refused insert deleted it.
func TestDuplicateScriptCodeKeepsOriginalPDF(t *testing.T) {
	h := newHarness(t)
	_, adminTok := h.user(auth.RoleAdmin)
	student, course := h.fixtures(adminTok)
	st, body := h.uploadScript(adminTok, course, student, "DUP-"+h.sfx)
	if st != 201 {
		t.Fatalf("upload: %d %v", st, body)
	}
	sid := body["script"].(map[string]any)["id"].(string)

	// A second student, same code.
	_, ses := h.do("GET", "/api/sessions", adminTok, nil)
	sessionID := ses["sessions"].([]any)[0].(map[string]any)["id"].(string)
	_, other := h.do("POST", "/api/students", adminTok, map[string]any{
		"student_no": "OTH" + h.sfx, "full_name": "Other Student", "session_id": sessionID})
	if st, _ := h.uploadScript(adminTok, course, other["id"].(string), "DUP-"+h.sfx); st != 409 {
		t.Fatalf("duplicate code: %d", st)
	}

	key, _, err := h.api.DB.ScriptPDFKey(context.Background(), sid)
	if err != nil {
		t.Fatal(err)
	}
	f, err := h.api.Files.Open(context.Background(), key)
	if err != nil {
		t.Fatalf("the original script's PDF is gone: %v", err)
	}
	data, _ := io.ReadAll(f)
	f.Close()
	if !strings.HasPrefix(string(data), "%PDF-") {
		t.Fatal("the original script's PDF was overwritten")
	}
}

// markedScript registers, appoints and marks one script, returning its id.
func (h *harness) markedScript(adminTok, course, student, code string) string {
	h.t.Helper()
	ev1, ev1Tok := h.user(auth.RoleEvaluator)
	ev2, _ := h.user(auth.RoleEvaluator)
	st, body := h.uploadScript(adminTok, course, student, code)
	if st != 201 {
		h.t.Fatalf("upload: %d %v", st, body)
	}
	sid := body["script"].(map[string]any)["id"].(string)
	h.do("POST", "/api/scripts/"+sid+"/assign", adminTok, map[string]any{"first_evaluator_id": ev1, "second_evaluator_id": ev2})
	if st, b := h.do("POST", "/api/scripts/"+sid+"/marks", ev1Tok, map[string]any{"score": 60}); st != 201 {
		h.t.Fatalf("mark: %d %v", st, b)
	}
	return sid
}

// Deleting a session, course or student cascaded to its scripts, marks,
// and results: one click erased examination records.
func TestDeleteRefusedOnceMarkingStarted(t *testing.T) {
	h := newHarness(t)
	_, adminTok := h.user(auth.RoleAdmin)
	student, course := h.fixtures(adminTok)
	h.markedScript(adminTok, course, student, "REC-"+h.sfx)

	for _, path := range []string{"/api/courses/" + course, "/api/students/" + student} {
		if st, b := h.do("DELETE", path, adminTok, nil); st != 409 {
			t.Fatalf("DELETE %s with a marked script: %d %v", path, st, b)
		}
	}
	_, ses := h.do("GET", "/api/sessions", adminTok, nil)
	sessionID := ses["sessions"].([]any)[0].(map[string]any)["id"].(string)
	if st, _ := h.do("DELETE", "/api/sessions/"+sessionID, adminTok, nil); st != 409 {
		t.Fatalf("session with a marked script deleted: %d", st)
	}
	var n int
	_ = h.db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM marks`).Scan(&n)
	if n != 1 {
		t.Fatalf("marks lost: %d", n)
	}
}

// Linking a student record that already belonged to an account silently moved
// that student's results to the new account.
func TestLinkStudentRefusesTakeover(t *testing.T) {
	h := newHarness(t)
	_, adminTok := h.user(auth.RoleAdmin)
	owner, _ := h.user(auth.RoleStudent)
	intruder, _ := h.user(auth.RoleStudent)
	student, _ := h.fixtures(adminTok)
	if st, _ := h.do("POST", "/api/students/"+student+"/link-user", adminTok, map[string]any{"user_id": owner}); st != 200 {
		t.Fatalf("link: %d", st)
	}
	if st, _ := h.do("POST", "/api/students/"+student+"/link-user", adminTok, map[string]any{"user_id": intruder}); st != 409 {
		t.Fatalf("relink to another account: %d", st)
	}
	st, err := h.api.DB.StudentByID(context.Background(), student)
	if err != nil || st.UserID == nil || *st.UserID != owner {
		t.Fatalf("record no longer belongs to its owner: %v %v", st, err)
	}
}

// A student account linked to its student record could be promoted to
// examiner and then appointed to mark its own script; an examiner with work
// to do could be demoted and strand it.
func TestRoleChangeGuards(t *testing.T) {
	h := newHarness(t)
	_, adminTok := h.user(auth.RoleAdmin)
	stuUser, _ := h.user(auth.RoleStudent)
	student, course := h.fixtures(adminTok)
	h.do("POST", "/api/students/"+student+"/link-user", adminTok, map[string]any{"user_id": stuUser})
	if st, _ := h.do("PATCH", "/api/users/"+stuUser, adminTok, map[string]any{"role": "EVALUATOR"}); st != 422 {
		t.Fatalf("linked student promoted to examiner: %d", st)
	}
	if st, _ := h.do("PATCH", "/api/users/"+stuUser, adminTok, map[string]any{"role": "ADMIN"}); st != 422 {
		t.Fatalf("linked student promoted to admin: %d", st)
	}

	ev1, _ := h.user(auth.RoleEvaluator)
	ev2, _ := h.user(auth.RoleEvaluator)
	_, body := h.uploadScript(adminTok, course, student, "ROLE-"+h.sfx)
	sid := body["script"].(map[string]any)["id"].(string)
	h.do("POST", "/api/scripts/"+sid+"/assign", adminTok, map[string]any{"first_evaluator_id": ev1, "second_evaluator_id": ev2})
	if st, _ := h.do("PATCH", "/api/users/"+ev1, adminTok, map[string]any{"role": "STUDENT"}); st != 422 {
		t.Fatalf("examiner with marking to do demoted: %d", st)
	}
}

// The board override replaced the examiners' work on scripts not yet marked,
// and accepted no reason.
func TestOverrideOnlyOnResolvedWithReason(t *testing.T) {
	h := newHarness(t)
	_, adminTok := h.user(auth.RoleAdmin)
	student, course := h.fixtures(adminTok)
	st, body := h.uploadScript(adminTok, course, student, "OVR-"+h.sfx)
	if st != 201 {
		t.Fatalf("upload: %d", st)
	}
	sid := body["script"].(map[string]any)["id"].(string)
	if st, _ := h.do("POST", "/api/scripts/"+sid+"/override", adminTok, map[string]any{"score": 99, "note": "board decision"}); st != 409 {
		t.Fatalf("override of an unmarked script: %d", st)
	}
}

// A class-file link was checked only when issued; for ten minutes it kept
// working after the teacher lost the course.
func TestClassFileRecheckedOnDownload(t *testing.T) {
	h := newHarness(t)
	_, adminTok := h.user(auth.RoleAdmin)
	teacher, teacherTok := h.user(auth.RoleEvaluator)
	_, course := h.fixtures(adminTok)
	h.do("PATCH", "/api/courses/"+course, adminTok, map[string]any{"instructor_id": teacher})
	st, body := h.multipart("POST", "/api/class-tests", teacherTok, map[string]string{
		"course_id": course, "title": "CT", "total_marks": "10"}, []byte(testPDF), "q.pdf")
	if st != 201 {
		t.Fatalf("create test: %d %v", st, body)
	}
	_, tok := h.do("POST", "/api/class-tests/"+body["id"].(string)+"/question-token", teacherTok, nil)
	url := tok["url"].(string)
	get := func() int {
		res, err := http.Get(h.srv.URL + url)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if s := get(); s != 200 {
		t.Fatalf("download: %d", s)
	}
	h.do("PATCH", "/api/courses/"+course, adminTok, map[string]any{"instructor_id": ""})
	if s := get(); s != 403 {
		t.Fatalf("former teacher still downloads the paper: %d", s)
	}
}

// Accounts were stored with the email as typed, but sign-in lower-cases it:
// " Ada@Uni.Test" could never sign in.
func TestAccountEmailNormalised(t *testing.T) {
	h := newHarness(t)
	_, adminTok := h.user(auth.RoleAdmin)
	if st, b := h.do("POST", "/api/users", adminTok, map[string]any{
		"email": "  Mixed-" + h.sfx + "@Uni.Test ", "full_name": "Mixed Case", "role": "EVALUATOR",
		"password": "correct-horse-battery"}); st != 201 {
		t.Fatalf("create: %d %v", st, b)
	}
	if st, _ := h.login("mixed-"+h.sfx+"@uni.test", "correct-horse-battery"); st != 200 {
		t.Fatalf("sign-in with the normalised email: %d", st)
	}
	if st, _ := h.do("POST", "/api/users", adminTok, map[string]any{
		"email": "not an email@", "full_name": "Bad", "role": "EVALUATOR", "password": "correct-horse-battery"}); st != 422 {
		t.Fatalf("invalid email accepted: %d", st)
	}
}

// An examiner keeps marking blind: an administrator cannot submit a mark, and
// an examiner with scripts still to mark cannot be made an administrator
// (who sees every student's name).
func TestBlindMarkingCannotBeBypassed(t *testing.T) {
	h := newHarness(t)
	_, adminTok := h.user(auth.RoleAdmin)
	ev1, _ := h.user(auth.RoleEvaluator)
	ev2, _ := h.user(auth.RoleEvaluator)
	student, course := h.fixtures(adminTok)
	_, b := h.uploadScript(adminTok, course, student, "BLINDADM-"+h.sfx)
	sid := b["script"].(map[string]any)["id"].(string)
	h.do("POST", "/api/scripts/"+sid+"/assign", adminTok, map[string]any{"first_evaluator_id": ev1, "second_evaluator_id": ev2})

	if st, _ := h.do("POST", "/api/scripts/"+sid+"/marks", adminTok, map[string]any{"score": 50}); st != 403 {
		t.Fatalf("administrator submitted a mark: %d", st)
	}
	if st, b := h.do("PATCH", "/api/users/"+ev1, adminTok, map[string]any{"role": "ADMIN"}); st != 422 {
		t.Fatalf("examiner with marking to do made administrator: %d %v", st, b)
	}
}

// A change to an account is all or nothing: a refused field leaves every
// other field as it was.
func TestPatchUserIsAllOrNothing(t *testing.T) {
	h := newHarness(t)
	_, adminTok := h.user(auth.RoleAdmin)
	ev1, _ := h.user(auth.RoleEvaluator)
	ev2, _ := h.user(auth.RoleEvaluator)
	student, course := h.fixtures(adminTok)
	_, b := h.uploadScript(adminTok, course, student, "ATOMIC-"+h.sfx)
	sid := b["script"].(map[string]any)["id"].(string)
	h.do("POST", "/api/scripts/"+sid+"/assign", adminTok, map[string]any{"first_evaluator_id": ev1, "second_evaluator_id": ev2})

	// Becoming a student is refused (marking still to do), so the account
	// must not be disabled or get a new password either.
	if st, b := h.do("PATCH", "/api/users/"+ev1, adminTok, map[string]any{
		"is_active": false, "role": "STUDENT", "password": "a-new-password-123"}); st != 422 {
		t.Fatalf("refused change: %d %v", st, b)
	}
	u, err := h.api.DB.UserByID(context.Background(), ev1)
	if err != nil {
		t.Fatal(err)
	}
	if !u.IsActive || u.Role != "EVALUATOR" {
		t.Fatalf("refused change was half applied: active=%v role=%s", u.IsActive, u.Role)
	}
}

// Failed sign-ins are recorded, so password guessing shows in the audit trail.
func TestFailedLoginIsAudited(t *testing.T) {
	h := newHarness(t)
	_, adminTok := h.user(auth.RoleAdmin)
	email := "nobody-" + h.sfx + "@uni.test"
	if st, _ := h.login(email, "wrong-password-123"); st != 401 {
		t.Fatalf("login: %d", st)
	}
	_, audit := h.do("GET", "/api/admin/audit", adminTok, nil)
	for _, e := range audit["entries"].([]any) {
		m := e.(map[string]any)
		if m["action"] == "LOGIN_FAILED" && m["meta"].(map[string]any)["email"] == email {
			return
		}
	}
	t.Fatal("failed sign-in not in the audit trail")
}

// Replies carry only what their page needs: a captured request reveals no
// internal ids, server internals or other people's contact details.
func TestResponsesDiscloseNoInternals(t *testing.T) {
	h := newHarness(t)
	_, adminTok := h.user(auth.RoleAdmin)
	teacher, teacherTok := h.user(auth.RoleEvaluator)
	stuUser, stuTok := h.user(auth.RoleStudent)
	student, course := h.fixtures(adminTok)
	h.do("POST", "/api/students/"+student+"/link-user", adminTok, map[string]any{"user_id": stuUser})

	keys := func(m map[string]any) map[string]bool {
		out := map[string]bool{}
		for k := range m {
			out[k] = true
		}
		return out
	}
	forbid := func(where string, m map[string]any, fields ...string) {
		t.Helper()
		for _, f := range fields {
			if _, ok := m[f]; ok {
				t.Errorf("%s discloses %q: %v", where, f, m)
			}
		}
	}

	// Unauthenticated: no version, no database detail, no framework error pages.
	if st, _ := h.do("GET", "/api/meta", "", nil); st != 404 {
		t.Errorf("/api/meta still served: %d", st)
	}
	st, body := h.do("GET", "/healthz", "", nil)
	if st != 200 || len(body) != 1 || body["status"] != "ok" {
		t.Errorf("healthz: %d %v", st, body)
	}
	if st, body := h.do("GET", "/api/does-not-exist", "", nil); st != 404 || body["error"] != "not found" {
		t.Errorf("unknown route: %d %v", st, body)
	}

	// Malformed input gets a generic answer, not the decoder's own message.
	st, body = h.do("POST", "/api/sessions", adminTok, map[string]any{"name": "x", "not_a_field": 1})
	if st != 400 || body["error"] != "invalid request body" {
		t.Errorf("unknown field: %d %v", st, body)
	}
	if st, body := h.do("POST", "/api/scripts/x/assign", adminTok, map[string]any{"first_evaluator_id": teacher, "second_evaluator_id": teacher}); st != 422 ||
		strings.Contains(body["error"].(string), "invalid input:") {
		t.Errorf("store error prefix leaked: %d %v", st, body)
	}

	// The signed-in student: own account and record, no internal ids.
	_, me := h.do("GET", "/api/auth/me", stuTok, nil)
	forbid("me.user", me["user"].(map[string]any), "created_at", "is_active")
	forbid("me.student", me["student"].(map[string]any), "id", "user_id", "session_id", "email", "created_at")
	_, mine := h.do("GET", "/api/results/mine", stuTok, nil)
	forbid("results.student", mine["student"].(map[string]any), "id", "user_id", "session_id", "email")

	// Examiners have no use for the full course list (with staff account ids).
	if st, _ := h.do("GET", "/api/courses", teacherTok, nil); st != 403 {
		t.Errorf("examiner read /api/courses: %d", st)
	}

	// A course teacher sees the class list by name and number only.
	h.do("PATCH", "/api/courses/"+course, adminTok, map[string]any{"instructor_id": teacher})
	st, ct := h.multipart("POST", "/api/class-tests", teacherTok, map[string]string{
		"course_id": course, "title": "Quiz", "total_marks": "10", "question_text": "Q?", "model_answer": "A"}, nil, "")
	if st != 201 {
		t.Fatalf("class test: %d %v", st, ct)
	}
	_, view := h.do("GET", "/api/class-tests/"+ct["id"].(string), teacherTok, nil)
	for _, s := range view["students"].([]any) {
		if k := keys(s.(map[string]any)); len(k) != 3 || !k["id"] || !k["student_no"] || !k["full_name"] {
			t.Errorf("class list entry discloses more than name and number: %v", s)
		}
	}
	_, courses := h.do("GET", "/api/class-tests/courses", teacherTok, nil)
	for _, c := range courses["courses"].([]any) {
		forbid("teaching course", c.(map[string]any), "instructor_id", "script_count", "created_at")
	}

	// The student's view of a test and of their own answer: no internal ids,
	// no model answer, no AI internals.
	h.do("PATCH", "/api/class-tests/"+ct["id"].(string), teacherTok, map[string]any{"status": "OPEN"})
	if st, b := h.multipart("POST", "/api/class-tests/"+ct["id"].(string)+"/submissions", stuTok,
		map[string]string{"answer_text": "my answer"}, nil, ""); st != 201 {
		t.Fatalf("answer: %d %v", st, b)
	} else {
		forbid("submit reply", b, "student_id", "test_id", "ai_status", "ai_flagged", "student_no")
	}
	_, sv := h.do("GET", "/api/class-tests/"+ct["id"].(string), stuTok, nil)
	test := sv["test"].(map[string]any)
	forbid("student test", test, "course_id", "session_id", "model_answer")
	forbid("student answer", test["my_submission"].(map[string]any), "student_id", "test_id", "ai_status", "ai_flagged", "student_no")
}

// What a proxy such as Burp or Postman records of a sign-in: the refresh token
// is never in a response body, only in an HttpOnly, SameSite=Strict cookie
// scoped to /api/auth; sign-out clears it; and the replies carry the security
// headers and no reflected input.
func TestSessionCookieAndHeaders(t *testing.T) {
	h := newHarness(t)
	email := "cookie-" + h.sfx + "@uni.test"
	hash, _ := auth.HashPassword("correct-horse-battery")
	if _, err := h.api.DB.CreateUser(context.Background(), email, hash, "Cookie", "EVALUATOR"); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]any{"email": email, "password": "correct-horse-battery"})
	req, _ := http.NewRequest("POST", h.srv.URL+"/api/auth/login", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Request-Id", "<script>alert(1)</script>")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("login: %d %s", res.StatusCode, raw)
	}
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	if _, ok := body["refresh_token"]; ok {
		t.Error("refresh token is in the login response body")
	}
	if body["access_token"] == nil || body["access_token"] == "" {
		t.Error("access token missing")
	}
	var rt *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == refreshCookie {
			rt = c
		}
	}
	if rt == nil || rt.Value == "" {
		t.Fatal("no refresh cookie set")
	}
	if !rt.HttpOnly || rt.SameSite != http.SameSiteStrictMode || rt.Path != refreshCookiePath {
		t.Errorf("refresh cookie not locked down: %+v", rt)
	}
	if id := res.Header.Get("X-Request-Id"); strings.ContainsAny(id, "<>()") {
		t.Errorf("request id reflected: %q", id)
	}
	for _, hd := range []string{"X-Content-Type-Options", "Content-Security-Policy", "Referrer-Policy",
		"Permissions-Policy", "Cross-Origin-Resource-Policy", "Cache-Control"} {
		if res.Header.Get(hd) == "" {
			t.Errorf("missing header %s", hd)
		}
	}
	if s := res.Header.Get("Server"); s != "" {
		t.Errorf("Server header discloses %q", s)
	}

	// A refresh without the cookie (a body token, say) is refused.
	if st, _ := h.do("POST", "/api/auth/refresh", "", map[string]any{"refresh_token": rt.Value}); st != 401 {
		t.Errorf("refresh accepted without the cookie: %d", st)
	}

	// Sign-out revokes the token and clears the cookie.
	req, _ = http.NewRequest("POST", h.srv.URL+"/api/auth/logout", nil)
	req.AddCookie(rt)
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	cleared := false
	for _, c := range res.Cookies() {
		if c.Name == refreshCookie && c.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Error("sign-out did not clear the refresh cookie")
	}
	if st, _ := h.refresh(rt.Value); st != 401 {
		t.Errorf("refresh token survived sign-out: %d", st)
	}

	// An over-long password is refused in plain words, not bcrypt's.
	_, adminTok := h.user(auth.RoleAdmin)
	st, eb := h.do("POST", "/api/users", adminTok, map[string]any{
		"email": "long-" + h.sfx + "@uni.test", "full_name": "Long", "role": "EVALUATOR",
		"password": strings.Repeat("p", 80)})
	if st != 422 || strings.Contains(fmt.Sprint(eb["error"]), "bcrypt") {
		t.Errorf("long password: %d %v", st, eb)
	}
}
