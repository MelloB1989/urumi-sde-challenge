package store

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"provisioner/internal/anal"
	"provisioner/internal/constants"
	storeHelper "provisioner/internal/helpers/store"
	k8shelper "provisioner/internal/k8s"
	"provisioner/internal/models"
	"provisioner/internal/queue"
	u "provisioner/internal/utils"
	"provisioner/internal/ws"
	"provisioner/middleware"
	"strings"
	"time"

	"github.com/MelloB1989/karma/config"
	"github.com/MelloB1989/karma/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/websocket/v2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var provisionQueue *queue.Queue

func SetQueue(q *queue.Queue) {
	provisionQueue = q
}

func getChartPath(version string) string {
	p := config.GetEnvRaw(constants.ChartPathEnv)
	if p == "" {
		p = constants.DefaultChartPath
	}
	return u.ResolveChartPath(p, version)
}

func failureReasonFromStore(s *models.Store) string {
	if s == nil || s.Status != models.StoreStatusFailed {
		return ""
	}
	msg := strings.ToLower(strings.TrimSpace(s.ErrorMessage))
	switch {
	case msg == "":
		return "unknown_failure"
	case strings.Contains(msg, "timed out") || strings.Contains(msg, "timeout"):
		return "provisioning_timeout"
	case strings.Contains(msg, "quota"):
		return "quota_exceeded"
	case strings.Contains(msg, "rate limit"):
		return "rate_limited"
	case strings.Contains(msg, "enqueue"):
		return "enqueue_failed"
	case strings.Contains(msg, "helm upgrade failed"):
		return "helm_upgrade_failed"
	case strings.Contains(msg, "helm install failed"):
		return "helm_install_failed"
	case strings.Contains(msg, "helm rollback failed"):
		return "helm_rollback_failed"
	case strings.Contains(msg, "helm uninstall failed"):
		return "helm_uninstall_failed"
	case strings.Contains(msg, "medusa store setup failed"):
		return "medusa_setup_failed"
	case strings.Contains(msg, "namespace"):
		return "namespace_error"
	default:
		return "unknown_failure"
	}
}

type CreateStoreRequest struct {
	Name    string           `json:"name" validate:"required"`
	Plan    models.StorePlan `json:"plan" validate:"required"`
	Version string           `json:"version"`
}

