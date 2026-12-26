package main

import (
	"context"
	"log"
	"net/http"
	"time"
)

type smsOTPHistoryItem struct {
	ID         int64      `json:"id"`
	Region     string     `json:"region"`
	SourceID   int64      `json:"sourceId"`
	Phone      string     `json:"phone"`
	Code       string     `json:"code"`
	State      string     `json:"state"`
	ErrorCode  string     `json:"errorCode"`
	FinishedAt *time.Time `json:"finishedAt"`
	CanRetry   bool       `json:"canRetry"`
}

// smsOTPHistory lists OTP messages the phone has already processed (sent,
// failed or with an unknown result), newest first, so the phone app can show
// what went out and offer a retry for the ones that did not. Codes that never
// went out are listed too, because they are only sent automatically for one day.
func (s *server) smsOTPHistory(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	_, limit, offset, err := searchParams(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var lastSentAt *time.Time
	var failedCount int64
	err = s.db.QueryRow(ctx, `SELECT
		MAX(finished_at) FILTER (WHERE state='sent'),
		COUNT(*) FILTER (WHERE state IN ('failed','unknown') AND finished_at>now()-interval '1 day')
		FROM atelyam_sms_jobs WHERE kind='otp'`).Scan(&lastSentAt, &failedCount)
	if err != nil {
		log.Printf("sms otp history summary: %v", err)
		fail(w, http.StatusInternalServerError, "Could not load sent codes")
		return
	}
	rows, err := s.db.Query(ctx, `
		WITH waiting AS (
			SELECT DISTINCT ON (region,phone) region,id,phone,otp,created,send,validate FROM (
				SELECT 'TM'::text AS region,id,phone,otp,created,send,validate FROM mobile_otps WHERE phone ~ '^[0-9]{8}$'
				UNION ALL
				SELECT 'UZ',id,phone,otp,created,send,validate FROM mobile_uzotps WHERE phone ~ '^[0-9]{9}$'
			) codes ORDER BY region,phone,created DESC,id DESC
		), history AS (
		SELECT j.id,COALESCE(j.region,'') AS region,COALESCE(j.source_id,0) AS source_id,j.phone,
		       COALESCE(substring(j.message from '[0-9]{4}$'),'') AS code,j.state,COALESCE(j.error_code,'') AS error_code,j.finished_at,
		       (j.state IN ('failed','unknown') AND o.id IS NOT NULL AND NOT o.used) AS can_retry,
		       COALESCE(j.finished_at,j.created_at) AS sort_at
		FROM atelyam_sms_jobs j
		LEFT JOIN (
			SELECT 'TM'::text AS region,id,validate AS used FROM mobile_otps
			UNION ALL
			SELECT 'UZ'::text AS region,id,validate AS used FROM mobile_uzotps
		) o ON o.region=j.region AND o.id=j.source_id
		WHERE j.kind='otp' AND j.state IN ('sent','failed','unknown')
		UNION ALL
		SELECT w.id,w.region,w.id,CASE w.region WHEN 'TM' THEN '+993' ELSE '+998' END||w.phone,
		       w.otp,'waiting','',w.created,j.state IS DISTINCT FROM 'leased',w.created
		FROM waiting w
		LEFT JOIN atelyam_sms_jobs j ON j.kind='otp' AND j.region=w.region AND j.source_id=w.id
		WHERE NOT w.send AND NOT w.validate AND w.otp ~ '^[0-9]{4}$'
		  AND (j.state IS NULL OR j.state NOT IN ('sent','failed','unknown'))
		)
		SELECT id,region,source_id,phone,code,state,error_code,finished_at,can_retry FROM history
		ORDER BY sort_at DESC,id DESC,region
		LIMIT $1 OFFSET $2`, limit+1, offset)
	if err != nil {
		log.Printf("sms otp history: %v", err)
		fail(w, http.StatusInternalServerError, "Could not load sent codes")
		return
	}
	defer rows.Close()
	items := make([]smsOTPHistoryItem, 0, limit+1)
	for rows.Next() {
		var item smsOTPHistoryItem
		if err := rows.Scan(&item.ID, &item.Region, &item.SourceID, &item.Phone, &item.Code, &item.State, &item.ErrorCode, &item.FinishedAt, &item.CanRetry); err != nil {
			log.Printf("sms otp history scan: %v", err)
			fail(w, http.StatusInternalServerError, "Could not load sent codes")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		fail(w, http.StatusInternalServerError, "Could not load sent codes")
		return
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "nextOffset": offset + len(items), "hasMore": hasMore,
		"lastSentAt": lastSentAt, "failedCount": failedCount,
	})
}
