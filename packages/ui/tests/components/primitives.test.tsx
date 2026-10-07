import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { Button, buttonVariants } from "../../src/primitives/button";
import { Checkbox } from "../../src/primitives/checkbox";
import { Dialog, DialogContent, DialogDescription, DialogTitle, DialogTrigger } from "../../src/primitives/dialog";
import { Drawer, DrawerContent, DrawerDescription, DrawerTitle, DrawerTrigger } from "../../src/primitives/drawer";
import { ControlLabel } from "../../src/primitives/label";
import { Menu, MenuContent, MenuItem, MenuTrigger } from "../../src/primitives/menu";
import { Popover, PopoverContent, PopoverTrigger } from "../../src/primitives/popover";
import { Radio, RadioGroup } from "../../src/primitives/radio";
import { Select, SelectContent, SelectItem, SelectTrigger } from "../../src/primitives/select";
import { Switch } from "../../src/primitives/switch";
import { TabsContent, Tabs, TabsList, TabsTrigger } from "../../src/primitives/tabs";
import { ToastProvider, useToast } from "../../src/primitives/toast";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "../../src/primitives/tooltip";
import { PortalContainerProvider } from "../../src/primitives/portal-container";
import { cn, withClass } from "../../src/lib/cn";

describe("lib/cn", () => {
  it("merges conflicting Tailwind classes and keeps the last", () => {
    expect(cn("px-2 py-1", "px-4")).toBe("py-1 px-4");
  });

  it("withClass merges a base into a class string or a state function", () => {
    expect(withClass("a", "b")).toBe("a b");
    const merged = withClass<{ on: boolean }>("a", (state) => (state.on ? "on" : "off"));
    expect(typeof merged === "function" && merged({ on: true })).toBe("a on");
  });
});

describe("Button", () => {
  it("fires onClick and does not when disabled", async () => {
    const user = userEvent.setup();
    const onClick = vi.fn();
    render(
      <>
        <Button onClick={onClick}>Save</Button>
        <Button disabled onClick={onClick}>
          Locked
        </Button>
      </>,
    );
    await user.click(screen.getByRole("button", { name: "Save" }));
    await user.click(screen.getByRole("button", { name: "Locked" }));
    expect(onClick).toHaveBeenCalledOnce();
  });

  it("variants change the classes", () => {
    expect(buttonVariants({ variant: "destructive" })).toContain("text-fail");
    expect(buttonVariants({ variant: "default" })).toContain("bg-primary");
  });
});

