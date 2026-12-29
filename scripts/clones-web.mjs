//
// Returns the tokens of the functions of a TypeScript file: the input of scripts/clones.mjs, in
// the same shape that cmd/tokens prints for Go. It leaves out what repeats without being
// a copy: comments, separators, functions that only delegate, and plain fields of literals.

import ts from 'typescript';

import { topLevelFunctions } from './complexity-web.mjs';

const SEPARATORS = new Set([ts.SyntaxKind.CommaToken, ts.SyntaxKind.SemicolonToken]);
const CONSTANTS = new Set([
  ts.SyntaxKind.NullKeyword,
  ts.SyntaxKind.TrueKeyword,
  ts.SyntaxKind.FalseKeyword,
]);
const TEMPLATES = new Set([
  ts.SyntaxKind.NoSubstitutionTemplateLiteral,
  ts.SyntaxKind.TemplateHead,
  ts.SyntaxKind.TemplateMiddle,
  ts.SyntaxKind.TemplateTail,
]);
const WORDS = /\w+|[^\s\w]/g;

/** Returns `{ path, functions: [{ name, tokens: [{ shape, name, line }] }] }`. */
export function tokenize(path, source) {
  const file = ts.createSourceFile(path, source, ts.ScriptTarget.Latest, true);
  return {
    path,
    functions: topLevelFunctions(file, path)
      .filter(({ node }) => !onlyDelegates(node.body))
      .map(({ name, node }) => ({ name, tokens: tokensOf(node, file) })),
  };
}

function tokensOf(node, file) {
  if (ts.isJSDoc(node) || SEPARATORS.has(node.kind) || isPlainField(node)) {
    return [];
  }
  const children = node.getChildren(file);
  if (children.length > 0) {
    return children.flatMap((child) => tokensOf(child, file));
  }
  const text = node.getText(file);
  const line = file.getLineAndCharacterOfPosition(node.getStart(file)).line + 1;
  if (ts.isIdentifier(node)) {
    return [{ shape: 'name', name: text, line }];
  }
  if (TEMPLATES.has(node.kind)) {
    return text.match(WORDS).map((shape) => ({ shape, line }));
  }
  if (ts.isLiteralExpression(node) || ts.isJsxText(node)) {
    return text.trim() === '' ? [] : [{ shape: 'literal', line }];
  }
  return text === '' ? [] : [{ shape: text, line }];
}

/** A body that is empty or a single call or result already reuses; markup is content of its own. */
function onlyDelegates(body) {
  if (!ts.isBlock(body)) {
    return !hasOwnContent(body);
  }
  const [only, ...rest] = body.statements;
  if (only === undefined) {
    return true;
  }
  const isCallOrResult = ts.isReturnStatement(only) || ts.isExpressionStatement(only);
  return rest.length === 0 && isCallOrResult && !hasOwnContent(only);
}

function hasOwnContent(node) {
  return (
    ts.isFunctionLike(node) ||
    ts.isJsxElement(node) ||
    ts.isJsxSelfClosingElement(node) ||
    ts.isJsxFragment(node) ||
    ts.forEachChild(node, hasOwnContent) === true
  );
}

/** A `field: value` pair that only carries a value over: data, not logic. */
function isPlainField(node) {
  return (
    ts.isShorthandPropertyAssignment(node) ||
    (ts.isPropertyAssignment(node) && isPlain(node.initializer))
  );
}

function isPlain(expression) {
  return (
    ts.isIdentifier(expression) ||
    ts.isLiteralExpression(expression) ||
    CONSTANTS.has(expression.kind) ||
    (ts.isPropertyAccessExpression(expression) && isPlain(expression.expression))
  );
}
