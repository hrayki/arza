# Security

Report a vulnerability privately through this repository's Security → Report a vulnerability page rather than in a
public issue. Once fixed, a release goes out and the advisory is published.

Areas that matter most:

- sign-in, first-account setup invitations, sessions, TOTP, API tokens and OAuth 2.1 + PKCE
- isolation of locked files and folders from MCP clients
- outbound URL protection (`internal/netguard`) blocking private networks
- the **Can use my computers** toggle and tray WebSocket authentication
- launcher release signature verification and snapshot encryption
