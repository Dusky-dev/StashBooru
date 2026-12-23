import ReactDOM from "react-dom";
import { IntlProvider } from "react-intl";
import { MemoryRouter } from "react-router-dom";
import { BooruDownloadDuplicates } from "../../../src/components/BooruBrowser/BooruDownloadDuplicates";
import "../../../src/index.scss";
import "../../../src/booru-ui.scss";

ReactDOM.render(
  <MemoryRouter>
    <IntlProvider locale="en" messages={{}} onError={() => {}}>
      <main className="p-3">
        <h1>Download duplicates fixture</h1>
        <BooruDownloadDuplicates
          showSettings={!window.location.search.includes("browsing")}
        />
      </main>
    </IntlProvider>
  </MemoryRouter>,
  document.getElementById("root")
);
