package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/jackc/pgx/v5"
)

const smsHourlyLimit = 50
const smsMaxCodeUnits = 320
const smsMaxParts = 5

type smsCampaign struct {
	ID        string `json:"id"`
	Message   string `json:"message"`
	State     string `json:"state"`
	Total     int    `json:"total"`
	Sent      int    `json:"sent"`
	Failed    int    `json:"failed"`
	Unknown   int    `json:"unknown"`
	Pending   int    `json:"pending"`
	PartCount int    `json:"partCount"`
}

type smsJob struct {
	ID         int64  `json:"id"`
	Kind       string `json:"kind"`
	Region     string `json:"region"`
	Phone      string `json:"phone"`
	Message    string `json:"message"`
	PartCount  int    `json:"partCount"`
	LeaseToken string `json:"leaseToken"`
}

func smsMessageValid(message string, parts int) bool {
	units := len(utf16.Encode([]rune(message)))
	// Android's divideMessage is authoritative for the carrier encoding. The
	// server also enforces a lower bound and a hard length/parts ceiling.
	return units > 0 && units <= smsMaxCodeUnits && parts >= 1 && parts <= smsMaxParts &&
		parts >= (units+159)/160 && !strings.ContainsRune(message, 0)
}

func (s *server) smsDashboard(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	var pendingOTP, olderOTP, eligibleUsers, used int
	err := s.db.QueryRow(ctx, `SELECT
		(SELECT COUNT(*) FROM `+pendingOTPs+` p),
		(SELECT COUNT(*) FROM mobile_otps WHERE NOT send AND NOT validate AND phone ~ '^[0-9]{8}$' AND created <= now()-interval '1 day')
		+ (SELECT COUNT(*) FROM mobile_uzotps WHERE NOT send AND NOT validate AND phone ~ '^[0-9]{9}$' AND created <= now()-interval '1 day')`).Scan(&pendingOTP, &olderOTP)
	if err == nil {
		err = s.db.QueryRow(ctx, `SELECT COUNT(DISTINCT CASE WHEN length(username)=8 THEN '+993'||username ELSE '+998'||username END)
			FROM auth_user WHERE is_active AND NOT is_staff AND username ~ '^[0-9]{8,9}$'`).Scan(&eligibleUsers)
	}
	var nextAt *time.Time
	if err == nil {
		err = s.db.QueryRow(ctx, `SELECT COALESCE(SUM(part_count),0),MIN(created_at)+interval '1 hour'
			FROM atelyam_sms_attempts WHERE created_at>now()-interval '1 hour'`).Scan(&used, &nextAt)
	}
	if err != nil {
		log.Printf("sms dashboard: %v", err)
		fail(w, 500, "Could not load SMS dashboard")
		return
	}
	var campaign *smsCampaign
	var id string
	err = s.db.QueryRow(ctx, `SELECT id::text FROM atelyam_sms_campaigns ORDER BY created_at DESC LIMIT 1`).Scan(&id)
	if err == nil {
		item, campaignErr := s.smsCampaignByID(ctx, id)
		if campaignErr != nil {
			fail(w, 500, "Could not load SMS campaign")
			return
		}
		campaign = &item
	} else if !errors.Is(err, pgx.ErrNoRows) {
		fail(w, 500, "Could not load SMS campaign")
		return
	}
	remaining := smsHourlyLimit - used
	if remaining < 0 {
		remaining = 0
	}
	writeJSON(w, 200, map[string]any{"pendingOtp": pendingOTP, "olderOtp": olderOTP, "eligibleUsers": eligibleUsers,
		"usedThisHour": used, "remainingThisHour": remaining, "limitPerHour": smsHourlyLimit,
		"nextAvailableAt": nextAt, "campaign": campaign})
}

func (s *server) smsCampaignByID(ctx context.Context, id string) (smsCampaign, error) {
	item := smsCampaign{}
	var sent, failed, unknown, pending int64
	err := s.db.QueryRow(ctx, `SELECT c.id::text,c.message,c.state,c.total_count,c.part_count,
		COUNT(j.id) FILTER (WHERE j.state='sent'),
		COUNT(j.id) FILTER (WHERE j.state='failed'),
		COUNT(j.id) FILTER (WHERE j.state='unknown'),
		COUNT(j.id) FILTER (WHERE j.state IN ('pending','leased'))
		FROM atelyam_sms_campaigns c LEFT JOIN atelyam_sms_jobs j ON j.campaign_id=c.id
		WHERE c.id=$1 GROUP BY c.id`, id).
		Scan(&item.ID, &item.Message, &item.State, &item.Total, &item.PartCount, &sent, &failed, &unknown, &pending)
	item.Sent, item.Failed, item.Unknown, item.Pending = int(sent), int(failed), int(unknown), int(pending)
	return item, err
}

