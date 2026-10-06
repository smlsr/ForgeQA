import { act } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { Button } from "../../src/primitives/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "../../src/primitives/dialog";
import { PortalContainerProvider } from "../../src/primitives/portal-container";

interface ShadowMount {
  host: HTMLElement;
  shadow: ShadowRoot;
  portalRoot: HTMLElement;
  root: Root;
}

function mountInShadow(): ShadowMount {
  const host = document.createElement("div");
  host.id = "extension-host";
  document.body.append(host);
  const shadow = host.attachShadow({ mode: "open" });
  const appRoot = document.createElement("div");
  const portalRoot = document.createElement("div");
  portalRoot.id = "portal-root";
  shadow.append(appRoot, portalRoot);
  return { host, shadow, portalRoot, root: createRoot(appRoot) };
}

function DialogFixture({ container }: { container: HTMLElement | null }) {
  return (
    <PortalContainerProvider container={container}>
      <Dialog>
        <DialogTrigger render={<Button>Open settings</Button>} />
        <DialogContent closeLabel="Close">
          <DialogHeader>
            <DialogTitle>Settings</DialogTitle>
            <DialogDescription>Change retention.</DialogDescription>
          </DialogHeader>
          <input aria-label="Retention days" defaultValue="31" />
          <DialogFooter>
            <DialogClose render={<Button variant="outline">Cancel</Button>} />
            <Button>Save</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </PortalContainerProvider>
  );
}

let mounted: ShadowMount;

beforeEach(() => {
  mounted = mountInShadow();
});

afterEach(() => {
  act(() => mounted.root.unmount());
  mounted.host.remove();
});

describe("AC-2 Dialog in a shadow root with PortalContainerProvider", () => {
  it("AC-2 opened dialog content mounts inside the shadow root, not in document.body", async () => {
    const user = userEvent.setup();
    act(() => mounted.root.render(<DialogFixture container={mounted.portalRoot} />));

    const trigger = mounted.shadow.querySelector<HTMLButtonElement>("button");
    expect(trigger?.textContent).toBe("Open settings");
    await user.click(trigger!);

    const dialog = await waitForDom(() => mounted.shadow.querySelector('[role="dialog"]'));
    expect(mounted.portalRoot.contains(dialog)).toBe(true);
    expect(document.body.querySelector('[role="dialog"]')).toBeNull();
    expect(document.body.querySelector("[data-base-ui-portal]")).toBeNull();
  });

  it("AC-2 focus moves into the dialog and Tab keeps cycling inside the shadow root", async () => {
    const user = userEvent.setup();
    act(() => mounted.root.render(<DialogFixture container={mounted.portalRoot} />));
    await user.click(mounted.shadow.querySelector<HTMLButtonElement>("button")!);
    const dialog = (await waitForDom(() => mounted.shadow.querySelector<HTMLElement>('[role="dialog"]')))!;

    const seen = new Set<string>();
    const check = (label: string) => {
      const active = mounted.shadow.activeElement;
      expect(active, `${label}: focus is inside the shadow root`).not.toBeNull();
      expect(dialog.contains(active), `${label}: focus is inside the dialog (${active?.outerHTML.slice(0, 80)})`).toBe(true);
      expect(document.activeElement, `${label}: the document sees only the shadow host as focused`).toBe(mounted.host);
      seen.add(active?.getAttribute("aria-label") ?? active?.textContent ?? "");
    };
    check("on open");
    for (let step = 1; step <= 8; step += 1) {
      await tabInShadow(mounted.shadow, false);
      check(`Tab ${step}`);
    }
    for (let step = 1; step <= 4; step += 1) {
      await tabInShadow(mounted.shadow, true);
      check(`Shift+Tab ${step}`);
    }
    expect(seen.size).toBeGreaterThan(2);
  });

  it("AC-2 Escape closes the dialog and returns focus to the trigger inside the shadow root", async () => {
    const user = userEvent.setup();
    act(() => mounted.root.render(<DialogFixture container={mounted.portalRoot} />));
    const trigger = mounted.shadow.querySelector<HTMLButtonElement>("button")!;
    await user.click(trigger);
    await waitForDom(() => mounted.shadow.querySelector('[role="dialog"]'));
    await user.keyboard("{Escape}");
    await waitForDom(() => (mounted.shadow.querySelector('[role="dialog"]') === null ? true : null));
    expect(mounted.shadow.activeElement).toBe(trigger);
  });

  it("AC-2 without a provider the same dialog mounts in document.body", async () => {
    const user = userEvent.setup();
    act(() => mounted.root.render(<DialogFixture container={null} />));
    await user.click(mounted.shadow.querySelector<HTMLButtonElement>("button")!);
    await waitForDom(() => document.body.querySelector('[role="dialog"]'));
    expect(mounted.shadow.querySelector('[role="dialog"]')).toBeNull();
  });
});

async function waitForDom<T>(read: () => T | null): Promise<T> {
  const deadline = Date.now() + 3000;
  for (;;) {
    const value = read();
    if (value) return value;
    if (Date.now() > deadline) throw new Error("timed out waiting for the DOM");
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 20));
    });
  }
}

const TABBABLE = 'a[href], button:not([disabled]), input:not([disabled]), select, textarea, [tabindex]:not([tabindex="-1"])';

/**
 * Moves focus the way the browser's Tab key does inside one shadow tree: to the next tabbable node in
 * document order, wrapping at the ends. user-event's tab() only walks the light DOM, so it cannot be used here.
 */
async function tabInShadow(shadow: ShadowRoot, backwards: boolean): Promise<void> {
  const order = Array.from(shadow.querySelectorAll<HTMLElement>(TABBABLE)).filter((node) => !node.hidden);
  const current = order.findIndex((node) => node === shadow.activeElement);
  const next = backwards ? (current <= 0 ? order.length - 1 : current - 1) : (current + 1) % order.length;
  await act(async () => {
    order[next]?.focus();
    await new Promise((resolve) => setTimeout(resolve, 20));
  });
}
