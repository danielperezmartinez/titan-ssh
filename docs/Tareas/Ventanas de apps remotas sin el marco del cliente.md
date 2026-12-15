---
Nombre: 'Ventanas de apps remotas sin el marco del cliente'
Estado: 'Por probar'
Estado desde: 2026-12-15
Resumen: 'En las aplicaciones remotas, cada ventana lleva encima el marco del sistema del cliente (título, minimizar, maximizar, cerrar) aunque la app ya dibuje su propia barra, como Obsidian. Para esas apps, quitar el marco del cliente y que la ventana se mueva y se redimensione desde la barra de la propia app. Hecho; falta la prueba del usuario desde Windows.'
Decisiones: 'El 2026-12-15, en la primera prueba desde Windows, el usuario lo pide y lo deja para una sesión nueva. Idea suya: detectar si la app ya tiene una barra propia que imita a la del sistema y entonces no mostrar la del cliente. Diseño (2026-12-15): la detección la da KWin (marco igual a zona cliente), y el agente no busca dónde está la barra, sino que mira qué hace un clic del cliente a la ventana del host y avisa al cliente para que lo haga con la suya.'
Bloqueada: []
Prueba: 'Desde la canary de Windows, mover, redimensionar, minimizar, maximizar y cerrar Obsidian desde su propia barra, sin el marco de Windows'
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-15T23:05:20+01:00
Última modificación: 2026-12-15T23:45:00+01:00
---

# Ventanas de apps remotas sin el marco del cliente

Subtarea de [[Aplicaciones remotas del host como apps del cliente]]
([[ADR-0034 Aplicaciones remotas en modo espejo]]).

## Objetivo

Hoy el cliente de escritorio ([[RemoteAppWindows]]) abre cada ventana remota
como una ventana decorada del sistema del cliente y pinta dentro solo la zona
de contenido de la remota. Con las apps que dibujan su propia barra (decoración
del lado del cliente, CSD: Obsidian y otras de Electron, GTK con headerbar…)
quedan dos barras: la del cliente encima y la de la app debajo.

Lo observado en la prueba: arrastrar la barra de Obsidian desde el cliente
cambió el tamaño de la ventana en el host, pero no movió la ventana del
cliente. La ventana real del host se mueve, y el cliente no lo sigue.

Lo que se quiere:

- Detectar las ventanas que no llevan decoración del servidor (KWin sabe si
  la decora él: sin decoración, el marco y la zona cliente coinciden).
- Para esas, abrir la ventana del cliente sin decorar (`undecorated`) y
  pintar la ventana entera.
- Que arrastrar la barra de la app mueva la ventana del cliente, y que sus
  bordes y botones (minimizar, maximizar, cerrar) actúen sobre la ventana del
  cliente, no solo sobre la del host.
- Las apps con decoración del servidor (Konsole) siguen como hoy.

## Puntos de partida

- Agente: `agent/internal/apps` (serve.go, kde_linux.go) y
  `agent/internal/kwin` (geometría del marco y de la zona cliente de cada
  ventana).
- Cliente: `shared/src/desktopMain/.../ui/RemoteAppWindows.kt`; el
  protocolo `APPS_*` en `AppsProtocol.kt` y `agent/internal/protocol/apps.go`
  (los dos lados deben dar los mismos bytes: `AppsFramesTest` y
  `apps_test.go`).
- Detectar el movimiento: el agente ya ve la geometría del marco; habría que
  decidir si el cliente mueve su ventana cuando el host la mueve, o si
  interpreta el arrastre de la barra él mismo (zonas de arrastre).

## Cómo funciona

- **Detección:** KWin da la ventana con y sin decoración. Si coinciden, no la
  decora él, y `APPS_WINDOW` lleva la marca `WindowBare`. Un cambio solo cuenta
  si dura medio segundo, porque el tamaño y la decoración llegan por separado y
  el cliente tiene que volver a abrir la ventana.
- **Mover:** ningún protocolo dice qué parte de una ventana es su barra. Si la
  ventana del host empieza a moverse mientras el cliente mantiene pulsado, el
  agente suelta el botón en el host, devuelve la ventana a su sitio y manda
  `APPS_ACTION` mover: desde ahí el cliente mueve su propia ventana con el
  ratón. Seguir a la del host haría un bucle, porque la posición del ratón del
  host se calcula sobre la del cliente.
