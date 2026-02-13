package medusa

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
)

// RegionConfig describes a region to create during store setup.
type RegionConfig struct {
	Name             string   `json:"name"`
	CurrencyCode     string   `json:"currency_code"`
	AutomaticTaxes   bool     `json:"automatic_taxes"`
	IsTaxInclusive   bool     `json:"is_tax_inclusive"`
	PaymentProviders []string `json:"payment_providers"`
}

// SetupConfig holds all the parameters needed to fully initialize
// a freshly-provisioned Medusa store (db migrations, admin user,
// publishable API key retrieval, and K8s secret patching).
type SetupConfig struct {
	// BackendURL is the in-cluster URL of the Medusa backend
	// e.g. "http://my-store-backend.store-ns.svc:9000"
	BackendURL string

	// AdminEmail is the email for the initial admin user
	AdminEmail string

	// AdminPassword is the password for the initial admin user
	AdminPassword string

	// Namespace is the Kubernetes namespace where the store is deployed
	Namespace string

	// SecretName is the name of the K8s Secret to patch with the publishable key
	SecretName string

	// ConfigMapName is the name of the K8s ConfigMap to patch with the publishable key
	ConfigMapName string

	// HealthTimeout is the max time to wait for the backend to become healthy
	HealthTimeout time.Duration

	// HealthPollInterval is how often to poll the /health endpoint
	HealthPollInterval time.Duration

	// Regions is a list of regions to create during setup.
	// If empty, a default "India Region" (INR) is created.
	Regions []RegionConfig
}

// SetupResult contains the outputs from a successful store setup.
type SetupResult struct {
	// PublishableKey is the publishable API key retrieved from the backend
	PublishableKey string

	// AdminToken is the JWT token obtained after authenticating
	AdminToken string
}

// Logger is a function type for emitting setup progress logs.
type Logger func(format string, args ...interface{})

// StoreSetup orchestrates the post-Helm-install initialization of a
// Medusa store: waits for health, authenticates as admin, retrieves
// (or creates) the publishable API key, and patches the K8s secret
// and configmap so the storefront can use it.
type StoreSetup struct {
	clientset  kubernetes.Interface
	httpClient *http.Client
	logger     Logger
}

// NewStoreSetup creates a new StoreSetup instance.
func NewStoreSetup(clientset kubernetes.Interface, logger Logger) *StoreSetup {
	if logger == nil {
		logger = func(format string, args ...interface{}) {}
	}
	return &StoreSetup{
		clientset: clientset,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		logger: logger,
	}
}

// Run performs the full store setup sequence. It is safe to call
// multiple times (idempotent).
func (s *StoreSetup) Run(ctx context.Context, cfg SetupConfig) (*SetupResult, error) {
	if cfg.HealthTimeout == 0 {
		cfg.HealthTimeout = 5 * time.Minute
	}
	if cfg.HealthPollInterval == 0 {
		cfg.HealthPollInterval = 5 * time.Second
	}

	// Step 1: Wait for the backend to be healthy
	s.logger("waiting for backend at %s to become healthy...", cfg.BackendURL)
	if err := s.waitForHealth(ctx, cfg); err != nil {
		return nil, fmt.Errorf("backend health check failed: %w", err)
	}
	s.logger("backend is healthy")

	// Step 2: Authenticate as admin
	s.logger("authenticating as admin (%s)...", cfg.AdminEmail)
	token, err := s.authenticate(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("admin authentication failed: %w", err)
	}
	s.logger("admin authenticated successfully")

	// Step 3: Retrieve or create publishable API key
	s.logger("retrieving publishable API key...")
	publishableKey, err := s.getOrCreatePublishableKey(ctx, cfg, token)
	if err != nil {
		return nil, fmt.Errorf("failed to get publishable key: %w", err)
	}
	s.logger("publishable key retrieved: %s...%s", publishableKey[:10], publishableKey[len(publishableKey)-6:])

	// Step 4: Create default region(s) so the storefront middleware works
	s.logger("ensuring at least one region exists...")
	if err := s.ensureRegions(ctx, cfg, token); err != nil {
		// Non-fatal: log warning but don't fail the entire setup
		s.logger("WARNING: failed to ensure regions: %v", err)
	} else {
		s.logger("region setup complete")
	}

	// Step 5: Patch K8s Secret with the publishable key
	if cfg.SecretName != "" {
		s.logger("patching secret %s/%s with publishable key...", cfg.Namespace, cfg.SecretName)
		if err := s.patchSecret(ctx, cfg, publishableKey); err != nil {
			return nil, fmt.Errorf("failed to patch secret: %w", err)
		}
		s.logger("secret patched successfully")
	}

	// Step 6: Patch K8s ConfigMap with the publishable key
	if cfg.ConfigMapName != "" {
		s.logger("patching configmap %s/%s with publishable key...", cfg.Namespace, cfg.ConfigMapName)
		if err := s.patchConfigMap(ctx, cfg, publishableKey); err != nil {
			// Non-fatal: log warning but don't fail
			s.logger("WARNING: failed to patch configmap: %v", err)
		} else {
			s.logger("configmap patched successfully")
		}
	}

	return &SetupResult{
		PublishableKey: publishableKey,
		AdminToken:     token,
	}, nil
}

