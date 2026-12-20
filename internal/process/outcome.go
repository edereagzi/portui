package process

// OutcomeKind is how a kill ended.
type OutcomeKind uint8

const (
	// OutcomeKilled means the Owner Process was signaled and is gone.
	OutcomeKilled OutcomeKind = iota + 1
	// OutcomeAlreadyGone means the Owner Process no longer existed when
	// portui went to signal it; nothing was killed.
	OutcomeAlreadyGone
	// OutcomePermissionDenied means the OS refused portui access to the
	// Owner Process.
	OutcomePermissionDenied
	// OutcomeRefused means portui declined to kill the Owner Process; see
	// Outcome.Reason. No signal was sent.
	OutcomeRefused
	// OutcomeFailed means the kill failed for any other reason; see
	// Outcome.Err.
	OutcomeFailed
)

// RefusalReason says why portui refused to kill an Owner Process.
type RefusalReason uint8

const (
	// RefusedAncestor: the Owner Process is one of portui's own ancestors.
	RefusedAncestor RefusalReason = iota + 1
	// RefusedDockerDesktop: the Owner Process is Docker Desktop's backend.
	RefusedDockerDesktop
	// RefusedDockerForwarder: the Owner Process is Docker's port forwarder.
	RefusedDockerForwarder
	// RefusedIdentityUnverifiable: portui couldn't read the Owner Process's
	// start time, so it can't be sure the PID still belongs to it.
	RefusedIdentityUnverifiable
	// RefusedSystemProcess: the Owner Process is the Windows system process.
	RefusedSystemProcess
)

// String explains the refusal in words a user can act on.
func (r RefusalReason) String() string {
	switch r {
	case RefusedAncestor:
		return "portui is running inside it"
	case RefusedDockerDesktop:
		return "it would stop Docker Desktop and every container"
	case RefusedDockerForwarder:
		return "the container would keep running but this port would stop forwarding"
	case RefusedIdentityUnverifiable:
		return "its identity can't be verified"
	case RefusedSystemProcess:
		return "it is the Windows system process"
	default:
		return "it is protected"
	}
}

// Outcome is how one kill ended: exactly one of killed, already gone,
// permission denied, refused or failed. Build one with Killed, AlreadyGone,
// PermissionDenied, Refused or Failed.
type Outcome struct {
	Kind OutcomeKind
	// PIDReused is set on OutcomeAlreadyGone when the PID now belongs to
	// another process.
	PIDReused bool
	// Reason is set on OutcomeRefused.
	Reason RefusalReason
	// Err is the OS error behind OutcomePermissionDenied and OutcomeFailed.
	Err error
}

// Killed is the outcome of a kill that ended the Owner Process.
func Killed() Outcome { return Outcome{Kind: OutcomeKilled} }

// AlreadyGone is the outcome of a kill whose Owner Process no longer existed;
// pidReused says the PID now belongs to another process.
func AlreadyGone(pidReused bool) Outcome {
	return Outcome{Kind: OutcomeAlreadyGone, PIDReused: pidReused}
}

// PermissionDenied is the outcome of a kill the OS refused, with its error.
func PermissionDenied(err error) Outcome {
	return Outcome{Kind: OutcomePermissionDenied, Err: err}
}

// Refused is the outcome of a kill portui declined to attempt.
func Refused(reason RefusalReason) Outcome {
	return Outcome{Kind: OutcomeRefused, Reason: reason}
}

// Failed is the outcome of a kill that failed for any other reason.
func Failed(err error) Outcome { return Outcome{Kind: OutcomeFailed, Err: err} }
