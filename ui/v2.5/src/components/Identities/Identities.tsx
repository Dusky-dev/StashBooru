import { type ReactNode, useEffect, useRef, useState } from "react";
import {
  Alert,
  Button,
  ButtonGroup,
  Dropdown,
  Form,
  Modal,
} from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import { Link, useHistory, useLocation } from "react-router-dom";
import { useMediaQuery } from "src/utils/screen";
import {
  type IdentityKind,
  type IdentityPage,
  type ProviderIdentity,
  identityMessages,
  identityName,
  identityPaths,
  identityRequest,
} from "./identityApi";
import { FollowAction } from "../Following/FollowAction";
import {
  type IdentityGroup,
  type IdentityGroupPage,
  IdentityGroupCard,
} from "./IdentityGroupCard";
import { IdentityResolution } from "./IdentityResolution";
import { IdentitySiteLink } from "./IdentitySiteLink";
import "./styles.scss";

interface ScanState {
  jobID: number;
  status: string;
  scanned: number;
  observations: number;
  skipped: number;
  error?: string;
}
const kinds: IdentityKind[] = ["artist", "character", "copyright"];
const scanStates = ["queued", "running", "completed", "cancelled", "failed"];

function siteName(row: ProviderIdentity, kind: IdentityKind) {
  return row.form === "account" && row.label === row.target
    ? ""
    : identityName(row.label, kind);
}

