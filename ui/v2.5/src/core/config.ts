import { IntlShape } from "react-intl";
export {
  FilterModeToMessageID,
  customFilterTitle,
} from "./frontPageTitles";
import { ITypename } from "src/utils/data";
import { ImageWallOptions } from "src/utils/imageWall";
import { RatingSystemOptions } from "src/utils/rating";
import {
  FilterMode,
  SavedFilterDataFragment,
  SortDirectionEnum,
} from "./generated-graphql";
import { View } from "src/components/List/views";
import { ITaggerConfig } from "src/components/Tagger/constants";

// NOTE: double capitals aren't converted correctly in the backend

export interface ISavedFilterRow extends ITypename {
  __typename: "SavedFilter";
  savedFilterId: number;
}

export interface IMessage {
  id: string;
  values: { [key: string]: string };
}

export interface ICustomFilter extends ITypename {
  __typename: "CustomFilter";
  message?: IMessage;
  title?: string;
  mode: FilterMode;
  sortBy: string;
  direction: SortDirectionEnum;
}

export type DefaultFilters = {
  [P in View]?: SavedFilterDataFragment;
};

/** Main page "On this day" row (Images or Videos). */
export interface IOnThisDayRow extends ITypename {
  __typename: "OnThisDay";
  kind: "image" | "scene";
}

export type FrontPageContent = ISavedFilterRow | ICustomFilter | IOnThisDayRow;

export const defaultMaxOptionsShown = 200;
export const defaultPreviewVolume = 25;

export interface IUIConfig {
  /** Show and use the upstream Organized flag. Off by default. */
  organizedEnabled?: boolean;
  // unknown to prevent direct access - use getFrontPageContent
  frontPageContent?: unknown;

  showChildTagContent?: boolean;
  showChildStudioContent?: boolean;
  showLinksOnPerformerCard?: boolean;
  showTagCardOnHover?: boolean;
  // Hides images on general Tag cards and details, but not Copyrights.
  hideGeneralTagThumbnails?: boolean;
  // Hide only generated filename headings; custom Image titles remain visible.
  hideImageFilenames?: boolean;
  // Show Copyright · Character · Artist labels in place of generated filenames.
  showImageAssociationTitles?: boolean;
  showFormattedImageFilenameFallback?: boolean;
  // Show what the tagging filename layout reads from an Image's file name
  // in its details panel. Off by default.
  showImageFilenameTokens?: boolean;
  // Shared, Grabber-style layout used for image title decoding and as the
  // default Booru filename format when no download override is configured.
  imageFilenameLayout?: string;

  showStudioText?: boolean;

  previewVolume?: number;
  // Experimental Following (off by default). The server's automatic
  // follow checks read this key too.
  followingEnabled?: boolean;
  // Experimental More like this in Image details (off by default).
  moreLikeThis?: "off" | "button" | "auto";
  // Experimental Nitter source engine in Booru source settings (off by
  // default); saved Nitter sources keep working while off.
  nitterSourceEnabled?: boolean;
  // Experimental X login cookies source engine (off by default); saved
  // sources keep working while off.
  xCookiesEnabled?: boolean;
  // Experimental Stacking tab on the Duplicates page (off by default).
  stackingEnabled?: boolean;
  // Experimental PixAI tagging buttons and bulk option (off by default).
  pixaiEnabled?: boolean;
  // Experimental upscaling actions (off for new libraries; the server saves
  // true once for libraries that already used upscaling).
  upscalingEnabled?: boolean;
  // Media conversion (Settings › Processing › Media converter). Not
  // experimental: absent means on, only false turns it off.
  conversionEnabled?: boolean;
  // Experimental Mask restoration in Image operations (off by default).
  maskRestorationEnabled?: boolean;
  // Experimental server-side compression (saved through ConfigureUI).
  thumbnailImageEnabled?: boolean;
  thumbnailVideoEnabled?: boolean;
  thumbnailAnimatedEnabled?: boolean;
  thumbnailAnimatedQuality?: number;
  thumbnailImageKeepOld?: boolean;
  thumbnailVideoKeepOld?: boolean;
  thumbnailImageFormat?: "jpg" | "webp" | "jxl" | "avif";
  thumbnailImageQuality?: number;
  thumbnailImageResolution?: number;
  // Largest original (longest side, px) shown as its own thumbnail; 0 = off.
  thumbnailImageReuseMax?: number;
  thumbnailImageMode?: "fixed" | "adaptive";
  thumbnailImageMinQuality?: number;
  thumbnailImageBudget?: number;
  thumbnailAnimatedResolution?: number;
  thumbnailVideoFormat?: "webm" | "mp4";
  thumbnailVideoQuality?: number;

  abbreviateCounters?: boolean;

