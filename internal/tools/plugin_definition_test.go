// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"context"
	"errors"
	"testing"

	greenhousev1alpha1 "github.com/cloudoperators/greenhouse/api/v1alpha1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/cloudoperators/greenhouse-mcp/internal/mocks"
)

// populatePluginDefinition returns a Get Run callback that fills in the
// PluginDefinition with the given name, namespace, labels, and a helm chart.
func populatePluginDefinition(name, namespace string, labels map[string]string) func(context.Context, client.ObjectKey, client.Object, ...client.GetOption) {
	return func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
		pd, ok := obj.(*greenhousev1alpha1.PluginDefinition)
		if !ok {
			return
		}
		pd.ObjectMeta = metav1.ObjectMeta{Name: name, Namespace: namespace, Labels: labels}
		pd.Spec = greenhousev1alpha1.PluginDefinitionSpec{
			Version: "1.2.3",
			HelmChart: &greenhousev1alpha1.HelmChartReference{
				Name:       "my-chart",
				Repository: "https://charts.example.com",
				Version:    "1.2.3",
			},
		}
	}
}

func TestGetPluginDefinition(t *testing.T) {
	tests := []struct {
		name                 string
		args                 GetArgs
		setup                func(mc *mocks.MockClient)
		wantErr              string
		wantJSON             string
		checkAnnotationClean bool
	}{
		{
			name: "client.Get failure returns error",
			args: GetArgs{Name: "missing-pd", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, client.ObjectKey{Name: "missing-pd", Namespace: "my-org"}, mock.AnythingOfType("*v1alpha1.PluginDefinition"), mock.Anything).
					Return(errors.New("not found")).Once()
			},
			wantErr: "not found",
		},
		{
			name: "forbidden error is sanitized",
			args: GetArgs{Name: "secret-pd", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.PluginDefinition"), mock.Anything).
					Return(apierrors.NewForbidden(schema.GroupResource{Group: "greenhouse.sap", Resource: "plugindefinitions"}, "secret-pd", errors.New("access denied"))).Once()
			},
			wantErr: "permission denied",
		},
		{
			name: "successful retrieval includes helm chart",
			args: GetArgs{Name: "my-pd", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, client.ObjectKey{Name: "my-pd", Namespace: "my-org"}, mock.AnythingOfType("*v1alpha1.PluginDefinition"), mock.Anything).
					Run(populatePluginDefinition("my-pd", "my-org", nil)).
					Return(nil).Once()
			},
			wantJSON: `"repository": "https://charts.example.com"`,
		},
		{
			name: "catalog ownership labels are present",
			args: GetArgs{Name: "owned-pd", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.PluginDefinition"), mock.Anything).
					Run(populatePluginDefinition("owned-pd", "my-org", map[string]string{
						"greenhouse.sap/catalog":        "observability-latest",
						"greenhouse.sap/catalog-source": "repository-123",
					})).
					Return(nil).Once()
			},
			wantJSON: `"greenhouse.sap/catalog": "observability-latest"`,
		},
		{
			name: "annotations are cleaned",
			args: GetArgs{Name: "annotated-pd", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.PluginDefinition"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						pd := obj.(*greenhousev1alpha1.PluginDefinition)
						pd.ObjectMeta = metav1.ObjectMeta{
							Name:      "annotated-pd",
							Namespace: "my-org",
							Annotations: map[string]string{
								"kubectl.kubernetes.io/last-applied-configuration": `{"big":"blob"}`,
								"custom-annotation": "keep-me",
							},
						}
					}).
					Return(nil).Once()
			},
			wantJSON:             `"custom-annotation": "keep-me"`,
			checkAnnotationClean: true,
		},
		{
			name: "managed fields are cleared",
			args: GetArgs{Name: "managed-pd", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.PluginDefinition"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						pd := obj.(*greenhousev1alpha1.PluginDefinition)
						pd.ObjectMeta = metav1.ObjectMeta{
							Name:      "managed-pd",
							Namespace: "my-org",
							ManagedFields: []metav1.ManagedFieldsEntry{
								{Manager: "kubectl", Operation: metav1.ManagedFieldsOperationApply},
							},
						}
					}).
					Return(nil).Once()
			},
			wantJSON: `"name": "managed-pd"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, mc := newTestGreenhouse(t)
			tt.setup(mc)

			result, _, err := g.getPluginDefinition(context.Background(), &mcp.CallToolRequest{}, tt.args)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				assert.Nil(t, result)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, result)
			require.Len(t, result.Content, 1)
			text := result.Content[0].(*mcp.TextContent).Text
			assert.Contains(t, text, tt.wantJSON)

			if tt.checkAnnotationClean {
				assert.NotContains(t, text, "last-applied-configuration")
			}
		})
	}
}

// populatePluginDefinitionList returns a List Run callback that fills the list.
func populatePluginDefinitionList(items []greenhousev1alpha1.PluginDefinition) func(context.Context, client.ObjectList, ...client.ListOption) {
	return func(_ context.Context, obj client.ObjectList, _ ...client.ListOption) {
		list, ok := obj.(*greenhousev1alpha1.PluginDefinitionList)
		if !ok {
			return
		}
		list.Items = items
	}
}

func TestListPluginDefinitions(t *testing.T) {
	tests := []struct {
		name     string
		args     ListArgs
		setup    func(mc *mocks.MockClient)
		wantErr  string
		wantJSON string
	}{
		{
			name: "client.List failure returns error",
			args: ListArgs{Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1alpha1.PluginDefinitionList"), mock.Anything).
					Return(errors.New("api unavailable")).Once()
			},
			wantErr: "api unavailable",
		},
		{
			name: "forbidden error is sanitized",
			args: ListArgs{Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1alpha1.PluginDefinitionList"), mock.Anything).
					Return(apierrors.NewForbidden(schema.GroupResource{Group: "greenhouse.sap", Resource: "plugindefinitions"}, "", errors.New("denied"))).Once()
			},
			wantErr: "permission denied",
		},
		{
			name: "empty list returns empty array",
			args: ListArgs{Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1alpha1.PluginDefinitionList"), mock.Anything).
					Run(populatePluginDefinitionList(nil)).
					Return(nil).Once()
			},
			wantJSON: "[]",
		},
		{
			name: "returns all plugin definitions in namespace",
			args: ListArgs{Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1alpha1.PluginDefinitionList"), mock.Anything).
					Run(populatePluginDefinitionList([]greenhousev1alpha1.PluginDefinition{
						{ObjectMeta: metav1.ObjectMeta{Name: "prometheus", Namespace: "my-org"}},
						{ObjectMeta: metav1.ObjectMeta{Name: "grafana", Namespace: "my-org"}},
					})).
					Return(nil).Once()
			},
			wantJSON: `"prometheus"`,
		},
		{
			name:    "invalid label selector returns error",
			args:    ListArgs{Namespace: "my-org", LabelSelector: "not-a-valid-selector"},
			setup:   func(mc *mocks.MockClient) {},
			wantErr: "invalid label selector",
		},
		{
			name: "filter by catalog label is passed through",
			args: ListArgs{Namespace: "my-org", LabelSelector: "greenhouse.sap/catalog=observability-latest"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1alpha1.PluginDefinitionList"), mock.Anything, mock.Anything).
					Run(populatePluginDefinitionList([]greenhousev1alpha1.PluginDefinition{
						{ObjectMeta: metav1.ObjectMeta{Name: "perses", Namespace: "my-org", Labels: map[string]string{"greenhouse.sap/catalog": "observability-latest"}}},
					})).
					Return(nil).Once()
			},
			wantJSON: `"perses"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, mc := newTestGreenhouse(t)
			tt.setup(mc)

			result, _, err := g.listPluginDefinitions(context.Background(), &mcp.CallToolRequest{}, tt.args)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				assert.Nil(t, result)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, result)
			require.Len(t, result.Content, 1)
			text := result.Content[0].(*mcp.TextContent).Text
			assert.Contains(t, text, tt.wantJSON)
		})
	}
}
