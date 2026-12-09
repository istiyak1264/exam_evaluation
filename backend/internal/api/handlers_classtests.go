package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/istiyak/exam-evaluation/internal/ai"
	"github.com/istiyak/exam-evaluation/internal/auth"
	"github.com/istiyak/exam-evaluation/internal/models"
	"github.com/istiyak/exam-evaluation/internal/store"
)

// Class tests: a course teacher (the course's appointed instructor, or an
// administrator) sets a test, students answer it online, and each answer is
// marked by AI, by the teacher, or both. The teacher's mark, when given,
// replaces the AI's. Students see marks only once the teacher publishes them.

var errNotTeacher = errors.New("you are not the teacher of this course")

// aiWorkers bounds how many AI marking calls run at once.
const aiWorkers = 4

// answerSubmitLimit is how many times a student may submit one test per
// limiter window (a minute).
const answerSubmitLimit = 5

func (s *Server) aiSlotsChan() chan struct{} {
	s.aiMu.Lock()
	defer s.aiMu.Unlock()
	if s.aiSlots == nil {
		s.aiSlots = make(chan struct{}, aiWorkers)
	}
	return s.aiSlots
}

func (s *Server) aiEnabled() bool { return s.AI != nil }

// ---------- access ----------

// manageableTest loads a test the signed-in user may run: any test for an
// administrator, or a test on a course an evaluator teaches.
func (s *Server) manageableTest(r *http.Request, id string) (*models.ClassTest, error) {
	t, err := s.DB.ClassTestByID(r.Context(), id)
	if err != nil {
		return nil, err
	}
	if err := s.canTeach(r, t.CourseID); err != nil {
		return nil, err
	}
	return t, nil
}

func (s *Server) canTeach(r *http.Request, courseID string) error {
	u := userFrom(r.Context())
	if u.Role == string(auth.RoleAdmin) {
		return nil
	}
	if u.Role != string(auth.RoleEvaluator) {
		return errNotTeacher
	}
	c, err := s.DB.CourseByID(r.Context(), courseID)
	if err != nil {
		return err
	}
	if c.InstructorID == nil || *c.InstructorID != u.ID {
		return errNotTeacher
	}
	return nil
}

// studentTest loads a test the signed-in student may see: a non-draft test on
// a course of their own session.
func (s *Server) studentTest(r *http.Request, id string) (*models.ClassTest, *models.Student, error) {
	st, err := s.mustStudentUser(r)
	if err != nil {
		return nil, nil, errNoStudentRecord
	}
	t, err := s.DB.ClassTestByID(r.Context(), id)
	if err != nil {
		return nil, nil, err
	}
	if t.Status == "DRAFT" || t.SessionID != st.SessionID {
		return nil, nil, store.ErrNotFound
	}
	return t, st, nil
}

var errNoStudentRecord = errors.New("no student record linked to this account")

func classErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNotTeacher):
		writeErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, errNoStudentRecord):
		writeErr(w, http.StatusNotFound, err.Error())
	default:
		mapStoreErr(w, err)
	}
}

// ---------- uploads ----------

var allowedClassFileTypes = map[string]string{
	"application/pdf": "pdf",
	"image/png":       "png",
	"image/jpeg":      "jpg",
	"image/webp":      "webp",
	"image/gif":       "gif",
}

type classUpload struct {
	data []byte
	typ  string
	ext  string
}

// readClassFile reads an optional upload field and checks it is a PDF or an
// image by its content, not its name. A missing field returns (nil, nil).
func (s *Server) readClassFile(r *http.Request, field string) (*classUpload, error) {
	f, _, err := r.FormFile(field)
	if errors.Is(err, http.ErrMissingFile) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the uploaded file")
	}
	defer f.Close()
	max := s.classFileMax()
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, fmt.Errorf("could not read the uploaded file")
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("file is larger than %d MB", max>>20)
	}
	if len(data) == 0 {
		return nil, nil
	}
	typ := http.DetectContentType(data)
	if bytes.HasPrefix(data, []byte("%PDF-")) {
		typ = "application/pdf"
	}
	ext, ok := allowedClassFileTypes[typ]
	if !ok {
		return nil, fmt.Errorf("upload a PDF or an image (PNG, JPEG, WebP or GIF)")
	}
	return &classUpload{data: data, typ: typ, ext: ext}, nil
}

func (s *Server) classFileMax() int64 {
	if s.Cfg.ClassFileMaxB > 0 {
		return s.Cfg.ClassFileMaxB
	}
	return 15 << 20
}

