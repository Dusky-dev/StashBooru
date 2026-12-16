package config

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
)

func TestConfig_GetMenuItemsIncludesMediaByDefaultAndPreservesCustomMenus(t *testing.T) {
	i := InitializeEmpty()
	assert.Equal(t, "media", i.GetMenuItems()[0])

	custom := []string{"images", "performers", "tags"}
	i.SetInterface(MenuItems, custom)
	assert.Equal(t, custom, i.GetMenuItems())

	i.SetInterface(MenuItems, []string{})
	assert.Empty(t, i.GetMenuItems())
}

func TestConfig_AddAllToSavedMenuOnce(t *testing.T) {
	cases := []struct {
		name  string
		saved []string // nil: never saved
		want  []string
	}{
		{"never saved", nil, defaultMenuItems},
		{"saved without All", []string{"images", "tags"}, []string{"media", "images", "tags"}},
		{"saved with All", []string{"images", "media"}, []string{"images", "media"}},
		{"empty stays empty", []string{}, []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			i := InitializeEmpty()
			if tc.saved != nil {
				i.SetInterface(MenuItems, tc.saved)
			}
			i.addAllToSavedMenu()
			assert.Equal(t, tc.want, i.GetMenuItems())
			assert.True(t, i.main.Exists(MenuItemsAllAdded))
		})
	}

	t.Run("All removed later stays removed", func(t *testing.T) {
		i := InitializeEmpty()
		i.SetInterface(MenuItems, []string{"images"})
		i.addAllToSavedMenu()
		i.SetInterface(MenuItems, []string{"images"})
		i.addAllToSavedMenu()
		assert.Equal(t, []string{"images"}, i.GetMenuItems())
	})
}

func TestConfig_AddCopyrightsToSavedMenuOnce(t *testing.T) {
	cases := []struct {
		name  string
		saved []string // nil: never saved
		want  []string
	}{
		{"never saved", nil, defaultMenuItems},
		{"saved with Tags", []string{"images", "tags"}, []string{"images", "tags", "copyrights"}},
		{"saved without Tags", []string{"images", "studios"}, []string{"images", "studios"}},
		{"saved with Copyrights", []string{"tags", "copyrights"}, []string{"tags", "copyrights"}},
		{"empty stays empty", []string{}, []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			i := InitializeEmpty()
			if tc.saved != nil {
				i.SetInterface(MenuItems, tc.saved)
			}
			i.addCopyrightsToSavedMenu()
			assert.Equal(t, tc.want, i.GetMenuItems())
			assert.True(t, i.main.Exists(MenuItemsCopyrightsAdded))
		})
	}

	t.Run("startup adds All and Copyrights", func(t *testing.T) {
		i := InitializeEmpty()
		i.SetInterface(MenuItems, []string{"images", "tags"})
		require.NoError(t, i.SetInitialConfig())
		assert.Equal(t, []string{"media", "images", "tags", "copyrights"}, i.GetMenuItems())
	})

	t.Run("Copyrights hidden later stays hidden", func(t *testing.T) {
		i := InitializeEmpty()
		i.SetInterface(MenuItems, []string{"tags"})
		i.addCopyrightsToSavedMenu()
		i.SetInterface(MenuItems, []string{"tags"})
		i.addCopyrightsToSavedMenu()
		assert.Equal(t, []string{"tags"}, i.GetMenuItems())
	})
}

func TestConfig_StashBoxesRoundTrip(t *testing.T) {
	input := []*StashBoxInput{{
		Endpoint:             "https://stashdb.org/graphql",
		APIKey:               "key",
		Name:                 "StashDB",
		MaxRequestsPerMinute: 120,
	}}

	i := InitializeEmpty()
	i.SetConfigFile(filepath.Join(t.TempDir(), "config.yml"))
	i.SetInterface(StashBoxes, input)

	// read back from memory, as the settings page does straight after saving
	boxes := i.GetStashBoxes()
	require.Len(t, boxes, 1)
	assert.Equal(t, 120, boxes[0].MaxRequestsPerMinute)

	// read back from the written file, as after a restart
	require.NoError(t, i.Write())
	reloaded := InitializeEmpty()
	require.NoError(t, reloaded.load(i.filePath))

	boxes = reloaded.GetStashBoxes()
	require.Len(t, boxes, 1)
	assert.Equal(t, "https://stashdb.org/graphql", boxes[0].Endpoint)
	assert.Equal(t, "key", boxes[0].APIKey)
	assert.Equal(t, "StashDB", boxes[0].Name)
	assert.Equal(t, 120, boxes[0].MaxRequestsPerMinute)
}

