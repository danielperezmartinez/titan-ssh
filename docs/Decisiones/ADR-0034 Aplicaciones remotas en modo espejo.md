---
Nombre: 'Aplicaciones remotas en modo espejo'
Número: 34
Estado: 'Aceptada'
Resumen: 'Aceptada por el usuario el 2026-12-15. Nuevo tipo de sesión, aplicación remota (APPS), que enseña en el cliente solo las ventanas de las apps del host que el usuario publica, cada una como una ventana propia del cliente (modo seamless, como RemoteApp o Xpra), sobre la conexión SSH y el agente. Primer modo, espejo: las ventanas de la misma instancia que corre en el escritorio real del host, usable desde los dos sitios a la vez. La app hace exec de titan-agent --apps: un canal con tramas de ventanas (alta, baja, título, tamaño, baldosas por ventana con el control de flujo de ADR-0029) y la entrada dirigida a una ventana. Primer backend, KDE Plasma en Wayland: org_kde_plasma_window_management para la lista de ventanas, zkde_screencast_unstable_v1 para un stream de PipeWire por ventana (con el cliente PipeWire propio), org_kde_kwin_fake_input para la entrada por keysyms y posición absoluta, y scripting de KWin por D-Bus para mover y redimensionar. Comprobado en un spike en Plasma 6.8. Los demás hosts (wlroots, GNOME, X11, Windows) y el modo aislado (la app en un compositor sin pantalla del agente) quedan para ADR o tareas posteriores.'
Decisión: 'Añadir el tipo de sesión APPS con apps publicadas y el modo titan-agent --apps con tramas por ventana; empezar por el modo espejo con un backend KDE Wayland sobre los protocolos privilegiados de KWin y PipeWire, sin cgo ni dependencias nuevas; primer cliente, la app de escritorio, con una ventana nativa por ventana remota.'
Consecuencias: 'Las apps del host se usan desde el cliente como apps locales, y la misma instancia sigue usable en el host. El agente solo entrega ventanas de apps publicadas y solo manda entrada dentro de ellas. A cambio, no hay un segundo puntero (el del cliente mueve el real del host), cada compositor necesita su propio backend, y el protocolo del agente crece con tramas de ventanas que AgentProtocol.kt y el agente deben mantener en sincronía. Experimental y solo en la canary hasta que el usuario decida.'
Reemplaza: []
Reemplazada por: []
Fecha de creación: 2026-12-15T16:32:35+01:00
Última modificación: 2026-12-15T16:35:23+01:00
---

# ADR-0034 · Aplicaciones remotas en modo espejo

Tarea: [[Aplicaciones remotas del host como apps del cliente]].

## Contexto

El escritorio remoto ([[ADR-0029 Escritorio remoto propio a través del agente]],
[[ADR-0031 Escritorio remoto en Wayland, Windows y casos de borde]]) enseña
la pantalla entera del host. El usuario quiere otra cosa: usar **algunas**
apps del host desde el cliente como si fueran locales, cada ventana con su
entrada en la barra de tareas, su título y su icono, sin ver el resto del
escritorio. Es el modo *seamless* o *rootless* de RemoteApp (RDP), Xpra o
WSLg.

Requisitos del usuario (2026-12-13):

- Es un tipo de sesión nuevo, no un plugin
  ([[ADR-0032 Plugins como piezas incluidas que se activan]]).
- Genérico: cualquier app. Obsidian y Konsole son solo las de prueba.
- El usuario elige qué apps se publican; no se listan todas.
- **La misma instancia** que está abierta en el host, usable desde los dos
  sitios a la vez. Por eso se empieza por el modo espejo; el modo aislado
  queda para después como opción por app.
- Primer host: KDE Plasma en Wayland. Primer cliente: la app de escritorio
  en Windows.

### Spike en KDE Plasma 6.8 (KWin 6.8.1, PipeWire 1.6)

Con `agent/cmd/titan-winprobe`, lanzado por SSH, sin diálogo ni
`.desktop` (detalle en la tarea):

