# Ledger-validated participation count and adaptive branch bonus

**Review prototype.** This package models the validation rule with native Proxima
IDs. It has no call site in the active validation path and sets no activation
slot or consensus parameters.

## Proposed rules

Replace the efficiency curve with linear lottery weight `g(x) = x`, where
`x` is the lottery capital after the existing capital checks. Keep the
Nxt-style draw and use that same linear weight for eligibility and ranking.
Replace the fixed bonus with a bounded inverse function of the count committed
by the parent branch. The prototype implements the count and payout functions.
The lottery change is part of the proposal and has no implementation in this
draft.

## What this demonstrates

A spending input and an endorsement are both explicit transaction dependencies.
At attachment the node already resolves them. The proposed validation context
also exposes the sequencer output of each directly endorsed milestone. The
reference adapter in `core/vertex/participation_review.go` retrieves that output
from the resolved transaction. Output bytes supplied by the proposer alone
cannot attest to an endorsement. Each dependency's summary is subject to the
same rule when that dependency is validated.

The consumed parent branch identifies the window and provides a sorted
dictionary of at most 128 chain IDs. A milestone carries that scope and a
16-byte bitmap, followed by full 24-byte IDs for chains absent from the
dictionary. An ID in the dictionary uses its assigned bit. Unused bits must be
zero and full IDs must be in canonical order and distinct. The prototype
derives the issuer's membership from the transaction's validated chain ID.

The milestone ORs its direct dependencies' bitmaps, unions their full IDs and
adds its own chain ID. It keeps the lexicographically smallest 128 IDs and
compares the result with what the producing transaction declares. Keeping the
smallest 128 commutes with union: if a child discarded an ID, that child
already retained 128 distinct smaller IDs. The count is exact below 128 and
saturates at 128. No lookup of all chains or extra walk of the past cone is
needed for the merge. The node still performs its usual attachment checks.

For 80 known IDs a milestone carries 16 bytes instead of 1,920 bytes, before
scope and framing. Two new IDs increase this to 64 bytes. The parent publishes
the dictionary once. In the worst case every entry is a full ID, so a summary
is at most 3,088 bytes before scope and framing.

## Branch transition and bonus

Branch B merges the summaries scoped to its consumed parent A. B commits the
result as the dictionary for the new window. The participation set in that
new window starts empty. The dictionary itself is a list of names, not an
initial set of counted participants. A branch issuer's activity in the closing
window is represented by its preceding milestones.

The count already committed by A prices B's bonus. This gives all candidates
with the same parent the same payout. The count committed by B prices the
following branch.

An endorsement whose history already reaches the branch through another path
can be removed without changing the cone or the count, provided the resulting
transaction still satisfies the existing validity rules. This is desirable
reference savings. If removing an endorsement drops a distinct chain from the
cone while preserving shared coverage, the next bonus can rise. This can
reduce redundant consolidation, but unchanged shared coverage alone does not
show that the omitted history or the lower participation count is immaterial.
Evaluate these two cases separately in a replay.

**Resulting incentive to publish milestones on time.** A chain that publishes
late gives other sequencers little time to include its milestone. Even with a
valid timestamp, its contribution may miss the support threshold. That can let
builders omit it without losing shared coverage. With a declining bonus, that
omission can raise the next branch's payout. Publishing on time gives other chains
a chance to incorporate and support the milestone, making omission less attractive
when it would reduce shared coverage. The incentive is to publish early enough
for other chains to include the contribution.

```text
bonus_motes(N) = clamp(min_motes, floor(numerator_motes / max(1, N)), max_motes)
```

For illustration, a numerator of 75 million motes and a range of 0.60–2 PROX
yield 2.00 at N=30, 1.50 at N=50, 1.00 at N=75, 0.75 at N=100 and 0.60 at
N=128. The upper cap covers a zero parent count. These values are examples.
With N equal competitors the expected bonus per chain is about bonus(N)/N,
so an inverse bonus creates approximately an inverse-square per-chain bonus
between the clamps. The design counts chain IDs, and several may belong to
one operator. Linear lottery weight removes the extra weight created by the
efficiency curve for some splits. Its use does not establish that splitting
has no benefit under other rules, such as the previous winner's sit-out.

## Decisions before activation

- The prototype counts summaries scoped to the same parent branch. Specify
  how participation propagates across plain transactions, changed baselines
  and empty slots before claiming equivalence to the full past cone.
- Reserve the output fields and choose how the validated parent dictionary
  and authenticated direct endorsement outputs are exposed to constraints.
  Use the same context in builders, validation, replay and snapshot recovery.
- Connect the expected bonus in motes to the branch's minted inflation
  check. Choose an activation policy for the first parent count.
- Apply linear weight to both eligibility and ranking.
- Measure payload size, attachment time and incentives to omit milestones
  or add identities before setting the bonus parameters. Compare bytes saved
  and distinct chains included separately from shared coverage.
