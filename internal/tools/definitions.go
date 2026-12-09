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

func listClustersTool() *mcp.Tool {
	return &mcp.Tool{
		Name:  "list_clusters",
		Title: "List Greenhouse Clusters",
		Description: `Lists all Greenhouse Cluster resources in a namespace. Returns a JSON array where each item contains spec (accessMode) and status (kubernetesVersion, statusConditions, nodes).
Use this to discover all clusters onboarded into an organization or to find a cluster name before calling get_cluster or debug_cluster.
Requires 'namespace' (Greenhouse organization). Optionally accepts 'labelSelector' as comma-separated key=value pairs (e.g. env=prod,team=infra).`,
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

func debugCatalogTool() *mcp.Tool {
	return &mcp.Tool{
		Name:  "debug_catalog",
		Title: "Debug Greenhouse Catalog",
		Description: `Performs a comprehensive diagnostic of a Greenhouse Catalog by walking the Flux reconcile chain of every source it manages, in a single call.
Fetches: (1) the Catalog and its status conditions, (2) for each source in status.inventory, the live GitRepository, ArtifactGenerator, ExternalArtifact, and Kustomization — each with its Ready condition and recent Kubernetes events.
Returns a structured JSON report: kind, name, namespace, conditions, and sources. Each entry in sources has: source (the inventory grouping key), broken (true if any resource in the chain is not ready), hint (remediation when deterministic), and resources (the ordered chain). Each resource has kind, name, ready, reason, message, rootCause, and recentEvents.
Key diagnostic fields:
- resources[].rootCause: true on the first non-ready resource in a source's chain. Resources are ordered upstream-first (GitRepository → ArtifactGenerator → ExternalArtifact → Kustomization), so the rootCause is the real failure and anything after it is a downstream cascade. Diagnose the rootCause, not the cascade.
- resources[].message: the verbatim controller error. Expect signatures such as invalid git ref ("couldn't find remote ref"), private repository auth failure ("JSON web token could not be decoded"), certificate errors, artifact generation copy failures, and Kustomization apply failures — including a PluginDefinition's options being rejected by an admission webhook.
Use this as the first tool when a Catalog is not ready, or when PluginDefinitions it should provide are missing or flip-flopping. Requires 'name' (catalog name) and 'namespace' (Greenhouse organization).`,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}
}

func pluginDefinitionTool() *mcp.Tool {
	return &mcp.Tool{
		Name:  "get_plugin_definition",
		Title: "Get Greenhouse PluginDefinition",
		Description: `Retrieves a Greenhouse PluginDefinition resource by name and namespace. A PluginDefinition describes an installable plugin — its helm chart reference, version, UI application spec, option definitions, and status conditions.
Returns the full JSON resource including its labels. To answer which Catalog a PluginDefinition belongs to, read these labels directly from this cheap single GET — no debug tool needed: 'greenhouse.sap/catalog' is the managing Catalog name and 'greenhouse.sap/catalog-source' is the specific source within that Catalog.
Use this to inspect the full details of a PluginDefinition — its helm chart version, available options, oci chart replication to the registry mirror, or to investigate catalog ownership. Requires 'name' and 'namespace'.`,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}
}

func listPluginDefinitionsTool() *mcp.Tool {
	return &mcp.Tool{
		Name:  "list_plugin_definitions",
		Title: "List Greenhouse PluginDefinitions",
		Description: `Lists all Greenhouse PluginDefinition resources in a namespace. Returns a JSON array where each item contains spec (helm chart reference, version, options) and labels (e.g. greenhouse.sap/catalog indicating the managing Catalog).
Use this to discover installable plugins in an organization, compare versions, or find which PluginDefinitions a given Catalog manages by filtering on the greenhouse.sap/catalog label.
Requires 'namespace' (Greenhouse organization). Optionally accepts 'labelSelector' as comma-separated key=value pairs (e.g. greenhouse.sap/catalog=observability-latest).`,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}
}

func debugPluginDefinitionTool() *mcp.Tool {
	return &mcp.Tool{
		Name:  "debug_plugin_definition",
		Title: "Debug Greenhouse PluginDefinition",
		Description: `Performs a comprehensive diagnostic of a Greenhouse PluginDefinition's chart resolution chain in a single call.
Fetches: (1) the PluginDefinition and its status conditions, (2) the OCIReplicationReady and HelmChartReady conditions, (3) the live Flux HelmChart it drives with its Ready condition and recent Kubernetes events, (4) the managing Catalog name from the 'greenhouse.sap/catalog' label when present.
Returns a structured JSON report: kind, name, namespace, catalog (when the PluginDefinition is managed by a Catalog), conditions, and sources. sources holds one chain for chart availability with: broken, hint (remediation when deterministic), and resources (OCIReplicationReady → HelmChartReady → the Flux HelmChart). Each resource has kind, name, ready, reason, message, rootCause, and recentEvents.
Key diagnostic fields:
- sources[].resources[].rootCause: true on the first non-ready link — OCI replication to the registry mirror, the HelmChart condition, or the Flux HelmChart pull. Diagnose the rootCause; later links fail as a cascade.
- sources[].hint: set when the evidence matches the garbage-collection failure — the chart was replicated to the registry mirror before (OCIReplicationReady succeeded, lastSyncedArtifact Replicated) but the registry mirror can no longer serve it ("not found" / "denied" / "repository does not exist"). The hint is to re-trigger replication by setting the greenhouse.sap/reconcile annotation to the current timestamp.
- resources[].message: the verbatim controller error, including upstream chart pull errors and OCI replication failures.
Use this as the first tool when a PluginDefinition is not ready or its chart cannot be pulled. Requires 'name' and 'namespace'.`,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}
}
