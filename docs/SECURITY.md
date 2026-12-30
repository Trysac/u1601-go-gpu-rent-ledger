# Security notes

## Threat model

The library parses text and the command reads the files named in its options. It writes only to its
output, makes no network request and starts no program.

Defended:

- Malformed input: every bad line is a `*LineError` with its number, and the command exits with 2.
  Missing token counts, repeated ids and negative numbers are errors, not zeros.
- Lines longer than 1 MiB are refused before they are parsed, and decimals are limited to 40
  characters without exponents, so that a short text cannot ask for a huge number.
- Text from the files cannot change the report: characters that cannot be printed, terminal escape
  codes among them, are replaced, and Markdown characters are escaped.
- Supply chain: standard library only, govulncheck, gitleaks, weekly Dependabot updates and GitHub
  Actions pinned by commit SHA.

Not defended:

- The size of the files is not limited, and all records are kept in memory. The time to assign
  requests grows with the number of rentals multiplied by the number of requests.
- The command opens any file its user can read. Do not pass it paths chosen by somebody else.
- The figures are as true as the input: a request missing from the log appears as idle time.

## Publishing

Releases are git tags. No registry token is stored in the repository.

To report a vulnerability, follow [SECURITY.md](../SECURITY.md) in the root of the repository.
