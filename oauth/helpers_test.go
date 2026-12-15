package oauth

import (
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

func TestGetProto(t *testing.T) {
	t.Run("query wins", func(t *testing.T) {
		var r = httptest.NewRequest(http.MethodGet, "/auth?frontend_protocol=https", nil)
		r.Header.Set("X-Forwarded-Proto", "http")
		if proto := getProto(r, "ftp"); proto != "https" {
			t.Errorf("expected https from query, got %q", proto)
		}
	})
	t.Run("custom beats proxy header", func(t *testing.T) {
		var r = httptest.NewRequest(http.MethodGet, "/auth", nil)
		r.Header.Set("X-Forwarded-Proto", "http")
		if proto := getProto(r, "https"); proto != "https" {
			t.Errorf("expected custom proto, got %q", proto)
		}
	})
	t.Run("proxy header", func(t *testing.T) {
		var r = httptest.NewRequest(http.MethodGet, "/auth", nil)
		r.Header.Set("X-Forwarded-Proto", "https")
		if proto := getProto(r, ""); proto != "https" {
			t.Errorf("expected proxy proto, got %q", proto)
		}
	})
	t.Run("default http", func(t *testing.T) {
		var r = httptest.NewRequest(http.MethodGet, "/auth", nil)
		if proto := getProto(r, ""); proto != "http" {
			t.Errorf("expected http, got %q", proto)
		}
	})
}

func TestGetHost(t *testing.T) {
	t.Run("query wins", func(t *testing.T) {
		var r = httptest.NewRequest(http.MethodGet, "/auth?frontend_host=fe.example.com", nil)
		if host := getHost(r, "custom.example.com"); host != "fe.example.com" {
			t.Errorf("expected host from query, got %q", host)
		}
	})
	t.Run("custom", func(t *testing.T) {
		var r = httptest.NewRequest(http.MethodGet, "/auth", nil)
		if host := getHost(r, "custom.example.com"); host != "custom.example.com" {
			t.Errorf("expected custom host, got %q", host)
		}
	})
	t.Run("request host", func(t *testing.T) {
		var r = httptest.NewRequest(http.MethodGet, "/auth", nil)
		r.Host = "req.example.com"
		if host := getHost(r, ""); host != "req.example.com" {
			t.Errorf("expected request host, got %q", host)
		}
	})
}

func TestSafeCompare(t *testing.T) {
	if !safeCompare("abc", "abc") {
		t.Error("expected equal strings match")
	}
	if safeCompare("abc", "abd") {
		t.Error("expected different strings not match")
	}
	if safeCompare("abc", "abcd") {
		t.Error("expected different lengths not match")
	}
	if !safeCompare("", "") {
		t.Error("expected equal empty strings match")
	}
}

func TestGetUnverifiedIdTokenExpires(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		var raw = buildJwt(t, map[string]any{"exp": time.Now().Add(100 * time.Second).Unix()})
		var expires = getUnverifiedIdTokenExpires(raw)
		if expires < 97 || expires > 100 {
			t.Errorf("expected ~100s, got %d", expires)
		}
	})
	t.Run("expired", func(t *testing.T) {
		var raw = buildJwt(t, map[string]any{"exp": time.Now().Add(-100 * time.Second).Unix()})
		if expires := getUnverifiedIdTokenExpires(raw); expires != 0 {
			t.Errorf("expected 0 for expired token, got %d", expires)
		}
	})
	t.Run("not a jwt", func(t *testing.T) {
		if expires := getUnverifiedIdTokenExpires("not-a-jwt"); expires != 0 {
			t.Errorf("expected 0, got %d", expires)
		}
	})
	t.Run("broken payload", func(t *testing.T) {
		var payload = base64.RawURLEncoding.EncodeToString([]byte("not json"))
		if expires := getUnverifiedIdTokenExpires("h." + payload + ".s"); expires != 0 {
			t.Errorf("expected 0, got %d", expires)
		}
	})
}

func TestGetIdTokenExpires(t *testing.T) {
	if expires := getIdTokenExpires(nil); expires != 0 {
		t.Errorf("expected 0 for nil token, got %d", expires)
	}
	var now = time.Now()
	var token = &oidc.IDToken{
		IssuedAt: now,
		Expiry:   now.Add(time.Hour),
	}
	if expires := getIdTokenExpires(token); expires < 3598 || expires > 3600 {
		t.Errorf("expected ~3600s, got %d", expires)
	}
}

