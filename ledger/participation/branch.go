package participation

import (
	"errors"
	"slices"

	"github.com/lunfardo314/proxima/ledger/base"
)

// BonusCurve uses integer motes and a bounded inverse count. The parameters
// belong to the consensus rules in a deployed version.
type BonusCurve struct {
	NumeratorMotes uint64
	MinMotes       uint64
	MaxMotes       uint64
}

func (curve BonusCurve) Amount(parentCount int) (uint64, error) {
	if curve.NumeratorMotes == 0 || curve.MaxMotes == 0 || curve.MinMotes > curve.MaxMotes {
		return 0, errors.New("invalid participation bonus parameters")
	}
	if parentCount < 0 || parentCount > Limit {
		return 0, errors.New("invalid parent participation count")
	}
	bonus := curve.NumeratorMotes / uint64(max(1, parentCount))
	return min(curve.MaxMotes, max(curve.MinMotes, bonus)), nil
}

// Branch returns the dictionary for the next window and the bonus due at this
// boundary. The new window starts empty. The branch issuer's activity in the
// closing window is counted through its preceding milestones.
func (d *Dictionary) Branch(dependencies []Summary, curve BonusCurve) ([]base.ChainID, uint64, error) {
	bonus, err := curve.Amount(len(d.ids))
	if err != nil {
		return nil, 0, err
	}
	nextDictionary, err := d.merge(dependencies, nil)
	return nextDictionary, bonus, err
}

// ValidateBranch compares the output dictionary and actual bonus with the
// expected effects. A caller supplies the branch bonus component in motes.
func (d *Dictionary) ValidateBranch(dependencies []Summary, curve BonusCurve, declaredDictionary []base.ChainID, paidBonus uint64) error {
	expected, bonus, err := d.Branch(dependencies, curve)
	if err != nil {
		return err
	}
	if !slices.Equal(expected, declaredDictionary) || paidBonus != bonus {
		return errors.New("branch participation dictionary or bonus mismatch")
	}
	return nil
}
