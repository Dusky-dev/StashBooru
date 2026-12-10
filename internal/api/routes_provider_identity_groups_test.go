package api

import (
	"testing"

	"github.com/stashapp/stash/pkg/models"
)

func TestIdentityGroupNameKeepsUnnamedAccountsApart(t *testing.T) {
	for _, test := range []struct {
		row       models.ProviderIdentity
		key, name string
	}{
		{models.ProviderIdentity{Kind: "artist", Form: "tag", Label: "waligner_(artist)", Target: "waligner_(artist)"}, "waligner", "waligner"},
		{models.ProviderIdentity{Kind: "artist", Form: "account", Label: "Waligner", Target: "creator:patreon:1"}, "waligner", "Waligner"},
		{models.ProviderIdentity{Kind: "artist", Form: "account", Label: "creator:patreon:1", Target: "creator:patreon:1"}, "", ""},
		{models.ProviderIdentity{Kind: "character", Form: "tag", Label: "saber_(fate)", Target: "saber_(fate)"}, "saber (fate)", "saber (fate)"},
	} {
		key, name := identityGroupName(test.row)
		if key != test.key || name != test.name {
			t.Errorf("%+v: got %q %q, want %q %q", test.row, key, name, test.key, test.name)
		}
	}
}
