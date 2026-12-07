package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/istiyak/exam-evaluation/internal/models"
)

// ---------- class tests ----------

type NewClassTest struct {
	CourseID     string
	Title        string
	Instructions *string
	QuestionText *string
	ModelAnswer  *string
	TotalMarks   float64
	DueAt        *time.Time
	FileKey      *string
	FileType     *string
	FileBytes    *int64
	CreatedBy    string
}

func (s *Store) CreateClassTest(ctx context.Context, in NewClassTest) (*models.ClassTest, error) {
	id := newID()
	if _, err := s.DB.ExecContext(ctx, `
		INSERT INTO class_tests (id, course_id, title, instructions, question_text, question_file_key,
			question_file_type, question_file_bytes, model_answer, total_marks, due_at, created_by)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, in.CourseID, in.Title, in.Instructions, in.QuestionText, in.FileKey, in.FileType, in.FileBytes,
		in.ModelAnswer, in.TotalMarks, utcPtr(in.DueAt), nullIfEmpty(in.CreatedBy)); err != nil {
		return nil, mapErr(err)
	}
	return s.ClassTestByID(ctx, id)
}

func utcPtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC()
}

const classTestCols = `
	t.id, t.course_id, c.code, c.title, c.session_id, ses.name, t.title, t.instructions, t.question_text,
	t.question_file_key, t.question_file_type, t.model_answer, t.total_marks, t.due_at, t.status,
	t.results_published, u.full_name, t.created_at,
	(SELECT COUNT(*) FROM class_test_submissions s1 WHERE s1.test_id = t.id),
	(SELECT COUNT(*) FROM class_test_submissions s2 WHERE s2.test_id = t.id
	   AND (s2.teacher_score IS NOT NULL OR s2.ai_status = 'DONE'))`

const classTestFrom = `
	FROM class_tests t
	JOIN courses c ON c.id = t.course_id
	JOIN academic_sessions ses ON ses.id = c.session_id
	LEFT JOIN users u ON u.id = t.created_by`

func scanClassTest(row scannable) (*models.ClassTest, error) {
	var m models.ClassTest
	if err := row.Scan(&m.ID, &m.CourseID, &m.CourseCode, &m.CourseTitle, &m.SessionID, &m.Session, &m.Title,
		&m.Instructions, &m.QuestionText, &m.QuestionFileKey, &m.QuestionFileType, &m.ModelAnswer, &m.TotalMarks,
		&m.DueAt, &m.Status, &m.Published, &m.CreatedByName, &m.CreatedAt, &m.Submissions, &m.Evaluated); err != nil {
		return nil, mapErr(err)
	}
	m.HasQuestionFile = m.QuestionFileKey != nil
	return &m, nil
}

func (s *Store) ClassTestByID(ctx context.Context, id string) (*models.ClassTest, error) {
	return scanClassTest(s.DB.QueryRowContext(ctx, `SELECT `+classTestCols+classTestFrom+` WHERE t.id = ?`, id))
}

// ClassTestFilter narrows the listing. InstructorID limits it to courses that
// teacher runs; SessionID with VisibleOnly is the student view (no drafts).
type ClassTestFilter struct {
	InstructorID string
	CourseID     string
	SessionID    string
	VisibleOnly  bool
}

func (s *Store) ListClassTests(ctx context.Context, f ClassTestFilter) ([]models.ClassTest, error) {
	visible := 0
	if f.VisibleOnly {
		visible = 1
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+classTestCols+classTestFrom+`
		WHERE (? = '' OR c.instructor_id = ?)
		  AND (? = '' OR t.course_id = ?)
		  AND (? = '' OR c.session_id = ?)
		  AND (? = 0 OR t.status <> 'DRAFT')
		ORDER BY t.created_at DESC LIMIT 500`,
		f.InstructorID, f.InstructorID, f.CourseID, f.CourseID, f.SessionID, f.SessionID, visible)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ClassTest{}
	for rows.Next() {
		m, err := scanClassTest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

// ClassTestPatch carries optional changes; nil means "leave as is".
type ClassTestPatch struct {
	Title        *string
	Instructions *string
	QuestionText *string
	ModelAnswer  *string
	TotalMarks   *float64
	DueAt        *time.Time
	ClearDueAt   bool
	Status       *string
	Published    *bool
}

func (s *Store) UpdateClassTest(ctx context.Context, id string, p ClassTestPatch) error {
	sets := []string{}
	args := []any{}
	add := func(col string, v any) { sets = append(sets, col+" = ?"); args = append(args, v) }
	if p.Title != nil {
		add("title", *p.Title)
	}
	if p.Instructions != nil {
		add("instructions", emptyToNil(*p.Instructions))
	}
	if p.QuestionText != nil {
		add("question_text", emptyToNil(*p.QuestionText))
	}
	if p.ModelAnswer != nil {
		add("model_answer", emptyToNil(*p.ModelAnswer))
	}
	if p.TotalMarks != nil {
		add("total_marks", *p.TotalMarks)
	}
	if p.ClearDueAt {
		add("due_at", nil)
	} else if p.DueAt != nil {
		add("due_at", p.DueAt.UTC())
	}
	if p.Status != nil {
		add("status", *p.Status)
	}
	if p.Published != nil {
		add("results_published", *p.Published)
	}
	if len(sets) == 0 {
		_, err := s.ClassTestByID(ctx, id)
		return err
	}
	args = append(args, id)
	res, err := s.DB.ExecContext(ctx, `UPDATE class_tests SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		_, err := s.ClassTestByID(ctx, id)
		return err
	}
	return nil
}

