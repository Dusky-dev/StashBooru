import {
  faChevronDown,
  faChevronRight,
} from "@fortawesome/free-solid-svg-icons";
import { type RefObject, useEffect, useRef, useState } from "react";
import { Alert, Button, Collapse } from "react-bootstrap";
import { Link } from "react-router-dom";
import { FormattedMessage } from "react-intl";
import { Icon } from "src/components/Shared/Icon";
import { BooruDownload } from "./BooruDownload";
import { type BooruPost, readBooruResponse } from "./browser";
import {
  type SavedDownload,
  localArchiveFile,
  localPictureURL,
  localLastResortURL,
  libraryPath,
  localVideoURL,
  savedArchiveFile,
} from "./downloadMemory";

interface ArchiveFile {
  index: number;
  name: string;
  bytes: number;
  format: string;
}

interface ArchiveListing {
  files: ArchiveFile[];
  skipped: number;
}

/** A downloaded file, shown without asking the site for its archive. */
function SavedArchiveFile({ saved }: { saved: SavedDownload }) {
  const [failed, setFailed] = useState<string[]>([]);
  const local = { kind: saved.kind, id: saved.libraryID };
  const name = saved.filename ?? `#${saved.libraryID}`;
  const video = saved.kind === "scene" || /\.(mp4|webm|mov)$/i.test(name);
  const src = [
    video ? localVideoURL(local) : localPictureURL(local),
    video ? undefined : localLastResortURL(local),
  ].find((url) => url && !failed.includes(url));
  const fail = () => src && setFailed((urls) => [...urls, src]);
  return (
    <section className="booru-archive-file">
      <div className="booru-archive-filename">
        <Link to={libraryPath(saved)}>{name}</Link>
      </div>
      {!src ? (
        <Alert variant="secondary">
          <FormattedMessage
            id="booru_browser.downloads.not_shown"
            defaultMessage="Your browser cannot show this file. Open it in your library instead."
          />
        </Alert>
      ) : video ? (
        <video
          className="booru-sample"
          src={src}
          controls
          preload="none"
          aria-label={name}
          onError={fail}
        />
      ) : (
        <img
          className="booru-sample"
          src={src}
          alt={name}
          loading="lazy"
          onError={fail}
        />
      )}
    </section>
  );
}

const archiveURL = (key: string, file?: number) =>
  `booru-browser/archive?` +
  new URLSearchParams({
    key,
    ...(file === undefined ? {} : { file: String(file) }),
  });

