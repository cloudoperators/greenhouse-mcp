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

func populatePlugin(name, namespace, clusterName string) func(context.Context, client.ObjectKey, client.Object, ...client.GetOption) {
	return func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
		plugin, ok := obj.(*greenhousev1alpha1.Plugin)
		if !ok {
			return
		}
		plugin.ObjectMeta = metav1.ObjectMeta{Name: name, Namespace: namespace}
		plugin.Spec = greenhousev1alpha1.PluginSpec{
			PluginDefinitionRef: greenhousev1alpha1.PluginDefinitionReference{Name: "kube-monitoring", Kind: "PluginDefinition"},
			ClusterName:         clusterName,
		}
	}
}

func populatePluginList(items []greenhousev1alpha1.Plugin) func(context.Context, client.ObjectList, ...client.ListOption) {
	return func(_ context.Context, obj client.ObjectList, _ ...client.ListOption) {
		list, ok := obj.(*greenhousev1alpha1.PluginList)
		if !ok {
			return
		}
		list.Items = items
	}
}

func TestGetPlugin(t *testing.T) {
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
			args: GetArgs{Name: "missing", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, client.ObjectKey{Name: "missing", Namespace: "my-org"}, mock.AnythingOfType("*v1alpha1.Plugin"), mock.Anything).
					Return(errors.New("not found")).Once()
			},
			wantErr: "not found",
		},
		{
			name: "forbidden error is sanitized",
			args: GetArgs{Name: "secret", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Plugin"), mock.Anything).
					Return(apierrors.NewForbidden(schema.GroupResource{Group: "greenhouse.sap", Resource: "plugins"}, "secret", errors.New("denied"))).Once()
			},
			wantErr: "permission denied",
		},
		{
			name: "successful retrieval",
			args: GetArgs{Name: "thanos", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, client.ObjectKey{Name: "thanos", Namespace: "my-org"}, mock.AnythingOfType("*v1alpha1.Plugin"), mock.Anything).
					Run(populatePlugin("thanos", "my-org", "cluster-a")).
					Return(nil).Once()
			},
			wantJSON: `"clusterName": "cluster-a"`,
		},
		{
			name: "annotations are cleaned",
			args: GetArgs{Name: "annotated", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Plugin"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						p := obj.(*greenhousev1alpha1.Plugin)
						p.ObjectMeta = metav1.ObjectMeta{
							Name:      "annotated",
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, mc := newTestGreenhouse(t)
			tt.setup(mc)

			result, _, err := g.getPlugin(context.Background(), &mcp.CallToolRequest{}, tt.args)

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

func TestListPlugins(t *testing.T) {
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
					List(mock.Anything, mock.AnythingOfType("*v1alpha1.PluginList"), mock.Anything).
					Return(errors.New("api unavailable")).Once()
			},
			wantErr: "api unavailable",
		},
		{
			name: "empty list returns empty array",
			args: ListArgs{Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1alpha1.PluginList"), mock.Anything).
					Run(populatePluginList(nil)).
					Return(nil).Once()
			},
			wantJSON: "[]",
		},
		{
			name: "returns all plugins in namespace",
			args: ListArgs{Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1alpha1.PluginList"), mock.Anything).
					Run(populatePluginList([]greenhousev1alpha1.Plugin{
						{ObjectMeta: metav1.ObjectMeta{Name: "thanos", Namespace: "my-org"}},
						{ObjectMeta: metav1.ObjectMeta{Name: "alerts", Namespace: "my-org"}},
					})).
					Return(nil).Once()
			},
			wantJSON: `"thanos"`,
		},
		{
			name:    "invalid label selector returns error",
			args:    ListArgs{Namespace: "my-org", LabelSelector: "not-a-valid-selector"},
			setup:   func(mc *mocks.MockClient) {},
			wantErr: "invalid label selector",
		},
		{
			name: "filter by cluster label is passed through",
			args: ListArgs{Namespace: "my-org", LabelSelector: "greenhouse.sap/cluster=cluster-a"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1alpha1.PluginList"), mock.Anything, mock.Anything).
					Run(populatePluginList([]greenhousev1alpha1.Plugin{
						{ObjectMeta: metav1.ObjectMeta{Name: "thanos", Namespace: "my-org", Labels: map[string]string{"greenhouse.sap/cluster": "cluster-a"}}},
					})).
					Return(nil).Once()
			},
			wantJSON: `"thanos"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, mc := newTestGreenhouse(t)
			tt.setup(mc)

			result, _, err := g.listPlugins(context.Background(), &mcp.CallToolRequest{}, tt.args)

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
