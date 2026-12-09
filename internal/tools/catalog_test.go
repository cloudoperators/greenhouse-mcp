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

// populateCatalogList returns a List Run callback that fills in the CatalogList.
func populateCatalogList(items []greenhousev1alpha1.Catalog) func(context.Context, client.ObjectList, ...client.ListOption) {
	return func(_ context.Context, obj client.ObjectList, _ ...client.ListOption) {
		list, ok := obj.(*greenhousev1alpha1.CatalogList)
		if !ok {
			return
		}
		list.Items = items
	}
}

// populateCatalog returns a Get Run callback that fills in the Catalog object
// with the given name, namespace, and a representative spec.
func populateCatalog(name, namespace string) func(context.Context, client.ObjectKey, client.Object, ...client.GetOption) {
	return func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
		cat, ok := obj.(*greenhousev1alpha1.Catalog)
		if !ok {
			return
		}
		cat.ObjectMeta = metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		}
		cat.Spec = greenhousev1alpha1.CatalogSpec{
			Sources: []greenhousev1alpha1.CatalogSource{
				{
					Repository: "https://github.com/example/plugins",
					Resources:  []string{"plugins/*.yaml"},
				},
			},
		}
	}
}

func TestGetCatalog(t *testing.T) {
	tests := []struct {
		name                 string
		args                 GetArgs
		setup                func(mc *mocks.MockClient)
		wantErr              string
		wantJSON             string // substring expected in result text
		checkAnnotationClean bool   // kubectl last-applied-configuration was removed
	}{
		{
			name: "client.Get failure returns error",
			args: GetArgs{Name: "missing-catalog", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, client.ObjectKey{Name: "missing-catalog", Namespace: "my-org"}, mock.AnythingOfType("*v1alpha1.Catalog"), mock.Anything).
					Return(errors.New("not found")).Once()
			},
			wantErr: "not found",
		},
		{
			name: "forbidden error is sanitized",
			args: GetArgs{Name: "secret-catalog", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Catalog"), mock.Anything).
					Return(apierrors.NewForbidden(schema.GroupResource{Group: "greenhouse.sap", Resource: "catalogs"}, "secret-catalog", errors.New("access denied"))).Once()
			},
			wantErr: "permission denied",
		},
		{
			name: "successful catalog retrieval",
			args: GetArgs{Name: "my-catalog", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, client.ObjectKey{Name: "my-catalog", Namespace: "my-org"}, mock.AnythingOfType("*v1alpha1.Catalog"), mock.Anything).
					Run(populateCatalog("my-catalog", "my-org")).
					Return(nil).Once()
			},
			wantJSON: `"name": "my-catalog"`,
		},
		{
			name: "spec sources are present in output",
			args: GetArgs{Name: "sourced-catalog", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Catalog"), mock.Anything).
					Run(populateCatalog("sourced-catalog", "my-org")).
					Return(nil).Once()
			},
			wantJSON: `"repository": "https://github.com/example/plugins"`,
		},
		{
			name: "annotations are cleaned",
			args: GetArgs{Name: "annotated-catalog", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Catalog"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						cat := obj.(*greenhousev1alpha1.Catalog)
						cat.ObjectMeta = metav1.ObjectMeta{
							Name:      "annotated-catalog",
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
			args: GetArgs{Name: "managed-catalog", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Catalog"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						cat := obj.(*greenhousev1alpha1.Catalog)
						cat.ObjectMeta = metav1.ObjectMeta{
							Name:      "managed-catalog",
							Namespace: "my-org",
							ManagedFields: []metav1.ManagedFieldsEntry{
								{Manager: "kubectl", Operation: metav1.ManagedFieldsOperationApply},
							},
						}
					}).
					Return(nil).Once()
			},
			wantJSON: `"name": "managed-catalog"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, mc := newTestGreenhouse(t)
			tt.setup(mc)

			result, _, err := g.getCatalog(context.Background(), &mcp.CallToolRequest{}, tt.args)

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

func TestListCatalogs(t *testing.T) {
	tests := []struct {
		name     string
		args     ListCatalogArgs
		setup    func(mc *mocks.MockClient)
		wantErr  string
		wantJSON string
		wantLen  int
	}{
		{
			name: "client.List failure returns error",
			args: ListCatalogArgs{Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1alpha1.CatalogList"), mock.Anything).
					Return(errors.New("api unavailable")).Once()
			},
			wantErr: "api unavailable",
		},
		{
			name: "forbidden error is sanitized",
			args: ListCatalogArgs{Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1alpha1.CatalogList"), mock.Anything).
					Return(apierrors.NewForbidden(schema.GroupResource{Group: "greenhouse.sap", Resource: "catalogs"}, "", errors.New("access denied"))).Once()
			},
			wantErr: "permission denied",
		},
		{
			name: "empty list returns empty array",
			args: ListCatalogArgs{Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1alpha1.CatalogList"), mock.Anything).
					Run(populateCatalogList(nil)).
					Return(nil).Once()
			},
			wantJSON: "[]",
		},
		{
			name: "returns all catalogs in namespace",
			args: ListCatalogArgs{Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1alpha1.CatalogList"), mock.Anything).
					Run(populateCatalogList([]greenhousev1alpha1.Catalog{
						{
							ObjectMeta: metav1.ObjectMeta{Name: "catalog-a", Namespace: "my-org"},
							Spec: greenhousev1alpha1.CatalogSpec{
								Sources: []greenhousev1alpha1.CatalogSource{
									{Repository: "https://github.com/example/plugins-a", Resources: []string{"plugins/*.yaml"}},
								},
							},
						},
						{
							ObjectMeta: metav1.ObjectMeta{Name: "catalog-b", Namespace: "my-org"},
							Spec: greenhousev1alpha1.CatalogSpec{
								Sources: []greenhousev1alpha1.CatalogSource{
									{Repository: "https://github.com/example/plugins-b", Resources: []string{"defs/*.yaml"}},
								},
							},
						},
					})).
					Return(nil).Once()
			},
			wantJSON: `"catalog-a"`,
			wantLen:  2,
		},
		{
			name:    "invalid label selector returns error",
			args:    ListCatalogArgs{Namespace: "my-org", LabelSelector: "not-a-valid-selector"},
			setup:   func(mc *mocks.MockClient) {},
			wantErr: "invalid label selector",
		},
		{
			name: "valid label selector is passed through",
			args: ListCatalogArgs{Namespace: "my-org", LabelSelector: "team=infra"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1alpha1.CatalogList"), mock.Anything, mock.Anything).
					Run(populateCatalogList([]greenhousev1alpha1.Catalog{
						{ObjectMeta: metav1.ObjectMeta{Name: "infra-catalog", Namespace: "my-org", Labels: map[string]string{"team": "infra"}}},
					})).
					Return(nil).Once()
			},
			wantJSON: `"infra-catalog"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, mc := newTestGreenhouse(t)
			tt.setup(mc)

			result, _, err := g.listCatalogs(context.Background(), &mcp.CallToolRequest{}, tt.args)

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

func TestParseLabelSelector(t *testing.T) {
	tests := []struct {
		input   string
		want    client.MatchingLabels
		wantErr bool
	}{
		{"", client.MatchingLabels{}, false},
		{"env=prod", client.MatchingLabels{"env": "prod"}, false},
		{"env=prod,team=infra", client.MatchingLabels{"env": "prod", "team": "infra"}, false},
		{" env = prod ", client.MatchingLabels{"env ": " prod"}, false}, // SplitN on first = only
		{"no-equals", nil, true},
		{"=emptykey", nil, true},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := parseLabelSelector(tt.input)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
