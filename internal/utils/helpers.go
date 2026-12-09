// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"encoding/json"
	"errors"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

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
