package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stashapp/stash/internal/manager/config"
)

func setConversionSwitch(t *testing.T, value interface{}) {
	t.Helper()
	c := config.InitializeEmpty()
	ui := map[string]interface{}{}
	if value != nil {
		ui[conversionEnabledKey] = value
	}
	c.SetUIConfiguration(ui)
}

func TestConversionSwitchDefaultsOn(t *testing.T) {
	for value, want := range map[interface{}]bool{nil: true, true: true, false: false, "false": true} {
		setConversionSwitch(t, value)
		if got := conversionEnabled(); got != want {
			t.Fatalf("switch %v: enabled %v, want %v", value, got, want)
		}
	}
}

func TestConversionSwitchGatesNewConversionsOnly(t *testing.T) {
	post := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handleMediaConversionPost(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
		return w
	}
	gated := []string{
		`{"action":"start","targets":[]}`,
		`{"action":"preview","targets":[]}`,
		`{"action":"estimate","targets":[]}`,
	}
	setConversionSwitch(t, false)
	for _, body := range gated {
		w := post(body)
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "Settings › Processing › Media converter") {
			t.Fatalf("switch off: %s got %d %q, want 403", body, w.Code, w.Body.String())
		}
	}
	setConversionSwitch(t, nil)
	if rejectWhenConversionDisabled(httptest.NewRecorder()) {
		t.Fatal("switch absent: conversion refused, want on by default")
	}
}

func TestConversionSwitchSkipsUploadConversion(t *testing.T) {
	setConversionSwitch(t, false)
	result := booruLibraryResult{Kind: "image", ID: "1"}
	applyMediaUploadDefaults(context.Background(), &result, false, true)
	if result.Converted || result.Notice != conversionDisabledNotice {
		t.Fatalf("got converted=%v notice=%q", result.Converted, result.Notice)
	}
}
