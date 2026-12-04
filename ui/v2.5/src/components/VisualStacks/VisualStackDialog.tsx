import { useCallback, useEffect, useRef, useState } from "react";
import { useApolloClient } from "@apollo/client";
import { Alert, Button, Form } from "react-bootstrap";
import * as GQL from "src/core/generated-graphql";
import { ModalComponent } from "../Shared/Modal";
import {
  parseMemberURL,
  reorderStackMembers,
  stackKey,
  stackPath,
} from "./identity";
import { StackMember, memberThumbnail, memberTitle } from "./media";
import { useMemberDrag } from "./useMemberDrag";

interface Props {
  stackID?: string;
  selection?: GQL.MediaReferenceInput[];
  onStacked?: (media: GQL.MediaReferenceInput[]) => void;
  onClose: () => void;
}
const labels = [
  "",
  "Original",
  "Edited variant",
  "Converted copy",
  "Upscale",
  "Restoration",
];

export function VisualStackDialog({
  stackID,
  selection: providedSelection = [],
  onStacked,
  onClose,
}: Props) {
  const client = useApolloClient();
  const selection = useRef(providedSelection);
  const [targetID, setTargetID] = useState(stackID);
  const [snapshot, setSnapshot] = useState<GQL.VisualStackDataFragment>();
  const [rows, setRows] = useState<StackMember[]>([]);
  const [title, setTitle] = useState("");
  const [representative, setRepresentative] = useState("");
  const [splitKeys, setSplitKeys] = useState<Set<string>>(new Set());
  const [merge, setMerge] = useState<GQL.VisualStackDataFragment>();
  const [memberURL, setMemberURL] = useState("");
  const [showSimilar, setShowSimilar] = useState(false);
  const [similarDistance, setSimilarDistance] = useState(5);
  const [similarPage, setSimilarPage] = useState(1);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const [orderMessage, setOrderMessage] = useState("");
  function reorder(source: string, target: string) {
    const next = reorderStackMembers(rows, source, target);
    if (next === rows) return;
    setRows(next);
    setOrderMessage(
      `${source} moved to position ${next.findIndex((row) => row.id === source) + 1} of ${next.length}.`
    );
  }
  const memberDrag = useMemberDrag(busy, reorder);
  const query = GQL.useFindVisualStackQuery({
    variables: { id: targetID ?? "" },
    skip: !targetID,
    fetchPolicy: "network-only",
  });
  const [create] = GQL.useVisualStackCreateMutation();
  const [update] = GQL.useVisualStackUpdateMutation();
  const [split] = GQL.useVisualStackSplitMutation();
  const [mergeStacks] = GQL.useVisualStackMergeMutation();
  const [destroy] = GQL.useVisualStackDestroyMutation();
  const stack = query.data?.findVisualStack;
  // Search by the representative's current primary-file pHash when possible.
  const referenceImage =
    rows.find((row) => row.id === representative && row.image) ??
    rows.find((row) => row.image);
  const similarQuery = GQL.useFindImagesQuery({
    skip: !showSimilar || !referenceImage,
    fetchPolicy: "network-only",
    variables: {
      filter: {
        page: similarPage,
        per_page: 50,
        sort: `perceptual_similarity:${similarDistance}:${referenceImage?.media.id ?? 0}:phash`,
      },
    },
  });
  const candidates = (similarQuery.data?.findImages.images ?? []).filter(
    (image) => !rows.some((row) => row.id === `image:${image.id}`)
  );

  const adopt = useCallback((value: GQL.VisualStackDataFragment) => {
    if (!mounted.current) return;
    setSnapshot(value);
    setRows(value.members);
    setTitle(value.title);
    setRepresentative(value.representative);
    setSplitKeys(new Set());
    setMerge(undefined);
  }, []);
  useEffect(() => {
    if (stack && stack.id === targetID && snapshot?.id !== targetID)
      adopt(stack);
  }, [stack, targetID, snapshot?.id, adopt]);
  useEffect(() => {
    if (targetID) return;
    let disposed = false;
    async function load() {
      if (selection.current.length < 2 || selection.current.length > 200) {
        setError("Select between 2 and 200 members.");
        return;
      }
      setBusy(true);
      try {
        const loaded: StackMember[] = [];
        // Bound concurrent native reads; no full-library query or inference.
        for (let start = 0; start < selection.current.length; start += 8) {
          loaded.push(
            ...(await Promise.all(
              selection.current
                .slice(start, start + 8)
                .map(async (media, i) => {
                  const image =
                    media.kind === GQL.MediaKind.Image
                      ? (
                          await client.query({
                            query: GQL.FindImageDocument,
                            variables: { id: media.id },
                          })
                        ).data.findImage
                      : undefined;
                  const scene =
                    media.kind === GQL.MediaKind.Video
                      ? (
                          await client.query({
                            query: GQL.FindSceneDocument,
                            variables: { id: media.id },
                          })
                        ).data.findScene
                      : undefined;
                  if (!image && !scene)
                    throw new Error(
                      `Member ${stackKey(media)} does not exist.`
                    );
                  return {
                    id: stackKey(media),
                    media,
                    position: start + i,
                    label: "",
                    representative: false,
                    image,
                    scene,
                  };
                })
            ))
          );
        }
        if (!disposed) {
          setRows(loaded);
          setRepresentative(loaded[0].id);
        }
      } catch (e) {
        if (!disposed) setError(String(e));
      } finally {
        if (!disposed) setBusy(false);
      }
    }
    void load();
    return () => {
      disposed = true;
    };
  }, [targetID, client]);

  const groupedSelection = !targetID
    ? rows.filter((m) => m.image?.visual_stack || m.scene?.visual_stack)
    : [];
  const groupedStackIDs = Array.from(
    new Set(
      groupedSelection.map(
        (m) => (m.image?.visual_stack ?? m.scene?.visual_stack)!.id
      )
    )
  );
  const ungroupedSelection = !targetID
    ? rows.filter((m) => !m.image?.visual_stack && !m.scene?.visual_stack)
    : [];
  const members = rows.map((m) => ({
    media: { kind: m.media.kind, id: m.media.id },
    label: m.label,
  }));
  const rep = rows.find((m) => m.id === representative)?.media;
  const dirty =
    snapshot &&
    (title !== snapshot.title ||
      representative !== snapshot.representative ||
      JSON.stringify(members) !==
        JSON.stringify(
          snapshot.members.map((m) => ({
            media: { kind: m.media.kind, id: m.media.id },
            label: m.label,
          }))
        ));
  async function refresh() {
    for (const m of [
      ...rows,
      ...(snapshot?.members ?? []),
      ...(merge?.members ?? []),
    ]) {
      const id = client.cache.identify({
        __typename: m.media.kind === GQL.MediaKind.Image ? "Image" : "Scene",
        id: m.media.id,
      });
      if (id) client.cache.evict({ id, fieldName: "visual_stack" });
    }
    await client.refetchQueries({
      include: [
        "FindMedia",
        "FindImages",
        "FindScenes",
        "FindImage",
        "FindScene",
        "FindVisualStack",
        "FindVisualStackForMedia",
      ],
    });
  }
  async function run(action: () => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await action();
    } catch (e) {
      if (mounted.current) setError(String(e));
    } finally {
      if (mounted.current) setBusy(false);
    }
  }
  function notifyStacked(value: GQL.VisualStackDataFragment) {
    if (mounted.current)
      onStacked?.(value.members.map((member) => member.media));
  }
  const save = () =>
    run(async () => {
      if (!rep) throw new Error("Choose a representative.");
      const value = snapshot
        ? (
            await update({
              variables: {
                input: {
                  id: snapshot.id,
                  version: snapshot.version,
                  title,
                  members,
                  representative: rep,
                },
              },
            })
          ).data?.visualStackUpdate
        : (
            await create({
              variables: { input: { title, members, representative: rep } },
            })
          ).data?.visualStackCreate;
      if (!value) throw new Error("Stack save did not return a stack.");
      notifyStacked(value);
      await refresh();
      if (mounted.current) onClose();
    });
  function move(index: number, direction: -1 | 1) {
    const target = rows[index + direction];
    if (target) reorder(rows[index].id, target.id);
  }
  const reviewMember = (media?: GQL.MediaReferenceInput) =>
    run(async () => {
      if (!media)
        throw new Error(
          "Enter an Image or Video URL, such as /images/123 or /scenes/123."
        );
      if (rows.some((m) => m.id === stackKey(media)))
        throw new Error("That member is already in this stack.");
      const found = (
        await client.query({
          query: GQL.FindVisualStackForMediaDocument,
          variables: { media },
          fetchPolicy: "network-only",
        })
      ).data.findVisualStackForMedia;
      if (found) {
        if (!snapshot)
          throw new Error(
            "This member already belongs to a stack. Manage or merge that stack."
          );
        if (mounted.current) setMerge(found);
        return;
      }
      if (rows.length >= 200)
        throw new Error("A stack can contain at most 200 members.");
      const image =
        media.kind === "IMAGE"
          ? (
              await client.query({
                query: GQL.FindImageDocument,
                variables: { id: media.id },
                fetchPolicy: "network-only",
              })
            ).data.findImage
          : undefined;
      const scene =
        media.kind === "VIDEO"
          ? (
              await client.query({
                query: GQL.FindSceneDocument,
                variables: { id: media.id },
                fetchPolicy: "network-only",
              })
            ).data.findScene
          : undefined;
      if (!image && !scene) throw new Error("Member does not exist.");
      if (!mounted.current) return;
      setRows([
        ...rows,
        {
          id: stackKey(media),
          media: {
            ...media,
            kind:
              media.kind === "IMAGE"
                ? GQL.MediaKind.Image
                : GQL.MediaKind.Video,
          },
          position: rows.length,
          label: "",
          representative: false,
          image,
          scene,
        },
      ]);
      setMemberURL("");
    });
  const add = () => {
    const parsed = parseMemberURL(memberURL);
    return reviewMember(
      parsed
        ? {
            ...parsed,
            kind:
              parsed.kind === "IMAGE"
                ? GQL.MediaKind.Image
                : GQL.MediaKind.Video,
          }
        : undefined
    );
  };

  const mergeSelectionInto = (targetStackID: string) =>
    run(async () => {
      const loaded: GQL.VisualStackDataFragment[] = await Promise.all(
        groupedStackIDs.map(async (id) => {
          const value: GQL.VisualStackDataFragment | undefined = (
            await client.query({
              query: GQL.FindVisualStackDocument,
              variables: { id },
              fetchPolicy: "network-only",
            })
          ).data.findVisualStack;
          if (!value) throw new Error(`Stack ${id} no longer exists.`);
          return value;
        })
      );
      const target = loaded.find((value) => value.id === targetStackID);
      if (!target) throw new Error("Target stack no longer exists.");

      const orderedStacks = [
        target,
        ...loaded.filter((value) => value.id !== target.id),
      ];
      const combinedCount =
        orderedStacks.reduce((sum, value) => sum + value.member_count, 0) +
        ungroupedSelection.length;
      if (combinedCount > 200)
        throw new Error("Merged stack would exceed 200 members.");

      let value = target;
      if (orderedStacks.length > 1) {
        const targetRepresentative = target.members.find(
          (member) => member.representative
        )?.media;
        if (!targetRepresentative)
          throw new Error("Target stack has no representative.");

        const mergedValue = (
          await mergeStacks({
            variables: {
              input: {
                stacks: orderedStacks.map((stack) => ({
                  id: stack.id,
                  version: stack.version,
                })),
                title: target.title,
                representative: {
                  kind: targetRepresentative.kind,
                  id: targetRepresentative.id,
                },
              },
            },
          })
        ).data?.visualStackMerge;
        if (!mergedValue)
          throw new Error("Stack merge did not return a stack.");
        value = mergedValue;
        notifyStacked(mergedValue);
      }

      const existing = new Set(
        value.members.map((member) => stackKey(member.media))
      );
      const additions = ungroupedSelection.filter(
        (member) => !existing.has(member.id)
      );
      if (additions.length > 0) {
        const currentRepresentative = value.members.find(
          (member) => member.representative
        )?.media;
        if (!currentRepresentative)
          throw new Error("Target stack has no representative.");

        const updatedValue = (
          await update({
            variables: {
              input: {
                id: value.id,
                version: value.version,
                title: value.title,
                members: [
                  ...value.members.map((member) => ({
                    media: {
                      kind: member.media.kind,
                      id: member.media.id,
                    },
                    label: member.label,
                  })),
                  ...additions.map((member) => ({
                    media: {
                      kind: member.media.kind,
                      id: member.media.id,
                    },
                    label: member.label,
                  })),
                ],
                representative: {
                  kind: currentRepresentative.kind,
                  id: currentRepresentative.id,
                },
              },
            },
          })
        ).data?.visualStackUpdate;
        if (!updatedValue)
          throw new Error("Adding selected media did not return a stack.");
        value = updatedValue;
        notifyStacked(updatedValue);
      }

      await refresh();
      if (mounted.current) {
        setTargetID(value.id);
        adopt(value);
      }
    });

  return (
    <ModalComponent
      show
      header={targetID ? "Manage stack" : "Create stack"}
      onHide={onClose}
      modalProps={{ size: "lg" }}
      cancel={{ onClick: onClose }}
      accept={{ text: snapshot ? "Save stack" : "Create stack", onClick: save }}
      isRunning={busy}
      disabled={Boolean(
        query.loading || query.error || !rep || groupedSelection.length
      )}
      leftFooterButtons={
        snapshot && (
          <Button
            variant="danger"
            disabled={busy}
            onClick={() =>
              run(async () => {
                await destroy({
                  variables: {
                    input: { id: snapshot.id, version: snapshot.version },
                  },
                });
                await refresh();
                if (mounted.current) onClose();
              })
            }
          >
            Unstack all (keep media)
          </Button>
        )
      }
    >
      <p>
        Grouping keeps each member’s file and metadata separate. Selection and
        file actions target individual members.
      </p>
      {(error || query.error) && (
        <Alert variant="danger">{error || query.error?.message}</Alert>
      )}
      {snapshot && (
        <Button
          size="sm"
          variant="secondary"
          disabled={busy}
          onClick={() =>
            run(async () => {
              const value = (await query.refetch()).data.findVisualStack;
              if (!value) throw new Error("Stack no longer exists.");
              adopt(value);
            })
          }
        >
          Reload (discard edits)
        </Button>
      )}
      {groupedSelection.length > 0 && (
        <Alert variant="warning">
          <div>
            Some selected members already belong to a stack. Manage an existing
            stack, or merge the full selection into one of them.
          </div>
          {groupedStackIDs.length > 1 && (
            <small className="d-block mt-1">
              Merging also includes every member of the selected existing
              stacks, not only the members currently selected.
            </small>
          )}
          <div className="visual-stack-selection-actions">
            {groupedStackIDs.map((id) => (
              <div className="visual-stack-selection-action" key={id}>
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={busy}
                  onClick={() => {
                    setSnapshot(undefined);
                    setTargetID(id);
                  }}
                >
                  Manage stack {id}
                </Button>
                {(groupedStackIDs.length > 1 ||
                  ungroupedSelection.length > 0) && (
                  <Button
                    size="sm"
                    disabled={busy}
                    onClick={() => mergeSelectionInto(id)}
                  >
                    {/* With one existing stack this only adds the other
                        selected members; nothing is merged. */}
                    {groupedStackIDs.length > 1
                      ? `Merge selection into stack ${id}`
                      : `Add selection to stack ${id}`}
                  </Button>
                )}
              </div>
            ))}
          </div>
        </Alert>
      )}
      <Form.Group controlId="visual-stack-title">
        <Form.Label>Stack title (optional)</Form.Label>
        <Form.Control
          className="text-input"
          value={title}
          maxLength={200}
          disabled={busy}
          onChange={(e) => setTitle(e.target.value)}
        />
      </Form.Group>
      <small id="visual-stack-order-help" className="d-block mb-2">
        Drag a member’s handle to reorder, or use its up/down buttons. Save
        stack to apply the order.
      </small>
      <div className="sr-only" role="status">
        {orderMessage}
      </div>
      <div
        className="visual-stack-editor"
        ref={memberDrag.editorRef}
        onKeyDown={(e) => {
          if (e.key === "Escape" && memberDrag.drag) {
            e.preventDefault();
            e.stopPropagation();
            memberDrag.cancel();
          }
        }}
      >
        {rows.map((m, i) => (
          <div
            className={`visual-stack-editor-member${memberDrag.drag?.source === m.id ? " dragging" : ""}${memberDrag.drag?.target === m.id && memberDrag.drag.source !== m.id ? (rows.findIndex((row) => row.id === memberDrag.drag?.source) < i ? " drop-after" : " drop-before") : ""}`}
            key={m.id}
            data-member-id={m.id}
          >
            <Button
              size="sm"
              variant="secondary"
              className="visual-stack-drag-handle"
              aria-label={`Drag ${m.id} to reorder`}
              aria-describedby="visual-stack-order-help"
              disabled={busy}
              onPointerDown={(e) => memberDrag.onPointerDown(m.id, e)}
              onPointerMove={memberDrag.onPointerMove}
              onPointerUp={memberDrag.onPointerUp}
              onPointerCancel={memberDrag.cancel}
              onLostPointerCapture={memberDrag.cancel}
            >
              ↕
            </Button>
            <img src={memberThumbnail(m)} alt="" />
            <div className="visual-stack-member-info">
              <a href={stackPath(m.media)}>{memberTitle(m)}</a>
              <small>
                {m.media.kind === GQL.MediaKind.Image ? "Image" : "Video"} ·{" "}
                {m.media.id}
              </small>
              <Form.Control
                as="select"
                className="input-control"
                aria-label={`Relationship for ${m.id}`}
                value={m.label}
                disabled={busy}
                onChange={(e) =>
                  setRows(
                    rows.map((row) =>
                      row.id === m.id ? { ...row, label: e.target.value } : row
                    )
                  )
                }
              >
                {Array.from(new Set([...labels, m.label])).map((label) => (
                  <option key={label} value={label}>
                    {label || "No relationship label"}
                  </option>
                ))}
              </Form.Control>
            </div>
            <div className="visual-stack-member-controls">
              <Form.Check
                type="radio"
                name="stack-representative"
                label="Representative"
                aria-label={`Representative ${m.id}`}
                checked={representative === m.id}
                disabled={busy}
                onChange={() => {
                  setRepresentative(m.id);
                  setSimilarPage(1);
                }}
              />
              {snapshot && (
                <Form.Check
                  label="Split out"
                  aria-label={`Split ${m.id}`}
                  checked={splitKeys.has(m.id)}
                  disabled={busy}
                  onChange={(e) => {
                    const next = new Set(splitKeys);
                    if (e.target.checked) next.add(m.id);
                    else next.delete(m.id);
                    setSplitKeys(next);
                  }}
                />
              )}
              <Button
                size="sm"
                disabled={busy || i === 0}
                aria-label={`Move ${m.id} up`}
                onClick={() => move(i, -1)}
              >
                ↑
              </Button>
              <Button
                size="sm"
                disabled={busy || i === rows.length - 1}
                aria-label={`Move ${m.id} down`}
                onClick={() => move(i, 1)}
              >
                ↓
              </Button>
              <Button
                size="sm"
                variant="secondary"
                disabled={busy || rows.length <= (snapshot ? 1 : 2)}
                aria-label={`Remove ${m.id} from stack`}
                onClick={() => {
                  const next = rows.filter((row) => row.id !== m.id);
                  setRows(next);
                  if (representative === m.id) setRepresentative(next[0].id);
                  const selected = new Set(splitKeys);
                  selected.delete(m.id);
                  setSplitKeys(selected);
                }}
              >
                Remove
              </Button>
            </div>
          </div>
        ))}
      </div>
      <Form.Group controlId="visual-stack-member-url">
        <Form.Label>Add member by Image or Video URL</Form.Label>
        <Form.Control
          className="text-input"
          value={memberURL}
          placeholder="/images/123 or /scenes/123"
          disabled={busy}
          onChange={(e) => setMemberURL(e.target.value)}
        />
      </Form.Group>
      <Button disabled={busy || !memberURL} onClick={add}>
        Review member
      </Button>
      <section
        className="visual-stack-similarity mt-3"
        aria-label="Find similar Images"
      >
        <Button
          size="sm"
          variant="secondary"
          disabled={busy || !referenceImage}
          onClick={() => setShowSimilar((current) => !current)}
          aria-expanded={showSimilar}
        >
          {showSimilar ? "Hide similar Images" : "Find similar Images (pHash)"}
        </Button>
        {!referenceImage && (
          <small className="d-block">
            Add an Image member to search for visually similar Images.
          </small>
        )}
        {showSimilar && referenceImage && (
          <>
            <p className="mt-2 mb-2">
              Compare Images with {memberTitle(referenceImage)} using current
              primary-file pHashes. Add a result, then save the stack.
            </p>
            <Form.Group controlId="stack-similarity-distance">
              <Form.Label>Maximum pHash distance</Form.Label>
              <Form.Control
                as="select"
                className="input-control"
                value={similarDistance}
                disabled={busy}
                onChange={(event) => {
                  setSimilarDistance(Number(event.currentTarget.value));
                  setSimilarPage(1);
                }}
              >
                {[0, 1, 2, 3, 4, 5, 6, 7, 8].map((distance) => (
                  <option key={distance} value={distance}>
                    {distance}
                    {distance === 5 ? " (default)" : ""}
                  </option>
                ))}
              </Form.Control>
            </Form.Group>
            {similarQuery.loading && (
              <p role="status">Searching similar Images…</p>
            )}
            {similarQuery.error && (
              <Alert variant="warning">
                {similarQuery.error.message}. Generate perceptual hashes in
                Tasks if the reference Image has no current pHash.
              </Alert>
            )}
            {!similarQuery.loading && !similarQuery.error && (
              <>
                <small className="d-block mb-2">
                  {similarQuery.data?.findImages.count ?? 0} matching Images;
                  current stack members are excluded from these candidates.
                </small>
                {candidates.length === 0 && (
                  <p>No additional matches on this page.</p>
                )}
                <div className="visual-stack-similar-results">
                  {candidates.map((image) => (
                    <div className="visual-stack-similar-row" key={image.id}>
                      <img src={image.paths.thumbnail ?? ""} alt="" />
                      <div className="visual-stack-member-info">
                        <a
                          href={`/images/${image.id}`}
                          target="_blank"
                          rel="noreferrer"
                        >
                          {image.title || `Image ${image.id}`}
                        </a>
                        {image.visual_stack && (
                          <small>
                            Already belongs to stack {image.visual_stack.id}.
                            Review merging rather than duplicating its
                            membership.
                          </small>
                        )}
                      </div>
                      <Button
                        size="sm"
                        disabled={busy || rows.length >= 200}
                        onClick={() =>
                          void reviewMember({
                            kind: GQL.MediaKind.Image,
                            id: image.id,
                          })
                        }
                      >
                        {image.visual_stack ? "Review stack" : "Add to stack"}
                      </Button>
                    </div>
                  ))}
                </div>
                {(similarQuery.data?.findImages.count ?? 0) > 50 && (
                  <div className="mt-2">
                    <Button
                      size="sm"
                      variant="secondary"
                      disabled={busy || similarPage <= 1}
                      onClick={() => setSimilarPage((page) => page - 1)}
                    >
                      Previous
                    </Button>{" "}
                    <span>Page {similarPage}</span>{" "}
                    <Button
                      size="sm"
                      variant="secondary"
                      disabled={
                        busy ||
                        similarPage * 50 >=
                          (similarQuery.data?.findImages.count ?? 0)
                      }
                      onClick={() => setSimilarPage((page) => page + 1)}
                    >
                      Next
                    </Button>
                  </div>
                )}
              </>
            )}
          </>
        )}
      </section>
      {snapshot && (
        <div className="mt-3">
          <Button
            disabled={
              busy ||
              Boolean(dirty) ||
              splitKeys.size < 2 ||
              splitKeys.size >= rows.length
            }
            onClick={() =>
              run(async () => {
                const moved = rows.filter((m) => splitKeys.has(m.id));
                await split({
                  variables: {
                    input: {
                      id: snapshot.id,
                      version: snapshot.version,
                      members: moved.map((m) => m.media),
                      representative:
                        moved.find((m) => m.id === representative)?.media ??
                        moved[0].media,
                      title: "",
                    },
                  },
                });
                if (mounted.current) onStacked?.(moved.map((m) => m.media));
                await refresh();
                if (mounted.current) onClose();
              })
            }
          >
            Split selected members into a new stack
          </Button>
          <small className="d-block">
            Save edits first. Select at least two members and leave one in this
            stack.
          </small>
        </div>
      )}
      {snapshot && merge && (
        <Alert variant="info" className="mt-3">
          Merge all {merge.member_count} members of “
          {merge.title || `Stack ${merge.id}`}” into this stack? All files
          remain.
          <Button
            className="ml-2"
            disabled={
              busy || Boolean(dirty) || rows.length + merge.member_count > 200
            }
            onClick={() =>
              run(async () => {
                if (!rep) throw new Error("Choose a representative.");
                const value = (
                  await mergeStacks({
                    variables: {
                      input: {
                        stacks: [
                          { id: snapshot.id, version: snapshot.version },
                          { id: merge.id, version: merge.version },
                        ],
                        title,
                        representative: rep,
                      },
                    },
                  })
                ).data?.visualStackMerge;
                if (!value)
                  throw new Error("Stack merge did not return a stack.");
                notifyStacked(value);
                await refresh();
                if (mounted.current) adopt(value);
              })
            }
          >
            Merge stacks (keep all members)
          </Button>
        </Alert>
      )}
    </ModalComponent>
  );
}
