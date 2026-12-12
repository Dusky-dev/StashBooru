import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyboardEvent,
} from "react";
import { Alert, Button, Modal } from "react-bootstrap";
import { FormattedMessage } from "react-intl";
import { Link } from "react-router-dom";
import type { BooruSource } from "../BooruBrowser/browser";
import { IdentityFindOnSite } from "./IdentityFindOnSite";
import { IdentityResolution } from "./IdentityResolution";
import { IdentitySiteLink } from "./IdentitySiteLink";
import { IdentitySplitRecords } from "./IdentitySplitRecords";
import {
  type IdentityKind,
  type IdentityPage,
  type ProviderIdentity,
  identityLabels,
  identityRequest,
} from "./identityApi";
import "./styles.scss";

/** Shows a provider's display name beside its stored key, such as a creator ID. */
export function IdentityName({
  row,
}: {
  row: Pick<ProviderIdentity, "label" | "target">;
}) {
  const label = row.label?.trim();
  return (
    <>
      {label && label !== row.target && <>{label} </>}
      <code>{row.target}</code>
    </>
  );
}

export interface SourceTarget {
  source: BooruSource;
  target: string;
  label?: string;
  identityID?: string;
}
export function IdentityConnectionsDialog({
  kind,
  target,
  entity,
  onHide,
  onSaved,
}: {
  kind: IdentityKind;
  target?: SourceTarget;
  entity?: { id: number; name: string };
  onHide: () => void;
  onSaved?: () => void;
}) {
  const [current, setCurrent] = useState<ProviderIdentity>();
  const [resolvedID, setResolvedID] = useState(target?.identityID);
  const [items, setItems] = useState<ProviderIdentity[]>([]);
  const [next, setNext] = useState("");
  const [after, setAfter] = useState("");
  const [epoch, setEpoch] = useState(0);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const busyRef = useRef(busy);
  busyRef.current = busy;
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [adding, setAdding] = useState(false);
  const [sources, setSources] = useState<BooruSource[]>([]);
  const [sourceError, setSourceError] = useState("");
  const pending = useRef<AbortController>();
  const entityID = entity?.id;
  const identityID = target?.identityID;
  const targetText = target?.target;
  const targetLabel = target?.label;
  const targetSource = target?.source.id;
  const targetInstance = target?.source.instance;
  useEffect(() => () => pending.current?.abort(), []);
  useEffect(() => {
    void epoch; // Reload after a saved decision or an explicit retry.
    const controller = new AbortController();
    setLoading(true);
    setError("");
    async function load() {
      if (targetSource) {
        const row = identityID
          ? (
              await identityRequest<IdentityPage>(
                `identities/list?${new URLSearchParams({ kind, identity: identityID })}`,
                controller.signal
              )
            ).items[0]
          : await identityRequest<ProviderIdentity>(
              "identities/update",
              controller.signal,
              {
                action: "observe",
                kind,
                source: targetSource,
                instance: targetInstance,
                target: targetText,
                label: targetLabel,
              }
            );
        if (
          !row ||
          row.target !== targetText ||
          row.instance !== targetInstance
        )
          throw new Error(
            "This source name is no longer available. Reload the provider post and retry."
          );
        if (!controller.signal.aborted) {
          setCurrent(row);
          setResolvedID(row.id);
        }
      } else if (entityID) {
        const params = new URLSearchParams({ kind, entity: String(entityID) });
        if (after) params.set("after", after);
        const page = await identityRequest<IdentityPage>(
          `identities/list?${params}`,
          controller.signal
        );
        if (!controller.signal.aborted) {
          setItems((old) => (after ? [...old, ...page.items] : page.items));
          setNext(page.next);
        }
      }
    }
    void load()
      .catch((e: unknown) => {
        if (!controller.signal.aborted) setError(String(e));
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [
    kind,
    entityID,
    identityID,
    targetText,
    targetLabel,
    targetSource,
    targetInstance,
    after,
    epoch,
  ]);

  useEffect(() => {
    if (!adding) return;
    const controller = new AbortController();
    setSources([]);
    setSourceError("");
    void identityRequest<BooruSource[]>(
      "booru-browser/sources",
      controller.signal
    )
      .then((data) => {
        if (!controller.signal.aborted) setSources(data);
      })
      .catch((e: unknown) => {
        if (!controller.signal.aborted) setSourceError(String(e));
      });
    return () => controller.abort();
  }, [adding]);

  // Some global listeners handle Escape before the modal's React handlers.
  // Guard both key phases while a write is in flight, including React 18 roots.
  useLayoutEffect(() => {
    if (!busy) return;
    const blockEscape = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      event.preventDefault();
      event.stopPropagation();
      event.stopImmediatePropagation();
    };
    window.addEventListener("keydown", blockEscape, true);
    window.addEventListener("keyup", blockEscape, true);
    return () => {
      window.removeEventListener("keydown", blockEscape, true);
      window.removeEventListener("keyup", blockEscape, true);
    };
  }, [busy]);

  function saved(rows: ProviderIdentity[]) {
    setBusy(false);
    setCurrent(undefined);
    setNotice(
      rows[0]?.entityID
        ? `Connected to ${rows[0].entityName}.`
        : "Connection removed."
    );
    if (entityID) {
      setAfter("");
      setEpoch((value) => value + 1);
    }
    onSaved?.();
  }
  return (
    <Modal
      show
      size="lg"
      scrollable
      keyboard={false}
      onKeyDownCapture={(event: ReactKeyboardEvent<HTMLDivElement>) => {
        if (event.key !== "Escape") return;
        event.preventDefault();
        event.stopPropagation();
        if (!busyRef.current) onHide();
      }}
      backdrop={busy ? "static" : true}
      backdropClassName="identity-dialog-backdrop"
      className="identity-dialog"
      aria-labelledby="identity-dialog-title"
      onHide={() => {
        if (!busyRef.current) onHide();
      }}
    >
      <Modal.Header closeButton={!busy}>
        <Modal.Title id="identity-dialog-title">
          {entity ? (
            <FormattedMessage
              id="identity_sources.dialog_title"
              values={{ name: entity.name }}
            />
          ) : (
            `Connect ${identityLabels[kind]}`
          )}
        </Modal.Title>
      </Modal.Header>
      <Modal.Body>
        {error && (
          <Alert variant="danger" role="alert">
            {error}
          </Alert>
        )}
        {notice && (
          <Alert variant="success" role="status">
            {notice}
          </Alert>
        )}
        {loading && <p>Loading provider connections…</p>}
        {!loading && error && (
          <Button
            variant="secondary"
            onClick={() => setEpoch((value) => value + 1)}
          >
            Retry loading connections
          </Button>
        )}
        {!loading && current ? (
          <>
            {entity && (
              <Button
                variant="secondary"
                className="mb-3"
                disabled={busy}
                onClick={() => setCurrent(undefined)}
              >
                Back to connections
              </Button>
            )}
            <IdentityResolution
              key={current.id}
              selected={[current]}
              kind={kind}
              entity={entity}
              onBusyChange={setBusy}
              onSaved={saved}
            />
          </>
        ) : !loading && entity ? (
          <>
            {items.length === 0 && (
              <p>
                No site linked yet. Use Link a site to find their name on
                another site.
              </p>
            )}
            <ul className="identity-targets">
              {items.map((row) => (
                <li key={row.id}>
                  <IdentitySiteLink row={row} link={false} />{" "}
                  <IdentityName row={row} />{" "}
                  <Button
                    size="sm"
                    variant="secondary"
                    disabled={busy}
                    onClick={() => {
                      setCurrent(row);
                      setNotice("");
                    }}
                  >
                    Manage {row.target}
                  </Button>
                </li>
              ))}
            </ul>
            {entity && items.length > 0 && (
              <IdentitySplitRecords
                kind={kind}
                entity={entity}
                items={items}
                onMerged={() => {
                  setAfter("");
                  setEpoch((value) => value + 1);
                  onSaved?.();
                }}
              />
            )}
            {next && (
              <Button
                className="mb-3"
                variant="secondary"
                disabled={busy}
                onClick={() => setAfter(next)}
              >
                More connections
              </Button>
            )}
            <div>
              <Button
                variant="secondary"
                disabled={busy}
                onClick={() => {
                  setAdding((value) => !value);
                  setError("");
                }}
              >
                {adding ? "Cancel" : "Link a site"}
              </Button>
            </div>
            {adding && entity && (
              <>
                {sourceError && (
                  <Alert variant="danger" className="mt-3">
                    {sourceError} Close and reopen Link a site to retry.
                  </Alert>
                )}
                <IdentityFindOnSite
                  kind={kind}
                  entity={entity}
                  sources={sources}
                  links={items}
                  busy={busy}
                  onBusyChange={setBusy}
                  onLinked={(row) => {
                    setAdding(false);
                    saved([row]);
                  }}
                />
              </>
            )}
          </>
        ) : null}
      </Modal.Body>
      <Modal.Footer>
        <Link
          className={`btn btn-link${busy ? " disabled" : ""}`}
          aria-disabled={busy}
          tabIndex={busy ? -1 : 0}
          to={`/identities?kind=${kind}${entity ? `&entity=${entity.id}` : resolvedID ? `&identity=${resolvedID}` : ""}`}
        >
          Advanced reconciliation
        </Link>
        <Button variant="secondary" disabled={busy} onClick={onHide}>
          Close
        </Button>
      </Modal.Footer>
    </Modal>
  );
}
