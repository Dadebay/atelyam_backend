package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func isolatedServer(t *testing.T) *server {
	t.Helper()
	database := os.Getenv("POSTGRES_DB")
	if os.Getenv("ATELYAM_REJECT_TEST_DATABASE") != "1" || !strings.HasPrefix(database, "atelyam_reject_test") {
		t.Skip("requires an isolated atelyam_reject_test database")
	}
	config := &url.URL{Scheme: "postgres", User: url.UserPassword(os.Getenv("POSTGRES_USER"), os.Getenv("POSTGRES_PASSWORD")),
		Host: env("POSTGRES_HOST", "db") + ":" + env("POSTGRES_PORT", "5432"), Path: "/" + database}
	db, err := pgxpool.New(context.Background(), config.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return &server{db: db}
}

func mustExec(t *testing.T, s *server, sql string, args ...any) {
	t.Helper()
	if _, err := s.db.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func TestOTPReminderCountsOnlyCurrentUnsentCodes(t *testing.T) {
	s := isolatedServer(t)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var tokens, titles []string
	fcm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "x"})
			return
		}
		var data struct {
			Message struct {
				Token        string
				Notification struct{ Title string }
			}
		}
		_ = json.NewDecoder(r.Body).Decode(&data)
		tokens, titles = append(tokens, data.Message.Token), append(titles, data.Message.Notification.Title)
	}))
	defer fcm.Close()
	client := &fcmClient{account: serviceAccount{ProjectID: "p", ClientEmail: "e"}, key: key,
		http: http.DefaultClient, tokenURL: fcm.URL + "/token", apiBase: fcm.URL + "/"}
	remind := func() {
		t.Helper()
		if err := s.remindUnsentOTPs(context.Background(), client); err != nil {
			t.Fatal(err)
		}
	}

	mustExec(t, s, `DELETE FROM mobile_otps`)
	mustExec(t, s, `DELETE FROM mobile_uzotps`)
	mustExec(t, s, `DELETE FROM notifications_devices`)
	mustExec(t, s, `INSERT INTO notifications_devices(device,account_id,platform,model,os_version)
		SELECT v.device,a.id,v.platform,'','' FROM mobile_account a JOIN auth_user u ON u.id=a.user_id,
		(VALUES('phone','android'),('iphone','ios')) v(device,platform) WHERE u.username='62990344'`)
	add := func(phone, age string, sent, used bool) {
		t.Helper()
		mustExec(t, s, `INSERT INTO mobile_otps(phone,otp,validate,send,created) VALUES($1,'1234',$2,$3,now()-$4::interval)`, phone, used, sent, age)
	}
	add("61000001", "30 seconds", false, false) // still being sent
	add("61000002", "2 days", false, false)     // nobody waits any more
	add("61000003", "3 hours", false, false)    // replaced by the sent code below
	add("61000003", "2 hours", true, false)
	add("61000004", "1 hour", false, true) // already used
	remind()
	if len(tokens) != 0 {
		t.Fatalf("unexpected reminder: %v", titles)
	}
	add("61000005", "1 hour", false, false)
	add("61000006", "3 hours", false, false)
	remind()
	if fmt.Sprint(tokens) != "[phone]" || titles[0] != "2 OTP kodu gönderilmedi" {
		t.Fatalf("reminder: %v %v", tokens, titles)
	}
}

