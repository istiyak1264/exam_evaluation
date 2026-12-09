package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/istiyak/exam-evaluation/internal/models"
)

// ---------- sessions ----------

func (s *Store) CreateSession(ctx context.Context, name string) (*models.Session, error) {
	id := newID()
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO academic_sessions (id, name) VALUES (?,?)`, id, name); err != nil {
		return nil, mapErr(err)
	}
	var m models.Session
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, is_active, created_at FROM academic_sessions WHERE id = ?`, id).
		Scan(&m.ID, &m.Name, &m.IsActive, &m.CreatedAt)
	return &m, mapErr(err)
}

func (s *Store) ListSessions(ctx context.Context) ([]models.Session, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, is_active, created_at FROM academic_sessions ORDER BY name DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Session{}
	for rows.Next() {
		var m models.Session
		if err := rows.Scan(&m.ID, &m.Name, &m.IsActive, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) SetSessionActive(ctx context.Context, id string, active bool) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE academic_sessions SET is_active = ? WHERE id = ?`, active, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var exists int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM academic_sessions WHERE id = ?`, id).Scan(&exists); err != nil {
			return mapErr(err)
		}
		if exists == 0 {
			return ErrNotFound
		}
	}
	return nil
}

// ---------- course catalogue ----------

// termName renders a study term such as "2nd Year 1st Semester".
func termName(year, semester int) string {
	ord := func(n int) string {
		switch n {
		case 1:
			return "1st"
		case 2:
			return "2nd"
		case 3:
			return "3rd"
		}
		return "4th"
	}
	return ord(year) + " Year " + ord(semester) + " Semester"
}

// isSlotPlaceholder reports whether a catalogue code is an optional slot
// ("OPTIONAL-I", "OPTIONAL-II") rather than a course.
func isSlotPlaceholder(code string) bool {
	return strings.HasPrefix(strings.ToUpper(code), "OPTIONAL-")
}

