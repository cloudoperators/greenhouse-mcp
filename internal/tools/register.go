// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"fmt"

	"github.com/go-logr/logr"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func RegisterTools(log logr.Logger, server *mcp.Server) error {
	greenhouse, err := NewGreenhouse(log)
	if err != nil {
		return fmt.Errorf("initializing greenhouse client: %w", err)
	}

	registerToolHandlers(server, greenhouse)
	return nil
}

func registerToolHandlers(server *mcp.Server, greenhouse *Greenhouse) {
	mcp.AddTool(server, clusterTool(), greenhouse.getCluster)
	mcp.AddTool(server, listClustersTool(), greenhouse.listClusters)
	mcp.AddTool(server, debugClusterTool(), greenhouse.debugCluster)
	mcp.AddTool(server, catalogTool(), greenhouse.getCatalog)
	mcp.AddTool(server, listCatalogsTool(), greenhouse.listCatalogs)
	mcp.AddTool(server, debugCatalogTool(), greenhouse.debugCatalog)
	mcp.AddTool(server, pluginDefinitionTool(), greenhouse.getPluginDefinition)
	mcp.AddTool(server, listPluginDefinitionsTool(), greenhouse.listPluginDefinitions)
	mcp.AddTool(server, debugPluginDefinitionTool(), greenhouse.debugPluginDefinition)
	mcp.AddTool(server, pluginTool(), greenhouse.getPlugin)
	mcp.AddTool(server, listPluginsTool(), greenhouse.listPlugins)
	mcp.AddTool(server, debugPluginTool(), greenhouse.debugPlugin)
	mcp.AddTool(server, schemaTool(), greenhouse.getSchema)
}
