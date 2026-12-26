package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

func (s *server) broadcastStatusByID(ctx context.Context, id string) (broadcastStatus, error) {
	status := broadcastStatus{}
	var sent, failed, unknown, pending, sending int64
	err := s.db.QueryRow(ctx, `SELECT b.request_id::text,b.state,b.device_count,
		COUNT(d.device_token) FILTER (WHERE d.state='sent'),
		COUNT(d.device_token) FILTER (WHERE d.state='failed'),
		COUNT(d.device_token) FILTER (WHERE d.state='unknown'),
		COUNT(d.device_token) FILTER (WHERE d.state='pending'),
		COUNT(d.device_token) FILTER (WHERE d.state='sending')
		FROM atelyam_admin_broadcasts b
		LEFT JOIN atelyam_admin_broadcast_deliveries d ON d.request_id=b.request_id
		WHERE b.request_id=$1 GROUP BY b.request_id`, id).
		Scan(&status.RequestID, &status.State, &status.Total, &sent, &failed, &unknown, &pending, &sending)
	if err != nil {
		return status, err
	}
	status.Sent, status.Failed, status.Unknown = int(sent), int(failed), int(unknown)
	status.Pending = int(pending + sending)
	return status, nil
}

func (s *server) broadcastPushStatus(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	id := r.PathValue("id")
	if !requestIDPattern.MatchString(id) {
		fail(w, 400, "Invalid notification request ID")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	status, err := s.broadcastStatusByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Notification not found")
	} else if err != nil {
		log.Printf("broadcast status: %v", err)
		fail(w, 500, "Could not load notification status")
	} else {
		writeJSON(w, 200, status)
	}
}

func (s *server) broadcastPush(w http.ResponseWriter, r *http.Request, actor adminUser, _ []byte) {
	var input broadcastInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		fail(w, 400, "Invalid notification")
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	input.Body = strings.TrimSpace(input.Body)
	if !requestIDPattern.MatchString(input.RequestID) || (input.Audience != "all" && input.Audience != "business" && input.Audience != "customer" && input.Audience != "inactive") ||
		utf8.RuneCountInString(input.Title) < 1 || utf8.RuneCountInString(input.Title) > 100 || strings.ContainsAny(input.Title, "\r\n") ||
		utf8.RuneCountInString(input.Body) < 1 || utf8.RuneCountInString(input.Body) > 500 || input.ExpectedDeviceCount < 1 {
		fail(w, 400, "Invalid notification")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	var oldActor int
	var oldAudience, oldTitle, oldBody string
	err := s.db.QueryRow(ctx, `SELECT actor_user_id,audience,title,body FROM atelyam_admin_broadcasts WHERE request_id=$1`, input.RequestID).
		Scan(&oldActor, &oldAudience, &oldTitle, &oldBody)
	if err == nil {
		if oldActor != actor.ID || oldAudience != input.Audience || oldTitle != input.Title || oldBody != input.Body {
			fail(w, 409, "Notification request ID already used")
			return
		}
		status, statusErr := s.broadcastStatusByID(ctx, input.RequestID)
		if statusErr != nil {
			fail(w, 500, "Could not load notification status")
			return
		}
		writeJSON(w, 200, status)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		log.Printf("broadcast duplicate lookup: %v", err)
		fail(w, 500, "Could not prepare notification")
		return
	}
	audiences, err := s.eligiblePushTokens(ctx)
	if err != nil {
		log.Printf("push audience tokens: %v", err)
		fail(w, 500, "Could not load devices")
		return
	}
	tokens := audiences.forAudience(input.Audience)
	if len(tokens) == 0 {
		fail(w, 409, "No registered devices in this audience")
		return
	}
	if len(tokens) != input.ExpectedDeviceCount {
		fail(w, 409, "Audience changed. Refresh the count before sending")
		return
	}
	if _, err := loadFCMClient(env("FCM_CREDENTIAL_FILE", "/run/fcm/atelyam.json")); err != nil {
		log.Printf("FCM configuration: %v", err)
		fail(w, 503, "Push service is unavailable")
		return
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(w, 500, "Could not prepare notification")
		return
	}
	defer tx.Rollback(context.Background())
	command, err := tx.Exec(ctx, `INSERT INTO atelyam_admin_broadcasts
		(request_id,actor_user_id,audience,title,body,state,device_count)
		VALUES ($1,$2,$3,$4,$5,'queued',$6) ON CONFLICT (request_id) DO NOTHING`,
		input.RequestID, actor.ID, input.Audience, input.Title, input.Body, len(tokens))
	if err != nil {
		log.Printf("broadcast audit insert: %v", err)
		fail(w, 500, "Could not prepare notification")
		return
	}
	if command.RowsAffected() == 0 {
		fail(w, 409, "Notification request ID already used")
		return
	}
	_, err = tx.Exec(ctx, `INSERT INTO atelyam_admin_broadcast_deliveries(request_id,device_token)
		SELECT $1,token FROM unnest($2::text[]) AS token`, input.RequestID, tokens)
	if err != nil {
		log.Printf("broadcast recipients insert: %v", err)
		fail(w, 500, "Could not prepare notification")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		log.Printf("broadcast commit: %v", err)
		fail(w, 500, "Could not prepare notification")
		return
	}
	s.startBroadcast(input.RequestID, false)
	writeJSON(w, 202, broadcastStatus{RequestID: input.RequestID, State: "queued", Total: len(tokens), Pending: len(tokens)})
}

func (s *server) startBroadcast(id string, recovering bool) {
	s.broadcastMu.Lock()
	if _, running := s.broadcastJobs[id]; running {
		s.broadcastMu.Unlock()
		return
	}
	s.broadcastJobs[id] = struct{}{}
	s.broadcastMu.Unlock()
	go func() {
		defer func() {
			s.broadcastMu.Lock()
			delete(s.broadcastJobs, id)
			s.broadcastMu.Unlock()
		}()
		s.processBroadcast(id, recovering)
	}()
}

func (s *server) recoverBroadcasts() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	rows, err := s.db.Query(ctx, `SELECT b.request_id::text FROM atelyam_admin_broadcasts b
		WHERE b.state IN ('queued','sending') AND EXISTS (
			SELECT 1 FROM atelyam_admin_broadcast_deliveries d WHERE d.request_id=b.request_id)`)
	if err != nil {
		log.Printf("broadcast recovery: %v", err)
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		s.startBroadcast(id, true)
	}
}

