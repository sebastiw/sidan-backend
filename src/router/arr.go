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

func NewArrHandler(db data.Database) ArrHandler {
	return ArrHandler{db}
}

type ArrHandler struct {
	db data.Database
}

func (ah ArrHandler) createArrHandler(w http.ResponseWriter, r *http.Request) {
	var a models.Arr
	_ = json.NewDecoder(r.Body).Decode(&a)

	slog.Info(ru.GetRequestId(r), "arr", a.Fmt())
	arr, err := ah.db.CreateArr(&a)
	if err != nil {
		http.Error(w, fmt.Sprintf("unable to render the error page: %v", err.Error()), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(arr)
}

func (ah ArrHandler) readArrHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.ParseInt(vars["id"], 10, 64)
	if err != nil {
		http.Error(w, fmt.Sprintf("unable to render the error page: %v", err.Error()), http.StatusInternalServerError)
		return
	}

	arr, err := ah.db.ReadArr(id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		http.Error(w, "arr not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, fmt.Sprintf("unable to render the error page: %v", err.Error()), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(arr)
}

func (ah ArrHandler) updateArrHandler(w http.ResponseWriter, r *http.Request) {
	var a models.Arr
	_ = json.NewDecoder(r.Body).Decode(&a)

	vars := mux.Vars(r)
	id, _ := strconv.Atoi(vars["id"])

	slog.Debug(ru.GetRequestId(r), "arr", a.Fmt())
	a.Id = int64(id)
	arr, err := ah.db.UpdateArr(&a)
	if err != nil {
		http.Error(w, fmt.Sprintf("unable to render the error page: %v", err.Error()), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(arr)
}

func (ah ArrHandler) deleteArrHandler(w http.ResponseWriter, r *http.Request) {
	var a models.Arr
	_ = json.NewDecoder(r.Body).Decode(&a)

	vars := mux.Vars(r)
	id, _ := strconv.Atoi(vars["id"])

	slog.Debug(ru.GetRequestId(r), "arr", a.Fmt())
	a.Id = int64(id)
	arr, err := ah.db.DeleteArr(&a)
	if err != nil {
		http.Error(w, fmt.Sprintf("unable to render the error page: %v", err.Error()), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(arr)
}

func (ah ArrHandler) readAllArrHandler(w http.ResponseWriter, r *http.Request) {
	take := MakeDefaultInt(r, "take", "20")
	skip := MakeDefaultInt(r, "skip", "0")
	rsqlQuery := r.URL.Query().Get("q")

	// Security check: filtering requires 'filtering' scope
	if rsqlQuery != "" {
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

	// Pass raw RSQL query to database layer
	arrs, err := ah.db.ReadArrs(take, skip, rsqlQuery)
	if err != nil {
		// Check if it's an RSQL parsing error (400) vs database error (500)
		if strings.Contains(err.Error(), "RSQL") || strings.Contains(err.Error(), "not allowed") {
			http.Error(w, fmt.Sprintf("invalid RSQL query: %v", err), http.StatusBadRequest)
			return
		}
		http.Error(w, fmt.Sprintf("unable to render the error page: %v", err.Error()), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(arrs)
}
