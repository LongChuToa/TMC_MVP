package api

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"github.com/rs/zerolog/log"
	"net/http"
	"os"
	"time"
)

// Public requests may omit a client certificate. Internal route middleware
// still requires a certificate verified by this listener against the client CA.
func (s *Service) ConfigureTLS(certFile, keyFile, clientCAFile string) error {
	if certFile == "" && keyFile == "" && clientCAFile == "" {
		return nil
	}
	if certFile == "" || keyFile == "" || clientCAFile == "" {
		return fmt.Errorf("TLS_CERT_FILE, TLS_KEY_FILE and TLS_CLIENT_CA_FILE must be supplied together")
	}
	if _, err := tls.LoadX509KeyPair(certFile, keyFile); err != nil {
		return fmt.Errorf("load server TLS certificate: %w", err)
	}
	data, err := os.ReadFile(clientCAFile)
	if err != nil {
		return fmt.Errorf("load TLS client CA: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(data) {
		return fmt.Errorf("TLS client CA contains no certificates")
	}
	s.tlsConfig = &tls.Config{MinVersion: tls.VersionTLS12, ClientAuth: tls.VerifyClientCertIfGiven, ClientCAs: pool}
	s.tlsCertFile, s.tlsKeyFile = certFile, keyFile
	return nil
}

func (s *Service) Start(ctx context.Context) {
	log.Info().Str("port", s.port).Msg("Service started")

	server := &http.Server{Addr: ":" + s.port, Handler: s.engine, ReadHeaderTimeout: 5 * time.Second, TLSConfig: s.tlsConfig}
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Error().Err(err).Msg("HTTP shutdown failed")
			_ = server.Close()
		}
	}()
	var err error
	if s.tlsConfig != nil {
		err = server.ListenAndServeTLS(s.tlsCertFile, s.tlsKeyFile)
	} else {
		err = server.ListenAndServe()
	}
	if err != nil && err != http.ErrServerClosed {
		log.Fatal().Err(err).Msg("Failed to start Service")
		return
	}
	<-shutdownDone
}
