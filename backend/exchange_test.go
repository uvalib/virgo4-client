package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/uvalib/virgo4-jwt/v4jwt"
)

const (
	testJWTKey      = "test-jwt-signing-key"
	testExchangeKey = "0123456789abcdef0123456789abcdef"
)

// exchangeRouter serves only the exchange route, like main.go does.
func exchangeRouter(svc *ServiceContext) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/authenticate/exchange", svc.TokenExchange)
	return r
}

func postExchange(t *testing.T, svc *ServiceContext, authorization string, body string, extra map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/authenticate/exchange", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	exchangeRouter(svc).ServeHTTP(w, req)
	return w
}

// stubIssue replaces the token minting for one test and records who it was asked for.
func stubIssue(t *testing.T, fn func(svc *ServiceContext, id string) (string, error)) *[]string {
	t.Helper()
	var calls []string
	orig := issueExchangeToken
	issueExchangeToken = func(svc *ServiceContext, id string) (string, error) {
		calls = append(calls, id)
		return fn(svc, id)
	}
	t.Cleanup(func() { issueExchangeToken = orig })
	return &calls
}

func mintUserToken(svc *ServiceContext, id string) (string, error) {
	return v4jwt.Mint(v4jwt.V4Claims{UserID: id, Role: v4jwt.User, AuthMethod: v4jwt.Netbadge}, 30*time.Minute, svc.JWTKey)
}

func TestExchangeOffWithoutKey(t *testing.T) {
	calls := stubIssue(t, mintUserToken)
	svc := &ServiceContext{JWTKey: testJWTKey}
	w := postExchange(t, svc, "Bearer anything", `{"userId":"abc1d"}`, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 when no exchange key is configured", w.Code)
	}
	if len(*calls) != 0 {
		t.Fatal("no token may be minted when the endpoint is off")
	}
}

func TestExchangeRejectsBadKey(t *testing.T) {
	calls := stubIssue(t, mintUserToken)
	svc := &ServiceContext{JWTKey: testJWTKey, ExchangeKey: testExchangeKey}
	for name, auth := range map[string]string{
		"missing":       "",
		"wrong":         "Bearer " + strings.Repeat("x", len(testExchangeKey)),
		"prefix":        "Bearer " + testExchangeKey[:16],
		"longer":        "Bearer " + testExchangeKey + "x",
		"not bearer":    "Basic " + testExchangeKey,
		"bare key":      testExchangeKey,
		"jwt key":       "Bearer " + testJWTKey,
		"empty bearer":  "Bearer ",
		"extra element": "Bearer " + testExchangeKey + " more",
	} {
		w := postExchange(t, svc, auth, `{"userId":"abc1d"}`, nil)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s: status = %d, want 401", name, w.Code)
		}
	}
	if len(*calls) != 0 {
		t.Fatal("no token may be minted for a rejected caller")
	}
}

func TestExchangeRejectsBadUserID(t *testing.T) {
	calls := stubIssue(t, mintUserToken)
	svc := &ServiceContext{JWTKey: testJWTKey, ExchangeKey: testExchangeKey}
	for _, body := range []string{
		``,
		`not json`,
		`{}`,
		`{"userId":""}`,
		`{"userId":"a"}`,
		`{"userId":"1234567"}`,            // a barcode, not a computing id
		`{"userId":"abc1d@virginia.edu"}`, // must be the bare computing id
		`{"userId":"abc 1d"}`,
		`{"userId":"abcdefghijklmnopq"}`, // too long
		`{"userId":["abc1d"]}`,
	} {
		w := postExchange(t, svc, "Bearer "+testExchangeKey, body, nil)
		if w.Code != http.StatusBadRequest {
			t.Errorf("body %s: status = %d, want 400", body, w.Code)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("no token may be minted for a bad userId, got calls for %v", *calls)
	}
}

func TestExchangeIssuesToken(t *testing.T) {
	calls := stubIssue(t, mintUserToken)
	svc := &ServiceContext{JWTKey: testJWTKey, ExchangeKey: testExchangeKey}
	// the member and remote_user headers the authproxy uses must play no part here
	w := postExchange(t, svc, "Bearer "+testExchangeKey, `{"userId":"  ABC1d "}`,
		map[string]string{"member": "cn=lib-virgo4-admin", "remote_user": "zzz9z"})
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d (%s), want 200", w.Code, w.Body.String())
	}
	if len(*calls) != 1 || (*calls)[0] != "abc1d" {
		t.Fatalf("minted for %v, want exactly [abc1d] (trimmed, lower case)", *calls)
	}
	claims, err := v4jwt.Validate(w.Body.String(), testJWTKey)
	if err != nil {
		t.Fatalf("response is not a valid Virgo JWT: %v", err)
	}
	if claims.UserID != "abc1d" || claims.Role != v4jwt.User {
		t.Fatalf("claims = %s/%s, want abc1d/user", claims.UserID, claims.Role)
	}
}

func TestExchangeMintFailure(t *testing.T) {
	stubIssue(t, func(*ServiceContext, string) (string, error) { return "", errors.New("ils says no") })
	svc := &ServiceContext{JWTKey: testJWTKey, ExchangeKey: testExchangeKey}
	w := postExchange(t, svc, "Bearer "+testExchangeKey, `{"userId":"abc1d"}`, nil)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}
	if strings.Contains(w.Body.String(), "ils says no") {
		t.Fatal("internal error details must not be returned to the caller")
	}
}

// generateJWT is what issueExchangeToken calls. These check that, called the
// way the exchange calls it, the token is a NetBadge user token with the ILS
// details filled in, and that a person with no ILS account gets a guest token.
func ilsStub(t *testing.T, info ILSUserInfo) *ServiceContext {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/users/abc1d" {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(info)
	}))
	t.Cleanup(srv.Close)
	return &ServiceContext{JWTKey: testJWTKey, ILSAPI: srv.URL, SlowHTTPClient: srv.Client()}
}

func TestExchangeTokenClaimsFromILS(t *testing.T) {
	svc := ilsStub(t, ILSUserInfo{ID: "abc1d", Barcode: "C000123", HomeLibrary: "UVA-LIB", Profile: "Faculty"})
	signed, err := svc.generateJWT(&User{Virgo4ID: "abc1d"}, v4jwt.Netbadge, v4jwt.User, false)
	if err != nil {
		t.Fatal(err)
	}
	c, err := v4jwt.Validate(signed, testJWTKey)
	if err != nil {
		t.Fatal(err)
	}
	if c.Role != v4jwt.User || c.AuthMethod != v4jwt.Netbadge || c.Barcode != "C000123" || !c.IsUVA {
		t.Fatalf("claims = %+v", c)
	}
}

func TestExchangeTokenGuestWithoutILSAccount(t *testing.T) {
	svc := ilsStub(t, ILSUserInfo{ID: "abc1d", NoAccount: true})
	signed, err := svc.generateJWT(&User{Virgo4ID: "abc1d"}, v4jwt.Netbadge, v4jwt.User, false)
	if err != nil {
		t.Fatal(err)
	}
	c, err := v4jwt.Validate(signed, testJWTKey)
	if err != nil {
		t.Fatal(err)
	}
	if c.Role != v4jwt.Guest {
		t.Fatalf("role = %s, want guest for a person with no ILS account", c.Role)
	}
}
