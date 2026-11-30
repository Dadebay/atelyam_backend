package main

import (
	"context"
	"log"
	"net/http"
	"time"
)

type broadcastInput struct {
	RequestID           string `json:"requestId"`
	Audience            string `json:"audience"`
	Title               string `json:"title"`
	Body                string `json:"body"`
	ExpectedDeviceCount int    `json:"expectedDeviceCount"`
}

type audienceTokens struct {
	all           []string
	business      []string
	customer      []string
	allUsers      map[int64]struct{}
	businessUsers map[int64]struct{}
	customerUsers map[int64]struct{}
	unlinked      int
}

type broadcastStatus struct {
	RequestID string `json:"requestId"`
	State     string `json:"state"`
	Total     int    `json:"total"`
	Sent      int    `json:"sent"`
	Failed    int    `json:"failed"`
	Unknown   int    `json:"unknown"`
	Pending   int    `json:"pending"`
}

func (a audienceTokens) forAudience(audience string) []string {
	switch audience {
	case "business":
		return a.business
	case "customer":
		return a.customer
	default:
		return a.all
	}
}

func (s *server) eligiblePushTokens(ctx context.Context) (audienceTokens, error) {
	result := audienceTokens{
		all: make([]string, 0), business: make([]string, 0), customer: make([]string, 0),
		allUsers: make(map[int64]struct{}), businessUsers: make(map[int64]struct{}), customerUsers: make(map[int64]struct{}),
	}
	rows, err := s.db.Query(ctx, `WITH latest AS (
		SELECT DISTINCT ON (d.device) d.device,d.account_id
		FROM notifications_devices d
		WHERE d.device IS NOT NULL AND d.device<>''
		ORDER BY d.device,d.last_registered_at DESC NULLS LAST,d.id DESC
	)
	SELECT l.device,u.id,COALESCE(u.is_active,false),
		CASE WHEN a.id IS NULL THEN false ELSE EXISTS(SELECT 1 FROM mobile_categoryuser b WHERE b.user_id=a.id) END
	FROM latest l LEFT JOIN mobile_account a ON a.id=l.account_id
	LEFT JOIN auth_user u ON u.id=a.user_id`)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var token string
		var userID *int64
		var active, business bool
		if err := rows.Scan(&token, &userID, &active, &business); err != nil {
			return result, err
		}
		if userID != nil && !active {
			continue
		}
		result.all = append(result.all, token)
		if userID == nil {
			result.unlinked++
			continue
		}
		result.allUsers[*userID] = struct{}{}
		if business {
			result.business = append(result.business, token)
			result.businessUsers[*userID] = struct{}{}
		} else {
			result.customer = append(result.customer, token)
			result.customerUsers[*userID] = struct{}{}
		}
	}
	return result, rows.Err()
}

func (s *server) pushAudiences(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	tokens, err := s.eligiblePushTokens(ctx)
	if err != nil {
		log.Printf("push audience counts: %v", err)
		fail(w, 500, "Could not load audiences")
		return
	}
	var allAccounts, businessAccounts, customerAccounts int64
	err = s.db.QueryRow(ctx, `SELECT COUNT(*),COUNT(*) FILTER (WHERE business),COUNT(*) FILTER (WHERE NOT business)
		FROM (SELECT u.id,EXISTS(SELECT 1 FROM mobile_account a JOIN mobile_categoryuser b ON b.user_id=a.id
			WHERE a.user_id=u.id) AS business FROM auth_user u) accounts`).Scan(&allAccounts, &businessAccounts, &customerAccounts)
	if err != nil {
		log.Printf("push account counts: %v", err)
		fail(w, 500, "Could not load audiences")
		return
	}
	type audienceStats struct {
		Accounts        int64 `json:"accounts"`
		ReachableUsers  int   `json:"reachableUsers"`
		Devices         int   `json:"devices"`
		UnlinkedDevices int   `json:"unlinkedDevices"`
	}
	writeJSON(w, 200, map[string]audienceStats{
		"all":      {allAccounts, len(tokens.allUsers), len(tokens.all), tokens.unlinked},
		"business": {businessAccounts, len(tokens.businessUsers), len(tokens.business), 0},
		"customer": {customerAccounts, len(tokens.customerUsers), len(tokens.customer), 0},
	})
}
