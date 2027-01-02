package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"hermes/internal/auth"
)

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{2,63}$`)

func (h *authHTTP) account(w http.ResponseWriter, r *http.Request) {
	u := identity(r)
	if r.URL.Path == "/api/account/avatar" {
		h.avatar(w, r)
		return
	}
	if r.URL.Path == "/api/account/preferences" {
		if r.Method == "GET" {
			var raw string
			err := h.db.QueryRow(`SELECT value FROM user_preferences WHERE user_id=?`, u.ID).Scan(&raw)
			if errors.Is(err, sql.ErrNoRows) {
				raw = "{}"
			} else if err != nil {
				writeError(w, 503, "Preferences unavailable")
				return
			}
			writeJSON(w, 200, json.RawMessage(raw))
			return
		}
		if r.Method == "PUT" {
			var value map[string]string
			if !decodeAuth(w, r, &value) {
				return
			}
			if value == nil {
				writeError(w, 400, "Preferences must be an object")
				return
			}
			for k, v := range value {
				if !strings.HasPrefix(k, "hermes.") || len(k) > 128 || len(v) > 4096 {
					writeError(w, 400, "Invalid preference")
					return
				}
			}
			data, _ := json.Marshal(value)
			// A device sends only what it changed and keeps the rest.
			result, err := h.db.Exec(`INSERT INTO user_preferences(user_id,value) VALUES(?,?) ON CONFLICT(user_id) DO UPDATE SET value=json_patch(value,excluded.value),updated_at=unixepoch() WHERE length(json_patch(value,excluded.value))<=65536`, u.ID, string(data))
			if err != nil {
				writeError(w, 500, "Unable to save preferences")
				return
			}
			if saved, err := result.RowsAffected(); err != nil || saved == 0 {
				writeError(w, 413, "Too many preferences")
				return
			}
			writeJSON(w, 200, value)
			return
		}
	}
	if r.URL.Path == "/api/account/password" && r.Method == "PUT" {
		var in struct {
			CurrentPassword string `json:"currentPassword"`
			Password        string `json:"password"`
		}
		if !decodeAuth(w, r, &in) {
			return
		}
		if !h.allow(r) {
			writeError(w, 429, "Try again later")
			return
		}
		var old string
		if h.db.QueryRow(`SELECT password_hash FROM users WHERE id=?`, u.ID).Scan(&old) != nil {
			writeError(w, 503, "Account unavailable")
			return
		}
		ok, err := auth.VerifyPassword(old, in.CurrentPassword)
		if err != nil || !ok {
			writeError(w, 403, "Password verification failed")
			return
		}
		encoded, err := auth.HashPassword(in.Password)
		if err != nil {
			writeError(w, 400, "Password must contain 12 to 1024 bytes; retry if busy")
			return
		}
		if auth.ChangeVerifiedPassword(h.db, u.ID, old, encoded) != nil {
			writeError(w, 503, "Unable to change password")
			return
		}
		h.setCookie(w, "")
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if r.URL.Path == "/api/account/sessions" && r.Method == "DELETE" {
		if auth.RevokeUserSessions(h.db, u.ID) != nil {
			writeError(w, 503, "Unable to revoke sessions")
			return
		}
		h.setCookie(w, "")
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if u.Role != "admin" {
		writeError(w, 403, "Administrator required")
		return
	}
	if r.URL.Path == "/api/admin/users" && r.Method == "GET" {
		rows, err := h.db.Query(`SELECT id,username,role,disabled FROM users ORDER BY username`)
		if err != nil {
			writeError(w, 503, "Accounts unavailable")
			return
		}
		defer rows.Close()
		type item struct {
			auth.Identity
			Disabled bool `json:"disabled"`
		}
		items := []item{}
		for rows.Next() {
			var v item
			if rows.Scan(&v.ID, &v.Username, &v.Role, &v.Disabled) != nil {
				writeError(w, 500, "Accounts unavailable")
				return
			}
			items = append(items, v)
		}
		if rows.Err() != nil {
			writeError(w, 500, "Accounts unavailable")
			return
		}
		writeJSON(w, 200, items)
		return
	}
	if r.URL.Path == "/api/admin/users" && r.Method == "POST" {
		var in struct {
			Username string `json:"username"`
			Password string `json:"password"`
			Role     string `json:"role"`
		}
		if !decodeAuth(w, r, &in) {
			return
		}
		in.Username = strings.TrimSpace(in.Username)
		if !usernamePattern.MatchString(in.Username) || (in.Role != "reader" && in.Role != "admin") {
			writeError(w, 400, "Invalid username or role")
			return
		}
		encoded, err := auth.HashPassword(in.Password)
		if err != nil {
			writeError(w, 400, "Password must contain 12 to 1024 bytes; retry if busy")
			return
		}
		id, err := auth.RandomToken()
		if err != nil {
			writeError(w, 503, "Account unavailable")
			return
		}
		if _, err := h.db.Exec(`INSERT INTO users(id,username,password_hash,role) VALUES(?,?,?,?)`, id, in.Username, encoded, in.Role); err != nil {
			writeError(w, 409, "Unable to create account; username may be in use")
			return
		}
		writeJSON(w, 201, auth.Identity{ID: id, Username: in.Username, Role: in.Role})
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/admin/users/") && r.Method == "PUT" {
		id := strings.TrimPrefix(r.URL.Path, "/api/admin/users/")
		var in struct {
			Role     string `json:"role"`
			Disabled bool   `json:"disabled"`
			Password string `json:"password"`
		}
		if !decodeAuth(w, r, &in) {
			return
		}
		if in.Role != "admin" && in.Role != "reader" {
			writeError(w, 400, "Invalid role")
			return
		}
		var encoded string
		var err error
		if in.Password != "" {
			encoded, err = auth.HashPassword(in.Password)
			if err != nil {
				writeError(w, 400, "Invalid password or authentication busy")
				return
			}
		}
		tx, err := h.db.Begin()
		if err != nil {
			writeError(w, 503, "Account unavailable")
			return
		}
		defer tx.Rollback()
		var role string
		var disabled bool
		if tx.QueryRow(`SELECT role,disabled FROM users WHERE id=?`, id).Scan(&role, &disabled) != nil {
			writeError(w, 404, "Account not found")
			return
		}
		if role == "admin" && !disabled && (in.Role != "admin" || in.Disabled) {
			var count int
			if tx.QueryRow(`SELECT count(*) FROM users WHERE role='admin' AND disabled=0`).Scan(&count) != nil || count <= 1 {
				writeError(w, 409, "Keep at least one active administrator")
				return
			}
		}
		if _, err = tx.Exec(`UPDATE users SET role=?,disabled=?,password_hash=CASE WHEN ?='' THEN password_hash ELSE ? END WHERE id=?`, in.Role, in.Disabled, encoded, encoded, id); err == nil {
			_, err = tx.Exec(`DELETE FROM sessions WHERE user_id=?`, id)
		}
		if err != nil || tx.Commit() != nil {
			writeError(w, 503, "Unable to update account")
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	writeError(w, 404, "Endpoint not found")
}
