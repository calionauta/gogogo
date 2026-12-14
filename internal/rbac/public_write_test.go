package rbac

import "testing"

func TestRegisterPublicWrite(t *testing.T) {
	t.Cleanup(func() {
		publicWriteMu.Lock()
		delete(publicWriteRegistry, "/public/votes")
		publicWriteMu.Unlock()
	})
	RegisterPublicWrite("/public/votes", "anonymous room votes use HMAC guest cookie + rate limiter")
	got := PublicWrites()
	if got["/public/votes"] == "" {
		t.Fatalf("PublicWrites missing registered route: %v", got)
	}
}

func TestRegisterPublicWriteRequiresPatternAndReason(t *testing.T) {
	for _, tc := range []struct{ name, pattern, reason string }{
		{"empty pattern", "", "valid reason"},
		{"empty reason", "/public/x", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("expected panic on invalid RegisterPublicWrite arguments")
				}
			}()
			RegisterPublicWrite(tc.pattern, tc.reason)
		})
	}
}
