// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"context"
	"strings"

	greenhouseapis "github.com/cloudoperators/greenhouse/api"
	greenhousev1alpha1 "github.com/cloudoperators/greenhouse/api/v1alpha1"
	"github.com/cloudoperators/greenhouse/pkg/lifecycle"
	helmv2 "github.com/fluxcd/helm-controller/api/v2"
	fluxmeta "github.com/fluxcd/pkg/apis/meta"
	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/fields"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/cloudoperators/greenhouse-mcp/internal/utils"
)

const (
	centralClusterName    = "greenhouse (central cluster)"
	centralClusterVersion = "n/a"
	unknownVersion        = "unknown"
	maxHistoryLength      = 10
)

type pluginReport struct {
	Name                 string            `json:"name"`
	Namespace            string            `json:"namespace"`
	PluginDefinition     string            `json:"pluginDefinition"`
	PluginDefinitionKind string            `json:"pluginDefinitionKind"`
	ClusterName          string            `json:"clusterName"`
	ReleaseNamespace     string            `json:"releaseNamespace"`
	HelmReleaseStatus    string            `json:"helmReleaseStatus"`
	Suspended            bool              `json:"suspended"`
	Conditions           []statusCondition `json:"conditions"`
}

type pluginDefinitionReport struct {
	Found      bool              `json:"found"`
	Name       string            `json:"name"`
	HelmChart  *helmChartInfo    `json:"helmChart,omitempty"`
	Labels     map[string]string `json:"labels,omitempty"`
	Conditions []statusCondition `json:"conditions"`
}

type helmChartInfo struct {
	Name       string `json:"name"`
	Repository string `json:"repository"`
	Version    string `json:"version"`
}

type catalogReport struct {
	Found      bool              `json:"found"`
	Name       string            `json:"name"`
	Conditions []statusCondition `json:"conditions"`
}

type clusterReport struct {
	Name              string            `json:"name"`
	KubernetesVersion string            `json:"kubernetesVersion"`
	Conditions        []statusCondition `json:"conditions"`
}

type chartReference struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Namespace string `json:"namespace,omitempty"`
}

type imageReplacement struct {
	Original string `json:"original"`
	Replaced string `json:"replaced"`
	Tag      string `json:"tag,omitempty"`
	Digest   string `json:"digest,omitempty"`
}

type releaseSnapshot struct {
	ChartVersion string `json:"chartVersion"`
	AppVersion   string `json:"appVersion,omitempty"`
	Status       string `json:"status"`
	Version      int    `json:"version"`
	LastDeployed string `json:"lastDeployed"`
}

type deployedResource struct {
	Group     string `json:"group,omitempty"`
	Kind      string `json:"kind"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name"`
	Version   string `json:"version"`
}

type helmReleaseReport struct {
	Found                      bool               `json:"found"`
	Ready                      bool               `json:"ready"`
	ChartRef                   *chartReference    `json:"chartRef,omitempty"`
	Dependencies               []string           `json:"dependencies,omitempty"`
	ImageReplacements          []imageReplacement `json:"imageReplacements,omitempty"`
	LastAttemptedRevision      string             `json:"lastAttemptedRevision,omitempty"`
	LastAttemptedReleaseAction string             `json:"lastAttemptedReleaseAction,omitempty"`
	UpgradeFailures            int64              `json:"upgradeFailures,omitempty"`
	InstallFailures            int64              `json:"installFailures,omitempty"`
	History                    []releaseSnapshot  `json:"history,omitempty"`
	DeployedResources          []deployedResource `json:"deployedResources,omitempty"`
	Conditions                 []statusCondition  `json:"conditions"`
}

type pluginDebugReport struct {
	Plugin           pluginReport           `json:"plugin"`
	PluginDefinition pluginDefinitionReport `json:"pluginDefinition"`
	Catalog          *catalogReport         `json:"catalog,omitempty"`
	Cluster          clusterReport          `json:"cluster"`
	HelmRelease      helmReleaseReport      `json:"helmRelease"`
	RecentEvents     []eventEntry           `json:"recentEvents"`
}

type pluginDebugger struct {
	client        client.Client
	log           logr.Logger
	report        pluginDebugReport
	plugin        *greenhousev1alpha1.Plugin
	withInventory bool
}

func newPluginDebugger(c client.Client, log logr.Logger, withInventory bool) *pluginDebugger {
	return &pluginDebugger{client: c, log: log, withInventory: withInventory}
}

