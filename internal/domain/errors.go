package domain

import "errors"

var (
	ErrNotFound           = errors.New("not found")
	ErrDuplicate          = errors.New("duplicate")
	ErrValidation         = errors.New("validation error")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrRateLimited        = errors.New("rate limited")
	ErrLLMUnavailable     = errors.New("llm unavailable")
	ErrLLMRateLimited     = errors.New("llm rate limited")
	ErrLLMTimeout         = errors.New("llm timeout")
	ErrInvalidStructure   = errors.New("invalid structure")
)
