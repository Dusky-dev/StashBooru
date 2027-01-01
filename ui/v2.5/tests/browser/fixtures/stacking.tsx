import ReactDOM from "react-dom";
import {
  ApolloClient,
  ApolloLink,
  ApolloProvider,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { BrowserRouter } from "react-router-dom";
import { HelmetProvider } from "react-helmet-async";
import { IntlProvider } from "react-intl";
import * as GQL from "../../../src/core/generated-graphql";
import { ConfigurationProvider } from "../../../src/hooks/Config";
import { ToastProvider } from "../../../src/hooks/Toast";
import ImageDuplicates from "../../../src/components/ImageDuplicates/ImageDuplicates";
import "../../../src/index.scss";
import { messages } from "./messages";

// Mounts the Duplicates page with the Stacking tab on or off (?stacking=).
// The test answers the clusters route; GraphQL reads made by the stack
// dialog are recorded here and answered with no Image.
const requested: { operation: string; id?: string; ids?: string[] }[] = [];
Object.assign(window, { stackingFixture: { requested } });
const client = new ApolloClient({
  cache: new InMemoryCache(),
  link: new ApolloLink(
    (operation) =>
      new Observable((observer) => {
        requested.push({
          operation: operation.operationName,
          id: operation.variables.id as string | undefined,
          ids: operation.variables.ids as string[] | undefined,
        });
        observer.next({ data: { findImage: null, findScene: null } });
        observer.complete();
      })
  ),
});
const enabled = new URLSearchParams(location.search).get("stacking") === "on";
const configuration = {
  general: {},
  interface: {},
  defaults: { deleteFile: false, deleteGenerated: true },
  ui: { stackingEnabled: enabled },
} as unknown as GQL.ConfigDataFragment;
ReactDOM.render(
  <HelmetProvider>
    <ApolloProvider client={client}>
      <BrowserRouter>
        <IntlProvider locale="en-GB" messages={messages}>
          <ConfigurationProvider configuration={configuration}>
            <ToastProvider>
              <ImageDuplicates />
            </ToastProvider>
          </ConfigurationProvider>
        </IntlProvider>
      </BrowserRouter>
    </ApolloProvider>
  </HelmetProvider>,
  document.getElementById("root")
);
