import { VisualStackBadge } from "../VisualStacks/VisualStackBadge";
import { useOrganizedEnabled } from "src/hooks/Config";
import { StackMember } from "../VisualStacks/media";
import React, { MouseEvent, useMemo } from "react";
import { Link } from "react-router-dom";
import { Button, ButtonGroup } from "react-bootstrap";
import cx from "classnames";
import * as GQL from "src/core/generated-graphql";
import { Icon } from "src/components/Shared/Icon";
import { GalleryLink, TagLink } from "src/components/Shared/TagLink";
import { HoverPopover } from "src/components/Shared/HoverPopover";
import { ImpliedLinks } from "src/components/Shared/ImpliedLinks";
import { CopyrightPopoverButton } from "src/components/Shared/CopyrightPopoverButton";
import { PerformerPopoverButton } from "src/components/Shared/PerformerPopoverButton";
import { GridCard } from "src/components/Shared/GridCard/GridCard";
import { RatingBanner } from "src/components/Shared/RatingBanner";
import {
  faBox,
  faFingerprint,
  faImages,
  faSearch,
  faTag,
} from "@fortawesome/free-solid-svg-icons";
import { animationBadge, imageTitle } from "src/core/files";
import { AnimationBadge } from "../Shared/AnimationBadge";
import { PatchComponent } from "src/patch";
import { TruncatedText } from "../Shared/TruncatedText";
import { StudioOverlay } from "../Shared/GridCard/StudioOverlay";
import { OCounterButton } from "../Shared/CountButton";
import NavUtils from "src/utils/navigation";
import { useIntl } from "react-intl";
import { useConfigurationContextOptional } from "src/hooks/Config";
import { imageDisplayHeading } from "src/utils/imageHeadingVisible";

interface IImageCardProps {
  stackSelectedIds?: Set<string>;
  stackMatchCount?: number;
  onStackMemberSelect?: (member: StackMember, selected: boolean) => void;
  image: GQL.SlimImageDataFragment;
  cardWidth?: number;
  selecting?: boolean;
  selected?: boolean | undefined;
  zoomIndex: number;
  onSelectedChanged?: (selected: boolean, shiftKey: boolean) => void;
  onPreview?: (ev: MouseEvent) => void;
}

const ImageCardPopovers = PatchComponent(
  "ImageCard.Popovers",
  (props: IImageCardProps) => {
    const organizedEnabled = useOrganizedEnabled();
    function maybeRenderTagPopoverButton() {
      // Profiles (Characters, Artist, Copyrights) can imply Tags with no
      // direct ones, so the button can show 0 and list them.
      const hasProfiles =
        props.image.performers.length > 0 ||
        !!props.image.studio ||
        (props.image.copyrights ?? []).length > 0;
      if (props.image.tags.length <= 0 && !hasProfiles) return;

      const popoverContent = [
        ...props.image.tags.map((tag) => (
          <TagLink key={tag.id} tag={tag} linkType="image" />
        )),
        <ImpliedLinks
          key="implied"
          type="image"
          id={props.image.id}
          kind="tags"
          directIDs={props.image.tags.map((tag) => tag.id)}
        />,
      ];

      return (
        <HoverPopover
          className="tag-count"
          placement="bottom"
          content={popoverContent}
        >
          <Button className="minimal">
            <Icon icon={faTag} />
            <span>{props.image.tags.length}</span>
          </Button>
        </HoverPopover>
      );
    }

    function maybeRenderPerformerPopoverButton() {
      if (props.image.performers.length <= 0) return;

      return (
        <PerformerPopoverButton
          performers={props.image.performers}
          linkType="image"
        />
      );
    }

    function maybeRenderOCounter() {
      if (props.image.o_counter) {
        return <OCounterButton value={props.image.o_counter} />;
      }
    }

    function maybeRenderGallery() {
      if (props.image.galleries.length <= 0) return;

      const popoverContent = props.image.galleries.map((gallery) => (
        <GalleryLink key={gallery.id} gallery={gallery} />
      ));

      return (
        <HoverPopover
          className="gallery-count"
          placement="bottom"
          content={popoverContent}
        >
          <Button className="minimal">
            <Icon icon={faImages} />
            <span>{props.image.galleries.length}</span>
          </Button>
        </HoverPopover>
      );
    }

    function maybeRenderOrganized() {
      if (organizedEnabled && props.image.organized) {
        return (
          <div className="organized">
            <Button className="minimal">
              <Icon icon={faBox} />
            </Button>
          </div>
        );
      }
    }

    if (
      props.image.visual_stack ||
      props.image.tags.length > 0 ||
      (props.image.copyrights ?? []).length > 0 ||
      props.image.performers.length > 0 ||
      props.image.o_counter ||
      props.image.galleries.length > 0 ||
      (organizedEnabled && props.image.organized)
    ) {
      return (
        <>
          <hr />
          <ButtonGroup className="card-popovers">
            <VisualStackBadge
              stack={props.image.visual_stack}
              matchCount={props.stackMatchCount}
              selectedIds={props.stackSelectedIds}
              onSelectMember={props.onStackMemberSelect}
            />
            {maybeRenderTagPopoverButton()}
            <CopyrightPopoverButton
              type="image"
              id={props.image.id}
              copyrights={props.image.copyrights ?? []}
            />
            {maybeRenderPerformerPopoverButton()}
            {maybeRenderOCounter()}
            {maybeRenderGallery()}
            {maybeRenderOrganized()}
          </ButtonGroup>
        </>
      );
    }

    return null;
  }
);

