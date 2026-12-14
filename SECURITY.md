# Security Policy (`kaset`)

## Reporting a Vulnerability

Please do not open public issues for security vulnerabilities. Report them privately via **Security → Advisories → Report a vulnerability** in the GitHub repository.

## Release Signature Verification

All official `kaset` releases and `latest.json` manifest files are signed with an Ed25519 key stored outside GitHub.

- **Ed25519 Public Key (DER SHA-256 fingerprint):**
  `ab6da6f93e661d584eec7f8f64de6609ac33adce129801a7bc8453288fc29799`

Verification example:

```bash
openssl pkey -pubin -in kaset.pub.pem -outform DER | sha256sum
openssl pkeyutl -verify -rawin -pubin -inkey kaset.pub.pem \
  -in kaset-0.3.0-linux-amd64.tar.gz -sigfile kaset-0.3.0-linux-amd64.tar.gz.sig
```

`kaset update` performs this verification automatically in Go (`crypto/ed25519`) using the embedded public key.