// MaxMarkedScore is the highest mark already given on a test, used to stop the
// total being lowered below a mark that exists.
func (s *Store) MaxMarkedScore(ctx context.Context, testID string) (float64, error) {
	var v sql.NullFloat64
	err := s.DB.QueryRowContext(ctx, `
		SELECT GREATEST(COALESCE(MAX(teacher_score), 0), COALESCE(MAX(ai_score), 0))
		FROM class_test_submissions WHERE test_id = ?`, testID).Scan(&v)
	return v.Float64, err
}

// UnreviewedAI counts the answers of a test that must not be published as
// they stand: AI marks the AI itself flagged for a teacher's check (which
// includes answers that tried to talk the AI into a mark) with no teacher
// mark, and answers the AI is still marking.
func (s *Store) UnreviewedAI(ctx context.Context, testID string) (flagged, pending int, err error) {
	err = s.DB.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(ai_flagged = 1 AND ai_status = 'DONE' AND teacher_score IS NULL), 0),
		       COALESCE(SUM(ai_status = 'PENDING' AND teacher_score IS NULL), 0)
		FROM class_test_submissions WHERE test_id = ?`, testID).Scan(&flagged, &pending)
	return flagged, pending, err
}

func (s *Store) SetClassTestQuestionFile(ctx context.Context, id string, key, typ *string, size *int64) error {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE class_tests SET question_file_key = ?, question_file_type = ?, question_file_bytes = ? WHERE id = ?`,
		key, typ, size, id)
	return mapErr(err)
}

// DeleteClassTest removes a test and its submissions and returns the stored
// file keys so the caller can delete the objects.
func (s *Store) DeleteClassTest(ctx context.Context, id string) ([]string, error) {
	t, err := s.ClassTestByID(ctx, id)
	if err != nil {
		return nil, err
	}
	keys := []string{}
	if t.QuestionFileKey != nil {
		keys = append(keys, *t.QuestionFileKey)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT answer_file_key FROM class_test_submissions
		WHERE test_id = ? AND answer_file_key IS NOT NULL`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return nil, err
		}
		keys = append(keys, k)
	}
	rows.Close()
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM class_tests WHERE id = ?`, id); err != nil {
		return nil, mapErr(err)
	}
	return keys, nil
}

func emptyToNil(v string) any {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return v
}

// ---------- submissions ----------

type NewSubmission struct {
	TestID      string
	StudentID   string
	AnswerText  *string
	FileKey     *string
	FileType    *string
	FileBytes   *int64
	SubmittedBy string
}

