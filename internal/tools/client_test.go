// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"testing"

	"github.com/go-logr/logr"

	"github.com/cloudoperators/greenhouse-mcp/internal/mocks"
)

// newTestGreenhouse creates a Greenhouse backed by the given mock client.
func newTestGreenhouse(t *testing.T) (*Greenhouse, *mocks.MockClient) {
	t.Helper()
	mockClient := mocks.NewMockClient(t)
	greenhouse := &Greenhouse{
		Client: mockClient,
		log:    logr.Discard(),
	}
	return greenhouse, mockClient
}
