package main

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestVisitAnalyticsValidatesRangeAndAccess(t *testing.T) {
	now := time.Date(2026, 11, 28, 20, 0, 0, 0, time.UTC)
	f, err := parseVisitFilter(url.Values{}, now)
	if err != nil || f.To != "2026-11-29" || f.Start.Hour() != 0 || f.End.Sub(f.Start) != 30*24*time.Hour {
		t.Fatalf("bad local dates: %+v %v", f, err)
	}
	for _, query := range []string{"from=bad", "from=2026-12-01&to=2026-11-29", "from=2020-01-01&to=2026-11-29", "kind=anything", "sort=anything", "offset=-1", "limit=999", "q=" + strings.Repeat("a", 101)} {
		rr := httptest.NewRecorder()
		(&server{}).visitAnalytics(rr, httptest.NewRequest("GET", "/analytics/visits?"+query, nil), adminUser{}, nil)
		if rr.Code != 400 {
			t.Errorf("%s: %d", query, rr.Code)
		}
	}
	rr := httptest.NewRecorder()
	s := &server{}
	s.withAdmin(s.visitAnalytics, false)(rr, httptest.NewRequest("GET", "/api/admin/analytics/visits", nil))
	if rr.Code != http.StatusUnauthorized {
		t.Fatal("analytics must require admin authentication")
	}
}

func TestVisitAnalyticsPostgresCounts(t *testing.T) {
	if os.Getenv("ATELYAM_VISIT_TEST_DATABASE") != "1" {
		t.Skip("requires isolated visit analytics database")
	}
	name := os.Getenv("POSTGRES_DB")
	if !strings.HasPrefix(name, "codex_visit_analytics_") {
		t.Fatal("isolated fixture database required")
	}
	config := &url.URL{Scheme: "postgres", User: url.UserPassword(os.Getenv("POSTGRES_USER"), os.Getenv("POSTGRES_PASSWORD")), Host: env("POSTGRES_HOST", "db") + ":" + env("POSTGRES_PORT", "5432"), Path: "/" + name}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, config.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(ctx, `CREATE TABLE mobile_visitevent(visitor_id uuid,user_id bigint,kind text,target_id bigint,occurred_at timestamptz);
 CREATE TABLE mobile_product(id bigint,name text,img text);
 CREATE TABLE mobile_categoryuser(id bigint,"businessName" text,back_photo text);
 CREATE TABLE mobile_hashtags(id bigint,name text,logo text);
 CREATE TABLE mobile_categorytitle(id bigint,name text,img text);
 INSERT INTO mobile_product VALUES(10,'Dress','dress.webp'),(11,'Tunic','tunic.webp');
 INSERT INTO mobile_categoryuser VALUES(1,'Outside',''),(2,'Shop','shop.webp');
 INSERT INTO mobile_hashtags VALUES(3,'Dresses',''); INSERT INTO mobile_categorytitle VALUES(4,'Tailors','');
 INSERT INTO mobile_visitevent(user_id,kind,target_id,occurred_at) VALUES
 (1,'business',1,'2026-11-28 18:59:59+00'),
 (1,'product',10,'2026-11-28 19:05+00'),(1,'product',10,'2026-11-28 19:10+00'),
 (2,'product',10,'2026-11-28 20:00+00'),(2,'product',11,'2026-11-28 19:00+00'),
 (1,'business',2,'2026-11-28 19:00+00'),(1,'category',3,'2026-11-28 23:00+00'),
 (2,'business_category',4,'2026-11-29 18:59:59+00'),(3,'product',10,'2026-11-29 19:00+00');`)
	if err != nil {
		t.Fatal(err)
	}
	s := &server{db: db}
	type result struct {
		Total   visitCount            `json:"total"`
		ByKind  map[string]visitCount `json:"byKind"`
		Daily   []visitDay            `json:"daily"`
		Items   []visitTarget         `json:"items"`
		HasMore bool                  `json:"hasMore"`
	}
	read := func(query string) result {
		t.Helper()
		rr := httptest.NewRecorder()
		s.visitAnalytics(rr, httptest.NewRequest("GET", "/analytics/visits?"+query, nil), adminUser{}, nil)
		if rr.Code != 200 {
			t.Fatalf("HTTP %d: %s", rr.Code, rr.Body)
		}
		var r result
		if err := json.Unmarshal(rr.Body.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	q := "from=2026-11-29&to=2026-11-29&kind=product"
	r := read(q + "&limit=1")
	if r.Total != (visitCount{Visits: 7, Users: 2, Visitors: 2}) || r.ByKind["product"] != (visitCount{Visits: 4, Users: 2, Visitors: 2}) || r.Items[0].ID != 10 || r.Items[0].visitCount != (visitCount{Visits: 3, Users: 2, Visitors: 2}) || !r.HasMore {
		t.Fatalf("wrong unique/count/pagination: %+v", r)
	}
	if len(r.Daily) != 1 || r.Daily[0].Day != "2026-11-29" || r.Daily[0].Visits != 7 {
		t.Fatalf("wrong local day: %+v", r.Daily)
	}
	r = read(q + "&limit=1&offset=1")
	if len(r.Items) != 1 || r.Items[0].ID != 11 || r.HasMore {
		t.Fatal("second page")
	}
	r = read(q + "&q=TuNiC")
	if len(r.Items) != 1 || r.Items[0].ID != 11 {
		t.Fatal("case-insensitive search")
	}
	r = read(q + "&q=%25")
	if len(r.Items) != 0 {
		t.Fatal("search must treat percent literally")
	}
	for _, kind := range []string{"business", "category", "business_category"} {
		r = read("from=2026-11-29&to=2026-11-29&kind=" + kind)
		if len(r.Items) != 1 || r.Items[0].Visits != 1 {
			t.Fatalf("wrong %s ranking", kind)
		}
	}
	r = read("from=2026-11-28&to=2026-11-30")
	if r.Total.Users != 3 || r.Total.Visits != 9 || len(r.Daily) != 3 {
		t.Fatal("period unique users must not sum daily uniques")
	}

	// One installation browses as guest, then signs in: one visitor, one guest visitor,
	// one account. A second guest installation is distinct. Historical clients without
	// installation IDs remain measurable through their authenticated account.
	_, err = db.Exec(ctx, `INSERT INTO mobile_visitevent VALUES
 ('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',NULL,'product',10,'2026-11-28 20:30+00'),
 ('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',NULL,'product',10,'2026-11-28 20:31+00'),
 ('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',4,'product',10,'2026-11-28 20:32+00'),
 ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb',NULL,'product',11,'2026-11-28 20:33+00');`)
	if err != nil {
		t.Fatal(err)
	}
	r = read(q + "&sort=visitors")
	if r.Total != (visitCount{Visits: 11, Users: 3, Visitors: 4, GuestVisitors: 2}) ||
		r.ByKind["product"] != (visitCount{Visits: 8, Users: 3, Visitors: 4, GuestVisitors: 2}) ||
		r.Items[0].visitCount != (visitCount{Visits: 6, Users: 3, Visitors: 3, GuestVisitors: 1}) ||
		r.Daily[0].visitCount != r.Total {
		t.Fatalf("wrong guest/account/installation counts: %+v", r)
	}
	r = read("from=2026-12-01&to=2026-12-03")
	if len(r.Items) != 0 || r.Total.Visits != 0 || len(r.Daily) != 3 {
		t.Fatal("empty periods must include zero days")
	}
}