// UpsertSubmission records an answer, replacing an earlier one from the same
// student. A replacement wipes the earlier marks, since they no longer apply.
// When the new answer carries no file the earlier file is kept. It returns the
// key of a file the new one replaced, for the caller to delete.
func (s *Store) UpsertSubmission(ctx context.Context, in NewSubmission) (*models.ClassSubmission, *string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()

	var id string
	var oldKey *string
	err = tx.QueryRowContext(ctx, `SELECT id, answer_file_key FROM class_test_submissions
		WHERE test_id = ? AND student_id = ? FOR UPDATE`, in.TestID, in.StudentID).Scan(&id, &oldKey)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		id = newID()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO class_test_submissions (id, test_id, student_id, answer_text, answer_file_key,
				answer_file_type, answer_file_bytes, submitted_by)
			VALUES (?,?,?,?,?,?,?,?)`,
			id, in.TestID, in.StudentID, in.AnswerText, in.FileKey, in.FileType, in.FileBytes,
			nullIfEmpty(in.SubmittedBy)); err != nil {
			return nil, nil, mapErr(err)
		}
		oldKey = nil
	case err != nil:
		return nil, nil, mapErr(err)
	default:
		fileSQL := ""
		args := []any{in.AnswerText, nullIfEmpty(in.SubmittedBy)}
		if in.FileKey != nil {
			fileSQL = ", answer_file_key = ?, answer_file_type = ?, answer_file_bytes = ?"
			args = append(args, in.FileKey, in.FileType, in.FileBytes)
		} else {
			oldKey = nil // the old file stays attached
		}
		args = append(args, id)
		if _, err := tx.ExecContext(ctx, `
			UPDATE class_test_submissions SET answer_text = ?, submitted_by = ?, submitted_at = NOW(6),
				ai_status = 'NONE', ai_score = NULL, ai_feedback = NULL, ai_flagged = 0, ai_error = NULL,
				ai_model = NULL, ai_evaluated_at = NULL,
				teacher_score = NULL, teacher_feedback = NULL, teacher_id = NULL, teacher_evaluated_at = NULL`+
			fileSQL+` WHERE id = ?`, args...); err != nil {
			return nil, nil, mapErr(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	sub, err := s.SubmissionByID(ctx, id)
	return sub, oldKey, err
}

const submissionCols = `
	s.id, s.test_id, s.student_id, st.student_no, st.full_name, s.answer_text, s.answer_file_key,
	s.answer_file_type, s.submitted_at, s.ai_status, s.ai_score, s.ai_feedback, s.ai_flagged, s.ai_error,
	s.ai_model, s.ai_evaluated_at, s.teacher_score, s.teacher_feedback, tu.full_name, s.teacher_evaluated_at`

const submissionFrom = `
	FROM class_test_submissions s
	JOIN students st ON st.id = s.student_id
	LEFT JOIN users tu ON tu.id = s.teacher_id`

func scanSubmission(row scannable) (*models.ClassSubmission, error) {
	var m models.ClassSubmission
	if err := row.Scan(&m.ID, &m.TestID, &m.StudentID, &m.StudentNo, &m.StudentName, &m.AnswerText,
		&m.AnswerFileKey, &m.AnswerFileType, &m.SubmittedAt, &m.AIStatus, &m.AIScore, &m.AIFeedback,
		&m.AIFlagged, &m.AIError, &m.AIModel, &m.AIEvaluatedAt, &m.TeacherScore, &m.TeacherFeedback,
		&m.TeacherName, &m.TeacherAt); err != nil {
		return nil, mapErr(err)
	}
	m.HasAnswerFile = m.AnswerFileKey != nil
	switch {
	case m.TeacherScore != nil:
		m.FinalScore, m.FinalSource = m.TeacherScore, "TEACHER"
	case m.AIStatus == "DONE" && m.AIScore != nil:
		m.FinalScore, m.FinalSource = m.AIScore, "AI"
	}
	return &m, nil
}

func (s *Store) SubmissionByID(ctx context.Context, id string) (*models.ClassSubmission, error) {
	return scanSubmission(s.DB.QueryRowContext(ctx, `SELECT `+submissionCols+submissionFrom+` WHERE s.id = ?`, id))
}

func (s *Store) SubmissionFor(ctx context.Context, testID, studentID string) (*models.ClassSubmission, error) {
	return scanSubmission(s.DB.QueryRowContext(ctx, `SELECT `+submissionCols+submissionFrom+`
		WHERE s.test_id = ? AND s.student_id = ?`, testID, studentID))
}

func (s *Store) ListSubmissions(ctx context.Context, testID string) ([]models.ClassSubmission, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+submissionCols+submissionFrom+`
		WHERE s.test_id = ? ORDER BY st.student_no`, testID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ClassSubmission{}
	for rows.Next() {
		m, err := scanSubmission(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

// SubmissionsAwaitingAI lists the submissions of a test the AI has not marked
// yet (or failed on); all=true includes ones it already marked.
func (s *Store) SubmissionsAwaitingAI(ctx context.Context, testID string, all bool) ([]string, error) {
	q := `SELECT id FROM class_test_submissions WHERE test_id = ? AND ai_status IN ('NONE','FAILED')`
	if all {
		q = `SELECT id FROM class_test_submissions WHERE test_id = ? AND ai_status <> 'PENDING'`
	}
	rows, err := s.DB.QueryContext(ctx, q, testID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// MarkAIPending flags a submission as queued for the AI. It returns the
// submission time it saw, which SaveAIResult checks so a mark for an answer the
// student has since replaced is thrown away.
func (s *Store) MarkAIPending(ctx context.Context, id string) (time.Time, error) {
	var at time.Time
	if err := s.DB.QueryRowContext(ctx, `SELECT submitted_at FROM class_test_submissions WHERE id = ?`, id).Scan(&at); err != nil {
		return at, mapErr(err)
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE class_test_submissions SET ai_status = 'PENDING', ai_error = NULL WHERE id = ?`, id)
	return at, mapErr(err)
}

