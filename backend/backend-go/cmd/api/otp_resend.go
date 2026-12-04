package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

func otpDigits(value string, length int) bool {
	if len(value) != length {
		return false
	}
	for _, digit := range value {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

func (s *server) resendOTP(w http.ResponseWriter, r *http.Request, actor adminUser, _ []byte) {
	region := r.PathValue("region")
	table, prefix, phoneLength := "", "", 0
	switch region {
	case "TM":
		table, prefix, phoneLength = "mobile_otps", "+993", 8
	case "UZ":
		table, prefix, phoneLength = "mobile_uzotps", "+998", 9
	default:
		fail(w, http.StatusBadRequest, "Invalid OTP region")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, http.StatusBadRequest, "Invalid OTP id")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(w, http.StatusInternalServerError, "Could not queue OTP")
		return
	}
	defer tx.Rollback(context.Background())
	// Serialize manual requests with the phone worker's job claims.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(864205019)`); err != nil {
		fail(w, http.StatusInternalServerError, "Could not queue OTP")
		return
	}
	// Result reporting locks the job before updating the OTP row. Use the
	// same lock order so a resend cannot deadlock with the phone worker.
	var jobState string
	err = tx.QueryRow(ctx, `SELECT state FROM atelyam_sms_jobs
		WHERE kind='otp' AND region=$1 AND source_id=$2 FOR UPDATE`, region, id).Scan(&jobState)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusInternalServerError, "Could not queue OTP")
		return
	}
	if jobState == "leased" {
		fail(w, http.StatusConflict, "OTP is already being sent")
		return
	}
	var phone, code string
	var used bool
	err = tx.QueryRow(ctx, `SELECT phone,otp,validate FROM `+table+` WHERE id=$1 FOR UPDATE`, id).Scan(&phone, &code, &used)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusNotFound, "OTP not found")
		return
	}
	if err != nil {
		log.Printf("OTP resend lookup: %v", err)
		fail(w, http.StatusInternalServerError, "Could not queue OTP")
		return
	}
	if used || !otpDigits(phone, phoneLength) || !otpDigits(code, 4) {
		fail(w, http.StatusConflict, "OTP cannot be resent")
		return
	}
	var currentID int64
	err = tx.QueryRow(ctx, `SELECT id FROM `+table+` WHERE phone=$1 ORDER BY created DESC,id DESC LIMIT 1`, phone).Scan(&currentID)
	if err != nil || currentID != id {
		fail(w, http.StatusConflict, "OTP is no longer current")
		return
	}
	var priorityAt time.Time
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MIN(created_at),now()) - interval '1 second' FROM atelyam_sms_jobs WHERE state='pending'`).Scan(&priorityAt); err != nil {
		fail(w, http.StatusInternalServerError, "Could not queue OTP")
		return
	}
	// An explicit resend starts a new dispatch window. Otherwise the dashboard
	// hides an older OTP and syncOTPJobs cancels its pending job as expired.
	if _, err := tx.Exec(ctx, `UPDATE `+table+` SET send=false,created=now() WHERE id=$1`, id); err != nil {
		fail(w, http.StatusInternalServerError, "Could not queue OTP")
		return
	}
	var jobID int64
	err = tx.QueryRow(ctx, `INSERT INTO atelyam_sms_jobs(kind,region,source_id,phone,message,created_at)
		VALUES('otp',$1,$2,$3,$4,$5)
		ON CONFLICT (kind,region,source_id) DO UPDATE SET
			state='pending',phone=EXCLUDED.phone,message=EXCLUDED.message,created_at=EXCLUDED.created_at,
			lease_hash=NULL,lease_until=NULL,error_code=NULL,finished_at=NULL
		WHERE atelyam_sms_jobs.state<>'leased'
		RETURNING id`, region, id, prefix+phone, "ATELYAM kodunuz: "+code, priorityAt).Scan(&jobID)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusConflict, "OTP is already being sent")
		return
	}
	if err != nil {
		log.Printf("OTP resend queue: %v", err)
		fail(w, http.StatusInternalServerError, "Could not queue OTP")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		fail(w, http.StatusInternalServerError, "Could not queue OTP")
		return
	}
	log.Printf("OTP resend queued by admin %d: %s #%d, job %d", actor.ID, region, id, jobID)
	writeJSON(w, http.StatusOK, map[string]string{"state": "queued"})
}
