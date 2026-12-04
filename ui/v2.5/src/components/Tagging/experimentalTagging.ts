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
 * Mask restoration is experimental and off by default (Settings →
 * Experimental). While off, Image operations do not offer it.
 */
export function useMaskRestorationEnabled() {
  const context = useConfigurationContextOptional();
  return context?.configuration?.ui?.maskRestorationEnabled === true;
}
