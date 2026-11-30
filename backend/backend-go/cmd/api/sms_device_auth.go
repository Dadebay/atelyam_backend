package main

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// SMS device keys only grant access to the OTP read and SMS dispatch routes.
// Browser sessions continue to use the existing admin cookie and CSRF checks.
func (s *server) withSMSAccess(next adminHandler) http.HandlerFunc {
	admin := s.withAdmin(next, true)
	return func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		if header == "" {
			admin(w, r)
			return
		}
		if !strings.HasPrefix(header, "Bearer ") {
			fail(w, http.StatusUnauthorized, "Invalid SMS device key")
			return
		}
		token := strings.TrimPrefix(header, "Bearer ")
		if len(token) != 43 {
			fail(w, http.StatusUnauthorized, "Invalid SMS device key")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		var user adminUser
		var tokenID int64
		err := s.db.QueryRow(ctx, `SELECT t.id,u.id,u.username,u.is_superuser
			FROM atelyam_sms_device_tokens t JOIN auth_user u ON u.id=t.actor_user_id
			WHERE t.token_hash=$1 AND t.revoked_at IS NULL AND u.is_superuser AND u.is_staff AND u.is_active`,
			tokenHash(token)).Scan(&tokenID, &user.ID, &user.Username, &user.Superuser)
		if err != nil {
			fail(w, http.StatusUnauthorized, "SMS device key expired or revoked")
			return
		}
		_, _ = s.db.Exec(ctx, `UPDATE atelyam_sms_device_tokens SET last_used_at=now() WHERE id=$1`, tokenID)
		w.Header().Set("Cache-Control", "no-store")
		next(w, r, user, nil)
	}
}
