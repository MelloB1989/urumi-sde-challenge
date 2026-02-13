package cmd

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"os/signal"
	"provisioner/internal/anal"
	"provisioner/internal/constants"
	"provisioner/internal/helpers/auditor"
	medusaHelper "provisioner/internal/helpers/medusa"
	storeHelper "provisioner/internal/helpers/store"
	k8shelper "provisioner/internal/k8s"
	"provisioner/internal/models"
	"provisioner/internal/queue"
	u "provisioner/internal/utils"
	"provisioner/internal/ws"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/MelloB1989/karma/config"
	"github.com/MelloB1989/karma/utils"
)

type provisioner struct {
	queue      *queue.Queue
	k8sClient  *k8shelper.Client
	hub        *ws.Hub
	sysAuditor *auditor.Auditor
	analytics  *anal.AnalyticsEngine
	chartPath  string
	ctx        context.Context
	cancel     context.CancelFunc
}

func StartProvisionerWorker() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rdb := utils.RedisConnect()
	q := queue.New(rdb)

	k8sClient, err := k8shelper.NewClient("", "")
	if err != nil {
		log.Fatalf("provisioner: failed to create k8s client: %v", err)
	}

	chartPath := config.GetEnvRaw(constants.ChartPathEnv)
	if chartPath == "" {
		chartPath = constants.DefaultChartPath
	}

	hub := ws.GetHub()
	sysAuditor := auditor.New("system", models.SysProvisionerEntity)
	analytics := anal.CreateAnalytics("provisioner-worker")

	p := &provisioner{
		queue:      q,
		k8sClient:  k8sClient,
		hub:        hub,
		sysAuditor: sysAuditor,
		analytics:  analytics,
		chartPath:  chartPath,
		ctx:        ctx,
		cancel:     cancel,
	}

	p.recoverStaleJobs()
	p.reconcileInFlightStores()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	log.Println("provisioner: worker started, waiting for jobs...")

	staleCheckTicker := time.NewTicker(constants.StaleJobCheckInterval)
	defer staleCheckTicker.Stop()

	for {
		select {
		case <-sigCh:
			log.Println("provisioner: received shutdown signal")
			cancel()
			return
		case <-ctx.Done():
			log.Println("provisioner: context cancelled, shutting down")
			return
		case <-staleCheckTicker.C:
			p.recoverStaleJobs()
		default:
			p.processNext()
		}
	}
}

func (p *provisioner) recoverStaleJobs() {
	recovered, err := p.queue.RecoverStaleJobs(p.ctx)
	if err != nil {
		log.Printf("provisioner: failed to recover stale jobs: %v", err)
		return
	}
	if recovered > 0 {
		log.Printf("provisioner: recovered %d stale jobs", recovered)
		p.sysAuditor.Capture(models.UpdateStore, map[string]any{
			"action":    "recover_stale_jobs",
			"recovered": recovered,
		})
	}
}

func (p *provisioner) reconcileInFlightStores() {
	for _, status := range []models.StoreStatus{
		models.StoreStatusProvisioning,
		models.StoreStatusUpgrading,
		models.StoreStatusRollingBack,
		models.StoreStatusDeleting,
	} {
		stores, err := storeHelper.GetStoresWithStatus(status)
		if err != nil {
			log.Printf("provisioner: failed to get stores with status %s: %v", status, err)
			continue
		}
		for _, s := range stores {
			locked, _ := p.queue.IsLocked(p.ctx, s.Id)
			if locked {
				continue
			}

			log.Printf("provisioner: found orphaned store %s in status %s, marking as failed", s.Id, status)
			storeHelper.UpdateStoreStatus(s.Id, models.StoreStatusFailed,
				fmt.Sprintf("found in %s state after worker restart without active lock", status))

			p.hub.BroadcastError(s.Id, fmt.Sprintf("store was in %s state on recovery — marked as failed, please retry", status))

			p.sysAuditor.Capture(models.UpdateStore, map[string]any{
				"store_id":       s.Id,
				"action":         "reconcile_orphaned",
				"previous_state": string(status),
			})
		}
	}
}

