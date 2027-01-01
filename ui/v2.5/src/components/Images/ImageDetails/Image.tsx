import { useConversionEnabled } from "src/components/Shared/conversionSwitch";
import { DetailStackFilmstrip } from "src/components/VisualStacks/StackFilmstrip";
import { Button, Tab, Nav, Dropdown } from "react-bootstrap";
import React, {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { FormattedMessage, useIntl } from "react-intl";
import { useHistory, useLocation, RouteComponentProps } from "react-router-dom";
import { Helmet } from "react-helmet-async";
import {
  useFindImage,
  useImageIncrementO,
  useImageUpdate,
  mutateMetadataScan,
  useImageDecrementO,
  useImageResetO,
} from "src/core/StashService";
import { ErrorMessage } from "src/components/Shared/ErrorMessage";
import { LoadingIndicator } from "src/components/Shared/LoadingIndicator";
import { Icon } from "src/components/Shared/Icon";
import { FileSize } from "src/components/Shared/FileSize";
import { useToast } from "src/hooks/Toast";
import * as Mousetrap from "mousetrap";
import * as GQL from "src/core/generated-graphql";
import { OCounterButton } from "src/components/Scenes/SceneDetails/OCounterButton";
import { OrganizedButton } from "src/components/Scenes/SceneDetails/OrganizedButton";
import { ImageEditPanel } from "./ImageEditPanel";
import { ImageDetailPanel } from "./ImageDetailPanel";
import {
  ImageDetailsDivider,
  useImageDetailsLayout,
} from "./ImageDetailsDivider";
import {
  DetailsGroup,
  DetailsItem,
  ImageDetailsCustomizeBar,
  ImageDetailsCustomizeProvider,
  useImageDetailsCustomize,
} from "./ImageDetailsCustomize";
import { ImageKnowledgeTagDialog } from "./ImageKnowledgeTagDialog";
import { DeleteImagesDialog } from "../DeleteImagesDialog";
import {
  faEllipsisV,
  faFilm,
  faSlidersH,
} from "@fortawesome/free-solid-svg-icons";
import { imagePath, imageTitle } from "src/core/files";
import { isVideo } from "src/utils/visualFile";
import NavUtils from "src/utils/navigation";
import { useScrollToTopOnMount } from "src/hooks/scrollToTop";
import { useRatingKeybinds } from "src/hooks/keybinds";
import { useConfigurationContext } from "src/hooks/Config";
import { imageDisplayHeading } from "src/utils/imageHeadingVisible";
import TextUtils from "src/utils/text";
import { RatingSystem } from "src/components/Shared/Rating/RatingSystem";
import { TruncatedText } from "src/components/Shared/TruncatedText";
import { goBackOrReplace } from "src/utils/history";
import { FormattedDate } from "src/components/Shared/Date";
import { GenerateDialog } from "src/components/Dialogs/GenerateDialog";
import { MediaConversionDialog } from "src/components/Shared/MediaConversionDialog";
import {
  useMaskRestorationEnabled,
  useUpscalingEnabled,
} from "src/components/Tagging/experimentalTagging";
import { ImageRestorationDialog } from "src/components/Shared/ImageRestorationDialog";
import { MediaUpscalingDialog } from "src/components/Shared/MediaUpscalingDialog";

interface IProps {
  image: GQL.ImageDataFragment;
  onMetadataApplied: () => Promise<unknown>;
}

interface IImageParams {
  id: string;
}

const ImagePage: React.FC<IProps> = ({ image, onMetadataApplied }) => {
  const history = useHistory();
  const location = useLocation();
  const Toast = useToast();
  const intl = useIntl();
  const conversionOn = useConversionEnabled();
  const { configuration } = useConfigurationContext();

  const [incrementO] = useImageIncrementO(image.id);
  const [decrementO] = useImageDecrementO(image.id);
  const [resetO] = useImageResetO(image.id);
  const [updateImage] = useImageUpdate();
  const [organizedLoading, setOrganizedLoading] = useState(false);
  const detailsLayout = useImageDetailsLayout();
  const customize = useImageDetailsCustomize();
  const { setEditing: setCustomizing } = customize;
  const { collapsed: detailsCollapsed, setCollapsed: setLayoutCollapsed } =
    detailsLayout;
  // Hiding the panel ends customizing; the panel comes back as normal.
  const setDetailsCollapsed = useCallback(
    (next: boolean) => {
      if (next) setCustomizing(false);
      setLayoutCollapsed(next);
    },
    [setCustomizing, setLayoutCollapsed]
  );
  const detailsPanel = useRef<HTMLDivElement>(null);
  const [activeTabKey, setActiveTabKey] = useState("image-details-panel");
  const [isDeleteAlertOpen, setIsDeleteAlertOpen] = useState<boolean>(false);
  const [isGenerateDialogOpen, setIsGenerateDialogOpen] = useState(false);
  const [isConverterOpen, setIsConverterOpen] = useState(false);
  const [isUpscalerOpen, setIsUpscalerOpen] = useState(false);
  const [isRestorationOpen, setIsRestorationOpen] = useState(false);
  const maskRestorationEnabled = useMaskRestorationEnabled();
  const upscalingEnabled = useUpscalingEnabled();
  const [isKnowledgeTagDialogOpen, setIsKnowledgeTagDialogOpen] =
    useState(false);
  const [failedShadowURL, setFailedShadowURL] = useState("");

  async function onSave(input: GQL.ImageUpdateInput) {
    await updateImage({ variables: { input } });
    Toast.success(
      intl.formatMessage(
        { id: "toast.updated_entity" },
        { entity: intl.formatMessage({ id: "image" }).toLocaleLowerCase() }
      )
    );
  }

  async function onRescan() {
    if (!image?.visual_files.length) return;
    await mutateMetadataScan({ paths: [imagePath(image)], rescan: true });
    Toast.success(
      intl.formatMessage(
        { id: "toast.rescanning_entity" },
        { count: 1, singularEntity: intl.formatMessage({ id: "image" }) }
      )
    );
  }

  const onOrganizedClick = async () => {
    try {
      setOrganizedLoading(true);
      await updateImage({
        variables: { input: { id: image.id, organized: !image.organized } },
      });
    } catch (e) {
      Toast.error(e);
    } finally {
      setOrganizedLoading(false);
    }
  };

  const onIncrementClick = async () => {
    try {
      await incrementO();
    } catch (e) {
      Toast.error(e);
    }
  };

  const onDecrementClick = async () => {
    try {
      await decrementO();
    } catch (e) {
      Toast.error(e);
    }
  };

  const onResetClick = async () => {
    try {
      await resetO();
    } catch (e) {
      Toast.error(e);
    }
  };

  function setRating(v: number | null) {
    updateImage({ variables: { input: { id: image.id, rating100: v } } });
  }

  useRatingKeybinds(
    true,
    configuration?.ui.ratingSystemOptions?.type,
    setRating
  );

  function onDeleteDialogClosed(deleted: boolean) {
    setIsDeleteAlertOpen(false);
    if (deleted) goBackOrReplace(history, "/images");
  }

  function maybeRenderDeleteDialog() {
    if (isDeleteAlertOpen && image) {
      return (
        <DeleteImagesDialog selected={[image]} onClose={onDeleteDialogClosed} />
      );
    }
  }

  function maybeRenderSceneGenerateDialog() {
    if (isGenerateDialogOpen) {
      return (
        <GenerateDialog
          selectedIds={[image.id]}
          onClose={() => setIsGenerateDialogOpen(false)}
          type="image"
        />
      );
    }
  }

  function maybeRenderKnowledgeTagDialog() {
    if (!isKnowledgeTagDialogOpen) return;
    return (
      <ImageKnowledgeTagDialog
        imageId={image.id}
        onHide={() => setIsKnowledgeTagDialogOpen(false)}
        onApplied={onMetadataApplied}
      />
    );
  }

  function renderOperations() {
    return (
      <Dropdown>
        <Dropdown.Toggle
          variant="secondary"
          id="operation-menu"
          className="minimal"
          title="Operations"
        >
          <Icon icon={faEllipsisV} />
        </Dropdown.Toggle>
        <Dropdown.Menu className="bg-secondary text-white">
          <Dropdown.Item
            key="find-similar"
            className="bg-secondary text-white"
            onClick={() =>
              history.push(NavUtils.makeImagesSimilarityUrl(image.id))
            }
          >
            {intl.formatMessage({
              id: "actions.find_similar",
              defaultMessage: "Find similar",
            })}
          </Dropdown.Item>
          <Dropdown.Item
            key="rescan"
            className="bg-secondary text-white"
            onClick={() => onRescan()}
          >
            <FormattedMessage id="actions.rescan" />
          </Dropdown.Item>
          <Dropdown.Item
            key="generate"
            className="bg-secondary text-white"
            onClick={() => setIsGenerateDialogOpen(true)}
          >
            <FormattedMessage id="actions.generate" />…
          </Dropdown.Item>
          <Dropdown.Item
            key="image-tagging"
            className="bg-secondary text-white"
            onClick={() => setIsKnowledgeTagDialogOpen(true)}
          >
            <FormattedMessage id="media_tagging.action_image" />
          </Dropdown.Item>
          {upscalingEnabled && (
            <Dropdown.Item
              key="upscale-image"
              className="bg-secondary text-white"
              onClick={() => setIsUpscalerOpen(true)}
            >
              Upscale image…
            </Dropdown.Item>
          )}
          {maskRestorationEnabled && (
            <Dropdown.Item
              key="restore-image"
              className="bg-secondary text-white"
              onClick={() => setIsRestorationOpen(true)}
            >
              Mask restoration…
            </Dropdown.Item>
          )}
          <Dropdown.Item
            key="convert-media"
            className="bg-secondary text-white"
            onClick={() => setIsConverterOpen(true)}
          >
            {conversionOn ? "Convert media…" : "Revert converted media…"}
          </Dropdown.Item>
          <Dropdown.Item
            key="delete-image"
            className="bg-secondary text-white"
            onClick={() => setIsDeleteAlertOpen(true)}
          >
            <FormattedMessage
              id="actions.delete"
              values={{ entityType: intl.formatMessage({ id: "image" }) }}
            />
          </Dropdown.Item>
        </Dropdown.Menu>
      </Dropdown>
    );
  }

  function renderTabs() {
    if (!image) return;

    return (
      <Tab.Container
        activeKey={activeTabKey}
        onSelect={(k) => k && setActiveTabKey(k)}
      >
        <div>
          <Nav variant="tabs" className="mr-auto">
            <Nav.Item>
              <Nav.Link eventKey="image-details-panel">
                <FormattedMessage id="details" />
              </Nav.Link>
            </Nav.Item>
            <Nav.Item>
              <Nav.Link eventKey="image-edit-panel">
                <FormattedMessage id="actions.edit" />
              </Nav.Link>
            </Nav.Item>
            <Nav.Item className="image-details-customize-item">
              <Button
                variant={customize.editing ? "primary" : "secondary"}
                size="sm"
                className="image-details-customize"
                aria-pressed={customize.editing}
                aria-label={intl.formatMessage({
                  id: "image_details.customize.button",
                })}
                title={intl.formatMessage({
                  id: "image_details.customize.button",
                })}
                onClick={() => {
                  setActiveTabKey("image-details-panel");
                  setCustomizing(!customize.editing);
                }}
              >
                <Icon icon={faSlidersH} />
              </Button>
            </Nav.Item>
          </Nav>
        </div>

        <Tab.Content>
          <Tab.Pane eventKey="image-details-panel">
            {customize.editing && (
              <ImageDetailsCustomizeBar
                hiddenCount={customize.hidden.size}
                onReset={customize.reset}
                moved={customize.moved}
                onResetOrder={customize.resetOrder}
                onDone={() => setCustomizing(false)}
              />
            )}
            <ImageDetailPanel
              image={image}
              isVisible={
                activeTabKey === "image-details-panel" && !detailsCollapsed
              }
            />
          </Tab.Pane>
          <Tab.Pane eventKey="image-edit-panel" mountOnEnter>
            <ImageEditPanel
              isVisible={activeTabKey === "image-edit-panel"}
              image={image}
              onSubmit={onSave}
              onDelete={() => setIsDeleteAlertOpen(true)}
            />
          </Tab.Pane>
        </Tab.Content>
      </Tab.Container>
    );
  }

  useEffect(() => {
    Mousetrap.bind("a", () => setActiveTabKey("image-details-panel"));
    Mousetrap.bind(",", () => setDetailsCollapsed(!detailsCollapsed));
    Mousetrap.bind("e", () => setActiveTabKey("image-edit-panel"));
    Mousetrap.bind("o", () => {
      onIncrementClick();
    });

    return () => {
      Mousetrap.unbind("a");
      Mousetrap.unbind(",");
      Mousetrap.unbind("e");
      Mousetrap.unbind("o");
    };
  });

  const file = useMemo(
    () => (image.visual_files.length > 0 ? image.visual_files[0] : undefined),
    [image]
  );
  const title = imageTitle(image);
  const displayTitle = imageDisplayHeading(image, title, configuration?.ui);
  const showImageHeading = displayTitle !== null;
  const ImageView =
    image.visual_files.length > 0 && isVideo(image.visual_files[0])
      ? "video"
      : "img";
  // The source is replaced only by an explicitly linked experiment. The
  // backend revalidates the candidate and the current original for each GET.
  const shadowQuery = new URLSearchParams(location.search);
  const shadowCandidate = shadowQuery.get("storageShadowCandidate") ?? "";
  const shadowStackID = shadowQuery.get("storageShadowStack") ?? "";
  const shadowPreviewRequested =
    /^stack-[1-9][0-9]*-(delta|shared-tiles)-[0-9a-f]{24}$/.test(
      shadowCandidate
    ) &&
    /^[1-9][0-9]*$/.test(shadowStackID) &&
    Number.isSafeInteger(Number(shadowStackID)) &&
    /^[1-9][0-9]*$/.test(image.id) &&
    Number.isSafeInteger(Number(image.id)) &&
    ImageView === "img";
  const shadowParams = new URLSearchParams({
    storageShadowCandidate: shadowCandidate,
    storageShadowStack: shadowStackID,
  });
  const shadowPreviewURL = shadowPreviewRequested
    ? "/image/" + image.id + "/image?" + shadowParams
    : "";
  const shadowPreviewFailed =
    shadowPreviewRequested && failedShadowURL === shadowPreviewURL;
  const useShadowPreview = shadowPreviewRequested && !shadowPreviewFailed;

  const resolution = useMemo(() => {
    return file?.width && file?.height
      ? TextUtils.resolution(file.width, file.height)
      : undefined;
  }, [file?.width, file?.height]);
  const dimensions = useMemo(() => {
    return file?.width && file?.height
      ? `${file.width} × ${file.height}`
      : undefined;
  }, [file?.width, file?.height]);
  // Existing GIF records may contain FFprobe's nominal cadence. Their full
  // duration and frame count give the same average used for scanned AJXL/APNG.
  const frameRate =
    file && file.frame_count > 1
      ? file.__typename === "VideoFile" &&
        file.video_codec === "gif" &&
        file.duration > 0
        ? file.frame_count / file.duration
        : file.frame_rate
      : undefined;
  const showFrameRate =
    frameRate !== undefined && Number.isFinite(frameRate) && frameRate > 0;
  const isAnimated = Boolean(file && file.frame_count > 1);
  const fileFormat = useMemo(() => {
    const match = file?.path?.match(/\.([^.\\/]+)$/);
    return match?.[1]?.toLocaleUpperCase();
  }, [file?.path]);

  return (
    <ImageDetailsCustomizeProvider value={customize.context}>
      <div
        className={`row image-page${detailsLayout.collapsed ? " image-details-collapsed" : ""}`}
        style={
          {
            "--image-details-width": `${detailsLayout.width}px`,
          } as React.CSSProperties
        }
      >
        <Helmet>
          <title>{displayTitle ?? title}</title>
        </Helmet>

        {maybeRenderDeleteDialog()}
        {maybeRenderSceneGenerateDialog()}
        {maybeRenderKnowledgeTagDialog()}
        {upscalingEnabled && isUpscalerOpen && (
          <MediaUpscalingDialog
            selectedIds={[image.id]}
            onHide={() => {
              setIsUpscalerOpen(false);
              void onMetadataApplied();
            }}
          />
        )}
        {isRestorationOpen && (
          <ImageRestorationDialog
            imageID={image.id}
            onHide={() => {
              setIsRestorationOpen(false);
              void onMetadataApplied();
            }}
          />
        )}
        {isConverterOpen && (
          <MediaConversionDialog
            kind="image"
            selectedIds={[image.id]}
            onHide={() => {
              setIsConverterOpen(false);
              void onMetadataApplied();
            }}
          />
        )}
        <div
          className={`image-tabs${customize.editing ? " image-details-customizing" : ""}`}
          ref={detailsPanel}
        >
          <DetailsGroup
            id="header"
            items={[
              {
                id: "heading",
                node: showImageHeading && (
                  <DetailsItem
                    id="heading"
                    label={intl.formatMessage({ id: "title" })}
                  >
                    <div className="image-header-container">
                      <h3 className="image-header">
                        <TruncatedText
                          lineCount={2}
                          text={displayTitle ?? ""}
                        />
                      </h3>
                    </div>
                  </DetailsItem>
                ),
              },
              {
                id: "subheader",
                node: (
                  <DetailsItem
                    id="subheader"
                    label={intl.formatMessage({
                      id: "image_details.customize.items.summary",
                    })}
                  >
                    <div className="image-subheader">
                      <span className="date" data-value={image.date}>
                        {!!image.date && <FormattedDate value={image.date} />}
                      </span>
                      <span className="image-subheader-media">
                        {resolution || showFrameRate ? (
                          <span className="resolution" data-value={resolution}>
                            {showFrameRate && (
                              <>
                                <span
                                  className="frame-rate"
                                  data-value={frameRate}
                                >
                                  <FormattedMessage
                                    id="frames_per_second"
                                    values={{
                                      value: intl.formatNumber(frameRate!),
                                    }}
                                  />
                                </span>
                                {resolution && (
                                  <span className="divider"> | </span>
                                )}
                              </>
                            )}
                            {resolution}
                            {dimensions ? ` (${dimensions})` : ""}
                          </span>
                        ) : null}
                        {file ? (
                          <span className="image-file-summary">
                            <FileSize size={file.size} />
                            {fileFormat ? (
                              <span className="image-file-format">
                                {fileFormat}
                              </span>
                            ) : null}
                            {isAnimated ? (
                              <span
                                className="image-file-animated"
                                title="Animated"
                                aria-label="Animated"
                              >
                                <Icon icon={faFilm} />
                              </span>
                            ) : null}
                          </span>
                        ) : null}
                      </span>
                    </div>
                  </DetailsItem>
                ),
              },
              {
                id: "toolbar",
                node: (
                  <DetailsItem
                    id="toolbar"
                    label={intl.formatMessage({
                      id: "image_details.customize.items.toolbar",
                    })}
                  >
                    <div className="image-toolbar">
                      <span className="image-toolbar-group">
                        <RatingSystem
                          value={image.rating100}
                          onSetRating={setRating}
                          clickToRate
                          withoutContext
                        />
                      </span>
                      <span className="image-toolbar-group">
                        <span>
                          <OCounterButton
                            value={image.o_counter || 0}
                            onIncrement={onIncrementClick}
                            onDecrement={onDecrementClick}
                            onReset={onResetClick}
                          />
                        </span>
                        <span>
                          <OrganizedButton
                            loading={organizedLoading}
                            organized={image.organized}
                            onClick={onOrganizedClick}
                          />
                        </span>
                        <span>{renderOperations()}</span>
                      </span>
                    </div>
                  </DetailsItem>
                ),
              },
            ]}
          />
          {renderTabs()}
        </div>
        <ImageDetailsDivider
          {...detailsLayout}
          setCollapsed={setDetailsCollapsed}
          panelRef={detailsPanel}
          resizable={customize.editing}
        />
        <div className="image-container visual-stack-detail-viewer">
          {shadowPreviewRequested && (
            <div className="alert alert-warning" role="status">
              <strong>Experimental packed-image preview.</strong>{" "}
              {shadowPreviewFailed
                ? "The verified reconstruction failed to load. Showing the unchanged original."
                : "Displaying verified packed bytes through an isolated read-only endpoint. No original files or native routes were changed."}{" "}
              <button
                type="button"
                className="btn btn-link"
                onClick={() => history.replace("/images/" + image.id)}
              >
                Return to original image
              </button>
            </div>
          )}
          {image.visual_files.length > 0 && (
            <ImageView
              loop={image.visual_files[0].__typename === "VideoFile"}
              autoPlay={image.visual_files[0].__typename === "VideoFile"}
              playsInline={image.visual_files[0].__typename === "VideoFile"}
              controls={image.visual_files[0].__typename === "VideoFile"}
              className="m-sm-auto no-gutter image-image"
              style={
                image.visual_files[0].__typename === "VideoFile"
                  ? { width: "100%", height: "100%" }
                  : {}
              }
              alt={title}
              src={
                useShadowPreview ? shadowPreviewURL : (image.paths.image ?? "")
              }
              onError={() => {
                if (useShadowPreview) setFailedShadowURL(shadowPreviewURL);
              }}
            />
          )}
          <DetailStackFilmstrip kind={GQL.MediaKind.Image} id={image.id} />
        </div>
      </div>
    </ImageDetailsCustomizeProvider>
  );
};

const ImageLoader: React.FC<RouteComponentProps<IImageParams>> = ({
  match,
}) => {
  const { id } = match.params;
  const { data, loading, error, refetch } = useFindImage(id);

  useScrollToTopOnMount();

  if (loading) return <LoadingIndicator />;
  if (error) return <ErrorMessage error={error.message} />;
  if (!data?.findImage)
    return <ErrorMessage error={`No image found with id ${id}.`} />;
  return (
    <ImagePage image={data.findImage} onMetadataApplied={() => refetch()} />
  );
};

export default ImageLoader;
