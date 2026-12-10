// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	greenhouseapis "github.com/cloudoperators/greenhouse/api"
	greenhousev1alpha1 "github.com/cloudoperators/greenhouse/api/v1alpha1"
	"github.com/cloudoperators/greenhouse/pkg/lifecycle"
	helmv2 "github.com/fluxcd/helm-controller/api/v2"
	fluxmeta "github.com/fluxcd/pkg/apis/meta"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/cloudoperators/greenhouse-mcp/internal/mocks"
)

func expectPluginDefinitionGet(mc *mocks.MockClient, labels map[string]string) {
	mc.EXPECT().
		Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.PluginDefinition"), mock.Anything).
		Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
			pd := obj.(*greenhousev1alpha1.PluginDefinition)
			pd.ObjectMeta = metav1.ObjectMeta{Name: "kube-monitoring", Namespace: "my-org", Labels: labels}
			pd.Spec = greenhousev1alpha1.PluginDefinitionSpec{
				HelmChart: &greenhousev1alpha1.HelmChartReference{Name: "kube-monitoring", Repository: "oci://r", Version: "1.5.0"},
			}
		}).
		Return(nil).Once()
}

func expectHelmReleaseGet(mc *mocks.MockClient, run func(hr *helmv2.HelmRelease)) {
	mc.EXPECT().
		Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v2.HelmRelease"), mock.Anything).
		Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
			run(obj.(*helmv2.HelmRelease))
		}).
		Return(nil).Once()
}

