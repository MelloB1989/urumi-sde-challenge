package k8shelper

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"helm.sh/helm/v3/pkg/action"
	"helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/cli"
	"helm.sh/helm/v3/pkg/release"
	"helm.sh/helm/v3/pkg/storage/driver"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/discovery/cached/memory"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/restmapper"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
)

type HelmClient struct {
	settings  *cli.EnvSettings
	config    *rest.Config
	namespace string
	logFunc   func(string, ...interface{})
}

type HelmReleaseInfo struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	Version   int    `json:"version"`
	Status    string `json:"status"`
	Chart     string `json:"chart"`
	AppVer    string `json:"app_version"`
	UpdatedAt string `json:"updated_at"`
}

type HelmInstallOpts struct {
	ReleaseName string
	ChartPath   string
	Namespace   string
	Values      map[string]any
	Wait        bool
	Timeout     time.Duration
	CreateNS    bool
}

type HelmUpgradeOpts struct {
	ReleaseName string
	ChartPath   string
	Namespace   string
	Values      map[string]any
	Wait        bool
	Timeout     time.Duration
	ReuseValues bool
	ResetValues bool
}

type HelmRollbackOpts struct {
	ReleaseName string
	Namespace   string
	Revision    int
	Wait        bool
	Timeout     time.Duration
}

type HelmUninstallOpts struct {
	ReleaseName string
	Namespace   string
	Wait        bool
	Timeout     time.Duration
}

func NewHelmClient(k8sClient *Client, namespace string) *HelmClient {
	settings := cli.New()
	settings.SetNamespace(namespace)

	return &HelmClient{
		settings:  settings,
		config:    k8sClient.GetRESTConfig(),
		namespace: namespace,
		logFunc:   log.Printf,
	}
}

func NewHelmClientFromConfig(cfg *rest.Config, namespace string) *HelmClient {
	settings := cli.New()
	settings.SetNamespace(namespace)

	return &HelmClient{
		settings:  settings,
		config:    cfg,
		namespace: namespace,
		logFunc:   log.Printf,
	}
}

func (h *HelmClient) SetLogger(fn func(string, ...interface{})) {
	h.logFunc = fn
}

func (h *HelmClient) actionConfig(namespace string) (*action.Configuration, error) {
	if namespace == "" {
		namespace = h.namespace
	}
	cfg := new(action.Configuration)

	getter := &helmRESTClientGetter{config: h.config, namespace: namespace}

	err := cfg.Init(
		getter,
		namespace,
		os.Getenv("HELM_DRIVER"),
		h.logFunc,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to init helm action config: %w", err)
	}
	return cfg, nil
}

func (h *HelmClient) Install(_ context.Context, opts HelmInstallOpts) (*HelmReleaseInfo, error) {
	ns := opts.Namespace
	if ns == "" {
		ns = h.namespace
	}

	cfg, err := h.actionConfig(ns)
	if err != nil {
		return nil, err
	}

	chart, err := loader.Load(opts.ChartPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load chart %s: %w", opts.ChartPath, err)
	}

	install := action.NewInstall(cfg)
	install.ReleaseName = opts.ReleaseName
	install.Namespace = ns
	install.CreateNamespace = opts.CreateNS
	install.Wait = opts.Wait
	install.Atomic = true

	if opts.Timeout > 0 {
		install.Timeout = opts.Timeout
	} else {
		install.Timeout = 10 * time.Minute
	}

	rel, err := install.Run(chart, opts.Values)
	if err != nil {
		return nil, fmt.Errorf("helm install failed for %s: %w", opts.ReleaseName, err)
	}

	return releaseToInfo(rel), nil
}

func (h *HelmClient) Upgrade(_ context.Context, opts HelmUpgradeOpts) (*HelmReleaseInfo, error) {
	ns := opts.Namespace
	if ns == "" {
		ns = h.namespace
	}

	cfg, err := h.actionConfig(ns)
	if err != nil {
		return nil, err
	}

	chart, err := loader.Load(opts.ChartPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load chart %s: %w", opts.ChartPath, err)
	}

	upgrade := action.NewUpgrade(cfg)
	upgrade.Namespace = ns
	upgrade.Wait = opts.Wait
	upgrade.Atomic = true
	upgrade.ReuseValues = opts.ReuseValues
	upgrade.ResetValues = opts.ResetValues

	if opts.Timeout > 0 {
		upgrade.Timeout = opts.Timeout
	} else {
		upgrade.Timeout = 10 * time.Minute
	}

	rel, err := upgrade.Run(opts.ReleaseName, chart, opts.Values)
	if err != nil {
		return nil, fmt.Errorf("helm upgrade failed for %s: %w", opts.ReleaseName, err)
	}

	return releaseToInfo(rel), nil
}

func (h *HelmClient) Rollback(_ context.Context, opts HelmRollbackOpts) error {
	ns := opts.Namespace
	if ns == "" {
		ns = h.namespace
	}

	cfg, err := h.actionConfig(ns)
	if err != nil {
		return err
	}

	rollback := action.NewRollback(cfg)
	rollback.Version = opts.Revision
	rollback.Wait = opts.Wait

	if opts.Timeout > 0 {
		rollback.Timeout = opts.Timeout
	} else {
		rollback.Timeout = 10 * time.Minute
	}

	if err := rollback.Run(opts.ReleaseName); err != nil {
		return fmt.Errorf("helm rollback failed for %s: %w", opts.ReleaseName, err)
	}
	return nil
}

