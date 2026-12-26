package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func rejectRequest(s *server, actor, id int64, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r.SetPathValue("id", fmt.Sprint(id))
	w := httptest.NewRecorder()
	s.rejectBusiness(w, r, adminUser{ID: int(actor)}, nil)
	return w
}

func TestRejectBusinessRequiresReason(t *testing.T) {
	for _, body := range []string{"", `{}`, `{"reason":"  "}`, `{"reason":"` + strings.Repeat("ý", 301) + `"}`} {
		if w := rejectRequest(&server{}, 1, 1, body); w.Code != http.StatusBadRequest {
			t.Fatalf("body %.20q: %d", body, w.Code)
		}
	}
}

func TestRejectBusinessStoresDecision(t *testing.T) {
	database := os.Getenv("POSTGRES_DB")
	if os.Getenv("ATELYAM_REJECT_TEST_DATABASE") != "1" || !strings.HasPrefix(database, "atelyam_reject_test") {
		t.Skip("requires an isolated atelyam_reject_test database")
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
	var id, owner int64
	if err := db.QueryRow(ctx, `SELECT b.id,a.user_id FROM mobile_categoryuser b JOIN mobile_account a ON a.id=b.user_id WHERE b.status='pending' LIMIT 1`).Scan(&id, &owner); err != nil {
		t.Fatal(err)
	}
	w := rejectRequest(s, owner, id, `{"reason":"Surat nädogry"}`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), fmt.Sprintf(`"ownerId":%d`, owner)) {
		t.Fatalf("reject: %d %s", w.Code, w.Body.String())
	}
	var status, event string
	if err := db.QueryRow(ctx, `SELECT b.status,e.new_value FROM mobile_categoryuser b JOIN atelyam_admin_events e ON e.target_id=b.id AND e.target_kind='business' AND e.action='reject' WHERE b.id=$1 ORDER BY e.id DESC LIMIT 1`, id).Scan(&status, &event); err != nil {
		t.Fatal(err)
	}
	if status != "inactive" || event != "inactive: Surat nädogry" {
		t.Fatalf("stored %q %q", status, event)
	}
	if w := rejectRequest(s, owner, id, `{"reason":"again"}`); w.Code != http.StatusConflict {
		t.Fatalf("second reject: %d", w.Code)
	}
}
