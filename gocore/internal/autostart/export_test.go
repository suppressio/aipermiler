package autostart

// No waiting between bootstrap attempts in tests.
func init() { bootstrapRetryDelay = 0 }

// DetachedCommand exposes detachedCommand to the tests.
var DetachedCommand = detachedCommand