// waitForHealth polls the backend's /health endpoint until it returns 200
// or the timeout is exceeded.
func (s *StoreSetup) waitForHealth(ctx context.Context, cfg SetupConfig) error {
	deadline := time.Now().Add(cfg.HealthTimeout)
	url := strings.TrimRight(cfg.BackendURL, "/") + "/health"
	attempts := 0

	for {
		if time.Now().After(deadline) {
			return fmt.Errorf("timeout after %s (%d attempts)", cfg.HealthTimeout, attempts)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		attempts++
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return fmt.Errorf("failed to create request: %w", err)
		}

		resp, err := s.httpClient.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}

		if attempts%6 == 0 {
			s.logger("still waiting for backend health... (attempt %d)", attempts)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(cfg.HealthPollInterval):
		}
	}
}

// authResponse is the JSON body from POST /auth/user/emailpass
type authResponse struct {
	Token string `json:"token"`
}

// authenticate logs in as admin and returns the JWT token.
func (s *StoreSetup) authenticate(ctx context.Context, cfg SetupConfig) (string, error) {
	url := strings.TrimRight(cfg.BackendURL, "/") + "/auth/user/emailpass"

	body := fmt.Sprintf(`{"email":%q,"password":%q}`, cfg.AdminEmail, cfg.AdminPassword)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("failed to create auth request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("auth request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read auth response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("auth returned status %d: %s", resp.StatusCode, string(respBody))
	}

	var authResp authResponse
	if err := json.Unmarshal(respBody, &authResp); err != nil {
		return "", fmt.Errorf("failed to parse auth response: %w", err)
	}

	if authResp.Token == "" {
		return "", fmt.Errorf("empty token in auth response: %s", string(respBody))
	}

	return authResp.Token, nil
}

// apiKeysResponse is the JSON body from GET /admin/api-keys
type apiKeysResponse struct {
	APIKeys []apiKey `json:"api_keys"`
	Count   int      `json:"count"`
}

// apiKey represents a single API key from the Medusa admin API.
type apiKey struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Token    string `json:"token"`
	Redacted string `json:"redacted"`
	Type     string `json:"type"`
}

// createKeyResponse is the JSON body from POST /admin/api-keys
type createKeyResponse struct {
	APIKey apiKey `json:"api_key"`
}

func isValidPublishableKey(token string) bool {
	if token == "" {
		return false
	}
	if !strings.HasPrefix(token, "pk_") {
		return false
	}
	if strings.Contains(token, "...") {
		return false
	}
	if len(token) < 20 {
		return false
	}
	return true
}

// getOrCreatePublishableKey fetches existing publishable API keys
// from the backend. If none exist, it creates one.
func (s *StoreSetup) getOrCreatePublishableKey(ctx context.Context, cfg SetupConfig, token string) (string, error) {
	baseURL := strings.TrimRight(cfg.BackendURL, "/")

	// Try to fetch existing keys
	keysURL := baseURL + "/admin/api-keys"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, keysURL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create keys request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("keys request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read keys response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("keys request returned status %d: %s", resp.StatusCode, string(respBody))
	}

	var keysResp apiKeysResponse
	if err := json.Unmarshal(respBody, &keysResp); err != nil {
		return "", fmt.Errorf("failed to parse keys response: %w", err)
	}

	// Look for an existing publishable key
	for _, key := range keysResp.APIKeys {
		if key.Type != "publishable" {
			continue
		}
		if isValidPublishableKey(key.Token) {
			s.logger("found existing publishable key: %s", key.Title)
			return key.Token, nil
		}
		if key.Token == "" && key.Redacted != "" {
			s.logger("found publishable key but token is redacted; ignoring redacted value and creating a new one...")
			continue
		}
		if key.Token != "" {
			s.logger("found publishable key but token is not usable (redacted or invalid), creating a new one...")
		}
	}

	// No publishable key exists — create one
	s.logger("no publishable key found, creating one...")
	return s.createPublishableKey(ctx, cfg, token)
}

