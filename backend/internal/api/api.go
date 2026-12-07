package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/istiyak/exam-evaluation/internal/ai"
	"github.com/istiyak/exam-evaluation/internal/auth"
	"github.com/istiyak/exam-evaluation/internal/config"
	"github.com/istiyak/exam-evaluation/internal/models"
	"github.com/istiyak/exam-evaluation/internal/storage"
	"github.com/istiyak/exam-evaluation/internal/store"
)

// Server carries dependencies for all handlers.
type Server struct {
	Cfg     *config.Config
	DB      *store.Store
	Tokens  *auth.Manager
	Files   storage.Store
	Log     *slog.Logger
	Limiter *loginLimiter
	// AI marks class-test answers; nil when AI marking is not configured.
	AI ai.Grader

	aiMu    sync.Mutex
	aiSlots chan struct{}
	aiWG    sync.WaitGroup
}

type ctxKey string

const (
	ctxUser   ctxKey = "user"
	ctxReqID  ctxKey = "reqid"
	ctxClaims ctxKey = "claims"
)

// Routes builds the mux.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.handleHealth)

	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/refresh", s.handleRefresh)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.Handle("GET /api/auth/me", s.authed(s.handleMe, ""))
	mux.Handle("POST /api/auth/password", s.authed(s.handleChangePassword, ""))

	// Administration: sessions, students, courses, people.
	mux.Handle("GET /api/sessions", s.authed(s.handleListSessions, auth.RoleAdmin))
	mux.Handle("POST /api/sessions", s.authed(s.handleCreateSession, auth.RoleAdmin))
	mux.Handle("PATCH /api/sessions/{id}", s.authed(s.handlePatchSession, auth.RoleAdmin))
	mux.Handle("DELETE /api/sessions/{id}", s.authed(s.handleDeleteSession, auth.RoleAdmin))

	mux.Handle("GET /api/course-catalog", s.authed(s.handleListCourseCatalog, auth.RoleAdmin, auth.RoleEvaluator))

	mux.Handle("GET /api/students", s.authed(s.handleListStudents, auth.RoleAdmin))
	mux.Handle("POST /api/students", s.authed(s.handleCreateStudent, auth.RoleAdmin))
	mux.Handle("POST /api/students/{id}/link-user", s.authed(s.handleLinkStudentUser, auth.RoleAdmin))
	mux.Handle("DELETE /api/students/{id}", s.authed(s.handleDeleteStudent, auth.RoleAdmin))

	mux.Handle("GET /api/courses", s.authed(s.handleListCourses, auth.RoleAdmin))
	mux.Handle("POST /api/courses", s.authed(s.handleCreateCourse, auth.RoleAdmin))
	mux.Handle("DELETE /api/courses/{id}", s.authed(s.handleDeleteCourse, auth.RoleAdmin))

	mux.Handle("GET /api/users", s.authed(s.handleListUsers, auth.RoleAdmin))
	mux.Handle("POST /api/users", s.authed(s.handleCreateUser, auth.RoleAdmin))
	mux.Handle("PATCH /api/users/{id}", s.authed(s.handlePatchUser, auth.RoleAdmin))
	mux.Handle("DELETE /api/users/{id}", s.authed(s.handleDeleteUser, auth.RoleAdmin))

	// Script registration and appointment.
	mux.Handle("GET /api/scripts", s.authed(s.handleListScripts, auth.RoleAdmin))
	mux.Handle("POST /api/scripts", s.authed(s.handleRegisterScript, auth.RoleAdmin))
	mux.Handle("GET /api/scripts/{id}", s.authed(s.handleGetScript, auth.RoleAdmin, auth.RoleEvaluator))
	mux.Handle("POST /api/scripts/{id}/assign", s.authed(s.handleAssignPair, auth.RoleAdmin))
	mux.Handle("POST /api/scripts/{id}/assign-third", s.authed(s.handleAssignThird, auth.RoleAdmin))
	mux.Handle("POST /api/scripts/{id}/pdf-token", s.authed(s.handlePDFToken, ""))
	mux.HandleFunc("GET /api/scripts/{id}/pdf", s.handlePDF)

	// Marks.
	mux.Handle("POST /api/scripts/{id}/marks", s.authed(s.handleSubmitMark, auth.RoleEvaluator))
	mux.Handle("GET /api/queue", s.authed(s.handleQueue, auth.RoleEvaluator))
	mux.Handle("POST /api/scripts/{id}/override", s.authed(s.handleOverride, auth.RoleAdmin))

	// Retrieval.
	mux.Handle("GET /api/results", s.authed(s.handleSearch, auth.RoleAdmin, auth.RoleEvaluator))
	mux.Handle("GET /api/results/mine", s.authed(s.handleMyResults, auth.RoleStudent))

	// Class tests: set by the course teacher, answered by students, marked by AI and/or the teacher.
	mux.Handle("PATCH /api/courses/{id}", s.authed(s.handlePatchCourse, auth.RoleAdmin))
	mux.Handle("GET /api/class-tests", s.authed(s.handleListClassTests, ""))
	mux.Handle("GET /api/class-tests/courses", s.authed(s.handleTeachingCourses, auth.RoleAdmin, auth.RoleEvaluator))
	mux.Handle("POST /api/class-tests", s.authed(s.handleCreateClassTest, auth.RoleAdmin, auth.RoleEvaluator))
	mux.Handle("GET /api/class-tests/{id}", s.authed(s.handleGetClassTest, ""))
	mux.Handle("PATCH /api/class-tests/{id}", s.authed(s.handlePatchClassTest, auth.RoleAdmin, auth.RoleEvaluator))
	mux.Handle("DELETE /api/class-tests/{id}", s.authed(s.handleDeleteClassTest, auth.RoleAdmin, auth.RoleEvaluator))
	mux.Handle("POST /api/class-tests/{id}/question", s.authed(s.handleSetQuestionFile, auth.RoleAdmin, auth.RoleEvaluator))
	mux.Handle("DELETE /api/class-tests/{id}/question", s.authed(s.handleDeleteQuestionFile, auth.RoleAdmin, auth.RoleEvaluator))
	mux.Handle("POST /api/class-tests/{id}/question-token", s.authed(s.handleQuestionFileToken, ""))
	mux.Handle("POST /api/class-tests/{id}/submissions", s.authed(s.handleSubmitAnswer, ""))
	mux.Handle("POST /api/class-tests/{id}/ai-evaluate", s.authed(s.handleAIEvaluateTest, auth.RoleAdmin, auth.RoleEvaluator))
	mux.Handle("POST /api/class-submissions/{id}/grade", s.authed(s.handleGradeSubmission, auth.RoleAdmin, auth.RoleEvaluator))
	mux.Handle("POST /api/class-submissions/{id}/ai-evaluate", s.authed(s.handleAIEvaluateSubmission, auth.RoleAdmin, auth.RoleEvaluator))
	mux.Handle("POST /api/class-submissions/{id}/file-token", s.authed(s.handleAnswerFileToken, ""))
	mux.HandleFunc("GET /api/class-files", s.handleClassFile)

	mux.Handle("GET /api/admin/stats", s.authed(s.handleStats, auth.RoleAdmin))
	mux.Handle("GET /api/admin/audit", s.authed(s.handleAudit, auth.RoleAdmin))
	mux.Handle("DELETE /api/admin/audit", s.authed(s.handleClearAudit, auth.RoleAdmin))
	mux.Handle("GET /api/export/results.csv", s.authed(s.handleExportCSV, auth.RoleAdmin))

	// Anything else gets a plain JSON 404 instead of the framework's own text
	// page, which would name the server software.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "not found")
	})

	return s.chain(mux)
}

