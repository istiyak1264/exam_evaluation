package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"

	"github.com/istiyak/exam-evaluation/internal/auth"
	"github.com/istiyak/exam-evaluation/internal/models"
	"github.com/istiyak/exam-evaluation/internal/store"
)

// ---------- sessions ----------

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	out, err := s.DB.ListSessions(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": out})
}

type sessionReq struct {
	Name string `json:"name"`
}

func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var req sessionReq
	if !decode(w, r, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeErr(w, http.StatusUnprocessableEntity, "name is required")
		return
	}
	m, err := s.DB.CreateSession(r.Context(), req.Name)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	s.audit(r, "SESSION_CREATED", "session", m.ID, map[string]any{"name": m.Name})
	writeJSON(w, http.StatusCreated, m)
}

func (s *Server) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	keys, err := s.DB.DeleteSession(r.Context(), id)
	if err != nil {
		s.deleteErr(w, err, "session")
		return
	}
	s.deleteFiles(keys...)
	s.audit(r, "SESSION_DELETED", "session", id, map[string]any{"files_removed": len(keys)})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type activeReq struct {
	IsActive *bool `json:"is_active"`
}

func (s *Server) handlePatchSession(w http.ResponseWriter, r *http.Request) {
	var req activeReq
	if !decode(w, r, &req) {
		return
	}
	if req.IsActive == nil {
		writeErr(w, http.StatusUnprocessableEntity, "is_active is required")
		return
	}
	if err := s.DB.SetSessionActive(r.Context(), r.PathValue("id"), *req.IsActive); err != nil {
		mapStoreErr(w, err)
		return
	}
	s.audit(r, "SESSION_UPDATED", "session", r.PathValue("id"), map[string]any{"active": *req.IsActive})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- students ----------

func (s *Server) handleListStudents(w http.ResponseWriter, r *http.Request) {
	out, err := s.DB.ListStudents(r.Context(), r.URL.Query().Get("q"), r.URL.Query().Get("session_id"))
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"students": out})
}

type studentReq struct {
	StudentNo      string `json:"student_no"`
	RegistrationNo string `json:"registration_no"`
	FullName       string `json:"full_name"`
	Email          string `json:"email"`
	SessionID      string `json:"session_id"`
}

func (s *Server) handleCreateStudent(w http.ResponseWriter, r *http.Request) {
	var req studentReq
	if !decode(w, r, &req) {
		return
	}
	if req.StudentNo == "" || req.FullName == "" || req.SessionID == "" {
		writeErr(w, http.StatusUnprocessableEntity, "student_no, full_name and session_id are required")
		return
	}
	var email *string
	if e := strings.TrimSpace(req.Email); e != "" {
		email = &e
	}
	m, err := s.DB.CreateStudent(r.Context(), strings.TrimSpace(req.StudentNo), strings.TrimSpace(req.RegistrationNo), strings.TrimSpace(req.FullName), email, req.SessionID)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	s.audit(r, "STUDENT_CREATED", "student", m.ID, map[string]any{"student_no": m.StudentNo})
	writeJSON(w, http.StatusCreated, m)
}

type linkReq struct {
	UserID string `json:"user_id"`
}

func (s *Server) handleLinkStudentUser(w http.ResponseWriter, r *http.Request) {
	var req linkReq
	if !decode(w, r, &req) {
		return
	}
	if lu, err := s.DB.UserByID(r.Context(), req.UserID); err != nil || lu.Role != string(auth.RoleStudent) {
		writeErr(w, http.StatusUnprocessableEntity, "only a student account can be linked to a student record")
		return
	}
	if err := s.DB.LinkStudentUser(r.Context(), r.PathValue("id"), req.UserID); err != nil {
		mapStoreErr(w, err)
		return
	}
	s.audit(r, "STUDENT_LINKED", "student", r.PathValue("id"), map[string]any{"user_id": req.UserID})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteStudent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	keys, err := s.DB.DeleteStudent(r.Context(), id)
	if err != nil {
		s.deleteErr(w, err, "student")
		return
	}
	s.deleteFiles(keys...)
	s.audit(r, "STUDENT_DELETED", "student", id, map[string]any{"files_removed": len(keys)})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- course catalogue ----------

func (s *Server) handleListCourseCatalog(w http.ResponseWriter, r *http.Request) {
	out, err := s.DB.ListCourseCatalog(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"courses": out})
}

// ---------- courses ----------

func (s *Server) handleListCourses(w http.ResponseWriter, r *http.Request) {
	out, err := s.DB.ListCourses(r.Context(), r.URL.Query().Get("session_id"))
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"courses": out})
}

type courseReq struct {
	CatalogID    string `json:"catalog_id"`
	SessionID    string `json:"session_id"`
	InstructorID string `json:"instructor_id"`
}

