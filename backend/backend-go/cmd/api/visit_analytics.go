package main

import (
	"context"
	"database/sql"
	"errors"
	"github.com/jackc/pgx/v5"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

type visitCount struct {
	Visits        int64 `json:"visits"`
	Users         int64 `json:"users"`
	Visitors      int64 `json:"visitors"`
	GuestVisitors int64 `json:"guestVisitors"`
}
type visitDay struct {
	Day string `json:"day"`
	visitCount
}
type visitTarget struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Image     string    `json:"image"`
	LastVisit time.Time `json:"lastVisit"`
	visitCount
}
type visitFilter struct {
	From, To, Kind, Query, Sort string
	Start, End                  time.Time
	Offset, Limit               int
}

var pgxVisitReadOnly = pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}

var visitTargets = map[string]struct{ table, name, image string }{
	"product":           {"mobile_product", "name", "img"},
	"business":          {"mobile_categoryuser", `"businessName"`, "back_photo"},
	"category":          {"mobile_hashtags", "name", "logo"},
	"business_category": {"mobile_categorytitle", "name", "img"},
}

func parseVisitFilter(q url.Values, now time.Time) (visitFilter, error) {
	zone, err := time.LoadLocation("Asia/Ashgabat")
	if err != nil {
		return visitFilter{}, err
	}
	f := visitFilter{From: q.Get("from"), To: q.Get("to"), Kind: q.Get("kind"), Query: strings.TrimSpace(q.Get("q")), Sort: q.Get("sort"), Limit: 25}
	if f.From == "" {
		f.From = now.In(zone).AddDate(0, 0, -29).Format("2006-01-02")
	}
	if f.To == "" {
		f.To = now.In(zone).Format("2006-01-02")
	}
	if f.Kind == "" {
		f.Kind = "business"
	}
	if f.Sort == "" {
		f.Sort = "visits"
	}
	if _, ok := visitTargets[f.Kind]; !ok {
		return f, errors.New("invalid visit kind")
	}
	if f.Sort != "visits" && f.Sort != "users" && f.Sort != "visitors" {
		return f, errors.New("invalid sort")
	}
	if len([]rune(f.Query)) > 100 {
		return f, errors.New("search is too long")
	}
	f.Start, err = time.ParseInLocation("2006-01-02", f.From, zone)
	if err != nil {
		return f, errors.New("invalid start date")
	}
	end, err := time.ParseInLocation("2006-01-02", f.To, zone)
	if err != nil {
		return f, errors.New("invalid end date")
	}
	f.End = end.AddDate(0, 0, 1)
	if f.Start.After(end) || f.End.Sub(f.Start) > 366*24*time.Hour {
		return f, errors.New("select 1 to 366 days")
	}
	if q.Has("offset") {
		f.Offset, err = strconv.Atoi(q.Get("offset"))
		if err != nil || f.Offset < 0 || f.Offset > 100000 {
			return f, errors.New("invalid offset")
		}
	}
	if q.Has("limit") {
		f.Limit, err = strconv.Atoi(q.Get("limit"))
		if err != nil || f.Limit < 1 || f.Limit > 50 {
			return f, errors.New("invalid limit")
		}
	}
	return f, nil
}

