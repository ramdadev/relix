package update

import (
	"log/slog"
	"os"
	"time"
)

// updatedEnv tells the new version that it was started by an update, so that it can go back.
const updatedEnv = "RELIX_JUST_UPDATED"

// failedEnv tells the version before why it runs again.
const failedEnv = "RELIX_UPDATE_FAILED"

// Failed says why the last update was undone, or is empty.
var Failed string

// Restart runs the program at the same path again in this process, so whatever watches over
// Relix notices nothing. It only returns when that failed.
func Restart() error {
	if programErr != nil {
		return programErr
	}
	return start(append(os.Environ(), updatedEnv+"=1"))
}

// Watch belongs at the start of the server. The function it returns has to be called when the
// server stops with an error: right after an update, it goes back to the version before.
func Watch() func(error) {
	updated := os.Getenv(updatedEnv) != ""
	os.Unsetenv(updatedEnv)
	Failed = os.Getenv(failedEnv)
	os.Unsetenv(failedEnv)
	began := time.Now()
	return func(err error) {
		if err == nil || !updated || time.Since(began) > time.Minute || programErr != nil {
			return
		}
		slog.Error("the new version didn't start, going back to the one before", "err", err)
		reason := err.Error()
		if err := os.Rename(program+oldSuffix, program); err != nil {
			slog.Error("going back failed", "err", err)
			return
		}
		slog.Error("starting the version before failed", "err", start(append(os.Environ(), failedEnv+"="+reason)))
	}
}
