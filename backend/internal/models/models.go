// Package models contains API-facing row types.
package models

import "time"

type User struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	FullName  string    `json:"full_name"`
	Role      string    `json:"role"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

type Session struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

// CatalogCourse is one entry of the fixed university curriculum.
type CatalogCourse struct {
	ID       string  `json:"id"`
	Code     string  `json:"code"`
	Title    string  `json:"title"`
	Credit   float64 `json:"credit"`
	Term     string  `json:"term"`
	Category string  `json:"category"`
	// Placeholder marks an optional slot ("OPTIONAL-I"): it names where an
	// elective goes in the syllabus and cannot itself be added to a session.
	Placeholder bool `json:"placeholder"`
}

type Student struct {
	ID             string    `json:"id"`
	StudentNo      string    `json:"student_no"`
	RegistrationNo *string   `json:"registration_no,omitempty"`
	FullName       string    `json:"full_name"`
	Email          *string   `json:"email,omitempty"`
	SessionID      string    `json:"session_id"`
	Session        string    `json:"session,omitempty"`
	UserID         *string   `json:"user_id,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

type Course struct {
	ID           string    `json:"id"`
	Code         string    `json:"code"`
	Title        string    `json:"title"`
	Credit       float64   `json:"credit"`
	SessionID    string    `json:"session_id"`
	Session      string    `json:"session,omitempty"`
	MaxMarks     float64   `json:"max_marks"`
	PassMarks    float64   `json:"pass_marks"`
	Instructor   *string   `json:"instructor_name,omitempty"`
	InstructorID *string   `json:"instructor_id,omitempty"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	ScriptCount  int       `json:"script_count"`
}

// Mark is one evaluator's submission. Slot hides which examiner is which.
type Mark struct {
	Slot          string    `json:"slot"`
	Score         float64   `json:"score"`
	Comment       *string   `json:"comment,omitempty"`
	EvaluatorName string    `json:"evaluator_name,omitempty"`
	SubmittedAt   time.Time `json:"submitted_at"`
}

// ScriptBlind is what an evaluator sees: no student identity, only the code.
type ScriptBlind struct {
	ID          string    `json:"id"`
	Code        string    `json:"script_code"`
	Status      string    `json:"status"`
	CourseCode  string    `json:"course_code"`
	CourseTitle string    `json:"course_title"`
	MaxMarks    float64   `json:"max_marks"`
	PageCount   *int      `json:"page_count,omitempty"`
	MySlot      string    `json:"my_slot"`
	Marks       []Mark    `json:"marks"`
	FinalMarks  *float64  `json:"final_marks,omitempty"`
	AssignedAt  time.Time `json:"assigned_at"`
}

// Script is the full staff/admin view including the identity unmasking.
type Script struct {
	ID             string     `json:"id"`
	Code           string     `json:"script_code"`
	Status         string     `json:"status"`
	CourseID       string     `json:"course_id"`
	CourseCode     string     `json:"course_code"`
	CourseTitle    string     `json:"course_title"`
	MaxMarks       float64    `json:"max_marks"`
	StudentID      string     `json:"student_id"`
	StudentNo      string     `json:"student_no"`
	StudentName    string     `json:"student_name"`
	RegistrationNo *string    `json:"registration_no,omitempty"`
	SessionName    string     `json:"session"`
	PageCount      *int       `json:"page_count,omitempty"`
	PDFBytes       int64      `json:"-"` // storage detail, not shown anywhere
	Marks          []Mark     `json:"marks"`
	FinalMarks     *float64   `json:"final_marks,omitempty"`
	Gap            *float64   `json:"gap,omitempty"`
	Method         *string    `json:"method,omitempty"`
	RegisteredAt   time.Time  `json:"registered_at"`
	ResolvedAt     *time.Time `json:"resolved_at,omitempty"`
}

// ResultRow powers the search screen and the student portal.
type ResultRow struct {
	ScriptID     string     `json:"script_id"`
	Code         string     `json:"script_code"`
	StudentID    string     `json:"student_id,omitempty"`
	StudentNo    string     `json:"student_no,omitempty"`
	StudentName  string     `json:"student_name,omitempty"`
	Session      string     `json:"session"`
	CourseCode   string     `json:"course_code"`
	CourseTitle  string     `json:"course_title"`
	Status       string     `json:"status"`
	FinalMarks   *float64   `json:"final_marks,omitempty"`
	Grade        *string    `json:"grade,omitempty"`
	Passed       *bool      `json:"passed,omitempty"`
	Marks        []Mark     `json:"marks,omitempty"`
	Revealed     bool       `json:"revealed,omitempty"`
	ResolvedAt   *time.Time `json:"resolved_at,omitempty"`
	RegisteredAt time.Time  `json:"registered_at"`
}

type AuditEntry struct {
	ID        int64     `json:"id"`
	ActorName *string   `json:"actor_name"`
	ActorRole *string   `json:"actor_role"`
	Action    string    `json:"action"`
	Entity    string    `json:"entity"`
	EntityID  *string   `json:"entity_id"`
	Meta      any       `json:"meta"`
	CreatedAt time.Time `json:"created_at"`
}

type Stats struct {
	Scripts   map[string]int `json:"scripts_by_status"`
	Users     map[string]int `json:"users_by_role"`
	Resolved  int            `json:"results_resolved"`
	ThirdRate float64        `json:"third_review_rate"`
	Averages  float64        `json:"average_final_marks"`
	// Chart data for the dashboard.
	Grades  map[string]int `json:"grades"`             // grade letter -> results
	Methods map[string]int `json:"methods"`            // how each result was reached
	Passed  int            `json:"passed"`             // results at or above the pass mark
	Failed  int            `json:"failed"`             // results below it
	Spread  []int          `json:"score_distribution"` // results per 10-mark band, 0-9 … 90-100
	Courses []CourseStat   `json:"courses"`
}

// CourseStat is one course's progress on the dashboard.
type CourseStat struct {
	Code     string   `json:"code"`
	Title    string   `json:"title"`
	Scripts  int      `json:"scripts"`
	Resolved int      `json:"resolved"`
	Average  *float64 `json:"average_final_marks"`
}

// ClassTest is a short test a course teacher sets and marks.
type ClassTest struct {
	ID               string     `json:"id"`
	CourseID         string     `json:"course_id,omitempty"`
	CourseCode       string     `json:"course_code"`
	CourseTitle      string     `json:"course_title"`
	SessionID        string     `json:"session_id,omitempty"`
	Session          string     `json:"session"`
	Title            string     `json:"title"`
	Instructions     *string    `json:"instructions,omitempty"`
	QuestionText     *string    `json:"question_text,omitempty"`
	HasQuestionFile  bool       `json:"has_question_file"`
	QuestionFileType *string    `json:"question_file_type,omitempty"`
	ModelAnswer      *string    `json:"model_answer,omitempty"`
	TotalMarks       float64    `json:"total_marks"`
	DueAt            *time.Time `json:"due_at,omitempty"`
	Status           string     `json:"status"`
	Published        bool       `json:"results_published"`
	CreatedByName    *string    `json:"created_by_name,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	Submissions      int        `json:"submission_count"`
	Evaluated        int        `json:"evaluated_count"`
	// Student view only.
	MySubmission *ClassSubmission `json:"my_submission,omitempty"`

	QuestionFileKey *string `json:"-"`
}

