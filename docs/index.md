---
# https://vitepress.dev/reference/default-theme-home-page
layout: home

hero:
  name: 'fob'
  tagline: A fast, encrypted TOTP authenticator for the terminal.
  image:
    src: /fob.png
    alt: fob
  actions:
    - theme: brand
      text: Get Started
      link: /guide/getting-started
    - theme: alt
      text: View on GitHub
      link: https://github.com/ayoisaiah/fob

features:
  - title: Encrypted Local Vaults
    details:
      Protects your TOTP secrets with AES-256-GCM and Argon2id key derivation,
      file locking, and atomic writes. No cloud sync required.
    icon: 🔒
    link: /guide/security
    linkText: Security Model
  - title: Pipe-Friendly CLI
    details:
      Generate raw codes for scripts, copy directly to your clipboard, or emit
      structured JSON with predictable exit codes.
    icon: ⚡
    link: /guide/generating-codes
    linkText: Generating Codes
  - title: Interactive TUI
    details:
      Searchable terminal UI with fuzzy matching, pinned accounts, privacy
      mode, QR display, and in-place editing.
    icon: 🖥️
    link: /guide/tui
    linkText: Explore the TUI
  - title: Easy Enrollment & QR Support
    details:
      Enroll from clipboard QR images, image files, otpauth:// URIs, stdin, or
      masked prompts. Display scannable QR codes right in the terminal.
    icon: 📷
    link: /guide/enrolling-accounts
    linkText: Enrolling Accounts
  - title: Multi-Format Backups
    details:
      Import and export fob, Aegis, 2FAS, Stratum, Bitwarden, otpauth, and
      Google Authenticator migration backups with dry-run comparison.
    icon: 📦
    link: /guide/import-export
    linkText: Import & Export
  - title: Named Vaults & Keychain
    details:
      Separate work and personal accounts into distinct vaults, switch between
      them live, and optionally unlock via your OS keychain.
    icon: 🔑
    link: /guide/managing-vaults
    linkText: Managing Vaults
---
