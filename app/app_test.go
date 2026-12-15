package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"syscall"
	"testing"
	"time"
)

func TestResourceInitOrder(t *testing.T) {
	var order []string
	var app = &App{
		Logger:   slog.New(slog.DiscardHandler),
		BgWorker: NewBackgroundWorker(1, nil, nil),
		hooks:    newHooks(),
		config:   &Config{StartupTimeout: 5 * time.Second},
	}
	defer app.BgWorker.Stop()
	app.hooks.OnResourceInit("first", time.Second, func(ctx context.Context) (func(context.Context), error) {
		order = append(order, "init:first")
		return func(ctx context.Context) {
			order = append(order, "clean:first")
		}, nil
	})
	app.hooks.OnResourceInit("second", time.Second, func(ctx context.Context) (func(context.Context), error) {
		order = append(order, "init:second")
		return nil, nil
	})
	app.hooks.OnPreStartup(func(ctx context.Context) error {
		order = append(order, "pre:0")
		return nil
	})
	app.hooks.OnPreStartup(func(ctx context.Context) error {
		order = append(order, "pre:1")
		return nil
	})
	app.startHooks()
	var expected = []string{"init:first", "init:second", "pre:0", "pre:1"}
	if len(order) != len(expected) {
		t.Fatalf("expected %v, got %v", expected, order)
	}
	for i := range expected {
		if order[i] != expected[i] {
			t.Fatalf("expected %v, got %v", expected, order)
		}
	}
	app.cleanup(context.Background())
	var cleaned = order[len(expected):]
	if len(cleaned) != 1 || cleaned[0] != "clean:first" {
		t.Errorf("expected reverse cleanup of first only, got %v", cleaned)
	}
	if len(app.hooks.cleanup) != 0 {
		t.Errorf("expected cleanup list emptied, got %d", len(app.hooks.cleanup))
	}
}

func TestResourceInitFailurePanics(t *testing.T) {
	var app = &App{
		Logger:   slog.New(slog.DiscardHandler),
		BgWorker: NewBackgroundWorker(1, nil, nil),
		hooks:    newHooks(),
		config:   &Config{StartupTimeout: 5 * time.Second},
	}
	defer app.BgWorker.Stop()
	app.hooks.OnResourceInit("good", time.Second, func(ctx context.Context) (func(context.Context), error) {
		return nil, nil
	})
	app.hooks.OnResourceInit("bad", time.Second, func(ctx context.Context) (func(context.Context), error) {
		return nil, errors.New("boom")
	})
	app.hooks.OnResourceInit("skipped", time.Second, func(ctx context.Context) (func(context.Context), error) {
		t.Error("init after failure should not run")
		return nil, nil
	})
	defer func() {
		var value = recover()
		if value == nil {
			t.Fatal("expected panic on failed resource init")
		}
	}()
	app.startHooks()
}

func TestCleanupReverseOrder(t *testing.T) {
	var order []string
	var app = &App{
		Logger: slog.New(slog.DiscardHandler),
		hooks:  newHooks(),
	}
	app.hooks.cleanup = []hooksCleanup{
		{Name: "first", Duration: time.Second, Fn: func(ctx context.Context) {
			order = append(order, "first")
		}},
		{Name: "second", Duration: time.Second, Fn: func(ctx context.Context) {
			order = append(order, "second")
		}},
	}
	app.cleanup(context.Background())
	if len(order) != 2 || order[0] != "second" || order[1] != "first" {
		t.Errorf("expected reverse cleanup order, got %v", order)
	}
	if len(app.hooks.cleanup) != 0 {
		t.Errorf("expected cleanup list emptied, got %d", len(app.hooks.cleanup))
	}
}

func TestFullLifecycleOnSignal(t *testing.T) {
	var port = freePort(t)
	var order []string
	var record = func(event string) {
		order = append(order, event)
	}
	var config = &Config{
		Server: &ServerConfig{Port: port},
	}
	var app = New(config)
	defer app.BgWorker.Stop()
	app.hooks.OnResourceInit("resource", time.Second, func(ctx context.Context) (func(context.Context), error) {
		record("init")
		return func(ctx context.Context) { record("clean") }, nil
	})
	app.hooks.OnPreStartup(func(ctx context.Context) error {
		record("pre-startup")
		return nil
	})
	app.hooks.OnPostStartup(func(ctx context.Context) error {
		record("post-startup")
		return nil
	})
	app.hooks.OnPreShutdown(func(ctx context.Context) {
		record("pre-shutdown")
	})
	app.hooks.OnPostShutdown(func(ctx context.Context) {
		record("post-shutdown")
	})
	var done = make(chan struct{})
	go func() {
		app.Start()
		close(done)
	}()
	var address = fmt.Sprintf("http://localhost:%d", port)
	var ready bool
	for range 100 {
		var res, err = http.Get(address)
		if err == nil {
			_ = res.Body.Close()
			ready = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !ready {
		t.Fatal("server did not become ready")
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatalf("send signal: %v", err)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Start did not return after SIGTERM")
	}
	select {
	case <-app.ShutdownSignal().Done():
	default:
		t.Error("expected shutdown signal context canceled")
	}
	var expected = []string{"init", "pre-startup", "post-startup", "pre-shutdown", "clean", "post-shutdown"}
	if len(order) != len(expected) {
		t.Fatalf("expected %v, got %v", expected, order)
	}
	for i := range expected {
		if order[i] != expected[i] {
			t.Fatalf("expected %v, got %v", expected, order)
		}
	}
}

func TestShutdownSignalInitiallyOpen(t *testing.T) {
	var app = newTestApp(t, nil)
	select {
	case <-app.ShutdownSignal().Done():
		t.Error("expected shutdown signal open before Start")
	default:
	}
}

func TestServerServesRequests(t *testing.T) {
	var app = newTestApp(t, nil)
	app.Mux().HandleFunc("/hello", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "world")
	})
	var done = make(chan struct{})
	go func() {
		app.Start()
		close(done)
	}()
	var address = fmt.Sprintf("http://localhost:%d/hello", app.config.Server.Port)
	var body []byte
	for range 100 {
		var res, err = http.Get(address)
		if err == nil {
			body, _ = io.ReadAll(res.Body)
			_ = res.Body.Close()
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if string(body) != "world" {
		t.Fatalf("expected response world, got %q", string(body))
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatalf("send signal: %v", err)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Start did not return after SIGTERM")
	}
}

func TestNewDoesNotMutateConfig(t *testing.T) {
	var config = &Config{
		ServiceName: "my-service",
		Server: &ServerConfig{
			Port: freePort(t),
		},
		BackgroundWorker: &BackgroundWorkerConfig{
			Workers: 2,
		},
		Observability: &ObservabilityConfig{},
	}
	var app = New(config)
	defer app.BgWorker.Stop()
	if config.Server.ReadTimeout != 0 {
		t.Errorf("expected Server config untouched, got read timeout %d", config.Server.ReadTimeout)
	}
}

func newTestApp(t *testing.T, config *Config) *App {
	t.Helper()
	if config == nil {
		config = &Config{}
	}
	if config.Server == nil {
		config.Server = &ServerConfig{}
	}
	if config.Server.Port == 0 {
		config.Server.Port = freePort(t)
	}
	var app = New(config)
	t.Cleanup(app.BgWorker.Stop)
	return app
}

func freePort(t *testing.T) int {
	t.Helper()
	var listener, err = net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("get free port: %v", err)
	}
	var port = listener.Addr().(*net.TCPAddr).Port
	if err = listener.Close(); err != nil {
		t.Fatalf("close probe listener: %v", err)
	}
	return port
}
