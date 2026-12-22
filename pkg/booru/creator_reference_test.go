package booru

import (
	"context"
	"net/http"
	"testing"
)

func TestParseCreatorReference(t *testing.T) {
	for _, test := range []struct {
		in, service, id string
		ok              bool
	}{
		{"creator:patreon:194961034", "patreon", "194961034", true},
		{"  Creator:Patreon:194961034 ", "patreon", "194961034", true},
		{"creator:somenewsite:abc", "somenewsite", "abc", true},
		{"patreon:194961034", "patreon", "194961034", true},
		{"fanbox:12345", "fanbox", "12345", true},
		{"https://pawchive.example/patreon/user/194961034", "patreon", "194961034", true},
		{"https://kemono.example/fanbox/user/9/post/77", "fanbox", "9", true},
		{"https://pawchive.example/api/v1/patreon/user/5/profile", "patreon", "5", true},
		{"Re:Zero", "", "", false},
		{"artist name", "", "", false},
		{"creator:patreon", "", "", false},
		{"creator:patreon:1:2", "", "", false},
		{"creator:patreon:../x", "", "", false},
		{"creator:pat reon:1", "", "", false},
		{"ftp://pawchive.example/patreon/user/1", "", "", false},
		{"https://pawchive.example/patreon/posts", "", "", false},
	} {
		service, id, ok := ParseCreatorReference(test.in)
		if ok != test.ok || service != test.service || id != test.id {
			t.Errorf("ParseCreatorReference(%q) = %q, %q, %v", test.in, service, id, ok)
		}
	}
}

func TestSearchCreatorsFindsExactCreatorByTag(t *testing.T) {
	s := testSource("pawchive")
	paths := []string{}
	c := testClient(func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/api/v1/patreon/user/194961034/profile":
			return response(http.StatusOK, `{"id":"194961034","name":"Some Artist","service":"patreon"}`), nil
		case "/api/v1/patreon/user/7/profile":
			return response(http.StatusNotFound, `{"error":"Creator not found."}`), nil
		case "/api/v1/patreon/user/8/profile":
			return response(http.StatusOK, `{"id":"8","name":"","service":"patreon"}`), nil
		}
		return response(http.StatusInternalServerError, `oops`), nil
	})
	for _, query := range []string{"creator:patreon:194961034", "patreon:194961034", "https://board.example.org/patreon/user/194961034"} {
		result, err := c.SearchCreators(context.Background(), s, query, 1)
		if err != nil || len(result.Creators) != 1 || result.Creators[0] != (Creator{ID: "194961034", Name: "Some Artist", Service: "patreon", searchName: "some artist"}) {
			t.Fatalf("%q: %+v %v", query, result, err)
		}
	}
	if len(paths) != 1 {
		t.Fatalf("exact lookups should use the profile once and never the directory: %v", paths)
	}
	if result, err := c.SearchCreators(context.Background(), s, "creator:patreon:194961034", 2); err != nil || len(result.Creators) != 0 {
		t.Fatalf("page 2 = %+v %v", result, err)
	}
	for range 2 { // a 404, then the remembered miss
		if result, err := c.SearchCreators(context.Background(), s, "creator:patreon:7", 1); err != nil || len(result.Creators) != 0 {
			t.Fatalf("missing creator = %+v %v", result, err)
		}
	}
	// Known to exist but nameless, or the archive failing: still linkable.
	for _, id := range []string{"8", "9"} {
		result, err := c.SearchCreators(context.Background(), s, "creator:patreon:"+id, 1)
		if err != nil || len(result.Creators) != 1 || result.Creators[0].ID != id || result.Creators[0].Name != "" {
			t.Fatalf("creator %s = %+v %v", id, result, err)
		}
	}
}

func TestSearchCreatorsExactUsesLoadedDirectory(t *testing.T) {
	s := testSource("kemono")
	calls := 0
	c := testClient(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Path != "/api/v1/creators" {
			t.Fatalf("unexpected request %s", r.URL)
		}
		return response(http.StatusOK, `[{"id":"42","name":"Directory Name","service":"fanbox"}]`), nil
	})
	if _, err := c.SearchCreators(context.Background(), s, "directory", 1); err != nil {
		t.Fatal(err)
	}
	result, err := c.SearchCreators(context.Background(), s, "creator:fanbox:42", 1)
	if err != nil || len(result.Creators) != 1 || result.Creators[0].Name != "Directory Name" || calls != 1 {
		t.Fatalf("%+v %v calls=%d", result, err, calls)
	}
}
