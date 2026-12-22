import { useConversionEnabled } from "src/components/Shared/conversionSwitch";
import { useEffect, useRef, useState } from "react";
import { Alert, Button, Form } from "react-bootstrap";
import { Link } from "react-router-dom";
import { FormattedMessage } from "react-intl";
import { type BooruSource, readBooruResponse } from "./browser";
import { FolderPicker } from "./FolderPicker";
import { invalidateDownloadPreferences } from "./downloadPreferences";
interface TagDatabase {
  count: number;
  skippedRows?: number;
  revision: string;
  path?: string;
}
export function BrowserToolsSettings() {
  const conversionOn = useConversionEnabled();
  const [sources, setSources] = useState<BooruSource[]>([]),
    [sourceID, setSourceID] = useState("");
  const [database, setDatabase] = useState<TagDatabase>(),
    [databasePath, setDatabasePath] = useState("");
  const [convert, setConvert] = useState(false),
    [directory, setDirectory] = useState("");
  const [filenameTemplate, setFilenameTemplate] = useState("");
  const [sharedFilenameLayout, setSharedFilenameLayout] = useState("");
  const [importTags, setImportTags] = useState(false);
  const [autoTagImages, setAutoTagImages] = useState(false);
  const [autoTagSources, setAutoTagSources] = useState<string[]>([]);
  const [autoTagCamie, setAutoTagCamie] = useState(true);
  const [autoTagEva02, setAutoTagEva02] = useState(false);
  const [maxFileSizeMiB, setMaxFileSizeMiB] = useState(256);
  const [picker, setPicker] = useState(false),
    [loaded, setLoaded] = useState(false),
    [busy, setBusy] = useState(false);
  const [file, setFile] = useState<File>(),
    [error, setError] = useState(""),
    [notice, setNotice] = useState("");
  const [attempt, setAttempt] = useState(0);
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  // biome-ignore lint/correctness/useExhaustiveDependencies: Explicit reload retries the saved settings request.
  useEffect(() => {
    const controller = new AbortController();
    setLoaded(false);
    void Promise.all([
      fetch("booru-browser/sources", { signal: controller.signal }).then(
        readBooruResponse<BooruSource[]>
      ),
      fetch("booru-browser/download-settings", {
        signal: controller.signal,
      }).then(
        readBooruResponse<{
          convert: boolean;
          defaultDirectory: string;
          filenameTemplate?: string;
          sharedFilenameLayout?: string;
          importTags?: boolean;
          autoTagImages?: boolean;
          autoTagSources?: string[];
          autoTagCamie?: boolean;
          autoTagEva02?: boolean;
          maxFileSizeMiB: number;
        }>
      ),
    ])
      .then(([list, settings]) => {
        if (!controller.signal.aborted) {
          setSources(list);
          setSourceID((old) =>
            list.some((s) => s.id === old) ? old : (list[0]?.id ?? "")
          );
          setConvert(settings.convert);
          setDirectory(settings.defaultDirectory);
          setFilenameTemplate(settings.filenameTemplate ?? "");
          setSharedFilenameLayout(settings.sharedFilenameLayout ?? "");
          setImportTags(settings.importTags ?? false);
          setAutoTagImages(settings.autoTagImages ?? false);
          setAutoTagSources(
            (settings.autoTagSources ?? []).filter((instance) =>
              list.some((item) => `${item.id}:${item.instance}` === instance)
            )
          );
          setAutoTagCamie(settings.autoTagCamie ?? true);
          setAutoTagEva02(settings.autoTagEva02 ?? false);
          setMaxFileSizeMiB(settings.maxFileSizeMiB ?? 256);
          setLoaded(true);
          setError("");
        }
      })
      .catch((cause: Error) => {
        if (!controller.signal.aborted) setError(cause.message);
      });
    return () => controller.abort();
  }, [attempt]);
  const source = sources.find((s) => s.id === sourceID);
  // biome-ignore lint/correctness/useExhaustiveDependencies: Explicit reload retries the selected database request.
  useEffect(() => {
    const controller = new AbortController();
    setDatabase(undefined);
    setFile(undefined);
    setDatabasePath("");
    if (source) {
      const params = new URLSearchParams({
        source: source.id,
        instance: source.instance,
      });
      void fetch(`booru-browser/tags?${params}`, { signal: controller.signal })
        .then(readBooruResponse<TagDatabase>)
        .then((value) => {
          if (!controller.signal.aborted) {
            setDatabase(value);
            setDatabasePath(value.path ?? "");
          }
        })
        .catch((cause: Error) => {
          if (!controller.signal.aborted) setError(cause.message);
        });
    }
    return () => controller.abort();
  }, [source, attempt]);
  async function action(work: () => Promise<void>) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await work();
    } catch (cause) {
      if (mounted.current)
        setError(cause instanceof Error ? cause.message : String(cause));
    } finally {
      if (mounted.current) setBusy(false);
    }
  }
  async function save() {
    await fetch("booru-browser/download-settings", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        convert,
        defaultDirectory: directory,
        filenameTemplate,
        importTags,
        autoTagImages,
        autoTagSources,
        autoTagCamie,
        autoTagEva02,
        maxFileSizeMiB,
      }),
    }).then(readBooruResponse);
    invalidateDownloadPreferences();
    window.dispatchEvent(new Event("booru-download-settings"));
    if (mounted.current) setNotice("Download settings saved.");
  }
  async function install(fromPath: boolean) {
    if (!source || !database || (!fromPath && !file)) return;
    if (file && !fromPath && file.size > 64 * 1024 * 1024)
      throw new Error("Tag database must be at most 64 MiB.");
    const params = new URLSearchParams({
      source: source.id,
      instance: source.instance,
    });
    const response = await fetch(
      `booru-browser/${fromPath ? "tag-path" : "tags"}?${params}`,
      fromPath
        ? {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              path: databasePath,
              revision: database.revision,
            }),
          }
        : {
            method: "POST",
            headers: {
              "Content-Type": "text/csv",
              "X-Booru-Revision": database.revision,
            },
            body: file,
          }
    );
    const result = await readBooruResponse<TagDatabase>(response);
    if (mounted.current) {
      setDatabase(result);
      setDatabasePath(result.path ?? "");
      setFile(undefined);
      setNotice(
        `Imported ${result.count.toLocaleString()} tags for ${source.name}.` +
          (result.skippedRows
            ? ` Skipped ${result.skippedRows.toLocaleString()} records with invalid tag names.`
            : "")
      );
    }
  }
  return (
    <section
      id="booru-tools-settings"
      className="booru-tools-settings"
      aria-label="Downloads and autocomplete"
    >
      <h4>Downloads and autocomplete</h4>
      {error && <Alert variant="warning">{error}</Alert>}
      {notice && (
        <Alert variant="success" role="status">
          {notice}
        </Alert>
      )}
      <Form.Group controlId="booru-default-directory">
        <Form.Label>Default Stash download folder</Form.Label>
        <Form.Control
          className="text-input"
          value={directory}
          disabled={busy || !loaded}
          onChange={(event) => setDirectory(event.currentTarget.value)}
          placeholder="/path/to/stash/downloads"
        />
      </Form.Group>
      <Button
        variant="secondary"
        size="sm"
        disabled={busy || !loaded}
        onClick={() => setPicker(true)}
      >
        Choose default folder
      </Button>
      <Form.Group controlId="booru-filename-template" className="mt-3">
        <Form.Label>Download filename template</Form.Label>
        <Form.Control
          className="text-input"
          value={filenameTemplate}
          aria-describedby="booru-filename-template-help"
          disabled={busy || !loaded}
          onChange={(event) => setFilenameTemplate(event.currentTarget.value)}
          placeholder="%artist%/%copyright%/%character%/%md5%.%ext%"
        />
        <Form.Text muted id="booru-filename-template-help">
          {loaded && (
            <span className="d-block mb-1">
              When saved:{" "}
              {filenameTemplate ? (
                <strong>Custom Booru template.</strong>
              ) : sharedFilenameLayout ? (
                <>
                  <strong>Shared filename layout:</strong>{" "}
                  <code className="text-break">{sharedFilenameLayout}</code>
                </>
              ) : (
                <strong>Built-in Booru filenames.</strong>
              )}
            </span>
          )}
          A blank template follows the{" "}
          <Link to="/settings?tab=interface#shared-image-filename-layout">
            shared filename layout
          </Link>
          . Booru uses built-in filenames if that layout is missing or invalid.
          Common Grabber tokens: %artist%, %copyright%, %character%, %id%,
          %md5%, %ext%, %filename%, %websitename%, %position%, %num%. Use / for
          subfolders. Missing text metadata becomes unknown. Existing files are
          never overwritten.
        </Form.Text>
      </Form.Group>
      <Form.Group controlId="booru-max-file-size" className="mt-3">
        <Form.Label>Maximum file size (MiB)</Form.Label>
        <Form.Control
          className="text-input"
          type="number"
          min={16}
          max={512}
          step={16}
          value={maxFileSizeMiB}
          disabled={busy || !loaded}
          onChange={(event) =>
            setMaxFileSizeMiB(Number(event.currentTarget.value))
          }
        />
        <Form.Text muted>
          Default: 256 MiB. Applies to remote downloads, ZIP/CBZ archives and
          individual extracted images or videos. Allowed range: 16–512 MiB.
          Large archives may use substantial server memory while processing.
        </Form.Text>
      </Form.Group>
      {conversionOn && (
        <Form.Check
          type="switch"
          className="mt-3"
          id="booru-default-convert"
          label="Convert new downloads using Media converter defaults"
          checked={convert}
          disabled={busy || !loaded}
          onChange={(event) => setConvert(event.currentTarget.checked)}
        />
      )}
      <Form.Check
        type="switch"
        className="mt-3"
        id="booru-import-tags"
        label="Import post tags into Stash on download"
        checked={importTags}
        disabled={busy || !loaded}
        onChange={(event) => setImportTags(event.currentTarget.checked)}
      />
      <p className="text-muted">
        When enabled, downloads to the Stash library create or reuse native
        Characters, Artists, Copyrights and general Tags based on confirmed
        booru categories. Existing metadata is preserved. Unresolved tag
        categories remain general Tags. Applies to new downloads and retries,
        not downloads to your computer. Refresh search results after enabling to
        capture the complete provider tag list and category lookups.
      </p>
      <Form.Check
        type="switch"
        className="mt-3"
        id="booru-auto-tag-images"
        label="Automatically tag downloaded Images (Metadata Image Review)"
        checked={autoTagImages}
        disabled={busy || !loaded}
        onChange={(event) => setAutoTagImages(event.currentTarget.checked)}
      />
      {autoTagImages && (
        <div className="mt-2">
          <p className="text-muted">
            After importing an Image into Stash, run Image Tagging automatically
            using the existing model thresholds and filename rules. Predictions
            are applied without opening the review dialog. Artists and other
            existing metadata are preserved. Video and computer downloads are
            excluded. Model errors do not undo the download.
          </p>
          <Form.Check
            id="booru-auto-tag-camie"
            label="Camie v2 (Characters, Artists, Copyrights and Tags)"
            checked={autoTagCamie}
            disabled={busy || !loaded}
            onChange={(event) => setAutoTagCamie(event.currentTarget.checked)}
          />
          <Form.Check
            id="booru-auto-tag-eva"
            label="EVA02 (general, rating and Character tags)"
            checked={autoTagEva02}
            disabled={busy || !loaded}
            onChange={(event) => setAutoTagEva02(event.currentTarget.checked)}
          />
          <Form.Group className="mt-3" controlId="booru-auto-tag-whitelist">
            <Form.Label>Allowed booru sources</Form.Label>
            <Form.Text muted className="d-block mb-2">
              Only checked boorus trigger automatic Image Tagging. None are
              selected by default. Changing a source website requires selecting
              it again.
            </Form.Text>
            {sources.map((item) => {
              const key = `${item.id}:${item.instance}`;
              return (
                <Form.Check
                  key={key}
                  id={`booru-auto-tag-source-${item.id}`}
                  label={item.name}
                  checked={autoTagSources.includes(key)}
                  disabled={busy || !loaded}
                  onChange={(event) => {
                    const checked = event.currentTarget.checked;
                    setAutoTagSources((current) =>
                      checked
                        ? [...current, key]
                        : current.filter((instance) => instance !== key)
                    );
                  }}
                />
              );
            })}
          </Form.Group>
        </div>
      )}
      <p className="text-muted">
        Files are saved into this server's Stash library and imported by its
        native scanner. Conversion uses the saved format, quality, effort,
        worker and savings policy in Media converter settings.
      </p>
      <Button
        size="sm"
        disabled={
          busy ||
          !loaded ||
          !Number.isInteger(maxFileSizeMiB) ||
          maxFileSizeMiB < 16 ||
          maxFileSizeMiB > 512 ||
          (autoTagImages &&
            (autoTagSources.length === 0 || (!autoTagCamie && !autoTagEva02)))
        }
        onClick={() => void action(save)}
      >
        Save download settings
      </Button>
      <hr />
      <h5>Autocomplete database</h5>
      <p className="text-muted">
        <FormattedMessage
          id="booru_browser.tag_lists_optional"
          defaultMessage="Most sources need no list. Danbooru, e621, Yande.re and Konachan send tag categories with each post. Rule34 and Gelbooru download a public community list automatically the first time you search them, and Gelbooru also asks its tag API once its API key and user ID are saved. Install a CSV here only for other sites or for offline autocomplete."
        />
      </p>
      <Form.Group controlId="booru-tag-source">
        <Form.Label>Tag database source</Form.Label>
        <Form.Control
          className="text-input"
          as="select"
          value={sourceID}
          disabled={busy}
          onChange={(event) => {
            setSourceID(event.currentTarget.value);
            setNotice("");
            setError("");
          }}
        >
          {sources.map((item) => (
            <option key={item.id} value={item.id}>
              {item.name}
            </option>
          ))}
        </Form.Control>
      </Form.Group>
      <p>
        {database
          ? `${database.count.toLocaleString()} tags installed.`
          : "Loading tag database…"}
        {!!database?.skippedRows && (
          <span className="d-block text-warning">
            {database.skippedRows.toLocaleString()} invalid-name records were
            skipped during import.
          </span>
        )}
      </p>
      <Form.Group controlId="booru-database-path">
        <Form.Label>Autocomplete database CSV path on the server</Form.Label>
        <Form.Control
          className="text-input"
          value={databasePath}
          disabled={busy || !database}
          onChange={(event) => setDatabasePath(event.currentTarget.value)}
          placeholder="/models/autocomplete/danbooru.csv"
        />
      </Form.Group>
      <Button
        size="sm"
        disabled={busy || !database || !databasePath}
        onClick={() => void action(() => install(true))}
      >
        Load database from path
      </Button>
      <p className="text-muted mt-3">
        Or upload a CSV from your computer. Format: name,type,count,"aliases",
        or a Danbooru CSV export. Up to 64 MiB (up to two million unique tags
        for Gelbooru/Rule34). Rule34/Gelbooru exports may skip a bounded number
        of invalid-name records after their columns are validated; the import
        reports how many. Loading replaces this source's autocomplete database
        and leaves catalogue tags alone.
      </p>
      <input
        key={`${sourceID}:${database?.revision ?? ""}`}
        type="file"
        accept=".csv,text/csv"
        aria-label="Tag database CSV"
        disabled={busy || !database}
        onChange={(event) => setFile(event.currentTarget.files?.[0])}
      />
      <div className="mt-2 d-flex flex-wrap">
        <Button
          size="sm"
          disabled={busy || !file || !database}
          onClick={() => void action(() => install(false))}
        >
          Upload tag database
        </Button>
        <Button
          size="sm"
          variant="secondary"
          className="ml-2"
          disabled={busy}
          onClick={() => {
            setNotice("");
            setAttempt((n) => n + 1);
          }}
        >
          Reload download and tag settings
        </Button>
      </div>
      {picker && (
        <FolderPicker
          initial={directory}
          onClose={(value) => {
            setPicker(false);
            if (value) setDirectory(value);
          }}
        />
      )}
    </section>
  );
}
