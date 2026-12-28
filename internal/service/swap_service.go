package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/ovander/backendkit/apierror"
	"github.com/ovander/backendkit/ctxutil"
	"github.com/ovander/parashift/internal/dto"
	"github.com/ovander/parashift/internal/event"
	"github.com/ovander/parashift/internal/model"
	"github.com/ovander/parashift/internal/repo"
	"github.com/sirupsen/logrus"
)

// SwapService handles shift swap requests between employees.
type SwapService struct {
	repo       repo.SwapRequestRepository
	shiftRepo  repo.ShiftInstanceRepository
	assignRepo repo.ShiftAssignmentRepository
	empRepo    repo.EmployeeRepository
	txRunner   TxRunner    // nil in tests: writes run without a transaction
	ruleEngine *RuleEngine // optional — nil disables rule evaluation
	emitter    *event.Emitter
	logger     *logrus.Entry
}

// NewSwapService creates a new SwapService.
func NewSwapService(repo repo.SwapRequestRepository, shiftRepo repo.ShiftInstanceRepository, assignRepo repo.ShiftAssignmentRepository, empRepo repo.EmployeeRepository, emitter *event.Emitter, logger *logrus.Entry) *SwapService {
	return &SwapService{
		repo:       repo,
		shiftRepo:  shiftRepo,
		assignRepo: assignRepo,
		empRepo:    empRepo,
		emitter:    emitter,
		logger:     logger,
	}
}

// WithRuleEngine attaches a RuleEngine to the service (called during wiring in service_bundle).
func (s *SwapService) WithRuleEngine(re *RuleEngine) *SwapService {
	s.ruleEngine = re
	return s
}

// WithTxRunner makes an accepted swap and its assignment changes one transaction.
func (s *SwapService) WithTxRunner(r TxRunner) *SwapService {
	s.txRunner = r
	return s
}