func (p *provisioner) processNext() {
	job, err := p.queue.Dequeue(p.ctx)
	if err != nil {
		if p.ctx.Err() == nil {
			log.Printf("provisioner: dequeue error: %v", err)
		}
		return
	}
	if job == nil {
		return
	}

	log.Printf("provisioner: processing job %s (store=%s action=%s attempt=%d)",
		job.ID, job.StoreID, job.Action, job.Attempts+1)

	startTime := time.Now()
	var processErr error

	switch job.Action {
	case models.ProvisionActionCreate:
		processErr = p.handleCreate(job)
	case models.ProvisionActionUpgrade:
		processErr = p.handleUpgrade(job)
	case models.ProvisionActionRollback:
		processErr = p.handleRollback(job)
	case models.ProvisionActionDelete:
		processErr = p.handleDelete(job)
	default:
		processErr = fmt.Errorf("unknown action: %s", job.Action)
	}

	duration := time.Since(startTime)

	if processErr != nil {
		log.Printf("provisioner: job %s failed after %s: %v", job.ID, duration, processErr)
		p.handleJobFailure(job, processErr, duration)
	} else {
		log.Printf("provisioner: job %s completed successfully in %s", job.ID, duration)
		p.handleJobSuccess(job, duration)
	}
}

func (p *provisioner) handleCreate(job *models.ProvisionJob) error {
	storeID := job.StoreID
	ns := job.Config.Namespace
	helmRelease := job.Config.HelmRelease
	chartPath := job.Config.ChartPath
	if chartPath == "" {
		chartPath = u.ResolveChartPath(p.chartPath, job.Version)
	}

	p.log(storeID, "starting store provisioning")
	storeHelper.UpdateStoreStatus(storeID, models.StoreStatusProvisioning, "")
	p.hub.BroadcastStatus(storeID, string(models.StoreStatusProvisioning))

	p.log(storeID, fmt.Sprintf("creating namespace %s", ns))
	if err := p.k8sClient.EnsureNamespace(p.ctx, ns, map[string]string{
		"store-id":   storeID,
		"user-id":    job.UserID,
		"managed-by": "urumi-provisioner",
	}); err != nil {
		return fmt.Errorf("failed to create namespace: %w", err)
	}
	p.hub.BroadcastProgress(storeID, "namespace created")

	p.log(storeID, "applying resource quota")
	if err := p.k8sClient.CreateResourceQuota(p.ctx, k8shelper.ResourceQuotaConfig{
		Name:       "store-quota",
		Namespace:  ns,
		MaxCPU:     job.Plan.MaxCPU(),
		MaxMemory:  job.Plan.MaxMemory(),
		MaxPods:    "20",
		MaxPVCs:    "5",
		MaxStorage: job.Plan.MaxPVCSize(),
	}); err != nil {
		return fmt.Errorf("failed to create resource quota: %w", err)
	}
	p.hub.BroadcastProgress(storeID, "resource quota applied")

	p.log(storeID, "applying limit range")
	if err := p.k8sClient.CreateLimitRange(p.ctx, k8shelper.LimitRangeConfig{
		Name:              "store-limits",
		Namespace:         ns,
		DefaultCPURequest: job.Plan.DefaultCPURequest(),
		DefaultCPULimit:   job.Plan.DefaultCPULimit(),
		DefaultMemRequest: job.Plan.DefaultMemoryRequest(),
		DefaultMemLimit:   job.Plan.DefaultMemoryLimit(),
		MaxCPU:            job.Plan.MaxCPU(),
		MaxMemory:         job.Plan.MaxMemory(),
		MaxStoragePerPVC:  job.Plan.MaxPVCSize(),
	}); err != nil {
		return fmt.Errorf("failed to create limit range: %w", err)
	}
	p.hub.BroadcastProgress(storeID, "limit range applied")

	p.queue.ExtendLock(p.ctx, storeID)

	helmClient := k8shelper.NewHelmClient(p.k8sClient, ns)
	helmClient.SetLogger(func(format string, args ...interface{}) {
		msg := fmt.Sprintf(format, args...)
		p.log(storeID, "[helm] "+msg)
	})

	exists, err := helmClient.ReleaseExists(p.ctx, helmRelease, ns)
	if err != nil {
		return fmt.Errorf("failed to check existing release: %w", err)
	}
	if exists {
		p.log(storeID, fmt.Sprintf("release %s already exists, performing upgrade for idempotency", helmRelease))
		return p.doUpgrade(job, helmClient)
	}

	// ── Build values ONCE so credentials are consistent across all stages ──
	baseValues := p.buildHelmValues(job)

	// ── Stage 1: Install with DB + Redis only ─────────────────────────
	p.log(storeID, fmt.Sprintf("installing helm chart from %s as %s", chartPath, helmRelease))
	p.hub.BroadcastProgress(storeID, "installing helm release")

	stage1 := copyValues(baseValues)
	// Disable backend and storefront for stage 1 (DB + Redis only).
	// Use mergeInto so we don't clobber image settings from values.yaml defaults.
	if _, ok := stage1["backend"]; !ok {
		stage1["backend"] = map[string]any{}
	}
	mergeInto(stage1["backend"].(map[string]any), map[string]any{"enabled": false})
	if _, ok := stage1["storefront"]; !ok {
		stage1["storefront"] = map[string]any{}
	}
	mergeInto(stage1["storefront"].(map[string]any), map[string]any{"enabled": false})

	_, err = helmClient.Install(p.ctx, k8shelper.HelmInstallOpts{
		ReleaseName: helmRelease,
		ChartPath:   chartPath,
		Namespace:   ns,
		Values:      stage1,
		Wait:        true,
		Timeout:     constants.ProvisionTimeout,
		CreateNS:    false,
	})
	if err != nil {
		return fmt.Errorf("helm install failed: %w", err)
	}

	p.log(storeID, "helm release installed successfully (db + redis only)")
	p.hub.BroadcastProgress(storeID, "helm release installed (db + redis only)")

	// ── Stage 2: Enable backend (runs db:setup + create-admin via init containers) ──
	p.log(storeID, "enabling backend deployment")
	p.hub.BroadcastProgress(storeID, "enabling backend")

	stage2 := copyValues(baseValues)
	if _, ok := stage2["backend"]; !ok {
		stage2["backend"] = map[string]any{}
	}
	mergeInto(stage2["backend"].(map[string]any), map[string]any{"enabled": true})
	if _, ok := stage2["storefront"]; !ok {
		stage2["storefront"] = map[string]any{}
	}
	mergeInto(stage2["storefront"].(map[string]any), map[string]any{"enabled": false})

	_, err = helmClient.Upgrade(p.ctx, k8shelper.HelmUpgradeOpts{
		ReleaseName: helmRelease,
		ChartPath:   chartPath,
		Namespace:   ns,
		Values:      stage2,
		Wait:        true,
		Timeout:     constants.ProvisionTimeout,
		ReuseValues: false,
	})
	if err != nil {
		return fmt.Errorf("helm upgrade (enable backend) failed: %w", err)
	}

	p.log(storeID, "backend enabled")
	p.hub.BroadcastProgress(storeID, "backend enabled")

	// ── Post-install: Medusa store setup ──────────────────────────────
	// The Helm chart's init containers handle db:setup and admin user
	// creation. Once the backend deployment is ready, we authenticate,
	// retrieve the publishable API key, and patch the K8s secret/configmap
	// so the storefront can use it.
	p.queue.ExtendLock(p.ctx, storeID)

	p.log(storeID, "starting post-install medusa setup (health check, API key retrieval)...")
	p.hub.BroadcastProgress(storeID, "configuring medusa store")

	// Read admin credentials from the same base values sent to Helm so
	// they always match what the create-admin init container used.
	adminEmail := "admin@medusa-test.com"
	adminPassword := ""
	if mv, ok := baseValues["medusa"]; ok {
		if mm, ok := mv.(map[string]any); ok {
			if e, ok := mm["adminEmail"].(string); ok && e != "" {
				adminEmail = e
			}
			if pw, ok := mm["adminPassword"].(string); ok && pw != "" {
				adminPassword = pw
			}
		}
	}
	if adminPassword == "" {
		return fmt.Errorf("admin password not found in helm values — this is a bug")
	}

	backendSvcName := fmt.Sprintf("%s-medusa-store-backend", helmRelease)
	backendURL := fmt.Sprintf("http://%s.%s.svc.cluster.local:%d", backendSvcName, ns, 9000)
	secretName := fmt.Sprintf("%s-medusa-store-secrets", helmRelease)
	configMapName := fmt.Sprintf("%s-medusa-store-config", helmRelease)

	setup := medusaHelper.NewStoreSetup(p.k8sClient.Clientset(), func(format string, args ...interface{}) {
		msg := fmt.Sprintf(format, args...)
		p.log(storeID, "[medusa-setup] "+msg)
	})

	result, err := setup.Run(p.ctx, medusaHelper.SetupConfig{
		BackendURL:         backendURL,
		AdminEmail:         adminEmail,
		AdminPassword:      adminPassword,
		Namespace:          ns,
		SecretName:         secretName,
		ConfigMapName:      configMapName,
		HealthTimeout:      5 * time.Minute,
		HealthPollInterval: 5 * time.Second,
	})
	if err != nil {
		return fmt.Errorf("medusa store setup failed: %w", err)
	}

	p.log(storeID, fmt.Sprintf("medusa store setup complete, publishable key: %s...%s",
		result.PublishableKey[:10], result.PublishableKey[len(result.PublishableKey)-6:]))
	p.hub.BroadcastProgress(storeID, "medusa store configured — publishable key stored")

	// ── Stage 3: Enable storefront ────────────────────────────────────
	p.log(storeID, "enabling storefront deployment")
	p.hub.BroadcastProgress(storeID, "enabling storefront")

	stage3 := copyValues(baseValues)
	if _, ok := stage3["backend"]; !ok {
		stage3["backend"] = map[string]any{}
	}
	mergeInto(stage3["backend"].(map[string]any), map[string]any{"enabled": true})
	if _, ok := stage3["storefront"]; !ok {
		stage3["storefront"] = map[string]any{}
	}
	mergeInto(stage3["storefront"].(map[string]any), map[string]any{"enabled": true})
	stage3["storefront"].(map[string]any)["publishableKey"] = result.PublishableKey

	_, err = helmClient.Upgrade(p.ctx, k8shelper.HelmUpgradeOpts{
		ReleaseName: helmRelease,
		ChartPath:   chartPath,
		Namespace:   ns,
		Values:      stage3,
		Wait:        true,
		Timeout:     constants.ProvisionTimeout,
		ReuseValues: false,
	})
	if err != nil {
		return fmt.Errorf("helm upgrade (enable storefront) failed: %w", err)
	}

	p.log(storeID, "storefront enabled")
	p.hub.BroadcastProgress(storeID, "storefront enabled")

	return nil
}

