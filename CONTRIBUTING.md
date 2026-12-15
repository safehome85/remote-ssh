# Contributing

Contributions are welcome! Please follow these guidelines when submitting changes:

## Development Workflow
1. Fork the repository and create a feature branch from `main`.
2. Ensure all Go code is formatted with `gofmt` and passes checks:
   ```bash
   cd remote-ssh-client
   go vet ./...
   go test -v ./...
   ```
3. Keep Windows PowerShell helpers compatible with both Windows 7 (WMI/ADSI fallbacks) and Windows 10/11, and avoid locale-dependent group names by using well-known SIDs where applicable.
4. **Never commit secrets, `.env` files, private keys, certificates, or production hostnames/IPs.**

## Reporting Security Vulnerabilities
If you discover a security issue, please do **not** open a public GitHub issue with exploit details. Contact the repository maintainers privately so the vulnerability can be addressed responsibly.
