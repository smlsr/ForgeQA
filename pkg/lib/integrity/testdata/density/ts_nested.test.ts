describe("outer", () => {
  describe("inner", () => {
    it("handles strings", () => {
      const text = "expect(1).toBe(2)"; // expect(3) in a comment
      const tpl = `assert(${text})`;
      assert.equal(text.length, 17);
    });
    it("is an expression body", () => expect(1 + 1).toBe(2));
  });
});
