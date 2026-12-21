package httpapi

import (
	"context"
	"errors"
	"fmt"
	"github.com/luannt2002/eais/internal/runtime"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/luannt2002/eais/core/auth"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/observability/traces"
)

type ServeOptions struct {
	Addr             string
	StaticPrincipals map[string]contracts.Principal
	Logger           *slog.Logger
}

func Serve(parent context.Context, cfg runtime.Config, opts ServeOptions, stdout, stderr io.Writer) int {
	verifier, delSigner, err := buildAuthFromEnv(os.Getenv)
	if err != nil {
		fmt.Fprintln(stderr, "serve:", err)
		return 2
	}
	if verifier == nil && len(opts.StaticPrincipals) == 0 {
		fmt.Fprintln(stderr, "serve: cần EAIS_SSO_JWKS_URL hoặc EAIS_SSO_SIGNING_KEY")
		return 2
	}
	addr := strings.TrimSpace(opts.Addr)
	if addr == "" {
		addr = strings.TrimSpace(os.Getenv("EAIS_LISTEN"))
	}
	if addr == "" {
		addr = ":8080"
	}
	hostGuard := runtime.EnvBool(os.Getenv, "EAIS_HOST_GUARD")
	if hostGuard {
		if err := checkListenAddr(addr); err != nil {
			fmt.Fprintln(stderr, "serve:", err)
			return 2
		}
	}

	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()
	log := opts.Logger
	if log == nil {
		log = slog.New(slog.NewJSONHandler(stderr, nil))
	}
	st, ok := runtime.OpenStore(ctx, stderr)
	if !ok {
		return 1
	}
	defer st.Close()

	cfg.Answer = true
	router := newTenantRouter(nil)
	dbApps, err := loadDBTenants(ctx, cfg, st, st, st, log, router)
	if err != nil {
		fmt.Fprintln(stderr, "serve:", traces.Sanitize(err.Error()))
		return 1
	}
	if len(dbApps) == 0 {
		fmt.Fprintln(stderr, "serve: chưa có tenant pack nào trong PostgreSQL (hãy chạy db/seeds/001_seed.sql hoặc POST /v1/tenants)")
		return 2
	}
	primary := dbApps[0]
	flowCfg := runtime.LoadFlowLogConfig(os.Getenv)
	srv := newServer(primary, opts.StaticPrincipals, log)
	srv.tenants = router
	a := primary
	srv.flowLog = flowCfg.NewLogger(stderr)
	srv.hostGuard = hostGuard
	srv.inspectorEnabled = hostGuard && runtime.EnvBool(os.Getenv, "EAIS_INSPECTOR_ENABLED")
	if verifier != nil {
		jwtAuth := auth.NewJWTAuthenticator(verifier, st, st)
		var del *auth.DelegationService
		if delSigner != nil {
			del, err = auth.NewDelegationService(delSigner, st, nil)
			if err != nil {
				fmt.Fprintln(stderr, "serve: khởi tạo delegation service thất bại:", err)
				return 1
			}
		}
		if len(opts.StaticPrincipals) > 0 {
			srv.withDelegation(del, wrapAgentKeyAuth(st, jwtAuth))
		} else {
			srv.authenticator = wrapAgentKeyAuth(st, jwtAuth)
			srv.delegation = del
		}
	}

	var ln net.Listener
	if hostGuard {
		ln, err = listenLoopback(addr)
	} else {
		ln, err = net.Listen("tcp", addr)
	}
	if err != nil {
		fmt.Fprintln(stderr, "serve:", err)
		return 2
	}
	ectx, ecancel := context.WithTimeout(ctx, ingestTimeout)
	for _, tid := range router.TenantIDs() {
		if n, ferr := st.FailStaleIngestJobs(ectx, tid, 15*time.Minute); ferr != nil {
			log.Warn("fail stale ingest jobs failed", "tenant", tid, "err", traces.Sanitize(ferr.Error()))
		} else if n > 0 {
			log.Info("marked stale ingest jobs failed", "tenant", tid, "count", n)
		}
		ta, ok := router.ForTenant(tid)
		if !ok {
			continue
		}
		if _, err = ta.Embed(ectx); err != nil {
			ecancel()
			ln.Close()
			fmt.Fprintln(stderr, "serve:", traces.Sanitize(err.Error()))
			return 1
		}
	}
	ecancel()

	srv.startCrossPodSync(ctx)
	log.Info("khởi động máy chủ", "addr", ln.Addr().String(), "tenant", a.TenantID(), "model", a.Model.Name, "code_version", runtime.BuildRevision())
	fmt.Fprintf(stdout, "đang nghe http://%s\n", ln.Addr())
	hs := &http.Server{
		Handler:           srv.handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	done := make(chan error, 1)
	go func() { done <- hs.Serve(ln) }()
	select {
	case err := <-done:
		fmt.Fprintln(stderr, "serve:", err)
		return 1
	case <-ctx.Done():
	}
	shutCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := hs.Shutdown(shutCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(stderr, "serve: tắt chưa gọn:", err)
	}
	return 0
}

func listenLoopback(addr string) (net.Listener, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	if tcp, ok := ln.Addr().(*net.TCPAddr); !ok || !tcp.IP.IsLoopback() {
		ln.Close()
		return nil, fmt.Errorf("địa chỉ thực sự gắn %s không phải loopback — từ chối", ln.Addr())
	}
	return ln, nil
}