func (s *server) processBroadcast(id string, recovering bool) {
	client, err := loadFCMClient(env("FCM_CREDENTIAL_FILE", "/run/fcm/atelyam.json"))
	if err != nil {
		log.Printf("broadcast FCM configuration: %v", err)
		return
	}
	ctx := context.Background()
	var title, body string
	if err := s.db.QueryRow(ctx, `SELECT title,body FROM atelyam_admin_broadcasts WHERE request_id=$1`, id).Scan(&title, &body); err != nil {
		log.Printf("broadcast lookup: %v", err)
		return
	}
	// A process may have sent a token before crashing. Do not automatically
	// repeat that token; resume only the deliveries still marked pending.
	if recovering {
		if _, err := s.db.Exec(ctx, `UPDATE atelyam_admin_broadcast_deliveries SET state='unknown',updated_at=now()
			WHERE request_id=$1 AND state='sending'`, id); err != nil {
			log.Printf("broadcast recovery state: %v", err)
			return
		}
	}
	if _, err := s.db.Exec(ctx, `UPDATE atelyam_admin_broadcasts SET state='sending' WHERE request_id=$1 AND state IN ('queued','sending')`, id); err != nil {
		log.Printf("broadcast start: %v", err)
		return
	}
	accessToken := ""
	var tokenTime time.Time
	loggedSendFailure := false
	for {
		if accessToken == "" || time.Since(tokenTime) > 45*time.Minute {
			tokenCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
			accessToken, err = client.accessToken(tokenCtx)
			cancel()
			if err != nil {
				log.Printf("broadcast OAuth: %v", err)
				return
			}
			tokenTime = time.Now()
		}
		rows, err := s.db.Query(ctx, `UPDATE atelyam_admin_broadcast_deliveries SET state='sending',updated_at=now()
			WHERE request_id=$1 AND device_token IN (
				SELECT device_token FROM atelyam_admin_broadcast_deliveries
				WHERE request_id=$1 AND state='pending' LIMIT 12
			) RETURNING device_token`, id)
		if err != nil {
			log.Printf("broadcast batch: %v", err)
			return
		}
		var batch []string
		for rows.Next() {
			var token string
			if err := rows.Scan(&token); err != nil {
				rows.Close()
				log.Printf("broadcast batch read: %v", err)
				return
			}
			batch = append(batch, token)
		}
		readErr := rows.Err()
		rows.Close()
		if readErr != nil {
			log.Printf("broadcast batch read: %v", readErr)
			return
		}
		if len(batch) == 0 {
			break
		}
		type deliveryResult struct {
			token string
			err   error
		}
		results := make(chan deliveryResult, len(batch))
		var wg sync.WaitGroup
		for _, deviceToken := range batch {
			wg.Add(1)
			go func(token string) {
				defer wg.Done()
				sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
				defer cancel()
				results <- deliveryResult{token, client.send(sendCtx, accessToken, token, title, body)}
			}(deviceToken)
		}
		wg.Wait()
		close(results)
		for result := range results {
			state := "sent"
			if result.err != nil {
				state = "failed"
				if !loggedSendFailure {
					log.Printf("broadcast FCM send failed (first error): %v", result.err)
					loggedSendFailure = true
				}
			}
			if _, err := s.db.Exec(ctx, `UPDATE atelyam_admin_broadcast_deliveries SET state=$3,updated_at=now()
				WHERE request_id=$1 AND device_token=$2 AND state='sending'`, id, result.token, state); err != nil {
				log.Printf("broadcast result save: %v", err)
				return
			}
		}
	}
	var sent, failed, unknown int
	err = s.db.QueryRow(ctx, `SELECT COUNT(*) FILTER (WHERE state='sent'),COUNT(*) FILTER (WHERE state='failed'),
		COUNT(*) FILTER (WHERE state='unknown') FROM atelyam_admin_broadcast_deliveries WHERE request_id=$1`, id).
		Scan(&sent, &failed, &unknown)
	if err != nil {
		log.Printf("broadcast totals: %v", err)
		return
	}
	state := "sent"
	if sent == 0 {
		state = "failed"
	}
	if _, err := s.db.Exec(ctx, `UPDATE atelyam_admin_broadcasts SET state=$2,sent_count=$3,failed_count=$4,
		unknown_count=$5,finished_at=now() WHERE request_id=$1`, id, state, sent, failed, unknown); err != nil {
		log.Printf("broadcast finish: %v", err)
	} else {
		log.Printf("broadcast finished: sent=%d failed=%d unknown=%d", sent, failed, unknown)
	}
}
