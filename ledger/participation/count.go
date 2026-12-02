// Package participation implements the review prototype for a bounded,
// branch-scoped sequencer count.
package participation

import (
	"bytes"
	"errors"
	"fmt"
	"math/bits"
	"slices"

	"github.com/lunfardo314/proxima/ledger/base"
)

const (
	Limit       = 128
	BitmapBytes = Limit / 8
)

// Summary identifies the parent branch whose dictionary encodes Payload.
// Payload contains a bitmap followed by sorted, distinct full chain IDs.
type Summary struct {
	Scope   base.TransactionID
	Payload []byte
}

// Dictionary is derived from the validated branch that opens this window.
type Dictionary struct {
	scope base.TransactionID
	ids   []base.ChainID
	index map[base.ChainID]int
}

func NewDictionary(scope base.TransactionID, ids []base.ChainID) (*Dictionary, error) {
	if len(ids) > Limit || !canonical(ids) {
		return nil, errors.New("invalid participation dictionary")
	}
	d := &Dictionary{scope: scope, ids: slices.Clone(ids), index: make(map[base.ChainID]int, len(ids))}
	for i, id := range d.ids {
		d.index[id] = i
	}
	return d, nil
}

// Milestone derives the output summary from direct dependencies and the
// issuer's ledger-derived chain ID.
func (d *Dictionary) Milestone(issuer base.ChainID, dependencies []Summary) (Summary, error) {
	if issuer == (base.ChainID{}) {
		return Summary{}, errors.New("missing issuing chain ID")
	}
	ids, err := d.merge(dependencies, &issuer)
	if err != nil {
		return Summary{}, err
	}
	return Summary{Scope: d.scope, Payload: d.encode(ids)}, nil
}

// ValidateMilestone checks the producer's output against the local merge.
func (d *Dictionary) ValidateMilestone(issuer base.ChainID, dependencies []Summary, declared Summary) error {
	expected, err := d.Milestone(issuer, dependencies)
	if err != nil {
		return err
	}
	if expected.Scope != declared.Scope || !bytes.Equal(expected.Payload, declared.Payload) {
		return errors.New("milestone participation summary mismatch")
	}
	return nil
}

func (d *Dictionary) merge(dependencies []Summary, issuer *base.ChainID) ([]base.ChainID, error) {
	var known [BitmapBytes]byte
	extras := make(map[base.ChainID]struct{})
	for _, dependency := range dependencies {
		if dependency.Scope != d.scope {
			// Other branch scopes do not contribute to this count.
			continue
		}
		bitmap, literals, err := d.decode(dependency.Payload)
		if err != nil {
			return nil, err
		}
		for i := range known {
			known[i] |= bitmap[i]
		}
		for _, id := range literals {
			extras[id] = struct{}{}
		}
	}
	if issuer != nil {
		if i, ok := d.index[*issuer]; ok {
			known[i/8] |= 1 << (i % 8)
		} else {
			extras[*issuer] = struct{}{}
		}
	}

	ids := make([]base.ChainID, 0, len(d.ids)+len(extras))
	for i, id := range d.ids {
		if known[i/8]&(1<<(i%8)) != 0 {
			ids = append(ids, id)
		}
	}
	for id := range extras {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, compareID)
	return ids[:min(len(ids), Limit)], nil
}

func (d *Dictionary) encode(ids []base.ChainID) []byte {
	payload := make([]byte, BitmapBytes)
	for _, id := range ids {
		if i, ok := d.index[id]; ok {
			payload[i/8] |= 1 << (i % 8)
		} else {
			payload = append(payload, id[:]...)
		}
	}
	return payload
}

func (d *Dictionary) decode(payload []byte) ([]byte, []base.ChainID, error) {
	if len(payload) < BitmapBytes || len(payload) > BitmapBytes+Limit*base.ChainIDLength ||
		(len(payload)-BitmapBytes)%base.ChainIDLength != 0 {
		return nil, nil, errors.New("invalid participation summary size")
	}
	bitmap := payload[:BitmapBytes]
	for i := len(d.ids); i < Limit; i++ {
		if bitmap[i/8]&(1<<(i%8)) != 0 {
			return nil, nil, errors.New("participation bit outside dictionary")
		}
	}
	count := 0
	for _, b := range bitmap {
		count += bits.OnesCount8(b)
	}
	literalCount := (len(payload) - BitmapBytes) / base.ChainIDLength
	if count+literalCount > Limit {
		return nil, nil, errors.New("participation set exceeds cap")
	}
	literals := make([]base.ChainID, literalCount)
	for i := range literals {
		offset := BitmapBytes + i*base.ChainIDLength
		copy(literals[i][:], payload[offset:offset+base.ChainIDLength])
		if _, ok := d.index[literals[i]]; ok {
			return nil, nil, fmt.Errorf("participation literal %d must use its dictionary bit", i)
		}
	}
	if !canonical(literals) {
		return nil, nil, errors.New("noncanonical participation literals")
	}
	return bitmap, literals, nil
}

func compareID(a, b base.ChainID) int {
	return bytes.Compare(a[:], b[:])
}

func canonical(ids []base.ChainID) bool {
	for i, id := range ids {
		if id == (base.ChainID{}) || (i > 0 && compareID(ids[i-1], id) >= 0) {
			return false
		}
	}
	return true
}
