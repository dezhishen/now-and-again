package service

import "github.com/dezhishen/now-and-again/backend/internal/repository"

type apiKeyIcsAuthStrategy struct{}

func init() {
	registerIcsAuthStrategy(apiKeyIcsAuthStrategy{})
}

func (apiKeyIcsAuthStrategy) Type() string { return "api_key" }

func (apiKeyIcsAuthStrategy) ApplyCreate(*IcsService, *repository.IcsFeedModel, CreateIcsFeedInput) error {
	return nil
}

func (apiKeyIcsAuthStrategy) ApplyUpdate(_ *IcsService, feed *repository.IcsFeedModel, input CreateIcsFeedInput) {
	if input.AuthType != feed.AuthType || input.ApiKeyID != feed.ApiKeyID {
		feed.AuthType = input.AuthType
		feed.ApiKeyID = input.ApiKeyID
	}
}

func (apiKeyIcsAuthStrategy) Validate(s *IcsService, feed *repository.IcsFeedModel, apiKey, _, _ string) bool {
	if apiKey == "" {
		return false
	}
	keys, err := s.apiKeyRepo.ListByUser(feed.CreatedBy)
	if err != nil {
		return false
	}
	for _, k := range keys {
		if k.ID == feed.ApiKeyID && !k.Revoked {
			if hashSHA256(apiKey) == k.KeyHash {
				return true
			}
		}
	}
	return false
}

func (apiKeyIcsAuthStrategy) PreAuthChallenge(string) string { return "" }
func (apiKeyIcsAuthStrategy) AuthChallenge() string          { return "" }