func (p *provisioner) handleUpgrade(job *models.ProvisionJob) error {
	storeID := job.StoreID
	ns := job.Config.Namespace

	p.log(storeID, "starting store upgrade")
	storeHelper.UpdateStoreStatus(storeID, models.StoreStatusUpgrading, "")
	p.hub.BroadcastStatus(storeID, string(models.StoreStatusUpgrading))

	p.log(storeID, "updating resource quota for plan")
	if err := p.k8sClient.CreateResourceQuota(p.ctx, k8shelper.ResourceQuotaConfig{
		Name:       "store-quota",
		Namespace:  ns,
		MaxCPU:     job.Plan.MaxCPU(),
		MaxMemory:  job.Plan.MaxMemory(),
		MaxPods:    "20",
		MaxPVCs:    "5",
		MaxStorage: job.Plan.MaxPVCSize(),
	}); err != nil {
		p.log(storeID, fmt.Sprintf("warning: failed to update resource quota: %v", err))
	}

	if err := p.k8sClient.CreateLimitRange(p.ctx, k8shelper.LimitRangeConfig{
		Name:              "store-limits",
		Namespace:         ns,
		DefaultCPURequest: job.Plan.DefaultCPURequest(),
		DefaultCPULimit:   job.Plan.DefaultCPULimit(),
		DefaultMemRequest: job.Plan.DefaultMemoryRequest(),
		DefaultMemLimit:   job.Plan.DefaultMemoryLimit(),
		MaxCPU:            job.Plan.MaxCPU(),
		MaxMemory:         job.Plan.MaxMemory(),
		MaxStoragePerPVC:  job.Plan.MaxPVCSize(),
	}); err != nil {
		p.log(storeID, fmt.Sprintf("warning: failed to update limit range: %v", err))
	}

	p.queue.ExtendLock(p.ctx, storeID)

	helmClient := k8shelper.NewHelmClient(p.k8sClient, ns)
	helmClient.SetLogger(func(format string, args ...interface{}) {
		msg := fmt.Sprintf(format, args...)
		p.log(storeID, "[helm] "+msg)
	})

	return p.doUpgrade(job, helmClient)
}

