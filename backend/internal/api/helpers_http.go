package api

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
)

// clientIP returns the caller's address. Forwarding headers are client-supplied
// and trivially spoofed, so they are trusted only when TRUST_PROXY_HEADERS says
// a proxy sits in front; then X-Real-IP, or the last X-Forwarded-For hop (the
// one the proxy itself appended), is used.
func (s *Server) clientIP(r *http.Request) string {
	if s.Cfg != nil && s.Cfg.TrustedProxyHdr {
		if v := strings.TrimSpace(r.Header.Get("X-Real-IP")); v != "" {
			return v
		}
		if h := r.Header.Get("X-Forwarded-For"); h != "" {
			parts := strings.Split(h, ",")
			if v := strings.TrimSpace(parts[len(parts)-1]); v != "" {
				return v
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func decodeQuiet(r *http.Request, dst any) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	if len(body) == 0 {
		return nil
	}
	return json.Unmarshal(body, dst)
}

func r0(w http.ResponseWriter) context.Context { return context.Background() }
