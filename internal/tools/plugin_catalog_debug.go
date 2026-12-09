// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"context"
	"strings"

	greenhouseapis "github.com/cloudoperators/greenhouse/api"
	greenhousemetav1alpha1 "github.com/cloudoperators/greenhouse/api/meta/v1alpha1"
	greenhousev1alpha1 "github.com/cloudoperators/greenhouse/api/v1alpha1"
	"github.com/cloudoperators/greenhouse/pkg/lifecycle"
	kustomizev1 "github.com/fluxcd/kustomize-controller/api/v1"
	fluxmeta "github.com/fluxcd/pkg/apis/meta"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	sourcev2 "github.com/fluxcd/source-watcher/api/v2/v1beta1"
	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/fields"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/cloudoperators/greenhouse-mcp/internal/utils"
)

var newFluxObjectByKind = map[string]func() lifecycle.CatalogObject{
	sourcev1.GitRepositoryKind:     func() lifecycle.CatalogObject { return &sourcev1.GitRepository{} },
	sourcev1.ExternalArtifactKind:  func() lifecycle.CatalogObject { return &sourcev1.ExternalArtifact{} },
	sourcev1.HelmRepositoryKind:    func() lifecycle.CatalogObject { return &sourcev1.HelmRepository{} },
	sourcev1.HelmChartKind:         func() lifecycle.CatalogObject { return &sourcev1.HelmChart{} },
	sourcev2.ArtifactGeneratorKind: func() lifecycle.CatalogObject { return &sourcev2.ArtifactGenerator{} },
	kustomizev1.KustomizationKind:  func() lifecycle.CatalogObject { return &kustomizev1.Kustomization{} },
}

type fluxResourceStatus struct {
	Kind         string       `json:"kind"`
	Name         string       `json:"name"`
	Ready        string       `json:"ready"`
	Reason       string       `json:"reason,omitempty"`
	Message      string       `json:"message,omitempty"`
	RootCause    bool         `json:"rootCause,omitempty"`
	RecentEvents []eventEntry `json:"recentEvents,omitempty"`
}

type sourceReconcileStatus struct {
	Source    string               `json:"source"`
	Resources []fluxResourceStatus `json:"resources"`
	Broken    bool                 `json:"broken"`
	Hint      string               `json:"hint,omitempty"`
}

type debugReport struct {
	Kind          string                  `json:"kind"`
	Name          string                  `json:"name"`
	Namespace     string                  `json:"namespace"`
	Catalog       string                  `json:"catalog,omitempty"`
	CatalogSource string                  `json:"catalogSource,omitempty"`
	Conditions    []statusCondition       `json:"conditions"`
	Sources       []sourceReconcileStatus `json:"sources"`
}

type pluginCatalogDebugger struct {
	client    client.Client
	log       logr.Logger
	report    debugReport
	catalog   *greenhousev1alpha1.Catalog
	pluginDef *greenhousev1alpha1.PluginDefinition
}

func newPluginCatalogDebugger(c client.Client, log logr.Logger) *pluginCatalogDebugger {
	return &pluginCatalogDebugger{client: c, log: log}
}

func (d *pluginCatalogDebugger) forCatalog(ctx context.Context, name, namespace string) *pluginCatalogDebugger {
	cat := &greenhousev1alpha1.Catalog{}
	if err := d.client.Get(ctx, client.ObjectKey{Name: name, Namespace: namespace}, cat); err != nil {
		d.log.Error(err, "failed to get catalog", "name", name, "namespace", namespace)
		d.report = debugReport{Kind: utils.CatalogKind, Name: name, Namespace: namespace}
		return d
	}
	d.catalog = cat
	d.report = debugReport{
		Kind:       utils.CatalogKind,
		Name:       cat.Name,
		Namespace:  cat.Namespace,
		Conditions: extractGreenhouseConditions(cat.Status.Conditions),
	}
	return d
}

func (d *pluginCatalogDebugger) withSourceChains(ctx context.Context) *pluginCatalogDebugger {
	if d.catalog == nil {
		return d
	}
	for source, items := range d.catalog.Status.Inventory {
		status := sourceReconcileStatus{Source: source}
		for _, item := range items {
			status.Resources = append(status.Resources, d.fetchFluxResourceStatus(ctx, item.Kind, item.Name, d.catalog.Namespace))
		}
		markRootCause(&status)
		d.report.Sources = append(d.report.Sources, status)
	}
	return d
}

