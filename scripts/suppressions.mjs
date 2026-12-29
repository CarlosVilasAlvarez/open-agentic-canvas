//
// Finds lint, type and dead code suppressions in Go and TypeScript/JavaScript sources. Pure
// functions, no I/O: scripts/check-suppressions.mjs feeds them the files.
//
// A suppression is a comment directive (`//nolint`, `eslint-disable`, `@ts-ignore`, a tag that
// hides an export from knip, ...) or an escape hatch in the syntax (an explicit `any`,
// `x as unknown as T`). Each one yields an entry `{ key, path, line, text }`, one per linter or
// rule; `key` names what is silenced.

import tseslint from 'typescript-eslint';

const GO_EXTENSIONS = new Set(['.go']);
const JS_EXTENSIONS = new Set(['.ts', '.tsx', '.mts', '.cts', '.js', '.jsx', '.mjs', '.cjs']);
const NON_JSX_EXTENSIONS = new Set(['.ts', '.mts', '.cts']);

/** A source file could not be parsed, so its suppressions are unknown. */
export class SuppressionParseError extends Error {
  constructor(path, cause) {
    super(`${path}: cannot parse (${cause instanceof Error ? cause.message : String(cause)})`, {
      cause,
    });
    this.name = 'SuppressionParseError';
  }
}

/** Returns every suppression found in `source`; unsupported extensions yield none. */
export function findSuppressions(path, source) {
  const extension = path.slice(path.lastIndexOf('.'));
  const lines = source.split('\n');
  const entry = (key, line) => ({ key, path, line, text: lines[line - 1].trim() });
  if (GO_EXTENSIONS.has(extension)) {
    return findGoSuppressions(source).map(({ key, line }) => entry(key, line));
  }
  if (JS_EXTENSIONS.has(extension)) {
    return findScriptSuppressions(path, source, extension).map(({ key, line }) => entry(key, line));
  }
  return [];
}

// Consumes strings, raw strings, rune literals and comments in source order, so directive
// text inside a literal is skipped. Group 1 is a line comment body, group 2 a block comment body.
const GO_TOKENS =
  /"(?:[^"\\\n]|\\.)*"|`[^`]*`|'(?:\\.[^'\n]*|[^'\\\n])'|\/\/([^\n]*)|\/\*([\s\S]*?)\*\//g;

// As lenient as golangci-lint: extra slashes and spaces around the linter names are accepted.
const GO_NOLINT = /^[\s/]*nolint(?=[\s:]|$)(?::([^/]*))?/;
const GO_LINT_IGNORE = /^lint:(ignore|file-ignore)\s+(\S+)/;
const GO_NOSEC = /^\s*#nosec(?!\w)((?:\s+G\d+)*)/;
const GO_REVIVE = /^\s*revive:(disable(?:-next-line|-line)?)(?![\w-])(?::(\S+))?/;

function findGoSuppressions(source) {
  const found = [];
  let line = 1;
  let scanned = 0;
  for (const token of source.matchAll(GO_TOKENS)) {
    line += countNewlines(source.slice(scanned, token.index));
    scanned = token.index;
    const keys = token[1] !== undefined ? goLineDirectives(token[1]) : goNosec(token[2] ?? '');
    found.push(...keys.map((key) => ({ key, line })));
  }
  return found;
}

function goLineDirectives(body) {
  return [...goNolint(body), ...goLintIgnore(body), ...goNosec(body), ...goRevive(body)];
}

function goNolint(body) {
  const match = GO_NOLINT.exec(body);
  if (match === null) {
    return [];
  }
  const linters = splitList(match[1] ?? '', ',');
  if (linters.length === 0 || linters.includes('all')) {
    return ['nolint (all linters)'];
  }
  return linters.map((linter) => `nolint:${linter}`);
}

function goLintIgnore(body) {
  const match = GO_LINT_IGNORE.exec(body);
  return match === null ? [] : splitList(match[2], ',').map((check) => `lint:${match[1]} ${check}`);
}

function goNosec(body) {
  const match = GO_NOSEC.exec(body);
  if (match === null) {
    return [];
  }
  const rules = splitList(match[1], /\s+/);
  return rules.length === 0 ? ['nosec (all rules)'] : rules.map((rule) => `nosec ${rule}`);
}

function goRevive(body) {
  const match = GO_REVIVE.exec(body);
  if (match === null) {
    return [];
  }
  const rules = splitList(match[2] ?? '', ',');
  return rules.length === 0
    ? [`revive:${match[1]} (all rules)`]
    : rules.map((rule) => `revive:${match[1]} ${rule}`);
}

