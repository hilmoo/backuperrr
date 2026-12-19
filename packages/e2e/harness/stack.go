package harness

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/moby/moby/client"
	tc "github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	tokenBytes     = 24
	passwordBytes  = 12
	suffixBytes    = 4
	volumeIDBytes  = 3
	storageDir     = "/storage"
	controllerPort = "8080/tcp"
	gatewayPort    = "8321/tcp"
	// ControllerAPI is the controller's API as containers on the stack network reach it.
	ControllerAPI = "http://controller:8080/api"
	// GatewayURL is the gateway as agents and the worker reach it.
	GatewayURL   = "http://gateway:8321"
	syncInterval = "2s"
	appUser      = "1000:1000"
)

func Keep() bool { return os.Getenv("E2E_KEEP") != "" }

// Stack is the controller, worker and gateway every test shares, on one network.
type Stack struct {
	Network    *tc.DockerNetwork
	Controller *tc.DockerContainer
	Worker     *tc.DockerContainer
	Gateway    *tc.DockerContainer
	API        *API
	// OperatorKey and OperatorPub are the operator age pair the worker seals recovery kits to.
	OperatorKey []byte
	OperatorPub []byte

	docker  *tc.DockerClient
	suffix  string
	volumes []string
}

// StartStack starts the shared stack. On error the caller still calls Close.
func StartStack(ctx context.Context) (*Stack, error) {
	if Keep() {
		_ = os.Setenv("TESTCONTAINERS_RYUK_DISABLED", "true")
	}
	docker, err := tc.NewDockerClientWithOpts(ctx)
	if err != nil {
		return nil, err
	}
	s := &Stack{
		Network: nil, Controller: nil, Worker: nil, Gateway: nil, API: nil, OperatorKey: nil, OperatorPub: nil,
		docker: docker, suffix: RandomHex(suffixBytes), volumes: nil,
	}
	if err = checkImages(ctx, docker); err != nil {
		return s, err
	}
	if s.Network, err = network.New(ctx); err != nil {
		return s, fmt.Errorf("network: %w", err)
	}
	storage, auth, err := s.sharedVolumes(ctx)
	if err != nil {
		return s, err
	}
	workerKey, err := s.keys(ctx)
	if err != nil {
		return s, err
	}
	adminToken := RandomHex(tokenBytes)
	workerToken := RandomHex(tokenBytes)
	if err = s.startController(ctx, adminToken, workerToken); err != nil {
		return s, err
	}
	if err = s.startGateway(ctx, storage, auth); err != nil {
		return s, err
	}
	if err = s.startWorker(ctx, storage, auth, workerKey, workerToken); err != nil {
		return s, err
	}
	endpoint, err := s.Controller.PortEndpoint(ctx, controllerPort, "http")
	if err != nil {
		return s, err
	}
	s.API = NewAPI(endpoint+"/api", adminToken)
	return s, nil
}

// Close prints where the containers are with E2E_KEEP, and otherwise removes everything.
func (s *Stack) Close(ctx context.Context) {
	if s == nil {
		return
	}
	defer s.docker.Close()
	if Keep() {
		for _, c := range []*tc.DockerContainer{s.Controller, s.Worker, s.Gateway} {
			if c != nil {
				name := containerName(ctx, c)
				fmt.Fprintln(os.Stderr, "kept container", name)
			}
		}
		fmt.Fprintln(os.Stderr, "kept volumes", strings.Join(s.volumes, " "))
		return
	}
	for _, c := range []*tc.DockerContainer{s.Worker, s.Gateway, s.Controller} {
		if c != nil {
			_ = c.Terminate(ctx)
		}
	}
	for _, v := range s.volumes {
		_, _ = s.docker.VolumeRemove(ctx, v, client.VolumeRemoveOptions{Force: true})
	}
	if s.Network != nil {
		_ = s.Network.Remove(ctx)
	}
}

func (s *Stack) Diagnostics(ctx context.Context) string {
	var b strings.Builder
	for name, c := range map[string]*tc.DockerContainer{"controller": s.Controller, "worker": s.Worker} {
		if c != nil {
			fmt.Fprintf(&b, "--- %s (last %d lines)\n%s\n", name, logTailLines, tail(Logs(ctx, c), logTailLines))
		}
	}
	return b.String()
}

func (s *Stack) WorkerLog(ctx context.Context) string { return Logs(ctx, s.Worker) }

func (s *Stack) volume(ctx context.Context, name string) (string, error) {
	full := "e2e-" + name + "-" + s.suffix
	if _, err := s.docker.VolumeCreate(ctx, client.VolumeCreateOptions{
		Name: full, Driver: "", DriverOpts: nil, Labels: map[string]string{"backuperrr-e2e": s.suffix},
		ClusterVolumeSpec: nil,
	}); err != nil {
		return "", fmt.Errorf("volume %s: %w", full, err)
	}
	s.volumes = append(s.volumes, full)
	return full, nil
}

