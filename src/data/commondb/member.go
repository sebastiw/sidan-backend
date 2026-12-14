package commondb

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"github.com/sebastiw/sidan-backend/src/models"
)

func (d *CommonDatabase) applyMemberDefaults(member *models.Member) error {
	if member.Number == 0 {
		var maxNumber int64
		if err := d.DB.Model(&models.Member{}).Select("COALESCE(MAX(number), 2)").Scan(&maxNumber).Error; err != nil {
			return err
		}
		member.Number = maxNumber + 1
	}
	if member.Isvalid == nil {
		t := true
		member.Isvalid = &t
	}
	return nil
}

func (d *CommonDatabase) CreateMember(member *models.Member) (*models.Member, error) {
	if err := d.applyMemberDefaults(member); err != nil {
		return nil, err
	}
	result := d.DB.Create(&member)
	if result.Error != nil {
		return nil, result.Error
	}
	return member, nil
}

func (d *CommonDatabase) ReadMember(id int64) (*models.Member, error) {
	var member models.Member

	result := d.DB.First(&member, models.Member{Id: id})

	if result.Error != nil {
		return nil, result.Error
	}
	return &member, nil
}

func (d *CommonDatabase) ReadMemberByNumber(number int64) (*models.Member, error) {
	var member models.Member

	result := d.DB.First(&member, models.Member{Number: number})

	if result.Error != nil {
		return nil, result.Error
	}
	return &member, nil
}

func (d *CommonDatabase) ReadMemberByEmail(email string) (*models.Member, error) {
	var member models.Member

	result := d.DB.Where("isvalid = 1 AND email = ?", email).First(&member)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, result.Error
	}
	return &member, nil
}

func (d *CommonDatabase) ReadMembers(onlyValid bool) ([]models.Member, error) {
	var members []models.Member

	result := d.DB.Where("isvalid = 1").Order("number desc").Find(&members)

	if result.Error != nil {
		return nil, result.Error
	}
	return members, nil
}

func (d *CommonDatabase) UpdateMember(member *models.Member) (*models.Member, error) {
	result := d.DB.Model(member).Updates(member)
	if result.Error != nil {
		return nil, result.Error
	}
	return member, nil
}

func (d *CommonDatabase) DeleteMember(member *models.Member) (*models.Member, error) {
	result := d.DB.Delete(&member)

	if result.Error != nil {
		return nil, result.Error
	}
	return member, nil
}

// SetPasswordReset stores a hashed one-time reset token for a member.
func (d *CommonDatabase) SetPasswordReset(number int64, tokenHash string, expires time.Time) error {
	return d.DB.Model(&models.Member{}).Where("number = ?", number).
		Updates(map[string]interface{}{"password_reset_hash": tokenHash, "password_reset_expires": expires}).Error
}

// ResetPassword sets a new password hash, clears the reset token and logs the
// member out everywhere by deleting all their refresh-token sessions.
func (d *CommonDatabase) ResetPassword(number int64, passwordHash string) error {
	return d.DB.Transaction(func(tx *gorm.DB) error {
		err := tx.Model(&models.Member{}).Where("number = ?", number).
			Updates(map[string]interface{}{"password": passwordHash, "password_reset_hash": nil, "password_reset_expires": nil}).Error
		if err != nil {
			return err
		}
		return tx.Where("member_number = ?", number).Delete(&models.Session{}).Error
	})
}
