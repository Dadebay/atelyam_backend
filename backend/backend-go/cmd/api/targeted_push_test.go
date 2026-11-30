package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFCMRequestUsesServiceAccountAndDeviceToken(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		switch r.URL.Path {
		case "/token":
			if err := r.ParseForm(); err != nil || r.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" || len(strings.Split(r.Form.Get("assertion"), ".")) != 3 {
				t.Error("invalid OAuth assertion")
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "test-access-token"})
		case "/v1/projects/test-project/messages:send":
			if r.Header.Get("Authorization") != "Bearer test-access-token" {
				t.Error("missing bearer token")
			}
			var data struct {
				Message struct {
					Token        string `json:"token"`
					Notification struct {
						Title string `json:"title"`
						Body  string `json:"body"`
					} `json:"notification"`
				} `json:"message"`
			}
			if err := json.NewDecoder(r.Body).Decode(&data); err != nil || data.Message.Token != "device-token" || data.Message.Notification.Title != "Title" || data.Message.Notification.Body != "Body" {
				t.Error("wrong FCM payload")
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"name": "test-message"})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	f := &fcmClient{
		account: serviceAccount{ProjectID: "test-project", ClientEmail: "test@example.com"},
		key:     key, http: &http.Client{Timeout: time.Second},
		tokenURL: server.URL + "/token", apiBase: server.URL + "/v1/projects/",
	}
	token, err := f.accessToken(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.send(context.Background(), token, "device-token", "Title", "Body"); err != nil {
		t.Fatal(err)
	}
	if requests != 2 {
		t.Fatalf("expected 2 requests, got %d", requests)
	}
}
