package velocity

import "errors"

var ErrWriterClosed = errors.New("writer is closed")

// ErrInvalidAsyncBatch is wrapped by the error New and TryNew return for an
// AsyncBatchConfig with a negative or out-of-range bound.
var ErrInvalidAsyncBatch = errors.New("invalid async batch config")
