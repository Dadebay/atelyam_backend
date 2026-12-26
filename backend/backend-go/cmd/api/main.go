package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/pbkdf2"
)

const sessionHours = 12

type server struct {
	db            *pgxpool.Pool
	secureCookie  bool
	loginMu       sync.Mutex
	loginFails    map[string]loginFailure
	broadcastMu   sync.Mutex
	broadcastJobs map[string]struct{}
}

type loginFailure struct {
	count int
	until time.Time
}

type adminUser struct {
	ID        int    `json:"id"`
	Username  string `json:"username"`
	Superuser bool   `json:"superuser"`
}

type responseError struct {
	Error string `json:"error"`
}

func main() {
	config := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(os.Getenv("POSTGRES_USER"), os.Getenv("POSTGRES_PASSWORD")),
		Host:   env("POSTGRES_HOST", "db") + ":" + env("POSTGRES_PORT", "5432"),
		Path:   "/" + os.Getenv("POSTGRES_DB"),
	}
	if os.Getenv("POSTGRES_USER") == "" || os.Getenv("POSTGRES_DB") == "" {
		log.Fatal("POSTGRES_USER and POSTGRES_DB are required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, config.String())
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := db.Ping(ctx); err != nil {
		log.Fatal(err)
	}
	s := &server{db: db, secureCookie: os.Getenv("ADMIN_COOKIE_SECURE") == "1", loginFails: make(map[string]loginFailure), broadcastJobs: make(map[string]struct{})}
	go func() {
		s.recoverBroadcasts()
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			s.recoverBroadcasts()
		}
	}()
	go s.runOTPReminders()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("POST /api/admin/login", s.login)
	mux.HandleFunc("POST /api/admin/logout", s.withAdmin(s.logout, false))
	mux.HandleFunc("GET /api/admin/me", s.withAdmin(s.me, false))
	mux.HandleFunc("GET /api/admin/admin-accounts", s.withAdmin(s.adminAccounts, false))
	mux.HandleFunc("POST /api/admin/admin-accounts/{id}/password", s.withAdmin(s.changeAdminPassword, false))
	mux.HandleFunc("DELETE /api/admin/admin-accounts/{id}", s.withAdmin(s.removeAdminAccount, true))
	mux.HandleFunc("GET /api/admin/overview", s.withAdmin(s.overview, false))
	mux.HandleFunc("GET /api/admin/analytics/visits", s.withAdmin(s.visitAnalytics, false))
	mux.HandleFunc("GET /api/admin/products", s.withAdmin(s.products, false))
	mux.HandleFunc("GET /api/admin/businesses", s.withAdmin(s.businesses, false))
	mux.HandleFunc("GET /api/admin/businesses/{id}/owner", s.withAdmin(s.businessOwner, true))
	mux.HandleFunc("GET /api/admin/businesses/{id}/products", s.withAdmin(s.businessProducts, false))
	mux.HandleFunc("GET /api/admin/users", s.withAdmin(s.users, true))
	mux.HandleFunc("GET /api/admin/users/{id}/products", s.withAdmin(s.userProducts, true))
	mux.HandleFunc("GET /api/admin/users/{id}/insights", s.withAdmin(s.userInsights, true))
	mux.HandleFunc("POST /api/admin/users/{id}/push", s.withAdmin(s.sendUserPush, true))
	mux.HandleFunc("GET /api/admin/push/audiences", s.withAdmin(s.pushAudiences, true))
	mux.HandleFunc("POST /api/admin/push/broadcast", s.withAdmin(s.broadcastPush, true))
	mux.HandleFunc("GET /api/admin/push/broadcast/{id}", s.withAdmin(s.broadcastPushStatus, true))
	mux.HandleFunc("GET /api/admin/otps", s.withSMSAccess(s.otps))
	mux.HandleFunc("POST /api/admin/otps/{region}/{id}/resend", s.withAdmin(s.resendOTP, true))
	mux.HandleFunc("GET /api/admin/sms/dashboard", s.withSMSAccess(s.smsDashboard))
	mux.HandleFunc("GET /api/admin/sms/otps", s.withSMSAccess(s.smsOTPHistory))
	mux.HandleFunc("POST /api/admin/sms/otps/{region}/{id}/resend", s.withSMSAccess(s.resendOTP))
	mux.HandleFunc("GET /api/admin/sms/users", s.withSMSAccess(s.smsUsers))
	mux.HandleFunc("POST /api/admin/sms/campaigns", s.withSMSAccess(s.smsCreateCampaign))
	mux.HandleFunc("POST /api/admin/sms/campaigns/{id}/state", s.withSMSAccess(s.smsCampaignState))
	mux.HandleFunc("POST /api/admin/sms/claim", s.withSMSAccess(s.smsClaim))
	mux.HandleFunc("POST /api/admin/sms/jobs/{id}/result", s.withSMSAccess(s.smsResult))
	mux.HandleFunc("GET /api/admin/events", s.withAdmin(s.events, false))
	mux.HandleFunc("POST /api/admin/products/{id}/approve", s.withAdmin(s.approveProduct, true))
	mux.HandleFunc("POST /api/admin/products/{id}/reject", s.withAdmin(s.rejectProduct, true))
	mux.HandleFunc("POST /api/admin/businesses/{id}/approve", s.withAdmin(s.approveBusiness, true))
	mux.HandleFunc("POST /api/admin/businesses/{id}/reject", s.withAdmin(s.rejectBusiness, true))
	mux.HandleFunc("GET /api/admin/home", s.withAdmin(s.homeContent, false))
	mux.HandleFunc("GET /api/admin/discovery", s.withAdmin(s.discoverySettings, false))
	mux.HandleFunc("PUT /api/admin/discovery", s.withAdmin(s.setDiscoverySettings, true))
	mux.HandleFunc("GET /api/admin/home/targets", s.withAdmin(s.homeTargets, false))
	mux.HandleFunc("POST /api/admin/home/banners", s.withAdmin(s.createHomeBanner, true))
	mux.HandleFunc("PUT /api/admin/home/banners/{id}", s.withAdmin(s.updateHomeBanner, true))
	mux.HandleFunc("POST /api/admin/home/categories", s.withAdmin(s.createHomeCategory, true))
	mux.HandleFunc("PUT /api/admin/home/categories/{id}", s.withAdmin(s.updateHomeCategory, true))
	mux.HandleFunc("GET /api/admin/home/categories/{id}/products", s.withAdmin(s.homeCategoryProducts, false))
	mux.HandleFunc("PUT /api/admin/home/categories/{id}/products/{productId}", s.withAdmin(s.addHomeCategoryProduct, true))
	mux.HandleFunc("DELETE /api/admin/home/categories/{id}/products/{productId}", s.withAdmin(s.removeHomeCategoryProduct, true))
	mux.HandleFunc("POST /api/admin/home/businesses/{id}/feature", s.withAdmin(s.setHomeBusinessFeature, true))
	mux.HandleFunc("PUT /api/admin/home/featured/order", s.withAdmin(s.setHomeFeaturedOrder, true))
	mux.HandleFunc("GET /api/admin/product-categories", s.withAdmin(s.productCategories, false))
	mux.HandleFunc("POST /api/admin/product-categories", s.withAdmin(s.createProductCategory, true))
	mux.HandleFunc("PUT /api/admin/product-categories/{id}", s.withAdmin(s.updateProductCategory, true))
	mux.HandleFunc("GET /api/admin/product-categories/{id}/products", s.withAdmin(s.productCategoryProducts, false))
	mux.HandleFunc("GET /api/admin/product-categories/candidates", s.withAdmin(s.productCategoryCandidates, false))
	mux.HandleFunc("PUT /api/admin/product-categories/{id}/products/{productId}", s.withAdmin(s.addProductCategoryProduct, true))
	mux.HandleFunc("DELETE /api/admin/product-categories/{id}/products/{productId}", s.withAdmin(s.removeProductCategoryProduct, true))
	mux.Handle("GET /media/", http.StripPrefix("/media/", http.FileServer(http.Dir(env("MEDIA_DIR", "/media")))))
	addr := env("LISTEN_ADDR", ":8080")
	log.Printf("Atelýam admin API listening on %s", addr)
	log.Fatal((&http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}).ListenAndServe())
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func fail(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, responseError{Error: message})
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.db.Ping(ctx); err != nil {
		fail(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func randomToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

func tokenHash(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

func checkDjangoPassword(password, stored string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2_sha256" {
		return false
	}
	iterations, err := strconv.Atoi(parts[1])
	if err != nil || iterations < 10000 || iterations > 2000000 {
		return false
	}
	expected, err := base64.StdEncoding.DecodeString(parts[3])
	if err != nil || len(expected) != sha256.Size {
		return false
	}
	actual := pbkdf2.Key([]byte(password), []byte(parts[2]), iterations, len(expected), sha256.New)
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func (s *server) rateLimited(ip string) bool {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	failure := s.loginFails[ip]
	if time.Now().After(failure.until) {
		delete(s.loginFails, ip)
		return false
	}
	return failure.count >= 5
}

func (s *server) recordLoginFailure(ip string) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	failure := s.loginFails[ip]
	if time.Now().After(failure.until) {
		failure = loginFailure{until: time.Now().Add(15 * time.Minute)}
	}
	failure.count++
	s.loginFails[ip] = failure
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	if s.rateLimited(ip) {
		fail(w, http.StatusTooManyRequests, "Too many attempts. Try again later.")
		return
	}
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || len(input.Username) > 150 || len(input.Password) > 256 {
		fail(w, http.StatusBadRequest, "Invalid login request")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var user adminUser
	var passwordHash string
	err = s.db.QueryRow(ctx, `SELECT id, username, is_superuser, password FROM auth_user WHERE username=$1 AND is_staff=true AND is_active=true`, input.Username).Scan(&user.ID, &user.Username, &user.Superuser, &passwordHash)
	if err != nil || !checkDjangoPassword(input.Password, passwordHash) {
		s.recordLoginFailure(ip)
		fail(w, http.StatusUnauthorized, "Username or password is incorrect")
		return
	}
	s.loginMu.Lock()
	delete(s.loginFails, ip)
	s.loginMu.Unlock()
	session, err := randomToken()
	if err != nil {
		fail(w, http.StatusInternalServerError, "Could not start session")
		return
	}
	csrf, err := randomToken()
	if err != nil {
		fail(w, http.StatusInternalServerError, "Could not start session")
		return
	}
	_, err = s.db.Exec(ctx, `INSERT INTO atelyam_admin_sessions (token_hash,csrf_hash,user_id,expires_at) VALUES ($1,$2,$3,now()+interval '12 hours')`, tokenHash(session), tokenHash(csrf), user.ID)
	if err != nil {
		log.Printf("session insert: %v", err)
		fail(w, http.StatusInternalServerError, "Could not start session")
		return
	}
	s.setCookie(w, "atelyam_admin_session", session, true, sessionHours*3600)
	s.setCookie(w, "atelyam_admin_csrf", csrf, false, sessionHours*3600)
	writeJSON(w, http.StatusOK, user)
}

func (s *server) setCookie(w http.ResponseWriter, name, value string, httpOnly bool, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: httpOnly, Secure: s.secureCookie, SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
}

type adminHandler func(http.ResponseWriter, *http.Request, adminUser, []byte)

func (s *server) withAdmin(next adminHandler, superuser bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("atelyam_admin_session")
		if err != nil || len(cookie.Value) != 43 {
			fail(w, http.StatusUnauthorized, "Please sign in")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		var user adminUser
		var csrfHash []byte
		err = s.db.QueryRow(ctx, `SELECT u.id,u.username,u.is_superuser,s.csrf_hash FROM atelyam_admin_sessions s JOIN auth_user u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.expires_at>now() AND s.revoked_at IS NULL AND u.is_staff=true AND u.is_active=true`, tokenHash(cookie.Value)).Scan(&user.ID, &user.Username, &user.Superuser, &csrfHash)
		if err != nil {
			fail(w, http.StatusUnauthorized, "Session expired. Please sign in again")
			return
		}
		if superuser && !user.Superuser {
			fail(w, http.StatusForbidden, "Administrator permission required")
			return
		}
		if r.Method != http.MethodGet {
			csrfCookie, err := r.Cookie("atelyam_admin_csrf")
			if err != nil || csrfCookie.Value == "" || subtle.ConstantTimeCompare(tokenHash(r.Header.Get("X-CSRF-Token")), csrfHash) != 1 || subtle.ConstantTimeCompare(tokenHash(csrfCookie.Value), csrfHash) != 1 {
				fail(w, http.StatusForbidden, "Security token missing. Refresh the page")
				return
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		next(w, r, user, tokenHash(cookie.Value))
	}
}

func (s *server) logout(w http.ResponseWriter, r *http.Request, _ adminUser, hash []byte) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	_, _ = s.db.Exec(ctx, `UPDATE atelyam_admin_sessions SET revoked_at=now() WHERE token_hash=$1`, hash)
	s.setCookie(w, "atelyam_admin_session", "", true, -1)
	s.setCookie(w, "atelyam_admin_csrf", "", false, -1)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) me(w http.ResponseWriter, _ *http.Request, user adminUser, _ []byte) {
	writeJSON(w, http.StatusOK, user)
}

func (s *server) overview(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var result struct {
		Users             int64 `json:"users"`
		Products          int64 `json:"products"`
		PendingProducts   int64 `json:"pendingProducts"`
		ApprovedProducts  int64 `json:"approvedProducts"`
		Businesses        int64 `json:"businesses"`
		PendingBusinesses int64 `json:"pendingBusinesses"`
	}
	err := s.db.QueryRow(ctx, `SELECT (SELECT count(*) FROM auth_user u LEFT JOIN mobile_account a ON a.user_id=u.id WHERE u.is_active=true AND NOT EXISTS (SELECT 1 FROM mobile_categoryuser b WHERE b.user_id=a.id) AND NOT EXISTS (SELECT 1 FROM mobile_product p WHERE p.user_id=a.id)), (SELECT count(*) FROM mobile_product), (SELECT count(*) FROM mobile_product WHERE pending IS TRUE), (SELECT count(*) FROM mobile_product WHERE pending IS FALSE), (SELECT count(*) FROM mobile_categoryuser), (SELECT count(*) FROM mobile_categoryuser WHERE status='pending')`).Scan(&result.Users, &result.Products, &result.PendingProducts, &result.ApprovedProducts, &result.Businesses, &result.PendingBusinesses)
	if err != nil {
		log.Printf("overview: %v", err)
		fail(w, http.StatusInternalServerError, "Could not load overview")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

type product struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Price       string    `json:"price"`
	Image       string    `json:"image"`
	Category    string    `json:"category"`
	Owner       string    `json:"owner"`
	Pending     bool      `json:"pending"`
	Rejected    bool      `json:"rejected"`
	ViewCount   int64     `json:"viewCount"`
	Created     time.Time `json:"created"`
}

type business struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Owner        string    `json:"owner"`
	Status       string    `json:"status"`
	Image        string    `json:"image"`
	ProductCount int64     `json:"productCount"`
	Created      time.Time `json:"created"`
	Phone        string    `json:"phone"`
	Description  string    `json:"description"`
	Address      string    `json:"address"`
	Instagram    string    `json:"instagram"`
	Tiktok       string    `json:"tiktok"`
	Youtube      string    `json:"youtube"`
	Website      string    `json:"website"`
	Lat          string    `json:"lat"`
	Long         string    `json:"long"`
	Popular      bool      `json:"popular"`
}

type businessProduct struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Image     string `json:"image"`
	Category  string `json:"category"`
	Pending   bool   `json:"pending"`
	Rejected  bool   `json:"rejected"`
	ViewCount int64  `json:"viewCount"`
}

func listParams(r *http.Request, allowed map[string]bool) (string, int, int, error) {
	state := r.URL.Query().Get("state")
	if state == "" {
		state = "pending"
	}
	if !allowed[state] {
		return "", 0, 0, errors.New("invalid state")
	}
	limit, offset, err := pagingParams(r)
	return state, limit, offset, err
}

func pagingParams(r *http.Request) (int, int, error) {
	limit := 30
	offset := 0
	if value := r.URL.Query().Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 100 {
			return 0, 0, errors.New("invalid limit")
		}
		limit = parsed
	}
	if value := r.URL.Query().Get("offset"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 || parsed > 1000000 {
			return 0, 0, errors.New("invalid offset")
		}
		offset = parsed
	}
	return limit, offset, nil
}

func (s *server) products(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	state, limit, offset, err := listParams(r, map[string]bool{"pending": true, "approved": true, "rejected": true, "all": true})
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var pendingCount, approvedCount, rejectedCount, allCount int64
	err = s.db.QueryRow(ctx, `SELECT COUNT(*) FILTER (WHERE p.pending IS TRUE), COUNT(*) FILTER (WHERE p.pending IS FALSE), COUNT(*) FILTER (WHERE p.pending IS NULL), COUNT(*) FROM mobile_product p JOIN mobile_account a ON a.id=p.user_id`).Scan(&pendingCount, &approvedCount, &rejectedCount, &allCount)
	if err != nil {
		log.Printf("product count: %v", err)
		fail(w, http.StatusInternalServerError, "Could not load products")
		return
	}
	statusCounts := map[string]int64{"pending": pendingCount, "approved": approvedCount, "rejected": rejectedCount, "all": allCount}
	totalCount := statusCounts[state]
	rows, err := s.db.Query(ctx, `SELECT p.id,p.name,p.description,p.price::text,COALESCE(p.img,''),COALESCE(c.name,''),a.user_name,COALESCE(p.pending,false),p.pending IS NULL,p.viewcount,p.created FROM mobile_product p LEFT JOIN mobile_categorytitle c ON c.id=p.category_id JOIN mobile_account a ON a.id=p.user_id WHERE ($1='all' OR ($1='pending' AND p.pending IS TRUE) OR ($1='approved' AND p.pending IS FALSE) OR ($1='rejected' AND p.pending IS NULL)) ORDER BY p.created DESC,p.id DESC LIMIT $2 OFFSET $3`, state, limit, offset)
	if err != nil {
		log.Printf("products: %v", err)
		fail(w, http.StatusInternalServerError, "Could not load products")
		return
	}
	defer rows.Close()
	items := make([]product, 0)
	for rows.Next() {
		var p product
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.Price, &p.Image, &p.Category, &p.Owner, &p.Pending, &p.Rejected, &p.ViewCount, &p.Created); err != nil {
			log.Printf("product scan: %v", err)
			fail(w, http.StatusInternalServerError, "Could not load products")
			return
		}
		items = append(items, p)
	}
	if rows.Err() != nil {
		fail(w, http.StatusInternalServerError, "Could not load products")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "nextOffset": offset + len(items), "hasMore": offset+len(items) < int(totalCount), "totalCount": totalCount, "statusCounts": statusCounts})
}

