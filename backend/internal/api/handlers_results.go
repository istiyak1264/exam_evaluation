package api

import (
	"encoding/csv"
	"net/http"
	"strings"

	"github.com/istiyak/exam-evaluation/internal/auth"
	"github.com/istiyak/exam-evaluation/internal/models"
)

// handleSearch is the registrar/hall-team retrieval screen.
func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	u := userFrom(r.Context())
	needle := strings.TrimSpace(q.Get("q"))
	examiner := u.Role == string(auth.RoleEvaluator)
	var rows []models.ResultRow
	var err error
	if examiner {
		// Examiners are blind: they find only scripts appointed to them, by
		// cover-sheet code only, so a name search reveals nothing.
		rows, err = s.DB.SearchResultsForExaminer(r.Context(), u.ID, needle,
			q.Get("session_id"), q.Get("course_id"), q.Get("status"), intParam(r, "limit", 100))
	} else {
		rows, err = s.DB.SearchResults(r.Context(), needle,
			q.Get("session_id"), q.Get("course_id"), q.Get("status"), "", intParam(r, "limit", 100))
	}
	if err != nil {
		s.log().Error("search failed", "err", err)
		mapStoreErr(w, err)
		return
	}
	if examiner {
		for i := range rows {
			rows[i].StudentID, rows[i].StudentNo, rows[i].StudentName = "", "", ""
		}
	}
	s.audit(r, "RESULT_SEARCH", "result", "", map[string]any{"q": q.Get("q")})
	writeJSON(w, http.StatusOK, map[string]any{"results": rows, "count": len(rows)})
}

func (s *Server) handleMyResults(w http.ResponseWriter, r *http.Request) {
	st, err := s.mustStudentUser(r)
	if err != nil {
		writeErr(w, http.StatusNotFound, "no student record linked to this account")
		return
	}
	rows, err := s.DB.SearchResults(r.Context(), "", "", "", "", st.ID, 200)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	// Marks are released to the student once the script is resolved.
	for i := range rows {
		studentResult(&rows[i])
		resolved := rows[i].Status == "RESOLVED" && rows[i].FinalMarks != nil
		rows[i].Revealed = resolved
		if !resolved {
			rows[i].FinalMarks, rows[i].Grade, rows[i].Passed = nil, nil, nil
			continue
		}
		marks, err := s.DB.MarksForScript(r.Context(), rows[i].ScriptID)
		if err != nil {
			mapStoreErr(w, err)
			return
		}
		rows[i].Marks = marks
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": rows, "student": studentSelfView(st)})
}

func (s *Server) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rows, err := s.DB.SearchResults(r.Context(), q.Get("q"), q.Get("session_id"), q.Get("course_id"),
		q.Get("status"), "", 500)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=results.csv")
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"script_code", "student_no", "student_name", "session", "course_code", "status", "final_marks", "grade", "passed"})
	for _, row := range rows {
		grade, passed, final := "", "", ""
		if row.Grade != nil {
			grade = *row.Grade
		}
		if row.Passed != nil {
			passed = map[bool]string{true: "yes", false: "no"}[*row.Passed]
		}
		if row.FinalMarks != nil {
			final = ftoa(*row.FinalMarks)
		}
		_ = cw.Write(csvSafe(row.Code, row.StudentNo, row.StudentName, row.Session, row.CourseCode,
			row.Status, final, grade, passed))
	}
	cw.Flush()
	s.audit(r, "RESULTS_EXPORTED", "result", "", map[string]any{"q": q.Get("q")})
}

// csvSafe stops spreadsheet apps running a cell as a formula: a value that
// starts with = + - @ or a tab/CR is prefixed with a quote.
func csvSafe(cells ...string) []string {
	for i, c := range cells {
		if c != "" && strings.ContainsRune("=+-@\t\r", rune(c[0])) {
			cells[i] = "'" + c
		}
	}
	return cells
}

func ftoa(f float64) string {
	s := trimZero(f)
	return s
}
