package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/pbkdf2"
)

const djangoPasswordIterations = 1000000

type adminAccount struct {
	ID             int        `json:"id"`
	Username       string     `json:"username"`
	Name           string     `json:"name"`
	Email          string     `json:"email"`
	Superuser      bool       `json:"superuser"`
	Active         bool       `json:"active"`
	Joined         time.Time  `json:"joined"`
	LastPanelLogin *time.Time `json:"lastPanelLogin"`
	ActiveSessions int64      `json:"activeSessions"`
}

func (s *server) adminAccounts(w http.ResponseWriter, r *http.Request, actor adminUser, _ []byte) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	rows, err := s.db.Query(ctx, `SELECT u.id,u.username,trim(concat_ws(' ',u.first_name,u.last_name)),u.email,u.is_superuser,u.is_active,u.date_joined,
		MAX(sess.created_at),COUNT(sess.token_hash) FILTER (WHERE sess.revoked_at IS NULL AND sess.expires_at>now())
		FROM auth_user u LEFT JOIN atelyam_admin_sessions sess ON sess.user_id=u.id
		WHERE u.is_staff=true AND ($1::boolean OR u.id=$2)
		GROUP BY u.id ORDER BY u.is_active DESC,u.is_superuser DESC,u.username`, actor.Superuser, actor.ID)
	if err != nil {
		fail(w, http.StatusInternalServerError, "Could not load administrator accounts")
		return
	}
	defer rows.Close()
	items := make([]adminAccount, 0)
	for rows.Next() {
		var item adminAccount
		var lastLogin sql.NullTime
		if err := rows.Scan(&item.ID, &item.Username, &item.Name, &item.Email, &item.Superuser, &item.Active, &item.Joined, &lastLogin, &item.ActiveSessions); err != nil {
			fail(w, http.StatusInternalServerError, "Could not load administrator accounts")
			return
		}
		if lastLogin.Valid {
			item.LastPanelLogin = &lastLogin.Time
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		fail(w, http.StatusInternalServerError, "Could not load administrator accounts")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func hashDjangoPassword(password string) (string, error) {
	saltBytes := make([]byte, 16)
	if _, err := rand.Read(saltBytes); err != nil {
		return "", err
	}
	salt := base64.RawURLEncoding.EncodeToString(saltBytes)
	digest := pbkdf2.Key([]byte(password), []byte(salt), djangoPasswordIterations, sha256.Size, sha256.New)
	return "pbkdf2_sha256$" + strconv.Itoa(djangoPasswordIterations) + "$" + salt + "$" + base64.StdEncoding.EncodeToString(digest), nil
}

func (s *server) changeAdminPassword(w http.ResponseWriter, r *http.Request, actor adminUser, _ []byte) {
	targetID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || targetID < 1 {
		fail(w, http.StatusBadRequest, "Invalid administrator account")
		return
	}
	if targetID != actor.ID && !actor.Superuser {
		fail(w, http.StatusForbidden, "Administrator permission required")
		return
	}
	var input struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
		ConfirmPassword string `json:"confirmPassword"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		fail(w, http.StatusBadRequest, "Invalid password request")
		return
	}
	length := utf8.RuneCountInString(input.NewPassword)
	if length < 12 || length > 128 || len(input.NewPassword) > 256 || strings.TrimSpace(input.NewPassword) == "" || input.NewPassword != input.ConfirmPassword {
		fail(w, http.StatusBadRequest, "Password must be 12–128 characters and confirmation must match")
		return
	}
	if input.CurrentPassword == "" || len(input.CurrentPassword) > 256 {
		fail(w, http.StatusBadRequest, "Current password is required")
		return
	}
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	if s.rateLimited(ip) {
		fail(w, http.StatusTooManyRequests, "Too many attempts. Try again later")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(w, http.StatusInternalServerError, "Could not change password")
		return
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `SELECT id,password,is_staff,is_superuser,is_active FROM auth_user WHERE id=$1 OR id=$2 ORDER BY id FOR UPDATE`, actor.ID, targetID)
	if err != nil {
		fail(w, http.StatusInternalServerError, "Could not change password")
		return
	}
	var actorHash, targetHash string
	var targetStaff, targetActive bool
	var actorAuthorized bool
	for rows.Next() {
		var id int
		var hash string
		var staff, superuser, active bool
		if err := rows.Scan(&id, &hash, &staff, &superuser, &active); err != nil {
			rows.Close()
			fail(w, http.StatusInternalServerError, "Could not change password")
			return
		}
		if id == actor.ID {
			actorHash = hash
			actorAuthorized = staff && active && (id == targetID || superuser)
		}
		if id == targetID {
			targetHash, targetStaff, targetActive = hash, staff, active
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		fail(w, http.StatusInternalServerError, "Could not change password")
		return
	}
	if !actorAuthorized || !targetStaff || !targetActive || targetHash == "" {
		fail(w, http.StatusNotFound, "Administrator account not found")
		return
	}
	if !checkDjangoPassword(input.CurrentPassword, actorHash) {
		s.recordLoginFailure(ip)
		fail(w, http.StatusForbidden, "Current password is incorrect")
		return
	}
	if targetID == actor.ID && checkDjangoPassword(input.NewPassword, actorHash) {
		fail(w, http.StatusBadRequest, "Choose a different password")
		return
	}
	newHash, err := hashDjangoPassword(input.NewPassword)
	if err != nil {
		fail(w, http.StatusInternalServerError, "Could not change password")
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE auth_user SET password=$1 WHERE id=$2`, newHash, targetID); err != nil {
		fail(w, http.StatusInternalServerError, "Could not change password")
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE atelyam_admin_sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, targetID); err != nil {
		fail(w, http.StatusInternalServerError, "Could not change password")
		return
	}
	if _, err := tx.Exec(ctx, `INSERT INTO atelyam_admin_events (actor_user_id,target_kind,target_id,action) VALUES ($1,'admin_account',$2,'change_password')`, actor.ID, targetID); err != nil {
		fail(w, http.StatusInternalServerError, "Could not change password")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		fail(w, http.StatusInternalServerError, "Could not change password")
		return
	}
	s.loginMu.Lock()
	delete(s.loginFails, ip)
	s.loginMu.Unlock()
	if targetID == actor.ID {
		s.setCookie(w, "atelyam_admin_session", "", true, -1)
		s.setCookie(w, "atelyam_admin_csrf", "", false, -1)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "signedOut": targetID == actor.ID})
}
