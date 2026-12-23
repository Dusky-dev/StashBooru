package api

import (
	"net/http"
	"time"

	"github.com/stashapp/stash/pkg/booru"
)

const (
	booruTagTypesMaxNames = 1500
	booruTagTypesMaxBytes = 512 << 10
	// A community list that is being read or downloaded usually answers most
	// names, so give it a moment before asking the site.
	booruTagListWait = 15 * time.Second
)

type booruTagType struct {
	Category      string `json:"category"`
	CanonicalName string `json:"canonicalName,omitempty"`
	IdentityID    string `json:"identityID,omitempty"`
}

// TagTypes finds the types of tags that a search returned without one. The
// browser asks after it has shown the posts, and its requests to the site let
// searches go first.
func (rs booruBrowserRoutes) TagTypes(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Source   string `json:"source"`
		Instance string `json:"instance"`
		// Posts lists untyped tags by post. A name needs to be sent once.
		Posts []struct {
			ID   string   `json:"id"`
			Tags []string `json:"tags"`
		} `json:"posts"`
	}
	if !readBooruJSON(w, r, &input, booruTagTypesMaxBytes) {
		return
	}
	names, posts := 0, make([]booru.Post, 0, len(input.Posts))
	for _, item := range input.Posts {
		post := booru.Post{ID: item.ID}
		for _, name := range item.Tags {
			if name == "" || len(name) > 256 {
				continue
			}
			post.Tags = append(post.Tags, booru.Tag{Name: name, Category: "unknown"})
		}
		names += len(post.Tags)
		posts = append(posts, post)
	}
	if names == 0 || names > booruTagTypesMaxNames || len(posts) > booruDisplayMaxLimit {
		writeBooruError(w, 400, "invalid-query", "Send 1 to 1500 tag names.")
		return
	}
	source, ok := rs.sourceInstance(input.Source, input.Instance)
	if !ok {
		writeBooruError(w, 409, "source", "Source changed. Reload sources first.")
		return
	}
	ctx := booru.YieldToSearches(r.Context())
	status, pending := rs.typeBooruPosts(ctx, source, posts)
	for deadline := time.Now().Add(booruTagListWait); status == "loading" && time.Now().Before(deadline); {
		select {
		case <-ctx.Done():
			return
		case <-time.After(250 * time.Millisecond):
		}
		status, pending = rs.typeBooruPosts(ctx, source, posts)
	}
	if pending && rs.liveTagTypes(source) {
		status = rs.categorizeBooruPostsWith(ctx, source, posts, true)
	}
	if ctx.Err() != nil {
		return
	}
	// Artists and characters found now join Identities like those that came
	// with the search.
	rs.captureIdentityPosts(r.Context(), source, posts)
	types := map[string]booruTagType{}
	for _, post := range posts {
		for _, tag := range post.Tags {
			if tag.Category != "unknown" {
				types[tag.Name] = booruTagType{tag.Category, tag.CanonicalName, tag.IdentityID}
			}
		}
	}
	writeVisualSimilarityJSON(w, map[string]any{"types": types, "categoryStatus": status})
}