func (s *Server) parseClassForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, s.classFileMax()*2+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "upload too large or malformed")
		return false
	}
	return true
}

func (s *Server) storeClassFile(ctx context.Context, prefix string, up *classUpload) (string, error) {
	key := path.Join("class-tests", prefix, uuid.NewString()+"."+up.ext)
	if err := s.Files.Put(ctx, key, bytes.NewReader(up.data), int64(len(up.data)), up.typ); err != nil {
		return "", err
	}
	return key, nil
}

func (s *Server) deleteFiles(keys ...string) {
	for _, k := range keys {
		if k == "" {
			continue
		}
		if err := s.Files.Delete(context.Background(), k); err != nil {
			s.log().Warn("could not delete stored file", "key", k, "err", err)
		}
	}
}

func optText(v string) *string {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	return &v
}

func parseMarks(v string) (float64, error) {
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil || math.IsNaN(f) || f <= 0 || f > 1000 {
		return 0, errors.New("total marks must be a number between 0 and 1000")
	}
	return math.Round(f*100) / 100, nil
}

// parseDue accepts RFC 3339 or the browser's datetime-local value, which is
// read as Bangladesh Standard Time (UTC+6) when it carries no offset.
func parseDue(v string) (*time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return &t, nil
	}
	bst := time.FixedZone("BST", 6*60*60)
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05"} {
		if t, err := time.ParseInLocation(layout, v, bst); err == nil {
			return &t, nil
		}
	}
	return nil, errors.New("due date is not a valid date and time")
}

// ---------- tests ----------

func (s *Server) handleListClassTests(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r.Context())
	var f store.ClassTestFilter
	f.CourseID = r.URL.Query().Get("course_id")
	switch auth.Role(u.Role) {
	case auth.RoleEvaluator:
		f.InstructorID = u.ID
	case auth.RoleStudent:
		st, err := s.mustStudentUser(r)
		if err != nil {
			writeErr(w, http.StatusNotFound, errNoStudentRecord.Error())
			return
		}
		f.SessionID, f.VisibleOnly = st.SessionID, true
	}
	tests, err := s.DB.ListClassTests(r.Context(), f)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	if u.Role == string(auth.RoleStudent) {
		st, _ := s.mustStudentUser(r)
		for i := range tests {
			redactTestForStudent(&tests[i])
			sub, err := s.DB.SubmissionFor(r.Context(), tests[i].ID, st.ID)
			if err == nil {
				redactSubmissionForStudent(sub, tests[i].Published)
				tests[i].MySubmission = sub
			} else if !errors.Is(err, store.ErrNotFound) {
				mapStoreErr(w, err)
				return
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tests": tests, "ai_enabled": s.aiEnabled()})
}

// handleTeachingCourses lists the courses the signed-in user can set tests for.
func (s *Server) handleTeachingCourses(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r.Context())
	all, err := s.DB.ListCourses(r.Context(), r.URL.Query().Get("session_id"))
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	out := []models.Course{}
	for _, c := range all {
		if u.Role == string(auth.RoleAdmin) || (c.InstructorID != nil && *c.InstructorID == u.ID) {
			out = append(out, c)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"courses": teachingView(out), "ai_enabled": s.aiEnabled()})
}

func (s *Server) handleCreateClassTest(w http.ResponseWriter, r *http.Request) {
	if !s.parseClassForm(w, r) {
		return
	}
	courseID := strings.TrimSpace(r.FormValue("course_id"))
	title := strings.TrimSpace(r.FormValue("title"))
	if courseID == "" || title == "" {
		writeErr(w, http.StatusUnprocessableEntity, "course and title are required")
		return
	}
	if len(title) > 200 {
		writeErr(w, http.StatusUnprocessableEntity, "title is too long")
		return
	}
	if err := s.canTeach(r, courseID); err != nil {
		classErr(w, err)
		return
	}
	total, err := parseMarks(r.FormValue("total_marks"))
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	due, err := parseDue(r.FormValue("due_at"))
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	question := optText(r.FormValue("question_text"))
	up, err := s.readClassFile(r, "file")
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if question == nil && up == nil {
		writeErr(w, http.StatusUnprocessableEntity, "type the question or upload the question paper")
		return
	}
	in := store.NewClassTest{
		CourseID: courseID, Title: title, Instructions: optText(r.FormValue("instructions")),
		QuestionText: question, ModelAnswer: optText(r.FormValue("model_answer")),
		TotalMarks: total, DueAt: due, CreatedBy: userFrom(r.Context()).ID,
	}
	if up != nil {
		key, err := s.storeClassFile(r.Context(), "questions", up)
		if err != nil {
			s.log().Error("storage put failed", "err", err)
			writeErr(w, http.StatusInternalServerError, "could not store the question paper")
			return
		}
		size := int64(len(up.data))
		in.FileKey, in.FileType, in.FileBytes = &key, &up.typ, &size
	}
	t, err := s.DB.CreateClassTest(r.Context(), in)
	if err != nil {
		if in.FileKey != nil {
			s.deleteFiles(*in.FileKey)
		}
		mapStoreErr(w, err)
		return
	}
	s.audit(r, "CLASS_TEST_CREATED", "class_test", t.ID, map[string]any{"course": t.CourseCode, "title": t.Title})
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) handleGetClassTest(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	u := userFrom(r.Context())
	if u.Role == string(auth.RoleStudent) {
		t, st, err := s.studentTest(r, id)
		if err != nil {
			classErr(w, err)
			return
		}
		redactTestForStudent(t)
		if sub, err := s.DB.SubmissionFor(r.Context(), t.ID, st.ID); err == nil {
			redactSubmissionForStudent(sub, t.Published)
			t.MySubmission = sub
		} else if !errors.Is(err, store.ErrNotFound) {
			mapStoreErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"test": t, "can_submit": canStudentSubmit(t)})
		return
	}
	t, err := s.manageableTest(r, id)
	if err != nil {
		classErr(w, err)
		return
	}
	subs, err := s.DB.ListSubmissions(r.Context(), t.ID)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	students, err := s.DB.StudentsOfSession(r.Context(), t.SessionID)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"test": t, "submissions": subs, "students": rosterView(students), "ai_enabled": s.aiEnabled(),
	})
}

