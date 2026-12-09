// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"github.com/go-logr/logr"

	"github.com/cloudoperators/greenhouse-mcp/internal/klient"
)

// Greenhouse is the domain object shared by all tool handlers. It wraps the
// klient.Client (which carries the shared Kubernetes client, logger, and the
// set of known Greenhouse kinds) and exposes it to handlers.
type Greenhouse struct {
	*klient.Client
	log logr.Logger
}

// NewGreenhouse builds the shared client via klient and wraps it.
func NewGreenhouse(log logr.Logger, apiServer string) (*Greenhouse, error) {
	c, err := klient.New(log, apiServer)
	if err != nil {
		return nil, err
	}
	return &Greenhouse{
		Client: c,
		log:    log,
	}, nil
}
