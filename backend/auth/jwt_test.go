package auth

import (
	"strings"
	"testing"
	"time"
)

func TestJWTValidation(t *testing.T) {
	secret := []byte(strings.Repeat("x", 32))
	token, err := Sign("user-123", secret, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	subject, err := Verify(token, secret)
	if err != nil || subject != "user-123" {
		t.Fatalf("Verify() = %q, %v; want user-123", subject, err)
	}

	tampered := token[:len(token)-1] + "a"
	if _, err := Verify(tampered, secret); err == nil {
		t.Fatal("Verify accepted a token with a modified signature")
	}
	if _, err := Verify(token, []byte(strings.Repeat("y", 32))); err == nil {
		t.Fatal("Verify accepted a token signed with a different secret")
	}
	if _, err := Sign("user-123", []byte("short"), time.Minute); err == nil {
		t.Fatal("Sign accepted a short secret")
	}
}

func TestJWTExpiration(t *testing.T) {
	secret := []byte(strings.Repeat("x", 32))
	token, err := Sign("user-123", secret, -time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(token, secret); err == nil {
		t.Fatal("Verify accepted an expired token")
	}
}
