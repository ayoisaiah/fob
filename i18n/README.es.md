<p align="center">
   <img src="../docs/fob.png" width="276" height="108" alt="fob">
</p>

<p align="center">
   <a href="https://makeapullrequest.com"><img src="https://img.shields.io/badge/PRs-welcome-brightgreen.svg?style=flat" alt="PRs welcome"></a>
   <a href="https://github.com/ayoisaiah/fob/actions/workflows/test.yml"><img src="https://github.com/ayoisaiah/fob/actions/workflows/test.yml/badge.svg" alt="GitHub Actions"></a>
   <a href="https://go.dev"><img src="https://img.shields.io/badge/Made%20with-Go-1f425f.svg" alt="made-with-Go"></a>
   <a href="https://github.com/ayoisaiah/fob/blob/master/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/ayoisaiah/fob.svg" alt="Go.mod version"></a>
   <a href="https://github.com/ayoisaiah/fob/blob/master/LICENCE"><img src="https://img.shields.io/github/license/ayoisaiah/fob.svg" alt="LICENCE"></a>
   <a href="https://github.com/ayoisaiah/fob/releases/"><img src="https://img.shields.io/github/release/ayoisaiah/fob.svg" alt="Latest release"></a>
</p>

<h1 align="center">fob - Autenticador TOTP para la terminal</h1>

**fob** genera códigos 2FA TOTP en tu terminal. Ofrece tanto una CLI apta para tuberías en scripts como una TUI con búsqueda para uso interactivo. ¡Escrito en Go!

![fob TUI](../docs/screenshot.png)

## ¿Qué ofrece fob?

- **Bóvedas locales cifradas**: Protege tus secretos con AES-256-GCM y derivación de claves Argon2id (`time=3`, `memory=64 MiB`, `threads=4`), bloqueo de archivos y escrituras atómicas.
- **CLI apta para scripts**: Genera códigos sin formato, cópialos al portapapeles o emite JSON estructurado con códigos de salida diferenciados.
- **TUI interactiva**: Búsqueda difusa, cuentas fijadas, modo de privacidad, añadir/editar/eliminar en línea y visualización de códigos QR en la terminal.
- **Registro sencillo**: Añade cuentas desde imágenes QR en el portapapeles, archivos de imagen, URIs `otpauth://`, stdin o prompts ocultos.
- **Bóvedas con nombre y llavero**: Separa cuentas en múltiples bóvedas y desbloquéalas opcionalmente mediante el llavero del sistema operativo.
- **Copias de seguridad multiformato**: Importa y exporta respaldos de `fob`, `aegis`, `2fas`, `stratum`, `bitwarden`, `ente`, `freeotp`, `andotp`, `keepassxc`, `otpauth` y migraciones de Google Authenticator.

`fob` admite TOTP, HOTP, Steam Guard y Yandex.Key (`yaotp`) (no admite sincronización en la nube).

## ⚡ Instalación

Instala en Linux o macOS con:

```sh
curl -fsSL https://raw.githubusercontent.com/ayoisaiah/fob/master/install.sh | sh
```

O instala desde el código fuente (requiere Go 1.27.5+):

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

Otras opciones de instalación (archivos precompilados, paquetes `.deb`/`.rpm`/`.apk`/`.pkg.tar.zst` y compilaciones nightly) están documentadas en [Primeros pasos](https://fob.freshman.tech/guide/getting-started.html).

fob usa una fuente [Nerd Font](https://www.nerdfonts.com) para mostrar los iconos de las cuentas. Si ves cuadros vacíos, instala una de estas fuentes o añade `icons: false` al archivo de configuración. Puedes consultar su ubicación con `fob config path`.

## 📃 Enlaces rápidos

- [¿Qué es fob?](https://fob.freshman.tech/guide/what-is-fob.html)
- [Primeros pasos](https://fob.freshman.tech/guide/getting-started.html)
- [Registrar cuentas](https://fob.freshman.tech/guide/enrolling-accounts.html)
- [Generar códigos](https://fob.freshman.tech/guide/generating-codes.html)
- [TUI interactiva](https://fob.freshman.tech/guide/tui.html)
- [Gestionar bóvedas](https://fob.freshman.tech/guide/managing-vaults.html)
- [Desbloqueo con llavero del SO](https://fob.freshman.tech/guide/keychain.html)
- [Importar y exportar](https://fob.freshman.tech/guide/import-export.html)
- [Configuración](https://fob.freshman.tech/guide/configuration.html)
- [Modelo de seguridad](https://fob.freshman.tech/guide/security.html)
- [Opciones de línea de comandos](https://fob.freshman.tech/reference/cli-options.html)
- [Variables de entorno](https://fob.freshman.tech/reference/env-variables.html)
- [Códigos de salida](https://fob.freshman.tech/reference/exit-codes.html)
- [Changelog](https://fob.freshman.tech/reference/changelog.html)

## 🤝 Contribuir

¡Los informes de errores y solicitudes de funciones son bienvenidos! Por favor abre un issue antes de crear un pull request.

## ⚖ Licencia

Creado por Ayooluwa Isaiah y publicado bajo los términos de la [Licencia MIT](../LICENCE).
