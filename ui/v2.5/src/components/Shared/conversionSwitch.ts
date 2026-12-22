import { useConfigurationContextOptional } from "src/hooks/Config";

/**
 * Media conversion can be turned off in Settings → Processing → Media
 * converter. It is a regular feature, so unlike the experimental switches it
 * is on unless the switch was saved as off. While off, no convert actions are
 * offered and the server refuses new conversions; reverting converted media
 * stays available.
 */
export function useConversionEnabled() {
  const context = useConfigurationContextOptional();
  return context?.configuration?.ui?.conversionEnabled !== false;
}

export const conversionSettingsLink =
  "/settings?tab=processing#media-converter";
