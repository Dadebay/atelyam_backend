package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// rejectBusiness declines a pending application. The panel then notifies the
// returned owner through the existing targeted push endpoint.
func (s *server) rejectBusiness(w http.ResponseWriter, r *http.Request, user adminUser, _ []byte) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, http.StatusBadRequest, "Invalid item ID")
		return
	}
	var input struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		fail(w, http.StatusBadRequest, "Invalid rejection")
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if length := utf8.RuneCountInString(input.Reason); length < 1 || length > 300 {
		fail(w, http.StatusBadRequest, "A reason of up to 300 characters is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		fail(w, http.StatusInternalServerError, "Could not save decision")
		return
	}
	defer tx.Rollback(ctx)
	var old string
	var ownerID int64
	err = tx.QueryRow(ctx, `SELECT b.status,a.user_id FROM mobile_categoryuser b JOIN mobile_account a ON a.id=b.user_id WHERE b.id=$1 FOR UPDATE OF b`, id).Scan(&old, &ownerID)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusNotFound, "Item not found")
		return
	}
	if err == nil && old != "pending" {
		fail(w, http.StatusConflict, "Business is no longer pending")
		return
	}
	if err == nil {
		_, err = tx.Exec(ctx, `UPDATE mobile_categoryuser SET status='inactive' WHERE id=$1`, id)
	}
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO atelyam_admin_events (actor_user_id,target_kind,target_id,action,old_value,new_value) VALUES ($1,'business',$2,'reject',$3,$4)`, user.ID, id, old, "inactive: "+input.Reason)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		log.Printf("reject business: %v", err)
		fail(w, http.StatusInternalServerError, "Could not save decision")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id, "ownerId": ownerID})
}
