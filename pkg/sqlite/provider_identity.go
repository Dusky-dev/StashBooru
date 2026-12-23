package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/stashapp/stash/pkg/booru"
	"github.com/stashapp/stash/pkg/models"
)

type ProviderIdentityStore struct{}

const identitySelect = `SELECT p.id,p.instance,p.source_id,p.source_name,p.engine,p.source_url,
 p.kind,p.form,p.target,p.label,p.context,p.version,p.updated_at,
 COALESCE(p.studio_id,p.performer_id,p.copyright_id,0) AS entity_id,
 COALESCE(s.name,f.name,c.name,'') AS entity_name
 FROM provider_identities p
 LEFT JOIN studios s ON s.id=p.studio_id
 LEFT JOIN performers f ON f.id=p.performer_id
 LEFT JOIN copyrights c ON c.id=p.copyright_id`

func identityNative(kind string) (table, column, aliases, aliasColumn string) {
	switch kind {
	case "artist":
		return "studios", "studio_id", "studio_aliases", "studio_id"
	case "character":
		return "performers", "performer_id", "performer_aliases", "performer_id"
	case "copyright":
		return "copyrights", "copyright_id", "copyright_aliases", "copyright_id"
	}
	return "", "", "", ""
}

func (s *ProviderIdentityStore) Find(ctx context.Context, id int64) (*models.ProviderIdentity, error) {
	var row models.ProviderIdentity
	err := dbWrapper.Get(ctx, &row, identitySelect+" WHERE p.id=?", id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &row, err
}

func (s *ProviderIdentityStore) Lookup(ctx context.Context, instance, kind, form, target string) (*models.ProviderIdentity, error) {
	var row models.ProviderIdentity
	err := dbWrapper.Get(ctx, &row, identitySelect+" WHERE p.instance=? AND p.kind=? AND p.form=? AND p.target=?", instance, kind, form, target)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &row, err
}

func (s *ProviderIdentityStore) ConnectedTags(ctx context.Context, instance string, targets []string) ([]models.ProviderIdentity, error) {
	var rows []models.ProviderIdentity
	for start := 0; start < len(targets); start += 500 {
		chunk := targets[start:min(start+500, len(targets))]
		args := make([]interface{}, 0, len(chunk)+1)
		args = append(args, instance)
		for _, target := range chunk {
			args = append(args, target)
		}
		var found []models.ProviderIdentity
		query := identitySelect + " WHERE p.instance=? AND p.form='tag'" +
			" AND COALESCE(p.studio_id,p.performer_id,p.copyright_id) IS NOT NULL" +
			" AND p.target IN (?" + strings.Repeat(",?", len(chunk)-1) + ")"
		if err := dbWrapper.Select(ctx, &found, query, args...); err != nil {
			return nil, err
		}
		rows = append(rows, found...)
	}
	return rows, nil
}

func (s *ProviderIdentityStore) Observe(ctx context.Context, input []models.IdentityObservation) ([]models.ProviderIdentity, error) {
	if len(input) > 2000 {
		return nil, models.ErrIdentityInvalid
	}
	// Counted only when something new is added: a saved-metadata scan calls
	// this once per post, mostly for identities that already exist.
	count := -1
	rows := make([]models.ProviderIdentity, 0, len(input))
	for _, o := range input {
		source := booru.Source{ID: o.SourceID, Name: o.SourceName, URL: o.SourceURL, Engine: o.Engine}
		if source.Validate() != nil || source.Instance() != o.Instance || !models.IdentityKind(o.Kind) ||
			(o.Form != "tag" && o.Form != "account") || (o.Form == "account" && o.Kind != "artist") ||
			!models.IdentityText(o.Target, 1024) || !models.IdentityText(o.Label, 200) || len(o.Context) > 4096 || o.LabelRank < 0 || o.LabelRank > 2 {
			return nil, models.ErrIdentityInvalid
		}
		existing, err := s.Lookup(ctx, o.Instance, o.Kind, o.Form, o.Target)
		if err != nil {
			return nil, err
		}
		if existing == nil {
			if count < 0 {
				if err := dbWrapper.Get(ctx, &count, "SELECT COUNT(*) FROM provider_identities"); err != nil {
					return nil, err
				}
			}
			if count >= models.MaxProviderIdentities {
				return nil, models.ErrIdentityLimit
			}
			count++
		}
		_, err = dbWrapper.Exec(ctx, `INSERT INTO provider_identities
 (instance,source_id,source_name,engine,source_url,kind,form,target,label,label_rank,context,updated_at)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
 ON CONFLICT(instance,kind,form,target) DO UPDATE SET
 source_id=CASE WHEN ? THEN provider_identities.source_id ELSE excluded.source_id END,
 source_name=CASE WHEN ? THEN provider_identities.source_name ELSE excluded.source_name END,
 label=CASE WHEN excluded.label_rank>=provider_identities.label_rank THEN excluded.label ELSE provider_identities.label END,
 label_rank=MAX(provider_identities.label_rank,excluded.label_rank),
 context=CASE WHEN excluded.context!='' THEN excluded.context ELSE provider_identities.context END,
 updated_at=excluded.updated_at`,
			o.Instance, o.SourceID, o.SourceName, o.Engine, o.SourceURL, o.Kind, o.Form, o.Target, o.Label, o.LabelRank, o.Context, time.Now().UTC().Format(time.RFC3339Nano), o.PreserveSource, o.PreserveSource)
		if err != nil {
			return nil, err
		}
		row, err := s.Lookup(ctx, o.Instance, o.Kind, o.Form, o.Target)
		if err != nil {
			return nil, err
		}
		rows = append(rows, *row)
	}
	return rows, nil
}

func identityLike(value string) string {
	value = strings.ReplaceAll(value, "!", "!!")
	value = strings.ReplaceAll(value, "%", "!%")
	return "%" + strings.ReplaceAll(value, "_", "!_") + "%"
}

func (s *ProviderIdentityStore) List(ctx context.Context, filter models.IdentityFilter) ([]models.ProviderIdentity, error) {
	if filter.Limit < 1 || filter.Limit > 51 || filter.After < 0 || filter.ID < 0 || filter.EntityID < 0 ||
		(filter.Kind != "" && !models.IdentityKind(filter.Kind)) || len(filter.Query) > 200 ||
		(filter.State != "" && filter.State != "linked" && filter.State != "unresolved") {
		return nil, models.ErrIdentityInvalid
	}
	where := []string{"p.id>?"}
	args := []any{filter.After}
	if filter.ID > 0 {
		where = append(where, "p.id=?")
		args = append(args, filter.ID)
	}
	if filter.Kind != "" {
		where = append(where, "p.kind=?")
		args = append(args, filter.Kind)
	}
	if filter.EntityID > 0 {
		if !models.IdentityKind(filter.Kind) {
			return nil, models.ErrIdentityInvalid
		}
		_, column, _, _ := identityNative(filter.Kind)
		where = append(where, "p."+column+"=?")
		args = append(args, filter.EntityID)
	}
	if filter.State == "linked" {
		where = append(where, "COALESCE(p.studio_id,p.performer_id,p.copyright_id,0)>0")
	}
	if filter.State == "unresolved" {
		where = append(where, "COALESCE(p.studio_id,p.performer_id,p.copyright_id,0)=0")
	}
	if filter.Query != "" {
		where = append(where, "(p.target LIKE ? ESCAPE '!' OR p.label LIKE ? ESCAPE '!' OR COALESCE(s.name,f.name,c.name,'') LIKE ? ESCAPE '!')")
		q := identityLike(filter.Query)
		args = append(args, q, q, q)
	}
	args = append(args, filter.Limit)
	rows := []models.ProviderIdentity{}
	err := dbWrapper.Select(ctx, &rows, identitySelect+" WHERE "+strings.Join(where, " AND ")+" ORDER BY p.id LIMIT ?", args...)
	return rows, err
}

func (s *ProviderIdentityStore) Decide(ctx context.Context, action string, input models.IdentityDecision) (*models.ProviderIdentity, error) {
	if input.ID < 1 || input.Version < 1 || (action != "link" && action != "unlink" && action != "reject" && action != "restore") {
		return nil, models.ErrIdentityInvalid
	}
	row, err := s.Find(ctx, input.ID)
	if err != nil {
		return nil, err
	}
	if row == nil || row.Version != input.Version {
		return nil, models.ErrIdentityConflict
	}
	table, column, _, _ := identityNative(row.Kind)
	if action != "unlink" {
		if input.EntityID < 1 {
			return nil, models.ErrIdentityInvalid
		}
		var found int
		if err := dbWrapper.Get(ctx, &found, "SELECT COUNT(*) FROM "+table+" WHERE id=?", input.EntityID); err != nil {
			return nil, err
		}
		if found != 1 {
			return nil, models.ErrIdentityConflict
		}
	}

	assignment := "version=version+1"
	args := []any{}
	if action == "link" {
		assignment += "," + column + "=?"
		args = append(args, input.EntityID)
	}
	// Rejecting the record it is connected to also disconnects it.
	if action == "unlink" || (action == "reject" && row.EntityID == input.EntityID) {
		assignment += "," + column + "=NULL"
	}
	args = append(args, input.ID, input.Version)
	result, err := dbWrapper.Exec(ctx, "UPDATE provider_identities SET "+assignment+" WHERE id=? AND version=?", args...)
	if err != nil {
		return nil, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected != 1 {
		return nil, models.ErrIdentityConflict
	}
	switch action {
	case "reject":
		_, err = dbWrapper.Exec(ctx, "INSERT OR IGNORE INTO provider_identity_rejections(identity_id,entity_id) VALUES(?,?)", input.ID, input.EntityID)
	case "restore", "link":
		_, err = dbWrapper.Exec(ctx, "DELETE FROM provider_identity_rejections WHERE identity_id=? AND entity_id=?", input.ID, input.EntityID)
	}
	if err != nil {
		return nil, err
	}
	return s.Find(ctx, input.ID)
}

func (s *ProviderIdentityStore) Candidates(ctx context.Context, kind, query string, identityID int64, includeRejected bool) ([]models.IdentityCandidate, error) {
	if !models.IdentityKind(kind) || len(query) > 200 || identityID < 0 {
		return nil, models.ErrIdentityInvalid
	}
	table, column, aliases, aliasColumn := identityNative(kind)
	disambiguation := "''"
	candidateName := "COALESCE(n.name,'')"
	if kind == "character" {
		disambiguation = "COALESCE(n.disambiguation,'')"
		candidateName += "||CASE WHEN COALESCE(n.disambiguation,'')!='' THEN ' ('||n.disambiguation||')' ELSE '' END"
	}
	// Candidate names are evidence for review, never automatic identity proof.
	sqlQuery := fmt.Sprintf(`SELECT n.id,COALESCE(n.name,'') AS name,%s AS disambiguation,
 EXISTS(SELECT 1 FROM provider_identity_rejections r WHERE r.identity_id=? AND r.entity_id=n.id) AS rejected
 FROM %s n WHERE (replace(%s,'_',' ') LIKE ? ESCAPE '!'
 OR EXISTS(SELECT 1 FROM %s a WHERE a.%s=n.id AND replace(a.alias,'_',' ') LIKE ? ESCAPE '!')
 OR EXISTS(SELECT 1 FROM provider_identities p WHERE p.%s=n.id AND (replace(p.target,'_',' ') LIKE ? ESCAPE '!' OR replace(p.label,'_',' ') LIKE ? ESCAPE '!')))`,
		disambiguation, table, candidateName, aliases, aliasColumn, column)
	q := identityLike(strings.ReplaceAll(query, "_", " "))
	args := []any{identityID, q, q, q, q}
	if !includeRejected {
		sqlQuery += " AND NOT EXISTS(SELECT 1 FROM provider_identity_rejections r WHERE r.identity_id=? AND r.entity_id=n.id)"
		args = append(args, identityID)
	}
	sqlQuery += " ORDER BY n.name COLLATE NOCASE,n.id LIMIT 51"
	rows := []models.IdentityCandidate{}
	err := dbWrapper.Select(ctx, &rows, sqlQuery, args...)
	return rows, err
}

// SplitRecords lists other native records whose full name equals one of the
// entity's connected source names with underscores as spaces, such as an
// "aki99 (artist)" Artist created before "aki99_(artist)" was connected.
// A disambiguated Character matches only when the source name includes it.
func (s *ProviderIdentityStore) SplitRecords(ctx context.Context, kind string, entityID int) ([]models.IdentityCandidate, error) {
	if !models.IdentityKind(kind) || entityID < 1 {
		return nil, models.ErrIdentityInvalid
	}
	table, column, _, _ := identityNative(kind)
	disambiguation := "''"
	fullName := "COALESCE(n.name,'')"
	if kind == "character" {
		disambiguation = "COALESCE(n.disambiguation,'')"
		fullName += "||CASE WHEN COALESCE(n.disambiguation,'')!='' THEN ' ('||n.disambiguation||')' ELSE '' END"
	}
	rows := []models.IdentityCandidate{}
	err := dbWrapper.Select(ctx, &rows, fmt.Sprintf(`SELECT n.id,COALESCE(n.name,'') AS name,%s AS disambiguation,0 AS rejected
 FROM %s n WHERE n.id!=? AND EXISTS(SELECT 1 FROM provider_identities p
 WHERE p.%s=? AND (lower(trim(replace(p.target,'_',' ')))=lower(%s)
   OR lower(trim(replace(p.label,'_',' ')))=lower(%s)))
 ORDER BY n.name COLLATE NOCASE,n.id`, disambiguation, table, column, fullName, fullName), entityID, entityID)
	return rows, err
}

// Explicit unlink/reject decisions and bound identifiers are never discarded.
func (s *ProviderIdentityStore) DiscardUnresolved(ctx context.Context, kind string) (int64, error) {
	if !models.IdentityKind(kind) {
		return 0, models.ErrIdentityInvalid
	}
	result, err := dbWrapper.Exec(ctx, `DELETE FROM provider_identities WHERE kind=? AND version=1
      AND studio_id IS NULL AND performer_id IS NULL AND copyright_id IS NULL
      AND NOT EXISTS(SELECT 1 FROM provider_identity_rejections r WHERE r.identity_id=provider_identities.id)`, kind)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// Each term is evaluated across an entity's complete alias/identifier set.
// A row join makes a negative term pass through a different connected row.
func (qb *queryBuilder) parseIdentityQueryString(kind, query string) {
	table, column, aliases, aliasColumn := identityNative(kind)
	match := fmt.Sprintf(`(COALESCE(%s.name,'') LIKE ?
      OR EXISTS(SELECT 1 FROM %s a WHERE a.%s=%s.id AND a.alias LIKE ?)
      OR EXISTS(SELECT 1 FROM provider_identities p WHERE p.%s=%s.id AND (p.target LIKE ? OR p.label LIKE ?)))`,
		table, aliases, aliasColumn, table, column, table)
	addTerm := func(term string) { value := like(term); qb.addArg(value, value, value, value) }
	specs := models.ParseSearchString(query)
	for _, term := range specs.MustHave {
		qb.addWhere(match)
		addTerm(term)
	}
	for _, term := range specs.MustNot {
		qb.addWhere("NOT " + match)
		addTerm(term)
	}
	for _, set := range specs.AnySets {
		clauses := []string{}
		for _, term := range set {
			clauses = append(clauses, match)
			addTerm(term)
		}
		if len(clauses) > 0 {
			qb.addWhere("(" + strings.Join(clauses, " OR ") + ")")
		}
	}
}

// Unresolved lists a kind's unconnected identities, oldest first, for
// grouping by name. At most limit rows.
func (s *ProviderIdentityStore) Unresolved(ctx context.Context, kind string, limit int) ([]models.ProviderIdentity, error) {
	if !models.IdentityKind(kind) || limit < 1 {
		return nil, models.ErrIdentityInvalid
	}
	rows := []models.ProviderIdentity{}
	err := dbWrapper.Select(ctx, &rows, identitySelect+" WHERE p.kind=? AND COALESCE(p.studio_id,p.performer_id,p.copyright_id,0)=0 ORDER BY p.id LIMIT ?", kind, limit)
	return rows, err
}

func identityExact(value string) string {
	value = strings.ReplaceAll(value, "!", "!!")
	value = strings.ReplaceAll(value, "%", "!%")
	return strings.ReplaceAll(value, "_", "!_")
}

// ExactMatches lists native records whose name, alias or connection on
// another site is exactly name (case-insensitive, underscores as spaces;
// for Artists also with an "(artist)" suffix). Rejected marks a record that
// one of identityIDs has rejected. At most limit rows. These are
// suggestions for review only; nothing is linked here.
func (s *ProviderIdentityStore) ExactMatches(ctx context.Context, kind, name string, identityIDs []int64, limit int) ([]models.IdentityCandidate, error) {
	if !models.IdentityKind(kind) || name == "" || len(name) > 200 || len(identityIDs) > 100 || limit < 1 {
		return nil, models.ErrIdentityInvalid
	}
	table, column, aliases, aliasColumn := identityNative(kind)
	disambiguation := "''"
	fullName := "COALESCE(n.name,'')"
	if kind == "character" {
		disambiguation = "COALESCE(n.disambiguation,'')"
		fullName += "||CASE WHEN COALESCE(n.disambiguation,'')!='' THEN ' ('||n.disambiguation||')' ELSE '' END"
	}
	spellings := []string{identityExact(name)}
	if kind == "artist" {
		spellings = append(spellings, identityExact(name+" (artist)"))
	}
	match := func(expr string) (string, []any) {
		parts, args := []string{}, []any{}
		for _, spelling := range spellings {
			parts = append(parts, "trim(replace("+expr+",'_',' ')) LIKE ? ESCAPE '!'")
			args = append(args, spelling)
		}
		return "(" + strings.Join(parts, " OR ") + ")", args
	}
	rejected := "0"
	args := []any{}
	if len(identityIDs) > 0 {
		rejected = "EXISTS(SELECT 1 FROM provider_identity_rejections r WHERE r.entity_id=n.id AND r.identity_id IN (" + strings.TrimSuffix(strings.Repeat("?,", len(identityIDs)), ",") + "))"
		for _, id := range identityIDs {
			args = append(args, id)
		}
	}
	// Three single-table scans, one per kind of evidence, rather than
	// per-record subqueries: a page asks this for up to 25 names.
	nameMatch, nameArgs := match(fullName)
	aliasMatch, aliasArgs := match("a.alias")
	labelMatch, labelArgs := match("p.label")
	targetMatch, targetArgs := match("p.target")
	args = append(args, nameArgs...)
	args = append(args, aliasArgs...)
	args = append(args, labelArgs...)
	args = append(args, targetArgs...)
	args = append(args, limit)
	rows := []models.IdentityCandidate{}
	err := dbWrapper.Select(ctx, &rows, fmt.Sprintf(`SELECT n.id,COALESCE(n.name,'') AS name,%s AS disambiguation,%s AS rejected
 FROM %s n WHERE n.id IN (
 SELECT n.id FROM %s n WHERE %s
 UNION SELECT a.%s FROM %s a WHERE %s
 UNION SELECT p.%s FROM provider_identities p WHERE p.%s IS NOT NULL AND (%s OR %s))
 ORDER BY n.name COLLATE NOCASE,n.id LIMIT ?`, disambiguation, rejected, table, table, nameMatch, aliasColumn, aliases, aliasMatch, column, column, labelMatch, targetMatch), args...)
	return rows, err
}

// Records lists a kind's library records by name with their linked site
// names, so Identities can start from the user's own records.
func (s *ProviderIdentityStore) Records(ctx context.Context, filter models.IdentityRecordFilter) ([]models.IdentityRecord, error) {
	if !models.IdentityKind(filter.Kind) || filter.Limit < 1 || filter.Limit > 101 || filter.Offset < 0 || len(filter.Query) > 200 ||
		(filter.State != "" && filter.State != "linked" && filter.State != "unlinked") {
		return nil, models.ErrIdentityInvalid
	}
	table, column, aliases, aliasColumn := identityNative(filter.Kind)
	where := []string{"1=1"}
	args := []any{}
	linked := fmt.Sprintf("EXISTS(SELECT 1 FROM provider_identities p WHERE p.%s=t.id)", column)
	switch filter.State {
	case "linked":
		where = append(where, linked)
	case "unlinked":
		where = append(where, "NOT "+linked)
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		where = append(where, fmt.Sprintf(`(t.name LIKE ? ESCAPE '!'
      OR EXISTS(SELECT 1 FROM %s a WHERE a.%s=t.id AND a.alias LIKE ? ESCAPE '!')
      OR EXISTS(SELECT 1 FROM provider_identities p WHERE p.%s=t.id AND (p.target LIKE ? ESCAPE '!' OR p.label LIKE ? ESCAPE '!')))`,
			aliases, aliasColumn, column))
		value := identityLike(q)
		args = append(args, value, value, value, value)
	}
	args = append(args, filter.Limit, filter.Offset)
	records := []models.IdentityRecord{}
	if err := dbWrapper.Select(ctx, &records, "SELECT t.id, t.name FROM "+table+" t WHERE "+strings.Join(where, " AND ")+
		" ORDER BY t.name COLLATE NOCASE, t.id LIMIT ? OFFSET ?", args...); err != nil || len(records) == 0 {
		return records, err
	}
	ids := make([]any, len(records))
	index := map[int]int{}
	for i, record := range records {
		ids[i] = record.ID
		index[record.ID] = i
		records[i].Links = []models.ProviderIdentity{}
	}
	links := []models.ProviderIdentity{}
	if err := dbWrapper.Select(ctx, &links, identitySelect+" WHERE p."+column+" IN (?"+strings.Repeat(",?", len(ids)-1)+
		") ORDER BY p.source_name COLLATE NOCASE, p.id", ids...); err != nil {
		return nil, err
	}
	for _, link := range links {
		if i, ok := index[link.EntityID]; ok {
			records[i].Links = append(records[i].Links, link)
		}
	}
	return records, nil
}
