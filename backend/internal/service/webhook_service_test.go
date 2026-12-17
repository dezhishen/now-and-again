package service

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/dezhishen/now-and-again/backend/internal/apperr"
	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/pkg/hook"
	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

func newWebhookTestEnv(t *testing.T) (*WebhookService, *repository.WebhookRepo, *repository.TaskRepo, *gorm.DB) {
	t.Helper()
	db := newScopeTestDB(t)
	if err := db.AutoMigrate(&model.WebhookModel{}, &model.HookLogModel{}); err != nil {
		t.Fatalf("migrate webhook tables: %v", err)
	}
	webhookRepo := repository.NewWebhookRepo(db)
	taskRepo := repository.NewTaskRepo(db)
	familyRepo := repository.NewFamilyRepo(db)
	svc := NewWebhookService(webhookRepo, taskRepo, familyRepo)
	return svc, webhookRepo, taskRepo, db
}

func seedWebhookFamily(t *testing.T, db *gorm.DB, familyID, userID, role string) {
	t.Helper()
	var familyCount int64
	if err := db.Model(&model.FamilyModel{}).Where("id = ?", familyID).Count(&familyCount).Error; err != nil {
		t.Fatalf("count family: %v", err)
	}
	if familyCount == 0 {
		fam := &model.FamilyModel{
			BaseModel:  model.BaseModel{ID: familyID},
			Name:       "fam-" + familyID[:8],
			InviteCode: "inv-" + uuid.NewString()[:8],
			CreatedBy:  userID,
			Timezone:   "UTC",
		}
		if err := db.Create(fam).Error; err != nil {
			t.Fatalf("create family: %v", err)
		}
	}
	member := &model.FamilyMemberModel{
		BaseModel: model.BaseModel{ID: uuid.NewString()},
		FamilyID:  familyID,
		UserID:    userID,
		Role:      role,
		Status:    "active",
	}
	if err := db.Create(member).Error; err != nil {
		t.Fatalf("create member: %v", err)
	}
}

func validWebhookInput(url string) types.WebhookInput {
	return types.WebhookInput{
		Name:           "hook-" + uuid.NewString()[:8],
		Enabled:        true,
		URL:            url,
		Method:         "POST",
		Headers:        map[string]string{"X-Token": "abc"},
		TimeoutSeconds: 10,
		Events:         []string{string(hook.EventTodoCreated)},
	}
}

func assertValidationError(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected validation error, got nil")
	}
	ae, ok := apperr.As(err)
	if !ok || ae.Kind != apperr.KindValidation {
		t.Fatalf("error = %v, want validation error", err)
	}
}