func (s *Store) SaveAIResult(ctx context.Context, id string, seen time.Time, score float64, feedback string, flagged bool, model string) error {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE class_test_submissions SET ai_status = 'DONE', ai_score = ?, ai_feedback = ?, ai_flagged = ?,
			ai_error = NULL, ai_model = ?, ai_evaluated_at = NOW(6)
		WHERE id = ? AND submitted_at = ?`, score, feedback, flagged, model, id, seen)
	return mapErr(err)
}

func (s *Store) SaveAIFailure(ctx context.Context, id string, seen time.Time, msg string) error {
	if len(msg) > 480 {
		msg = msg[:480]
	}
	_, err := s.DB.ExecContext(ctx, `
		UPDATE class_test_submissions SET ai_status = 'FAILED', ai_error = ?
		WHERE id = ? AND submitted_at = ?`, msg, id, seen)
	return mapErr(err)
}

// ResetStuckAI clears submissions left PENDING by a server restart.
func (s *Store) ResetStuckAI(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE class_test_submissions SET ai_status = 'FAILED', ai_error = 'interrupted; run the AI again'
		WHERE ai_status = 'PENDING'`)
	return err
}

// GradeSubmission records (or, with a nil score, removes) the teacher's mark.
func (s *Store) GradeSubmission(ctx context.Context, id string, score *float64, feedback *string, teacherID string) error {
	var res sql.Result
	var err error
	if score == nil {
		res, err = s.DB.ExecContext(ctx, `
			UPDATE class_test_submissions SET teacher_score = NULL, teacher_feedback = NULL, teacher_id = NULL,
				teacher_evaluated_at = NULL WHERE id = ?`, id)
	} else {
		res, err = s.DB.ExecContext(ctx, `
			UPDATE class_test_submissions SET teacher_score = ?, teacher_feedback = ?, teacher_id = ?,
				teacher_evaluated_at = NOW(6) WHERE id = ?`, *score, feedback, nullIfEmpty(teacherID), id)
	}
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := s.SubmissionByID(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// StudentsOfSession lists the candidate records a class test in that session
// is open to (for the teacher's "upload on behalf" picker).
func (s *Store) StudentsOfSession(ctx context.Context, sessionID string) ([]models.Student, error) {
	return s.ListStudents(ctx, "", sessionID)
}
