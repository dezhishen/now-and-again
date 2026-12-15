package builtin

import "github.com/dezhishen/now-and-again/backend/pkg/todopolicy"

type keepStrategy struct{}

func init() {
	todopolicy.Register(&keepStrategy{})
}

func (s *keepStrategy) Name() string { return todopolicy.DefaultStrategy }

func (s *keepStrategy) Description() string {
	return "保留上次未完成待办，跳过本次生成"
}

// Apply keeps the previous pending todos untouched and tells dispatch not to
// create a new todo. This preserves the historical behavior.
func (s *keepStrategy) Apply(ctx todopolicy.Context, store todopolicy.Store) (todopolicy.Decision, error) {
	return todopolicy.Decision{CreateNew: false, Summary: "保留上次待办"}, nil
}
