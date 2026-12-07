// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	greenhousev1alpha1 "github.com/cloudoperators/greenhouse/api/v1alpha1"
	helmv2 "github.com/fluxcd/helm-controller/api/v2"
	"github.com/go-logr/logr"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var scheme = runtime.NewScheme()

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(greenhousev1alpha1.AddToScheme(scheme))
	utilruntime.Must(apiextensionsv1.AddToScheme(scheme))
	utilruntime.Must(helmv2.AddToScheme(scheme))
}

// Greenhouse is the domain object that wires together the shared Kubernetes
// client and the logger used across all tool handlers. A single client is
// built once from the in-cluster config and shared by every tool.
type Greenhouse struct {
	client.Client
	log logr.Logger
}

// NewGreenhouse constructs a Greenhouse by resolving the REST config through
// the standard in-cluster → kubeconfig discovery chain and building a single
// shared client.
func NewGreenhouse(log logr.Logger, apiServer string) (*Greenhouse, error) {
	cfg, err := getRESTConfig(log, apiServer)
	if err != nil {
		log.Error(err, "failed to build REST config")
		return nil, err
	}

	kubeClient, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		log.Error(err, "failed to create k8s client")
		return nil, err
	}

	return &Greenhouse{
		Client: kubeClient,
		log:    log,
	}, nil
}

func getRESTConfig(log logr.Logger, apiServer string) (*rest.Config, error) {
	cfg, err := rest.InClusterConfig()
	if err == nil {
		log.V(2).Info("in-cluster config detected, overriding host with greenhouse settings")
		cfg.Host = apiServer
		return cfg, nil
	}

	log.V(2).Info("in-cluster config not available, falling back to kubeconfig", "reason", err)
	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	configOverrides := &clientcmd.ConfigOverrides{}
	kubeConfig := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loadingRules, configOverrides)

	cfg, err = kubeConfig.ClientConfig()
	if err != nil {
		log.Error(err, "failed to load kubeconfig")
		return nil, err
	}
	return cfg, nil
}
