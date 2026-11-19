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

// Package passwordpolicy models the Keycloak realm password policy this repository
// generates and validates credentials against.
//
// It is a leaf package -- no internal/... imports -- specifically so internal/config/v2
// and internal/cluster can both reach the policy. Those two are the generator that runs
// at cluster init and the validation that runs at cluster validate, and they cannot
// share internal/util/crypto: crypto imports internal/security, which imports
// internal/config, which imports internal/config/v2. Importing that from config/v2 is a
// compile-time cycle, so anything wanting the policy has to get it from here instead,
// without dragging that chain with it.
package passwordpolicy

import (
	crand "crypto/rand"
	"fmt"
	"math/big"
	"strings"
)

// PasswordPolicy is a minimum length plus per-character-class minimums: the shape of
// realm policy this repository generates and validates against. It is NOT a parser
// for Keycloak's password_policy grammar, which also has notUsername, maximumLength,
// regexPattern and others -- a policy using those is simply outside what is modelled
// here, and the parity test keeps this struct pinned to the one policy the realm
// template actually declares rather than pretending to interpret it.
//
// This exists because a credential for a Keycloak *user* is governed by the realm
// policy, unlike an OIDC client secret or a database password. A random 32-character
// value from PasswordCharset violates it about 6% of the time -- roughly 1 in 16 --
// which is measurably worse than the ~2.8% the class sizes alone imply, because
// GenerateRandomPassword indexes with `byte % 70` and 70 does not divide 256; the
// specials and digits sit at the tail of the charset, exactly where that under-samples.
// See TestGenerateRandomPasswordCanViolateRealmPolicy. Generating a user password that
// way makes correctness depend on chance, which is what GenerateCompliant is for.
type PasswordPolicy struct {
	MinLength int
	UpperCase int
	LowerCase int
	Digits    int
	Specials  int
}

// KeycloakRealmPasswordPolicy is the policy the opencenter realm declares in
// opencenter-realm.yaml.tpl. Keyed off this constant so the generator, the
// validator and the template cannot drift apart silently; the parity test lives in
// internal/gitops, which is where the embedded template is reachable from.
var KeycloakRealmPasswordPolicy = PasswordPolicy{
	MinLength: 12,
	UpperCase: 1,
	LowerCase: 1,
	Digits:    1,
	Specials:  1,
}

// KeycloakRealmPasswordPolicyString is that policy in the form Keycloak's realm
// representation expects, kept beside the struct so the two cannot be edited apart.
const KeycloakRealmPasswordPolicyString = "length(12) and upperCase(1) and lowerCase(1) and digits(1) and specialChars(1)"

// PasswordCharset is the alphabet both GenerateRandomPassword and PasswordPolicy's
// GenerateCompliant draw from, declared once so the character-class slices below can
// index it and the two generators cannot drift apart.
//
// It excludes quote and backslash, which matters beyond entropy: the realm import
// substitutes these values into the realm JSON as raw text with no escaping, so a
// quote in a credential would corrupt the document Keycloak is about to parse.
const PasswordCharset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#$%^&*"

// The charset is laid out as contiguous class blocks and the slices below partition
// it by offset. TestPasswordPolicyCharsetLayout asserts the partition covers the
// charset exactly and each block holds exactly its class; reordering or extending the
// constant without moving the offsets would otherwise silently make GenerateCompliant
// guarantee the wrong classes.
var (
	policyLower   = PasswordCharset[:26]
	policyUpper   = PasswordCharset[26:52]
	policyDigits  = PasswordCharset[52:62]
	policySpecial = PasswordCharset[62:]
)

