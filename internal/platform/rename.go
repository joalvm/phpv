package platform

import "time"

// BusyWait is how long a rename tries again when Windows refuses it because
// another program holds a file, as Go's own tools do on Windows, unless the
// caller sets another wait: a test that holds a file passes a shorter one to
// RenameWithin, through the Home or the download client. Errors, Busy files.
const BusyWait = 2 * time.Second
