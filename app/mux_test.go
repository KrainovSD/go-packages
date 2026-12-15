package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMuxHandleMiddlewareOrder(t *testing.T) {
	var mux = &Mux{
		mux:         http.NewServeMux(),
		middlewares: []MuxMiddleware{},
	}
	mux.PushMiddlewares([]MuxMiddleware{
		newTestMiddleware("first", "A"),
		newTestMiddleware("second", "B"),
	})
	mux.HandleFunc("/path", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("H;"))
	})
	var res = httptest.NewRecorder()
	mux.mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/path", nil))
	if res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", res.Code)
	}
	var expected = "Ain;Bin;H;Bout;Aout;"
	if res.Body.String() != expected {
		t.Errorf("expected %q, got %q", expected, res.Body.String())
	}
}

func TestMuxHandleExclude(t *testing.T) {
	var mux = &Mux{
		mux:         http.NewServeMux(),
		middlewares: []MuxMiddleware{},
	}
	mux.PushMiddlewares([]MuxMiddleware{
		newTestMiddleware("first", "A"),
		newTestMiddleware("second", "B"),
	})
	mux.HandleExclude("/path", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("H;"))
	}), "second")

	var res = httptest.NewRecorder()
	mux.mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/path", nil))
	var expected = "Ain;H;Aout;"
	if res.Body.String() != expected {
		t.Errorf("expected %q, got %q", expected, res.Body.String())
	}
}

func TestMuxHandleFuncExclude(t *testing.T) {
	var mux = &Mux{
		mux:         http.NewServeMux(),
		middlewares: []MuxMiddleware{},
	}
	mux.PushMiddlewares([]MuxMiddleware{newTestMiddleware("first", "A")})
	mux.HandleFuncExclude("/path", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("H"))
	}, "first")

	var res = httptest.NewRecorder()
	mux.mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/path", nil))
	if res.Body.String() != "H" {
		t.Errorf("expected bare handler, got %q", res.Body.String())
	}
}

func TestMuxUnshiftMiddlewares(t *testing.T) {
	var mux = &Mux{
		mux:         http.NewServeMux(),
		middlewares: []MuxMiddleware{},
	}
	mux.PushMiddlewares([]MuxMiddleware{newTestMiddleware("first", "A")})
	mux.UnshiftMiddlewares([]MuxMiddleware{newTestMiddleware("second", "B")})
	mux.HandleFunc("/path", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("H;"))
	})
	var res = httptest.NewRecorder()
	mux.mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/path", nil))
	var expected = "Bin;Ain;H;Aout;Bout;"
	if res.Body.String() != expected {
		t.Errorf("expected %q, got %q", expected, res.Body.String())
	}
}

func newTestMiddleware(id string, marker string) MuxMiddleware {
	return MuxMiddleware{
		ID: id,
		Fn: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(marker + "in;"))
				next.ServeHTTP(w, r)
				_, _ = w.Write([]byte(marker + "out;"))
			})
		},
	}
}
