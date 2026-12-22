import { useEffect, useRef, useState } from "react";
import { Alert, Button, Form } from "react-bootstrap";
import { FormattedMessage } from "react-intl";
import {
  type BooruPost,
  type BooruSource,
  booruMediaURL,
  readBooruResponse,
} from "../BooruBrowser/browser";
import {
  type IdentityKind,
  type ProviderIdentity,
  identityLabels,
  identityName,
  identityRequest,
} from "./identityApi";

/** A name on the chosen site: a tag, or an archive creator account. */
interface SiteName {
  target: string;
  label: string;
  detail: string;
}

/** Archive sites name artists by account (`creator:service:id`). */
const creatorSites = (kind: IdentityKind, source?: BooruSource) =>
  kind === "artist" && ["pawchive", "kemono"].includes(source?.engine ?? "");

/**
 * A creator tag typed as is (creator:patreon:194961034), so it can be linked
 * even when the archive cannot be reached to confirm it.
 */
const creatorTag = (value: string) => {
  const match = /^creator:([a-z][a-z0-9_-]*):([^:/\\\s?#]+)$/i.exec(
    value.trim()
  );
  return match ? `creator:${match[1].toLowerCase()}:${match[2]}` : undefined;
};

const longEnough = (value: string) =>
  new TextEncoder().encode(value.trim()).length >= 2;

/**
 * Finds a record's name on another site, whatever it is called there:
 * search the site's artist directory or tags by any name, check a few of the
 * posts, then link it. Nothing is linked until Link is pressed.
 */
export function IdentityFindOnSite({
  kind,
  entity,
  sources,
  links,
  busy,
  onBusyChange,
  onLinked,
}: {
  kind: IdentityKind;
  entity: { id: number; name: string };
  sources: BooruSource[];
  /** The record's current links, to note a second name on one site. */
  links: ProviderIdentity[];
  busy: boolean;
  onBusyChange: (busy: boolean) => void;
  onLinked: (row: ProviderIdentity) => void;
}) {
  const [sourceID, setSourceID] = useState("");
  const [query, setQuery] = useState(entity.name);
  const [names, setNames] = useState<SiteName[]>();
  const [searching, setSearching] = useState(false);
  const [chosen, setChosen] = useState<SiteName>();
  const [posts, setPosts] = useState<BooruPost[]>();
  const [error, setError] = useState("");
  const pending = useRef<AbortController>();
  const source = sources.find((item) => item.id === sourceID);
  const kindLabel = identityLabels[kind];
  useEffect(() => () => pending.current?.abort(), []);

  // Suggestions for what was typed, on the chosen site.
  useEffect(() => {
    setNames(undefined);
    setError("");
    if (!source || !longEnough(query)) return;
    const controller = new AbortController();
    setSearching(true);
    const timer = window.setTimeout(() => {
      const params = new URLSearchParams({
        source: source.id,
        instance: source.instance,
        q: query.trim(),
      });
      const request = creatorSites(kind, source)
        ? fetch(`booru-browser/creators?${params}&page=1`, {
            signal: controller.signal,
          })
            .then(
              readBooruResponse<{
                creators: { id: string; name: string; service: string }[];
              }>
            )
            .then((data) =>
              data.creators.map((creator) => {
                const target = `creator:${creator.service}:${creator.id}`;
                return {
                  target,
                  label: creator.name || target,
                  detail: `${creator.service} · ${creator.id}`,
                };
              })
            )
        : fetch(
            `booru-browser/autocomplete?${new URLSearchParams({
              source: source.id,
              instance: source.instance,
              q: query.trim().replace(/\s+/g, "_"),
            })}`,
            { signal: controller.signal }
          )
            .then(
              readBooruResponse<{
                suggestions: {
                  name: string;
                  category: string;
                  count: number;
                }[];
              }>
            )
            .then((data) =>
              // Names of this kind first; plain tags after (some sites have
              // no tag types).
              [...data.suggestions]
                .sort(
                  (a, b) =>
                    Number(b.category === kind) - Number(a.category === kind)
                )
                .filter(
                  (item) =>
                    item.category === kind ||
                    !["artist", "character", "copyright"].includes(
                      item.category
                    )
                )
                .map((item) => ({
                  target: item.name,
                  label: item.name,
                  detail: [
                    item.category === kind ? kindLabel : item.category || "tag",
                    item.count ? `${item.count} posts` : "",
                  ]
                    .filter(Boolean)
                    .join(" · "),
                }))
            );
      void request
        .then((items) => {
          if (!controller.signal.aborted) setNames(items.slice(0, 10));
        })
        .catch((e: Error) => {
          if (!controller.signal.aborted) {
            setNames([]);
            setError(e.message);
          }
        })
        .finally(() => {
          if (!controller.signal.aborted) setSearching(false);
        });
    }, 350);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
      setSearching(false);
    };
  }, [source, query, kind, kindLabel]);

  // A few posts under the chosen name, to check it is the same artist.
  useEffect(() => {
    setPosts(undefined);
    if (!source || !chosen) return;
    const controller = new AbortController();
    void fetch(
      `booru-browser/search?${new URLSearchParams({
        source: source.id,
        q: chosen.target,
        limit: "6",
      })}`,
      { signal: controller.signal }
    )
      .then(readBooruResponse<{ posts: BooruPost[] }>)
      .then((data) => {
        if (!controller.signal.aborted) setPosts(data.posts.slice(0, 6));
      })
      .catch(() => {
        if (!controller.signal.aborted) setPosts([]);
      });
    return () => controller.abort();
  }, [source, chosen]);

  async function link() {
    if (!source || !chosen || busy) return;
    const controller = new AbortController();
    pending.current = controller;
    onBusyChange(true);
    setError("");
    try {
      const row = await identityRequest<ProviderIdentity>(
        "identities/update",
        controller.signal,
        {
          action: "observe",
          kind,
          source: source.id,
          instance: source.instance,
          target: chosen.target,
          label: chosen.label,
        }
      );
      const [linked] = await identityRequest<ProviderIdentity[]>(
        "identities/update",
        controller.signal,
        {
          action: "link",
          kind,
          changes: [{ id: row.id, version: row.version, entityID: entity.id }],
        }
      );
      if (!controller.signal.aborted) onLinked(linked ?? row);
    } catch (e) {
      if (!controller.signal.aborted) setError(String(e));
    } finally {
      if (!controller.signal.aborted) onBusyChange(false);
    }
  }

  const sameSite = source
    ? links.filter((row) => row.instance === source.instance)
    : [];
  const typed = query.trim().replace(/\s+/g, "_");
  const tagged = creatorTag(query);
  const chosenName = chosen ? identityName(chosen.label, kind) : "";
  return (
    <fieldset className="identity-find mt-3" disabled={busy}>
      {error && <Alert variant="danger">{error}</Alert>}
      <Form.Group>
        <Form.Label htmlFor="identity-source">Site</Form.Label>
        <Form.Control
          as="select"
          id="identity-source"
          value={sourceID}
          onChange={(event) => {
            setSourceID(event.currentTarget.value);
            setChosen(undefined);
          }}
        >
          <option value="">Choose a site</option>
          {sources.map((item) => (
            <option key={item.id} value={item.id}>
              {item.name}
            </option>
          ))}
        </Form.Control>
      </Form.Group>
      {source && (
        <Form.Group>
          <Form.Label htmlFor="identity-find-name">
            Their name on {source.name}
          </Form.Label>
          <Form.Control
            id="identity-find-name"
            value={query}
            maxLength={128}
            onChange={(event) => {
              setQuery(event.currentTarget.value);
              setChosen(undefined);
            }}
          />
          <Form.Text className="text-muted">
            Any name works, even one completely different from “{entity.name}”.
            {creatorSites(kind, source) && (
              <>
                {" "}
                <FormattedMessage
                  id="identity_sources.find_creator_hint"
                  values={{
                    example: <code>creator:patreon:194961034</code>,
                    site: source.name,
                  }}
                />
              </>
            )}{" "}
            Pick a match below to see a few of its posts.
          </Form.Text>
        </Form.Group>
      )}
      {sameSite.length > 0 && (
        <p className="text-muted small">
          Already linked on {source?.name} as{" "}
          {sameSite.map((row) => identityName(row.label, kind)).join(", ")}.
          Linking another name there adds a second one.
        </p>
      )}
      {source && longEnough(query) && !chosen && (
        <div
          className="identity-find-names"
          role="list"
          aria-label={`Names on ${source.name}`}
        >
          {searching && <p className="text-muted">Searching {source.name}…</p>}
          {names?.map((item) => (
            <div role="listitem" key={item.target}>
              <Button
                variant="secondary"
                size="sm"
                onClick={() => setChosen(item)}
              >
                {identityName(item.label, kind)}
              </Button>{" "}
              <small className="text-muted">{item.detail}</small>
            </div>
          ))}
          {names && !creatorSites(kind, source) && (
            <div role="listitem">
              <Button
                variant="link"
                size="sm"
                onClick={() =>
                  setChosen({ target: typed, label: typed, detail: "" })
                }
              >
                Use “{typed}” exactly
              </Button>
            </div>
          )}
          {names?.length === 0 &&
            creatorSites(kind, source) &&
            (tagged && error ? (
              <div role="listitem">
                <Button
                  variant="link"
                  size="sm"
                  onClick={() =>
                    setChosen({ target: tagged, label: tagged, detail: "" })
                  }
                >
                  <FormattedMessage
                    id="identity_sources.find_creator_exact"
                    values={{ tag: tagged }}
                  />
                </Button>
              </div>
            ) : (
              <p className="text-muted">No creator on {source.name} matches.</p>
            ))}
        </div>
      )}
      {source && chosen && (
        <div className="identity-find-preview">
          <p className="mb-2">
            <strong>{chosenName}</strong> on {source.name}{" "}
            <Button
              variant="link"
              size="sm"
              onClick={() => setChosen(undefined)}
            >
              Choose another
            </Button>
          </p>
          {!posts && <p className="text-muted">Loading posts…</p>}
          {posts?.length === 0 && (
            <p className="text-muted">No posts found under this name.</p>
          )}
          {!!posts?.length && (
            <ul className="identity-find-posts" aria-label="Posts">
              {posts.map((post) => {
                const src = booruMediaURL(post, "preview");
                return (
                  <li key={post.id}>
                    {src ? (
                      <img src={src} alt="" loading="lazy" />
                    ) : (
                      <span className="text-muted small">No preview</span>
                    )}
                  </li>
                );
              })}
            </ul>
          )}
          <Button className="mt-2" onClick={() => void link()}>
            Link {chosenName} to {entity.name}
          </Button>
        </div>
      )}
    </fieldset>
  );
}
