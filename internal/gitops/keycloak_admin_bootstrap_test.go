package gitops

import (
	"os"
	"path/filepath"
	"testing"

	v2 "github.com/opencenter-cloud/opencenter-cli/internal/config/v2"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// keycloakAdminSecretPath is where the master-realm credential Secret is
// rendered: the stage directory whose Flux Kustomization decrypts with sops-age.
func keycloakAdminSecretPath(repo, clusterName string) string {
	return filepath.Join(repo, "applications", "overlays", clusterName,
		"services", "keycloak", "20-keycloak", "keycloak-admin-credentials.yaml")
}

func renderKeycloakOverlay(t *testing.T, adminPassword string) (repo string, cfg v2.Config) {
	t.Helper()
	cfg = newDefaultServiceConfig(t)
	cfg.Secrets.Keycloak.AdminPassword = adminPassword
	repo = t.TempDir()
	cfg.OpenCenter.GitOps.Repository.LocalDir = repo
	require.NoError(t, RenderClusterApps(cfg))
	return repo, cfg
}

type keycloakAdminCR struct {
	Spec struct {
		BootstrapAdmin struct {
			User struct {
				Secret string `yaml:"secret"`
			} `yaml:"user"`
		} `yaml:"bootstrapAdmin"`
	} `yaml:"spec"`
}

func readKeycloakCRPatch(t *testing.T, repo, clusterName string) keycloakAdminCR {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repo, "applications", "overlays", clusterName,
		"services", "keycloak", "20-keycloak", "keycloak-cr-patch.yaml"))
	require.NoError(t, err)
	var cr keycloakAdminCR
	require.NoError(t, yaml.Unmarshal(data, &cr))
	return cr
}

// TestKeycloakAdminBootstrapSecretOnlyWhenConfigured guards the two halves of
// the same contract: the Secret and the CR field that references it must appear
// together and never on a placeholder. A CR pointing at a missing Secret wedges
// the operator; a Secret rendered from CHANGEME commits a stub credential that
// ScanGitOpsSecrets rejects.
func TestKeycloakAdminBootstrapSecretOnlyWhenConfigured(t *testing.T) {
	t.Run("placeholder password", func(t *testing.T) {
		repo, cfg := renderKeycloakOverlay(t, v2.PlaceholderSecret)

		_, err := os.Stat(keycloakAdminSecretPath(repo, cfg.ClusterName()))
		require.True(t, os.IsNotExist(err), "must not emit the admin Secret for the CHANGEME placeholder")

		cr := readKeycloakCRPatch(t, repo, cfg.ClusterName())
		require.Empty(t, cr.Spec.BootstrapAdmin.User.Secret, "CR must not reference an admin Secret that was not rendered")

		kustomization := mustReadFile(t, filepath.Join(repo, "applications", "overlays", cfg.ClusterName(),
			"services", "keycloak", "20-keycloak", "kustomization.yaml"))
		require.NotContains(t, kustomization, "keycloak-admin-credentials.yaml")
	})

	t.Run("empty password", func(t *testing.T) {
		repo, cfg := renderKeycloakOverlay(t, "")

		_, err := os.Stat(keycloakAdminSecretPath(repo, cfg.ClusterName()))
		require.True(t, os.IsNotExist(err), "must not emit an empty admin Secret")

		cr := readKeycloakCRPatch(t, repo, cfg.ClusterName())
		require.Empty(t, cr.Spec.BootstrapAdmin.User.Secret)
	})

	t.Run("password set", func(t *testing.T) {
		repo, cfg := renderKeycloakOverlay(t, "s3cr3t-admin-password")
		cfg.ClusterName()

		secret := mustReadFile(t, keycloakAdminSecretPath(repo, cfg.ClusterName()))
		require.Contains(t, secret, "kind: Secret")
		require.Contains(t, secret, "name: keycloak-admin-credentials")
		require.Contains(t, secret, "namespace: keycloak")
		require.Contains(t, secret, `username: "oc-admin"`, "the config default is the master-realm login")
		require.Contains(t, secret, `password: "s3cr3t-admin-password"`)

		// bootstrapAdmin.user.secret is a bare Secret NAME; the operator resolves
		// the username and password keys inside it itself.
		cr := readKeycloakCRPatch(t, repo, cfg.ClusterName())
		require.Equal(t, "keycloak-admin-credentials", cr.Spec.BootstrapAdmin.User.Secret)

		// Kustomize only applies what a kustomization lists, so an unlisted
		// Secret would exist in Git and never reach the cluster.
		kustomization := mustReadFile(t, filepath.Join(repo, "applications", "overlays", cfg.ClusterName(),
			"services", "keycloak", "20-keycloak", "kustomization.yaml"))
		require.Contains(t, kustomization, "- keycloak-admin-credentials.yaml")

		// The keycloak-cr stage is the consumer of this Secret and is the only
		// Keycloak path with sops decryption; without it the encrypted Secret
		// would be applied as ciphertext.
		flux := mustReadFile(t, filepath.Join(repo, "applications", "overlays", cfg.ClusterName(),
			"services", "fluxcd", "keycloak.yaml"))
		require.Contains(t, flux, "name: keycloak-cr")
		require.Contains(t, flux, "sops-age")
	})

	t.Run("explicit admin_user wins", func(t *testing.T) {
		cfg := newDefaultServiceConfig(t)
		cfg.Secrets.Keycloak.AdminPassword = "s3cr3t-admin-password"
		cfg.Secrets.Keycloak.AdminUser = "platform-owner"
		repo := t.TempDir()
		cfg.OpenCenter.GitOps.Repository.LocalDir = repo
		require.NoError(t, RenderClusterApps(cfg))

		secret := mustReadFile(t, keycloakAdminSecretPath(repo, cfg.ClusterName()))
		require.Contains(t, secret, `username: "platform-owner"`)
	})
}