type patchClassTestReq struct {
	Title        *string  `json:"title"`
	Instructions *string  `json:"instructions"`
	QuestionText *string  `json:"question_text"`
	ModelAnswer  *string  `json:"model_answer"`
	TotalMarks   *float64 `json:"total_marks"`
	DueAt        *string  `json:"due_at"`
	Status       *string  `json:"status"`
	Published    *bool    `json:"results_published"`
}

func (s *Server) handlePatchClassTest(w http.ResponseWriter, r *http.Request) {
	t, err := s.manageableTest(r, r.PathValue("id"))
	if err != nil {
		classErr(w, err)
		return
	}
	var req patchClassTestReq
	if !decode(w, r, &req) {
		return
	}
	p := store.ClassTestPatch{
		Instructions: req.Instructions, QuestionText: req.QuestionText, ModelAnswer: req.ModelAnswer,
		Published: req.Published,
	}
	if req.Title != nil {
		v := strings.TrimSpace(*req.Title)
		if v == "" || len(v) > 200 {
			writeErr(w, http.StatusUnprocessableEntity, "title is required (at most 200 characters)")
			return
		}
		p.Title = &v
	}
	if req.QuestionText != nil && strings.TrimSpace(*req.QuestionText) == "" && !t.HasQuestionFile {
		writeErr(w, http.StatusUnprocessableEntity, "a test needs a typed question or a question paper")
		return
	}
	if req.TotalMarks != nil {
		v, err := parseMarks(strconv.FormatFloat(*req.TotalMarks, 'f', -1, 64))
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		highest, err := s.DB.MaxMarkedScore(r.Context(), t.ID)
		if err != nil {
			mapStoreErr(w, err)
			return
		}
		if v < highest {
			writeErr(w, http.StatusUnprocessableEntity,
				fmt.Sprintf("a submission is already marked %s; total marks cannot go below that", trimZero(highest)))
			return
		}
		p.TotalMarks = &v
	}
	if req.DueAt != nil {
		due, err := parseDue(*req.DueAt)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		if due == nil {
			p.ClearDueAt = true
		} else {
			p.DueAt = due
		}
	}
	if req.Published != nil && *req.Published && !t.Published {
		// AI marks go to students only once a teacher has checked the ones the
		// AI was unsure of; otherwise an answer that tricked the AI would be
		// published with the mark it talked the AI into.
		flagged, pending, err := s.DB.UnreviewedAI(r.Context(), t.ID)
		if err != nil {
			mapStoreErr(w, err)
			return
		}
		switch {
		case flagged > 0:
			writeErr(w, http.StatusConflict, fmt.Sprintf(
				"%d answer(s) were flagged by the AI for a teacher check; give them your own mark before publishing", flagged))
			return
		case pending > 0:
			writeErr(w, http.StatusConflict, fmt.Sprintf(
				"the AI is still marking %d answer(s); publish once it has finished", pending))
			return
		}
	}
	if req.Status != nil {
		st := strings.ToUpper(strings.TrimSpace(*req.Status))
		if st != "DRAFT" && st != "OPEN" && st != "CLOSED" {
			writeErr(w, http.StatusUnprocessableEntity, "status must be DRAFT, OPEN or CLOSED")
			return
		}
		p.Status = &st
	}
	if err := s.DB.UpdateClassTest(r.Context(), t.ID, p); err != nil {
		mapStoreErr(w, err)
		return
	}
	meta := map[string]any{}
	if p.Status != nil {
		meta["status"] = *p.Status
	}
	if p.Published != nil {
		meta["published"] = *p.Published
	}
	s.audit(r, "CLASS_TEST_UPDATED", "class_test", t.ID, meta)
	out, err := s.DB.ClassTestByID(r.Context(), t.ID)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDeleteClassTest(w http.ResponseWriter, r *http.Request) {
	t, err := s.manageableTest(r, r.PathValue("id"))
	if err != nil {
		classErr(w, err)
		return
	}
	keys, err := s.DB.DeleteClassTest(r.Context(), t.ID)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	s.deleteFiles(keys...)
	s.audit(r, "CLASS_TEST_DELETED", "class_test", t.ID, map[string]any{"title": t.Title})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleSetQuestionFile replaces the question paper.
func (s *Server) handleSetQuestionFile(w http.ResponseWriter, r *http.Request) {
	t, err := s.manageableTest(r, r.PathValue("id"))
	if err != nil {
		classErr(w, err)
		return
	}
	if !s.parseClassForm(w, r) {
		return
	}
	up, err := s.readClassFile(r, "file")
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if up == nil {
		writeErr(w, http.StatusUnprocessableEntity, "attach the question paper in field 'file'")
		return
	}
	key, err := s.storeClassFile(r.Context(), "questions", up)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not store the question paper")
		return
	}
	size := int64(len(up.data))
	if err := s.DB.SetClassTestQuestionFile(r.Context(), t.ID, &key, &up.typ, &size); err != nil {
		s.deleteFiles(key)
		mapStoreErr(w, err)
		return
	}
	if t.QuestionFileKey != nil {
		s.deleteFiles(*t.QuestionFileKey)
	}
	s.audit(r, "CLASS_TEST_QUESTION_UPLOADED", "class_test", t.ID, map[string]any{"bytes": size})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteQuestionFile(w http.ResponseWriter, r *http.Request) {
	t, err := s.manageableTest(r, r.PathValue("id"))
	if err != nil {
		classErr(w, err)
		return
	}
	if t.QuestionText == nil {
		writeErr(w, http.StatusUnprocessableEntity, "type the question before removing the question paper")
		return
	}
	if err := s.DB.SetClassTestQuestionFile(r.Context(), t.ID, nil, nil, nil); err != nil {
		mapStoreErr(w, err)
		return
	}
	if t.QuestionFileKey != nil {
		s.deleteFiles(*t.QuestionFileKey)
	}
	s.audit(r, "CLASS_TEST_QUESTION_REMOVED", "class_test", t.ID, nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- submissions ----------

func canStudentSubmit(t *models.ClassTest) bool {
	// Once results are out, a new answer would silently wipe a published mark.
	return t.Status == "OPEN" && !t.Published && (t.DueAt == nil || time.Now().Before(*t.DueAt))
}

// handleSubmitAnswer takes a student's own answer, or a teacher's upload of a
// student's paper script (with student_id).
func (s *Server) handleSubmitAnswer(w http.ResponseWriter, r *http.Request) {
	if !s.parseClassForm(w, r) {
		return
	}
	u := userFrom(r.Context())
	id := r.PathValue("id")
	var t *models.ClassTest
	var studentID string
	if u.Role == string(auth.RoleStudent) {
		test, st, err := s.studentTest(r, id)
		if err != nil {
			classErr(w, err)
			return
		}
		if !canStudentSubmit(test) {
			writeErr(w, http.StatusConflict, "this class test is not accepting answers")
			return
		}
		// Each answer is sent to the AI; endless resubmission would burn the quota.
		if !s.Limiter.allowLimit("submit|"+u.ID+"|"+test.ID, answerSubmitLimit) {
			writeErr(w, http.StatusTooManyRequests, "you are resubmitting too quickly; wait a minute and try again")
			return
		}
		t, studentID = test, st.ID
	} else {
		test, err := s.manageableTest(r, id)
		if err != nil {
			classErr(w, err)
			return
		}
		studentID = strings.TrimSpace(r.FormValue("student_id"))
		st, err := s.DB.StudentByID(r.Context(), studentID)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, "choose the student this script belongs to")
			return
		}
		if st.SessionID != test.SessionID {
			writeErr(w, http.StatusUnprocessableEntity, "that student is not in this course's session")
			return
		}
		t = test
	}

	text := optText(r.FormValue("answer_text"))
	if text != nil && len(*text) > 200_000 {
		writeErr(w, http.StatusUnprocessableEntity, "the typed answer is too long")
		return
	}
	up, err := s.readClassFile(r, "file")
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if text == nil && up == nil {
		writeErr(w, http.StatusUnprocessableEntity, "type an answer or attach your answer script")
		return
	}
	in := store.NewSubmission{TestID: t.ID, StudentID: studentID, AnswerText: text, SubmittedBy: u.ID}
	if up != nil {
		key, err := s.storeClassFile(r.Context(), "answers", up)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "could not store the answer script")
			return
		}
		size := int64(len(up.data))
		in.FileKey, in.FileType, in.FileBytes = &key, &up.typ, &size
	}
	sub, oldKey, err := s.DB.UpsertSubmission(r.Context(), in)
	if err != nil {
		if in.FileKey != nil {
			s.deleteFiles(*in.FileKey)
		}
		mapStoreErr(w, err)
		return
	}
	if oldKey != nil {
		s.deleteFiles(*oldKey)
	}
	s.audit(r, "CLASS_TEST_ANSWER_SUBMITTED", "class_test", t.ID, map[string]any{
		"submission": sub.ID, "student": studentID, "file": up != nil,
	})
	// Marked by AI as soon as it arrives, when AI marking is configured.
	if s.aiEnabled() {
		s.queueAI(sub.ID)
		sub.AIStatus = "PENDING"
	}
	if u.Role == string(auth.RoleStudent) {
		redactSubmissionForStudent(sub, t.Published)
	}
	writeJSON(w, http.StatusCreated, sub)
}

