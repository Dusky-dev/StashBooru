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
import type * as GQL from "../../../src/core/generated-graphql";
import { JobQueueProvider } from "../../../src/hooks/JobQueue";
import {
  ConversionQueue,
  UpscalingQueue,
} from "../../../src/components/Shared/ConversionQueue";
import { messages } from "./messages";
import "../../../src/index.scss";

const subscriptions = new Set<(data: GQL.JobsSubscribeSubscription) => void>();
declare global {
  interface Window {
    initialQueue?: GQL.JobDataFragment[];
    failQueue?: boolean;
  }
}
let queue: GQL.JobDataFragment[] = window.initialQueue ?? [];
const fixture = {
  setQueue(jobs: GQL.JobDataFragment[]) {
    queue = jobs;
  },
  emitJob(job: GQL.JobDataFragment, type: GQL.JobStatusUpdateType) {
    for (const next of subscriptions)
      next({ jobsSubscribe: { __typename: "JobStatusUpdate", job, type } });
  },
};
Object.assign(window, { queueFixture: fixture });

const client = new ApolloClient({
  cache: new InMemoryCache(),
  link: new ApolloLink(
    (operation) =>
      new Observable((observer) => {
        const send = (data: Record<string, unknown>) => {
          observer.next({ data });
          observer.complete();
        };
        if (operation.operationName === "JobsSubscribe") {
          const next = (data: GQL.JobsSubscribeSubscription) =>
            observer.next({ data });
          subscriptions.add(next);
          return () => subscriptions.delete(next);
        }
        if (operation.operationName === "JobQueue") {
          if (window.failQueue) observer.error(new Error("Queue offline"));
          else send({ jobQueue: [...queue] });
        } else send({});
      })
  ),
});

ReactDOM.render(
  <ApolloProvider client={client}>
    <BrowserRouter>
      <IntlProvider locale="en" messages={messages}>
        <JobQueueProvider>
          <main className="p-3" style={{ maxWidth: 800 }}>
            <ConversionQueue highlightJobID={7} />
            <UpscalingQueue />
          </main>
        </JobQueueProvider>
      </IntlProvider>
    </BrowserRouter>
  </ApolloProvider>,
  document.getElementById("root")
);
