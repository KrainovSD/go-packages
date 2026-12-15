package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

var errTest = errors.New("test error")

var defaultTokenResponse = map[string]any{
	"access_token":       "access-token",
	"refresh_token":      "refresh-token",
	"expires_in":         3600,
	"refresh_expires_in": 7200,
	"token_type":         "Bearer",
}

func TestAuthHandle(t *testing.T) {
	var o = newTestOauth(t, "http://idp.invalid", nil)
	var handler = o.AuthHandle()
	var r = httptest.NewRequest(http.MethodGet, "/auth?frontend_protocol=http&frontend_host=fe.local&comeback_path=/dash", nil)
	var w = httptest.NewRecorder()
	handler(w, r)
	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307, got %d", w.Code)
	}
	var location, err = url.Parse(w.Header().Get("Location"))
	if err != nil {
		t.Fatalf("parse location: %v", err)
	}
	if location.Host != "idp.invalid" || location.Path != "/auth" {
		t.Errorf("unexpected redirect target: %s", location.String())
	}
	var query = location.Query()
	if query.Get("response_type") != "code" {
		t.Errorf("expected response_type=code, got %q", query.Get("response_type"))
	}
	if query.Get("client_id") != "client-id" {
		t.Errorf("expected client_id, got %q", query.Get("client_id"))
	}
	if query.Get("redirect_uri") != "http://fe.local/callback" {
		t.Errorf("expected redirect_uri, got %q", query.Get("redirect_uri"))
	}
	if query.Get("code_challenge_method") != "S256" {
		t.Errorf("expected S256 challenge, got %q", query.Get("code_challenge_method"))
	}
	if query.Get("state") == "" || query.Get("nonce") == "" {
		t.Error("expected state and nonce in query")
	}

	var cookies = w.Result().Cookies()
	var timeKeyCookie *http.Cookie
	for _, cookie := range cookies {
		if cookie.Name == "session_time_key" {
			timeKeyCookie = cookie
			if cookie.Value == "" {
				t.Error("expected non-empty time key")
			}
			if cookie.MaxAge != 300 {
				t.Errorf("expected MaxAge 300, got %d", cookie.MaxAge)
			}
			if !cookie.HttpOnly {
				t.Error("expected HttpOnly cookie")
			}
		}
	}
	if timeKeyCookie == nil {
		t.Error("expected session_time_key cookie set")
	}
	var stored = stateStore.Get(timeKeyCookie.Value)
	if stored == "" {
		t.Fatal("expected flow state stored under time key")
	}
	var storedState oauthState
	if err = json.Unmarshal([]byte(stored), &storedState); err != nil {
		t.Fatalf("parse stored state: %v", err)
	}
	if storedState.State != query.Get("state") {
		t.Errorf("expected stored state %q, got %q", query.Get("state"), storedState.State)
	}
	if storedState.ComebackUrl != "http://fe.local/dash" {
		t.Errorf("unexpected comeback url: %q", storedState.ComebackUrl)
	}
}

func TestAuthHandleFrontendDefaults(t *testing.T) {
	var o = newTestOauth(t, "http://idp.invalid", nil)
	var handler = o.AuthHandle()
	var w = httptest.NewRecorder()
	handler(w, httptest.NewRequest(http.MethodGet, "/auth", nil))
	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307, got %d", w.Code)
	}
	var location, err = url.Parse(w.Header().Get("Location"))
	if err != nil {
		t.Fatalf("parse location: %v", err)
	}
	if location.Query().Get("redirect_uri") != "https://fe.local/callback" {
		t.Errorf("expected frontend defaults in redirect_uri, got %q", location.Query().Get("redirect_uri"))
	}
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == "session_time_key" && !cookie.Secure {
			t.Errorf("expected Secure cookie for https proto, got %+v", cookie)
		}
	}
}

