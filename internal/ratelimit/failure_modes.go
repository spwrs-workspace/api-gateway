package ratelimit

type FailureMode string

const (
	FailOpen  FailureMode = "fail_open"
	FailClose FailureMode = "fail_close"
)