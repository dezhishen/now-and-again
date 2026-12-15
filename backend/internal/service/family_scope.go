package service

import (
	"context"

	"github.com/dezhishen/now-and-again/backend/internal/apperr"
	"github.com/dezhishen/now-and-again/backend/internal/requestctx"
)

// ─── Family scoping helpers ──────────────────────────────────────
//
// Family-scoped requests (routes behind FamilyGuard) carry the active
// family ID in the request context (see handler.userCtx). Whenever a
// service looks up a resource by its own ID (task, todo, location, …),
// it must verify that the resource belongs to the active family, otherwise
// any member of any family could read or mutate it by ID.

// activeFamilyID returns the family ID injected by FamilyGuard.
func activeFamilyID(ctx context.Context) (string, error) {
	if fid := requestctx.FamilyID(ctx); fid != "" {
		return fid, nil
	}
	return "", apperr.BadRequest("family context required")
}

// requireActiveFamily ensures the resource belongs to the family selected
// for the current request. A mismatch is reported as "not found" so callers
// cannot probe resources owned by other families.
func requireActiveFamily(ctx context.Context, resourceFamilyID string) error {
	fid, err := activeFamilyID(ctx)
	if err != nil {
		return err
	}
	if resourceFamilyID != fid {
		return apperr.NotFound("resource not found")
	}
	return nil
}
