// NOTE: THIS IS A PACKAGE THAT I HAVE DIRECTLY COPIED FROM ANOTHER BACKEND THAT I HAVE BUILT, SO IT MAY HAVE SOME FUNCTIONS WHICH ARE NOT USED IN THIS PROJECT.
package k8shelper

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"time"

	"github.com/MelloB1989/karma/config"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/tools/remotecommand"
)

// Client wraps the Kubernetes client with helper methods
type Client struct {
	clientset     *kubernetes.Clientset
	dynamicClient dynamic.Interface
	namespace     string
	config        *rest.Config
}

// PodConfig holds configuration for creating a pod
type PodConfig struct {
	Name             string
	Image            string
	Namespace        string
	EnvVars          map[string]string
	Labels           map[string]string
	RestartPolicy    corev1.RestartPolicy
	Resources        *corev1.ResourceRequirements
	ImagePullSecrets []string
	Ports            []ContainerPort
	Entrypoint       []string
	AvoidPullCreds   bool
}

// ContainerPort represents a port exposed by the container
type ContainerPort struct {
	Name          string
	ContainerPort int32
	Protocol      corev1.Protocol
}

// ServiceConfig holds configuration for creating a service
type ServiceConfig struct {
	Name        string
	Namespace   string
	Selector    map[string]string
	Ports       []ServicePort
	ServiceType corev1.ServiceType
	Labels      map[string]string
}

// ServicePort represents a port mapping for a service
type ServicePort struct {
	Name       string
	Protocol   corev1.Protocol
	Port       int32
	TargetPort int32
}

// IngressConfig holds configuration for creating an ingress
type IngressConfig struct {
	Name        string
	Namespace   string
	Host        string
	ServiceName string
	ServicePort int32
	Path        string
	PathType    string
	TLSSecret   string
	Labels      map[string]string
	Annotations map[string]string
}

// DeploymentConfig holds configuration for creating a deployment
type DeploymentConfig struct {
	Name             string
	Image            string
	Namespace        string
	Replicas         int32
	EnvVars          map[string]string
	Labels           map[string]string
	Resources        *corev1.ResourceRequirements
	ImagePullSecrets []string
	Ports            []ContainerPort
	Entrypoint       []string
	AvoidPullCreds   bool
}

// PVCConfig holds configuration for creating a PersistentVolumeClaim
type PVCConfig struct {
	Name             string
	Namespace        string
	StorageClassName string
	AccessModes      []corev1.PersistentVolumeAccessMode
	StorageSize      string
	Labels           map[string]string
}

// VolumeConfig represents a volume configuration for pods/deployments
type VolumeConfig struct {
	Name              string
	Type              string               // "pvc", "emptyDir", "hostPath", "configMap", "secret"
	PVCName           string               // for PVC type
	EmptyDirMedium    corev1.StorageMedium // for emptyDir type
	EmptyDirSizeLimit string               // for emptyDir type
	HostPath          string               // for hostPath type
	ConfigMapName     string               // for configMap type
	SecretName        string               // for secret type
}

// VolumeMountConfig represents a volume mount configuration
type VolumeMountConfig struct {
	Name      string
	MountPath string
	ReadOnly  bool
}

// SecurityContextConfig represents security context configuration
type SecurityContextConfig struct {
	Capabilities []string // capabilities to add
	RunAsUser    *int64
	RunAsGroup   *int64
	RunAsNonRoot *bool
}

// NewClient creates a new Kubernetes helper client
func NewClient(kubeconfigPath string, defaultNamespace string) (*Client, error) {
	var restConfig *rest.Config
	var err error

	// First, check for token-based auth from environment variables
	apiServer := config.GetEnvRaw("K8S_API_SERVER")
	token := config.GetEnvRaw("K8S_TOKEN")

	if apiServer != "" && token != "" {
		// Use token-based authentication
		restConfig = &rest.Config{
			Host:        apiServer,
			BearerToken: token,
		}
		restConfig.TLSClientConfig.Insecure = true
		restConfig.TLSClientConfig.CAData = nil
		restConfig.TLSClientConfig.CAFile = ""
	} else if kubeconfigPath != "" {
		// Use explicitly provided kubeconfig file
		restConfig, err = clientcmd.BuildConfigFromFlags("", kubeconfigPath)
		if err != nil {
			return nil, fmt.Errorf("failed to build config from kubeconfig %s: %w", kubeconfigPath, err)
		}
	} else {
		// Try in-cluster config first
		restConfig, err = rest.InClusterConfig()
		if err != nil {
			// Not in cluster, try default kubeconfig locations
			loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
			configOverrides := &clientcmd.ConfigOverrides{}
			kubeConfig := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loadingRules, configOverrides)

			restConfig, err = kubeConfig.ClientConfig()
			if err != nil {
				return nil, fmt.Errorf("failed to create k8s client: no valid config found (not in-cluster and no kubeconfig available): %w", err)
			}

			// If namespace not provided, try to get it from kubeconfig context
			if defaultNamespace == "" {
				ns, _, nsErr := kubeConfig.Namespace()
				if nsErr == nil && ns != "" {
					defaultNamespace = ns
				}
			}
		}
	}

	clientset, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create clientset: %w", err)
	}

	dynamicClient, err := dynamic.NewForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create dynamic client: %w", err)
	}

	if defaultNamespace == "" {
		defaultNamespace = "default"
	}

	return &Client{
		clientset:     clientset,
		dynamicClient: dynamicClient,
		namespace:     defaultNamespace,
		config:        restConfig,
	}, nil
}

// NewClientWithToken creates a client using a bearer token
// func NewClientWithToken(apiServer, token string, defaultNamespace string) (*Client, error) {
// 	config := &rest.Config{
// 		Host:        apiServer,
// 		BearerToken: token,
// 	}

// 	config.TLSClientConfig.Insecure = true
// 	config.TLSClientConfig.CAData = nil
// 	config.TLSClientConfig.CAFile = ""

// 	clientset, err := kubernetes.NewForConfig(config)
// 	if err != nil {
// 		return nil, fmt.Errorf("failed to create clientset: %w", err)
// 	}

