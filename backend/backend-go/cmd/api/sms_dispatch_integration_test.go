package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSMSReadEndpointsWithDatabase(t *testing.T) {
	if os.Getenv("ATELYAM_TEST_DATABASE") != "1" {
		t.Skip("set ATELYAM_TEST_DATABASE=1 to check the local database")
	}
	config := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(os.Getenv("POSTGRES_USER"), os.Getenv("POSTGRES_PASSWORD")),
		Host:   env("POSTGRES_HOST", "db") + ":" + env("POSTGRES_PORT", "5432"),
		Path:   "/" + os.Getenv("POSTGRES_DB"),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, config.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &server{db: db}
	for _, test := range []struct {
		name, path string
		handler    adminHandler
	}{
		{"dashboard", "/api/admin/sms/dashboard", s.smsDashboard},
		{"otp_history", "/api/admin/sms/otps?limit=30&offset=0", s.smsOTPHistory},
		{"users", "/api/admin/sms/users?limit=50", s.smsUsers},
		{"users_country", "/api/admin/sms/users?query=%2B993&limit=1", s.smsUsers},
	} {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			test.handler(recorder, httptest.NewRequest(http.MethodGet, test.path, nil), adminUser{Superuser: true}, nil)
			if recorder.Code != http.StatusOK {
				t.Fatalf("status %d: %s", recorder.Code, recorder.Body.String())
			}
			var result map[string]any
			if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if test.name == "dashboard" && result["eligibleUsers"].(float64) < 1 {
				t.Fatal("no eligible users")
			}
			if test.name == "otp_history" && (result["items"] == nil || result["failedCount"] == nil) {
				t.Fatal("OTP history response is incomplete")
			}
			if (test.name == "users" || test.name == "users_country") && result["total"].(float64) < 1 {
				t.Fatal("no SMS users")
			}
		})
	}
}

func TestSyncOTPJobsRollsBack(t *testing.T) {
	if os.Getenv("ATELYAM_TEST_DATABASE") != "1" {
		t.Skip("set ATELYAM_TEST_DATABASE=1 to check the local database")
	}
	config := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(os.Getenv("POSTGRES_USER"), os.Getenv("POSTGRES_PASSWORD")),
		Host:   env("POSTGRES_HOST", "db") + ":" + env("POSTGRES_PORT", "5432"),
		Path:   "/" + os.Getenv("POSTGRES_DB"),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, config.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	var sourceID int64
	if err := tx.QueryRow(ctx, `INSERT INTO mobile_otps(phone,otp,validate,send,created)
		VALUES('00000000','0000',false,false,now()) RETURNING id`).Scan(&sourceID); err != nil {
		t.Fatal(err)
	}
	if err := syncOTPJobs(ctx, tx); err != nil {
		t.Fatal(err)
	}
	var jobID int64
	var partCount int
	if err := tx.QueryRow(ctx, `SELECT id,part_count FROM atelyam_sms_jobs
		WHERE kind='otp' AND region='TM' AND source_id=$1 AND state='pending'`, sourceID).Scan(&jobID, &partCount); err != nil {
		t.Fatal(err)
	}
	if partCount != 1 {
		t.Fatalf("OTP reserved %d SMS parts, want 1", partCount)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO atelyam_sms_attempts(job_id,part_count) VALUES($1,3)`, jobID); err != nil {
		t.Fatal(err)
	}
	var reserved int
	if err := tx.QueryRow(ctx, `SELECT SUM(part_count) FROM atelyam_sms_attempts WHERE job_id=$1`, jobID).Scan(&reserved); err != nil || reserved != 3 {
		t.Fatalf("SMS part quota reservation = %d, error = %v", reserved, err)
	}
	var selectedID int64
	var selectedKind string
	if err := tx.QueryRow(ctx, `SELECT j.id FROM atelyam_sms_jobs j
		LEFT JOIN atelyam_sms_campaigns c ON c.id=j.campaign_id
		WHERE j.state='pending' AND (j.kind='otp' OR c.state='active')
		ORDER BY CASE WHEN j.kind='otp' THEN 0 ELSE 1 END,j.created_at,j.id
		FOR UPDATE OF j SKIP LOCKED LIMIT 1`).Scan(&selectedID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT kind FROM atelyam_sms_jobs WHERE id=$1`, selectedID).Scan(&selectedKind); err != nil {
		t.Fatal(err)
	}
	if selectedKind != "otp" || jobID == 0 {
		t.Fatal("OTP was not available before campaign jobs")
	}
	var missing int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM (
		SELECT 'TM'::text AS region,id FROM mobile_otps
		WHERE NOT send AND NOT validate AND phone ~ '^[0-9]{8}$' AND created>now()-interval '10 minutes'
		UNION ALL
		SELECT 'UZ'::text AS region,id FROM mobile_uzotps
		WHERE NOT send AND NOT validate AND phone ~ '^[0-9]{9}$' AND created>now()-interval '10 minutes'
	) source LEFT JOIN atelyam_sms_jobs job
	ON job.kind='otp' AND job.region=source.region AND job.source_id=source.id
	WHERE job.id IS NULL`).Scan(&missing); err != nil {
		t.Fatal(err)
	}
	if missing != 0 {
		t.Fatalf("%d eligible OTPs were not queued", missing)
	}
}
