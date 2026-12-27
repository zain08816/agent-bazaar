# Contributing to Agent Bazaar

Bug reports, documentation improvements, and pull requests are welcome. For larger changes, please open an [issue](https://github.com/zain08816/agent-bazaar/issues) first to discuss the proposed approach.

## Development setup

Fork and clone the repository, then create a virtual environment from the repository root:

```bash
python3 -m venv .venv
source .venv/bin/activate
python -m pip install -r requirements-dev.txt
```

Install the website dependencies if you are working on the web demo:

```bash
cd apps/web
npm ci
```

## Tests and linting

For the Go implementation, run from the repository root:

```bash
gofmt -w cmd internal pkg
go vet ./...
go test ./...
```

For the Python implementation, run from the repository root with the virtual environment activated:

```bash
python -m pytest
python -m ruff check .
python apps/demo/run_negotiation.py
```

For the website:

```bash
cd apps/web
npm run lint
npm run build
```

## Pull requests

- Keep each pull request focused on a single change.
- Add or update tests when changing behavior.
- Update the documentation when changing public interfaces, configuration, or setup instructions.
- Write commit messages with a short summary in the imperative mood, for example, `Add validation for offer expiration`.
- Describe the change and how you tested it in the pull request.

## Reporting bugs

Include the steps to reproduce the problem, the expected and actual behavior, and your Go, Python, or Node.js version. Remove credentials and personal information from logs before sharing them.
