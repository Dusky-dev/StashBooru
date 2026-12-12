import { ApolloProvider } from "@apollo/client";
import { flushSync } from "react-dom";
import { createRoot } from "react-dom/client";
import { BrowserRouter } from "react-router-dom";
import { App } from "./App";
import { getClient } from "./core/StashService";
import { baseURL, getPlatformURL } from "./core/createClient";
import "./index.scss";
import "./booru-ui.scss";
import * as serviceWorker from "./serviceWorker";
import { loadPluginLibraries } from "./pluginApi";

function loadBuiltinStylesheet(name: string) {
  const link = document.createElement("link");
  link.rel = "stylesheet";
  link.type = "text/css";
  link.href = getPlatformURL(`builtin/${name}`).toString();
  link.dataset.builtinUi = name;
  document.head.appendChild(link);
}

function loadBuiltinScript(name: string) {
  return new Promise<void>((resolve, reject) => {
    const script = document.createElement("script");
    script.src = getPlatformURL(`builtin/${name}`).toString();
    script.dataset.builtinUi = name;
    script.onload = () => resolve();
    script.onerror = () =>
      reject(new Error(`Could not load built-in UI script ${name}`));
    document.head.appendChild(script);
  });
}

async function loadBuiltinEnhancements() {
  loadBuiltinStylesheet("unifiedMedia.css");

  for (const script of [
    "unifiedMedia.js",
    "universal-file-info.js",
    "bundle-extra.js",
  ]) {
    try {
      await loadBuiltinScript(script);
    } catch (error) {
      console.error("[built-in-ui]", error);
    }
  }
}

async function bootstrap() {
  // App imports pluginApi as a side effect, so window.PluginApi already exists
  // here. Register the former plugins before React mounts any patchable UI.
  await loadBuiltinEnhancements();

  const root = createRoot(document.getElementById("root")!);

  // Render synchronously so custom plugin JavaScript loads after the root.
  flushSync(() => {
    root.render(
      <>
        <link
          rel="stylesheet"
          type="text/css"
          href={getPlatformURL("css").toString()}
        />
        <BrowserRouter basename={baseURL}>
          <ApolloProvider client={getClient()}>
            <App />
          </ApolloProvider>
        </BrowserRouter>
      </>
    );
  });

  await loadCustomJavascript();
}

// Custom JavaScript can use the plugin API libraries, which load on demand,
// so fetch it first and only load them when there is a script to run.
async function loadCustomJavascript() {
  const url = getPlatformURL("javascript").toString();
  try {
    const res = await fetch(url, { credentials: "same-origin" });
    if (!res.ok || !(await res.text()).trim()) return;
    await loadPluginLibraries();
  } catch (error) {
    console.error("[custom-javascript]", error);
  }
  const script = document.createElement("script");
  script.src = url;
  document.body.appendChild(script);
}

void bootstrap();

// If you want your app to work offline and load faster, you can change
// unregister() to register() below. Note this comes with some pitfalls.
// Learn more about service workers: http://bit.ly/CRA-PWA
serviceWorker.unregister();
