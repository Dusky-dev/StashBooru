package api

import (
	"sort"
	"strconv"
	"strings"

	"github.com/stashapp/stash/pkg/sqlite"
)

// similarityClusterStack is an existing stack that a group's members belong to.
type similarityClusterStack struct {
	ID          int    `json:"id"`
	Title       string `json:"title"`
	Version     int    `json:"version"`
	MemberCount int    `json:"memberCount"`
}

func similarityClusterStackingOption(raw string) (bool, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false, nil
	}
	return strconv.ParseBool(raw)
}

// similarityClusterScores is each group's mean edge similarity (embedding
// groups only; pHash groups carry no distances and keep their order).
func similarityClusterScores(clusters [][]int, edges []similarityClusterEdge, minSimilarity float64) []float64 {
	groupOf := make(map[int]int)
	for index, ids := range clusters {
		for _, id := range ids {
			groupOf[id] = index
		}
	}
	sums := make([]float64, len(clusters))
	counts := make([]int, len(clusters))
	for _, edge := range edges {
		if edge.Similarity < minSimilarity || edge.Similarity > 1 {
			continue
		}
		left, leftOK := groupOf[edge.LeftID]
		right, rightOK := groupOf[edge.RightID]
		if !leftOK || !rightOK || left != right {
			continue
		}
		sums[left] += edge.Similarity
		counts[left]++
	}
	scores := make([]float64, len(clusters))
	for index := range clusters {
		if counts[index] > 0 {
			scores[index] = sums[index] / float64(counts[index])
		}
	}
	return scores
}

// annotateStackingClusters marks each member's stack, lists the stacks a group
// touches, drops groups whose members are all already in one stack, and sorts
// by score (highest first) when scores are known.
func annotateStackingClusters(clusters []similarityClusterReview, stacks map[int]sqlite.ImageVisualStack, scored bool) []similarityClusterReview {
	result := make([]similarityClusterReview, 0, len(clusters))
	for _, cluster := range clusters {
		seen := map[int]bool{}
		var groupStacks []similarityClusterStack
		allStacked := true
		for i := range cluster.Members {
			stack, ok := stacks[cluster.Members[i].ID]
			if !ok {
				allStacked = false
				continue
			}
			cluster.Members[i].StackID = stack.StackID
			if !seen[stack.StackID] {
				seen[stack.StackID] = true
				groupStacks = append(groupStacks, similarityClusterStack{
					ID: stack.StackID, Title: stack.Title, Version: stack.Version, MemberCount: stack.MemberCount,
				})
			}
		}
		if allStacked && len(groupStacks) == 1 {
			continue
		}
		sort.Slice(groupStacks, func(i, j int) bool { return groupStacks[i].ID < groupStacks[j].ID })
		cluster.Stacks = groupStacks
		if cluster.Stacks == nil {
			cluster.Stacks = []similarityClusterStack{}
		}
		result = append(result, cluster)
	}
	if scored {
		sort.SliceStable(result, func(i, j int) bool {
			return *result[i].Score > *result[j].Score
		})
	}
	return result
}
