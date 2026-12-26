package commondb_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/sebastiw/sidan-backend/src/data/commondb"
	"github.com/sebastiw/sidan-backend/src/models"
)

func TestReadEntries_Total(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	assert.NoError(t, err)
	db.AutoMigrate(&models.Entry{})
	db.Exec("CREATE TABLE IF NOT EXISTS `2003_likes` (date TEXT, time TEXT, id INTEGER, sig TEXT, host TEXT)")
	db.Exec("CREATE TABLE IF NOT EXISTS `cl2003_msgs_kumpaner` (id INTEGER, number TEXT)")
	db.Exec("CREATE TABLE IF NOT EXISTS `cl2003_permissions` (id INTEGER, user_id INTEGER)")

	base := time.Date(2024, 3, 5, 12, 0, 0, 0, time.UTC)
	mk := func(sig, msg string, h int) models.Entry {
		e := models.Entry{Sig: sig, Msg: msg, DateTime: base.Add(time.Duration(h) * time.Hour)}
		assert.NoError(t, db.Create(&e).Error)
		return e
	}
	mk("#1", "Beer and Pizza", 0)
	mk("#2", "just beer", 1)
	mk("#3", "100% real_beer", 2)
	secretAll := mk("#4", "secret beer for members", 3)
	secretPers := mk("#5", "personal beer for 7", 4)
	db.Exec("INSERT INTO cl2003_permissions (id, user_id) VALUES (?, 0)", secretAll.Id)
	db.Exec("INSERT INTO cl2003_permissions (id, user_id) VALUES (?, 7)", secretPers.Id)

	repo := &commondb.CommonDatabase{DB: db}

	t.Run("counts everything and ignores take", func(t *testing.T) {
		es, total, err := repo.ReadEntries(2, 0, "", "", nil)
		assert.NoError(t, err)
		assert.Len(t, es, 2)
		assert.Equal(t, int64(5), total)
	})

	t.Run("total counts grouped RSQL queries once per entry", func(t *testing.T) {
		_, total, err := repo.ReadEntries(1, 0, "likes=lt=5", "", nil)
		assert.NoError(t, err)
		assert.Equal(t, int64(5), total)
	})
}
