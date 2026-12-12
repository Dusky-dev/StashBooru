import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import type { BooruSource } from "../BooruBrowser/browser";
import { SiteIcon, booruSearchPath } from "./IdentitySiteLink";
import {
  type IdentityKind,
  type ProviderIdentity,
  identityName,
  identityPaths,
  identityRequest,
} from "./identityApi";

interface AlsoOn {
  kind: IdentityKind;
  target: string;
  entityID: number;
  entityName: string;
  links: ProviderIdentity[];
}

/**
 * When a search names a linked artist (or Character, Copyright), shows where
 * else that record is linked: "Waligner is also on Gelbooru as wal_draws".
 * Each name opens that site's search.
 */
export function IdentityAlsoOn({
  source,
  query,
}: {
  source: BooruSource;
  query: string;
}) {
  const [items, setItems] = useState<AlsoOn[]>([]);
  useEffect(() => {
    setItems([]);
    if (!query.trim()) return;
    const controller = new AbortController();
    void identityRequest<{ items: AlsoOn[] }>(
      `identities/also?${new URLSearchParams({
        source: source.id,
        instance: source.instance,
        q: query,
      })}`,
      controller.signal
    )
      .then((data) => {
        if (!controller.signal.aborted)
          setItems(Array.isArray(data.items) ? data.items : []);
      })
      .catch(() => {
        // Optional hint: a failure hides it.
      });
    return () => controller.abort();
  }, [source.id, source.instance, query]);
  if (items.length === 0) return null;
  return (
    <div className="identity-also-on mb-2" role="note">
      {items.map((item) => (
        <p key={`${item.kind}:${item.entityID}`} className="mb-1">
          <Link to={`${identityPaths[item.kind]}/${item.entityID}`}>
            {item.entityName}
          </Link>{" "}
          is also on{" "}
          {item.links.map((row, index) => (
            <span key={row.id}>
              {index > 0 && ", "}
              <Link className="identity-also-link" to={booruSearchPath(row)}>
                <SiteIcon sourceID={row.sourceID} /> {row.sourceName} as{" "}
                {identityName(
                  row.label && row.label !== row.target
                    ? row.label
                    : row.target,
                  item.kind
                )}
              </Link>
            </span>
          ))}
        </p>
      ))}
    </div>
  );
}
