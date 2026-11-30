package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

type userDevice struct {
	Platform     string     `json:"platform"`
	Model        string     `json:"model"`
	OSVersion    string     `json:"osVersion"`
	RegisteredAt *time.Time `json:"registeredAt"`
}

type userProduct struct {
	ID           int64      `json:"id"`
	Name         string     `json:"name"`
	Image        string     `json:"image"`
	Category     string     `json:"category"`
	ViewCount    int64      `json:"viewCount"`
	LastViewedAt *time.Time `json:"lastViewedAt"`
	FavoritedAt  *time.Time `json:"favoritedAt"`
}

func (s *server) userInsights(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, http.StatusBadRequest, "Invalid user")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	var exists bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM auth_user WHERE id=$1)`, id).Scan(&exists); err != nil || !exists {
		if err != nil {
			log.Printf("user insights lookup: %v", err)
		}
		fail(w, http.StatusNotFound, "User not found")
		return
	}
	devices := make([]userDevice, 0)
	rows, err := s.db.Query(ctx, `SELECT DISTINCT ON (d.device) d.platform,d.model,d.os_version,d.last_registered_at
		FROM notifications_devices d JOIN mobile_account a ON a.id=d.account_id
		WHERE a.user_id=$1 AND d.device IS NOT NULL AND d.device<>''
		ORDER BY d.device,d.last_registered_at DESC NULLS LAST,d.id DESC LIMIT 100`, id)
	if err != nil {
		log.Printf("user devices: %v", err)
		fail(w, 500, "Could not load user details")
		return
	}
	for rows.Next() {
		var device userDevice
		var seen sql.NullTime
		if err := rows.Scan(&device.Platform, &device.Model, &device.OSVersion, &seen); err != nil {
			rows.Close()
			fail(w, 500, "Could not load user details")
			return
		}
		if seen.Valid {
			device.RegisteredAt = &seen.Time
		}
		devices = append(devices, device)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		fail(w, 500, "Could not load user details")
		return
	}
	loadProducts := func(where, order, limit string) ([]userProduct, error) {
		items := make([]userProduct, 0)
		query := `SELECT p.id,p.name,COALESCE(p.img,''),COALESCE(c.name,''),i.view_count,i.last_viewed_at,i.favorited_at
			FROM mobile_productinteraction i JOIN mobile_product p ON p.id=i.product_id
			LEFT JOIN mobile_categorytitle c ON c.id=p.category_id WHERE i.user_id=$1 AND ` + where + ` ORDER BY ` + order + limit
		rows, err := s.db.Query(ctx, query, id)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var item userProduct
			var viewed, favorited sql.NullTime
			if err := rows.Scan(&item.ID, &item.Name, &item.Image, &item.Category, &item.ViewCount, &viewed, &favorited); err != nil {
				return nil, err
			}
			if viewed.Valid {
				item.LastViewedAt = &viewed.Time
			}
			if favorited.Valid {
				item.FavoritedAt = &favorited.Time
			}
			items = append(items, item)
		}
		return items, rows.Err()
	}
	favorites, err := loadProducts("i.favorite=true", "i.favorited_at DESC NULLS LAST,i.id DESC", "")
	if err != nil {
		log.Printf("user favorites: %v", err)
		fail(w, 500, "Could not load user details")
		return
	}
	viewed, err := loadProducts("i.view_count>0", "i.last_viewed_at DESC NULLS LAST,i.id DESC", " LIMIT 20")
	if err != nil {
		log.Printf("user views: %v", err)
		fail(w, 500, "Could not load user details")
		return
	}
	var topViewed *userProduct
	row := s.db.QueryRow(ctx, `SELECT p.id,p.name,COALESCE(p.img,''),COALESCE(c.name,''),i.view_count,i.last_viewed_at,i.favorited_at
		FROM mobile_productinteraction i JOIN mobile_product p ON p.id=i.product_id
		LEFT JOIN mobile_categorytitle c ON c.id=p.category_id WHERE i.user_id=$1 AND i.view_count>0
		ORDER BY i.view_count DESC,i.last_viewed_at DESC NULLS LAST LIMIT 1`, id)
	var top userProduct
	var topViewedAt, topFavoritedAt sql.NullTime
	if err := row.Scan(&top.ID, &top.Name, &top.Image, &top.Category, &top.ViewCount, &topViewedAt, &topFavoritedAt); err == nil {
		if topViewedAt.Valid {
			top.LastViewedAt = &topViewedAt.Time
		}
		if topFavoritedAt.Valid {
			top.FavoritedAt = &topFavoritedAt.Time
		}
		topViewed = &top
	} else if !errors.Is(err, pgx.ErrNoRows) {
		log.Printf("user top product: %v", err)
		fail(w, 500, "Could not load user details")
		return
	}
	var favoriteCategory *string
	var name string
	if err := s.db.QueryRow(ctx, `SELECT c.name FROM mobile_productinteraction i JOIN mobile_product p ON p.id=i.product_id
		JOIN mobile_categorytitle c ON c.id=p.category_id WHERE i.user_id=$1 AND i.favorite=true
		GROUP BY c.id,c.name ORDER BY COUNT(*) DESC,c.name LIMIT 1`, id).Scan(&name); err == nil {
		favoriteCategory = &name
	} else if !errors.Is(err, pgx.ErrNoRows) {
		log.Printf("favorite category: %v", err)
		fail(w, 500, "Could not load user details")
		return
	}
	writeJSON(w, 200, map[string]any{"devices": devices, "favorites": favorites, "recentlyViewed": viewed, "topViewed": topViewed, "favoriteCategory": favoriteCategory})
}
