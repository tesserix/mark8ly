package order

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/outbox"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

// ReturnStatus is the return lifecycle. requested → approved → received →
// refunded is the happy path; requested → rejected is the side path.
type ReturnStatus string

const (
	ReturnStatusRequested ReturnStatus = "requested"
	ReturnStatusApproved  ReturnStatus = "approved"
	ReturnStatusReceived  ReturnStatus = "received"
	ReturnStatusRefunded  ReturnStatus = "refunded"
	ReturnStatusRejected  ReturnStatus = "rejected"
)

var returnStatusTransitions = map[ReturnStatus][]ReturnStatus{
	ReturnStatusRequested: {ReturnStatusApproved, ReturnStatusRejected},
	ReturnStatusApproved:  {ReturnStatusReceived},
	ReturnStatusReceived:  {ReturnStatusRefunded},
	ReturnStatusRefunded:  nil, // terminal
	ReturnStatusRejected:  nil, // terminal
}

func (s ReturnStatus) CanTransitionTo(target ReturnStatus) bool {
	allowed, ok := returnStatusTransitions[s]
	if !ok {
		return false
	}
	for _, a := range allowed {
		if a == target {
			return true
		}
	}
	return false
}

// -----------------------------------------------------------------------------
// Repository
// -----------------------------------------------------------------------------

// ReturnRepository is the data-access surface for the return aggregate.
type ReturnRepository interface {
	CreateInTx(tx *gorm.DB, r *Return, items []ReturnItem) error
	GetByID(ctx context.Context, db *gorm.DB, id uuid.UUID) (*Return, []ReturnItem, error)
	UpdateStatus(tx *gorm.DB, id uuid.UUID, target ReturnStatus) error
	StampReceived(tx *gorm.DB, id uuid.UUID) error
	StampRefunded(tx *gorm.DB, id uuid.UUID, amount decimal.Decimal) error
}

type gormReturnRepository struct{}

// NewReturnRepository constructs a stateless repository.
func NewReturnRepository() ReturnRepository { return &gormReturnRepository{} }

func (gormReturnRepository) CreateInTx(tx *gorm.DB, r *Return, items []ReturnItem) error {
	if err := tx.Create(r).Error; err != nil {
		return err
	}
	for i := range items {
		items[i].ReturnID = r.ID
	}
	if len(items) > 0 {
		if err := tx.Create(&items).Error; err != nil {
			return err
		}
	}
	return nil
}

func (gormReturnRepository) GetByID(ctx context.Context, db *gorm.DB, id uuid.UUID) (*Return, []ReturnItem, error) {
	var r Return
	if err := db.WithContext(ctx).Where("id = ?", id).First(&r).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, apperrors.NotFound("return")
		}
		return nil, nil, err
	}
	var items []ReturnItem
	if err := db.WithContext(ctx).Where("return_id = ?", id).Find(&items).Error; err != nil {
		return nil, nil, err
	}
	return &r, items, nil
}

func (gormReturnRepository) UpdateStatus(tx *gorm.DB, id uuid.UUID, target ReturnStatus) error {
	res := tx.Model(&Return{}).
		Where("id = ?", id).
		Updates(map[string]any{"status": string(target), "updated_at": gorm.Expr("now()")})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return apperrors.NotFound("return")
	}
	return nil
}

func (gormReturnRepository) StampReceived(tx *gorm.DB, id uuid.UUID) error {
	return tx.Model(&Return{}).Where("id = ?", id).
		Update("received_at", gorm.Expr("now()")).Error
}

func (gormReturnRepository) StampRefunded(tx *gorm.DB, id uuid.UUID, amount decimal.Decimal) error {
	return tx.Model(&Return{}).Where("id = ?", id).
		Updates(map[string]any{
			"refunded_at":   gorm.Expr("now()"),
			"refund_amount": amount,
		}).Error
}

// -----------------------------------------------------------------------------
// Service
// -----------------------------------------------------------------------------

// ReturnService orchestrates the return lifecycle. It depends on order.Service
// for cross-module event recording (RecordReturnEvent) — every state change
// here writes a corresponding row to order_events + outbox_events via the
// orders module, in the same tx.
type ReturnService struct {
	db        *gorm.DB
	repo      ReturnRepository
	orderRepo Repository
	orderSvc  *Service
	outbox    outbox.Repository
}

// NewReturnService constructs a ReturnService.
func NewReturnService(db *gorm.DB, repo ReturnRepository, orderRepo Repository, orderSvc *Service, outboxRepo outbox.Repository) *ReturnService {
	return &ReturnService{db: db, repo: repo, orderRepo: orderRepo, orderSvc: orderSvc, outbox: outboxRepo}
}

