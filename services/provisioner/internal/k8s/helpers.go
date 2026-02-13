// NOTE: THIS IS A PACKAGE THAT I HAVE DIRECTLY COPIED FROM ANOTHER BACKEND THAT I HAVE BUILT, SO IT MAY HAVE SOME FUNCTIONS WHICH ARE NOT USED IN THIS PROJECT.
package k8shelper

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

func (c *Client) GetRESTConfig() *rest.Config {
	return c.config
}

func (c *Client) Clientset() *kubernetes.Clientset {
	return c.clientset
}

func (c *Client) GetNamespace() string {
	return c.namespace
}

func (c *Client) CreateNamespace(ctx context.Context, name string, labels map[string]string) error {
	if labels == nil {
		labels = make(map[string]string)
	}
	labels["managed-by"] = "urumi-provisioner"

	for k, v := range labels {
		labels[k] = sanitizeLabelValue(v)
	}

	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name:   name,
			Labels: labels,
		},
	}

	_, err := c.clientset.CoreV1().Namespaces().Create(ctx, ns, metav1.CreateOptions{})
	if err != nil {
		if errors.IsAlreadyExists(err) {
			return nil
		}
		return fmt.Errorf("failed to create namespace %s: %w", name, err)
	}
	return nil
}

func (c *Client) EnsureNamespace(ctx context.Context, name string, labels map[string]string) error {
	_, err := c.clientset.CoreV1().Namespaces().Get(ctx, name, metav1.GetOptions{})
	if err == nil {
		return nil
	}
	if !errors.IsNotFound(err) {
		return fmt.Errorf("failed to check namespace %s: %w", name, err)
	}
	return c.CreateNamespace(ctx, name, labels)
}

func sanitizeLabelValue(value string) string {
	if value == "" {
		return ""
	}

	out := make([]rune, 0, len(value))
	for _, r := range value {
		if isAlphaNum(r) || r == '-' || r == '_' || r == '.' {
			out = append(out, r)
		} else {
			out = append(out, '-')
		}
	}

	start := 0
	end := len(out)
	for start < end && !isAlphaNum(out[start]) {
		start++
	}
	for end > start && !isAlphaNum(out[end-1]) {
		end--
	}
	if start >= end {
		return ""
	}

	out = out[start:end]
	if len(out) > 63 {
		out = out[:63]
		for len(out) > 0 && !isAlphaNum(out[len(out)-1]) {
			out = out[:len(out)-1]
		}
		for len(out) > 0 && !isAlphaNum(out[0]) {
			out = out[1:]
		}
	}

	if len(out) == 0 {
		return ""
	}
	return string(out)
}

func isAlphaNum(r rune) bool {
	return (r >= 'a' && r <= 'z') ||
		(r >= 'A' && r <= 'Z') ||
		(r >= '0' && r <= '9')
}

type ResourceQuotaConfig struct {
	Name        string
	Namespace   string
	MaxCPU      string
	MaxMemory   string
	MaxPods     string
	MaxPVCs     string
	MaxStorage  string
	MaxServices string
}