// 	dynamicClient, err := dynamic.NewForConfig(config)
// 	if err != nil {
// 		return nil, fmt.Errorf("failed to create dynamic client: %w", err)
// 	}

// 	if defaultNamespace == "" {
// 		defaultNamespace = "default"
// 	}

// 	return &Client{
// 		clientset:     clientset,
// 		dynamicClient: dynamicClient,
// 		namespace:     defaultNamespace,
// 		config:        config,
// 	}, nil
// }

// StartPod creates and starts a new pod with the given configuration
func (c *Client) StartPod(ctx context.Context, config PodConfig) (*corev1.Pod, error) {
	if config.Namespace == "" {
		config.Namespace = c.namespace
	}

	// Convert env vars map to []corev1.EnvVar
	var envVars []corev1.EnvVar
	for key, value := range config.EnvVars {
		envVars = append(envVars, corev1.EnvVar{
			Name:  key,
			Value: value,
		})
	}

	// Convert container ports
	var containerPorts []corev1.ContainerPort
	for _, port := range config.Ports {
		containerPorts = append(containerPorts, corev1.ContainerPort{
			Name:          port.Name,
			ContainerPort: port.ContainerPort,
			Protocol:      port.Protocol,
		})
	}

	// Set default restart policy if not specified
	if config.RestartPolicy == "" {
		config.RestartPolicy = corev1.RestartPolicyNever
	}

	// Set default labels if not provided
	if config.Labels == nil {
		config.Labels = make(map[string]string)
	}
	config.Labels["managed-by"] = "k8s-helper"

	// Set default image pull secrets if not provided
	var imagePullSecrets []corev1.LocalObjectReference
	if len(config.ImagePullSecrets) == 0 {
		// Add regcred by default
		if !config.AvoidPullCreds {
			imagePullSecrets = append(imagePullSecrets, corev1.LocalObjectReference{
				Name: "regcred",
			})
		}
	} else {
		for _, secret := range config.ImagePullSecrets {
			imagePullSecrets = append(imagePullSecrets, corev1.LocalObjectReference{
				Name: secret,
			})
		}
	}

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      config.Name,
			Namespace: config.Namespace,
			Labels:    config.Labels,
		},
		Spec: corev1.PodSpec{
			RestartPolicy:    config.RestartPolicy,
			ImagePullSecrets: imagePullSecrets,
			Containers: []corev1.Container{
				{
					Name:    config.Name,
					Image:   config.Image,
					Env:     envVars,
					Ports:   containerPorts,
					Command: config.Entrypoint,
				},
			},
		},
	}

	// Add resource requirements if specified
	if config.Resources != nil {
		pod.Spec.Containers[0].Resources = *config.Resources
	}

	createdPod, err := c.clientset.CoreV1().Pods(config.Namespace).Create(ctx, pod, metav1.CreateOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to create pod %s: %w", config.Name, err)
	}

	return createdPod, nil
}

// StartPodAdvanced creates a pod with advanced features like volumes, volume mounts, and security context
func (c *Client) StartPodAdvanced(ctx context.Context, config PodConfig, volumes []VolumeConfig, volumeMounts []VolumeMountConfig, securityContext *SecurityContextConfig) (*corev1.Pod, error) {
	if config.Namespace == "" {
		config.Namespace = c.namespace
	}

	// Convert env vars map to []corev1.EnvVar
	var envVars []corev1.EnvVar
	for key, value := range config.EnvVars {
		envVars = append(envVars, corev1.EnvVar{
			Name:  key,
			Value: value,
		})
	}

	// Convert container ports
	var containerPorts []corev1.ContainerPort
	for _, port := range config.Ports {
		containerPorts = append(containerPorts, corev1.ContainerPort{
			Name:          port.Name,
			ContainerPort: port.ContainerPort,
			Protocol:      port.Protocol,
		})
	}

	// Convert volume mounts
	var podVolumeMounts []corev1.VolumeMount
	for _, vm := range volumeMounts {
		podVolumeMounts = append(podVolumeMounts, corev1.VolumeMount{
			Name:      vm.Name,
			MountPath: vm.MountPath,
			ReadOnly:  vm.ReadOnly,
		})
	}

	// Convert volumes
	var podVolumes []corev1.Volume
	for _, vol := range volumes {
		volume := corev1.Volume{Name: vol.Name}

		switch vol.Type {
		case "pvc":
			volume.VolumeSource = corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: vol.PVCName,
				},
			}
		case "emptyDir":
			emptyDir := &corev1.EmptyDirVolumeSource{}
			if vol.EmptyDirMedium != "" {
				emptyDir.Medium = vol.EmptyDirMedium
			}
			if vol.EmptyDirSizeLimit != "" {
				emptyDir.SizeLimit = parseQuantity(vol.EmptyDirSizeLimit)
			}
			volume.VolumeSource = corev1.VolumeSource{EmptyDir: emptyDir}
		case "hostPath":
			volume.VolumeSource = corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: vol.HostPath,
				},
			}
		case "configMap":
			volume.VolumeSource = corev1.VolumeSource{
				ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{
						Name: vol.ConfigMapName,
					},
				},
			}
		case "secret":
			volume.VolumeSource = corev1.VolumeSource{
				Secret: &corev1.SecretVolumeSource{
					SecretName: vol.SecretName,
				},
			}
		}

		podVolumes = append(podVolumes, volume)
	}

	// Set default restart policy if not specified
	if config.RestartPolicy == "" {
		config.RestartPolicy = corev1.RestartPolicyNever
	}

	// Set default labels if not provided
	if config.Labels == nil {
		config.Labels = make(map[string]string)
	}
	config.Labels["managed-by"] = "k8s-helper"

	// Set default image pull secrets if not provided
	var imagePullSecrets []corev1.LocalObjectReference
	if len(config.ImagePullSecrets) == 0 {
		// Add regcred by default
		if !config.AvoidPullCreds {
			imagePullSecrets = append(imagePullSecrets, corev1.LocalObjectReference{
				Name: "regcred",
			})
		}
	} else {
		for _, secret := range config.ImagePullSecrets {
			imagePullSecrets = append(imagePullSecrets, corev1.LocalObjectReference{
				Name: secret,
			})
		}
	}

	// Create container
	container := corev1.Container{
		Name:         config.Name,
		Image:        config.Image,
		Env:          envVars,
		Ports:        containerPorts,
		Command:      config.Entrypoint,
		VolumeMounts: podVolumeMounts,
	}

	// Add resource requirements if specified
	if config.Resources != nil {
		container.Resources = *config.Resources
	}

	// Add security context if specified
	if securityContext != nil {
		container.SecurityContext = &corev1.SecurityContext{}

		if len(securityContext.Capabilities) > 0 {
			container.SecurityContext.Capabilities = &corev1.Capabilities{
				Add: []corev1.Capability{},
			}
			for _, cap := range securityContext.Capabilities {
				container.SecurityContext.Capabilities.Add = append(
					container.SecurityContext.Capabilities.Add,
					corev1.Capability(cap),
				)
			}
		}

		if securityContext.RunAsUser != nil {
			container.SecurityContext.RunAsUser = securityContext.RunAsUser
		}

		if securityContext.RunAsGroup != nil {
			container.SecurityContext.RunAsGroup = securityContext.RunAsGroup
		}

		if securityContext.RunAsNonRoot != nil {
			container.SecurityContext.RunAsNonRoot = securityContext.RunAsNonRoot
		}
	}

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      config.Name,
			Namespace: config.Namespace,
			Labels:    config.Labels,
		},
		Spec: corev1.PodSpec{
			RestartPolicy:    config.RestartPolicy,
			ImagePullSecrets: imagePullSecrets,
			Containers:       []corev1.Container{container},
			Volumes:          podVolumes,
		},
	}

	createdPod, err := c.clientset.CoreV1().Pods(config.Namespace).Create(ctx, pod, metav1.CreateOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to create pod %s: %w", config.Name, err)
	}

	return createdPod, nil
}

