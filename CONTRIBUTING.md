# Contributing

Bug reports and ideas are welcome as issues. In a bug report, include the command you ran, what you expected and the output of `oac doctor`. If you can attach a small `design/` folder that reproduces the problem, it will be fixed much sooner. For vulnerabilities, follow [SECURITY.md](SECURITY.md).

Pull requests are not accepted, because the [licence](LICENSE.md) doesn't allow modified versions. If you would like to work on the code, open an issue to ask for permission.

## Build and check

You need Go, Node and pnpm at the versions in `mise.toml`, golangci-lint, and Chromium or Chrome. If you use [mise](https://mise.jdx.dev), `mise install` brings the tools.

This builds `oac` and puts it in `~/.local/bin`:

```bash
make setup && make install
```

`make setup` also installs git hooks that format each commit and run `make check` before a push.

This runs the linters and the unit tests, in about a minute:

```bash
make check
```

TypeScript is installed twice, [as its team recommends](https://devblogs.microsoft.com/typescript/announcing-typescript-7-0/): `tsc` is TypeScript 7, and the package named `typescript` is version 6, because `typescript-eslint` and `scripts/` still need its API.

This tests every operation against real files and a real browser:

```bash
make test-integration
```
