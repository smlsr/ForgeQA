import type { Rule } from "eslint";

const DEPENDENCY_SECTIONS = new Set([
  "dependencies",
  "devDependencies",
  "peerDependencies",
  "optionalDependencies",
]);

/** A spec is allowed when pnpm resolves it from the catalog or the workspace. */
export function isAllowedSpec(spec: string): boolean {
  return spec.startsWith("catalog:") || spec.startsWith("workspace:");
}

interface JsonNode {
  type: string;
  loc: Rule.Node["loc"];
  name?: { value: string };
  value?: JsonNode & { value?: unknown };
  members?: JsonNode[];
  body?: JsonNode;
}

const catalogOnlyRule: Rule.RuleModule = {
  meta: {
    type: "problem",
    docs: {
      description:
        "Third-party versions are declared once in the pnpm-workspace.yaml catalog; packages use catalog:",
    },
    schema: [],
    messages: {
      direct:
        '"{{name}}": "{{spec}}" in {{section}} is not allowed: declare third-party versions in pnpm-workspace.yaml catalog and use "catalog:".',
    },
  },
  create(context) {
    return {
      Document(node: unknown) {
        const root = (node as JsonNode).body;
        if (root?.type !== "Object") return;
        for (const section of root.members ?? []) {
          const sectionName = section.name?.value;
          if (!sectionName || !DEPENDENCY_SECTIONS.has(sectionName)) continue;
          if (section.value?.type !== "Object") continue;
          for (const dep of section.value.members ?? []) {
            const value = dep.value;
            if (value?.type !== "String" || typeof value.value !== "string") continue;
            if (isAllowedSpec(value.value)) continue;
            context.report({
              loc: dep.loc!,
              messageId: "direct",
              data: { name: dep.name?.value ?? "", spec: value.value, section: sectionName },
            });
          }
        }
      },
    } as Rule.RuleListener;
  },
};

export const catalogOnlyPlugin = {
  meta: { name: "forge-qa" },
  rules: { "catalog-only": catalogOnlyRule },
};
