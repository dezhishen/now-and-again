// Package builtin blank-imports all built-in notification channel plugins so
// that their init() registration runs without the core service knowing them.
package builtin

import _ "github.com/dezhishen/now-and-again/backend/pkg/notification/email"
