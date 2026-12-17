package service

import (
	"context"
	"fmt"
	"mime/multipart"
	"os"

	"github.com/google/uuid"

	"github.com/dezhishen/now-and-again/backend/internal/apperr"
	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/pkg/locationkind"

	// 插件目录自动汇总所有地点类型插件。
	_ "github.com/dezhishen/now-and-again/backend/pkg/locationkind/builtin"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

// ─── Floor Plan ──────────────────────────────────────────────────

func (s *FloorPlanService) Upload(ctx context.Context, familyID uuid.UUID, label string, isCover bool, file multipart.File, header *multipart.FileHeader) (*types.FloorPlan, error) {
	if label == "" {
		label = "1F"
	}

	// Save image via image service
	img, err := s.imageSvc.Save(ctx, file, header)
	if err != nil {
		return nil, fmt.Errorf("save image: %w", err)
	}

	// If this is the cover, clear existing covers
	if isCover {
		s.repo.ClearCoverForFamily(familyID.String())
	}
	// If it's the first floor plan, auto-set as cover
	existing, _ := s.repo.ListFloorPlansByFamilyID(familyID.String())
	if len(existing) == 0 {
		isCover = true
	}

	fp := &repository.FloorPlanModel{
		FamilyID: familyID.String(),
		Label:    label,
		ImageID:  img.ID,
		IsCover:  isCover,
	}
	if err := s.repo.CreateFloorPlan(fp); err != nil {
		return nil, fmt.Errorf("create floor plan: %w", err)
	}

	// Sync family's cover_image_id
	if isCover {
		_ = s.familyRepo.SetFamilyCoverImage(familyID.String(), img.ID)
	}

	result := floorPlanModelToType(fp)
	result.ImageURL = "/api/images/" + img.ID
	return &result, nil
}

func (s *FloorPlanService) ListByFamily(ctx context.Context, familyID uuid.UUID) ([]types.FloorPlan, error) {
	plans, err := s.repo.ListFloorPlansByFamilyID(familyID.String())
	if err != nil {
		return nil, err
	}
	result := make([]types.FloorPlan, len(plans))
	for i, fp := range plans {
		result[i] = floorPlanModelToType(&fp)
	}
	return result, nil
}

func (s *FloorPlanService) GetByID(ctx context.Context, planID uuid.UUID) (*types.FloorPlan, error) {
	fp, err := s.repo.FindFloorPlanByID(planID.String())
	if err != nil {
		return nil, err
	}
	if err := requireActiveFamily(ctx, fp.FamilyID); err != nil {
		return nil, err
	}

	locs, _ := s.repo.ListLocationsByFloorPlanID(fp.ID)
	locList := make([]types.Location, len(locs))
	for i, l := range locs {
		locList[i] = locationModelToType(&l)
	}

	result := floorPlanModelToType(fp)
	result.Locations = locList
	return &result, nil
}

func (s *FloorPlanService) Delete(ctx context.Context, planID uuid.UUID) error {
	fp, err := s.repo.FindFloorPlanByID(planID.String())
	if err != nil {
		return err
	}
	if err := requireActiveFamily(ctx, fp.FamilyID); err != nil {
		return err
	}

	wasCover := fp.IsCover

	// Delete image file from disk
	if fp.Image.ID != "" {
		imgPath, _ := s.imageSvc.GetFilePath(ctx, fp.ImageID)
		os.Remove(imgPath)
		s.imageRepo.DeleteImage(fp.ImageID)
	}

	if err := s.repo.DeleteFloorPlanByID(planID.String()); err != nil {
		return err
	}

	// If the deleted floor plan was the cover, try to find a new cover
	if wasCover {
		remaining, _ := s.repo.ListFloorPlansByFamilyID(fp.FamilyID)
		if len(remaining) > 0 {
			// Set first remaining as cover and sync family
			_ = s.repo.SetCover(remaining[0].ID)
			_ = s.familyRepo.SetFamilyCoverImage(fp.FamilyID, remaining[0].ImageID)
		} else {
			_ = s.familyRepo.ClearFamilyCoverImage(fp.FamilyID)
		}
	}

	return nil
}

func (s *FloorPlanService) SetCover(ctx context.Context, planID uuid.UUID) error {
	fp, err := s.repo.FindFloorPlanByID(planID.String())
	if err != nil {
		return err
	}
	if err := requireActiveFamily(ctx, fp.FamilyID); err != nil {
		return err
	}
	s.repo.ClearCoverForFamily(fp.FamilyID)
	if err := s.repo.SetCover(planID.String()); err != nil {
		return err
	}
	// Sync family's cover_image_id
	return s.familyRepo.SetFamilyCoverImage(fp.FamilyID, fp.ImageID)
}

// ─── Locations (first-class entity) ──────────────────────────────

func (s *FloorPlanService) CreateLocation(ctx context.Context, familyID uuid.UUID, req *types.CreateLocationRequest) (*types.Location, error) {
	color := req.Color
	if color == "" {
		color = "#3b82f6"
	}
	kind := locationkind.NormalizeKind(req.Kind)
	loc := &repository.LocationModel{
		FamilyID: familyID.String(),
		Kind:     kind,
		Name:     req.Name,
		Color:    color,
	}
	if req.FloorPlanID != "" {
		if err := s.ensureFloorPlanInFamily(familyID.String(), req.FloorPlanID); err != nil {
			return nil, err
		}
		loc.FloorPlanID = &req.FloorPlanID
	}
	if err := s.repo.CreateLocation(loc); err != nil {
		return nil, fmt.Errorf("create location: %w", err)
	}
	// Validate kind-specific extra via plugin
	if h := locationkind.Get(kind); h != nil {
		if err := h.Validate(loc, nil); err != nil {
			return nil, apperr.Wrap(apperr.KindValidation, "validate location", err)
		}
	}
	result := locationModelToType(loc)
	return &result, nil
}

func (s *FloorPlanService) ListFamilyLocations(ctx context.Context, familyID uuid.UUID, name string) ([]types.Location, error) {
	locs, err := s.repo.ListLocationsByFamilyID(familyID.String(), name)
	if err != nil {
		return nil, err
	}
	result := make([]types.Location, len(locs))
	for i, l := range locs {
		result[i] = locationModelToType(&l)
	}
	return result, nil
}

func (s *FloorPlanService) ListFloorPlanLocations(ctx context.Context, floorPlanID uuid.UUID) ([]types.Location, error) {
	fp, err := s.repo.FindFloorPlanByID(floorPlanID.String())
	if err != nil {
		return nil, err
	}
	if err := requireActiveFamily(ctx, fp.FamilyID); err != nil {
		return nil, err
	}
	locs, err := s.repo.ListLocationsByFloorPlanID(floorPlanID.String())
	if err != nil {
		return nil, err
	}
	result := make([]types.Location, len(locs))
	for i, l := range locs {
		result[i] = locationModelToType(&l)
	}
	return result, nil
}

func (s *FloorPlanService) UpdateLocation(ctx context.Context, locationID uuid.UUID, req *types.UpdateLocationRequest) (*types.Location, error) {
	l, err := s.repo.FindLocationByID(locationID.String())
	if err != nil {
		return nil, err
	}
	if err := requireActiveFamily(ctx, l.FamilyID); err != nil {
		return nil, err
	}
	if req.Name != "" {
		l.Name = req.Name
	}
	if req.Kind != "" {
		l.Kind = req.Kind
	}
	if req.Color != "" {
		l.Color = req.Color
	}
	if req.FloorPlanID != nil {
		if *req.FloorPlanID == "" {
			l.FloorPlanID = nil
		} else {
			if err := s.ensureFloorPlanInFamily(l.FamilyID, *req.FloorPlanID); err != nil {
				return nil, err
			}
			l.FloorPlanID = req.FloorPlanID
		}
	}
	if err := s.repo.UpdateLocation(l); err != nil {
		return nil, fmt.Errorf("update location: %w", err)
	}
	if h := locationkind.Get(l.Kind); h != nil {
		if err := h.Validate(l, nil); err != nil {
			return nil, apperr.Wrap(apperr.KindValidation, "validate location", err)
		}
	}
	result := locationModelToType(l)
	return &result, nil
}

func (s *FloorPlanService) DeleteLocation(ctx context.Context, locationID uuid.UUID) error {
	l, err := s.repo.FindLocationByID(locationID.String())
	if err != nil {
		return apperr.NotFound("location not found")
	}
	if err := requireActiveFamily(ctx, l.FamilyID); err != nil {
		return err
	}
	count, err := s.repo.CountTasksByLocationID(locationID.String())
	if err != nil {
		return fmt.Errorf("check task references: %w", err)
	}
	if count > 0 {
		return apperr.Conflict(fmt.Sprintf("该地点被 %d 个任务引用，无法删除", count))
	}
	return s.repo.DeleteLocation(locationID.String())
}

// ─── Helpers ─────────────────────────────────────────────────────

// ensureFloorPlanInFamily verifies that a referenced floor plan belongs to the family.
func (s *FloorPlanService) ensureFloorPlanInFamily(familyID, floorPlanID string) error {
	fp, err := s.repo.FindFloorPlanByID(floorPlanID)
	if err != nil || fp.FamilyID != familyID {
		return apperr.NotFound("floor plan not found")
	}
	return nil
}

func locationModelToType(l *repository.LocationModel) types.Location {
	return types.Location{
		ID:          l.ID,
		FamilyID:    l.FamilyID,
		FloorPlanID: l.FloorPlanID,
		Kind:        l.Kind,
		Name:        l.Name,
		Color:       l.Color,
		CreatedAt:   l.CreatedAt,
		UpdatedAt:   l.UpdatedAt,
	}
}

func floorPlanModelToType(fp *repository.FloorPlanModel) types.FloorPlan {
	imageURL := ""
	if fp.Image.ID != "" {
		imageURL = "/api/images/" + fp.Image.ID
	}
	return types.FloorPlan{
		ID: fp.ID, FamilyID: fp.FamilyID, Label: fp.Label,
		ImageURL: imageURL, IsCover: fp.IsCover,
		Width: fp.Width, Height: fp.Height,
		CreatedAt: fp.CreatedAt, UpdatedAt: fp.UpdatedAt,
	}
}
