package handlers

import "testing"

func TestValidateTargetURL(t *testing.T) {
	blocked := []string{
		"http://127.0.0.1:3000/api",
		"http://localhost:9999",
		"http://169.254.169.254/latest/meta-data/",
		"ftp://example.com/file",
	}
	for _, raw := range blocked {
		if _, err := ValidateTargetURL(raw); err == nil {
			t.Fatalf("expected SSRF error for %s", raw)
		}
	}
}

func TestPathMatchesMock(t *testing.T) {
	if !pathMatchesMock("/users/:id/posts", "/users/42/posts") {
		t.Fatal("expected :id param route to match")
	}
	if !pathMatchesMock("/items/{slug}", "/items/hello") {
		t.Fatal("expected {slug} param route to match")
	}
	if pathMatchesMock("/users/:id", "/users/42/extra") {
		t.Fatal("expected mismatched segment count not to match")
	}
}
