package autostart

// No waiting between bootstrap attempts in tests.
func init() { bootstrapRetryDelay = 0 }
