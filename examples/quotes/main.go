// Command quotes runs a local OpenAPI service with a request explorer.
package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/drblury/apiweaver/info"
	"github.com/drblury/apiweaver/responder"
	"github.com/drblury/apiweaver/router"
	"github.com/getkin/kin-openapi/openapi3"
)

//go:embed openapi.yaml
var definition []byte

type line struct {
	Quantity  int64 `json:"quantity"`
	UnitCents int64 `json:"unit_cents"`
}

func quotes(res *responder.Responder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input line
		if !res.ReadRequestBody(w, r, &input) {
			return
		}
		// The contract limits both factors before this handler runs.
		res.RespondWithJSON(w, r, http.StatusOK, map[string]int64{"total_cents": input.Quantity * input.UnitCents})
	}
}

func service(ctx context.Context) (http.Handler, error) {
	spec, err := openapi3.NewLoader().LoadFromData(definition)
	if err != nil {
		return nil, err
	}
	if err = spec.Validate(ctx); err != nil {
		return nil, err
	}
	const limit = 4096
	res := responder.NewResponder(responder.WithStrictJSON(), responder.WithMaxBodyBytes(limit))
	api, err := router.TryNew(quotes(res), router.WithSwagger(spec), router.WithBodyLimit(limit), router.WithResponder(res))
	if err != nil {
		return nil, err
	}
	// Only the business API is constrained by this document. Keep the
	// documentation and probe handlers on their own exact method patterns.
	mux := http.NewServeMux()
	metadata := info.NewInfoHandler(
		info.WithInfoProvider(func() any { return spec.Info }),
		info.WithSwaggerProvider(spec.MarshalJSON), info.WithOfflineOpenAPI(),
	)
	metadata.Register(mux)
	mux.Handle("/", api)
	return mux, nil
}

func serve(ctx context.Context, ln net.Listener, h http.Handler) error {
	srv := http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 35 * time.Second, IdleTimeout: 60 * time.Second}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		drain, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(drain); err != nil {
			return errors.Join(err, srv.Close())
		}
		if err := <-done; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

// Prefer the documented address. A developer may already be running
// another service there, so let the OS choose a free loopback port if busy.
func listen(preferred string) (net.Listener, error) {
	ln, err := net.Listen("tcp", preferred)
	// Windows reports the Winsock code. Go's syscall.EADDRINUSE on
	// Windows is a different, application-defined number.
	const wsaAddrInUse = syscall.Errno(10048)
	if errors.Is(err, syscall.EADDRINUSE) || (runtime.GOOS == "windows" && errors.Is(err, wsaAddrInUse)) {
		return net.Listen("tcp", "127.0.0.1:0")
	}
	return ln, err
}

func run() error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	h, err := service(ctx)
	if err != nil {
		return fmt.Errorf("load contract: %w", err)
	}
	ln, err := listen("127.0.0.1:8080")
	if err != nil {
		return err
	}
	slog.Info("Explore the quote service", "url", "http://"+ln.Addr().String()+"/info/openapi.html")
	return serve(ctx, ln, h)
}

func main() {
	if err := run(); err != nil {
		slog.Error("Quote service stopped", "error", err)
		os.Exit(1)
	}
}