// submissionForTeacher loads a submission whose test the user may run.
func (s *Server) submissionForTeacher(r *http.Request, id string) (*models.ClassSubmission, *models.ClassTest, error) {
	sub, err := s.DB.SubmissionByID(r.Context(), id)
	if err != nil {
		return nil, nil, err
	}
	t, err := s.manageableTest(r, sub.TestID)
	if err != nil {
		return nil, nil, err
	}
	return sub, t, nil
}

type gradeReq struct {
	Score    *float64 `json:"score"`
	Feedback string   `json:"feedback"`
	Clear    bool     `json:"clear"`
}

// handleGradeSubmission records the teacher's own mark, which overrides the AI's.
func (s *Server) handleGradeSubmission(w http.ResponseWriter, r *http.Request) {
	sub, t, err := s.submissionForTeacher(r, r.PathValue("id"))
	if err != nil {
		classErr(w, err)
		return
	}
	var req gradeReq
	if !decode(w, r, &req) {
		return
	}
	if req.Clear {
		if err := s.DB.GradeSubmission(r.Context(), sub.ID, nil, nil, ""); err != nil {
			mapStoreErr(w, err)
			return
		}
		s.audit(r, "CLASS_TEST_MARK_CLEARED", "class_test", t.ID, map[string]any{"submission": sub.ID})
	} else {
		if req.Score == nil || math.IsNaN(*req.Score) || *req.Score < 0 || *req.Score > t.TotalMarks {
			writeErr(w, http.StatusUnprocessableEntity,
				fmt.Sprintf("score must be between 0 and %s", trimZero(t.TotalMarks)))
			return
		}
		score := math.Round(*req.Score*100) / 100
		if err := s.DB.GradeSubmission(r.Context(), sub.ID, &score, optText(req.Feedback), userFrom(r.Context()).ID); err != nil {
			mapStoreErr(w, err)
			return
		}
		s.audit(r, "CLASS_TEST_MARKED", "class_test", t.ID, map[string]any{"submission": sub.ID, "score": score})
	}
	out, err := s.DB.SubmissionByID(r.Context(), sub.ID)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAIEvaluateSubmission(w http.ResponseWriter, r *http.Request) {
	if !s.aiEnabled() {
		writeErr(w, http.StatusServiceUnavailable, "AI marking is not configured on this server")
		return
	}
	sub, t, err := s.submissionForTeacher(r, r.PathValue("id"))
	if err != nil {
		classErr(w, err)
		return
	}
	if sub.AIStatus == "PENDING" {
		writeErr(w, http.StatusConflict, "the AI is already marking this answer")
		return
	}
	if !s.allowAI(r) {
		writeErr(w, http.StatusTooManyRequests, "too many AI marking requests; wait a minute")
		return
	}
	s.queueAI(sub.ID)
	s.audit(r, "CLASS_TEST_AI_REQUESTED", "class_test", t.ID, map[string]any{"submission": sub.ID})
	writeJSON(w, http.StatusAccepted, map[string]any{"queued": 1})
}

type aiAllReq struct {
	All bool `json:"all"`
}

// handleAIEvaluateTest queues every answer the AI has not marked yet (or all of
// them with {"all": true}).
func (s *Server) handleAIEvaluateTest(w http.ResponseWriter, r *http.Request) {
	if !s.aiEnabled() {
		writeErr(w, http.StatusServiceUnavailable, "AI marking is not configured on this server")
		return
	}
	t, err := s.manageableTest(r, r.PathValue("id"))
	if err != nil {
		classErr(w, err)
		return
	}
	var req aiAllReq
	if err := decodeQuiet(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	if !s.allowAI(r) {
		writeErr(w, http.StatusTooManyRequests, "too many AI marking requests; wait a minute")
		return
	}
	ids, err := s.DB.SubmissionsAwaitingAI(r.Context(), t.ID, req.All)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	for _, id := range ids {
		s.queueAI(id)
	}
	s.audit(r, "CLASS_TEST_AI_REQUESTED", "class_test", t.ID, map[string]any{"count": len(ids), "all": req.All})
	writeJSON(w, http.StatusAccepted, map[string]any{"queued": len(ids)})
}

// ---------- AI marking ----------

// aiRequestLimit caps a teacher's AI marking requests per limiter window (a
// minute): each one can send a whole class's answers to a paid service.
const aiRequestLimit = 10

func (s *Server) allowAI(r *http.Request) bool {
	return s.Limiter.allowLimit("ai|"+userFrom(r.Context()).ID, aiRequestLimit)
}

// queueAI marks a submission pending and runs the AI in the background, at most
// aiWorkers at a time. The teacher's page polls for the result.
func (s *Server) queueAI(subID string) {
	seen, err := s.DB.MarkAIPending(context.Background(), subID)
	if err != nil {
		s.log().Error("ai queue failed", "submission", subID, "err", err)
		return
	}
	slots := s.aiSlotsChan()
	s.aiWG.Add(1)
	go func() {
		defer s.aiWG.Done()
		slots <- struct{}{}
		defer func() { <-slots }()
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
		defer cancel()
		res, err := s.gradeSubmission(ctx, subID)
		if err != nil {
			s.log().Warn("ai marking failed", "submission", subID, "err", err)
			_ = s.DB.SaveAIFailure(context.Background(), subID, seen, aiPublicError(err))
			return
		}
		if err := s.DB.SaveAIResult(context.Background(), subID, seen, res.Score, aiFeedback(res), res.NeedsReview, res.Model); err != nil {
			s.log().Error("ai result not saved", "submission", subID, "err", err)
			return
		}
		s.DB.Audit(context.Background(), "", "", "CLASS_TEST_AI_MARKED", "class_submission", subID,
			map[string]any{"score": res.Score, "flagged": res.NeedsReview, "model": res.Model})
	}()
}

// WaitForAI blocks until queued AI work finishes (used by tests and shutdown).
func (s *Server) WaitForAI() { s.aiWG.Wait() }

// aiPublicError is what the teacher is told when AI marking fails. The full
// error (the provider's reply, its addresses and request ids) goes to the
// server log only; the page gets a plain reason.
func aiPublicError(err error) string {
	switch msg := err.Error(); msg {
	case "a stored file is missing", "could not read a stored file":
		return "The AI could not mark this answer: " + msg + ". Ask the student to submit again, or mark it yourself."
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "The AI took too long to mark this answer. Try again, or mark it yourself."
	}
	if why := ai.Explain(err); why != "" {
		return "The AI service could not mark this answer: " + why + ". Try again later, or mark it yourself."
	}
	return "The AI service could not mark this answer. Try again later, or mark it yourself."
}

func aiFeedback(r *ai.Result) string {
	if r.NeedsReview && r.ReviewReason != "" {
		return r.Feedback + "\n\n[Teacher check suggested: " + r.ReviewReason + "]"
	}
	return r.Feedback
}

func (s *Server) gradeSubmission(ctx context.Context, subID string) (*ai.Result, error) {
	sub, err := s.DB.SubmissionByID(ctx, subID)
	if err != nil {
		return nil, err
	}
	t, err := s.DB.ClassTestByID(ctx, sub.TestID)
	if err != nil {
		return nil, err
	}
	in := ai.Input{
		CourseCode: t.CourseCode, CourseTitle: t.CourseTitle, TestTitle: t.Title,
		Instructions: deref(t.Instructions), Question: deref(t.QuestionText),
		ModelAnswer: deref(t.ModelAnswer), TotalMarks: t.TotalMarks, AnswerText: deref(sub.AnswerText),
	}
	if t.QuestionFileKey != nil {
		if in.QuestionFile, err = s.loadAttachment(ctx, *t.QuestionFileKey, deref(t.QuestionFileType)); err != nil {
			return nil, err
		}
	}
	if sub.AnswerFileKey != nil {
		if in.AnswerFile, err = s.loadAttachment(ctx, *sub.AnswerFileKey, deref(sub.AnswerFileType)); err != nil {
			return nil, err
		}
	}
	return s.AI.Grade(ctx, in)
}

func (s *Server) loadAttachment(ctx context.Context, key, typ string) (*ai.Attachment, error) {
	f, err := s.Files.Open(ctx, key)
	if err != nil {
		return nil, errors.New("a stored file is missing")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, s.classFileMax()+1))
	if err != nil {
		return nil, errors.New("could not read a stored file")
	}
	return &ai.Attachment{MediaType: typ, Data: data}, nil
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// ---------- redaction ----------

func redactTestForStudent(t *models.ClassTest) {
	t.ModelAnswer = nil
	t.CreatedByName = nil
	t.CourseID, t.SessionID = "", ""
	t.Submissions, t.Evaluated = 0, 0
}

// redactSubmissionForStudent hides marks until the teacher publishes them, and
// always hides AI internals. Once published the student sees the final mark and
// the feedback that goes with it.
func redactSubmissionForStudent(sub *models.ClassSubmission, published bool) {
	// An AI mark the AI flagged for a teacher's check is never shown on its
	// own, even after publishing (an answer marked after results went out).
	unchecked := sub.FinalSource == "AI" && sub.AIFlagged
	sub.AIError, sub.AIModel, sub.AIFlagged, sub.AIEvaluatedAt = nil, nil, false, nil
	sub.TeacherName = nil
	// Their own answer needs no internal ids, and how it is being marked is
	// the teacher's business.
	sub.TestID, sub.StudentID, sub.StudentNo, sub.StudentName = "", "", "", ""
	sub.AIStatus = ""
	if !published || unchecked {
		sub.AIScore, sub.AIFeedback = nil, nil
		sub.TeacherScore, sub.TeacherFeedback, sub.TeacherAt = nil, nil, nil
		sub.FinalScore, sub.FinalSource = nil, ""
		return
	}
	if sub.FinalSource == "TEACHER" {
		sub.AIScore = nil
		if sub.TeacherFeedback != nil {
			sub.AIFeedback = nil
		}
	}
	if sub.AIFeedback != nil {
		// The review note is for the teacher, not the student.
		if i := strings.Index(*sub.AIFeedback, "\n\n[Teacher check suggested:"); i >= 0 {
			v := (*sub.AIFeedback)[:i]
			sub.AIFeedback = &v
		}
	}
}

// ---------- files ----------

func (s *Server) handleQuestionFileToken(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	u := userFrom(r.Context())
	var t *models.ClassTest
	var err error
	if u.Role == string(auth.RoleStudent) {
		t, _, err = s.studentTest(r, id)
	} else {
		t, err = s.manageableTest(r, id)
	}
	if err != nil {
		classErr(w, err)
		return
	}
	if !t.HasQuestionFile {
		writeErr(w, http.StatusNotFound, "this test has no question paper")
		return
	}
	s.writeFileToken(w, u.ID, "q:"+t.ID)
}

func (s *Server) handleAnswerFileToken(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	u := userFrom(r.Context())
	sub, err := s.DB.SubmissionByID(r.Context(), id)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	if u.Role == string(auth.RoleStudent) {
		st, err := s.mustStudentUser(r)
		if err != nil || st.ID != sub.StudentID {
			writeErr(w, http.StatusForbidden, "not your answer")
			return
		}
	} else if _, err := s.manageableTest(r, sub.TestID); err != nil {
		classErr(w, err)
		return
	}
	if !sub.HasAnswerFile {
		writeErr(w, http.StatusNotFound, "this answer has no attached script")
		return
	}
	s.writeFileToken(w, u.ID, "a:"+sub.ID)
}

func (s *Server) writeFileToken(w http.ResponseWriter, userID, resource string) {
	tok, err := s.Tokens.FileToken(userID, resource)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not sign token")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"url": "/api/class-files?t=" + url.QueryEscape(tok), "expires_in": 600,
	})
}