func TestConfig_SetPassword(t *testing.T) {
	i := InitializeEmpty()

	pw := strings.Repeat("a", maxPasswordBytes)
	assert.NoError(t, i.SetPassword(pw))
	assert.NotEmpty(t, i.GetPasswordHash())

	// error must not overwrite the existing hash
	before := i.GetPasswordHash()
	assert.Error(t, i.SetPassword(pw+"a"))
	assert.Equal(t, before, i.GetPasswordHash())

	// 36 two-byte runes = 72 bytes ok; 37 = 74 bytes rejected
	assert.NoError(t, i.SetPassword(strings.Repeat("é", 36)))
	assert.Error(t, i.SetPassword(strings.Repeat("é", 37)))

	assert.NoError(t, i.SetPassword(""))
	assert.Empty(t, i.GetPasswordHash())
}

func TestConfig_GetAllPluginConfiguration(t *testing.T) {
	i := InitializeEmpty()

	assert.Equal(t, i.GetAllPluginConfiguration(), map[string]map[string]interface{}{})

	i.SetPluginConfiguration("plugin1", map[string]interface{}{"key1": "value1"})

	assert.Equal(t, map[string]map[string]interface{}{
		"plugin1": {"key1": "value1"},
	}, i.GetAllPluginConfiguration())

	i.SetPluginConfiguration("plugin2", map[string]interface{}{"key2": "value2"})

	assert.Equal(t, map[string]map[string]interface{}{
		"plugin1": {"key1": "value1"},
		"plugin2": {"key2": "value2"},
	}, i.GetAllPluginConfiguration())

	// ensure SetPluginConfiguration overwrites existing configuration
	i.SetPluginConfiguration("plugin2", map[string]interface{}{"key3": "value3"})

	assert.Equal(t, map[string]map[string]interface{}{
		"plugin1": {"key1": "value1"},
		"plugin2": {"key3": "value3"},
	}, i.GetAllPluginConfiguration())
}

func TestConfig_initialisePublicWhitelist(t *testing.T) {
	i := InitializeEmpty()
	i.SetInterface(PublicWhitelist, []string{"203.0.113.45", "198.51.100.0/24", "2001:db8::/32"})

	assert.NoError(t, i.initialisePublicWhitelist())
	nets, addrs := i.GetPublicWhitelist()
	assert.Len(t, nets, 2)
	assert.Len(t, addrs, 1)
	assert.Equal(t, "203.0.113.45", addrs[0].String())

	for _, bad := range []string{"/0", "not-an-ip", "*"} {
		i := InitializeEmpty()
		i.SetInterface(PublicWhitelist, []string{bad})
		assert.Error(t, i.initialisePublicWhitelist(), bad)
	}
}

func TestAssociationInheritanceSettingsDefaultToEnabledAndCanBeDisabled(t *testing.T) {
	i := InitializeEmpty()
	assert.Equal(t, AssociationInheritanceSettings{
		Characters: true,
		Artists:    true,
		Copyrights: true,
		Tags:       true,
	}, i.GetAssociationInheritanceSettings())

	i.SetBool(AssociationInheritanceArtists, false)
	settings := i.GetAssociationInheritanceSettings()
	assert.True(t, settings.Characters)
	assert.False(t, settings.Artists)
	assert.True(t, settings.Copyrights)
	assert.True(t, settings.Tags)
}

func TestCopyrightAutoTagDefaults(t *testing.T) {
	c := InitializeEmpty()
	c.SetInterface(DefaultAutoTagSettings, &AutoTagMetadataOptions{Copyrights: []string{"*"}, Tags: []string{}})
	assert.Equal(t, []string{"*"}, c.GetDefaultAutoTagSettings().Copyrights)
	c.SetInterface(DefaultAutoTagSettings, map[string]interface{}{"performers": []string{"*"}})
	assert.Empty(t, c.GetDefaultAutoTagSettings().Copyrights, "old defaults do not silently enable Copyrights")
	assert.Equal(t, []string{"*"}, c.GetDefaultAutoTagSettings().Performers)
}

func TestConfig_GetGeneratedVideoCodec(t *testing.T) {
	i := InitializeEmpty()

	assert.Equal(t, models.GeneratedVideoCodecH264, i.GetPreviewCodec(), "unset defaults to H264")

	i.SetString(PreviewCodec, "HEVC")
	assert.Equal(t, models.GeneratedVideoCodecHevc, i.GetPreviewCodec())

	// a hand-edited config.yml must not leak an unknown codec past the whitelist
	i.SetString(TranscodeCodec, "vp9")
	assert.Equal(t, models.GeneratedVideoCodecH264, i.GetTranscodeCodec())
}

func TestConfig_GetTranscodeSkipCodecs(t *testing.T) {
	i := InitializeEmpty()

	assert.Equal(t, []string{"h264"}, i.GetTranscodeSkipCodecs())

	i.SetInterface(TranscodeSkipCodecs, []string{" HEVC ", "", "av1"})
	assert.Equal(t, []string{"hevc", "av1"}, i.GetTranscodeSkipCodecs())

	i.SetInterface(TranscodeSkipCodecs, []string{" "})
	assert.Equal(t, []string{"h264"}, i.GetTranscodeSkipCodecs())
}