func TestWebhookService_FamilyReplaceListAndPermissions(t *testing.T) {
	svc, _, _, db := newWebhookTestEnv(t)
	famID := uuid.NewString()
	ownerID := uuid.NewString()
	seedWebhookFamily(t, db, famID, ownerID, "owner")
	ctx := ctxWithUserFamily(ownerID, famID)

	inputs := []types.WebhookInput{
		validWebhookInput("https://example.com/a"),
		{
			Name:           "",
			Enabled:        true,
			URL:            "https://example.com/b",
			Method:         "",
			TimeoutSeconds: 0,
			Events:         []string{string(hook.EventTodoCreated), string(hook.EventTodoCreated)},
		},
	}
	got, err := svc.ReplaceFamily(ctx, inputs)
	if err != nil {
		t.Fatalf("ReplaceFamily: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("webhook count = %d, want 2", len(got))
	}
	if got[0].TaskID != nil || got[0].FamilyID != famID || got[0].URL != "https://example.com/a" || got[0].Headers["X-Token"] != "abc" {
		t.Errorf("first webhook = %+v", got[0])
	}
	if got[1].Name != "webhook" || got[1].Method != "POST" || got[1].TimeoutSeconds != 10 {
		t.Errorf("defaults not applied: %+v", got[1])
	}
	if len(got[1].Events) != 1 || got[1].Events[0] != string(hook.EventTodoCreated) {
		t.Errorf("events should be deduplicated: %+v", got[1].Events)
	}

	listed, err := svc.ListFamily(ctx)
	if err != nil {
		t.Fatalf("ListFamily: %v", err)
	}
	if len(listed) != 2 || listed[0].Name != got[0].Name || listed[1].Name != got[1].Name {
		t.Fatalf("listed webhooks = %+v", listed)
	}

	memberID := uuid.NewString()
	seedWebhookFamily(t, db, famID, memberID, "member")
	memberCtx := ctxWithUserFamily(memberID, famID)
	if _, err := svc.ListFamily(memberCtx); err != nil {
		t.Fatalf("member should be able to list family webhooks: %v", err)
	}
	if _, err := svc.ReplaceFamily(memberCtx, inputs); err == nil {
		t.Fatal("member should not be able to replace family webhooks")
	} else if ae, ok := apperr.As(err); !ok || ae.Kind != apperr.KindForbidden {
		t.Fatalf("member replace error = %v, want forbidden", err)
	}

	adminID := uuid.NewString()
	seedWebhookFamily(t, db, famID, adminID, "admin")
	if _, err := svc.ReplaceFamily(ctxWithUserFamily(adminID, famID), inputs); err != nil {
		t.Fatalf("admin should be able to replace family webhooks: %v", err)
	}
}

func TestWebhookService_FamilyValidation(t *testing.T) {
	svc, _, _, db := newWebhookTestEnv(t)
	famID := uuid.NewString()
	ownerID := uuid.NewString()
	otherFamID := uuid.NewString()
	seedWebhookFamily(t, db, famID, ownerID, "owner")
	seedWebhookFamily(t, db, otherFamID, ownerID, "owner")
	otherTask := createRootTask(t, db, map[string]any{"family_id": otherFamID})
	ctx := ctxWithUserFamily(ownerID, famID)

	cases := []struct {
		name   string
		mutate func(*types.WebhookInput)
	}{
		{"missing url", func(in *types.WebhookInput) { in.URL = "" }},
		{"invalid scheme", func(in *types.WebhookInput) { in.URL = "ftp://example.com" }},
		{"invalid method", func(in *types.WebhookInput) { in.Method = "TRACE" }},
		{"unknown event", func(in *types.WebhookInput) { in.Events = []string{"todo.exploded"} }},
		{"timeout too large", func(in *types.WebhookInput) { in.TimeoutSeconds = 301 }},
		{"timeout negative", func(in *types.WebhookInput) { in.TimeoutSeconds = -1 }},
		{"cross-family excluded task", func(in *types.WebhookInput) { in.ExcludedTaskIDs = []string{otherTask.ID} }},
		{"unknown excluded task", func(in *types.WebhookInput) { in.ExcludedTaskIDs = []string{uuid.NewString()} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := validWebhookInput("https://example.com/a")
			tc.mutate(&input)
			_, err := svc.ReplaceFamily(ctx, []types.WebhookInput{input})
			assertValidationError(t, err)
		})
	}
}

func TestWebhookService_TaskReplaceClearAndValidation(t *testing.T) {
	svc, _, _, db := newWebhookTestEnv(t)
	famID := uuid.NewString()
	otherFamID := uuid.NewString()
	userID := uuid.NewString()
	seedWebhookFamily(t, db, famID, userID, "owner")
	seedWebhookFamily(t, db, otherFamID, userID, "owner")
	task := createRootTask(t, db, map[string]any{"family_id": famID})
	otherFamilyTask := createRootTask(t, db, map[string]any{"family_id": otherFamID})
	ctx := ctxWithUserFamily(userID, famID)

	inputs := []types.WebhookInput{
		validWebhookInput("https://example.com/a"),
		validWebhookInput("https://example.com/b"),
	}
	got, err := svc.ReplaceTask(ctx, uuid.MustParse(task.ID), inputs)
	if err != nil {
		t.Fatalf("ReplaceTask: %v", err)
	}
	if len(got) != 2 || got[0].TaskID == nil || *got[0].TaskID != task.ID {
		t.Fatalf("task webhooks = %+v", got)
	}
	listed, err := svc.ListTask(ctx, uuid.MustParse(task.ID))
	if err != nil || len(listed) != 2 {
		t.Fatalf("ListTask = %+v err=%v", listed, err)
	}

	withExcluded := validWebhookInput("https://example.com/c")
	withExcluded.ExcludedTaskIDs = []string{task.ID}
	assertValidationError(t, func() error {
		_, err := svc.ReplaceTask(ctx, uuid.MustParse(task.ID), []types.WebhookInput{withExcluded})
		return err
	}())

	if _, err := svc.ListTask(ctxWithUserFamily(userID, otherFamID), uuid.MustParse(task.ID)); err == nil {
		t.Fatal("cross-family ListTask should fail")
	}
	if _, err := svc.ReplaceTask(ctx, uuid.MustParse(otherFamilyTask.ID), inputs); err == nil {
		t.Fatal("cross-family ReplaceTask should fail")
	}

	cleared, err := svc.ReplaceTask(ctx, uuid.MustParse(task.ID), nil)
	if err != nil {
		t.Fatalf("clear task webhooks: %v", err)
	}
	if len(cleared) != 0 {
		t.Fatalf("cleared task webhooks = %+v", cleared)
	}
}

func TestWebhookService_ResolveForEvent_TaskFirstFamilyGlobalBlacklistAndMultiplicity(t *testing.T) {
	svc, _, _, db := newWebhookTestEnv(t)
	famID := uuid.NewString()
	userID := uuid.NewString()
	seedWebhookFamily(t, db, famID, userID, "owner")
	root := createRootTask(t, db, map[string]any{"family_id": famID})
	child := createChildTask(t, db, root.ID, map[string]any{"family_id": famID})
	ctx := ctxWithUserFamily(userID, famID)

	if _, err := svc.ReplaceTask(ctx, uuid.MustParse(root.ID), []types.WebhookInput{
		{Name: "task-a", Enabled: true, URL: "https://task.example/a", Method: "POST", TimeoutSeconds: 5, Headers: map[string]string{"X-A": "1"}, Events: []string{string(hook.EventTodoCreated)}},
		{Name: "task-b", Enabled: true, URL: "https://task.example/b", Method: "PUT", TimeoutSeconds: 7, Events: []string{string(hook.EventTodoCreated)}},
		{Name: "task-disabled", Enabled: false, URL: "https://task.example/off", Events: []string{string(hook.EventTodoCreated)}},
	}); err != nil {
		t.Fatalf("replace root task webhooks: %v", err)
	}
	if _, err := svc.ReplaceFamily(ctx, []types.WebhookInput{
		{Name: "global-excluded-root", Enabled: true, URL: "https://global.example/excluded", Events: []string{string(hook.EventTodoCreated)}, ExcludedTaskIDs: []string{root.ID}},
		{Name: "global-all", Enabled: true, URL: "https://global.example/all", Events: []string{string(hook.EventTodoCreated)}},
		{Name: "global-other-event", Enabled: true, URL: "https://global.example/other", Events: []string{string(hook.EventTodoCompleted)}},
		{Name: "global-disabled", Enabled: false, URL: "https://global.example/off", Events: []string{string(hook.EventTodoCreated)}},
	}); err != nil {
		t.Fatalf("replace family webhooks: %v", err)
	}

	event := hook.Event{
		Type: hook.EventTodoCreated,
		Task: &types.Task{ID: child.ID, RootTaskID: root.ID, FamilyID: famID},
	}
	configs, err := svc.ResolveForEvent(event)
	if err != nil {
		t.Fatalf("ResolveForEvent: %v", err)
	}
	if len(configs) != 3 {
		t.Fatalf("config count = %d, want 3: %+v", len(configs), configs)
	}
	wantLabels := []string{"task-a", "task-b", "global-all"}
	for i, cfg := range configs {
		if cfg.Name != "webhook" || cfg.Label != wantLabels[i] {
			t.Errorf("config[%d] = name=%s label=%s, want webhook/%s", i, cfg.Name, cfg.Label, wantLabels[i])
		}
	}
	if configs[0].Config["url"] != "https://task.example/a" || configs[0].Config["method"] != "POST" || configs[0].Config["timeout_seconds"] != 5 {
		t.Errorf("config[0] config = %+v", configs[0].Config)
	}
	headers, ok := configs[0].Config["headers"].(map[string]string)
	if !ok || headers["X-A"] != "1" {
		t.Errorf("config[0] headers = %#v", configs[0].Config["headers"])
	}
	if configs[2].Config["url"] != "https://global.example/all" {
		t.Errorf("config[2] config = %+v", configs[2].Config)
	}
}

func TestWebhookService_ResolveForEvent_ChildSpecificBlacklist(t *testing.T) {
	svc, _, _, db := newWebhookTestEnv(t)
	famID := uuid.NewString()
	userID := uuid.NewString()
	seedWebhookFamily(t, db, famID, userID, "owner")
	root := createRootTask(t, db, map[string]any{"family_id": famID})
	child := createChildTask(t, db, root.ID, map[string]any{"family_id": famID})
	ctx := ctxWithUserFamily(userID, famID)

	if _, err := svc.ReplaceFamily(ctx, []types.WebhookInput{
		{Name: "global-skip-child", Enabled: true, URL: "https://global.example/child", Events: []string{string(hook.EventTodoCreated)}, ExcludedTaskIDs: []string{child.ID}},
	}); err != nil {
		t.Fatalf("ReplaceFamily: %v", err)
	}

	childConfigs, err := svc.ResolveForEvent(hook.Event{Type: hook.EventTodoCreated, Task: &types.Task{ID: child.ID, RootTaskID: root.ID, FamilyID: famID}})
	if err != nil {
		t.Fatalf("ResolveForEvent child: %v", err)
	}
	if len(childConfigs) != 0 {
		t.Fatalf("child blacklist should exclude webhook, got %+v", childConfigs)
	}
	rootConfigs, err := svc.ResolveForEvent(hook.Event{Type: hook.EventTodoCreated, Task: &types.Task{ID: root.ID, RootTaskID: root.ID, FamilyID: famID}})
	if err != nil {
		t.Fatalf("ResolveForEvent root: %v", err)
	}
	if len(rootConfigs) != 1 || rootConfigs[0].Label != "global-skip-child" {
		t.Fatalf("root should still trigger webhook, got %+v", rootConfigs)
	}
}

func TestWebhookService_FamilyEmptyEventsAndEventFiltering(t *testing.T) {
	svc, _, _, db := newWebhookTestEnv(t)
	famID := uuid.NewString()
	userID := uuid.NewString()
	seedWebhookFamily(t, db, famID, userID, "owner")
	ctx := ctxWithUserFamily(userID, famID)

	if _, err := svc.ReplaceFamily(ctx, []types.WebhookInput{
		{Name: "all-events", Enabled: true, URL: "https://example.com/all"},
		{Name: "created-only", Enabled: true, URL: "https://example.com/created", Events: []string{string(hook.EventTaskCreated)}},
	}); err != nil {
		t.Fatalf("ReplaceFamily: %v", err)
	}
	configs, err := svc.ResolveForEvent(hook.Event{Type: hook.EventTodoCompleted, Task: &types.Task{ID: "t", RootTaskID: "t", FamilyID: famID}})
	if err != nil {
		t.Fatalf("ResolveForEvent: %v", err)
	}
	if len(configs) != 1 || configs[0].Label != "all-events" {
		t.Fatalf("empty events should match all events: %+v", configs)
	}
	if !strings.Contains(configs[0].Config["url"].(string), "all") {
		t.Fatalf("unexpected config: %+v", configs[0])
	}
}
