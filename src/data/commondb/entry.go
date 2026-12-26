package commondb

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	rsql "github.com/sebastiw/go-rsql-mysql"
	"github.com/sebastiw/sidan-backend/src/models"
	"gorm.io/gorm"
)

// RSQL configuration for entries filtering
var (
	entryVirtualMap = map[string]string{
		"likes":    "COUNT(DISTINCT CONCAT(LikeRecords.sig, '|', LikeRecords.host))",
		"kumpaner": "SideKicks.number",
	}

	entryAllowedKeys = []string{
		"cl2003_msgs.datetime",
		"cl2003_msgs.msg",
		"cl2003_msgs.sig",
		"cl2003_msgs.lat",
		"cl2003_msgs.lon",
		"cl2003_msgs.enheter",
		"COUNT(DISTINCT CONCAT(LikeRecords.sig, '|', LikeRecords.host))",
		"SideKicks.number",
	}
)

func (d *CommonDatabase) CreateEntry(entry *models.Entry) (*models.Entry, error) {
	// Set current date and time if not provided
	now := time.Now()
	if entry.Date == "" {
		entry.Date = now.Format("2006-01-02")
	}
	if entry.Time == "" {
		entry.Time = now.Format("15:04:05")
	}
	// Set DateTime field (required for database)
	if entry.DateTime.IsZero() {
		entry.DateTime = now
	}

	result := d.DB.Create(&entry)
	if result.Error != nil {
		return nil, result.Error
	}

	// If Secret is set but no explicit permissions provided, insert a user_id=0 row
	// (user_id=0 means "visible to all authenticated members, hidden from unauthenticated")
	if entry.Secret && len(entry.Permissions) == 0 {
		perm := models.Permission{Id: entry.Id, UserId: 0}
		d.DB.Create(&perm)
	}

	return entry, nil
}

func (d *CommonDatabase) ReadEntry(id int64) (*models.Entry, error) {
	var entry models.Entry

	// Load entry with related data
	result := d.DB.Preload("SideKicks").
		Preload("LikeRecords").
		Preload("Permissions").
		First(&entry, models.Entry{Id: id})

	if result.Error != nil {
		return nil, result.Error
	}

	// Compute virtual fields
	entry.Likes = int64(len(entry.LikeRecords))
	entry.Secret = len(entry.Permissions) > 0
	entry.PersonalSecret = false
	for _, perm := range entry.Permissions {
		if perm.UserId != 0 {
			entry.PersonalSecret = true
			break
		}
	}

	return &entry, nil
}

// likeEscaper escapes the LIKE wildcards in user supplied search words.
var likeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

// entrySearchColumns are the columns a search word may match, cast to text.
var entrySearchColumns = []string{
	"CAST(cl2003_msgs.id AS CHAR)",
	"CAST(cl2003_msgs.datetime AS CHAR)",
	"cl2003_msgs.msg",
	"cl2003_msgs.sig",
}

// applyEntrySearch limits query to entries matching every word of search, and
// that the viewer may read: public entries, entries secret to all members (if
// viewer is a member), and personal secrets the viewer wrote or is addressed by.
// Secret entries the viewer cannot read are excluded rather than matched and
// redacted, so a search can't be used to probe their content.
func applyEntrySearch(query *gorm.DB, search string, viewer *int64) *gorm.DB {
	for _, word := range strings.Fields(search) {
		pattern := "%" + likeEscaper.Replace(word) + "%"
		conds := make([]string, len(entrySearchColumns))
		args := make([]interface{}, len(entrySearchColumns))
		for i, col := range entrySearchColumns {
			conds[i] = col + " LIKE ? ESCAPE '!'"
			args[i] = pattern
		}
		query = query.Where("("+strings.Join(conds, " OR ")+")", args...)
	}

	visible := "NOT EXISTS (SELECT 1 FROM cl2003_permissions perm WHERE perm.id = cl2003_msgs.id)"
	if viewer != nil {
		n := strconv.FormatInt(*viewer, 10)
		visible += " OR EXISTS (SELECT 1 FROM cl2003_permissions perm WHERE perm.id = cl2003_msgs.id AND perm.user_id IN (0, ?))" +
			" OR cl2003_msgs.sig = ?"
		return query.Where("("+visible+")", *viewer, "#"+n)
	}
	return query.Where("(" + visible + ")")
}