func (d *pluginDebugger) withPlugin(ctx context.Context, name, namespace string) *pluginDebugger {
	plugin := &greenhousev1alpha1.Plugin{}
	if err := d.client.Get(ctx, client.ObjectKey{Name: name, Namespace: namespace}, plugin); err != nil {
		d.log.Error(err, "failed to get plugin", "name", name, "namespace", namespace)
		d.report.Plugin = pluginReport{
			Name: name, Namespace: namespace,
			Conditions: []statusCondition{{Type: conditionTypeFetch, Status: statusError, Message: utils.KubeErr(err).Error()}},
		}
		return d
	}

	d.plugin = plugin
	_, suspended := plugin.Annotations[lifecycle.SuspendAnnotation]
	d.report.Plugin = pluginReport{
		Name:                 plugin.Name,
		Namespace:            plugin.Namespace,
		PluginDefinition:     plugin.Spec.PluginDefinitionRef.Name,
		PluginDefinitionKind: plugin.Spec.PluginDefinitionRef.Kind,
		ClusterName:          plugin.Spec.ClusterName,
		ReleaseNamespace:     plugin.Spec.ReleaseNamespace,
		HelmReleaseStatus:    helmReleaseStatus(plugin.Status.HelmReleaseStatus),
		Suspended:            suspended,
		Conditions:           extractGreenhouseConditions(plugin.Status.Conditions),
	}
	return d
}

func (d *pluginDebugger) withPluginDefinition(ctx context.Context) *pluginDebugger {
	if d.plugin == nil {
		return d
	}
	name := d.plugin.Spec.PluginDefinitionRef.Name
	namespace := d.plugin.Namespace

	pd := &greenhousev1alpha1.PluginDefinition{}
	if err := d.client.Get(ctx, client.ObjectKey{Name: name, Namespace: namespace}, pd); err != nil {
		d.log.Error(err, "failed to get plugin definition", "name", name, "namespace", namespace)
		d.report.PluginDefinition = pluginDefinitionReport{
			Found: false, Name: name,
			Conditions: []statusCondition{{Type: conditionTypeFetch, Status: statusError, Message: utils.KubeErr(err).Error()}},
		}
		return d
	}

	var chart *helmChartInfo
	if pd.Spec.HelmChart != nil {
		chart = &helmChartInfo{Name: pd.Spec.HelmChart.Name, Repository: pd.Spec.HelmChart.Repository, Version: pd.Spec.HelmChart.Version}
	}
	d.report.PluginDefinition = pluginDefinitionReport{
		Found:      true,
		Name:       pd.Name,
		HelmChart:  chart,
		Labels:     pd.Labels,
		Conditions: extractGreenhouseConditions(pd.Status.Conditions),
	}

	if catalogName, ok := pd.Labels[greenhouseapis.LabelKeyCatalog]; ok {
		d.withCatalog(ctx, catalogName, namespace)
	}
	return d
}

func (d *pluginDebugger) withCatalog(ctx context.Context, name, namespace string) {
	cat := &greenhousev1alpha1.Catalog{}
	if err := d.client.Get(ctx, client.ObjectKey{Name: name, Namespace: namespace}, cat); err != nil {
		d.log.Error(err, "failed to get catalog", "name", name, "namespace", namespace)
		d.report.Catalog = &catalogReport{
			Found: false, Name: name,
			Conditions: []statusCondition{{Type: conditionTypeFetch, Status: statusError, Message: utils.KubeErr(err).Error()}},
		}
		return
	}
	d.report.Catalog = &catalogReport{
		Found:      true,
		Name:       cat.Name,
		Conditions: extractGreenhouseConditions(cat.Status.Conditions),
	}
}

func (d *pluginDebugger) withCluster(ctx context.Context) *pluginDebugger {
	if d.plugin == nil {
		return d
	}
	clusterName := d.plugin.Spec.ClusterName
	if clusterName == "" {
		d.report.Cluster = clusterReport{Name: centralClusterName, KubernetesVersion: centralClusterVersion}
		return d
	}

	cluster := &greenhousev1alpha1.Cluster{}
	if err := d.client.Get(ctx, client.ObjectKey{Name: clusterName, Namespace: d.plugin.Namespace}, cluster); err != nil {
		d.log.Error(err, "failed to get cluster", "name", clusterName, "namespace", d.plugin.Namespace)
		d.report.Cluster = clusterReport{
			Name: clusterName, KubernetesVersion: unknownVersion,
			Conditions: []statusCondition{{Type: conditionTypeFetch, Status: statusError, Message: utils.KubeErr(err).Error()}},
		}
		return d
	}
	d.report.Cluster = clusterReport{
		Name:              clusterName,
		KubernetesVersion: cluster.Status.KubernetesVersion,
		Conditions:        extractGreenhouseConditions(cluster.Status.Conditions),
	}
	return d
}

