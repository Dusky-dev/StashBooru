package api

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/stashapp/stash/pkg/booru"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/studio"
)

// linkCreatedImportRecords links each Character, Artist or Copyright that a
// download just created to its name on the site the post came from, so the
// record's Identities page shows that site and later downloads of the same
// name join it. Only tags that arrived with a category reach this point:
// uncategorized sites such as Paheal keep plain Tags and link nothing.
//
// A name whose link was decided before (unlinked, or linked elsewhere) is
// left alone. A full identity cache never fails the download.
func linkCreatedImportRecords(ctx context.Context, store models.ProviderIdentityReaderWriter, source booru.Source, created []taggingCreatedRecord, labels map[string]string) error {
	if store == nil {
		return nil
	}
	for _, record := range created {
		target := record.RawName
		if !models.IdentityKind(record.Kind) || record.EntityID < 1 || !models.IdentityText(target, 1024) {
			continue
		}
		label, rank := labels[target], 2
		if label == "" {
			label, rank = target, 0
		}
		rows, err := store.Observe(ctx, []models.IdentityObservation{identityObservation(source, record.Kind, target, label, "", rank)})
		if errors.Is(err, models.ErrIdentityLimit) || errors.Is(err, models.ErrIdentityInvalid) {
			continue
		}
		if err != nil {
			return err
		}
		row := rows[0]
		// Version 1 means nobody has linked, unlinked or rejected it yet.
		if row.EntityID != 0 || row.Version != 1 {
			continue
		}
		if _, err := store.Decide(ctx, "link", models.IdentityDecision{ID: row.ID, Version: row.Version, EntityID: record.EntityID}); err != nil && !errors.Is(err, models.ErrIdentityConflict) {
			return err
		}
	}
	return nil
}

// archiveCreatorDefaultLabel is the label a Pawchive/Kemono post gives its
// creator tag before the display name is known, such as "patreon/57393445".
func archiveCreatorDefaultLabel(target string) string {
	service, id, ok := archiveCreatorParts(target)
	if !ok {
		return ""
	}
	return service + "/" + id
}

// archiveCreatorDisplayName returns a creator's real display name from a
// download tag or from the name stored while browsing, or "" when neither
// knows it.
func archiveCreatorDisplayName(tag booru.Tag, stored string) string {
	for _, name := range []string{tag.Label, stored} {
		name = strings.TrimSpace(name)
		if name != "" && name != tag.Name && name != archiveCreatorDefaultLabel(tag.Name) && models.IdentityText(name, 200) {
			return name
		}
	}
	return ""
}

// archiveCreatorArtists names new Pawchive/Kemono Artists after the
// creator's display name instead of creator:service:id. It runs inside the
// import write transaction, before the shared resolver, and makes no network
// requests. A creator whose account is already linked keeps that link; if
// the linked Artist is still named creator:service:id it is renamed when the
// name is free. Otherwise the account is linked to the Artist with exactly
// that name, unless that Artist already has another account on the same
// service (a different person), in which case "Name (service)" is used.
// No alias is added: the link makes later downloads join the Artist. When no
// display name is known the shared resolver creates the creator:service:id
// Artist as before, and the link added after it is renamed on a later
// download.
//
// It returns the display names by creator key, for the identity labels.
func archiveCreatorArtists(ctx context.Context, repository models.Repository, source booru.Source, tags []booru.Tag) (map[string]string, error) {
	names := map[string]string{}
	store := repository.ProviderIdentity
	if store == nil || !booru.ArchiveCreatorEngine(source.Engine) {
		return names, nil
	}
	for _, tag := range tags {
		service, _, ok := archiveCreatorParts(tag.Name)
		if !ok || tag.Category != "artist" || identityForm(source, "artist", tag.Name) != "account" {
			continue
		}
		row, err := store.Lookup(ctx, source.Instance(), "artist", "account", tag.Name)
		if err != nil {
			return nil, err
		}
		stored := ""
		if row != nil {
			stored = row.Label
		}
		name := archiveCreatorDisplayName(tag, stored)
		if name == "" {
			continue
		}
		names[tag.Name] = name
		if row != nil && row.EntityID != 0 {
			if err := renameArchiveCreatorArtist(ctx, repository, row.EntityID, tag.Name, name); err != nil {
				return nil, err
			}
			continue
		}
		if row != nil && row.Version != 1 {
			// The owner unlinked it on purpose: leave it to the resolver.
			continue
		}
		artistID, err := archiveCreatorArtist(ctx, repository, source, service, name)
		if err != nil {
			return nil, err
		}
		if artistID == 0 {
			continue
		}
		if err := linkCreatedImportRecords(ctx, store, source, []taggingCreatedRecord{{Kind: "artist", RawName: tag.Name, EntityID: artistID}}, names); err != nil {
			return nil, err
		}
	}
	return names, nil
}

