package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSendRequestComposition(t *testing.T) {
	var server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.Header.Get("X-Custom") != "value" {
			t.Errorf("expected X-Custom header, got %q", r.Header.Get("X-Custom"))
		}
		if r.Header.Get("Content-Type") != string(ContentTypeJSON) {
			t.Errorf("expected json content type, got %q", r.Header.Get("Content-Type"))
		}
		if r.URL.Query().Get("a") != "1" || r.URL.Query().Get("b") != "2" {
			t.Errorf("unexpected query: %s", r.URL.RawQuery)
		}
		var body, _ = io.ReadAll(r.Body)
		if string(body) != "payload" {
			t.Errorf("unexpected body: %q", string(body))
		}
		if r.ContentLength != 7 {
			t.Errorf("expected ContentLength 7, got %d", r.ContentLength)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("response-body"))
	}))
	defer server.Close()
	var client, err = NewClient(&ClientOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer client.Close()

	var res *Response
	if res, err = client.Send(Request{
		Url:         server.URL + "/path",
		Method:      MethodPost,
		ContentType: ContentTypeJSON,
		Headers:     map[string]string{"X-Custom": "value"},
		Queries:     map[string][]string{"a": {"1"}, "b": {"2"}},
		Body:        strings.NewReader("payload"),
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer res.Close()
	if res.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", res.StatusCode)
	}
	var content []byte
	if content, err = res.Read(0); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(content) != "response-body" {
		t.Errorf("unexpected response body: %q", string(content))
	}
}

func TestSendQueriesAppendToExisting(t *testing.T) {
	var server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("kept") != "1" || r.URL.Query().Get("added") != "2" {
			t.Errorf("unexpected query: %s", r.URL.RawQuery)
		}
	}))
	defer server.Close()
	var client, err = NewClient(&ClientOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer client.Close()
	var res *Response
	if res, err = client.Send(Request{
		Url:     server.URL + "?kept=1",
		Method:  MethodGet,
		Queries: map[string][]string{"added": {"2"}},
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer res.Close()
}

func TestSendBadUrl(t *testing.T) {
	var client, err = NewClient(&ClientOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer client.Close()
	var res *Response
	if res, err = client.Send(Request{Url: "://bad", Method: MethodGet}); err == nil {
		t.Fatal("expected error on bad url")
	} else if res != nil {
		t.Error("expected nil response on error")
	}
	if !strings.Contains(err.Error(), "parse url") {
		t.Errorf("expected parse url error, got %v", err)
	}
}

func TestSendTimeout(t *testing.T) {
	var server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
	}))
	defer server.Close()
	var client, err = NewClient(&ClientOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer client.Close()

	if _, err = client.Send(Request{Url: server.URL, Method: MethodGet, Timeout: 20 * time.Millisecond}); err == nil {
		t.Fatal("expected timeout error")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("expected DeadlineExceeded, got %v", err)
	}
}

func TestSendContextCanceled(t *testing.T) {
	var server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
	}))
	defer server.Close()
	var client, err = NewClient(&ClientOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer client.Close()

	var ctx, cancel = context.WithCancel(context.Background())
	cancel()
	if _, err = client.Send(Request{Url: server.URL, Method: MethodGet, Ctx: ctx}); err == nil {
		t.Fatal("expected canceled context error")
	}
}

func TestReadMaxSize(t *testing.T) {
	var server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("0123456789"))
	}))
	defer server.Close()
	var client, err = NewClient(&ClientOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer client.Close()
	var res *Response
	if res, err = client.Send(Request{Url: server.URL, Method: MethodGet}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer res.Close()
	var content []byte
	if content, err = res.Read(5); err == nil {
		t.Fatal("expected error on exceeding max size")
	}
	if !strings.Contains(err.Error(), "read request") {
		t.Errorf("expected wrapped read error, got %v", err)
	}
	var res2 *Response
	if res2, err = client.Send(Request{Url: server.URL, Method: MethodGet}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer res2.Close()
	if content, err = res2.Read(10); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(content) != 10 {
		t.Errorf("expected 10 bytes, got %d", len(content))
	}
}

func TestSendWithReadSuccess(t *testing.T) {
	var server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("data"))
	}))
	defer server.Close()
	var client, err = NewClient(&ClientOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer client.Close()
	var res *ResponseWithRead
	if res, err = client.SendWithRead(RequestWithRead{Request: Request{Url: server.URL, Method: MethodGet}}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(res.Data) != "data" {
		t.Errorf("unexpected data: %q", string(res.Data))
	}
}

func TestSendWithReadBadStatus(t *testing.T) {
	var server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("denied"))
	}))
	defer server.Close()
	var client, err = NewClient(&ClientOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer client.Close()
	var res *ResponseWithRead
	if res, err = client.SendWithRead(RequestWithRead{Request: Request{Url: server.URL, Method: MethodGet}}); err == nil {
		t.Fatal("expected bad status error")
	}
	if !errors.Is(err, ErrBadStatusCode) {
		t.Errorf("expected ErrBadStatusCode, got %v", err)
	}
	if res == nil || res.StatusCode != http.StatusForbidden {
		t.Fatalf("expected response with 403, got %v", res)
	}
	if string(res.Data) != "denied" {
		t.Errorf("expected body to be read, got %q", string(res.Data))
	}
}

func TestSendWithReadCustomBadStatus(t *testing.T) {
	var server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()
	var client, err = NewClient(&ClientOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer client.Close()
	var res *ResponseWithRead
	if res, err = client.SendWithRead(RequestWithRead{
		Request:     Request{Url: server.URL, Method: MethodGet},
		IsBadStatus: func(status int) bool { return status != 418 },
	}); err == nil {
		t.Fatal("expected bad status error from custom predicate")
	}
	if !errors.Is(err, ErrBadStatusCode) {
		t.Errorf("expected ErrBadStatusCode, got %v", err)
	}
	if res == nil || res.StatusCode != http.StatusOK {
		t.Fatalf("expected response with 200, got %v", res)
	}
}

func TestSendWithReadOversize(t *testing.T) {
	var server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("0123456789"))
	}))
	defer server.Close()
	var client, err = NewClient(&ClientOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer client.Close()
	var res *ResponseWithRead
	if res, err = client.SendWithRead(RequestWithRead{
		Request: Request{Url: server.URL, Method: MethodGet},
		MaxSize: 5,
	}); err == nil {
		t.Fatal("expected read error")
	}
	if errors.Is(err, ErrBadStatusCode) {
		t.Errorf("expected read error, not bad status: %v", err)
	}
	if res == nil || res.StatusCode != http.StatusOK {
		t.Fatalf("expected response with 200, got %v", res)
	}
}

func TestNoRedirect(t *testing.T) {
	var server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/target")
		w.WriteHeader(http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	var client, err = NewClient(&ClientOptions{NoRedirect: true})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer client.Close()
	var res *Response
	if res, err = client.Send(Request{Url: server.URL, Method: MethodGet}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer res.Close()
	if res.StatusCode != http.StatusTemporaryRedirect {
		t.Errorf("expected 307 without following redirect, got %d", res.StatusCode)
	}
}