func (s *Server) handleCreateCourse(w http.ResponseWriter, r *http.Request) {
	var req courseReq
	if !decode(w, r, &req) {
		return
	}
	if req.CatalogID == "" || req.SessionID == "" {
		writeErr(w, http.StatusUnprocessableEntity, "catalog_id and session_id are required")
		return
	}
	var instr *string
	if req.InstructorID != "" {
		if err := s.checkTeacherAccount(r, req.InstructorID); err != nil {
			writeErr(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		instr = &req.InstructorID
	}
	m, err := s.DB.CreateCourse(r.Context(), req.CatalogID, req.SessionID, instr)
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusConflict, publicDetail(err, store.ErrConflict, "that course is already in this session"))
		return
	}
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	s.audit(r, "COURSE_CREATED", "course", m.ID, map[string]any{"code": m.Code})
	writeJSON(w, http.StatusCreated, m)
}

func (s *Server) handleDeleteCourse(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	keys, err := s.DB.DeleteCourse(r.Context(), id)
	if err != nil {
		s.deleteErr(w, err, "course")
		return
	}
	s.deleteFiles(keys...)
	s.audit(r, "COURSE_DELETED", "course", id, map[string]any{"files_removed": len(keys)})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- users ----------

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	out, err := s.DB.ListUsers(r.Context(), r.URL.Query().Get("role"), r.URL.Query().Get("q"))
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": out})
}

type createUserReq struct {
	Email     string `json:"email"`
	FullName  string `json:"full_name"`
	Role      string `json:"role"`
	Password  string `json:"password"`
	StudentNo string `json:"student_no"`
	RegNo     string `json:"registration_no"`
}

