// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/cloudoperators/greenhouse/pkg/lifecycle"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	CatalogKind = "Catalog"
	ClusterKind = "Cluster"
)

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
