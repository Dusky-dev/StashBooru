package sqlite

import (
	"context"
	"fmt"
	"strings"
)

// ImageVisualStack is the stack an Image belongs to, for review screens.
type ImageVisualStack struct {
	ImageID     int    `db:"image_id"`
	StackID     int    `db:"stack_id"`
	Title       string `db:"title"`
	Version     int    `db:"version"`
	MemberCount int    `db:"member_count"`
}

const imageVisualStacksBatch = 500

// ImageVisualStacks returns the stack of each given Image that has one, keyed
// by Image ID, in batched queries rather than one lookup per Image.
func ImageVisualStacks(ctx context.Context, imageIDs []int) (map[int]ImageVisualStack, error) {
	result := make(map[int]ImageVisualStack)
	for start := 0; start < len(imageIDs); start += imageVisualStacksBatch {
		end := min(start+imageVisualStacksBatch, len(imageIDs))
		batch := imageIDs[start:end]
		args := make([]any, len(batch))
		for i, id := range batch {
			args[i] = id
		}
		query := fmt.Sprintf(`SELECT m.image_id, s.id AS stack_id, s.title, s.version,
 (SELECT COUNT(*) FROM visual_stack_members c WHERE c.stack_id = s.id) AS member_count
FROM visual_stack_members m JOIN visual_stacks s ON s.id = m.stack_id
WHERE m.image_id IN (%s)`, strings.TrimSuffix(strings.Repeat("?,", len(batch)), ","))
		var rows []ImageVisualStack
		if err := dbWrapper.Select(ctx, &rows, query, args...); err != nil {
			return nil, fmt.Errorf("loading Image stacks: %w", err)
		}
		for _, row := range rows {
			result[row.ImageID] = row
		}
	}
	return result, nil
}
