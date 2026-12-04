import React, { useState } from "react";
import ReactDOM from "react-dom";
import {
  ApolloClient,
  ApolloLink,
  ApolloProvider,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { BrowserRouter } from "react-router-dom";
import { IntlProvider } from "react-intl";
import * as GQL from "../../../src/core/generated-graphql";
import { ConfigurationProvider } from "../../../src/hooks/Config";
import { MoreLikeThis } from "../../../src/components/Images/ImageDetails/MoreLikeThis";
import "../../../src/index.scss";
import { messages } from "./messages";

// Mounts Image details' More like this with the mode from ?mode=, and lets
// the test switch the Image and the panel's visibility. The test answers
// more-like-this requests itself; findImages is answered here.
const thumbnail = (id: string) =>
  `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="90"><rect width="120" height="90" fill="#${(Number(id) * 2654435).toString(16).slice(-6).padStart(6, "3")}"/></svg>`)}`;
const client = new ApolloClient({
  cache: new InMemoryCache(),
  link: new ApolloLink(
    (operation) =>
      new Observable((observer) => {
        const ids = (operation.variables.image_ids ?? []) as number[];
        // Image 404 was deleted: the server no longer returns it.
        const images = ids
          .filter((id) => id !== 404)
          .sort((a, b) => a - b)
          .map((id) => ({
            __typename: "Image",
            id: String(id),
            title: `Image ${id}`,
            paths: {
              __typename: "ImagePathsType",
              thumbnail: thumbnail(String(id)),
            },
          }));
        observer.next({
          data: {
            findImages: {
              __typename: "FindImagesResultType",
              count: images.length,
              images,
            },
          },
        });
        observer.complete();
      })
  ),
});
const mode = new URLSearchParams(location.search).get("mode") ?? "off";
const configuration = {
  interface: {},
  ui: { moreLikeThis: mode },
} as unknown as GQL.ConfigDataFragment;

const Harness: React.FC = () => {
  const [imageId, setImageId] = useState("1");
  const [visible, setVisible] = useState(false);
  return (
    <main className="p-3" style={{ maxWidth: 420 }}>
      <h1>More like this fixture</h1>
      <button type="button" id="show-panel" onClick={() => setVisible(true)}>
        Show panel
      </button>
      <button type="button" id="hide-panel" onClick={() => setVisible(false)}>
        Hide panel
      </button>
      <button type="button" id="next-image" onClick={() => setImageId("2")}>
        Next image
      </button>
      <div id="current-image">{imageId}</div>
      <MoreLikeThis imageId={imageId} isVisible={visible} />
    </main>
  );
};

ReactDOM.render(
  <ApolloProvider client={client}>
    <BrowserRouter>
      <IntlProvider locale="en-GB" messages={messages}>
        <ConfigurationProvider configuration={configuration}>
          <Harness />
        </ConfigurationProvider>
      </IntlProvider>
    </BrowserRouter>
  </ApolloProvider>,
  document.getElementById("root")
);