func validRole(r string) bool {
	switch auth.Role(r) {
	case auth.RoleAdmin, auth.RoleEvaluator, auth.RoleStudent:
		return true
	}
	return false
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req createUserReq
	if !decode(w, r, &req) {
		return
	}
	req.Role = strings.ToUpper(strings.TrimSpace(req.Role))
	// Sign-in lower-cases and trims the email, so store it the same way.
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.FullName = strings.TrimSpace(req.FullName)
	if !validRole(req.Role) {
		writeErr(w, http.StatusUnprocessableEntity, "role must be ADMIN, EVALUATOR or STUDENT")
		return
	}
	if _, err := mail.ParseAddress(req.Email); err != nil || strings.ContainsAny(req.Email, " <>") || req.FullName == "" {
		writeErr(w, http.StatusUnprocessableEntity, "valid email and full_name are required")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	// A student account is created against a candidate record; the office
	// supplies the identifiers it issued.
	var candidate *models.Student
	if req.Role == string(auth.RoleStudent) && (req.StudentNo != "" || req.RegNo != "") {
		st, lerr := s.DB.UnclaimedStudent(r.Context(), req.StudentNo, req.RegNo)
		if lerr != nil {
			if errors.Is(lerr, store.ErrConflict) {
				writeErr(w, http.StatusConflict, "that student record already has an account")
				return
			}
			if errors.Is(lerr, store.ErrAmbiguous) {
				writeErr(w, http.StatusUnprocessableEntity,
					"more than one student record matches; enter the full student ID and registration number")
				return
			}
			writeErr(w, http.StatusUnprocessableEntity,
				"no student record matches that student ID and registration number")
			return
		}
		candidate = st
	}

	u, err := s.DB.CreateUser(r.Context(), req.Email, hash, req.FullName, req.Role)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	if candidate != nil {
		ok, cerr := s.DB.ClaimStudent(r.Context(), candidate.ID, u.ID)
		if cerr != nil || !ok {
			// Do not leave a half-made account behind.
			_ = s.DB.DeleteUser(r.Context(), u.ID)
			if cerr != nil {
				mapStoreErr(w, cerr)
				return
			}
			writeErr(w, http.StatusConflict, "that student record was claimed in the meantime")
			return
		}
	}
	s.audit(r, "USER_CREATED", "user", u.ID, map[string]any{"role": u.Role, "linked": candidate != nil})
	writeJSON(w, http.StatusCreated, u)
}

type patchUserReq struct {
	IsActive *bool   `json:"is_active"`
	Password *string `json:"password"`
	Role     *string `json:"role"`
}

func (s *Server) handlePatchUser(w http.ResponseWriter, r *http.Request) {
	var req patchUserReq
	if !decode(w, r, &req) {
		return
	}
	id := r.PathValue("id")
	cur, err := s.DB.UserByID(r.Context(), id)
	if err != nil {
		mapStoreErr(w, err)
		return
	}

	// Every check runs before anything is written, so a refused field cannot
	// leave the account half-changed (disabled, but with its old role, say).
	var role string
	if req.Role != nil {
		role = strings.ToUpper(strings.TrimSpace(*req.Role))
		if !validRole(role) {
			writeErr(w, http.StatusUnprocessableEntity, "role must be ADMIN, EVALUATOR or STUDENT")
			return
		}
	}
	var hash string
	if req.Password != nil {
		h, err := auth.HashPassword(*req.Password)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		hash = h
	}
	disabling := req.IsActive != nil && !*req.IsActive
	demoting := req.Role != nil && cur.Role == string(auth.RoleAdmin) && role != string(auth.RoleAdmin)
	if disabling {
		if me := userFrom(r.Context()); me != nil && me.ID == id {
			writeErr(w, http.StatusUnprocessableEntity, "you cannot disable the account you are signed in with")
			return
		}
	}
	if (disabling || demoting) && cur.Role == string(auth.RoleAdmin) {
		n, err := s.DB.CountActiveAdmins(r.Context(), id)
		if err != nil {
			mapStoreErr(w, err)
			return
		}
		if n == 0 {
			writeErr(w, http.StatusUnprocessableEntity, "this is the last active administrator — promote another first")
			return
		}
	}
	if req.Role != nil {
		if msg := s.roleChangeBlocked(r, cur, role); msg != "" {
			writeErr(w, http.StatusUnprocessableEntity, msg)
			return
		}
	}

	if req.IsActive != nil {
		if err := s.DB.SetUserActive(r.Context(), id, *req.IsActive); err != nil {
			mapStoreErr(w, err)
			return
		}
		s.audit(r, "USER_ACTIVE_SET", "user", id, map[string]any{"active": *req.IsActive})
	}
	if req.Role != nil && role != cur.Role {
		if err := s.DB.SetUserRole(r.Context(), id, role); err != nil {
			mapStoreErr(w, err)
			return
		}
		s.audit(r, "USER_ROLE_SET", "user", id, map[string]any{"role": role})
	}
	if req.Password != nil {
		if err := s.DB.SetPassword(r.Context(), id, hash); err != nil {
			mapStoreErr(w, err)
			return
		}
		s.audit(r, "USER_PASSWORD_RESET", "user", id, nil)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// roleChangeBlocked says why an account cannot take a new role, or "".
//
// A student account linked to a student record must not become an examiner
// or administrator: it could then be appointed to mark, or override, its own
// scripts. An examiner with marking still to do, or courses to teach, must
// not become a student: those duties would be stranded.
func (s *Server) roleChangeBlocked(r *http.Request, cur *models.User, role string) string {
	if cur.Role == role {
		return ""
	}
	if cur.Role == string(auth.RoleStudent) {
		if _, err := s.DB.StudentByUserID(r.Context(), cur.ID); err == nil {
			return "this account is linked to a student record, so it cannot become an examiner or administrator"
		}
	}
	if cur.Role == string(auth.RoleEvaluator) && role == string(auth.RoleAdmin) {
		// An administrator sees every student's name; an examiner who still
		// has scripts to mark would then be marking with the names in view.
		pending, _, err := s.DB.AccountDuties(r.Context(), cur.ID)
		if err != nil {
			return "could not check the account's duties"
		}
		if pending > 0 {
			return fmt.Sprintf("this examiner still has %d script(s) to mark; an administrator sees student names, so reassign them or wait until they are marked", pending)
		}
	}
	if role == string(auth.RoleStudent) {
		pending, teaching, err := s.DB.AccountDuties(r.Context(), cur.ID)
		if err != nil {
			return "could not check the account's duties"
		}
		if pending > 0 || teaching > 0 {
			return fmt.Sprintf("this account still has %d script(s) to mark and teaches %d course(s); reassign them first", pending, teaching)
		}
	}
	return ""
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if me := userFrom(r.Context()); me != nil && me.ID == id {
		writeErr(w, http.StatusUnprocessableEntity, "you cannot delete the account you are signed in with")
		return
	}
	u, err := s.DB.UserByID(r.Context(), id)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	if u.Role == string(auth.RoleAdmin) {
		n, err := s.DB.CountActiveAdmins(r.Context(), id)
		if err != nil {
			mapStoreErr(w, err)
			return
		}
		if n == 0 {
			writeErr(w, http.StatusUnprocessableEntity, "this is the last administrator")
			return
		}
	}
	if err := s.DB.DeleteUser(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrInUse) {
			writeErr(w, http.StatusConflict,
				"this account has marking history, so it can be disabled but not deleted")
			return
		}
		mapStoreErr(w, err)
		return
	}
	s.audit(r, "USER_DELETED", "user", id, map[string]any{"email": u.Email, "role": u.Role})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// deleteErr explains why a session, course or student could not be deleted.
func (s *Server) deleteErr(w http.ResponseWriter, err error, what string) {
	if errors.Is(err, store.ErrHasRecords) {
		writeErr(w, http.StatusConflict, "this "+what+" has marked scripts; examination records cannot be deleted")
		return
	}
	mapStoreErr(w, err)
}
