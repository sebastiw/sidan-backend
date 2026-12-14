package commondb

import (

	"github.com/sebastiw/sidan-backend/src/models"
)

func (d *CommonDatabase) GetUserFromEmails(emails []string) (*models.User, error) {
	var user models.User
	result := d.DB.Where("email IN ? AND isvalid = true", emails).First(&user)

	if result.Error != nil {
		return nil,result.Error
	}
	return &user,nil
}
