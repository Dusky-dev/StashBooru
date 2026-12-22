import { useEffect, useState } from "react";
import { type IntlShape, useIntl } from "react-intl";
import { Alert, Button, Form, Spinner } from "react-bootstrap";
import { type BooruSource, readBooruResponse } from "./browser";

export interface DirectoryCreator {
  id: string;
  name: string;
  service: string;
  favorited: number;
  /** Unix seconds; absent when the archive does not say. */
  updated?: number;
  indexed?: number;
}
interface DirectoryPage {
  creators: DirectoryCreator[];
  services?: string[];
  page: number;
  hasMore: boolean;
}

export type CreatorSort = "favorites" | "updated" | "name" | "relevance";

const serviceNames: Record<string, string> = {
  patreon: "Patreon",
  fanbox: "Pixiv Fanbox",
  fantia: "Fantia",
  subscribestar: "SubscribeStar",
  gumroad: "Gumroad",
  boosty: "Boosty",
  afdian: "Afdian",
  dlsite: "DLsite",
  discord: "Discord",
  onlyfans: "OnlyFans",
  fansly: "Fansly",
  candfans: "CandFans",
};

const t = (
  intl: IntlShape,
  id: string,
  defaultMessage: string,
  values?: Record<string, string | number>
) => intl.formatMessage({ id: `booru_browser.${id}`, defaultMessage }, values);

/** Longest name filter the server accepts, in UTF-8 bytes. */
const maxQueryBytes = 128;

function clampBytes(value: string) {
  const encoder = new TextEncoder();
  if (encoder.encode(value).length <= maxQueryBytes) return value;
  let out = "";
  for (const char of value) {
    if (encoder.encode(out + char).length > maxQueryBytes) break;
    out += char;
  }
  return out;
}

export function serviceName(service: string) {
  return serviceNames[service] ?? service;
}

export function compactCount(value: number) {
  if (value < 1000) return String(value);
  if (value < 10000) return `${(value / 1000).toFixed(1).replace(/\.0$/, "")}k`;
  if (value < 1000000) return `${Math.round(value / 1000)}k`;
  return `${(value / 1000000).toFixed(1).replace(/\.0$/, "")}M`;
}

function updatedText(intl: IntlShape, seconds?: number) {
  if (!seconds) return "";
  const days = Math.floor((Date.now() / 1000 - seconds) / 86400);
  if (days < 1) return t(intl, "artists_updated_today", "updated today");
  if (days < 60)
    return t(intl, "artists_updated_days", "updated {count}d ago", {
      count: days,
    });
  if (days < 730)
    return t(intl, "artists_updated_months", "updated {count}mo ago", {
      count: Math.floor(days / 30),
    });
  return t(intl, "artists_updated_years", "updated {count}y ago", {
    count: Math.floor(days / 365),
  });
}

function CreatorIcon({
  source,
  creator,
}: {
  source: BooruSource;
  creator: DirectoryCreator;
}) {
  const [failed, setFailed] = useState(false);
  if (failed)
    return (
      <span className="booru-artist-icon booru-artist-icon-empty" aria-hidden>
        {creator.name.trim().charAt(0).toUpperCase() || "?"}
      </span>
    );
  const params = new URLSearchParams({
    instance: source.instance,
    target: `creator:${creator.service}:${creator.id}`,
  });
  return (
    <img
      className="booru-artist-icon"
      src={`booru-browser/creator-icon?${params}`}
      alt=""
      loading="lazy"
      onError={() => setFailed(true)}
    />
  );
}

/**
 * Artists page for Pawchive and Kemono: the archive's whole artist list,
 * most favorited first, with a name filter, a service filter and paging.
 * Choosing an artist browses their posts.
 */
