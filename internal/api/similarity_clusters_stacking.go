package api

import (
	"context"
	"math"
	"math/bits"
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
// annotateStackingClusters marks members that are already stacked, drops
// groups that are one finished stack, and keeps only the member of each
// existing stack that is closest to the group's other Images: adding to a
// stack needs one member of it, and the rest only repeat the stack.
// closeness(a, b) is higher for more similar Images; nil keeps the first.
func annotateStackingClusters(clusters []similarityClusterReview, stacks map[int]sqlite.ImageVisualStack, scored bool, closeness func(a, b int) float64) []similarityClusterReview {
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
		cluster = closestStackMembers(cluster, closeness)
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

// closestStackMembers keeps every unstacked member and, per stack, the one
// member most similar to the group's unstacked Images (stacks are never
// merged here); a group with none compares against the other stacks.
func closestStackMembers(cluster similarityClusterReview, closeness func(a, b int) float64) similarityClusterReview {
	hasUnstacked := false
	for _, member := range cluster.Members {
		hasUnstacked = hasUnstacked || member.StackID == 0
	}
	best := map[int]int{}
	bestScore := map[int]float64{}
	for _, member := range cluster.Members {
		if member.StackID == 0 {
			continue
		}
		score := math.Inf(-1)
		if closeness != nil {
			for _, other := range cluster.Members {
				if other.StackID == member.StackID || (hasUnstacked && other.StackID != 0) {
					continue
				}
				score = math.Max(score, closeness(member.ID, other.ID))
			}
		}
		if _, ok := best[member.StackID]; !ok || score > bestScore[member.StackID] {
			best[member.StackID] = member.ID
			bestScore[member.StackID] = score
		}
	}
	members := make([]similarityClusterMember, 0, len(cluster.Members))
	ids := make([]int, 0, len(cluster.Members))
	preferred := false
	for _, member := range cluster.Members {
		if member.StackID != 0 && best[member.StackID] != member.ID {
			continue
		}
		members = append(members, member)
		ids = append(ids, member.ID)
		preferred = preferred || member.ID == cluster.PreferredID
	}
	cluster.Members = members
	cluster.IDs = ids
	if !preferred && len(members) > 0 {
		cluster.PreferredID = members[0].ID
		for i := range cluster.Members {
			cluster.Members[i].Preferred = i == 0
		}
	}
	return cluster
}

// stackingCloseness compares two Images the way their group was found:
// fewer differing pHash bits, or higher EVA02 cosine similarity.
func stackingCloseness(ctx context.Context, method string, ids []int, vectors []sqlite.ImageEmbeddingVector) (func(a, b int) float64, error) {
	if method == "phash" {
		hashes, err := sqlite.ImagePHashes(ctx, ids)
		if err != nil {
			return nil, err
		}
		return func(a, b int) float64 {
			left, okLeft := hashes[a]
			right, okRight := hashes[b]
			if !okLeft || !okRight {
				return math.Inf(-1)
			}
			return -float64(bits.OnesCount64(left ^ right))
		}, nil
	}
	byID := make(map[int][]float32, len(vectors))
	for _, vector := range vectors {
		byID[vector.ID] = vector.Values
	}
	return func(a, b int) float64 {
		left, right := byID[a], byID[b]
		if len(left) == 0 || len(left) != len(right) {
			return math.Inf(-1)
		}
		return clusterCosine(left, right)
	}, nil
}
