import React from "react";
import * as GQL from "src/core/generated-graphql";
import { GalleryLink } from "src/components/Shared/TagLink";
import { FormattedMessage, useIntl } from "react-intl";
import { DetailsGroup, DetailsItem } from "./ImageDetailsCustomize";
import { useBooruSections } from "src/components/Shared/BooruTagSidebar";
import { PhotographerLink } from "src/components/Shared/Link";
import { PatchComponent } from "../../../patch";
import { CustomFields } from "src/components/Shared/CustomFields";
import { ImageFileInfoPanel } from "./ImageFileInfoPanel";
import { MoreLikeThis } from "./MoreLikeThis";

interface IImageDetailProps {
  image: GQL.ImageDataFragment;
  /** Whether the details panel is on screen (More like this auto mode). */
  isVisible?: boolean;
}

export const ImageDetailPanel: React.FC<IImageDetailProps> = PatchComponent(
  "ImageDetailPanel",
  (props) => {
    const intl = useIntl();
    function renderDetails() {
      if (!props.image.details) return;
      return (
        <DetailsItem
          id="description"
          label={intl.formatMessage({ id: "details" })}
        >
          <h6>
            <FormattedMessage id="details" />:{" "}
          </h6>
          <p className="pre">{props.image.details}</p>
        </DetailsItem>
      );
    }

    function renderGalleries() {
      if (props.image.galleries.length === 0) return;
      const galleries = props.image.galleries.map((gallery) => (
        <GalleryLink key={gallery.id} gallery={gallery} />
      ));
      return (
        <DetailsItem
          id="galleries"
          label={intl.formatMessage(
            { id: "countables.galleries" },
            { count: props.image.galleries.length }
          )}
        >
          <h6>
            <FormattedMessage
              id="countables.galleries"
              values={{ count: props.image.galleries.length }}
            />
          </h6>
          {galleries}
        </DetailsItem>
      );
    }

    const associations = props.image.effective_associations;
    const booru = useBooruSections({
      tags: associations.tags,
      artists: associations.artists,
      characters: associations.performers,
      copyrights: associations.copyrights,
      provenance: associations.provenance,
    });
    const part = (node: React.ReactNode) =>
      node ? <div className="booru-metadata-part">{node}</div> : null;

    // Every part in its default order; the user may rearrange them.
    return (
      <div className="image-details-parts">
        <DetailsGroup
          id="details"
          items={[
            { id: "artists", node: part(booru?.artists) },
            { id: "characters", node: part(booru?.characters) },
            { id: "copyrights", node: part(booru?.copyrights) },
            { id: "tags", node: part(booru?.tags) },
            {
              id: "association_sources",
              node: part(booru?.association_sources),
            },
            { id: "galleries", node: renderGalleries() },
            {
              id: "code",
              node: props.image.code && (
                <DetailsItem
                  id="code"
                  label={intl.formatMessage({ id: "scene_code" })}
                >
                  <h6>
                    <FormattedMessage id="scene_code" />: {
                      props.image.code
                    }{" "}
                  </h6>
                </DetailsItem>
              ),
            },
            {
              id: "photographer",
              node: props.image.photographer && (
                <DetailsItem
                  id="photographer"
                  label={intl.formatMessage({ id: "photographer" })}
                >
                  <h6>
                    <FormattedMessage id="photographer" />:{" "}
                    <PhotographerLink
                      photographer={props.image.photographer}
                      linkType="image"
                    />
                  </h6>
                </DetailsItem>
              ),
            },
            { id: "description", node: renderDetails() },
            {
              id: "custom_fields",
              node: (
                <DetailsItem
                  id="custom_fields"
                  label={intl.formatMessage({ id: "custom_fields.title" })}
                >
                  <CustomFields values={props.image.custom_fields} fullWidth />
                </DetailsItem>
              ),
            },
            {
              id: "more_like_this",
              node: (
                <MoreLikeThis
                  imageId={props.image.id}
                  isVisible={props.isVisible ?? true}
                />
              ),
            },
            {
              id: "file_info",
              node: (
                <DetailsItem
                  stacked
                  id="file_info"
                  label={intl.formatMessage({
                    id: "image_details.customize.items.file_info",
                  })}
                >
                  <hr />
                  <ImageFileInfoPanel image={props.image} />
                </DetailsItem>
              ),
            },
          ]}
        />
      </div>
    );
  }
);