// ListCourseCatalog returns the fixed curriculum in study order.
func (s *Store) ListCourseCatalog(ctx context.Context) ([]models.CatalogCourse, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, code, title, credit, year_no, semester_no, category
		FROM course_catalog ORDER BY year_no, semester_no, sort_order`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.CatalogCourse{}
	for rows.Next() {
		var m models.CatalogCourse
		var year, semester int
		if err := rows.Scan(&m.ID, &m.Code, &m.Title, &m.Credit, &year, &semester, &m.Category); err != nil {
			return nil, err
		}
		m.Term = termName(year, semester)
		m.Placeholder = isSlotPlaceholder(m.Code)
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) CatalogCourseByID(ctx context.Context, id string) (*models.CatalogCourse, error) {
	var m models.CatalogCourse
	var year, semester int
	err := s.DB.QueryRowContext(ctx, `
		SELECT id, code, title, credit, year_no, semester_no, category
		FROM course_catalog WHERE id = ?`, id).
		Scan(&m.ID, &m.Code, &m.Title, &m.Credit, &year, &semester, &m.Category)
	if err != nil {
		return nil, mapErr(err)
	}
	m.Term = termName(year, semester)
	m.Placeholder = isSlotPlaceholder(m.Code)
	return &m, nil
}

// ---------- students ----------

func (s *Store) CreateStudent(ctx context.Context, no, registration, name string, email *string, sessionID string) (*models.Student, error) {
	id := newID()
	var reg any
	if registration != "" {
		reg = registration
	}
	if _, err := s.DB.ExecContext(ctx, `
		INSERT INTO students (id, student_no, registration_no, full_name, email, session_id) VALUES (?,?,?,?,?,?)`,
		id, no, reg, name, email, sessionID); err != nil {
		return nil, mapErr(err)
	}
	return s.StudentByID(ctx, id)
}

const studentCols = `st.id, st.student_no, st.registration_no, st.full_name, st.email, st.session_id, ses.name, st.user_id, st.created_at`

func scanStudent(row *sql.Row) (*models.Student, error) {
	var m models.Student
	err := row.Scan(&m.ID, &m.StudentNo, &m.RegistrationNo, &m.FullName, &m.Email, &m.SessionID, &m.Session, &m.UserID, &m.CreatedAt)
	if err != nil {
		return nil, mapErr(err)
	}
	return &m, nil
}

func (s *Store) ListStudents(ctx context.Context, q, sessionID string) ([]models.Student, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT `+studentCols+`
		FROM students st JOIN academic_sessions ses ON ses.id = st.session_id
		WHERE (? = '' OR st.full_name LIKE CONCAT('%',?,'%') OR st.student_no LIKE CONCAT('%',?,'%'))
		  AND (? = '' OR st.session_id = ?)
		ORDER BY st.full_name LIMIT 500`, q, q, q, sessionID, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Student{}
	for rows.Next() {
		var m models.Student
		if err := rows.Scan(&m.ID, &m.StudentNo, &m.RegistrationNo, &m.FullName, &m.Email, &m.SessionID, &m.Session, &m.UserID, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) StudentByID(ctx context.Context, id string) (*models.Student, error) {
	return scanStudent(s.DB.QueryRowContext(ctx, `
		SELECT `+studentCols+` FROM students st
		JOIN academic_sessions ses ON ses.id = st.session_id WHERE st.id = ?`, id))
}

func (s *Store) StudentByUserID(ctx context.Context, userID string) (*models.Student, error) {
	return scanStudent(s.DB.QueryRowContext(ctx, `
		SELECT `+studentCols+` FROM students st
		JOIN academic_sessions ses ON ses.id = st.session_id WHERE st.user_id = ?`, userID))
}

// LinkStudentUser links a portal account to a student record that has none.
// Re-pointing a record that already belongs to an account would hand that
// student's results to someone else, so it is refused.
func (s *Store) LinkStudentUser(ctx context.Context, studentID, userID string) error {
	st, err := s.StudentByID(ctx, studentID)
	if err != nil {
		return err
	}
	if st.UserID != nil && *st.UserID == userID {
		return nil
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE students SET user_id = ? WHERE id = ? AND user_id IS NULL`, userID, studentID)
	if err != nil {
		return mapErr(err) // the account is linked to another record: unique key
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: this student record is already linked to another account", ErrState)
	}
	return nil
}

// AccountDuties counts what ties an account to examiner work: appointments
// still waiting for its mark, and courses it teaches.
func (s *Store) AccountDuties(ctx context.Context, userID string) (pending, teaching int, err error) {
	err = s.DB.QueryRowContext(ctx, `
		SELECT (SELECT COUNT(*) FROM script_assignments sa
		        WHERE sa.evaluator_id = ?
		          AND NOT EXISTS(SELECT 1 FROM marks m WHERE m.script_id = sa.script_id AND m.slot = sa.slot)
		          AND (SELECT status FROM scripts WHERE id = sa.script_id) <> 'RESOLVED'),
		       (SELECT COUNT(*) FROM courses WHERE instructor_id = ?)`, userID, userID).Scan(&pending, &teaching)
	return pending, teaching, err
}

// ---------- courses ----------

// CreateCourse copies a catalogue entry into a session. Marks stay out of 100.
func (s *Store) CreateCourse(ctx context.Context, catalogID, sessionID string, instructor *string) (*models.Course, error) {
	cat, err := s.CatalogCourseByID(ctx, catalogID)
	if err != nil {
		return nil, err
	}
	if cat.Placeholder {
		return nil, fmt.Errorf("%w: %s is an optional slot, not a course; pick one of the courses listed under it", ErrInvalid, cat.Code)
	}
	id := newID()
	if _, err := s.DB.ExecContext(ctx, `
		INSERT INTO courses (id, code, title, credit, catalog_id, session_id, max_marks, pass_marks, instructor_id)
		VALUES (?,?,?,?,?,?,100,40,?)`, id, cat.Code, cat.Title, cat.Credit, cat.ID, sessionID, instructor); err != nil {
		if err = mapErr(err); errors.Is(err, ErrConflict) {
			return nil, fmt.Errorf("%w: %s is already a course in this session", ErrConflict, cat.Code)
		}
		return nil, err
	}
	return s.CourseByID(ctx, id)
}

func (s *Store) ListCourses(ctx context.Context, sessionID string) ([]models.Course, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT c.id, c.code, c.title, c.credit, c.session_id, ses.name, c.max_marks, c.pass_marks,
		       u.full_name, c.instructor_id, c.is_active, c.created_at,
		       (SELECT COUNT(*) FROM scripts sc WHERE sc.course_id = c.id)
		FROM courses c
		JOIN academic_sessions ses ON ses.id = c.session_id
		LEFT JOIN users u ON u.id = c.instructor_id
		WHERE (? = '' OR c.session_id = ?)
		ORDER BY c.code`, sessionID, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Course{}
	for rows.Next() {
		var m models.Course
		if err := rows.Scan(&m.ID, &m.Code, &m.Title, &m.Credit, &m.SessionID, &m.Session, &m.MaxMarks, &m.PassMarks,
			&m.Instructor, &m.InstructorID, &m.IsActive, &m.CreatedAt, &m.ScriptCount); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetCourseInstructor appoints (or clears, with nil) the teacher of a course.
func (s *Store) SetCourseInstructor(ctx context.Context, id string, instructor *string) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE courses SET instructor_id = ? WHERE id = ?`, instructor, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := s.CourseByID(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// CourseByID loads one course.
func (s *Store) CourseByID(ctx context.Context, id string) (*models.Course, error) {
	var m models.Course
	err := s.DB.QueryRowContext(ctx, `
		SELECT id, code, title, credit, session_id, max_marks, pass_marks, instructor_id, is_active, created_at
		FROM courses WHERE id = ?`, id).
		Scan(&m.ID, &m.Code, &m.Title, &m.Credit, &m.SessionID, &m.MaxMarks, &m.PassMarks, &m.InstructorID, &m.IsActive, &m.CreatedAt)
	if err != nil {
		return nil, mapErr(err)
	}
	return &m, nil
}

// UnclaimedStudent matches a student ID against a registration number when an
// administrator creates a STUDENT account. Mismatched pairs and already-claimed
// records return ErrNotFound.
// ErrAmbiguous means a shortened identifier matched more than one record.
var ErrAmbiguous = errors.New("more than one student record matches")

func (s *Store) UnclaimedStudent(ctx context.Context, studentNo, registrationNo string) (*models.Student, error) {
	// Exact match first, then a suffixed match so an abbreviated number such as
	// "0301" also finds "MAT/2026/0301". A suffix that fits several records is
	// refused rather than guessed: guessing would hand one student's results to
	// another student's account.
	for _, suffix := range []bool{false, true} {
		found, err := s.matchStudents(ctx, studentNo, registrationNo, suffix)
		if err != nil {
			return nil, err
		}
		switch {
		case len(found) > 1:
			return nil, ErrAmbiguous
		case len(found) == 1 && found[0].UserID != nil:
			return &found[0], ErrConflict // the record already belongs to someone
		case len(found) == 1:
			return &found[0], nil
		}
	}
	return nil, ErrNotFound
}

func (s *Store) matchStudents(ctx context.Context, studentNo, registrationNo string, suffix bool) ([]models.Student, error) {
	noSQL, noArgs := identClause("st.student_no", studentNo, suffix)
	regSQL, regArgs := identClause("st.registration_no", registrationNo, suffix)
	rows, err := s.DB.QueryContext(ctx, `
		SELECT `+studentCols+` FROM students st
		JOIN academic_sessions ses ON ses.id = st.session_id
		WHERE `+noSQL+` AND `+regSQL+` LIMIT 2`, append(noArgs, regArgs...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Student
	for rows.Next() {
		var m models.Student
		if err := rows.Scan(&m.ID, &m.StudentNo, &m.RegistrationNo, &m.FullName, &m.Email, &m.SessionID, &m.Session, &m.UserID, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// identClause matches an identifier case-insensitively; with suffix, a
// numeric-only input also matches by trailing digits.
func identClause(col, input string, suffix bool) (string, []any) {
	in := strings.ToUpper(strings.TrimSpace(input))
	if in == "" {
		return col + " = ?", []any{""}
	}
	if !suffix {
		return "UPPER(" + col + ") = ?", []any{in}
	}
	for _, r := range in {
		if r < '0' || r > '9' {
			return "UPPER(" + col + ") = ?", []any{in}
		}
	}
	return "(UPPER(" + col + ") = ? OR " + col + " LIKE ?)", []any{in, "%" + in}
}

// ClaimStudent links a portal account only if the record is still unclaimed.
func (s *Store) ClaimStudent(ctx context.Context, studentID, userID string) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE students SET user_id = ? WHERE id = ? AND user_id IS NULL`, userID, studentID)
	if err != nil {
		return false, mapErr(err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ---------- deleting sessions, courses and students ----------
//
// Deleting one of these cascades in the database to its scripts and class
// tests. That is allowed for records entered by mistake, but never once
// marking has started: marks and results are examination records.
// The stored files of everything removed are returned so the caller can
// delete them too.

// scope: the scripts, class tests and answers a delete would take with it.
type deleteScope struct {
	scripts string // WHERE clause over scripts sc
	tests   string // WHERE clause over class_tests ct
	answers string // WHERE clause over class_test_submissions cs
	n       int    // how many times id is bound in each clause
}

var (
	sessionScope = deleteScope{
		scripts: `sc.course_id IN (SELECT id FROM courses WHERE session_id = ?) OR sc.student_id IN (SELECT id FROM students WHERE session_id = ?)`,
		tests:   `ct.course_id IN (SELECT id FROM courses WHERE session_id = ?)`,
		answers: `cs.test_id IN (SELECT ct.id FROM class_tests ct JOIN courses c ON c.id = ct.course_id WHERE c.session_id = ?) OR cs.student_id IN (SELECT id FROM students WHERE session_id = ?)`,
	}
	courseScope = deleteScope{
		scripts: `sc.course_id = ?`,
		tests:   `ct.course_id = ?`,
		answers: `cs.test_id IN (SELECT id FROM class_tests WHERE course_id = ?)`,
	}
	studentScope = deleteScope{
		scripts: `sc.student_id = ?`,
		tests:   `FALSE`,
		answers: `cs.student_id = ?`,
	}
)

func binds(clause, id string) []any {
	out := []any{}
	for i := 0; i < strings.Count(clause, "?"); i++ {
		out = append(out, id)
	}
	return out
}

func (s *Store) deleteScoped(ctx context.Context, table, id string, sc deleteScope) ([]string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var marked int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM scripts sc
		WHERE (`+sc.scripts+`)
		  AND (sc.status NOT IN ('REGISTERED', 'ASSIGNED')
		       OR EXISTS(SELECT 1 FROM marks m WHERE m.script_id = sc.id)
		       OR EXISTS(SELECT 1 FROM results r WHERE r.script_id = sc.id))`,
		binds(sc.scripts, id)...).Scan(&marked); err != nil {
		return nil, err
	}
	if marked > 0 {
		return nil, ErrHasRecords
	}

	keys := []string{}
	collect := func(q string, args []any) error {
		rows, err := tx.QueryContext(ctx, q, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var k sql.NullString
			if err := rows.Scan(&k); err != nil {
				return err
			}
			if k.Valid && k.String != "" {
				keys = append(keys, k.String)
			}
		}
		return rows.Err()
	}
	if err := collect(`SELECT sc.pdf_key FROM scripts sc WHERE `+sc.scripts, binds(sc.scripts, id)); err != nil {
		return nil, err
	}
	if err := collect(`SELECT ct.question_file_key FROM class_tests ct WHERE `+sc.tests, binds(sc.tests, id)); err != nil {
		return nil, err
	}
	if err := collect(`SELECT cs.answer_file_key FROM class_test_submissions cs WHERE `+sc.answers, binds(sc.answers, id)); err != nil {
		return nil, err
	}

	res, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = ?`, id)
	if err != nil {
		return nil, mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return keys, tx.Commit()
}

// DeleteSession removes a session with its courses, students, scripts and
// class tests, unless any of its scripts has been marked.
func (s *Store) DeleteSession(ctx context.Context, id string) ([]string, error) {
	return s.deleteScoped(ctx, "academic_sessions", id, sessionScope)
}

// DeleteCourse removes a course with its scripts and class tests, unless any
// of its scripts has been marked.
func (s *Store) DeleteCourse(ctx context.Context, id string) ([]string, error) {
	return s.deleteScoped(ctx, "courses", id, courseScope)
}

// DeleteStudent removes a student record with its scripts and class-test
// answers, unless any of its scripts has been marked. The portal account is
// left alone.
func (s *Store) DeleteStudent(ctx context.Context, id string) ([]string, error) {
	return s.deleteScoped(ctx, "students", id, studentScope)
}