// CreateSwapRequest creates a new swap request.
func (s *SwapService) CreateSwapRequest(ctx context.Context, tenantID, requesterID uuid.UUID, req dto.CreateSwapRequest) (*model.SwapRequest, error) {
	logger := ctxutil.GetLogger(ctx)

	// req.ShiftInstanceID is already uuid.UUID from DTO
	shiftID := req.ShiftInstanceID

	// Validate shift exists in tenant
	shift, err := s.shiftRepo.GetByID(ctx, tenantID, shiftID)
	if err != nil {
		logger.WithError(err).Error("failed to get shift")
		return nil, apierror.Internal("failed to get shift").WithKey("errors.unknown")
	}
	if shift == nil {
		return nil, apierror.NotFound("shift", shiftID.String()).WithKey("errors.unknown")
	}

	// Check requester has an assignment for this shift
	assignments, err := s.assignRepo.ListByShift(ctx, tenantID, shiftID)
	if err != nil {
		logger.WithError(err).Error("failed to get assignments")
		return nil, apierror.Internal("failed to get assignments").WithKey("errors.unknown")
	}

	var requesterAssignment *model.ShiftAssignment
	for _, a := range assignments {
		if a.EmployeeID == requesterID && a.Status == model.AssignmentStatusConfirmed {
			requesterAssignment = a
			break
		}
	}

	if requesterAssignment == nil {
		return nil, apierror.Conflict("requester does not have an active assignment for this shift").WithKey("errors.conflict")
	}

	// req.TargetEmployeeID and req.TargetShiftID are already *uuid.UUID from DTO — use directly
	swapRequest := &model.SwapRequest{
		TenantScoped: model.TenantScoped{
			ID:        uuid.New(),
			TenantID:  tenantID,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		RequesterID:      requesterID,
		ShiftInstanceID:  shiftID,
		TargetEmployeeID: req.TargetEmployeeID, // *uuid.UUID
		TargetShiftID:    req.TargetShiftID,    // *uuid.UUID
		Status:           model.SwapStatusPending,
		Note:             derefString(req.Note), // *string → string
	}

	if err := s.repo.Create(ctx, swapRequest); err != nil {
		logger.WithError(err).Error("failed to create swap request")
		return nil, apierror.Internal("failed to create swap request").WithKey("errors.unknown")
	}

	// Publish event
	s.emitter.Publish(event.Event{
		Type:     event.TypeSwapCreated,
		TenantID: tenantID,
		UserID:   ctxutil.GetUserID(ctx),
		Payload:  swapRequest,
	})

	return swapRequest, nil
}

// ReviewSwapRequest reviews a swap request (accepts or rejects).
func (s *SwapService) ReviewSwapRequest(ctx context.Context, tenantID, id uuid.UUID, req dto.ReviewSwapRequest) (*model.SwapRequest, error) {
	logger := ctxutil.GetLogger(ctx)

	swapRequest, err := s.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		logger.WithError(err).Error("failed to get swap request")
		return nil, apierror.Internal("failed to get swap request").WithKey("errors.unknown")
	}
	if swapRequest == nil {
		return nil, apierror.NotFound("swap request", id.String()).WithKey("errors.unknown")
	}

	// Validate status
	if req.Status != model.SwapStatusAccepted && req.Status != model.SwapStatusRejected && req.Status != model.SwapStatusCancelled {
		return nil, apierror.BadRequest("status must be 'accepted', 'rejected', or 'cancelled'").WithKey("errors.invalidInput")
	}

	// Once closed, a swap stays closed: rejecting an accepted one would not move
	// the assignments back, and accepting a rejected one would still move them.
	if swapRequest.Status != model.SwapStatusPending {
		return nil, apierror.Conflict("swap request has already been reviewed").WithKey("errors.conflict")
	}

	now := time.Now()
	reviewedBy := ctxutil.GetUserID(ctx)

	swapRequest.Status = req.Status
	swapRequest.ReviewedBy = &reviewedBy
	swapRequest.UpdatedAt = now

	// Work out an accepted swap before writing anything: one the rules block, or
	// whose assignments are gone, must stay pending.
	var moved []*model.ShiftAssignment
	if req.Status == model.SwapStatusAccepted {
		if s.ruleEngine != nil {
			if err := s.validateSwapRules(ctx, tenantID, swapRequest); err != nil {
				return nil, err
			}
		}
		moved, err = s.planSwap(ctx, tenantID, swapRequest)
		if err != nil {
			var appErr *apierror.AppError
			if errors.As(err, &appErr) {
				return nil, appErr
			}
			logger.WithError(err).Error("failed to plan swap")
			return nil, apierror.Internal("failed to perform swap").WithKey("errors.unknown")
		}
	}

	base := &repo.RepoBundle{SwapRequest: s.repo, ShiftAssignment: s.assignRepo}
	if err := runInTx(ctx, s.txRunner, base, func(tx *repo.RepoBundle) error {
		if err := tx.SwapRequest.Update(ctx, swapRequest); err != nil {
			return err
		}
		for _, a := range moved {
			if err := tx.ShiftAssignment.Update(ctx, a); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		logger.WithError(err).Error("failed to review swap request")
		return nil, optimisticErr(err, apierror.Internal("failed to update swap request").WithKey("errors.unknown"))
	}

	// Events go out after the commit.
	for _, a := range moved {
		s.emitter.Publish(event.Event{
			Type:     event.TypeAssignmentUpdated,
			TenantID: tenantID,
			UserID:   ctxutil.GetUserID(ctx),
			Payload:  a,
		})
	}
	s.emitter.Publish(event.Event{
		Type:     event.TypeSwapUpdated,
		TenantID: tenantID,
		UserID:   ctxutil.GetUserID(ctx),
		Payload:  swapRequest,
	})

	return swapRequest, nil
}

// GetSwapRequest retrieves a swap request.
func (s *SwapService) GetSwapRequest(ctx context.Context, tenantID, id uuid.UUID) (*model.SwapRequest, error) {
	logger := ctxutil.GetLogger(ctx)

	swapRequest, err := s.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		logger.WithError(err).Error("failed to get swap request")
		return nil, apierror.Internal("failed to get swap request").WithKey("errors.unknown")
	}
	if swapRequest == nil {
		return nil, apierror.NotFound("swap request", id.String()).WithKey("errors.unknown")
	}

	return swapRequest, nil
}

// ListByEmployee retrieves swap requests for an employee.
func (s *SwapService) ListByEmployee(ctx context.Context, tenantID, employeeID uuid.UUID, page, pageSize int) ([]*model.SwapRequest, int64, error) {
	logger := ctxutil.GetLogger(ctx)

	swaps, total, err := s.repo.ListByEmployee(ctx, tenantID, employeeID, page, pageSize)
	if err != nil {
		logger.WithError(err).Error("failed to list swap requests")
		return nil, 0, apierror.Internal("failed to list swap requests").WithKey("errors.unknown")
	}

	return swaps, total, nil
}

// ListByStore retrieves swap requests for a store.
func (s *SwapService) ListByStore(ctx context.Context, tenantID uuid.UUID, status string, page, pageSize int) ([]*model.SwapRequest, int64, error) {
	logger := ctxutil.GetLogger(ctx)

	swaps, total, err := s.repo.ListByStore(ctx, tenantID, status, page, pageSize)
	if err != nil {
		logger.WithError(err).Error("failed to list swap requests")
		return nil, 0, apierror.Internal("failed to list swap requests").WithKey("errors.unknown")
	}

	return swaps, total, nil
}

// validateSwapRules runs the rule engine for each side of the proposed swap.
// Returns a non-nil error if any BLOCKING violation is found.
func (s *SwapService) validateSwapRules(ctx context.Context, tenantID uuid.UUID, swap *model.SwapRequest) error {
	logger := ctxutil.GetLogger(ctx)

	// Load the requester's shift
	shift, err := s.shiftRepo.GetByID(ctx, tenantID, swap.ShiftInstanceID)
	if err != nil || shift == nil {
		return nil // gracefully skip if shift not found
	}

	// Load the requester employee
	requester, err := s.empRepo.GetByID(ctx, tenantID, swap.RequesterID)
	if err != nil || requester == nil {
		return nil
	}

	// Evaluate rules for requester ↔ shift (they're keeping their shift, so this is mainly advisory)
	violations, err := s.ruleEngine.EvaluateAssignment(ctx, tenantID, shift, requester)
	if err != nil {
		logger.WithError(err).Warn("swap rule engine evaluation failed, skipping")
		return nil
	}
	for _, v := range violations {
		if v.Severity == model.RuleSeverityBlocking {
			key := v.Key
			if key == "" {
				key = "errors.ruleViolation"
			}
			return apierror.Conflict(v.Message).WithKey(key)
		}
	}

	// If there's a target employee and target shift, validate their side too
	if swap.TargetEmployeeID != nil && swap.TargetShiftID != nil {
		targetShift, err := s.shiftRepo.GetByID(ctx, tenantID, *swap.TargetShiftID)
		if err != nil || targetShift == nil {
			return nil
		}
		targetEmp, err := s.empRepo.GetByID(ctx, tenantID, *swap.TargetEmployeeID)
		if err != nil || targetEmp == nil {
			return nil
		}
		violations, err = s.ruleEngine.EvaluateAssignment(ctx, tenantID, targetShift, targetEmp)
		if err != nil {
			logger.WithError(err).Warn("swap rule engine target evaluation failed, skipping")
			return nil
		}
		for _, v := range violations {
			if v.Severity == model.RuleSeverityBlocking {
				key := v.Key
				if key == "" {
					key = "errors.ruleViolation"
				}
				return apierror.Conflict(v.Message).WithKey(key)
			}
		}
	}

	return nil
}

// planSwap returns the assignments an accepted swap changes, already modified and
// not yet saved. The caller saves them with the swap in one transaction; their
// version makes it fail if someone changed them in between.
func (s *SwapService) planSwap(ctx context.Context, tenantID uuid.UUID, swapRequest *model.SwapRequest) ([]*model.ShiftAssignment, error) {
	assignments, err := s.assignRepo.ListByShift(ctx, tenantID, swapRequest.ShiftInstanceID)
	if err != nil {
		return nil, err
	}

	var requesterAssignment *model.ShiftAssignment
	for _, a := range assignments {
		if a.EmployeeID == swapRequest.RequesterID && a.Status == model.AssignmentStatusConfirmed {
			requesterAssignment = a
			break
		}
	}

	if requesterAssignment == nil {
		return nil, apierror.Conflict("requester assignment not found").WithKey("errors.conflict")
	}

	var updates []*model.ShiftAssignment

	now := time.Now()

	if swapRequest.TargetEmployeeID != nil && swapRequest.TargetShiftID != nil {
		// Full shift-for-shift swap between two employees.
		targetAssignments, err := s.assignRepo.ListByShift(ctx, tenantID, *swapRequest.TargetShiftID)
		if err != nil {
			return nil, err
		}

		var targetAssignment *model.ShiftAssignment
		for _, a := range targetAssignments {
			if a.EmployeeID == *swapRequest.TargetEmployeeID && a.Status == model.AssignmentStatusConfirmed {
				targetAssignment = a
				break
			}
		}

		if targetAssignment == nil {
			return nil, apierror.Conflict("target assignment not found").WithKey("errors.conflict")
		}

		// Load the new shifts to refresh the denormalized time fields.
		targetShift, err := s.shiftRepo.GetByID(ctx, tenantID, *swapRequest.TargetShiftID)
		if err != nil {
			return nil, err
		}
		if targetShift == nil {
			return nil, apierror.Conflict("target shift not found").WithKey("errors.conflict")
		}
		originalShift, err := s.shiftRepo.GetByID(ctx, tenantID, swapRequest.ShiftInstanceID)
		if err != nil {
			return nil, err
		}
		if originalShift == nil {
			return nil, apierror.Conflict("original shift not found").WithKey("errors.conflict")
		}

		requesterAssignment.ShiftInstanceID = *swapRequest.TargetShiftID
		requesterAssignment.ShiftDate = targetShift.Date
		requesterAssignment.ShiftStartTime = targetShift.StartTime
		requesterAssignment.ShiftEndTime = targetShift.EndTime
		requesterAssignment.UpdatedAt = now

		targetAssignment.ShiftInstanceID = swapRequest.ShiftInstanceID
		targetAssignment.ShiftDate = originalShift.Date
		targetAssignment.ShiftStartTime = originalShift.StartTime
		targetAssignment.ShiftEndTime = originalShift.EndTime
		targetAssignment.UpdatedAt = now

		updates = append(updates, requesterAssignment, targetAssignment)

	} else if swapRequest.TargetEmployeeID != nil {
		// Reassign shift to a different employee (open-slot handover).
		// Shift itself doesn't change — denormalized time fields stay valid.
		requesterAssignment.EmployeeID = *swapRequest.TargetEmployeeID
		requesterAssignment.UpdatedAt = now
		updates = append(updates, requesterAssignment)

	} else if swapRequest.TargetShiftID != nil {
		// Move requester to a different shift — refresh the denormalized fields.
		newShift, err := s.shiftRepo.GetByID(ctx, tenantID, *swapRequest.TargetShiftID)
		if err != nil {
			return nil, err
		}
		if newShift == nil {
			return nil, apierror.Conflict("target shift not found").WithKey("errors.conflict")
		}
		requesterAssignment.ShiftInstanceID = *swapRequest.TargetShiftID
		requesterAssignment.ShiftDate = newShift.Date
		requesterAssignment.ShiftStartTime = newShift.StartTime
		requesterAssignment.ShiftEndTime = newShift.EndTime
		requesterAssignment.UpdatedAt = now
		updates = append(updates, requesterAssignment)
	}

	return updates, nil
}
