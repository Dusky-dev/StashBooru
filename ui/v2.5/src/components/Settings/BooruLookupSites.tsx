import { useEffect, useState } from "react";
import { FieldHelp } from "./ProcessingSwitch";
import { Form } from "react-bootstrap";
import {
  ReorderHandle,
  reorderItems,
  useReorder,
} from "src/components/Shared/Reorder";
import { useIntl } from "react-intl";
import {
  defaultBooruLookupSources,
  md5Engines,
  needsKey,
  type PublicBooruSource,
} from "../Tagging/bulkTaggingPolicy";

/** Choose which Booru browser sources tagging's MD5 lookup asks. */
export function BooruLookupSites({
  value,
  onChange,
}: {
  value: string[] | null | undefined;
  onChange: (value: string[]) => void;
}) {
  const intl = useIntl();
  const [sources, setSources] = useState<PublicBooruSource[]>();
  const [error, setError] = useState("");
  const chosen = value ?? defaultBooruLookupSources;

  useEffect(() => {
    const controller = new AbortController();
    void fetch("booru-browser/sources", { signal: controller.signal })
      .then(async (response) => {
        if (!response.ok)
          throw new Error((await response.text()) || response.statusText);
        return response.json() as Promise<PublicBooruSource[]>;
      })
      .then((list) => {
        if (!controller.signal.aborted)
          setSources(list.filter((source) => md5Engines.has(source.engine)));
      })
      .catch((cause: unknown) => {
        if (!controller.signal.aborted)
          setError(cause instanceof Error ? cause.message : String(cause));
      });
    return () => controller.abort();
  }, []);

  // The stored list is the lookup priority. Ticked sites come first in that
  // order; IDs of removed or disabled sources are dropped from the list shown.
  const available = sources ?? [];
  const known = new Map(available.map((source) => [source.id, source]));
  const ordered = chosen.filter(
    (id) => known.has(id) && !needsKey(known.get(id)!)
  );
  const rows = [
    ...ordered.map((id) => known.get(id)!),
    ...available.filter((source) => !ordered.includes(source.id)),
  ];

  function toggle(id: string, checked: boolean) {
    onChange(
      checked ? [...ordered, id] : ordered.filter((other) => other !== id)
    );
  }

  const reorder = useReorder((source, target) =>
    onChange(
      reorderItems(
        ordered.map((id) => known.get(id)!),
        source,
        target
      ).map((site) => site.id)
    )
  );

  return (
    <Form.Group className="booru-lookup-sites">
      <Form.Label>
        {intl.formatMessage({ id: "media_tagging.md5_sites" })}
        <FieldHelp>
          {intl.formatMessage({ id: "media_tagging.md5_sites_help" })}
        </FieldHelp>
      </Form.Label>
      {error && (
        <Form.Text className="text-danger">
          {intl.formatMessage(
            { id: "media_tagging.md5_sites_error" },
            { error }
          )}
        </Form.Text>
      )}
      {rows.map((source) => {
        const disabled = needsKey(source);
        const position = ordered.indexOf(source.id);
        return (
          <div
            key={source.id}
            className={`booru-lookup-site d-flex align-items-center${reorder.rowClass(source.id)}`}
            {...(position >= 0
              ? reorder.row(source.id, { grab: ordered.length > 1 })
              : {})}
          >
            <Form.Check
              type="checkbox"
              id={`booru-lookup-site-${source.id}`}
              checked={position >= 0}
              disabled={disabled}
              onChange={(event) =>
                toggle(source.id, event.currentTarget.checked)
              }
              label={
                disabled
                  ? intl.formatMessage(
                      { id: "media_tagging.md5_site_needs_key" },
                      { name: source.name }
                    )
                  : position >= 0
                    ? `${position + 1}. ${source.name}`
                    : source.name
              }
            />
            {position >= 0 && (
              <span className="ml-auto">
                <ReorderHandle
                  reorder={reorder}
                  id={source.id}
                  label={source.name}
                  disabled={ordered.length < 2}
                />
              </span>
            )}
          </div>
        );
      })}
      {sources && ordered.length === 0 && (
        <Form.Text className="text-warning">
          {intl.formatMessage({ id: "media_tagging.md5_sites_none" })}
        </Form.Text>
      )}
    </Form.Group>
  );
}
