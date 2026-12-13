package sqlite

import "testing"

func TestStashBooruSchemaIncludesCharacterDedupDecisions(t *testing.T) {
	if appSchemaVersion < 103 {
		t.Fatalf("schema version %d does not include Character dedup decisions 103", appSchemaVersion)
	}
}

func TestStashBooruSchemaIncludesCharacterVariantMigration(t *testing.T) {
	if appSchemaVersion < 95 {
		t.Fatalf("schema version %d does not include P05 Character migration 95", appSchemaVersion)
	}
}

func TestStashBooruSchemaIncludesFollowMigration(t *testing.T) {
	if appSchemaVersion < 98 {
		t.Fatalf("schema version %d does not include follow migration 98", appSchemaVersion)
	}
}

func TestStashBooruSchemaIncludesFollowingFeedMigration(t *testing.T) {
	if appSchemaVersion < 99 {
		t.Fatalf("schema version %d does not include Following migration 99", appSchemaVersion)
	}
}

func TestStashBooruSchemaIncludesProviderIdentityMigration(t *testing.T) {
	if appSchemaVersion < 100 {
		t.Fatalf("schema version %d does not include provider identity migration 100", appSchemaVersion)
	}
}

func TestStashBooruSchemaIncludesTagThumbnailMigration(t *testing.T) {
	if appSchemaVersion < 101 {
		t.Fatalf("schema version %d does not include tag thumbnail migration 101", appSchemaVersion)
	}
}

func TestStashBooruSchemaIncludesImageEmbeddingCleanupMigration(t *testing.T) {
	if appSchemaVersion < 102 {
		t.Fatalf("schema version %d does not include image embedding cleanup migration 102", appSchemaVersion)
	}
}

func TestStashBooruSchemaIncludesIgnoredMetadata(t *testing.T) {
	if appSchemaVersion < 104 {
		t.Fatalf("schema version %d does not include ignored metadata migration 104", appSchemaVersion)
	}
}

func TestSchemaVersionIncludesMissingSince(t *testing.T) {
	if appSchemaVersion < 105 {
		t.Fatalf("schema version %d does not include missing_since migration 105", appSchemaVersion)
	}
}

func TestSchemaVersionIncludesFingerprintsPending(t *testing.T) {
	if appSchemaVersion < 106 {
		t.Fatalf("schema version %d does not include fingerprints_pending migration 106", appSchemaVersion)
	}
}

func TestSchemaVersionIncludesStudioParentIndex(t *testing.T) {
	if appSchemaVersion < 107 {
		t.Fatalf("schema version %d does not include studio parent index migration 107", appSchemaVersion)
	}
}

func TestStashBooruSchemaIncludesCreatedAtIndexes(t *testing.T) {
	if appSchemaVersion < 108 {
		t.Fatalf("schema version %d does not include created_at indexes 108", appSchemaVersion)
	}
}