func TestCallbackHandleFullFlow(t *testing.T) {
	var tokenServer = newTestTokenServer(t, defaultTokenResponse)
	var o = newTestOauth(t, tokenServer.URL, nil)
	var stored = seedCallbackState(t, o, "cb-full", tokenServer.URL+"/callback")
	var w = httptest.NewRecorder()
	o.CallbackHandle()(w, newCallbackRequest("cb-full", stored.State))
	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307, got %d", w.Code)
	}
	var location, err = url.Parse(w.Header().Get("Location"))
	if err != nil {
		t.Fatalf("parse location: %v", err)
	}
	if location.String() != "http://fe.local/dash?session_expires=3600" {
		t.Errorf("unexpected comeback redirect: %q", location.String())
	}
	var responseCookies = w.Result().Cookies()
	var sessionSet, refreshSet, timeKeyCleared bool
	for _, cookie := range responseCookies {
		switch cookie.Name {
		case "session_token":
			sessionSet = true
			if cookie.Value != "access-token" || cookie.MaxAge != 3600 {
				t.Errorf("unexpected session cookie: %+v", cookie)
			}
		case "session_refresh_token":
			refreshSet = true
			if cookie.Value != "refresh-token" || cookie.MaxAge != 7200 {
				t.Errorf("unexpected refresh cookie: %+v", cookie)
			}
		case "session_time_key":
			timeKeyCleared = cookie.MaxAge == -1 && cookie.Value == ""
		}
	}
	if !sessionSet || !refreshSet || !timeKeyCleared {
		t.Errorf("expected all cookies managed, got session=%v refresh=%v cleared=%v", sessionSet, refreshSet, timeKeyCleared)
	}
}

func seedCallbackState(t *testing.T, o *Oauth, timeKey string, callbackUrl string) oauthState {
	t.Helper()
	var state = oauthState{
		State:        "test-state-" + timeKey,
		Nonce:        "test-nonce-" + timeKey,
		CodeVerifier: "test-code-verifier-" + timeKey,
		CallbackUrl:  callbackUrl,
		ComebackUrl:  "http://fe.local/dash",
	}
	if err := o.setOauthState(t.Context(), state, timeKey); err != nil {
		t.Fatalf("set oauth state: %v", err)
	}
	return state
}

func newCallbackRequest(timeKey string, state string) *http.Request {
	var r = httptest.NewRequest(http.MethodGet, "/callback?code=auth-code&state="+state, nil)
	r.AddCookie(&http.Cookie{Name: "session_time_key", Value: timeKey})
	return r
}

func TestCallbackHandleWithCustomHandlers(t *testing.T) {
	var tokenServer = newTestTokenServer(t, defaultTokenResponse)
	var userServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer access-token" {
			t.Errorf("unexpected authorization header: %q", r.Header.Get("Authorization"))
		}
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		_, _ = w.Write([]byte(`{"id":"u1","username":"john","name":"John","email":"j@x.io"}`))
	}))
	defer userServer.Close()
	var createSessionCalled = false
	var o = newTestOauth(t, tokenServer.URL, func(opts *OauthOptions) {
		opts.Provider.UserInfoURL = userServer.URL
		opts.Handlers.ParseUser = func(ctx context.Context, response []byte) (User, error) {
			var user User
			if err := json.Unmarshal(response, &user); err != nil {
				return User{}, err
			}
			return user, nil
		}
		opts.Handlers.CreateSession = func(ctx context.Context, token *TokenInfo, user *User, idToken *oidc.IDToken) (SessionToken, error) {
			createSessionCalled = true
			if token.AccessToken != "access-token" {
				t.Errorf("unexpected token: %q", token.AccessToken)
			}
			if user.ID != "u1" {
				t.Errorf("unexpected user: %+v", user)
			}
			return SessionToken{Token: "custom-session", Expires: 111}, nil
		}
	})
	var stored = seedCallbackState(t, o, "cb-custom", tokenServer.URL+"/callback")
	var w = httptest.NewRecorder()
	o.CallbackHandle()(w, newCallbackRequest("cb-custom", stored.State))
	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307, got %d", w.Code)
	}
	if !createSessionCalled {
		t.Error("expected CreateSession handler called")
	}
	var location = w.Header().Get("Location")
	if !strings.HasPrefix(location, "http://fe.local/dash?") {
		t.Errorf("unexpected redirect: %q", location)
	}
	if !strings.Contains(location, "session_expires=111") {
		t.Errorf("expected custom expires in query, got %q", location)
	}
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == "session_token" && cookie.Value != "custom-session" {
			t.Errorf("unexpected session cookie value: %q", cookie.Value)
		}
	}
}

