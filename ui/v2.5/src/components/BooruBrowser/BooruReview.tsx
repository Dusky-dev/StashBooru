import {
  type ReactNode,
  type CSSProperties,
  useEffect,
  useRef,
  useState,
} from "react";
import { Alert, Button, Form } from "react-bootstrap";
import Gallery from "react-photo-gallery";
import { FormattedMessage, useIntl } from "react-intl";
import { Link } from "react-router-dom";
import {
  faBan,
  faCheck,
  faRotateRight,
  faXmark,
  faCheckDouble,
  faCircleCheck,
  faArrowUpRightFromSquare,
} from "@fortawesome/free-solid-svg-icons";
import { BooruIconButton } from "./BooruControls";
import { Icon } from "../Shared/Icon";
import {
  type DownloadSummary,
  type SavedDownload,
  downloadSummary,
  downloadTint,
  libraryPath,
  downloadedEvent,
} from "./downloadMemory";
import {
  type BooruPost,
  type BooruSource,
  inspectionMedia,
  readBooruResponse,
} from "./browser";

export interface ReviewState {
  id: string;
  version: number;
  ignoredAt: string;
  downloadedAt: string;
  updatedAt: string;
  checkedAt?: string;
  matches?: {
    kind: "image" | "scene";
    id: string;
    fileID: string;
    evidence: string;
  }[];
  matchStatus?: string;
  downloads?: SavedDownload[];
  downloadsPending?: boolean;
}
interface ReviewChange {
  id: string;
  version: number;
  ignored?: boolean;
  downloaded?: boolean;
}

function useDownloadLabel() {
  const intl = useIntl();
  return (summary: DownloadSummary) => {
    const label = summary.complete
      ? intl.formatMessage({
          id: "booru_browser.downloads.complete",
          defaultMessage: "Downloaded",
        })
      : summary.total !== undefined
        ? intl.formatMessage(
            {
              id: "booru_browser.downloads.partial",
              defaultMessage: "Downloaded {saved} of {total} files",
            },
            { saved: summary.saved, total: summary.total }
          )
        : intl.formatMessage(
            {
              id: "booru_browser.downloads.some",
              defaultMessage:
                "Downloaded {saved, plural, one {# file} other {# files}}",
            },
            { saved: summary.saved }
          );
    return summary.at
      ? {
          label,
          title: `${label} · ${intl.formatDate(summary.at, { dateStyle: "medium" })}`,
        }
      : { label, title: label };
  };
}

/** The mark on a downloaded post's picture, with "2/5" when files are missing. */
export function DownloadBadge({
  post,
  state,
}: {
  post: BooruPost;
  state?: ReviewState;
}) {
  const downloadLabel = useDownloadLabel();
  const media = inspectionMedia(post);
  if (!downloadTint(media, state)) return null;
  const summary = downloadSummary(media, state?.downloads);
  // Manual marks and MD5 matches are named below the picture.
  return (
    <span
      className="booru-downloaded-badge"
      {...(summary
        ? { role: "img", "aria-label": downloadLabel(summary).label }
        : { "aria-hidden": true })}
    >
      <Icon icon={faCircleCheck} />
      {summary && !summary.complete && (
        <span>
          {summary.saved}
          {summary.total !== undefined && `/${summary.total}`}
        </span>
      )}
    </span>
  );
}

