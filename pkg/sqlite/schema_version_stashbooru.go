package sqlite

// Keep the fork schema version aligned with its highest embedded migration.
func init() {
	if appSchemaVersion < 110 {
		appSchemaVersion = 110
	}
}
