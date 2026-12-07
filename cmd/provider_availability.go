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

package cmd

import (
	"fmt"
	"strings"
)

// checkProviderAvailability returns an error if the given provider is planned
// but not yet implemented. Planned providers (aws, gcp, azure) are rejected
// with a message listing every provider the CLI actually accepts.
func checkProviderAvailability(provider string) error {
	provider = strings.ToLower(strings.TrimSpace(provider))
	planned := map[string]bool{"aws": true, "gcp": true, "azure": true}
	if planned[provider] {
		return fmt.Errorf("provider %q is planned for a future release and not yet available. "+
			"Supported providers: openstack, vmware, kind, baremetal, magnum", provider)
	}
	return nil
}
