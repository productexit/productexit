package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const issuer = "productexit"

// Claims are the access-token claims.
type Claims struct {
	Email string `json:"email"`
	// Purpose is empty for access tokens. A challenge token (epic 25) carries
	// "mfa" and is refused by Verify, so it can't be used as a session.
	Purpose string `json:"purpose,omitempty"`
	jwt.RegisteredClaims
}

// PurposeMFA marks the short-lived token that stands in for a password login
// until the second factor is checked. It grants no access.
const PurposeMFA = "mfa"

// UserID parses the subject claim.
func (c Claims) UserID() (uuid.UUID, error) {
	return uuid.Parse(c.Subject)
}

// Signer issues and verifies HS256 access tokens.
type Signer struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

// NewSigner creates a Signer. secret must be at least 32 bytes.
func NewSigner(secret string, ttl time.Duration) *Signer {
	return &Signer{secret: []byte(secret), ttl: ttl, now: time.Now}
}

// Sign issues an access token for the user.
func (s *Signer) Sign(userID uuid.UUID, email string) (string, time.Time, error) {
	now := s.now()
	exp := now.Add(s.ttl)
	claims := Claims{
		Email: email,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
			ID:        uuid.NewString(),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign token: %w", err)
	}
	return token, exp, nil
}

// ErrInvalidToken is returned for malformed, expired, or tampered tokens.
var ErrInvalidToken = errors.New("invalid token")

// SignChallenge issues the token that a login with two-factor returns instead
// of a session. It is valid for ttl and accepted only by VerifyChallenge.
func (s *Signer) SignChallenge(userID uuid.UUID, ttl time.Duration) (string, string, time.Time, error) {
	now := s.now()
	exp := now.Add(ttl)
	id := uuid.NewString()
	claims := Claims{
		Purpose: PurposeMFA,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
			ID:        id,
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	if err != nil {
		return "", "", time.Time{}, fmt.Errorf("sign challenge: %w", err)
	}
	return token, id, exp, nil
}

// VerifyChallenge checks a challenge token and returns its claims. It refuses
// access tokens.
func (s *Signer) VerifyChallenge(token string) (*Claims, error) {
	claims, err := s.parse(token)
	if err != nil {
		return nil, err
	}
	if claims.Purpose != PurposeMFA {
		return nil, fmt.Errorf("%w: not a challenge token", ErrInvalidToken)
	}
	return claims, nil
}

// Verify parses and validates an access token. Challenge tokens are refused.
func (s *Signer) Verify(token string) (*Claims, error) {
	claims, err := s.parse(token)
	if err != nil {
		return nil, err
	}
	if claims.Purpose != "" {
		return nil, fmt.Errorf("%w: not an access token", ErrInvalidToken)
	}
	return claims, nil
}

func (s *Signer) parse(token string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) {
		return s.secret, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(s.now),
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	return claims, nil
}
