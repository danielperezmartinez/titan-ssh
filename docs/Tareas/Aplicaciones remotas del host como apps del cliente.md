---
Nombre: 'Aplicaciones remotas del host como apps del cliente'
Estado: 'En curso'
Estado desde: 2026-12-13
Resumen: 'Nuevo tipo de sesión «aplicación remota» (modo seamless o rootless, como RemoteApp o Xpra): en lugar del escritorio entero, el cliente enseña solo las ventanas de las apps del host que el usuario elige, cada una como una ventana normal del cliente con su título, su icono y su entrada en la barra de tareas, aunque el programa corre en el host. Primer modo, «espejo»: la misma instancia que está abierta en el escritorio del host, usable desde los dos sitios a la vez. Se empieza con host KDE Plasma en Wayland y cliente de escritorio en Windows.'
Decisiones: 'El 2026-12-13 el usuario decide: es un tipo de sesión nuevo, no un plugin; el objetivo es genérico (cualquier app), y Obsidian, Konsole y la app de escritorio de titan-ssh son solo las apps de prueba; el usuario elige qué apps se publican (no se listan todas las del host); quiere usar la misma instancia que en el escritorio del host desde los dos sitios a la vez, y confirma empezar por el modo espejo y dejar el modo aislado (la app en una pantalla invisible del agente) para después como opción por app; primer host KDE Wayland y primer cliente el escritorio en Windows. Apps de prueba por ahora: Obsidian y Konsole; titan-agent (app hermana en desarrollo) solo si no exige preparar nada especial.'
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-13T08:24:42+01:00
Última modificación: 2026-12-13T08:32:02+01:00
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

Queda por comprobar: si el stream incluye los menús emergentes o salen como
ventanas aparte; si una ventana minimizada sigue actualizándose; la entrada
con `org_kde_kwin_fake_input` (si exige `authenticate` o el `.desktop`) y
cómo se reparte cuando el usuario del host usa la misma ventana; y cómo
redimensionar la ventana del host desde el cliente (scripting de KWin por
D-Bus si el protocolo no lo da). Estas pruebas tocan el escritorio real del
host, así que se hacen con el usuario delante.

## Criterios de finalización

- Tipo de sesión «Aplicación remota» con apps publicadas elegidas del
  catálogo del host o a mano.
- Desde la app de escritorio en Windows, contra un host KDE Plasma en
  Wayland: Obsidian, Konsole y la app de escritorio de titan-ssh del host se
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
