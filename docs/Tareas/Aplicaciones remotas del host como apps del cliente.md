---
Nombre: 'Aplicaciones remotas del host como apps del cliente'
Estado: 'En curso'
Estado desde: 2026-12-13
Resumen: 'Nuevo tipo de sesión «aplicación remota» (modo seamless o rootless, como RemoteApp o Xpra): en lugar del escritorio entero, el cliente enseña solo las ventanas de las apps del host que el usuario elige, cada una como una ventana normal del cliente con su título, su icono y su entrada en la barra de tareas, aunque el programa corre en el host. Primer modo, «espejo»: la misma instancia que está abierta en el escritorio del host, usable desde los dos sitios a la vez. Se empieza con host KDE Plasma en Wayland y cliente de escritorio en Windows.'
Decisiones: 'El 2026-12-13 el usuario decide: es un tipo de sesión nuevo, no un plugin; el objetivo es genérico (cualquier app), y las apps de prueba son solo eso; el usuario elige qué apps se publican (no se listan todas las del host); quiere usar la misma instancia que en el escritorio del host desde los dos sitios a la vez, y confirma empezar por el modo espejo y dejar el modo aislado (la app en una pantalla invisible del agente) para después como opción por app; primer host KDE Wayland y primer cliente el escritorio en Windows. Apps de prueba por ahora: Obsidian y Konsole; titan-agent (app hermana en desarrollo) solo si no exige preparar nada especial. Diseño en [[ADR-0034 Aplicaciones remotas en modo espejo]] (Propuesta, 2026-12-15).'
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-13T08:24:42+01:00
Última modificación: 2026-12-15T16:33:33+01:00
---

# Aplicaciones remotas del host como apps del cliente

## Objetivo

Usar apps del host desde el cliente como si fueran apps locales: cada
ventana de la app es una ventana propia del cliente (barra de tareas, título,
icono, mover y cambiar de tamaño), sin ver el resto del escritorio del host.
Es el modo *seamless* o *rootless* de RemoteApp (RDP), Xpra o WSLg, sobre la
conexión SSH y el agente, igual que el escritorio remoto
([[ADR-0029 Escritorio remoto propio a través del agente]],
[[ADR-0031 Escritorio remoto en Wayland, Windows y casos de borde]]).

## Modelo

- **Tipo de sesión nuevo** («Aplicación remota»), no un plugin
  ([[ADR-0032 Plugins como piezas incluidas que se activan]] no aplica).
- **Apps publicadas**: el agente ofrece el catálogo de apps instaladas en el
  host (ficheros `.desktop`: nombre, icono, comando, app-id) y el usuario
  elige cuáles publica en la sesión, o añade un comando a mano. El cliente
  solo recibe ventanas de las apps publicadas; nunca el resto del escritorio.
- **Lanzadores en el cliente**: cada app publicada se abre desde la app y,
  más adelante, desde un acceso directo propio (Windows, Linux) o del
  launcher (Android).
- **Modo espejo** (primero): se comparten las ventanas de la instancia que
  ya corre en el escritorio real del host, y si no está abierta se lanza
  allí. La misma app se usa a la vez desde el host y desde el cliente.
- **Modo aislado** (después, configurable por app): la app corre en una
  pantalla invisible del agente (el agente hace de compositor Wayland sin
  pantalla), sin aparecer en el host. Comparte con el modo espejo el
  protocolo de ventanas y todo el cliente; solo cambia el backend del host.

## Vía en KDE Plasma Wayland (modo espejo)

KWin da a un programa protocolos privilegiados si su `.desktop` los declara
en `X-KDE-Wayland-Interfaces` (así funcionan `krdpserver` y Spectacle). El
agente ya crea un `.desktop` oculto para el portal (ver
[[Escritorio remoto en destinos Linux Wayland]]); declararía:

- `org_kde_plasma_window_management`: lista de ventanas con título, app-id,
  PID, icono, geometría, estado y UUID; activar, minimizar y cerrar.
- `zkde_screencast_unstable_v1`: un stream de PipeWire **por ventana**
  (`stream_window` por UUID), que se consume con el cliente PipeWire en Go
  puro que ya existe.
- `org_kde_kwin_fake_input`: entrada de ratón y teclado, en coordenadas
  globales calculadas con la geometría de la ventana.

Sin diálogo del portal, pero con mucho poder: se activa solo con un ajuste
explícito del usuario, visible y reversible, como el acceso desatendido.
Funciona igual con apps Wayland nativas y con apps de XWayland (p. ej.
Electron/Obsidian), porque KWin compone las dos.