// handleClassFile streams a question paper or answer script, authorised by a
// short-lived token minted after the access check above.
func (s *Server) handleClassFile(w http.ResponseWriter, r *http.Request) {
	claims, err := s.Tokens.Parse(r.URL.Query().Get("t"), auth.PurposeFile)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "invalid or expired document token")
		return
	}
	u, err := s.DB.UserByID(r.Context(), claims.UserID)
	if err != nil || !u.IsActive {
		writeErr(w, http.StatusUnauthorized, "account inactive")
		return
	}
	kind, id, _ := strings.Cut(claims.ScriptID, ":")
	// Access is checked again now, not only when the link was issued: in the
	// link's ten minutes a teacher may lose the course, or a test go back to
	// draft.
	r = r.WithContext(contextWith(r.Context(), ctxUser, u))
	student := u.Role == string(auth.RoleStudent)
	var key, typ *string
	switch kind {
	case "q":
		var t *models.ClassTest
		if student {
			t, _, err = s.studentTest(r, id)
		} else {
			t, err = s.manageableTest(r, id)
		}
		if err != nil {
			classErr(w, err)
			return
		}
		key, typ = t.QuestionFileKey, t.QuestionFileType
	case "a":
		sub, err := s.DB.SubmissionByID(r.Context(), id)
		if err != nil {
			mapStoreErr(w, err)
			return
		}
		if student {
			st, err := s.mustStudentUser(r)
			if err != nil || st.ID != sub.StudentID {
				writeErr(w, http.StatusForbidden, "not your answer")
				return
			}
		} else if _, err := s.manageableTest(r, sub.TestID); err != nil {
			classErr(w, err)
			return
		}
		key, typ = sub.AnswerFileKey, sub.AnswerFileType
	default:
		writeErr(w, http.StatusForbidden, "bad document token")
		return
	}
	if key == nil {
		writeErr(w, http.StatusNotFound, "file not found")
		return
	}
	f, err := s.Files.Open(r.Context(), *key)
	if err != nil {
		if os.IsNotExist(err) {
			writeErr(w, http.StatusNotFound, "file missing")
			return
		}
		writeErr(w, http.StatusInternalServerError, "could not read file")
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", deref(typ))
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
	if seeker, ok := f.(io.ReadSeeker); ok {
		http.ServeContent(w, r, "", time.Time{}, seeker)
		return
	}
	_, _ = io.Copy(w, f)
}

