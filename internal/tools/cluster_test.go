// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"context"
	"errors"
	"testing"
	"time"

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
		args                  GetClusterArgs
		setup                 func(mc *mocks.MockClient)
		wantErr               string
		wantJSON              string // substring expected in result text
		wantNotJSON           string // substring that must NOT appear in result text
		checkAnnotationClean  bool   // kubectl last-applied-configuration was removed
		checkManagedFieldGone bool   // managedFields was stripped
	}{
		{
			name: "client.Get failure returns error",
			args: GetClusterArgs{Name: "missing-cluster", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, client.ObjectKey{Name: "missing-cluster", Namespace: "my-org"}, mock.AnythingOfType("*v1alpha1.Cluster"), mock.Anything).
					Return(errors.New("not found")).Once()
			},
			wantErr: "not found",
		},
		{
			name: "forbidden error is sanitized",
			args: GetClusterArgs{Name: "secret-cluster", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Cluster"), mock.Anything).
					Return(apierrors.NewForbidden(schema.GroupResource{Group: "greenhouse.sap", Resource: "clusters"}, "secret-cluster", errors.New("access denied"))).Once()
			},
			wantErr: "permission denied",
		},
		{
			name: "successful cluster retrieval",
			args: GetClusterArgs{Name: "my-cluster", Namespace: "my-org"},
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
			args: GetClusterArgs{Name: "status-cluster", Namespace: "my-org"},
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
			args: GetClusterArgs{Name: "annotated-cluster", Namespace: "my-org"},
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
			args: GetClusterArgs{Name: "managed-cluster", Namespace: "my-org"},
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

// clusterForDebug returns a Get Run callback that fills a Cluster with the given
// annotations, kubernetes version, bearer token expiry, and nodes.
func clusterForDebug(name string, annotations map[string]string, k8sVersion string, tokenExpiry metav1.Time, nodes *greenhousev1alpha1.Nodes) func(context.Context, client.ObjectKey, client.Object, ...client.GetOption) {
	return func(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) {
		cluster, ok := obj.(*greenhousev1alpha1.Cluster)
		if !ok {
			return
		}
		cluster.ObjectMeta = metav1.ObjectMeta{Name: name, Namespace: "my-org", Annotations: annotations}
		cluster.Status = greenhousev1alpha1.ClusterStatus{
			KubernetesVersion:              k8sVersion,
			BearerTokenExpirationTimestamp: tokenExpiry,
			Nodes:                          nodes,
		}
	}
}

// expectNoEvents sets up the event List call to return an empty list.
func expectNoEvents(mc *mocks.MockClient) {
	mc.EXPECT().
		List(mock.Anything, mock.AnythingOfType("*v1.EventList"), mock.Anything, mock.Anything).
		Return(nil).Once()
}

func TestDebugCluster(t *testing.T) {
	expiry := metav1.NewTime(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))

	tests := []struct {
		name        string
		args        GetArgs
		setup       func(mc *mocks.MockClient)
		wantErr     string
		wantJSON    []string // substrings expected in result text
		wantNotJSON []string // substrings that must NOT appear
	}{
		{
			name: "cluster fetch failure is reported in the report, not as error",
			args: GetArgs{Name: "missing-cluster", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, client.ObjectKey{Name: "missing-cluster", Namespace: "my-org"}, mock.AnythingOfType("*v1alpha1.Cluster"), mock.Anything).
					Return(errors.New("not found")).Once()
				expectNoEvents(mc)
			},
			wantJSON: []string{`"type": "FetchError"`, `"status": "Error"`, "not found"},
		},
		{
			name: "oidc without workload identity reports bearer token expiry",
			args: GetArgs{Name: "oidc-cluster", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Cluster"), mock.Anything).
					Run(clusterForDebug("oidc-cluster",
						map[string]string{"greenhouse.sap/cluster-connectivity": "oidc"},
						"v1.30.0", expiry, nil)).
					Return(nil).Once()
				expectNoEvents(mc)
			},
			wantJSON:    []string{`"onboardingType": "oidc"`, `"bearerTokenExpiry": "2027-01-01T00:00:00Z"`},
			wantNotJSON: []string{"workload-identity"},
		},
		{
			name: "oidc with workload identity omits bearer token expiry",
			args: GetArgs{Name: "wi-cluster", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Cluster"), mock.Anything).
					Run(clusterForDebug("wi-cluster",
						map[string]string{
							"greenhouse.sap/cluster-connectivity": "oidc",
							"greenhouse.sap/workload-identity":    "true",
						},
						"v1.30.0", expiry, nil)).
					Return(nil).Once()
				expectNoEvents(mc)
			},
			wantJSON:    []string{`"onboardingType": "oidc+workload-identity"`},
			wantNotJSON: []string{"bearerTokenExpiry"},
		},
		{
			name: "kubeconfig onboarding type",
			args: GetArgs{Name: "kc-cluster", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Cluster"), mock.Anything).
					Run(clusterForDebug("kc-cluster",
						map[string]string{"greenhouse.sap/cluster-connectivity": "kubeconfig"},
						"v1.29.0", metav1.Time{}, nil)).
					Return(nil).Once()
				expectNoEvents(mc)
			},
			wantJSON:    []string{`"onboardingType": "kubeconfig"`},
			wantNotJSON: []string{"bearerTokenExpiry"},
		},
		{
			name: "node summary is included",
			args: GetArgs{Name: "node-cluster", Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					Get(mock.Anything, mock.Anything, mock.AnythingOfType("*v1alpha1.Cluster"), mock.Anything).
					Run(clusterForDebug("node-cluster", nil, "v1.30.0", metav1.Time{},
						&greenhousev1alpha1.Nodes{
							Total: 5,
							Ready: 4,
							NotReady: []greenhousev1alpha1.NodeStatus{
								{Name: "node-5", Message: "NetworkUnavailable"},
							},
						})).
					Return(nil).Once()
				expectNoEvents(mc)
			},
			wantJSON: []string{`"total": 5`, `"ready": 4`, `"name": "node-5"`, "NetworkUnavailable"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, mc := newTestGreenhouse(t)
			tt.setup(mc)

			result, _, err := g.debugCluster(context.Background(), &mcp.CallToolRequest{}, tt.args)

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

			for _, want := range tt.wantJSON {
				assert.Contains(t, text, want)
			}
			for _, notWant := range tt.wantNotJSON {
				assert.NotContains(t, text, notWant)
			}
		})
	}
}

