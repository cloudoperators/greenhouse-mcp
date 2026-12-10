// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	greenhouseapis "github.com/cloudoperators/greenhouse/api"
	greenhousemetav1alpha1 "github.com/cloudoperators/greenhouse/api/meta/v1alpha1"
	greenhousev1alpha1 "github.com/cloudoperators/greenhouse/api/v1alpha1"
	fluxmeta "github.com/fluxcd/pkg/apis/meta"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/cloudoperators/greenhouse-mcp/internal/mocks"
	"github.com/cloudoperators/greenhouse-mcp/internal/utils"
)

func fluxReady(status metav1.ConditionStatus, reason, message string) []metav1.Condition {
	return []metav1.Condition{{
		Type:    fluxmeta.ReadyCondition,
		Status:  status,
		Reason:  reason,
		Message: message,
	}}
}

func TestDebugCatalog(t *testing.T) {
	tests := []struct {
		name    string
		args    GetArgs
		setup   func(mc *mocks.MockClient)
		wantErr string
		check   func(t *testing.T, report debugReport)
	}{
		{
			name: "catalog fetch failure is reported in the report",
			args: GetArgs{Name: "missing", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, client.ObjectKey{Name: "missing", Namespace: "my-org"}, mock.AnythingOfType("*v1alpha1.Catalog"), mock.Anything).
					Return(errors.New("not found")).Once()
			},
			check: func(t *testing.T, report debugReport) {
				assert.Equal(t, utils.CatalogKind, report.Kind)
				assert.Equal(t, "missing", report.Name)
				assert.Empty(t, report.Sources)
			},
		},
		{
			name: "broken source marks first failing resource as root cause",
			args: GetArgs{Name: "cobaltcore", Namespace: "sci"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Catalog"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						cat := obj.(*greenhousev1alpha1.Catalog)
						cat.ObjectMeta = metav1.ObjectMeta{Name: "cobaltcore", Namespace: "sci"}
						cat.Status.Inventory = map[string][]greenhousev1alpha1.SourceStatus{
							"source-a": {
								{Kind: sourcev1.GitRepositoryKind, Name: "repo-a"},
								{Kind: sourcev1.ExternalArtifactKind, Name: "artifact-a"},
							},
						}
					}).
					Return(nil).Once()
				// GitRepository is the root cause: auth failure.
				mc.EXPECT().
					Get(mock.Anything, client.ObjectKey{Name: "repo-a", Namespace: "sci"}, mock.AnythingOfType("*v1.GitRepository"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						obj.(*sourcev1.GitRepository).Status.Conditions = fluxReady(metav1.ConditionFalse, "AuthenticationFailed", "JSON web token could not be decoded")
					}).
					Return(nil).Once()
				// ExternalArtifact cascades: not found.
				mc.EXPECT().
					Get(mock.Anything, client.ObjectKey{Name: "artifact-a", Namespace: "sci"}, mock.AnythingOfType("*v1.ExternalArtifact"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						obj.(*sourcev1.ExternalArtifact).Status.Conditions = fluxReady(metav1.ConditionFalse, "NotReady", "ExternalArtifact not found yet")
					}).
					Return(nil).Once()
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1.EventList"), mock.Anything, mock.Anything).
					Return(nil).Times(2)
			},
			check: func(t *testing.T, report debugReport) {
				require.Len(t, report.Sources, 1)
				src := report.Sources[0]
				assert.True(t, src.Broken)
				require.Len(t, src.Resources, 2)
				assert.True(t, src.Resources[0].RootCause)
				assert.Contains(t, src.Resources[0].Message, "JSON web token could not be decoded")
				assert.False(t, src.Resources[1].RootCause)
			},
		},
		{
			name: "healthy source is not broken and has no root cause",
			args: GetArgs{Name: "healthy", Namespace: "sci"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Catalog"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						cat := obj.(*greenhousev1alpha1.Catalog)
						cat.ObjectMeta = metav1.ObjectMeta{Name: "healthy", Namespace: "sci"}
						cat.Status.Inventory = map[string][]greenhousev1alpha1.SourceStatus{
							"source-ok": {{Kind: sourcev1.GitRepositoryKind, Name: "repo-ok"}},
						}
					}).
					Return(nil).Once()
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1.GitRepository"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						obj.(*sourcev1.GitRepository).Status.Conditions = fluxReady(metav1.ConditionTrue, "Succeeded", "stored artifact")
					}).
					Return(nil).Once()
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1.EventList"), mock.Anything, mock.Anything).
					Return(nil).Once()
			},
			check: func(t *testing.T, report debugReport) {
				require.Len(t, report.Sources, 1)
				assert.False(t, report.Sources[0].Broken)
				assert.False(t, report.Sources[0].Resources[0].RootCause)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, mc := newTestGreenhouse(t)
			tt.setup(mc)

			result, _, err := g.debugCatalog(context.Background(), &mcp.CallToolRequest{}, tt.args)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				assert.Nil(t, result)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, result)
			require.Len(t, result.Content, 1)
			var report debugReport
			require.NoError(t, json.Unmarshal([]byte(result.Content[0].(*mcp.TextContent).Text), &report))
			tt.check(t, report)
		})
	}
}

