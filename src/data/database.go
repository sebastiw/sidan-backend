package data

import (
	"fmt"
	"log/slog"
	"errors"
	"time"

	// "gorm.io/gorm"

	"github.com/sebastiw/sidan-backend/src/models"
	"github.com/sebastiw/sidan-backend/src/config"
	"github.com/sebastiw/sidan-backend/src/data/mysqldb"
)

type Database interface {
	// Migrate() error
	IsEmpty() (bool, error)
	// BeginTransaction() *gorm.DB
	// CommitTransaction(*gorm.DB) error
	// RollbackTransaction(*gorm.DB) error

	GetSettingsById(settingsId int64) (*models.Settings, error)

	GetUserFromEmails(emails []string) (*models.User, error)

	CreateEntry(entry *models.Entry) (*models.Entry, error)
	ReadEntry(id int64) (*models.Entry, error)
	// ReadEntries returns the page of entries and the total number of matches (ignoring take/skip).
	ReadEntries(take int, skip int, filter string) ([]models.Entry, int64, error)
	UpdateEntry(entry *models.Entry) (*models.Entry, error)
	DeleteEntry(entry *models.Entry) (*models.Entry, error)
	LikeEntry(entryId int64, sig string, host string) error

	CreateMember(member *models.Member) (*models.Member, error)
	ReadMember(id int64) (*models.Member, error)
	ReadMemberByNumber(number int64) (*models.Member, error)
	ReadMemberByEmail(email string) (*models.Member, error)
	ReadMembers(onlyValid bool) ([]models.Member, error)
	UpdateMember(member *models.Member) (*models.Member, error)
	DeleteMember(member *models.Member) (*models.Member, error)
	SetPasswordReset(number int64, tokenHash string, expires time.Time) error
	ResetPassword(number int64, passwordHash string) error

	CreateArr(arr *models.Arr) (*models.Arr, error)
	ReadArr(id int64) (*models.Arr, error)
	ReadArrs(take int, skip int, rsqlFilter string) ([]models.Arr, error)
	UpdateArr(arr *models.Arr) (*models.Arr, error)
	DeleteArr(arr *models.Arr) (*models.Arr, error)

	ReadTopArr(from, to string, limit int) ([]models.TopStatistic, error)
	ReadTopLikes(from, to string, limit int) ([]models.TopStatistic, error)
	ReadTopEnheter(from, to string, limit int) ([]models.TopStatistic, error)

	CreateProspect(prospect *models.Prospect) (*models.Prospect, error)
	ReadProspect(id int64) (*models.Prospect, error)
	ReadProspects(status string) ([]models.Prospect, error)
	UpdateProspect(prospect *models.Prospect) (*models.Prospect, error)
	DeleteProspect(prospect *models.Prospect) (*models.Prospect, error)

	CreateArticle(article *models.Article) (*models.Article, error)
	ReadArticle(id int64) (*models.Article, error)
	ReadArticles(take int, skip int) ([]models.Article, error)
	UpdateArticle(article *models.Article) (*models.Article, error)
	DeleteArticle(article *models.Article) (*models.Article, error)

	// Auth operations
	CreateAuthState(state *models.AuthState) error
	GetAuthState(id string) (*models.AuthState, error)
	DeleteAuthState(id string) error
	CleanupExpiredAuthStates() error

	// Session operations (web flow refresh tokens)
	CreateSession(session *models.Session) error
	GetSession(token string) (*models.Session, error)
	DeleteSession(token string) error
	CleanupExpiredSessions() error
}

func NewDatabase() (Database, error) {
	var database Database
	var err error

	switch config.GetDatabase().Type {
	case "mysql":
		slog.Info("creating mysql database")
		database, err = mysqldb.NewMySQLDatabase()
	default:
		msg := fmt.Sprintf("unsupported database type: '%s'. supported types are: mysql, sqlite, postgres, mssql", config.GetDatabase().Type)
		return nil, errors.New(msg)
	}

	if err != nil {
		return nil, err
	}

	// err = database.Migrate()
	// if err != nil {
	//         return nil, err
	// }

	return database, nil
}
