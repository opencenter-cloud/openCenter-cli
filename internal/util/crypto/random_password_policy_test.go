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

package crypto

// This test sits in package crypto rather than beside the policy it checks, because the
// flaw it pins down belongs to crypto's GenerateRandomPassword, not to the policy. The
// policy itself lives in internal/util/passwordpolicy -- a leaf package so config/v2
// can reach it -- and this file imports it; passwordpolicy imports nothing internal, so
// crypto -> passwordpolicy cannot join the config/v2 -> crypto -> security -> config ->
// config/v2 cycle.

import (
	"testing"

	"github.com/opencenter-cloud/opencenter-cli/internal/util/passwordpolicy"
)

// TestGenerateRandomPasswordCanViolateRealmPolicy documents why GenerateCompliant
// exists. It asserts the flaw is real rather than pinning a rate: if the charset ever
// changes so random draws cannot violate the policy, this test fails and the arithmetic
// gets revisited instead of quietly going stale.
//
// The measured rate is about 6% -- roughly 1 in 16 -- not the ~2.8% (1 in 36) the
// arithmetic on an unbiased charset gives. GenerateRandomPassword indexes with
// `byte % 70` and 70 does not divide 256, so the 46 characters in the low indices get
// 4/256 of the byte space and the last 24 get 3/256. The specials sit at the very end
// and digits just before them, so both classes are systematically under-represented:
// P(special) is 0.094 per character rather than 0.114, which is what pushes the
// violation rate to about twice the naive figure. P(no special over 32 chars) is
// 4.3% and P(no digit) 1.9%.
func TestGenerateRandomPasswordCanViolateRealmPolicy(t *testing.T) {
	p := passwordpolicy.KeycloakRealmPasswordPolicy
	g := NewAgeKeyGenerator()
	violations := 0
	const draws = 20000
	for i := 0; i < draws; i++ {
		value, err := g.GenerateRandomPassword(32)
		if err != nil {
			t.Fatal(err)
		}
		if p.Validate(value) != nil {
			violations++
		}
	}
	if violations == 0 {
		t.Fatalf("no random password violated the realm policy in %d draws; revisit the ~1-in-16 claim", draws)
	}
	t.Logf("GenerateRandomPassword violated the realm policy %d/%d draws (%.2f%%)",
		violations, draws, 100*float64(violations)/float64(draws))
}
