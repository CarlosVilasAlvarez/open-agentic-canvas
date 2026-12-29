//
// Measures the cognitive complexity of the functions of a TypeScript program and the functions
// each one refers to: the facts scripts/complexity.mjs judges, in the same shape that
// cmd/complexity prints for Go.
//
// The complexity is SonarSource's: closures count in the function that contains them, one level
// deeper, so a function cannot hide logic in an inner one.

import ts from 'typescript';

const LOGICAL = new Set([ts.SyntaxKind.AmpersandAmpersandToken, ts.SyntaxKind.BarBarToken]);

/** Returns the facts of `files`, source files of `program`; `pathOf` names each file. */
export function measureProgram(program, files, pathOf) {
  const checker = program.getTypeChecker();
  const units = files.flatMap((file) => topLevelFunctions(file, pathOf(file)));
  const idOf = new Map();
  for (const unit of units) {
    const symbol = unit.nameNode && checker.getSymbolAtLocation(unit.nameNode);
    if (symbol) {
      idOf.set(symbol, unit.id);
    }
  }
  const resolve = (identifier) => idOf.get(symbolOf(checker, identifier));
  return {
    functions: units.map(({ node, ...unit }) => ({
      ...unit,
      nameNode: undefined,
      ...measureFunction(node, resolve),
      width: widthOf(checker, node, unit.name),
    })),
    outside: files.flatMap((file) =>
      referencesOutside(file, resolve).map((to) => ({ to, path: pathOf(file) })),
    ),
    dynamic: [],
  };
}

function symbolOf(checker, identifier) {
  const symbol = ts.isShorthandPropertyAssignment(identifier.parent)
    ? checker.getShorthandAssignmentValueSymbol(identifier.parent)
    : checker.getSymbolAtLocation(identifier);
  return symbol && symbol.flags & ts.SymbolFlags.Alias ? checker.getAliasedSymbol(symbol) : symbol;
}

/** The functions that are not inside another one. */
export function topLevelFunctions(file, path) {
  const found = [];
  const visit = (node) => {
    if (!isFunction(node)) {
      ts.forEachChild(node, visit);
      return;
    }
    const nameNode = nameOf(node);
    found.push({
      id: `${path}:${node.pos}`,
      name: nameNode?.getText(file) ?? '(anonymous)',
      path,
      line: file.getLineAndCharacterOfPosition(node.getStart(file)).line + 1,
      node,
      nameNode,
    });
  };
  visit(file);
  return found;
}

function isFunction(node) {
  return ts.isFunctionLike(node) && node.body !== undefined;
}

/** The name of a function, or of what it is assigned to: `const Row = memo(() => ...)` is Row. */
function nameOf(node) {
  if (node.name) {
    return node.name;
  }
  let parent = node.parent;
  while (ts.isCallExpression(parent) || ts.isParenthesizedExpression(parent)) {
    parent = parent.parent;
  }
  return ts.isVariableDeclaration(parent) ||
    ts.isPropertyDeclaration(parent) ||
    ts.isPropertyAssignment(parent)
    ? parent.name
    : undefined;
}

function referencesOutside(file, resolve) {
  const found = [];
  const visit = (node) => {
    if (isFunction(node) || isDeclarationOnly(node)) {
      return;
    }
    const to = ts.isIdentifier(node) && !isOwnName(node) ? resolve(node) : undefined;
    if (to !== undefined) {
      found.push(to);
    }
    ts.forEachChild(node, visit);
  };
  visit(file);
  return found;
}

function isOwnName(identifier) {
  return ts.isVariableDeclaration(identifier.parent) && identifier.parent.name === identifier;
}

/** Nodes that only name things: they neither run nor use a function. */
function isDeclarationOnly(node) {
  return (
    ts.isImportDeclaration(node) ||
    ts.isExportDeclaration(node) ||
    ts.isJsxClosingElement(node) ||
    (ts.isTypeNode(node) && !ts.isExpressionWithTypeArguments(node))
  );
}

/**
 * Returns `{ own, nestable, references }`, without the point for recursion: a reference to the
 * function itself gives it away. `resolve` maps an identifier to a function id.
 */
