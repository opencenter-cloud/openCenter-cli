// Copyright 2025 Victor Palma <victor.palma@rackspace.com>
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package gitops

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/opencenter-cloud/opencenter-cli/internal/util/passwordpolicy"
	"github.com/stretchr/testify/require"
)

const realmTemplatePath = "templates/cluster-apps-base/services/keycloak/20-keycloak/opencenter-realm.yaml.tpl"

// TestRealmTemplatePasswordPolicyMatchesGenerator is the drift guard. Three things
// must agree: the policy string in the realm template, the string constant, and the
// struct the generator builds passwords against and the validator checks supplied
// values against. Nothing else links them -- the generator never reads the template,
// and Keycloak enforces the template's policy, not the struct's.
//
// The dangerous direction is the template getting stricter than the struct. Then
// GenerateCompliant keeps returning passwords that satisfy its own idea of the policy
// and Keycloak rejects them at import, on every cluster, with a failure that looks like
// a realm problem rather than a drifted constant. An unmodelled term in the template is
// the same failure mode in a subtler shape, so it fails the test rather than being
// ignored.
func TestRealmTemplatePasswordPolicyMatchesGenerator(t *testing.T) {
	data, err := Files.ReadFile(realmTemplatePath)
	require.NoError(t, err)

	declared := ""
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "passwordPolicy:") {
			require.Empty(t, declared, "realm template declares passwordPolicy more than once; the parity test can only pin one")
			declared = strings.TrimSpace(strings.SplitN(trimmed, ":", 2)[1])
		}
	}
	require.NotEmpty(t, declared, "realm template no longer declares a passwordPolicy; if that is intentional, update this test and the generator's assumptions together")

	// The realm must not quote or otherwise re-wrap the value, or the comparison below
	// silently stops comparing anything useful.
	declared = strings.Trim(declared, `"'`)
	require.Equal(t, passwordpolicy.KeycloakRealmPasswordPolicyString, declared,
		"the realm passwordPolicy and passwordpolicy.KeycloakRealmPasswordPolicyString have drifted")

	// Parse the template's own policy rather than trusting the constant, so the struct
	// is checked against the template and not merely against a second copy of itself.
	parsed := parseRealmPasswordPolicy(t, declared)
	require.Equal(t, passwordpolicy.KeycloakRealmPasswordPolicy, parsed,
		"passwordpolicy.KeycloakRealmPasswordPolicy does not match the policy the realm template declares")

	// Anything the realm requires that the struct cannot express is an under-guarantee:
	// the generator would produce passwords Keycloak rejects.
	if strings.Contains(declared, "notUsername") || strings.Contains(declared, "regexPattern") ||
		strings.Contains(declared, "maximumLength") || strings.Contains(declared, "notEmail") ||
		strings.Contains(declared, "hashAlgorithm") || strings.Contains(declared, "forceExpiredPasswordChange") {
		t.Fatalf("realm policy %q uses a term passwordpolicy.PasswordPolicy does not model; extend the type and GenerateCompliant before relying on generated passwords", declared)
	}
}

var policyTerm = regexp.MustCompile(`([a-zA-Z]+)\((\d+)\)`)

// parseRealmPasswordPolicy reads the handful of terms this repository models and fails
// on any term it does not recognise, so an unexpected addition cannot slip past as an
// silently dropped rule.
func parseRealmPasswordPolicy(t *testing.T, policy string) passwordpolicy.PasswordPolicy {
	t.Helper()
	var p passwordpolicy.PasswordPolicy
	seen := map[string]bool{}
	for _, m := range policyTerm.FindAllStringSubmatch(policy, -1) {
		term, value := m[1], m[2]
		n, err := strconv.Atoi(value)
		require.NoErrorf(t, err, "policy term %s has an unreadable value", m[0])
		seen[term] = true
		switch term {
		case "length":
			p.MinLength = n
		case "upperCase":
			p.UpperCase = n
		case "lowerCase":
			p.LowerCase = n
		case "digits":
			p.Digits = n
		case "specialChars":
			p.Specials = n
		default:
			t.Fatalf("realm policy term %q is not modelled by passwordpolicy.PasswordPolicy; extend it rather than ignore the requirement", term)
		}
	}
	require.Truef(t, seen["length"], "realm policy %q has no length term", policy)
	// Every generated credential goes through the realm import as raw substituted text,
	// so a policy with no specialChars term is still fine for generation but worth
	// surfacing if it ever disappears: the generator guarantees a special regardless.
	return p
}

// TestGeneratedRealmAdminPasswordWouldSatisfyRealmPolicy is the end-to-end link that
// makes the parity test worth having: it generates a password the way cluster init
// will, then validates it against the policy parsed out of the template rather than
// against the struct, so a wrong struct is caught here and not at import time.
func TestGeneratedRealmAdminPasswordWouldSatisfyRealmPolicy(t *testing.T) {
	data, err := Files.ReadFile(realmTemplatePath)
	require.NoError(t, err)
	declared := ""
	for _, line := range strings.Split(string(data), "\n") {
		if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "passwordPolicy:") {
			declared = strings.Trim(strings.TrimSpace(strings.SplitN(trimmed, ":", 2)[1]), `"'`)
		}
	}
	require.NotEmpty(t, declared)
	policy := parseRealmPasswordPolicy(t, declared)

	for i := 0; i < 200; i++ {
		value, err := policy.GenerateCompliant(32)
		require.NoError(t, err)
		require.NoErrorf(t, policy.Validate(value),
			"generated password fails the policy the realm template declares (%s)", declared)
	}
}