// StopPod deletes a pod by name
func (c *Client) StopPod(ctx context.Context, podName, namespace string) error {
	if namespace == "" {
		namespace = c.namespace
	}

	err := c.clientset.CoreV1().Pods(namespace).Delete(ctx, podName, metav1.DeleteOptions{})
	if err != nil {
		return fmt.Errorf("failed to delete pod %s: %w", podName, err)
	}

	return nil
}

// GetPod retrieves a pod by name
func (c *Client) GetPod(ctx context.Context, podName, namespace string) (*corev1.Pod, error) {
	if namespace == "" {
		namespace = c.namespace
	}

	pod, err := c.clientset.CoreV1().Pods(namespace).Get(ctx, podName, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get pod %s: %w", podName, err)
	}

	return pod, nil
}

// ListPods lists all pods in the specified namespace with optional label selector
func (c *Client) ListPods(ctx context.Context, namespace string, labelSelector string) (*corev1.PodList, error) {
	if namespace == "" {
		namespace = c.namespace
	}

	listOptions := metav1.ListOptions{}
	if labelSelector != "" {
		listOptions.LabelSelector = labelSelector
	}

	pods, err := c.clientset.CoreV1().Pods(namespace).List(ctx, listOptions)
	if err != nil {
		return nil, fmt.Errorf("failed to list pods: %w", err)
	}

	return pods, nil
}

// WaitForPodReady waits for a pod to be in Ready state
func (c *Client) WaitForPodReady(ctx context.Context, podName, namespace string, timeout time.Duration) error {
	timeoutCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	for {
		select {
		case <-timeoutCtx.Done():
			return fmt.Errorf("timeout waiting for pod %s to be ready", podName)
		default:
			pod, err := c.GetPod(ctx, podName, namespace)
			if err != nil {
				if errors.IsNotFound(err) {
					fmt.Printf("Pod %s not found, waiting...\n", podName)
					time.Sleep(2 * time.Second)
					continue
				}
				return fmt.Errorf("failed to get pod status: %w", err)
			}

			switch pod.Status.Phase {
			case corev1.PodRunning:
				// Check if all containers are ready
				for _, condition := range pod.Status.Conditions {
					if condition.Type == corev1.PodReady && condition.Status == corev1.ConditionTrue {
						return nil
					}
				}
				// Continue waiting if not ready
				time.Sleep(5 * time.Second)
			case corev1.PodFailed:
				return fmt.Errorf("pod failed with reason: %s", pod.Status.Reason)
			case corev1.PodPending:
				// Continue waiting
				time.Sleep(5 * time.Second)
			default:
				return fmt.Errorf("pod in unexpected phase: %s", pod.Status.Phase)
			}
		}
	}
}

// WaitForPodTermination waits for a pod to be terminated/deleted
func (c *Client) WaitForPodTermination(ctx context.Context, podName, namespace string, timeout time.Duration) error {
	if namespace == "" {
		namespace = c.namespace
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("timeout waiting for pod %s to terminate", podName)
		default:
			_, err := c.GetPod(ctx, podName, namespace)
			if err != nil {
				// Pod not found, meaning it's been deleted
				return nil
			}

			time.Sleep(2 * time.Second)
		}
	}
}

// GetPodLogs retrieves logs from a pod
func (c *Client) GetPodLogs(ctx context.Context, podName, namespace string) (string, error) {
	if namespace == "" {
		namespace = c.namespace
	}

	req := c.clientset.CoreV1().Pods(namespace).GetLogs(podName, &corev1.PodLogOptions{})
	logs, err := req.Stream(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get logs for pod %s: %w", podName, err)
	}
	defer logs.Close()

	buf := make([]byte, 2000)
	numBytes, err := logs.Read(buf)
	if err != nil {
		return "", fmt.Errorf("failed to read logs: %w", err)
	}

	return string(buf[:numBytes]), nil
}

