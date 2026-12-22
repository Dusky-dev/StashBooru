import { useEffect, useState } from "react";
import { Alert, Button, Form, Modal } from "react-bootstrap";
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

async function readReport(): Promise<Report> {
  const data = await fetch(endpoint, { cache: "no-store" }).then(
    readBooruResponse<Report>
  );
  if (!data || !Array.isArray(data.groups)) {
    throw new Error("The duplicate check is unavailable.");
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
  return (
    <div className="d-flex align-items-center gap-2">
      <img
        src={`image/${item.imageID}/thumbnail`}
        alt=""
        loading="lazy"
        style={{ width: 48, height: 48, objectFit: "cover" }}
      />
      <div className="small text-break">
        <strong>{kept ? "Keep" : "Remove"}</strong>{" "}
        <Link to={`/images/${item.imageID}`} target="_blank">
          {fileName(item.path)}
        </Link>
        <div className="text-muted">
          Converted {new Date(item.convertedAt).toLocaleString()}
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
  const [report, setReport] = useState<Report>();
  const [open, setOpen] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [selected, setSelected] = useState<number[]>([]);
  const [visibleCount, setVisibleCount] = useState(100);

  useEffect(() => {
    let mounted = true;
    void readReport()
      .then((data) => {
        if (!mounted) return;
        setReport(data);
        setSelected(suggestedRemovals(data.groups));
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
  }, []);

  const closeForSession = () => {
    postponeForSession();
    setConfirming(false);
    setOpen(false);
  };

  const review = async () => {
    setError("");
    setNotice("");
    try {
      const data = await readReport();
      setReport(data);
      setSelected(suggestedRemovals(data.groups));
      setVisibleCount(100);
      setOpen(true);
    } catch (cause) {
      setError(String(cause));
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
            problems.push(`Image ${result.imageID}: ${result.error}`);
          } else {
            removed++;
            if (result.warning) {
              problems.push(`Image ${result.imageID}: ${result.warning}`);
            }
          }
        }
      }
    } catch (cause) {
      problems.unshift(String(cause));
    }
    try {
      const data = await readReport();
      setReport(data);
      setSelected(suggestedRemovals(data.groups));
    } catch {
      // Keep the last preview.
    }
    setConfirming(false);
    setBusy(false);
    setNotice(
      removed > 0
        ? `Removed ${removed} newer cop${removed === 1 ? "y" : "ies"}. Their tags, galleries and links were added to the kept images.`
        : ""
    );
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
          Review re-downloaded duplicates
        </Button>
      )}
      <Modal show={open} onHide={closeForSession} size="lg" centered>
        <Modal.Header closeButton={!busy}>
          <Modal.Title>Re-downloaded duplicates</Modal.Title>
        </Modal.Header>
        <Modal.Body>
          <p>
            A change on Pawchive made some posts you had already downloaded look
            new, so they were saved and converted a second time. These pairs
            were converted from the same original file.
          </p>
          <p className="small">
            For each pair the older image is kept, because your ratings,
            galleries and edits are most likely on it. Tags, characters,
            artists, copyrights, galleries and links that only the newer copy
            has are added to it first, as are its rating, title, details and
            date where the kept image has none. The newer image and its file are
            then deleted the same way as deleting an image in Stash (to the
            Trash, if it is on).
          </p>
          {otherPosts > 0 && (
            <Alert variant="info">
              {otherPosts} pair(s) are the same file saved from different posts,
              which may be on purpose. They are listed but not selected.
            </Alert>
          )}
          {error && (
            <Alert variant="warning" style={{ whiteSpace: "pre-line" }}>
              {error}
            </Alert>
          )}
          {notice && <Alert variant="success">{notice}</Alert>}
          {report?.truncated && (
            <Alert variant="warning">
              Only the first 5,000 pairs are shown. Run the check again after
              removing these.
            </Alert>
          )}
          {groups.length === 0 && <p>No duplicates are left.</p>}
          <div style={{ maxHeight: 360, overflowY: "auto" }}>
            {groups.slice(0, visibleCount).map((group) => (
              <div
                className="border-bottom py-2"
                key={group.originalMD5 + group.keep.imageID}
              >
                {!group.suggested && (
                  <div className="small text-muted">
                    Saved from another post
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
                      aria-label={`Remove ${fileName(item.path)}`}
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
              Show more
            </Button>
          )}
          {confirming && (
            <Alert variant="danger" className="mt-3 mb-0">
              Delete {selected.length} newer cop
              {selected.length === 1 ? "y" : "ies"} and their files? The kept
              images are not changed except for what is added to them.
            </Alert>
          )}
        </Modal.Body>
        <Modal.Footer>
          <Button
            variant="outline-secondary"
            disabled={busy}
            onClick={closeForSession}
          >
            Later
          </Button>
          <Button
            variant="outline-secondary"
            disabled={busy}
            onClick={() => void dismiss()}
          >
            Don't show again
          </Button>
          {confirming ? (
            <>
              <Button
                variant="outline-secondary"
                disabled={busy}
                onClick={() => setConfirming(false)}
              >
                Cancel
              </Button>
              <Button
                variant="danger"
                disabled={busy || selected.length === 0}
                onClick={() => void remove()}
              >
                {busy ? "Removing…" : `Delete ${selected.length}`}
              </Button>
            </>
          ) : (
            <Button
              variant="danger"
              disabled={busy || selected.length === 0}
              onClick={() => setConfirming(true)}
            >
              Remove {selected.length} newer cop
              {selected.length === 1 ? "y" : "ies"}
            </Button>
          )}
        </Modal.Footer>
      </Modal>
    </>
  );
}
