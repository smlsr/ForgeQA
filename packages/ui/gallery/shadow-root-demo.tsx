import { useState } from "react";
import { createPortal } from "react-dom";
import { Button } from "../src/primitives/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "../src/primitives/dialog";
import { PortalContainerProvider } from "../src/primitives/portal-container";

/** Copies the document's compiled styles into a shadow root, the way an extension content script would. */
function adoptDocumentStyles(shadow: ShadowRoot): void {
  const sheets = Array.from(document.styleSheets).flatMap((sheet) => {
    try {
      const copy = new CSSStyleSheet();
      copy.replaceSync(Array.from(sheet.cssRules, (rule) => rule.cssText).join("\n"));
      return [copy];
    } catch {
      return [];
    }
  });
  shadow.adoptedStyleSheets = sheets;
}

/** A host element with a shadow root; the dialog below mounts inside it. */
export function ShadowRootDemo() {
  const [parts, setParts] = useState<{ mount: HTMLElement; portal: HTMLElement } | null>(null);

  const attach = (host: HTMLElement | null) => {
    if (!host) return;
    const shadow = host.shadowRoot ?? host.attachShadow({ mode: "open" });
    adoptDocumentStyles(shadow);
    shadow.replaceChildren();
    host.classList.toggle("dark", document.documentElement.classList.contains("dark"));
    const mount = document.createElement("div");
    const portal = document.createElement("div");
    portal.dataset["shadowPortal"] = "";
    shadow.append(mount, portal);
    setParts({ mount, portal });
  };

  return (
    <div>
      <div ref={attach} data-testid="shadow-host" />
      {parts
        ? createPortal(
            <PortalContainerProvider container={parts.portal}>
              <Dialog>
                <DialogTrigger render={<Button variant="outline">Open dialog in shadow root</Button>} />
                <DialogContent closeLabel="Close">
                  <DialogHeader>
                    <DialogTitle>Settings</DialogTitle>
                    <DialogDescription>This dialog is mounted inside a shadow root.</DialogDescription>
                  </DialogHeader>
                  <input aria-label="Retention days" defaultValue="31" className="h-8 rounded-md border border-control bg-card px-2.5" />
                  <DialogFooter>
                    <DialogClose render={<Button variant="outline">Cancel</Button>} />
                    <Button>Save</Button>
                  </DialogFooter>
                </DialogContent>
              </Dialog>
            </PortalContainerProvider>,
            parts.mount,
          )
        : null}
    </div>
  );
}
