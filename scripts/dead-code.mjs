//
// Decides which Go functions are dead from what the reachability analysis of
// golang.org/x/tools/cmd/deadcode reports. Pure functions, no I/O:
// scripts/check-dead-code.mjs runs the tool and feeds them its output.

/**
 * Parses the output of `deadcode -json` into one entry per unreachable function. Marker methods
 * (empty, unexported, there to satisfy an interface) and generated code are left out, as the
 * tool itself does in its text output.
 */
export function parseUnreachable(json) {
  // The tool prints `null` when it finds nothing.
  return (JSON.parse(json) ?? []).flatMap(({ Path, Funcs }) =>
    Funcs.filter(({ Marker, Generated }) => !Marker && !Generated).map(({ Name, Position }) => ({
      package: Path,
      name: Name,
      path: Position.File,
      line: Position.Line,
    })),
  );
}

/**
 * Returns the functions that neither the binaries nor the integration tests reach. The tool only
 * reports on the packages it loads, so a function of a package the integration tests do not
 * import (absent from `integrationPackages`) is one they do not reach.
 */
export function findDeadFunctions({
  unreachableFromBinaries,
  unreachableFromIntegration,
  integrationPackages,
}) {
  const key = (entry) => `${entry.package} ${entry.name}`;
  const unreached = new Set(unreachableFromIntegration.map(key));
  const loaded = new Set(integrationPackages);
  return unreachableFromBinaries.filter(
    (entry) => !loaded.has(entry.package) || unreached.has(key(entry)),
  );
}