| Necesidad | Vía | Resultado |
|---|---|---|
| Lista de ventanas | `org_kde_plasma_window_management` (v16-18) | UUID, título, app-id, `resource_name`, PID, estado, geometría con y sin decoración (`client_geometry`), ventana madre |
| Imagen de una ventana | `zkde_screencast_unstable_v1.stream_window(uuid)` → nodo de PipeWire | La ventana sola, también tapada o minimizada; sigue los cambios de tamaño; los menús emergentes van dentro y, si se salen de la ventana, el fotograma crece hasta cubrirlos |
| Entrada | `org_kde_kwin_fake_input` v6 (`authenticate`, `pointer_motion_absolute`, `button`, `axis`, `keyboard_keysym`) | Clics exactos en coordenadas globales; `keyboard_keysym` escribe caracteres (acentos, ñ, €, AltGr) sin depender de la distribución |
| Activar, cerrar | `org_kde_plasma_window.set_state` / `close` | Funciona |
| Mover y redimensionar | Script de KWin por D-Bus (`/Scripting`: `frameGeometry` de la ventana con ese `internalId`) | Funciona |

### Alternativas

| Opción | Valoración |
|---|---|
| Capturar el escritorio entero y recortar cada ventana | Las ventanas tapadas salen tapadas; los menús de otras apps se cuelan. Descartada. |
| Portal ScreenCast con fuente de tipo ventana | Un diálogo por ventana, sin título ni app-id ni aviso de ventanas nuevas; no sirve para apps con varias ventanas. Descartada. |
| RDP RemoteApp (RAIL) | El cliente RDP embebido se retiró ([[ADR-0028 Cliente RDP embebido con IronRDP por un túnel SSH]]) y en Linux no hay servidor RAIL. Descartada. |
| `ssh -X` / waypipe | Necesitan un servidor X o un compositor Wayland en el cliente: no hay en Windows ni en Android, y no comparten la instancia del host. Descartada. |
| Modo aislado primero (el agente como compositor Wayland sin pantalla) | Apps independientes del escritorio del host, pero no da la misma instancia, que es lo que pide el usuario. Queda como segundo modo. |

## Decisión

### 1. Tipo de sesión y apps publicadas

- `SessionType` gana `APPS` («Aplicación remota»), `experimental`: solo la
  canary lo ofrece y el modo del agente solo se compila con la etiqueta
  `canary`, igual que se hizo con `DESKTOP`. Valor nuevo de un campo con
  valor por defecto: la versión de la configuración no cambia.
- Sus ajustes van en `apps: AppsSettings`, con valor por defecto vacío: la
  lista de **apps publicadas**, cada una con su app-id (el de su `.desktop`
  y el de sus ventanas), su nombre y, opcionalmente, un comando propio.
- El editor ofrece el **catálogo** que devuelve el agente: las entradas
  `.desktop` visibles del host (sistema, usuario y Flatpak) con nombre,
  icono y app-id. También se puede añadir una app a mano.
- Una ventana pertenece a una app publicada si su app-id coincide (y, como
  respaldo, el `resource_name` o el ejecutable de su PID). El cliente nunca
  recibe ninguna otra ventana del host.

### 2. Modo `--apps` y protocolo

La app hace `exec` de `titan-agent --apps`. Un solo canal, mismo encuadre
que `--screen` (tipo de 1 byte, longitud u32, carga, big-endian); la
disposición exacta vive en el código del agente y en `AgentProtocol.kt`, en
sincronía.

- **App → agente**: hola (versión, calidad, apps publicadas), pedir el
  catálogo, lanzar una app publicada, y por ventana: acuse de fotograma,
  puntero (posición dentro de la ventana, botones), rueda, texto y teclas
  con nombre (como keysyms), activar, cerrar, mover y redimensionar.