function measureFunction(root, resolve) {
  const result = { own: 0, nestable: 0, references: [] };

  const structure = (nesting) => {
    result.own += 1 + nesting;
    result.nestable += 1;
  };
  const walkAll = (nodes, nesting) => {
    for (const node of nodes) {
      if (node) {
        walk(node, nesting);
      }
    }
  };
  const branches = (node, nesting) => {
    walk(node.expression, nesting);
    walk(node.thenStatement, nesting + 1);
    if (!node.elseStatement) {
      return;
    }
    result.own += 1;
    if (ts.isIfStatement(node.elseStatement)) {
      branches(node.elseStatement, nesting);
    } else {
      walk(node.elseStatement, nesting + 1);
    }
  };
  // One for each run of the same operator: `a && b && c` is 1, `a && b || c` is 2.
  const logical = (node, nesting) => {
    let last;
    const flatten = (operand) => {
      if (!isLogical(operand)) {
        walk(operand, nesting);
        return;
      }
      flatten(operand.left);
      if (operand.operatorToken.kind !== last) {
        result.own += 1;
        last = operand.operatorToken.kind;
      }
      flatten(operand.right);
    };
    flatten(node);
  };
  const walk = (node, nesting) => {
    if (isDeclarationOnly(node)) {
      return;
    }
    const parts = structureParts(node);
    if (parts) {
      structure(nesting);
      walkAll(parts.header, nesting);
      walkAll(parts.body, nesting + 1);
    } else if (ts.isIfStatement(node)) {
      structure(nesting);
      branches(node, nesting);
    } else if (isLogical(node)) {
      logical(node, nesting);
    } else if (isFunction(node)) {
      walkAll([...node.parameters, node.body], nesting + 1);
    } else {
      walkLeaf(node, nesting);
    }
  };
  const walkLeaf = (node, nesting) => {
    if (ts.isBreakOrContinueStatement(node)) {
      result.own += node.label ? 1 : 0;
      return;
    }
    const to = ts.isIdentifier(node) ? resolve(node) : undefined;
    if (to !== undefined) {
      result.references.push({ to, nesting });
    }
    ts.forEachChild(node, (child) => walk(child, nesting));
  };

  walkAll([...root.parameters, root.body], 0);
  return result;
}

function isLogical(node) {
  return ts.isBinaryExpression(node) && LOGICAL.has(node.operatorToken.kind);
}

/** Splits a control structure, `if` aside, into what stays at its level and what goes deeper. */
function structureParts(node) {
  if (ts.isConditionalExpression(node)) {
    return { header: [node.condition], body: [node.whenTrue, node.whenFalse] };
  }
  if (ts.isSwitchStatement(node)) {
    return { header: [node.expression], body: [node.caseBlock] };
  }
  if (ts.isForStatement(node)) {
    return {
      header: [node.initializer, node.condition, node.incrementor],
      body: [node.statement],
    };
  }
  if (ts.isCatchClause(node)) {
    return { header: [], body: [node.block] };
  }
  return ts.isIterationStatement(node, false)
    ? { header: [node.expression], body: [node.statement] }
    : undefined;
}

/**
 * Counts the values a function exchanges with its user: parameters and results. An object whose
 * type is private to its file does not hide what travels inside it: it counts as the properties
 * the function uses. What a component renders is not a value for its user.
 */
function widthOf(checker, node, name) {
  const parameters = node.parameters.map((parameter) => parameterWidth(checker, node, parameter));
  const result = /^[A-Z]/.test(name) ? 0 : resultWidth(checker, node);
  return parameters.reduce((sum, width) => sum + width, result);
}

function parameterWidth(checker, node, parameter) {
  if (ts.isObjectBindingPattern(parameter.name)) {
    return parameter.name.elements.length;
  }
  if (!ts.isIdentifier(parameter.name) || !isPrivateObject(checker.getTypeAtLocation(parameter))) {
    return 1;
  }
  const symbol = checker.getSymbolAtLocation(parameter.name);
  const used = new Set();
  const visit = (child) => {
    if (ts.isIdentifier(child) && checker.getSymbolAtLocation(child) === symbol) {
      for (const property of propertiesRead(child)) {
        used.add(property);
      }
    }
    ts.forEachChild(child, visit);
  };
  visit(node.body);
  return Math.max(1, used.size);
}

/** The properties read where an object is used: `props.a`, or `const { a, b } = props`. */
function propertiesRead({ parent }) {
  if (ts.isPropertyAccessExpression(parent)) {
    return [parent.name.text];
  }
  return ts.isVariableDeclaration(parent) && ts.isObjectBindingPattern(parent.name)
    ? parent.name.elements.map((element) => (element.propertyName ?? element.name).getText())
    : [];
}

function resultWidth(checker, node) {
  const signature = checker.getSignatureFromDeclaration(node);
  const returned = signature && checker.getReturnTypeOfSignature(signature);
  const type = returned && (checker.getAwaitedType(returned) ?? returned);
  if (!type || type.flags & (ts.TypeFlags.VoidLike | ts.TypeFlags.Never)) {
    return 0;
  }
  return isPrivateObject(type) ? Math.max(1, checker.getPropertiesOfType(type).length) : 1;
}

/** Whether a type is an object literal type, unnamed or declared without `export`. */
function isPrivateObject(type) {
  const declaration = (type.aliasSymbol ?? type.symbol)?.declarations?.[0];
  if (!declaration) {
    return false;
  }
  if (ts.isInterfaceDeclaration(declaration) || ts.isTypeAliasDeclaration(declaration)) {
    return (
      (type.flags & ts.TypeFlags.Object) !== 0 &&
      !(ts.getCombinedModifierFlags(declaration) & ts.ModifierFlags.Export) &&
      ts.isExternalModule(declaration.getSourceFile()) &&
      !declaration.getSourceFile().isDeclarationFile
    );
  }
  return ts.isTypeLiteralNode(declaration) || ts.isObjectLiteralExpression(declaration);
}