export function CreatorDirectory({
  source,
  onChoose,
  onClose,
}: {
  source: BooruSource;
  onChoose: (query: string, label: string) => void;
  onClose: () => void;
}) {
  const intl = useIntl();
  const [query, setQuery] = useState("");
  const [service, setService] = useState("");
  const [sort, setSort] = useState<CreatorSort>("favorites");
  const [page, setPage] = useState(1);
  const [result, setResult] = useState<DirectoryPage>();
  const [services, setServices] = useState<string[]>([]);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const trimmed = query.trim();
  const tooShort =
    trimmed !== "" && new TextEncoder().encode(trimmed).length < 2;
  // biome-ignore lint/correctness/useExhaustiveDependencies: Retry explicitly reloads the same page.
  useEffect(() => {
    const controller = new AbortController();
    setError("");
    if (tooShort) {
      setLoading(false);
      return () => controller.abort();
    }
    setLoading(true);
    const timer = window.setTimeout(
      () => {
        const params = new URLSearchParams({
          source: source.id,
          instance: source.instance,
          q: trimmed,
          sort: sort === "relevance" && !trimmed ? "favorites" : sort,
          page: String(page),
          ...(service ? { service } : {}),
        });
        void fetch(`booru-browser/creators?${params}`, {
          signal: controller.signal,
        })
          .then(readBooruResponse<DirectoryPage>)
          .then((value) => {
            if (controller.signal.aborted) return;
            setResult(value);
            if (value.services?.length) setServices(value.services);
          })
          .catch((cause: Error) => {
            if (!controller.signal.aborted) setError(cause.message);
          })
          .finally(() => {
            if (!controller.signal.aborted) setLoading(false);
          });
      },
      trimmed ? 350 : 0
    );
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [
    source.id,
    source.instance,
    trimmed,
    tooShort,
    service,
    sort,
    page,
    attempt,
  ]);

  const pager = (
    <div className="booru-artists-pager">
      <Button
        size="sm"
        variant="secondary"
        disabled={page === 1 || loading}
        onClick={() => setPage((p) => p - 1)}
      >
        {t(intl, "artists_previous", "Previous artists")}
      </Button>
      <span className="small text-muted">
        {t(intl, "artists_page", "Page {page}", { page })}
      </span>
      <Button
        size="sm"
        variant="secondary"
        disabled={!result?.hasMore || loading}
        onClick={() => setPage((p) => p + 1)}
      >
        {t(intl, "artists_more", "More artists")}
      </Button>
    </div>
  );

  return (
    <section
      className="booru-artists"
      aria-label={t(intl, "artists_title", "{source} artists", {
        source: source.name,
      })}
    >
      <div className="booru-artists-header">
        <h3>
          {t(intl, "artists_title", "{source} artists", {
            source: source.name,
          })}
        </h3>
        <Button size="sm" variant="secondary" onClick={onClose}>
          {t(intl, "artists_close", "Close artist list")}
        </Button>
      </div>
      <Form
        className="booru-artists-controls"
        onSubmit={(event) => event.preventDefault()}
      >
        <Form.Group controlId="booru-artists-query">
          <Form.Label>{t(intl, "artists_name", "Name")}</Form.Label>
          <Form.Control
            className="text-input"
            placeholder={t(
              intl,
              "artists_filter_placeholder",
              "Filter artists…"
            )}
            value={query}
            onChange={(event) => {
              // The server takes at most 128 UTF-8 bytes; trim here rather
              // than send a name it would reject.
              const value = clampBytes(event.currentTarget.value);
              // A new name search ranks best matches first; clearing it goes
              // back to most favorited.
              if (!query.trim() && value.trim() && sort === "favorites")
                setSort("relevance");
              if (!value.trim() && sort === "relevance") setSort("favorites");
              setQuery(value);
              setPage(1);
            }}
          />
        </Form.Group>
        <Form.Group controlId="booru-artists-service">
          <Form.Label>{t(intl, "artists_service", "Service")}</Form.Label>
          <Form.Control
            as="select"
            className="input-control"
            value={service}
            onChange={(event) => {
              setService(event.currentTarget.value);
              setPage(1);
            }}
          >
            <option value="">
              {t(intl, "artists_all_services", "All services")}
            </option>
            {services.map((value) => (
              <option key={value} value={value}>
                {serviceName(value)}
              </option>
            ))}
          </Form.Control>
        </Form.Group>
        <Form.Group controlId="booru-artists-sort">
          <Form.Label>{t(intl, "artists_sort", "Sort artists by")}</Form.Label>
          <Form.Control
            as="select"
            className="input-control"
            value={sort}
            onChange={(event) => {
              setSort(event.currentTarget.value as CreatorSort);
              setPage(1);
            }}
          >
            {trimmed && (
              <option value="relevance">
                {t(intl, "artists_sort_relevance", "Best match")}
              </option>
            )}
            <option value="favorites">
              {t(intl, "artists_sort_favorites", "Most favorited")}
            </option>
            <option value="updated">
              {t(intl, "artists_sort_updated", "Recently updated")}
            </option>
            <option value="name">{t(intl, "artists_sort_name", "Name")}</option>
          </Form.Control>
        </Form.Group>
      </Form>
      {tooShort && (
        <p className="small text-muted">
          {t(intl, "artists_too_short", "Type at least two characters.")}
        </p>
      )}
      {loading && (
        <p role="status">
          <Spinner size="sm" animation="border" />{" "}
          {result
            ? t(intl, "artists_loading", "Loading artists…")
            : t(
                intl,
                "artists_loading_first",
                "Loading the artist list (the first load can take a few seconds)…"
              )}
        </p>
      )}
      {error && (
        <Alert variant="warning">
          {error}{" "}
          <Button
            size="sm"
            variant="secondary"
            onClick={() => setAttempt((v) => v + 1)}
          >
            {t(intl, "artists_retry", "Retry")}
          </Button>
        </Alert>
      )}
      {/* Hide the previous page's cards while the next loads, so a click
          can't open an artist from an older filter or page. */}
      {result && !tooShort && !loading && !error && (
        <>
          {!result.creators.length && (
            <p>{t(intl, "artists_none", "No artists matched.")}</p>
          )}
          <ul className="booru-artists-grid">
            {result.creators.map((creator) => (
              <li key={`${creator.service}:${creator.id}`}>
                <button
                  type="button"
                  className="booru-artist-card"
                  title={t(
                    intl,
                    "artists_browse_posts",
                    "Browse posts by {name}",
                    { name: creator.name }
                  )}
                  onClick={() =>
                    onChoose(
                      `creator:${creator.service}:${creator.id}`,
                      creator.name
                    )
                  }
                >
                  <CreatorIcon source={source} creator={creator} />
                  <span className="booru-artist-text">
                    <span className="booru-artist-name">{creator.name}</span>
                    <span className="booru-artist-meta">
                      <span className="booru-artist-service">
                        {serviceName(creator.service)}
                      </span>
                      <span
                        className="booru-artist-favorites"
                        title={t(
                          intl,
                          "artists_favorites_title",
                          "{count} favorites",
                          { count: creator.favorited.toLocaleString() }
                        )}
                      >
                        ♥ {compactCount(creator.favorited)}
                      </span>
                      {creator.updated ? (
                        <span>{updatedText(intl, creator.updated)}</span>
                      ) : null}
                    </span>
                  </span>
                </button>
              </li>
            ))}
          </ul>
          {(page > 1 || result.hasMore) && pager}
        </>
      )}
    </section>
  );
}