func TestCallbackHandleWrongState(t *testing.T) {
	var tokenServer = newTestTokenServer(t, defaultTokenResponse)
	var o = newTestOauth(t, tokenServer.URL, nil)
	seedCallbackState(t, o, "cb-wrong", tokenServer.URL+"/callback")
	var w = httptest.NewRecorder()
	o.CallbackHandle()(w, newCallbackRequest("cb-wrong", "wrong-state"))
	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307, got %d", w.Code)
	}
	if w.Header().Get("Location") != "http://fe.local/error" {
		t.Errorf("expected error redirect, got %q", w.Header().Get("Location"))
	}
}

func TestCallbackHandleNoCookie(t *testing.T) {
	var tokenServer = newTestTokenServer(t, defaultTokenResponse)
	var o = newTestOauth(t, tokenServer.URL, nil)
	var w = httptest.NewRecorder()
	o.CallbackHandle()(w, httptest.NewRequest(http.MethodGet, "/callback?code=x&state=y", nil))
	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307, got %d", w.Code)
	}
	if w.Header().Get("Location") != "https://fe.local/error" {
		t.Errorf("expected error redirect, got %q", w.Header().Get("Location"))
	}
}

func TestCallbackHandleStateReuseRejected(t *testing.T) {
	var tokenServer = newTestTokenServer(t, defaultTokenResponse)
	var o = newTestOauth(t, tokenServer.URL, nil)
	var stored = seedCallbackState(t, o, "cb-replay", tokenServer.URL+"/callback")
	var makeRequest = func() *httptest.ResponseRecorder {
		var w = httptest.NewRecorder()
		o.CallbackHandle()(w, newCallbackRequest("cb-replay", stored.State))
		return w
	}
	var first = makeRequest()
	if first.Code != http.StatusTemporaryRedirect || first.Header().Get("Location") != "http://fe.local/dash?session_expires=3600" {
		t.Fatalf("expected first callback to succeed, got %d %q", first.Code, first.Header().Get("Location"))
	}
	var second = makeRequest()
	if second.Header().Get("Location") != "https://fe.local/error" {
		t.Errorf("expected replay rejected with error redirect, got %q", second.Header().Get("Location"))
	}
}

func TestTokenHandleWithUpdateToken(t *testing.T) {
	var o = newTestOauth(t, "http://idp.invalid", func(opts *OauthOptions) {
		opts.Handlers.UpdateToken = func(ctx context.Context, token string) (SessionToken, error) {
			if token != "old-refresh" {
				t.Errorf("unexpected token: %q", token)
			}
			return SessionToken{Token: "new-session", Expires: 500}, nil
		}
	})
	var r = httptest.NewRequest(http.MethodGet, "/token", nil)
	r.AddCookie(&http.Cookie{Name: "session_refresh_token", Value: "old-refresh"})
	var w = httptest.NewRecorder()
	o.TokenHandle()(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if w.Header().Get("Content-Type") != "application/json" {
		t.Errorf("unexpected content type: %q", w.Header().Get("Content-Type"))
	}
	var session SessionToken
	if err := json.Unmarshal(w.Body.Bytes(), &session); err != nil {
		t.Fatalf("parse body: %v", err)
	}
	if session.Token != "new-session" || session.Expires != 500 {
		t.Errorf("unexpected session: %+v", session)
	}
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == "session_token" && (cookie.Value != "new-session" || cookie.MaxAge != 500) {
			t.Errorf("unexpected session cookie: %+v", cookie)
		}
	}
}