func TestNewSessionToken(t *testing.T) {
	var o = &Oauth{settings: (&OauthSettings{}).newDefault()}
	t.Run("no id token uses access token", func(t *testing.T) {
		var st = o.newSessionToken(TokenInfo{AccessToken: "at", ExpiresIn: 60}, nil)
		if st.Token != "at" || st.Expires != 60 {
			t.Errorf("unexpected session token: %+v", st)
		}
	})
	t.Run("verified id token", func(t *testing.T) {
		var now = time.Now()
		var verified = &oidc.IDToken{IssuedAt: now, Expiry: now.Add(30 * time.Second)}
		var st = o.newSessionToken(TokenInfo{AccessToken: "at", IdToken: "idt", ExpiresIn: 60}, verified)
		if st.Token != "idt" {
			t.Errorf("expected id token, got %q", st.Token)
		}
		if st.Expires < 28 || st.Expires > 30 {
			t.Errorf("expected ~30s, got %d", st.Expires)
		}
	})
	t.Run("unverified id token", func(t *testing.T) {
		var raw = buildJwt(t, map[string]any{"exp": time.Now().Add(45 * time.Second).Unix()})
		var st = o.newSessionToken(TokenInfo{IdToken: raw, ExpiresIn: 60}, nil)
		if st.Token != raw {
			t.Errorf("expected raw id token, got %q", st.Token)
		}
		if st.Expires < 42 || st.Expires > 45 {
			t.Errorf("expected ~45s, got %d", st.Expires)
		}
	})
	t.Run("unparsable falls back to expires in", func(t *testing.T) {
		var st = o.newSessionToken(TokenInfo{IdToken: "garbage", ExpiresIn: 60}, nil)
		if st.Expires != 60 {
			t.Errorf("expected fallback 60, got %d", st.Expires)
		}
	})
}

