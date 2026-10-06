import { createContext, useContext, type ReactNode } from "react";

export type PortalContainer = HTMLElement | ShadowRoot | null;

const PortalContainerContext = createContext<PortalContainer>(null);

export interface PortalContainerProviderProps {
  /** Where dialogs, menus, popovers, tooltips and toasts mount. `null` falls back to document.body. */
  container: PortalContainer;
  children: ReactNode;
}

/**
 * Points every floating primitive at a supplied container, so the same components render inside a
 * shadow root (an extension, the Forge Console mount) with focus and styles kept inside it.
 */
export function PortalContainerProvider({ container, children }: PortalContainerProviderProps) {
  return <PortalContainerContext value={container}>{children}</PortalContainerContext>;
}

export function usePortalContainer(): PortalContainer {
  return useContext(PortalContainerContext);
}

/** Props for a Base UI Portal part: the supplied container, or nothing so the part falls back to document.body. */
export function usePortalProps(): { container?: HTMLElement | ShadowRoot } {
  const container = useContext(PortalContainerContext);
  return container ? { container } : {};
}