export function ReviewEvidence({
  state,
  post,
  compact = false,
}: {
  state?: ReviewState;
  post: BooruPost;
  compact?: boolean;
}) {
  const downloadLabel = useDownloadLabel();
  const media = inspectionMedia(post);
  // The inspector's download row already tells this for a single file.
  const summary =
    compact || media.length > 1
      ? downloadSummary(media, state?.downloads)
      : undefined;
  const downloaded = summary && downloadLabel(summary);
  // The MD5 check may have found the same Image or Video already.
  const library =
    summary?.library &&
    !state?.matches?.some(
      (match) =>
        match.kind === summary.library?.kind &&
        String(match.id) === summary.library.libraryID
    )
      ? summary.library
      : undefined;
  if (compact)
    return (
      <div className="booru-review-evidence booru-evidence-compact">
        {state?.ignoredAt && (
          <span
            role="img"
            aria-label="Ignored"
            title={`Ignored ${state.ignoredAt}`}
          >
            <Icon icon={faBan} />
          </span>
        )}
        {library && (
          <Link
            to={libraryPath(library)}
            aria-label={`In library · ${library.kind === "image" ? "Image" : "Video"} #${library.libraryID}`}
            title={`Downloaded here · ${library.kind} #${library.libraryID}`}
          >
            <Icon icon={faArrowUpRightFromSquare} />
          </Link>
        )}
        {state?.downloadedAt && !summary?.complete && (
          <span
            role="img"
            aria-label="Marked downloaded · manual"
            title={`Marked downloaded · manual ${state.downloadedAt}`}
          >
            <Icon icon={faCheck} />
          </span>
        )}
        {state?.matches?.map((match) => (
          <Link
            key={`${match.kind}:${match.id}:${match.fileID}`}
            to={`/${match.kind === "image" ? "images" : "scenes"}/${match.id}`}
            aria-label={`In library · ${match.kind === "image" ? "Image" : "Video"} #${match.id}`}
            title={`Current-file MD5 verified · ${match.kind} #${match.id}`}
          >
            <Icon icon={faArrowUpRightFromSquare} />
          </Link>
        ))}
      </div>
    );
  if (!state)
    return <small className="text-muted">Review status not loaded</small>;
  return (
    <div className="booru-review-evidence">
      {state.ignoredAt && <span title={state.ignoredAt}>Ignored</span>}
      {summary && downloaded && (
        <span className="booru-downloaded" title={downloaded.title}>
          <Icon icon={faCircleCheck} /> {downloaded.title}
          {!summary.library &&
            state.downloads?.every((saved) => saved.status === "removed") && (
              <>
                {" · "}
                <FormattedMessage
                  id="booru_browser.downloads.removed"
                  defaultMessage="no longer in your library"
                />
              </>
            )}
        </span>
      )}
      {library && (
        <Link to={libraryPath(library)}>
          In library · {library.kind === "image" ? "Image" : "Video"} #
          {library.libraryID}
        </Link>
      )}
      {state.downloadedAt && (
        <span title={state.downloadedAt}>Marked downloaded · manual</span>
      )}
      {state.matches?.map((match) => (
        <Link
          key={`${match.kind}:${match.id}:${match.fileID}`}
          to={`/${match.kind === "image" ? "images" : "scenes"}/${match.id}`}
          title={`Current-file MD5 verified ${state.checkedAt ?? ""}`}
        >
          In library · {match.kind === "image" ? "Image" : "Video"} #{match.id}
        </Link>
      ))}
      {!state.matches?.length && !state.downloads?.length && (
        <small className="text-muted">
          {state.matchStatus === "no-remote-md5"
            ? "Local match unknown · no remote MD5"
            : state.matchStatus === "no-indexed-match"
              ? "No indexed primary-file MD5 match"
              : "Local check incomplete"}
        </small>
      )}
    </div>
  );
}

// Kept across pages, which each mount their own BooruReview.
let touchUsed = false;