// DeletePod deletes a pod by name
func (c *Client) DeletePod(ctx context.Context, podName, namespace string) error {
	if namespace == "" {
		namespace = c.namespace
	}

	err := c.clientset.CoreV1().Pods(namespace).Delete(ctx, podName, metav1.DeleteOptions{})
	if err != nil {
		return fmt.Errorf("failed to delete pod %s: %w", podName, err)
	}

	return nil
}

// GetPodsByLabel retrieves pods by label selector
func (c *Client) GetPodsByLabel(ctx context.Context, namespace string, labelSelector string) (*corev1.PodList, error) {
	if namespace == "" {
		namespace = c.namespace
	}

	listOptions := metav1.ListOptions{}
	if labelSelector != "" {
		listOptions.LabelSelector = labelSelector
	}

	pods, err := c.clientset.CoreV1().Pods(namespace).List(ctx, listOptions)
	if err != nil {
		return nil, fmt.Errorf("failed to get pods by label selector '%s': %w", labelSelector, err)
	}

	return pods, nil
}

// CreateService creates a new service with the given configuration
func (c *Client) CreateService(ctx context.Context, config ServiceConfig) (*corev1.Service, error) {
	if config.Namespace == "" {
		config.Namespace = c.namespace
	}

	// Convert service ports
	var servicePorts []corev1.ServicePort
	for _, port := range config.Ports {
		servicePorts = append(servicePorts, corev1.ServicePort{
			Name:       port.Name,
			Protocol:   port.Protocol,
			Port:       port.Port,
			TargetPort: intstr.FromInt(int(port.TargetPort)),
		})
	}

	// Set default service type if not specified
	if config.ServiceType == "" {
		config.ServiceType = corev1.ServiceTypeClusterIP
	}

	// Set default labels if not provided
	if config.Labels == nil {
		config.Labels = make(map[string]string)
	}
	config.Labels["managed-by"] = "k8s-helper"

	service := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      config.Name,
			Namespace: config.Namespace,
			Labels:    config.Labels,
		},
		Spec: corev1.ServiceSpec{
			Selector: config.Selector,
			Ports:    servicePorts,
			Type:     config.ServiceType,
		},
	}

	createdService, err := c.clientset.CoreV1().Services(config.Namespace).Create(ctx, service, metav1.CreateOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to create service %s: %w", config.Name, err)
	}

	return createdService, nil
}

// UpdateService updates an existing service
func (c *Client) UpdateService(ctx context.Context, config ServiceConfig) (*corev1.Service, error) {
	if config.Namespace == "" {
		config.Namespace = c.namespace
	}

	// Convert service ports
	var servicePorts []corev1.ServicePort
	for _, port := range config.Ports {
		servicePorts = append(servicePorts, corev1.ServicePort{
			Name:       port.Name,
			Protocol:   port.Protocol,
			Port:       port.Port,
			TargetPort: intstr.FromInt(int(port.TargetPort)),
		})
	}

	// Set default service type if not specified
	if config.ServiceType == "" {
		config.ServiceType = corev1.ServiceTypeClusterIP
	}

	// Set default labels if not provided
	if config.Labels == nil {
		config.Labels = make(map[string]string)
	}
	config.Labels["managed-by"] = "k8s-helper"

	service := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      config.Name,
			Namespace: config.Namespace,
			Labels:    config.Labels,
		},
		Spec: corev1.ServiceSpec{
			Selector: config.Selector,
			Ports:    servicePorts,
			Type:     config.ServiceType,
		},
	}

	updatedService, err := c.clientset.CoreV1().Services(config.Namespace).Update(ctx, service, metav1.UpdateOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to update service %s: %w", config.Name, err)
	}

	return updatedService, nil
}

// CreateOrUpdateService creates a service if it doesn't exist, or updates it if it does
func (c *Client) CreateOrUpdateService(ctx context.Context, config ServiceConfig) (*corev1.Service, error) {
	if config.Namespace == "" {
		config.Namespace = c.namespace
	}

	// Try to get existing service
	existing, err := c.GetService(ctx, config.Name, config.Namespace)
	if err == nil && existing != nil {
		// Service exists, update it
		return c.UpdateService(ctx, config)
	}

	// Check if it's a "not found" error, if so create
	if errors.IsNotFound(err) {
		return c.CreateService(ctx, config)
	}

	// For other errors from GetService, try to create anyway
	return c.CreateService(ctx, config)
}

// DeleteService deletes a service by name
func (c *Client) DeleteService(ctx context.Context, serviceName, namespace string) error {
	if namespace == "" {
		namespace = c.namespace
	}

	err := c.clientset.CoreV1().Services(namespace).Delete(ctx, serviceName, metav1.DeleteOptions{})
	if err != nil {
		return fmt.Errorf("failed to delete service %s: %w", serviceName, err)
	}

	return nil
}

// GetService retrieves a service by name
func (c *Client) GetService(ctx context.Context, serviceName, namespace string) (*corev1.Service, error) {
	if namespace == "" {
		namespace = c.namespace
	}

	service, err := c.clientset.CoreV1().Services(namespace).Get(ctx, serviceName, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get service %s: %w", serviceName, err)
	}

	return service, nil
}