func (s *Server) chain(h http.Handler) http.Handler {
	return s.recoverer(s.requestID(s.cors(s.securityHeaders(s.logRequests(h)))))
}

// ---------- context helpers ----------

func userFrom(ctx context.Context) *models.User {
	u, _ := ctx.Value(ctxUser).(*models.User)
	return u
}

func claimsFrom(ctx context.Context) *auth.Claims {
	c, _ := ctx.Value(ctxClaims).(*auth.Claims)
	return c
}

// ---------- responses ----------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

type errBody struct {
	Error string `json:"error"`
	Field string `json:"field,omitempty"`
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errBody{Error: msg})
}

// mapStoreErr turns store sentinels into statuses without leaking SQL detail.
func mapStoreErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, http.StatusNotFound, "not found")
	case errors.Is(err, store.ErrForbidden):
		writeErr(w, http.StatusForbidden, "not assigned to this script")
	case errors.Is(err, store.ErrConflict):
		writeErr(w, http.StatusConflict, "conflict: already exists")
	case errors.Is(err, store.ErrState):
		writeErr(w, http.StatusConflict, publicDetail(err, store.ErrState, "this cannot be done in the record's current state"))
	case errors.Is(err, store.ErrInvalid):
		writeErr(w, http.StatusUnprocessableEntity, publicDetail(err, store.ErrInvalid, "invalid input"))
	default:
		writeErr(w, http.StatusInternalServerError, "internal error")
	}
}

// publicDetail returns the explanation a store error carries after its
// sentinel ("<sentinel>: <detail>"), written for users, or fallback.
func publicDetail(err, sentinel error, fallback string) string {
	if d, ok := strings.CutPrefix(err.Error(), sentinel.Error()+": "); ok && d != "" {
		return d
	}
	return fallback
}

// decode reads a JSON body. A body that does not decode gets one generic
// answer: the decoder's own message would name its internals and the
// server-side field names.
func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeErr(w, http.StatusRequestEntityTooLarge, "request body too large")
			return false
		}
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

func intParam(r *http.Request, name string, def int) int {
	if v := r.URL.Query().Get(name); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func nowPtr() *time.Time { t := time.Now(); return &t }