func (s *server) businesses(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	state, limit, offset, err := listParams(r, map[string]bool{"pending": true, "active": true, "inactive": true, "all": true})
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	if len(query) > 80 {
		fail(w, http.StatusBadRequest, "search is too long")
		return
	}
	if strings.HasPrefix(query, "+993") || strings.HasPrefix(query, "+998") {
		query = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(query)
		query = strings.TrimPrefix(strings.TrimPrefix(query, "+993"), "+998")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var pendingCount, activeCount, inactiveCount, allCount int64
	err = s.db.QueryRow(ctx, `SELECT COUNT(*) FILTER (WHERE b.status='pending'), COUNT(*) FILTER (WHERE b.status='active'), COUNT(*) FILTER (WHERE b.status='inactive'), COUNT(*) FROM mobile_categoryuser b JOIN mobile_account a ON a.id=b.user_id JOIN auth_user u ON u.id=a.user_id WHERE ($1='' OR strpos(lower(COALESCE(b."businessName",'')),lower($1))>0 OR strpos(lower(a.user_name),lower($1))>0 OR strpos(COALESCE(b."businessPhone",''),$1)>0 OR strpos(u.username,$1)>0)`, query).Scan(&pendingCount, &activeCount, &inactiveCount, &allCount)
	if err != nil {
		log.Printf("business count: %v", err)
		fail(w, http.StatusInternalServerError, "Could not load businesses")
		return
	}
	statusCounts := map[string]int64{"pending": pendingCount, "active": activeCount, "inactive": inactiveCount, "all": allCount}
	totalCount := statusCounts[state]
	rows, err := s.db.Query(ctx, `SELECT b.id,COALESCE(b."businessName",''),a.user_name,b.status,COALESCE(b.back_photo,''),COUNT(p.id),b.created,COALESCE(b."businessPhone",''),COALESCE(b.description,''),COALESCE(b.address,''),COALESCE(b.instagram,''),COALESCE(b.tiktok,''),COALESCE(b.youtube,''),COALESCE(b.website,''),COALESCE(b.lat,''),COALESCE(b.long,''),b.popular FROM mobile_categoryuser b JOIN mobile_account a ON a.id=b.user_id JOIN auth_user u ON u.id=a.user_id LEFT JOIN mobile_product p ON p.business_id=b.id WHERE ($1='all' OR b.status=$1) AND ($4='' OR strpos(lower(COALESCE(b."businessName",'')),lower($4))>0 OR strpos(lower(a.user_name),lower($4))>0 OR strpos(COALESCE(b."businessPhone",''),$4)>0 OR strpos(u.username,$4)>0) GROUP BY b.id,a.user_name ORDER BY b.created DESC,b.id DESC LIMIT $2 OFFSET $3`, state, limit, offset, query)
	if err != nil {
		log.Printf("businesses: %v", err)
		fail(w, http.StatusInternalServerError, "Could not load businesses")
		return
	}
	defer rows.Close()
	items := make([]business, 0)
	for rows.Next() {
		var b business
		if err := rows.Scan(&b.ID, &b.Name, &b.Owner, &b.Status, &b.Image, &b.ProductCount, &b.Created, &b.Phone, &b.Description, &b.Address, &b.Instagram, &b.Tiktok, &b.Youtube, &b.Website, &b.Lat, &b.Long, &b.Popular); err != nil {
			log.Printf("business scan: %v", err)
			fail(w, http.StatusInternalServerError, "Could not load businesses")
			return
		}
		items = append(items, b)
	}
	if rows.Err() != nil {
		fail(w, http.StatusInternalServerError, "Could not load businesses")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "nextOffset": offset + len(items), "hasMore": offset+len(items) < int(totalCount), "totalCount": totalCount, "statusCounts": statusCounts})
}

