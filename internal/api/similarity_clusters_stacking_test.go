package api

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/stashapp/stash/pkg/sqlite"
)

func stackingTestCluster(score *float64, ids ...int) similarityClusterReview {
	members := make([]similarityClusterMember, len(ids))
	for i, id := range ids {
		members[i] = similarityClusterMember{ID: id}
	}
	return similarityClusterReview{IDs: ids, Members: members, PreferredID: ids[0], Score: score}
}

func TestAnnotateStackingClusters(t *testing.T) {
	low, high, mid := 0.93, 0.99, 0.95
	stacks := map[int]sqlite.ImageVisualStack{
		1: {ImageID: 1, StackID: 7, Title: "Done", Version: 2, MemberCount: 2},
		2: {ImageID: 2, StackID: 7, Title: "Done", Version: 2, MemberCount: 2},
		3: {ImageID: 3, StackID: 7, Title: "Done", Version: 2, MemberCount: 2},
		5: {ImageID: 5, StackID: 8, MemberCount: 3},
		6: {ImageID: 6, StackID: 9, MemberCount: 4},
	}
	result := annotateStackingClusters([]similarityClusterReview{
		stackingTestCluster(&low, 1, 2),     // all in stack 7: dropped
		stackingTestCluster(&mid, 3, 4),     // stack 7 plus a new member
		stackingTestCluster(&high, 5, 6, 9), // two different stacks
		stackingTestCluster(&low, 10, 11),   // no stacks
	}, stacks, true, nil)

	if len(result) != 3 {
		t.Fatalf("expected 3 groups, got %d", len(result))
	}
	if result[0].IDs[0] != 5 || result[1].IDs[0] != 3 || result[2].IDs[0] != 10 {
		t.Fatalf("expected highest score first, got %v %v %v", result[0].IDs, result[1].IDs, result[2].IDs)
	}
	if len(result[0].Stacks) != 2 || result[0].Stacks[0].ID != 8 || result[0].Stacks[1].ID != 9 {
		t.Fatalf("two-stack group: %+v", result[0].Stacks)
	}
	if result[0].Members[0].StackID != 8 || result[0].Members[2].StackID != 0 {
		t.Fatalf("member stack ids: %+v", result[0].Members)
	}
	if len(result[1].Stacks) != 1 || result[1].Stacks[0].Title != "Done" || result[1].Stacks[0].Version != 2 {
		t.Fatalf("one-stack group: %+v", result[1].Stacks)
	}
	if len(result[2].Stacks) != 0 {
		t.Fatalf("unstacked group: %+v", result[2].Stacks)
	}

	// Without scores (pHash) the order is kept.
	kept := annotateStackingClusters([]similarityClusterReview{
		stackingTestCluster(nil, 10, 11), stackingTestCluster(nil, 5, 9),
	}, stacks, false, nil)
	if kept[0].IDs[0] != 10 || kept[1].IDs[0] != 5 {
		t.Fatalf("pHash order changed: %v %v", kept[0].IDs, kept[1].IDs)
	}
}

func TestStackingShowsClosestMemberOfEachStack(t *testing.T) {
	stacks := map[int]sqlite.ImageVisualStack{
		1: {ImageID: 1, StackID: 7, MemberCount: 3},
		2: {ImageID: 2, StackID: 7, MemberCount: 3},
		3: {ImageID: 3, StackID: 7, MemberCount: 3},
		5: {ImageID: 5, StackID: 8, MemberCount: 2},
		6: {ImageID: 6, StackID: 8, MemberCount: 2},
	}
	// Image 2 of stack 7 and Image 6 of stack 8 are closest to Image 4.
	closeness := map[[2]int]float64{{2, 4}: 0.99, {1, 4}: 0.95, {3, 4}: 0.94, {6, 4}: 0.97, {5, 4}: 0.93}
	result := annotateStackingClusters([]similarityClusterReview{
		stackingTestCluster(nil, 1, 2, 3, 4, 5, 6),
	}, stacks, false, func(a, b int) float64 {
		if a > b {
			a, b = b, a
		}
		if a == 4 || b == 4 {
			other := a + b - 4
			return closeness[[2]int{other, 4}]
		}
		return 0.5
	})
	if len(result) != 1 {
		t.Fatalf("expected one group, got %d", len(result))
	}
	group := result[0]
	if got := group.IDs; len(got) != 3 || got[0] != 2 || got[1] != 4 || got[2] != 6 {
		t.Fatalf("expected Images 2, 4 and 6, got %v", got)
	}
	if len(group.Members) != 3 || len(group.Stacks) != 2 {
		t.Fatalf("members %+v stacks %+v", group.Members, group.Stacks)
	}
	if group.PreferredID != 2 || !group.Members[0].Preferred {
		t.Fatalf("preferred moved to a shown member: %d %+v", group.PreferredID, group.Members)
	}
}

