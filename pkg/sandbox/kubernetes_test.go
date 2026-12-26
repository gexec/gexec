package sandbox

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gexec/gexec/pkg/config"
	"github.com/gexec/gexec/pkg/dispatch"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestNewKubernetes_MissingImage(t *testing.T) {
	_, err := newKubernetes(config.Sandbox{})

	if err == nil {
		t.Fatal("expected an error when no kubernetes image is configured, got nil")
	}

	if !strings.Contains(err.Error(), "sandbox.images.default") {
		t.Fatalf("expected error to mention the missing config field, got: %v", err)
	}
}

func TestNewKubernetes_NoClusterReachable(t *testing.T) {
	_, err := newKubernetes(config.Sandbox{
		Images: config.SandboxImages{Default: "busybox"},
		Kubernetes: config.SandboxKubernetes{
			Kubeconfig: "/nonexistent/kubeconfig-gexec-test",
		},
	})

	if err == nil {
		t.Fatal("expected an error when neither in-cluster config nor the configured kubeconfig resolve, got nil")
	}
}

func TestJobResourceName(t *testing.T) {
	name, err := jobResourceName("abc123")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if name != "gexec-job-abc123" {
		t.Fatalf("unexpected name: %q", name)
	}

	if _, err := jobResourceName(""); err == nil {
		t.Fatal("expected an error for an empty execution id, got nil")
	}
}

func TestJobResourceName_FromAULID(t *testing.T) {
	name, err := jobResourceName("01JB8Q3Z5X7M9N2P4R6T8V0W1Y")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if name != "gexec-job-01jb8q3z5x7m9n2p4r6t8v0w1y" {
		t.Fatalf("expected a lowercase DNS-1123 safe name, got: %q", name)
	}
}