func (s *server) businessProducts(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, http.StatusBadRequest, "invalid business id")
		return
	}
	limit, offset, err := pagingParams(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	rows, err := s.db.Query(ctx, `SELECT p.id,p.name,COALESCE(p.img,''),COALESCE(c.name,''),COALESCE(p.pending,false),p.pending IS NULL,p.viewcount
		FROM mobile_categoryuser b
		JOIN mobile_product p ON p.business_id=b.id
		LEFT JOIN mobile_categorytitle c ON c.id=p.category_id
		WHERE b.id=$1
		ORDER BY p.created DESC,p.id DESC LIMIT $2 OFFSET $3`, id, limit+1, offset)
	if err != nil {
		log.Printf("business products: %v", err)
		fail(w, http.StatusInternalServerError, "Could not load business products")
		return
	}
	defer rows.Close()
	items := make([]businessProduct, 0, limit)
	for rows.Next() {
		var p businessProduct
		if err := rows.Scan(&p.ID, &p.Name, &p.Image, &p.Category, &p.Pending, &p.Rejected, &p.ViewCount); err != nil {
			log.Printf("business product scan: %v", err)
			fail(w, http.StatusInternalServerError, "Could not load business products")
			return
		}
		items = append(items, p)
	}
	if rows.Err() != nil {
		fail(w, http.StatusInternalServerError, "Could not load business products")
		return
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "nextOffset": offset + len(items), "hasMore": hasMore})
}

