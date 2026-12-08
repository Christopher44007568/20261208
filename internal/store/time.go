package store

import "time"

// timestampLayout is RFC3339 with millisecond precision.
const timestampLayout = "2006-01-02T15:04:05.000Z07:00"

func nowTimestamp() string { return time.Now().UTC().Format(timestampLayout) }
