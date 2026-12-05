package gitops

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	v2 "github.com/opencenter-cloud/opencenter-cli/internal/config/v2"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// realmPlaceholders parses spec.placeholders out of a rendered KeycloakRealmImport
// into "NAME" -> "<secret>/<key>", so assertions read as one indirection instead of
// a nested struct per call site. Shared with the kube-prometheus-stack tests, which
// guard the grafana-oauth client pairing through the same hop.
func realmPlaceholders(t *testing.T, realm string) map[string]string {
	t.Helper()
	var doc struct {
		Spec struct {
			Placeholders map[string]struct {
				Secret struct {
					Name string `yaml:"name"`
					Key  string `yaml:"key"`
				} `yaml:"secret"`
			} `yaml:"placeholders"`
		} `yaml:"spec"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(realm), &doc))
	out := make(map[string]string, len(doc.Spec.Placeholders))
	for name, ph := range doc.Spec.Placeholders {
		out[name] = ph.Secret.Name + "/" + ph.Secret.Key
	}
	return out
}

func realmAdminSecretPath(repo, clusterName string) string {
	return filepath.Join(repo, "applications", "overlays", clusterName,
		"services", "keycloak", "20-keycloak", "keycloak-realm-admin-credentials.yaml")
}

func renderRealmOverlay(t *testing.T, realmAdminPassword string) (repo string, realm string, cfg v2.Config) {
	t.Helper()
	cfg = newDefaultServiceConfig(t)
	cfg.Secrets.Keycloak.RealmAdminPassword = realmAdminPassword
	repo = t.TempDir()
	cfg.OpenCenter.GitOps.Repository.LocalDir = repo
	require.NoError(t, RenderClusterApps(cfg))
	data, err := os.ReadFile(filepath.Join(repo, "applications", "overlays", cfg.ClusterName(),
		"services", "keycloak", "20-keycloak", "opencenter-realm.yaml"))
	require.NoError(t, err)
	return repo, string(data), cfg
}

// TestKeycloakRealmAdminCredentialOnlyWhenConfigured guards the three-way symmetry
// of the realm admin credential. The Secret, the spec.placeholders entry and the
// credentials block must appear together and never apart: the operator declares
// each placeholder env var optional:false, so a placeholders entry with no Secret
// fails the import Job; and Keycloak leaves "${NAME}" verbatim when the variable is
// unset, so a credentials block with no placeholder seeds the literal string
// "${OC_ADMIN_PASSWORD}" as oc.admin's password. Neither failure is visible from a
// single rendered file.
func TestKeycloakRealmAdminCredentialOnlyWhenConfigured(t *testing.T) {
	for _, tc := range []struct {
		name     string
		password string
	}{
		{"placeholder", v2.PlaceholderSecret},
		{"empty", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, realm, cfg := renderRealmOverlay(t, tc.password)

			_, err := os.Stat(realmAdminSecretPath(repo, cfg.ClusterName()))
			require.Truef(t, os.IsNotExist(err), "must not emit the realm admin Secret for %s", tc.name)

			require.Empty(t, realmPlaceholders(t, realm)["OC_ADMIN_PASSWORD"],
				"a placeholders entry with no Secret stops the import Job")
			require.NotContains(t, realm, "credentials:",
				"an unresolved placeholder would become the literal password")
			require.NotContains(t, realm, "${OC_ADMIN_PASSWORD}")
			// The published default must never come back as a fallback.
			require.NotContains(t, realm, "ChangeMeImmediately123!")

			kustomization := mustReadFile(t, filepath.Join(repo, "applications", "overlays", cfg.ClusterName(),
				"services", "keycloak", "20-keycloak", "kustomization.yaml"))
			require.NotContains(t, kustomization, "keycloak-realm-admin-credentials.yaml")
		})
	}

	t.Run("password set", func(t *testing.T) {
		repo, realm, cfg := renderRealmOverlay(t, "realm-admin-password")

		secret := mustReadFile(t, realmAdminSecretPath(repo, cfg.ClusterName()))
		require.Contains(t, secret, "name: keycloak-realm-admin-credentials")
		// Placeholder env vars resolve with valueFrom.secretKeyRef, which is
		// namespace-local: the Secret must be a peer of the realm, not of the
		// observability Secrets that carry the same two client secrets.
		require.Contains(t, secret, "namespace: keycloak")
		require.Contains(t, secret, `password: "realm-admin-password"`)

		require.Equal(t, "keycloak-realm-admin-credentials/password",
			realmPlaceholders(t, realm)["OC_ADMIN_PASSWORD"])

		user := realmUserBlock(t, realm, "oc.admin")
		require.Contains(t, user, `value: "${OC_ADMIN_PASSWORD}"`)
		require.Contains(t, user, "temporary: true",
			"the operator must still force a first-login change")
		require.NotContains(t, user, "realm-admin-password",
			"the realm manifest must never hold the credential itself")
		// oc.admin's email defaults to admin@<cluster FQDN>; the old hardcoded
		// vendor address must never come back.
		require.Contains(t, user, "email: admin@"+cfg.OpenCenter.Cluster.ClusterFQDN)
		require.NotContains(t, user, "mpk-support@rackspace.com")

		kustomization := mustReadFile(t, filepath.Join(repo, "applications", "overlays", cfg.ClusterName(),
			"services", "keycloak", "20-keycloak", "kustomization.yaml"))
		require.Contains(t, kustomization, "- keycloak-realm-admin-credentials.yaml")
	})

	// Omitting the credential creates oc.admin without a password. The user must
	// still exist: the /cluster-admins group is what RBAC Manager maps, so dropping
	// the user to withhold a password would silently break cluster authorisation.
	t.Run("user still exists without a credential", func(t *testing.T) {
		_, realm, _ := renderRealmOverlay(t, v2.PlaceholderSecret)
		user := realmUserBlock(t, realm, "oc.admin")
		require.Contains(t, user, "enabled: true")
		require.Contains(t, user, "/cluster-admins")
		require.NotContains(t, user, "credentials:")
	})
}

// TestRealmAdminRoleHasNoSelfReference pins the fix for the realm `admin` role,
// which listed itself under composites.realm. Keycloak tolerated it, but a role
// that contains itself is not a grant.
func TestRealmAdminRoleHasNoSelfReference(t *testing.T) {
	_, realm, _ := renderRealmOverlay(t, v2.PlaceholderSecret)

	var doc struct {
		Spec struct {
			Realm struct {
				Roles struct {
					Realm []struct {
						Name       string `yaml:"name"`
						Composite  bool   `yaml:"composite"`
						Composites struct {
							Realm  []string `yaml:"realm"`
							Client map[string][]string
						} `yaml:"composites"`
					} `yaml:"realm"`
				} `yaml:"roles"`
			} `yaml:"realm"`
		} `yaml:"spec"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(realm), &doc))

	var adminRole *struct {
		Name       string `yaml:"name"`
		Composite  bool   `yaml:"composite"`
		Composites struct {
			Realm  []string `yaml:"realm"`
			Client map[string][]string
		} `yaml:"composites"`
	}
	for i := range doc.Spec.Realm.Roles.Realm {
		if doc.Spec.Realm.Roles.Realm[i].Name == "admin" {
			adminRole = &doc.Spec.Realm.Roles.Realm[i]
		}
	}
	require.NotNil(t, adminRole, "realm must still define the admin role")
	require.NotContains(t, adminRole.Composites.Realm, "admin",
		"the admin role must not list itself as a composite")
	require.NotEmpty(t, adminRole.Composites.Client,
		"the admin role's privileges are its client roles and must survive")
}

