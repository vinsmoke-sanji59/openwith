package domain

import "time"

// Outcome 是单项写入的结果，Denied/Timeout 必须与 Failed 分开。
type Outcome string

const (
	OutcomeAppliedVerified   Outcome = "applied-verified"
	OutcomeAppliedUnverified Outcome = "applied-unverified"
	OutcomeDenied            Outcome = "denied"
	OutcomeTimeout           Outcome = "timeout"
	OutcomeFailed            Outcome = "failed"
	OutcomeSkipped           Outcome = "skipped"
)

// Change 是一次期望变更。
type Change struct {
	Target Target
	Before Handler
	After  App
}

// Skip 是 Plan 阶段被排除的项。
type Skip struct {
	Target Target
	Reason string
}

// Plan 是差异计算结果。
type Plan struct {
	Changes  []Change
	Skipped  []Skip
	Warnings []string
}

func (p Plan) Empty() bool { return len(p.Changes) == 0 }

// Result 是单项执行结果。
type Result struct {
	Change   Change
	Outcome  Outcome
	Err      error
	Duration time.Duration
	Verified bool
}