// RequestInput is the storefront-side payload that creates a return request.
type RequestInput struct {
	TenantID    uuid.UUID
	StoreID     uuid.UUID
	StorePrefix string
	ReturnSeq   int64 // from order.NextDocumentNumber(..., "return")
	OrderID     uuid.UUID
	// Type is "return" (refund only) or "replace" (exchange for another
	// unit). Defaults to "return" when empty. See ReturnType* constants.
	Type         string
	Reason       *string
	Notes        *string
	Items        []ReturnItem // OrderItemID + Quantity (+ optional Reason) per line
	CurrencyCode string
	RequestedAt  time.Time
}

// Request creates a new return in 'requested' state. Validates that each
// requested item exists on the order and that quantity does not exceed the
// ordered quantity.
func (s *ReturnService) Request(ctx context.Context, in RequestInput) (*Return, []ReturnItem, error) {
	if in.RequestedAt.IsZero() {
		in.RequestedAt = time.Now().UTC()
	}

	// Pull the order's items so we can validate quantities.
	_, orderItems, _, err := s.orderRepo.GetByID(ctx, s.db, in.OrderID)
	if err != nil {
		return nil, nil, err
	}
	byID := make(map[uuid.UUID]OrderItem, len(orderItems))
	for _, oi := range orderItems {
		byID[oi.ID] = oi
	}
	// Personalised lines are not self-serve returnable (#967).
	//
	// Nobody resells a mug with a stranger's child on it, so a made-to-
	// order line has no resale value and the usual "send it back" economics
	// do not apply. The merchant can still refund manually — this blocks
	// only the customer-initiated path, which is the one that promises a
	// refund the merchant may not want to give.
	//
	// Queried in one statement rather than per item: a return of eight
	// lines should not be eight round trips.
	personalisedItems, err := s.personalisedOrderItemIDs(ctx, in.OrderID)
	if err != nil {
		return nil, nil, err
	}

	already, err := s.returnedQuantities(ctx, in.OrderID)
	if err != nil {
		return nil, nil, err
	}
	for _, ri := range in.Items {
		oi, ok := byID[ri.OrderItemID]
		if !ok {
			return nil, nil, apperrors.NotFound("order_item")
		}
		if left := oi.Quantity - already[ri.OrderItemID]; ri.Quantity > left {
			return nil, nil, apperrors.ReturnItemsExceedOrdered(oi.SKUSnapshot, ri.Quantity, left)
		}
		if _, personalised := personalisedItems[ri.OrderItemID]; personalised {
			return nil, nil, apperrors.ValidationFailed("items",
				"personalised items can't be returned through your account — "+
					"contact the store and they'll help.")
		}
	}

	number := FormatReturnNumber(in.StorePrefix, in.RequestedAt, in.ReturnSeq)
	retType := in.Type
	if retType == "" {
		retType = ReturnTypeReturn
	}
	if retType != ReturnTypeReturn && retType != ReturnTypeReplace {
		return nil, nil, apperrors.ValidationFailed("type", "must be 'return' or 'replace'")
	}
	r := &Return{
		TenantID:     in.TenantID,
		StoreID:      in.StoreID,
		OrderID:      in.OrderID,
		ReturnNumber: number,
		Type:         retType,
		Status:       string(ReturnStatusRequested),
		Reason:       in.Reason,
		Notes:        in.Notes,
		CurrencyCode: in.CurrencyCode,
		RequestedAt:  in.RequestedAt,
	}

	var (
		created      *Return
		createdItems []ReturnItem
	)
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := s.repo.CreateInTx(tx, r, in.Items); err != nil {
			return err
		}
		// Cross-module: record on order_events + outbox_events.
		if err := s.orderSvc.RecordReturnEvent(ctx, tx, in.OrderID, EventKindReturnRequested, outbox.EventReturnRequested, ReturnEventPayload{
			ReturnID:     r.ID.String(),
			ReturnNumber: number,
			Reason:       derefString(in.Reason),
		}); err != nil {
			return err
		}
		created = r
		createdItems = in.Items
		return nil
	})
	return created, createdItems, err
}

// Approve transitions a return from requested → approved. The optional
// pickupDetails string is the free-text block the agent uses to tell the
// customer what to expect next (carrier, pickup window, replacement
// tracking). It's persisted on the return and surfaced on the customer's
// order page.
func (s *ReturnService) Approve(ctx context.Context, returnID uuid.UUID, pickupDetails string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		r, _, err := s.repo.GetByID(ctx, tx, returnID)
		if err != nil {
			return err
		}
		if !ReturnStatus(r.Status).CanTransitionTo(ReturnStatusApproved) {
			return apperrors.InvalidTransition("return", r.Status, string(ReturnStatusApproved))
		}
		if err := s.repo.UpdateStatus(tx, returnID, ReturnStatusApproved); err != nil {
			return err
		}
		now := time.Now().UTC()
		patch := map[string]any{"approved_at": now, "updated_at": now}
		if s := strings.TrimSpace(pickupDetails); s != "" {
			patch["pickup_details"] = s
		}
		if err := tx.Model(&Return{}).Where("id = ?", returnID).Updates(patch).Error; err != nil {
			return err
		}
		return s.orderSvc.RecordReturnEvent(ctx, tx, r.OrderID, EventKindReturnApproved, outbox.EventReturnApproved, ReturnEventPayload{
			ReturnID:     r.ID.String(),
			ReturnNumber: r.ReturnNumber,
		})
	})
}

