package cmd

import (
	"log"
	"provisioner/internal/handlers/admin"
	"provisioner/internal/handlers/auth"
	storeHandler "provisioner/internal/handlers/store"
	"provisioner/internal/queue"
	"provisioner/middleware"

	"github.com/MelloB1989/karma/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/websocket/v2"
)

func StartAPIServer() {
	app := fiber.New(fiber.Config{
		DisableStartupMessage: true,
	})

	app.Use(cors.New())

	rdb := utils.RedisConnect()
	q := queue.New(rdb)
	storeHandler.SetQueue(q)

	app.Get("/health", func(c *fiber.Ctx) error {
		return c.SendString("7OK")
	})

	v1 := app.Group("/v1")

	v1.Post("/login", auth.Login)
	v1.Post("/register", admin.CreateUser)

	adminRoutes := v1.Group("/admin", middleware.IsAdminVerified)
	adminRoutes.Get("/users", admin.GetUsers)
	adminRoutes.Post("/users", admin.CreateUser)
	adminRoutes.Get("/users/:id", admin.GetUser)
	adminRoutes.Get("/users/:id/quota", admin.GetUserQuota)
	adminRoutes.Put("/users/:id", admin.UpdateUser)
	adminRoutes.Delete("/users/:id", admin.DeleteUser)
	adminRoutes.Get("/stores", storeHandler.AdminListAllStores)
	adminRoutes.Get("/stores/:id", storeHandler.AdminGetStoreByID)
	adminRoutes.Get("/audit-logs", storeHandler.AdminGetAuditLogs)
	adminRoutes.Get("/queue/stats", storeHandler.AdminGetQueueStats)

	userRoutes := v1.Group("/stores", middleware.IsUserVerified, storeHandler.StoreRateLimiter())
	userRoutes.Post("/", storeHandler.CreateStore)
	userRoutes.Get("/", storeHandler.ListStores)
	userRoutes.Get("/quota", storeHandler.GetUserQuota)
	userRoutes.Get("/:id", storeHandler.GetStore)
	userRoutes.Get("/:id/status", storeHandler.GetStoreStatus)
	userRoutes.Get("/:id/logs", storeHandler.GetStoreLogs)
	userRoutes.Post("/:id/upgrade", storeHandler.UpgradeStore)
	userRoutes.Post("/:id/rollback", storeHandler.RollbackStore)
	userRoutes.Delete("/:id", storeHandler.DeleteStore)

	app.Use("/ws", middleware.IsUserVerified)
	app.Get("/ws/stores/:id", storeHandler.WebSocketUpgrade, websocket.New(storeHandler.WebSocketHandler))

	log.Println("api: server starting on :9000")
	if err := app.Listen(":9000"); err != nil {
		log.Fatal(err)
	}
}
