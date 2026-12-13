import type VideoJsPlayer from "video.js/dist/types/player";

// Lets always-loaded code (interactive devices, the plugin API) find the scene
// player without importing video.js, which would pull the whole player into
// the startup bundle. ScenePlayer/util registers the real lookup when the
// player code loads; before that no player can exist.
let lookup: () => VideoJsPlayer | undefined = () => undefined;

export function registerPlayerLookup(fn: () => VideoJsPlayer | undefined) {
  lookup = fn;
}

export const getPlayer = () => lookup();
