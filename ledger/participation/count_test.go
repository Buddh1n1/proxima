package participation

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"

	"github.com/lunfardo314/proxima/ledger/base"
)

func chain(n uint16) (id base.ChainID) {
	binary.BigEndian.PutUint16(id[len(id)-2:], n)
	return
}

func chainRange(first, last uint16) []base.ChainID {
	ids := make([]base.ChainID, 0, last-first+1)
	for n := first; n <= last; n++ {
		ids = append(ids, chain(n))
	}
	return ids
}

func dictionary(t *testing.T, scope base.TransactionID, ids []base.ChainID) *Dictionary {
	t.Helper()
	d, err := NewDictionary(scope, ids)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func milestone(t *testing.T, d *Dictionary, issuer uint16, dependencies ...Summary) Summary {
	t.Helper()
	result, err := d.Milestone(chain(issuer), dependencies)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestMilestoneMergesBitmapAndUnknownChains(t *testing.T) {
	d := dictionary(t, base.TransactionID{1}, []base.ChainID{chain(1), chain(2), chain(3)})
	prev := milestone(t, d, 2, milestone(t, d, 1))
	endorse := milestone(t, d, 4, milestone(t, d, 2), milestone(t, d, 3))
	result := milestone(t, d, 5, prev, endorse, endorse)
	if result.Payload[0] != 0b111 || len(result.Payload) != BitmapBytes+2*base.ChainIDLength {
		t.Fatalf("unexpected merged encoding %x", result.Payload)
	}
	if err := d.ValidateMilestone(chain(5), []Summary{prev, endorse}, result); err != nil {
		t.Fatal(err)
	}
	dropped := result
	dropped.Payload = bytes.Clone(result.Payload)
	dropped.Payload[0] &^= 1
	if err := d.ValidateMilestone(chain(5), []Summary{prev, endorse}, dropped); err == nil {
		t.Fatal("accepted a summary missing a dependency")
	}
}

func TestCapAndDictionaryRotateWithoutImportingOldBits(t *testing.T) {
	d := dictionary(t, base.TransactionID{1}, chainRange(1, 128))
	stale := dictionary(t, base.TransactionID{2}, chainRange(1, 128))
	summaries := []Summary{
		{Scope: d.scope, Payload: d.encode(chainRange(2, 129))},
		{Scope: d.scope, Payload: d.encode(chainRange(129, 256))},
		milestone(t, stale, 1),
	}
	curve := BonusCurve{75_000_000, 600_000, 2_000_000}
	next, bonus, err := d.Branch(summaries, curve)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(next, chainRange(2, 129)) || bonus != 600_000 {
		t.Fatalf("unexpected next dictionary or payout, size %d, bonus %d", len(next), bonus)
	}
	if err := d.ValidateBranch(summaries, curve, next, bonus); err != nil {
		t.Fatal(err)
	}
	rotated := dictionary(t, base.TransactionID{3}, next)
	if result := milestone(t, rotated, 258, summaries...); len(result.Payload) != BitmapBytes+base.ChainIDLength {
		t.Fatal("old window's participation leaked into the next window")
	}
}

func TestRejectMalformedSummary(t *testing.T) {
	d := dictionary(t, base.TransactionID{1}, []base.ChainID{chain(1)})
	known := chain(1)
	repeat := chain(2)
	duplicate := append(append(make([]byte, BitmapBytes), repeat[:]...), repeat[:]...)
	outsideDictionary := make([]byte, BitmapBytes)
	outsideDictionary[0] = 2
	for _, invalid := range [][]byte{
		nil,
		outsideDictionary,
		append(make([]byte, BitmapBytes), known[:]...),
		duplicate,
	} {
		_, err := d.Milestone(chain(3), []Summary{{Scope: d.scope, Payload: invalid}})
		if err == nil {
			t.Fatalf("accepted malformed encoding %x", invalid)
		}
	}
}

func TestBonusUsesParentCount(t *testing.T) {
	curve := BonusCurve{75_000_000, 600_000, 2_000_000}
	for _, tc := range []struct {
		count int
		bonus uint64
	}{
		{0, 2_000_000}, {30, 2_000_000}, {50, 1_500_000},
		{75, 1_000_000}, {100, 750_000}, {128, 600_000},
	} {
		got, err := curve.Amount(tc.count)
		if err != nil || got != tc.bonus {
			t.Fatalf("N=%d: bonus %d, err %v, want %d", tc.count, got, err, tc.bonus)
		}
	}
	d := dictionary(t, base.TransactionID{1}, chainRange(1, 75))
	oneChain := milestone(t, d, 1)
	next, payout, err := d.Branch([]Summary{oneChain}, curve)
	if err != nil || len(next) != 1 || payout != 1_000_000 {
		t.Fatalf("closing count changed the same branch's payout: size %d, bonus %d, err %v", len(next), payout, err)
	}
	if err := d.ValidateBranch([]Summary{oneChain}, curve, next, payout+1); err == nil {
		t.Fatal("accepted a different payout")
	}
}
