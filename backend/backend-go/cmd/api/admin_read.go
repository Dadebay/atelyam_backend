package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type appUser struct {
	ID             int64      `json:"id"`
	Phone          string     `json:"phone"`
	Name           string     `json:"name"`
	Active         bool       `json:"active"`
	Staff          bool       `json:"staff"`
	Superuser      bool       `json:"superuser"`
	BusinessCount  int64      `json:"businessCount"`
	ProductCount   int64      `json:"productCount"`
	DeviceCount    int64      `json:"deviceCount"`
	DeviceModel    string     `json:"deviceModel"`
	DevicePlatform string     `json:"devicePlatform"`
	LastSeen       *time.Time `json:"lastSeen"`
	TotalSeconds   int64      `json:"totalSeconds"`
	Joined         time.Time  `json:"joined"`
}

type otpRecord struct {
	ID      int64     `json:"id"`
	Region  string    `json:"region"`
	Phone   string    `json:"phone"`
	Code    string    `json:"code"`
	Sent    bool      `json:"sent"`
	Used    bool      `json:"used"`
	Created time.Time `json:"created"`
}

func searchParams(r *http.Request) (string, int, int, error) {
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	if len(query) > 80 {
		return "", 0, 0, errors.New("search is too long")
	}
	limit, offset, err := pagingParams(r)
	return query, limit, offset, err
}