func TestTokenHandleRefreshExchange(t *testing.T) {
	var grantType = ""
	var tokenServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		grantType = r.Form.Get("grant_type")
		if r.Form.Get("refresh_token") != "old-refresh" {
			t.Errorf("expected refresh token, got %q", r.Form.Get("refresh_token"))
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(defaultTokenResponse); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	defer tokenServer.Close()
	var o = newTestOauth(t, tokenServer.URL, nil)
	var r = httptest.NewRequest(http.MethodGet, "/token", nil)
	r.Header.Set("Authorization", "Bearer old-refresh")
	var w = httptest.NewRecorder()
	o.TokenHandle()(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if grantType != "refresh_token" {
		t.Errorf("expected refresh_token grant, got %q", grantType)
	}
	var session SessionToken
	if err := json.Unmarshal(w.Body.Bytes(), &session); err != nil {
		t.Fatalf("parse body: %v", err)
	}
	if session.Token != "access-token" || session.Expires != 3600 {
		t.Errorf("unexpected session: %+v", session)
	}
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == "session_refresh_token" && (cookie.Value != "refresh-token" || cookie.MaxAge != 7200) {
			t.Errorf("unexpected refresh cookie: %+v", cookie)
		}
	}
}

func TestTokenHandleNoToken(t *testing.T) {
	var o = newTestOauth(t, "http://idp.invalid", nil)
	var w = httptest.NewRecorder()
	o.TokenHandle()(w, httptest.NewRequest(http.MethodGet, "/token", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestTokenHandleUpdateTokenError(t *testing.T) {
	var o = newTestOauth(t, "http://idp.invalid", func(opts *OauthOptions) {
		opts.Handlers.UpdateToken = func(ctx context.Context, token string) (SessionToken, error) {
			return SessionToken{}, errTest
		}
	})
	var r = httptest.NewRequest(http.MethodGet, "/token", nil)
	r.AddCookie(&http.Cookie{Name: "session_refresh_token", Value: "old-refresh"})
	var w = httptest.NewRecorder()
	o.TokenHandle()(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestTokenHandleWithoutRefreshCookieConfig(t *testing.T) {
	var o = newTestOauth(t, "http://idp.invalid", func(opts *OauthOptions) {
		opts.CookieRefreshToken = nil
	})
	var r = httptest.NewRequest(http.MethodGet, "/token", nil)
	r.AddCookie(&http.Cookie{Name: "session_token", Value: "session-value"})
	var w = httptest.NewRecorder()
	o.TokenHandle()(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var session SessionToken
	if err := json.Unmarshal(w.Body.Bytes(), &session); err != nil {
		t.Fatalf("parse body: %v", err)
	}
	if session.Token != "session-value" {
		t.Errorf("unexpected session token: %q", session.Token)
	}
}

func TestClearHandle(t *testing.T) {
	var o = newTestOauth(t, "http://idp.invalid", nil)
	var w = httptest.NewRecorder()
	o.ClearHandle()(w, httptest.NewRequest(http.MethodGet, "/clear?frontend_protocol=https&frontend_host=fe.local", nil))
	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307, got %d", w.Code)
	}
	if w.Header().Get("Location") != "https://fe.local/clear" {
		t.Errorf("unexpected redirect: %q", w.Header().Get("Location"))
	}
	var names = map[string]bool{}
	for _, cookie := range w.Result().Cookies() {
		names[cookie.Name] = true
		if cookie.MaxAge != -1 || cookie.Value != "" {
			t.Errorf("expected cleared cookie %s, got %+v", cookie.Name, cookie)
		}
		if !cookie.Secure {
			t.Errorf("expected Secure cleared cookie %s for https proto", cookie.Name)
		}
	}
	if !names["session_time_key"] || !names["session_token"] || !names["session_refresh_token"] {
		t.Errorf("expected all cookies cleared, got %v", names)
	}
}

func TestClearHandleWithLogoutState(t *testing.T) {
	var o = newTestOauth(t, "http://idp.invalid", nil)
	if err := o.setLogoutState(t.Context(), logoutState{Host: "stored.local", Proto: "https"}, "logout-key"); err != nil {
		t.Fatalf("set logout state: %v", err)
	}
	var r = httptest.NewRequest(http.MethodGet, "/clear", nil)
	r.AddCookie(&http.Cookie{Name: "session_time_key", Value: "logout-key"})
	var w = httptest.NewRecorder()
	o.ClearHandle()(w, r)
	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307, got %d", w.Code)
	}
	if w.Header().Get("Location") != "https://stored.local/clear" {
		t.Errorf("expected stored host/proto in redirect, got %q", w.Header().Get("Location"))
	}
}

func TestEndSessionHandleNoEndSessionUrl(t *testing.T) {
	var o = newTestOauth(t, "http://idp.invalid", nil)
	var r = httptest.NewRequest(http.MethodGet, "/logout?frontend_protocol=https&frontend_host=fe.local", nil)
	var w = httptest.NewRecorder()
	o.EndSessionHandle()(w, r)
	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307, got %d", w.Code)
	}
	if w.Header().Get("Location") != "https://fe.local/clear" {
		t.Errorf("expected frontend clear redirect, got %q", w.Header().Get("Location"))
	}
	if len(w.Result().Cookies()) == 0 {
		t.Error("expected cookies cleared")
	}
}

func TestEndSessionHandleFallbackWithoutToken(t *testing.T) {
	var o = newTestOauth(t, "http://idp.invalid", func(opts *OauthOptions) {
		opts.Provider.EndSessionURL = "http://idp.invalid/end-session"
	})
	var r = httptest.NewRequest(http.MethodGet, "/logout?frontend_protocol=https&frontend_host=fe.local", nil)
	var w = httptest.NewRecorder()
	o.EndSessionHandle()(w, r)
	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307, got %d", w.Code)
	}
	var location, err = url.Parse(w.Header().Get("Location"))
	if err != nil {
		t.Fatalf("parse location: %v", err)
	}
	if location.Path != "/auth" {
		t.Errorf("expected fallback to auth path, got %q", location.Path)
	}
	var query = location.Query()
	if query.Get("frontend_protocol") != "https" || query.Get("frontend_host") != "fe.local" || query.Get("comeback_path") != "/logout" {
		t.Errorf("unexpected fallback query: %v", query)
	}
	var timeKeySet bool
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == "session_time_key" && cookie.Value != "" && cookie.MaxAge == 300 {
			timeKeySet = true
		}
	}
	if !timeKeySet {
		t.Error("expected time key cookie set for logout flow")
	}
}

func TestEndSessionHandleLogoutUrlWithToken(t *testing.T) {
	var o = newTestOauth(t, "http://idp.invalid", func(opts *OauthOptions) {
		opts.Provider.EndSessionURL = "http://idp.invalid/end-session"
	})
	var r = httptest.NewRequest(http.MethodGet, "/logout?frontend_protocol=https&frontend_host=fe.local", nil)
	r.AddCookie(&http.Cookie{Name: "session_token", Value: "session-value"})
	var w = httptest.NewRecorder()
	o.EndSessionHandle()(w, r)
	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307, got %d", w.Code)
	}
	var location, err = url.Parse(w.Header().Get("Location"))
	if err != nil {
		t.Fatalf("parse location: %v", err)
	}
	if location.Scheme != "http" || location.Host != "idp.invalid" || location.Path != "/end-session" {
		t.Errorf("unexpected logout url: %q", location.String())
	}
	var query = location.Query()
	if query.Get("id_token_hint") != "session-value" {
		t.Errorf("expected id_token_hint, got %q", query.Get("id_token_hint"))
	}
	if query.Get("client_id") != "client-id" {
		t.Errorf("expected client_id, got %q", query.Get("client_id"))
	}
	if query.Get("post_logout_redirect_uri") != "https://fe.local/routing-clear" {
		t.Errorf("expected routing clear path, got %q", query.Get("post_logout_redirect_uri"))
	}
}

func TestEndSessionHandleWithCustomHandler(t *testing.T) {
	var called = false
	var o = newTestOauth(t, "http://idp.invalid", func(opts *OauthOptions) {
		opts.Provider.EndSessionURL = "http://idp.invalid/end-session"
		opts.Handlers.EndSession = func(ctx context.Context, token string, endSessionURL string) error {
			called = true
			if endSessionURL != "http://idp.invalid/end-session" {
				t.Errorf("unexpected end session url: %q", endSessionURL)
			}
			return nil
		}
	})
	var r = httptest.NewRequest(http.MethodGet, "/logout?frontend_protocol=https&frontend_host=fe.local", nil)
	var w = httptest.NewRecorder()
	o.EndSessionHandle()(w, r)
	if !called {
		t.Error("expected EndSession handler called")
	}
	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307, got %d", w.Code)
	}
	if w.Header().Get("Location") != "https://fe.local/clear" {
		t.Errorf("expected frontend clear redirect, got %q", w.Header().Get("Location"))
	}
}

