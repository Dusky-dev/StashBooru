import React, { useCallback, useEffect, useRef, useState } from "react";
import { Alert, Button, Col, Form, Row, Table } from "react-bootstrap";
import { FormattedMessage, IntlShape, useIntl } from "react-intl";
import { Link } from "react-router-dom";
import { FileSize } from "../Shared/FileSize";

export interface CacheBudgetCache {
  id: string;
  sizeGiB: number | null;
  usageBytes: number;
  limitBytes: number;
  ownLimitBytes: number;
}

export interface CacheBudgetStatus {
  active: boolean;
  totalGiB: number;
  caches: CacheBudgetCache[];
  error?: string;
}

interface CacheTrim {
  id: string;
  usageBytes: number;
  limitBytes: number;
}

const endpoint = "image/cache-budget";
const changedEvent = "stashbooru-cache-budget-changed";

async function readBudget(response: Response): Promise<CacheBudgetStatus> {
  if (!response.ok) {
    throw new Error((await response.text()) || response.statusText);
  }
  const value = (await response.json()) as CacheBudgetStatus;
  if (!value || !Array.isArray(value.caches)) {
    throw new Error("unexpected cache size response");
  }
  return value;
}

const GiB = 1024 ** 3;

/** Tells every cache size control to read the sizes again. */
export function notifyCacheBudgetChanged() {
  window.dispatchEvent(new Event(changedEvent));
}

function trimMessage(intl: IntlShape, trims: CacheTrim[]) {
  const list = trims
    .map((trim) =>
      intl.formatMessage(
        { id: "config.cache_budget.trim_item" },
        {
          name: intl.formatMessage({
            id: `config.cache_budget.caches.${trim.id}`,
          }),
          usage: intl.formatNumber(trim.usageBytes / GiB, {
            maximumFractionDigits: 2,
          }),
          limit: intl.formatNumber(trim.limitBytes / GiB, {
            maximumFractionDigits: 2,
          }),
        }
      )
    )
    .join("\n");
  return intl.formatMessage(
    { id: "config.cache_budget.trim_confirm" },
    { list }
  );
}

/**
 * Saves cache sizes, asking before caches over their new limit are trimmed.
 * Resolves to null when the user cancels.
 */
export async function postCacheBudget(
  intl: IntlShape,
  body: { totalGiB: number; sizes: Record<string, number | null> }
): Promise<CacheBudgetStatus | null> {
  let confirm = false;
  for (;;) {
    const response = await fetch(endpoint, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ ...body, confirm }),
    });
    if (response.status === 409 && !confirm) {
      const { trims } = (await response.json()) as { trims: CacheTrim[] };
      if (!window.confirm(trimMessage(intl, trims))) return null;
      confirm = true;
      continue;
    }
    const value = await readBudget(response);
    notifyCacheBudgetChanged();
    // Trimming runs as a job; show the usage it leaves.
    window.setTimeout(notifyCacheBudgetChanged, 3000);
    return value;
  }
}

/** Saves one cache's size within the main cache size, keeping the others. */
export async function saveBudgetCacheSize(
  intl: IntlShape,
  id: string,
  gib: number | null
): Promise<CacheBudgetStatus | null> {
  const current = await readBudget(await fetch(endpoint));
  const sizes: Record<string, number | null> = Object.fromEntries(
    current.caches.map((cache) => [cache.id, cache.sizeGiB])
  );
  sizes[id] = gib;
  // With the main size off the rows are own limits; change only this one.
  return postCacheBudget(intl, {
    totalGiB: current.totalGiB,
    sizes: current.totalGiB > 0 ? sizes : { [id]: gib },
  });
}

/** Reads whether the main cache size governs the per-cache limits. */
export function useCacheBudget(): CacheBudgetStatus | undefined {
  const [status, setStatus] = useState<CacheBudgetStatus>();
  useEffect(() => {
    const controller = new AbortController();
    const load = () =>
      fetch(endpoint, { signal: controller.signal })
        .then(readBudget)
        .then(setStatus)
        .catch(() => {});
    load();
    window.addEventListener(changedEvent, load);
    return () => {
      controller.abort();
      window.removeEventListener(changedEvent, load);
    };
  }, []);
  return status;
}

/** Where the unified cache sizes are set. */
export const cacheSizesLink = "/settings?tab=system#cache-sizes";

/**
 * Links a per-cache limit to the unified cache sizes. With `limitBytes` the
 * main cache size sets the limit and explains why the input is read-only;
 * without it the cache keeps its own limit and the note offers the shared one.
 */
export const CacheBudgetNote: React.FC<{ limitBytes?: number }> = ({
  limitBytes,
}) => (
  <Form.Text
    muted
    className={
      limitBytes === undefined
        ? "cache-budget-note cache-budget-note-own"
        : "cache-budget-note"
    }
  >
    <FormattedMessage
      id={
        limitBytes === undefined
          ? "config.cache_budget.own"
          : "config.cache_budget.managed"
      }
      values={{
        limit: limitBytes === undefined ? "" : <FileSize size={limitBytes} />,
        link: (
          <Link to={cacheSizesLink}>
            <FormattedMessage id="config.cache_budget.heading" />
          </Link>
        ),
      }}
    />
  </Form.Text>
);