func (c *Client) CreateResourceQuota(ctx context.Context, cfg ResourceQuotaConfig) error {
	hard := corev1.ResourceList{}

	if cfg.MaxCPU != "" {
		hard[corev1.ResourceLimitsCPU] = resource.MustParse(cfg.MaxCPU)
		hard[corev1.ResourceRequestsCPU] = resource.MustParse(cfg.MaxCPU)
	}
	if cfg.MaxMemory != "" {
		hard[corev1.ResourceLimitsMemory] = resource.MustParse(cfg.MaxMemory)
		hard[corev1.ResourceRequestsMemory] = resource.MustParse(cfg.MaxMemory)
	}
	if cfg.MaxPods != "" {
		hard[corev1.ResourcePods] = resource.MustParse(cfg.MaxPods)
	}
	if cfg.MaxPVCs != "" {
		hard[corev1.ResourcePersistentVolumeClaims] = resource.MustParse(cfg.MaxPVCs)
	}
	if cfg.MaxStorage != "" {
		hard[corev1.ResourceRequestsStorage] = resource.MustParse(cfg.MaxStorage)
	}
	if cfg.MaxServices != "" {
		hard[corev1.ResourceServices] = resource.MustParse(cfg.MaxServices)
	}

	quota := &corev1.ResourceQuota{
		ObjectMeta: metav1.ObjectMeta{
			Name:      cfg.Name,
			Namespace: cfg.Namespace,
			Labels: map[string]string{
				"managed-by": "urumi-provisioner",
			},
		},
		Spec: corev1.ResourceQuotaSpec{
			Hard: hard,
		},
	}

	existing, err := c.clientset.CoreV1().ResourceQuotas(cfg.Namespace).Get(ctx, cfg.Name, metav1.GetOptions{})
	if err == nil {
		existing.Spec.Hard = hard
		_, err = c.clientset.CoreV1().ResourceQuotas(cfg.Namespace).Update(ctx, existing, metav1.UpdateOptions{})
		if err != nil {
			return fmt.Errorf("failed to update resource quota %s: %w", cfg.Name, err)
		}
		return nil
	}
	if !errors.IsNotFound(err) {
		return fmt.Errorf("failed to check resource quota %s: %w", cfg.Name, err)
	}

	_, err = c.clientset.CoreV1().ResourceQuotas(cfg.Namespace).Create(ctx, quota, metav1.CreateOptions{})
	if err != nil {
		return fmt.Errorf("failed to create resource quota %s: %w", cfg.Name, err)
	}
	return nil
}

type LimitRangeConfig struct {
	Name              string
	Namespace         string
	DefaultCPURequest string
	DefaultCPULimit   string
	DefaultMemRequest string
	DefaultMemLimit   string
	MaxCPU            string
	MaxMemory         string
	MaxStoragePerPVC  string
}

func (c *Client) CreateLimitRange(ctx context.Context, cfg LimitRangeConfig) error {
	defaultReq := corev1.ResourceList{}
	defaultLim := corev1.ResourceList{}
	max := corev1.ResourceList{}

	if cfg.DefaultCPURequest != "" {
		defaultReq[corev1.ResourceCPU] = resource.MustParse(cfg.DefaultCPURequest)
	}
	if cfg.DefaultMemRequest != "" {
		defaultReq[corev1.ResourceMemory] = resource.MustParse(cfg.DefaultMemRequest)
	}
	if cfg.DefaultCPULimit != "" {
		defaultLim[corev1.ResourceCPU] = resource.MustParse(cfg.DefaultCPULimit)
	}
	if cfg.DefaultMemLimit != "" {
		defaultLim[corev1.ResourceMemory] = resource.MustParse(cfg.DefaultMemLimit)
	}
	if cfg.MaxCPU != "" {
		max[corev1.ResourceCPU] = resource.MustParse(cfg.MaxCPU)
	}
	if cfg.MaxMemory != "" {
		max[corev1.ResourceMemory] = resource.MustParse(cfg.MaxMemory)
	}

	limits := []corev1.LimitRangeItem{
		{
			Type:           corev1.LimitTypeContainer,
			Default:        defaultLim,
			DefaultRequest: defaultReq,
			Max:            max,
		},
	}

	if cfg.MaxStoragePerPVC != "" {
		limits = append(limits, corev1.LimitRangeItem{
			Type: corev1.LimitTypePersistentVolumeClaim,
			Max: corev1.ResourceList{
				corev1.ResourceStorage: resource.MustParse(cfg.MaxStoragePerPVC),
			},
		})
	}

	lr := &corev1.LimitRange{
		ObjectMeta: metav1.ObjectMeta{
			Name:      cfg.Name,
			Namespace: cfg.Namespace,
			Labels: map[string]string{
				"managed-by": "urumi-provisioner",
			},
		},
		Spec: corev1.LimitRangeSpec{
			Limits: limits,
		},
	}

	existing, err := c.clientset.CoreV1().LimitRanges(cfg.Namespace).Get(ctx, cfg.Name, metav1.GetOptions{})
	if err == nil {
		existing.Spec.Limits = limits
		_, err = c.clientset.CoreV1().LimitRanges(cfg.Namespace).Update(ctx, existing, metav1.UpdateOptions{})
		if err != nil {
			return fmt.Errorf("failed to update limit range %s: %w", cfg.Name, err)
		}
		return nil
	}
	if !errors.IsNotFound(err) {
		return fmt.Errorf("failed to check limit range %s: %w", cfg.Name, err)
	}

	_, err = c.clientset.CoreV1().LimitRanges(cfg.Namespace).Create(ctx, lr, metav1.CreateOptions{})
	if err != nil {
		return fmt.Errorf("failed to create limit range %s: %w", cfg.Name, err)
	}
	return nil
}

