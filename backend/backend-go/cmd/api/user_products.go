package main

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"time"
)

func (s *server) userProducts(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, http.StatusBadRequest, "Invalid user id")
		return
	}
	limit, offset, err := pagingParams(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var totalCount int64
	err = s.db.QueryRow(ctx, `SELECT COUNT(*) FROM mobile_product p
		JOIN mobile_account a ON a.id=p.user_id WHERE a.user_id=$1`, id).Scan(&totalCount)
	if err != nil {
		log.Printf("user product count: %v", err)
		fail(w, http.StatusInternalServerError, "Could not load user products")
		return
	}
	rows, err := s.db.Query(ctx, `SELECT p.id,p.name,COALESCE(p.img,''),COALESCE(c.name,''),COALESCE(p.pending,true),p.viewcount
		FROM mobile_product p
		JOIN mobile_account a ON a.id=p.user_id
		LEFT JOIN mobile_categorytitle c ON c.id=p.category_id
		WHERE a.user_id=$1
		ORDER BY p.created DESC,p.id DESC LIMIT $2 OFFSET $3`, id, limit, offset)
	if err != nil {
		log.Printf("user products: %v", err)
		fail(w, http.StatusInternalServerError, "Could not load user products")
		return
	}
	defer rows.Close()
	items := make([]businessProduct, 0, limit)
	for rows.Next() {
		var p businessProduct
		if err := rows.Scan(&p.ID, &p.Name, &p.Image, &p.Category, &p.Pending, &p.ViewCount); err != nil {
			log.Printf("user product scan: %v", err)
			fail(w, http.StatusInternalServerError, "Could not load user products")
			return
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		log.Printf("user product rows: %v", err)
		fail(w, http.StatusInternalServerError, "Could not load user products")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "nextOffset": offset + len(items),
		"hasMore": offset+len(items) < int(totalCount), "totalCount": totalCount,
	})
}
