---
Nombre: 'Aplicaciones remotas del host como apps del cliente'
Estado: 'Pendiente'
Estado desde: 2026-12-16
Resumen: 'Nuevo tipo de sesión «aplicación remota» (modo seamless o rootless, como RemoteApp o Xpra): en lugar del escritorio entero, el cliente enseña solo las ventanas de las apps del host que el usuario elige, cada una como una ventana normal del cliente con su título, su icono y su entrada en la barra de tareas, aunque el programa corre en el host. Primer modo, «espejo»: la misma instancia que está abierta en el escritorio del host, usable desde los dos sitios a la vez. Se empieza con host KDE Plasma en Wayland y cliente de escritorio en Windows.'
Decisiones: 'El 2026-12-13 el usuario decide: es un tipo de sesión nuevo, no un plugin; el objetivo es genérico (cualquier app), y las apps de prueba son solo eso; el usuario elige qué apps se publican (no se listan todas las del host); quiere usar la misma instancia que en el escritorio del host desde los dos sitios a la vez, y confirma empezar por el modo espejo y dejar el modo aislado (la app en una pantalla invisible del agente) para después como opción por app; primer host KDE Wayland y primer cliente el escritorio en Windows. Apps de prueba por ahora: Obsidian y Konsole; titan-agent (app hermana en desarrollo) solo si no exige preparar nada especial. Diseño en [[ADR-0034 Aplicaciones remotas en modo espejo]], aceptada el 2026-12-15.'
Bloqueada:
  - '[[Forma del cursor en las aplicaciones remotas]]'
  - '[[Ventanas de apps remotas sin el marco del cliente]]'
  - '[[Prueba de las aplicaciones remotas desde Windows]]'
  - '[[Portapapeles de texto en las aplicaciones remotas]]'
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-13T08:24:42+01:00
Última modificación: 2026-12-16T18:24:13+01:00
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

### Agente, 2026-12-15

Hecho en Go, sin tocar aún el cliente Kotlin:

- **Protocolo**: tramas 23–37 en `agent/internal/protocol/apps.go`
  (`APPS_HELLO` con las apps publicadas, `APPS_CATALOG`, `APPS_WINDOW`,
  `APPS_WINDOW_GONE`, `APPS_SIZE` con la zona del cliente dentro del
  fotograma, `APPS_TILE`, `APPS_FRAME_END`/`APPS_ACK` por ventana,
  `APPS_POINTER`, `APPS_FOCUS`, `APPS_CLOSE`, `APPS_RESIZE`,
  `APPS_LAUNCH`, `APPS_NOTICE` y `APPS_SHAPE` con los menús que se salen).
  `apps_test.go` fija los bytes que tendrá que replicar el códec Kotlin.
- **KWin** (`agent/internal/kwin`): lista de ventanas, stream por ventana,
  entrada con `fake_input` y redimensionado con un script por D-Bus.
- **Servidor** (`agent/internal/apps`): solo anuncia ventanas de apps
  publicadas, un stream y un control de flujo por ventana, la entrada solo
  cae dentro de la ventana (o de un menú suyo) y solo con la ventana
  activa, y lanzar solo admite apps publicadas. Catálogo desde los
  `.desktop` (con Flatpak e iconos PNG o SVG). Las apps se lanzan por el
  gestor de usuario de systemd, como hace KDE, para que tengan el entorno
  gráfico de la sesión.
- **`titan-agent --apps`** solo en el canal canary; el estable responde
  `E_APPS_UNSUPPORTED`.

Prueba de punta a punta en este equipo con `titan-appsprobe` (cliente de
desarrollo que habla el protocolo y guarda las ventanas en PNG):

- Catálogo: Obsidian, Konsole, Dolphin, titan-agent… con nombre e icono.
  El de Obsidian solo existe en 512 px; se acepta como último recurso.
- Publicando Obsidian y Konsole llegan sus ventanas (las tres de Obsidian
  y la Konsole real), cada una en su tamaño y con la barra de título como
  zona fuera del cliente. No se ha escrito en ninguna de ellas.
- `APPS_LAUNCH` de Konsole abre una ventana nueva (con fish, el entorno
  bueno), que aparece sola en el cliente. En ella: texto con ñ, € y AltGr
  correcto, Intro, menú contextual con clic derecho (llega como
  `APPS_SHAPE` con su rectángulo), Escape, redimensionado a 800×500 y
  cierre desde el cliente, que llega como `APPS_WINDOW_GONE`.
- La zona del fotograma ampliado que no cubre nada llega **opaca en
  negro** (`0xff000000`), no transparente, y el contorno de un píxel de
  Breeze queda justo fuera de la geometría de la ventana. La detección de
  menús trata el negro puro como vacío y deja un margen de 4 px.