export default function Identities() {
  const intl = useIntl();
  const location = useLocation();
  const history = useHistory();
  const params = new URLSearchParams(location.search);
  const kind = kinds.find((k) => k === params.get("kind")) ?? "artist";
  // Links to one site name or record keep the full list; the default view
  // groups the unconnected names.
  const view =
    params.get("view") === "all" ||
    params.has("identity") ||
    params.has("entity") ||
    params.has("state")
      ? "all"
      : "connect";
  const [page, setPage] = useState<IdentityPage>();
  const [groups, setGroups] = useState<IdentityGroupPage>();
  const [error, setError] = useState("");
  const [notice, setNotice] = useState<ReactNode>("");
  const [epoch, setEpoch] = useState(0);
  const [selected, setSelected] = useState<string[]>([]);
  const [other, setOther] = useState<IdentityGroup>();
  // Phones show the decision as a dialog, opened by a button rather than
  // by ticking a row, so several rows can still be ticked first.
  const [dialogOpen, setDialogOpen] = useState(false);
  const panelChanged = useRef(false);
  const [busy, setBusy] = useState(false);
  const [showRejected, setShowRejected] = useState(false);
  const [scan, setScan] = useState<ScanState>();
  const pending = useRef<AbortController>();
  const resolution = useRef<HTMLElement>(null);
  const autoSelected = useRef("");
  const phone = useMediaQuery("(max-width: 760px)");
  const chosen =
    view === "connect"
      ? (other?.rows ?? [])
      : (page?.items.filter((row) => selected.includes(row.id)) ?? []);
  const anchor = chosen[0];
  const search = location.search;
  const scanning = scan?.status === "queued" || scan?.status === "running";
  const kindName = intl.formatMessage({ id: identityMessages[kind].one });
  const kindPlural = intl.formatMessage({ id: identityMessages[kind].many });
  const filtered = !!(
    params.get("q") ||
    params.get("state") ||
    params.has("identity") ||
    params.has("entity") ||
    params.has("after")
  );
  const m = (id: string, values?: Record<string, string | number>) =>
    intl.formatMessage({ id: `identity_sources.page.${id}` }, values);

  useEffect(() => () => pending.current?.abort(), []);
  useEffect(() => {
    const controller = new AbortController();
    setPage(undefined);
    setGroups(undefined);
    setSelected([]);
    setOther(undefined);
    setDialogOpen(false);
    // An explicit refresh after a decision must reload even with unchanged URL.
    void epoch;
    const p = new URLSearchParams(search);
    if (view === "connect") {
      const q = new URLSearchParams({ kind });
      if (p.get("q")) q.set("q", p.get("q") ?? "");
      if (p.get("after")) q.set("after", p.get("after") ?? "");
      void identityRequest<IdentityGroupPage>(
        `identities/groups?${q}`,
        controller.signal
      )
        .then((data) => {
          if (!controller.signal.aborted) setGroups(data);
        })
        .catch((e: unknown) => {
          if (!controller.signal.aborted) setError(String(e));
        });
      return () => controller.abort();
    }
    p.delete("view");
    if (!p.has("kind")) p.set("kind", kind);
    void identityRequest<IdentityPage>(
      `identities/list?${p}`,
      controller.signal
    )
      .then((data) => {
        if (controller.signal.aborted) return;
        setPage(data);
        const id = p.get("identity");
        const row = data.items.find((item) => item.id === id);
        if (row && autoSelected.current !== search) {
          autoSelected.current = search;
          setSelected([row.id]);
          setDialogOpen(true);
        }
      })
      .catch((e: unknown) => {
        if (!controller.signal.aborted) setError(String(e));
      });
    return () => controller.abort();
  }, [search, epoch, view, kind]);

  useEffect(() => {
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    async function poll() {
      try {
        const data = await identityRequest<ScanState>(
          "identities/scan",
          controller.signal
        );
        if (controller.signal.aborted) return;
        setScan(data);
        if (data.status === "queued" || data.status === "running")
          timer = setTimeout(() => void poll(), 1000);
        else if (scanning) setEpoch((v) => v + 1);
      } catch (e) {
        if (!controller.signal.aborted) setError(String(e));
      }
    }
    void poll();
    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [scanning]);

  function navigate(values: Record<string, string>) {
    setError("");
    const p = new URLSearchParams(values);
    history.push(`/identities?${p}`);
  }
  function scrollToPanel() {
    if (phone) return;
    requestAnimationFrame(() =>
      resolution.current?.scrollIntoView({
        behavior: "smooth",
        block: "start",
      })
    );
  }
  function review(row: ProviderIdentity, open = true) {
    setNotice("");
    setError("");
    setSelected([row.id]);
    if (open) {
      setDialogOpen(true);
      scrollToPanel();
    }
  }
  function closePanel() {
    setSelected([]);
    setOther(undefined);
    setDialogOpen(false);
    // A "Not this" inside Other… changes the group's suggestion.
    if (panelChanged.current && view === "connect") setEpoch((v) => v + 1);
    panelChanged.current = false;
  }
  async function scanAction(action: string) {
    const controller = new AbortController();
    pending.current?.abort();
    pending.current = controller;
    setBusy(true);
    setError("");
    try {
      const data = await identityRequest<ScanState>(
        "identities/scan",
        controller.signal,
        { action, jobID: scan?.jobID }
      );
      if (!controller.signal.aborted) setScan(data);
    } catch (e) {
      if (!controller.signal.aborted) setError(String(e));
    } finally {
      if (!controller.signal.aborted) setBusy(false);
    }
  }
  async function discard() {
    if (!window.confirm(m("collect.clear_confirm", { kind: kindName }))) return;
    const controller = new AbortController();
    pending.current = controller;
    setBusy(true);
    setError("");
    try {
      const data = await identityRequest<{ discarded: number }>(
        "identities/update",
        controller.signal,
        { action: "discard", kind }
      );
      if (!controller.signal.aborted) {
        setNotice(m("collect.cleared", { count: data.discarded }));
        setEpoch((v) => v + 1);
      }
    } catch (e) {
      if (!controller.signal.aborted) setError(String(e));
    } finally {
      if (!controller.signal.aborted) setBusy(false);
    }
  }
  function connected(group: IdentityGroup, name: string, entityID: number) {
    setOther(undefined);
    // The last card of a page is gone but other names remain: show them.
    if (
      groups &&
      groups.total > 1 &&
      groups.groups.every((item) => item === group)
    ) {
      if (groups.next) setEpoch((value) => value + 1);
      else if (params.has("after"))
        navigate(
          params.get("q") ? { kind, q: params.get("q") ?? "" } : { kind }
        );
    }
    setGroups((old) =>
      old
        ? {
            ...old,
            total: Math.max(0, old.total - 1),
            groups: old.groups.filter((item) => item !== group),
          }
        : old
    );
    setNotice(
      intl.formatMessage(
        { id: "identity_sources.page.group.connected" },
        {
          count: group.rows.length,
          name: entityID ? (
            <Link to={`${identityPaths[kind]}/${entityID}`}>{name}</Link>
          ) : (
            name
          ),
        }
      )
    );
  }

  const panel = anchor && (
    <>
      <IdentityResolution
        key={chosen.map((row) => row.id).join(":")}
        selected={chosen}
        kind={kind}
        showRejected={showRejected}
        onBusyChange={setBusy}
        onChanged={(rows) => {
          panelChanged.current = true;
          // Keep the new versions after the panel closes.
          const fresh = (row: ProviderIdentity) =>
            rows.find((item) => item.id === row.id) ?? row;
          setPage((old) => old && { ...old, items: old.items.map(fresh) });
          setGroups(
            (old) =>
              old && {
                ...old,
                groups: old.groups.map((item) => ({
                  ...item,
                  rows: item.rows.map(fresh),
                })),
              }
          );
          setOther((old) => old && { ...old, rows: old.rows.map(fresh) });
        }}
        onSaved={() => {
          setBusy(false);
          setNotice(m("saved"));
          panelChanged.current = false;
          closePanel();
          setEpoch((value) => value + 1);
        }}
      />
      <div className="identity-toolbar mt-2">
        <Button variant="link" size="sm" disabled={busy} onClick={closePanel}>
          {m(view === "connect" ? "panel.close" : "panel.clear_selection")}
        </Button>
        {view === "all" && (
          <Button
            variant="link"
            size="sm"
            disabled={busy}
            onClick={() => {
              const same = siteName(anchor, kind).toLowerCase();
              setSelected(
                page?.items
                  .filter(
                    (row) =>
                      row.id === anchor.id ||
                      (same && siteName(row, kind).toLowerCase() === same)
                  )
                  .map((row) => row.id) ?? []
              );
            }}
          >
            {m("panel.select_same")}
          </Button>
        )}
      </div>
    </>
  );

  return (
    <div className="identity-page container-fluid py-3">
      <h2>
        <FormattedMessage id="identity_sources.title" />
      </h2>
      <p className="identity-intro">{m("intro", { kinds: m("kinds") })}</p>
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
      <div className="identity-toolbar mb-3">
        <ButtonGroup className="identity-kinds" aria-label={m("kind_switcher")}>
          {kinds.map((value) => (
            <Button
              key={value}
              variant={kind === value ? "primary" : "secondary"}
              aria-pressed={kind === value}
              disabled={busy}
              onClick={() =>
                navigate(
                  view === "all"
                    ? { kind: value, view: "all" }
                    : { kind: value }
                )
              }
            >
              {intl.formatMessage({ id: identityMessages[value].many })}
            </Button>
          ))}
        </ButtonGroup>
        <ButtonGroup className="identity-views" aria-label={m("view.label")}>
          <Button
            variant={view === "connect" ? "primary" : "secondary"}
            aria-pressed={view === "connect"}
            disabled={busy}
            onClick={() => navigate({ kind })}
          >
            {groups && !params.get("q")
              ? m("view.connect_count", { count: groups.total })
              : m("view.connect")}
          </Button>
          <Button
            variant={view === "all" ? "primary" : "secondary"}
            aria-pressed={view === "all"}
            disabled={busy}
            onClick={() => navigate({ kind, view: "all" })}
          >
            {m("view.all")}
          </Button>
        </ButtonGroup>
        <Dropdown className="ml-auto">
          <Dropdown.Toggle variant="secondary" disabled={busy}>
            {m("more.label")}
          </Dropdown.Toggle>
          <Dropdown.Menu>
            <Dropdown.ItemText className="text-muted small identity-more-help">
              {m("collect.help")}
            </Dropdown.ItemText>
            <Dropdown.Item
              as="button"
              disabled={scanning}
              onClick={() => void scanAction("start")}
            >
              {m("collect.scan")}
            </Dropdown.Item>
            {scanning && (
              <Dropdown.Item
                as="button"
                onClick={() => void scanAction("cancel")}
              >
                {m("collect.cancel")}
              </Dropdown.Item>
            )}
            <Dropdown.Item
              as="button"
              onClick={() => setShowRejected((value) => !value)}
            >
              {m(showRejected ? "more.hide_rejected" : "more.show_rejected")}
            </Dropdown.Item>
            <Dropdown.Divider />
            <Dropdown.Item
              as="button"
              className="text-danger"
              disabled={scanning}
              onClick={() => void discard()}
            >
              {m("collect.clear", { kind: kindName })}
            </Dropdown.Item>
          </Dropdown.Menu>
        </Dropdown>
      </div>
      {scan && scan.status !== "idle" && (
        <p className="mb-3" role="status">
          {m(
            `collect.status.${scanStates.includes(scan.status) ? scan.status : "other"}`,
            {
              status: scan.status,
              scanned: scan.scanned,
              found: scan.observations,
              skipped: scan.skipped,
            }
          )}{" "}
          {scan.error}
        </p>
      )}
      <Form
        className="identity-toolbar mb-3"
        key={search}
        onSubmit={(event) => {
          event.preventDefault();
          const data = new FormData(event.currentTarget);
          const values: Record<string, string> = {
            kind,
            q: String(data.get("q") ?? ""),
          };
          if (view === "all") {
            values.view = "all";
            values.state = String(data.get("state") ?? "");
          }
          navigate(values);
        }}
      >
        <Form.Control
          aria-label={m("filter.label")}
          name="q"
          defaultValue={params.get("q") ?? ""}
          maxLength={80}
          placeholder={m("filter.placeholder")}
        />
        {view === "all" && (
          <Form.Control
            as="select"
            aria-label={m("filter.state")}
            name="state"
            defaultValue={params.get("state") ?? ""}
          >
            <option value="">{m("filter.all")}</option>
            <option value="unresolved">{m("filter.unconnected")}</option>
            <option value="linked">{m("filter.connected")}</option>
          </Form.Control>
        )}
        <Button type="submit" variant="secondary" disabled={busy}>
          {m("filter.submit")}
        </Button>
        {filtered && (
          <Button
            variant="secondary"
            onClick={() =>
              navigate(view === "all" ? { kind, view: "all" } : { kind })
            }
          >
            {m("filter.show_all", { kinds: kindPlural })}
          </Button>
        )}
      </Form>
      {phone && view === "all" && selected.length > 0 && !dialogOpen && (
        <Button className="mb-3" onClick={() => setDialogOpen(true)}>
          {m("panel.open_selected", { count: selected.length })}
        </Button>
      )}
      <div className="identity-layout">
        {view === "connect" ? (
          <section aria-label={m("group.list_label")}>
            {!groups && !error && <p>{m("group.loading")}</p>}
            {groups?.truncated && (
              <Alert variant="info">{m("group.truncated")}</Alert>
            )}
            {groups?.groups.length === 0 && (
              <p>
                {params.get("q")
                  ? m("group.empty_filtered")
                  : m("group.empty", { kind: kindName })}
              </p>
            )}
            {groups?.groups.map((group) => (
              <IdentityGroupCard
                key={group.key || group.rows[0]?.id}
                group={group}
                kind={kind}
                disabled={busy}
                onBusyChange={setBusy}
                onConnected={connected}
                onChanged={(changed) =>
                  setGroups((old) =>
                    old
                      ? {
                          ...old,
                          groups: old.groups.map((item) =>
                            item === group ? changed : item
                          ),
                        }
                      : old
                  )
                }
                onConflict={(message) => {
                  setError(message);
                  setEpoch((value) => value + 1);
                }}
                onOther={(item) => {
                  setNotice("");
                  setError("");
                  setOther(item);
                  scrollToPanel();
                }}
              />
            ))}
            {groups?.next && (
              <Button
                variant="secondary"
                disabled={busy}
                onClick={() => {
                  const p = new URLSearchParams(search);
                  p.set("after", groups.next);
                  history.push(`/identities?${p}`);
                }}
              >
                {m("next_page")}
              </Button>
            )}
          </section>
        ) : (
          <section aria-label={m("list_label")}>
            {!page && !error && <p>{m("loading")}</p>}
            {page?.items.length === 0 && (
              <p>
                {filtered
                  ? m("empty_filtered")
                  : m("empty", { kind: kindName })}
              </p>
            )}
            {page?.items.map((row) => {
              const name = siteName(row, kind) || m("row.unnamed_account");
              const active = selected.includes(row.id);
              return (
                <article
                  key={row.id}
                  className={`identity-row${active ? " selected" : ""}`}
                >
                  <div className="identity-row-head">
                    <Form.Check
                      id={`identity-${row.id}`}
                      aria-label={m("row.select", {
                        name,
                        site: row.sourceName,
                      })}
                      checked={active}
                      disabled={busy}
                      onChange={(event) => {
                        // Read now: React clears currentTarget before the
                        // state updater below runs.
                        const checked = event.currentTarget.checked;
                        if (checked && selected.length === 0)
                          review(row, false);
                        else
                          setSelected((old) =>
                            checked
                              ? [...old, row.id]
                              : old.filter((id) => id !== row.id)
                          );
                      }}
                    />
                    <h5>{name}</h5>
                    <IdentitySiteLink row={row} />
                    <span className="ml-auto" />
                    <FollowAction
                      instance={row.instance}
                      engine={row.engine}
                      kind={kind}
                      target={row.target}
                      identityID={row.id}
                      siteName={row.sourceName}
                    />
                    <Button
                      variant={row.entityID ? "secondary" : "primary"}
                      size="sm"
                      disabled={busy}
                      onClick={() => review(row)}
                    >
                      {m(row.entityID ? "row.change" : "row.connect")}
                    </Button>
                  </div>
                  <p className="mb-1">
                    {row.entityID ? (
                      <Link to={`${identityPaths[kind]}/${row.entityID}`}>
                        {m("row.connected", { name: row.entityName })}
                      </Link>
                    ) : (
                      <span className="text-muted">{m("row.unconnected")}</span>
                    )}
                  </p>
                  {kind === "character" && row.context && (
                    <p className="mb-1">
                      {m("row.seen_with", { names: row.context })}
                    </p>
                  )}
                  <details>
                    <summary>
                      <FormattedMessage id="identity_sources.source_details" />
                    </summary>
                    <p>
                      {m("row.form", { site: row.sourceName, form: row.form })}
                    </p>
                    <code>{row.target}</code>
                    <p>{m("row.label", { label: row.label })}</p>
                  </details>
                </article>
              );
            })}
            {page?.next && (
              <Button
                variant="secondary"
                disabled={busy}
                onClick={() => {
                  const p = new URLSearchParams(search);
                  p.set("after", page.next);
                  history.push(`/identities?${p}`);
                }}
              >
                {m("next_page")}
              </Button>
            )}
          </section>
        )}
        {!phone && (
          <aside
            ref={resolution}
            className="identity-resolution-panel"
            aria-label={m("panel.label")}
          >
            {panel || (
              <p className="identity-placeholder text-muted">
                {m(
                  view === "connect"
                    ? "group.placeholder"
                    : "panel.placeholder",
                  { kind: kindName }
                )}
              </p>
            )}
          </aside>
        )}
      </div>
      {phone && (
        <Modal
          show={!!anchor && (view === "connect" || dialogOpen)}
          onHide={() => {
            if (!busy) closePanel();
          }}
          className="identity-dialog"
          backdropClassName="identity-dialog-backdrop"
          aria-label={m("panel.label")}
        >
          <Modal.Body>{panel}</Modal.Body>
        </Modal>
      )}
    </div>
  );
}
