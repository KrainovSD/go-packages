package app

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"syscall"
	"time"

	"github.com/KrainovSD/go-packages/helpers"
	"github.com/KrainovSD/go-packages/logs"
	"github.com/KrainovSD/go-packages/metrics"
	"github.com/KrainovSD/go-packages/traces"
	"github.com/KrainovSD/go-packages/web"
)

type App struct {
	Logger               *slog.Logger
	Traces               *traces.Provider
	Metrics              *metrics.Provider
	BgWorker             *BackgroundWorker
	mux                  *Mux
	hooks                *Hooks
	server               *http.Server
	config               *Config
	shutdownSignal       context.Context
	cancelShutdownSignal func()
}

func New(config *Config) *App {
	var cloneConfig = *config
	if config.BackgroundWorker != nil {
		var backgroundWorker = *config.BackgroundWorker
		cloneConfig.BackgroundWorker = &backgroundWorker
	}
	if config.Server != nil {
		var server = *config.Server
		cloneConfig.Server = &server
	}
	if config.Observability != nil {
		var observability = *config.Observability
		cloneConfig.Observability = &observability
	}
	config = &cloneConfig
	config.setDefaults()
	if config.Observability.Pprof {
		go startPprof(config.Observability.PprofPort)
	}
	var startupCtx, cancelStartupCtx = context.WithTimeout(context.Background(), config.StartupTimeout)
	defer cancelStartupCtx()
	var logger *slog.Logger = config.Observability.Logger
	if config.Observability.Logger == nil {
		logger = slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			Level:     config.Observability.LogLevel,
			AddSource: false,
		}))
	}
	var traceProvider = traces.NewProvider(startupCtx, &traces.ProviderOptions{
		Url:      config.Observability.OtlpExporterURL,
		Protocol: config.Observability.OtlpProtocol,
		Service:  config.ServiceName,
		Logger:   logger,
	})
	var metricProvider = metrics.NewProvider(&metrics.ProviderOptions{
		Service: config.ServiceName,
		Logger:  logger,
	})
	if config.Observability.Logger == nil {
		if !config.Observability.LogColor {
			logger = slog.New(logs.NewTraceHandler(&logs.TraceHandlerOptions{
				Handler: slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
					Level:     config.Observability.LogLevel,
					AddSource: false,
				}),
				TraceProvider: traceProvider,
				Key:           config.Observability.LogTraceIDKey,
			}))
		} else {
			logger = slog.New(logs.NewTraceHandler(&logs.TraceHandlerOptions{
				Handler: logs.NewFormatHandler(os.Stdout, &logs.FormatHandlerOptions{
					Level:  config.Observability.LogLevel,
					Colors: true,
				}),
				TraceProvider: traceProvider,
				Key:           config.Observability.LogTraceIDKey,
			}))
		}
	}
	var hooks = newHooks()
	var mux = &Mux{
		mux: &http.ServeMux{},
		middlewares: []MuxMiddleware{
			{
				ID: web.WriterMiddlewareID,
				Fn: web.NewWriterMiddleware(&web.WriterMiddlewareOptions{
					Compress:        config.Server.CompressResponse,
					CompressLevel:   config.Server.CompressResponseLevel,
					CompressMinSize: config.Server.CompressResponseMinSize,
					ShouldCompress:  config.Server.ShouldCompress,
				}),
			},
			{
				ID: traces.MiddlewareID,
				Fn: traces.NewMiddleware(&traces.MiddlewareOptions{
					Traces: traceProvider,
					StaticClassifier: &web.StaticClassifierOptions{
						Enabled:           true,
						DynamicExtensions: config.Observability.DynamicExtensions,
						Custom:            config.Observability.IsStatic,
					},
				}),
			},
			{
				ID: metrics.MiddlewareID,
				Fn: metrics.NewMiddleware(&metrics.MiddlewareOptions{
					Metrics: metricProvider,
				}),
			},
			{
				ID: logs.MiddlewareID,
				Fn: logs.NewMiddleware(&logs.MiddlewareOptions{
					Log: logger,
					StaticClassifier: &web.StaticClassifierOptions{
						Enabled:           true,
						DynamicExtensions: config.Observability.DynamicExtensions,
						Custom:            config.Observability.IsStatic,
					},
				}),
			},
			{
				ID: web.SizeLimitMiddlewareID,
				Fn: web.NewSizeLimitMiddleware(config.Server.BodySizeLimit),
			},
			{
				ID: web.GoalkeeperMiddlewareID,
				Fn: web.NewGoalkeeperMiddleware(),
			},
		},
	}
	var shutdownSignal, cancelShutdownSignal = context.WithCancel(context.Background())
	return &App{
		Logger:   logger,
		Traces:   traceProvider,
		Metrics:  metricProvider,
		BgWorker: NewBackgroundWorker(config.BackgroundWorker.Workers, config.BackgroundWorker.OnPanic, logger),
		hooks:    hooks,
		config:   config,
		mux:      mux,
		server: &http.Server{
			Addr:              ":" + strconv.Itoa(config.Server.Port),
			Handler:           mux.mux,
			ReadTimeout:       config.Server.ReadTimeout,
			WriteTimeout:      config.Server.WriteTimeout,
			IdleTimeout:       config.Server.IdleTimeout,
			ReadHeaderTimeout: config.Server.ReadHeaderTimeout,
			MaxHeaderBytes:    config.Server.MaxHeaderBytes,
		},
		shutdownSignal:       shutdownSignal,
		cancelShutdownSignal: cancelShutdownSignal,
	}
}