- **Agente → app**: catálogo (con iconos PNG), y por ventana: alta (id,
  ventana madre, app-id, título, tamaño, si es diálogo), cambios de título y
  tamaño, baja, baldosas (las codificaciones `FILL`/`ZLIB`/`JPEG` de
  ADR-0029 con el id de ventana delante) y fin de fotograma. Cada ventana
  tiene su propio control de flujo con acuses, como la pantalla.
- Cuando el fotograma de una ventana es mayor que ella (un menú que se
  sale), el agente manda la zona de la ventana dentro del fotograma y el
  resto como una superficie emergente con transparencia.
- Lanzar una app publicada la arranca en la sesión gráfica del usuario
  (con el entorno de esa sesión, como el resto del escritorio remoto) si no
  tiene ya ventanas; si las tiene, solo se espejan.
- Un microcorte congela las ventanas; al reconectar llega la lista entera y
  un fotograma completo de cada una.

### 3. Backend KDE Plasma Wayland (modo espejo)

- Lista y estado de ventanas por `org_kde_plasma_window_management`;
  imagen por `zkde_screencast_unstable_v1` y el cliente PipeWire propio
  conectado al socket PipeWire del usuario; entrada por
  `org_kde_kwin_fake_input` (la rueda, por el EIS de KWin desde
  [[Rueda con origen en el escritorio y las apps remotas de KDE]]); mover y redimensionar por un script de KWin
  cargado por D-Bus. Todo con los clientes Wayland, PipeWire y D-Bus que ya
  tiene el agente: sin cgo ni dependencias nuevas.
- Se recorta la decoración de KWin con `client_geometry` para que el
  cliente ponga su marco nativo.
- **Entrada siempre acotada**: el agente solo manda un clic o un movimiento
  si cae dentro de la ventana o de su superficie emergente, y solo escribe
  si la ventana destino es la activa (la activa antes y lo comprueba). Así
  ninguna entrada del cliente acaba en otra app del host.
- El ratón del cliente mueve el puntero real del host (no hay un segundo
  puntero). Para que el cursor del host no salte con cada movimiento, el
  puntero se mueve al pulsar, arrastrar o hacer scroll, y en reposo solo si
  la app lo necesita para el hover (ajuste de la sesión).
- KWin da hoy estos protocolos a cualquier cliente; si una versión futura
  los restringe, el agente declara `X-KDE-Wayland-Interfaces` en el
  `.desktop` que ya crea para el portal.

### 4. Cliente de escritorio

- Una ventana nativa (Compose `Window`) por cada ventana remota principal,
  con su título, el icono de su app publicada y su entrada en la barra de
  tareas; los diálogos, ligados a su ventana madre.
- Las superficies emergentes, como ventanas sin marco y transparentes
  colocadas respecto a su madre.
- Redimensionar o cerrar la ventana del cliente lo pide al host; el
  tamaño que manda es el que tenga la ventana del host.
- Lanzadores: la app lista las apps publicadas de la sesión; los accesos
  directos del sistema (menú Inicio, `.desktop`) y Android van después.

### 5. Fuera de esta ADR

Cada uno con su tarea o su ADR cuando toque: Android (accesos directos y
tareas en recientes), otros hosts en modo espejo (wlroots con
`ext-foreign-toplevel-list` y `ext-image-copy-capture`, GNOME, X11 con
Composite, Windows), el modo aislado, el portapapeles compartido más allá
del texto y el audio.

## Consecuencias

- Positivas: las apps del host se usan como locales desde el cliente, con la
  misma instancia en el host; funciona con apps Wayland y XWayland por
  igual; reutiliza la codificación, el control de flujo, la reconexión y los
  clientes de protocolo del escritorio remoto; sin diálogos en KDE.
- Negativas / compromisos: un solo puntero compartido con el usuario del
  host; un backend por compositor, empezando solo por KDE; más tramas en el
  protocolo del agente; dependemos de protocolos de KWin marcados como
  inestables (`zkde_screencast_unstable_v1`), que pueden cambiar entre
  versiones de Plasma.
