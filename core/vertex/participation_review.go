package vertex

import (
	"fmt"

	"github.com/lunfardo314/proxima/ledger"
	"github.com/lunfardo314/proxima/ledger/participation"
)

// ValidateMilestoneParticipation demonstrates the check once the caller has
// resolved the parent dictionary and provided the output-field decoder.
func (v *Vertex) ValidateMilestoneParticipation(
	dictionary *participation.Dictionary,
	read func(*ledger.OutputWithID) (participation.Summary, bool, error),
) error {
	sequencer := v.SequencerTransactionData()
	if sequencer == nil || v.IsBranchTransaction() {
		return fmt.Errorf("participation milestone validation requires a non-branch sequencer transaction")
	}
	output := v.SequencerOutput()
	declared, present, err := read(output)
	if err != nil {
		return fmt.Errorf("milestone participation output: %w", err)
	}
	if !present {
		return fmt.Errorf("milestone participation output is missing")
	}
	dependencies, err := v.ParticipationDependencies(read)
	if err != nil {
		return err
	}
	return dictionary.ValidateMilestone(sequencer.SequencerID, dependencies, declared)
}

// ParticipationDependencies shows the validation-context extension at a solid
// vertex. read decodes the chosen output field and reports whether the output
// contributes a summary. Production wiring would call this after the direct
// dependencies have been resolved and validated.
func (v *Vertex) ParticipationDependencies(
	read func(*ledger.OutputWithID) (participation.Summary, bool, error),
) ([]participation.Summary, error) {
	dependencies := make([]participation.Summary, 0, len(v.Inputs)+len(v.Endorsements))
	appendSummary := func(output *ledger.OutputWithID) error {
		summary, present, err := read(output)
		if err == nil && present {
			dependencies = append(dependencies, summary)
		}
		return err
	}
	for i := range v.Inputs {
		output := v.GetConsumedOutput(byte(i))
		if output == nil {
			return nil, fmt.Errorf("participation input %d is unavailable", i)
		}
		if err := appendSummary(&ledger.OutputWithID{ID: v.MustInputAt(byte(i)), Output: output}); err != nil {
			return nil, fmt.Errorf("participation input %d: %w", i, err)
		}
	}
	for i, endorsement := range v.Endorsements {
		if endorsement == nil || !endorsement.IsSequencerTransaction() {
			return nil, fmt.Errorf("participation endorsement %d is unavailable", i)
		}
		output := endorsement.SequencerWrappedOutput()
		if output.VID == nil {
			return nil, fmt.Errorf("participation endorsement %d has no sequencer output", i)
		}
		resolved := output.OutputWithID()
		if resolved == nil {
			return nil, fmt.Errorf("participation endorsement %d has no available output", i)
		}
		if err := appendSummary(resolved); err != nil {
			return nil, fmt.Errorf("participation endorsement %d: %w", i, err)
		}
	}
	return dependencies, nil
}
