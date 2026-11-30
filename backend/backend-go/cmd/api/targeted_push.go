package main

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const fcmScope = "https://www.googleapis.com/auth/firebase.messaging"
const googleTokenURL = "https://oauth2.googleapis.com/token"
const fcmAPIBase = "https://fcm.googleapis.com/v1/projects/"

var requestIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type pushInput struct {
	RequestID string `json:"requestId"`
	Title     string `json:"title"`
	Body      string `json:"body"`
}

type serviceAccount struct {
	ProjectID   string `json:"project_id"`
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
}

type fcmClient struct {
	account  serviceAccount
	key      *rsa.PrivateKey
	http     *http.Client
	tokenURL string
	apiBase  string
}

func loadFCMClient(path string) (*fcmClient, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var account serviceAccount
	if err := json.Unmarshal(data, &account); err != nil {
		return nil, err
	}
	if account.ProjectID == "" || account.ClientEmail == "" || account.PrivateKey == "" {
		return nil, errors.New("incomplete FCM service account")
	}
	block, _ := pem.Decode([]byte(account.PrivateKey))
	if block == nil {
		return nil, errors.New("invalid FCM private key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("FCM private key is not RSA")
	}
	return &fcmClient{account: account, key: key, http: &http.Client{Timeout: 12 * time.Second}, tokenURL: googleTokenURL, apiBase: fcmAPIBase}, nil
}

func (f *fcmClient) signedAssertion(now time.Time) (string, error) {
	encode := func(value any) (string, error) {
		data, err := json.Marshal(value)
		return base64.RawURLEncoding.EncodeToString(data), err
	}
	header, err := encode(map[string]string{"alg": "RS256", "typ": "JWT"})
	if err != nil {
		return "", err
	}
	claims, err := encode(map[string]any{
		"iss":   f.account.ClientEmail,
		"scope": fcmScope,
		"aud":   f.tokenURL,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	})
	if err != nil {
		return "", err
	}
	unsigned := header + "." + claims
	hash := sha256.Sum256([]byte(unsigned))
	signature, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, hash[:])
	if err != nil {
		return "", err
	}
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

func (f *fcmClient) accessToken(ctx context.Context) (string, error) {
	assertion, err := f.signedAssertion(time.Now())
	if err != nil {
		return "", err
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := f.http.Do(req)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("OAuth token request returned %d", response.StatusCode)
	}
	var result struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&result); err != nil || result.AccessToken == "" {
		return "", errors.New("OAuth token response is invalid")
	}
	return result.AccessToken, nil
}

func (f *fcmClient) send(ctx context.Context, accessToken, deviceToken, title, body string) error {
	payload, err := json.Marshal(map[string]any{
		"message": map[string]any{
			"token":        deviceToken,
			"notification": map[string]string{"title": title, "body": body},
		},
	})
	if err != nil {
		return err
	}
	endpoint := f.apiBase + url.PathEscape(f.account.ProjectID) + "/messages:send"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(string(payload)))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	response, err := f.http.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("FCM returned %d", response.StatusCode)
	}
	return nil
}

