test.describe("parser", () => {
  test("matches quotes", async ({ page }) => {
    const re = /["']+/g;
    const half = 10 / 2;
    expect(re.test("'")).toBe(true);
    expect(half).toBe(5);
    expect.soft(half).toBeGreaterThan(1);
  });

  test.each([[1, 2], [2, 3]])("adds %i", (a, b) => {
    expect(a + 1).toBe(b);
  });
});