// CreateIngress creates a new ingress with the given configuration
func (c *Client) CreateIngress(ctx context.Context, config IngressConfig) (*networkingv1.Ingress, error) {
	if config.Namespace == "" {
		config.Namespace = c.namespace
	}

	// Set default path type if not specified
	pathType := networkingv1.PathTypePrefix
	if config.PathType != "" {
		switch config.PathType {
		case "Exact":
			pathType = networkingv1.PathTypeExact
		case "ImplementationSpecific":
			pathType = networkingv1.PathTypeImplementationSpecific
		}
	}

	// Set default path if not specified
	if config.Path == "" {
		config.Path = "/"
	}

	// Set default annotations for nginx ingress
	if config.Annotations == nil {
		config.Annotations = make(map[string]string)
	}
	if _, exists := config.Annotations["kubernetes.io/ingress.class"]; !exists {
		config.Annotations["kubernetes.io/ingress.class"] = "nginx"
	}
	if _, exists := config.Annotations["nginx.ingress.kubernetes.io/ssl-redirect"]; !exists {
		config.Annotations["nginx.ingress.kubernetes.io/ssl-redirect"] = "true"
	}
	if _, exists := config.Annotations["nginx.ingress.kubernetes.io/proxy-body-size"]; !exists {
		config.Annotations["nginx.ingress.kubernetes.io/proxy-body-size"] = "900m"
	}

	// Set default labels if not provided
	if config.Labels == nil {
		config.Labels = make(map[string]string)
	}
	config.Labels["managed-by"] = "k8s-helper"

	// Set default TLS secret if not specified
	if config.TLSSecret == "" {
		config.TLSSecret = "wildcard-cert"
	}

	ingress := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{
			Name:        config.Name,
			Namespace:   config.Namespace,
			Labels:      config.Labels,
			Annotations: config.Annotations,
		},
		Spec: networkingv1.IngressSpec{
			TLS: []networkingv1.IngressTLS{
				{
					Hosts:      []string{config.Host},
					SecretName: config.TLSSecret,
				},
			},
			Rules: []networkingv1.IngressRule{
				{
					Host: config.Host,
					IngressRuleValue: networkingv1.IngressRuleValue{
						HTTP: &networkingv1.HTTPIngressRuleValue{
							Paths: []networkingv1.HTTPIngressPath{
								{
									Path:     config.Path,
									PathType: &pathType,
									Backend: networkingv1.IngressBackend{
										Service: &networkingv1.IngressServiceBackend{
											Name: config.ServiceName,
											Port: networkingv1.ServiceBackendPort{
												Number: config.ServicePort,
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	createdIngress, err := c.clientset.NetworkingV1().Ingresses(config.Namespace).Create(ctx, ingress, metav1.CreateOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to create ingress %s: %w", config.Name, err)
	}

	return createdIngress, nil
}

// DeleteIngress deletes an ingress by name
func (c *Client) DeleteIngress(ctx context.Context, ingressName, namespace string) error {
	if namespace == "" {
		namespace = c.namespace
	}

	err := c.clientset.NetworkingV1().Ingresses(namespace).Delete(ctx, ingressName, metav1.DeleteOptions{})
	if err != nil {
		return fmt.Errorf("failed to delete ingress %s: %w", ingressName, err)
	}

	return nil
}

// GetIngress retrieves an ingress by name
func (c *Client) GetIngress(ctx context.Context, ingressName, namespace string) (*networkingv1.Ingress, error) {
	if namespace == "" {
		namespace = c.namespace
	}

	ingress, err := c.clientset.NetworkingV1().Ingresses(namespace).Get(ctx, ingressName, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get ingress %s: %w", ingressName, err)
	}

	return ingress, nil
}

// CreateDeployment creates a deployment (better than pods for production use)
func (c *Client) CreateDeployment(ctx context.Context, config DeploymentConfig) (*appsv1.Deployment, error) {
	if config.Namespace == "" {
		config.Namespace = c.namespace
	}

	// Convert env vars map to []corev1.EnvVar
	var envVars []corev1.EnvVar
	for key, value := range config.EnvVars {
		envVars = append(envVars, corev1.EnvVar{
			Name:  key,
			Value: value,
		})
	}

	// Convert container ports
	var containerPorts []corev1.ContainerPort
	for _, port := range config.Ports {
		containerPorts = append(containerPorts, corev1.ContainerPort{
			Name:          port.Name,
			ContainerPort: port.ContainerPort,
			Protocol:      port.Protocol,
		})
	}

	// Set default replicas if not specified
	if config.Replicas == 0 {
		config.Replicas = 1
	}

	// Set default labels if not provided
	if config.Labels == nil {
		config.Labels = make(map[string]string)
	}
	config.Labels["managed-by"] = "k8s-helper"
	config.Labels["app"] = config.Name

	// Set default image pull secrets if not provided
	var imagePullSecrets []corev1.LocalObjectReference
	if len(config.ImagePullSecrets) == 0 {
		// Add regcred by default
		if !config.AvoidPullCreds {
			imagePullSecrets = append(imagePullSecrets, corev1.LocalObjectReference{
				Name: "regcred",
			})
		}
	} else {
		for _, secret := range config.ImagePullSecrets {
			imagePullSecrets = append(imagePullSecrets, corev1.LocalObjectReference{
				Name: secret,
			})
		}
	}

	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      config.Name,
			Namespace: config.Namespace,
			Labels:    config.Labels,
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &config.Replicas,
			Selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app": config.Name,
				},
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						"app": config.Name,
					},
				},
				Spec: corev1.PodSpec{
					ImagePullSecrets: imagePullSecrets,
					Containers: []corev1.Container{
						{
							Name:    config.Name,
							Image:   config.Image,
							Env:     envVars,
							Ports:   containerPorts,
							Command: config.Entrypoint,
						},
					},
				},
			},
		},
	}

	// Add resource requirements if specified
	if config.Resources != nil {
		deployment.Spec.Template.Spec.Containers[0].Resources = *config.Resources
	}

	createdDeployment, err := c.clientset.AppsV1().Deployments(config.Namespace).Create(ctx, deployment, metav1.CreateOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to create deployment %s: %w", config.Name, err)
	}

	return createdDeployment, nil
}

// CopyFileFromPod copies a file from a pod to the local filesystem
func (c *Client) CopyFileFromPod(ctx context.Context, podName, namespace, srcPath, destPath string) error {
	// Use cat command to read the file content
	command := []string{"cat", srcPath}

	req := c.clientset.CoreV1().RESTClient().Post().
		Resource("pods").
		Name(podName).
		Namespace(namespace).
		SubResource("exec")

	req.VersionedParams(&corev1.PodExecOptions{
		Command: command,
		Stdout:  true,
		Stderr:  true,
	}, scheme.ParameterCodec)

	exec, err := remotecommand.NewSPDYExecutor(c.config, "POST", req.URL())
	if err != nil {
		return fmt.Errorf("failed to create executor: %w", err)
	}

	// Create destination file
	destFile, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("failed to create destination file: %w", err)
	}
	defer destFile.Close()

	var stderr bytes.Buffer
	err = exec.StreamWithContext(ctx, remotecommand.StreamOptions{
		Stdout: destFile,
		Stderr: &stderr,
	})

	if err != nil {
		return fmt.Errorf("failed to copy file from pod: %w, stderr: %s", err, stderr.String())
	}

	if stderr.Len() > 0 {
		return fmt.Errorf("error reading file from pod: %s", stderr.String())
	}

	return nil
}

// ExecuteCommandInPod executes a command in a pod and returns the output
func (c *Client) ExecuteCommandInPod(ctx context.Context, podName, namespace string, command []string) (string, error) {
	req := c.clientset.CoreV1().RESTClient().Post().
		Resource("pods").
		Name(podName).
		Namespace(namespace).
		SubResource("exec")

	req.VersionedParams(&corev1.PodExecOptions{
		Command: command,
		Stdout:  true,
		Stderr:  true,
	}, scheme.ParameterCodec)

	exec, err := remotecommand.NewSPDYExecutor(c.config, "POST", req.URL())
	if err != nil {
		return "", fmt.Errorf("failed to create executor: %w", err)
	}

	var stdout, stderr bytes.Buffer
	err = exec.StreamWithContext(ctx, remotecommand.StreamOptions{
		Stdout: &stdout,
		Stderr: &stderr,
	})

	if err != nil {
		return "", fmt.Errorf("failed to execute command in pod: %w, stderr: %s", err, stderr.String())
	}

	return stdout.String(), nil
}

// DeleteDeployment deletes a deployment by name
func (c *Client) DeleteDeployment(ctx context.Context, deploymentName, namespace string) error {
	if namespace == "" {
		namespace = c.namespace
	}

	err := c.clientset.AppsV1().Deployments(namespace).Delete(ctx, deploymentName, metav1.DeleteOptions{})
	if err != nil {
		return fmt.Errorf("failed to delete deployment %s: %w", deploymentName, err)
	}

	return nil
}

// GetDeployment retrieves a deployment by name
func (c *Client) GetDeployment(ctx context.Context, deploymentName, namespace string) (*appsv1.Deployment, error) {
	if namespace == "" {
		namespace = c.namespace
	}

	deployment, err := c.clientset.AppsV1().Deployments(namespace).Get(ctx, deploymentName, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get deployment %s: %w", deploymentName, err)
	}

	return deployment, nil
}

// isPodReady checks if a pod is in ready state
func isPodReady(pod *corev1.Pod) bool {
	for _, condition := range pod.Status.Conditions {
		if condition.Type == corev1.PodReady && condition.Status == corev1.ConditionTrue {
			return true
		}
	}
	return false
}

// CreateFullStack creates a deployment, service, and ingress in one call
func (c *Client) CreateFullStack(ctx context.Context, deploymentConfig DeploymentConfig, serviceConfig ServiceConfig, ingressConfig IngressConfig) error {
	// Create deployment
	_, err := c.CreateDeployment(ctx, deploymentConfig)
	if err != nil {
		return fmt.Errorf("failed to create deployment: %w", err)
	}

	// Create service
	_, err = c.CreateService(ctx, serviceConfig)
	if err != nil {
		// Cleanup deployment if service creation fails
		c.DeleteDeployment(ctx, deploymentConfig.Name, deploymentConfig.Namespace)
		return fmt.Errorf("failed to create service: %w", err)
	}

	// Create ingress
	_, err = c.CreateIngress(ctx, ingressConfig)
	if err != nil {
		// Cleanup deployment and service if ingress creation fails
		c.DeleteService(ctx, serviceConfig.Name, serviceConfig.Namespace)
		c.DeleteDeployment(ctx, deploymentConfig.Name, deploymentConfig.Namespace)
		return fmt.Errorf("failed to create ingress: %w", err)
	}

	return nil
}

// DeleteFullStack deletes deployment, service, and ingress
func (c *Client) DeleteFullStack(ctx context.Context, name, namespace string) error {
	if namespace == "" {
		namespace = c.namespace
	}

	// Delete ingress first
	err := c.DeleteIngress(ctx, name+"-ingress", namespace)
	if err != nil {
		fmt.Printf("Warning: failed to delete ingress: %v\n", err)
	}

	// Delete service
	err = c.DeleteService(ctx, name, namespace)
	if err != nil {
		fmt.Printf("Warning: failed to delete service: %v\n", err)
	}

	// Delete deployment
	err = c.DeleteDeployment(ctx, name, namespace)
	if err != nil {
		fmt.Printf("Warning: failed to delete deployment: %v\n", err)
	}

	return nil
}

// Helper function to create resource requirements
func NewResourceRequirements(cpuRequest, memoryRequest, cpuLimit, memoryLimit string) *corev1.ResourceRequirements {
	resources := &corev1.ResourceRequirements{
		Requests: make(corev1.ResourceList),
		Limits:   make(corev1.ResourceList),
	}

	if cpuRequest != "" {
		resources.Requests[corev1.ResourceCPU] = *parseQuantity(cpuRequest)
	}
	if memoryRequest != "" {
		resources.Requests[corev1.ResourceMemory] = *parseQuantity(memoryRequest)
	}
	if cpuLimit != "" {
		resources.Limits[corev1.ResourceCPU] = *parseQuantity(cpuLimit)
	}
	if memoryLimit != "" {
		resources.Limits[corev1.ResourceMemory] = *parseQuantity(memoryLimit)
	}

	return resources
}

func parseQuantity(s string) *resource.Quantity {
	q, _ := resource.ParseQuantity(s)
	return &q
}

// CreatePVC creates a PersistentVolumeClaim
func (c *Client) CreatePVC(ctx context.Context, config PVCConfig) (*corev1.PersistentVolumeClaim, error) {
	if config.Namespace == "" {
		config.Namespace = c.namespace
	}

	// Set default access modes if not specified
	if len(config.AccessModes) == 0 {
		config.AccessModes = []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}
	}

	// Set default labels if not provided
	if config.Labels == nil {
		config.Labels = make(map[string]string)
	}
	config.Labels["managed-by"] = "k8s-helper"

	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name:      config.Name,
			Namespace: config.Namespace,
			Labels:    config.Labels,
		},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes: config.AccessModes,
			Resources: corev1.VolumeResourceRequirements{
				Requests: corev1.ResourceList{
					corev1.ResourceStorage: *parseQuantity(config.StorageSize),
				},
			},
		},
	}

	if config.StorageClassName != "" {
		pvc.Spec.StorageClassName = &config.StorageClassName
	}

	createdPVC, err := c.clientset.CoreV1().PersistentVolumeClaims(config.Namespace).Create(ctx, pvc, metav1.CreateOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to create PVC %s: %w", config.Name, err)
	}

	return createdPVC, nil
}