const ESLINT_DIRECTIVE = /^(eslint(?:-env|-enable|-disable(?:(?:-next)?-line)?)?)(?:\s|$)/;
// As lenient as tsc: in a block comment the directive may be on a later line, and any suffix
// (`@ts-ignored`) still silences the error.
const TS_DIRECTIVE = /^[\s/*]*@(ts-ignore|ts-expect-error|ts-nocheck)/m;
// knip never reports an export with one of these tags, wherever the tag is in the comment.
const KNIP_TAG = /@(?:public|internal|beta|alias)(?!\w)/g;
const RULE_CONFIG =
  /("[^"]*"|'[^']*'|[^\s:,]+)\s*:\s*(\[\s*(?:"[^"]*"|'[^']*'|[^\s,\]]+)|"[^"]*"|'[^']*'|[^\s,]+)/g;

function findScriptSuppressions(path, source, extension) {
  let parsed;
  try {
    parsed = tseslint.parser.parseForESLint(source, {
      filePath: path,
      comment: true,
      loc: true,
      range: true,
      sourceType: 'module',
      ecmaFeatures: { jsx: !NON_JSX_EXTENSIONS.has(extension) },
    });
  } catch (error) {
    throw new SuppressionParseError(path, error);
  }
  const found = parsed.ast.comments.flatMap((comment) => {
    const line = comment.loc.start.line;
    const keys = [...eslintDirectives(comment), ...tsDirectives(comment), ...knipTags(comment)];
    return keys.map((key) => ({ key, line }));
  });
  walk(parsed.ast, parsed.visitorKeys, (node) => {
    const line = node.loc.start.line;
    if (node.type === 'TSAnyKeyword') {
      found.push({ key: 'any', line });
    } else if (isAssertion(node) && isAssertion(node.expression)) {
      const inner = node.expression.typeAnnotation;
      if (inner?.type === 'TSUnknownKeyword') {
        found.push({ key: 'as unknown as', line });
      }
    }
  });
  return found;
}

function isAssertion(node) {
  return node.type === 'TSAsExpression' || node.type === 'TSTypeAssertion';
}

function walk(node, visitorKeys, visit) {
  visit(node);
  for (const key of visitorKeys[node.type] ?? []) {
    for (const child of [node[key]].flat()) {
      if (typeof child?.type === 'string') {
        walk(child, visitorKeys, visit);
      }
    }
  }
}

function tsDirectives(comment) {
  const match = TS_DIRECTIVE.exec(comment.value);
  return match === null ? [] : [`@${match[1]}`];
}

function knipTags(comment) {
  return [...new Set(comment.value.match(KNIP_TAG) ?? [])];
}

/** Mirrors how ESLint reads `eslint-disable*` comments and `/* eslint rule: "off" *\/` config. */
function eslintDirectives(comment) {
  const directive = comment.value.split(/\s-{2,}\s/)[0].trim();
  const match = ESLINT_DIRECTIVE.exec(directive);
  if (match === null) {
    return [];
  }
  const [kind, rest] = [match[1], directive.slice(match[1].length)];
  const isLine = comment.type === 'Line';
  const singleLine = comment.loc.start.line === comment.loc.end.line;
  if (kind === 'eslint-disable-next-line') {
    return disabledRules(kind, rest);
  }
  if (kind === 'eslint-disable-line') {
    return singleLine ? disabledRules(kind, rest) : [];
  }
  if (isLine) {
    return [];
  }
  if (kind === 'eslint-disable') {
    return disabledRules(kind, rest);
  }
  return kind === 'eslint' ? inlineOffRules(rest) : [];
}

function disabledRules(kind, list) {
  const rules = [
    ...new Set(splitList(list, ',').map((rule) => rule.replace(/^(["']?)(.*)\1$/s, '$2'))),
  ].filter((rule) => rule !== '');
  return rules.length === 0 ? [`${kind} (all rules)`] : rules.map((rule) => `${kind} ${rule}`);
}

function inlineOffRules(config) {
  const keys = [];
  for (const [, rawName, rawValue] of config.matchAll(RULE_CONFIG)) {
    const value = rawValue.replace(/^\[\s*/, '').replace(/^(["']?)(.*)\1$/, '$2');
    if (value === 'off' || value === '0') {
      keys.push(`eslint inline off ${rawName.replace(/^(["']?)(.*)\1$/, '$2')}`);
    }
  }
  return keys;
}

function splitList(text, separator) {
  return text
    .split(separator)
    .map((item) => item.trim())
    .filter((item) => item !== '');
}

function countNewlines(text) {
  return text.split('\n').length - 1;
}
