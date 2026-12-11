package limiter

import "errors"

var (
	ErrInvalidConfig    = errors.New("invalid bucket configuration")
	ErrInvalidRequest   = errors.New("requested tokens must be greater than zero")
	ErrBucketNotFound   = errors.New("bucket not found")
	ErrBucketExists     = errors.New("bucket already exists")
	ErrInvalidKey       = errors.New("bucket key cannot be empty")
	ErrPersistence      = errors.New("persistence operation failed")
)