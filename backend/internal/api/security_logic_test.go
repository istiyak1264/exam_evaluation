package api

import (
	"context"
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
	_, b := h.login(email, "correct-horse-battery")
	stolen := b["refresh_token"].(string)
	st, b := h.do("POST", "/api/auth/refresh", "", map[string]any{"refresh_token": stolen})
	if st != 200 {
		t.Fatalf("first refresh: %d", st)
	}
	current := b["refresh_token"].(string)

	// Within the grace period a second use is refused but harmless.
	if st, _ := h.do("POST", "/api/auth/refresh", "", map[string]any{"refresh_token": stolen}); st != 401 {
		t.Fatalf("reused token accepted: %d", st)
	}
	if st, b2 := h.do("POST", "/api/auth/refresh", "", map[string]any{"refresh_token": current}); st != 200 {
		t.Fatalf("a tab race ended the session: %d", st)
	} else {
		current = b2["refresh_token"].(string)
	}

	// Later, the old token coming back is theft: the owner's session ends too.
	if _, err := h.db.ExecContext(context.Background(),
		`UPDATE refresh_tokens SET revoked_at = NOW(6) - INTERVAL 5 MINUTE WHERE user_id = ? AND revoked_at IS NOT NULL`, u.ID); err != nil {
		t.Fatal(err)
	}
	if st, _ := h.do("POST", "/api/auth/refresh", "", map[string]any{"refresh_token": stolen}); st != 401 {
		t.Fatalf("stolen token accepted: %d", st)
	}
	if st, _ := h.do("POST", "/api/auth/refresh", "", map[string]any{"refresh_token": current}); st != 401 {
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
// results and challenges: one click erased examination records.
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
