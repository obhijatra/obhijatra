<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0005 ES256 signatures and age encryption everywhere

26 December 2026. Accepted.

**Decision.**
- **Signatures:** ECDSA P-256 with SHA-256 (ES256) in compact JWS form (RFC 7515). The payload travels inside the signed text, so nothing has to be re-serialised to check it. The header is exactly `alg`, `kid` (RFC 7638 thumbprint) and `typ`; anything else is refused.
- **Encryption of content that leaves a device, and of backups:** the age v1 file format, to post-quantum hybrid recipients (`mlkem768x25519`) by default.
- **Local stores:** AES-256-GCM through the platform's own cryptography, with keys the platform will not export.
- **Passwords and PINs:** Argon2id.
- Exact formats: `contracts/crypto-v1.md`, with test vectors every platform must pass.

**Why.** P-256 is the one curve that Android's keystore, Apple's Secure Enclave and every browser support for keys that cannot be copied out. age is a small, published format with maintained, permissively licensed libraries for Go, TypeScript and Kotlin, so the parts that are easy to get wrong are not ours.

**Turned down.**
- *A file format of our own:* no reason to carry that risk.
- *Signing canonical JSON with a detached signature:* needs identical canonicalisation on three platforms.
- *TLS alone:* a relay server, proxy or cloud host could read the answers.
- *RSA and the older ODK encryption for new forms:* weaker construction; accepted only for forms that already use it.