func (s *server) smsUsers(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	query, limit, offset, err := searchParams(r)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if limit > 100 {
		limit = 100
	}
	phoneQuery := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(query)
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	var total int
	err = s.db.QueryRow(ctx, `SELECT COUNT(*) FROM auth_user u
		WHERE u.is_active AND NOT u.is_staff AND u.username ~ '^[0-9]{8,9}$'
		AND ($1='' OR strpos(u.username,$2)>0
			OR strpos(CASE WHEN length(u.username)=8 THEN '+993'||u.username ELSE '+998'||u.username END,$2)>0
			OR EXISTS (SELECT 1 FROM mobile_account a WHERE a.user_id=u.id
				AND strpos(lower(COALESCE(a.user_name,'')),lower($1))>0))`, query, phoneQuery).Scan(&total)
	if err != nil {
		fail(w, 500, "Could not load SMS users")
		return
	}
	rows, err := s.db.Query(ctx, `SELECT u.id,u.username,
		COALESCE((SELECT a.user_name FROM mobile_account a WHERE a.user_id=u.id LIMIT 1),'')
		FROM auth_user u
		WHERE u.is_active AND NOT u.is_staff AND u.username ~ '^[0-9]{8,9}$'
		AND ($1='' OR strpos(u.username,$2)>0
			OR strpos(CASE WHEN length(u.username)=8 THEN '+993'||u.username ELSE '+998'||u.username END,$2)>0
			OR EXISTS (SELECT 1 FROM mobile_account a WHERE a.user_id=u.id
				AND strpos(lower(COALESCE(a.user_name,'')),lower($1))>0))
		ORDER BY u.date_joined DESC,u.id DESC LIMIT $3 OFFSET $4`, query, phoneQuery, limit, offset)
	if err != nil {
		fail(w, 500, "Could not load SMS users")
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0, limit)
	for rows.Next() {
		var id int64
		var username, name string
		if err := rows.Scan(&id, &username, &name); err != nil {
			fail(w, 500, "Could not load SMS users")
			return
		}
		phone := "+993" + username
		if len(username) == 9 {
			phone = "+998" + username
		}
		items = append(items, map[string]any{"id": id, "phone": phone, "name": name})
	}
	if err := rows.Err(); err != nil {
		fail(w, 500, "Could not load SMS users")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "total": total, "nextOffset": offset + len(items), "hasMore": offset+len(items) < total})
}

