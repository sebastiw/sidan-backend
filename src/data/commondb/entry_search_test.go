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

func TestReadEntries_Search(t *testing.T) {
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
	e1 := mk("#1", "Beer and Pizza", 0)
	mk("#2", "just beer", 1)
	e3 := mk("#3", "100% real_beer", 2)
	secretAll := mk("#4", "secret beer for members", 3)
	secretPers := mk("#5", "personal beer for 7", 4)
	db.Exec("INSERT INTO cl2003_permissions (id, user_id) VALUES (?, 0)", secretAll.Id)
	db.Exec("INSERT INTO cl2003_permissions (id, user_id) VALUES (?, 7)", secretPers.Id)
	// Written by prospect P9 / suspect S9, secret to member 7: member #9 is a different person
	secretByP := mk("P9", "prospect secret beer", 5)
	secretByS := mk("S9", "suspect secret beer", 6)
	db.Exec("INSERT INTO cl2003_permissions (id, user_id) VALUES (?, 7)", secretByP.Id)
	db.Exec("INSERT INTO cl2003_permissions (id, user_id) VALUES (?, 7)", secretByS.Id)

	repo := &commondb.CommonDatabase{DB: db}
	ids := func(es []models.Entry) []int64 {
		out := []int64{}
		for _, e := range es {
			out = append(out, e.Id)
		}
		return out
	}
	member := func(n int64) *int64 { return &n }

	t.Run("all words must match, case-insensitive", func(t *testing.T) {
		es, total, err := repo.ReadEntries(10, 0, "", "PIZZA beer", nil)
		assert.NoError(t, err)
		assert.Equal(t, []int64{e1.Id}, ids(es))
		assert.Equal(t, int64(1), total)
	})

	t.Run("matches sig and date", func(t *testing.T) {
		es, _, _ := repo.ReadEntries(10, 0, "", "#3", nil)
		assert.Equal(t, []int64{e3.Id}, ids(es))
		es, _, _ = repo.ReadEntries(10, 0, "", "2024-03-05 pizza", nil)
		assert.Equal(t, []int64{e1.Id}, ids(es))
	})

	t.Run("LIKE wildcards are literal", func(t *testing.T) {
		es, _, _ := repo.ReadEntries(10, 0, "", "100%", nil)
		assert.Equal(t, []int64{e3.Id}, ids(es))
		es, _, _ = repo.ReadEntries(10, 0, "", "%", nil)
		assert.Equal(t, []int64{e3.Id}, ids(es))
		es, _, _ = repo.ReadEntries(10, 0, "", "real_b", nil)
		assert.Equal(t, []int64{e3.Id}, ids(es))
		es, _, _ = repo.ReadEntries(10, 0, "", "realxbeer", nil)
		assert.Empty(t, es)
	})

	t.Run("secret entries only found by those who may read them", func(t *testing.T) {
		es, total, _ := repo.ReadEntries(10, 0, "", "secret", nil)
		assert.Empty(t, es)
		assert.Equal(t, int64(0), total)
		es, _, _ = repo.ReadEntries(10, 0, "", "secret", member(1))
		assert.Equal(t, []int64{secretAll.Id}, ids(es))

		es, _, _ = repo.ReadEntries(10, 0, "", "personal", nil)
		assert.Empty(t, es)
		es, _, _ = repo.ReadEntries(10, 0, "", "personal", member(1))
		assert.Empty(t, es)
		es, _, _ = repo.ReadEntries(10, 0, "", "personal", member(7)) // addressed
		assert.Equal(t, []int64{secretPers.Id}, ids(es))
		es, _, _ = repo.ReadEntries(10, 0, "", "personal", member(5)) // author (sig #5)
		assert.Equal(t, []int64{secretPers.Id}, ids(es))
	})

	t.Run("P and S signatures are not the member with the same number", func(t *testing.T) {
		es, _, _ := repo.ReadEntries(10, 0, "", "prospect suspect", member(9))
		assert.Empty(t, es)
		es, _, _ = repo.ReadEntries(10, 0, "", "prospect", member(7)) // addressed
		assert.Equal(t, []int64{secretByP.Id}, ids(es))
	})
}
