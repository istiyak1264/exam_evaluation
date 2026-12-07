package api

import (
	"strings"
	"testing"

	"github.com/istiyak/exam-evaluation/internal/auth"
)

func TestPageCounterAcrossChunks(t *testing.T) {
	doc := "%PDF-1.7\n<< /Type /Pages /Count 3 >>\n<< /Type /Page >>\n<< /Type/Page >>\n<< /Type /Page /Parent 2 0 R >>\n%%EOF"
	for _, size := range []int{1, 3, 7, 16, len(doc)} {
		p := &pageCounter{}
		for i := 0; i < len(doc); i += size {
			end := i + size
			if end > len(doc) {
				end = len(doc)
			}
			_, _ = p.Write([]byte(doc[i:end]))
		}
		if got := p.count(); got != 3 {
			t.Fatalf("chunk %d: %d pages, want 3", size, got)
		}
	}
}

// Regression tests for blind marking, appointments and account management.
func TestBlindingAndAccountFixes(t *testing.T) {
	h := newHarness(t)
	adminID, adminTok := h.user(auth.RoleAdmin)
	ev1, ev1Tok := h.user(auth.RoleEvaluator)
	ev2, ev2Tok := h.user(auth.RoleEvaluator)
	stuUser, stuTok := h.user(auth.RoleStudent)
	studentID, courseID := h.fixtures(adminTok)
	h.do("POST", "/api/students/"+studentID+"/link-user", adminTok, map[string]any{"user_id": stuUser})
	_, body := h.uploadScript(adminTok, courseID, studentID, "BLIND-"+h.sfx)
	s1 := body["script"].(map[string]any)["id"].(string)

	// Appointments go to evaluator accounts only.
	if st, _ := h.do("POST", "/api/scripts/"+s1+"/assign", adminTok, map[string]any{
		"first_evaluator_id": ev1, "second_evaluator_id": stuUser}); st != 422 {
		t.Fatalf("student appointed as examiner: %d", st)
	}
	h.do("POST", "/api/scripts/"+s1+"/assign", adminTok, map[string]any{"first_evaluator_id": ev1, "second_evaluator_id": ev2})

	// The second examiner must not see the first one's mark or name before marking.
	h.do("POST", "/api/scripts/"+s1+"/marks", ev1Tok, map[string]any{"score": 70, "comment": "c1"})
	_, got := h.do("GET", "/api/scripts/"+s1, ev2Tok, nil)
	if n := len(got["marks"].([]any)); n != 0 {
		t.Fatalf("second examiner saw %d mark(s) before marking", n)
	}
	// The student sees no marks while marking is in progress.
	_, mine := h.do("GET", "/api/results/mine", stuTok, nil)
	if r := mine["results"].([]any)[0].(map[string]any); r["revealed"] == true || r["final_marks"] != nil || r["marks"] != nil {
		t.Fatalf("marks shown before the script was resolved: %v", r)
	}
	h.do("POST", "/api/scripts/"+s1+"/marks", ev2Tok, map[string]any{"score": 72})
	_, got = h.do("GET", "/api/scripts/"+s1, ev2Tok, nil)
	for _, m := range got["marks"].([]any) {
		if name := m.(map[string]any)["evaluator_name"]; name != nil && name != "" {
			t.Fatalf("examiner name leaked: %v", name)
		}
	}

	// Examiner search: own scripts only, by code only, no identity.
	_, res := h.do("GET", "/api/results?q="+urlq("Ada Lovelace"), ev1Tok, nil)
	if int(res["count"].(float64)) != 0 {
		t.Fatalf("name search unmasked a script: %v", res)
	}
	_, res = h.do("GET", "/api/results?q=BLIND-"+h.sfx, ev1Tok, nil)
	rows := res["results"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["student_name"] != nil || rows[0].(map[string]any)["student_no"] != nil {
		t.Fatalf("examiner code search: %v", rows)
	}

	// Override: a missing score is refused rather than recorded as 0, and is audited once.
	if st, _ := h.do("POST", "/api/scripts/"+s1+"/override", adminTok, map[string]any{"note": "x"}); st != 422 {
		t.Fatalf("override without score: %d", st)
	}
	if st, _ := h.do("POST", "/api/scripts/missing/override", adminTok, map[string]any{"score": 50}); st != 404 {
		t.Fatalf("override of missing script: %d", st)
	}
	h.do("POST", "/api/scripts/"+s1+"/override", adminTok, map[string]any{"score": 65, "note": "board"})
	_, audit := h.do("GET", "/api/admin/audit?entity=script&entity_id="+s1, adminTok, nil)
	overrides := 0
	for _, e := range audit["entries"].([]any) {
		if e.(map[string]any)["action"] == "RESULT_OVERRIDE" {
			overrides++
		}
	}
	if overrides != 1 {
		t.Fatalf("override audited %d times", overrides)
	}

	// Once resolved, the student sees the final mark without asking for it.
	_, mine = h.do("GET", "/api/results/mine", stuTok, nil)
	if r := mine["results"].([]any)[0].(map[string]any); r["revealed"] != true || r["final_marks"].(float64) != 65 {
		t.Fatalf("resolved marks not shown to the student: %v", r)
	}

	// The dashboard's chart data counts the result.
	_, stats := h.do("GET", "/api/admin/stats", adminTok, nil)
	if stats["grades"].(map[string]any)["B"].(float64) != 1 || stats["methods"].(map[string]any)["ADMIN_OVERRIDE"].(float64) != 1 ||
		stats["score_distribution"].([]any)[6].(float64) != 1 || len(stats["courses"].([]any)) != 1 {
		t.Fatalf("stats: %v", stats)
	}

	// An administrator cannot lock themselves out.
	if st, _ := h.do("PATCH", "/api/users/"+adminID, adminTok, map[string]any{"is_active": false}); st != 422 {
		t.Fatalf("self-disable: %d", st)
	}
	// A bad role does not half-apply the rest of the patch.
	if st, _ := h.do("PATCH", "/api/users/"+ev1, adminTok, map[string]any{"is_active": false, "role": "WIZARD"}); st != 422 {
		t.Fatalf("bad role: %d", st)
	}
	var active bool
	_ = h.db.QueryRow(`SELECT is_active FROM users WHERE id = ?`, ev1).Scan(&active)
	if !active {
		t.Fatal("account disabled despite the rejected patch")
	}

	// Only student accounts link to student records.
	if st, _ := h.do("POST", "/api/students/"+studentID+"/link-user", adminTok, map[string]any{"user_id": ev1}); st != 422 {
		t.Fatalf("evaluator linked as student: %d", st)
	}

	// A script cannot pair a student and a course from different sessions.
	_, ses2 := h.do("POST", "/api/sessions", adminTok, map[string]any{"name": "X " + h.sfx})
	_, other := h.do("POST", "/api/students", adminTok, map[string]any{
		"student_no": "X" + h.sfx, "registration_no": "XR" + h.sfx, "full_name": "Cross", "session_id": ses2["id"]})
	if st, _ := h.uploadScript(adminTok, courseID, other["id"].(string), ""); st != 422 {
		t.Fatalf("cross-session script registered: %d", st)
	}
	_ = strings.TrimSpace
}