// DeletePVC deletes a PersistentVolumeClaim by name
func (c *Client) DeletePVC(ctx context.Context, pvcName, namespace string) error {
	if namespace == "" {
		namespace = c.namespace
	}

	err := c.clientset.CoreV1().PersistentVolumeClaims(namespace).Delete(ctx, pvcName, metav1.DeleteOptions{})
	if err != nil {
		return fmt.Errorf("failed to delete PVC %s: %w", pvcName, err)
	}

	return nil
}

// CreateDeploymentAdvanced creates a deployment with advanced features like volumes, security context
func (c *Client) CreateDeploymentAdvanced(ctx context.Context, config DeploymentConfig, volumes []VolumeConfig, volumeMounts []VolumeMountConfig, securityContext *SecurityContextConfig) (*appsv1.Deployment, error) {
	if config.Namespace == "" {
		config.Namespace = c.namespace
	}

	// Convert env vars map to []corev1.EnvVar
	var envVars []corev1.EnvVar
	for key, value := range config.EnvVars {
		envVars = append(envVars, corev1.EnvVar{
			Name:  key,
			Value: value,
		})
	}

	// Convert container ports
	var containerPorts []corev1.ContainerPort
	for _, port := range config.Ports {
		containerPorts = append(containerPorts, corev1.ContainerPort{
			Name:          port.Name,
			ContainerPort: port.ContainerPort,
			Protocol:      port.Protocol,
		})
	}

	// Convert volume mounts
	var containerVolumeMounts []corev1.VolumeMount
	for _, vm := range volumeMounts {
		containerVolumeMounts = append(containerVolumeMounts, corev1.VolumeMount{
			Name:      vm.Name,
			MountPath: vm.MountPath,
			ReadOnly:  vm.ReadOnly,
		})
	}

	// Convert volumes
	var podVolumes []corev1.Volume
	for _, vol := range volumes {
		volume := corev1.Volume{Name: vol.Name}

		switch vol.Type {
		case "pvc":
			volume.VolumeSource = corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: vol.PVCName,
				},
			}
		case "emptyDir":
			emptyDir := &corev1.EmptyDirVolumeSource{}
			if vol.EmptyDirMedium != "" {
				emptyDir.Medium = vol.EmptyDirMedium
			}
			if vol.EmptyDirSizeLimit != "" {
				emptyDir.SizeLimit = parseQuantity(vol.EmptyDirSizeLimit)
			}
			volume.VolumeSource = corev1.VolumeSource{EmptyDir: emptyDir}
		case "hostPath":
			volume.VolumeSource = corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: vol.HostPath,
				},
			}
		case "configMap":
			volume.VolumeSource = corev1.VolumeSource{
				ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{
						Name: vol.ConfigMapName,
					},
				},
			}
		case "secret":
			volume.VolumeSource = corev1.VolumeSource{
				Secret: &corev1.SecretVolumeSource{
					SecretName: vol.SecretName,
				},
			}
		}

		podVolumes = append(podVolumes, volume)
	}

	// Set default replicas if not specified
	if config.Replicas == 0 {
		config.Replicas = 1
	}

	// Set default labels if not provided
	if config.Labels == nil {
		config.Labels = make(map[string]string)
	}
	config.Labels["managed-by"] = "k8s-helper"
	config.Labels["app"] = config.Name

	// Set default image pull secrets if not provided
	var imagePullSecrets []corev1.LocalObjectReference
	if len(config.ImagePullSecrets) == 0 {
		if !config.AvoidPullCreds {
			imagePullSecrets = append(imagePullSecrets, corev1.LocalObjectReference{
				Name: "regcred",
			})
		}
	} else {
		for _, secret := range config.ImagePullSecrets {
			imagePullSecrets = append(imagePullSecrets, corev1.LocalObjectReference{
				Name: secret,
			})
		}
	}

	// Create container
	container := corev1.Container{
		Name:         config.Name,
		Image:        config.Image,
		Env:          envVars,
		Ports:        containerPorts,
		Command:      config.Entrypoint,
		VolumeMounts: containerVolumeMounts,
	}

	// Add resource requirements if specified
	if config.Resources != nil {
		container.Resources = *config.Resources
	}

	// Add security context if specified
	if securityContext != nil {
		containerSecurityContext := &corev1.SecurityContext{}

		if len(securityContext.Capabilities) > 0 {
			containerSecurityContext.Capabilities = &corev1.Capabilities{
				Add: make([]corev1.Capability, len(securityContext.Capabilities)),
			}
			for i, cap := range securityContext.Capabilities {
				containerSecurityContext.Capabilities.Add[i] = corev1.Capability(cap)
			}
		}

		if securityContext.RunAsUser != nil {
			containerSecurityContext.RunAsUser = securityContext.RunAsUser
		}
		if securityContext.RunAsGroup != nil {
			containerSecurityContext.RunAsGroup = securityContext.RunAsGroup
		}
		if securityContext.RunAsNonRoot != nil {
			containerSecurityContext.RunAsNonRoot = securityContext.RunAsNonRoot
		}

		container.SecurityContext = containerSecurityContext
	}

	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      config.Name,
			Namespace: config.Namespace,
			Labels:    config.Labels,
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &config.Replicas,
			Selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app": config.Name,
				},
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						"app": config.Name,
					},
				},
				Spec: corev1.PodSpec{
					ImagePullSecrets: imagePullSecrets,
					Containers:       []corev1.Container{container},
					Volumes:          podVolumes,
				},
			},
		},
	}

	createdDeployment, err := c.clientset.AppsV1().Deployments(config.Namespace).Create(ctx, deployment, metav1.CreateOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to create deployment %s: %w", config.Name, err)
	}

	return createdDeployment, nil
}

