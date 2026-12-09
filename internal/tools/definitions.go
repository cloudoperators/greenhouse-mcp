// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package tools

import "github.com/modelcontextprotocol/go-sdk/mcp"

func schemaTool() *mcp.Tool {
	return &mcp.Tool{
		Name:  "get_schema",
		Title: "Get Greenhouse Resource Schema",
		Description: `Returns the OpenAPI v3 schema (all served versions) for any custom resource in the greenhouse.sap group.
Accepts 'kind' as the lowercase plural resource name (e.g. the plural of the resource you are working with).
Call this when generating or editing a resource: read the schema to learn required fields, types, enums, and defaults so the authored manifest matches the cluster's actual CRD version.
You do NOT need the schema to read existing resources — get_* output is self-describing. Only fetch the schema when producing or modifying a spec, or when a field's meaning or allowed values is genuinely unclear.`,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}
}

func clusterTool() *mcp.Tool {
	return &mcp.Tool{
		Name:  "get_cluster",
		Title: "Get Greenhouse Cluster",
		Description: `Retrieves a Greenhouse Cluster resource by name and namespace. A Cluster represents a remote Kubernetes cluster onboarded into the Greenhouse platform.
Returns JSON with: metadata, spec (accessMode), status (kubernetesVersion, bearerTokenValidity, statusConditions with Ready/HeadscaleReady states, nodes list).
Use this to check cluster health, connectivity, Kubernetes version, or node inventory. Requires 'name' (cluster name) and 'namespace' (Greenhouse organization).`,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}
}

func debugClusterTool() *mcp.Tool {
	return &mcp.Tool{
		Name:  "debug_cluster",
		Title: "Debug Greenhouse Cluster",
		Description: `Performs a comprehensive diagnostic of a Greenhouse Cluster in a single call.
Returns: onboardingType (kubeconfig, oidc, or oidc+workload-identity — when workload identity is enabled Flux mints ServiceAccount tokens itself via a ConfigMap rather than a static bearer token), kubernetesVersion, bearerTokenExpiry (omitted for workload-identity clusters), node summary (total/ready/notReady with per-node messages), all status conditions (type, status, reason, message, lastTransitionTime), and recent Kubernetes events.
Use this as the first tool when a user reports a cluster resource is not ready or a condition is false. Requires 'name' (cluster name) and 'namespace' (Greenhouse organization).`,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}
}

func catalogTool() *mcp.Tool {
	return &mcp.Tool{
		Name:  "get_catalog",
		Title: "Get Greenhouse Catalog",
		Description: `Retrieves a Greenhouse Catalog resource by name and namespace. A Catalog defines the Git repository sources from which PluginDefinitions are resolved into the organization.
Returns JSON with spec.sources (repository URLs, resource glob paths, git ref branch/tag/SHA, per-PluginDefinition overrides with alias, chart repository override, and optionsOverride), status.inventory (resolved PluginDefinitions per source with readiness), and status conditions.
If a PluginDefinition carries the label 'greenhouse.sap/catalog', call this tool with that label value as the catalog name to understand which sources manage it, which git ref is pinned, and what option defaults or repository overrides are active.
Requires 'name' (catalog name) and 'namespace' (Greenhouse organization).`,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}
}

func listCatalogsTool() *mcp.Tool {
	return &mcp.Tool{
		Name:  "list_catalogs",
		Title: "List Greenhouse Catalogs",
		Description: `Lists all Greenhouse Catalog resources in a namespace. Returns a JSON array where each item contains spec.sources (repository URLs, resource paths, git refs, overrides) and status conditions.
Use this to discover all catalogs in an organization or to find which catalog name to pass to get_catalog.
Requires 'namespace' (Greenhouse organization). Optionally accepts 'labelSelector' as comma-separated key=value pairs (e.g. env=prod,team=infra).`,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}
}