func TestEndSessionHandleCustomHandlerError(t *testing.T) {
	var o = newTestOauth(t, "http://idp.invalid", func(opts *OauthOptions) {
		opts.Provider.EndSessionURL = "http://idp.invalid/end-session"
		opts.Handlers.EndSession = func(ctx context.Context, token string, endSessionURL string) error {
			return errTest
		}
	})
	var r = httptest.NewRequest(http.MethodGet, "/logout?frontend_protocol=https&frontend_host=fe.local", nil)
	var w = httptest.NewRecorder()
	o.EndSessionHandle()(w, r)

	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307, got %d", w.Code)
	}
	if w.Header().Get("Location") != "https://fe.local/error" {
		t.Errorf("expected error redirect on EndSession failure, got %q", w.Header().Get("Location"))
	}
	if len(w.Result().Cookies()) != 0 {
		t.Errorf("expected no cookies cleared after EndSession failure, got %v", w.Result().Cookies())
	}
}

func TestAuthProxyHandleValidation(t *testing.T) {
	var o = newTestOauth(t, "http://idp.invalid", nil)
	var handler = o.AuthProxyHandle()
	t.Run("no flow id", func(t *testing.T) {
		var w = httptest.NewRecorder()
		handler(w, httptest.NewRequest(http.MethodGet, "/auth-proxy?code_challenge=c&redirect_uri=http://app.local/cb", nil))
		if w.Code != http.StatusConflict {
			t.Errorf("expected 409, got %d", w.Code)
		}
	})
	t.Run("no code challenge", func(t *testing.T) {
		var w = httptest.NewRecorder()
		var r = httptest.NewRequest(http.MethodGet, "/auth-proxy?redirect_uri=http://app.local/cb", nil)
		r.Header.Set("x-flow-id", "flow-1")
		handler(w, r)
		if w.Code != http.StatusConflict {
			t.Errorf("expected 409, got %d", w.Code)
		}
	})
	t.Run("no redirect uri", func(t *testing.T) {
		var w = httptest.NewRecorder()
		var r = httptest.NewRequest(http.MethodGet, "/auth-proxy?code_challenge=c", nil)
		r.Header.Set("x-flow-id", "flow-1")
		handler(w, r)
		if w.Code != http.StatusConflict {
			t.Errorf("expected 409, got %d", w.Code)
		}
	})
}