func (a *App) ShutdownSignal() context.Context {
	return a.shutdownSignal
}

func (a *App) Mux() *Mux {
	return a.mux
}

func (a *App) Hooks() *Hooks {
	return a.hooks
}

func (a *App) Start() {
	a.startHooks()
	var listener net.Listener
	var err error
	if err = helpers.SafeWork(func() error {
		var lerr error
		if listener, lerr = net.Listen("tcp", a.server.Addr); lerr != nil {
			return fmt.Errorf("listen %s: %w", a.server.Addr, lerr)
		}
		return nil
	}); err != nil {
		a.panic(fmt.Errorf("create listener: %w", err))
		return
	}
	for i, fn := range a.hooks.onPostStartup {
		var herr error
		var start = time.Now()
		a.Logger.Info("post startup", "index", i, "status", "started")
		if herr = helpers.SafeWork(func() error { return fn(context.Background()) }); herr != nil {
			listener.Close()
			a.Logger.Error("post startup", "index", i, "status", "error", "error", herr.Error())
			a.panic(fmt.Errorf("post startup index %d: %w", i, herr))
			return
		}
		a.Logger.Info("post startup", "index", i, "status", "finished", "duration", time.Since(start))
	}
	var errChan = make(chan error, 1)
	go func() {
		errChan <- a.server.Serve(listener)
	}()
	var signalCtx, cancelSignal = signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancelSignal()
	select {
	case err, ok := <-errChan:
		if !ok {
			a.Logger.Error("error channel closed")
		} else {
			a.Logger.Error("server error", "error", err.Error())
		}
	case <-signalCtx.Done():
		a.Logger.Info("signal for shutdown received")
	}
	listener.Close()
	a.shutdown()

}