func CreateStore(c *fiber.Ctx) error {
	uid := middleware.GetUID(c)
	analytics := middleware.GetAnal(c)
	aud := middleware.GetAuditor(c)

	var body CreateStoreRequest
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":   "invalid request body",
			"details": err.Error(),
		})
	}

	if body.Name == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "store name is required",
		})
	}

	if body.Plan == "" {
		body.Plan = models.StorePlanBasic
	}
	if body.Plan != models.StorePlanBasic && body.Plan != models.StorePlanPro {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "invalid plan, must be 'basic' or 'pro'",
		})
	}

	if body.Version == "" {
		body.Version = "0.1.0"
	}

	if err := storeHelper.EnsureUniqueStoreName(body.Name); err != nil {
		if err == storeHelper.ErrStoreNameTaken {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{
				"error": "store name already exists, choose a different name",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "failed to validate store name",
		})
	}

	if err := storeHelper.CheckActiveQuota(uid); err != nil {
		if err == storeHelper.ErrQuotaReached {
			if analytics != nil {
				analytics.SetProperty(anal.STORE_NAME, body.Name)
				analytics.SendEvent(anal.STORE_QUOTA_EXCEEDED)
			}
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error":      "store quota reached",
				"max_stores": storeHelper.MaxStoresPerUser,
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "failed to check quota",
		})
	}

	slug := utils.Slugify(body.Name)
	namespace := constants.NamespacePrefix + slug + "-" + u.GenerateK8sID()
	helmRelease := "medusa-" + slug

	store := models.Store{
		UserId:      uid,
		Name:        body.Name,
		Namespace:   namespace,
		HelmRelease: helmRelease,
		Version:     body.Version,
		Plan:        body.Plan,
		Status:      models.StoreStatusPending,
	}

	if err := storeHelper.CreateStore(store); err != nil {
		if analytics != nil {
			analytics.SetProperty(anal.ERROR_MESSAGE, err.Error())
			analytics.SendRequestError(anal.SERVER_ERROR_500, err.Error())
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "failed to create store record",
		})
	}

	created, err := storeHelper.GetStoreByNamespace(namespace)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "store created but failed to retrieve",
		})
	}

	job := &models.ProvisionJob{
		ID:      u.GenerateK8sID(),
		StoreID: created.Id,
		UserID:  uid,
		Action:  models.ProvisionActionCreate,
		Version: body.Version,
		Plan:    body.Plan,
		Config: models.ProvisionConfig{
			StoreName:   body.Name,
			Namespace:   namespace,
			HelmRelease: helmRelease,
			ChartPath:   getChartPath(body.Version),
		},
		CreatedAt: time.Now(),
	}

	if err := provisionQueue.Enqueue(c.Context(), job); err != nil {
		storeHelper.UpdateStoreStatus(created.Id, models.StoreStatusFailed, "failed to enqueue provision job: "+err.Error())
		if analytics != nil {
			analytics.SetProperty(anal.ERROR_MESSAGE, err.Error())
			analytics.SendRequestError(anal.SERVER_ERROR_500, err.Error())
		}
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"error":   "failed to enqueue provision job",
			"details": err.Error(),
		})
	}

	if aud != nil {
		aud.Capture(models.CreateStore, map[string]any{
			"store_id":  created.Id,
			"name":      body.Name,
			"plan":      body.Plan,
			"namespace": namespace,
		})
	}

	if analytics != nil {
		analytics.SetProperty(anal.STORE_ID, created.Id)
		analytics.SetProperty(anal.STORE_NAME, body.Name)
		analytics.SetProperty(anal.STORE_PLAN, string(body.Plan))
		analytics.SetProperty(anal.STORE_NAMESPACE, namespace)
		analytics.SendEvent(anal.STORE_PROVISIONING_START)
	}

	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{
		"message": "store provisioning started",
		"store":   created,
		"job_id":  job.ID,
	})
}

func ListStores(c *fiber.Ctx) error {
	uid := middleware.GetUID(c)

	stores, err := storeHelper.GetActiveStoresByUser(uid)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "failed to list stores",
		})
	}

	failureReasons := map[string]string{}
	for _, s := range stores {
		if s.Status == models.StoreStatusFailed {
			failureReasons[s.Id] = failureReasonFromStore(&s)
		}
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"stores":          stores,
		"count":           len(stores),
		"failure_reasons": failureReasons,
	})
}

func GetStore(c *fiber.Ctx) error {
	uid := middleware.GetUID(c)
	id := c.Params("id")

	s, err := storeHelper.GetStoreForUser(id, uid)
	if err != nil {
		if err == storeHelper.ErrNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "store not found"})
		}
		if err == storeHelper.ErrNotOwner {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "access denied"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to get store"})
	}

	adminURL := ""
	storeURL := ""
	adminEmail := ""
	adminPassword := ""

	adminDomain := config.GetEnvRaw(constants.StoreIngressAdminDomainEnv)
	storeDomain := config.GetEnvRaw(constants.StoreIngressStoreDomainEnv)
	if adminDomain != "" && storeDomain != "" {
		scheme := "http"
		if config.GetEnvRaw(constants.StoreIngressTLSEnabledEnv) == "true" {
			scheme = "https"
		}
		slug := utils.Slugify(s.Name)
		adminURL = fmt.Sprintf("%s://%s.%s/app", scheme, slug, adminDomain)
		storeURL = fmt.Sprintf("%s://%s.%s", scheme, slug, storeDomain)
	}

	secretName := fmt.Sprintf("%s-medusa-store-secrets", s.HelmRelease)
	k8sClient, err := k8shelper.NewClient("", "")
	if err == nil {
		secret, err := k8sClient.Clientset().CoreV1().Secrets(s.Namespace).Get(c.Context(), secretName, metav1.GetOptions{})
		if err == nil {
			if v, ok := secret.Data["MEDUSA_ADMIN_EMAIL"]; ok {
				adminEmail = string(v)
			}
			if v, ok := secret.Data["MEDUSA_ADMIN_PASSWORD"]; ok {
				adminPassword = string(v)
			}
		}
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"store": s,
		"urls": fiber.Map{
			"admin":      adminURL,
			"storefront": storeURL,
		},
		"admin_credentials": fiber.Map{
			"email":    adminEmail,
			"password": adminPassword,
		},
		"failure_reason": failureReasonFromStore(s),
	})
}

