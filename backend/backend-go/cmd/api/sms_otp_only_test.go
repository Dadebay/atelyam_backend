package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSMSClaimRejectsUnknownKind(t *testing.T) {
	recorder := httptest.NewRecorder()
	(&server{}).smsClaim(recorder, httptest.NewRequest(http.MethodPost, "/sms/claim?kind=other", nil), adminUser{}, nil)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestSMSClaimOTPOnlyLeavesCampaignPending(t *testing.T) {
	if os.Getenv("ATELYAM_OTP_CLAIM_TEST_DATABASE") != "1" {
		t.Skip("requires the isolated OTP claim fixture database")
	}
	database := os.Getenv("POSTGRES_DB")
	if !strings.HasPrefix(database, "codex_sms_otp_only_") {
		t.Fatal("this test only runs on an isolated fixture database")
	}
	config := &url.URL{Scheme: "postgres", User: url.UserPassword(os.Getenv("POSTGRES_USER"), os.Getenv("POSTGRES_PASSWORD")),
		Host: env("POSTGRES_HOST", "db") + ":" + env("POSTGRES_PORT", "5432"), Path: "/" + database}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, config.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(ctx, `INSERT INTO auth_user(id) VALUES(1);
		INSERT INTO atelyam_sms_campaigns(id,actor_user_id,message,total_count) VALUES('00000000-0000-4000-8000-000000000001',1,'fixture',1);
		INSERT INTO atelyam_sms_jobs(kind,campaign_id,phone,message) VALUES('campaign','00000000-0000-4000-8000-000000000001','+99300000000','fixture');`)
	if err != nil {
		t.Fatal(err)
	}
	s := &server{db: db}
	claim := func(path string) *smsJob {
		t.Helper()
		recorder := httptest.NewRecorder()
		s.smsClaim(recorder, httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}")), adminUser{}, nil)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status %d: %s", recorder.Code, recorder.Body.String())
		}
		var result struct {
			Job *smsJob `json:"job"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Job
	}
	if job := claim("/sms/claim?kind=otp"); job != nil {
		t.Fatal("OTP poll claimed a campaign")
	}
	var attempts int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM atelyam_sms_attempts").Scan(&attempts); err != nil || attempts != 0 {
		t.Fatalf("empty OTP poll consumed quota: %d, %v", attempts, err)
	}
	_, err = db.Exec(ctx, "INSERT INTO mobile_otps(phone,otp,validate,send,created) VALUES('00000000','0000',false,false,now())")
	if err != nil {
		t.Fatal(err)
	}
	if job := claim("/sms/claim?kind=otp"); job == nil || job.Kind != "otp" {
		t.Fatal("new OTP was not claimed")
	}
	if job := claim("/sms/claim?kind=otp"); job != nil {
		t.Fatal("OTP drain continued into a campaign")
	}
	if job := claim("/sms/claim"); job == nil || job.Kind != "campaign" {
		t.Fatal("manual campaign dispatch no longer works")
	}
}