// CreateDeploymentAdvancedWithContainerName creates a deployment with custom container name
func (c *Client) CreateDeploymentAdvancedWithContainerName(ctx context.Context, config DeploymentConfig, volumes []VolumeConfig, volumeMounts []VolumeMountConfig, securityContext *SecurityContextConfig, containerName string) (*appsv1.Deployment, error) {
	if config.Namespace == "" {
		config.Namespace = c.namespace
	}

	// Convert env vars map to []corev1.EnvVar
	var envVars []corev1.EnvVar
	for key, value := range config.EnvVars {
		envVars = append(envVars, corev1.EnvVar{
			Name:  key,
			Value: value,
		})
	}

	// Convert container ports
	var containerPorts []corev1.ContainerPort
	for _, port := range config.Ports {
		containerPorts = append(containerPorts, corev1.ContainerPort{
			Name:          port.Name,
			ContainerPort: port.ContainerPort,
			Protocol:      port.Protocol,
		})
	}

	// Convert volume mounts
	var containerVolumeMounts []corev1.VolumeMount
	for _, vm := range volumeMounts {
		containerVolumeMounts = append(containerVolumeMounts, corev1.VolumeMount{
			Name:      vm.Name,
			MountPath: vm.MountPath,
			ReadOnly:  vm.ReadOnly,
		})
	}

	// Convert volumes
	var podVolumes []corev1.Volume
	for _, vol := range volumes {
		volume := corev1.Volume{Name: vol.Name}

		switch vol.Type {
		case "pvc":
			volume.VolumeSource = corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: vol.PVCName,
				},
			}
		case "emptyDir":
			emptyDir := &corev1.EmptyDirVolumeSource{}
			if vol.EmptyDirMedium != "" {
				emptyDir.Medium = vol.EmptyDirMedium
			}
			if vol.EmptyDirSizeLimit != "" {
				emptyDir.SizeLimit = parseQuantity(vol.EmptyDirSizeLimit)
			}
			volume.VolumeSource = corev1.VolumeSource{EmptyDir: emptyDir}
		case "hostPath":
			volume.VolumeSource = corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: vol.HostPath,
				},
			}
		case "configMap":
			volume.VolumeSource = corev1.VolumeSource{
				ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{
						Name: vol.ConfigMapName,
					},
				},
			}
		case "secret":
			volume.VolumeSource = corev1.VolumeSource{
				Secret: &corev1.SecretVolumeSource{
					SecretName: vol.SecretName,
				},
			}
		}

		podVolumes = append(podVolumes, volume)
	}

	// Set default replicas if not specified
	if config.Replicas == 0 {
		config.Replicas = 1
	}

	// Set default labels if not provided
	if config.Labels == nil {
		config.Labels = make(map[string]string)
	}
	config.Labels["managed-by"] = "k8s-helper"

	// FIXED: Ensure pod template has the same labels as selector
	podLabels := make(map[string]string)
	for k, v := range config.Labels {
		podLabels[k] = v
	}

	// Set default image pull secrets if not provided
	var imagePullSecrets []corev1.LocalObjectReference
	if len(config.ImagePullSecrets) == 0 {
		if !config.AvoidPullCreds {
			imagePullSecrets = append(imagePullSecrets, corev1.LocalObjectReference{
				Name: "regcred",
			})
		}
	} else {
		for _, secret := range config.ImagePullSecrets {
			imagePullSecrets = append(imagePullSecrets, corev1.LocalObjectReference{
				Name: secret,
			})
		}
	}

	// Create container with custom name
	container := corev1.Container{
		Name:         containerName, // Use custom container name instead of deployment name
		Image:        config.Image,
		Env:          envVars,
		Ports:        containerPorts,
		Command:      config.Entrypoint,
		VolumeMounts: containerVolumeMounts,
	}

	// Add resource requirements if specified
	if config.Resources != nil {
		container.Resources = *config.Resources
	}

	// Add security context if specified
	if securityContext != nil {
		containerSecurityContext := &corev1.SecurityContext{}

		if len(securityContext.Capabilities) > 0 {
			containerSecurityContext.Capabilities = &corev1.Capabilities{
				Add: make([]corev1.Capability, len(securityContext.Capabilities)),
			}
			for i, cap := range securityContext.Capabilities {
				containerSecurityContext.Capabilities.Add[i] = corev1.Capability(cap)
			}
		}

		if securityContext.RunAsUser != nil {
			containerSecurityContext.RunAsUser = securityContext.RunAsUser
		}
		if securityContext.RunAsGroup != nil {
			containerSecurityContext.RunAsGroup = securityContext.RunAsGroup
		}
		if securityContext.RunAsNonRoot != nil {
			containerSecurityContext.RunAsNonRoot = securityContext.RunAsNonRoot
		}

		container.SecurityContext = containerSecurityContext
	}

	// FIXED: Use correct selector that matches the pod labels
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      config.Name,
			Namespace: config.Namespace,
			Labels:    config.Labels,
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &config.Replicas,
			Selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app":      "cloud-browser",
					"instance": config.Labels["instance"],
				},
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: podLabels, // Use the same labels as selector
				},
				Spec: corev1.PodSpec{
					ImagePullSecrets: imagePullSecrets,
					Containers:       []corev1.Container{container},
					Volumes:          podVolumes,
				},
			},
		},
	}

	createdDeployment, err := c.clientset.AppsV1().Deployments(config.Namespace).Create(ctx, deployment, metav1.CreateOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to create deployment %s: %w", config.Name, err)
	}

	return createdDeployment, nil
}
