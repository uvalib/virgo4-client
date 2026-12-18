package main

import "testing"

func TestIsStaticAssetRequest(t *testing.T) {
	cases := map[string]bool{
		"/assets/Details-a1b2c3.js":            true,
		"/assets/index-a1b2c3.css":             true,
		"/index48213.js":                       true,
		"/Details48213.css":                    true,
		"/":                                    false,
		"/search":                              false,
		"/sources/uva_library/items/u123":      false,
		"/sources/images/items/foo.png":        false,
		"/sources/articles/items/10.1000/x.js": false,
	}
	for p, want := range cases {
		if got := isStaticAssetRequest(p); got != want {
			t.Errorf("isStaticAssetRequest(%q) = %v, want %v", p, got, want)
		}
	}
}
