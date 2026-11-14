package initialization

import (
	"encoding/json"
	"fmt"

	"github.com/dominikbraun/openlune/internal/state"
)

type AttemptStatus string

const (
	Started   AttemptStatus = "started"
	Failed    AttemptStatus = "failed"
	Succeeded AttemptStatus = "succeeded"
)

// Attempt describes the latest initialization run for one server, independently
// of client selection. Started must be saved before execution. Only a successful
// exit and successful attempt publication may replace it with Succeeded. A saved
// Started attempt is treated as interrupted. Earlier successes are not retained
// for reuse. Versions 1 and 2 retain their historical identities. Compatible
// successful matches can be upgraded without executing again.
type Attempt struct {
	FormatVersion int           `json:"version"`
	ServerID      string        `json:"serverID"`
	InputDigest   string        `json:"inputDigest"`
	Status        AttemptStatus `json:"status"`
}

// AttemptPath returns the repository-relative path for a saved attempt.
// A declaration with no saved attempt is fresh. A directory or initializer output
// does not count as a saved attempt.
func AttemptPath(serverID string) (string, error) {
	if !validServerID(serverID) {
		return "", fmt.Errorf("invalid initialization server ID %q", serverID)
	}

	return ".openlune/initialization/" + serverID + ".json", nil
}

// NewAttempt copies the input identity into an unpersisted Started attempt.
// Creating or encoding this value does not record an attempt on disk.
func NewAttempt(inputs Inputs) (Attempt, error) {
	digest, err := inputs.Digest()
	if err != nil {
		return Attempt{}, err
	}

	return Attempt{
		FormatVersion: 3,
		ServerID:      inputs.ServerID,
		InputDigest:   digest,
		Status:        Started,
	}, nil
}

func (attempt Attempt) Validate() error {
	if (attempt.FormatVersion != 1 && attempt.FormatVersion != 2 && attempt.FormatVersion != 3) || !validServerID(attempt.ServerID) || !validDigest(attempt.InputDigest) {
		return fmt.Errorf("invalid initialization attempt version, server ID or input digest; inspect local initialization state")
	}

	switch attempt.Status {
	case Started, Failed, Succeeded:
		return nil
	default:
		return fmt.Errorf("invalid initialization attempt status %q; inspect local initialization state", attempt.Status)
	}
}

func (attempt Attempt) Encode() ([]byte, error) {
	if err := attempt.Validate(); err != nil {
		return nil, err
	}

	return json.MarshalIndent(attempt, "", "  ")
}

func DecodeAttempt(content []byte) (Attempt, error) {
	var attempt Attempt

	if err := state.DecodeJSON(content, &attempt); err != nil {
		return Attempt{}, fmt.Errorf("decode initialization attempt: %w", err)
	}

	if err := attempt.Validate(); err != nil {
		return Attempt{}, err
	}

	return attempt, nil
}

type Requirement string

const (
	Fresh         Requirement = "fresh"
	Unchanged     Requirement = "unchanged success"
	RerunRequired Requirement = "rerun required"
	RetryRequired Requirement = "retry required"
)

// Assess compares inputs with the latest attempt without changing either value.
// Nil means no attempt was recorded. Invalid records fail instead of becoming
// fresh work. Failure or interruption requires retry even when inputs changed.
// Legacy successes require a historical digest match. Reconstructed saved inputs
// may prove that only shadowed declarations changed. Approved reuse upgrades
// the record.
func Assess(inputs Inputs, previous *Attempt) (Requirement, error) {
	digest, err := inputs.Digest()
	if err != nil {
		return "", err
	}

	if previous == nil {
		return Fresh, nil
	}

	if err := previous.Validate(); err != nil {
		return "", fmt.Errorf("MCP server %s: %w", inputs.ServerID, err)
	}

	if previous.ServerID != inputs.ServerID {
		return "", fmt.Errorf("MCP server %s attempt belongs to server %s", inputs.ServerID, previous.ServerID)
	}

	if previous.Status != Succeeded {
		return RetryRequired, nil
	}

	if previous.FormatVersion < 3 {
		matched, err := matchesHistoricalInputs(inputs, *previous)
		if err != nil {
			return "", err
		}

		if !matched && inputs.PreviousInputs != nil {
			oldDigest, err := inputs.PreviousInputs.Digest()
			if err != nil {
				return "", err
			}

			if oldDigest == digest {
				matched, err = matchesHistoricalInputs(*inputs.PreviousInputs, *previous)
				if err != nil {
					return "", err
				}
			}
		}

		if matched {
			return Unchanged, nil
		}

		return RerunRequired, nil
	}

	if previous.InputDigest != digest {
		return RerunRequired, nil
	}

	return Unchanged, nil
}

// matchesHistoricalInputs preserves the original digest codecs. Production
// managed previews before version 3 omitted ServerEnvironment, even though the
// general version-2 codec supported it. Check that historical context separately.
func matchesHistoricalInputs(inputs Inputs, previous Attempt) (bool, error) {
	if previous.FormatVersion == 1 {
		digest, err := inputs.legacyDigest()

		return digest == previous.InputDigest, err
	}

	digest, err := inputs.versionTwoDigest()
	if err != nil || digest == previous.InputDigest || inputs.InstallationID == "" {
		return digest == previous.InputDigest, err
	}

	inputs.ServerEnvironment = nil
	digest, err = inputs.versionTwoDigest()

	return digest == previous.InputDigest, err
}

// Decision is an explicit per-server choice in addition to normal apply approval.
// Retry corresponds to --retry-init <id>; Rerun to --rerun-init <id>.
type Decision string

const (
	NoDecision Decision = ""
	Retry      Decision = "retry"
	Rerun      Decision = "rerun"
)

type Action string

const (
	Run   Action = "run"
	Reuse Action = "reuse"
)

// Authorize selects an action after a valid assessment. Ordinary apply approval
// does not authorize retry or rerun. A rerun may also deliberately repeat an
// unchanged success. Irrelevant or unknown decisions fail rather than do nothing.
func (requirement Requirement) Authorize(decision Decision) (Action, error) {
	switch {
	case requirement == Fresh && decision == NoDecision:
		return Run, nil
	case requirement == Unchanged && decision == NoDecision:
		return Reuse, nil
	case (requirement == Unchanged || requirement == RerunRequired) && decision == Rerun:
		return Run, nil
	case requirement == RetryRequired && decision == Retry:
		return Run, nil
	default:
		return "", fmt.Errorf("initialization %s does not allow decision %q; changed successful inputs require --rerun-init <server>, failed or interrupted attempts require --retry-init <server>", requirement, decision)
	}
}
