package app

import (
	"context"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/vnmchuo/meeting-room-booking/internal/domain"
	"github.com/vnmchuo/meeting-room-booking/internal/postgres"
)

type Service struct {
	Store        postgres.Store
	Grace        time.Duration
	ReminderLead time.Duration
	Key          []byte
}

type claims struct {
	User domain.User `json:"user"`
	jwt.RegisteredClaims
}

const issuer = "meeting-room-booking"

func (s Service) Login(ctx context.Context, email, password string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 || len(password) == 0 || len(password) > 72 {
		return "", domain.ErrInvalid
	}
	u, hash, err := s.Store.Credentials(ctx, email)
	if err != nil {
		return "", err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return "", domain.ErrUnauthorized
	}
	return s.sign(u)
}

func (s Service) sign(u domain.User) (string, error) {
	c := claims{User: u, RegisteredClaims: jwt.RegisteredClaims{Issuer: issuer, Subject: strconv.FormatInt(u.ID, 10), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(s.Key)
}

func (s Service) Verify(raw string) (domain.User, error) {
	var c claims
	_, err := jwt.ParseWithClaims(raw, &c, func(*jwt.Token) (any, error) { return s.Key, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(issuer), jwt.WithExpirationRequired())
	if err != nil || c.User.ID <= 0 || c.Subject != strconv.FormatInt(c.User.ID, 10) {
		return domain.User{}, domain.ErrUnauthorized
	}
	return c.User, nil
}
