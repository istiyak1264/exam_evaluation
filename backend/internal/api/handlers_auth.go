package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/istiyak/exam-evaluation/internal/auth"
	"github.com/istiyak/exam-evaluation/internal/models"
)

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// tokenResp is the body of a sign-in or refresh. The refresh token is not in
// it: it travels only in an HttpOnly cookie (refreshCookie), so page scripts,
// an XSS payload included, can never read it, and it is not repeated in
// response bodies that proxies and browser tools record.
type tokenResp struct {
	AccessToken string   `json:"access_token"`
	ExpiresIn   int      `json:"expires_in"`
	User        selfUser `json:"user"`
}

// refreshCookie names the cookie that carries the refresh token. It is sent
// only to /api/auth (refresh and sign-out), never with ordinary API calls.
const (
	refreshCookie     = "see_rt"
	refreshCookiePath = "/api/auth"
)

func (s *Server) setRefreshCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookie,
		Value:    token,
		Path:     refreshCookiePath,
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
		HttpOnly: true,
		Secure:   s.Cfg.CookieSecure,
		// Strict: no other site can make the browser send it, so the refresh
		// and sign-out endpoints cannot be driven cross-site (CSRF).
		SameSite: http.SameSiteStrictMode,
	})
}

func (s *Server) clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: refreshCookie, Value: "", Path: refreshCookiePath, MaxAge: -1,
		HttpOnly: true, Secure: s.Cfg.CookieSecure, SameSite: http.SameSiteStrictMode,
	})
}

func refreshFromCookie(r *http.Request) string {
	if c, err := r.Cookie(refreshCookie); err == nil {
		return c.Value
	}
	return ""
}

func (s *Server) issue(ctx context.Context, w http.ResponseWriter, u *models.User) {
	access, err := s.Tokens.Access(u.ID, auth.Role(u.Role))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not issue token")
		return
	}
	refresh, hash, exp, err := s.Tokens.Refresh(u.ID, auth.Role(u.Role))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not issue token")
		return
	}
	if err := s.DB.SaveRefresh(ctx, u.ID, hash, exp); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not persist session")
		return
	}
	s.setRefreshCookie(w, refresh, exp)
	writeJSON(w, http.StatusOK, tokenResp{
		AccessToken: access,
		ExpiresIn:   int(s.Cfg.AccessTTL.Seconds()),
		User:        selfView(u),
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if !decode(w, r, &req) {
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if len(req.Email) > 320 {
		// No account has a longer address; a long one would only bloat the logs.
		req.Email = req.Email[:320]
	}
	ip := s.clientIP(r)
	// Per account and address, and a looser cap per address so one password
	// cannot be sprayed across many accounts.
	if !s.Limiter.allow(req.Email+"|"+ip) || !s.Limiter.allowLimit("ip|"+ip, s.Limiter.limit*loginIPFactor) {
		s.log().Warn("login throttled", "email", req.Email, "ip", ip)
		writeErr(w, http.StatusTooManyRequests, "too many attempts, wait a minute")
		return
	}
	row, err := s.DB.UserByEmail(r.Context(), req.Email)
	if err != nil {
		// Spend the time a real check takes, so the reply time does not tell
		// an attacker that no account uses this email.
		auth.BurnPasswordCheck(req.Password)
	}
	if err != nil || !auth.CheckPassword(row.PasswordHash, req.Password) || !row.IsActive {
		// Record the failure so repeated guessing shows in the log and the
		// audit trail; the password itself is never logged.
		reason, userID := "unknown email", ""
		if err == nil {
			reason, userID = "wrong password", row.ID
			if !row.IsActive {
				reason = "account disabled"
			}
		}
		s.log().Warn("login failed", "email", req.Email, "ip", ip, "reason", reason)
		s.DB.Audit(r.Context(), "", "", "LOGIN_FAILED", "user", userID,
			map[string]any{"email": req.Email, "ip": ip, "reason": reason})
		// Same message either way so accounts cannot be enumerated.
		writeErr(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	s.DB.Audit(r.Context(), row.ID, row.Role, "LOGIN", "user", row.ID, nil)
	s.issue(r.Context(), w, &row.User)
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	raw := refreshFromCookie(r)
	if raw == "" {
		writeErr(w, http.StatusUnauthorized, "session expired, sign in again")
		return
	}
	u, err := s.DB.RotateRefresh(r.Context(), auth.HashToken(raw))
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "session expired, sign in again")
		return
	}
	s.issue(r.Context(), w, u)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if raw := refreshFromCookie(r); raw != "" {
		s.DB.RevokeRefresh(r.Context(), auth.HashToken(raw))
	}
	s.clearRefreshCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"status": "signed out"})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r.Context())
	out := map[string]any{"user": selfView(u)}
	if u.Role == string(auth.RoleStudent) {
		if st, err := s.mustStudentUser(r); err == nil {
			out["student"] = studentSelfView(st)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

type changePasswordReq struct {
	Current string `json:"current_password"`
	New     string `json:"new_password"`
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r.Context())
	var req changePasswordReq
	if !decode(w, r, &req) {
		return
	}
	// A stolen access token must not allow unlimited guessing of the password.
	if !s.Limiter.allow("password|" + u.ID) {
		writeErr(w, http.StatusTooManyRequests, "too many attempts, wait a minute")
		return
	}
	row, err := s.DB.UserByEmail(r.Context(), u.Email)
	if err != nil || !auth.CheckPassword(row.PasswordHash, req.Current) {
		writeErr(w, http.StatusUnauthorized, "current password incorrect")
		return
	}
	hash, err := auth.HashPassword(req.New)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := s.DB.SetPassword(r.Context(), u.ID, hash); err != nil {
		mapStoreErr(w, err)
		return
	}
	s.audit(r, "PASSWORD_CHANGED", "user", u.ID, nil)
	// Every session was ended above; this one carries on with fresh tokens.
	s.issue(r.Context(), w, u)
}
