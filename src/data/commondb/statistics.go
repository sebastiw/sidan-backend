package commondb

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/sebastiw/sidan-backend/src/models"
)

var memberNumber = regexp.MustCompile(`^#[0-9]+$`)

// The top lists take from and to as YYYY-MM-DD, inclusive. Empty
// means unbounded.

// ReadTopArr counts attendances per member, once per arr, ignoring fularr.
func (d *CommonDatabase) ReadTopArr(from, to string, limit int) ([]models.TopStatistic, error) {
	query := d.DB.Model(&models.Arr{}).
		Where("fularr IS NULL OR LOWER(fularr) NOT IN ?", []string{"1", "true"}).
		Where("deltagare <> ''")
	// Compare on the bare column (works for "YYYY-MM-DD HH:MM" strings too)
	if from != "" {
		query = query.Where("start_date >= ?", from)
	}
	if to != "" {
		toDate, err := time.Parse("2006-01-02", to)
		if err != nil {
			return nil, err
		}
		// start_date < the day after "to", so all of "to" is included
		query = query.Where("start_date < ?", toDate.AddDate(0, 0, 1).Format("2006-01-02"))
	}

	var deltagare []string
	if err := query.Pluck("deltagare", &deltagare).Error; err != nil {
		return nil, err
	}

	// count distinct members
	counts := map[string]int64{}
	for _, row := range deltagare {
		seen := map[string]bool{}
		for _, s := range strings.Split(row, ",") {
			s = strings.TrimSpace(s)
			if memberNumber.MatchString(s) && !seen[s] {
				seen[s] = true
				counts[s]++
			}
		}
	}

	top := []models.TopStatistic{}
	for sig, count := range counts {
		top = append(top, models.TopStatistic{Sig: sig, Count: count})
	}
	sort.Slice(top, func(i, j int) bool {
		if top[i].Count != top[j].Count {
			return top[i].Count > top[j].Count
		}
		return top[i].Sig < top[j].Sig
	})
	if len(top) > limit {
		top = top[:limit]
	}
	return top, nil
}

// ReadTopLikes counts likes per signature.
func (d *CommonDatabase) ReadTopLikes(from, to string, limit int) ([]models.TopStatistic, error) {
	query := d.DB.Model(&models.Like{}).
		Select("sig, COUNT(*) AS count").
		Where("LENGTH(sig) > 1")
	if from != "" {
		query = query.Where("date >= ?", from)
	}
	if to != "" {
		query = query.Where("date <= ?", to)
	}

	var top []models.TopStatistic
	result := query.
		Group("sig").
		Order("count DESC, sig ASC").
		Limit(limit).
		Scan(&top)
	if result.Error != nil {
		return nil, result.Error
	}
	return top, nil
}

// ReadTopEnheter sums enheter per member, grouped on the first word
// of the signature.
func (d *CommonDatabase) ReadTopEnheter(from, to string, limit int) ([]models.TopStatistic, error) {
	query := d.DB.Model(&models.Entry{}).
		Select("SUBSTRING_INDEX(TRIM(sig), ' ', 1) AS sig, SUM(enheter) AS count").
		Where("enheter <> -1").
		Where("sig REGEXP ?", "^[#sSpP]").
		Where("LENGTH(SUBSTRING_INDEX(TRIM(sig), ' ', 1)) > 1")
	// Compare on the bare column so an index on datetime can be used
	// (wrapping it in DATE() forces a full table scan).
	if from != "" {
		query = query.Where("datetime >= ?", from)
	}
	if to != "" {
		toDate, err := time.Parse("2006-01-02", to)
		if err != nil {
			return nil, err
		}
		// datetime < the day after "to", so all of "to" is included
		query = query.Where("datetime < ?", toDate.AddDate(0, 0, 1).Format("2006-01-02"))
	}

	var top []models.TopStatistic
	result := query.
		Group("SUBSTRING_INDEX(TRIM(sig), ' ', 1)").
		Having("SUM(enheter) > 0").
		Order("count DESC, sig ASC").
		Limit(limit).
		Scan(&top)
	if result.Error != nil {
		return nil, result.Error
	}
	return top, nil
}