func TestRemoveAdminAccount(t *testing.T) {
	s := isolatedServer(t)
	ctx := context.Background()
	remove := func(actor, id int) int {
		r := httptest.NewRequest(http.MethodDelete, "/", nil)
		r.SetPathValue("id", fmt.Sprint(id))
		w := httptest.NewRecorder()
		s.removeAdminAccount(w, r, adminUser{ID: actor, Superuser: true}, nil)
		return w.Code
	}
	newAdmin := func(name string) (id int) {
		if err := s.db.QueryRow(ctx, `INSERT INTO auth_user(username,password,first_name,last_name,email,is_staff,is_superuser,is_active,date_joined)
			VALUES($1,'x','','','',true,true,true,now()) RETURNING id`, name+fmt.Sprint(time.Now().UnixNano())).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	actor, plain, customer, phone := newAdmin("actor"), newAdmin("plain"), newAdmin("customer"), newAdmin("phone")
	mustExec(t, s, `INSERT INTO mobile_account(user_id,user_name,created) VALUES($1,'c',now())`, customer)
	mustExec(t, s, `INSERT INTO atelyam_sms_device_tokens(label,actor_user_id,token_hash) VALUES('t',$1,$2)`, phone, tokenHash(fmt.Sprint(phone)))
	mustExec(t, s, `INSERT INTO atelyam_admin_sessions(token_hash,csrf_hash,user_id,expires_at) VALUES($1,$1,$2,now()+interval '1 hour')`, tokenHash(fmt.Sprint("s", plain)), plain)

	for _, c := range []struct{ actor, id, want int }{
		{actor, actor, 409}, {actor, phone, 409}, {actor, plain, 200}, {actor, plain, 404}, {actor, customer, 200}, {plain, actor, 403},
	} {
		if got := remove(c.actor, c.id); got != c.want {
			t.Fatalf("%d removes %d: got %d want %d", c.actor, c.id, got, c.want)
		}
	}
	var state string
	if err := s.db.QueryRow(ctx, `SELECT string_agg(is_staff::text||is_superuser::text||is_active::text,' ' ORDER BY id) FROM auth_user WHERE id=ANY($1)`, []int{plain, customer, phone}).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "falsefalsefalse falsefalsetrue truetruetrue" {
		t.Fatalf("state %q", state)
	}
	var open int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM atelyam_admin_sessions WHERE user_id=$1 AND revoked_at IS NULL`, plain).Scan(&open); err != nil || open != 0 {
		t.Fatalf("open sessions %d %v", open, err)
	}
}

func TestInactiveAudience(t *testing.T) {
	s := isolatedServer(t)
	ctx := context.Background()
	mustExec(t, s, `DELETE FROM notifications_devices`)
	mustExec(t, s, `DELETE FROM mobile_appsession`)
	account := func(name string) (id int) {
		if err := s.db.QueryRow(ctx, `WITH u AS (INSERT INTO auth_user(username,password,first_name,last_name,email,is_staff,is_superuser,is_active,date_joined)
			VALUES($1,'x','','','',false,false,true,now()) RETURNING id)
			INSERT INTO mobile_account(user_id,user_name,created) SELECT id,'x',now() FROM u RETURNING id`, name+fmt.Sprint(time.Now().UnixNano())).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	device := func(token string, account any, age string) {
		mustExec(t, s, `INSERT INTO notifications_devices(device,account_id,platform,model,os_version,last_registered_at) VALUES($1,$2,'','','',now()-$3::interval)`, token, account, age)
	}
	old, fresh, twoPhones := account("old"), account("fresh"), account("two")
	device("old", old, "8 days")
	device("fresh", fresh, "1 day")
	device("spare", twoPhones, "20 days") // owner is active on another phone
	device("main", twoPhones, "1 hour")
	mustExec(t, s, `INSERT INTO notifications_devices(device,platform,model,os_version) VALUES('legacy','','','')`)
	tokens, err := s.eligiblePushTokens(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(tokens.inactive, ",")
	if (got != "old,legacy" && got != "legacy,old") || len(tokens.inactiveUsers) != 1 || tokens.inactiveUnlinked != 1 || len(tokens.all) != 5 {
		t.Fatalf("inactive %q users %d unlinked %d all %d", got, len(tokens.inactiveUsers), tokens.inactiveUnlinked, len(tokens.all))
	}
	mustExec(t, s, `INSERT INTO atelyam_admin_broadcasts(request_id,actor_user_id,audience,title,body,state,device_count)
		SELECT gen_random_uuid(),min(id),'inactive','t','b','sent',1 FROM auth_user`)
}

func TestOTPHistoryListsWaitingCodes(t *testing.T) {
	s := isolatedServer(t)
	mustExec(t, s, `TRUNCATE atelyam_sms_jobs CASCADE`)
	mustExec(t, s, `DELETE FROM mobile_otps`)
	mustExec(t, s, `DELETE FROM mobile_uzotps`)
	mustExec(t, s, `INSERT INTO mobile_otps(id,phone,otp,validate,send,created) VALUES
		(1,'61000001','1111',false,false,now()-interval '1 day'),
		(2,'61000002','2222',false,false,now()-interval '3 hours'),
		(3,'61000002','3333',false,false,now()-interval '2 hours'),
		(4,'61000004','4444',true,false,now()-interval '1 hour'),
		(5,'61000005','5555',false,false,now()-interval '1 minute'),
		(6,'61000006','6666',false,false,now()-interval '4 hours')`)
	mustExec(t, s, `INSERT INTO atelyam_sms_jobs(kind,region,source_id,phone,message,state,finished_at) VALUES
		('otp','TM',1,'+99361000001','ATELYAM kodunuz: 1111','cancelled',now()),
		('otp','TM',6,'+99361000006','ATELYAM kodunuz: 6666','failed',now()-interval '4 hours')`)
	mustExec(t, s, `INSERT INTO atelyam_sms_jobs(kind,region,source_id,phone,message,state,lease_hash,lease_until) VALUES
		('otp','TM',5,'+99361000005','ATELYAM kodunuz: 5555','leased',decode(repeat('aa',32),'hex'),now()+interval '1 minute')`)
	w := httptest.NewRecorder()
	s.smsOTPHistory(w, httptest.NewRequest(http.MethodGet, "/?limit=10", nil), adminUser{}, nil)
	var data struct{ Items []smsOTPHistoryItem }
	if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil || w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var got []string
	for _, item := range data.Items {
		got = append(got, fmt.Sprint(item.SourceID, item.State, item.CanRetry))
	}
	if strings.Join(got, " | ") != "5 waiting false | 3 waiting true | 6 failed true | 1 waiting true" &&
		strings.Join(got, "|") != "5waitingfalse|3waitingtrue|6failedtrue|1waitingtrue" {
		t.Fatalf("history %q", got)
	}
}

func TestOTPClaimSendsLastDayOnly(t *testing.T) {
	s := isolatedServer(t)
	mustExec(t, s, `TRUNCATE mobile_otps,mobile_uzotps,atelyam_sms_jobs,atelyam_sms_attempts RESTART IDENTITY CASCADE`)
	// Rows get ids 1-8 in this order; the jobs below refer to them.
	mustExec(t, s, `INSERT INTO mobile_otps(phone,otp,validate,send,created) VALUES
		('61000001','1111',false,false,now()-interval '23 hours'), -- expired under the old rule, cancelled
		('61000002','2222',false,false,now()-interval '25 hours'), -- too old
		('61000003','3333',false,false,now()-interval '3 hours'),  -- replaced by 4
		('61000003','4444',false,false,now()-interval '2 hours'),
		('61000005','5555',true,false,now()-interval '1 hour'),    -- used
		('61000006','6666',false,false,now()-interval '1 hour'),   -- failed just now
		('61000007','7777',false,true,now()-interval '1 hour'),    -- sent
		('61000008','8888',false,false,now())`)
	mustExec(t, s, `INSERT INTO mobile_uzotps(phone,otp,validate,send,created) VALUES('901000001','9999',false,false,now()-interval '5 hours')`)
	mustExec(t, s, `INSERT INTO atelyam_sms_jobs(kind,region,source_id,phone,message,state,finished_at) VALUES
		('otp','TM',1,'+99361000001','ATELYAM kodunuz: 1111','cancelled',now()),
		('otp','TM',6,'+99361000006','ATELYAM kodunuz: 6666','failed',now())`)
	mustExec(t, s, `INSERT INTO atelyam_sms_attempts(job_id) SELECT id FROM atelyam_sms_jobs WHERE state='failed'`)
	pending := func() float64 {
		t.Helper()
		w := httptest.NewRecorder()
		s.smsDashboard(w, httptest.NewRequest(http.MethodGet, "/", nil), adminUser{}, nil)
		var data map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil || w.Code != 200 {
			t.Fatalf("dashboard %d %s", w.Code, w.Body)
		}
		return data["pendingOtp"].(float64)
	}
	if got := pending(); got != 4 {
		t.Fatalf("pending = %v, want 4", got)
	}
	got := map[string]bool{}
	for {
		w := httptest.NewRecorder()
		s.smsClaim(w, httptest.NewRequest(http.MethodPost, "/sms/claim?kind=otp", nil), adminUser{}, nil)
		var data struct{ Job *smsJob }
		if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil || w.Code != 200 {
			t.Fatalf("claim %d %s", w.Code, w.Body)
		}
		if data.Job == nil {
			break
		}
		if got[data.Job.Phone+data.Job.Message[len(data.Job.Message)-4:]] {
			t.Fatal("code claimed twice")
		}
		got[data.Job.Phone+data.Job.Message[len(data.Job.Message)-4:]] = true
		body := fmt.Sprintf(`{"leaseToken":%q,"sent":true}`, data.Job.LeaseToken)
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		r.SetPathValue("id", fmt.Sprint(data.Job.ID))
		w = httptest.NewRecorder()
		s.smsResult(w, r, adminUser{}, nil)
		if w.Code != 200 {
			t.Fatalf("result %d %s", w.Code, w.Body)
		}
	}
	want := map[string]bool{"+993610000011111": true, "+993610000034444": true, "+993610000088888": true, "+9989010000019999": true}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("claimed %v, want %v", got, want)
	}
	if got := pending(); got != 0 {
		t.Fatalf("pending after sending = %v", got)
	}
}

func TestFailedOTPIsRetriedWithPauses(t *testing.T) {
	s := isolatedServer(t)
	mustExec(t, s, `TRUNCATE mobile_otps,mobile_uzotps,atelyam_sms_jobs,atelyam_sms_attempts RESTART IDENTITY CASCADE`)
	mustExec(t, s, `INSERT INTO mobile_otps(phone,otp,validate,send,created) VALUES('61000001','1111',false,false,now())`)
	claim := func() *smsJob {
		t.Helper()
		w := httptest.NewRecorder()
		s.smsClaim(w, httptest.NewRequest(http.MethodPost, "/sms/claim?kind=otp", nil), adminUser{}, nil)
		var data struct{ Job *smsJob }
		if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil || w.Code != 200 {
			t.Fatalf("claim %d %s", w.Code, w.Body)
		}
		return data.Job
	}
	for try := 1; try <= 5; try++ {
		job := claim()
		if job == nil {
			t.Fatalf("try %d was not offered", try)
		}
		if try == 2 { // the phone vanished: the lease ends without a result
			mustExec(t, s, `UPDATE atelyam_sms_jobs SET lease_until=now()-interval '1 second'`)
		} else {
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(fmt.Sprintf(`{"leaseToken":%q,"sent":false,"errorCode":"SMS_FAILED"}`, job.LeaseToken)))
			r.SetPathValue("id", fmt.Sprint(job.ID))
			w := httptest.NewRecorder()
			s.smsResult(w, r, adminUser{}, nil)
			if w.Code != 200 {
				t.Fatalf("result %d %s", w.Code, w.Body)
			}
		}
		if claim() != nil {
			t.Fatalf("try %d repeated without a pause", try)
		}
		mustExec(t, s, `UPDATE atelyam_sms_jobs SET finished_at=now()-$1*interval '5 minutes'-interval '1 second'`, try)
	}
	if claim() != nil {
		t.Fatal("a sixth automatic try was offered")
	}
}
