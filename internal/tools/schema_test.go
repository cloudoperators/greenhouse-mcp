// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"context"
	"errors"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/cloudoperators/greenhouse-mcp/internal/mocks"
)

// populateCRD returns a Get Run callback that fills a CustomResourceDefinition
// with a single version carrying a trivial schema.
func populateCRD(name string) func(context.Context, client.ObjectKey, client.Object, ...client.GetOption) {
	return func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
		crd, ok := obj.(*apiextensionsv1.CustomResourceDefinition)
		if !ok {
			return
		}
		crd.Name = name
		crd.Spec.Versions = []apiextensionsv1.CustomResourceDefinitionVersion{
			{Name: "v1alpha1", Served: true, Storage: true},
		}
	}
}

func TestGetSchema(t *testing.T) {
	tests := []struct {
		name        string
		args        SchemaArgs
		setup       func(mc *mocks.MockClient)
		wantErr     string
		wantJSON    string
		wantCRDName string // ObjectKey.Name the Get must be called with
	}{
		{
			name:    "unsupported kind returns error without calling the API",
			args:    SchemaArgs{Kind: "widgets"},
			setup:   func(_ *mocks.MockClient) {},
			wantErr: `unsupported kind "widgets"`,
		},
		{
			name: "CRD get failure returns error",
			args: SchemaArgs{Kind: "clusters"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, client.ObjectKey{Name: "clusters.greenhouse.sap"}, mock.AnythingOfType("*v1.CustomResourceDefinition"), mock.Anything).
					Return(errors.New("crd not found")).Once()
			},
			wantErr: "crd not found",
		},
		{
			name: "forbidden error is sanitized",
			args: SchemaArgs{Kind: "clusters"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1.CustomResourceDefinition"), mock.Anything).
					Return(apierrors.NewForbidden(schema.GroupResource{Resource: "customresourcedefinitions"}, "clusters.greenhouse.sap", errors.New("denied"))).Once()
			},
			wantErr: "permission denied",
		},
		{
			name: "successful schema retrieval",
			args: SchemaArgs{Kind: "clusters"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, client.ObjectKey{Name: "clusters.greenhouse.sap"}, mock.AnythingOfType("*v1.CustomResourceDefinition"), mock.Anything).
					Run(populateCRD("clusters.greenhouse.sap")).
					Return(nil).Once()
			},
			wantJSON: `"name": "v1alpha1"`,
		},
		{
			name: "kind is normalized (case and whitespace)",
			args: SchemaArgs{Kind: "  PluginDefinitions "},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, client.ObjectKey{Name: "plugindefinitions.greenhouse.sap"}, mock.AnythingOfType("*v1.CustomResourceDefinition"), mock.Anything).
					Run(populateCRD("plugindefinitions.greenhouse.sap")).
					Return(nil).Once()
			},
			wantJSON: `"served": true`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, mc := newTestGreenhouse(t)
			tt.setup(mc)

			result, _, err := g.getSchema(context.Background(), &mcp.CallToolRequest{}, tt.args)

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