func (s *server) events(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	limit, offset, err := pagingParams(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var totalCount int64
	if err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM atelyam_admin_events`).Scan(&totalCount); err != nil {
		fail(w, http.StatusInternalServerError, "Could not load activity")
		return
	}
	rows, err := s.db.Query(ctx, `SELECT e.id,u.username,e.target_kind,e.target_id,e.action,e.created_at FROM atelyam_admin_events e JOIN auth_user u ON u.id=e.actor_user_id ORDER BY e.created_at DESC,e.id DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		fail(w, http.StatusInternalServerError, "Could not load activity")
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, targetID int64
		var actor, kind, action string
		var created time.Time
		if err := rows.Scan(&id, &actor, &kind, &targetID, &action, &created); err != nil {
			fail(w, http.StatusInternalServerError, "Could not load activity")
			return
		}
		items = append(items, map[string]any{"id": id, "actor": actor, "targetKind": kind, "targetId": targetID, "action": action, "created": created})
	}
	if err := rows.Err(); err != nil {
		fail(w, http.StatusInternalServerError, "Could not load activity")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "nextOffset": offset + len(items), "hasMore": offset+len(items) < int(totalCount), "totalCount": totalCount})
}

func (s *server) approveProduct(w http.ResponseWriter, r *http.Request, user adminUser, _ []byte) {
	s.approve(w, r, user, "product")
}

