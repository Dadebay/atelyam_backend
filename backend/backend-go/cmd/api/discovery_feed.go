package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

type discoveryConfiguration struct {
	Mode         string     `json:"mode"`
	BusinessID   int64      `json:"businessId"`
	BusinessName string     `json:"businessName"`
	ProductCount int64      `json:"productCount"`
	ExpiresAt    *time.Time `json:"expiresAt"`
}

func (s *server) discoverySettings(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var item discoveryConfiguration
	var expires *time.Time
	err := s.db.QueryRow(ctx, `SELECT mode,COALESCE(business_id,0),expires_at FROM mobile_discoveryfeedsettings WHERE id=1`).Scan(&item.Mode, &item.BusinessID, &expires)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, 200, discoveryConfiguration{Mode: "random"})
		return
	}
	if err != nil {
		fail(w, 500, "Could not load discovery settings")
		return
	}
	if item.Mode == "random" || item.BusinessID == 0 || expires == nil || !expires.After(time.Now()) {
		writeJSON(w, 200, discoveryConfiguration{Mode: "random"})
		return
	}
	item.ExpiresAt = expires
	err = s.db.QueryRow(ctx, `SELECT COALESCE(b."businessName",''),COUNT(p.id) FROM mobile_categoryuser b LEFT JOIN mobile_product p ON p.business_id=b.id AND p.pending IS FALSE WHERE b.id=$1 AND b.status='active' GROUP BY b.id`, item.BusinessID).Scan(&item.BusinessName, &item.ProductCount)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, 200, discoveryConfiguration{Mode: "random"})
		return
	}
	if err != nil {
		fail(w, 500, "Could not load discovery settings")
		return
	}
	if item.ProductCount == 0 {
		writeJSON(w, 200, discoveryConfiguration{Mode: "random"})
		return
	}
	writeJSON(w, 200, item)
}

func (s *server) setDiscoverySettings(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	var input struct {
		Mode       string `json:"mode"`
		BusinessID int64  `json:"businessId"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || (input.Mode != "random" && input.Mode != "only" && input.Mode != "boost") {
		fail(w, 400, "Invalid discovery mode")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if input.Mode != "random" {
		if input.BusinessID < 1 {
			fail(w, 400, "Select a business")
			return
		}
		var count int64
		err := s.db.QueryRow(ctx, `SELECT COUNT(p.id) FROM mobile_categoryuser b LEFT JOIN mobile_product p ON p.business_id=b.id AND p.pending IS FALSE WHERE b.id=$1 AND b.status='active' GROUP BY b.id`, input.BusinessID).Scan(&count)
		if errors.Is(err, pgx.ErrNoRows) || count == 0 {
			fail(w, 409, "Select an active business with published products")
			return
		}
		if err != nil {
			fail(w, 500, "Could not validate business")
			return
		}
	} else {
		input.BusinessID = 0
	}
	_, err := s.db.Exec(ctx, `INSERT INTO mobile_discoveryfeedsettings(id,mode,business_id,expires_at)
		VALUES(1,$1::text,NULLIF($2::bigint,0),CASE WHEN $1::text='random' THEN NULL ELSE (((now() AT TIME ZONE 'Asia/Ashgabat')::date + 1)::timestamp AT TIME ZONE 'Asia/Ashgabat') END)
		ON CONFLICT(id) DO UPDATE SET mode=EXCLUDED.mode,business_id=EXCLUDED.business_id,expires_at=EXCLUDED.expires_at`, input.Mode, input.BusinessID)
	if err != nil {
		log.Printf("save discovery settings: %v", err)
		fail(w, 500, "Could not save discovery settings")
		return
	}
	s.discoverySettings(w, r, adminUser{}, nil)
}