func (c *Client) DeleteNamespace(ctx context.Context, name string) error {
	err := c.clientset.CoreV1().Namespaces().Delete(ctx, name, metav1.DeleteOptions{})
	if err != nil {
		if errors.IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("failed to delete namespace %s: %w", name, err)
	}
	return nil
}

func (c *Client) WaitForNamespaceDeletion(ctx context.Context, name string, timeout time.Duration) error {
	timeoutCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	for {
		select {
		case <-timeoutCtx.Done():
			return fmt.Errorf("timeout waiting for namespace %s deletion", name)
		default:
			_, err := c.clientset.CoreV1().Namespaces().Get(ctx, name, metav1.GetOptions{})
			if errors.IsNotFound(err) {
				return nil
			}
			if err != nil {
				return fmt.Errorf("failed to check namespace %s: %w", name, err)
			}
			time.Sleep(2 * time.Second)
		}
	}
}

func (c *Client) WaitForPodCompletion(ctx context.Context, podName, namespace string) error {
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("timeout waiting for pod %s to complete", podName)
		default:
			pod, err := c.GetPod(ctx, podName, namespace)
			if err != nil {
				return fmt.Errorf("failed to get pod status: %w", err)
			}

			switch pod.Status.Phase {
			case corev1.PodSucceeded:
				return nil
			case corev1.PodFailed:
				return fmt.Errorf("pod failed with reason: %s", pod.Status.Reason)
			case corev1.PodPending, corev1.PodRunning:
				time.Sleep(5 * time.Second)
			default:
				return fmt.Errorf("pod in unexpected phase: %s", pod.Status.Phase)
			}
		}
	}
}

func (c *Client) ScaleDeployment(ctx context.Context, deploymentName, namespace string, replicas int32) error {
	if namespace == "" {
		namespace = c.namespace
	}

	deployment, err := c.clientset.AppsV1().Deployments(namespace).Get(ctx, deploymentName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("failed to get deployment: %w", err)
	}

	deployment.Spec.Replicas = &replicas

	_, err = c.clientset.AppsV1().Deployments(namespace).Update(ctx, deployment, metav1.UpdateOptions{})
	if err != nil {
		return fmt.Errorf("failed to update deployment replicas: %w", err)
	}

	return nil
}

func (c *Client) WaitForDeploymentScale(ctx context.Context, deploymentName, namespace string, desiredReplicas int32, timeout time.Duration) error {
	if namespace == "" {
		namespace = c.namespace
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	for {
		select {
		case <-timeoutCtx.Done():
			return fmt.Errorf("timeout waiting for deployment %s to scale to %d replicas", deploymentName, desiredReplicas)
		default:
			deployment, err := c.clientset.AppsV1().Deployments(namespace).Get(ctx, deploymentName, metav1.GetOptions{})
			if err != nil {
				return fmt.Errorf("failed to get deployment: %w", err)
			}

			if deployment.Status.ReadyReplicas == desiredReplicas {
				return nil
			}

			time.Sleep(5 * time.Second)
		}
	}
}

func (c *Client) NamespaceExists(ctx context.Context, name string) (bool, error) {
	_, err := c.clientset.CoreV1().Namespaces().Get(ctx, name, metav1.GetOptions{})
	if err == nil {
		return true, nil
	}
	if errors.IsNotFound(err) {
		return false, nil
	}
	return false, fmt.Errorf("failed to check namespace %s: %w", name, err)
}