func (s *server) approveBusiness(w http.ResponseWriter, r *http.Request, user adminUser, _ []byte) {
	s.approve(w, r, user, "business")
}

func (s *server) rejectProduct(w http.ResponseWriter, r *http.Request, user adminUser, _ []byte) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, http.StatusBadRequest, "Invalid item ID")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		fail(w, http.StatusInternalServerError, "Could not save decision")
		return
	}
	defer tx.Rollback(ctx)
	var pending sql.NullBool
	err = tx.QueryRow(ctx, `SELECT pending FROM mobile_product WHERE id=$1 FOR UPDATE`, id).Scan(&pending)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusNotFound, "Product not found")
		return
	}
	if err != nil {
		log.Printf("reject product: %v", err)
		fail(w, http.StatusInternalServerError, "Could not save decision")
		return
	}
	if !pending.Valid {
		fail(w, http.StatusConflict, "Product has already been rejected")
		return
	}
	oldValue := "approved"
	if pending.Bool {
		oldValue = "pending"
	}
	if _, err = tx.Exec(ctx, `UPDATE mobile_product SET pending=NULL WHERE id=$1`, id); err != nil {
		fail(w, http.StatusInternalServerError, "Could not save decision")
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO atelyam_admin_events (actor_user_id,target_kind,target_id,action,old_value,new_value) VALUES ($1,'product',$2,'reject',$3,'rejected')`, user.ID, id, oldValue); err != nil {
		fail(w, http.StatusInternalServerError, "Could not save decision")
		return
	}
	if err = tx.Commit(ctx); err != nil {
		fail(w, http.StatusInternalServerError, "Could not save decision")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

func (s *server) approve(w http.ResponseWriter, r *http.Request, user adminUser, kind string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, http.StatusBadRequest, "Invalid item ID")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		fail(w, http.StatusInternalServerError, "Could not save decision")
		return
	}
	defer tx.Rollback(ctx)
	var old string
	if kind == "product" {
		var pending sql.NullBool
		err = tx.QueryRow(ctx, `SELECT pending FROM mobile_product WHERE id=$1 FOR UPDATE`, id).Scan(&pending)
		if err == nil && pending.Valid && !pending.Bool {
			fail(w, http.StatusConflict, "Product has already been approved")
			return
		}
		old = "pending"
		if !pending.Valid {
			old = "rejected"
		}
		if err == nil {
			_, err = tx.Exec(ctx, `UPDATE mobile_product SET pending=false WHERE id=$1`, id)
		}
	} else {
		err = tx.QueryRow(ctx, `SELECT status FROM mobile_categoryuser WHERE id=$1 FOR UPDATE`, id).Scan(&old)
		if old != "pending" && err == nil {
			fail(w, http.StatusConflict, "Business is no longer pending")
			return
		}
		if err == nil {
			_, err = tx.Exec(ctx, `UPDATE mobile_categoryuser SET status='active' WHERE id=$1`, id)
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusNotFound, "Item not found")
		return
	}
	if err != nil {
		log.Printf("approve %s: %v", kind, err)
		fail(w, http.StatusInternalServerError, "Could not save decision")
		return
	}
	newValue := "approved"
	if kind == "business" {
		newValue = "active"
	}
	_, err = tx.Exec(ctx, `INSERT INTO atelyam_admin_events (actor_user_id,target_kind,target_id,action,old_value,new_value) VALUES ($1,$2,$3,'approve',$4,$5)`, user.ID, kind, id, old, newValue)
	if err != nil {
		fail(w, http.StatusInternalServerError, "Could not save decision")
		return
	}
	if err = tx.Commit(ctx); err != nil {
		fail(w, http.StatusInternalServerError, "Could not save decision")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}
