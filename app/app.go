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
	"sync"
	"syscall"
	"time"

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
	a.resourceInit()
	var errChan = make(chan error, 1)
	go func() {
		var listener, err = net.Listen("tcp", a.server.Addr)
		if err != nil {
			errChan <- err
			return
		}
		defer listener.Close()
		for _, fn := range a.hooks.onPostStartup {
			if err = fn(context.Background()); err != nil {
				errChan <- err
			}
		}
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
	a.shutdown()

}

func (a *App) resourceInit() {
	var err error
	var globalCtx, cancel = context.WithTimeout(context.Background(), a.config.StartupTimeout)
	defer cancel()
	var wg sync.WaitGroup
	wg.Go(func() {
		for _, i := range a.hooks.onResourceInit {
			select {
			case <-globalCtx.Done():
				err = globalCtx.Err()
				return
			default:
			}
			var ctx, cancel = context.WithTimeout(globalCtx, i.Duration)
			var cleanFn func(ctx context.Context)
			var start = time.Now()
			a.Logger.Info("startup resource init", "name", i.Name, "status", "started")
			if cleanFn, err = i.Fn(ctx); err != nil {
				a.Logger.Error("startup resource init", "name", i.Name, "status", "error", "duration", time.Since(start), "error", err)
				cancel()
				return
			}
			a.Logger.Info("startup resource init", "name", i.Name, "status", "finished", "duration", time.Since(start))
			cancel()
			if cleanFn != nil {
				select {
				case <-globalCtx.Done():
					var cleanCtx, cancelCleanCtx = context.WithTimeout(context.Background(), i.Duration)
					var start = time.Now()
					a.Logger.Info("resource clean", "name", i.Name, "status", "started")
					cleanFn(cleanCtx)
					a.Logger.Info("resource clean", "name", i.Name, "status", "finished", "duration", time.Since(start))
					cancelCleanCtx()
					err = globalCtx.Err()
					return
				default:
				}
				a.hooks.cleanup = append(a.hooks.cleanup, hooksCleanup{
					Name:     i.Name,
					Duration: i.Duration,
					Fn:       cleanFn,
				})
			}
		}
		for i, fn := range a.hooks.onPreStartup {
			var start = time.Now()
			a.Logger.Info("pre startup", "index", i, "status", "started")
			if err = fn(globalCtx); err != nil {
				a.Logger.Error("pre startup", "index", i, "status", "error", "error", err.Error())
				return
			}
			a.Logger.Info("pre startup", "index", i, "status", "finished", "duration", time.Since(start))
		}
	})
	wg.Wait()
	if err != nil {
		a.BgWorker.Stop()
		a.cleanup(context.Background())
		panic(fmt.Errorf("startup: %w", err))
	}
}

func (a *App) shutdown() {
	var err error
	var ctx, cancel = context.WithTimeout(context.Background(), a.config.ShutdownTimeout)
	defer cancel()
	for i, preShutdownFn := range a.hooks.onPreShutdown {
		var start = time.Now()
		a.Logger.Info("pre shutdown", "index", i, "status", "started")
		preShutdownFn(ctx)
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
		postShutdownFn(ctx)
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