  // O-counter appearance: heart by default, with legacy and custom options.
  oCounterIcon?: "heart" | "classic" | "thumbs-up" | "custom";
  oCounterCustomIcon?: string;

  ratingSystemOptions?: RatingSystemOptions;

  // if true a background image will be display on header
  enableMovieBackgroundImage?: boolean;
  // if true a background image will be display on header
  enablePerformerBackgroundImage?: boolean;
  // if true a background image will be display on header
  enableStudioBackgroundImage?: boolean;
  // if true a background image will be display on header
  enableTagBackgroundImage?: boolean;
  // if true view expanded details compact
  compactExpandedDetails?: boolean;
  // if true show all content details by default
  showAllDetails?: boolean;

  // if true the chromecast option will enabled
  enableChromecast?: boolean;

  // if true the slideshow autostarts when opening a gallery's lightbox from the galleries page
  autostartGallerySlideshow?: boolean;

  // if true the fullscreen mobile media auto-rotate option will be disabled
  disableMobileMediaAutoRotateEnabled?: boolean;

  // if true markers with end times will display with a horizontal bar in the scene player
  showRangeMarkers?: boolean;
  // if true continue scene will always play from the beginning
  alwaysStartFromBeginning?: boolean;
  // if true enable activity tracking
  trackActivity?: boolean;
  // the minimum percentage of scene duration which a scene must be played
  // before the play count is incremented
  minimumPlayPercent?: number;

  showAbLoopControls?: boolean;

  // maximum number of items to shown in the dropdown list - defaults to 200
  // upper limit of 1000
  maxOptionsShown?: number;

  imageWallOptions?: ImageWallOptions;

  lastNoteSeen?: number;
  /** StashBooru version whose update notes were last acknowledged. */
  lastVersionSeen?: string;

  vrTag?: string;

  pinnedFilters?: Record<string, string[]>;
  tableColumns?: Record<string, string[]>;
  pinnedSortBy?: Record<string, string[]>;

  advancedMode?: boolean;

  taskDefaults?: Record<string, object>;

  // if true the auto tag confirmation warning is skipped
  disableAutoTagWarning?: boolean;

  defaultFilters?: DefaultFilters;

  taggerConfig?: ITaggerConfig;

  title?: string;
}

export function getFrontPageContent(
  ui: IUIConfig | undefined
): FrontPageContent[] | undefined {
  return ui?.frontPageContent as FrontPageContent[] | undefined;
}

function recentlyReleased(
  intl: IntlShape,
  mode: FilterMode,
  objectsID: string
): ICustomFilter {
  return {
    __typename: "CustomFilter",
    message: {
      id: "recently_released_objects",
      values: { objects: intl.formatMessage({ id: objectsID }) },
    },
    mode,
    sortBy: "date",
    direction: SortDirectionEnum.Desc,
  };
}

function recentlyAdded(
  intl: IntlShape,
  mode: FilterMode,
  objectsID: string
): ICustomFilter {
  return {
    __typename: "CustomFilter",
    message: {
      id: "recently_added_objects",
      values: { objects: intl.formatMessage({ id: objectsID }) },
    },
    mode,
    sortBy: "created_at",
    direction: SortDirectionEnum.Desc,
  };
}

export function generateDefaultFrontPageContent(
  intl: IntlShape
): FrontPageContent[] {
  return [
    { __typename: "OnThisDay", kind: "image" },
    recentlyReleased(intl, FilterMode.Scenes, "scenes"),
    recentlyAdded(intl, FilterMode.Studios, "studios"),
    recentlyReleased(intl, FilterMode.Groups, "groups"),
    recentlyAdded(intl, FilterMode.Performers, "performers"),
    recentlyReleased(intl, FilterMode.Galleries, "galleries"),
  ];
}

export function generatePremadeFrontPageContent(
  intl: IntlShape
): (ICustomFilter | IOnThisDayRow)[] {
  return [
    { __typename: "OnThisDay", kind: "image" },
    { __typename: "OnThisDay", kind: "scene" },
    recentlyReleased(intl, FilterMode.Scenes, "scenes"),
    recentlyAdded(intl, FilterMode.Scenes, "scenes"),
    recentlyReleased(intl, FilterMode.Galleries, "galleries"),
    recentlyAdded(intl, FilterMode.Galleries, "galleries"),
    recentlyAdded(intl, FilterMode.Images, "images"),
    recentlyReleased(intl, FilterMode.Groups, "groups"),
    recentlyAdded(intl, FilterMode.Groups, "groups"),
    recentlyAdded(intl, FilterMode.Studios, "studios"),
    recentlyAdded(intl, FilterMode.Performers, "performers"),
    recentlyAdded(intl, FilterMode.SceneMarkers, "markers"),
  ];
}