func TestShellQuote(t *testing.T) {
	cases := map[string]string{
		"plain":        "'plain'",
		"with'quote":   `'with'\''quote'`,
		"":             "''",
		"has space ok": "'has space ok'",
	}

	for input, want := range cases {
		if got := shellQuote(input); got != want {
			t.Fatalf("shellQuote(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestJoinRepoPath_RejectsTraversal(t *testing.T) {
	if _, err := joinRepoPath("/workspace/repo", "../../etc/passwd"); err == nil {
		t.Fatal("expected an error for a path escaping the workspace root, got nil")
	}

	if _, err := joinRepoPath("/workspace/repo", "/etc/passwd"); err == nil {
		t.Fatal("expected an error for an absolute path, got nil")
	}

	got, err := joinRepoPath("/workspace/repo", "site.yml")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got != "/workspace/repo/site.yml" {
		t.Fatalf("unexpected joined path: %q", got)
	}
}

func TestBuildVarsJSON_ConnectionCredential(t *testing.T) {
	payload := dispatch.JobAssignPayload{
		Inventory: &dispatch.InventorySpec{
			Credential: &dispatch.CredentialSpec{Kind: "shell", Username: "deploy", PrivateKey: "key-material"},
			Become:     &dispatch.CredentialSpec{Kind: "login", Password: "s3cret"},
		},
	}

	data := buildVarsJSON(payload)

	for _, want := range []string{
		`"ansible_user":"deploy"`,
		`"ansible_ssh_private_key_file":"/var/run/secrets/gexec/connection_id"`,
		`"ansible_become_password":"s3cret"`,
	} {
		if !strings.Contains(data, want) {
			t.Fatalf("expected vars.json to contain %q, got: %s", want, data)
		}
	}

	// The private key material itself must never end up in vars.json — it
	// lives only in the Secret's "connection_id" entry, referenced by path.
	if strings.Contains(data, "key-material") {
		t.Fatalf("vars.json leaked the private key material: %s", data)
	}
}

func TestBuildEntrypointScript_AnsibleWithRepository(t *testing.T) {
	payload := dispatch.JobAssignPayload{
		Executor: "ansible",
		Path:     "site.yml",
		Limit:    "webservers",
		Repository: &dispatch.RepositorySpec{
			URL:    "https://example.com/repo.git",
			Branch: "main",
		},
		Inventory: &dispatch.InventorySpec{Kind: "static", Content: "[all]\nlocalhost"},
	}

	script, err := buildEntrypointScript(payload)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, want := range []string{
		"'git' 'clone' '--depth' '1' '--branch' 'main' 'https://example.com/repo.git' '/workspace/repo'",
		"cd '/workspace/repo'",
		"'ansible-playbook' '-i' '/etc/gexec/inventory.ini' '-e' '@/var/run/secrets/gexec/vars.json' '--limit' 'webservers' 'site.yml'",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("expected entrypoint script to contain %q, got:\n%s", want, script)
		}
	}
}

func TestBuildEntrypointScript_RejectsPathTraversal(t *testing.T) {
	payload := dispatch.JobAssignPayload{
		Executor: "ansible",
		Path:     "../../etc/passwd",
	}

	if _, err := buildEntrypointScript(payload); err == nil {
		t.Fatal("expected an error for a traversing template path, got nil")
	}
}

func TestBuildEntrypointScript_UnsupportedExecutor(t *testing.T) {
	_, err := buildEntrypointScript(dispatch.JobAssignPayload{Executor: "powershell"})

	if err == nil {
		t.Fatal("expected an error for an unsupported executor, got nil")
	}
}

// kubernetesAvailable skips the calling test unless a real cluster can
// actually be reached (in-cluster config or the default kubeconfig).
func kubernetesAvailable(t *testing.T) *kubernetesSandbox {
	t.Helper()

	box, err := newKubernetes(config.Sandbox{Images: config.SandboxImages{Default: "busybox"}, Kubernetes: config.SandboxKubernetes{Namespace: "default"}})

	if err != nil {
		t.Skipf("no reachable kubernetes cluster, skipping live sandbox test: %v", err)
	}

	if _, err := box.clientset.CoreV1().Namespaces().Get(context.Background(), "default", metav1.GetOptions{}); err != nil {
		t.Skipf("kubernetes cluster not actually reachable, skipping live sandbox test: %v", err)
	}

	return box
}

// TestKubernetes_PodLifecycle_Live exercises the reusable pod-lifecycle
// mechanics (waitForRunning, streamLogs, waitForCompletion) directly against
// a real cluster, bypassing buildEntrypointScript's executor-specific logic
// — there's no ansible/terraform/asdf installed in a plain busybox image, so
// this proves the Kubernetes plumbing itself (pod creation, log streaming,
// completion detection, cleanup) rather than a real tool invocation.
func TestKubernetes_PodLifecycle_Live(t *testing.T) {
	box := kubernetesAvailable(t)

	name := "gexec-test-lifecycle"
	ctx := context.Background()

	cleanup := func() {
		_ = box.clientset.CoreV1().Pods(box.namespace).Delete(ctx, name, metav1.DeleteOptions{})
	}

	cleanup()
	t.Cleanup(cleanup)

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: box.namespace},
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			Containers: []corev1.Container{
				{Name: "job", Image: "busybox", Command: []string{"/bin/echo", "hello-from-pod"}},
			},
		},
	}

	if _, err := box.clientset.CoreV1().Pods(box.namespace).Create(ctx, pod, metav1.CreateOptions{}); err != nil {
		t.Fatalf("failed to create pod: %v", err)
	}

	if err := box.waitForRunning(ctx, name); err != nil {
		t.Fatalf("waitForRunning failed: %v", err)
	}

	var lines []string

	if err := box.streamLogs(ctx, name, func(line string) { lines = append(lines, line) }); err != nil {
		t.Fatalf("streamLogs failed: %v", err)
	}

	if err := box.waitForCompletion(ctx, name); err != nil {
		t.Fatalf("waitForCompletion failed: %v", err)
	}

	if len(lines) != 1 || lines[0] != "hello-from-pod\n" {
		t.Fatalf("expected output [\"hello-from-pod\\n\"], got: %#v", lines)
	}
}

// TestKubernetes_Cancellation_Live confirms that cancelling the context
// while a job is running actually deletes the pod promptly, not just stops
// waiting for it locally.
func TestKubernetes_Cancellation_Live(t *testing.T) {
	box := kubernetesAvailable(t)

	name := "gexec-test-cancel"
	bgCtx := context.Background()

	cleanup := func() {
		_ = box.clientset.CoreV1().Pods(box.namespace).Delete(bgCtx, name, metav1.DeleteOptions{})
	}

	cleanup()
	t.Cleanup(cleanup)

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: box.namespace},
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			Containers: []corev1.Container{
				{Name: "job", Image: "busybox", Command: []string{"/bin/sleep", "30"}},
			},
		},
	}

	if _, err := box.clientset.CoreV1().Pods(box.namespace).Create(bgCtx, pod, metav1.CreateOptions{}); err != nil {
		t.Fatalf("failed to create pod: %v", err)
	}

	if err := box.waitForRunning(bgCtx, name); err != nil {
		t.Fatalf("waitForRunning failed: %v", err)
	}

	ctx, cancel := context.WithCancel(bgCtx)
	done := make(chan struct{})

	go box.watchCancellation(ctx, name, done)

	go func() {
		time.Sleep(1 * time.Second)
		cancel()
	}()

	start := time.Now()

	for {
		_, err := box.clientset.CoreV1().Pods(box.namespace).Get(bgCtx, name, metav1.GetOptions{})

		if apierrors.IsNotFound(err) {
			break
		}

		if time.Since(start) > 20*time.Second {
			close(done)
			t.Fatalf("pod was not deleted within 20s of cancellation")
		}

		time.Sleep(200 * time.Millisecond)
	}

	close(done)

	elapsed := time.Since(start)

	if elapsed > 20*time.Second {
		t.Fatalf("cancellation took %s — expected the pod to be deleted well before the 30s sleep completed", elapsed)
	}
}

