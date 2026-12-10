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

func (g *Greenhouse) getPlugin(ctx context.Context, _ *mcp.CallToolRequest, args GetArgs) (*mcp.CallToolResult, any, error) {
	plugin := &greenhousev1alpha1.Plugin{}
	key := client.ObjectKey{Name: args.Name, Namespace: args.Namespace}
	if err := g.Get(ctx, key, plugin); err != nil {
		g.log.Error(err, "failed to get plugin", "name", args.Name, "namespace", args.Namespace)
		return nil, nil, utils.KubeErr(err)
	}

	plugin.SetManagedFields(nil)
	utils.CleanAnnotations(plugin)

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: utils.MarshalToJSON(plugin)},
		},
	}, nil, nil
}

func (g *Greenhouse) listPlugins(ctx context.Context, _ *mcp.CallToolRequest, args ListArgs) (*mcp.CallToolResult, any, error) {
	opts, err := listOptions(args)
	if err != nil {
		return nil, nil, err
	}

	list := &greenhousev1alpha1.PluginList{}
	if err := g.List(ctx, list, opts...); err != nil {
		g.log.Error(err, "failed to list plugins", "namespace", args.Namespace)
		return nil, nil, utils.KubeErr(err)
	}

	for i := range list.Items {
		list.Items[i].SetManagedFields(nil)
		utils.CleanAnnotations(&list.Items[i])
	}

	items := list.Items
	if items == nil {
		items = []greenhousev1alpha1.Plugin{}
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: utils.MarshalToJSON(items)},
		},
	}, nil, nil
}

type DebugPluginArgs struct {
	Name          string `json:"name" jsonschema:"name of the Plugin to debug"`
	Namespace     string `json:"namespace" jsonschema:"namespace the Plugin lives in (the Greenhouse organization)"`
	WithInventory bool   `json:"withInventory,omitempty" jsonschema:"when true, include the list of Kubernetes resources the HelmRelease deployed; omitted by default"`
}

func (g *Greenhouse) debugPlugin(ctx context.Context, _ *mcp.CallToolRequest, args DebugPluginArgs) (*mcp.CallToolResult, any, error) {
	report := newPluginDebugger(g.Client, g.log, args.WithInventory).
		withPlugin(ctx, args.Name, args.Namespace).
		withPluginDefinition(ctx).
		withCluster(ctx).
		withHelmRelease(ctx, args.Name, args.Namespace).
		withEvents(ctx, args.Name, args.Namespace).
		build()

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: utils.MarshalToJSON(report)},
		},
	}, nil, nil
}