// ReadEntries lists entries newest first. rsqlFilter and search may be empty.
// search: every whitespace separated word must occur (case-insensitive) in id,
// datetime, msg or sig, limited to entries viewer (nil if unauthenticated) may read.
// The returned total is the number of entries matching rsqlFilter and search,
// ignoring take and skip.
func (d *CommonDatabase) ReadEntries(take int, skip int, rsqlFilter string, search string, viewer *int64) ([]models.Entry, int64, error) {
	var entries []models.Entry

	// Start with base query
	query := d.DB.Model(&models.Entry{})

	// If RSQL filtering requested, parse and apply
	if rsqlFilter != "" {
		// Create parser with key transformer
		parser, err := rsql.NewParser(
			rsql.MySQL(),
			rsql.WithKeyTransformers(func(key string) string {
				// Map virtual fields to SQL expressions
				if sqlExpr, ok := entryVirtualMap[key]; ok {
					return sqlExpr
				}
				// Prefix regular fields with table name for JOIN clarity
				return "cl2003_msgs." + key
			}),
		)
		if err != nil {
			return nil, 0, fmt.Errorf("RSQL parser creation failed: %w", err)
		}

		// Parse RSQL query string to SQL
		sqlCondition, err := parser.Process(rsqlFilter, rsql.SetAllowedKeys(entryAllowedKeys))
		if err != nil {
			return nil, 0, fmt.Errorf("RSQL parse error: %w", err)
		}

		whereClause, havingClause := SplitWhereHaving(sqlCondition)

		// Apply joins
		// Using aliases that match entryVirtualMap
		query = query.
			Select("cl2003_msgs.*").
			Joins("LEFT JOIN `2003_likes` LikeRecords ON LikeRecords.id = cl2003_msgs.id").
			Joins("LEFT JOIN `cl2003_msgs_kumpaner` SideKicks ON SideKicks.id = cl2003_msgs.id")

		// Apply WHERE clause if there are non-aggregated conditions
		if whereClause != "" {
			query = query.Where(whereClause)
		}

		// Group by is always needed when we have joins with potential multiple rows
		query = query.Group("cl2003_msgs.id")

		// Apply HAVING clause if there are aggregated conditions
		if havingClause != "" {
			query = query.Having(havingClause)
		}
	}

	if strings.TrimSpace(search) != "" {
		query = applyEntrySearch(query, search, viewer)
	}

	// Count before pagination. Counting a sub-select works for grouped queries too.
	var total int64
	countQuery := query.Session(&gorm.Session{}).Select("cl2003_msgs.id")
	result := d.DB.Table("(?) AS matching", countQuery).Count(&total)
	if result.Error != nil {
		return nil, 0, result.Error
	}

	// Execute query with ordering and pagination
	result = query.
		Order("cl2003_msgs.id DESC"). // Explicit table prefix to avoid ambiguity
		Limit(take).
		Offset(skip).
		Preload("SideKicks").
		Preload("LikeRecords").
		Preload("Permissions").
		Find(&entries)

	if result.Error != nil {
		return nil, 0, result.Error
	}

	// Post-process: compute virtual fields from loaded relationships
	for i := range entries {
		entries[i].Likes = int64(len(entries[i].LikeRecords))
		entries[i].Secret = len(entries[i].Permissions) > 0
		entries[i].PersonalSecret = false
		for _, perm := range entries[i].Permissions {
			if perm.UserId != 0 {
				entries[i].PersonalSecret = true
				break
			}
		}
	}

	return entries, total, nil
}

func (d *CommonDatabase) UpdateEntry(entry *models.Entry) (*models.Entry, error) {
	result := d.DB.Model(entry).Updates(entry)

	if result.Error != nil {
		return nil, result.Error
	}
	return entry, nil
}

func (d *CommonDatabase) DeleteEntry(entry *models.Entry) (*models.Entry, error) {
	result := d.DB.Delete(&entry)

	if result.Error != nil {
		return nil, result.Error
	}
	return entry, nil
}

func (d *CommonDatabase) LikeEntry(entryId int64, sig string, host string) error {
	// Check if like already exists for this entryId and sig combination
	var count int64
	result := d.DB.Table("2003_likes").
		Where("id = ? AND sig = ?", entryId, sig).
		Count(&count)
	if result.Error != nil {
		return result.Error
	}
	if count > 0 {
		return nil // Like already exists, return success (idempotent)
	}

	now := time.Now()
	like := map[string]interface{}{
		"date": now.Format("2006-01-02"),
		"time": now.Format("15:04:05"),
		"id":   entryId,
		"sig":  sig,
		"host": host,
	}
	result = d.DB.Table("2003_likes").Create(like)
	return result.Error
}
