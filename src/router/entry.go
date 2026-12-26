package router

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gorilla/mux"
	"gorm.io/gorm"

	"github.com/sebastiw/sidan-backend/src/auth"
	"github.com/sebastiw/sidan-backend/src/data"
	"github.com/sebastiw/sidan-backend/src/models"
	ru "github.com/sebastiw/sidan-backend/src/router_util"
)

// GetMemberFromContext retrieves member from auth context or returns nil
func GetMemberFromContext(r *http.Request) *models.Member {
	return auth.GetMember(r)
}

func NewEntryHandler(db data.Database) EntryHandler {
	return EntryHandler{db}
}

type EntryHandler struct {
	db data.Database
}

func (eh EntryHandler) createEntryHandler(w http.ResponseWriter, r *http.Request) {
	var e models.Entry
	_ = json.NewDecoder(r.Body).Decode(&e)

	// Set sig and email from bearer token (auth required)
	claims := auth.GetClaims(r)
	e.Sig = fmt.Sprintf("#%d", claims.MemberNumber)
	e.Email = claims.Email

	slog.Debug(ru.GetRequestId(r), "entry", e)
	entry, err := eh.db.CreateEntry(&e)
	if err != nil {
		http.Error(w, fmt.Sprintf("unable to render the error page: %v", err.Error()), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(entry)
}

func (eh EntryHandler) readEntryHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, _ := strconv.ParseInt(vars["id"], 10, 64)

	entry, err := eh.db.ReadEntry(id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		http.Error(w, "entry not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, fmt.Sprintf("unable to render the error page: %v", err.Error()), http.StatusInternalServerError)
		return
	}

	// Get viewer member ID from auth context (nil if unauthenticated)
	var viewerMemberID *int64
	member := GetMemberFromContext(r)
	if member != nil {
		viewerMemberID = &member.Number
	}

	// Apply message filtering based on permissions
	FilterEntryMessage(entry, viewerMemberID)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(entry)
}

func (eh EntryHandler) updateEntryHandler(w http.ResponseWriter, r *http.Request) {
	var e models.Entry
	_ = json.NewDecoder(r.Body).Decode(&e)

	vars := mux.Vars(r)
	id, _ := strconv.ParseInt(vars["id"], 10, 64)

	slog.Debug(ru.GetRequestId(r), "entry", e)
	e.Id = int64(id)
	entry, err := eh.db.UpdateEntry(&e)
	if err != nil {
		http.Error(w, fmt.Sprintf("unable to render the error page: %v", err.Error()), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(entry)
}

func (eh EntryHandler) deleteEntryHandler(w http.ResponseWriter, r *http.Request) {
	var e models.Entry
	_ = json.NewDecoder(r.Body).Decode(&e)

	vars := mux.Vars(r)
	id, _ := strconv.ParseInt(vars["id"], 10, 64)

	slog.Debug(ru.GetRequestId(r), "entry", e)
	e.Id = int64(id)
	entry, err := eh.db.DeleteEntry(&e)
	if err != nil {
		http.Error(w, fmt.Sprintf("unable to render the error page: %v", err.Error()), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(entry)
}

// Responses:
//
//	default: []Entry
//	200: [Entry]
//
//swagger:route GET /db/entries entry readAllEntry
func (eh EntryHandler) readAllEntryHandler(w http.ResponseWriter, r *http.Request) {
	take := MakeDefaultInt(r, "take", "20")
	skip := MakeDefaultInt(r, "skip", "0")
	rsqlQuery := r.URL.Query().Get("q")
	search := r.URL.Query().Get("search")

	// Security check: filtering and searching require 'filtering' scope
	if rsqlQuery != "" || search != "" {
		scopes := auth.GetScopes(r)
		hasFilteringScope := false
		if scopes != nil {
			for _, scope := range scopes {
				if scope == auth.FilteringScope {
					hasFilteringScope = true
					break
				}
			}
		}

		if !hasFilteringScope {
			http.Error(w, "filtering requires 'filtering' scope", http.StatusForbidden)
			return
		}
	}

	// Get viewer member ID from auth context (nil if unauthenticated)
	var viewerMemberID *int64
	member := GetMemberFromContext(r)
	if member != nil {
		viewerMemberID = &member.Number
	}

	// Pass raw RSQL query and free-text search to database layer
	entries, total, err := eh.db.ReadEntries(take, skip, rsqlQuery, search, viewerMemberID)
	if err != nil {
		// Check if it's an RSQL parsing error (400) vs database error (500)
		if strings.Contains(err.Error(), "RSQL") || strings.Contains(err.Error(), "not allowed") {
			http.Error(w, fmt.Sprintf("invalid RSQL query: %v", err), http.StatusBadRequest)
			return
		}
		http.Error(w, fmt.Sprintf("unable to render the error page: %v", err.Error()), http.StatusInternalServerError)
		return
	}

	// Apply message filtering (and the per-viewer liked flag) to all entries
	FilterEntriesMessages(entries, viewerMemberID)

	w.Header().Set("X-Total-Count", strconv.FormatInt(total, 10))
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(entries)
}

func (eh EntryHandler) likeEntryHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, _ := strconv.ParseInt(vars["id"], 10, 64)

	member := auth.GetMember(r)
	if member == nil {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}

	sig := strconv.FormatInt(member.Number, 10)
	host := clientIP(r)
	err := eh.db.LikeEntry(id, sig, host)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%v"}`, err.Error()), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
