package service

import (
	"time"

	"github.com/dezhishen/now-and-again/backend/internal/apperr"
	"github.com/dezhishen/now-and-again/backend/pkg/timeutil"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

// ─── Existing membership status actions ───────────────────────────

type joinDecision struct {
	Reapply bool
	Err     error
}

type joinStatusAction interface {
	Decide() joinDecision
}

type joinConflictAction struct {
	message string
}

func (a joinConflictAction) Decide() joinDecision {
	return joinDecision{Err: apperr.Conflict(a.message)}
}

type reapplyJoinAction struct{}

func (reapplyJoinAction) Decide() joinDecision { return joinDecision{Reapply: true} }

var joinStatusActions = map[string]joinStatusAction{
	string(types.MemberStatusActive):   joinConflictAction{message: "already a member"},
	string(types.MemberStatusPending):  joinConflictAction{message: "join request already exists"},
	string(types.MemberStatusRejected): reapplyJoinAction{},
}

func joinDecisionFor(status string) joinDecision {
	if action := joinStatusActions[status]; action != nil {
		return action.Decide()
	}
	return joinDecision{}
}

// ─── Join request review actions ─────────────────────────────────

type joinReviewAction interface {
	Apply(status *string, joinedAt *time.Time)
}

type approveJoinAction struct{}

func (approveJoinAction) Apply(status *string, joinedAt *time.Time) {
	*status = string(types.MemberStatusActive)
	*joinedAt = timeutil.Now()
}

type rejectJoinAction struct{}

func (rejectJoinAction) Apply(status *string, _ *time.Time) {
	*status = string(types.MemberStatusRejected)
}

var joinReviewActions = map[types.MemberStatus]joinReviewAction{
	types.MemberStatusActive:   approveJoinAction{},
	types.MemberStatusRejected: rejectJoinAction{},
}

// ─── Family role capability actions ──────────────────────────────

type roleCapabilities interface {
	CanManageFamily() bool
	IsOwner() bool
}

type roleCapabilitySet struct {
	manage bool
	owner  bool
}

func (r roleCapabilitySet) CanManageFamily() bool { return r.manage }
func (r roleCapabilitySet) IsOwner() bool         { return r.owner }

var noRoleCapabilities roleCapabilities = roleCapabilitySet{}

var roleCapabilitiesByRole = map[string]roleCapabilities{
	string(types.FamilyRoleOwner):  roleCapabilitySet{manage: true, owner: true},
	string(types.FamilyRoleAdmin):  roleCapabilitySet{manage: true},
	string(types.FamilyRoleMember): roleCapabilitySet{},
}

func roleCapabilitiesFor(role string) roleCapabilities {
	if caps := roleCapabilitiesByRole[role]; caps != nil {
		return caps
	}
	return noRoleCapabilities
}

func roleIsValid(role types.FamilyRole) bool {
	return roleCapabilitiesByRole[string(role)] != nil
}

func roleCanManage(role string) bool {
	return roleCapabilitiesFor(role).CanManageFamily()
}

func roleIsOwner(role string) bool {
	return roleCapabilitiesFor(role).IsOwner()
}
