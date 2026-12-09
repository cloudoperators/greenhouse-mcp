// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"context"
	"fmt"
	"strings"

	greenhousev1alpha1 "github.com/cloudoperators/greenhouse/api/v1alpha1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/cloudoperators/greenhouse-mcp/internal/utils"
)

// ListCatalogArgs holds the arguments for listing Catalog resources.
type ListCatalogArgs struct {
	Namespace     string `json:"namespace" jsonschema:"Greenhouse organization to list catalogs in"`
	LabelSelector string `json:"labelSelector,omitempty" jsonschema:"optional label selector in key=value format, multiple pairs comma-separated (e.g. env=prod,team=infra)"`
}

func parseLabelSelector(selector string) (client.MatchingLabels, error) {
	labels := client.MatchingLabels{}
	if selector == "" {
		return labels, nil
	}
	for pair := range strings.SplitSeq(selector, ",") {
		parts := strings.SplitN(strings.TrimSpace(pair), "=", 2)
		if len(parts) != 2 || parts[0] == "" {
			return nil, fmt.Errorf("invalid label selector %q: expected key=value", pair)
		}
		labels[parts[0]] = parts[1]
	}
	return labels, nil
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

func (g *Greenhouse) listCatalogs(ctx context.Context, _ *mcp.CallToolRequest, args ListCatalogArgs) (*mcp.CallToolResult, any, error) {
	list := &greenhousev1alpha1.CatalogList{}

	listOpts := []client.ListOption{client.InNamespace(args.Namespace)}
	if args.LabelSelector != "" {
		labels, err := parseLabelSelector(args.LabelSelector)
		if err != nil {
			return nil, nil, err
		}
		listOpts = append(listOpts, labels)
	}

	if err := g.List(ctx, list, listOpts...); err != nil {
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