func (s *server) smsCreateCampaign(w http.ResponseWriter, r *http.Request, actor adminUser, _ []byte) {
	var input struct {
		RequestID string `json:"requestId"`
		Message   string `json:"message"`
		PartCount int    `json:"partCount"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		fail(w, 400, "Invalid SMS campaign")
		return
	}
	input.Message = strings.TrimSpace(input.Message)
	if input.PartCount == 0 && len(utf16.Encode([]rune(input.Message))) <= 70 {
		input.PartCount = 1 // Existing one-part clients remain compatible.
	}
	if !requestIDPattern.MatchString(input.RequestID) || !smsMessageValid(input.Message, input.PartCount) {
		fail(w, 400, "SMS must be at most 320 characters and 5 parts")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	var oldActor int
	var oldMessage string
	var oldPartCount int
	err := s.db.QueryRow(ctx, `SELECT actor_user_id,message,part_count FROM atelyam_sms_campaigns WHERE id=$1`, input.RequestID).Scan(&oldActor, &oldMessage, &oldPartCount)
	if err == nil {
		if oldActor != actor.ID || oldMessage != input.Message || oldPartCount != input.PartCount {
			fail(w, 409, "Campaign ID already used")
			return
		}
		item, err := s.smsCampaignByID(ctx, input.RequestID)
		if err != nil {
			fail(w, 500, "Could not load campaign")
			return
		}
		writeJSON(w, 200, item)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		fail(w, 500, "Could not prepare campaign")
		return
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(w, 500, "Could not prepare campaign")
		return
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(864205020)`); err != nil {
		fail(w, 500, "Could not prepare campaign")
		return
	}
	var unfinished int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM atelyam_sms_campaigns c
		WHERE c.state<>'completed' AND EXISTS(SELECT 1 FROM atelyam_sms_jobs j
			WHERE j.campaign_id=c.id AND j.state IN ('pending','leased'))`).Scan(&unfinished); err != nil {
		fail(w, 500, "Could not prepare campaign")
		return
	}
	if unfinished > 0 {
		fail(w, 409, "Finish or resume the current campaign before creating another")
		return
	}
	_, err = tx.Exec(ctx, `INSERT INTO atelyam_sms_campaigns(id,actor_user_id,message,part_count) VALUES($1,$2,$3,$4)`, input.RequestID, actor.ID, input.Message, input.PartCount)
	if err != nil {
		fail(w, 409, "Campaign ID already used")
		return
	}
	command, err := tx.Exec(ctx, `INSERT INTO atelyam_sms_jobs(kind,campaign_id,phone,message,part_count)
		SELECT 'campaign',$1,phone,$2,$3 FROM (
			SELECT DISTINCT CASE WHEN length(username)=8 THEN '+993'||username ELSE '+998'||username END AS phone
			FROM auth_user WHERE is_active AND NOT is_staff AND username ~ '^[0-9]{8,9}$'
		) recipients`, input.RequestID, input.Message, input.PartCount)
	if err != nil {
		log.Printf("sms recipients: %v", err)
		fail(w, 500, "Could not prepare recipients")
		return
	}
	count := int(command.RowsAffected())
	if count == 0 {
		fail(w, 409, "No users with valid phone numbers")
		return
	}
	_, err = tx.Exec(ctx, `UPDATE atelyam_sms_campaigns SET total_count=$2 WHERE id=$1`, input.RequestID, count)
	if err != nil {
		fail(w, 500, "Could not prepare campaign")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		fail(w, 500, "Could not prepare campaign")
		return
	}
	writeJSON(w, 201, smsCampaign{ID: input.RequestID, Message: input.Message, State: "active", Total: count, Pending: count, PartCount: input.PartCount})
}

func (s *server) smsCampaignState(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	id := r.PathValue("id")
	var input struct {
		State string `json:"state"`
	}
	if !requestIDPattern.MatchString(id) || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&input) != nil ||
		(input.State != "active" && input.State != "paused") {
		fail(w, 400, "Invalid campaign state")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	command, err := s.db.Exec(ctx, `UPDATE atelyam_sms_campaigns SET state=$2 WHERE id=$1 AND state<>'completed'`, id, input.State)
	if err != nil {
		fail(w, 500, "Could not update campaign")
		return
	}
	if command.RowsAffected() == 0 {
		fail(w, 404, "Active campaign not found")
		return
	}
	item, err := s.smsCampaignByID(ctx, id)
	if err != nil {
		fail(w, 500, "Could not load campaign")
		return
	}
	writeJSON(w, 200, item)
}

// pendingOTPs is the newest code of each phone from the last day that still has
// to be sent. Failed and uncertain ones come back 5, 10, 15 and 20 minutes after
// each try; after five tries they wait for a manual resend.
const pendingOTPs = `(
	SELECT * FROM (
		SELECT DISTINCT ON (region,phone) * FROM (
			SELECT 'TM'::text AS region,id,phone,otp,created,send,validate FROM mobile_otps
			WHERE phone ~ '^[0-9]{8}$' AND created>now()-interval '1 day'
			UNION ALL
			SELECT 'UZ',id,phone,otp,created,send,validate FROM mobile_uzotps
			WHERE phone ~ '^[0-9]{9}$' AND created>now()-interval '1 day'
		) codes ORDER BY region,phone,created DESC,id DESC
	) latest WHERE NOT send AND NOT validate AND NOT EXISTS(
		SELECT 1 FROM atelyam_sms_jobs done WHERE done.kind='otp' AND done.region=latest.region
		AND done.source_id=latest.id AND (done.state='sent' OR (done.state IN ('failed','unknown') AND (
			SELECT COUNT(*)>=5 OR done.finished_at>now()-COUNT(*)*interval '5 minutes'
			FROM atelyam_sms_attempts a WHERE a.job_id=done.id)))))`

func syncOTPJobs(ctx context.Context, tx pgx.Tx) error {
	// A newly generated OTP has a new source row. Pending jobs for old or
	// already sent codes are cancelled before any lease is issued.
	_, err := tx.Exec(ctx, `UPDATE atelyam_sms_jobs j SET state='cancelled',finished_at=now()
		WHERE j.kind='otp' AND j.state='pending'
		AND NOT EXISTS(SELECT 1 FROM `+pendingOTPs+` p WHERE p.region=j.region AND p.id=j.source_id)`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO atelyam_sms_jobs(kind,region,source_id,phone,message)
		SELECT 'otp',region,id,CASE region WHEN 'TM' THEN '+993' ELSE '+998' END||phone,'ATELYAM kodunuz: '||otp
		FROM `+pendingOTPs+` p ORDER BY created
		ON CONFLICT (kind,region,source_id) DO UPDATE SET state='pending',finished_at=NULL,
			lease_hash=NULL,lease_until=NULL,error_code=NULL
		WHERE atelyam_sms_jobs.state IN ('cancelled','failed','unknown')`)
	return err
}