// NewVolume creates a volume that Close removes with the stack.
func (s *Stack) NewVolume(t testing.TB, name string) string {
	t.Helper()
	v, err := s.volume(t.Context(), name+"-"+RandomHex(volumeIDBytes))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// sharedVolumes are owned by uid 1000: Docker creates mount points missing from an image as root.
func (s *Stack) sharedVolumes(ctx context.Context) (string, string, error) {
	storage, err := s.volume(ctx, "storage")
	if err != nil {
		return "", "", err
	}
	auth, err := s.volume(ctx, "gateway-auth")
	if err != nil {
		return "", "", err
	}
	c, code, err := RunToExit(
		ctx,
		BusyboxImage,
		tc.WithCmd("sh", "-c", "touch /auth/htpasswd && chown -R 1000:1000 /storage /auth"),
		withMounts(
			[]Mount{
				{Volume: storage, Target: storageDir, ReadOnly: false},
				{Volume: auth, Target: "/auth", ReadOnly: false},
			},
		),
	)
	if c != nil {
		defer func() { _ = c.Terminate(ctx) }()
	}
	if err == nil && code != 0 {
		err = fmt.Errorf("exit %d: %s", code, Logs(ctx, c))
	}
	if err != nil {
		return "", "", fmt.Errorf("prepare volumes: %w", err)
	}
	return storage, auth, nil
}

func (s *Stack) keys(ctx context.Context) ([]byte, error) {
	c, code, err := RunToExit(ctx, WorkerImage(),
		tc.WithEntrypoint("sh", "-c", "mkdir -p /tmp/k && "+
			"backupctl keygen --out /tmp/k/operator.key --pub /tmp/k/operator.pub && "+
			"backupctl keygen --out /tmp/k/identity.age"),
	)
	if c != nil {
		defer func() { _ = c.Terminate(ctx) }()
	}
	if err == nil && code != 0 {
		err = fmt.Errorf("exit %d: %s", code, Logs(ctx, c))
	}
	if err != nil {
		return nil, fmt.Errorf("keygen: %w", err)
	}
	if s.OperatorKey, err = ReadFile(ctx, c, "/tmp/k/operator.key"); err != nil {
		return nil, err
	}
	if s.OperatorPub, err = ReadFile(ctx, c, "/tmp/k/operator.pub"); err != nil {
		return nil, err
	}
	return ReadFile(ctx, c, "/tmp/k/identity.age")
}

func (s *Stack) startController(ctx context.Context, adminToken, workerToken string) error {
	var err error
	s.Controller, err = tc.Run(ctx, ControllerImage(),
		network.WithNetwork([]string{"controller"}, s.Network),
		tc.WithExposedPorts(controllerPort),
		tc.WithEnv(map[string]string{
			"SECRET":              RandomHex(tokenBytes),
			"ADMIN_PASSWORD":      RandomHex(passwordBytes),
			"ADMIN_TOKEN":         adminToken,
			"WORKER_TOKEN":        workerToken,
			"MIGRATE_ON_START":    "true",
			"CHECK_INTERVAL":      syncInterval,
			"ANOMALY_MIN_HISTORY": "2",
			"PUBLIC_URL":          "http://controller:8080",
		}),
		tc.WithWaitStrategy(wait.ForHTTP("/api/health").WithPort(controllerPort).
			WithStatusCodeMatcher(func(status int) bool { return status == http.StatusNoContent })),
	)
	if err != nil {
		return fmt.Errorf("controller: %w", err)
	}
	return nil
}

func (s *Stack) startGateway(ctx context.Context, storage, auth string) error {
	var err error
	s.Gateway, err = tc.Run(
		ctx,
		RcloneImage,
		network.WithNetwork([]string{"gateway"}, s.Network),
		withUser(appUser),
		tc.WithEnv(map[string]string{"HOME": "/tmp"}),
		tc.WithCmd("serve", "restic", "--append-only", "--private-repos",
			"--htpasswd", "/auth/htpasswd", "--addr", ":8321", storageDir),
		withMounts(
			[]Mount{
				{Volume: storage, Target: storageDir, ReadOnly: false},
				{Volume: auth, Target: "/auth", ReadOnly: true},
			},
		),
		tc.WithExposedPorts(gatewayPort),
		tc.WithWaitStrategy(wait.ForListeningPort(gatewayPort)),
	)
	if err != nil {
		return fmt.Errorf("gateway: %w", err)
	}
	return nil
}

func (s *Stack) startWorker(ctx context.Context, storage, auth string, identity []byte, token string) error {
	config := `state_db: /state/worker.db
identity_file: /etc/worker/identity.age
recovery_recipients_file: /etc/worker/operator.pub
storage_root: /storage
gateway_url: ` + GatewayURL + `
gateway_htpasswd: /gateway-auth/htpasswd
max_snapshot_skew: 24h
retention: { keep_within: 336h, keep_daily: 7, keep_weekly: 4, keep_monthly: 12 }
schedule: { freshness: "@every 3s", prune: "@every 5s" }
repos: []
`
	var err error
	s.Worker, err = tc.Run(
		ctx,
		WorkerImage(),
		network.WithNetwork([]string{"worker"}, s.Network),
		withFiles([]File{
			{Path: "/etc/worker/config.yaml", Content: []byte(config), Mode: readableByAppUser},
			{Path: "/etc/worker/identity.age", Content: identity, Mode: readableByAppUser},
			{Path: "/etc/worker/operator.pub", Content: s.OperatorPub, Mode: readableByAppUser},
		}),
		withMounts(
			[]Mount{
				{Volume: storage, Target: storageDir, ReadOnly: false},
				{Volume: auth, Target: "/gateway-auth", ReadOnly: false},
			},
		),
		tc.WithEnv(map[string]string{
			"WORKER_CONFIG":         "/etc/worker/config.yaml",
			"WORKER_CONTROLLER_URL": ControllerAPI,
			"WORKER_TOKEN":          token,
			"WORKER_SYNC_INTERVAL":  syncInterval,
		}),
	)
	if err != nil {
		return fmt.Errorf("worker: %w", err)
	}
	return nil
}

func RandomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(errors.Join(errors.New("crypto/rand"), err))
	}
	return hex.EncodeToString(b)
}
