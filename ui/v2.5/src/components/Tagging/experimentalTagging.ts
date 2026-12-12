import { useConfigurationContextOptional } from "src/hooks/Config";

/**
 * PixAI tagging is experimental and off by default (Settings → Experimental
 * → PixAI Tagger). While off, Image tagging hides its PixAI controls and bulk
 * tagging does not offer it. Server routes are unchanged.
 */
export function usePixaiEnabled() {
  const context = useConfigurationContextOptional();
  return context?.configuration?.ui?.pixaiEnabled === true;
}

/**
 * Upscaling is experimental (Settings → Experimental → Upscaling). Off for
 * new libraries; the server turns it on once for libraries that already used
 * it. While off, no upscale actions are offered; restoring originals of
 * earlier replacement upscales stays in Settings.
 */
export function useUpscalingEnabled() {
  const context = useConfigurationContextOptional();
  return context?.configuration?.ui?.upscalingEnabled === true;
}

/**
 * Mask restoration is experimental and off by default (Settings →
 * Experimental). While off, Image operations do not offer it.
 */
export function useMaskRestorationEnabled() {
  const context = useConfigurationContextOptional();
  return context?.configuration?.ui?.maskRestorationEnabled === true;
}