type UpgradeStoreRequest struct {
	Version string         `json:"version"`
	Values  map[string]any `json:"values,omitempty"`
}

func UpgradeStore(c *fiber.Ctx) error {
	uid := middleware.GetUID(c)
	id := c.Params("id")
	analytics := middleware.GetAnal(c)
	aud := middleware.GetAuditor(c)

	s, err := storeHelper.GetStoreForUser(id, uid)
	if err != nil {
		if err == storeHelper.ErrNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "store not found"})
		}
		if err == storeHelper.ErrNotOwner {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "access denied"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to get store"})
	}

	if err := storeHelper.ValidateMutable(s); err != nil {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"error":  "store is not in a mutable state",
			"status": s.Status,
		})
	}

	var body UpgradeStoreRequest
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	version := body.Version
	if version == "" {
		version = s.Version
	}

	storeHelper.UpdateStoreStatus(s.Id, models.StoreStatusUpgrading, "")

	job := &models.ProvisionJob{
		ID:      utils.GenerateID(),
		StoreID: s.Id,
		UserID:  uid,
		Action:  models.ProvisionActionUpgrade,
		Version: version,
		Plan:    s.Plan,
		Config: models.ProvisionConfig{
			StoreName:       s.Name,
			Namespace:       s.Namespace,
			HelmRelease:     s.HelmRelease,
			ChartPath:       getChartPath(version),
			ValuesOverrides: body.Values,
		},
		CreatedAt: time.Now(),
	}

	if err := provisionQueue.Enqueue(c.Context(), job); err != nil {
		storeHelper.UpdateStoreStatus(s.Id, models.StoreStatusFailed, "failed to enqueue upgrade job: "+err.Error())
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"error":   "failed to enqueue upgrade job",
			"details": err.Error(),
		})
	}

	if aud != nil {
		aud.Capture(models.UpgradeStore, map[string]any{
			"store_id":    s.Id,
			"old_version": s.Version,
			"new_version": version,
		})
	}

	if analytics != nil {
		analytics.SetProperty(anal.STORE_ID, s.Id)
		analytics.SetProperty(anal.STORE_NAME, s.Name)
		analytics.SetProperty(anal.STORE_ACTION, "upgrade")
		analytics.SetProperty(anal.STORE_VERSION, version)
		analytics.SendEvent(anal.STORE_PROVISIONING_START)
	}

	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{
		"message": "store upgrade started",
		"store":   s,
		"job_id":  job.ID,
	})
}

