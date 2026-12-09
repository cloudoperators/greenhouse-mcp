// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"context"

	greenhousev1alpha1 "github.com/cloudoperators/greenhouse/api/v1alpha1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/cloudoperators/greenhouse-mcp/internal/utils"
)

func (g *Greenhouse) getPluginDefinition(ctx context.Context, _ *mcp.CallToolRequest, args GetArgs) (*mcp.CallToolResult, any, error) {
	pd := &greenhousev1alpha1.PluginDefinition{}
	key := client.ObjectKey{Name: args.Name, Namespace: args.Namespace}
	if err := g.Get(ctx, key, pd); err != nil {
		g.log.Error(err, "failed to get plugin definition", "name", args.Name, "namespace", args.Namespace)
		return nil, nil, utils.KubeErr(err)
	}

	pd.SetManagedFields(nil)
	utils.CleanAnnotations(pd)

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: utils.MarshalToJSON(pd)},
		},
	}, nil, nil
}

func (g *Greenhouse) listPluginDefinitions(ctx context.Context, _ *mcp.CallToolRequest, args ListArgs) (*mcp.CallToolResult, any, error) {
	opts, err := listOptions(args)
	if err != nil {
		return nil, nil, err
	}

	list := &greenhousev1alpha1.PluginDefinitionList{}
	if err := g.List(ctx, list, opts...); err != nil {
		g.log.Error(err, "failed to list plugin definitions", "namespace", args.Namespace)
		return nil, nil, utils.KubeErr(err)
	}

	for i := range list.Items {
		list.Items[i].SetManagedFields(nil)
		utils.CleanAnnotations(&list.Items[i])
	}

	items := list.Items
	if items == nil {
		items = []greenhousev1alpha1.PluginDefinition{}
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: utils.MarshalToJSON(items)},
		},
	}, nil, nil
}

func (g *Greenhouse) debugPluginDefinition(ctx context.Context, _ *mcp.CallToolRequest, args GetArgs) (*mcp.CallToolResult, any, error) {
	report := newPluginCatalogDebugger(g.Client, g.log).
		forPluginDefinition(ctx, args.Name, args.Namespace).
		withChartAvailability(ctx).
		build()

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: utils.MarshalToJSON(report)},
		},
	}, nil, nil
}