// Archive bytes are fetched and validated on the authenticated Stash server,
// never extracted in the browser. Mount only three archive previews per batch.
// The archive header and each extracted file are keyboard selection targets
// (data-booru-target). Collapsing keeps the listing mounted, so it is not
// fetched again.
export function BooruArchive({
  post,
  scrollBody,
  instance,
  target,
  selected,
  onSelect,
  downloads,
  savedFiles,
}: {
  post: BooruPost;
  scrollBody: RefObject<HTMLDivElement | null>;
  instance: string;
  target: string;
  selected?: string;
  onSelect: (target: string) => void;
  downloads?: SavedDownload[];
  /** Files of the post's archives that are in the library. */
  savedFiles: SavedDownload[];
}) {
  const [open, setOpen] = useState(true);
  const [listing, setListing] = useState<ArchiveListing>();
  const [error, setError] = useState("");
  const [visibleCount, setVisibleCount] = useState(3);
  const [failed, setFailed] = useState<string[]>([]);
  const sentinel = useRef<HTMLDivElement>(null);
  const key = post.mediaKey ?? "";

  useEffect(() => {
    const controller = new AbortController();
    setListing(undefined);
    setError("");
    setVisibleCount(3);
    setFailed([]);
    setOpen(true);
    if (!/^[a-f0-9]{48}$/.test(key)) {
      setError("Archive preview unavailable. Refresh the search.");
      return () => controller.abort();
    }
    void fetch(archiveURL(key), { signal: controller.signal })
      .then(readBooruResponse<ArchiveListing>)
      .then((value) => {
        // An empty list can arrive as null; treat it as no media files.
        if (!controller.signal.aborted)
          setListing({
            files: value?.files ?? [],
            skipped: value?.skipped ?? 0,
          });
      })
      .catch((cause: unknown) => {
        if (!controller.signal.aborted)
          setError(cause instanceof Error ? cause.message : String(cause));
      });
    return () => controller.abort();
  }, [key]);

  useEffect(() => {
    if (!listing || visibleCount >= listing.files.length) return;
    const root = scrollBody.current;
    const target = sentinel.current;
    if (!root || !target) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          setVisibleCount((count) => Math.min(listing.files.length, count + 3));
        }
      },
      { root, rootMargin: "0px" }
    );
    observer.observe(target);
    return () => observer.disconnect();
  }, [listing, visibleCount, scrollBody]);

  return (
    <div className="booru-archive-media" aria-label="Archive media">
      <Button
        className={`minimal booru-group-toggle${selected === target ? " booru-target-selected" : ""}`}
        data-booru-target={target}
        aria-expanded={open}
        onClick={() => {
          const next = !open;
          setOpen(next);
          // A hidden file cannot stay selected; select the header instead.
          if (!next && selected?.startsWith(`${target}:`)) onSelect(target);
        }}
      >
        <Icon icon={open ? faChevronDown : faChevronRight} fixedWidth />{" "}
        <FormattedMessage
          id="booru_browser.archive_toggle"
          defaultMessage="{format} archive · {count, plural, one {# media file} other {# media files}}"
          values={{
            format: post.format?.toUpperCase() ?? "ZIP",
            count: listing?.files.length ?? 0,
          }}
        />
      </Button>
      <Collapse in={open}>
        <div>
          <p className="small text-muted">
            {post.format?.toUpperCase() ?? "Archive"} archive · Preview and save
            individual extracted media files
          </p>
          {!listing && !error && <p role="status">Reading archive contents…</p>}
          {error && <Alert variant="warning">{error}</Alert>}
          {error && savedFiles.length > 0 && (
            <>
              <p className="small">
                <FormattedMessage
                  id="booru_browser.downloads.archive_files"
                  defaultMessage="{count, plural, one {The file} other {The # files}} you downloaded from this post's archives:"
                  values={{ count: savedFiles.length }}
                />
              </p>
              {savedFiles.map((saved) => (
                <SavedArchiveFile key={saved.id} saved={saved} />
              ))}
            </>
          )}
          {listing && (
            <>
              <p className="small">
                {listing.files.length} media files in archive
                {listing.skipped > 0 &&
                  ` · ${listing.skipped} unsupported or oversized entries skipped`}
              </p>
              {listing.files.length === 0 && (
                <Alert variant="secondary">
                  This archive contains no supported previewable images or
                  videos.
                </Alert>
              )}
              {listing.files.slice(0, visibleCount).map((file) => {
                const video = ["mp4", "webm", "mov"].includes(file.format);
                const local = localArchiveFile(file, downloads);
                // The library's copy needs no archive read and never expires.
                const src = [
                  video ? localVideoURL(local) : localPictureURL(local),
                  archiveURL(key, file.index),
                  video ? undefined : localLastResortURL(local),
                ].find((url) => url && !failed.includes(url));
                const fileTarget = `${target}:file:${file.index}`;
                return (
                  <section
                    key={file.index}
                    className={`booru-archive-file${selected === fileTarget ? " booru-target-selected" : ""}`}
                    data-booru-target={fileTarget}
                    tabIndex={-1}
                  >
                    <div className="booru-archive-filename">
                      {file.name} · {file.format.toUpperCase()} ·{" "}
                      {(file.bytes / 1048576).toFixed(2)} MiB
                    </div>
                    <BooruDownload
                      post={post}
                      instance={instance}
                      archiveFile={file.index}
                      saved={savedArchiveFile(file, downloads)}
                    />
                    {!src ? (
                      <Alert variant="secondary">
                        Media cannot be decoded or exceeds the preview
                        constraints.
                      </Alert>
                    ) : video ? (
                      <video
                        className="booru-sample"
                        src={src}
                        controls
                        preload="none"
                        aria-label={file.name}
                        onError={() => setFailed((prev) => [...prev, src])}
                      />
                    ) : (
                      <img
                        className="booru-sample"
                        src={src}
                        alt={file.name}
                        loading="lazy"
                        onError={() => setFailed((prev) => [...prev, src])}
                      />
                    )}
                  </section>
                );
              })}
              {visibleCount < listing.files.length && (
                <div
                  ref={sentinel}
                  className="booru-media-load-more"
                  role="status"
                >
                  Loading more archive media ({visibleCount} of{" "}
                  {listing.files.length})…
                </div>
              )}
            </>
          )}
        </div>
      </Collapse>
    </div>
  );
}
