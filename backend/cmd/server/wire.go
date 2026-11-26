//go:build wireinject

package main

import (
	"net/http"

	"TMC_MVP/internal/config"

	"github.com/google/wire"
)

func InitializeServer() (*http.Server, func(), error) {
	wire.Build(config.LoadConfig, ProvideDatabase, ProvideHTTPServer)
	return nil, nil, nil
}
