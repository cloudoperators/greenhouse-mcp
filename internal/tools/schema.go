// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/cloudoperators/greenhouse-mcp/internal/klient"
	"github.com/cloudoperators/greenhouse-mcp/internal/utils"
)

// GetArgs holds the name/namespace pair common to all single-resource tool calls.
type GetArgs struct {
	Name      string `json:"name" jsonschema:"name of the resource to retrieve"`
	Namespace string `json:"namespace" jsonschema:"namespace the resource lives in (the Greenhouse organization)"`
}

// ListArgs holds the namespace and optional label selector common to all
// list tool calls.
type ListArgs struct {
	Namespace     string `json:"namespace" jsonschema:"Greenhouse organization (namespace) to list resources in"`
	LabelSelector string `json:"labelSelector,omitempty" jsonschema:"optional label selector in key=value format, multiple pairs comma-separated (e.g. env=prod,team=infra)"`
}

// SchemaArgs selects which Greenhouse CRD schema to return.
type SchemaArgs struct {
	Kind string `json:"kind" jsonschema:"the lowercase plural resource name of a custom resource in the greenhouse.sap group"`
}

// getSchema returns the versioned OpenAPI v3 schema for the CRD backing the
// requested Greenhouse resource kind.
func (g *Greenhouse) getSchema(ctx context.Context, _ *mcp.CallToolRequest, args SchemaArgs) (*mcp.CallToolResult, any, error) {
	kind := strings.ToLower(strings.TrimSpace(args.Kind))
	if !g.SupportsKind(kind) {
		return nil, nil, fmt.Errorf("unsupported kind %q: expected one of %s", args.Kind, strings.Join(sortedKinds(g), ", "))
	}
	crdName := kind + "." + klient.GreenhouseGroup

	crd := &apiextensionsv1.CustomResourceDefinition{}
	if err := g.Get(ctx, client.ObjectKey{Name: crdName}, crd); err != nil {
		g.log.Error(err, "failed to get CRD", "name", crdName)
		return nil, nil, utils.KubeErr(err)
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: utils.MarshalToJSON(crd.Spec.Versions)},
		},
	}, nil, nil
}

func sortedKinds(g *Greenhouse) []string {
	kinds := g.Kinds()
	sort.Strings(kinds)
	return kinds
}
