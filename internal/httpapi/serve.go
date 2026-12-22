package httpapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/luannt2002/eais/core/auth"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/internal/config"
	"github.com/luannt2002/eais/internal/httpapi/middleware"
	"github.com/luannt2002/eais/internal/runtime"
	"github.com/luannt2002/eais/observability/traces"
)

type ServeOptions struct {
	Addr             string
	StaticPrincipals map[string]contracts.Principal
	Logger           *slog.Logger
}

func Serve(parent context.Context, cfg runtime.Config, opts ServeOptions, stdout, stderr io.Writer) int {
	appCfg, err := config.Load(os.Getenv)
	if err != nil {
		fmt.Fprintln(stderr, "serve:", err)
		return 2
	}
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
		addr = appCfg.HTTP.ListenAddr
	}
	hostGuard := appCfg.HTTP.HostGuard
	if hostGuard {
		if err := middleware.CheckListenAddr(addr); err != nil {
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
	if err := checkProdPreflight(appCfg, exec.LookPath, log); err != nil {
		fmt.Fprintln(stderr, "serve:", err)
		return 2
	}
	st, ok := runtime.OpenStoreWithPool(ctx, appCfg.PG, stderr)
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
	srv, err := newServerWithConfig(primary, opts.StaticPrincipals, log, appCfg)
	if err != nil {
		fmt.Fprintln(stderr, "serve:", traces.Sanitize(err.Error()))
		return 1
	}
	hasPGConfirm, hasPGJobs := runtime.HasPGMultiPodStores(st, appCfg.Paths.JobsStatePath)
	if err := checkProdMultiPodStores(appCfg, hasPGConfirm, hasPGJobs); err != nil {
		fmt.Fprintln(stderr, "serve:", err)
		return 2
	}
	srv.tenants = router
	srv.baseCtx = ctx
	a := primary
	srv.flowLog = flowCfg.NewLogger(stderr)
	srv.hostGuard = hostGuard
	srv.inspectorEnabled = hostGuard && appCfg.HTTP.InspectorEnabled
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
			srv.withDelegation(del, jwtAuth)
			srv.authenticator = wrapAgentKeyAuth(st, srv.authenticator)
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

	var opsLn net.Listener
	var opsServer *http.Server
	if appCfg.HTTP.OpsListenAddr != "" {
		opsLn, err = net.Listen("tcp", appCfg.HTTP.OpsListenAddr)
		if err != nil {
			ln.Close()
			fmt.Fprintln(stderr, "serve: ops listener:", err)
			return 2
		}
		opsServer = &http.Server{
			Handler:           srv.opsHandler(),
			ReadHeaderTimeout: appCfg.HTTP.ReadHeaderTimeout,
			ReadTimeout:       appCfg.HTTP.ReadTimeout,
			IdleTimeout:       appCfg.HTTP.IdleTimeout,
			MaxHeaderBytes:    16 << 10,
			ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
		}
	}

	bootCtx, bootCancel := context.WithTimeout(ctx, 30*time.Second)
	for _, tid := range router.TenantIDs() {
		if n, ferr := st.FailStaleIngestJobs(bootCtx, tid, 15*time.Minute); ferr != nil {
			log.Warn("fail stale ingest jobs failed", "tenant", tid, "err", traces.Sanitize(ferr.Error()))
		} else if n > 0 {
			log.Info("marked stale ingest jobs failed", "tenant", tid, "count", n)
		}
	}
	bootCancel()

	startBackgroundEmbed(ctx, router, log)
	srv.startCrossPodSync(ctx)

	log.Info("khởi động máy chủ", "addr", ln.Addr().String(), "ops_addr", appCfg.HTTP.OpsListenAddr, "tenant", a.TenantID(), "model", a.Model.Name, "code_version", runtime.BuildRevision())
	fmt.Fprintf(stdout, "đang nghe http://%s\n", ln.Addr())
	hs := &http.Server{
		Handler:           srv.handler(),
		ReadHeaderTimeout: appCfg.HTTP.ReadHeaderTimeout,
		ReadTimeout:       appCfg.HTTP.ReadTimeout,
		IdleTimeout:       appCfg.HTTP.IdleTimeout,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	done := make(chan error, 2)
	go func() { done <- hs.Serve(ln) }()
	if opsServer != nil {
		go func() {
			if serr := opsServer.Serve(opsLn); serr != nil && !errors.Is(serr, http.ErrServerClosed) {
				done <- fmt.Errorf("ops server: %w", serr)
			}
		}()
	}
	select {
	case err := <-done:
		fmt.Fprintln(stderr, "serve:", err)
		return 1
	case <-ctx.Done():
	}
	shutCtx, cancel := context.WithTimeout(context.Background(), appCfg.HTTP.ShutdownGrace)
	defer cancel()
	if opsServer != nil {
		if err := opsServer.Shutdown(shutCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintln(stderr, "serve: tắt ops server chưa gọn:", err)
		}
	}
	if err := hs.Shutdown(shutCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(stderr, "serve: tắt chưa gọn:", err)
	}
	srv.waitBackground(shutCtx)
	return 0
}

func startBackgroundEmbed(ctx context.Context, router *tenantRouter, log *slog.Logger) {
	if router == nil {
		return
	}
	go func() {
		for _, tid := range router.TenantIDs() {
			if ctx.Err() != nil {
				return
			}
			ta, ok := router.ForTenant(tid)
			if !ok {
				continue
			}
			embedTenantWithBackoff(ctx, tid, ta, log, 5, time.Second)
		}
	}()
}

func embedTenantWithBackoff(ctx context.Context, tid contracts.TenantID, ta *runtime.App, log *slog.Logger, maxAttempts int, initialBackoff time.Duration) {
	backoff := initialBackoff
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if ctx.Err() != nil {
			return
		}
		ectx, ecancel := context.WithTimeout(ctx, ingestTimeout)
		_, err := ta.Embed(ectx)
		ecancel()
		if err == nil {
			return
		}
		if log != nil {
			log.Warn("background tenant embed failed", "tenant", tid, "attempt", attempt, "max_attempts", maxAttempts, "err", traces.Sanitize(err.Error()))
		}
		if attempt == maxAttempts {
			return
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		backoff *= 2
		if backoff > 60*time.Second {
			backoff = 60 * time.Second
		}
	}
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