func (p *provisioner) doUpgrade(job *models.ProvisionJob, helmClient *k8shelper.HelmClient) error {
	storeID := job.StoreID
	ns := job.Config.Namespace
	helmRelease := job.Config.HelmRelease
	chartPath := job.Config.ChartPath
	if chartPath == "" {
		chartPath = u.ResolveChartPath(p.chartPath, job.Version)
	}

	p.log(storeID, fmt.Sprintf("upgrading helm release %s", helmRelease))
	p.hub.BroadcastProgress(storeID, "upgrading helm release")

	values := p.buildHelmValues(job)
	if job.Config.ValuesOverrides != nil {
		for k, v := range job.Config.ValuesOverrides {
			values[k] = v
		}
	}

	_, err := helmClient.Upgrade(p.ctx, k8shelper.HelmUpgradeOpts{
		ReleaseName: helmRelease,
		ChartPath:   chartPath,
		Namespace:   ns,
		Values:      values,
		Wait:        true,
		Timeout:     constants.UpgradeTimeout,
		ReuseValues: false,
	})
	if err != nil {
		return fmt.Errorf("helm upgrade failed: %w", err)
	}

	p.log(storeID, "helm upgrade completed successfully")
	p.hub.BroadcastProgress(storeID, "helm release upgraded")

	if job.Version != "" {
		storeHelper.UpdateStoreVersion(storeID, job.Version)
	}

	return nil
}

