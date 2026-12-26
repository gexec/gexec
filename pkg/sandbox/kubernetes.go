package sandbox

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/gexec/gexec/pkg/config"
	"github.com/gexec/gexec/pkg/dispatch"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/yaml"
)

// kubernetesSandbox implements PayloadRunner by running a job's full
// checkout+prep+tool-invocation inside a single Kubernetes Pod — unlike
// host/bubblewrap/container, it has no access to the runner host's
// filesystem, so it can't just bind-mount a pre-built workspace. The pod's
// single container runs a generated entrypoint script (kubernetes_script.go)
// that performs its own checkout and reads inventory/vars/vault content from
// mounted Secret/ConfigMap volumes built here.
type kubernetesSandbox struct {
	clientset kubernetes.Interface
	namespace string
	images    config.SandboxImages
	overrides *kubernetesPodOverrides // nil when sandbox.kubernetes.pod_template is unset
}

func newKubernetes(cfg config.Sandbox) (*kubernetesSandbox, error) {
	images := cfg.Images

	if !images.Any() {
		return nil, fmt.Errorf("kubernetes sandbox selected but no image is configured — set sandbox.images.default (a kitchen-sink fallback) or at least one of the per-executor images")
	}

	var overrides *kubernetesPodOverrides

	if cfg.Kubernetes.PodTemplate != "" {
		loaded, err := loadKubernetesPodOverrides(cfg.Kubernetes.PodTemplate)

		if err != nil {
			return nil, fmt.Errorf("kubernetes sandbox selected but the pod template could not be loaded: %w", err)
		}

		overrides = loaded
	}

	clientset, err := newKubernetesClientset(cfg.Kubernetes.Kubeconfig)

	if err != nil {
		return nil, fmt.Errorf("kubernetes sandbox selected but no cluster could be reached: %w", err)
	}

	namespace := cfg.Kubernetes.Namespace

	if namespace == "" {
		namespace = "default"
	}

	return &kubernetesSandbox{clientset: clientset, namespace: namespace, images: images, overrides: overrides}, nil
}

// kubernetesPodOverrides is the subset of pod-level settings an operator can
// customize via sandbox.kubernetes.pod_template, loaded once at startup.
// Deliberately excludes Containers/Volumes/Command/RestartPolicy — those
// must stay exactly what buildPod generates, or the checkout+entrypoint
// pipeline breaks. Uses the real k8s API types (not a hand-rolled schema) so
// operators write idiomatic Kubernetes YAML — e.g. standard toleration and
// resource-requirements syntax — rather than learning a gexec-specific one.
type kubernetesPodOverrides struct {
	Labels                map[string]string             `json:"labels,omitempty"`
	Annotations           map[string]string             `json:"annotations,omitempty"`
	ServiceAccountName    string                        `json:"serviceAccountName,omitempty"`
	NodeSelector          map[string]string             `json:"nodeSelector,omitempty"`
	Tolerations           []corev1.Toleration           `json:"tolerations,omitempty"`
	ImagePullSecrets      []corev1.LocalObjectReference `json:"imagePullSecrets,omitempty"`
	Resources             corev1.ResourceRequirements   `json:"resources,omitempty"`
	SecurityContext       *corev1.PodSecurityContext    `json:"securityContext,omitempty"`
	ActiveDeadlineSeconds *int64                        `json:"activeDeadlineSeconds,omitempty"`
}

// loadKubernetesPodOverrides reads and parses a pod-template YAML file. Uses
// sigs.k8s.io/yaml (YAML->JSON->encoding/json) rather than a plain YAML
// library specifically because corev1's types only carry `json:` tags — a
// generic YAML unmarshaler would silently leave every field at its zero
// value instead of erroring, which would be a much worse failure mode than
// what this achieves: real population of Toleration/ResourceRequirements/etc
// using idiomatic Kubernetes YAML syntax.
func loadKubernetesPodOverrides(path string) (*kubernetesPodOverrides, error) {
	data, err := os.ReadFile(path)

	if err != nil {
		return nil, fmt.Errorf("failed to read pod template file %q: %w", path, err)
	}

	overrides := &kubernetesPodOverrides{}

	if err := yaml.Unmarshal(data, overrides); err != nil {
		return nil, fmt.Errorf("failed to parse pod template file %q: %w", path, err)
	}

	return overrides, nil
}