// ---------- course teachers ----------

type courseTeacherReq struct {
	InstructorID *string `json:"instructor_id"`
}

// handlePatchCourse appoints the course teacher (an active evaluator or
// administrator), or clears it with an empty id.
func (s *Server) handlePatchCourse(w http.ResponseWriter, r *http.Request) {
	var req courseTeacherReq
	if !decode(w, r, &req) {
		return
	}
	id := r.PathValue("id")
	var instr *string
	if req.InstructorID != nil && strings.TrimSpace(*req.InstructorID) != "" {
		v := strings.TrimSpace(*req.InstructorID)
		if err := s.checkTeacherAccount(r, v); err != nil {
			writeErr(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		instr = &v
	}
	if err := s.DB.SetCourseInstructor(r.Context(), id, instr); err != nil {
		mapStoreErr(w, err)
		return
	}
	s.audit(r, "COURSE_TEACHER_SET", "course", id, map[string]any{"instructor_id": deref(instr)})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) checkTeacherAccount(r *http.Request, userID string) error {
	u, err := s.DB.UserByID(r.Context(), userID)
	if err != nil {
		return errors.New("teacher account not found")
	}
	if !u.IsActive || (u.Role != string(auth.RoleEvaluator) && u.Role != string(auth.RoleAdmin)) {
		return errors.New("the teacher must be an active examiner or administrator account")
	}
	return nil
}
