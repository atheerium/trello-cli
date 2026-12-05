# Security

## Reporting

Report vulnerabilities privately through the repository's **Security** tab
(GitHub Security Advisories). Please do not open a public issue for a security
problem.

## Credentials

`trello-cli` uses a Trello API key and token. Both are bearer credentials.

- Prefer `TRELLO_API_KEY` and `TRELLO_TOKEN` in the environment, or the config
  file written by `trello-cli config set` (mode `0600`).
- Never commit a populated `.env`, the config file, or a token. `.gitignore`
  excludes the usual locations, but the final check is yours.
- `trello-cli config get` reports whether a secret is set, never its value.
- `--verbose` logs method, path, status, duration and attempt; it never logs
  the key or token.
- `.trello-cli.json` contains only a board id and name, no credentials.

If a token is exposed, revoke it in Trello (account settings) and mint a new
one with `trello-cli auth url`.
