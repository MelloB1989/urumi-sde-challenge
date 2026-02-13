package users

import (
	"errors"
	"provisioner/internal/models"

	"github.com/MelloB1989/karma/v2/orm"
)

func VerifyUserAdmin(userID string) (bool, error) {
	userDB := orm.Load(&models.User{})
	defer userDB.Close()

	var u []models.User

	if err := userDB.GetByFieldEquals("Id", userID).Scan(&u); err != nil {
		return false, err
	}

	if len(u) == 0 {
		return false, errors.New("user not found")
	}

	user := u[0]

	return user.Role == models.AdminRole, nil
}
