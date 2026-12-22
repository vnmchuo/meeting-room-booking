package app

import (
	"crypto/rand"
	"testing"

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