const ImageCardDetails = PatchComponent(
  "ImageCard.Details",
  (props: IImageCardProps) => {
    return (
      <div className="image-card__details">
        <span className="image-card__date">{props.image.date}</span>
        <TruncatedText
          className="image-card__description"
          text={props.image.details}
          lineCount={3}
        />
      </div>
    );
  }
);

const ImageCardOverlays = PatchComponent(
  "ImageCard.Overlays",
  (props: IImageCardProps) => {
    const ret = useMemo(() => {
      return (
        <StudioOverlay studio={props.image.studio} disabled={props.selecting} />
      );
    }, [props.image.studio, props.selecting]);

    return ret;
  }
);

const ImageCardImage = PatchComponent(
  "ImageCard.Image",
  (props: IImageCardProps) => {
    const file = useMemo(
      () =>
        props.image.visual_files.length > 0
          ? props.image.visual_files[0]
          : undefined,
      [props.image]
    );

    function isPortrait() {
      const width = file?.width ? file.width : 0;
      const height = file?.height ? file.height : 0;
      return height > width;
    }

    const source =
      props.image.paths.preview !== ""
        ? (props.image.paths.preview ?? "")
        : (props.image.paths.thumbnail ?? "");
    const video = source.includes("preview");
    const ImagePreview = video ? "video" : "img";

    return (
      <>
        <div
          className={cx("image-card-preview", { portrait: isPortrait() })}
          data-animation-badge={animationBadge(props.image) || undefined}
        >
          <ImagePreview
            loop={video}
            autoPlay={video}
            playsInline={video}
            className="image-card-preview-image"
            alt={props.image.title || `Image #${props.image.id}`}
            src={source}
          />
          <AnimationBadge label={animationBadge(props.image)} />
          {props.onPreview ? (
            <div className="preview-button">
              <Button onClick={props.onPreview}>
                <Icon icon={faSearch} />
              </Button>
            </div>
          ) : undefined}
        </div>
        <RatingBanner rating={props.image.rating100} />
      </>
    );
  }
);

export const ImageCard: React.FC<IImageCardProps> = PatchComponent(
  "ImageCard",
  (props: IImageCardProps) => {
    const intl = useIntl();
    const config = useConfigurationContextOptional();
    const displayTitle = imageDisplayHeading(
      props.image,
      imageTitle(props.image),
      config?.configuration.ui
    );
    const findSimilarLabel = intl.formatMessage({
      id: "actions.find_similar",
      defaultMessage: "Find similar",
    });

    const findSimilarAction = (
      <Link
        to={NavUtils.makeImagesSimilarityUrl(props.image.id)}
        className="btn btn-link minimal"
        title={findSimilarLabel}
        aria-label={findSimilarLabel}
        onClick={(event) => event.stopPropagation()}
      >
        <Icon icon={faFingerprint} />
      </Link>
    );

    return (
      <GridCard
        className={`image-card zoom-${props.zoomIndex}`}
        url={`/images/${props.image.id}`}
        width={props.cardWidth}
        title={displayTitle ?? ""}
        hideTitle={displayTitle === null}
        titleAction={findSimilarAction}
        linkClassName="image-card-link"
        image={<ImageCardImage {...props} />}
        details={<ImageCardDetails {...props} />}
        overlays={<ImageCardOverlays {...props} />}
        popovers={<ImageCardPopovers {...props} />}
        selected={props.selected}
        selecting={props.selecting}
        onSelectedChanged={props.onSelectedChanged}
      />
    );
  }
);
