// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"testing"

	"github.com/go-logr/logr"

	"github.com/cloudoperators/greenhouse-mcp/internal/klient"
	"github.com/cloudoperators/greenhouse-mcp/internal/mocks"
)

// newTestGreenhouse creates a Greenhouse backed by the given mock client, with
// the standard Greenhouse kinds registered so schema lookups resolve.
func newTestGreenhouse(t *testing.T) (*Greenhouse, *mocks.MockClient) {
	t.Helper()
	mockClient := mocks.NewMockClient(t)
	greenhouse := &Greenhouse{
		Client: klient.NewTestClient(mockClient, logr.Discard(),
			"clusters", "catalogs", "plugins", "plugindefinitions"),
		log: logr.Discard(),
	}
	return greenhouse, mockClient
}
