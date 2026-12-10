// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/cloudoperators/greenhouse/pkg/lifecycle"
	helmv2 "github.com/fluxcd/helm-controller/api/v2"
	kustomizev1 "github.com/fluxcd/kustomize-controller/api/v1"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	sourcev2 "github.com/fluxcd/source-watcher/api/v2/v1beta1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	CatalogKind = "Catalog"
	ClusterKind = "Cluster"
)

// NewFluxObjectByKind maps a flux resource kind to a constructor for its typed object.
var NewFluxObjectByKind = map[string]func() lifecycle.CatalogObject{
	sourcev1.GitRepositoryKind:     func() lifecycle.CatalogObject { return &sourcev1.GitRepository{} },
	sourcev1.ExternalArtifactKind:  func() lifecycle.CatalogObject { return &sourcev1.ExternalArtifact{} },
	sourcev1.HelmRepositoryKind:    func() lifecycle.CatalogObject { return &sourcev1.HelmRepository{} },
	sourcev1.HelmChartKind:         func() lifecycle.CatalogObject { return &sourcev1.HelmChart{} },
	sourcev2.ArtifactGeneratorKind: func() lifecycle.CatalogObject { return &sourcev2.ArtifactGenerator{} },
	kustomizev1.KustomizationKind:  func() lifecycle.CatalogObject { return &kustomizev1.Kustomization{} },
	helmv2.HelmReleaseKind:         func() lifecycle.CatalogObject { return &helmv2.HelmRelease{} },
}

const (
	EventInvolvedObjectName = "involvedObject.name"
	EventInvolvedObjectKind = "involvedObject.kind"
)

const (
	ChartNotFoundSignature    = "not found"
	ChartDeniedSignature      = "denied"
	ChartMissingRepoSignature = "repository does not exist"
)

const ChartGarbageCollectedHint = "Chart was replicated previously but the registry mirror can no longer serve it (likely garbage-collected after inactivity). " +
	"Trigger re-replication by annotating the PluginDefinition with " + lifecycle.ReconcileAnnotation + " set to the current timestamp."

// ParseLabelSelector parses a comma-separated "key=value" selector string into
// client.MatchingLabels. An empty selector yields an empty (match-all) set.
func ParseLabelSelector(selector string) (client.MatchingLabels, error) {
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

// CleanAnnotations removes the kubectl.kubernetes.io/last-applied-configuration
// annotation to avoid sending large, noisy blobs in tool responses.
func CleanAnnotations(obj client.Object) {
	annotations := obj.GetAnnotations()
	if annotations != nil {
		delete(annotations, "kubectl.kubernetes.io/last-applied-configuration")
		obj.SetAnnotations(annotations)
	}
}

// KubeErr sanitizes a Kubernetes client error: maps 403 Forbidden to a plain
// "permission denied" so internal API details are not exposed to callers.
func KubeErr(err error) error {
	if apierrors.IsForbidden(err) {
		return errors.New("permission denied")
	}
	return err
}

// MarshalToJSON serialises obj to indented JSON, returning the error message
// as a string if marshalling fails (tool handlers always return text content).
func MarshalToJSON(obj any) string {
	jsonBytes, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return err.Error()
	}
	return string(jsonBytes)
}
