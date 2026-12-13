import React from "react";
import ReactDOM from "react-dom";
import * as ReactDOMClient from "react-dom/client";
import * as ReactRouterDOM from "react-router-dom";
import Mousetrap from "mousetrap";
import MousetrapPause from "mousetrap-pause";
import NavUtils from "./utils/navigation";
import * as GQL from "src/core/generated-graphql";
import * as StashService from "src/core/StashService";
import * as Apollo from "@apollo/client";
import * as Bootstrap from "react-bootstrap";
import * as ReactIntl from "react-intl";
import { faSearch } from "@fortawesome/free-solid-svg-icons";
import type * as FontAwesomeSolidPack from "@fortawesome/free-solid-svg-icons";
import type * as FontAwesomeRegularPack from "@fortawesome/free-regular-svg-icons";
import type * as FontAwesomeBrandsPack from "@fortawesome/free-brands-svg-icons";
import * as ReactFontAwesome from "@fortawesome/react-fontawesome";
import * as ReactSelect from "react-select";
import * as ReactSlick from "@ant-design/react-slick";
import { useSpriteInfo } from "./hooks/sprite";
import { useToast } from "./hooks/Toast";
import Event from "./hooks/event";
import { after, before, components, instead, RegisterComponent } from "./patch";
import { useSettings } from "./components/Settings/context";
import { useInteractive } from "./hooks/Interactive/context";
import InteractiveUtils from "./hooks/Interactive/utils";
import { useLightbox, useGalleryLightbox } from "./hooks/Lightbox/hooks";
import { usePreviewPlayback } from "./hooks/previewPlayback";

// due to code splitting, some components may not have been loaded when a plugin
// page is loaded. This function will load all components passed to it.
// The components need to be imported here. Any required imports will be added
// to the loadableComponents object in the plugin api.
async function loadComponents(c: (() => Promise<unknown>)[]) {
  await Promise.all(c.map((fn) => fn()));
}

// useLoadComponents is a hook that loads all components passed to it.
// It returns a boolean indicating whether the components are still loading.
function useLoadComponents(toLoad: (() => Promise<unknown>)[]) {
  const [loading, setLoading] = React.useState(true);
  const [componentList] = React.useState(toLoad);

  React.useEffect(() => {
    async function load(c: (() => Promise<unknown>)[]) {
      await loadComponents(c);
      setLoading(false);
    }

    setLoading(true);
    load(componentList);
  }, [componentList]);

  return loading;
}

function registerRoute(path: string, component: React.FC) {
  before("PluginRoutes", (props: React.PropsWithChildren<unknown>) => {
    return [
      {
        children: (
          <>
            {props.children}
            <ReactRouterDOM.Route path={path} component={component} />
          </>
        ),
      },
    ];
  });
}

// The three FontAwesome packs are about 1.6 MB of JavaScript, most of the
// startup bundle when imported here. They load on demand instead:
// loadPluginLibraries() fills them in, and plugin and custom scripts only run
// after it resolves, so plugins still see the complete packs. Until then the
// solid pack holds only the icons the built-in UI scripts use.
const startupFontAwesomeSolid: Partial<typeof FontAwesomeSolidPack> = {
  faSearch,
};

let pluginLibrariesLoad: Promise<void> | undefined;

// The "?plugin-api" suffix makes the bundler treat each pack as a separate
// module with its own chunk. Without it, these would be the same modules the
// app's own named icon imports use, and every icon would stay in the startup
// bundle. Types for the suffixed paths are in pluginIconPacks.d.ts.
export function loadPluginLibraries() {
  pluginLibrariesLoad ??= Promise.all([
    import("@fortawesome/free-solid-svg-icons?plugin-api"),
    import("@fortawesome/free-regular-svg-icons?plugin-api"),
    import("@fortawesome/free-brands-svg-icons?plugin-api"),
  ])
    .then(([solid, regular, brands]) => {
      PluginApi.libraries.FontAwesomeSolid = solid;
      PluginApi.libraries.FontAwesomeRegular = regular;
      PluginApi.libraries.FontAwesomeBrands = brands;
    })
    .catch((error) => {
      // allow a later call to retry, e.g. after a chunk failed to download
      pluginLibrariesLoad = undefined;
      throw error;
    });
  return pluginLibrariesLoad;
}

