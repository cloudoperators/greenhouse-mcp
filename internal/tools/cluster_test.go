// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"context"
	"errors"
	"testing"

	greenhousemetav1alpha1 "github.com/cloudoperators/greenhouse/api/meta/v1alpha1"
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

// populateCluster returns a Get Run callback that fills in the Cluster object
// with the given name, namespace, and accessMode.
func populateCluster(name, namespace string, accessMode greenhousev1alpha1.ClusterAccessMode) func(context.Context, client.ObjectKey, client.Object, ...client.GetOption) {
	return func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
		cluster, ok := obj.(*greenhousev1alpha1.Cluster)
		if !ok {
			return
		}
		cluster.ObjectMeta = metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		}
		cluster.Spec = greenhousev1alpha1.ClusterSpec{
			AccessMode: accessMode,
		}
	}
}

func TestGetCluster(t *testing.T) {
	tests := []struct {
		name                  string
		args                  GetArgs
		setup                 func(mc *mocks.MockClient)
		wantErr               string
		wantJSON              string // substring expected in result text
		wantNotJSON           string // substring that must NOT appear in result text
		checkAnnotationClean  bool   // kubectl last-applied-configuration was removed
		checkManagedFieldGone bool   // managedFields was stripped
	}{
		{
			name: "client.Get failure returns error",
			args: GetArgs{Name: "missing-cluster", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, client.ObjectKey{Name: "missing-cluster", Namespace: "my-org"}, mock.AnythingOfType("*v1alpha1.Cluster"), mock.Anything).
					Return(errors.New("not found")).Once()
			},
			wantErr: "not found",
		},
		{
			name: "forbidden error is sanitized",
			args: GetArgs{Name: "secret-cluster", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Cluster"), mock.Anything).
					Return(apierrors.NewForbidden(schema.GroupResource{Group: "greenhouse.sap", Resource: "clusters"}, "secret-cluster", errors.New("access denied"))).Once()
			},
			wantErr: "permission denied",
		},
		{
			name: "successful cluster retrieval",
			args: GetArgs{Name: "my-cluster", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, client.ObjectKey{Name: "my-cluster", Namespace: "my-org"}, mock.AnythingOfType("*v1alpha1.Cluster"), mock.Anything).
					Run(populateCluster("my-cluster", "my-org", greenhousev1alpha1.ClusterAccessModeDirect)).
					Return(nil).Once()
			},
			wantJSON: `"name": "my-cluster"`,
		},
		{
			name: "status fields are present in output",
			args: GetArgs{Name: "status-cluster", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Cluster"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						cluster := obj.(*greenhousev1alpha1.Cluster)
						cluster.ObjectMeta = metav1.ObjectMeta{Name: "status-cluster", Namespace: "my-org"}
						cluster.Spec = greenhousev1alpha1.ClusterSpec{AccessMode: greenhousev1alpha1.ClusterAccessModeDirect}
						cluster.Status = greenhousev1alpha1.ClusterStatus{
							KubernetesVersion: "v1.30.0",
							Nodes: &greenhousev1alpha1.Nodes{
								Total: 3,
								Ready: 2,
								NotReady: []greenhousev1alpha1.NodeStatus{
									{Name: "node-3", Message: "not ready"},
								},
							},
							StatusConditions: greenhousemetav1alpha1.StatusConditions{
								Conditions: []greenhousemetav1alpha1.Condition{
									{
										Type:   "Ready",
										Status: metav1.ConditionTrue,
										Reason: "ClusterReady",
									},
								},
							},
						}
					}).
					Return(nil).Once()
			},
			wantJSON: `"kubernetesVersion": "v1.30.0"`,
		},
		{
			name: "annotations are cleaned",
			args: GetArgs{Name: "annotated-cluster", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Cluster"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						cluster := obj.(*greenhousev1alpha1.Cluster)
						cluster.ObjectMeta = metav1.ObjectMeta{
							Name:      "annotated-cluster",
							Namespace: "my-org",
							Annotations: map[string]string{
								"kubectl.kubernetes.io/last-applied-configuration": `{"big":"blob"}`,
								"custom-annotation": "keep-me",
							},
						}
						cluster.Spec = greenhousev1alpha1.ClusterSpec{AccessMode: greenhousev1alpha1.ClusterAccessModeDirect}
					}).
					Return(nil).Once()
			},
			wantJSON:             `"custom-annotation": "keep-me"`,
			checkAnnotationClean: true,
		},
		{
			name: "managed fields are cleared",
			args: GetArgs{Name: "managed-cluster", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Cluster"), mock.Anything).
					Run(func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
						cluster := obj.(*greenhousev1alpha1.Cluster)
						cluster.ObjectMeta = metav1.ObjectMeta{
							Name:      "managed-cluster",
							Namespace: "my-org",
							ManagedFields: []metav1.ManagedFieldsEntry{
								{Manager: "kubectl", Operation: metav1.ManagedFieldsOperationApply},
							},
						}
						cluster.Spec = greenhousev1alpha1.ClusterSpec{AccessMode: greenhousev1alpha1.ClusterAccessModeDirect}
					}).
					Return(nil).Once()
			},
			wantJSON:              `"name": "managed-cluster"`,
			checkManagedFieldGone: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, mc := newTestGreenhouse(t)
			tt.setup(mc)

			result, _, err := g.getCluster(context.Background(), &mcp.CallToolRequest{}, tt.args)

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

			if tt.wantNotJSON != "" {
				assert.NotContains(t, text, tt.wantNotJSON)
			}
			if tt.checkAnnotationClean {
				assert.NotContains(t, text, "last-applied-configuration")
			}
			if tt.checkManagedFieldGone {
				assert.NotContains(t, text, "managedFields")
			}
		})
	}
}
