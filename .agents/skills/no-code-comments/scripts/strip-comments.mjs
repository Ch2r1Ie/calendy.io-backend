#!/usr/bin/env node
import { createRequire } from "node:module";
import { readFileSync, writeFileSync, readdirSync, statSync } from "node:fs";
import { join, extname, relative } from "node:path";

const require = createRequire(join(process.cwd(), "package.json"));
const ts = require("typescript");

const SCRIPT_EXTENSIONS = new Set([".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs"]);
const STYLE_EXTENSIONS = new Set([".css"]);
const SKIPPED_DIRS = new Set(["node_modules", ".next", ".git", ".claude", "public"]);
const KEPT_COMMENT = /^\s*(\/\/|\/\*)\s*(eslint-disable|eslint-enable|@ts-expect-error|@ts-ignore|@ts-nocheck|prettier-ignore|#__PURE__|@__PURE__|webpackChunkName)/;

const args = process.argv.slice(2);
const write = args.includes("--write");
const list = args.includes("--list");
const targets = args.filter((a) => !a.startsWith("--"));
if (!targets.length) {
  console.error("Usage: strip-comments.mjs [--list | --write] <file-or-dir>...");
  process.exit(2);
}

function walk(path, out) {
  const stat = statSync(path);
  if (stat.isDirectory()) {
    if (SKIPPED_DIRS.has(path.split("/").pop())) return;
    for (const entry of readdirSync(path)) walk(join(path, entry), out);
  } else if (SCRIPT_EXTENSIONS.has(extname(path)) || STYLE_EXTENSIONS.has(extname(path))) {
    out.push(path);
  }
}

function scriptCommentRanges(text, fileName) {
  const kind = fileName.endsWith(".tsx") || fileName.endsWith(".jsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS;
  const source = ts.createSourceFile(fileName, text, ts.ScriptTarget.Latest, true, kind);
  const ranges = new Map();
  const add = (list) => {
    for (const r of list ?? []) ranges.set(r.pos, r);
  };
  const emptyJsxExpressions = [];
  const visit = (node) => {
    if (node.kind !== ts.SyntaxKind.JsxText) {
      add(ts.getLeadingCommentRanges(text, node.pos));
      add(ts.getTrailingCommentRanges(text, node.end));
    }
    if (ts.isJsxExpression(node) && !node.expression) emptyJsxExpressions.push({ pos: node.getStart(source), end: node.end });
    for (const child of node.getChildren(source)) visit(child);
  };
  visit(source);
  add(ts.getLeadingCommentRanges(text, source.endOfFileToken.pos));
  const result = [...ranges.values()]
    .filter((r) => !KEPT_COMMENT.test(text.slice(r.pos, r.end)))
    .map((r) => ({ pos: r.pos, end: r.end }));
  for (const jsx of emptyJsxExpressions) {
    const inner = text.slice(jsx.pos + 1, jsx.end - 1).trim();
    if (inner.startsWith("/*") && inner.endsWith("*/")) {
      for (let i = result.length - 1; i >= 0; i--) if (result[i].pos >= jsx.pos && result[i].end <= jsx.end) result.splice(i, 1);
      result.push(jsx);
    }
  }
  return result;
}

function styleCommentRanges(text) {
  const ranges = [];
  const pattern = /"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\/\*[\s\S]*?\*\//g;
  for (const m of text.matchAll(pattern)) if (m[0].startsWith("/*")) ranges.push({ pos: m.index, end: m.index + m[0].length });
  return ranges;
}

function removeRanges(text, ranges) {
  let out = text;
  for (const { pos, end } of [...ranges].sort((a, b) => b.pos - a.pos)) {
    const lineStart = out.lastIndexOf("\n", pos - 1) + 1;
    const nextBreak = out.indexOf("\n", end);
    const lineEnd = nextBreak === -1 ? out.length : nextBreak;
    const before = out.slice(lineStart, pos);
    const after = out.slice(end, lineEnd);
    if (!before.trim() && !after.trim()) {
      out = out.slice(0, lineStart) + out.slice(nextBreak === -1 ? lineEnd : lineEnd + 1);
    } else if (!after.trim()) {
      out = out.slice(0, pos).replace(/[ \t]+$/, "") + out.slice(lineEnd);
    } else {
      out = out.slice(0, pos) + out.slice(end).replace(/^[ \t]+/, before.trim() ? " " : "");
    }
  }
  return out
    .replace(/(catch(?:\s*\([^)]*\))?\s*)\{\s*\n[ \t]*\}/g, "$1{}")
    .replace(/\n{3,}/g, "\n\n")
    .replace(/^\n+/, "");
}

const files = [];
for (const t of targets) walk(t, files);
let total = 0;
for (const file of files) {
  const text = readFileSync(file, "utf8");
  const ranges = STYLE_EXTENSIONS.has(extname(file)) ? styleCommentRanges(text) : scriptCommentRanges(text, file);
  if (!ranges.length) continue;
  total += ranges.length;
  const rel = relative(process.cwd(), file);
  if (list) {
    for (const r of [...ranges].sort((a, b) => a.pos - b.pos)) {
      const line = text.slice(0, r.pos).split("\n").length;
      console.log(`${rel}:${line}: ${text.slice(r.pos, r.end).replace(/\s+/g, " ").slice(0, 220)}`);
    }
  } else if (write) {
    writeFileSync(file, removeRanges(text, ranges));
    console.log(`stripped ${ranges.length} from ${rel}`);
  } else {
    console.log(`${rel}: ${ranges.length} comment(s)`);
  }
}
console.log(`${total} comment(s) in ${files.length} file(s) checked`);
process.exit(!write && total > 0 ? 1 : 0);
