package admin

import (
	storeHelper "provisioner/internal/helpers/store"
	"provisioner/internal/models"
	"strings"
	"time"

	"github.com/MelloB1989/karma/utils"
	"github.com/MelloB1989/karma/v2/orm"
	"github.com/gofiber/fiber/v2"
)

func CreateUser(c *fiber.Ctx) error {
	type req struct {
		Email    string           `json:"email" validate:"required,email"`
		Password string           `json:"password" validate:"required,min=8,max=100"`
		Role     models.UserRoles `json:"role" validate:"required"`
		Name     string           `json:"name" validate:"required"`
		Plan     models.StorePlan `json:"plan"`
	}

	var body req
	if err := c.BodyParser(&body); err != nil {
		return err
	}
	if body.Plan == "" {
		body.Plan = models.StorePlanBasic
	}

	hashedPassword, err := utils.HashPassword(body.Password)
	if err != nil {
		return err
	}

	if len(strings.Split(body.Name, " ")) != 2 {
		return fiber.ErrBadRequest
	}

	user := &models.User{
		Id:        utils.GenerateID(),
		Email:     body.Email,
		Password:  hashedPassword,
		Role:      body.Role,
		Plan:      body.Plan,
		FirstName: strings.Split(body.Name, " ")[0],
		LastName:  strings.Split(body.Name, " ")[1],
		CreatedAt: time.Now(),
	}

	userDB := orm.Load(&models.User{})
	defer userDB.Close()

	if err := userDB.Insert(user); err != nil {
		return err
	}

	user.Password = ""
	return c.Status(fiber.StatusCreated).JSON(user)
}

func GetUser(c *fiber.Ctx) error {
	id := c.Params("id")

	userDB := orm.Load(&models.User{})
	defer userDB.Close()

	var u []models.User
	if err := userDB.GetByFieldEquals("Id", id).Scan(&u); err != nil {
		return err
	}
	if len(u) == 0 {
		return fiber.ErrNotFound
	}

	u[0].Password = ""
	if u[0].Plan == "" {
		u[0].Plan = models.StorePlanBasic
	}

	return c.Status(fiber.StatusOK).JSON(u[0])
}

func GetUsers(c *fiber.Ctx) error {
	userDB := orm.Load(&models.User{})
	defer userDB.Close()

	var u []models.User
	if err := userDB.GetAll().Scan(&u); err != nil {
		return err
	}

	users := make([]fiber.Map, 0, len(u))
	for i := range u {
		u[i].Password = ""
		if u[i].Plan == "" {
			u[i].Plan = models.StorePlanBasic
		}
		activeCount, err := storeHelper.CountActiveStoresByUser(u[i].Id)
		if err != nil {
			activeCount = 0
		}
		quota := fiber.Map{
			"max_stores":   storeHelper.MaxStoresPerUser,
			"used_stores":  activeCount,
			"cpu_total":    u[i].Plan.TotalMaxCPU(storeHelper.MaxStoresPerUser),
			"memory_total": u[i].Plan.TotalMaxMemory(storeHelper.MaxStoresPerUser),
			"cpu_used":     u[i].Plan.TotalMaxCPU(activeCount),
			"memory_used":  u[i].Plan.TotalMaxMemory(activeCount),
		}
		users = append(users, fiber.Map{
			"user":  u[i],
			"quota": quota,
		})
	}

	return c.Status(fiber.StatusOK).JSON(users)
}

func GetUserQuota(c *fiber.Ctx) error {
	id := c.Params("id")

	userDB := orm.Load(&models.User{})
	defer userDB.Close()

	var u []models.User
	if err := userDB.GetByFieldEquals("Id", id).Scan(&u); err != nil {
		return err
	}
	if len(u) == 0 {
		return fiber.ErrNotFound
	}

	plan := u[0].Plan
	if plan == "" {
		plan = models.StorePlanBasic
	}

	activeCount, err := storeHelper.CountActiveStoresByUser(id)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "failed to count stores",
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"user_id":      id,
		"plan":         plan,
		"max_stores":   storeHelper.MaxStoresPerUser,
		"used_stores":  activeCount,
		"remaining":    storeHelper.MaxStoresPerUser - activeCount,
		"cpu_total":    plan.TotalMaxCPU(storeHelper.MaxStoresPerUser),
		"memory_total": plan.TotalMaxMemory(storeHelper.MaxStoresPerUser),
		"cpu_used":     plan.TotalMaxCPU(activeCount),
		"memory_used":  plan.TotalMaxMemory(activeCount),
	})
}

func UpdateUser(c *fiber.Ctx) error {
	id := c.Params("id")

	userDB := orm.Load(&models.User{})
	defer userDB.Close()

	var u []models.User
	if err := userDB.GetByFieldEquals("Id", id).Scan(&u); err != nil {
		return err
	}
	if len(u) == 0 {
		return fiber.ErrNotFound
	}

	type req struct {
		Email    string           `json:"email" validate:"required,email"`
		Password string           `json:"password" validate:"required,min=8,max=100"`
		Role     models.UserRoles `json:"role" validate:"required"`
		Name     string           `json:"name" validate:"required"`
		Plan     models.StorePlan `json:"plan"`
	}

	var body req
	if err := c.BodyParser(&body); err != nil {
		return err
	}

	hashedPassword, err := utils.HashPassword(body.Password)
	if err != nil {
		return err
	}

	plan := u[0].Plan
	if body.Plan != "" {
		plan = body.Plan
	}
	user := &models.User{
		Id:        id,
		Email:     body.Email,
		Password:  hashedPassword,
		Role:      body.Role,
		Plan:      plan,
		FirstName: strings.Split(body.Name, " ")[0],
		LastName:  strings.Split(body.Name, " ")[1],
		UpdatedAt: time.Now(),
	}

	if err := userDB.Update(user, user.Id); err != nil {
		return err
	}

	user.Password = ""
	if user.Plan == "" {
		user.Plan = models.StorePlanBasic
	}
	return c.Status(fiber.StatusOK).JSON(user)
}

func DeleteUser(c *fiber.Ctx) error {
	id := c.Params("id")

	userDB := orm.Load(&models.User{})
	defer userDB.Close()

	if _, err := userDB.DeleteByPrimaryKey(id); err != nil {
		return err
	}

	return c.Status(fiber.StatusOK).JSON(id)
}