// applyPodOverrides merges operator-supplied pod-level settings into a
// generated pod spec, field by field — deliberately not a generic/reflection
// merge, so it's obvious at a glance that Containers/Volumes/Command/
// RestartPolicy can never be touched this way, no matter what a pod template
// file contains.
func applyPodOverrides(pod *corev1.Pod, overrides *kubernetesPodOverrides) {
	if overrides == nil {
		return
	}

	if len(overrides.Labels) > 0 {
		if pod.Labels == nil {
			pod.Labels = map[string]string{}
		}

		for key, val := range overrides.Labels {
			pod.Labels[key] = val
		}
	}

	if len(overrides.Annotations) > 0 {
		if pod.Annotations == nil {
			pod.Annotations = map[string]string{}
		}

		for key, val := range overrides.Annotations {
			pod.Annotations[key] = val
		}
	}

	if overrides.ServiceAccountName != "" {
		pod.Spec.ServiceAccountName = overrides.ServiceAccountName
	}

	if len(overrides.NodeSelector) > 0 {
		pod.Spec.NodeSelector = overrides.NodeSelector
	}

	if len(overrides.Tolerations) > 0 {
		pod.Spec.Tolerations = overrides.Tolerations
	}

	if len(overrides.ImagePullSecrets) > 0 {
		pod.Spec.ImagePullSecrets = overrides.ImagePullSecrets
	}

	if (len(overrides.Resources.Limits) > 0 || len(overrides.Resources.Requests) > 0) && len(pod.Spec.Containers) > 0 {
		pod.Spec.Containers[0].Resources = overrides.Resources
	}

	if overrides.SecurityContext != nil {
		pod.Spec.SecurityContext = overrides.SecurityContext
	}

	if overrides.ActiveDeadlineSeconds != nil {
		pod.Spec.ActiveDeadlineSeconds = overrides.ActiveDeadlineSeconds
	}
}

// newKubernetesClientset tries in-cluster config first (the runner itself
// running as a pod with a mounted ServiceAccount), falling back to loading
// an external kubeconfig when that's not available.
func newKubernetesClientset(kubeconfigPath string) (*kubernetes.Clientset, error) {
	restCfg, err := rest.InClusterConfig()

	if err != nil {
		loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()

		if kubeconfigPath != "" {
			loadingRules.ExplicitPath = kubeconfigPath
		}

		restCfg, err = clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
			loadingRules,
			&clientcmd.ConfigOverrides{},
		).ClientConfig()

		if err != nil {
			return nil, fmt.Errorf("failed to load kubeconfig: %w", err)
		}
	}

	return kubernetes.NewForConfig(restCfg)
}

const cleanupTimeout = 15 * time.Second

// Run exists only so *kubernetesSandbox satisfies the Sandbox interface
// (required by New's return type) — pkg/executor.Run always detects
// PayloadRunner first and calls RunPayload instead, so this should never
// actually be invoked in practice.
func (k *kubernetesSandbox) Run(_ context.Context, _ Spec, _ func(line string)) error {
	return fmt.Errorf("kubernetes sandbox does not support the prepared-workspace Run path, only RunPayload")
}

// RunPayload builds a per-job Secret+ConfigMap+Pod, waits for it to start,
// streams its logs incrementally, waits for completion, and cleans
// everything up (Pod, Secret, ConfigMap) regardless of outcome. Cancelling
// ctx deletes the Pod, which the kubelet turns into a prompt SIGTERM (then
// SIGKILL after its grace period) to the container — a bare Pod rather than
// a Job specifically to avoid Job deletion's pod-orphaning-without-an-
// explicit-propagation-policy footgun.
func (k *kubernetesSandbox) RunPayload(ctx context.Context, payload dispatch.JobAssignPayload, output func(line string)) error {
	name, err := jobResourceName(payload.ExecutionID)

	if err != nil {
		return err
	}

	secretData, configData, err := buildJobResources(ctx, payload)

	if err != nil {
		return fmt.Errorf("failed to prepare job resources: %w", err)
	}

	script, err := buildEntrypointScript(payload)

	if err != nil {
		return fmt.Errorf("failed to build job entrypoint: %w", err)
	}

	configData["entrypoint.sh"] = script

	defer k.cleanup(name)

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: k.namespace},
		Type:       corev1.SecretTypeOpaque,
		StringData: secretData,
	}

	if _, err := k.clientset.CoreV1().Secrets(k.namespace).Create(ctx, secret, metav1.CreateOptions{}); err != nil {
		return fmt.Errorf("failed to create job secret: %w", err)
	}

	configMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: k.namespace},
		Data:       configData,
	}

	if _, err := k.clientset.CoreV1().ConfigMaps(k.namespace).Create(ctx, configMap, metav1.CreateOptions{}); err != nil {
		return fmt.Errorf("failed to create job configmap: %w", err)
	}

	pod, err := k.buildPod(name, payload.Executor)

	if err != nil {
		return err
	}

	if _, err := k.clientset.CoreV1().Pods(k.namespace).Create(ctx, pod, metav1.CreateOptions{}); err != nil {
		return fmt.Errorf("failed to create job pod: %w", err)
	}

	done := make(chan struct{})

	go k.watchCancellation(ctx, name, done)

	defer close(done)

	if err := k.waitForRunning(ctx, name); err != nil {
		return err
	}

	if err := k.streamLogs(ctx, name, output); err != nil {
		slog.Warn(
			"Job log stream ended with an error, checking final pod status anyway",
			slog.Any("error", err),
			slog.String("pod", name),
		)
	}

	return k.waitForCompletion(ctx, name)
}