// createPublishableKey creates a new publishable API key via the admin API.
func (s *StoreSetup) createPublishableKey(ctx context.Context, cfg SetupConfig, token string) (string, error) {
	url := strings.TrimRight(cfg.BackendURL, "/") + "/admin/api-keys"

	body := `{"title":"Default Publishable API Key","type":"publishable"}`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("failed to create key creation request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("key creation request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read key creation response: %w", err)
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("key creation returned status %d: %s", resp.StatusCode, string(respBody))
	}

	var createResp createKeyResponse
	if err := json.Unmarshal(respBody, &createResp); err != nil {
		return "", fmt.Errorf("failed to parse key creation response: %w", err)
	}

	if !isValidPublishableKey(createResp.APIKey.Token) {
		return "", fmt.Errorf("invalid publishable key token in creation response: %s", string(respBody))
	}

	return createResp.APIKey.Token, nil
}

// patchSecret patches the Kubernetes Secret with the publishable key
// using a strategic merge patch.
func (s *StoreSetup) patchSecret(ctx context.Context, cfg SetupConfig, publishableKey string) error {
	encoded := base64.StdEncoding.EncodeToString([]byte(publishableKey))

	patch := fmt.Sprintf(`{"data":{"NEXT_PUBLIC_MEDUSA_PUBLISHABLE_KEY":"%s"}}`, encoded)

	_, err := s.clientset.CoreV1().Secrets(cfg.Namespace).Patch(
		ctx,
		cfg.SecretName,
		types.StrategicMergePatchType,
		[]byte(patch),
		metav1.PatchOptions{},
	)
	if err != nil {
		return fmt.Errorf("failed to patch secret %s/%s: %w", cfg.Namespace, cfg.SecretName, err)
	}

	return nil
}

// regionsResponse is the JSON body from GET /admin/regions
type regionsResponse struct {
	Regions []struct {
		ID string `json:"id"`
	} `json:"regions"`
	Count int `json:"count"`
}

// ensureRegions checks if the store has at least one region. If not, it
// creates the regions specified in cfg.Regions (or a default India/INR region).
func (s *StoreSetup) ensureRegions(ctx context.Context, cfg SetupConfig, token string) error {
	baseURL := strings.TrimRight(cfg.BackendURL, "/")

	// Check if regions already exist
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/admin/regions", nil)
	if err != nil {
		return fmt.Errorf("failed to create regions request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("regions request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read regions response: %w", err)
	}

	if resp.StatusCode == http.StatusOK {
		var rr regionsResponse
		if err := json.Unmarshal(respBody, &rr); err == nil && len(rr.Regions) > 0 {
			s.logger("store already has %d region(s), skipping creation", len(rr.Regions))
			return nil
		}
	}

	// Determine which regions to create
	regions := cfg.Regions
	if len(regions) == 0 {
		regions = []RegionConfig{{
			Name:             "India Region",
			CurrencyCode:     "inr",
			AutomaticTaxes:   false,
			IsTaxInclusive:   false,
			PaymentProviders: []string{"pp_system_default"},
		}}
	}

	for _, region := range regions {
		s.logger("creating region %q (%s)...", region.Name, region.CurrencyCode)

		body, err := json.Marshal(region)
		if err != nil {
			return fmt.Errorf("failed to marshal region: %w", err)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/admin/regions", strings.NewReader(string(body)))
		if err != nil {
			return fmt.Errorf("failed to create region request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := s.httpClient.Do(req)
		if err != nil {
			return fmt.Errorf("region creation request failed: %w", err)
		}
		respBody, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return fmt.Errorf("failed to read region creation response: %w", err)
		}

		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
			return fmt.Errorf("region creation returned status %d: %s", resp.StatusCode, string(respBody))
		}

		s.logger("region %q created successfully", region.Name)
	}

	return nil
}

// patchConfigMap patches the Kubernetes ConfigMap with the publishable key
// so the storefront deployment can reference it.
func (s *StoreSetup) patchConfigMap(ctx context.Context, cfg SetupConfig, publishableKey string) error {
	patch := fmt.Sprintf(`{"data":{"NEXT_PUBLIC_MEDUSA_PUBLISHABLE_KEY":"%s"}}`, publishableKey)

	_, err := s.clientset.CoreV1().ConfigMaps(cfg.Namespace).Patch(
		ctx,
		cfg.ConfigMapName,
		types.StrategicMergePatchType,
		[]byte(patch),
		metav1.PatchOptions{},
	)
	if err != nil {
		return fmt.Errorf("failed to patch configmap %s/%s: %w", cfg.Namespace, cfg.ConfigMapName, err)
	}

	return nil
}