/** Settings that hold a cache's own limit, for caches set on a settings page. */
const ownLimitLinks: Record<string, string> = {
  trash: "/settings?tab=tasks#trash",
};

/** The limit in force for one cache, when the main cache size is in use. */
export function budgetLimit(
  status: CacheBudgetStatus | undefined,
  id: string
): number | undefined {
  if (!status?.active) return undefined;
  return status.caches.find((cache) => cache.id === id)?.limitBytes;
}

/** One cache's entry, when the main cache size is in use. */
export function budgetCache(
  status: CacheBudgetStatus | undefined,
  id: string
): CacheBudgetCache | undefined {
  if (!status?.active) return undefined;
  return status.caches.find((cache) => cache.id === id);
}

/**
 * A cache's size box in its own menu while the main cache size is in use.
 * It is the same value as the cache's row in Cache sizes; empty shares
 * what is left.
 */
export const BudgetCacheSizeField: React.FC<{
  cache: CacheBudgetCache;
  controlId: string;
  label: React.ReactNode;
  saveLabel: React.ReactNode;
  disabled?: boolean;
}> = ({ cache, controlId, label, saveLabel, disabled }) => {
  const intl = useIntl();
  const saved = cache.sizeGiB === null ? "" : String(cache.sizeGiB);
  const [value, setValue] = useState(saved);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => setValue(saved), [saved]);
  const parsed = parseSize(value);

  async function save() {
    setBusy(true);
    setError("");
    try {
      await saveBudgetCacheSize(intl, cache.id, parsed ?? null);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Row className="align-items-end cache-budget-field">
      <Form.Group as={Col} xs={6} controlId={controlId}>
        <Form.Label>{label}</Form.Label>
        <Form.Control
          className="text-input"
          type="number"
          min={0}
          step={0.25}
          value={value}
          placeholder={intl.formatMessage({
            id: "config.cache_budget.automatic",
          })}
          disabled={disabled || busy}
          isInvalid={parsed === undefined}
          onChange={(e) => setValue(e.currentTarget.value)}
        />
        <CacheBudgetNote limitBytes={cache.limitBytes} />
      </Form.Group>
      <Col className="mb-3">
        <Button
          variant="secondary"
          disabled={disabled || busy || parsed === undefined || value === saved}
          onClick={() => void save()}
        >
          {saveLabel}
        </Button>
      </Col>
      {error && (
        <Col xs={12}>
          <Alert variant="danger">{error}</Alert>
        </Col>
      )}
    </Row>
  );
};

type Draft = { total: string; sizes: Record<string, string> };

const gibText = (bytes: number) =>
  String(Math.round((bytes / GiB) * 100) / 100);

// With the main size on, the rows are the sizes within it; with it off they
// are each cache's own limit, so turning it on starts from those limits.
function toDraft(status: CacheBudgetStatus): Draft {
  const on = status.totalGiB > 0;
  return {
    total: on ? String(status.totalGiB) : "",
    sizes: Object.fromEntries(
      status.caches.map((cache) => {
        if (on) {
          return [
            cache.id,
            cache.sizeGiB === null ? "" : String(cache.sizeGiB),
          ];
        }
        return [
          cache.id,
          cache.ownLimitBytes < 0 ? "" : gibText(cache.ownLimitBytes),
        ];
      })
    ),
  };
}

function parseSize(value: string): number | null | undefined {
  if (value.trim() === "") return null;
  const n = Number(value);
  return Number.isFinite(n) && n >= 0 ? n : undefined;
}

const LimitText: React.FC<{ bytes: number }> = ({ bytes }) =>
  bytes < 0 ? (
    <FormattedMessage id="config.cache_budget.unlimited" />
  ) : (
    <FileSize size={bytes} />
  );