func RollbackStore(c *fiber.Ctx) error {
	uid := middleware.GetUID(c)
	id := c.Params("id")
	analytics := middleware.GetAnal(c)
	aud := middleware.GetAuditor(c)

	s, err := storeHelper.GetStoreForUser(id, uid)
	if err != nil {
		if err == storeHelper.ErrNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "store not found"})
		}
		if err == storeHelper.ErrNotOwner {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "access denied"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to get store"})
	}

	if err := storeHelper.ValidateMutable(s); err != nil {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"error":  "store is not in a mutable state",
			"status": s.Status,
		})
	}

	type RollbackRequest struct {
		Revision int `json:"revision"`
	}
	var body RollbackRequest
	c.BodyParser(&body)

	storeHelper.UpdateStoreStatus(s.Id, models.StoreStatusRollingBack, "")

	job := &models.ProvisionJob{
		ID:      utils.GenerateID(),
		StoreID: s.Id,
		UserID:  uid,
		Action:  models.ProvisionActionRollback,
		Version: fmt.Sprintf("rev:%d", body.Revision),
		Plan:    s.Plan,
		Config: models.ProvisionConfig{
			StoreName:   s.Name,
			Namespace:   s.Namespace,
			HelmRelease: s.HelmRelease,
			ChartPath:   getChartPath(s.Version),
			ValuesOverrides: map[string]any{
				"rollback_revision": body.Revision,
			},
		},
		CreatedAt: time.Now(),
	}

	if err := provisionQueue.Enqueue(c.Context(), job); err != nil {
		storeHelper.UpdateStoreStatus(s.Id, models.StoreStatusFailed, "failed to enqueue rollback job: "+err.Error())
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"error":   "failed to enqueue rollback job",
			"details": err.Error(),
		})
	}

	if aud != nil {
		aud.Capture(models.RollbackStore, map[string]any{
			"store_id": s.Id,
			"revision": body.Revision,
		})
	}

	if analytics != nil {
		analytics.SetProperty(anal.STORE_ID, s.Id)
		analytics.SetProperty(anal.STORE_NAME, s.Name)
		analytics.SetProperty(anal.STORE_ACTION, "rollback")
		analytics.SendEvent(anal.STORE_PROVISIONING_START)
	}

	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{
		"message": "store rollback started",
		"store":   s,
		"job_id":  job.ID,
	})
}

func DeleteStore(c *fiber.Ctx) error {
	uid := middleware.GetUID(c)
	id := c.Params("id")
	analytics := middleware.GetAnal(c)
	aud := middleware.GetAuditor(c)

	s, err := storeHelper.GetStoreForUser(id, uid)
	if err != nil {
		if err == storeHelper.ErrNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "store not found"})
		}
		if err == storeHelper.ErrNotOwner {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "access denied"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to get store"})
	}

	if s.Status == models.StoreStatusDeleted {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "store already deleted"})
	}

	if s.Status == models.StoreStatusDeleting {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "store is already being deleted"})
	}

	storeHelper.UpdateStoreStatus(s.Id, models.StoreStatusDeleting, "")

	job := &models.ProvisionJob{
		ID:      utils.GenerateID(),
		StoreID: s.Id,
		UserID:  uid,
		Action:  models.ProvisionActionDelete,
		Plan:    s.Plan,
		Config: models.ProvisionConfig{
			StoreName:   s.Name,
			Namespace:   s.Namespace,
			HelmRelease: s.HelmRelease,
		},
		CreatedAt: time.Now(),
	}

	if err := provisionQueue.Enqueue(c.Context(), job); err != nil {
		storeHelper.UpdateStoreStatus(s.Id, models.StoreStatusFailed, "failed to enqueue delete job: "+err.Error())
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"error":   "failed to enqueue delete job",
			"details": err.Error(),
		})
	}

	if aud != nil {
		aud.Capture(models.DeleteStore, map[string]any{
			"store_id":  s.Id,
			"name":      s.Name,
			"namespace": s.Namespace,
		})
	}

	if analytics != nil {
		analytics.SetProperty(anal.STORE_ID, s.Id)
		analytics.SetProperty(anal.STORE_NAME, s.Name)
		analytics.SetProperty(anal.STORE_ACTION, "delete")
		analytics.SendEvent(anal.STORE_PROVISIONING_START)
	}

	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{
		"message": "store deletion started",
		"store":   s,
		"job_id":  job.ID,
	})
}

func GetStoreLogs(c *fiber.Ctx) error {
	uid := middleware.GetUID(c)
	id := c.Params("id")

	s, err := storeHelper.GetStoreForUser(id, uid)
	if err != nil {
		if err == storeHelper.ErrNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "store not found"})
		}
		if err == storeHelper.ErrNotOwner {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "access denied"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to get store"})
	}

	logs, err := provisionQueue.GetLogs(c.Context(), s.Id)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to get logs"})
	}
	if logs == nil {
		logs = []string{}
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"store_id": s.Id,
		"logs":     logs,
		"status":   s.Status,
	})
}

