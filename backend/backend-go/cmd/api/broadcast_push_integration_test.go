package main

import (
	"context"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestEligiblePushTokensWithDatabase(t *testing.T) {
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
	audiences, err := (&server{db: db}).eligiblePushTokens(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(audiences.all) != len(audiences.business)+len(audiences.customer)+audiences.unlinked {
		t.Fatalf("audience counts do not partition all tokens: all=%d business=%d customer=%d unlinked=%d",
			len(audiences.all), len(audiences.business), len(audiences.customer), audiences.unlinked)
	}
	if audiences.unlinked == 0 {
		t.Fatal("expected legacy tokens in the local database")
	}
}
