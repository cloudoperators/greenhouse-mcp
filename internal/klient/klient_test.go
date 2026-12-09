// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package klient

import (
	"testing"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
)

func TestDiscoverGreenhouseKinds(t *testing.T) {
	kinds := discoverGreenhouseKinds(scheme)

	// Core Greenhouse kinds should be present as lowercase plurals.
	for _, want := range []string{"clusters", "catalogs", "plugins", "plugindefinitions"} {
		_, ok := kinds[want]
		assert.Truef(t, ok, "expected kind %q to be discovered", want)
	}

	// List types, meta options, and non-greenhouse kinds must be excluded.
	for _, notWant := range []string{"clusterlists", "createoptionss", "configmaps", "watchevents"} {
		_, ok := kinds[notWant]
		assert.Falsef(t, ok, "did not expect kind %q", notWant)
	}
}

func TestSupportsKind(t *testing.T) {
	c := NewTestClient(nil, logr.Discard(), "clusters", "catalogs")

	assert.True(t, c.SupportsKind("clusters"))
	assert.True(t, c.SupportsKind("Clusters")) // case-insensitive
	assert.False(t, c.SupportsKind("plugins"))
}
