package api

import (
	"errors"
	"net/http"
	"os"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/logger"
)

// upscalingEnabledKey is the Settings › Experimental › Upscaling switch,
// stored in the UI configuration like the other experimental switches.
// Absent means off, the same rule the UI uses.
const upscalingEnabledKey = "upscalingEnabled"

const upscalingDisabledMessage = "Upscaling is turned off. Turn it on in Settings › Experimental › Upscaling."

func upscalingEnabled() bool {
	enabled, _ := config.GetInstance().GetUIConfiguration()[upscalingEnabledKey].(bool)
	return enabled
}

// rejectWhenUpscalingDisabled refuses to start new upscales while the switch
// is off. Restoring originals, recovery, cancelling and cache settings stay
// available so backups are never stranded.
func rejectWhenUpscalingDisabled(w http.ResponseWriter) bool {
	if upscalingEnabled() {
		return false
	}
	http.Error(w, upscalingDisabledMessage, http.StatusForbidden)
	return true
}

// upscalingPreviouslyUsed reports cheap signs that this library already used
// upscaling before the switch existed: saved worker paths, worker paths from
// the environment, or replacement upscales with original backups.
func upscalingPreviouslyUsed(configPath string, restoreRecords func() (int, error)) bool {
	if _, err := os.Stat(configPath); err == nil {
		return true
	} else if !errors.Is(err, os.ErrNotExist) {
		logger.Warnf("could not check media upscaling configuration: %v", err)
	}
	for _, key := range []string{"STASH_WAIFU2X", "STASH_SEEDVR2_CLI"} {
		if baseline := mediaUpscalingEnvironment.baseline[key]; baseline.set && baseline.value != "" {
			return true
		}
	}
	count, err := restoreRecords()
	if err != nil {
		logger.Warnf("could not read image upscaling restore history: %v", err)
		return false
	}
	return count > 0
}

// resolveUpscalingDefault runs once at startup. New libraries keep the
// experimental default (off). A library that already used upscaling gets the
// switch saved as on, so updating does not take the feature away. An explicit
// choice is never changed.
func resolveUpscalingDefault() {
	c := config.GetInstance()
	if c.GetConfigFile() == "" {
		return
	}
	ui := c.GetUIConfiguration()
	if _, chosen := ui[upscalingEnabledKey]; chosen {
		return
	}
	used := upscalingPreviouslyUsed(mediaUpscalingConfigPath(), func() (int, error) {
		history, err := upscalingRestoreStore().History()
		return len(history), err
	})
	if !used {
		return
	}
	if ui == nil {
		ui = map[string]interface{}{}
	}
	ui[upscalingEnabledKey] = true
	c.SetUIConfiguration(ui)
	if err := c.Write(); err != nil {
		logger.Warnf("could not save the upscaling switch: %v", err)
		return
	}
	logger.Info("Upscaling is now under Settings › Experimental; it stays on because this library already used it")
}