func TestDebugPluginDefinition(t *testing.T) {
	tests := []struct {
		name  string
		args  GetArgs
		setup func(mc *mocks.MockClient)
		check func(t *testing.T, report debugReport)
	}{
		{
			name: "garbage collected chart yields remediation hint",
			args: GetArgs{Name: "heureka", Namespace: "sci"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.PluginDefinition"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						pd := obj.(*greenhousev1alpha1.PluginDefinition)
						pd.ObjectMeta = metav1.ObjectMeta{
							Name:      "heureka",
							Namespace: "sci",
							Labels: map[string]string{
								greenhouseapis.LabelKeyCatalog:       "src",
								greenhouseapis.LabelKeyCatalogSource: "repository-123",
							},
						}
						pd.Spec = greenhousev1alpha1.PluginDefinitionSpec{
							Version: "0.3.0",
							HelmChart: &greenhousev1alpha1.HelmChartReference{
								Name: "heureka", Repository: "oci://keppel.example.com/mirror", Version: "0.3.0",
							},
						}
						pd.Status.LastSyncedArtifact = &greenhousev1alpha1.LastSyncedArtifact{
							ReplicationStatus: greenhousev1alpha1.ReplicationStatusReplicated,
						}
						pd.Status.SetConditions(
							greenhousemetav1alpha1.TrueCondition(greenhousev1alpha1.OCIReplicationReadyCondition, greenhousev1alpha1.OCIReplicationSucceededReason, "replicated"),
							greenhousemetav1alpha1.FalseCondition(greenhousev1alpha1.HelmChartReadyCondition, "ChartPullError", "repository does not exist"),
						)
					}).
					Return(nil).Once()
				// Flux HelmChart fetch
				mc.EXPECT().
					Get(mock.Anything, client.ObjectKey{Name: "heureka-0.3.0", Namespace: "sci"}, mock.AnythingOfType("*v1.HelmChart"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						obj.(*sourcev1.HelmChart).Status.Conditions = fluxReady(metav1.ConditionFalse, "ChartPullError", "repository does not exist")
					}).
					Return(nil).Once()
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1.EventList"), mock.Anything, mock.Anything).
					Return(nil).Once()
			},
			check: func(t *testing.T, report debugReport) {
				assert.Equal(t, greenhousev1alpha1.PluginDefinitionKind, report.Kind)
				assert.Equal(t, "src", report.Catalog)
				assert.Equal(t, "repository-123", report.CatalogSource)
				require.Len(t, report.Sources, 1)
				src := report.Sources[0]
				assert.True(t, src.Broken)
				assert.Equal(t, utils.ChartGarbageCollectedHint, src.Hint)
				assert.True(t, src.Resources[1].RootCause)
			},
		},
		{
			name: "healthy plugin definition has no hint and no root cause",
			args: GetArgs{Name: "ok-pd", Namespace: "sci"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.PluginDefinition"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						pd := obj.(*greenhousev1alpha1.PluginDefinition)
						pd.ObjectMeta = metav1.ObjectMeta{Name: "ok-pd", Namespace: "sci"}
						pd.Spec = greenhousev1alpha1.PluginDefinitionSpec{
							Version:   "1.0.0",
							HelmChart: &greenhousev1alpha1.HelmChartReference{Name: "ok", Repository: "oci://r", Version: "1.0.0"},
						}
						pd.Status.SetConditions(
							greenhousemetav1alpha1.TrueCondition(greenhousev1alpha1.OCIReplicationReadyCondition, greenhousev1alpha1.OCIReplicationSucceededReason, "ok"),
							greenhousemetav1alpha1.TrueCondition(greenhousev1alpha1.HelmChartReadyCondition, "Succeeded", "ok"),
						)
					}).
					Return(nil).Once()
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1.HelmChart"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						obj.(*sourcev1.HelmChart).Status.Conditions = fluxReady(metav1.ConditionTrue, "Succeeded", "pulled")
					}).
					Return(nil).Once()
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1.EventList"), mock.Anything, mock.Anything).
					Return(nil).Once()
			},
			check: func(t *testing.T, report debugReport) {
				assert.Empty(t, report.Catalog)
				require.Len(t, report.Sources, 1)
				assert.False(t, report.Sources[0].Broken)
				assert.Empty(t, report.Sources[0].Hint)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, mc := newTestGreenhouse(t)
			tt.setup(mc)

			result, _, err := g.debugPluginDefinition(context.Background(), &mcp.CallToolRequest{}, tt.args)
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Len(t, result.Content, 1)
			var report debugReport
			require.NoError(t, json.Unmarshal([]byte(result.Content[0].(*mcp.TextContent).Text), &report))
			tt.check(t, report)
		})
	}
}