// cleanup removes the Pod, ConfigMap and Secret for one job. Uses its own
// background-derived context with a short timeout so a cancelled job
// context doesn't also prevent its own cleanup from running.
func (k *kubernetesSandbox) cleanup(name string) {
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()

	if err := k.clientset.CoreV1().Pods(k.namespace).Delete(ctx, name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		slog.Warn("Failed to delete job pod during cleanup", slog.Any("error", err), slog.String("pod", name))
	}

	if err := k.clientset.CoreV1().ConfigMaps(k.namespace).Delete(ctx, name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		slog.Warn("Failed to delete job configmap during cleanup", slog.Any("error", err), slog.String("configmap", name))
	}

	if err := k.clientset.CoreV1().Secrets(k.namespace).Delete(ctx, name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		slog.Warn("Failed to delete job secret during cleanup", slog.Any("error", err), slog.String("secret", name))
	}
}

// watchCancellation deletes the Pod if ctx is cancelled before the job
// finishes on its own (signalled by done being closed) — the kubelet then
// handles the actual SIGTERM/SIGKILL sequence against the container.
func (k *kubernetesSandbox) watchCancellation(ctx context.Context, name string, done <-chan struct{}) {
	select {
	case <-done:
		return
	case <-ctx.Done():
	}

	grace := int64(10)

	deleteCtx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()

	if err := k.clientset.CoreV1().Pods(k.namespace).Delete(deleteCtx, name, metav1.DeleteOptions{GracePeriodSeconds: &grace}); err != nil && !apierrors.IsNotFound(err) {
		slog.Warn("Failed to delete job pod after cancellation", slog.Any("error", err), slog.String("pod", name))
	}
}