func (p *provisioner) handleRollback(job *models.ProvisionJob) error {
	storeID := job.StoreID
	ns := job.Config.Namespace
	helmRelease := job.Config.HelmRelease

	p.log(storeID, "starting store rollback")
	storeHelper.UpdateStoreStatus(storeID, models.StoreStatusRollingBack, "")
	p.hub.BroadcastStatus(storeID, string(models.StoreStatusRollingBack))

	revision := 0
	if job.Config.ValuesOverrides != nil {
		if rev, ok := job.Config.ValuesOverrides["rollback_revision"]; ok {
			switch v := rev.(type) {
			case float64:
				revision = int(v)
			case int:
				revision = v
			case string:
				revision, _ = strconv.Atoi(v)
			}
		}
	}

	helmClient := k8shelper.NewHelmClient(p.k8sClient, ns)
	helmClient.SetLogger(func(format string, args ...interface{}) {
		msg := fmt.Sprintf(format, args...)
		p.log(storeID, "[helm] "+msg)
	})

	p.log(storeID, fmt.Sprintf("rolling back helm release %s to revision %d", helmRelease, revision))
	p.hub.BroadcastProgress(storeID, "rolling back helm release")

	if err := helmClient.Rollback(p.ctx, k8shelper.HelmRollbackOpts{
		ReleaseName: helmRelease,
		Namespace:   ns,
		Revision:    revision,
		Wait:        true,
		Timeout:     constants.RollbackTimeout,
	}); err != nil {
		return fmt.Errorf("helm rollback failed: %w", err)
	}

	p.log(storeID, "helm rollback completed successfully")
	p.hub.BroadcastProgress(storeID, "helm release rolled back")

	info, err := helmClient.Status(p.ctx, helmRelease, ns)
	if err == nil && info != nil {
		storeHelper.UpdateStoreVersion(storeID, fmt.Sprintf("rev:%d", info.Version))
	}

	return nil
}