func (a *App) startHooks() {
	var err error
	var globalCtx, cancel = context.WithTimeout(context.Background(), a.config.StartupTimeout)
	defer cancel()
resources:
	for _, i := range a.hooks.onResourceInit {
		select {
		case <-globalCtx.Done():
			err = globalCtx.Err()
			break resources
		default:
		}
		var ctx, cancel = context.WithTimeout(globalCtx, i.Duration)
		var cleanFn func(ctx context.Context)
		var start = time.Now()
		a.Logger.Info("startup resource init", "name", i.Name, "status", "started")
		if err = helpers.SafeWork(func() error {
			var ierr error
			cleanFn, ierr = i.Fn(ctx)
			return ierr
		}); err != nil {
			cancel()
			a.Logger.Error("startup resource init", "name", i.Name, "status", "error", "duration", time.Since(start), "error", err)
			break resources
		}
		a.Logger.Info("startup resource init", "name", i.Name, "status", "finished", "duration", time.Since(start))
		cancel()
		if cleanFn != nil {
			a.hooks.cleanup = append(a.hooks.cleanup, hooksCleanup{
				Name:     i.Name,
				Duration: i.Duration,
				Fn:       cleanFn,
			})
		}
	}
	if err != nil {
		a.panic(err)
	}
preStartup:
	for i, fn := range a.hooks.onPreStartup {
		select {
		case <-globalCtx.Done():
			err = globalCtx.Err()
			break preStartup
		default:
		}
		var start = time.Now()
		a.Logger.Info("pre startup", "index", i, "status", "started")
		if err = helpers.SafeWork(func() error { return fn(globalCtx) }); err != nil {
			a.Logger.Error("pre startup", "index", i, "status", "error", "error", err.Error())
			break
		}
		a.Logger.Info("pre startup", "index", i, "status", "finished", "duration", time.Since(start))
	}
	if err != nil {
		a.panic(err)
	}
}

func (a *App) shutdown() {
	var err error
	var ctx, cancel = context.WithTimeout(context.Background(), a.config.ShutdownTimeout)
	defer cancel()
	for i, preShutdownFn := range a.hooks.onPreShutdown {
		var start = time.Now()
		a.Logger.Info("pre shutdown", "index", i, "status", "started")
		if err = helpers.SafeWork(func() error {
			preShutdownFn(ctx)
			return nil
		}); err != nil {
			a.Logger.Error("pre shutdown", "index", i, "status", "error", "error", err.Error())
		}
		a.Logger.Info("pre shutdown", "index", i, "status", "finished", "duration", time.Since(start))
	}
	var serverCtx, cancelServerCtx = context.WithTimeout(ctx, a.config.ShutdownTimeout*time.Duration(a.config.ShutdownServerBudgetRatio))
	defer cancelServerCtx()
	var start = time.Now()
	a.Logger.Info("server shutdown", "status", "started")
	if err = a.server.Shutdown(serverCtx); err != nil {
		a.Logger.Error("server shutdown", "status", "error", "error", err.Error())
		a.server.Close()
	}
	a.Logger.Info("server shutdown", "status", "finished", "duration", time.Since(start))
	a.cancelShutdownSignal()
	start = time.Now()
	a.Logger.Info("bg worker shutdown", "status", "started")
	a.BgWorker.Stop()
	a.Logger.Info("bg worker shutdown", "status", "finished", "duration", time.Since(start))
	a.cleanup(ctx)
	for i, postShutdownFn := range a.hooks.onPostShutdown {
		var start = time.Now()
		a.Logger.Info("post shutdown", "index", i, "status", "started")
		if err = helpers.SafeWork(func() error {
			postShutdownFn(ctx)
			return nil
		}); err != nil {
			a.Logger.Error("post shutdown", "index", i, "status", "error", "error", err.Error())
		}
		a.Logger.Info("post shutdown", "index", i, "status", "finished", "duration", time.Since(start))
	}
}

func (a *App) cleanup(ctx context.Context) {
	for i, cleaner := range slices.Backward(a.hooks.cleanup) {
		var cleanCtx, cancelCleanCtx = context.WithTimeout(ctx, cleaner.Duration)
		var start = time.Now()
		a.Logger.Info("resource clean", "name", cleaner.Name, "status", "started")
		cleaner.Fn(cleanCtx)
		a.Logger.Info("resource clean", "name", cleaner.Name, "status", "finished", "duration", time.Since(start))
		cancelCleanCtx()
		a.hooks.cleanup = a.hooks.cleanup[:i:i]
	}
}

func (a *App) panic(reason error) {
	a.cancelShutdownSignal()
	a.BgWorker.Stop()
	a.cleanup(context.Background())
	panic(fmt.Errorf("startup: %w", reason))
}
