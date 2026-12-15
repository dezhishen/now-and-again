package service

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
)

// ─── ICS Feed Auth Validation ───────────────────────────────────

func (s *IcsService) validateFeedAccess(feed *repository.IcsFeedModel, apiKey, username, password string) bool {
	auth := getIcsAuthStrategy(feed.AuthType)
	if auth == nil {
		return false
	}
	return auth.Validate(s, feed, apiKey, username, password)
}

func (s *IcsService) PreAuthChallenge(feed *repository.IcsFeedModel, username string) string {
	auth := getIcsAuthStrategy(feed.AuthType)
	if auth == nil {
		return ""
	}
	return auth.PreAuthChallenge(username)
}

func (s *IcsService) AuthChallenge(feed *repository.IcsFeedModel) string {
	auth := getIcsAuthStrategy(feed.AuthType)
	if auth == nil {
		return ""
	}
	return auth.AuthChallenge()
}

func hashSHA256(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

// getAccountUsername returns the login username for the given user ID.
func (s *IcsService) getAccountUsername(userID string) (string, error) {
	acc, err := s.userRepo.FindAccountByUserID(userID)
	if err != nil {
		return "", err
	}
	return acc.Username, nil
}