export const CacheBudgetSettings: React.FC = () => {
  const intl = useIntl();
  const [status, setStatus] = useState<CacheBudgetStatus>();
  const [draft, setDraft] = useState<Draft>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(async (signal?: AbortSignal) => {
    const value = await readBudget(await fetch(endpoint, { signal }));
    if (signal?.aborted) return;
    setStatus(value);
    setDraft(toDraft(value));
  }, []);

  // Reload when a cache's own menu changes its size, unless edits are open.
  const dirty = useRef(false);
  useEffect(() => {
    const controller = new AbortController();
    load(controller.signal).catch((cause: unknown) => {
      if (!controller.signal.aborted) setError(String(cause));
    });
    const reload = () => {
      if (!dirty.current) load(controller.signal).catch(() => {});
    };
    window.addEventListener(changedEvent, reload);
    return () => {
      controller.abort();
      window.removeEventListener(changedEvent, reload);
    };
  }, [load]);

  if (!status || !draft) {
    return error ? <Alert variant="danger">{error}</Alert> : null;
  }

  const cacheName = (id: string) =>
    intl.formatMessage({ id: `config.cache_budget.caches.${id}` });
  const total = parseSize(draft.total);
  const sizes = Object.fromEntries(
    Object.entries(draft.sizes).map(([id, v]) => [id, parseSize(v)])
  );
  const valid =
    total !== undefined && Object.values(sizes).every((v) => v !== undefined);
  const changed = JSON.stringify(draft) !== JSON.stringify(toDraft(status));
  dirty.current = changed;
  const on = (total ?? 0) > 0;

  async function save() {
    setBusy(true);
    setError("");
    try {
      const value = await postCacheBudget(intl, {
        totalGiB: total ?? 0,
        sizes: Object.fromEntries(
          Object.entries(sizes).map(([id, v]) => [id, v ?? null])
        ),
      });
      if (value) {
        dirty.current = false;
        setStatus(value);
        setDraft(toDraft(value));
      }
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="cache-budget-settings p-3">
      <p className="sub-heading">
        <FormattedMessage id="config.cache_budget.description" />
      </p>
      <Form.Group className="cache-budget-total">
        <Form.Label htmlFor="cache-budget-total">
          <FormattedMessage id="config.cache_budget.total" />
        </Form.Label>
        <Form.Control
          id="cache-budget-total"
          type="number"
          min={0}
          step={1}
          placeholder={intl.formatMessage({ id: "config.cache_budget.off" })}
          value={draft.total}
          isInvalid={total === undefined}
          onChange={(e) => {
            const value = e.currentTarget.value;
            const wasOn = draft.total.trim() !== "";
            const isOn = value.trim() !== "";
            // Clearing the main size shows the own limits again, so saving
            // it off does not turn the shares into own limits. Setting it
            // again shows the saved sizes, or starts from the own limits.
            let rows = draft.sizes;
            if (wasOn && !isOn)
              rows = toDraft({ ...status, totalGiB: 0 }).sizes;
            else if (!wasOn && isOn && status.totalGiB > 0)
              rows = toDraft(status).sizes;
            setDraft({ total: value, sizes: rows });
          }}
        />
        <Form.Text muted>
          <FormattedMessage id="config.cache_budget.total_help" />
        </Form.Text>
      </Form.Group>
      {status.error && (
        <Alert variant="warning" className="cache-budget-invalid">
          <FormattedMessage
            id="config.cache_budget.ignored"
            values={{ error: status.error }}
          />
        </Alert>
      )}
      <Table size="sm" className="cache-budget-table">
        <thead>
          <tr>
            <th>
              <FormattedMessage id="config.cache_budget.cache" />
            </th>
            <th>
              <FormattedMessage id="config.cache_budget.size" />
            </th>
            <th>
              <FormattedMessage id="config.cache_budget.used" />
            </th>
            <th>
              <FormattedMessage id="config.cache_budget.limit" />
            </th>
          </tr>
        </thead>
        <tbody>
          {status.caches.map((cache) => (
            <tr key={cache.id} data-cache={cache.id}>
              <td>
                {ownLimitLinks[cache.id] ? (
                  <Link
                    to={ownLimitLinks[cache.id]}
                    className="cache-budget-own-link"
                  >
                    {cacheName(cache.id)}
                  </Link>
                ) : (
                  cacheName(cache.id)
                )}
              </td>
              <td>
                <Form.Control
                  size="sm"
                  type="number"
                  min={0}
                  step={0.25}
                  aria-label={intl.formatMessage(
                    { id: "config.cache_budget.size_for" },
                    { name: cacheName(cache.id) }
                  )}
                  placeholder={
                    on
                      ? intl.formatMessage({
                          id: "config.cache_budget.automatic",
                        })
                      : cache.id === "trash"
                        ? intl.formatMessage({
                            id: "config.cache_budget.unlimited",
                          })
                        : ""
                  }
                  value={draft.sizes[cache.id] ?? ""}
                  isInvalid={sizes[cache.id] === undefined}
                  onChange={(e) =>
                    setDraft({
                      ...draft,
                      sizes: {
                        ...draft.sizes,
                        [cache.id]: e.currentTarget.value,
                      },
                    })
                  }
                />
              </td>
              <td>
                <FileSize size={cache.usageBytes} />
              </td>
              <td className="cache-budget-limit">
                <LimitText bytes={cache.limitBytes} />
              </td>
            </tr>
          ))}
        </tbody>
      </Table>
      <Form.Text muted className="mb-2">
        <FormattedMessage id="config.cache_budget.sizes_help" />
      </Form.Text>
      {error && <Alert variant="danger">{error}</Alert>}
      <Button
        className="cache-budget-save"
        disabled={!changed || !valid || busy}
        onClick={() => void save()}
      >
        <FormattedMessage id="actions.save" />
      </Button>
    </div>
  );
};