// populateClusterList returns a List Run callback that fills in the ClusterList.
func populateClusterList(items []greenhousev1alpha1.Cluster) func(context.Context, client.ObjectList, ...client.ListOption) {
	return func(_ context.Context, obj client.ObjectList, _ ...client.ListOption) {
		list, ok := obj.(*greenhousev1alpha1.ClusterList)
		if !ok {
			return
		}
		list.Items = items
	}
}

func TestListClusters(t *testing.T) {
	tests := []struct {
		name     string
		args     ListClusterArgs
		setup    func(mc *mocks.MockClient)
		wantErr  string
		wantJSON string
	}{
		{
			name: "client.List failure returns error",
			args: ListClusterArgs{Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1alpha1.ClusterList"), mock.Anything).
					Return(errors.New("api unavailable")).Once()
			},
			wantErr: "api unavailable",
		},
		{
			name: "forbidden error is sanitized",
			args: ListClusterArgs{Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1alpha1.ClusterList"), mock.Anything).
					Return(apierrors.NewForbidden(schema.GroupResource{Group: "greenhouse.sap", Resource: "clusters"}, "", errors.New("denied"))).Once()
			},
			wantErr: "permission denied",
		},
		{
			name: "empty list returns empty array",
			args: ListClusterArgs{Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1alpha1.ClusterList"), mock.Anything).
					Run(populateClusterList(nil)).
					Return(nil).Once()
			},
			wantJSON: "[]",
		},
		{
			name: "returns all clusters in namespace",
			args: ListClusterArgs{Namespace: "my-org"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1alpha1.ClusterList"), mock.Anything).
					Run(populateClusterList([]greenhousev1alpha1.Cluster{
						{ObjectMeta: metav1.ObjectMeta{Name: "cluster-a", Namespace: "my-org"}},
						{ObjectMeta: metav1.ObjectMeta{Name: "cluster-b", Namespace: "my-org"}},
					})).
					Return(nil).Once()
			},
			wantJSON: `"cluster-a"`,
		},
		{
			name:    "invalid label selector returns error",
			args:    ListClusterArgs{Namespace: "my-org", LabelSelector: "not-a-valid-selector"},
			setup:   func(mc *mocks.MockClient) {},
			wantErr: "invalid label selector",
		},
		{
			name: "valid label selector is passed through",
			args: ListClusterArgs{Namespace: "my-org", LabelSelector: "region=eu"},
			setup: func(mc *mocks.MockClient) {
				mc.EXPECT().
					List(mock.Anything, mock.AnythingOfType("*v1alpha1.ClusterList"), mock.Anything, mock.Anything).
					Run(populateClusterList([]greenhousev1alpha1.Cluster{
						{ObjectMeta: metav1.ObjectMeta{Name: "eu-cluster", Namespace: "my-org", Labels: map[string]string{"region": "eu"}}},
					})).
					Return(nil).Once()
			},
			wantJSON: `"eu-cluster"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, mc := newTestGreenhouse(t)
			tt.setup(mc)

			result, _, err := g.listClusters(context.Background(), &mcp.CallToolRequest{}, tt.args)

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
