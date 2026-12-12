import { useEffect, useState } from "react";
import { Alert, Button } from "react-bootstrap";
import { useIntl } from "react-intl";
import { Link, useHistory, useLocation } from "react-router-dom";
import { IdentityConnectionsDialog } from "./IdentityConnectionsDialog";
import { IdentitySiteLink } from "./IdentitySiteLink";
import {
  type IdentityKind,
  type ProviderIdentity,
  identityName,
  identityPaths,
  identityRequest,
} from "./identityApi";

export interface IdentityRecord {
  id: number;
  name: string;
  links: ProviderIdentity[];
}
interface IdentityRecordPage {
  items: IdentityRecord[];
  next: string;
}

/** The name a link is posted under on its site, or its key if unnamed. */
function linkName(row: ProviderIdentity, kind: IdentityKind) {
  const label = row.label?.trim();
  return label && label !== row.target
    ? identityName(label, kind)
    : identityName(row.target, kind);
}

/**
 * Identities starts from the user's own records: each Artist (or Character,
 * Copyright) with the site names linked to it. Names seen while browsing
 * are never listed here.
 */
export function IdentityRecordList({
  kind,
  kindName,
  disabled,
}: {
  kind: IdentityKind;
  kindName: string;
  disabled?: boolean;
}) {
  const intl = useIntl();
  const location = useLocation();
  const history = useHistory();
  const search = location.search;
  const [page, setPage] = useState<IdentityRecordPage>();
  const [error, setError] = useState("");
  const [epoch, setEpoch] = useState(0);
  const [manage, setManage] = useState<IdentityRecord>();
  const m = (id: string, values?: Record<string, string | number>) =>
    intl.formatMessage({ id: `identity_sources.records.${id}` }, values);

  useEffect(() => {
    void epoch; // A saved link reloads the list.
    const controller = new AbortController();
    const p = new URLSearchParams(search);
    const q = new URLSearchParams({ kind });
    for (const key of ["q", "after"]) {
      const value = p.get(key);
      if (value) q.set(key, value);
    }
    const links = p.get("links");
    if (links === "none") q.set("state", "unlinked");
    if (links === "some") q.set("state", "linked");
    setPage(undefined);
    setError("");
    void identityRequest<IdentityRecordPage>(
      `identities/records?${q}`,
      controller.signal
    )
      .then((data) => {
        if (!controller.signal.aborted) setPage(data);
      })
      .catch((e: unknown) => {
        if (!controller.signal.aborted) setError(String(e));
      });
    return () => controller.abort();
  }, [search, kind, epoch]);

  const params = new URLSearchParams(search);
  const filtered = !!(params.get("q") || params.get("links"));
  return (
    <section aria-label={m("list_label", { kinds: kindName })}>
      {error && (
        <Alert variant="danger" role="alert">
          {error}
        </Alert>
      )}
      {!page && !error && <p>{m("loading")}</p>}
      {page?.items.length === 0 && (
        <p>
          {filtered
            ? m("empty_filtered")
            : m("empty", { kind: kindName.toLowerCase() })}
        </p>
      )}
      {page?.items.map((record) => (
        <article key={record.id} className="identity-record">
          <div className="identity-row-head">
            <h5>
              <Link to={`${identityPaths[kind]}/${record.id}`}>
                {record.name}
              </Link>
            </h5>
            <span className="ml-auto" />
            <Button
              variant={record.links.length ? "secondary" : "primary"}
              size="sm"
              disabled={disabled}
              aria-label={m("manage_named", { name: record.name })}
              onClick={() => setManage(record)}
            >
              {m(record.links.length ? "manage" : "add")}
            </Button>
          </div>
          {record.links.length ? (
            <ul className="identity-record-links">
              {record.links.map((row) => (
                <li key={row.id}>
                  <IdentitySiteLink row={row} />{" "}
                  <span className="identity-record-link-name">
                    {linkName(row, kind)}
                  </span>
                </li>
              ))}
            </ul>
          ) : (
            <p className="text-muted mb-0">{m("no_links")}</p>
          )}
        </article>
      ))}
      {page?.next && (
        <Button
          variant="secondary"
          disabled={disabled}
          onClick={() => {
            const p = new URLSearchParams(search);
            p.set("after", page.next);
            history.push(`/identities?${p}`);
          }}
        >
          {intl.formatMessage({ id: "identity_sources.page.next_page" })}
        </Button>
      )}
      {manage && (
        <IdentityConnectionsDialog
          key={`${kind}:${manage.id}`}
          kind={kind}
          entity={{ id: manage.id, name: manage.name }}
          onHide={() => setManage(undefined)}
          onSaved={() => setEpoch((value) => value + 1)}
        />
      )}
    </section>
  );
}