func (p *provisioner) handleDelete(job *models.ProvisionJob) error {
	storeID := job.StoreID
	ns := job.Config.Namespace
	helmRelease := job.Config.HelmRelease

	p.log(storeID, "starting store deletion")
	storeHelper.UpdateStoreStatus(storeID, models.StoreStatusDeleting, "")
	p.hub.BroadcastStatus(storeID, string(models.StoreStatusDeleting))

	helmClient := k8shelper.NewHelmClient(p.k8sClient, ns)
	helmClient.SetLogger(func(format string, args ...interface{}) {
		msg := fmt.Sprintf(format, args...)
		p.log(storeID, "[helm] "+msg)
	})

	exists, _ := helmClient.ReleaseExists(p.ctx, helmRelease, ns)
	if exists {
		p.log(storeID, fmt.Sprintf("uninstalling helm release %s", helmRelease))
		p.hub.BroadcastProgress(storeID, "uninstalling helm release")

		if err := helmClient.Uninstall(p.ctx, k8shelper.HelmUninstallOpts{
			ReleaseName: helmRelease,
			Namespace:   ns,
			Wait:        true,
			Timeout:     constants.DeleteTimeout,
		}); err != nil {
			return fmt.Errorf("helm uninstall failed: %w", err)
		}

		p.log(storeID, "helm release uninstalled")
		p.hub.BroadcastProgress(storeID, "helm release uninstalled")
	} else {
		p.log(storeID, "helm release not found, skipping uninstall")
	}

	p.queue.ExtendLock(p.ctx, storeID)

	nsExists, _ := p.k8sClient.NamespaceExists(p.ctx, ns)
	if nsExists {
		p.log(storeID, fmt.Sprintf("deleting namespace %s", ns))
		p.hub.BroadcastProgress(storeID, "deleting namespace")

		if err := p.k8sClient.DeleteNamespace(p.ctx, ns); err != nil {
			return fmt.Errorf("failed to delete namespace: %w", err)
		}

		if err := p.k8sClient.WaitForNamespaceDeletion(p.ctx, ns, constants.DeleteTimeout); err != nil {
			p.log(storeID, fmt.Sprintf("warning: namespace deletion wait timed out: %v", err))
		}

		p.log(storeID, "namespace deleted")
		p.hub.BroadcastProgress(storeID, "namespace deleted")
	} else {
		p.log(storeID, "namespace not found, skipping deletion")
	}

	storeHelper.UpdateStoreStatus(storeID, models.StoreStatusDeleted, "")
	p.log(storeID, "store deleted successfully")
	p.hub.BroadcastComplete(storeID, "store deleted")

	return nil
}

func (p *provisioner) handleJobSuccess(job *models.ProvisionJob, duration time.Duration) {
	storeID := job.StoreID

	if err := p.queue.Complete(p.ctx, job.ID, storeID); err != nil {
		log.Printf("provisioner: failed to mark job %s as complete: %v", job.ID, err)
	}

	if job.Action != models.ProvisionActionDelete {
		storeHelper.UpdateStoreStatus(storeID, models.StoreStatusActive, "")
		p.hub.BroadcastStatus(storeID, string(models.StoreStatusActive))
		p.hub.BroadcastComplete(storeID, fmt.Sprintf("%s completed in %s", job.Action, duration.Round(time.Millisecond)))
		p.log(storeID, fmt.Sprintf("%s completed successfully in %s", job.Action, duration.Round(time.Millisecond)))
	}

	var event anal.Events
	switch job.Action {
	case models.ProvisionActionCreate:
		event = anal.STORE_CREATED
	case models.ProvisionActionUpgrade:
		event = anal.STORE_UPGRADED
	case models.ProvisionActionRollback:
		event = anal.STORE_ROLLED_BACK
	case models.ProvisionActionDelete:
		event = anal.STORE_DELETED
	}

	if p.analytics != nil {
		p.analytics.SetProperty(anal.STORE_ID, storeID)
		p.analytics.SetProperty(anal.STORE_NAME, job.Config.StoreName)
		p.analytics.SetProperty(anal.STORE_PLAN, string(job.Plan))
		p.analytics.SetProperty(anal.STORE_ACTION, string(job.Action))
		p.analytics.SetProperty(anal.STORE_PROVISION_DURATION, duration.Milliseconds())
		p.analytics.SetProperty(anal.STORE_STATUS, "success")
		p.analytics.SendEvent(event)
		p.analytics.SendEvent(anal.STORE_PROVISIONING_FINISH)
	}

	p.sysAuditor.Capture(models.AuditActions("provision_"+string(job.Action)+"_success"), map[string]any{
		"store_id":    storeID,
		"job_id":      job.ID,
		"duration_ms": duration.Milliseconds(),
		"namespace":   job.Config.Namespace,
		"user_id":     job.UserID,
		"attempt":     job.Attempts + 1,
	})
}

