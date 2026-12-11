package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"log"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/uvalib/virgo4-jwt/v4jwt"
)

// minExchangeKeyLen is the shortest exchange key the service will start with.
const minExchangeKeyLen = 32

// computingIDPattern matches a UVA computing ID (the NetBadge user name, e.g.
// abc1d). It must start with a letter, so a library barcode can never be
// exchanged for a NetBadge token.
var computingIDPattern = regexp.MustCompile(`^[a-z][a-z0-9]{1,15}$`)

// issueExchangeToken mints the token for an exchange. It is a variable so the
// handler tests can run without a database or the ILS Connector.
var issueExchangeToken = func(svc *ServiceContext, computingID string) (string, error) {
	v4User, err := svc.getOrCreateUser(computingID)
	if err != nil {
		return "", err
	}
	// Same path as a NetBadge sign-in, but the role is always User: this
	// endpoint never issues staff or admin tokens, whatever groups the
	// person is in. generateJWT still lowers it to Guest when the person
	// has no ILS account.
	return svc.generateJWT(v4User, v4jwt.Netbadge, v4jwt.User, false)
}

// TokenExchange issues a normal Virgo user JWT for a person the caller has
// already authenticated with NetBadge. It is for trusted server-to-server
// callers (the Library MCP connector, TDG-2423), which prove who they are
// with the shared exchange key:
//
//	POST /authenticate/exchange
//	Authorization: Bearer <exchange key>
//	Content-Type: application/json
//	{"userId": "abc1d"}
//
// It answers 200 with the signed JWT as plain text (like /authorize), 401 for
// a bad or missing key, 400 for a bad body, and 404 when no exchange key is
// configured, which turns the endpoint off.
func (svc *ServiceContext) TokenExchange(c *gin.Context) {
	if svc.ExchangeKey == "" {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}

	caller := c.ClientIP()
	if !exchangeKeyMatches(c.GetHeader("Authorization"), svc.ExchangeKey) {
		log.Printf("WARNING: token exchange from %s rejected: bad or missing exchange key", caller)
		c.String(http.StatusUnauthorized, "unauthorized")
		return
	}

	var req struct {
		UserID string `json:"userId"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("WARNING: token exchange from %s rejected: unreadable body: %s", caller, err.Error())
		c.String(http.StatusBadRequest, "invalid request")
		return
	}
	computingID := strings.ToLower(strings.TrimSpace(req.UserID))
	if !computingIDPattern.MatchString(computingID) {
		log.Printf("WARNING: token exchange from %s rejected: invalid userId %q", caller, req.UserID)
		c.String(http.StatusBadRequest, "invalid userId")
		return
	}

	signedStr, err := issueExchangeToken(svc, computingID)
	if err != nil {
		log.Printf("ERROR: token exchange from %s for %s failed: %s", caller, computingID, err.Error())
		c.String(http.StatusInternalServerError, "unable to issue token")
		return
	}

	role := "unknown"
	if claims, vErr := v4jwt.Validate(signedStr, svc.JWTKey); vErr == nil {
		role = claims.Role.String()
	}
	log.Printf("INFO: token exchange from %s for %s: issued %s token", caller, computingID, role)
	c.String(http.StatusOK, signedStr)
}

// exchangeKeyMatches reports whether an Authorization header carries the
// exchange key as a bearer token. Both sides are hashed first so the
// comparison takes the same time whatever the length or content of the guess.
func exchangeKeyMatches(authorization string, key string) bool {
	if key == "" {
		return false
	}
	token, err := getBearerToken(authorization)
	if err != nil {
		return false
	}
	got := sha256.Sum256([]byte(token))
	want := sha256.Sum256([]byte(key))
	return subtle.ConstantTimeCompare(got[:], want[:]) == 1
}
