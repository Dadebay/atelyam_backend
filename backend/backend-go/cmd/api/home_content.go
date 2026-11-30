package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type homeBanner struct {
	ID          int64  `json:"id"`
	Image       string `json:"image"`
	Description string `json:"description"`
	Place       int    `json:"place"`
	Visible     bool   `json:"visible"`
	TargetType  string `json:"targetType"`
	TargetID    int64  `json:"targetId"`
	TargetName  string `json:"targetName"`
}

type homeCategory struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	NameEN  string `json:"nameEn"`
	NameRU  string `json:"nameRu"`
	NameCH  string `json:"nameCh"`
	NameUZ  string `json:"nameUz"`
	NameTR  string `json:"nameTr"`
	Image   string `json:"image"`
	Place   int    `json:"place"`
	Visible bool   `json:"visible"`
}

type homeBusiness struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Owner string `json:"owner"`
	Image string `json:"image"`
	Place int    `json:"place"`
}

type homeTarget struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Image        string `json:"image"`
	Owner        string `json:"owner"`
	CategoryID   int64  `json:"categoryId"`
	CategoryName string `json:"categoryName"`
	Status       string `json:"status"`
	ProductCount int64  `json:"productCount"`
}

type homeCategoryProduct struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Image  string `json:"image"`
	Owner  string `json:"owner"`
	Status string `json:"status"`
}

func (s *server) homeContent(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	banners := make([]homeBanner, 0)
	rows, err := s.db.Query(ctx, `SELECT ba.id,COALESCE(ba.img,''),ba.description,ba.place,ba.show_on_home,
		CASE WHEN ba.target_product_id IS NOT NULL THEN 'product' WHEN ba.target_business_id IS NOT NULL THEN 'business' ELSE 'none' END,
		COALESCE(ba.target_product_id,ba.target_business_id,0),
		COALESCE(p.name,b."businessName",'')
		FROM mobile_banners ba LEFT JOIN mobile_product p ON p.id=ba.target_product_id
		LEFT JOIN mobile_categoryuser b ON b.id=ba.target_business_id ORDER BY ba.place,ba.id`)
	if err != nil {
		fail(w, 500, "Could not load home content")
		return
	}
	for rows.Next() {
		var item homeBanner
		if err = rows.Scan(&item.ID, &item.Image, &item.Description, &item.Place, &item.Visible, &item.TargetType, &item.TargetID, &item.TargetName); err != nil {
			break
		}
		banners = append(banners, item)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		fail(w, 500, "Could not load home content")
		return
	}
	categories := make([]homeCategory, 0)
	rows, err = s.db.Query(ctx, `SELECT id,name,COALESCE(name_en,''),COALESCE(name_ru,''),COALESCE(name_ch,''),COALESCE(name_uz,''),COALESCE(name_tr,''),COALESCE(img,''),place,show_on_home FROM mobile_categorytitle ORDER BY place,id`)
	if err != nil {
		fail(w, 500, "Could not load home content")
		return
	}
	for rows.Next() {
		var item homeCategory
		if err = rows.Scan(&item.ID, &item.Name, &item.NameEN, &item.NameRU, &item.NameCH, &item.NameUZ, &item.NameTR, &item.Image, &item.Place, &item.Visible); err != nil {
			break
		}
		categories = append(categories, item)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		fail(w, 500, "Could not load home content")
		return
	}
	featured := make([]homeBusiness, 0)
	rows, err = s.db.Query(ctx, `SELECT b.id,COALESCE(b."businessName",''),a.user_name,COALESCE(b.back_photo,''),b.featured_place FROM mobile_categoryuser b JOIN mobile_account a ON a.id=b.user_id WHERE b.popular AND b.status='active' ORDER BY b.featured_place,b.id`)
	if err != nil {
		fail(w, 500, "Could not load home content")
		return
	}
	for rows.Next() {
		var item homeBusiness
		if err = rows.Scan(&item.ID, &item.Name, &item.Owner, &item.Image, &item.Place); err != nil {
			break
		}
		featured = append(featured, item)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		fail(w, 500, "Could not load home content")
		return
	}
	writeJSON(w, 200, map[string]any{"banners": banners, "categories": categories, "featuredBusinesses": featured})
}

