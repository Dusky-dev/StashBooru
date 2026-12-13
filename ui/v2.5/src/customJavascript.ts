import { getPlatformURL } from "./core/createClient";
import { loadPluginLibraries } from "./pluginApi";

let customJavascriptLoad: Promise<void> | undefined;

// Runs the user's custom JavaScript once. It can use the plugin API libraries,
// which load on demand, so it is fetched first and the libraries load only
// when there is a script. Resolves once the script has run (or failed), so the
// app can wait for its patches before showing patchable UI.
export function loadCustomJavascript() {
  customJavascriptLoad ??= (async () => {
    const url = getPlatformURL("javascript").toString();
    try {
      const res = await fetch(url, { credentials: "same-origin" });
      if (!res.ok || !(await res.text()).trim()) return;
      await loadPluginLibraries();
    } catch (error) {
      console.error("[custom-javascript]", error);
    }
    await new Promise<void>((resolve) => {
      const script = document.createElement("script");
      script.src = url;
      script.onload = () => resolve();
      script.onerror = () => resolve();
      document.body.appendChild(script);
    });
  })();
  return customJavascriptLoad;
}