func (s *server) visitAnalytics(w http.ResponseWriter, r *http.Request, _ adminUser, _ []byte) {
	f, err := parseVisitFilter(r.URL.Query(), time.Now())
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	problem := func(err error) {
		log.Printf("visit analytics: %v", err)
		fail(w, 500, "Could not load visit analytics")
	}
	// A repeatable snapshot keeps totals, daily counts and rankings consistent during live traffic.
	tx, err := s.db.BeginTx(ctx, pgxVisitReadOnly)
	if err != nil {
		problem(err)
		return
	}
	defer tx.Rollback(ctx)
	counts := map[string]visitCount{"product": {}, "business": {}, "category": {}, "business_category": {}}
	var total visitCount
	rows, err := tx.Query(ctx, `SELECT kind,COUNT(*),COUNT(DISTINCT user_id),COUNT(DISTINCT COALESCE(visitor_id::text,'user:'||user_id::text)),COUNT(DISTINCT visitor_id) FILTER (WHERE user_id IS NULL) FROM mobile_visitevent
		WHERE occurred_at >= $1 AND occurred_at < $2 GROUP BY GROUPING SETS ((),(kind))`, f.Start, f.End)
	if err != nil {
		problem(err)
		return
	}
	for rows.Next() {
		var kind sql.NullString
		var count visitCount
		if err = rows.Scan(&kind, &count.Visits, &count.Users, &count.Visitors, &count.GuestVisitors); err != nil {
			rows.Close()
			problem(err)
			return
		}
		if kind.Valid {
			counts[kind.String] = count
		} else {
			total = count
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		problem(err)
		return
	}
	var first sql.NullTime
	if err = tx.QueryRow(ctx, `SELECT MIN(occurred_at) FROM mobile_visitevent`).Scan(&first); err != nil {
		problem(err)
		return
	}
	days := map[string]visitCount{}
	rows, err = tx.Query(ctx, `SELECT to_char(occurred_at AT TIME ZONE 'Asia/Ashgabat','YYYY-MM-DD'),COUNT(*),COUNT(DISTINCT user_id),COUNT(DISTINCT COALESCE(visitor_id::text,'user:'||user_id::text)),COUNT(DISTINCT visitor_id) FILTER (WHERE user_id IS NULL)
		FROM mobile_visitevent WHERE occurred_at >= $1 AND occurred_at < $2 GROUP BY 1 ORDER BY 1`, f.Start, f.End)
	if err != nil {
		problem(err)
		return
	}
	for rows.Next() {
		var day string
		var count visitCount
		if err = rows.Scan(&day, &count.Visits, &count.Users, &count.Visitors, &count.GuestVisitors); err != nil {
			rows.Close()
			problem(err)
			return
		}
		days[day] = count
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		problem(err)
		return
	}
	daily := make([]visitDay, 0)
	for date := f.Start; date.Before(f.End); date = date.AddDate(0, 0, 1) {
		day := date.Format("2006-01-02")
		daily = append(daily, visitDay{Day: day, visitCount: days[day]})
	}
	target := visitTargets[f.Kind] // Only identifiers from this static allow-list enter SQL.
	order := "v.visits DESC,v.visitors DESC,v.target_id"
	if f.Sort == "visitors" {
		order = "v.visitors DESC,v.visits DESC,v.target_id"
	}
	if f.Sort == "users" {
		order = "v.users DESC,v.visits DESC,v.target_id"
	}
	query := `WITH v AS (SELECT target_id,COUNT(*) visits,COUNT(DISTINCT user_id) users,COUNT(DISTINCT COALESCE(visitor_id::text,'user:'||user_id::text)) visitors,COUNT(DISTINCT visitor_id) FILTER (WHERE user_id IS NULL) guest_visitors,MAX(occurred_at) last_visit
		FROM mobile_visitevent WHERE kind=$1 AND occurred_at >= $2 AND occurred_at < $3 GROUP BY target_id)
		SELECT v.target_id,COALESCE(t.` + target.name + `,''),COALESCE(t.` + target.image + `,''),v.visits,v.users,v.visitors,v.guest_visitors,v.last_visit
		FROM v LEFT JOIN ` + target.table + ` t ON t.id=v.target_id
		WHERE ($4='' OR POSITION(LOWER($4) IN LOWER(COALESCE(t.` + target.name + `,'')))>0 OR v.target_id::text=$4)
		ORDER BY ` + order + ` LIMIT $5 OFFSET $6`
	rows, err = tx.Query(ctx, query, f.Kind, f.Start, f.End, f.Query, f.Limit+1, f.Offset)
	if err != nil {
		problem(err)
		return
	}
	items := make([]visitTarget, 0)
	for rows.Next() {
		var item visitTarget
		if err = rows.Scan(&item.ID, &item.Name, &item.Image, &item.Visits, &item.Users, &item.Visitors, &item.GuestVisitors, &item.LastVisit); err != nil {
			rows.Close()
			problem(err)
			return
		}
		items = append(items, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		problem(err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		problem(err)
		return
	}
	hasMore := len(items) > f.Limit
	if hasMore {
		items = items[:f.Limit]
	}
	var firstEvent *time.Time
	if first.Valid {
		firstEvent = &first.Time
	}
	writeJSON(w, 200, map[string]any{"from": f.From, "to": f.To, "timeZone": "Asia/Ashgabat", "kind": f.Kind,
		"total": total, "byKind": counts, "daily": daily, "items": items, "firstEventAt": firstEvent,
		"hasMore": hasMore, "nextOffset": f.Offset + len(items)})
}