func (s *server) homeTargets(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	kind := r.URL.Query().Get("type")
	scope := r.URL.Query().Get("scope")
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	excludeCategory := int64(0)
	if value := r.URL.Query().Get("excludeCategory"); value != "" {
		var parseErr error
		excludeCategory, parseErr = strconv.ParseInt(value, 10, 64)
		if parseErr != nil || excludeCategory < 1 {
			fail(w, 400, "Invalid category")
			return
		}
	}
	if (kind != "product" && kind != "business") || (scope != "" && scope != "category") || (scope == "category" && kind != "product") || len(query) > 80 {
		fail(w, 400, "Invalid target search")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var rows pgx.Rows
	var err error
	if kind == "product" {
		rows, err = s.db.Query(ctx, `SELECT p.id,p.name,COALESCE(p.img,''),a.user_name,COALESCE(p.category_id,0),COALESCE(c.name,''),CASE WHEN p.pending IS TRUE THEN 'pending' WHEN p.pending IS FALSE THEN 'approved' ELSE 'rejected' END FROM mobile_product p JOIN mobile_account a ON a.id=p.user_id LEFT JOIN mobile_categorytitle c ON c.id=p.category_id
			WHERE ($3='category' OR p.pending IS FALSE) AND ($2=0 OR p.category_id IS DISTINCT FROM $2) AND ($1='' OR strpos(lower(p.name),lower($1))>0 OR p.id::text=$1 OR strpos(lower(a.user_name),lower($1))>0)
			ORDER BY p.created DESC,p.id DESC LIMIT 30`, query, excludeCategory, scope)
	} else {
		rows, err = s.db.Query(ctx, `SELECT b.id,COALESCE(b."businessName",''),COALESCE(b.back_photo,''),a.user_name,(SELECT COUNT(*) FROM mobile_product p WHERE p.business_id=b.id AND p.pending IS FALSE) FROM mobile_categoryuser b JOIN mobile_account a ON a.id=b.user_id
			WHERE b.status='active' AND ($1='' OR strpos(lower(COALESCE(b."businessName",'')),lower($1))>0 OR b.id::text=$1 OR strpos(lower(a.user_name),lower($1))>0)
			ORDER BY b.created DESC,b.id DESC LIMIT 30`, query)
	}
	if err != nil {
		fail(w, 500, "Could not search targets")
		return
	}
	defer rows.Close()
	items := make([]homeTarget, 0)
	for rows.Next() {
		var item homeTarget
		var scanErr error
		if kind == "product" {
			scanErr = rows.Scan(&item.ID, &item.Name, &item.Image, &item.Owner, &item.CategoryID, &item.CategoryName, &item.Status)
		} else {
			scanErr = rows.Scan(&item.ID, &item.Name, &item.Image, &item.Owner, &item.ProductCount)
		}
		if scanErr != nil {
			fail(w, 500, "Could not search targets")
			return
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		fail(w, 500, "Could not search targets")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *server) bannerTarget(r *http.Request) (*int64, *int64, error) {
	kind := r.FormValue("targetType")
	if kind == "" || kind == "none" {
		return nil, nil, nil
	}
	if kind != "product" && kind != "business" {
		return nil, nil, errors.New("invalid banner target")
	}
	id, err := strconv.ParseInt(r.FormValue("targetId"), 10, 64)
	if err != nil || id < 1 {
		return nil, nil, errors.New("select a banner target")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var exists bool
	if kind == "product" {
		err = s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM mobile_product WHERE id=$1 AND pending IS FALSE)`, id).Scan(&exists)
	} else {
		err = s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM mobile_categoryuser WHERE id=$1 AND status='active')`, id).Scan(&exists)
	}
	if err != nil || !exists {
		return nil, nil, errors.New("target must be an approved product or active business")
	}
	if kind == "product" {
		return &id, nil, nil
	}
	return nil, &id, nil
}

func (s *server) homeCategoryProducts(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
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
	err = s.db.QueryRow(ctx, `SELECT COUNT(*) FROM mobile_product p JOIN mobile_account a ON a.id=p.user_id WHERE p.category_id=$1 AND ($2='' OR strpos(lower(p.name),lower($2))>0 OR p.id::text=$2 OR strpos(lower(a.user_name),lower($2))>0)`, id, query).Scan(&count)
	if err != nil {
		fail(w, 500, "Could not load category products")
		return
	}
	rows, err := s.db.Query(ctx, `SELECT p.id,p.name,COALESCE(p.img,''),a.user_name,CASE WHEN p.pending IS TRUE THEN 'pending' WHEN p.pending IS FALSE THEN 'approved' ELSE 'rejected' END
		FROM mobile_product p JOIN mobile_account a ON a.id=p.user_id WHERE p.category_id=$1 AND ($2='' OR strpos(lower(p.name),lower($2))>0 OR p.id::text=$2 OR strpos(lower(a.user_name),lower($2))>0)
		ORDER BY p.created DESC,p.id DESC LIMIT $3 OFFSET $4`, id, query, limit, offset)
	if err != nil {
		fail(w, 500, "Could not load category products")
		return
	}
	defer rows.Close()
	items := make([]homeCategoryProduct, 0)
	for rows.Next() {
		var item homeCategoryProduct
		if err := rows.Scan(&item.ID, &item.Name, &item.Image, &item.Owner, &item.Status); err != nil {
			fail(w, 500, "Could not load category products")
			return
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		fail(w, 500, "Could not load category products")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "totalCount": count, "nextOffset": offset + len(items), "hasMore": offset+len(items) < int(count)})
}

func (s *server) addHomeCategoryProduct(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	categoryID, err := homeID(r)
	productID, productErr := strconv.ParseInt(r.PathValue("productId"), 10, 64)
	if err != nil || productErr != nil || productID < 1 {
		fail(w, 400, "Invalid category or product")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	command, err := s.db.Exec(ctx, `UPDATE mobile_product SET category_id=$1 WHERE id=$2 AND EXISTS(SELECT 1 FROM mobile_categorytitle WHERE id=$1)`, categoryID, productID)
	if err != nil {
		fail(w, 500, "Could not move product")
		return
	}
	if command.RowsAffected() == 0 {
		fail(w, 409, "Select an existing product and category")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *server) removeHomeCategoryProduct(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	categoryID, err := homeID(r)
	productID, productErr := strconv.ParseInt(r.PathValue("productId"), 10, 64)
	if err != nil || productErr != nil || productID < 1 {
		fail(w, 400, "Invalid category or product")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	command, err := s.db.Exec(ctx, `UPDATE mobile_product SET category_id=NULL WHERE id=$1 AND category_id=$2`, productID, categoryID)
	if err != nil {
		fail(w, 500, "Could not remove product from category")
		return
	}
	if command.RowsAffected() == 0 {
		fail(w, 409, "Product is no longer in this category")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func parseHomeForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	if err := r.ParseMultipartForm(2 << 20); err != nil {
		fail(w, 400, "Invalid form or image larger than 8 MB")
		return false
	}
	return true
}

func homePlace(value string) (int, error) {
	place, err := strconv.Atoi(value)
	if err != nil || place < 0 || place > 10000 {
		return 0, errors.New("invalid position")
	}
	return place, nil
}

func homeID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, errors.New("invalid ID")
	}
	return id, nil
}

func saveHomeImage(r *http.Request, folder string, required bool) (string, error) {
	file, _, err := r.FormFile("image")
	if errors.Is(err, http.ErrMissingFile) && !required {
		return "", nil
	}
	if err != nil {
		return "", errors.New("image is required")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, (8<<20)+1))
	if err != nil || len(data) == 0 || len(data) > 8<<20 {
		return "", errors.New("image must be at most 8 MB")
	}
	contentType := http.DetectContentType(data[:min(len(data), 512)])
	extension := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}[contentType]
	if extension == "" {
		return "", errors.New("use a JPG, PNG or WebP image")
	}
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	relative := folder + "/" + token + extension
	path := filepath.Join(env("MEDIA_DIR", "/media"), relative)
	if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return "", err
	}
	if err = os.WriteFile(path, data, 0644); err != nil {
		return "", err
	}
	return relative, nil
}

func removeHomeImage(path string) {
	if path != "" {
		_ = os.Remove(filepath.Join(env("MEDIA_DIR", "/media"), path))
	}
}

func (s *server) createHomeBanner(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	if !parseHomeForm(w, r) {
		return
	}
	description := strings.TrimSpace(r.FormValue("description"))
	if len(description) > 2000 {
		fail(w, 400, "Description is too long")
		return
	}
	productID, businessID, err := s.bannerTarget(r)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	image, err := saveHomeImage(r, "benners", true)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var id int64
	err = s.db.QueryRow(ctx, `INSERT INTO mobile_banners(img,description,place,show_on_home,target_product_id,target_business_id) VALUES($1,$2,(SELECT COALESCE(MAX(place),0)+1 FROM mobile_banners),true,$3,$4) RETURNING id`, image, description, productID, businessID).Scan(&id)
	if err != nil {
		removeHomeImage(image)
		log.Printf("create home banner: %v", err)
		fail(w, 500, "Could not add banner")
		return
	}
	writeJSON(w, 201, map[string]any{"id": id})
}

func (s *server) updateHomeBanner(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	id, err := homeID(r)
	if err != nil || !parseHomeForm(w, r) {
		if err != nil {
			fail(w, 400, err.Error())
		}
		return
	}
	place, err := homePlace(r.FormValue("place"))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	visible, err := strconv.ParseBool(r.FormValue("visible"))
	description := strings.TrimSpace(r.FormValue("description"))
	if err != nil || len(description) > 2000 {
		fail(w, 400, "Invalid banner details")
		return
	}
	productID, businessID, err := s.bannerTarget(r)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	image, err := saveHomeImage(r, "benners", false)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	command, err := s.db.Exec(ctx, `UPDATE mobile_banners SET description=$2,place=$3,show_on_home=$4,img=CASE WHEN $5='' THEN img ELSE $5 END,target_product_id=$6,target_business_id=$7 WHERE id=$1`, id, description, place, visible, image, productID, businessID)
	if err != nil || command.RowsAffected() == 0 {
		removeHomeImage(image)
		if err != nil {
			log.Printf("update home banner: %v", err)
		}
		fail(w, 500, "Could not save banner")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func categoryNames(r *http.Request) ([6]string, error) {
	values := [6]string{
		strings.TrimSpace(r.FormValue("name")), strings.TrimSpace(r.FormValue("nameEn")),
		strings.TrimSpace(r.FormValue("nameRu")), strings.TrimSpace(r.FormValue("nameCh")),
		strings.TrimSpace(r.FormValue("nameUz")), strings.TrimSpace(r.FormValue("nameTr")),
	}
	if values[0] == "" {
		return values, errors.New("category name is required")
	}
	for _, value := range values {
		if len(value) > 255 {
			return values, errors.New("category name is too long")
		}
	}
	return values, nil
}

func (s *server) createHomeCategory(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	if !parseHomeForm(w, r) {
		return
	}
	names, err := categoryNames(r)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	image, err := saveHomeImage(r, "category", true)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var id int64
	err = s.db.QueryRow(ctx, `INSERT INTO mobile_categorytitle(name,name_en,name_ru,name_ch,name_uz,name_tr,img,place,show_on_home,created)
		VALUES($1,$2,$3,$4,$5,$6,$7,(SELECT COALESCE(MAX(place),0)+1 FROM mobile_categorytitle),true,now()) RETURNING id`, names[0], names[1], names[2], names[3], names[4], names[5], image).Scan(&id)
	if err != nil {
		removeHomeImage(image)
		log.Printf("create home category: %v", err)
		fail(w, 500, "Could not add category")
		return
	}
	writeJSON(w, 201, map[string]any{"id": id})
}

func (s *server) updateHomeCategory(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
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
	image, err := saveHomeImage(r, "category", false)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	command, err := s.db.Exec(ctx, `UPDATE mobile_categorytitle SET name=$2,name_en=$3,name_ru=$4,name_ch=$5,name_uz=$6,name_tr=$7,place=$8,show_on_home=$9,img=CASE WHEN $10='' THEN img ELSE $10 END WHERE id=$1`, id, names[0], names[1], names[2], names[3], names[4], names[5], place, visible, image)
	if err != nil || command.RowsAffected() == 0 {
		removeHomeImage(image)
		if err != nil {
			log.Printf("update home category: %v", err)
		}
		fail(w, 500, "Could not save category")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *server) setHomeBusinessFeature(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	id, err := homeID(r)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	var input struct {
		Featured bool `json:"featured"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		fail(w, 400, "Invalid selection")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	command, err := s.db.Exec(ctx, `UPDATE mobile_categoryuser AS b SET popular=$2,featured_place=CASE WHEN $2 THEN CASE WHEN b.popular THEN b.featured_place ELSE (SELECT COALESCE(MAX(featured_place),0)+1 FROM mobile_categoryuser WHERE popular) END ELSE 0 END WHERE b.id=$1 AND b.status='active'`, id, input.Featured)
	if err != nil || command.RowsAffected() == 0 {
		fail(w, 409, "Select an active business")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *server) setHomeFeaturedOrder(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	var input struct {
		IDs []int64 `json:"ids"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || len(input.IDs) > 1000 {
		fail(w, 400, "Invalid business order")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(w, 500, "Could not save business order")
		return
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `SELECT id FROM mobile_categoryuser WHERE popular AND status='active' ORDER BY featured_place,id FOR UPDATE`)
	if err != nil {
		fail(w, 500, "Could not save business order")
		return
	}
	current := make(map[int64]bool)
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			break
		}
		current[id] = true
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		fail(w, 500, "Could not save business order")
		return
	}
	if len(input.IDs) != len(current) {
		fail(w, 409, "Business selection changed. Refresh and try again")
		return
	}
	for place, id := range input.IDs {
		if !current[id] {
			fail(w, 400, "Business order contains an unknown or repeated item")
			return
		}
		delete(current, id)
		if _, err = tx.Exec(ctx, `UPDATE mobile_categoryuser SET featured_place=$2 WHERE id=$1`, id, place+1); err != nil {
			fail(w, 500, "Could not save business order")
			return
		}
	}
	if err = tx.Commit(ctx); err != nil {
		fail(w, 500, "Could not save business order")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