// GenerateCompliant returns a random password of the given length that satisfies the
// policy by construction: one character per required class is placed first and the
// remainder filled from the full alphabet, then the result is shuffled so the
// guaranteed characters carry no positional signal.
//
// A length below MinLength is raised to it rather than rejected: the caller asked for
// a shorter password but the policy sets a floor, and silently returning a compliant
// password is friendlier than failing an init for a difference of a few characters.
// The one unsatisfiable case -- the class minimums summing above the length -- returns
// an error instead of producing a value that would fail, because no arrangement of
// characters can satisfy it.
func (p PasswordPolicy) GenerateCompliant(length int) (string, error) {
	required := p.UpperCase + p.LowerCase + p.Digits + p.Specials
	if minimum := p.MinLength; length < minimum {
		length = minimum
	}
	if length < required {
		return "", fmt.Errorf("password policy requires %d characters but length is %d", required, length)
	}

	chars := make([]byte, 0, length)
	for _, class := range []struct {
		name  string
		need  int
		chars string
	}{
		{"uppercase", p.UpperCase, policyUpper},
		{"lowercase", p.LowerCase, policyLower},
		{"digit", p.Digits, policyDigits},
		{"special", p.Specials, policySpecial},
	} {
		if class.need == 0 {
			continue
		}
		if class.chars == "" {
			return "", fmt.Errorf("password policy requires %s characters but the generation charset contains none", class.name)
		}
		pick, err := randomFrom(class.chars, class.need)
		if err != nil {
			return "", err
		}
		chars = append(chars, pick...)
	}
	fill, err := randomFrom(PasswordCharset, length-len(chars))
	if err != nil {
		return "", err
	}
	chars = append(chars, fill...)

	if err := shuffleBytes(chars); err != nil {
		return "", err
	}
	return string(chars), nil
}

// Validate reports whether value satisfies the policy. The error names every class
// that falls short rather than the first, because the operator is fixing this by
// hand from a secret manager and a single-error message costs another round trip.
//
// "Special" is counted the way Keycloak counts it -- any non-alphanumeric character,
// not just the eight this package generates -- so a hand-supplied password using a
// symbol outside the generation charset is accepted rather than refused for no
// reason. Quote and backslash are still rejected: they are special characters to
// Keycloak, but the realm import substitutes this value into the realm JSON as raw
// text with no escaping, so either would corrupt the document Keycloak parses. That
// is the one place where matching Keycloak's leniency trades a validation nuisance
// for a failed import.
func (p PasswordPolicy) Validate(value string) error {
	if strings.ContainsAny(value, "\"\\") {
		return fmt.Errorf("contains a double quote or backslash, which the realm import cannot substitute safely")
	}

	var upper, lower, digits, specials int
	for _, r := range value {
		switch {
		case r >= 'A' && r <= 'Z':
			upper++
		case r >= 'a' && r <= 'z':
			lower++
		case r >= '0' && r <= '9':
			digits++
		default:
			specials++
		}
	}

	var missing []string
	if n := p.MinLength - len(value); n > 0 {
		missing = append(missing, fmt.Sprintf("length: at least %d (short by %d)", p.MinLength, n))
	}
	for _, c := range []struct {
		name string
		have int
		need int
	}{
		{"an uppercase letter", upper, p.UpperCase},
		{"a lowercase letter", lower, p.LowerCase},
		{"a digit", digits, p.Digits},
		{"a special character", specials, p.Specials},
	} {
		if c.need > 0 && c.have < c.need {
			missing = append(missing, fmt.Sprintf("%s (have %d, need %d)", c.name, c.have, c.need))
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("does not satisfy the realm password policy, missing: %s", strings.Join(missing, "; "))
	}
	return nil
}

func randomFrom(alphabet string, n int) ([]byte, error) {
	out := make([]byte, n)
	max := big.NewInt(int64(len(alphabet)))
	for i := range out {
		idx, err := crand.Int(crand.Reader, max)
		if err != nil {
			return nil, fmt.Errorf("failed to generate random bytes: %w", err)
		}
		out[i] = alphabet[idx.Int64()]
	}
	return out, nil
}

// shuffleBytes is a Fisher-Yates shuffle over crypto/rand. Math/rand would be
// reproducible within a process run, which is the wrong property for the step whose
// whole purpose is removing the position of the guaranteed characters.
func shuffleBytes(b []byte) error {
	for i := len(b) - 1; i > 0; i-- {
		j, err := crand.Int(crand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return fmt.Errorf("failed to generate random bytes: %w", err)
		}
		b[i], b[j.Int64()] = b[j.Int64()], b[i]
	}
	return nil
}