Sigue pendiente: el origen del fotograma cuando un menú se sale por
arriba o por la izquierda, HiDPI (se supone escala 1), si una minimizada
se actualiza, apps XWayland y el cliente de escritorio.

### Cliente de escritorio, 2026-12-15

Tipo de sesión `SessionType.APPS` (experimental, solo canary y solo en la app
de escritorio; en Android sale «Este tipo de sesión solo se abre en la app de
escritorio»). La sesión guarda las apps publicadas en `Session.apps`
(`AppsSettings`: ids, nombres y calidad). Piezas, en el catálogo:
[[AppsTransport]] (canal `--apps`, modelo `RemoteApps`), [[AppsView]] (la
pestaña: apps publicadas, abrir una app en el destino, elegir del catálogo)
y [[RemoteAppWindows]] (una ventana nativa por ventana remota). Las tramas
`APPS_*` dan los mismos bytes que el agente (`AppsFramesTest`).

Probado en este PC con el agente real como proceso local (sin SSH), cliente
y destino en el mismo escritorio:

- `AppsTransportLocalTest`: catálogo con Konsole y su icono, las ventanas
  abiertas de verdad, abrir una Konsole desde el cliente y cerrarla desde
  el cliente, y una segunda conexión que conserva las claves de las ventanas.
- Ventana nativa de KCalc: se ve igual que la real, sin sus decoraciones;
  7 + 8 = con clics en la copia da 15 en la real.
- Tamaño: si la real cambia de tamaño, la copia la sigue al píxel. Al
  revés no se pudo probar: el redimensionado sintético de KWin (script o
  arrastre del borde con fake_input) cambia el marco de la ventana Java
  pero AWT no se entera y no vuelve a maquetar. Queda para la prueba desde
  Windows.
- Menús que se salen: el menú «Preferencias» de una KCalc estrecha abrió su
  ventana emergente junto a la copia. Una ventana transparente de AWT no se
  ve en KWin, así que son opacas; con una ventana sintética se comprobó que
  la emergente cae en su sitio y con su contenido.
- Teclado: no se puede probar en el mismo escritorio, porque cada clic hace
  que el agente active la ventana real y la copia pierde el foco.

Pendiente: la prueba real desde el PC Windows con un build canary
(Konsole y Obsidian, teclado con acentos y AltGr, rueda, redimensionar
desde el cliente, microcortes), portapapeles de texto, publicar una app a
mano (hoy solo del catálogo) y HiDPI.

### Primera prueba del usuario, 2026-12-15

Desde la canary de Windows contra este PC, el usuario lo ve funcionar con
Konsole y Obsidian y apunta tres cosas:

- **El cursor no cambiaba de forma** (texto, manita). Arreglado: el agente
  pide a KWin el cursor como metadato del flujo de cada ventana y manda su
  imagen con `CURSOR_SHAPE` (una vez aunque lo den varias ventanas); el
  cliente la pone sobre sus ventanas. Para que cambie al pasar por encima,
  y no solo al hacer clic, la sesión tiene el ajuste «Mover el ratón del
  destino al pasar por encima» (activado por defecto; la ADR lo preveía): el
  ratón del destino sigue al del cliente solo sobre la ventana activa.
  `APPS_HELLO` pasa a la versión 2 con un byte de flags.
- **Lo que queda fuera de la pantalla del host no se podía clicar**, porque
  el ratón del host no sale de las pantallas. Arreglado: si un clic o la
  rueda caen fuera de todas las pantallas, el agente mete antes la ventana
  real en la pantalla que más ocupa (entera si cabe, si no lo justo para
  ese punto). Probado con una KCalc a medio salir por la derecha: se movió
  de x=1800 a x=1670 y la cuenta salió bien.
- **Pendiente, para más adelante (el usuario no quiere investigarlo
  ahora):** cada ventana lleva el marco de Windows encima aunque la app ya
  tenga su propia barra (Obsidian). Arrastrar la barra de Obsidian cambia
  el tamaño en el host pero no mueve la ventana en el cliente. Objetivo:
  detectar las apps que dibujan su propia barra (sin decoración del
  servidor) y entonces no poner el marco del cliente, y que se puedan mover
  y redimensionar desde la barra de la app.

### Android

Hecho y probado por el usuario: [[Aplicaciones remotas en Android]].

### Lo que queda, 2026-12-16

Para cerrar esta tarea:

- [[Forma del cursor en las aplicaciones remotas]],
  [[Ventanas de apps remotas sin el marco del cliente]] y
  [[Prueba de las aplicaciones remotas desde Windows]]: solo falta la prueba del
  usuario.
- [[Portapapeles de texto en las aplicaciones remotas]]: hecho
  ([[ADR-0036 Portapapeles y pantalla propia en las aplicaciones remotas]]),
  falta la prueba del usuario.

Mejoras aparte:

- [[Publicar a mano una app remota]]
- [[Nitidez y escalado HiDPI en las aplicaciones remotas]]: hecho, falta la
  prueba del usuario.
- [[Menús que sobresalen por arriba en las aplicaciones remotas]]
- [[Ocultar en el destino las apps remotas usadas desde el escritorio]]: hecho,
  falta la prueba del usuario.

Ideas sin priorizar:

- [[Devolver su tamaño a la ventana del host al dejar el móvil]]: resuelto con
  la nitidez.
- [[Accesos directos de escritorio a las apps remotas]]
- [[Modo aislado de las aplicaciones remotas]]
- [[Aplicaciones remotas en otros hosts además de KDE Wayland]]
- [[Sonido de las aplicaciones remotas]]

## Cómo probarlo

**Dónde:** la canary de escritorio en Windows, desde el commit `1ad82a9` o
posterior. Destino: `<host-kde>`, un PC con KDE Plasma 6 en Wayland y una
sesión gráfica abierta. La canary instala en el destino su propio agente
canary, que es el que tiene el modo `--apps`.

**Preparación:** en el host, Konsole y Obsidian abiertos en el escritorio.

**Pasos:**

1. En la canary, crear una sesión nueva de tipo «apps» contra `<host-kde>` y
   abrirla.
2. En «Apps del destino», buscar y marcar Konsole y Obsidian. Deben pasar a
   «Apps publicadas» sin reconectar.
3. Cada ventana de Konsole y de Obsidian que esté abierta en el host aparece
   como una ventana propia de Windows, con su título y su icono en la barra
   de tareas, y sin el marco de KDE.
4. En la Konsole del cliente, escribir texto con acentos (`áéíóú ñ`) y con
   AltGr (`@ # [ ] { } \ |`), y usar la rueda para moverse por la salida.
5. En Obsidian, abrir un menú: si se sale de la ventana, debe verse completo
   al lado y responder a los clics.
6. Escribir en el host en la misma ventana: el cliente lo ve al momento, y
   al revés.
7. Redimensionar una ventana desde Windows: al soltar, la del host toma el
   mismo tamaño. Redimensionarla en el host: la del cliente la sigue.
8. Pulsar «abrir» junto a Konsole en la pestaña: se abre una Konsole nueva
   en el host y su ventana en el cliente. Cerrarla desde Windows: se cierra
   también en el host.
9. Cortar la red unos segundos: las ventanas se atenúan con «(reconectando)»
   y al volver siguen en su sitio.
10. Pasar el ratón por una zona de texto y por un enlace de la ventana
    activa: el cursor cambia a cursor de texto y a manita.
11. En el host, dejar una ventana publicada medio fuera de la pantalla y
    hacer clic en esa parte desde el cliente: la ventana entra en la
    pantalla del host y el clic llega a su sitio.

**Qué enviar si falla:** el paso que falló, una captura de las dos ventanas
(la del cliente y la del host), la versión de la canary (Ajustes → Acerca de)
y el texto del error de la pestaña si lo hay.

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

Prueba del usuario desde la canary de Windows contra este PC (KDE Plasma
Wayland), 2026-12-15:

- canary.54: Konsole y Obsidian se ven y se usan como ventanas propias del
  cliente («es maravilloso el resultado»). Encontró los fallos del cursor y
  del clic fuera de pantalla, y la petición del marco del cliente (ver
  «Primera prueba del usuario»).
- canary.55: **el clic en la parte de una ventana que queda fuera de la
  pantalla del host funciona**. **El cursor sigue sin cambiar de forma.**

Lo que queda sigue en dos subtareas, para una sesión nueva:

- [[Forma del cursor en las aplicaciones remotas]]: averiguar por qué el
  cursor no cambia (lo hecho, lo comprobado y las hipótesis están allí).
- [[Ventanas de apps remotas sin el marco del cliente]]: quitar el marco del
  cliente en las apps con barra propia, como Obsidian.

Las dos están hechas y `Por probar` desde el 2026-12-15 (sin publicar aún en
la canary al escribir esto). Los demás pasos de
«Cómo probarlo» (acentos y AltGr, rueda, redimensionar desde Windows, menús,
microcortes) quedan por confirmar en esa misma prueba.

## Resultado

<Se rellena al completar.>
