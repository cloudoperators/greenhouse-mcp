// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// Package klient owns creation of the shared Kubernetes client used by all
// Greenhouse MCP tools. Centralising client construction here keeps a single
// place to extend behaviour later (e.g. user impersonation) and to discover the
// set of Greenhouse resource kinds known to the client's scheme at startup.
package klient

import (
	"strings"

	greenhousev1alpha1 "github.com/cloudoperators/greenhouse/api/v1alpha1"
	helmv2 "github.com/fluxcd/helm-controller/api/v2"
	kustomizev1 "github.com/fluxcd/kustomize-controller/api/v1"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	sourcev2 "github.com/fluxcd/source-watcher/api/v2/v1beta1"
	"github.com/go-logr/logr"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/client-go/discovery"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// GreenhouseGroup is the API group shared by all Greenhouse CRDs.
const GreenhouseGroup = "greenhouse.sap"

var scheme = runtime.NewScheme()

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(greenhousev1alpha1.AddToScheme(scheme))
	utilruntime.Must(apiextensionsv1.AddToScheme(scheme))
	utilruntime.Must(helmv2.AddToScheme(scheme))
	utilruntime.Must(sourcev1.AddToScheme(scheme))
	utilruntime.Must(sourcev2.AddToScheme(scheme))
	utilruntime.Must(kustomizev1.AddToScheme(scheme))
}

// Client is the shared Kubernetes client wired with the logger and the set of
// Greenhouse resource kinds discovered from the scheme at construction time.
type Client struct {
	client.Client
	Log   logr.Logger
	kinds map[string]struct{} // lowercase plural resource name -> present
}

// New builds a single Kubernetes client from the in-cluster config, falling
// back to the local kubeconfig for development, and populates the known
// Greenhouse kinds from the scheme.
func New(log logr.Logger) (*Client, error) {
	cfg, err := restConfig(log)
	if err != nil {
		log.Error(err, "failed to build REST config")
		return nil, err
	}

	c, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		log.Error(err, "failed to create k8s client")
		return nil, err
	}

	discoveryClient, err := discovery.NewDiscoveryClientForConfig(cfg)
	if err != nil {
		log.Error(err, "failed to create discovery client", "apiServer", cfg.Host)
		return nil, err
	}

	version, err := discoveryClient.ServerVersion()
	if err != nil {
		log.Error(err, "failed to connect, unable to get cluster version", "apiServer", cfg.Host)
		return nil, err
	}
	log.Info("connected to cluster", "apiServer", cfg.Host, "kubernetesVersion", version.GitVersion)

	return &Client{
		Client: c,
		Log:    log,
		kinds:  discoverGreenhouseKinds(scheme),
	}, nil
}

// NewTestClient wraps an existing client.Client with an explicit set of known
// kinds (lowercase plural). It exists for tests that inject a mock client.
func NewTestClient(c client.Client, log logr.Logger, kinds ...string) *Client {
	set := make(map[string]struct{}, len(kinds))
	for _, k := range kinds {
		set[strings.ToLower(k)] = struct{}{}
	}
	return &Client{Client: c, Log: log, kinds: set}
}

// SupportsKind reports whether the given lowercase plural resource name (e.g.
// "clusters", "plugindefinitions") is a known Greenhouse kind.
func (c *Client) SupportsKind(plural string) bool {
	_, ok := c.kinds[strings.ToLower(plural)]
	return ok
}

// Kinds returns the sorted set of known Greenhouse resource kinds (lowercase
// plural).
func (c *Client) Kinds() []string {
	out := make([]string, 0, len(c.kinds))
	for k := range c.kinds {
		out = append(out, k)
	}
	return out
}

// discoverGreenhouseKinds enumerates the scheme for Greenhouse-group types,
// skipping list types and generic meta options, and returns their lowercase
// plural resource names.
func discoverGreenhouseKinds(s *runtime.Scheme) map[string]struct{} {
	kinds := map[string]struct{}{}
	for gvk := range s.AllKnownTypes() {
		if gvk.Group != GreenhouseGroup {
			continue
		}
		if strings.HasSuffix(gvk.Kind, "List") || strings.HasSuffix(gvk.Kind, "Options") || gvk.Kind == "WatchEvent" {
			continue
		}
		kinds[strings.ToLower(gvk.Kind)+"s"] = struct{}{}
	}
	return kinds
}

func restConfig(log logr.Logger) (*rest.Config, error) {
	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	cfg, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loadingRules, &clientcmd.ConfigOverrides{}).ClientConfig()
	if err == nil {
		log.V(2).Info("using kubeconfig", "precedence", loadingRules.Precedence)
		return cfg, nil
	}

	log.V(2).Info("no kubeconfig found, falling back to in-cluster config", "reason", err)
	cfg, err = rest.InClusterConfig()
	if err != nil {
		log.Error(err, "failed to build in-cluster config")
		return nil, err
	}
	return cfg, nil
}
