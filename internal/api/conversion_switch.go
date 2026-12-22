package api

import (
	"net/http"

	"github.com/stashapp/stash/internal/manager/config"
)

// conversionEnabledKey is the Settings › Processing › Media converter switch,
// stored in the UI configuration. Unlike the experimental switches, absent
// means on: conversion is a regular feature that can be turned off.
const conversionEnabledKey = "conversionEnabled"

const conversionDisabledMessage = "Conversion is turned off. Turn it on in Settings › Processing › Media converter."

const conversionDisabledNotice = "Conversion is turned off, so the original was imported."

func conversionEnabled() bool {
	enabled, ok := config.GetInstance().GetUIConfiguration()[conversionEnabledKey].(bool)
	return !ok || enabled
}

// rejectWhenConversionDisabled refuses to start new conversions (and trial
// estimates) while the switch is off. Restoring originals, recovery,
// cancelling, saving defaults and the cache limit stay available so backups
// are never stranded.
func rejectWhenConversionDisabled(w http.ResponseWriter) bool {
	if conversionEnabled() {
		return false
	}
	http.Error(w, conversionDisabledMessage, http.StatusForbidden)
	return true
}
