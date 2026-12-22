package app

import (
	"crypto/rand"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/vnmchuo/meeting-room-booking/internal/domain"
)

func TestToken(t *testing.T) {
	s := Service{Key: make([]byte, 32)}
	rand.Read(s.Key)
	u := domain.User{ID: 7, Admin: true}
	token, err := s.sign(u)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Verify(token); err != nil || got != u {
		t.Fatalf("verify: %v %v", got, err)
	}
	rand.Read(s.Key)
	if _, err := s.Verify(token); err != domain.ErrUnauthorized {
		t.Fatal("accepted a different key")
	}
}

func TestRejectInvalidClaims(t *testing.T) {
	s := Service{Key: []byte(rand.Text() + rand.Text())}
	future := jwt.NewNumericDate(time.Now().Add(time.Hour))
	past := jwt.NewNumericDate(time.Now().Add(-time.Hour))
	for _, tc := range []struct {
		name, iss, subject string
		exp                *jwt.NumericDate
		method             jwt.SigningMethod
	}{
		{"missing expiry", issuer, "7", nil, jwt.SigningMethodHS256},
		{"expired", issuer, "7", past, jwt.SigningMethodHS256},
		{"issuer", "other", "7", future, jwt.SigningMethodHS256},
		{"subject", issuer, "8", future, jwt.SigningMethodHS256},
		{"algorithm", issuer, "7", future, jwt.SigningMethodHS384},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := claims{User: domain.User{ID: 7}, RegisteredClaims: jwt.RegisteredClaims{
				Issuer: tc.iss, Subject: tc.subject, ExpiresAt: tc.exp,
			}}
			raw, err := jwt.NewWithClaims(tc.method, c).SignedString(s.Key)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.Verify(raw); err != domain.ErrUnauthorized {
				t.Fatalf("expected rejected claims, got %v", err)
			}
		})
	}
}