func TestCreateSessionHelpers(t *testing.T) {
	var tokenInfo = TokenInfo{AccessToken: "at", IdToken: "idt", ExpiresIn: 100}
	var fromId, err = CreateSessionFromIdToken(tokenInfo, User{}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fromId.Token != "idt" {
		t.Errorf("expected id token, got %q", fromId.Token)
	}
	var fromAccess, accessErr = CreateSessionFromAccessToken(tokenInfo, User{})
	if accessErr != nil {
		t.Fatalf("unexpected error: %v", accessErr)
	}
	if fromAccess.Token != "at" || fromAccess.Expires != 100 {
		t.Errorf("unexpected session token: %+v", fromAccess)
	}
}

func TestNewOauthState(t *testing.T) {
	var state, timeKey, err = newOauthState(oauthStateOptions{
		CallbackUrl:         "http://app.local/callback",
		ComebackUrl:         "http://app.local/dash",
		ClientCodeChallenge: "challenge",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(state.State) != 32 {
		t.Errorf("expected 32 hex chars state, got %d", len(state.State))
	}
	if len(timeKey) != 32 {
		t.Errorf("expected 32 hex chars timeKey, got %d", len(timeKey))
	}
	if state.Nonce == "" {
		t.Error("expected nonce generated")
	}
	if state.CodeVerifier == "" {
		t.Error("expected code verifier generated")
	}
	if state.CallbackUrl != "http://app.local/callback" || state.ComebackUrl != "http://app.local/dash" {
		t.Errorf("unexpected state: %+v", state)
	}
	if state.ClientCodeChallenge != "challenge" {
		t.Errorf("unexpected client code challenge: %q", state.ClientCodeChallenge)
	}
	var state2, _, _ = newOauthState(oauthStateOptions{})
	if state.State == state2.State {
		t.Error("expected unique states")
	}
}

func TestGenerateLogoutUrl(t *testing.T) {
	var logoutUrl, err = generateLogoutUrl("http://idp.local/end-session", "http://app.local/clear", "token-123", "client-id")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var parsed, parseErr = url.Parse(logoutUrl)
	if parseErr != nil {
		t.Fatalf("parse result: %v", parseErr)
	}
	var query = parsed.Query()
	if query.Get("id_token_hint") != "token-123" {
		t.Errorf("expected id_token_hint, got %q", query.Get("id_token_hint"))
	}
	if query.Get("client_id") != "client-id" {
		t.Errorf("expected client_id, got %q", query.Get("client_id"))
	}
	if query.Get("post_logout_redirect_uri") != "http://app.local/clear" {
		t.Errorf("expected post_logout_redirect_uri, got %q", query.Get("post_logout_redirect_uri"))
	}
	if parsed.Host != "idp.local" {
		t.Errorf("unexpected host: %q", parsed.Host)
	}
}

func TestGenerateFallbackLogoutUrl(t *testing.T) {
	var fallback, err = generateFallbackLogoutUrl("https", "fe.local", "/auth", "/logout")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var parsed, parseErr = url.Parse(fallback)
	if parseErr != nil {
		t.Fatalf("parse result: %v", parseErr)
	}
	if parsed.Scheme != "https" || parsed.Host != "fe.local" || parsed.Path != "/auth" {
		t.Errorf("unexpected base: %s", fallback)
	}
	var query = parsed.Query()
	if query.Get("frontend_protocol") != "https" || query.Get("frontend_host") != "fe.local" || query.Get("comeback_path") != "/logout" {
		t.Errorf("unexpected query: %v", query)
	}
}

func TestGenerateClearUrl(t *testing.T) {
	var clearUrl, err = generateClearUrl("https", "fe.local", "/clear")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if clearUrl != "https://fe.local/clear" {
		t.Errorf("unexpected clear url: %q", clearUrl)
	}
}

func TestOauthRoutingValidate(t *testing.T) {
	if err := (*OauthRouting)(nil).validate(); err == nil {
		t.Error("expected error on nil routing")
	}
	if err := (&OauthRouting{}).validate(); err == nil || err.Error() != "auth path is empty" {
		t.Errorf("expected empty auth path error, got %v", err)
	}
	if err := (&OauthRouting{AuthPath: "/auth"}).validate(); err == nil || err.Error() != "callback path is empty" {
		t.Errorf("expected empty callback path error, got %v", err)
	}
	if err := (&OauthRouting{AuthPath: "/auth", CallbackPath: "/callback"}).validate(); err == nil || err.Error() != "clear path is empty" {
		t.Errorf("expected empty clear path error, got %v", err)
	}
	if err := (&OauthRouting{AuthPath: "/auth", CallbackPath: "/callback", ClearPath: "/clear"}).validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestOauthProviderValidate(t *testing.T) {
	if err := (*OauthProvider)(nil).validate(); err == nil {
		t.Error("expected error on nil provider")
	}
	if err := (&OauthProvider{}).validate(); err == nil || err.Error() != "client id is empty" {
		t.Errorf("expected empty client id error, got %v", err)
	}
	if err := (&OauthProvider{ClientID: "id"}).validate(); err == nil || err.Error() != "client secret is empty" {
		t.Errorf("expected empty client secret error, got %v", err)
	}
	if err := (&OauthProvider{ClientID: "id", ClientSecret: "secret"}).validate(); err == nil {
		t.Error("expected error without issuer and urls")
	}
	if err := (&OauthProvider{ClientID: "id", ClientSecret: "secret", Issuer: "http://idp.local"}).validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if err := (&OauthProvider{ClientID: "id", ClientSecret: "secret", AuthURL: "http://idp.local/auth"}).validate(); err == nil {
		t.Error("expected error with only auth url")
	}
	if err := (&OauthProvider{ClientID: "id", ClientSecret: "secret", AuthURL: "http://idp.local/auth", TokenURL: "http://idp.local/token"}).validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestOauthOptionsValidate(t *testing.T) {
	var base = OauthOptions{
		Routing: &OauthRouting{AuthPath: "/auth", CallbackPath: "/callback", ClearPath: "/clear"},
		Provider: &OauthProvider{
			ClientID:     "id",
			ClientSecret: "secret",
			AuthURL:      "http://idp.local/auth",
			TokenURL:     "http://idp.local/token",
		},
	}
	var err = base.validate()
	if err == nil || err.Error() != "http client is nil" {
		t.Errorf("expected http client error, got %v", err)
	}
	var withHttp = base
	withHttp.Http = http.DefaultClient
	err = withHttp.validate()
	if err == nil || err.Error() != "logger is nil" {
		t.Errorf("expected logger error, got %v", err)
	}
	var withLog = withHttp
	withLog.Log = slog.New(slog.DiscardHandler)
	err = withLog.validate()
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func buildJwt(t *testing.T, payload any) string {
	t.Helper()
	var header = base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	var payloadBytes, err = json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return header + "." + base64.RawURLEncoding.EncodeToString(payloadBytes) + ".signature"
}
