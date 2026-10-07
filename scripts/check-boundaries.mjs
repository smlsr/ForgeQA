#!/usr/bin/env node
// Second boundary check (FORGEQA/spec/FRONTEND.md section 4): the package.json
// dependency graph must obey the same rules ESLint enforces on imports.
// The rule table is tooling/eslint/src/boundary-rules.json.
//
//   node scripts/check-boundaries.mjs [--root <workspace dir>]
//
// Exit 0 when the graph is clean, 1 on a violation, 2 on a usage or layout error.
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join, relative, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";

const SECTIONS = ["dependencies", "peerDependencies", "optionalDependencies", "devDependencies"];

const here = dirname(fileURLToPath(import.meta.url));
const rules = JSON.parse(
  readFileSync(join(here, "..", "tooling", "eslint", "src", "boundary-rules.json"), "utf8"),
);

function parseArgs(argv) {
  const args = { root: resolve(here, "..") };
  for (let i = 0; i < argv.length; i += 1) {
    if (argv[i] === "--root" && argv[i + 1]) {
      args.root = resolve(argv[i + 1]);
      i += 1;
    } else {
      throw new Error(`unknown argument: ${argv[i]}`);
    }
  }
  return args;
}

/** Reads the `packages:` list of pnpm-workspace.yaml (plain "- glob" items). */
function workspaceGlobs(root) {
  const file = join(root, "pnpm-workspace.yaml");
  if (!existsSync(file)) throw new Error(`${file} not found`);
  const globs = [];
  let inPackages = false;
  for (const line of readFileSync(file, "utf8").split(/\r?\n/)) {
    if (/^packages:\s*$/.test(line)) {
      inPackages = true;
    } else if (inPackages) {
      const item = /^\s+-\s+["']?([^"'#\s]+)["']?\s*(#.*)?$/.exec(line);
      if (item) globs.push(item[1]);
      else if (/^\S/.test(line)) inPackages = false;
    }
  }
  return globs;
}

function isDir(path) {
  return existsSync(path) && statSync(path).isDirectory();
}

/** Expands "dir/*" and plain "dir" globs to package directories. */
function expand(root, glob) {
  if (glob.endsWith("/*")) {
    const parent = join(root, glob.slice(0, -2));
    if (!isDir(parent)) return [];
    return readdirSync(parent)
      .map((name) => join(parent, name))
      .filter((dir) => isDir(dir) && existsSync(join(dir, "package.json")));
  }
  const dir = join(root, glob);
  return existsSync(join(dir, "package.json")) ? [dir] : [];
}

function globToRegExp(glob) {
  const escaped = glob.replace(/[.+^${}()|[\]\\]/g, "\\$&").replace(/\*/g, "[^/]+");
  return new RegExp(`^${escaped}$`);
}

const typeMatchers = Object.entries(rules.elements).map(([type, rule]) => ({
  type,
  regexp: globToRegExp(rule.pattern),
}));

function typeOf(relDir) {
  return typeMatchers.find((m) => m.regexp.test(relDir))?.type;
}

function loadPackages(root) {
  const seen = new Set();
  const packages = [];
  for (const glob of workspaceGlobs(root)) {
    for (const dir of expand(root, glob)) {
      if (seen.has(dir)) continue;
      seen.add(dir);
      const relDir = relative(root, dir).split(sep).join("/");
      const manifestPath = `${relDir}/package.json`;
      const manifest = JSON.parse(readFileSync(join(dir, "package.json"), "utf8"));
      packages.push({ relDir, manifestPath, manifest, type: typeOf(relDir) });
    }
  }
  return packages;
}

function ruleText(type) {
  const allowed = rules.elements[type].allow;
  return allowed.length === 0 ? `${type} → nothing internal` : `${type} → ${allowed.join(", ")} only`;
}

function check(packages) {
  const errors = [];
  const byName = new Map(packages.map((pkg) => [pkg.manifest.name, pkg]));
  for (const pkg of packages) {
    if (!pkg.type) {
      errors.push(
        `${pkg.manifestPath}: ${pkg.manifest.name} is in no known element folder (apps/web/*, packages/{${Object.entries(rules.elements).filter(([, r]) => r.package).map(([t]) => t).join(",")}}, services/*, tooling/*)`,
      );
      continue;
    }
    for (const section of SECTIONS) {
      for (const name of Object.keys(pkg.manifest[section] ?? {})) {
        const target = byName.get(name);
        if (!target || target.type === undefined) continue;
        const dev = section === "devDependencies";
        const allowed =
          target.relDir === pkg.relDir ||
          rules.elements[pkg.type].allow.includes(target.type) ||
          (dev && rules.devDependencyTypes.includes(target.type));
        if (!allowed) {
          errors.push(
            `${pkg.manifestPath}: ${ruleText(pkg.type)}, but ${section} declares ${name} (${target.type})`,
          );
        }
      }
    }
  }
  return errors;
}

try {
  const { root } = parseArgs(process.argv.slice(2));
  const packages = loadPackages(root);
  const errors = check(packages);
  if (errors.length > 0) {
    for (const error of errors) console.error(`boundary violation: ${error}`);
    process.exit(1);
  }
  console.log(`check-boundaries: ${packages.length} packages, no boundary violations`);
} catch (error) {
  console.error(`check-boundaries: ${error.message}`);
  process.exit(2);
}
