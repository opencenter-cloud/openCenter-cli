package gitops

import (
	"fmt"
	"slices"
	"testing"

	v2 "github.com/opencenter-cloud/opencenter-cli/internal/config/v2"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// keycloakInstalledClientScopes lists scope names a scope list may reference without
// declaring them. It holds one entry, offline_access, by explicit ruling: it is
// verified present on a live cluster although the template has never declared it as a
// client scope (the template declares the offline_access REALM ROLE and a scopeMappings
// entry naming the scope), and the "Client scope not found" warning the import logged
// for it was attributed to declaration order, not to absence. Everything else must be
// declared, which is what the tests below enforce. If a fresh-cluster import ever warns
// about offline_access again, declare the scope in the template and drop it from this
// list.
var keycloakInstalledClientScopes = []string{"offline_access"}

// TestRealmClientScopeReferencesAreDeclared is the generalised guard for the class of
// defect that made the realm import log "Client scope not found" for scope after scope.
// A realm representation that declares its own clientScopes list tells Keycloak that
// list is COMPLETE: the import does not install its built-in scopes alongside it, yet
// the realm's defaultDefaultClientScopes/defaultOptionalClientScopes and each client's
// defaultClientScopes/optionalClientScopes still named stock scopes that were never
// declared. The import tolerates that silently -- it logs and moves on -- and the
// damage is invisible: on the live test cluster the undeclared service_account scope
// meant the opencenter client's service-account user never materialised.
//
// So: every name a scope list references must be declared, or be on the short
// Keycloak-installed exemption list above. A future edit that adds a dangling reference
// fails here instead of shipping a realm whose import warns.
func TestRealmClientScopeReferencesAreDeclared(t *testing.T) {
	_, realm, _ := renderRealmOverlay(t, v2.PlaceholderSecret)

	var doc struct {
		Spec struct {
			Realm struct {
				ClientScopes []struct {
					Name            string `yaml:"name"`
					ProtocolMappers []struct {
						Name           string `yaml:"name"`
						ProtocolMapper string `yaml:"protocolMapper"`
					} `yaml:"protocolMappers"`
				} `yaml:"clientScopes"`
				DefaultDefaultClientScopes  []string `yaml:"defaultDefaultClientScopes"`
				DefaultOptionalClientScopes []string `yaml:"defaultOptionalClientScopes"`
				Clients                     []struct {
					ClientID             string   `yaml:"clientId"`
					DefaultClientScopes  []string `yaml:"defaultClientScopes"`
					OptionalClientScopes []string `yaml:"optionalClientScopes"`
				} `yaml:"clients"`
				// Realm-level role scope mappings name a client scope too: Keycloak
				// resolves the clientScope of a scopeMapping against the declared
				// clientScopes list, so an undeclared name here dangles the same way a
				// scope list reference does.
				ScopeMappings []struct {
					ClientScope string `yaml:"clientScope"`
				} `yaml:"scopeMappings"`
			} `yaml:"realm"`
		} `yaml:"spec"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(realm), &doc),
		"the rendered realm manifest must parse as YAML")

	declared := make([]string, 0, len(doc.Spec.Realm.ClientScopes))
	for _, scope := range doc.Spec.Realm.ClientScopes {
		require.NotEmpty(t, scope.Name, "a declared clientScope has no name")
		require.NotContains(t, declared, scope.Name,
			"clientScope %q is declared twice", scope.Name)
		declared = append(declared, scope.Name)
	}
	require.NotEmpty(t, declared, "the realm declares no clientScopes at all")

	// The exemption list is a deliberate hole in the invariant, so pin its size and
	// keep it from going stale: an entry that has since been declared in the template
	// must be dropped, otherwise the hole silently stays wide after the reason for it
	// is gone.
	require.Len(t, keycloakInstalledClientScopes, 1,
		"keycloakInstalledClientScopes must hold exactly offline_access: it is exempted only "+
			"because it was verified live-present without being declared, per the comment above "+
			"the realm's defaultOptionalClientScopes in "+realmTemplatePath+"; anything else must "+
			"be declared, so declare it in the template instead of exempting it here")
	for _, exempt := range keycloakInstalledClientScopes {
		require.NotContainsf(t, declared, exempt,
			"%q is on the Keycloak-installed exemption list but the realm now declares it as a "+
				"client scope: drop it from keycloakInstalledClientScopes (see the comment above the "+
				"realm's defaultOptionalClientScopes in %s explaining the exemption) so the exemption "+
				"stays exactly as wide as the template comment justifies", exempt, realmTemplatePath)
	}

	// Every reference, tagged with where it came from so a failure names the list.
	type ref struct{ list, scope string }
	refs := []ref{}
	for _, scope := range doc.Spec.Realm.DefaultDefaultClientScopes {
		refs = append(refs, ref{"realm.defaultDefaultClientScopes", scope})
	}
	for _, scope := range doc.Spec.Realm.DefaultOptionalClientScopes {
		refs = append(refs, ref{"realm.defaultOptionalClientScopes", scope})
	}
	for _, mapping := range doc.Spec.Realm.ScopeMappings {
		require.NotEmpty(t, mapping.ClientScope, "a realm scopeMappings entry names no clientScope")
		refs = append(refs, ref{"realm.scopeMappings[].clientScope", mapping.ClientScope})
	}
	require.NotEmpty(t, doc.Spec.Realm.Clients, "the realm declares no clients")
	for _, client := range doc.Spec.Realm.Clients {
		for _, scope := range client.DefaultClientScopes {
			refs = append(refs, ref{fmt.Sprintf("client %s defaultClientScopes", client.ClientID), scope})
		}
		for _, scope := range client.OptionalClientScopes {
			refs = append(refs, ref{fmt.Sprintf("client %s optionalClientScopes", client.ClientID), scope})
		}
	}
	require.NotEmpty(t, refs, "no client-scope reference found; did the realm shape change?")

	allowed := append(slices.Clone(declared), keycloakInstalledClientScopes...)
	for _, r := range refs {
		require.Containsf(t, allowed, r.scope,
			"%s references client scope %q, which the realm does not declare: Keycloak "+
				"treats a declared clientScopes list as complete, so this reference dangles, "+
				"the import logs \"Client scope not found\" and whatever depended on the scope "+
				"silently does not exist. Declare the scope or drop the reference. Declared: %v",
			r.list, r.scope, declared)
	}

	// The two stock scopes the realm used to reference but that only serve SAML or
	// nothing here at all must stay out, as must the four whose claims no consumer
	// reads. Pinning them here stops a "helpful" re-add of the whole stock list.
	for _, pruned := range []string{"address", "phone", "organization", "microprofile-jwt", "role_list", "saml_organization"} {
		for _, r := range refs {
			require.NotEqualf(t, pruned, r.scope,
				"%s references client scope %q again: nothing consumes its claims and it is not "+
					"declared, so the reference is dead weight and an import warning", r.list, pruned)
		}
	}
}

// TestRealmDeclaresServiceAccountClientScope pins the scope whose absence broke the
// opencenter service account. The client sets serviceAccountsEnabled: true and lists
// service_account in its defaultClientScopes, so Keycloak needs the scope with its
// oidc-userserviceaccountstore-mapper to create service-account-opencenter.
func TestRealmDeclaresServiceAccountClientScope(t *testing.T) {
	_, realm, _ := renderRealmOverlay(t, v2.PlaceholderSecret)

	var doc struct {
		Spec struct {
			Realm struct {
				ClientScopes []struct {
					Name            string `yaml:"name"`
					Protocol        string `yaml:"protocol"`
					ProtocolMappers []struct {
						Name           string            `yaml:"name"`
						ProtocolMapper string            `yaml:"protocolMapper"`
						Config         map[string]string `yaml:"config"`
					} `yaml:"protocolMappers"`
				} `yaml:"clientScopes"`
			} `yaml:"realm"`
		} `yaml:"spec"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(realm), &doc))

	var matches []int
	for i, scope := range doc.Spec.Realm.ClientScopes {
		if scope.Name == "service_account" {
			matches = append(matches, i)
		}
	}
	require.Len(t, matches, 1, "the realm must declare service_account exactly once")

	scope := doc.Spec.Realm.ClientScopes[matches[0]]
	require.Equal(t, "openid-connect", scope.Protocol)
	require.Len(t, scope.ProtocolMappers, 1,
		"the stock service_account scope carries exactly one mapper")
	mapper := scope.ProtocolMappers[0]
	require.Equal(t, "service_account", mapper.Name)
	require.Equal(t, "oidc-userserviceaccountstore-mapper", mapper.ProtocolMapper,
		"this mapper is what makes the service account usable on REST endpoints")
	for _, claim := range []string{"access.token.claim", "id.token.claim", "userinfo.token.claim"} {
		require.Equal(t, "true", mapper.Config[claim],
			"the service_account mapper must emit %s", claim)
	}
}