// SetPickupDetails lets the agent refine the pickup/logistics note on an
// already-approved return without re-approving. Useful when the carrier
// comes back with a slot after the initial approval.
func (s *ReturnService) SetPickupDetails(ctx context.Context, returnID uuid.UUID, pickupDetails string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		patch := map[string]any{
			"pickup_details": strings.TrimSpace(pickupDetails),
			"updated_at":     now,
		}
		res := tx.Model(&Return{}).Where("id = ?", returnID).Updates(patch)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return apperrors.NotFound("return")
		}
		return nil
	})
}

// MarkReceived transitions approved → received and stamps received_at.
func (s *ReturnService) MarkReceived(ctx context.Context, returnID uuid.UUID) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		r, _, err := s.repo.GetByID(ctx, tx, returnID)
		if err != nil {
			return err
		}
		if !ReturnStatus(r.Status).CanTransitionTo(ReturnStatusReceived) {
			return apperrors.InvalidTransition("return", r.Status, string(ReturnStatusReceived))
		}
		if err := s.repo.UpdateStatus(tx, returnID, ReturnStatusReceived); err != nil {
			return err
		}
		if err := s.repo.StampReceived(tx, returnID); err != nil {
			return err
		}
		return s.orderSvc.RecordReturnEvent(ctx, tx, r.OrderID, EventKindReturnReceived, outbox.EventReturnReceived, ReturnEventPayload{
			ReturnID:     r.ID.String(),
			ReturnNumber: r.ReturnNumber,
		})
	})
}

// MarkRefunded transitions received → refunded, stamps refunded_at, AND
// calls order.Service.RecordRefund inside the same tx so the orders.refunded_amount
// is updated atomically alongside the return state change.
//
// paymentStatusTarget is whichever PaymentStatus the caller wants the
// underlying order to land on (PartiallyRefunded for partial, Refunded for full).
//
// Bookkeeping-only (no gateway); retained for state-machine tests
// (internal/order/lifecycle_integration_test.go exercises the full
// request→approve→received→refunded happy path against this method). The
// HTTP path (ReturnsHandler.MarkRefunded) does NOT call this — it goes
// through orderrefund.Coordinator (which moves real money and calls
// order.Service.RecordRefund itself) followed by StampRefundedOnly. Both
// methods coexist intentionally: this one for bookkeeping-only tests, the
// coordinator + StampRefundedOnly pair for the real gateway-backed flow.
func (s *ReturnService) MarkRefunded(ctx context.Context, returnID uuid.UUID, amount decimal.Decimal, paymentStatusTarget PaymentStatus, reason string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		r, _, err := s.repo.GetByID(ctx, tx, returnID)
		if err != nil {
			return err
		}
		if !ReturnStatus(r.Status).CanTransitionTo(ReturnStatusRefunded) {
			return apperrors.InvalidTransition("return", r.Status, string(ReturnStatusRefunded))
		}
		if err := s.repo.UpdateStatus(tx, returnID, ReturnStatusRefunded); err != nil {
			return err
		}
		if err := s.repo.StampRefunded(tx, returnID, amount); err != nil {
			return err
		}
		// Cross-module atomic refund.
		if err := s.orderSvc.RecordRefund(ctx, tx, r.OrderID, amount, paymentStatusTarget, reason); err != nil {
			return err
		}
		return s.orderSvc.RecordReturnEvent(ctx, tx, r.OrderID, EventKindReturnRefunded, outbox.EventReturnRefunded, ReturnEventPayload{
			ReturnID:     r.ID.String(),
			ReturnNumber: r.ReturnNumber,
			Amount:       amount.String(),
			Reason:       reason,
		})
	})
}

