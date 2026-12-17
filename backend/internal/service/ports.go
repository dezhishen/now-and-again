package service

import "github.com/dezhishen/now-and-again/backend/internal/repository"

// Narrow persistence ports consumed by individual services. Concrete
// GORM-backed repositories satisfy these interfaces.

type familyLookup interface {
	FindFamilyByID(id string) (*repository.FamilyModel, error)
}

type familyStore interface {
	FindFamilyByID(id string) (*repository.FamilyModel, error)
	ListUserGroupIDs(userID, familyID string) ([]string, error)
}

type taskLister interface {
	ListTasksByFamily(familyID string) ([]repository.TaskModel, error)
}

type logStore interface {
	FindTaskByID(id string) (*repository.TaskModel, error)
	ListLogs(taskID string, limit, offset int) ([]repository.TaskLogModel, error)
	ListUserLogs(taskID string, limit, offset int) ([]repository.TaskLogModel, error)
}

type icsFeedStore interface {
	CreateFeed(f *repository.IcsFeedModel) error
	FindFeedByID(id string) (*repository.IcsFeedModel, error)
	FindFeedByToken(token string) (*repository.IcsFeedModel, error)
	ListFeedsByFamily(familyID string) ([]repository.IcsFeedModel, error)
	UpdateFeed(f *repository.IcsFeedModel) error
	DeleteFeed(id string) error
}

type apiKeyLister interface {
	ListByUser(userID string) ([]repository.ApiKeyModel, error)
}

type userAccountLookup interface {
	FindAccountByUserID(userID string) (*repository.AccountModel, error)
}
