package types

// UserOverview aggregates statistics across all active families that the
// current user belongs to.
type UserOverview struct {
	Families OverviewFamilyStats `json:"families"`
	Tasks    OverviewTaskStats   `json:"tasks"`
	Todos    OverviewTodoStats   `json:"todos"`
	Groups   OverviewGroupStats  `json:"groups"`
}

type OverviewFamilyStats struct {
	Total    int64 `json:"total"`
	Active   int64 `json:"active"`
	Archived int64 `json:"archived"`
	Owned    int64 `json:"owned"`
}

type OverviewTaskStats struct {
	Total    int64 `json:"total"`
	Enabled  int64 `json:"enabled"`
	Archived int64 `json:"archived"`
}

type OverviewTodoStats struct {
	Pending int64 `json:"pending"`
	Overdue int64 `json:"overdue"`
}

type OverviewGroupStats struct {
	Total  int64 `json:"total"`
	Joined int64 `json:"joined"`
}
