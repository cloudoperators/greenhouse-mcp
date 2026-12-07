// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/common-nighthawk/go-figure"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	"github.com/cloudoperators/greenhouse-mcp/internal/tools"

	"github.com/cloudoperators/greenhouse-mcp/internal/utils"
)

const (
	port        = 8085
	mcpPath     = "/mcp"
	healthzPath = "/healthz"
	serviceName = "greenhouse-mcp"

	flagGreenhouseAPIServer = "greenhouse-api-server"
	flagBindAddress         = "app-bind-address"

	defaultBindAddress = "localhost"
)

var (
	serverVer           = "dev"
	gitCommit           = "unknown"
	greenhouseAPIServer string
	bindAddress         string
)

func main() {
	flag.StringVar(&greenhouseAPIServer, flagGreenhouseAPIServer, "", "URL of the Greenhouse API server")
	flag.StringVar(&bindAddress, flagBindAddress, defaultBindAddress, "Address to bind the HTTP server to (default: localhost)")

	opts := zap.Options{Development: true}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()

	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&opts)))
	logger := ctrl.Log

	mux := http.NewServeMux()
	mux.HandleFunc(healthzPath, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	server := mcp.NewServer(&mcp.Implementation{
		Name:    serviceName,
		Version: serverVer,
	}, nil)

	server.AddReceivingMiddleware(utils.LoggingMiddleware(logger))

	if err := tools.RegisterTools(logger, server, greenhouseAPIServer); err != nil {
		log.Fatalf("failed to register tools: %v", err)
	}

	handler := mcp.NewStreamableHTTPHandler(func(req *http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		DisableLocalhostProtection: true,
		Stateless:                  true,
	})

	mux.Handle(mcpPath, utils.InjectHTTPMeta(handler))

	listenAddr := net.JoinHostPort(bindAddress, strconv.Itoa(port))
	figure.NewColorFigure("Greenhouse MCP", "doom", "green", true).Print()
	figure.NewColorFigure("MCP Server Version: "+serverVer+" ("+gitCommit+")", "term", "yellow", true).Print()
	fmt.Println()
	logger.Info("starting server", "address", listenAddr)
	srv := &http.Server{
		Addr:              listenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Fatal(srv.ListenAndServe())
}
