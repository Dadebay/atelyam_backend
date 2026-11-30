package main

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type productCategory struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	NameEN         string `json:"nameEn"`
	NameRU         string `json:"nameRu"`
	NameCH         string `json:"nameCh"`
	NameUZ         string `json:"nameUz"`
	NameTR         string `json:"nameTr"`
	Image          string `json:"image"`
	Place          int    `json:"place"`
	Visible        bool   `json:"visible"`
	PublishedCount int64  `json:"publishedCount"`
	TotalCount     int64  `json:"totalCount"`
}

func (s *server) productCategories(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	rows, err := s.db.Query(ctx, `SELECT h.id,h.name,COALESCE(h.name_en,''),COALESCE(h.name_ru,''),COALESCE(h.name_ch,''),COALESCE(h.name_uz,''),COALESCE(h.name_tr,''),COALESCE(h.logo,''),h.place,h.show_on_categories,COUNT(p.id) FILTER (WHERE p.pending IS FALSE),COUNT(p.id)
		FROM mobile_hashtags h LEFT JOIN mobile_product p ON p.hashtag_id=h.id GROUP BY h.id ORDER BY h.place,h.id`)
	if err != nil {
		fail(w, 500, "Could not load product categories")
		return
	}
	defer rows.Close()
	items := make([]productCategory, 0)
	for rows.Next() {
		var item productCategory
		if err := rows.Scan(&item.ID, &item.Name, &item.NameEN, &item.NameRU, &item.NameCH, &item.NameUZ, &item.NameTR, &item.Image, &item.Place, &item.Visible, &item.PublishedCount, &item.TotalCount); err != nil {
			fail(w, 500, "Could not load product categories")
			return
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		fail(w, 500, "Could not load product categories")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *server) createProductCategory(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	if !parseHomeForm(w, r) {
		return
	}
	names, err := categoryNames(r)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	image, err := saveHomeImage(r, "hashtag_logo", true)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var id int64
	err = s.db.QueryRow(ctx, `INSERT INTO mobile_hashtags(name,name_en,name_ru,name_ch,name_uz,name_tr,logo,place,show_on_categories,count)
		VALUES($1,$2,$3,$4,$5,$6,$7,(SELECT COALESCE(MAX(place),0)+1 FROM mobile_hashtags),true,0) RETURNING id`, names[0], names[1], names[2], names[3], names[4], names[5], image).Scan(&id)
	if err != nil {
		removeHomeImage(image)
		fail(w, 500, "Could not create product category")
		return
	}
	writeJSON(w, 201, map[string]any{"id": id})
}

func (s *server) updateProductCategory(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	id, err := homeID(r)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if !parseHomeForm(w, r) {
		return
	}
	names, err := categoryNames(r)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	place, err := homePlace(r.FormValue("place"))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	visible, err := strconv.ParseBool(r.FormValue("visible"))
	if err != nil {
		fail(w, 400, "Invalid visibility")
		return
	}
	image, err := saveHomeImage(r, "hashtag_logo", false)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	command, err := s.db.Exec(ctx, `UPDATE mobile_hashtags SET name=$2,name_en=$3,name_ru=$4,name_ch=$5,name_uz=$6,name_tr=$7,place=$8,show_on_categories=$9,logo=CASE WHEN $10='' THEN logo ELSE $10 END WHERE id=$1`, id, names[0], names[1], names[2], names[3], names[4], names[5], place, visible, image)
	if err != nil || command.RowsAffected() == 0 {
		removeHomeImage(image)
		fail(w, 404, "Product category not found")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *server) productCategoryProducts(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	id, err := homeID(r)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	limit, offset, err := pagingParams(r)
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	if err != nil || len(query) > 80 {
		fail(w, 400, "Invalid product search")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var count int64
	err = s.db.QueryRow(ctx, `SELECT COUNT(*) FROM mobile_product p JOIN mobile_account a ON a.id=p.user_id WHERE p.hashtag_id=$1 AND ($2='' OR strpos(lower(p.name),lower($2))>0 OR p.id::text=$2 OR strpos(lower(a.user_name),lower($2))>0)`, id, query).Scan(&count)
	if err != nil {
		fail(w, 500, "Could not load products")
		return
	}
	rows, err := s.db.Query(ctx, `SELECT p.id,p.name,COALESCE(p.img,''),a.user_name,CASE WHEN p.pending IS TRUE THEN 'pending' WHEN p.pending IS FALSE THEN 'approved' ELSE 'rejected' END
		FROM mobile_product p JOIN mobile_account a ON a.id=p.user_id WHERE p.hashtag_id=$1 AND ($2='' OR strpos(lower(p.name),lower($2))>0 OR p.id::text=$2 OR strpos(lower(a.user_name),lower($2))>0)
		ORDER BY p.created DESC,p.id DESC LIMIT $3 OFFSET $4`, id, query, limit, offset)
	if err != nil {
		fail(w, 500, "Could not load products")
		return
	}
	defer rows.Close()
	items := make([]homeCategoryProduct, 0)
	for rows.Next() {
		var item homeCategoryProduct
		if err := rows.Scan(&item.ID, &item.Name, &item.Image, &item.Owner, &item.Status); err != nil {
			fail(w, 500, "Could not load products")
			return
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		fail(w, 500, "Could not load products")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "totalCount": count, "nextOffset": offset + len(items), "hasMore": offset+len(items) < int(count)})
}

func (s *server) productCategoryCandidates(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	excludeID, err := strconv.ParseInt(r.URL.Query().Get("exclude"), 10, 64)
	if err != nil || excludeID < 1 || len(query) > 80 {
		fail(w, 400, "Invalid product search")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	rows, err := s.db.Query(ctx, `SELECT p.id,p.name,COALESCE(p.img,''),a.user_name,COALESCE(p.hashtag_id,0),COALESCE(h.name,''),CASE WHEN p.pending IS TRUE THEN 'pending' WHEN p.pending IS FALSE THEN 'approved' ELSE 'rejected' END
		FROM mobile_product p JOIN mobile_account a ON a.id=p.user_id LEFT JOIN mobile_hashtags h ON h.id=p.hashtag_id
		WHERE p.hashtag_id IS DISTINCT FROM $1 AND ($2='' OR strpos(lower(p.name),lower($2))>0 OR p.id::text=$2 OR strpos(lower(a.user_name),lower($2))>0)
		ORDER BY p.created DESC,p.id DESC LIMIT 30`, excludeID, query)
	if err != nil {
		fail(w, 500, "Could not search products")
		return
	}
	defer rows.Close()
	items := make([]homeTarget, 0)
	for rows.Next() {
		var item homeTarget
		if err := rows.Scan(&item.ID, &item.Name, &item.Image, &item.Owner, &item.CategoryID, &item.CategoryName, &item.Status); err != nil {
			fail(w, 500, "Could not search products")
			return
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		fail(w, 500, "Could not search products")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *server) addProductCategoryProduct(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	categoryID, err := homeID(r)
	productID, productErr := strconv.ParseInt(r.PathValue("productId"), 10, 64)
	if err != nil || productErr != nil || productID < 1 {
		fail(w, 400, "Invalid category or product")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(w, 500, "Could not move product")
		return
	}
	defer tx.Rollback(ctx)
	var oldID *int64
	err = tx.QueryRow(ctx, `SELECT hashtag_id FROM mobile_product WHERE id=$1 FOR UPDATE`, productID).Scan(&oldID)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Product not found")
		return
	}
	if err != nil {
		fail(w, 500, "Could not move product")
		return
	}
	command, err := tx.Exec(ctx, `UPDATE mobile_product SET hashtag_id=$1 WHERE id=$2 AND EXISTS(SELECT 1 FROM mobile_hashtags WHERE id=$1)`, categoryID, productID)
	if err != nil || command.RowsAffected() == 0 {
		fail(w, 409, "Category not found")
		return
	}
	if _, err = tx.Exec(ctx, `UPDATE mobile_hashtags h SET count=(SELECT COUNT(*) FROM mobile_product p WHERE p.hashtag_id=h.id) WHERE h.id=$1 OR h.id=$2`, categoryID, oldID); err != nil {
		fail(w, 500, "Could not update category counts")
		return
	}
	if err = tx.Commit(ctx); err != nil {
		fail(w, 500, "Could not move product")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *server) removeProductCategoryProduct(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	categoryID, err := homeID(r)
	productID, productErr := strconv.ParseInt(r.PathValue("productId"), 10, 64)
	if err != nil || productErr != nil || productID < 1 {
		fail(w, 400, "Invalid category or product")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(w, 500, "Could not remove product")
		return
	}
	defer tx.Rollback(ctx)
	command, err := tx.Exec(ctx, `UPDATE mobile_product SET hashtag_id=NULL WHERE id=$1 AND hashtag_id=$2`, productID, categoryID)
	if err != nil || command.RowsAffected() == 0 {
		fail(w, 409, "Product is no longer in this category")
		return
	}
	if _, err = tx.Exec(ctx, `UPDATE mobile_hashtags h SET count=(SELECT COUNT(*) FROM mobile_product p WHERE p.hashtag_id=h.id) WHERE h.id=$1`, categoryID); err != nil {
		fail(w, 500, "Could not update category count")
		return
	}
	if err = tx.Commit(ctx); err != nil {
		fail(w, 500, "Could not remove product")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