func (d *pluginCatalogDebugger) forPluginDefinition(ctx context.Context, name, namespace string) *pluginCatalogDebugger {
	pd := &greenhousev1alpha1.PluginDefinition{}
	if err := d.client.Get(ctx, client.ObjectKey{Name: name, Namespace: namespace}, pd); err != nil {
		d.log.Error(err, "failed to get plugin definition", "name", name, "namespace", namespace)
		d.report = debugReport{Kind: greenhousev1alpha1.PluginDefinitionKind, Name: name, Namespace: namespace}
		return d
	}
	d.pluginDef = pd
	d.report = debugReport{
		Kind:          greenhousev1alpha1.PluginDefinitionKind,
		Name:          pd.Name,
		Namespace:     pd.Namespace,
		Catalog:       pd.Labels[greenhouseapis.LabelKeyCatalog],
		CatalogSource: pd.Labels[greenhouseapis.LabelKeyCatalogSource],
		Conditions:    extractGreenhouseConditions(pd.Status.Conditions),
	}
	return d
}

func (d *pluginCatalogDebugger) withChartAvailability(ctx context.Context) *pluginCatalogDebugger {
	if d.pluginDef == nil {
		return d
	}
	pd := d.pluginDef
	status := sourceReconcileStatus{Source: pd.Name}

	status.Resources = append(status.Resources, greenhouseConditionStatus(pd, greenhousev1alpha1.OCIReplicationReadyCondition))
	chart := greenhouseConditionStatus(pd, greenhousev1alpha1.HelmChartReadyCondition)
	status.Resources = append(status.Resources, chart)

	if pd.Spec.HelmChart != nil {
		status.Resources = append(status.Resources, d.fetchFluxResourceStatus(ctx, sourcev1.HelmChartKind, pd.Name+"-"+pd.Spec.HelmChart.Version, pd.Namespace))
	}

	markRootCause(&status)
	status.Hint = chartRemediationHint(pd, chart.Ready, chart.Message)
	d.report.Sources = append(d.report.Sources, status)
	return d
}

func (d *pluginCatalogDebugger) build() debugReport {
	return d.report
}

func (d *pluginCatalogDebugger) fetchFluxResourceStatus(ctx context.Context, kind, name, namespace string) fluxResourceStatus {
	resource := fluxResourceStatus{Kind: kind, Name: name}

	newObject, known := newFluxObjectByKind[kind]
	if !known {
		return resource
	}

	obj := newObject()
	if err := d.client.Get(ctx, client.ObjectKey{Name: name, Namespace: namespace}, obj); err != nil {
		resource.Ready = string(metav1.ConditionFalse)
		resource.Reason = conditionTypeFetch
		resource.Message = err.Error()
		return resource
	}

	if ready := apimeta.FindStatusCondition(obj.GetConditions(), fluxmeta.ReadyCondition); ready != nil {
		resource.Ready = string(ready.Status)
		resource.Reason = ready.Reason
		resource.Message = ready.Message
	}
	resource.RecentEvents = d.recentEventsFor(ctx, kind, name, namespace)
	return resource
}

func (d *pluginCatalogDebugger) recentEventsFor(ctx context.Context, kind, name, namespace string) []eventEntry {
	eventList := &corev1.EventList{}
	selector := fields.AndSelectors(
		fields.OneTermEqualSelector(utils.EventInvolvedObjectName, name),
		fields.OneTermEqualSelector(utils.EventInvolvedObjectKind, kind),
	)
	if err := d.client.List(ctx, eventList,
		client.InNamespace(namespace),
		client.MatchingFieldsSelector{Selector: selector},
	); err != nil {
		d.log.V(2).Info("could not list events", "kind", kind, "name", name, "error", err)
		return nil
	}
	return recentEvents(eventList.Items, maxRecentEvents)
}

func greenhouseConditionStatus(pd *greenhousev1alpha1.PluginDefinition, condType greenhousemetav1alpha1.ConditionType) fluxResourceStatus {
	resource := fluxResourceStatus{Kind: string(condType), Name: pd.Name}
	if c := pd.Status.GetConditionByType(condType); c != nil {
		resource.Ready = string(c.Status)
		resource.Reason = string(c.Reason)
		resource.Message = c.Message
	}
	return resource
}

func markRootCause(status *sourceReconcileStatus) {
	for i := range status.Resources {
		if status.Resources[i].Ready != string(metav1.ConditionTrue) {
			status.Resources[i].RootCause = true
			status.Broken = true
			return
		}
	}
}

func chartRemediationHint(pd *greenhousev1alpha1.PluginDefinition, chartStatus, chartMsg string) string {
	artifact := pd.Status.LastSyncedArtifact
	replicatedBefore := artifact != nil && artifact.ReplicationStatus == greenhousev1alpha1.ReplicationStatusReplicated
	chartUnavailable := chartStatus != string(metav1.ConditionTrue) &&
		(strings.Contains(chartMsg, utils.ChartNotFoundSignature) ||
			strings.Contains(chartMsg, utils.ChartDeniedSignature) ||
			strings.Contains(chartMsg, utils.ChartMissingRepoSignature))

	if replicatedBefore && chartUnavailable {
		return utils.ChartGarbageCollectedHint
	}
	return ""
}
