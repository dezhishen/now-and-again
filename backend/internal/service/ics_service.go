package service

import (
	"github.com/google/uuid"

	"github.com/dezhishen/now-and-again/backend/internal/apperr"
	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/pkg/timeutil"
)

type IcsService struct {
	repo       icsFeedStore
	taskRepo   taskLister
	apiKeyRepo apiKeyLister
	userRepo   userAccountLookup
	familyRepo familyLookup
}

func NewIcsService(repo icsFeedStore, taskRepo taskLister, apiKeyRepo apiKeyLister, userRepo userAccountLookup, familyRepo familyLookup) *IcsService {
	return &IcsService{repo: repo, taskRepo: taskRepo, apiKeyRepo: apiKeyRepo, userRepo: userRepo, familyRepo: familyRepo}
}

// ─── Feed CRUD ───────────────────────────────────────────────────

// FindFeedByToken looks up a feed by its access token without auth validation.
func (s *IcsService) FindFeedByToken(token string) (*repository.IcsFeedModel, error) {
	return s.repo.FindFeedByToken(token)
}

type CreateIcsFeedInput struct {
	Name          string
	Description   string
	FilterDays    int
	FilterGroupID string
	FilterType    string // "all" or "personal"
	AuthType      string // "api_key" or "basic"
	ApiKeyID      string
	AppPassword   string // only used when AuthType=basic
	FamilyID      string
	CreatedBy     string
}

func (s *IcsService) Create(input CreateIcsFeedInput) (*repository.IcsFeedModel, error) {
	if input.FilterDays <= 0 {
		input.FilterDays = 7
	}
	if input.FilterType == "" {
		input.FilterType = "all"
	}
	auth := getIcsAuthStrategy(input.AuthType)
	if auth == nil {
		return nil, apperr.BadRequest("unsupported auth type")
	}
	input.AuthType = auth.Type()

	feed := &repository.IcsFeedModel{
		FamilyID:      input.FamilyID,
		Name:          input.Name,
		Description:   input.Description,
		FilterDays:    input.FilterDays,
		FilterGroupID: input.FilterGroupID,
		FilterType:    input.FilterType,
		AuthType:      input.AuthType,
		ApiKeyID:      input.ApiKeyID,
		Enabled:       true,
		AccessToken:   uuid.New().String(),
		CreatedBy:     input.CreatedBy,
	}

	if err := auth.ApplyCreate(s, feed, input); err != nil {
		return nil, err
	}

	if err := s.repo.CreateFeed(feed); err != nil {
		return nil, err
	}
	return feed, nil
}

func (s *IcsService) List(familyID string) ([]repository.IcsFeedModel, error) {
	return s.repo.ListFeedsByFamily(familyID)
}

func (s *IcsService) Get(familyID, feedID string) (*repository.IcsFeedModel, error) {
	feed, err := s.repo.FindFeedByID(feedID)
	if err != nil || feed.FamilyID != familyID {
		return nil, apperr.NotFound("feed not found")
	}
	return feed, nil
}

func (s *IcsService) Update(familyID, feedID string, input CreateIcsFeedInput) (*repository.IcsFeedModel, error) {
	feed, err := s.Get(familyID, feedID)
	if err != nil {
		return nil, err
	}

	feed.Name = input.Name
	feed.Description = input.Description
	feed.FilterDays = input.FilterDays
	feed.FilterGroupID = input.FilterGroupID
	feed.FilterType = input.FilterType

	if input.AuthType == "" {
		input.AuthType = feed.AuthType
	}
	auth := getIcsAuthStrategy(input.AuthType)
	if auth == nil {
		return nil, apperr.BadRequest("unsupported auth type")
	}
	input.AuthType = auth.Type()
	auth.ApplyUpdate(s, feed, input)

	if err := s.repo.UpdateFeed(feed); err != nil {
		return nil, err
	}
	return feed, nil
}

func (s *IcsService) Delete(familyID, feedID string) error {
	if _, err := s.Get(familyID, feedID); err != nil {
		return err
	}
	return s.repo.DeleteFeed(feedID)
}

// ─── ICS Content Generation ─────────────────────────────────────

func (s *IcsService) GenerateICS(token, apiKey, username, password string) (string, error) {
	feed, err := s.repo.FindFeedByToken(token)
	if err != nil {
		return "", apperr.NotFound("feed not found")
	}
	if !feed.Enabled {
		return "", apperr.BadRequest("feed disabled")
	}

	// Validate auth
	if !s.validateFeedAccess(feed, apiKey, username, password) {
		return "", apperr.Unauthorized("authentication required")
	}

	// Get all tasks for this family
	tasks, err := s.taskRepo.ListTasksByFamily(feed.FamilyID)
	if err != nil {
		return "", err
	}

	familyTZ := "UTC"
	if s.familyRepo != nil {
		if f, err := s.familyRepo.FindFamilyByID(feed.FamilyID); err == nil && f != nil && timeutil.ValidateTimezone(f.Timezone) == nil {
			familyTZ = f.Timezone
		}
	}

	return renderICSCalendar(feed.Name, feed.Description, familyTZ, tasks, feed.FilterGroupID, feed.FilterDays, timeutil.Now()), nil
}