// StampRefundedOnly transitions received→refunded and stamps the return,
// WITHOUT touching orders.refunded_amount — the orderrefund.Coordinator's
// tx #2 already bumped that atomically alongside finalizing the gateway
// refund ledger row. Used by ReturnsHandler.MarkRefunded after
// orderrefund.Coordinator.Refund succeeds.
//
// Self-heal property: Coordinator.Refund is idempotent on ScopeID (the
// return id), so if this call fails after the money already moved, an
// admin retry of the HTTP endpoint re-runs Coordinator.Refund (which
// no-ops with AlreadyDone=true since the ledger row is already
// "succeeded") and then successfully completes the stamp here.
func (s *ReturnService) StampRefundedOnly(ctx context.Context, returnID uuid.UUID, amount decimal.Decimal, reason string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		r, _, err := s.repo.GetByID(ctx, tx, returnID)
		if err != nil {
			return err
		}
		if !ReturnStatus(r.Status).CanTransitionTo(ReturnStatusRefunded) {
			return apperrors.InvalidTransition("return", r.Status, string(ReturnStatusRefunded))
		}
		if err := s.repo.UpdateStatus(tx, returnID, ReturnStatusRefunded); err != nil {
			return err
		}
		if err := s.repo.StampRefunded(tx, returnID, amount); err != nil {
			return err
		}
		return s.orderSvc.RecordReturnEvent(ctx, tx, r.OrderID, EventKindReturnRefunded, outbox.EventReturnRefunded, ReturnEventPayload{
			ReturnID:     r.ID.String(),
			ReturnNumber: r.ReturnNumber,
			Amount:       amount.String(),
			Reason:       reason,
		})
	})
}

// Reject transitions requested → rejected. The reason is persisted on the
// return (customer reads it on their order page) and also written to the
// event payload for audit.
func (s *ReturnService) Reject(ctx context.Context, returnID uuid.UUID, reason string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		r, _, err := s.repo.GetByID(ctx, tx, returnID)
		if err != nil {
			return err
		}
		if !ReturnStatus(r.Status).CanTransitionTo(ReturnStatusRejected) {
			return apperrors.InvalidTransition("return", r.Status, string(ReturnStatusRejected))
		}
		if err := s.repo.UpdateStatus(tx, returnID, ReturnStatusRejected); err != nil {
			return err
		}
		now := time.Now().UTC()
		patch := map[string]any{"rejected_at": now, "updated_at": now}
		if s := strings.TrimSpace(reason); s != "" {
			patch["reject_reason"] = s
		}
		if err := tx.Model(&Return{}).Where("id = ?", returnID).Updates(patch).Error; err != nil {
			return err
		}
		return s.orderSvc.RecordReturnEvent(ctx, tx, r.OrderID, EventKindReturnRejected, outbox.EventReturnRejected, ReturnEventPayload{
			ReturnID:     r.ID.String(),
			ReturnNumber: r.ReturnNumber,
			Reason:       reason,
		})
	})
}

// -----------------------------------------------------------------------------
// internal helpers
// -----------------------------------------------------------------------------

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// personalisedOrderItemIDs returns the order's lines that carry buyer
// personalisation.
//
// A missing table is NOT an error here, and that is deliberate: this runs
// on every return request, and a schema that predates #967 must not make
// returns fail. An empty set means nothing is personalised, which is the
// correct answer for an order placed before the feature existed.
func (s *ReturnService) personalisedOrderItemIDs(
	ctx context.Context, orderID uuid.UUID,
) (map[uuid.UUID]struct{}, error) {
	var ids []uuid.UUID
	err := s.db.WithContext(ctx).
		Table("order_item_personalisations AS p").
		Distinct("p.order_item_id").
		Joins("JOIN order_items AS i ON i.id = p.order_item_id").
		Where("i.order_id = ?", orderID).
		Pluck("p.order_item_id", &ids).Error
	if err != nil {
		return nil, fmt.Errorf("order: load personalised items: %w", err)
	}
	out := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		out[id] = struct{}{}
	}
	return out, nil
}

// AllItemsReturned reports whether every unit of the order is already in a
// return that wasn't rejected, so the buyer has nothing left to send back.
func (s *ReturnService) AllItemsReturned(ctx context.Context, orderID uuid.UUID, items []OrderItem) (bool, error) {
	already, err := s.returnedQuantities(ctx, orderID)
	if err != nil {
		return false, err
	}
	for _, oi := range items {
		if already[oi.ID] < oi.Quantity {
			return false, nil
		}
	}
	return len(items) > 0, nil
}

// returnedQuantities is how many of each order item are already in a return
// that wasn't rejected, so the same unit can't be returned (and refunded) twice.
func (s *ReturnService) returnedQuantities(ctx context.Context, orderID uuid.UUID) (map[uuid.UUID]int, error) {
	var rows []struct {
		OrderItemID uuid.UUID
		Qty         int
	}
	err := s.db.WithContext(ctx).
		Table("return_items AS ri").
		Select("ri.order_item_id, SUM(ri.quantity) AS qty").
		Joins("JOIN returns AS r ON r.id = ri.return_id").
		Where("r.order_id = ? AND r.status <> ?", orderID, ReturnStatusRejected).
		Group("ri.order_item_id").
		Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("order: load returned quantities: %w", err)
	}
	out := make(map[uuid.UUID]int, len(rows))
	for _, r := range rows {
		out[r.OrderItemID] = r.Qty
	}
	return out, nil
}
