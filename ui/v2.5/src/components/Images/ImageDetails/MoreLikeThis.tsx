import React, { useEffect, useState } from "react";
import { Button, Spinner } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import { Link } from "react-router-dom";
import * as GQL from "src/core/generated-graphql";
import { useConfigurationContextOptional } from "src/hooks/Config";
import { DetailsItem, useDetailsItemRemoved } from "./ImageDetailsCustomize";

export type MoreLikeThisMode = "off" | "button" | "auto";

/**
 * More like this is experimental and off by default (Settings →
 * Experimental). Off makes no request; "button" fetches on click; "auto"
 * fetches when the details tab is shown.
 */
export function useMoreLikeThisMode(): MoreLikeThisMode {
  const context = useConfigurationContextOptional();
  const value = context?.configuration?.ui?.moreLikeThis;
  return value === "button" || value === "auto" ? value : "off";
}

const limit = 12;

type Result =
  | { state: "loading" }
  | { state: "error" }
  | { state: "not-indexed" }
  | { state: "done"; ids: string[] };

/** Keep the server's closest-first order and drop images that are gone. */
function ordered<T extends { id: string }>(ids: string[], rows: T[] = []) {
  const byID = new Map(rows.map((row) => [row.id, row]));
  return ids.flatMap((id) => byID.get(id) ?? []);
}

const Thumbnails: React.FC<{ ids: string[] }> = ({ ids }) => {
  const intl = useIntl();
  const { data, loading } = GQL.useFindImagesQuery({
    variables: {
      image_ids: ids.map(Number),
      filter: { per_page: ids.length },
    },
  });
  const images = ordered(ids, data?.findImages.images);
  if (loading && !images.length)
    return <Spinner animation="border" size="sm" />;
  if (!images.length)
    return (
      <p className="text-muted">
        <FormattedMessage id="image_details.more_like_this.empty" />
      </p>
    );
  return (
    <div className="more-like-this-grid">
      {images.map((image) => (
        <Link
          key={image.id}
          to={`/images/${image.id}`}
          className="more-like-this-item"
          title={image.title ?? undefined}
        >
          <img
            src={image.paths.thumbnail ?? ""}
            alt={
              image.title ||
              intl.formatMessage(
                { id: "image_details.more_like_this.image" },
                { id: image.id }
              )
            }
            loading="lazy"
          />
        </Link>
      ))}
    </div>
  );
};

export const MoreLikeThis: React.FC<{
  imageId: string;
  isVisible: boolean;
}> = ({ imageId, isVisible }) => {
  const intl = useIntl();
  const mode = useMoreLikeThisMode();
  const removed = useDetailsItemRemoved("more_like_this");
  // A request is tied to the image it was made for, so a late answer for a
  // previous image is never shown.
  const [request, setRequest] = useState<{ id: string; result: Result }>();
  const [asked, setAsked] = useState<string>();
  const current = request?.id === imageId ? request.result : undefined;
  // Auto keeps an answer once asked for this image, so switching tabs does
  // not ask again; a removed details part never asks.
  const wanted =
    !removed &&
    (mode === "auto"
      ? isVisible || request?.id === imageId
      : mode === "button" && asked === imageId);

  useEffect(() => {
    if (!wanted) return;
    const controller = new AbortController();
    setRequest({ id: imageId, result: { state: "loading" } });
    const url = new URL(
      `image/${imageId}/more-like-this?limit=${limit}`,
      document.baseURI
    );
    fetch(url, { signal: controller.signal, credentials: "same-origin" })
      .then(async (response) => {
        if (!response.ok) throw new Error(String(response.status));
        const body = (await response.json()) as {
          indexed: boolean;
          ids: number[];
        };
        const result: Result = body.indexed
          ? { state: "done", ids: body.ids.map(String) }
          : { state: "not-indexed" };
        if (!controller.signal.aborted) setRequest({ id: imageId, result });
      })
      .catch(() => {
        if (!controller.signal.aborted)
          setRequest({ id: imageId, result: { state: "error" } });
      });
    return () => controller.abort();
  }, [wanted, imageId]);

  if (mode === "off") return null;

  function body() {
    if (!current) {
      if (mode !== "button") return null;
      return (
        <Button
          variant="secondary"
          size="sm"
          className="more-like-this-show"
          onClick={() => setAsked(imageId)}
        >
          <FormattedMessage id="image_details.more_like_this.show" />
        </Button>
      );
    }
    switch (current.state) {
      case "loading":
        return <Spinner animation="border" size="sm" />;
      case "error":
        return (
          <p className="text-muted">
            <FormattedMessage id="image_details.more_like_this.error" />
          </p>
        );
      case "not-indexed":
        return (
          <p className="text-muted">
            <FormattedMessage
              id="image_details.more_like_this.not_indexed"
              values={{
                link: (chunks: React.ReactNode) => (
                  <Link to="/settings?tab=processing#visual-similarity">
                    {chunks}
                  </Link>
                ),
              }}
            />
          </p>
        );
      case "done":
        if (!current.ids.length)
          return (
            <p className="text-muted">
              <FormattedMessage id="image_details.more_like_this.empty" />
            </p>
          );
        return <Thumbnails ids={current.ids} />;
    }
  }

  return (
    <DetailsItem
      id="more_like_this"
      label={intl.formatMessage({ id: "image_details.more_like_this.title" })}
    >
      <div className="more-like-this">
        <h6>
          <FormattedMessage id="image_details.more_like_this.title" />
        </h6>
        {body()}
      </div>
    </DetailsItem>
  );
};
