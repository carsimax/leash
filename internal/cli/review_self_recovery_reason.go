package cli

import "github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"

// reviewSelfRecoveryShape names why a recovery minted its own inputs. The
// set is closed: only the constants below map to a reason.
type reviewSelfRecoveryShape string

const (
	reviewSelfRecoveryShapeRecoverInvalidated             reviewSelfRecoveryShape = "recover_invalidated"
	reviewSelfRecoveryShapeRecoverCorrectionRequired      reviewSelfRecoveryShape = "recover_correction_required"
	reviewSelfRecoveryShapeRecoverApproved                reviewSelfRecoveryShape = "recover_approved"
	reviewSelfRecoveryShapeRecoverEscalatedChangedTarget  reviewSelfRecoveryShape = "recover_escalated_changed_target"
	reviewSelfRecoveryShapeRecoverEscalatedAccountingOnly reviewSelfRecoveryShape = "recover_escalated_accounting_only"
)

// reviewSelfRecoveryReason is the fixed audit reason of a shape; an unknown
// shape has none.
func reviewSelfRecoveryReason(shape reviewSelfRecoveryShape) string {
	switch shape {
	case reviewSelfRecoveryShapeRecoverInvalidated:
		return "self-recovery: invalidated authority, fresh successor lineage required"
	case reviewSelfRecoveryShapeRecoverCorrectionRequired:
		return "self-recovery: correction-required authority, recover action available"
	case reviewSelfRecoveryShapeRecoverApproved:
		return "self-recovery: approved authority, recover action available"
	case reviewSelfRecoveryShapeRecoverEscalatedChangedTarget:
		return "self-recovery: escalated authority, target changed"
	case reviewSelfRecoveryShapeRecoverEscalatedAccountingOnly:
		return "self-recovery: escalated authority, accounting-only budget crossing"
	}
	return ""
}

// reviewSelfRecoveryShapeForRecover derives the shape for a predecessor whose
// state lets recovery mint its own inputs.
func reviewSelfRecoveryShapeForRecover(predecessor reviewtransaction.State, targetChanged bool) (reviewSelfRecoveryShape, bool) {
	if len(reviewtransaction.RecoverySelfDerivedInputs(predecessor)) == 0 {
		return "", false
	}
	switch predecessor {
	case reviewtransaction.StateInvalidated:
		return reviewSelfRecoveryShapeRecoverInvalidated, true
	case reviewtransaction.StateCorrectionRequired:
		return reviewSelfRecoveryShapeRecoverCorrectionRequired, true
	case reviewtransaction.StateApproved:
		return reviewSelfRecoveryShapeRecoverApproved, true
	case reviewtransaction.StateEscalated:
		if targetChanged {
			return reviewSelfRecoveryShapeRecoverEscalatedChangedTarget, true
		}
		return reviewSelfRecoveryShapeRecoverEscalatedAccountingOnly, true
	}
	return "", false
}