// TestRealmAdminUserHoldsAdminRealmRole pins the realm `admin` role grant. The realm
// defines that role with its privileges as client-role composites, and until this grant
// nobody held it (verified on a live cluster: zero users, zero groups), so day-2 realm
// operations meant handing out the cluster-wide master-realm credential. oc.admin now
// holds it, which makes it a realm-scoped console administrator. Three facts are
// asserted together because a change to any one silently changes who administers what:
// the user holds the role, the role still carries its composites (an empty role is a
// grant of nothing), and the user keeps the /cluster-admins group that RBAC Manager
// maps. The grant is on the USER on purpose -- no group declares role mappings, so
// moving it to /cluster-admins would reach nobody.
func TestRealmAdminUserHoldsAdminRealmRole(t *testing.T) {
	// The grant is unconditional: no credential and a configured credential must
	// render the same roles, because the user exists either way.
	for _, password := range []string{v2.PlaceholderSecret, "realm-admin-password"} {
		t.Run(fmt.Sprintf("password_configured=%t", password != v2.PlaceholderSecret), func(t *testing.T) {
			_, realm, _ := renderRealmOverlay(t, password)

			var doc struct {
				Spec struct {
					Realm struct {
						Users []struct {
							Username   string   `yaml:"username"`
							RealmRoles []string `yaml:"realmRoles"`
							Groups     []string `yaml:"groups"`
						} `yaml:"users"`
						Roles struct {
							Realm []struct {
								Name       string `yaml:"name"`
								Composites struct {
									Client map[string][]string `yaml:"client"`
								} `yaml:"composites"`
							} `yaml:"realm"`
						} `yaml:"roles"`
					} `yaml:"realm"`
				} `yaml:"spec"`
			}
			require.NoError(t, yaml.Unmarshal([]byte(realm), &doc))

			var adminUser *struct {
				Username   string   `yaml:"username"`
				RealmRoles []string `yaml:"realmRoles"`
				Groups     []string `yaml:"groups"`
			}
			granted := 0
			for i := range doc.Spec.Realm.Users {
				u := &doc.Spec.Realm.Users[i]
				if u.Username == "oc.admin" {
					adminUser = u
				}
				if slices.Contains(u.RealmRoles, "admin") {
					granted++
				}
			}
			require.NotNil(t, adminUser, "realm must still define user oc.admin")
			require.Contains(t, adminUser.RealmRoles, "admin",
				"oc.admin must hold the admin realm role so realm administration does not need the master credential")
			require.Contains(t, adminUser.Groups, "/cluster-admins",
				"the group RBAC Manager maps is what makes this same user a cluster administrator")
			require.Equal(t, 1, granted, "only oc.admin may hold the admin realm role")

			var composites map[string][]string
			for _, r := range doc.Spec.Realm.Roles.Realm {
				if r.Name == "admin" {
					composites = r.Composites.Client
				}
			}
			require.NotEmpty(t, composites,
				"the admin role's privileges are its client-role composites and must survive")
			require.Contains(t, composites["realm-management"], "manage-realm",
				"the grant is worthless without the realm-management roles it is granted for")
		})
	}
}

// realmUserBlock returns the YAML of one realm user up to the next sibling entry.
func realmUserBlock(t *testing.T, realm, username string) string {
	t.Helper()
	marker := "- username: " + username + "\n"
	start := strings.Index(realm, marker)
	require.Positive(t, start, "realm must define user %s", username)
	rest := realm[start+len(marker):]
	if next := strings.Index(rest, "\n      - username:"); next >= 0 {
		rest = rest[:next]
	}
	return realm[start : start+len(marker)+len(rest)]
}
