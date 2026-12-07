package api

import (
	"github.com/istiyak/exam-evaluation/internal/auth"
	"net/http"
	"strconv"
)

func trimZero(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	out, err := s.DB.Stats(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	out, err := s.DB.ListAudit(r.Context(), r.URL.Query().Get("entity"), r.URL.Query().Get("entity_id"), intParam(r, "limit", 200))
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": out})
}

// handleClearAudit clears the whole audit trail (admin only). The purge is
// itself recorded as the first entry of the new trail, with who did it and how
// many entries went, so clearing the log never goes unnoticed.
//
// The admin must type their password again: a stolen session token, or a
// browser left signed in, is not enough to wipe the trail. Attempts are rate
// limited, and a refused attempt is itself recorded.
func (s *Server) handleClearAudit(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r.Context())
	var req struct {
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Password == "" {
		writeErr(w, http.StatusUnprocessableEntity, "enter your password to purge the audit trail")
		return
	}
	if !s.Limiter.allowLimit("purge|"+u.ID, purgeAttempts) {
		writeErr(w, http.StatusTooManyRequests, "too many attempts, wait a minute")
		return
	}
	row, err := s.DB.UserByEmail(r.Context(), u.Email)
	if err != nil || !auth.CheckPassword(row.PasswordHash, req.Password) {
		s.log().Warn("audit purge refused: wrong password", "by", u.ID)
		s.audit(r, "AUDIT_PURGE_REFUSED", "audit", "", map[string]any{"reason": "wrong password"})
		// 403, not 401: the session is valid, only the password was wrong.
		writeErr(w, http.StatusForbidden, "password incorrect")
		return
	}
	n, err := s.DB.PurgeAudit(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	s.log().Warn("audit trail purged", "by", userFrom(r.Context()).ID, "entries", n)
	s.audit(r, "AUDIT_PURGED", "audit", "", map[string]any{"entries": n})
	writeJSON(w, http.StatusOK, map[string]any{"cleared": n})
}

// purgeAttempts is how many purge password attempts an admin gets per
// limiter window, whatever the login limit is set to.
const purgeAttempts = 5

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	// This endpoint needs no sign-in, so it says only whether the service can
	// take requests: no database detail, environment or version.
	if s.DB.DB.PingContext(r.Context()) != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
