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

Instala en Linux o macOS con:

```sh
curl -fsSL https://raw.githubusercontent.com/ayoisaiah/fob/master/install.sh | sh
```

O descarga un archivo precompilado para Linux, macOS o Windows (`amd64` / `arm64`) desde [GitHub Releases](https://github.com/ayoisaiah/fob/releases), o instala desde el código fuente (Go 1.27.5+):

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
fob new qr.png            # O pasa directamente una imagen QR en PNG/JPEG/GIF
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
fob                       # Iniciar la TUI interactiva (admite --search, --privacy)
fob ls                    # Listar cuentas registradas (--json para salida estructurada)
fob qr github:work        # Mostrar un código QR escaneable en la terminal
fob mv github:work gh:w   # Renombrar una cuenta sin volver a registrarla
fob rm github:work        # Eliminar una cuenta
fob --vault work          # Usar un almacén con nombre (se crea al registrar la primera cuenta)
fob vaults                # Listar almacenes existentes (--json para salida estructurada)
fob config init           # Crear un config.yaml por defecto
fob config edit           # Editar config.yaml con validación posterior
fob config path           # Mostrar la ruta de config.yaml
```

El autocompletado de shell está integrado mediante `fob completion bash|zsh|fish|powershell`.

### Desbloquear con el llavero del sistema

Tras crear un almacén, puedes activar el desbloqueo automático para tu cuenta actual del sistema operativo. Otros programas ejecutándose como tu usuario podrían leer la clave almacenada mientras tu sesión esté desbloqueada.

```sh
fob keychain enable
fob keychain status
fob keychain disable
fob --password ls         # Omitir el llavero para un solo comando
fob passwd                # Cambiar la contraseña del almacén
```

Usa `fob --vault work keychain enable` para un almacén con nombre. Para desactivarlo, introduce la contraseña actual del almacén o pásala mediante `FOB_PASS`. Linux requiere `secret-tool` y un Secret Service en ejecución.

### Importar y exportar

La importación y exportación admiten `otpauth`, `stratum`, `aegis`, `2fas`, `google` (`otpauth-migration`), `bitwarden` y JSON de `fob`. Las exportaciones están cifradas por defecto para `fob` y `aegis`; usa `--unencrypted` para salida en texto plano.

```sh
fob import --dry-run backup.json
fob import backup.txt
fob import part1.png part2.jpg   # Importar capturas QR de migración de Google (PNG/JPEG/GIF)
fob import --format aegis --skip-duplicates - < aegis-export.json

fob export --format fob --output backup.json
fob export --format otpauth --unencrypted --yes --output accounts.txt
```

## Atajos de la TUI

| Tecla | Acción |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Mover selección |
| `gg` / `home`, `G` / `end` | Ir al inicio / final |
| `/` | Filtrar cuentas (`esc` limpia y luego sale de la búsqueda) |
| `enter` / `c` | Copiar código actual |
| `y` | Copiar código actual y salir |
| `n` | Copiar código siguiente |
| `p` | Fijar o desfijar cuenta |
| `J` / `K` | Reordenar cuentas fijadas (`1`–`9` copian fijadas) |
| `e` | Editar cuenta |
| `Q` | Mostrar código QR |
| `v` | Cambiar de almacén (cuando existen varios) |
| `h` | Alternar modo de privacidad |
| `l` | Bloquear almacén inmediatamente |
| `?` | Mostrar/ocultar ayuda completa |
| `q` / `ctrl+c` | Salir |

Los códigos copiados se borran del portapapeles tras `clipboard_clear` (por defecto `30s`) si `fob` sigue en ejecución y el portapapeles aún contiene ese código.

## Configuración y almacenamiento

- **Almacenes:** `$XDG_DATA_HOME/fob/` (`vault.enc` para `default`, `vault-<name>.enc` para almacenes con nombre)
- **Configuración:** `$XDG_CONFIG_HOME/fob/config.yaml` (creado explícitamente con `fob config init`)
- **Selección de almacén:** `--vault` > `FOB_VAULT` > `default_vault` > `default`
- **Variables de entorno:** `FOB_VAULT`, `FOB_PASS` (tiene prioridad sobre el llavero), `FOB_NEW_PASS`, `FOB_BACKUP_PASS`

Ejemplo de `config.yaml`:

```yaml
default_vault: default  # Almacén por defecto cuando --vault y FOB_VAULT no están definidos
auto_lock: 5m           # Bloquear TUI tras inactividad (0 para desactivar)
clipboard_clear: 30s    # Limpiar códigos TOTP copiados tras un tiempo (0 para desactivar)
min_validity: 5s        # Esperar al siguiente código si la validez restante es menor
icons: true             # Mostrar iconos de emisor de Nerd Font en la TUI
search_on_start: false  # Enfocar búsqueda al iniciar la TUI
privacy_mode: false     # Ocultar códigos no seleccionados o todos en la TUI
```

## Seguridad

- **Cifrado:** AES-256-GCM con derivación de clave Argon2id (`time=3`, `memory=64 MiB`, `threads=4`) y una sal aleatoria de 16 bytes por almacén.
- **Escrituras atómicas:** Las actualizaciones del almacén usan bloqueo exclusivo de archivo y `CreateTemp` -> `Sync` -> `Rename`.
- **Copias de seguridad:** Conserva una copia de `vault.enc` (y de cualquier `vault-<name>.enc`); no hay recuperación de contraseña.
- **Alcance:** Solo TOTP (no se admiten HOTP, Steam Guard ni sincronización en la nube).

## Licencia

[MIT](../LICENCE)
