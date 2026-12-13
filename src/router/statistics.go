package router

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/sebastiw/sidan-backend/src/data"
	"github.com/sebastiw/sidan-backend/src/models"
)

type StatisticsHandler struct {
	db data.Database
}

func NewStatisticsHandler(db data.Database) StatisticsHandler {
	return StatisticsHandler{db}
}

func writeStatistics(w http.ResponseWriter, top []models.TopStatistic, err error) {
	if err != nil {
		http.Error(w, fmt.Sprintf("unable to render the error page: %v", err.Error()), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(top)
}

func (sh StatisticsHandler) topArrHandler(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	limit := MakeDefaultInt(r, "limit", "5")
	if _, err := time.Parse("2006-01-02", from); from != "" && err != nil {
		http.Error(w, "from must be YYYY-MM-DD", http.StatusBadRequest)
		return
	}
	if _, err := time.Parse("2006-01-02", to); to != "" && err != nil {
		http.Error(w, "to must be YYYY-MM-DD", http.StatusBadRequest)
		return
	}
	if limit < 1 || limit > 100 {
		http.Error(w, "limit must be between 1 and 100", http.StatusBadRequest)
		return
	}

	top, err := sh.db.ReadTopArr(from, to, limit)
	writeStatistics(w, top, err)
}

func (sh StatisticsHandler) topLikesHandler(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	limit := MakeDefaultInt(r, "limit", "5")
	if _, err := time.Parse("2006-01-02", from); from != "" && err != nil {
		http.Error(w, "from must be YYYY-MM-DD", http.StatusBadRequest)
		return
	}
	if _, err := time.Parse("2006-01-02", to); to != "" && err != nil {
		http.Error(w, "to must be YYYY-MM-DD", http.StatusBadRequest)
		return
	}
	if limit < 1 || limit > 100 {
		http.Error(w, "limit must be between 1 and 100", http.StatusBadRequest)
		return
	}

	top, err := sh.db.ReadTopLikes(from, to, limit)
	writeStatistics(w, top, err)
}

func (sh StatisticsHandler) topEnheterHandler(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	limit := MakeDefaultInt(r, "limit", "5")
	if _, err := time.Parse("2006-01-02", from); from != "" && err != nil {
		http.Error(w, "from must be YYYY-MM-DD", http.StatusBadRequest)
		return
	}
	if _, err := time.Parse("2006-01-02", to); to != "" && err != nil {
		http.Error(w, "to must be YYYY-MM-DD", http.StatusBadRequest)
		return
	}
	if limit < 1 || limit > 100 {
		http.Error(w, "limit must be between 1 and 100", http.StatusBadRequest)
		return
	}

	top, err := sh.db.ReadTopEnheter(from, to, limit)
	writeStatistics(w, top, err)
}
