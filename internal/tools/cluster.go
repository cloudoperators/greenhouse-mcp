// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"context"
	"sort"

	greenhouseapis "github.com/cloudoperators/greenhouse/api"
	greenhousemetav1alpha1 "github.com/cloudoperators/greenhouse/api/meta/v1alpha1"
	greenhousev1alpha1 "github.com/cloudoperators/greenhouse/api/v1alpha1"
	"github.com/go-logr/logr"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/fields"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/cloudoperators/greenhouse-mcp/internal/utils"
)

const (
	conditionTypeFetch = "FetchError"
	statusError        = "Error"

	timestampFormat = "2006-01-02T15:04:05Z"
	maxRecentEvents = 10
)

type statusCondition struct {
	Type               string `json:"type"`
	Status             string `json:"status"`
	Reason             string `json:"reason,omitempty"`
	Message            string `json:"message,omitempty"`
	LastTransitionTime string `json:"lastTransitionTime,omitempty"`
}

type eventEntry struct {
	Type    string `json:"type"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
	Time    string `json:"time"`
}

type nodesSummary struct {
	Total    int            `json:"total"`
	Ready    int            `json:"ready"`
	NotReady []nodeNotReady `json:"notReady,omitempty"`
}

type nodeNotReady struct {
	Name    string `json:"name"`
	Message string `json:"message"`
}

type clusterDebugReport struct {
	Name              string            `json:"name"`
	Namespace         string            `json:"namespace"`
	KubernetesVersion string            `json:"kubernetesVersion"`
	OnboardingType    string            `json:"onboardingType"`
	BearerTokenExpiry string            `json:"bearerTokenExpiry,omitempty"`
	Nodes             *nodesSummary     `json:"nodes,omitempty"`
	Conditions        []statusCondition `json:"conditions"`
	RecentEvents      []eventEntry      `json:"recentEvents"`
}

type clusterDebugger struct {
	client client.Client
	log    logr.Logger
	report clusterDebugReport
}

func newClusterDebugger(c client.Client, log logr.Logger) *clusterDebugger {
	return &clusterDebugger{client: c, log: log}
}

func (d *clusterDebugger) withCluster(ctx context.Context, name, namespace string) *clusterDebugger {
	cluster := &greenhousev1alpha1.Cluster{}
	if err := d.client.Get(ctx, client.ObjectKey{Name: name, Namespace: namespace}, cluster); err != nil {
		d.log.Error(err, "failed to get cluster", "name", name, "namespace", namespace)
		d.report = clusterDebugReport{
			Name:      name,
			Namespace: namespace,
			Conditions: []statusCondition{
				{Type: conditionTypeFetch, Status: statusError, Message: utils.KubeErr(err).Error()},
			},
		}
		return d
	}

	connectivity := cluster.Annotations[greenhouseapis.ClusterConnectivityAnnotation]
	workloadIdentity := cluster.Annotations[greenhouseapis.ClusterWorkloadIdentityAnnotation] == greenhouseapis.ClusterWorkloadIdentityEnabled
	onboardingType := connectivity
	if connectivity == greenhouseapis.ClusterConnectivityOIDC && workloadIdentity {
		onboardingType = "oidc+workload-identity"
	}

	report := clusterDebugReport{
		Name:              cluster.Name,
		Namespace:         cluster.Namespace,
		KubernetesVersion: cluster.Status.KubernetesVersion,
		OnboardingType:    onboardingType,
		Conditions:        extractGreenhouseConditions(cluster.Status.Conditions),
	}

	// Bearer token expiry is only relevant for non-workload-identity clusters.
	if !workloadIdentity && !cluster.Status.BearerTokenExpirationTimestamp.IsZero() {
		report.BearerTokenExpiry = cluster.Status.BearerTokenExpirationTimestamp.Format(timestampFormat)
	}

	if cluster.Status.Nodes != nil {
		ns := &nodesSummary{
			Total: cluster.Status.Nodes.Total,
			Ready: cluster.Status.Nodes.Ready,
		}
		for _, n := range cluster.Status.Nodes.NotReady {
			ns.NotReady = append(ns.NotReady, nodeNotReady{Name: n.Name, Message: n.Message})
		}
		report.Nodes = ns
	}

	d.report = report
	return d
}

func (d *clusterDebugger) withEvents(ctx context.Context, name, namespace string) *clusterDebugger {
	eventList := &corev1.EventList{}
	fieldSelector := fields.AndSelectors(
		fields.OneTermEqualSelector(utils.EventInvolvedObjectName, name),
		fields.OneTermEqualSelector(utils.EventInvolvedObjectKind, utils.ClusterKind),
	)
	if err := d.client.List(ctx, eventList,
		client.InNamespace(namespace),
		client.MatchingFieldsSelector{Selector: fieldSelector},
	); err != nil {
		d.log.V(2).Info("could not list cluster events", "name", name, "error", err)
		return d
	}
	d.report.RecentEvents = recentEvents(eventList.Items, maxRecentEvents)
	return d
}

func extractGreenhouseConditions(conditions []greenhousemetav1alpha1.Condition) []statusCondition {
	var result []statusCondition
	for _, c := range conditions {
		result = append(result, statusCondition{
			Type:               string(c.Type),
			Status:             string(c.Status),
			Reason:             string(c.Reason),
			Message:            c.Message,
			LastTransitionTime: c.LastTransitionTime.Format(timestampFormat),
		})
	}
	return result
}

func recentEvents(events []corev1.Event, limit int) []eventEntry {
	sort.Slice(events, func(i, j int) bool {
		return events[i].LastTimestamp.After(events[j].LastTimestamp.Time)
	})
	var entries []eventEntry
	for i, e := range events {
		if i >= limit {
			break
		}
		entries = append(entries, eventEntry{
			Type:    e.Type,
			Reason:  e.Reason,
			Message: e.Message,
			Time:    e.LastTimestamp.Format(timestampFormat),
		})
	}
	return entries
}

func (d *clusterDebugger) build() clusterDebugReport {
	return d.report
}

type GetClusterArgs struct {
	Name          string `json:"name" jsonschema:"name of the cluster to retrieve"`
	Namespace     string `json:"namespace" jsonschema:"namespace the cluster lives in (the Greenhouse organization)"`
	WithDiscovery bool   `json:"withDiscovery,omitempty" jsonschema:"when true, include the list of CRDs/API groups available on the cluster; omitted by default as it is large"`
}

type ListClusterArgs struct {
	Namespace     string `json:"namespace" jsonschema:"Greenhouse organization (namespace) to list clusters in"`
	LabelSelector string `json:"labelSelector,omitempty" jsonschema:"optional label selector in key=value format, multiple pairs comma-separated (e.g. env=prod,team=infra)"`
	WithDiscovery bool   `json:"withDiscovery,omitempty" jsonschema:"when true, include the list of CRDs/API groups available on each cluster; omitted by default"`
}

func (g *Greenhouse) getCluster(ctx context.Context, _ *mcp.CallToolRequest, args GetClusterArgs) (*mcp.CallToolResult, any, error) {
	cluster := &greenhousev1alpha1.Cluster{}
	key := client.ObjectKey{Name: args.Name, Namespace: args.Namespace}
	if err := g.Get(ctx, key, cluster); err != nil {
		g.log.Error(err, "failed to get cluster", "name", args.Name, "namespace", args.Namespace)
		return nil, nil, utils.KubeErr(err)
	}

	cluster.SetManagedFields(nil)
	utils.CleanAnnotations(cluster)
	if !args.WithDiscovery {
		cluster.Status.DiscoveryCache = nil
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: utils.MarshalToJSON(cluster)},
		},
	}, nil, nil
}

func (g *Greenhouse) listClusters(ctx context.Context, _ *mcp.CallToolRequest, args ListClusterArgs) (*mcp.CallToolResult, any, error) {
	opts, err := listOptions(ListArgs{Namespace: args.Namespace, LabelSelector: args.LabelSelector})
	if err != nil {
		return nil, nil, err
	}

	list := &greenhousev1alpha1.ClusterList{}
	if err := g.List(ctx, list, opts...); err != nil {
		g.log.Error(err, "failed to list clusters", "namespace", args.Namespace)
		return nil, nil, utils.KubeErr(err)
	}

	for i := range list.Items {
		list.Items[i].SetManagedFields(nil)
		utils.CleanAnnotations(&list.Items[i])
		if !args.WithDiscovery {
			list.Items[i].Status.DiscoveryCache = nil
		}
	}

	items := list.Items
	if items == nil {
		items = []greenhousev1alpha1.Cluster{}
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: utils.MarshalToJSON(items)},
		},
	}, nil, nil
}

func (g *Greenhouse) debugCluster(ctx context.Context, _ *mcp.CallToolRequest, args GetArgs) (*mcp.CallToolResult, any, error) {
	report := newClusterDebugger(g.Client, g.log).
		withCluster(ctx, args.Name, args.Namespace).
		withEvents(ctx, args.Name, args.Namespace).
		build()

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: utils.MarshalToJSON(report)},
		},
	}, nil, nil
}
