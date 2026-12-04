package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestResendOldOTPBecomesVisibleAndClaimable(t *testing.T) {
	if os.Getenv("ATELYAM_OTP_RESEND_TEST_DATABASE") != "1" {
		t.Skip("requires an isolated OTP resend fixture database")
	}
	database := os.Getenv("POSTGRES_DB")
	if !strings.HasPrefix(database, "codex_sms_resend_") {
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
	s := &server{db: db}

	for _, fixture := range []struct{ region, table, phone string }{
		{"TM", "mobile_otps", "00000000"},
		{"UZ", "mobile_uzotps", "000000000"},
	} {
		t.Run(fixture.region, func(t *testing.T) {
			var id int64
			if err := db.QueryRow(ctx, `INSERT INTO `+fixture.table+`(phone,otp,validate,send,created)
				VALUES($1,'0000',false,false,now()-interval '6 hours') RETURNING id`, fixture.phone).Scan(&id); err != nil {
				t.Fatal(err)
			}
			pending := func() int {
				t.Helper()
				r := httptest.NewRecorder()
				s.smsDashboard(r, httptest.NewRequest(http.MethodGet, "/sms/dashboard", nil), adminUser{}, nil)
				var data struct {
					Pending int `json:"pendingOtp"`
				}
				if r.Code != http.StatusOK || json.Unmarshal(r.Body.Bytes(), &data) != nil {
					t.Fatalf("dashboard: %d %s", r.Code, r.Body.String())
				}
				return data.Pending
			}
			resend := func() int {
				t.Helper()
				r := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodPost, "/sms/otps/resend", nil)
				req.SetPathValue("region", fixture.region)
				req.SetPathValue("id", strconv.FormatInt(id, 10))
				s.resendOTP(r, req, adminUser{ID: 1}, nil)
				return r.Code
			}
			if got := pending(); got != 0 {
				t.Fatalf("unrequested old OTP must stay excluded: %d", got)
			}
			if got := resend(); got != http.StatusOK {
				t.Fatalf("resend status: %d", got)
			}
			if got := pending(); got != 1 {
				t.Fatalf("explicit resend not visible to automatic runner: %d", got)
			}
			r := httptest.NewRecorder()
			s.smsClaim(r, httptest.NewRequest(http.MethodPost, "/sms/claim?kind=otp", nil), adminUser{}, nil)
			var claim struct {
				Job *smsJob `json:"job"`
			}
			if r.Code != http.StatusOK || json.Unmarshal(r.Body.Bytes(), &claim) != nil || claim.Job == nil || claim.Job.Region != fixture.region {
				t.Fatalf("resend was not claimable: %d %s", r.Code, r.Body.String())
			}
			if got := resend(); got != http.StatusConflict {
				t.Fatalf("leased OTP was queued twice: %d", got)
			}
			body, _ := json.Marshal(map[string]any{"leaseToken": claim.Job.LeaseToken, "sent": true})
			req := httptest.NewRequest(http.MethodPost, "/sms/jobs/result", strings.NewReader(string(body)))
			req.SetPathValue("id", strconv.FormatInt(claim.Job.ID, 10))
			r = httptest.NewRecorder()
			s.smsResult(r, req, adminUser{}, nil)
			if r.Code != http.StatusOK || pending() != 0 {
				t.Fatalf("sent OTP stayed pending: %d %s", r.Code, r.Body.String())
			}
			if _, err := db.Exec(ctx, `UPDATE `+fixture.table+` SET validate=true WHERE id=$1`, id); err != nil {
				t.Fatal(err)
			}
			if got := resend(); got != http.StatusConflict {
				t.Fatalf("used OTP was resent: %d", got)
			}
		})
	}
}