- **Minimizar, maximizar y restaurar:** si el estado cambia hasta un segundo
  después de un clic del cliente, se le avisa igual. Lo que haga quien está
  sentado en el host se queda en el host. Al volver de minimizada, el foco
  activa también la del host.
- **Maximizada**, la ventana del cliente ocupa el área libre de su pantalla y la
  del host toma ese tamaño; KWin la sigue dando por maximizada, así que la app
  enseña el botón de restaurar.
- **Redimensionar:** el borde de la ventana del cliente (5 dp), no el de la app.
- Vale también para las ventanas con marco: una app que se mueve desde una zona
  vacía (estilo Breeze) mueve la del cliente.

Conocido: las esquinas redondeadas de la app salen con las puntas en negro, y
sin marco no hay acople de ventanas de Windows al arrastrar a un borde.

## Criterios de finalización

- Obsidian se ve desde Windows sin el marco de Windows encima, con su propia
  barra, y se puede mover, redimensionar, minimizar, maximizar y cerrar desde
  ella.
- Konsole (decorada por KWin) sigue con el marco del cliente, como hoy.
- Probado por el usuario desde la canary de Windows.

## Verificación

Banco de pruebas nuevo, sin tocar el escritorio real: un KWin anidado
(`kwin_wayland --virtual --no-lockscreen`) hace de host con su propio puntero, y
`titan-appsprobe -display <socket>` sirve sus ventanas desde el propio proceso
(`-listen` las sirve a un cliente por TCP en loopback). El guion del probe tiene
pasos nuevos: `move` (sin clic), `down` y `up`. Sin `--no-lockscreen` el KWin
anidado se bloquea solo a los pocos minutos y no entrega la entrada.

- Agente contra Obsidian 1.14 y 1.15 reales en el KWin anidado: arrastre,
  arrastre estando maximizada, doble clic en la barra, maximizar, restaurar
  (también con la ventana mayor que la pantalla) y minimizar dan su
  `APPS_ACTION`, y la ventana del host vuelve a su sitio. Una ventana GTK
  también se detecta sin marco.
- Cliente en un segundo KWin anidado: la copia se arrastra 200×100 px y acaba
  exactamente ahí; maximizar, restaurar, despegar, minimizar, volver y
  redimensionar desde tres bordes dejan host y cliente con el mismo tamaño.
- Windows 11 (máquina virtual, pantalla al 150 %): Obsidian sin marco de
  Windows, con los mismos pasos bien; maximizada respeta la barra de tareas.
  Konsole conserva el suyo.
- Cerrar desde el botón de la app no se ha probado aparte.
- Tests: `winops_test.go`, `apps_test.go`, `AppsFramesTest`, `RemoteAppsTest`,
  `WindowMoverTest`.

## Cómo probarlo

**Dónde:** la canary de escritorio en Windows, la primera que se publique con
este cambio en `main`. Destino: `<host-kde>`, un PC con KDE Plasma 6 en
Wayland y una sesión gráfica abierta. La canary instala en el destino su
propio agente canary.

**Preparación:** en el host, Konsole y Obsidian abiertos, con una nota de
Obsidian que tenga un enlace. En la canary, la sesión de tipo «apps» con los dos
publicados.

**Pasos:**

1. Mirar la ventana de Obsidian: no lleva la barra de título de Windows. La de
   Konsole sí.
2. Arrastrar Obsidian por una zona vacía de su barra.
3. Maximizar con su botón, restaurar, maximizar con doble clic en la barra y
   arrastrarla estando maximizada.
4. Minimizar con su botón y volver desde la barra de tareas.
5. Redimensionar desde los bordes y las esquinas.
6. Cerrarla con su botón.

**Qué debe pasar:** la ventana de Windows hace cada cosa, sin saltos. Maximizada
no tapa la barra de tareas. La del host no cambia de sitio al arrastrar.

**Qué enviar si falla:** el paso, una captura de la ventana en Windows y otra
en el host, y la versión de la canary (Ajustes → Acerca de).

## Resultado

Agente: `agent/internal/apps/winops.go` y la versión 3 del protocolo de
aplicaciones remotas. Cliente: [[RemoteAppWindows]] con `WindowMover`.
