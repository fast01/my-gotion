package app

import "my-gotion/internal/logging"

// logger tags every application-core record so a log file can be filtered by
// subsystem. The tag stays "storage" so existing log filters keep working.
var logger = logging.Component("storage")
