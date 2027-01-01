import ReactDOM from "react-dom";
import {
  ApolloClient,
  ApolloLink,
  ApolloProvider,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { BrowserRouter, Route, Switch, useLocation } from "react-router-dom";
import { useState } from "react";
import { PerformerDetailsPanel } from "../../../src/components/Performers/PerformerDetails/PerformerDetailsPanel";
import { StudioEditPanel } from "../../../src/components/Studios/StudioDetails/StudioEditPanel";
import { StudioDetailsPanel } from "../../../src/components/Studios/StudioDetails/StudioDetailsPanel";
import { CopyrightDetailsPanel } from "../../../src/components/Tags/Copyrights";
import { HelmetProvider } from "react-helmet-async";
import { IntlProvider } from "react-intl";
import { Settings } from "../../../src/components/Settings/Settings";
import { MediaUploadDialog } from "../../../src/components/Shared/MediaUploadDialog";
import { GenerateDialog } from "../../../src/components/Dialogs/GenerateDialog";
import ImageDuplicates from "../../../src/components/ImageDuplicates/ImageDuplicates";
import Trash from "../../../src/components/Trash/Trash";
import { ConfigurationProvider } from "../../../src/hooks/Config";
import { ToastProvider } from "../../../src/hooks/Toast";
import { JobQueueProvider } from "../../../src/hooks/JobQueue";
import * as GQL from "../../../src/core/generated-graphql";
import messages from "../../../src/locales/en-GB.json";
import "../../../src/index.scss";

const config = {
  general: {
    apiKey: "",
    stashes: [],
    logLevel: "Info",
    generatedPath: "/stash/generated",
    cachePath: "/stash/cache",
    metadataPath: "/stash/metadata",
    scrapersPath: "/stash/scrapers",
    pluginsPath: "/stash/plugins",
    videoExtensions: ["mp4"],
    imageExtensions: ["jpg", "png"],
    galleryExtensions: ["zip"],
    exclude: [],
    imageExclude: [],
    customPerformerImageLocation: "",
  },
  interface: {
    disableCustomizations: false,
    disableDropdownCreate: { studio: false, tag: false },
    menuItems: [],
    imageLightbox: {},
  },
  defaults: {
    scan: {},
    generate: {},
    associationInheritance: {
      characters: true,
      copyrights: true,
      artists: true,
      tags: true,
    },
  },
  scraping: {},
  dlna: {},
  // A new library has upscaling off. The switch survives reloads, like the
  // real server, so old-link tests can reload with it on.
  ui: {
    title: "StashBooru",
    ...(sessionStorage.getItem("fixture-upscaling-enabled") === "true"
      ? { upscalingEnabled: true }
      : {}),
  },
  plugins: {},
} as unknown as GQL.ConfigDataFragment;

function flatten(
  value: Record<string, unknown>,
  prefix = ""
): Record<string, string> {
  return Object.fromEntries(
    Object.entries(value).flatMap(([key, item]) => {
      const id = prefix + key;
      return typeof item === "string"
        ? [[id, item]]
        : Object.entries(flatten(item as Record<string, unknown>, `${id}.`));
    })
  );
}
const changes: unknown[] = [];
const release = {
  version: import.meta.env.VITE_APP_STASHBOORU_VERSION,
  error: "",
};

Object.assign(window, {
  settingsFixture: {
    changes,
    release,
    dispose() {
      ReactDOM.unmountComponentAtNode(document.getElementById("root")!);
    },
  },
});
const client = new ApolloClient({
  cache: new InMemoryCache(),
  // Partial fixture configuration is sufficient for the real Settings context;
  // no server, catalogue or writes to the user's application are involved.
  defaultOptions: {
    watchQuery: { fetchPolicy: "no-cache" },
    query: { fetchPolicy: "no-cache" },
    mutate: { fetchPolicy: "no-cache" },
  },
  link: new ApolloLink(
    (operation) =>
      new Observable((observer) => {
        if (
          operation.operationName === "JobsSubscribe" ||
          operation.operationName === "LoggingSubscribe"
        )
          return () => {};
        let data: Record<string, unknown> = {};
        if (operation.operationName === "LatestVersion") {
          if (release.error) {
            observer.error(new Error(release.error));
            return;
          }
          data = {
            latestversion: {
              version: release.version,
              shorthash: "different",
              release_date: "2026-10-05",
              url: `https://github.com/Dusky-dev/StashBooru/releases/tag/stashbooru-v${release.version}`,
            },
          };
        } else if (operation.operationName === "Configuration")
          data = { configuration: config };
        else if (operation.operationName === "JobQueue")
          data = { jobQueue: [] };
        else if (operation.operationName === "ConfigureUI") {
          changes.push({ ui: operation.variables.partial });
          Object.assign(config.ui, operation.variables.partial);
          if ("upscalingEnabled" in operation.variables.partial)
            sessionStorage.setItem(
              "fixture-upscaling-enabled",
              String(operation.variables.partial.upscalingEnabled)
            );
          data = { configureUI: config.ui };
        } else if (operation.operationName === "MetadataAutoTag") {
          changes.push({ autoTagRun: operation.variables.input });
          data = { metadataAutoTag: "17" };
        } else if (operation.operationName === "ConfigureDefaults") {
          changes.push(operation.variables.input);
          Object.assign(config.defaults, operation.variables.input);
          data = { configureDefaults: config.defaults };
        }
        observer.next({ data });
        observer.complete();
      })
  ),
});

const editorArtist = {
  id: "7",
  name: "Fixture Artist",
  parent_studio: { id: "2", name: "Parent profile" },
  child_studios: [{ id: "3", name: "Child profile" }],
  tags: [],
  custom_fields: {},
} as unknown as GQL.StudioDataFragment;
const ignoreEditorAction = () => {};

function ArtistEditorFixture() {
  return (
    <StudioEditPanel
      studio={editorArtist}
      onSubmit={async (input) => {
        changes.push({ artistInput: input });
      }}
      onCancel={ignoreEditorAction}
      onDelete={ignoreEditorAction}
      setImage={ignoreEditorAction}
      setEncodingImage={ignoreEditorAction}
    />
  );
}

function ProfileFixture({
  kind,
}: {
  kind: "character" | "artist" | "copyright";
}) {
  const [draft, setDraft] = useState("Retained fixture note");
  const name = "Name & alias/タグ #7?";
  const common = { id: "7", name, tags: [], stash_ids: [], custom_fields: {} };
  return (
    <>
      <h1>{name}</h1>
      <label htmlFor="profile-fixture-note">Fixture draft</label>
      <input
        id="profile-fixture-note"
        className="text-input form-control"
        value={draft}
        onChange={(event) => setDraft(event.currentTarget.value)}
      />
      {kind === "character" && (
        <PerformerDetailsPanel
          performer={
            {
              ...common,
              copyrights: [],
            } as unknown as GQL.PerformerDataFragment
          }
          fullWidth
        />
      )}
      {kind === "artist" && (
        <StudioDetailsPanel
          studio={{ ...common, urls: [] } as unknown as GQL.StudioDataFragment}
          fullWidth
        />
      )}
      {kind === "copyright" && (
        <CopyrightDetailsPanel
          copyright={
            {
              ...common,
              parents: [],
              ordered_children: [],
              breadcrumb: [],
            } as unknown as GQL.CopyrightDataFragment
          }
          fullWidth
        />
      )}
    </>
  );
}

function UploadFixture() {
  const quick = new URLSearchParams(useLocation().search).has("quick");
  const [incomingBatch] = useState(() =>
    quick
      ? {
          id: 1,
          files: ["quick-first.png", "quick-next.png"].map(
            (name) => new File(["fixture"], name, { type: "image/png" })
          ),
        }
      : undefined
  );
  return (
    <MediaUploadDialog
      quickMode={quick}
      incomingBatch={incomingBatch}
      onHide={() => undefined}
      onImported={() => undefined}
    />
  );
}

// Generate from an Image selection (?ids=1,2), as the Images list opens it.
function GenerateFixture() {
  const ids = new URLSearchParams(useLocation().search).get("ids") ?? "";
  const [open, setOpen] = useState(true);
  return open ? (
    <GenerateDialog
      type="image"
      selectedIds={ids.split(",")}
      onClose={() => setOpen(false)}
    />
  ) : (
    <p>Generate closed</p>
  );
}

ReactDOM.render(
  <HelmetProvider>
    <ApolloProvider client={client}>
      <BrowserRouter
        basename={new URL(document.baseURI).pathname.replace(/\/$/, "")}
      >
        <IntlProvider locale="en-GB" messages={flatten(messages)}>
          <ConfigurationProvider configuration={config}>
            <ToastProvider>
              <JobQueueProvider>
                <main className="container-fluid pt-4">
                  <Switch>
                    <Route path="/performers/7">
                      <ProfileFixture kind="character" />
                    </Route>
                    <Route path="/studios/7/edit">
                      <ArtistEditorFixture />
                    </Route>
                    <Route path="/studios/7">
                      <ProfileFixture kind="artist" />
                    </Route>
                    <Route path="/copyrights/7">
                      <ProfileFixture kind="copyright" />
                    </Route>
                    <Route path="/image-duplicates">
                      <ImageDuplicates />
                    </Route>
                    <Route exact path="/trash">
                      <Trash />
                    </Route>
                    <Route exact path="/upload-recovery">
                      <UploadFixture />
                    </Route>
                    <Route exact path="/generate-tagging">
                      <GenerateFixture />
                    </Route>
                    <Route>
                      <Settings />
                    </Route>
                  </Switch>
                </main>
              </JobQueueProvider>
            </ToastProvider>
          </ConfigurationProvider>
        </IntlProvider>
      </BrowserRouter>
    </ApolloProvider>
  </HelmetProvider>,
  document.getElementById("root")
);