export function BooruReview({
  source,
  posts,
  reviewPosts = posts,
  showIgnored,
  onStates,
  children,
  preview,
  displayMode = "grid",
  zoom = 0,
}: {
  source: BooruSource;
  displayMode?: "grid" | "wall";
  zoom?: number;
  posts: BooruPost[];
  // Deep-linked posts may have review controls even when their cards are hidden.
  reviewPosts?: BooruPost[];
  showIgnored: boolean;
  onStates: (states: ReviewState[]) => void;
  children: (
    post: BooruPost,
    controls: ReactNode,
    selected: boolean,
    selection: { active: boolean; toggle: () => void }
  ) => ReactNode;
  preview?: (actions: {
    ignore: (id: string) => void;
    busy: boolean;
  }) => ReactNode;
}) {
  const [touched, setTouched] = useState(touchUsed);
  const [states, setStates] = useState<ReviewState[]>();
  const [selected, setSelected] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [attempt, setAttempt] = useState(0);
  const [undo, setUndo] = useState<ReviewChange[]>();
  const [notice, setNotice] = useState("");
  const request = useRef<AbortController>();
  const saving = useRef(false);
  const changed = useRef(false);
  const mounted = useRef(true);
  // The next read only updates download marks: it keeps the controls usable.
  const quiet = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      request.current?.abort();
    };
  }, []);
  // biome-ignore lint/correctness/useExhaustiveDependencies: Explicit reload/focus refreshes durable state and re-verifies current local files without searching the provider again.
  useEffect(() => {
    if (saving.current) return;
    const controller = new AbortController();
    request.current?.abort();
    request.current = controller;
    const silent = quiet.current && !!states && !error && !busy;
    quiet.current = false;
    if (!silent) {
      setBusy(true);
      setError("");
    }
    // The review API accepts at most 50 posts per read.
    const chunks = [];
    for (let i = 0; i < reviewPosts.length; i += 50) {
      chunks.push(reviewPosts.slice(i, i + 50));
    }
    void Promise.all(
      chunks.map(async (batch) => {
        const response = await fetch("booru-browser/review/read", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          signal: controller.signal,
          body: JSON.stringify({
            source: source.id,
            instance: source.instance,
            posts: batch.map((post) => ({
              id: post.id,
              md5: post.md5 ?? "",
              url: post.postURL,
            })),
          }),
        });
        return readBooruResponse<ReviewState[]>(response);
      })
    )
      .then((values) => values.flat())
      .then((value) => {
        if (!controller.signal.aborted) {
          setStates(value);
          onStates(value);
        }
      })
      .catch((cause: unknown) => {
        if (!controller.signal.aborted && !silent) {
          setError(cause instanceof Error ? cause.message : String(cause));
          setStates(undefined);
          onStates([]);
        }
      })
      .finally(() => {
        if (!controller.signal.aborted) setBusy(false);
      });
    return () => controller.abort();
  }, [source.id, source.instance, reviewPosts, attempt, onStates]);
  useEffect(() => {
    const refresh = () => {
      if (!saving.current) setAttempt((value) => value + 1);
    };
    window.addEventListener("focus", refresh);
    let timer: number;
    // Several downloads often finish together: read once for all of them.
    const downloaded = () => {
      window.clearTimeout(timer);
      timer = window.setTimeout(() => {
        quiet.current = true;
        refresh();
      }, 400);
    };
    window.addEventListener(downloadedEvent, downloaded);
    return () => {
      window.removeEventListener("focus", refresh);
      window.clearTimeout(timer);
      window.removeEventListener(downloadedEvent, downloaded);
    };
  }, []);
  // Just after a server start its download records are still being read.
  const pending = !!states?.some((state) => state.downloadsPending);
  // biome-ignore lint/correctness/useExhaustiveDependencies: each answer that is still pending asks once more.
  useEffect(() => {
    if (!pending) return;
    const timer = window.setTimeout(() => {
      if (saving.current) return;
      quiet.current = true;
      setAttempt((value) => value + 1);
    }, 3000);
    return () => window.clearTimeout(timer);
  }, [pending, states]);
  const visible = posts.filter(
    (post) =>
      showIgnored || !states?.find((state) => state.id === post.id)?.ignoredAt
  );
  useEffect(() => {
    setSelected((ids) => {
      const visibleIDs = new Set(
        posts
          .filter(
            (post) =>
              showIgnored ||
              !states?.find((state) => state.id === post.id)?.ignoredAt
          )
          .map((post) => post.id)
      );
      const next = ids.filter((id) => visibleIDs.has(id));
      return next.length === ids.length ? ids : next;
    });
  }, [posts, showIgnored, states]);
  const targets = selected.filter((id) =>
    visible.some((post) => post.id === id)
  );

  async function apply(changes: ReviewChange[], isUndo = false) {
    if (busy || error || !states || !changes.length) return;
    request.current?.abort();
    const controller = new AbortController();
    request.current = controller;
    saving.current = true;
    changed.current = false;
    setBusy(true);
    setError("");
    setNotice("");
    const previous = states;
    try {
      const value: ReviewState[] = [];
      // Writes also have a 50-post cap. A later failed batch cannot roll back
      // earlier ones; notify the user and refresh authoritative review states.
      for (let i = 0; i < changes.length; i += 50) {
        const response = await fetch("booru-browser/review/update", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          signal: controller.signal,
          body: JSON.stringify({
            source: source.id,
            instance: source.instance,
            changes: changes.slice(i, i + 50),
          }),
        });
        value.push(...(await readBooruResponse<ReviewState[]>(response)));
        changed.current = true;
      }
      if (controller.signal.aborted || !mounted.current) return;
      const next = previous.map((state) => ({
        ...state,
        ...value.find((item) => item.id === state.id),
      }));
      setStates(next);
      onStates(next);
      setSelected([]);
      setUndo(
        isUndo
          ? undefined
          : value.map((state) => {
              const before = previous.find((item) => item.id === state.id)!;
              const change = changes.find((item) => item.id === state.id)!;
              return {
                id: state.id,
                version: state.version,
                ...(change.ignored !== undefined
                  ? { ignored: !!before.ignoredAt }
                  : {}),
                ...(change.downloaded !== undefined
                  ? { downloaded: !!before.downloadedAt }
                  : {}),
              };
            })
      );
      setNotice(
        isUndo
          ? "Review change undone."
          : `Saved review state for ${value.length} post${value.length === 1 ? "" : "s"}.`
      );
    } catch (cause: unknown) {
      if (!controller.signal.aborted && mounted.current)
        setError(
          changed.current
            ? "Some review changes were saved before a later batch failed. Refresh to reconcile remaining posts. " +
                (cause instanceof Error ? cause.message : String(cause))
            : cause instanceof Error
              ? cause.message
              : String(cause)
        );
    } finally {
      saving.current = false;
      if (!controller.signal.aborted && mounted.current) {
        setBusy(false);
        if (changed.current) setAttempt((value) => value + 1);
      }
    }
  }
  function mark(
    ids: string[],
    dimension: "ignored" | "downloaded",
    value: boolean
  ) {
    if (!states) return;
    const changes: ReviewChange[] = [];
    for (const id of ids) {
      const state = states.find((item) => item.id === id);
      if (!state) return;
      changes.push({ id, version: state.version, [dimension]: value });
    }
    void apply(changes);
  }
  const renderPost = (post: BooruPost) => {
    const state = states?.find((item) => item.id === post.id);
    return children(
      post,
      <>
        <Form.Control
          type="checkbox"
          className="card-check mousetrap"
          aria-label={`Select ${source.name} post ${post.id}`}
          checked={targets.includes(post.id)}
          disabled={busy || !!error || !state}
          onChange={() =>
            setSelected((ids) =>
              ids.includes(post.id)
                ? ids.filter((id) => id !== post.id)
                : [...ids, post.id]
            )
          }
        />
        <div className="booru-review-actions">
          <BooruIconButton
            icon={faBan}
            label={state?.ignoredAt ? "Unignore" : "Ignore"}
            aria-pressed={!!state?.ignoredAt}
            disabled={busy || !!error || !state}
            onClick={() => mark([post.id], "ignored", !state?.ignoredAt)}
          />
          <BooruIconButton
            icon={faCheck}
            label={
              state?.downloadedAt ? "Clear manual mark" : "Mark downloaded"
            }
            aria-pressed={!!state?.downloadedAt}
            disabled={busy || !!error || !state}
            onClick={() => mark([post.id], "downloaded", !state?.downloadedAt)}
          />
          <ReviewEvidence state={state} post={post} compact />
        </div>
      </>,
      targets.includes(post.id),
      {
        active: targets.length > 0,
        toggle: () => {
          if (!busy && !error && state)
            setSelected((ids) =>
              ids.includes(post.id)
                ? ids.filter((id) => id !== post.id)
                : [...ids, post.id]
            );
        },
      }
    );
  };
  return (
    <>
      {busy && (
        <span className="sr-only" role="status">
          Checking review status…
        </span>
      )}
      {error && (
        <Alert variant="warning">
          {error} Reload review status before retrying. Review changes are
          atomic.{" "}
          <Button
            variant="secondary"
            size="sm"
            disabled={busy}
            onClick={() => setAttempt((value) => value + 1)}
          >
            Reload review status
          </Button>
        </Alert>
      )}
      {notice && (
        <div role="status" className="booru-review-notice">
          <span>{notice}</span>
          {undo && (
            <Button
              size="sm"
              variant="secondary"
              disabled={busy || !!error || !states}
              onClick={() => void apply(undo, true)}
            >
              Undo last review change
            </Button>
          )}
        </div>
      )}
      {targets.length > 0 && (
        <div className="booru-selection-actions" aria-label="Review selection">
          <div className="selected-items-info">
            <BooruIconButton
              icon={faXmark}
              label="Clear selection"
              onClick={() => setSelected([])}
            />
            <span className="selected-count" aria-live="polite">
              {targets.length} selected
            </span>
            <BooruIconButton
              icon={faCheckDouble}
              label="Select visible"
              disabled={busy || !!error || !states}
              onClick={() => setSelected(visible.map((post) => post.id))}
            />
          </div>
          <BooruIconButton
            icon={faBan}
            label="Ignore selected"
            disabled={busy || !!error || !states}
            onClick={() => mark(targets, "ignored", true)}
          />
          <BooruIconButton
            icon={faRotateRight}
            label="Unignore selected"
            disabled={busy || !!error || !states}
            onClick={() => mark(targets, "ignored", false)}
          />
          <BooruIconButton
            icon={faCheck}
            label="Mark selected downloaded"
            disabled={busy || !!error || !states}
            onClick={() => mark(targets, "downloaded", true)}
          />
          <BooruIconButton
            icon={faXmark}
            label="Clear selected manual marks"
            disabled={busy || !!error || !states}
            onClick={() => mark(targets, "downloaded", false)}
          />
        </div>
      )}
      {!visible.length && posts.length > 0 && (
        <p>
          All posts on this provider page are ignored. Show ignored posts or use
          Next to continue.
        </p>
      )}
      <div
        className={
          displayMode === "wall"
            ? `booru-wall${targets.length > 0 ? " has-selection" : ""}${touched ? " touch-used" : ""}`
            : "booru-grid"
        }
        onPointerDown={(event) => {
          if (event.pointerType !== "touch" || touched) return;
          touchUsed = true;
          setTouched(true);
        }}
        style={
          displayMode === "grid"
            ? ({
                gridTemplateColumns: `repeat(auto-fill, minmax(min(100%, ${[140, 180, 240, 320][zoom]}px), 1fr))`,
                "--booru-thumbnail-height": `${[180, 240, 310, 390][zoom]}px`,
              } as CSSProperties)
            : undefined
        }
      >
        {displayMode === "wall" && visible.length ? (
          <Gallery
            photos={visible.map((post) => ({
              key: post.id,
              src: post.previewURL ?? "",
              width:
                Math.min(
                  8,
                  Math.max(0.125, (post.width || 1) / (post.height || 1))
                ) * 1000,
              height: 1000,
            }))}
            direction="row"
            margin={2}
            targetRowHeight={[140, 190, 260, 340][zoom]}
            renderImage={({ photo, margin }) => (
              <div
                key={photo.key}
                className="booru-wall-item"
                style={{ width: photo.width, height: photo.height, margin }}
              >
                {renderPost(visible.find((post) => post.id === photo.key)!)}
              </div>
            )}
          />
        ) : (
          visible.map(renderPost)
        )}
      </div>
      {preview?.({
        ignore: (id) => mark([id], "ignored", true),
        busy: busy || !!error || !states,
      })}
    </>
  );
}