### Spike del 2026-12-13 (KWin 6.8.1, PipeWire 1.6)

Con `agent/cmd/titan-winprobe` (herramienta de desarrollo, no se publica),
lanzada por SSH sin `.desktop` ni permisos:

- KWin anuncia los tres protocolos a cualquier cliente y deja usar los dos
  primeros sin `X-KDE-Wayland-Interfaces`.
- `org_kde_plasma_window_management` v16 da todas las ventanas con UUID,
  título, app-id, `resource_name`, PID, estado y geometría. Obsidian (Electron)
  sale como `md.obsidian.Obsidian`, con una ventana por bóveda abierta.
- `stream_window` da un nodo de PipeWire que el cliente PipeWire propio
  consume sin cambios (conectando al socket `pipewire-0` del usuario): llega
  la ventana sola, a su tamaño, **aunque esté tapada y aunque esté
  minimizada**.
- Las ventanas con decoración de KWin traen la barra de título del host; se
  recorta con `client_geometry` (v18) para usar el marco nativo del cliente.

### Segunda ronda, 2026-12-15, con el usuario delante

Sobre una Konsole abierta solo para la prueba (con `bash --norc`) y sobre
una ventana de Obsidian sin escribir en ella:

- **Menús**: vienen dentro del stream de la ventana, en su sitio, y no
  aparecen como ventanas en `plasma_window_management`. Si un menú se sale
  de la ventana, KWin **agranda el fotograma** hasta cubrir ventana y menú
  (960 → 1409 de ancho con el menú ☰ de Konsole a media pantalla), con el
  resto en negro. Los menús de Obsidian van dentro de su ventana.
- **Entrada**: `org_kde_kwin_fake_input` v6 funciona tras `authenticate`,
  sin diálogo ni `.desktop`. `pointer_motion_absolute` + `button` en
  coordenadas globales (geometría del cliente + posición en la ventana)
  cae exactamente donde toca. `keyboard_keysym` escribe caracteres, no
  teclas físicas: acentos, ñ, ç, € y los de AltGr (`@ # | ~ [ ] { }`) salen
  bien sin depender de la distribución de teclado.
- **Foco**: `set_state(active)` activa la ventana; el probe se para antes de
  escribir si la ventana no es la activa (la salvaguarda saltó una vez,
  cuando la ventana perdió el foco tras un clic).
- **Tamaño**: el stream sigue solo los cambios de tamaño de la ventana. Un
  script de KWin cargado por D-Bus (`/Scripting` `loadScript` + `run`, que
  busca la ventana por `internalId` = UUID y cambia `frameGeometry`) la
  movió y redimensionó a lo pedido.

Durante la prueba el usuario puso la Konsole de prueba a media pantalla
para seguir la conversación al lado: de ahí el fotograma de 960 de ancho,
y lo más probable es que la pérdida de foco fuera un clic suyo en la otra
ventana. No cambia las conclusiones.

Consecuencias para el diseño:

- El ratón del cliente mueve el **puntero real** del host (no hay un
  segundo puntero): usarla a la vez desde los dos sitios funciona, pero el
  cursor salta. Se puede limitar moviendo el puntero solo al hacer clic o
  arrastrar, no en cada movimiento.
- Un fotograma mayor que la ventana trae menús fuera de ella: hay que
  saber dónde cae la ventana dentro del fotograma (si un menú se sale por
  arriba o por la izquierda, el origen se desplaza) y si las zonas sin
  nada llevan alfa 0, para mostrarlos en el cliente como una ventana
  emergente transparente.

Queda por comprobar: si una ventana minimizada sigue actualizándose, el
alfa y el origen del fotograma ampliado (metadatos de recorte de
PipeWire), y la entrada en una app XWayland con el puntero.

## Criterios de finalización

- Tipo de sesión «Aplicación remota» con apps publicadas elegidas del
  catálogo del host o a mano.
- Desde la app de escritorio en Windows, contra un host KDE Plasma en
  Wayland: Obsidian y Konsole del host se
  ven como ventanas propias del cliente, con menús, teclado (incluidos
  acentos y AltGr), ratón, rueda y portapapeles de texto.
- La misma ventana se puede usar a la vez desde el host y desde el cliente.
- Abrir y cerrar ventanas en el host se refleja en el cliente; cerrar en el
  cliente cierra en el host.
- Un microcorte solo congela las ventanas hasta la reconexión.
- Errores claros cuando el host no admite el modo (otro compositor, sin
  permiso).

## Verificación

<Se rellena al completar.>

## Resultado

<Se rellena al completar.>
