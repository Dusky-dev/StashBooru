import { useEffect, useState } from "react";
import { Alert, Button, Form, Modal } from "react-bootstrap";
import { useIntl } from "react-intl";
import { Link } from "react-router-dom";
import { readBooruResponse } from "./browser";

interface Copy {
  imageID: number;
  path: string;
  convertedAt: string;
}

interface Group {
  originalMD5: string;
  keep: Copy;
  remove: Copy[];
  suggested: boolean;
}

interface Report {
  dismissed: boolean;
  truncated: boolean;
  groups: Group[];
}

interface Result {
  imageID: number;
  keepImageID: number;
  error?: string;
  warning?: string;
}

const endpoint = "booru-browser/download-duplicates";
const messagePrefix = "booru_browser.download_duplicates.";

// English defaults; translations live in locales under the same ids.
const defaults: Record<string, string> = {
  unavailable: "The duplicate check is unavailable.",
  keep: "Keep",
  remove: "Remove",
  converted_at: "Converted {date}",
  image_problem: "Image {id}: {problem}",
  removed:
    "Removed {count, plural, one {# newer copy} other {# newer copies}}. Their tags, galleries and links were added to the kept images.",
  review_button: "Review re-downloaded duplicates",
  title: "Re-downloaded duplicates",
  intro:
    "A change on Pawchive made some posts you had already downloaded look new, so they were saved and converted a second time. These pairs were converted from the same original file.",
  explain:
    "For each pair the older image is kept, because your ratings, galleries and edits are most likely on it. Tags, characters, artists, copyrights, galleries and links that only the newer copy has are added to it first, as are its rating, title, details, date and other fields where the kept image has none. The newer image and its file are then deleted the same way as deleting an image in Stash (to the Trash, if it is on).",
  other_posts:
    "{count, plural, one {# pair is} other {# pairs are}} the same file saved from different posts, which may be on purpose. They are listed but not selected.",
  truncated:
    "Only the first 5,000 pairs are shown. Run the check again after removing these.",
  none_left: "No duplicates are left.",
  other_post_label: "Saved from another post",
  remove_label: "Remove {name}",
  show_more: "Show more",
  confirm:
    "Delete {count, plural, one {# newer copy and its file} other {# newer copies and their files}}? The kept images are not changed except for what is added to them.",
  later: "Later",
  dismiss: "Don't show again",
  cancel: "Cancel",
  removing: "Removing…",
  delete: "Delete {count}",
  remove_button:
    "Remove {count, plural, one {# newer copy} other {# newer copies}}",
};

type Values = Record<string, string | number>;

function useText() {
  const intl = useIntl();
  return (id: string, values?: Values) =>
    intl.formatMessage(
      { id: messagePrefix + id, defaultMessage: defaults[id] },
      values
    );
}
const laterKey = "booru-download-duplicates-v1-later";
const batchSize = 50;

function postponedThisSession(): boolean {
  try {
    return sessionStorage.getItem(laterKey) === "1";
  } catch {
    return false;
  }
}

function postponeForSession(): void {
  try {
    sessionStorage.setItem(laterKey, "1");
  } catch {
    // Storage can be unavailable; the dialog stays dismissible.
  }
}

// Thrown for a malformed report; shown with the localized "unavailable" text.
class ReportUnavailable extends Error {}

// review also asks for pairs that were dismissed.
async function readReport(review: boolean): Promise<Report> {
  const data = await fetch(review ? `${endpoint}?review=1` : endpoint, {
    cache: "no-store",
  }).then(readBooruResponse<Report>);
  if (!data || !Array.isArray(data.groups)) {
    throw new ReportUnavailable("unavailable");
  }
  return data;
}

async function send<T>(action: string, remove?: number[]): Promise<T> {
  return fetch(endpoint, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ action, remove }),
  }).then(readBooruResponse<T>);
}

