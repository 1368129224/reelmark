// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package auth

import (
	"path/filepath"
	"testing"
	"time"
)

func TestHashSessionAndRateLimit(t *testing.T) {
	hash, err := HashPassword("secret-pass-123")
	if err != nil || !VerifyPassword(hash, "secret-pass-123") || VerifyPassword(hash, "wrong") {
		t.Fatalf("password verify failed: %v", err)
	}
	if _, err := HashPassword("short"); err == nil {
		t.Fatal("short password accepted")
	}
	au, err := New(filepath.Join(t.TempDir(), "key"))
	if err != nil {
		t.Fatal(err)
	}
	tok := au.Issue("admin", hash, time.Hour)
	if !au.Verify(tok, "admin", hash) || au.Verify(tok+"x", "admin", hash) || au.Verify(tok, "admin", "other") {
		t.Fatal("session validation failed")
	}
	for i := 0; i < 5; i++ {
		au.Fail("1.2.3.4")
	}
	if au.Allow("1.2.3.4") {
		t.Fatal("rate limit not applied")
	}
}