describe("selection controls", () => {
  it("Checkbox toggles and is named by ControlLabel", async () => {
    const user = userEvent.setup();
    const onCheckedChange = vi.fn();
    render(
      <ControlLabel>
        <Checkbox onCheckedChange={onCheckedChange} /> Nightly
      </ControlLabel>,
    );
    const box = screen.getByRole("checkbox", { name: "Nightly" });
    expect(box).toHaveAttribute("aria-checked", "false");
    await user.click(box);
    expect(box).toHaveAttribute("aria-checked", "true");
    expect(onCheckedChange).toHaveBeenCalledWith(true, expect.anything());
  });

  it("Switch toggles by keyboard", async () => {
    const user = userEvent.setup();
    render(
      <ControlLabel>
        <Switch /> Voice
      </ControlLabel>,
    );
    const toggle = screen.getByRole("switch", { name: "Voice" });
    toggle.focus();
    await user.keyboard(" ");
    expect(toggle).toHaveAttribute("aria-checked", "true");
  });

  it("RadioGroup selects one value at a time", async () => {
    const user = userEvent.setup();
    const onValueChange = vi.fn();
    render(
      <RadioGroup defaultValue="qa" aria-label="Role" onValueChange={onValueChange}>
        <ControlLabel>
          <Radio value="qa" /> qa
        </ControlLabel>
        <ControlLabel>
          <Radio value="admin" /> admin
        </ControlLabel>
      </RadioGroup>,
    );
    expect(screen.getByRole("radio", { name: "qa" })).toBeChecked();
    await user.click(screen.getByRole("radio", { name: "admin" }));
    expect(screen.getByRole("radio", { name: "admin" })).toBeChecked();
    expect(onValueChange.mock.calls[0]?.[0]).toBe("admin");
  });

  it("Select opens a listbox, picks an option and shows its label", async () => {
    const user = userEvent.setup();
    const onValueChange = vi.fn();
    render(
      <Select defaultValue="local" onValueChange={onValueChange}>
        <SelectTrigger aria-label="Environment" renderValue={(value) => `env:${String(value)}`} />
        <SelectContent>
          <SelectItem value="local">local</SelectItem>
          <SelectItem value="stage">stage</SelectItem>
        </SelectContent>
      </Select>,
    );
    const trigger = screen.getByRole("combobox", { name: "Environment" });
    expect(trigger).toHaveTextContent("env:local");
    await user.click(trigger);
    await user.click(await screen.findByRole("option", { name: "stage" }));
    expect(onValueChange.mock.calls[0]?.[0]).toBe("stage");
    await waitFor(() => expect(trigger).toHaveTextContent("env:stage"));
  });

  it("Select shows the placeholder when nothing is chosen", () => {
    render(
      <Select>
        <SelectTrigger aria-label="Environment" placeholder="Choose" />
        <SelectContent>
          <SelectItem value="a">a</SelectItem>
        </SelectContent>
      </Select>,
    );
    expect(screen.getByRole("combobox", { name: "Environment" })).toHaveTextContent("Choose");
  });
});