func (s *server) smsClaim(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	kind := r.URL.Query().Get("kind")
	if kind != "" && kind != "otp" {
		fail(w, http.StatusBadRequest, "Invalid SMS kind")
		return
	}
	otpOnly := kind == "otp"
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(w, 500, "Could not claim SMS")
		return
	}
	defer tx.Rollback(context.Background())
	// One shared rolling quota for OTP and campaigns, across app restarts and
	// multiple connected phones. A claim consumes a slot even if its result is
	// unknown, so a process crash cannot exceed the carrier's limit.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(864205019)`); err != nil {
		fail(w, 500, "Could not claim SMS")
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE atelyam_sms_jobs SET state='unknown',finished_at=now()
		WHERE state='leased' AND lease_until<now()`); err != nil {
		fail(w, 500, "Could not claim SMS")
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE atelyam_sms_campaigns c SET state='completed',finished_at=now()
		WHERE c.state<>'completed' AND NOT EXISTS(SELECT 1 FROM atelyam_sms_jobs j
			WHERE j.campaign_id=c.id AND j.state IN ('pending','leased'))`); err != nil {
		fail(w, 500, "Could not claim SMS")
		return
	}
	if err := syncOTPJobs(ctx, tx); err != nil {
		log.Printf("sms OTP sync: %v", err)
		fail(w, 500, "Could not load OTPs")
		return
	}
	var used int
	var nextAt *time.Time
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(part_count),0),MIN(created_at)+interval '1 hour'
		FROM atelyam_sms_attempts WHERE created_at>now()-interval '1 hour'`).Scan(&used, &nextAt); err != nil {
		fail(w, 500, "Could not check SMS limit")
		return
	}
	if used >= smsHourlyLimit {
		if err := tx.Commit(ctx); err != nil {
			fail(w, 500, "Could not check SMS limit")
			return
		}
		writeJSON(w, 200, map[string]any{"job": nil, "remainingThisHour": 0, "nextAvailableAt": nextAt})
		return
	}
	var job smsJob
	var region *string
	err = tx.QueryRow(ctx, `SELECT j.id,j.kind,j.region,j.phone,j.message,j.part_count FROM atelyam_sms_jobs j
		LEFT JOIN atelyam_sms_campaigns c ON c.id=j.campaign_id
		WHERE j.state='pending' AND (j.kind='otp' OR c.state='active') AND j.part_count<=$1
		AND (NOT $2::boolean OR j.kind='otp')
		ORDER BY CASE WHEN j.kind='otp' THEN 0 ELSE 1 END,j.created_at,j.id
		FOR UPDATE OF j SKIP LOCKED LIMIT 1`, smsHourlyLimit-used, otpOnly).Scan(&job.ID, &job.Kind, &region, &job.Phone, &job.Message, &job.PartCount)
	if errors.Is(err, pgx.ErrNoRows) {
		var pendingReady bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM atelyam_sms_jobs j
			LEFT JOIN atelyam_sms_campaigns c ON c.id=j.campaign_id
			WHERE j.state='pending' AND (j.kind='otp' OR c.state='active')
			AND (NOT $1::boolean OR j.kind='otp'))`, otpOnly).Scan(&pendingReady); err != nil {
			fail(w, 500, "Could not check SMS queue")
			return
		}
		if err := tx.Commit(ctx); err != nil {
			fail(w, 500, "Could not check SMS queue")
			return
		}
		if pendingReady {
			writeJSON(w, 200, map[string]any{"job": nil, "remainingThisHour": smsHourlyLimit - used, "nextAvailableAt": nextAt})
		} else {
			writeJSON(w, 200, map[string]any{"job": nil, "remainingThisHour": smsHourlyLimit - used, "nextAvailableAt": nil})
		}
		return
	}
	if err != nil {
		log.Printf("sms next job: %v", err)
		fail(w, 500, "Could not claim SMS")
		return
	}
	if region != nil {
		job.Region = *region
	}
	leaseToken, err := randomToken()
	if err != nil {
		fail(w, 500, "Could not claim SMS")
		return
	}
	job.LeaseToken = leaseToken
	_, err = tx.Exec(ctx, `UPDATE atelyam_sms_jobs SET state='leased',lease_hash=$2,lease_until=now()+interval '2 minutes' WHERE id=$1`, job.ID, tokenHash(leaseToken))
	if err != nil {
		fail(w, 500, "Could not claim SMS")
		return
	}
	_, err = tx.Exec(ctx, `INSERT INTO atelyam_sms_attempts(job_id,part_count) VALUES($1,$2)`, job.ID, job.PartCount)
	if err != nil {
		fail(w, 500, "Could not claim SMS")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		fail(w, 500, "Could not claim SMS")
		return
	}
	writeJSON(w, 200, map[string]any{"job": job, "remainingThisHour": smsHourlyLimit - used - job.PartCount})
}

