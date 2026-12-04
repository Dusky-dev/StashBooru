import { useRef, useState } from "react";
import { Badge, Button, Card, Form } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import { Link } from "react-router-dom";
import * as GQL from "src/core/generated-graphql";
import { VisualStackDialog } from "../VisualStacks/VisualStackDialog";
import {
  duplicateGroupKey,
  maxStackMembers,
  readableFileSize,
  type SimilarImageGroup,
  stackingPlan,
} from "./review";

const image = (id: number): GQL.MediaReferenceInput => ({
  kind: GQL.MediaKind.Image,
  id: String(id),
});

/**
 * One similarity group on the Stacking tab. It only groups Images into
 * stacks; it has no delete path. Its member picks are its own (unpicked
 * means "leave out", never "remove").
 */
export function StackingGroup({
  group,
  index,
  onDismiss,
  onStacked,
}: {
  group: SimilarImageGroup;
  index: number;
  onDismiss: () => void;
  onStacked: (imageIDs: number[]) => void;
}) {
  const intl = useIntl();
  const key = duplicateGroupKey(group);
  const [picked, setPicked] = useState(() =>
    group.members.map((member) => member.id)
  );
  const [dialog, setDialog] = useState<GQL.MediaReferenceInput[]>();
  // Stacked Images are reported when the dialog closes, so the group (and
  // the open dialog) is not removed while the user is still in it.
  const stacked = useRef<number[]>([]);
  const closeDialog = () => {
    setDialog(undefined);
    if (stacked.current.length) onStacked(stacked.current);
    stacked.current = [];
  };
  const plan = stackingPlan(group, picked);
  const stacks = group.stacks ?? [];
  const toggle = (id: number) =>
    setPicked((current) =>
      current.includes(id)
        ? current.filter((value) => value !== id)
        : [...current, id]
    );
  const stackName = (stack: { id: number; title: string }) =>
    stack.title ||
    intl.formatMessage({ id: "stacking_review.stack_name" }, { id: stack.id });

  return (
    <Card className="duplicate-review-group stacking-review-group">
      <Card.Header className="duplicate-review-group-heading">
        <div>
          <strong>
            <FormattedMessage
              id="stacking_review.group"
              values={{ number: index + 1 }}
            />
          </strong>
          <span className="text-muted ml-2">
            <FormattedMessage
              id="stacking_review.group_size"
              values={{ count: group.members.length }}
            />
            {group.score !== undefined &&
              " · " +
                intl.formatMessage(
                  { id: "stacking_review.score" },
                  { score: Math.round(group.score * 100) }
                )}
          </span>
        </div>
        <div className="duplicate-review-group-actions">
          <Button
            size="sm"
            variant="secondary"
            onClick={() => setPicked(group.members.map((member) => member.id))}
          >
            <FormattedMessage id="stacking_review.pick_all" />
          </Button>
          <Button size="sm" variant="secondary" onClick={() => setPicked([])}>
            <FormattedMessage id="stacking_review.pick_none" />
          </Button>
          <Button
            size="sm"
            variant="secondary"
            onClick={onDismiss}
            title={intl.formatMessage({
              id: "stacking_review.not_a_stack_help",
            })}
          >
            <FormattedMessage id="stacking_review.not_a_stack" />
          </Button>
        </div>
      </Card.Header>
      <Card.Body>
        {stacks.length > 0 && (
          <div className="stacking-review-stacks">
            {plan.addTo.map(({ stack, anchorID, canAdd }) => (
              <div className="stacking-review-stack" key={stack.id}>
                <div>
                  <strong>{stackName(stack)}</strong>
                  <span className="text-muted ml-2">
                    <FormattedMessage
                      id="stacking_review.stack_size"
                      values={{ count: stack.memberCount }}
                    />
                  </span>
                </div>
                <Button
                  size="sm"
                  disabled={!canAdd}
                  onClick={() =>
                    anchorID &&
                    setDialog([
                      image(anchorID),
                      ...plan.unstacked.map((id) => image(id)),
                    ])
                  }
                >
                  <FormattedMessage id="stacking_review.add_to_stack" />
                </Button>
              </div>
            ))}
            {stacks.length > 1 && (
              <small className="text-muted d-block">
                <FormattedMessage id="stacking_review.several_stacks" />
              </small>
            )}
          </div>
        )}
        <div className="duplicate-review-images">
          {group.members.map((member) => {
            const isPicked = picked.includes(member.id);
            return (
              <div
                className={
                  "duplicate-review-image" +
                  (isPicked ? " stacking-review-picked" : "")
                }
                key={member.id}
              >
                <Link
                  to={"/images/" + member.id}
                  target="_blank"
                  className="duplicate-review-preview"
                >
                  <img
                    src={"image/" + member.id + "/thumbnail"}
                    alt={intl.formatMessage(
                      { id: "stacking_review.image" },
                      { id: member.id }
                    )}
                    loading="lazy"
                  />
                </Link>
                <div className="duplicate-review-image-details">
                  <div className="duplicate-review-image-id">
                    <FormattedMessage
                      id="stacking_review.image"
                      values={{ id: member.id }}
                    />
                    {member.stackID && (
                      <Badge variant="info">
                        <FormattedMessage
                          id="stacking_review.in_stack"
                          values={{ id: member.stackID }}
                        />
                      </Badge>
                    )}
                  </div>
                  <span className="text-muted">
                    {member.width > 0 && member.height > 0
                      ? member.width + " × " + member.height + " · "
                      : ""}
                    {readableFileSize(member.fileSize)}
                  </span>
                  <Form.Check
                    type="checkbox"
                    id={"stacking-pick-" + key + "-" + member.id}
                    checked={isPicked}
                    label={intl.formatMessage({
                      id: "stacking_review.include",
                    })}
                    onChange={() => toggle(member.id)}
                  />
                </div>
              </div>
            );
          })}
        </div>
        <div className="duplicate-review-footer">
          <span className="text-muted">
            <FormattedMessage
              id="stacking_review.picked"
              values={{ count: plan.unstacked.length }}
            />
            {plan.unstacked.length > maxStackMembers && (
              <>
                {" "}
                <FormattedMessage
                  id="stacking_review.too_many"
                  values={{ max: maxStackMembers }}
                />
              </>
            )}
          </span>
          <Button
            size="sm"
            disabled={!plan.canCreate}
            onClick={() => setDialog(plan.unstacked.map((id) => image(id)))}
          >
            <FormattedMessage id="stacking_review.create" />
          </Button>
        </div>
      </Card.Body>
      {dialog && (
        <VisualStackDialog
          selection={dialog}
          onStacked={(media) => {
            stacked.current = [
              ...stacked.current,
              ...media
                .filter((item) => item.kind === GQL.MediaKind.Image)
                .map((item) => Number(item.id)),
            ];
          }}
          onClose={closeDialog}
        />
      )}
    </Card>
  );
}