// waitForRunning polls until the pod is at least Running (or has already
// finished, for a very fast job) — GetLogs(...).Stream() errors against a
// still-Pending pod.
func (k *kubernetesSandbox) waitForRunning(ctx context.Context, name string) error {
	for {
		pod, err := k.clientset.CoreV1().Pods(k.namespace).Get(ctx, name, metav1.GetOptions{})

		if err != nil {
			return fmt.Errorf("failed to get pod status: %w", err)
		}

		switch pod.Status.Phase {
		case corev1.PodRunning, corev1.PodSucceeded, corev1.PodFailed:
			return nil
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// streamLogs follows the pod's log output incrementally. The Stream() call
// itself is retried a few times with short backoff — brief races against
// container start are normal even once the pod is Running.
func (k *kubernetesSandbox) streamLogs(ctx context.Context, name string, output func(line string)) error {
	var (
		stream io.ReadCloser
		err    error
	)

	for attempt := 0; attempt < 5; attempt++ {
		stream, err = k.clientset.CoreV1().Pods(k.namespace).GetLogs(name, &corev1.PodLogOptions{Follow: true}).Stream(ctx)

		if err == nil {
			break
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}

	if err != nil {
		return fmt.Errorf("failed to stream pod logs: %w", err)
	}

	defer func() { _ = stream.Close() }()

	scanner := bufio.NewScanner(stream)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		output(scanner.Text() + "\n")
	}

	return scanner.Err()
}

// waitForCompletion polls until the pod reaches a terminal phase, returning
// nil for Succeeded or a descriptive error for Failed.
func (k *kubernetesSandbox) waitForCompletion(ctx context.Context, name string) error {
	for {
		pod, err := k.clientset.CoreV1().Pods(k.namespace).Get(ctx, name, metav1.GetOptions{})

		if err != nil {
			return fmt.Errorf("failed to get pod status: %w", err)
		}

		switch pod.Status.Phase {
		case corev1.PodSucceeded:
			return nil
		case corev1.PodFailed:
			return podFailureError(pod)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func podFailureError(pod *corev1.Pod) error {
	if len(pod.Status.ContainerStatuses) > 0 {
		if term := pod.Status.ContainerStatuses[0].State.Terminated; term != nil {
			return fmt.Errorf("job pod failed: exit code %d (%s): %s", term.ExitCode, term.Reason, term.Message)
		}
	}

	return fmt.Errorf("job pod failed: %s: %s", pod.Status.Reason, pod.Status.Message)
}

// buildPod assembles the single-container pod spec: the Secret and
// ConfigMap built by buildJobResources/buildEntrypointScript mounted
// read-only, plus a writable EmptyDir workspace for checkout output. The
// container image is resolved per executor type (falling back to the
// kitchen-sink default), and any configured pod-template overrides are
// merged in afterward — see config.SandboxImages.Resolve and applyPodOverrides.
func (k *kubernetesSandbox) buildPod(name, executorName string) (*corev1.Pod, error) {
	image := k.images.Resolve(executorName)

	if image == "" {
		return nil, fmt.Errorf("no image configured for executor %q and no kitchen-sink fallback image set (sandbox.kubernetes.image)", executorName)
	}

	secretMode := int32(0o400)
	configMode := int32(0o444)

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: k.namespace},
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			Volumes: []corev1.Volume{
				{
					Name: "secret",
					VolumeSource: corev1.VolumeSource{
						Secret: &corev1.SecretVolumeSource{SecretName: name, DefaultMode: &secretMode},
					},
				},
				{
					Name: "config",
					VolumeSource: corev1.VolumeSource{
						ConfigMap: &corev1.ConfigMapVolumeSource{
							LocalObjectReference: corev1.LocalObjectReference{Name: name},
							DefaultMode:          &configMode,
						},
					},
				},
				{
					Name:         "workspace",
					VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}},
				},
			},
			Containers: []corev1.Container{
				{
					Name:    "job",
					Image:   image,
					Command: []string{"/bin/sh", configMountPath("entrypoint.sh")},
					VolumeMounts: []corev1.VolumeMount{
						{Name: "secret", MountPath: secretMountDir, ReadOnly: true},
						{Name: "config", MountPath: configMountDir, ReadOnly: true},
						{Name: "workspace", MountPath: workspaceDir},
					},
				},
			},
		},
	}

	applyPodOverrides(pod, k.overrides)

	return pod, nil
}

// buildJobResources renders the job's Secret/ConfigMap content. Secret data
// covers anything that can carry decrypted credential material — including
// vars.json, which can hold ansible_password/ansible_become_password
// derived from a login credential — while the ConfigMap only ever holds
// generic, non-sensitive content (the entrypoint script and static
// inventory text), never a credential value itself.
func buildJobResources(ctx context.Context, payload dispatch.JobAssignPayload) (secretData, configData map[string]string, err error) {
	secretData = map[string]string{}
	configData = map[string]string{}

	if payload.Repository != nil && payload.Repository.Credential != nil {
		switch payload.Repository.Credential.Kind {
		case "shell":
			secretData["checkout_id"] = payload.Repository.Credential.PrivateKey

			host, perr := parseSSHHost(payload.Repository.URL)

			if perr != nil {
				return nil, nil, perr
			}

			keys, serr := sshKeyscan(ctx, host)

			if serr != nil {
				return nil, nil, serr
			}

			secretData["known_hosts"] = string(keys)
		case "login":
			secretData["checkout_username"] = payload.Repository.Credential.Username
			secretData["checkout_password"] = payload.Repository.Credential.Password
		}
	}

	if payload.Inventory != nil {
		if payload.Inventory.Kind != "file" {
			configData["inventory.ini"] = payload.Inventory.Content
		}

		if cred := payload.Inventory.Credential; cred != nil && cred.Kind == "shell" {
			secretData["connection_id"] = cred.PrivateKey
		}
	}

	secretData["vars.json"] = buildVarsJSON(payload)

	for i, vault := range payload.Vaults {
		switch vault.Kind {
		case "password":
			secretData[vaultSecretKey(i, "password")] = vault.Password
		case "script":
			secretData[vaultSecretKey(i, "script")] = vault.Script
		}
	}

	return secretData, configData, nil
}

// buildVarsJSON mirrors pkg/executor/inventory.go's writeVarsFile/
// addConnectionVars, except the SSH private key for the connection
// credential is already placed in the Secret as "connection_id" by
// buildJobResources — this only needs to point ansible_ssh_private_key_file
// at its mounted path, not write the file itself.
func buildVarsJSON(payload dispatch.JobAssignPayload) string {
	vars := map[string]string{}

	if payload.Environment != nil {
		for name, value := range payload.Environment.Vars {
			vars[name] = value
		}
	}

	if payload.Inventory != nil {
		addK8sConnectionVars(vars, payload.Inventory.Credential, "")
		addK8sConnectionVars(vars, payload.Inventory.Become, "ansible_become_")
	}

	data, err := json.Marshal(vars)

	if err != nil {
		return "{}"
	}

	return string(data)
}

func addK8sConnectionVars(vars map[string]string, cred *dispatch.CredentialSpec, prefix string) {
	if cred == nil {
		return
	}

	switch cred.Kind {
	case "shell":
		if prefix == "" {
			if cred.Username != "" {
				vars["ansible_user"] = cred.Username
			}

			vars["ansible_ssh_private_key_file"] = secretMountPath("connection_id")
		} else if cred.Password != "" {
			vars[prefix+"password"] = cred.Password
		}
	case "login":
		if cred.Username != "" {
			vars[prefix+"user"] = cred.Username
		}

		if cred.Password != "" {
			vars[prefix+"password"] = cred.Password
		}
	}
}

// parseSSHHost extracts the host portion from either scp-like
// ("git@host:path") or ssh:// repository URLs. A local copy of
// pkg/executor/checkout.go's helper of the same name — duplicated rather
// than shared across packages to avoid pkg/sandbox depending on pkg/executor
// (the dependency already runs the other way).
func parseSSHHost(repoURL string) (string, error) {
	if strings.HasPrefix(repoURL, "ssh://") {
		parsed, err := url.Parse(repoURL)

		if err != nil {
			return "", fmt.Errorf("failed to parse repository URL: %w", err)
		}

		if parsed.Hostname() == "" {
			return "", fmt.Errorf("repository URL %q has no host", repoURL)
		}

		return parsed.Hostname(), nil
	}

	at := strings.Index(repoURL, "@")

	if at == -1 {
		return "", fmt.Errorf("could not parse SSH host from repository URL %q", repoURL)
	}

	rest := repoURL[at+1:]
	colon := strings.Index(rest, ":")

	if colon == -1 {
		return "", fmt.Errorf("could not parse SSH host from repository URL %q", repoURL)
	}

	return rest[:colon], nil
}

// sshKeyscan fetches host's SSH key(s) for per-job known_hosts pinning, the
// same trust-on-first-use approach as pkg/executor/checkout.go — done here
// on the runner host (not inside the pod) since it only needs the same
// network reachability the pod will need anyway to actually clone, and
// keeps the pod image free of needing ssh-keyscan installed. Never disables
// host-key verification; see buildEntrypointScript's sshCheckoutPreamble for
// where the pinned known_hosts file actually gets used
// (StrictHostKeyChecking=yes, always).
func sshKeyscan(ctx context.Context, host string) ([]byte, error) {
	scanCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	keys, err := exec.CommandContext(scanCtx, "ssh-keyscan", "-T", "5", host).Output()

	if err != nil {
		return nil, fmt.Errorf("ssh-keyscan failed for %s: %w", host, err)
	}

	if len(keys) == 0 {
		return nil, fmt.Errorf("ssh-keyscan returned no host keys for %s", host)
	}

	return keys, nil
}

// jobResourceName derives a DNS-1123-safe Pod/Secret/ConfigMap name from an
// execution ID. Execution IDs are ULIDs, alphanumeric but uppercase, so they
// are lowercased and prefixed, which stays well below the 63 character limit.
func jobResourceName(executionID string) (string, error) {
	if executionID == "" {
		return "", fmt.Errorf("execution id is empty")
	}

	name := "gexec-job-" + strings.ToLower(executionID)

	if len(name) > 63 {
		name = name[:63]
	}

	return name, nil
}
