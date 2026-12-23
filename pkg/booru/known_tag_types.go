package booru

import (
	"strings"
	"time"
)

// ApplyKnownTagTypes types tags still "unknown" from earlier lookups on the
// same site, without asking it.
func (c *Client) ApplyKnownTagTypes(source Source, posts []Post) {
	if source.Engine != "gelbooru" {
		return
	}
	instance, now := source.Instance()+":", time.Now()
	c.rule34CategoryMu.Lock()
	defer c.rule34CategoryMu.Unlock()
	for i := range posts {
		for j := range posts[i].Tags {
			tag := &posts[i].Tags[j]
			if tag.Category != "unknown" {
				continue
			}
			if entry, ok := c.rule34CategoryCache[instance+strings.ToLower(tag.Name)]; ok && now.Before(entry.expires) {
				tag.Category = entry.category
			}
		}
	}
}
