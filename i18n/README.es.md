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

<h1 align="center">fob - Autenticador TOTP para la Terminal</h1>

`fob` genera códigos 2FA TOTP en tu terminal. Ofrece tanto una CLI apta para scripts como una TUI con búsqueda para uso interactivo.

![fob TUI](../docs/screenshot.png)

## Instalación

Descarga un archivo precompilado para Linux, macOS o Windows (`amd64` / `arm64`) desde [GitHub Releases](https://github.com/ayoisaiah/fob/releases), o instala desde el código fuente (Go 1.27.5+):

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

Las versiones de Linux también incluyen paquetes Debian (`.deb`), RPM (`.rpm`), Alpine (`.apk`) y Arch Linux (`.pkg.tar.zst`) para ambas arquitecturas.

Para cambios aún no publicados, descarga la [compilación nightly](https://github.com/ayoisaiah/fob/releases/tag/nightly). Se actualiza con cada push a `master` y puede contener errores.

## Inicio rápido

### Registrar una cuenta

Copia una imagen de código QR o una URI `otpauth://totp/...` al portapapeles y ejecuta:

```sh
fob new
```

Si el portapapeles está vacío o no disponible, `fob` solicita los datos de forma oculta. También puedes pasar un secreto por stdin:

```sh
fob new github:work < secret.txt
```

En `issuer:account`, el emisor puede tener hasta 32 caracteres y la cuenta opcional hasta 64. Estos límites también aplican a importaciones, renombrados y ediciones.

Opciones: `--digits` (`6`–`8`), `--period` (segundos, por defecto `30`), `--algo` (`SHA1`, `SHA256`, `SHA512`), `--force`.

### Generar códigos

```sh
fob github                # Tabla de cuentas coincidentes
fob github:work --raw     # Código sin formato para scripts (coincidencia exacta)
fob github:work --copy    # Copiar código al portapapeles (coincidencia exacta)
```

### Gestionar cuentas y almacenes

```sh
fob                       # Iniciar la TUI interactiva
fob ls                    # Listar cuentas registradas
fob rm github:work        # Eliminar una cuenta
fob --vault work          # Usar un almacén con nombre (se crea al registrar la primera cuenta)
fob vaults                # Listar almacenes existentes
```

### Importar y exportar

La importación y exportación admiten `otpauth`, `stratum`, `aegis` (incluido cifrado con `--encrypt`), `2fas`, `google` (`otpauth-migration://`), `bitwarden` y JSON de `fob`:

```sh
fob import --dry-run backup.json
fob import backup.txt
fob import --format aegis --skip-duplicates - < aegis-export.json

fob export --format fob --output backup.json
fob export --format aegis --encrypt --output aegis-enc.json
fob export --format otpauth --yes --output accounts.txt
```

## Atajos de la TUI

| Tecla | Acción |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Mover selección |
| `/` | Filtrar cuentas (`esc` limpia y luego sale de la búsqueda) |
| `enter` / `c` | Copiar código actual |
| `n` | Copiar código siguiente |
| `p` | Fijar o desfijar cuenta |
| `l` | Bloquear almacén inmediatamente |
| `?` | Mostrar/ocultar ayuda completa |
| `q` / `ctrl+c` | Salir |

Los códigos copiados se borran del portapapeles tras `clipboard_clear` (por defecto `60s`) si `fob` sigue en ejecución y el portapapeles aún contiene ese código.

## Configuración y almacenamiento

- **Almacenes:** `$XDG_DATA_HOME/fob/` (`vault.enc` para `default`, `vault-<name>.enc` para almacenes con nombre)
- **Configuración:** `$XDG_CONFIG_HOME/fob/config.yaml`
- **Variables de entorno:** `FOB_PASS` para desbloqueo no interactivo y `FOB_BACKUP_PASS` para copias cifradas de Aegis

Ejemplo de `config.yaml`:

```yaml
auto_lock: 5m         # Bloquear TUI tras inactividad (0 para desactivar)
clipboard_clear: 60s  # Limpiar códigos TOTP copiados tras un tiempo (0 para desactivar)
icons: true           # Mostrar iconos de emisor de Nerd Font en la TUI
```

## Seguridad

- **Cifrado:** AES-256-GCM con derivación de clave Argon2id (`time=3`, `memory=64 MiB`, `threads=4`) y una sal aleatoria de 16 bytes por almacén.
- **Escrituras atómicas:** Las actualizaciones del almacén usan bloqueo exclusivo de archivo y `CreateTemp` -> `Sync` -> `Rename`.
- **Copias de seguridad:** Conserva una copia de `vault.enc` (y de cualquier `vault-<name>.enc`); no hay recuperación de contraseña.
- **Alcance:** Solo TOTP (no se admiten HOTP, Steam Guard ni sincronización en la nube).

## Licencia

[MIT](../LICENCE)
