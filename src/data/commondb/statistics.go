package commondb

import (
	"regexp"
	"sort"
	"strings"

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
	if from != "" {
		query = query.Where("LEFT(start_date, 10) >= ?", from)
	}
	if to != "" {
		query = query.Where("LEFT(start_date, 10) <= ?", to)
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
	if from != "" {
		query = query.Where("DATE(datetime) >= ?", from)
	}
	if to != "" {
		query = query.Where("DATE(datetime) <= ?", to)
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