func (p *provisioner) handleJobFailure(job *models.ProvisionJob, processErr error, duration time.Duration) {
	storeID := job.StoreID
	errMsg := processErr.Error()

	p.log(storeID, fmt.Sprintf("ERROR: %s failed: %s", job.Action, errMsg))
	p.hub.BroadcastError(storeID, fmt.Sprintf("%s failed: %s", job.Action, errMsg))

	if err := p.queue.Fail(p.ctx, job, errMsg); err != nil {
		log.Printf("provisioner: failed to mark job %s as failed: %v", job.ID, err)
	}

	nextAttempts := job.Attempts + 1
	if job.Action == models.ProvisionActionCreate && nextAttempts >= 3 {
		storeHelper.UpdateStoreStatus(storeID, models.StoreStatusFailed, errMsg)
		p.hub.BroadcastStatus(storeID, string(models.StoreStatusFailed))
	}

	var event anal.Events
	switch job.Action {
	case models.ProvisionActionCreate:
		event = anal.STORE_CREATION_FAILED
	case models.ProvisionActionUpgrade:
		event = anal.STORE_UPGRADE_FAILED
	case models.ProvisionActionRollback:
		event = anal.STORE_ROLLBACK_FAILED
	case models.ProvisionActionDelete:
		event = anal.STORE_DELETE_FAILED
	}

	if p.analytics != nil {
		p.analytics.SetProperty(anal.STORE_ID, storeID)
		p.analytics.SetProperty(anal.STORE_NAME, job.Config.StoreName)
		p.analytics.SetProperty(anal.STORE_PLAN, string(job.Plan))
		p.analytics.SetProperty(anal.STORE_ACTION, string(job.Action))
		p.analytics.SetProperty(anal.STORE_PROVISION_DURATION, duration.Milliseconds())
		p.analytics.SetProperty(anal.STORE_STATUS, "failed")
		p.analytics.SetProperty(anal.STORE_ERROR_REASON, errMsg)
		p.analytics.SendEvent(event)
		p.analytics.SendEvent(anal.STORE_PROVISIONING_FINISH)
	}

	p.sysAuditor.Capture(models.AuditActions("provision_"+string(job.Action)+"_failed"), map[string]any{
		"store_id":    storeID,
		"job_id":      job.ID,
		"error":       errMsg,
		"duration_ms": duration.Milliseconds(),
		"namespace":   job.Config.Namespace,
		"user_id":     job.UserID,
		"attempt":     job.Attempts + 1,
	})
}

func copyValues(src map[string]any) map[string]any {
	dst := make(map[string]any, len(src))
	for k, v := range src {
		if nested, ok := v.(map[string]any); ok {
			dst[k] = copyValues(nested)
		} else {
			dst[k] = v
		}
	}
	return dst
}

func mergeInto(dst, overrides map[string]any) {
	for k, v := range overrides {
		dst[k] = v
	}
}

