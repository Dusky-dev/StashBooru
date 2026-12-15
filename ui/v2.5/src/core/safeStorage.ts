// Some browsers refuse Web Storage for a site: Firefox throws
// NS_ERROR_FAILURE from localStorage.setItem when the profile's storage for
// the site is corrupted or the disk is full, and private or hardened modes
// can throw on any access. Several libraries (and the Handy client, which
// writes its connection key while the app module loads) touch storage
// without catching, which used to leave a blank page.
//
// This module must be imported before anything else in index.tsx. It checks
// each storage area once and, when it cannot be written, swaps in an
// in-memory one so the app still runs; preferences then last until the tab
// closes.

class MemoryStorage implements Storage {
  private items = new Map<string, string>();

  get length() {
    return this.items.size;
  }

  clear() {
    this.items.clear();
  }

  getItem(key: string) {
    return this.items.has(String(key)) ? this.items.get(String(key))! : null;
  }

  key(index: number) {
    return Array.from(this.items.keys())[index] ?? null;
  }

  removeItem(key: string) {
    this.items.delete(String(key));
  }

  setItem(key: string, value: string) {
    this.items.set(String(key), String(value));
  }
}

const probeKey = "__stashbooru_storage_probe__";

export function storageWorks(get: () => Storage): boolean {
  try {
    const storage = get();
    storage.setItem(probeKey, probeKey);
    const ok = storage.getItem(probeKey) === probeKey;
    storage.removeItem(probeKey);
    return ok;
  } catch {
    return false;
  }
}

export const replacedStorage: string[] = [];

function ensureStorage(name: "localStorage" | "sessionStorage") {
  if (typeof window === "undefined") return;
  if (storageWorks(() => window[name])) return;
  try {
    Object.defineProperty(window, name, {
      configurable: true,
      enumerable: true,
      value: new MemoryStorage(),
    });
    replacedStorage.push(name);
    console.warn(
      `${name} is not usable in this browser for this site; ` +
        "settings stored there will only last until the tab is closed. " +
        "Clearing this site's data in the browser usually fixes it."
    );
  } catch (e) {
    console.error(`Could not replace unusable ${name}`, e);
  }
}

ensureStorage("localStorage");
ensureStorage("sessionStorage");
