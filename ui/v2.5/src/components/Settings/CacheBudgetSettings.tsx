import React, { useCallback, useEffect, useState } from "react";
import { Alert, Button, Form, Table } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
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
  conversion_trials: "/settings?tab=processing#converter-trial-cache",
};

/** The limit in force for one cache, when the main cache size is in use. */
export function budgetLimit(
  status: CacheBudgetStatus | undefined,
  id: string
): number | undefined {
  if (!status?.active) return undefined;
  return status.caches.find((cache) => cache.id === id)?.limitBytes;
}

type Draft = { total: string; sizes: Record<string, string> };

function toDraft(status: CacheBudgetStatus): Draft {
  return {
    total: status.totalGiB > 0 ? String(status.totalGiB) : "",
    sizes: Object.fromEntries(
      status.caches.map((cache) => [
        cache.id,
        cache.sizeGiB === null ? "" : String(cache.sizeGiB),
      ])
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

  useEffect(() => {
    const controller = new AbortController();
    load(controller.signal).catch((cause: unknown) => {
      if (!controller.signal.aborted) setError(String(cause));
    });
    return () => controller.abort();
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

  async function save(confirm = false) {
    setBusy(true);
    setError("");
    try {
      const response = await fetch(endpoint, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ totalGiB: total ?? 0, sizes, confirm }),
      });
      if (response.status === 409) {
        const { trims } = (await response.json()) as { trims: CacheTrim[] };
        const list = trims
          .map((trim) =>
            intl.formatMessage(
              { id: "config.cache_budget.trim_item" },
              {
                name: cacheName(trim.id),
                usage: intl.formatNumber(trim.usageBytes / 1024 ** 3, {
                  maximumFractionDigits: 2,
                }),
                limit: intl.formatNumber(trim.limitBytes / 1024 ** 3, {
                  maximumFractionDigits: 2,
                }),
              }
            )
          )
          .join("\n");
        const message = intl.formatMessage(
          { id: "config.cache_budget.trim_confirm" },
          { list }
        );
        if (window.confirm(message)) {
          setBusy(false);
          await save(true);
        }
        return;
      }
      const value = await readBudget(response);
      setStatus(value);
      setDraft(toDraft(value));
      window.dispatchEvent(new Event(changedEvent));
      // Trimming runs as a job; show the usage it leaves.
      window.setTimeout(() => load().catch(() => {}), 3000);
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
          onChange={(e) => setDraft({ ...draft, total: e.currentTarget.value })}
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
                  placeholder={intl.formatMessage({
                    id: "config.cache_budget.automatic",
                  })}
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