// TestKubernetes_RunPayload_Live runs a minimal job through the public
// RunPayload path end to end. busybox has no asdf installed, so this is
// expected to fail at the tool-invocation step — what it proves is that the
// full pipeline up to that point works for real: Secret/ConfigMap/Pod
// creation, the generated entrypoint script actually executing inside the
// pod, log streaming, failure detection, and cleanup. It does not prove a
// successful ansible/terraform/opentofu run, which would need a much
// heavier test image than is reasonable to depend on here.
func TestKubernetes_RunPayload_Live(t *testing.T) {
	kubernetesAvailable(t) // skip early if unreachable, before constructing a second box below

	box, err := newKubernetes(config.Sandbox{Images: config.SandboxImages{Default: "busybox"}, Kubernetes: config.SandboxKubernetes{Namespace: "default"}})

	if err != nil {
		t.Fatalf("newKubernetes failed: %v", err)
	}

	payload := dispatch.JobAssignPayload{
		ExecutionID: "livetest1",
		Executor:    "asdf",
		Path:        "run.sh",
	}

	var lines []string

	err = box.RunPayload(context.Background(), payload, func(line string) { lines = append(lines, line) })

	if err == nil {
		t.Fatal("expected RunPayload to fail (busybox has no asdf installed), got nil error")
	}

	// The pod should have run far enough to attempt "asdf install" and
	// produce some output before failing — confirms the entrypoint script
	// actually executed inside the pod rather than the pod failing to start
	// at all.
	if len(lines) == 0 {
		t.Fatal("expected at least some log output from the pod before it failed")
	}

	// Cleanup must have actually run — the job's resources shouldn't be left
	// behind.
	name, _ := jobResourceName(payload.ExecutionID)
	ctx := context.Background()

	if _, err := box.clientset.CoreV1().Pods(box.namespace).Get(ctx, name, metav1.GetOptions{}); !apierrors.IsNotFound(err) {
		t.Fatalf("expected job pod to be cleaned up, got: %v", err)
	}

	if _, err := box.clientset.CoreV1().Secrets(box.namespace).Get(ctx, name, metav1.GetOptions{}); !apierrors.IsNotFound(err) {
		t.Fatalf("expected job secret to be cleaned up, got: %v", err)
	}

	if _, err := box.clientset.CoreV1().ConfigMaps(box.namespace).Get(ctx, name, metav1.GetOptions{}); !apierrors.IsNotFound(err) {
		t.Fatalf("expected job configmap to be cleaned up, got: %v", err)
	}
}

func TestKubernetesImages_Resolve(t *testing.T) {
	images := config.SandboxImages{
		Default:   "kitchen-sink:latest",
		Ansible:   "ansible:latest",
		Terraform: "terraform:latest",
	}

	cases := []struct {
		executor string
		want     string
	}{
		{"ansible", "ansible:latest"},
		{"terraform", "terraform:latest"},
		{"opentofu", "kitchen-sink:latest"}, // no dedicated image configured, falls back
		{"asdf", "kitchen-sink:latest"},     // no dedicated image configured, falls back
		{"unknown-executor", "kitchen-sink:latest"},
	}

	for _, c := range cases {
		if got := images.Resolve(c.executor); got != c.want {
			t.Errorf("resolve(%q) = %q, want %q", c.executor, got, c.want)
		}
	}
}

func TestKubernetesImages_ResolveNoFallback(t *testing.T) {
	images := config.SandboxImages{Ansible: "ansible:latest"}

	if got := images.Resolve("terraform"); got != "" {
		t.Errorf("resolve(%q) = %q, want empty (no dedicated image, no fallback)", "terraform", got)
	}
}