func (s *server) users(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	query, limit, offset, err := searchParams(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.HasPrefix(query, "+993") || strings.HasPrefix(query, "+998") {
		query = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(query)
		query = strings.TrimPrefix(strings.TrimPrefix(query, "+993"), "+998")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var totalCount int64
	err = s.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM auth_user u
		LEFT JOIN mobile_account a ON a.user_id=u.id
		WHERE ($1='' OR strpos(lower(u.username),lower($1))>0
		          OR strpos(lower(COALESCE(a.user_name,'')),lower($1))>0)
		  AND NOT EXISTS (SELECT 1 FROM mobile_categoryuser b WHERE b.user_id=a.id)
		  AND NOT EXISTS (SELECT 1 FROM mobile_product p WHERE p.user_id=a.id)`, query).Scan(&totalCount)
	if err != nil {
		log.Printf("users count: %v", err)
		fail(w, http.StatusInternalServerError, "Could not load users")
		return
	}
	rows, err := s.db.Query(ctx, `
		SELECT u.id,u.username,COALESCE(a.user_name,''),u.is_active,u.is_staff,u.is_superuser,
		       (SELECT COUNT(*) FROM mobile_categoryuser b WHERE b.user_id=a.id),
		       (SELECT COUNT(*) FROM mobile_product p WHERE p.user_id=a.id),
		       (SELECT COUNT(DISTINCT d.device) FROM notifications_devices d WHERE d.account_id=a.id AND d.device IS NOT NULL AND d.device<>''),
		       COALESCE((SELECT d.model FROM notifications_devices d WHERE d.account_id=a.id AND d.device IS NOT NULL AND d.device<>'' AND d.model<>'' ORDER BY d.last_registered_at DESC NULLS LAST,d.id DESC LIMIT 1),''),
		       COALESCE((SELECT d.platform FROM notifications_devices d WHERE d.account_id=a.id AND d.device IS NOT NULL AND d.device<>'' AND d.platform<>'' ORDER BY d.last_registered_at DESC NULLS LAST,d.id DESC LIMIT 1),''),
		       (SELECT MAX(s.last_seen_at) FROM mobile_appsession s WHERE s.user_id=u.id),
		       (SELECT COALESCE(SUM(s.duration_seconds),0) FROM mobile_appsession s WHERE s.user_id=u.id),
		       u.date_joined
		FROM auth_user u
		LEFT JOIN mobile_account a ON a.user_id=u.id
		WHERE ($1='' OR strpos(lower(u.username),lower($1))>0
		          OR strpos(lower(COALESCE(a.user_name,'')),lower($1))>0)
		  AND NOT EXISTS (SELECT 1 FROM mobile_categoryuser b WHERE b.user_id=a.id)
		  AND NOT EXISTS (SELECT 1 FROM mobile_product p WHERE p.user_id=a.id)
		ORDER BY u.date_joined DESC,u.id DESC LIMIT $2 OFFSET $3`, query, limit+1, offset)
	if err != nil {
		log.Printf("users list: %v", err)
		fail(w, http.StatusInternalServerError, "Could not load users")
		return
	}
	defer rows.Close()
	items := make([]appUser, 0, limit+1)
	for rows.Next() {
		var user appUser
		var lastSeen sql.NullTime
		if err := rows.Scan(&user.ID, &user.Phone, &user.Name, &user.Active, &user.Staff, &user.Superuser, &user.BusinessCount, &user.ProductCount, &user.DeviceCount, &user.DeviceModel, &user.DevicePlatform, &lastSeen, &user.TotalSeconds, &user.Joined); err != nil {
			log.Printf("user scan: %v", err)
			fail(w, http.StatusInternalServerError, "Could not load users")
			return
		}
		if lastSeen.Valid {
			user.LastSeen = &lastSeen.Time
		}
		items = append(items, user)
	}
	if err := rows.Err(); err != nil {
		log.Printf("users rows: %v", err)
		fail(w, http.StatusInternalServerError, "Could not load users")
		return
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "nextOffset": offset + len(items), "hasMore": hasMore, "totalCount": totalCount})
}

func (s *server) businessOwner(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, http.StatusBadRequest, "Invalid business id")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var user appUser
	var lastSeen sql.NullTime
	err = s.db.QueryRow(ctx, `
		SELECT u.id,u.username,COALESCE(a.user_name,''),u.is_active,u.is_staff,u.is_superuser,
		       (SELECT COUNT(*) FROM mobile_categoryuser owned WHERE owned.user_id=a.id),
		       (SELECT COUNT(*) FROM mobile_product p WHERE p.user_id=a.id),
		       (SELECT COUNT(DISTINCT d.device) FROM notifications_devices d WHERE d.account_id=a.id AND d.device IS NOT NULL AND d.device<>''),
		       COALESCE((SELECT d.model FROM notifications_devices d WHERE d.account_id=a.id AND d.device IS NOT NULL AND d.device<>'' AND d.model<>'' ORDER BY d.last_registered_at DESC NULLS LAST,d.id DESC LIMIT 1),''),
		       COALESCE((SELECT d.platform FROM notifications_devices d WHERE d.account_id=a.id AND d.device IS NOT NULL AND d.device<>'' AND d.platform<>'' ORDER BY d.last_registered_at DESC NULLS LAST,d.id DESC LIMIT 1),''),
		       (SELECT MAX(session.last_seen_at) FROM mobile_appsession session WHERE session.user_id=u.id),
		       (SELECT COALESCE(SUM(session.duration_seconds),0) FROM mobile_appsession session WHERE session.user_id=u.id),
		       u.date_joined
		FROM mobile_categoryuser b
		JOIN mobile_account a ON a.id=b.user_id
		JOIN auth_user u ON u.id=a.user_id
		WHERE b.id=$1`, id).Scan(&user.ID, &user.Phone, &user.Name, &user.Active, &user.Staff, &user.Superuser,
		&user.BusinessCount, &user.ProductCount, &user.DeviceCount, &user.DeviceModel, &user.DevicePlatform, &lastSeen, &user.TotalSeconds, &user.Joined)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusNotFound, "Business owner not found")
		return
	}
	if err != nil {
		log.Printf("business owner: %v", err)
		fail(w, http.StatusInternalServerError, "Could not load business owner")
		return
	}
	if lastSeen.Valid {
		user.LastSeen = &lastSeen.Time
	}
	writeJSON(w, http.StatusOK, user)
}

func (s *server) otps(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	query, limit, offset, err := searchParams(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	query = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(query)
	state := r.URL.Query().Get("state")
	freshOnly := r.Header.Get("Authorization") != ""
	if state == "" {
		state = "all"
	}
	if state != "all" && state != "sent" && state != "unsent" && state != "used" {
		fail(w, http.StatusBadRequest, "invalid state")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var pendingCount, totalCount int64
	err = s.db.QueryRow(ctx, `
		SELECT COUNT(*) FILTER (WHERE NOT sent AND NOT used),
		       COUNT(*) FILTER (WHERE ($2::text='all' OR ($2='sent' AND sent AND NOT used)
		         OR ($2='unsent' AND NOT sent AND NOT used) OR ($2='used' AND used)))
		FROM (
			SELECT 'TM'::text AS region,phone,send AS sent,validate AS used,created FROM mobile_otps
			UNION ALL
			SELECT 'UZ'::text AS region,phone,send AS sent,validate AS used,created FROM mobile_uzotps
		) codes
		WHERE ($1='' OR strpos((CASE WHEN region='TM' THEN '+993' ELSE '+998' END)||phone,$1)>0)
		AND (NOT $3::bool OR created > now()-interval '10 minutes')`, query, state, freshOnly).Scan(&pendingCount, &totalCount)
	if err != nil {
		log.Printf("otp pending count: %v", err)
		fail(w, http.StatusInternalServerError, "Could not load codes")
		return
	}
	rows, err := s.db.Query(ctx, `
		SELECT id,region,phone,code,sent,used,created FROM (
			SELECT id,'TM'::text AS region,phone,otp AS code,send AS sent,validate AS used,created FROM mobile_otps
			UNION ALL
			SELECT id,'UZ'::text AS region,phone,otp AS code,send AS sent,validate AS used,created FROM mobile_uzotps
		) codes
		WHERE ($1='' OR strpos((CASE WHEN region='TM' THEN '+993' ELSE '+998' END)||phone,$1)>0)
		  AND ($2='all' OR ($2='sent' AND sent AND NOT used)
		       OR ($2='unsent' AND NOT sent AND NOT used)
		       OR ($2='used' AND used))
		  AND (NOT $5::bool OR created > now()-interval '10 minutes')
		ORDER BY created DESC,region,id DESC LIMIT $3 OFFSET $4`, query, state, limit+1, offset, freshOnly)
	if err != nil {
		log.Printf("otp list: %v", err)
		fail(w, http.StatusInternalServerError, "Could not load codes")
		return
	}
	defer rows.Close()
	items := make([]otpRecord, 0, limit+1)
	for rows.Next() {
		var item otpRecord
		if err := rows.Scan(&item.ID, &item.Region, &item.Phone, &item.Code, &item.Sent, &item.Used, &item.Created); err != nil {
			log.Printf("otp scan: %v", err)
			fail(w, http.StatusInternalServerError, "Could not load codes")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		log.Printf("otp rows: %v", err)
		fail(w, http.StatusInternalServerError, "Could not load codes")
		return
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "nextOffset": offset + len(items), "hasMore": hasMore, "pendingCount": pendingCount, "totalCount": totalCount})
}