describe("overlays", () => {
  it("Dialog opens from its trigger, names itself, and Escape closes it", async () => {
    const user = userEvent.setup();
    render(
      <Dialog>
        <DialogTrigger render={<Button>Open</Button>} />
        <DialogContent closeLabel="Close">
          <DialogTitle>Retire</DialogTitle>
          <DialogDescription>Sure?</DialogDescription>
        </DialogContent>
      </Dialog>,
    );
    await user.click(screen.getByRole("button", { name: "Open" }));
    const dialog = await screen.findByRole("dialog", { name: "Retire" });
    expect(dialog).toHaveAccessibleDescription("Sure?");
    expect(within(dialog).getByRole("button", { name: "Close" })).toBeInTheDocument();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("Dialog renders no close button when no label is given", async () => {
    const user = userEvent.setup();
    render(
      <Dialog>
        <DialogTrigger render={<Button>Open</Button>} />
        <DialogContent>
          <DialogTitle>T</DialogTitle>
        </DialogContent>
      </Dialog>,
    );
    await user.click(screen.getByRole("button", { name: "Open" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).queryByRole("button")).toBeNull();
  });

  it("Drawer docks to the requested edge", async () => {
    const user = userEvent.setup();
    render(
      <Drawer>
        <DrawerTrigger render={<Button>Open</Button>} />
        <DrawerContent side="left">
          <DrawerTitle>Provenance</DrawerTitle>
          <DrawerDescription>d</DrawerDescription>
        </DrawerContent>
      </Drawer>,
    );
    await user.click(screen.getByRole("button", { name: "Open" }));
    expect((await screen.findByRole("dialog", { name: "Provenance" })).className).toContain("left-0");
  });

  it("Popover, Menu and Tooltip open and close", async () => {
    const user = userEvent.setup();
    const onClick = vi.fn();
    render(
      <TooltipProvider>
        <Popover>
          <PopoverTrigger render={<Button>Pop</Button>} />
          <PopoverContent>Popover body</PopoverContent>
        </Popover>
        <Menu>
          <MenuTrigger render={<Button>Actions</Button>} />
          <MenuContent>
            <MenuItem onClick={onClick}>Retest</MenuItem>
          </MenuContent>
        </Menu>
        <Tooltip>
          <TooltipTrigger render={<Button>Hint</Button>} />
          <TooltipContent>Hint text</TooltipContent>
        </Tooltip>
      </TooltipProvider>,
    );
    await user.click(screen.getByRole("button", { name: "Pop" }));
    expect(await screen.findByText("Popover body")).toBeVisible();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByText("Popover body")).toBeNull());

    await user.click(screen.getByRole("button", { name: "Actions" }));
    await user.click(await screen.findByRole("menuitem", { name: "Retest" }));
    expect(onClick).toHaveBeenCalledOnce();

    await user.hover(screen.getByRole("button", { name: "Hint" }));
    expect(await screen.findByText("Hint text")).toBeInTheDocument();
  });

  it("every overlay mounts in the supplied container instead of document.body", async () => {
    const user = userEvent.setup();
    const container = document.createElement("div");
    container.id = "supplied";
    document.body.append(container);
    render(
      <PortalContainerProvider container={container}>
        <Popover>
          <PopoverTrigger render={<Button>Pop</Button>} />
          <PopoverContent>Popover body</PopoverContent>
        </Popover>
        <Menu>
          <MenuTrigger render={<Button>Actions</Button>} />
          <MenuContent>
            <MenuItem>Retest</MenuItem>
          </MenuContent>
        </Menu>
        <Select defaultValue="a">
          <SelectTrigger aria-label="Pick" />
          <SelectContent>
            <SelectItem value="a">alpha</SelectItem>
          </SelectContent>
        </Select>
      </PortalContainerProvider>,
    );
    await user.click(screen.getByRole("button", { name: "Pop" }));
    expect(container.contains(await screen.findByText("Popover body"))).toBe(true);
    await user.keyboard("{Escape}");
    await user.click(screen.getByRole("button", { name: "Actions" }));
    expect(container.contains(await screen.findByRole("menuitem", { name: "Retest" }))).toBe(true);
    await user.keyboard("{Escape}");
    await user.click(screen.getByRole("combobox", { name: "Pick" }));
    expect(container.contains(await screen.findByRole("option", { name: "alpha" }))).toBe(true);
    container.remove();
  });

  it("Toast shows the message, is dismissible and mounts in the supplied container", async () => {
    const user = userEvent.setup();
    const container = document.createElement("div");
    document.body.append(container);
    function Trigger() {
      const toast = useToast();
      return <Button onClick={() => toast.add({ title: "Saved", description: "Retention is 31 days.", timeout: 0 })}>Notify</Button>;
    }
    render(
      <PortalContainerProvider container={container}>
        <ToastProvider closeLabel="Dismiss">
          <Trigger />
        </ToastProvider>
      </PortalContainerProvider>,
    );
    await user.click(screen.getByRole("button", { name: "Notify" }));
    const title = await screen.findByText("Saved");
    expect(container.contains(title)).toBe(true);
    expect(screen.getByText("Retention is 31 days.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Dismiss" }));
    await waitFor(() => expect(screen.queryByText("Saved")).toBeNull());
    container.remove();
  });
});

describe("Tabs", () => {
  it("shows the panel of the selected tab; arrows move focus and Enter selects", async () => {
    const user = userEvent.setup();
    render(
      <Tabs defaultValue="a">
        <TabsList aria-label="Sections">
          <TabsTrigger value="a">A</TabsTrigger>
          <TabsTrigger value="b">B</TabsTrigger>
        </TabsList>
        <TabsContent value="a">panel a</TabsContent>
        <TabsContent value="b">panel b</TabsContent>
      </Tabs>,
    );
    expect(screen.getByRole("tabpanel")).toHaveTextContent("panel a");
    screen.getByRole("tab", { name: "A" }).focus();
    await user.keyboard("{ArrowRight}");
    expect(screen.getByRole("tab", { name: "B" })).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(screen.getByRole("tab", { name: "B" })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("tabpanel")).toHaveTextContent("panel b");
  });
});