func (d *pluginDebugger) withHelmRelease(ctx context.Context, name, namespace string) *pluginDebugger {
	hr := &helmv2.HelmRelease{}
	if err := d.client.Get(ctx, client.ObjectKey{Name: name, Namespace: namespace}, hr); err != nil {
		d.log.V(2).Info("HelmRelease not found", "name", name, "namespace", namespace, "error", err)
		d.report.HelmRelease = helmReleaseReport{
			Found:      false,
			Conditions: []statusCondition{{Type: conditionTypeFetch, Status: statusError, Message: utils.KubeErr(err).Error()}},
		}
		return d
	}

	report := helmReleaseReport{
		Found:                      true,
		Ready:                      apimeta.IsStatusConditionTrue(hr.Status.Conditions, fluxmeta.ReadyCondition),
		ChartRef:                   helmChartRef(hr),
		Dependencies:               dependencyNames(hr.Spec.DependsOn),
		ImageReplacements:          imageReplacements(hr.Spec.PostRenderers),
		LastAttemptedRevision:      hr.Status.LastAttemptedRevision,
		LastAttemptedReleaseAction: string(hr.Status.LastAttemptedReleaseAction),
		UpgradeFailures:            hr.Status.UpgradeFailures,
		InstallFailures:            hr.Status.InstallFailures,
		History:                    releaseHistory(hr.Status.History, maxHistoryLength),
		Conditions:                 extractFluxConditions(hr.Status.Conditions),
	}
	if d.withInventory {
		report.DeployedResources = deployedResources(hr.Status.Inventory)
	}
	d.report.HelmRelease = report
	return d
}

func (d *pluginDebugger) withEvents(ctx context.Context, name, namespace string) *pluginDebugger {
	eventList := &corev1.EventList{}
	selector := fields.AndSelectors(
		fields.OneTermEqualSelector(utils.EventInvolvedObjectName, name),
		fields.OneTermEqualSelector(utils.EventInvolvedObjectKind, helmv2.HelmReleaseKind),
	)
	if err := d.client.List(ctx, eventList,
		client.InNamespace(namespace),
		client.MatchingFieldsSelector{Selector: selector},
	); err != nil {
		d.log.V(2).Info("could not list helmrelease events", "name", name, "error", err)
		return d
	}
	d.report.RecentEvents = recentEvents(eventList.Items, maxRecentEvents)
	return d
}

func (d *pluginDebugger) build() pluginDebugReport {
	return d.report
}

func helmReleaseStatus(status *greenhousev1alpha1.HelmReleaseStatus) string {
	if status == nil {
		return ""
	}
	return status.Status
}

func helmChartRef(hr *helmv2.HelmRelease) *chartReference {
	if hr.Spec.ChartRef != nil {
		return &chartReference{Kind: hr.Spec.ChartRef.Kind, Name: hr.Spec.ChartRef.Name, Namespace: hr.Spec.ChartRef.Namespace}
	}
	if hr.Spec.Chart != nil {
		return &chartReference{
			Kind:      hr.Spec.Chart.Spec.SourceRef.Kind,
			Name:      hr.Spec.Chart.Spec.SourceRef.Name,
			Namespace: hr.Spec.Chart.Spec.SourceRef.Namespace,
		}
	}
	return nil
}

func dependencyNames(deps []helmv2.DependencyReference) []string {
	var names []string
	for _, dep := range deps {
		names = append(names, dep.Name)
	}
	return names
}

func imageReplacements(postRenderers []helmv2.PostRenderer) []imageReplacement {
	var replacements []imageReplacement
	for _, pr := range postRenderers {
		if pr.Kustomize == nil {
			continue
		}
		for _, img := range pr.Kustomize.Images {
			replacements = append(replacements, imageReplacement{
				Original: img.Name,
				Replaced: img.NewName,
				Tag:      img.NewTag,
				Digest:   img.Digest,
			})
		}
	}
	return replacements
}

func releaseHistory(snapshots helmv2.Snapshots, limit int) []releaseSnapshot {
	var history []releaseSnapshot
	for _, s := range snapshots {
		if s == nil {
			continue
		}
		history = append(history, releaseSnapshot{
			ChartVersion: s.ChartVersion,
			AppVersion:   s.AppVersion,
			Status:       s.Status,
			Version:      s.Version,
			LastDeployed: s.LastDeployed.Format(timestampFormat),
		})
	}
	if limit > 0 && len(history) > limit {
		history = history[:limit]
	}
	return history
}

func extractFluxConditions(conditions []metav1.Condition) []statusCondition {
	var result []statusCondition
	for _, c := range conditions {
		result = append(result, statusCondition{
			Type:               c.Type,
			Status:             string(c.Status),
			Reason:             c.Reason,
			Message:            c.Message,
			LastTransitionTime: c.LastTransitionTime.Format(timestampFormat),
		})
	}
	return result
}

func deployedResources(inventory *helmv2.ResourceInventory) []deployedResource {
	if inventory == nil {
		return nil
	}
	resources := make([]deployedResource, 0, len(inventory.Entries))
	for _, entry := range inventory.Entries {
		parts := strings.Split(entry.ID, "_")
		if len(parts) != 4 {
			continue
		}
		resources = append(resources, deployedResource{
			Namespace: parts[0],
			Name:      parts[1],
			Group:     parts[2],
			Kind:      parts[3],
			Version:   entry.Version,
		})
	}
	return resources
}
