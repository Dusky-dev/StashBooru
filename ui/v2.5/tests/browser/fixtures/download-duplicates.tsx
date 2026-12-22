import ReactDOM from "react-dom";
import { MemoryRouter } from "react-router-dom";
import { BooruDownloadDuplicates } from "../../../src/components/BooruBrowser/BooruDownloadDuplicates";
import "../../../src/index.scss";
import "../../../src/booru-ui.scss";

ReactDOM.render(
  <MemoryRouter>
    <main className="p-3">
      <h1>Download duplicates fixture</h1>
      <BooruDownloadDuplicates showSettings />
    </main>
  </MemoryRouter>,
  document.getElementById("root")
);
