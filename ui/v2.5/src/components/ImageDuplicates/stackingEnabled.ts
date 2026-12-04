import { useConfigurationContextOptional } from "src/hooks/Config";

/**
 * The Stacking tab on the Duplicates page is experimental and off by default
 * (Settings → Experimental). While off, the tab is hidden and the page never
 * asks for stack information.
 */
export function useStackingEnabled() {
  const context = useConfigurationContextOptional();
  return context?.configuration?.ui?.stackingEnabled === true;
}
