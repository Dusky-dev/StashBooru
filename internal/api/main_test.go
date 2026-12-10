package api

import (
	"context"
	"errors"
	"net/http"
	"os"
	"testing"

	"github.com/stashapp/stash/pkg/booru"
)

func TestMain(m *testing.M) {
	// A search that leaves Rule34 or Gelbooru tags uncategorised starts a
	// background download of the site's public tag list. Unit tests must
	// not reach the network or write into a temporary directory being
	// removed, so that download fails at once here.
	fetchAutoTagCatalog = func(context.Context, autoTagCatalogSpec, string, *http.Client) (*booru.TagIndex, error) {
		return nil, errors.New("tag list downloads are disabled in tests")
	}
	os.Exit(m.Run())
}