export function suggestedRemovals(groups: Group[]): number[] {
  return groups
    .filter((group) => group.suggested)
    .flatMap((group) => group.remove.map((item) => item.imageID));
}

function fileName(path: string): string {
  return path.split(/[\\/]/).pop() ?? path;
}

function CopyLine({ item, kept }: { item: Copy; kept: boolean }) {
  const t = useText();
  return (
    <div className="d-flex align-items-center gap-2">
      <img
        src={`image/${item.imageID}/thumbnail`}
        alt=""
        loading="lazy"
        style={{ width: 48, height: 48, objectFit: "cover" }}
      />
      <div className="small text-break">
        <strong>{kept ? t("keep") : t("remove")}</strong>{" "}
        <Link to={`/images/${item.imageID}`} target="_blank">
          {fileName(item.path)}
        </Link>
        <div className="text-muted">
          {t("converted_at", {
            date: new Date(item.convertedAt).toLocaleString(),
          })}
        </div>
      </div>
    </div>
  );
}

// Booru downloads saved and converted twice from the same original (Pawchive's
// December 2026 file address change). Opens once per session while pairs
// exist, until removed or dismissed.
export function BooruDownloadDuplicates({
  showSettings,
}: {
  showSettings: boolean;
}) {
  const t = useText();
  const [report, setReport] = useState<Report>();
  const [open, setOpen] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [selected, setSelected] = useState<number[]>([]);
  const [visibleCount, setVisibleCount] = useState(100);

  useEffect(() => {
    // The server re-hashes paired files for this, so outside Settings it is
    // asked at most once per session.
    if (!showSettings && postponedThisSession()) return;
    let mounted = true;
    void readReport(showSettings)
      .then((data) => {
        if (!mounted) return;
        setReport(data);
        setSelected(suggestedRemovals(data.groups));
        if (data.dismissed || data.groups.length === 0) postponeForSession();
        if (
          !data.dismissed &&
          data.groups.length > 0 &&
          !postponedThisSession()
        ) {
          setOpen(true);
        }
      })
      .catch(() => {
        // Browsing must still work if the optional check is unavailable.
      });
    return () => {
      mounted = false;
    };
  }, [showSettings]);

  const closeForSession = () => {
    postponeForSession();
    setConfirming(false);
    setOpen(false);
  };

  const review = async () => {
    setError("");
    setNotice("");
    try {
      const data = await readReport(true);
      setReport(data);
      setSelected(suggestedRemovals(data.groups));
      setVisibleCount(100);
      setOpen(true);
    } catch (cause) {
      setError(
        cause instanceof ReportUnavailable ? t("unavailable") : String(cause)
      );
    }
  };

  const dismiss = async () => {
    setBusy(true);
    setError("");
    try {
      await send<{ dismissed: boolean }>("dismiss");
      setOpen(false);
    } catch (cause) {
      setError(String(cause));
    } finally {
      setBusy(false);
    }
  };

  const remove = async () => {
    if (busy || selected.length === 0) return;
    setBusy(true);
    setError("");
    setNotice("");
    let removed = 0;
    const problems: string[] = [];
    try {
      for (let offset = 0; offset < selected.length; offset += batchSize) {
        const response = await send<{ results: Result[] }>(
          "remove",
          selected.slice(offset, offset + batchSize)
        );
        for (const result of response.results) {
          if (result.error) {
            problems.push(
              t("image_problem", { id: result.imageID, problem: result.error })
            );
          } else {
            removed++;
            if (result.warning) {
              problems.push(
                t("image_problem", {
                  id: result.imageID,
                  problem: result.warning,
                })
              );
            }
          }
        }
      }
    } catch (cause) {
      problems.unshift(String(cause));
    }
    try {
      const data = await readReport(true);
      setReport(data);
      setSelected(suggestedRemovals(data.groups));
    } catch {
      // Keep the last preview.
    }
    setConfirming(false);
    setBusy(false);
    setNotice(removed > 0 ? t("removed", { count: removed }) : "");
    if (problems.length > 0) setError(problems.slice(0, 10).join("\n"));
  };

  const toggle = (id: number) =>
    setSelected((current) =>
      current.includes(id)
        ? current.filter((item) => item !== id)
        : [...current, id]
    );

  const groups = report?.groups ?? [];
  const otherPosts = groups.filter((group) => !group.suggested).length;

  return (
    <>
      {showSettings && groups.length > 0 && (
        <Button
          variant="outline-secondary"
          size="sm"
          onClick={() => void review()}
        >
          {t("review_button")}
        </Button>
      )}
      <Modal show={open} onHide={closeForSession} size="lg" centered>
        <Modal.Header closeButton={!busy}>
          <Modal.Title>{t("title")}</Modal.Title>
        </Modal.Header>
        <Modal.Body>
          <p>{t("intro")}</p>
          <p className="small">{t("explain")}</p>
          {otherPosts > 0 && (
            <Alert variant="info">
              {t("other_posts", { count: otherPosts })}
            </Alert>
          )}
          {error && (
            <Alert variant="warning" style={{ whiteSpace: "pre-line" }}>
              {error}
            </Alert>
          )}
          {notice && <Alert variant="success">{notice}</Alert>}
          {report?.truncated && (
            <Alert variant="warning">{t("truncated")}</Alert>
          )}
          {groups.length === 0 && <p>{t("none_left")}</p>}
          <div style={{ maxHeight: 360, overflowY: "auto" }}>
            {groups.slice(0, visibleCount).map((group) => (
              <div
                className="border-bottom py-2"
                key={group.originalMD5 + group.keep.imageID}
              >
                {!group.suggested && (
                  <div className="small text-muted">
                    {t("other_post_label")}
                  </div>
                )}
                <CopyLine item={group.keep} kept />
                {group.remove.map((item) => (
                  <div
                    className="d-flex align-items-center gap-2 mt-1"
                    key={item.imageID}
                  >
                    <Form.Check
                      id={`booru-duplicate-${item.imageID}`}
                      type="checkbox"
                      disabled={busy}
                      checked={selected.includes(item.imageID)}
                      onChange={() => toggle(item.imageID)}
                      aria-label={t("remove_label", {
                        name: fileName(item.path),
                      })}
                    />
                    <CopyLine item={item} kept={false} />
                  </div>
                ))}
              </div>
            ))}
          </div>
          {groups.length > visibleCount && (
            <Button
              variant="outline-secondary"
              size="sm"
              className="mt-2"
              disabled={busy}
              onClick={() => setVisibleCount((count) => count + 100)}
            >
              {t("show_more")}
            </Button>
          )}
          {confirming && (
            <Alert variant="danger" className="mt-3 mb-0">
              {t("confirm", { count: selected.length })}
            </Alert>
          )}
        </Modal.Body>
        <Modal.Footer>
          <Button
            variant="outline-secondary"
            disabled={busy}
            onClick={closeForSession}
          >
            {t("later")}
          </Button>
          <Button
            variant="outline-secondary"
            disabled={busy}
            onClick={() => void dismiss()}
          >
            {t("dismiss")}
          </Button>
          {confirming ? (
            <>
              <Button
                variant="outline-secondary"
                disabled={busy}
                onClick={() => setConfirming(false)}
              >
                {t("cancel")}
              </Button>
              <Button
                variant="danger"
                disabled={busy || selected.length === 0}
                onClick={() => void remove()}
              >
                {busy ? t("removing") : t("delete", { count: selected.length })}
              </Button>
            </>
          ) : (
            <Button
              variant="danger"
              disabled={busy || selected.length === 0}
              onClick={() => setConfirming(true)}
            >
              {t("remove_button", { count: selected.length })}
            </Button>
          )}
        </Modal.Footer>
      </Modal>
    </>
  );
}
