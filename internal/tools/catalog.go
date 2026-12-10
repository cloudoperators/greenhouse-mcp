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

// listOptions builds controller-runtime list options from a ListArgs, applying
// the namespace and an optional label selector.
func listOptions(args ListArgs) ([]client.ListOption, error) {
	opts := []client.ListOption{client.InNamespace(args.Namespace)}
	if args.LabelSelector != "" {
		labels, err := utils.ParseLabelSelector(args.LabelSelector)
		if err != nil {
			return nil, err
		}
		opts = append(opts, labels)
	}
	return opts, nil
}

func (g *Greenhouse) getCatalog(ctx context.Context, _ *mcp.CallToolRequest, args GetArgs) (*mcp.CallToolResult, any, error) {
	catalog := &greenhousev1alpha1.Catalog{}
	key := client.ObjectKey{Name: args.Name, Namespace: args.Namespace}
	if err := g.Get(ctx, key, catalog); err != nil {
		g.log.Error(err, "failed to get catalog", "name", args.Name, "namespace", args.Namespace)
		return nil, nil, utils.KubeErr(err)
	}

	catalog.SetManagedFields(nil)
	utils.CleanAnnotations(catalog)

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: utils.MarshalToJSON(catalog)},
		},
	}, nil, nil
}

func (g *Greenhouse) listCatalogs(ctx context.Context, _ *mcp.CallToolRequest, args ListArgs) (*mcp.CallToolResult, any, error) {
	opts, err := listOptions(args)
	if err != nil {
		return nil, nil, err
	}

	list := &greenhousev1alpha1.CatalogList{}
	if err := g.List(ctx, list, opts...); err != nil {
		g.log.Error(err, "failed to list catalogs", "namespace", args.Namespace)
		return nil, nil, utils.KubeErr(err)
	}

	for i := range list.Items {
		list.Items[i].SetManagedFields(nil)
		utils.CleanAnnotations(&list.Items[i])
	}

	items := list.Items
	if items == nil {
		items = []greenhousev1alpha1.Catalog{}
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: utils.MarshalToJSON(items)},
		},
	}, nil, nil
}

func (g *Greenhouse) debugCatalog(ctx context.Context, _ *mcp.CallToolRequest, args GetArgs) (*mcp.CallToolResult, any, error) {
	report := newPluginCatalogDebugger(g.Client, g.log).
		forCatalog(ctx, args.Name, args.Namespace).
		withSourceChains(ctx).
		build()

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: utils.MarshalToJSON(report)},
		},
	}, nil, nil
}
