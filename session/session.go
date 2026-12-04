// Package session serves the sprite-sheet sessions: the page that lists them
// as tiles, and each session's steps, starting with naming it.
package session

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/errorpage"
	"github.com/ryotaro612/petshop/layout"
	"github.com/starfederation/datastar-go/datastar"
)

// maxSessionName keeps names short enough to fit on a tile.
const maxSessionName = 100

// session is a row of the sessions table.
type session struct {
	SessionID string `db:"session_id"`
	Name      string `db:"name"`
	UpdatedAt string `db:"updated_at"`
}

// updated is the last update in local time, for the tile.
func (s session) updated() string {
	t, err := time.ParseInLocation(time.DateTime, s.UpdatedAt, time.UTC)
	if err != nil {
		return s.UpdatedAt
	}
	return t.Local().Format("2006-01-02 15:04")
}

// NewListPageHandler serves the Video Generation page, which lists the
// sessions as tiles.
func NewListPageHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		layout.Serve(w, r, "/", "Video Generation", sessionsBody())
	})
}

// NewStartPageHandler serves step 1 for a session that does not exist yet.
func NewStartPageHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		layout.Serve(w, r, "/sessions/new", "New session", newSessionBody())
	})
}

// NewTilesHandler answers with the #sessions fragment: the sessions
// whose name contains the $q signal, most recently updated first.
func NewTilesHandler(db *sqlx.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var signals struct {
			Q string `json:"q"`
		}
		datastar.ReadSignals(r, &signals)
		q := strings.TrimSpace(signals.Q)
		sse := datastar.NewSSE(w, r)
		var sessions []session
		// A substring filter on short names; FTS5 would not match inside Japanese words.
		err := db.SelectContext(r.Context(), &sessions,
			`SELECT session_id, name, updated_at FROM sessions
			WHERE name LIKE '%' || ? || '%' ESCAPE '\'
			ORDER BY updated_at DESC, session_id DESC`, escapeLike(q))
		if err != nil {
			slog.Error("list sessions", "err", err)
			sse.PatchElementTempl(sessionTilesMessage("Could not load the sessions."))
			return
		}
		sse.PatchElementTempl(sessionTiles(sessions, q))
	})
}

// escapeLike makes LIKE match s literally, with \ as the escape character.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// sessionName returns the trimmed name, or a message for the user when it is
// not acceptable.
func sessionName(value string) (string, string) {
	name := strings.TrimSpace(value)
	switch {
	case name == "":
		return "", "Enter a name."
	case utf8.RuneCountInString(name) > maxSessionName:
		return "", "Use at most 100 characters."
	}
	return name, ""
}

// NewCreateHandler creates a session from step 1's form and moves the
// browser to it; an unacceptable name answers with the form and a message.
func NewCreateHandler(db *sqlx.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Read the form before the response starts.
		value := r.FormValue("name")
		sse := datastar.NewSSE(w, r)
		name, problem := sessionName(value)
		if problem != "" {
			sse.PatchElementTempl(nameForm("/sessions", value, problem, false))
			return
		}
		s := session{SessionID: uuid.NewV7().String(), Name: name}
		if _, err := db.NamedExecContext(r.Context(),
			"INSERT INTO sessions (session_id, name) VALUES (:session_id, :name)", s); err != nil {
			slog.Error("create session", "err", err)
			sse.PatchElementTempl(nameForm("/sessions", name, "Could not create the session.", false))
			return
		}
		path := "/sessions/" + s.SessionID
		sse.PatchElementTempl(layout.Content(s.Name, sessionBody(s, false)))
		sse.MarshalAndPatchSignals(map[string]string{"path": path})
		sse.ExecuteScript("history.pushState(null, '', '" + path + "')")
	})
}

// loadSession reads the session named by the {id} path value; ok is false
// when the id is malformed or unknown, after logging any other failure.
func loadSession(db *sqlx.DB, r *http.Request) (session, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return session{}, false
	}
	var s session
	err = db.GetContext(r.Context(), &s,
		"SELECT session_id, name, updated_at FROM sessions WHERE session_id = ?", id.String())
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.Error("load session", "err", err)
	}
	return s, err == nil
}

// NewPageHandler serves a session at its furthest step; step 1 is the
// only step so far.
func NewPageHandler(db *sqlx.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, ok := loadSession(db, r)
		if !ok {
			errorpage.Serve(w, r, http.StatusNotFound)
			return
		}
		layout.Serve(w, r, "/sessions/"+s.SessionID, s.Name, sessionBody(s, false))
	})
}

// NewRenameHandler saves a new name from step 1's form.
func NewRenameHandler(db *sqlx.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		value := r.FormValue("name")
		s, ok := loadSession(db, r)
		if !ok {
			errorpage.Serve(w, r, http.StatusNotFound)
			return
		}
		sse := datastar.NewSSE(w, r)
		action := "/sessions/" + s.SessionID + "/name"
		name, problem := sessionName(value)
		if problem != "" {
			sse.PatchElementTempl(nameForm(action, value, problem, false))
			return
		}
		if _, err := db.ExecContext(r.Context(),
			"UPDATE sessions SET name = ?, updated_at = CURRENT_TIMESTAMP WHERE session_id = ?",
			name, s.SessionID); err != nil {
			slog.Error("rename session", "err", err)
			sse.PatchElementTempl(nameForm(action, name, "Could not save the name.", false))
			return
		}
		s.Name = name
		sse.PatchElementTempl(layout.Content(s.Name, sessionBody(s, true)))
	})
}

// NewDeleteHandler deletes a session and removes its tile.
func NewDeleteHandler(db *sqlx.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			errorpage.Serve(w, r, http.StatusNotFound)
			return
		}
		if _, err := db.ExecContext(r.Context(),
			"DELETE FROM sessions WHERE session_id = ?", id.String()); err != nil {
			slog.Error("delete session", "err", err)
			errorpage.Serve(w, r, http.StatusInternalServerError)
			return
		}
		datastar.NewSSE(w, r).RemoveElementByID(sessionTileID(id.String()))
	})
}

func sessionTileID(sessionID string) string {
	return "session-" + sessionID
}