func TestDebugPlugin(t *testing.T) {
	tests := []struct {
		name  string
		args  DebugPluginArgs
		setup func(mc *mocks.MockClient)
		check func(t *testing.T, report pluginDebugReport)
	}{
		{
			name: "plugin not found is reported, downstream skipped",
			args: DebugPluginArgs{Name: "missing", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Plugin"), mock.Anything).
					Return(errors.New("not found")).Once()
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v2.HelmRelease"), mock.Anything).
					Return(errors.New("not found")).Once()
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1.EventList"), mock.Anything, mock.Anything).
					Return(nil).Once()
			},
			check: func(t *testing.T, report pluginDebugReport) {
				assert.Equal(t, "missing", report.Plugin.Name)
				require.Len(t, report.Plugin.Conditions, 1)
				assert.Equal(t, conditionTypeFetch, report.Plugin.Conditions[0].Type)
				assert.False(t, report.PluginDefinition.Found)
			},
		},
		{
			name: "full report with catalog, cluster and helm release",
			args: DebugPluginArgs{Name: "thanos", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Plugin"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						p := obj.(*greenhousev1alpha1.Plugin)
						p.ObjectMeta = metav1.ObjectMeta{Name: "thanos", Namespace: "my-org"}
						p.Spec = greenhousev1alpha1.PluginSpec{
							PluginDefinitionRef: greenhousev1alpha1.PluginDefinitionReference{Name: "kube-monitoring", Kind: "PluginDefinition"},
							ClusterName:         "cluster-a",
							ReleaseNamespace:    "monitoring",
						}
						p.Status.HelmReleaseStatus = &greenhousev1alpha1.HelmReleaseStatus{Status: "deployed"}
					}).
					Return(nil).Once()
				expectPluginDefinitionGet(mc, map[string]string{greenhouseapis.LabelKeyCatalog: "observability-latest"})
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Catalog"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						obj.(*greenhousev1alpha1.Catalog).ObjectMeta = metav1.ObjectMeta{Name: "observability-latest", Namespace: "my-org"}
					}).
					Return(nil).Once()
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Cluster"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						c := obj.(*greenhousev1alpha1.Cluster)
						c.ObjectMeta = metav1.ObjectMeta{Name: "cluster-a", Namespace: "my-org"}
						c.Status.KubernetesVersion = "1.30.0"
					}).
					Return(nil).Once()
				expectHelmReleaseGet(mc, func(hr *helmv2.HelmRelease) {
					hr.ObjectMeta = metav1.ObjectMeta{Name: "thanos", Namespace: "my-org"}
					hr.Spec.ChartRef = &helmv2.CrossNamespaceSourceReference{Kind: "HelmChart", Name: "kube-monitoring-1.5.0"}
					hr.Status.Conditions = []metav1.Condition{{Type: fluxmeta.ReadyCondition, Status: metav1.ConditionTrue, LastTransitionTime: metav1.Now()}}
					hr.Status.Inventory = &helmv2.ResourceInventory{Entries: []helmv2.ResourceRef{
						{ID: "monitoring_thanos-query_apps_Deployment", Version: "v1"},
					}}
				})
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1.EventList"), mock.Anything, mock.Anything).
					Return(nil).Once()
			},
			check: func(t *testing.T, report pluginDebugReport) {
				assert.Equal(t, "thanos", report.Plugin.Name)
				assert.Equal(t, "deployed", report.Plugin.HelmReleaseStatus)
				assert.True(t, report.PluginDefinition.Found)
				require.NotNil(t, report.Catalog)
				assert.Equal(t, "observability-latest", report.Catalog.Name)
				assert.Equal(t, "cluster-a", report.Cluster.Name)
				assert.Equal(t, "1.30.0", report.Cluster.KubernetesVersion)
				assert.True(t, report.HelmRelease.Found)
				assert.True(t, report.HelmRelease.Ready)
				// inventory not requested -> omitted
				assert.Empty(t, report.HelmRelease.DeployedResources)
			},
		},
		{
			name: "withInventory exposes deployed resources",
			args: DebugPluginArgs{Name: "thanos", Namespace: "my-org", WithInventory: true},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Plugin"), mock.Anything).
					Run(populatePlugin("thanos", "my-org", "cluster-a")).
					Return(nil).Once()
				expectPluginDefinitionGet(mc, nil)
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Cluster"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						obj.(*greenhousev1alpha1.Cluster).ObjectMeta = metav1.ObjectMeta{Name: "cluster-a", Namespace: "my-org"}
					}).
					Return(nil).Once()
				expectHelmReleaseGet(mc, func(hr *helmv2.HelmRelease) {
					hr.ObjectMeta = metav1.ObjectMeta{Name: "thanos", Namespace: "my-org"}
					hr.Status.Inventory = &helmv2.ResourceInventory{Entries: []helmv2.ResourceRef{
						{ID: "monitoring_thanos-query_apps_Deployment", Version: "v1"},
						{ID: "_thanos.crd_apiextensions.k8s.io_CustomResourceDefinition", Version: "v1"},
					}}
				})
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1.EventList"), mock.Anything, mock.Anything).
					Return(nil).Once()
			},
			check: func(t *testing.T, report pluginDebugReport) {
				require.Len(t, report.HelmRelease.DeployedResources, 2)
				assert.Equal(t, "Deployment", report.HelmRelease.DeployedResources[0].Kind)
				assert.Equal(t, "thanos-query", report.HelmRelease.DeployedResources[0].Name)
				assert.Equal(t, "monitoring", report.HelmRelease.DeployedResources[0].Namespace)
				assert.Equal(t, "CustomResourceDefinition", report.HelmRelease.DeployedResources[1].Kind)
			},
		},
		{
			name: "suspended plugin and central cluster",
			args: DebugPluginArgs{Name: "central", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Plugin"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						p := obj.(*greenhousev1alpha1.Plugin)
						p.ObjectMeta = metav1.ObjectMeta{
							Name: "central", Namespace: "my-org",
							Annotations: map[string]string{lifecycle.SuspendAnnotation: "true"},
						}
						p.Spec = greenhousev1alpha1.PluginSpec{
							PluginDefinitionRef: greenhousev1alpha1.PluginDefinitionReference{Name: "kube-monitoring"},
							ClusterName:         "",
						}
					}).
					Return(nil).Once()
				expectPluginDefinitionGet(mc, nil)
				// no cluster Get: empty clusterName maps to central
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v2.HelmRelease"), mock.Anything).
					Return(errors.New("not found")).Once()
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1.EventList"), mock.Anything, mock.Anything).
					Return(nil).Once()
			},
			check: func(t *testing.T, report pluginDebugReport) {
				assert.True(t, report.Plugin.Suspended)
				assert.Equal(t, centralClusterName, report.Cluster.Name)
				assert.Equal(t, centralClusterVersion, report.Cluster.KubernetesVersion)
				assert.False(t, report.HelmRelease.Found)
			},
		},
		{
			name: "cluster fetch failure reported",
			args: DebugPluginArgs{Name: "orphan", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Plugin"), mock.Anything).
					Run(populatePlugin("orphan", "my-org", "deleted-cluster")).
					Return(nil).Once()
				expectPluginDefinitionGet(mc, nil)
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Cluster"), mock.Anything).
					Return(errors.New("not found")).Once()
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v2.HelmRelease"), mock.Anything).
					Return(errors.New("not found")).Once()
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1.EventList"), mock.Anything, mock.Anything).
					Return(nil).Once()
			},
			check: func(t *testing.T, report pluginDebugReport) {
				assert.Equal(t, "deleted-cluster", report.Cluster.Name)
				assert.Equal(t, unknownVersion, report.Cluster.KubernetesVersion)
				require.Len(t, report.Cluster.Conditions, 1)
				assert.Equal(t, conditionTypeFetch, report.Cluster.Conditions[0].Type)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, mc := newTestGreenhouse(t)
			tt.setup(mc)

			result, _, err := g.debugPlugin(context.Background(), &mcp.CallToolRequest{}, tt.args)
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Len(t, result.Content, 1)
			var report pluginDebugReport
			require.NoError(t, json.Unmarshal([]byte(result.Content[0].(*mcp.TextContent).Text), &report))
			tt.check(t, report)
		})
	}
}
