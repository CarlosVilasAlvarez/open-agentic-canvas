// Marker methods and generated code are left out, as the text output of deadcode does.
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

// deadcode only reports on the packages it loads, so the integration tests do not reach a function
// of a package they never import.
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
