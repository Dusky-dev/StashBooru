import { cloneElement, useEffect, useState } from "react";
import ReactDOM from "react-dom";
import { BrowserRouter } from "react-router-dom";
import { ApolloClient, ApolloProvider, InMemoryCache } from "@apollo/client";
import { IntlProvider, useIntl } from "react-intl";
import { messages } from "./messages";
import { Button, Form } from "react-bootstrap";
import { MediaKind } from "../../../src/core/generated-graphql";
import { ToastProvider } from "../../../src/hooks/Toast";
import { ConfigurationContext, type IContext } from "../../../src/hooks/Config";
import { ListOperations } from "../../../src/components/List/ListOperationButtons";
import {
  MetadataReviewDialog,
  metadataReviewOperation,
} from "../../../src/components/Tagging/MetadataReviewDialog";
import { ImageKnowledgeTagDialog } from "../../../src/components/Images/ImageDetails/ImageKnowledgeTagDialog";
import { VideoTaggingDialog } from "../../../src/components/Scenes/SceneDetails/VideoTaggingDialog";
import { BooruTagSidebar } from "../../../src/components/Shared/BooruTagSidebar";
import "../../../src/index.scss";

// The advanced filename pattern view retains the native GraphQL mutation hook.
const apolloClient = new ApolloClient({
  uri: "/graphql",
  cache: new InMemoryCache(),
});

const original = [
  { kind: MediaKind.Image, id: "1" },
  { kind: MediaKind.Video, id: "1" },
  { kind: MediaKind.Image, id: "2" },
];
// Two selected Images open the bulk chooser. The fixture's modal clone
// passes the current selection as items; this wrapper keeps its own two.
function TwoImagesReview({ onHide }: { onHide: () => void }) {
  return (
    <MetadataReviewDialog
      items={[
        { kind: MediaKind.Image, id: "1" },
        { kind: MediaKind.Image, id: "2" },
      ]}
      onHide={onHide}
    />
  );
}

function Fixture() {
  const intl = useIntl();
  const [view, setView] = useState("All");
  const [selected, setSelected] = useState(false);
  const [reverse, setReverse] = useState(false);
  const [modal, setModal] = useState<JSX.Element>();
  const [refreshes, setRefreshes] = useState(0);
  const items = (reverse ? [...original].reverse() : original).filter(
    (item) =>
      view === "All" ||
      item.kind === (view === "Images" ? MediaKind.Image : MediaKind.Video)
  );
  const selection = selected ? items : [];
  useEffect(() => {
    const change = () => setReverse(true);
    window.addEventListener("fixture-review-input-change", change);
    return () =>
      window.removeEventListener("fixture-review-input-change", change);
  }, []);
  function close() {
    setModal(undefined);
    setRefreshes((value) => value + 1);
  }
  return (
    <main className="p-3">
      <h1>Metadata review</h1>
      <Form.Label htmlFor="fixture-view">View</Form.Label>
      <Form.Control
        as="select"
        id="fixture-view"
        value={view}
        onChange={(e) => {
          setView(e.currentTarget.value);
          setReverse(false);
        }}
      >
        {["All", "Images", "Videos"].map((name) => (
          <option key={name}>{name}</option>
        ))}
      </Form.Control>
      <Form.Check
        type="switch"
        id="fixture-selected"
        label="Select items"
        checked={selected}
        onChange={(e) => setSelected(e.currentTarget.checked)}
      />
      <p>
        Selected items: {selection.length}. Refreshes: {refreshes}
      </p>
      <ListOperations
        items={items.length}
        hasSelection={selected}
        operations={[
          { text: "Other action", onClick: () => {} },
          metadataReviewOperation(selection, setModal, close, intl, () =>
            setSelected(false)
          ),
        ]}
      />
      <Button
        onClick={() =>
          setModal(
            <ImageKnowledgeTagDialog
              imageId="1"
              onHide={close}
              onApplied={async () => {}}
            />
          )
        }
      >
        Single image
      </Button>
      <Button
        onClick={() =>
          setModal(
            <VideoTaggingDialog
              sceneId="1"
              onHide={close}
              onApplied={async () => {}}
            />
          )
        }
      >
        Single video
      </Button>
      <Button onClick={() => setModal(<TwoImagesReview onHide={close} />)}>
        Two Images
      </Button>
      <BooruTagSidebar
        tags={[
          {
            id: "7",
            name: "Fixture General Tag",
            image_path:
              "data:image/svg+xml,%3Csvg%20xmlns='http://www.w3.org/2000/svg'/%3E",
          },
        ]}
        artists={[
          {
            id: "9",
            name: "Fixture Artist",
            image_path:
              "data:image/svg+xml,%3Csvg%20xmlns='http://www.w3.org/2000/svg'/%3E",
          },
        ]}
      />
      {modal && cloneElement(modal, { items: selection })}
    </main>
  );
}
// PixAI tagging is experimental and off by default; the fixture turns it on
// the way Settings → Experimental does. ?fixturePixai=off shows the default.
const configuration = {
  configuration: {
    ui: {
      pixaiEnabled:
        new URLSearchParams(window.location.search).get("fixturePixai") !==
        "off",
    },
  },
} as unknown as IContext;

ReactDOM.render(
  <BrowserRouter>
    <ApolloProvider client={apolloClient}>
      <IntlProvider locale="en-GB" messages={messages}>
        <ConfigurationContext.Provider value={configuration}>
          <ToastProvider>
            <Fixture />
          </ToastProvider>
        </ConfigurationContext.Provider>
      </IntlProvider>
    </ApolloProvider>
  </BrowserRouter>,
  document.getElementById("root")
);