func (h *HelmClient) Uninstall(_ context.Context, opts HelmUninstallOpts) error {
	ns := opts.Namespace
	if ns == "" {
		ns = h.namespace
	}

	cfg, err := h.actionConfig(ns)
	if err != nil {
		return err
	}

	uninstall := action.NewUninstall(cfg)
	uninstall.Wait = opts.Wait

	if opts.Timeout > 0 {
		uninstall.Timeout = opts.Timeout
	} else {
		uninstall.Timeout = 5 * time.Minute
	}

	_, err = uninstall.Run(opts.ReleaseName)
	if err != nil {
		return fmt.Errorf("helm uninstall failed for %s: %w", opts.ReleaseName, err)
	}
	return nil
}

func (h *HelmClient) Status(_ context.Context, releaseName, namespace string) (*HelmReleaseInfo, error) {
	if namespace == "" {
		namespace = h.namespace
	}

	cfg, err := h.actionConfig(namespace)
	if err != nil {
		return nil, err
	}

	status := action.NewStatus(cfg)
	rel, err := status.Run(releaseName)
	if err != nil {
		return nil, fmt.Errorf("helm status failed for %s: %w", releaseName, err)
	}
	return releaseToInfo(rel), nil
}

func (h *HelmClient) ReleaseExists(_ context.Context, releaseName, namespace string) (bool, error) {
	if namespace == "" {
		namespace = h.namespace
	}

	cfg, err := h.actionConfig(namespace)
	if err != nil {
		return false, err
	}

	hist := action.NewHistory(cfg)
	hist.Max = 1
	_, err = hist.Run(releaseName)
	if err != nil {
		if err == driver.ErrReleaseNotFound {
			return false, nil
		}
		return false, fmt.Errorf("failed to check release %s: %w", releaseName, err)
	}
	return true, nil
}

func (h *HelmClient) GetReleaseValues(_ context.Context, releaseName, namespace string) (map[string]any, error) {
	if namespace == "" {
		namespace = h.namespace
	}

	cfg, err := h.actionConfig(namespace)
	if err != nil {
		return nil, err
	}

	getVals := action.NewGetValues(cfg)
	getVals.AllValues = true
	vals, err := getVals.Run(releaseName)
	if err != nil {
		return nil, fmt.Errorf("failed to get values for %s: %w", releaseName, err)
	}
	return vals, nil
}

func (h *HelmClient) ListReleases(_ context.Context, namespace string) ([]*HelmReleaseInfo, error) {
	if namespace == "" {
		namespace = h.namespace
	}

	cfg, err := h.actionConfig(namespace)
	if err != nil {
		return nil, err
	}

	list := action.NewList(cfg)
	list.All = true
	list.StateMask = action.ListAll

	releases, err := list.Run()
	if err != nil {
		return nil, fmt.Errorf("failed to list releases: %w", err)
	}

	infos := make([]*HelmReleaseInfo, 0, len(releases))
	for _, r := range releases {
		infos = append(infos, releaseToInfo(r))
	}
	return infos, nil
}

func releaseToInfo(rel *release.Release) *HelmReleaseInfo {
	info := &HelmReleaseInfo{
		Name:      rel.Name,
		Namespace: rel.Namespace,
		Version:   rel.Version,
	}
	if rel.Info != nil {
		info.Status = string(rel.Info.Status)
		info.UpdatedAt = rel.Info.LastDeployed.Format(time.RFC3339)
	}
	if rel.Chart != nil && rel.Chart.Metadata != nil {
		info.Chart = rel.Chart.Metadata.Name + "-" + rel.Chart.Metadata.Version
		info.AppVer = rel.Chart.Metadata.AppVersion
	}
	return info
}

// helmRESTClientGetter implements genericclioptions.RESTClientGetter using a rest.Config
type helmRESTClientGetter struct {
	config    *rest.Config
	namespace string
}

func (g *helmRESTClientGetter) ToRESTConfig() (*rest.Config, error) {
	return g.config, nil
}

func (g *helmRESTClientGetter) ToDiscoveryClient() (discovery.CachedDiscoveryInterface, error) {
	dc, err := discovery.NewDiscoveryClientForConfig(g.config)
	if err != nil {
		return nil, fmt.Errorf("failed to create discovery client: %w", err)
	}
	return memory.NewMemCacheClient(dc), nil
}

func (g *helmRESTClientGetter) ToRESTMapper() (meta.RESTMapper, error) {
	dc, err := g.ToDiscoveryClient()
	if err != nil {
		return nil, err
	}
	mapper := restmapper.NewDeferredDiscoveryRESTMapper(dc)
	return mapper, nil
}

func (g *helmRESTClientGetter) ToRawKubeConfigLoader() clientcmd.ClientConfig {
	return &helmClientConfig{namespace: g.namespace, config: g.config}
}

// helmClientConfig implements clientcmd.ClientConfig backed by a rest.Config
type helmClientConfig struct {
	namespace string
	config    *rest.Config
}

func (c *helmClientConfig) RawConfig() (clientcmdapi.Config, error) {
	return clientcmdapi.Config{}, nil
}

func (c *helmClientConfig) ClientConfig() (*rest.Config, error) {
	return c.config, nil
}

func (c *helmClientConfig) Namespace() (string, bool, error) {
	return c.namespace, false, nil
}

func (c *helmClientConfig) ConfigAccess() clientcmd.ConfigAccess {
	return nil
}
