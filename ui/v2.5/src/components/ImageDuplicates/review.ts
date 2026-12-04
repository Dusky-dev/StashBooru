export const defaultDuplicateMethod = "phash" as const;
export type DuplicateMatchMethod = "phash" | "embedding";

export function duplicateClusterURL(
  method: DuplicateMatchMethod,
  distance: string,
  threshold: string,
  stacks = false
): string {
  const params = new URLSearchParams({ method });
  if (method === "phash") {
    params.set("distance", distance);
  } else {
    params.set("threshold", threshold);
    params.set("neighbors", "20");
  }
  // Stacking asks for existing stacks; Duplicates never does.
  if (stacks) params.set("stacks", "true");
  return "image/visual-similarity/clusters?" + params.toString();
}

export interface SimilarImageMember {
  id: number;
  width: number;
  height: number;
  fileSize: number;
  preferred: boolean;
  /** Set on the Stacking tab for members already in a stack. */
  stackID?: number;
}

export interface SimilarImageStack {
  id: number;
  title: string;
  version: number;
  memberCount: number;
}

export interface SimilarImageGroup {
  ids: number[];
  members: SimilarImageMember[];
  preferredID: number;
  /** Stacking tab only: stacks the members already belong to. */
  stacks?: SimilarImageStack[];
  /** Stacking tab, EVA02 only: mean similarity of the group's matches. */
  score?: number;
}

/** Start a pair with distinct images, keeping the server suggestion as reference. */
export function duplicateComparisonPair(
  group: SimilarImageGroup,
  clickedID: number
): { referenceID: number; selectedID: number } {
  const ids = group.members.map((member) => member.id);
  const referenceID = ids.includes(group.preferredID)
    ? group.preferredID
    : ids[0];
  const selectedID =
    clickedID !== referenceID && ids.includes(clickedID)
      ? clickedID
      : (ids.find((id) => id !== referenceID) ?? referenceID);
  return { referenceID, selectedID };
}

export function duplicateGroupKey(group: SimilarImageGroup): string {
  return [...group.ids].sort((a, b) => a - b).join(":");
}

export function keptImageIDs(
  group: SimilarImageGroup,
  selected?: number[]
): number[] {
  const members = new Set(group.members.map((member) => member.id));
  const kept = (selected ?? [group.preferredID]).filter((id) =>
    members.has(id)
  );
  return kept.length ? [...new Set(kept)] : [group.members[0].id];
}

export function duplicateReviewPlan(
  group: SimilarImageGroup,
  selected?: number[]
): { keep: number[]; remove: number[] } {
  const keep = keptImageIDs(group, selected);
  const kept = new Set(keep);
  return {
    keep,
    remove: group.members
      .map((member) => member.id)
      .filter((id) => !kept.has(id)),
  };
}

/** Build a safe add-only metadata transfer independent of deletion selections. */
export function similarityMetadataCopyPlan(
  group: SimilarImageGroup,
  selectedSourceID: number,
  selectedTargetIDs: number[]
): { sourceImageID: number; targetImageIDs: number[] } {
  const memberIDs = group.members.map((member) => member.id);
  const sourceImageID = memberIDs.includes(selectedSourceID)
    ? selectedSourceID
    : memberIDs.includes(group.preferredID)
      ? group.preferredID
      : (memberIDs[0] ?? 0);
  const targetImageIDs = [
    ...new Set(
      selectedTargetIDs.filter(
        (id) => memberIDs.includes(id) && id !== sourceImageID
      )
    ),
  ];
  return { sourceImageID, targetImageIDs };
}

export function readableFileSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return "Unknown size";
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(0) + " KiB";
  return (bytes / (1024 * 1024)).toFixed(2) + " MiB";
}

/** Most members one stack can hold (the server's limit). */
export const maxStackMembers = 200;

/**
 * What the Stacking tab can do with the members picked in a group: create a
 * stack from the picked members that are not stacked yet, or add them to one
 * existing stack. Picked members that are already stacked are never moved.
 */
export function stackingPlan(group: SimilarImageGroup, picked: number[]) {
  const pickedSet = new Set(picked);
  const unstacked = group.members
    .filter((member) => pickedSet.has(member.id) && !member.stackID)
    .map((member) => member.id);
  const addTo = (group.stacks ?? []).map((stack) => {
    const anchor = group.members.find((member) => member.stackID === stack.id);
    return {
      stack,
      anchorID: anchor?.id,
      canAdd:
        !!anchor &&
        unstacked.length > 0 &&
        stack.memberCount + unstacked.length <= maxStackMembers,
    };
  });
  return {
    unstacked,
    canCreate: unstacked.length >= 2 && unstacked.length <= maxStackMembers,
    addTo,
  };
}