export const PluginApi = {
  React,
  ReactDOM,
  ReactDOMClient,
  GQL,
  libraries: {
    ReactRouterDOM,
    Bootstrap,
    Apollo,
    Intl: ReactIntl,
    FontAwesomeRegular: undefined as typeof FontAwesomeRegularPack | undefined,
    FontAwesomeSolid: startupFontAwesomeSolid,
    FontAwesomeBrands: undefined as typeof FontAwesomeBrandsPack | undefined,
    Mousetrap,
    MousetrapPause,
    ReactFontAwesome,
    ReactSelect,
    ReactSlick,
  },
  register: {
    // register a route to be added to the main router
    route: registerRoute,
    // register a component to be added to the components object
    component: RegisterComponent,
  },
  loadableComponents: {
    // add any lazy loaded imports here - this is coarse-grained and will load all components
    // in the import
    Performers: () => import("./components/Performers/Performers"),
    FrontPage: () => import("./components/FrontPage/FrontPage"),
    Scenes: () => import("./components/Scenes/Scenes"),
    Settings: () => import("./components/Settings/Settings"),
    Stats: () => import("./components/Stats"),
    Studios: () => import("./components/Studios/Studios"),
    Galleries: () => import("./components/Galleries/Galleries"),
    Groups: () => import("./components/Groups/Groups"),
    Tags: () => import("./components/Tags/Tags"),
    Images: () => import("./components/Images/Images"),

    SubmitStashBoxDraft: () => import("src/components/Dialogs/SubmitDraft"),
    GenerateDialog: () => import("./components/Dialogs/GenerateDialog"),

    ScenePlayer: () => import("src/components/ScenePlayer/ScenePlayer"),

    GalleryViewer: () => import("src/components/Galleries/GalleryViewer"),

    DeleteScenesDialog: () => import("./components/Scenes/DeleteScenesDialog"),
    SceneMergeDialog: () => import("./components/Scenes/SceneMergeDialog"),
    PerformerMergeDialog: () =>
      import("./components/Performers/PerformerMergeDialog"),
    TagMergeDialog: () => import("./components/Tags/TagMergeDialog"),
    SceneList: () => import("./components/Scenes/SceneList"),
    SceneMarkerList: () => import("./components/Scenes/SceneMarkerList"),
    Scene: () => import("./components/Scenes/SceneDetails/Scene"),
    SceneCreate: () => import("./components/Scenes/SceneDetails/SceneCreate"),

    ExternalPlayerButton: () =>
      import("./components/Scenes/SceneDetails/ExternalPlayerButton"),
    QueueViewer: () => import("./components/Scenes/SceneDetails/QueueViewer"),
    SceneMarkersPanel: () =>
      import("./components/Scenes/SceneDetails/SceneMarkersPanel"),
    SceneFileInfoPanel: () =>
      import("./components/Scenes/SceneDetails/SceneFileInfoPanel"),
    SceneDetailPanel: () =>
      import("./components/Scenes/SceneDetails/SceneDetailPanel"),
    SceneHistoryPanel: () =>
      import("./components/Scenes/SceneDetails/SceneHistoryPanel"),
    SceneGroupPanel: () =>
      import("./components/Scenes/SceneDetails/SceneGroupPanel"),
    SceneGalleriesPanel: () =>
      import("./components/Scenes/SceneDetails/SceneGalleriesPanel"),
    SceneVideoFilterPanel: () =>
      import("./components/Scenes/SceneDetails/SceneVideoFilterPanel"),
    SceneScrapeDialog: () =>
      import("./components/Scenes/SceneDetails/SceneScrapeDialog"),
    SceneQueryModal: () =>
      import("./components/Scenes/SceneDetails/SceneQueryModal"),

    LightboxComponent: () => import("src/hooks/Lightbox/Lightbox"),

    // intentionally omitting these for now
    // Setup: () => import("./components/Setup/Setup"),
    // Migrate: () => import("./components/Setup/Migrate"),
    // SceneFilenameParser: () => import("./components/SceneFilenameParser/SceneFilenameParser"),
    // SceneDuplicateChecker: () => import("./components/SceneDuplicateChecker/SceneDuplicateChecker"),
    // Manual: () => import("./Manual"),

    // individual components here
    // add components as needed for plugins that provide pages
    SceneCard: () => import("./components/Scenes/SceneCard"),
    PerformerSelect: () => import("./components/Performers/PerformerSelect"),
    TagLink: () => import("./components/Shared/TagLink"),
    PerformerCard: () => import("./components/Performers/PerformerCard"),
  },
  components,
  utils: {
    InteractiveUtils,
    NavUtils,
    StashService,
    loadComponents,
  },
  hooks: {
    useLoadComponents,
    useSpriteInfo,
    useToast,
    useSettings,
    useInteractive,
    useLightbox,
    usePreviewPlayback,
    useGalleryLightbox,
  },
  patch: {
    // intercept the arguments of supported functions
    // the provided function should accept the arguments and return the new arguments
    before,
    // replace a function with a new one implementation
    // the provided function will be called with the arguments passed to the original function
    // and the original function as the last argument
    // only one instead function can be registered per component
    instead,
    // intercept the result of supported functions
    // the provided function will be called with the arguments passed to the original function
    // and the result of the original function
    after,
  },
  Event: Event,
  loadPluginLibraries,
};

export default PluginApi;

interface IWindow {
  PluginApi: typeof PluginApi;
}

const localWindow = window as unknown as IWindow;

// export the plugin api to the window object
localWindow.PluginApi = PluginApi;
