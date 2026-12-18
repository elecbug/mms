// Package identity is a disposable Google provider for tests. No production
// package imports it. Signatures are simulated, all other checks stay enabled.
package identity

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/elecbug/mms/internal/account"
	"google.golang.org/api/idtoken"
)

const ClientID = "123-test.apps.googleusercontent.com"

func Options() account.Options {
	return account.Options{SignupMode: "open", GoogleClientID: ClientID, VerifyGoogle: Verify}
}

func Verify(_ context.Context, token, audience string) (*idtoken.Payload, error) {
	sub, nonce, ok := strings.Cut(token, "|")
	if !ok || audience != ClientID || sub == "" {
		return nil, errors.New("invalid test identity")
	}
	return &idtoken.Payload{Subject: sub, Audience: audience, Issuer: "https://accounts.google.com",
		IssuedAt: time.Now().Unix(), Expires: time.Now().Add(time.Hour).Unix(),
		Claims: map[string]any{"nonce": nonce, "email": sub + "@gmail.com", "email_verified": true}}, nil
}

func Check(ctx context.Context, s *account.Service, intent, subject, token string) (string, string, error) {
	secret, nonce, err := s.BeginGoogle(ctx, intent, token)
	if err != nil {
		return "", "", err
	}
	check, err := s.VerifyGoogle(ctx, account.Input{Intent: intent, Credential: subject + "|" + nonce}, token, secret)
	return secret, check.Proof, err
}

func Signup(ctx context.Context, s *account.Service, subject string, in account.Input, token string) (account.Grant, error) {
	secret, proof, err := Check(ctx, s, "signup", subject, token)
	if err != nil {
		return account.Grant{}, err
	}
	in.Proof = proof
	return s.Authenticate(ctx, "signup", in, token, secret)
}