// ClassSubmission is one student's answer and its marks.
type ClassSubmission struct {
	ID              string     `json:"id"`
	TestID          string     `json:"test_id,omitempty"`
	StudentID       string     `json:"student_id,omitempty"`
	StudentNo       string     `json:"student_no,omitempty"`
	StudentName     string     `json:"student_name,omitempty"`
	AnswerText      *string    `json:"answer_text,omitempty"`
	HasAnswerFile   bool       `json:"has_answer_file"`
	AnswerFileType  *string    `json:"answer_file_type,omitempty"`
	SubmittedAt     time.Time  `json:"submitted_at"`
	AIStatus        string     `json:"ai_status,omitempty"`
	AIScore         *float64   `json:"ai_score,omitempty"`
	AIFeedback      *string    `json:"ai_feedback,omitempty"`
	AIFlagged       bool       `json:"ai_flagged,omitempty"`
	AIError         *string    `json:"ai_error,omitempty"`
	AIModel         *string    `json:"-"` // which AI service marked it stays server-side
	AIEvaluatedAt   *time.Time `json:"ai_evaluated_at,omitempty"`
	TeacherScore    *float64   `json:"teacher_score,omitempty"`
	TeacherFeedback *string    `json:"teacher_feedback,omitempty"`
	TeacherName     *string    `json:"teacher_name,omitempty"`
	TeacherAt       *time.Time `json:"teacher_evaluated_at,omitempty"`
	// FinalScore is the teacher's mark when there is one, otherwise the AI's.
	FinalScore  *float64 `json:"final_score,omitempty"`
	FinalSource string   `json:"final_source,omitempty"` // TEACHER | AI | ""

	AnswerFileKey *string `json:"-"`
}
