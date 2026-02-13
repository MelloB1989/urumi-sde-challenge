package middleware

import (
	"provisioner/internal/anal"
	"provisioner/internal/helpers/auditor"
	"provisioner/internal/models"
	"strings"

	"github.com/MelloB1989/karma/config"
	"github.com/MelloB1989/karma/errors"
	"github.com/dgrijalva/jwt-go"
	"github.com/gofiber/fiber/v2"
)

// JWTMiddleware is the middleware function to verify JWT tokens
func IsUserVerified(c *fiber.Ctx) error {
	authHeader := c.Get("Authorization")
	tokenStr := ""
	if authHeader != "" {
		tokenStr = strings.TrimSpace(strings.Replace(authHeader, "Bearer", "", 1))
	}
	if tokenStr == "" {
		tokenStr = strings.TrimSpace(c.Query("token"))
	}
	if tokenStr == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"message": "Unauthorized1",
			"error":   errors.NewKarmaError().GetError(4002),
		})
	}

	// Parse the JWT token
	token, err := jwt.ParseWithClaims(
		tokenStr,
		&models.Claims{},
		func(token *jwt.Token) (any, error) {
			// Make sure the token's algorithm is what you expect:
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fiber.NewError(fiber.StatusUnauthorized, "Unexpected signing method")
			}
			return []byte(config.DefaultConfig().JWTSecret), nil
		},
	)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"message": "Unauthorized3",
			"error":   errors.NewKarmaError().GetError(4002),
		})
	}

	if claims, ok := token.Claims.(*models.Claims); ok && token.Valid {
		c.Locals("uid", claims.UserID)
		c.Locals("email", claims.Email)
		c.Locals("name", claims.Name)
		c.Locals("role", claims.Role)

		analyticsClient := anal.CreateAnalytics(claims.UserID)
		analyticsClient.SetProperty(anal.USER_ID, claims.UserID)
		analyticsClient.SetProperty(anal.USER_EMAIL, claims.Email)
		analyticsClient.SetProperty(anal.USER_NAME, claims.Name)
		analyticsClient.SetProperty(anal.USER_ROLE, models.UserRole)
		analyticsClient.SetProperty(anal.USER_IP, c.IP())

		auditor := auditor.New(claims.UserID, models.UserEntity)

		c.Locals("analytics", analyticsClient)
		c.Locals("auditor", auditor)

		// Continue with the next handler
		return c.Next()
	}

	return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
		"message": "Unauthorized4",
		"error":   errors.NewKarmaError().GetError(4002),
	})
}
