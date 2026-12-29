# Contributing

Bug reports and ideas are welcome as issues. In a bug report, include the command you ran, what you expected and the output of `oac version`. If you can attach a small `design/` folder that reproduces the problem, it will be fixed much sooner. For vulnerabilities, follow [SECURITY.md](SECURITY.md).

Pull requests are not accepted, because the [licence](LICENSE) doesn't allow modified versions. If you would like to work on the code, open an issue to ask for permission.

## Build and check

You need the tools of `mise.toml` (`mise install` brings them) and Chromium or Chrome.

```bash
make setup
```

```bash
make check
```

```bash
make test-integration
```