func TestNewKubernetes_PerExecutorImagesOnly(t *testing.T) {
	// No kitchen-sink Image, but every per-executor image is set — this must
	// NOT fail construction, since there IS a usable image for every executor.
	_, err := newKubernetes(config.Sandbox{
		Images: config.SandboxImages{Ansible: "ansible:latest", Terraform: "terraform:latest", Opentofu: "opentofu:latest", Asdf: "asdf:latest"},
		Kubernetes: config.SandboxKubernetes{
			Kubeconfig: "/nonexistent/kubeconfig-gexec-test",
		},
	})

	// Construction still fails here because no cluster is reachable — the
	// point of this test is that it must NOT fail for the image-configuration
	// reason, so assert the error is about the cluster, not the image.
	if err == nil {
		t.Fatal("expected an error (no cluster reachable), got nil")
	}

	if strings.Contains(err.Error(), "no image is configured") {
		t.Fatalf("construction should not fail on missing image when all four per-executor images are set, got: %v", err)
	}
}

func TestKubernetesBuildPod_NoImageForExecutor(t *testing.T) {
	box := &kubernetesSandbox{
		namespace: "default",
		images:    config.SandboxImages{Ansible: "ansible:latest"}, // no fallback, no terraform image
	}

	_, err := box.buildPod("gexec-job-test", "terraform")

	if err == nil {
		t.Fatal("expected an error when the requested executor has no dedicated image and no fallback, got nil")
	}

	if !strings.Contains(err.Error(), `"terraform"`) {
		t.Fatalf("expected error to name the executor, got: %v", err)
	}
}

func TestKubernetesBuildPod_ResolvesPerExecutorImage(t *testing.T) {
	box := &kubernetesSandbox{
		namespace: "default",
		images:    config.SandboxImages{Default: "kitchen-sink:latest", Ansible: "ansible:latest"},
	}

	pod, err := box.buildPod("gexec-job-test", "ansible")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := pod.Spec.Containers[0].Image; got != "ansible:latest" {
		t.Errorf("container image = %q, want %q", got, "ansible:latest")
	}

	pod, err = box.buildPod("gexec-job-test", "opentofu")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := pod.Spec.Containers[0].Image; got != "kitchen-sink:latest" {
		t.Errorf("container image for an executor with no dedicated image = %q, want fallback %q", got, "kitchen-sink:latest")
	}
}

func TestLoadKubernetesPodOverrides(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/pod-template.yaml"

	content := `
labels:
  team: platform
serviceAccountName: gexec-runner
nodeSelector:
  workload: ci
tolerations:
  - key: dedicated
    operator: Equal
    value: ci
    effect: NoSchedule
imagePullSecrets:
  - name: registry-creds
resources:
  limits:
    cpu: "2"
    memory: 2Gi
  requests:
    cpu: "500m"
    memory: 512Mi
activeDeadlineSeconds: 3600
`

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write fixture: %v", err)
	}

	overrides, err := loadKubernetesPodOverrides(path)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if overrides.Labels["team"] != "platform" {
		t.Errorf("Labels[team] = %q, want %q", overrides.Labels["team"], "platform")
	}

	if overrides.ServiceAccountName != "gexec-runner" {
		t.Errorf("ServiceAccountName = %q, want %q", overrides.ServiceAccountName, "gexec-runner")
	}

	if overrides.NodeSelector["workload"] != "ci" {
		t.Errorf("NodeSelector[workload] = %q, want %q", overrides.NodeSelector["workload"], "ci")
	}

	if len(overrides.Tolerations) != 1 || overrides.Tolerations[0].Key != "dedicated" {
		t.Fatalf("expected one toleration with key %q, got: %+v", "dedicated", overrides.Tolerations)
	}

	if len(overrides.ImagePullSecrets) != 1 || overrides.ImagePullSecrets[0].Name != "registry-creds" {
		t.Fatalf("expected one imagePullSecret named %q, got: %+v", "registry-creds", overrides.ImagePullSecrets)
	}

	if overrides.Resources.Limits.Cpu().String() != "2" {
		t.Errorf("Resources.Limits[cpu] = %v, want 2", overrides.Resources.Limits.Cpu())
	}

	if overrides.ActiveDeadlineSeconds == nil || *overrides.ActiveDeadlineSeconds != 3600 {
		t.Fatalf("ActiveDeadlineSeconds = %v, want 3600", overrides.ActiveDeadlineSeconds)
	}
}

func TestLoadKubernetesPodOverrides_MissingFile(t *testing.T) {
	_, err := loadKubernetesPodOverrides("/nonexistent/pod-template.yaml")

	if err == nil {
		t.Fatal("expected an error for a missing pod template file, got nil")
	}
}

