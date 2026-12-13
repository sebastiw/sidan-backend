package mysqldb

import (
	"github.com/sebastiw/sidan-backend/src/models"
)

func (d *MySQLDatabase) ReadTopArr(from, to string, limit int) ([]models.TopStatistic, error) {
	return d.CommonDB.ReadTopArr(from, to, limit)
}

func (d *MySQLDatabase) ReadTopLikes(from, to string, limit int) ([]models.TopStatistic, error) {
	return d.CommonDB.ReadTopLikes(from, to, limit)
}

func (d *MySQLDatabase) ReadTopEnheter(from, to string, limit int) ([]models.TopStatistic, error) {
	return d.CommonDB.ReadTopEnheter(from, to, limit)
}