func (s *server) smsResult(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var input struct {
		LeaseToken string `json:"leaseToken"`
		Sent       bool   `json:"sent"`
		ErrorCode  string `json:"errorCode"`
	}
	if err != nil || id < 1 || json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&input) != nil || len(input.LeaseToken) != 43 {
		fail(w, 400, "Invalid SMS result")
		return
	}
	if len(input.ErrorCode) > 80 {
		input.ErrorCode = input.ErrorCode[:80]
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(w, 500, "Could not save SMS result")
		return
	}
	defer tx.Rollback(context.Background())
	var kind, region, state string
	var sourceID *int64
	var campaignID *string
	var leaseHash []byte
	err = tx.QueryRow(ctx, `SELECT kind,COALESCE(region,''),source_id,campaign_id::text,state,lease_hash
		FROM atelyam_sms_jobs WHERE id=$1 FOR UPDATE`, id).Scan(&kind, &region, &sourceID, &campaignID, &state, &leaseHash)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "SMS job not found")
		return
	}
	if err != nil {
		fail(w, 500, "Could not save SMS result")
		return
	}
	if subtle.ConstantTimeCompare(leaseHash, tokenHash(input.LeaseToken)) != 1 {
		fail(w, 403, "SMS lease is invalid")
		return
	}
	if state == "sent" || state == "failed" {
		writeJSON(w, 200, map[string]string{"state": state})
		return
	}
	if state != "leased" && state != "unknown" {
		fail(w, 409, "SMS job is not active")
		return
	}
	newState := "failed"
	if input.Sent {
		newState = "sent"
	}
	_, err = tx.Exec(ctx, `UPDATE atelyam_sms_jobs SET state=$2,error_code=$3,finished_at=now() WHERE id=$1`, id, newState, input.ErrorCode)
	if err != nil {
		fail(w, 500, "Could not save SMS result")
		return
	}
	if input.Sent && sourceID != nil && kind == "otp" {
		table := "mobile_otps"
		if region == "UZ" {
			table = "mobile_uzotps"
		}
		_, err = tx.Exec(ctx, `UPDATE `+table+` SET send=true WHERE id=$1`, *sourceID)
		if err != nil {
			fail(w, 500, "Could not save OTP result")
			return
		}
	}
	if campaignID != nil {
		_, err = tx.Exec(ctx, `UPDATE atelyam_sms_campaigns c SET state='completed',finished_at=now()
			WHERE c.id=$1 AND NOT EXISTS(SELECT 1 FROM atelyam_sms_jobs j
				WHERE j.campaign_id=c.id AND j.state IN ('pending','leased'))`, *campaignID)
		if err != nil {
			fail(w, 500, "Could not save campaign result")
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		fail(w, 500, "Could not save SMS result")
		return
	}
	writeJSON(w, 200, map[string]string{"state": newState})
}
