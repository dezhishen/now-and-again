package service

import (
	"fmt"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

const basicAuthChallenge = `Basic realm="Now And Again Calendar", charset="UTF-8"`

type basicIcsAuthStrategy struct{}

func init() {
	registerIcsAuthStrategy(basicIcsAuthStrategy{})
}

func (basicIcsAuthStrategy) Type() string { return "basic" }

func (basicIcsAuthStrategy) ApplyCreate(s *IcsService, feed *repository.IcsFeedModel, input CreateIcsFeedInput) error {
	username, err := s.getAccountUsername(input.CreatedBy)
	if err != nil {
		return fmt.Errorf("find account: %w", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.AppPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	feed.AppUsername = username
	feed.AppPasswordHash = string(hash)
	return nil
}

func (basicIcsAuthStrategy) ApplyUpdate(s *IcsService, feed *repository.IcsFeedModel, input CreateIcsFeedInput) {
	if input.AuthType == feed.AuthType && input.AppPassword == "" {
		return
	}
	feed.AuthType = input.AuthType
	feed.ApiKeyID = input.ApiKeyID
	username, _ := s.getAccountUsername(feed.CreatedBy)
	feed.AppUsername = username
	if input.AppPassword != "" {
		hash, _ := bcrypt.GenerateFromPassword([]byte(input.AppPassword), bcrypt.DefaultCost)
		feed.AppPasswordHash = string(hash)
	}
}

func (basicIcsAuthStrategy) Validate(_ *IcsService, feed *repository.IcsFeedModel, _, username, password string) bool {
	if username == "" || password == "" {
		return false
	}
	if username != feed.AppUsername {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(feed.AppPasswordHash), []byte(password)) == nil
}

func (basicIcsAuthStrategy) PreAuthChallenge(username string) string {
	if username == "" {
		return basicAuthChallenge
	}
	return ""
}

func (basicIcsAuthStrategy) AuthChallenge() string { return basicAuthChallenge }
