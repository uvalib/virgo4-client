package main

import (
	"strings"
	"testing"
)

// A malformed Authorization header must never appear in the error (it is logged), since it may hold a working token.
func TestBearerTokenErrorOmitsTheHeader(t *testing.T) {
	for _, header := range []string{"Bearer", "Token not-a-real-token", "Bearer a b", ""} {
		_, err := getBearerToken(header)
		if err == nil {
			t.Fatalf("expected an error for %q", header)
		}
		if header != "" && strings.Contains(err.Error(), header) {
			t.Fatalf("error %q contains the header", err.Error())
		}
		if strings.Contains(err.Error(), "not-a-real-token") {
			t.Fatalf("error %q contains the token", err.Error())
		}
	}
}

func TestBearerTokenStillParsesAValidHeader(t *testing.T) {
	tok, err := getBearerToken("Bearer not-a-real-token")
	if err != nil || tok != "not-a-real-token" {
		t.Fatalf("got %q, %v", tok, err)
	}
}
