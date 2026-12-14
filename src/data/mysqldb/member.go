package mysqldb

import (
       "time"

       "github.com/sebastiw/sidan-backend/src/models"
)

func (d *MySQLDatabase) CreateMember(member *models.Member) (*models.Member, error) {
	return d.CommonDB.CreateMember(member)
}

func (d *MySQLDatabase) ReadMember(id int64) (*models.Member, error) {
	return d.CommonDB.ReadMember(id)
}

func (d *MySQLDatabase) ReadMemberByNumber(number int64) (*models.Member, error) {
	return d.CommonDB.ReadMemberByNumber(number)
}

func (d *MySQLDatabase) ReadMemberByEmail(email string) (*models.Member, error) {
	return d.CommonDB.ReadMemberByEmail(email)
}

func (d *MySQLDatabase) ReadMembers(onlyValid bool) ([]models.Member, error) {
	return d.CommonDB.ReadMembers(onlyValid)
}

func (d *MySQLDatabase) UpdateMember(member *models.Member) (*models.Member, error) {
	return d.CommonDB.UpdateMember(member)
}

func (d *MySQLDatabase) DeleteMember(member *models.Member) (*models.Member, error) {
	return d.CommonDB.DeleteMember(member)
}

func (d *MySQLDatabase) SetPasswordReset(number int64, tokenHash string, expires time.Time) error {
	return d.CommonDB.SetPasswordReset(number, tokenHash, expires)
}

func (d *MySQLDatabase) ResetPassword(number int64, passwordHash string) error {
	return d.CommonDB.ResetPassword(number, passwordHash)
}
