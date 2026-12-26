package main

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"time"
)

// removeAdminAccount takes away panel access. The auth_user row stays because
// the audit log, campaigns and any customer profile refer to it.
func (s *server) removeAdminAccount(w http.ResponseWriter, r *http.Request, actor adminUser, _ []byte) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		fail(w, http.StatusBadRequest, "Invalid administrator account")
		return
	}
	if id == actor.ID {
		fail(w, http.StatusConflict, "You cannot remove your own account")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(w, http.StatusInternalServerError, "Could not remove administrator")
		return
	}
	defer tx.Rollback(context.Background())
	// Lock both rows in one order, so two admins cannot remove each other at once.
	rows, err := tx.Query(ctx, `SELECT id,is_staff,is_superuser AND is_active FROM auth_user WHERE id=$1 OR id=$2 ORDER BY id FOR UPDATE`, actor.ID, id)
	if err != nil {
		fail(w, http.StatusInternalServerError, "Could not remove administrator")
		return
	}
	var actorAllowed, targetStaff bool
	for rows.Next() {
		var rowID int
		var staff, superuser bool
		if err = rows.Scan(&rowID, &staff, &superuser); err != nil {
			break
		}
		if rowID == actor.ID {
			actorAllowed = staff && superuser
		} else {
			targetStaff = staff
		}
	}
	rows.Close()
	if err != nil || rows.Err() != nil {
		fail(w, http.StatusInternalServerError, "Could not remove administrator")
		return
	}
	if !actorAllowed {
		fail(w, http.StatusForbidden, "Administrator permission required")
		return
	}
	if !targetStaff {
		fail(w, http.StatusNotFound, "Administrator account not found")
		return
	}
	// The phone that sends login codes stops working if its owner loses access.
	var ownsSMSDevice bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM atelyam_sms_device_tokens WHERE actor_user_id=$1 AND revoked_at IS NULL)`, id).Scan(&ownsSMSDevice)
	if err == nil && ownsSMSDevice {
		fail(w, http.StatusConflict, "SMS device is linked to this account")
		return
	}
	if err == nil {
		// Someone who also uses the mobile app keeps their customer login.
		_, err = tx.Exec(ctx, `UPDATE auth_user u SET is_staff=false,is_superuser=false,
			is_active=u.is_active AND EXISTS(SELECT 1 FROM mobile_account a WHERE a.user_id=u.id) WHERE u.id=$1`, id)
	}
	if err == nil {
		_, err = tx.Exec(ctx, `UPDATE atelyam_admin_sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, id)
	}
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO atelyam_admin_events (actor_user_id,target_kind,target_id,action) VALUES ($1,'admin_account',$2,'remove')`, actor.ID, id)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		log.Printf("remove admin: %v", err)
		fail(w, http.StatusInternalServerError, "Could not remove administrator")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