func WebSocketUpgrade(c *fiber.Ctx) error {
	if websocket.IsWebSocketUpgrade(c) {
		uid := middleware.GetUID(c)
		storeID := c.Params("id")

		_, err := storeHelper.GetStoreForUser(storeID, uid)
		if err != nil {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "access denied"})
		}

		c.Locals("ws_store_id", storeID)
		c.Locals("ws_user_id", uid)
		return c.Next()
	}
	return fiber.ErrUpgradeRequired
}

func WebSocketHandler(conn *websocket.Conn) {
	storeID, _ := conn.Locals("ws_store_id").(string)
	userID, _ := conn.Locals("ws_user_id").(string)

	if storeID == "" || userID == "" {
		log.Printf("ws: missing store_id or user_id, closing connection")
		conn.Close()
		return
	}

	if provisionQueue != nil {
		logs, err := provisionQueue.GetLogs(context.Background(), storeID)
		if err == nil {
			for _, entry := range logs {
				msg := ws.Message{
					Type:      ws.MsgLog,
					StoreID:   storeID,
					Payload:   entry,
					Timestamp: time.Now(),
				}
				if data, err := json.Marshal(msg); err == nil {
					_ = conn.WriteMessage(websocket.TextMessage, data)
				}
			}
		}
	}

	hub := ws.GetHub()
	hub.HandleConnection(conn, storeID, userID)

	if provisionQueue == nil {
		return
	}

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	start := int64(0)
	if logs, err := provisionQueue.GetLogs(context.Background(), storeID); err == nil {
		start = int64(len(logs))
	}

	for range ticker.C {
		logs, err := provisionQueue.GetLogsSince(context.Background(), storeID, start)
		if err != nil {
			continue
		}
		if len(logs) == 0 {
			continue
		}
		for _, entry := range logs {
			msg := ws.Message{
				Type:      ws.MsgLog,
				StoreID:   storeID,
				Payload:   entry,
				Timestamp: time.Now(),
			}
			if data, err := json.Marshal(msg); err == nil {
				_ = conn.WriteMessage(websocket.TextMessage, data)
			}
			start++
		}
	}
}

func GetStoreStatus(c *fiber.Ctx) error {
	uid := middleware.GetUID(c)
	id := c.Params("id")

	s, err := storeHelper.GetStoreForUser(id, uid)
	if err != nil {
		if err == storeHelper.ErrNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "store not found"})
		}
		if err == storeHelper.ErrNotOwner {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "access denied"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to get store"})
	}

	locked, _ := provisionQueue.IsLocked(c.Context(), s.Id)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"store_id":       s.Id,
		"status":         s.Status,
		"error_message":  s.ErrorMessage,
		"failure_reason": failureReasonFromStore(s),
		"locked":         locked,
		"updated_at":     s.UpdatedAt,
	})
}

func StoreRateLimiter() fiber.Handler {
	return func(c *fiber.Ctx) error {
		uid := middleware.GetUID(c)
		if uid == "" {
			return c.Next()
		}

		key := constants.RateLimitKeyPrefix + uid
		ctx := c.Context()
		rdb := provisionQueue.Client()

		count, err := rdb.Incr(ctx, key).Result()
		if err != nil {
			log.Printf("rate limiter: redis error: %v", err)
			return c.Next()
		}

		if count == 1 {
			rdb.Expire(ctx, key, constants.RateLimitWindow)
		}

		if count > int64(constants.RateLimitMaxBurst) {
			analytics := middleware.GetAnal(c)
			if analytics != nil {
				analytics.SendEvent(anal.STORE_RATE_LIMITED)
			}

			ttl, _ := rdb.TTL(ctx, key).Result()
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error":       "rate limit exceeded",
				"retry_after": ttl.Seconds(),
			})
		}

		return c.Next()
	}
}

func GetUserQuota(c *fiber.Ctx) error {
	uid := middleware.GetUID(c)

	active, err := storeHelper.CountActiveStoresByUser(uid)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to count stores"})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"used":         active,
		"max":          storeHelper.MaxStoresPerUser,
		"remaining":    storeHelper.MaxStoresPerUser - active,
		"cpu_total":    models.StorePlanBasic.TotalMaxCPU(storeHelper.MaxStoresPerUser),
		"memory_total": models.StorePlanBasic.TotalMaxMemory(storeHelper.MaxStoresPerUser),
	})
}

