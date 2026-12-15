package service

import "github.com/dezhishen/now-and-again/backend/internal/repository"

const defaultIcsAuthType = "api_key"

// icsAuthStrategy encapsulates everything that differs between ICS feed auth
// types. Built-in strategies register themselves in init().
type icsAuthStrategy interface {
	Type() string
	ApplyCreate(s *IcsService, feed *repository.IcsFeedModel, input CreateIcsFeedInput) error
	ApplyUpdate(s *IcsService, feed *repository.IcsFeedModel, input CreateIcsFeedInput)
	Validate(s *IcsService, feed *repository.IcsFeedModel, apiKey, username, password string) bool
	// PreAuthChallenge returns the WWW-Authenticate header when the request must
	// be challenged before credential validation (e.g. Basic without username).
	PreAuthChallenge(username string) string
	// AuthChallenge returns the WWW-Authenticate header after a failed auth.
	AuthChallenge() string
}

var icsAuthStrategies = map[string]icsAuthStrategy{}

func registerIcsAuthStrategy(s icsAuthStrategy) {
	if s == nil {
		panic("register nil ics auth strategy")
	}
	if _, exists := icsAuthStrategies[s.Type()]; exists {
		panic("duplicate ics auth strategy: " + s.Type())
	}
	icsAuthStrategies[s.Type()] = s
}

func getIcsAuthStrategy(authType string) icsAuthStrategy {
	if authType == "" {
		authType = defaultIcsAuthType
	}
	return icsAuthStrategies[authType]
}
