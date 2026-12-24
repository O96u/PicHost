package main

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

type randomRoute struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Path        string  `json:"path"`
	Enabled     bool    `json:"enabled"`
	AllImages   bool    `json:"allImages"`
	UserID      int64   `json:"userId"`
	TagMode     string  `json:"tagMode"`
	Invalid     bool    `json:"invalid"`
	AllowTagIDs []int64 `json:"allowTagIds"`
	DenyTagIDs  []int64 `json:"denyTagIds"`
}

func (a *app) randomRoutesAPI(w http.ResponseWriter, r *http.Request) {
	if a.require(w, r, false, false, true) == nil {
		return
	}
	if r.Method == "GET" {
		a.listRandomRoutes(w, r)
		return
	}
	a.storageMu.Lock()
	defer a.storageMu.Unlock()
	if a.require(w, r, false, false, true) == nil {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if r.PathValue("id") != "" && id <= 0 {
		bad(w, "Invalid rule ID")
		return
	}
	if r.Method == "PATCH" && id == 0 {
		var b struct{ Enabled *bool }
		if !readJSON(w, r, &b) {
			return
		}
		if b.Enabled == nil {
			bad(w, "Missing service state")
			return
		}
		if _, err := a.db.Exec(settingSQL, "randomEnabled", strconv.FormatBool(*b.Enabled)); err != nil {
			internal(w, err)
			return
		}
		jsonOut(w, 200, M{"success": true})
		return
	}
	if r.Method == "DELETE" {
		res, err := a.db.Exec("DELETE FROM random_routes WHERE id=?", id)
		if err != nil {
			internal(w, err)
			return
		}
		if n, _ := res.RowsAffected(); n != 1 {
			fail(w, 404, "NOT_FOUND", "Rule not found")
			return
		}
		jsonOut(w, 200, M{"success": true})
		return
	}
	var b randomRoute
	if !readJSON(w, r, &b) {
		return
	}
	b.Name = strings.TrimSpace(b.Name)
	b.Path = strings.TrimPrefix(strings.TrimSpace(b.Path), "/")
	if b.Name == "" || utf8.RuneCountInString(b.Name) > 80 || !validRandomPath(b.Path) || b.UserID < 0 ||
		(b.TagMode != "or" && b.TagMode != "and") || len(b.AllowTagIDs) > 100 || len(b.DenyTagIDs) > 100 ||
		(b.AllImages && len(b.AllowTagIDs) > 0) || (!b.AllImages && len(b.AllowTagIDs) == 0 && b.Enabled) {
		bad(w, "Invalid random rule")
		return
	}
	tx, err := a.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	if b.UserID > 0 {
		var n int
		if err = tx.QueryRow("SELECT COUNT(*) FROM users WHERE id=?", b.UserID).Scan(&n); err != nil {
			internal(w, err)
			return
		}
		if n != 1 {
			bad(w, "User not found")
			return
		}
	}
	seen := map[int64]bool{}
	for _, ids := range [][]int64{b.AllowTagIDs, b.DenyTagIDs} {
		for _, tag := range ids {
			if tag <= 0 || seen[tag] {
				bad(w, "Duplicate or conflicting tag")
				return
			}
			seen[tag] = true
			var n int
			if err = tx.QueryRow("SELECT COUNT(*) FROM tags WHERE id=?", tag).Scan(&n); err != nil {
				internal(w, err)
				return
			}
			if n != 1 {
				bad(w, "Tag not found")
				return
			}
		}
	}
	var conflict int
	if err = tx.QueryRow("SELECT COUNT(*) FROM random_routes WHERE path=? AND id<>?", b.Path, id).Scan(&conflict); err != nil {
		internal(w, err)
		return
	}
	if conflict != 0 {
		fail(w, 409, "CONFLICT", "Path already exists")
		return
	}
	if id == 0 {
		var n int
		if err = tx.QueryRow("SELECT COUNT(*) FROM random_routes").Scan(&n); err != nil {
			internal(w, err)
			return
		}
		if n >= 100 {
			bad(w, "Too many random rules")
			return
		}
		res, err := tx.Exec("INSERT INTO random_routes(name,path,enabled,all_images,user_id,tag_mode,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?)", b.Name, b.Path, b.Enabled, b.AllImages, b.UserID, b.TagMode, now(), now())
		if err != nil {
			internal(w, err)
			return
		}
		id, err = res.LastInsertId()
		if err != nil {
			internal(w, err)
			return
		}
	} else {
		res, err := tx.Exec("UPDATE random_routes SET name=?,path=?,enabled=?,all_images=?,user_id=?,tag_mode=?,invalid=0,updated_at=? WHERE id=?", b.Name, b.Path, b.Enabled, b.AllImages, b.UserID, b.TagMode, now(), id)
		if err != nil {
			internal(w, err)
			return
		}
		if n, _ := res.RowsAffected(); n != 1 {
			fail(w, 404, "NOT_FOUND", "Rule not found")
			return
		}
		if _, err = tx.Exec("DELETE FROM random_route_tags WHERE route_id=?", id); err != nil {
			internal(w, err)
			return
		}
	}
	for _, group := range []struct {
		mode string
		ids  []int64
	}{{"allow", b.AllowTagIDs}, {"deny", b.DenyTagIDs}} {
		for _, tag := range group.ids {
			if _, err = tx.Exec("INSERT INTO random_route_tags(route_id,tag_id,mode) VALUES(?,?,?)", id, tag, group.mode); err != nil {
				internal(w, err)
				return
			}
		}
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, M{"success": true, "id": id})
}

func (a *app) listRandomRoutes(w http.ResponseWriter, r *http.Request) {
	tx, err := a.db.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	var state string
	if err = tx.QueryRow("SELECT value FROM settings WHERE key='randomEnabled'").Scan(&state); err != nil && err != sql.ErrNoRows {
		internal(w, err)
		return
	}
	routes := []randomRoute{}
	rows, err := tx.Query("SELECT id,name,path,enabled,all_images,user_id,tag_mode,invalid FROM random_routes ORDER BY id")
	if err != nil {
		internal(w, err)
		return
	}
	for rows.Next() {
		var x randomRoute
		if err = rows.Scan(&x.ID, &x.Name, &x.Path, &x.Enabled, &x.AllImages, &x.UserID, &x.TagMode, &x.Invalid); err != nil {
			rows.Close()
			internal(w, err)
			return
		}
		x.AllowTagIDs = []int64{}
		x.DenyTagIDs = []int64{}
		routes = append(routes, x)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		internal(w, err)
		return
	}
	for i := range routes {
		rr, err := tx.Query("SELECT tag_id,mode FROM random_route_tags WHERE route_id=? ORDER BY tag_id", routes[i].ID)
		if err != nil {
			internal(w, err)
			return
		}
		for rr.Next() {
			var id int64
			var mode string
			if err = rr.Scan(&id, &mode); err != nil {
				rr.Close()
				internal(w, err)
				return
			}
			if mode == "allow" {
				routes[i].AllowTagIDs = append(routes[i].AllowTagIDs, id)
			} else {
				routes[i].DenyTagIDs = append(routes[i].DenyTagIDs, id)
			}
		}
		err = rr.Err()
		rr.Close()
		if err != nil {
			internal(w, err)
			return
		}
	}
	tags := []M{}
	rows, err = tx.Query("SELECT t.id,t.name,u.username,t.color FROM tags t JOIN users u ON t.user_id=u.id ORDER BY u.username,t.name")
	if err != nil {
		internal(w, err)
		return
	}
	for rows.Next() {
		var id int64
		var name, user, color string
		if err = rows.Scan(&id, &name, &user, &color); err != nil {
			rows.Close()
			internal(w, err)
			return
		}
		tags = append(tags, M{"id": id, "name": name, "username": user, "color": color})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		internal(w, err)
		return
	}
	users := []M{}
	rows, err = tx.Query("SELECT id,username FROM users ORDER BY username")
	if err != nil {
		internal(w, err)
		return
	}
	for rows.Next() {
		var id int64
		var name string
		if err = rows.Scan(&id, &name); err != nil {
			rows.Close()
			internal(w, err)
			return
		}
		users = append(users, M{"id": id, "username": name})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, M{"enabled": state == "true", "items": routes, "tags": tags, "users": users, "imageBaseUrl": a.imageOrigin(r)})
}