func TestStackingClosestMemberIgnoresOtherStacksWhenUnstackedExist(t *testing.T) {
	stacks := map[int]sqlite.ImageVisualStack{
		1: {ImageID: 1, StackID: 7, MemberCount: 2},
		2: {ImageID: 2, StackID: 7, MemberCount: 2},
		5: {ImageID: 5, StackID: 8, MemberCount: 1},
	}
	// Image 1 is nearly identical to stack 8's Image 5, but Image 2 is the
	// closer match for the unstacked Image 4.
	scores := map[[2]int]float64{{1, 5}: 0.999, {1, 4}: 0.90, {2, 4}: 0.95, {4, 5}: 0.9, {2, 5}: 0.5, {1, 2}: 0.9}
	closeness := func(a, b int) float64 {
		if a > b {
			a, b = b, a
		}
		return scores[[2]int{a, b}]
	}
	result := annotateStackingClusters([]similarityClusterReview{
		stackingTestCluster(nil, 1, 2, 4, 5),
	}, stacks, false, closeness)
	if got := result[0].IDs; len(got) != 3 || got[0] != 2 || got[1] != 4 || got[2] != 5 {
		t.Fatalf("expected Images 2, 4 and 5, got %v", got)
	}

	// With no unstacked Image, stacks are compared with each other.
	result = annotateStackingClusters([]similarityClusterReview{
		stackingTestCluster(nil, 1, 2, 5),
	}, stacks, false, closeness)
	if got := result[0].IDs; len(got) != 2 || got[0] != 1 || got[1] != 5 {
		t.Fatalf("expected Images 1 and 5, got %v", got)
	}
}

func TestSimilarityClusterScores(t *testing.T) {
	scores := similarityClusterScores([][]int{{1, 2, 3}, {4, 5}, {6}}, []similarityClusterEdge{
		{LeftID: 1, RightID: 2, Similarity: 0.98},
		{LeftID: 2, RightID: 3, Similarity: 0.94},
		{LeftID: 1, RightID: 3, Similarity: 0.5}, // below threshold
		{LeftID: 4, RightID: 5, Similarity: 0.93},
		{LeftID: 3, RightID: 4, Similarity: 0.99}, // across groups
	}, 0.92)
	want := []float64{0.96, 0.93, 0}
	for i := range want {
		if math.Abs(scores[i]-want[i]) > 1e-9 {
			t.Fatalf("score %d: got %v want %v", i, scores[i], want[i])
		}
	}
}

func TestSimilarityClusterResponseUnchangedWithoutStacking(t *testing.T) {
	encoded, err := json.Marshal(stackingTestCluster(nil, 1, 2))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"ids":[1,2],"members":[{"id":1,"width":0,"height":0,"fileSize":0,"preferred":false},{"id":2,"width":0,"height":0,"fileSize":0,"preferred":false}],"preferredID":1}`
	if string(encoded) != want {
		t.Fatalf("response changed without stacks=true:\n%s", encoded)
	}
}

func TestSimilarityClusterStackingOption(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want bool
	}{{"", false}, {"true", true}, {"false", false}, {" 1 ", true}} {
		got, err := similarityClusterStackingOption(tc.raw)
		if err != nil || got != tc.want {
			t.Fatalf("%q: got %v, %v", tc.raw, got, err)
		}
	}
	if _, err := similarityClusterStackingOption("maybe"); err == nil {
		t.Fatal("expected an error")
	}
}
