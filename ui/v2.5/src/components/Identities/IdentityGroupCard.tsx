import { type ReactNode, useEffect, useRef, useState } from "react";
import { Alert, Button } from "react-bootstrap";
import { useIntl } from "react-intl";
import { Link } from "react-router-dom";
import {
  type IdentityCandidate,
  type IdentityKind,
  type ProviderIdentity,
  IdentityRequestError,
  identityMessages,
  identityPaths,
  identityRequest,
} from "./identityApi";
import { IdentitySiteLink } from "./IdentitySiteLink";

/** Unconnected site names that share one name across sites. */
export interface IdentityGroup {
  key: string;
  name: string;
  rows: ProviderIdentity[];
  more: number;
  matches: IdentityCandidate[];
  rejectedMatches: number;
}
export interface IdentityGroupPage {
  groups: IdentityGroup[];
  next: string;
  total: number;
  truncated: boolean;
}

function matchName(match: IdentityCandidate) {
  return match.disambiguation
    ? `${match.name} (${match.disambiguation})`
    : match.name;
}

/**
 * One name to connect: its best existing match with Connect / Not this /
 * Other…, or Create when no record has the name. Nothing links by itself.
 */
export function IdentityGroupCard({
  group,
  kind,
  disabled,
  onBusyChange,
  onConnected,
  onChanged,
  onConflict,
  onOther,
}: {
  group: IdentityGroup;
  kind: IdentityKind;
  disabled: boolean;
  onBusyChange: (busy: boolean) => void;
  onConnected: (group: IdentityGroup, name: string, entityID: number) => void;
  onChanged: (group: IdentityGroup) => void;
  onConflict: (message: string) => void;
  onOther: (group: IdentityGroup) => void;
}) {
  const intl = useIntl();
  const [busy, setLocalBusy] = useState(false);
  const [error, setError] = useState("");
  const pending = useRef<AbortController>();
  useEffect(() => () => pending.current?.abort(), []);
  const m = (id: string, values?: Record<string, string | number>) =>
    intl.formatMessage({ id: `identity_sources.page.group.${id}` }, values);
  const kindName = intl.formatMessage({ id: identityMessages[kind].one });
  const kindPlural = intl.formatMessage({ id: identityMessages[kind].many });
  const name = group.name || m("unnamed");
  const off = disabled || busy;

  async function decide(
    action: "link" | "create" | "reject",
    match?: IdentityCandidate
  ) {
    const controller = new AbortController();
    pending.current?.abort();
    pending.current = controller;
    setLocalBusy(true);
    onBusyChange(true);
    setError("");
    try {
      const rows = await identityRequest<ProviderIdentity[]>(
        "identities/update",
        controller.signal,
        {
          action,
          kind,
          name: group.name,
          changes: group.rows.map((row) => ({
            id: row.id,
            version: row.version,
            entityID: match?.id ?? 0,
          })),
        }
      );
      if (controller.signal.aborted) return;
      // Clear busy first: a Connect removes this card, and an unmounted
      // card could not clear the page's busy state afterwards.
      setLocalBusy(false);
      onBusyChange(false);
      if (action === "reject" && match) {
        // Each decision bumps the rows' versions: keep the returned ones.
        onChanged({
          ...group,
          rows,
          matches: group.matches.filter((item) => item.id !== match.id),
          rejectedMatches: group.rejectedMatches + 1,
        });
      } else {
        onConnected(
          group,
          rows[0]?.entityName || (match ? matchName(match) : group.name),
          rows[0]?.entityID ?? match?.id ?? 0
        );
      }
    } catch (e) {
      if (controller.signal.aborted) return;
      setLocalBusy(false);
      onBusyChange(false);
      if (e instanceof IdentityRequestError && e.status === 409)
        onConflict(e.message);
      else setError(String(e));
    }
  }

  const other = (
    <Button
      variant="link"
      size="sm"
      disabled={off}
      onClick={() => onOther(group)}
    >
      {m("other")}
    </Button>
  );
  const recordLink = (match: IdentityCandidate) => (
    <Link
      target="_blank"
      rel="noreferrer"
      to={`${identityPaths[kind]}/${match.id}`}
    >
      {matchName(match)}
    </Link>
  );

  let suggestion: ReactNode;
  if (group.matches.length === 1) {
    const match = group.matches[0];
    suggestion = (
      <>
        <p className="mb-2">
          {intl.formatMessage(
            { id: "identity_sources.page.group.match" },
            { kind: kindName, name: recordLink(match) }
          )}
        </p>
        <div className="identity-toolbar">
          <Button
            size="sm"
            disabled={off}
            onClick={() => void decide("link", match)}
          >
            {m("connect")}
          </Button>
          <Button
            variant="secondary"
            size="sm"
            disabled={off}
            onClick={() => void decide("reject", match)}
          >
            {m("not_this")}
          </Button>
          {other}
        </div>
      </>
    );
  } else if (group.matches.length > 1) {
    suggestion = (
      <>
        <p className="mb-2">{m("matches", { kinds: kindPlural })}</p>
        <ul className="identity-group-matches">
          {group.matches.map((match) => (
            <li key={match.id}>
              {recordLink(match)}
              <Button
                size="sm"
                disabled={off}
                onClick={() => void decide("link", match)}
              >
                {m("connect")}
              </Button>
            </li>
          ))}
        </ul>
        <div className="identity-toolbar">{other}</div>
      </>
    );
  } else if (group.key && group.rejectedMatches === 0) {
    suggestion = (
      <>
        <p className="mb-2">{m("no_match", { kind: kindName, name })}</p>
        <div className="identity-toolbar">
          <Button
            size="sm"
            disabled={off}
            onClick={() => void decide("create")}
          >
            {m("create", { kind: kindName })}
          </Button>
          {other}
        </div>
      </>
    );
  } else {
    suggestion = (
      <>
        <p className="mb-2 text-muted">
          {group.key
            ? m("rejected", { kind: kindName })
            : m("unnamed_help", { kind: kindName })}
        </p>
        <div className="identity-toolbar">
          <Button
            variant="secondary"
            size="sm"
            disabled={off}
            onClick={() => onOther(group)}
          >
            {m("choose")}
          </Button>
        </div>
      </>
    );
  }

  return (
    <article
      className="identity-group"
      aria-label={name}
      data-identity-group={group.key || group.rows[0]?.id}
    >
      <h5>{name}</h5>
      <ul className="identity-group-sites">
        {group.rows.map((row) => (
          <li key={row.id}>
            <IdentitySiteLink row={row} />
            {kind === "character" && row.context && (
              <span className="text-muted">
                {" "}
                {m("seen_with", { names: row.context })}
              </span>
            )}
          </li>
        ))}
        {group.more > 0 && <li>{m("more_rows", { count: group.more })}</li>}
      </ul>
      {error && (
        <Alert variant="danger" role="alert">
          {error}
        </Alert>
      )}
      {suggestion}
    </article>
  );
}