func AdminListAllStores(c *fiber.Ctx) error {
	statusFilter := c.Query("status")

	var stores []models.Store
	var err error

	if statusFilter != "" {
		stores, err = storeHelper.GetStoresWithStatus(models.StoreStatus(statusFilter))
	} else {
		stores, err = storeHelper.GetStores()
	}

	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to list stores"})
	}

	failureReasons := map[string]string{}
	for _, s := range stores {
		if s.Status == models.StoreStatusFailed {
			failureReasons[s.Id] = failureReasonFromStore(&s)
		}
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"stores":          stores,
		"count":           len(stores),
		"failure_reasons": failureReasons,
	})
}

func AdminGetAuditLogs(c *fiber.Ctx) error {
	aud := middleware.GetAuditor(c)
	if aud == nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "auditor not available"})
	}

	sinceStr := c.Query("since", "24h")
	since, err := time.ParseDuration(sinceStr)
	if err != nil {
		since = 24 * time.Hour
	}

	logs, err := aud.RequestAuditExport(time.Now().Add(-since))
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to export audit logs"})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"logs":  logs,
		"count": len(logs),
		"since": sinceStr,
	})
}

func AdminGetStoreByID(c *fiber.Ctx) error {
	id := c.Params("id")

	s, err := storeHelper.GetStore(id)
	if err != nil {
		if err == storeHelper.ErrNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "store not found"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to get store"})
	}

	locked, _ := provisionQueue.IsLocked(c.Context(), s.Id)

	logs, _ := provisionQueue.GetLogs(c.Context(), s.Id)
	if logs == nil {
		logs = []string{}
	}

	adminURL := ""
	storeURL := ""
	adminEmail := ""
	adminPassword := ""

	adminDomain := config.GetEnvRaw(constants.StoreIngressAdminDomainEnv)
	storeDomain := config.GetEnvRaw(constants.StoreIngressStoreDomainEnv)
	if adminDomain != "" && storeDomain != "" {
		scheme := "http"
		if config.GetEnvRaw(constants.StoreIngressTLSEnabledEnv) == "true" {
			scheme = "https"
		}
		slug := utils.Slugify(s.Name)
		adminURL = fmt.Sprintf("%s://%s.%s", scheme, slug, adminDomain)
		storeURL = fmt.Sprintf("%s://%s.%s", scheme, slug, storeDomain)
	}

	secretName := fmt.Sprintf("%s-medusa-store-secrets", s.HelmRelease)
	k8sClient, err := k8shelper.NewClient("", "")
	if err == nil {
		secret, err := k8sClient.Clientset().CoreV1().Secrets(s.Namespace).Get(c.Context(), secretName, metav1.GetOptions{})
		if err == nil {
			if v, ok := secret.Data["MEDUSA_ADMIN_EMAIL"]; ok {
				adminEmail = string(v)
			}
			if v, ok := secret.Data["MEDUSA_ADMIN_PASSWORD"]; ok {
				adminPassword = string(v)
			}
		}
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"store":  s,
		"locked": locked,
		"logs":   logs,
		"urls": fiber.Map{
			"admin":      adminURL,
			"storefront": storeURL,
		},
		"admin_credentials": fiber.Map{
			"email":    adminEmail,
			"password": adminPassword,
		},
		"failure_reason": failureReasonFromStore(s),
	})
}

func AdminGetQueueStats(c *fiber.Ctx) error {
	ctx := c.Context()

	queueLen, _ := provisionQueue.QueueLength(ctx)
	processingLen, _ := provisionQueue.ProcessingLength(ctx)

	provisioning, _ := storeHelper.GetStoresWithStatus(models.StoreStatusProvisioning)
	failed, _ := storeHelper.GetStoresWithStatus(models.StoreStatusFailed)
	active, _ := storeHelper.GetStoresWithStatus(models.StoreStatusActive)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"queue_length":        queueLen,
		"processing_count":    processingLen,
		"stores_active":       len(active),
		"stores_provisioning": len(provisioning),
		"stores_failed":       len(failed),
	})
}