func TestAuthProxyCallbackProxyFullFlow(t *testing.T) {
	var tokenServer = newTestTokenServer(t, defaultTokenResponse)
	var o = newTestOauth(t, tokenServer.URL, nil)
	var verifier = oauth2.GenerateVerifier()
	var challenge = oauth2.S256ChallengeFromVerifier(verifier)
	var seedFlow = func(flowId string) string {
		var authW = httptest.NewRecorder()
		var authR = httptest.NewRequest(http.MethodGet, "/auth-proxy?code_challenge="+challenge+"&redirect_uri=http%3A%2F%2Fapp.local%2Fcb", nil)
		authR.Header.Set("x-flow-id", flowId)
		o.AuthProxyHandle()(authW, authR)
		if authW.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", authW.Code)
		}
		var authUrl, err = url.Parse(strings.TrimSpace(authW.Body.String()))
		if err != nil {
			t.Fatalf("parse auth url: %v", err)
		}
		var state = authUrl.Query().Get("state")
		if state == "" {
			t.Fatal("expected state in auth url")
		}
		if authUrl.Query().Get("code_challenge") == challenge {
			t.Error("expected server-generated challenge distinct from client challenge")
		}
		return state
	}
	var makeCallback = func(body RefreshTokenBody, flowId string) *httptest.ResponseRecorder {
		var payload, _ = json.Marshal(body)
		var r = httptest.NewRequest(http.MethodPost, "/callback-proxy", strings.NewReader(string(payload)))
		r.Header.Set("x-flow-id", flowId)
		r.Header.Set("Content-Type", "application/json")
		var w = httptest.NewRecorder()
		o.CallbackProxyHandle()(w, r)
		return w
	}
	t.Run("wrong verifier", func(t *testing.T) {
		var state = seedFlow("proxy-flow-wrong-verifier")
		var w = makeCallback(RefreshTokenBody{Code: "c", CodeVerifier: oauth2.GenerateVerifier(), State: state}, "proxy-flow-wrong-verifier")
		if w.Code != http.StatusConflict {
			t.Errorf("expected 409, got %d", w.Code)
		}
	})
	t.Run("wrong state", func(t *testing.T) {
		seedFlow("proxy-flow-wrong-state")
		var w = makeCallback(RefreshTokenBody{Code: "c", CodeVerifier: verifier, State: "other"}, "proxy-flow-wrong-state")
		if w.Code != http.StatusConflict {
			t.Errorf("expected 409, got %d", w.Code)
		}
	})
	t.Run("success", func(t *testing.T) {
		var state = seedFlow("proxy-flow-success")
		var w = makeCallback(RefreshTokenBody{Code: "auth-code", CodeVerifier: verifier, State: state}, "proxy-flow-success")
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}
		var session SessionToken
		if err := json.Unmarshal(w.Body.Bytes(), &session); err != nil {
			t.Fatalf("parse body: %v", err)
		}
		if session.Token != "access-token" || session.Expires != 3600 {
			t.Errorf("unexpected session: %+v", session)
		}
	})
	t.Run("state consumed", func(t *testing.T) {
		var state = seedFlow("proxy-flow-replay")
		var w = makeCallback(RefreshTokenBody{Code: "auth-code", CodeVerifier: verifier, State: state}, "proxy-flow-replay")
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 on first callback, got %d", w.Code)
		}
		var replay = makeCallback(RefreshTokenBody{Code: "auth-code", CodeVerifier: verifier, State: state}, "proxy-flow-replay")
		if replay.Code != http.StatusConflict {
			t.Errorf("expected 409 on replay, got %d", replay.Code)
		}
	})
}