func generateSecret(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("fallback-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func (p *provisioner) buildHelmValues(job *models.ProvisionJob) map[string]any {
	values := map[string]any{
		"namespace": job.Config.Namespace,
	}

	if job.Config.ValuesOverrides != nil {
		for k, v := range job.Config.ValuesOverrides {
			if k == "rollback_revision" {
				continue
			}
			values[k] = v
		}
	}

	// Generate random credentials
	if _, ok := values["postgres"]; !ok {
		values["postgres"] = map[string]any{}
	}
	pgValues := values["postgres"].(map[string]any)
	if _, ok := pgValues["username"]; !ok {
		pgValues["username"] = "mu_" + generateSecret(4) // e.g. mu_a1b2c3d4
	}
	if _, ok := pgValues["password"]; !ok {
		pgValues["password"] = generateSecret(16)
	}
	values["postgres"] = pgValues

	if _, ok := values["secrets"]; !ok {
		values["secrets"] = map[string]any{}
	}
	secretValues := values["secrets"].(map[string]any)
	if _, ok := secretValues["jwtSecret"]; !ok {
		secretValues["jwtSecret"] = generateSecret(32)
	}
	if _, ok := secretValues["cookieSecret"]; !ok {
		secretValues["cookieSecret"] = generateSecret(32)
	}
	values["secrets"] = secretValues

	if _, ok := values["medusa"]; !ok {
		values["medusa"] = map[string]any{}
	}
	medusaValues := values["medusa"].(map[string]any)
	if _, ok := medusaValues["adminEmail"]; !ok {
		medusaValues["adminEmail"] = "admin@medusa-test.com"
	}
	if _, ok := medusaValues["adminPassword"]; !ok {
		medusaValues["adminPassword"] = generateSecret(16)
	}
	values["medusa"] = medusaValues

	imageValues := map[string]any{}
	if registry := config.GetEnvRaw(constants.StoreImageRegistryEnv); registry != "" {
		imageValues["registry"] = registry
	}
	if pullSecretsRaw := config.GetEnvRaw(constants.StoreImagePullSecretsEnv); pullSecretsRaw != "" {
		var secrets []string
		for _, s := range strings.Split(pullSecretsRaw, ",") {
			s = strings.TrimSpace(s)
			if s != "" {
				secrets = append(secrets, s)
			}
		}
		if len(secrets) > 0 {
			imageValues["pullSecrets"] = secrets
		}
	}
	if len(imageValues) > 0 {
		values["image"] = imageValues
	}

	ingressEnabled := config.GetEnvRaw(constants.StoreIngressEnabledEnv)
	if ingressEnabled == "true" && job.Config.StoreName != "" {
		slug := utils.Slugify(job.Config.StoreName)
		adminDomain := config.GetEnvRaw(constants.StoreIngressAdminDomainEnv)
		storeDomain := config.GetEnvRaw(constants.StoreIngressStoreDomainEnv)
		ingressClass := config.GetEnvRaw(constants.StoreIngressClassEnv)
		tlsEnabled := config.GetEnvRaw(constants.StoreIngressTLSEnabledEnv) == "true"
		tlsIssuer := config.GetEnvRaw(constants.StoreIngressTLSIssuerEnv)

		if adminDomain != "" && storeDomain != "" {
			scheme := "http"
			if tlsEnabled {
				scheme = "https"
			}
			adminHost := fmt.Sprintf("%s.%s", slug, adminDomain)
			storeHost := fmt.Sprintf("%s.%s", slug, storeDomain)
			adminURL := fmt.Sprintf("%s://%s", scheme, adminHost)
			storeURL := fmt.Sprintf("%s://%s", scheme, storeHost)

			if ingressClass == "" {
				ingressClass = "nginx"
			}
			if tlsIssuer == "" {
				tlsIssuer = "letsencrypt-prod"
			}

			values["ingress"] = map[string]any{
				"enabled":     true,
				"className":   ingressClass,
				"storeName":   slug,
				"adminDomain": adminDomain,
				"storeDomain": storeDomain,
				"tls": map[string]any{
					"enabled":       tlsEnabled,
					"clusterIssuer": tlsIssuer,
				},
			}

			// Update CORS to include the public ingress hostnames
			values["cors"] = map[string]any{
				"storeCors": fmt.Sprintf("%s,http://localhost:8000,https://docs.medusajs.com", storeURL),
				"adminCors": fmt.Sprintf("%s,http://localhost:5173,http://localhost:9000,https://docs.medusajs.com", adminURL),
				"authCors":  fmt.Sprintf("%s,%s,http://localhost:5173,http://localhost:9000,http://localhost:8000,https://docs.medusajs.com", adminURL, storeURL),
			}

			// Point the storefront's MEDUSA_BACKEND_URL at the public admin URL
			// so browser-side requests reach the backend through the ingress
			if _, ok := values["storefront"]; !ok {
				values["storefront"] = map[string]any{}
			}
			values["storefront"].(map[string]any)["medusaBackendUrl"] = adminURL

			log.Printf("provisioner [store=%s]: ingress configured — admin=%s storefront=%s", job.StoreID, adminHost, storeHost)
		}
	}

	return values
}

func (p *provisioner) log(storeID, message string) {
	log.Printf("provisioner [store=%s]: %s", storeID, message)
	if err := p.queue.AppendLog(p.ctx, storeID, message); err != nil {
		log.Printf("provisioner: failed to append log for store %s: %v", storeID, err)
	}
	p.hub.BroadcastLog(storeID, message)
}
