package booru

import (
	"encoding/json"
	"time"
)

// MarshalJSON adds postedAt (and updatedAt when a site gives only a last
// change time) in one format the browser can show, whatever each site's
// API wrote. The raw createdAt stays as it was for download dates.
func (p Post) MarshalJSON() ([]byte, error) {
	type plain Post
	now := time.Now()
	out := struct {
		plain
		PostedAt  string `json:"postedAt,omitempty"`
		UpdatedAt string `json:"updatedAt,omitempty"`
	}{plain: plain(p), PostedAt: PostedAt(p.CreatedAt, now)}
	if out.PostedAt == "" {
		out.UpdatedAt = PostedAt(p.ChangedAt, now)
	}
	return json.Marshal(out)
}