func TestApplyPodOverrides_MergesSafely(t *testing.T) {
	pod := &corev1.Pod{
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			Volumes:       []corev1.Volume{{Name: "workspace"}},
			Containers: []corev1.Container{
				{
					Name:    "job",
					Image:   "ansible:latest",
					Command: []string{"/bin/sh", "/etc/gexec/entrypoint.sh"},
				},
			},
		},
	}

	overrides := &kubernetesPodOverrides{
		Labels:             map[string]string{"team": "platform"},
		ServiceAccountName: "gexec-runner",
		NodeSelector:       map[string]string{"workload": "ci"},
		Tolerations:        []corev1.Toleration{{Key: "dedicated", Operator: corev1.TolerationOpEqual, Value: "ci", Effect: corev1.TaintEffectNoSchedule}},
		ImagePullSecrets:   []corev1.LocalObjectReference{{Name: "registry-creds"}},
		Resources: corev1.ResourceRequirements{
			Limits: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("2")},
		},
	}

	applyPodOverrides(pod, overrides)

	// The overridable fields must actually be applied.
	if pod.Labels["team"] != "platform" {
		t.Errorf("Labels[team] = %q, want %q", pod.Labels["team"], "platform")
	}

	if pod.Spec.ServiceAccountName != "gexec-runner" {
		t.Errorf("ServiceAccountName = %q, want %q", pod.Spec.ServiceAccountName, "gexec-runner")
	}

	if pod.Spec.NodeSelector["workload"] != "ci" {
		t.Errorf("NodeSelector[workload] = %q, want %q", pod.Spec.NodeSelector["workload"], "ci")
	}

	if len(pod.Spec.Tolerations) != 1 {
		t.Fatalf("expected one toleration, got: %+v", pod.Spec.Tolerations)
	}

	if len(pod.Spec.ImagePullSecrets) != 1 {
		t.Fatalf("expected one imagePullSecret, got: %+v", pod.Spec.ImagePullSecrets)
	}

	if pod.Spec.Containers[0].Resources.Limits.Cpu().String() != "2" {
		t.Errorf("Resources not applied to container, got: %+v", pod.Spec.Containers[0].Resources)
	}

	// The things an override must NEVER be able to touch must survive
	// untouched — this is the whole point of a narrow override struct
	// instead of a full PodSpec/Pod.
	if pod.Spec.RestartPolicy != corev1.RestartPolicyNever {
		t.Errorf("RestartPolicy changed unexpectedly: %v", pod.Spec.RestartPolicy)
	}

	if len(pod.Spec.Volumes) != 1 || pod.Spec.Volumes[0].Name != "workspace" {
		t.Fatalf("Volumes changed unexpectedly: %+v", pod.Spec.Volumes)
	}

	if len(pod.Spec.Containers) != 1 {
		t.Fatalf("Containers count changed unexpectedly: %+v", pod.Spec.Containers)
	}

	if pod.Spec.Containers[0].Image != "ansible:latest" {
		t.Errorf("Container image changed unexpectedly: %q", pod.Spec.Containers[0].Image)
	}

	if len(pod.Spec.Containers[0].Command) != 2 || pod.Spec.Containers[0].Command[0] != "/bin/sh" {
		t.Errorf("Container command changed unexpectedly: %+v", pod.Spec.Containers[0].Command)
	}
}

func TestApplyPodOverrides_NilIsNoop(t *testing.T) {
	pod := &corev1.Pod{
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: "job", Image: "ansible:latest"}},
		},
	}

	applyPodOverrides(pod, nil)

	if pod.Spec.Containers[0].Image != "ansible:latest" {
		t.Errorf("nil overrides should be a no-op, but something changed")
	}
}

func TestBuildEntrypointScript_EchoesCommandsAndRedactsURL(t *testing.T) {
	script, err := buildEntrypointScript(dispatch.JobAssignPayload{
		Executor: "opentofu",
		Repository: &dispatch.RepositorySpec{
			URL: "https://user:s3cr3t@example.com/repo.git",
		},
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, want := range []string{
		`printf '%s\n' '$ tofu init -input=false'`,
		"'tofu' 'init' '-input=false'",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("expected entrypoint script to contain %q, got:\n%s", want, script)
		}
	}

	if !strings.Contains(script, "$ git clone --depth 1 https://user:xxxxx@example.com/repo.git /workspace/repo") {
		t.Fatalf("expected the echoed clone URL to be redacted, got:\n%s", script)
	}

	if strings.Count(script, "s3cr3t") != 1 {
		t.Fatalf("expected the password only in the real clone command, got:\n%s", script)
	}
}
