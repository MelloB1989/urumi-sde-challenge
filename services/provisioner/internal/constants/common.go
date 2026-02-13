package constants

import "time"

const (
	DefaultChartPath = "/charts/medusa-store"

	ProvisionTimeout = 10 * time.Minute
	UpgradeTimeout   = 10 * time.Minute
	RollbackTimeout  = 5 * time.Minute
	DeleteTimeout    = 5 * time.Minute

	RateLimitWindow    = 1 * time.Minute
	RateLimitMaxBurst  = 100
	RateLimitKeyPrefix = "ratelimit:store:"

	MaxStoresPerUser = 5

	WorkerPollInterval    = 2 * time.Second
	WorkerRecoveryDelay   = 5 * time.Second
	StaleJobCheckInterval = 1 * time.Minute

	NamespacePrefix = "store-"

	ChartPathEnv = "HELM_CHART_PATH"

	StoreIngressEnabledEnv     = "STORE_INGRESS_ENABLED"
	StoreIngressClassEnv       = "STORE_INGRESS_CLASS"
	StoreIngressAdminDomainEnv = "STORE_INGRESS_ADMIN_DOMAIN"
	StoreIngressStoreDomainEnv = "STORE_INGRESS_STORE_DOMAIN"
	StoreIngressTLSEnabledEnv  = "STORE_INGRESS_TLS_ENABLED"
	StoreIngressTLSIssuerEnv   = "STORE_INGRESS_TLS_CLUSTER_ISSUER"

	StoreImageRegistryEnv    = "STORE_IMAGE_REGISTRY"
	StoreImagePullSecretsEnv = "STORE_IMAGE_PULL_SECRETS"
)