func (s *server) sendUserPush(w http.ResponseWriter, r *http.Request, actor adminUser, _ []byte) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, http.StatusBadRequest, "Invalid user")
		return
	}
	var input pushInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		fail(w, http.StatusBadRequest, "Invalid notification")
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	input.Body = strings.TrimSpace(input.Body)
	if !requestIDPattern.MatchString(input.RequestID) || utf8.RuneCountInString(input.Title) < 1 || utf8.RuneCountInString(input.Title) > 100 || strings.ContainsAny(input.Title, "\r\n") || utf8.RuneCountInString(input.Body) < 1 || utf8.RuneCountInString(input.Body) > 500 {
		fail(w, http.StatusBadRequest, "Invalid notification")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	rows, err := s.db.Query(ctx, `WITH latest AS (
		SELECT DISTINCT ON (d.device) d.device,d.account_id FROM notifications_devices d
		WHERE d.device IS NOT NULL AND d.device<>''
		ORDER BY d.device,d.last_registered_at DESC NULLS LAST,d.id DESC
	) SELECT l.device FROM latest l JOIN mobile_account a ON a.id=l.account_id
	JOIN auth_user u ON u.id=a.user_id WHERE u.id=$1 AND u.is_active LIMIT 101`, id)
	if err != nil {
		log.Printf("push tokens: %v", err)
		fail(w, http.StatusInternalServerError, "Could not load devices")
		return
	}
	var tokens []string
	for rows.Next() {
		var token string
		if err := rows.Scan(&token); err != nil {
			rows.Close()
			fail(w, http.StatusInternalServerError, "Could not load devices")
			return
		}
		tokens = append(tokens, token)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		fail(w, http.StatusInternalServerError, "Could not load devices")
		return
	}
	if len(tokens) == 0 {
		fail(w, http.StatusConflict, "This user has no registered device")
		return
	}
	if len(tokens) > 100 {
		fail(w, http.StatusConflict, "Too many devices for this user")
		return
	}
	client, err := loadFCMClient(env("FCM_CREDENTIAL_FILE", "/run/fcm/atelyam.json"))
	if err != nil {
		log.Printf("FCM configuration: %v", err)
		fail(w, http.StatusServiceUnavailable, "Push service is unavailable")
		return
	}
	command, err := s.db.Exec(ctx, `INSERT INTO atelyam_admin_pushes (request_id,actor_user_id,target_user_id,title,body,state) VALUES ($1,$2,$3,$4,$5,'sending') ON CONFLICT (request_id) DO NOTHING`, input.RequestID, actor.ID, id, input.Title, input.Body)
	if err != nil {
		log.Printf("push audit insert: %v", err)
		fail(w, http.StatusInternalServerError, "Could not prepare notification")
		return
	}
	if command.RowsAffected() == 0 {
		var state string
		var sent, failed int
		var previousTitle, previousBody string
		if err := s.db.QueryRow(ctx, `SELECT state,sent_count,failed_count,title,body FROM atelyam_admin_pushes WHERE request_id=$1 AND actor_user_id=$2 AND target_user_id=$3`, input.RequestID, actor.ID, id).Scan(&state, &sent, &failed, &previousTitle, &previousBody); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				fail(w, http.StatusConflict, "Notification request ID already used")
			} else {
				fail(w, http.StatusInternalServerError, "Could not read notification status")
			}
			return
		}
		if previousTitle != input.Title || previousBody != input.Body {
			fail(w, http.StatusConflict, "Notification request ID already used")
			return
		}
		if state == "sending" {
			fail(w, http.StatusConflict, "Notification is already processing")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"sent": sent, "failed": failed})
		return
	}
	accessToken, err := client.accessToken(ctx)
	if err != nil {
		log.Printf("FCM OAuth: %v", err)
		_, _ = s.db.Exec(context.Background(), `UPDATE atelyam_admin_pushes SET state='failed',failed_count=$2,finished_at=now() WHERE request_id=$1`, input.RequestID, len(tokens))
		fail(w, http.StatusBadGateway, "Push service authentication failed")
		return
	}
	sent, failed := 0, 0
	for _, token := range tokens {
		if err := client.send(ctx, accessToken, token, input.Title, input.Body); err != nil {
			failed++
			log.Printf("FCM send to user %d failed: %v", id, err)
		} else {
			sent++
		}
	}
	state := "sent"
	if sent == 0 {
		state = "failed"
	}
	finishCtx, finishCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer finishCancel()
	if _, err := s.db.Exec(finishCtx, `UPDATE atelyam_admin_pushes SET state=$2,sent_count=$3,failed_count=$4,finished_at=now() WHERE request_id=$1`, input.RequestID, state, sent, failed); err != nil {
		log.Printf("push audit update: %v", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"sent": sent, "failed": failed})
}