func TestCallbackProxyHandleNoFlowId(t *testing.T) {
	var o = newTestOauth(t, "http://idp.invalid", nil)
	var w = httptest.NewRecorder()
	var r = httptest.NewRequest(http.MethodPost, "/callback-proxy", strings.NewReader("{}"))
	o.CallbackProxyHandle()(w, r)
	if w.Code != http.StatusConflict {
		t.Errorf("expected 409, got %d", w.Code)
	}
}

func TestCallbackProxyHandleBadBody(t *testing.T) {
	var o = newTestOauth(t, "http://idp.invalid", nil)
	var w = httptest.NewRecorder()
	var r = httptest.NewRequest(http.MethodPost, "/callback-proxy", strings.NewReader("not-json"))
	r.Header.Set("x-flow-id", "proxy-flow-2")
	o.CallbackProxyHandle()(w, r)
	if w.Code != http.StatusConflict {
		t.Errorf("expected 409, got %d", w.Code)
	}
}

func TestNewWithoutIssuerWarns(t *testing.T) {
	var o = newTestOauth(t, "http://idp.invalid", nil)
	if o.oidcIdTokenVerifier != nil {
		t.Error("expected nil id token verifier without issuer")
	}
	if o.provider.Endpoint.AuthURL != "http://idp.invalid/auth" || o.provider.Endpoint.TokenURL != "http://idp.invalid/token" {
		t.Errorf("unexpected provider endpoint: %+v", o.provider.Endpoint)
	}
	if o.endSessionURL != "" {
		t.Errorf("expected empty end session url, got %q", o.endSessionURL)
	}
}

func TestExtractToken(t *testing.T) {
	var cookieInfo = &OauthCookie{Name: "token-cookie"}
	t.Run("authorization header", func(t *testing.T) {
		var r = httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Authorization", "Bearer abc")
		var token, err = (&Oauth{}).extractToken(r, cookieInfo)
		if err != nil || token != "abc" {
			t.Errorf("unexpected token %q err %v", token, err)
		}
	})
	t.Run("cookie fallback", func(t *testing.T) {
		var r = httptest.NewRequest(http.MethodGet, "/", nil)
		r.AddCookie(&http.Cookie{Name: "token-cookie", Value: "cookie-token"})
		var token, err = (&Oauth{}).extractToken(r, cookieInfo)
		if err != nil || token != "cookie-token" {
			t.Errorf("unexpected token %q err %v", token, err)
		}
	})
	t.Run("cookie missing", func(t *testing.T) {
		var r = httptest.NewRequest(http.MethodGet, "/", nil)
		var _, err = (&Oauth{}).extractToken(r, cookieInfo)
		if err == nil {
			t.Error("expected error on missing cookie")
		}
	})
	t.Run("empty token", func(t *testing.T) {
		var r = httptest.NewRequest(http.MethodGet, "/", nil)
		var _, err = (&Oauth{}).extractToken(r, nil)
		if err == nil || err.Error() != "empty token" {
			t.Errorf("expected empty token error, got %v", err)
		}
	})
	t.Run("lowercase bearer prefix", func(t *testing.T) {
		var r = httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Authorization", "bearer abc")
		var token, err = (&Oauth{}).extractToken(r, cookieInfo)
		if err != nil || token != "abc" {
			t.Errorf("unexpected token %q err %v", token, err)
		}
	})
	t.Run("mixed case bearer prefix", func(t *testing.T) {
		var r = httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Authorization", "BEARER abc")
		var token, err = (&Oauth{}).extractToken(r, cookieInfo)
		if err != nil || token != "abc" {
			t.Errorf("unexpected token %q err %v", token, err)
		}
	})
	t.Run("bare token kept as is", func(t *testing.T) {
		var r = httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Authorization", "raw-token")
		var token, err = (&Oauth{}).extractToken(r, cookieInfo)
		if err != nil || token != "raw-token" {
			t.Errorf("unexpected token %q err %v", token, err)
		}
	})
}

