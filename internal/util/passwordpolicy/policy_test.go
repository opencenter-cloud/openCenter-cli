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

package passwordpolicy

import (
	"strings"
	"testing"
)

// TestPasswordPolicyCharsetLayout pins the offset partition of PasswordCharset. The
// class blocks are taken by index, so reordering or extending the constant without
// moving the offsets would silently make GenerateCompliant guarantee the wrong
// classes -- it would still return a password, and that password would still satisfy
// Validate, because both sides would be reading the same wrong blocks. Asserting the
// blocks against the characters themselves is the only way to catch that.
func TestPasswordPolicyCharsetLayout(t *testing.T) {
	if got := len(policyLower) + len(policyUpper) + len(policyDigits) + len(policySpecial); got != len(PasswordCharset) {
		t.Fatalf("class blocks cover %d characters, charset has %d", got, len(PasswordCharset))
	}
	if joined := policyLower + policyUpper + policyDigits + policySpecial; joined != PasswordCharset {
		t.Errorf("class blocks are not a contiguous partition of the charset\n got: %s\nwant: %s", joined, PasswordCharset)
	}
	for name, block := range map[string]string{
		"lower": policyLower, "upper": policyUpper, "digits": policyDigits, "special": policySpecial,
	} {
		for _, r := range block {
			switch name {
			case "lower":
				if r < 'a' || r > 'z' {
					t.Errorf("policyLower contains %q", r)
				}
			case "upper":
				if r < 'A' || r > 'Z' {
					t.Errorf("policyUpper contains %q", r)
				}
			case "digits":
				if r < '0' || r > '9' {
					t.Errorf("policyDigits contains %q", r)
				}
			default:
				if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
					t.Errorf("policySpecial contains alphanumeric %q", r)
				}
			}
		}
	}
	// Quote and backslash must stay out of the charset: the realm import substitutes
	// these values into the realm JSON as raw text, so either would corrupt it.
	if strings.ContainsAny(PasswordCharset, "\"\\") {
		t.Error("PasswordCharset must not contain a double quote or backslash")
	}
}

func TestPasswordPolicyValidate(t *testing.T) {
	p := KeycloakRealmPasswordPolicy
	tests := []struct {
		name    string
		value   string
		wantErr string // "" means valid; otherwise a substring of the error
	}{
		{"compliant", "Abcdefghij1!", ""},
		{"longer than minimum", strings.Repeat("a", 30) + "B1!", ""},
		{"symbol outside generated charset counts as special", "Abcdefghij1~", ""},
		{"too short", "Ab1!", "length"},
		{"missing uppercase", "abcdefghijkl1!", "uppercase"},
		{"missing lowercase", "ABCDEFGHIJKL1!", "lowercase"},
		{"missing digit", "Abcdefghijkl!", "digit"},
		{"missing special", "Abcdefghijkl1", "special"},
		{"missing several names them all", "abcdefgh", "uppercase"},
		{"quote rejected for substitution safety", `Abcdefghij1"`, "double quote or backslash"},
		{"backslash rejected for substitution safety", `Abcdefghij1\`, "double quote or backslash"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := p.Validate(tc.value)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate(%q) = %v, want nil", tc.value, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Validate(%q) = nil, want error mentioning %q", tc.value, tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("Validate(%q) error = %q, want it to mention %q", tc.value, err, tc.wantErr)
			}
		})
	}
}

// TestPasswordPolicyValidateNamesEveryViolation checks the error is actionable in one
// pass: the operator is fixing this by hand from a secret manager, so reporting only
// the first missing class costs another round trip per class.
func TestPasswordPolicyValidateNamesEveryViolation(t *testing.T) {
	err := KeycloakRealmPasswordPolicy.Validate("abcdefgh")
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"length", "uppercase", "digit", "special"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %q: %v", want, err)
		}
	}
}

func TestGenerateCompliant(t *testing.T) {
	p := KeycloakRealmPasswordPolicy
	for _, length := range []int{0, 8, 12, 32, 64} {
		value, err := p.GenerateCompliant(length)
		if err != nil {
			t.Fatalf("GenerateCompliant(%d): %v", length, err)
		}
		// Lengths under the policy floor are raised to it, never returned shorter.
		want := length
		if want < p.MinLength {
			want = p.MinLength
		}
		if len(value) != want {
			t.Errorf("GenerateCompliant(%d) returned %d characters, want %d", length, len(value), want)
		}
		if err := p.Validate(value); err != nil {
			t.Errorf("GenerateCompliant(%d) produced a non-compliant password: %v", length, err)
		}
	}
}

// TestGenerateCompliantNeverViolatesPolicy is the point of the type. GenerateRandom
// Password fails the same assertion on roughly 1 in 16 draws, which is why a user
// password is not generated with it; 2000 iterations makes a regression essentially
// certain to show.
func TestGenerateCompliantNeverViolatesPolicy(t *testing.T) {
	p := KeycloakRealmPasswordPolicy
	seen := make(map[string]bool, 500)
	for i := 0; i < 2000; i++ {
		value, err := p.GenerateCompliant(32)
		if err != nil {
			t.Fatalf("iteration %d: %v", i, err)
		}
		if err := p.Validate(value); err != nil {
			t.Fatalf("iteration %d produced a non-compliant password: %v", i, err)
		}
		if seen[value] {
			t.Fatalf("iteration %d repeated a password; generation is not random", i)
		}
		seen[value] = true
	}
}

// TestGenerateCompliantShufflesGuaranteedCharacters guards the shuffle. Without it the
// first four characters are one per class in fixed order, which leaks structure into
// every password this function produces.
func TestGenerateCompliantShufflesGuaranteedCharacters(t *testing.T) {
	p := KeycloakRealmPasswordPolicy
	prefixes := make(map[string]bool)
	for i := 0; i < 200; i++ {
		value, err := p.GenerateCompliant(32)
		if err != nil {
			t.Fatal(err)
		}
		prefixes[value[:4]] = true
	}
	if len(prefixes) < 150 {
		t.Errorf("only %d distinct 4-character prefixes across 200 passwords; output looks ordered", len(prefixes))
	}
}

func TestGenerateCompliantUnsatisfiablePolicy(t *testing.T) {
	// Four required classes cannot fit in a policy floor of 2.
	p := PasswordPolicy{MinLength: 2, UpperCase: 1, LowerCase: 1, Digits: 1, Specials: 1}
	if _, err := p.GenerateCompliant(1); err == nil {
		t.Error("expected an error for a policy whose class minimums exceed the length")
	}
}

// TestKeycloakRealmPasswordPolicySelfConsistent keeps the struct and the string form
// from being edited apart. The stronger check -- that both match the realm template --
// lives in internal/gitops, which is where the embedded template is reachable.
func TestKeycloakRealmPasswordPolicySelfConsistent(t *testing.T) {
	want := "length(12) and upperCase(1) and lowerCase(1) and digits(1) and specialChars(1)"
	if KeycloakRealmPasswordPolicyString != want {
		t.Errorf("KeycloakRealmPasswordPolicyString = %q, want %q", KeycloakRealmPasswordPolicyString, want)
	}
	p := KeycloakRealmPasswordPolicy
	if p.MinLength != 12 || p.UpperCase != 1 || p.LowerCase != 1 || p.Digits != 1 || p.Specials != 1 {
		t.Errorf("KeycloakRealmPasswordPolicy %+v does not match %q", p, want)
	}
}
