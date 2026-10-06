import { describe, expect, it } from "vitest";

describe("orders", () => {
  it("places an order", () => {
    const order = place(1);
    expect(order.id).toBe(1);
    expect(order.total).toBeGreaterThan(0);
  });

  it("rejects a negative quantity", async () => {
    await expect(place(-1)).rejects.toThrow();
  });
});