func TestNewContextIsUsedForDiscovery(t *testing.T) {
	var server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("discovery request should not reach server with canceled context")
	}))
	t.Cleanup(server.Close)
	var ctx, cancel = context.WithCancel(context.Background())
	cancel()
	var options = &OauthOptions{
		Log:  newDiscardLogger(),
		Http: http.DefaultClient,
		Frontend: &OauthFrontend{
			Host:     "fe.local",
			Protocol: "https",
		},
		Routing: &OauthRouting{
			AuthPath:     "/auth",
			CallbackPath: "/callback",
			ClearPath:    "/routing-clear",
		},
		Provider: &OauthProvider{
			ClientID:     "client-id",
			ClientSecret: "client-secret",
			Issuer:       server.URL,
		},
		CookieSessionToken: &OauthCookie{Name: "session_token", Prefix: "/"},
		CookieRefreshToken: &OauthCookie{Name: "session_refresh_token", Prefix: "/"},
		Handlers:           &OauthHandlers{},
	}
	if _, err := New(ctx, options); err == nil {
		t.Error("expected error with canceled context")
	}
}

func TestClearCookies(t *testing.T) {
	var o = newTestOauth(t, "http://idp.invalid", nil)
	var w = httptest.NewRecorder()
	o.clearCookies(w, "https")
	var names = map[string]int{}
	for _, cookie := range w.Result().Cookies() {
		names[cookie.Name]++
		if cookie.MaxAge != -1 {
			t.Errorf("expected MaxAge -1 for %s", cookie.Name)
		}
		if !cookie.Secure {
			t.Errorf("expected Secure cookie %s for https proto", cookie.Name)
		}
	}
	if names["session_time_key"] != 1 || names["session_token"] != 1 || names["session_refresh_token"] != 1 {
		t.Errorf("expected all three cookies cleared, got %v", names)
	}
}

func newDiscardLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func newTestTokenServer(t *testing.T, tokenResponse map[string]any) *httptest.Server {
	t.Helper()
	var server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var username, password, ok = r.BasicAuth()
		if !ok || username != "client-id" || password != "client-secret" {
			t.Errorf("expected basic auth with client credentials, got user=%q ok=%v", username, ok)
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(tokenResponse); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func newTestOauth(t *testing.T, tokenServerURL string, mutate func(*OauthOptions)) *Oauth {
	t.Helper()
	var options = &OauthOptions{
		Log:  newDiscardLogger(),
		Http: http.DefaultClient,
		Frontend: &OauthFrontend{
			Host:     "fe.local",
			Protocol: "https",
		},
		Routing: &OauthRouting{
			AuthPath:     "/auth",
			CallbackPath: "/callback",
			ClearPath:    "/routing-clear",
		},
		Provider: &OauthProvider{
			ClientID:     "client-id",
			ClientSecret: "client-secret",
			AuthURL:      tokenServerURL + "/auth",
			TokenURL:     tokenServerURL + "/token",
		},
		CookieSessionToken: &OauthCookie{Name: "session_token", Prefix: "/"},
		CookieRefreshToken: &OauthCookie{Name: "session_refresh_token", Prefix: "/"},
		Handlers:           &OauthHandlers{},
	}
	if mutate != nil {
		mutate(options)
	}
	var o, err = New(context.Background(), options)
	if err != nil {
		t.Fatalf("new oauth: %v", err)
	}
	return o
}
