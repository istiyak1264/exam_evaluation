package store

import (
	"context"
	"database/sql"

	"github.com/istiyak/exam-evaluation/internal/grading"
	"github.com/istiyak/exam-evaluation/internal/models"
)

// SearchResults powers the retrieval screen: any of name, matriculation
// number, academic session or script code narrows the same result set.
// studentID, when set, scopes everything to one student (portal view).
func (s *Store) SearchResults(ctx context.Context, q, sessionID, courseID, status, studentID string, limit int) ([]models.ResultRow, error) {
	return s.searchResults(ctx, q, sessionID, courseID, status, studentID, "", limit)
}

// SearchResultsForExaminer scopes the search to the scripts one examiner is
// appointed to, in SQL so the row limit applies to their scripts only, and
// matches q against the script code alone so a name search reveals nothing.
func (s *Store) SearchResultsForExaminer(ctx context.Context, evaluatorID, q, sessionID, courseID, status string, limit int) ([]models.ResultRow, error) {
	return s.searchResults(ctx, q, sessionID, courseID, status, "", evaluatorID, limit)
}

func (s *Store) searchResults(ctx context.Context, q, sessionID, courseID, status, studentID, evaluatorID string, limit int) ([]models.ResultRow, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	nameQ := q
	if evaluatorID != "" {
		nameQ = ""
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT sc.id, sc.script_code, st.id, st.student_no, st.full_name, ses.name,
		       c.code, c.title, sc.status, r.final_marks, c.pass_marks,
		       sc.registered_at, sc.resolved_at
		FROM scripts sc
		JOIN students st ON st.id = sc.student_id
		JOIN academic_sessions ses ON ses.id = st.session_id
		JOIN courses c ON c.id = sc.course_id
		LEFT JOIN results r ON r.script_id = sc.id
		WHERE (? = '' OR (? <> '' AND (st.full_name LIKE CONCAT('%',?,'%')
		       OR st.student_no LIKE CONCAT('%',?,'%')
		       OR ses.name LIKE CONCAT('%',?,'%')))
		       OR sc.script_code LIKE CONCAT('%',?,'%'))
		  AND (? = '' OR EXISTS(SELECT 1 FROM script_assignments sa
		       WHERE sa.script_id = sc.id AND sa.evaluator_id = ?))
		  AND (? = '' OR st.session_id = ?)
		  AND (? = '' OR sc.course_id = ?)
		  AND (? = '' OR sc.status = ?)
		  AND (? = '' OR sc.student_id = ?)
		ORDER BY ses.name DESC, st.full_name LIMIT ?`,
		q, nameQ, nameQ, nameQ, nameQ, q, evaluatorID, evaluatorID,
		sessionID, sessionID, courseID, courseID, status, status, studentID, studentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.ResultRow{}
	for rows.Next() {
		var m models.ResultRow
		var final, pass sql.NullFloat64
		if err := rows.Scan(&m.ScriptID, &m.Code, &m.StudentID, &m.StudentNo, &m.StudentName, &m.Session,
			&m.CourseCode, &m.CourseTitle, &m.Status, &final, &pass,
			&m.RegisteredAt, &m.ResolvedAt); err != nil {
			return nil, err
		}
		if final.Valid {
			f := final.Float64
			m.FinalMarks = &f
			g := grading.GradeLetter(f)
			m.Grade = &g
			if pass.Valid {
				ok := f >= pass.Float64
				m.Passed = &ok
			}
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// EvaluatorQueue lists scripts assigned to one evaluator, still blind.
func (s *Store) EvaluatorQueue(ctx context.Context, evaluatorID, status string) ([]models.ScriptBlind, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT sc.id, sc.script_code, sc.status, c.code, c.title, c.max_marks,
		       sc.page_count, sa.slot, r.final_marks, sa.assigned_at,
		       EXISTS(SELECT 1 FROM marks mk WHERE mk.script_id = sc.id AND mk.slot = sa.slot) AS marked
		FROM script_assignments sa
		JOIN scripts sc ON sc.id = sa.script_id
		JOIN courses c ON c.id = sc.course_id
		LEFT JOIN results r ON r.script_id = sc.id
		WHERE sa.evaluator_id = ?
		  AND (? = ''
		       OR (? = 'PENDING' AND NOT EXISTS(SELECT 1 FROM marks m2 WHERE m2.script_id = sc.id AND m2.slot = sa.slot))
		       OR (? = 'MARKED' AND EXISTS(SELECT 1 FROM marks m3 WHERE m3.script_id = sc.id AND m3.slot = sa.slot)))
		ORDER BY sa.assigned_at DESC LIMIT 300`,
		evaluatorID, status, status, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.ScriptBlind{}
	for rows.Next() {
		var m models.ScriptBlind
		var pages sql.NullInt64
		var marked bool
		if err := rows.Scan(&m.ID, &m.Code, &m.Status, &m.CourseCode, &m.CourseTitle, &m.MaxMarks,
			&pages, &m.MySlot, &m.FinalMarks, &m.AssignedAt, &marked); err != nil {
			return nil, err
		}
		if pages.Valid {
			p := int(pages.Int64)
			m.PageCount = &p
		}
		m.Marks = []models.Mark{}
		if marked {
			mk, err := s.MarksForScript(ctx, m.ID)
			if err != nil {
				return nil, err
			}
			m.Marks = mk
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MarksForScript returns the marks of one script in slot order.
func (s *Store) MarksForScript(ctx context.Context, scriptID string) ([]models.Mark, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT slot, score, comment, submitted_at FROM marks WHERE script_id = ?
		ORDER BY CASE slot WHEN 'FIRST' THEN 1 WHEN 'SECOND' THEN 2 ELSE 3 END`, scriptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Mark{}
	for rows.Next() {
		var m models.Mark
		if err := rows.Scan(&m.Slot, &m.Score, &m.Comment, &m.SubmittedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ---------- stats ----------

func (s *Store) Stats(ctx context.Context) (*models.Stats, error) {
	st := &models.Stats{
		Scripts: map[string]int{}, Users: map[string]int{},
		Grades: map[string]int{}, Methods: map[string]int{},
		Spread: make([]int, 10), Courses: []models.CourseStat{},
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT status, COUNT(*) FROM scripts GROUP BY status`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k string
		var v int
		if err := rows.Scan(&k, &v); err != nil {
			rows.Close()
			return nil, err
		}
		st.Scripts[k] = v
	}
	rows.Close()

	rows, err = s.DB.QueryContext(ctx, `SELECT role, COUNT(*) FROM users GROUP BY role`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k string
		var v int
		if err := rows.Scan(&k, &v); err != nil {
			rows.Close()
			return nil, err
		}
		st.Users[k] = v
	}
	rows.Close()

	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM results`).Scan(&st.Resolved)
	// A script "went to third review" if it is there now or was resolved by a
	// third examiner.
	var third, total int
	_ = s.DB.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(sc.status = 'THIRD_REVIEW' OR EXISTS(
		         SELECT 1 FROM script_assignments sa WHERE sa.script_id = sc.id AND sa.slot = 'THIRD')), 0),
		       COUNT(*)
		FROM scripts sc`).Scan(&third, &total)
	if total > 0 {
		st.ThirdRate = float64(third) / float64(total) * 100
	}
	var avg sql.NullFloat64
	_ = s.DB.QueryRowContext(ctx, `SELECT AVG(final_marks) FROM results`).Scan(&avg)
	if avg.Valid {
		st.Averages = avg.Float64
	}

	// Grade, pass/fail and 10-mark bands, from every published result.
	rows, err = s.DB.QueryContext(ctx, `
		SELECT r.final_marks, r.method, c.pass_marks
		FROM results r JOIN scripts sc ON sc.id = r.script_id JOIN courses c ON c.id = sc.course_id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var final float64
		var method string
		var pass sql.NullFloat64
		if err := rows.Scan(&final, &method, &pass); err != nil {
			rows.Close()
			return nil, err
		}
		st.Grades[grading.GradeLetter(final)]++
		st.Methods[method]++
		if pass.Valid && final < pass.Float64 {
			st.Failed++
		} else {
			st.Passed++
		}
		band := int(final / 10)
		if band < 0 {
			band = 0
		}
		if band > 9 {
			band = 9
		}
		st.Spread[band]++
	}
	rows.Close()

	// Per course: scripts registered, resolved and the mean final mark.
	rows, err = s.DB.QueryContext(ctx, `
		SELECT c.code, c.title, COUNT(*), COUNT(r.script_id), AVG(r.final_marks)
		FROM scripts sc JOIN courses c ON c.id = sc.course_id
		LEFT JOIN results r ON r.script_id = sc.id
		GROUP BY c.id, c.code, c.title ORDER BY c.code`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var cs models.CourseStat
		var a sql.NullFloat64
		if err := rows.Scan(&cs.Code, &cs.Title, &cs.Scripts, &cs.Resolved, &a); err != nil {
			rows.Close()
			return nil, err
		}
		if a.Valid {
			v := grading.Round2(a.Float64)
			cs.Average = &v
		}
		st.Courses = append(st.Courses, cs)
	}
	rows.Close()
	return st, rows.Err()
}
