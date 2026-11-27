package velocity

import "errors"

var ErrWriterClosed = errors.New("writer is closed")

// ErrInvalidAsyncBatch is wrapped by the error TryNew returns for an
// AsyncBatchConfig with a negative or out-of-range bound. New panics with a string
// containing its text, so use TryNew where errors.Is matters.
var ErrInvalidAsyncBatch = errors.New("invalid async batch config")
