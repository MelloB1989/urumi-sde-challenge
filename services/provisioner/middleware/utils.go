package middleware

import (
	"provisioner/internal/anal"
	"provisioner/internal/helpers/auditor"

	"github.com/gofiber/fiber/v2"
)

func GetUID(c *fiber.Ctx) string {
	if uid, ok := c.Locals("uid").(string); ok {
		return uid
	}
	return ""
}

func GetUserName(c *fiber.Ctx) string {
	if name, ok := c.Locals("name").(string); ok {
		return name
	}
	return ""
}

func GetUserEmail(c *fiber.Ctx) string {
	if email, ok := c.Locals("email").(string); ok {
		return email
	}
	return ""
}

func GetUserRole(c *fiber.Ctx) string {
	if role, ok := c.Locals("role").(string); ok {
		return role
	}
	return ""
}

func GetAuditor(c *fiber.Ctx) *auditor.Auditor {
	if auditor, ok := c.Locals("auditor").(*auditor.Auditor); ok {
		return auditor
	}
	return nil
}

func GetAnal(c *fiber.Ctx) *anal.AnalyticsEngine {
	if analytics, ok := c.Locals("analytics").(*anal.AnalyticsEngine); ok {
		return analytics
	}
	return nil
}