// archiveCreatorArtist returns the Artist for a creator's display name,
// creating it when needed, or 0 when that Artist is ignored.
func archiveCreatorArtist(ctx context.Context, repository models.Repository, source booru.Source, service, name string) (int, error) {
	for _, candidate := range []string{name, name + " (" + service + ")"} {
		existing, err := repository.Studio.FindByName(ctx, candidate, true)
		if err != nil {
			return 0, err
		}
		if existing == nil {
			created := models.NewCreateStudioInput()
			created.Name = candidate
			created.Aliases = models.NewRelatedStrings([]string{})
			created.URLs = models.NewRelatedStrings([]string{})
			if err := studio.ValidateCreate(ctx, created, repository.Studio); err != nil {
				// The name is another Artist's alias: try the next form,
				// then fall back to the shared resolver.
				continue
			}
			if err := repository.Studio.Create(ctx, &created); err != nil {
				return 0, err
			}
			return created.ID, nil
		}
		other, err := hasOtherServiceAccount(ctx, repository.ProviderIdentity, source, service, existing.ID)
		if err != nil {
			return 0, err
		}
		if other {
			continue
		}
		if existing.Ignored {
			return 0, nil
		}
		return existing.ID, nil
	}
	return 0, nil
}

// hasOtherServiceAccount reports whether an Artist already has a creator
// account on this archive and service, such as another creator:patreon:N.
func hasOtherServiceAccount(ctx context.Context, store models.ProviderIdentityReaderWriter, source booru.Source, service string, artistID int) (bool, error) {
	after := int64(0)
	for {
		rows, err := store.List(ctx, models.IdentityFilter{Kind: "artist", EntityID: artistID, After: after, Limit: 50})
		if err != nil {
			return false, err
		}
		for _, row := range rows {
			rowService, _, ok := archiveCreatorParts(row.Target)
			if ok && row.Form == "account" && row.Instance == source.Instance() && rowService == service {
				return true, nil
			}
			after = row.ID
		}
		if len(rows) < 50 {
			return false, nil
		}
	}
}

// renameArchiveCreatorArtist renames an Artist still named after its
// creator key, as downloads before this change named them, when no other
// Artist has the display name.
func renameArchiveCreatorArtist(ctx context.Context, repository models.Repository, artistID int, target, name string) error {
	artist, err := repository.Studio.Find(ctx, artistID)
	if err != nil || artist == nil || artist.Name != target {
		return err
	}
	existing, err := repository.Studio.FindByName(ctx, name, true)
	if err != nil || existing != nil {
		return err
	}
	if err := studio.EnsureStudioNameUnique(ctx, artistID, name, repository.Studio); err != nil {
		// The name is another Artist's alias: keep the creator key.
		return nil
	}
	partial := models.NewStudioPartial()
	partial.ID = artistID
	partial.Name = models.NewOptionalString(name)
	_, err = repository.Studio.UpdatePartial(ctx, partial)
	return err
}

// archiveCreatorLookupBudget bounds the display-name lookups a download makes
// before importing; a slow archive only means the creator key is used.
const archiveCreatorLookupBudget = 5 * time.Second

// withArchiveCreatorNames fills in Pawchive/Kemono creator display names as
// tag labels before the import transaction, from the client's cache or one
// profile request per creator. Failures leave the tag as it was.
func (rs booruBrowserRoutes) withArchiveCreatorNames(ctx context.Context, source booru.Source, post booru.Post) booru.Post {
	namer, ok := rs.client.(creatorNamer)
	if !ok || !post.ImportTags || !booru.ArchiveCreatorEngine(source.Engine) {
		return post
	}
	ctx, cancel := context.WithTimeout(ctx, archiveCreatorLookupBudget)
	defer cancel()
	tags := append([]booru.Tag(nil), post.Tags...)
	for i, tag := range tags {
		service, id, ok := archiveCreatorParts(tag.Name)
		if !ok || tag.Category != "artist" {
			continue
		}
		name, err := namer.LookupCreatorName(ctx, source, service, id)
		if err == nil && name != "" {
			tags[i].Label = name
		}
	}
	post.Tags = tags
	return post
}
