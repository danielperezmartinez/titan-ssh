---
Nombre: 'Forma del cursor en las aplicaciones remotas'
Estado: 'Por probar'
Estado desde: 2026-12-15
Resumen: 'En las aplicaciones remotas, el cursor de las ventanas del cliente debería tomar la forma que tiene en el host (cursor de texto, manita…). Está implementado desde la canary 1.6.1-canary.55, pero en la prueba del usuario desde Windows el cursor seguía sin cambiar. Causa: Compose da por iguales dos cursores propios cualesquiera y se quedaba con el primero. Arreglado poniendo el cursor directamente en el componente de AWT; falta la prueba del usuario.'
Decisiones: 'El 2026-12-15 el usuario prueba la canary.55 y el cursor no cambia; decide dejarlo para una sesión nueva. El ajuste de sesión «Mover el ratón del destino al pasar por encima» (activado por defecto, solo sobre la ventana activa) existe para que la forma cambie sin hacer clic.'
Bloqueada: []
Prueba: 'Desde la canary de Windows, pasar el ratón sin clic por texto y por un enlace de Obsidian y por Konsole: cursor de texto y manita'
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-15T23:05:20+01:00
Última modificación: 2026-12-15T23:45:00+01:00
---

# Forma del cursor en las aplicaciones remotas

Subtarea de [[Aplicaciones remotas del host como apps del cliente]]
([[ADR-0034 Aplicaciones remotas en modo espejo]]).

## Objetivo

Que al pasar el ratón por una ventana remota desde el cliente, el cursor
tenga la forma que la app pide en el host: cursor de texto en una zona de
texto, manita en un enlace, flechas en un borde.

## Qué hay hecho (commit `58d30d4`, canary.55)

- **Agente** (`agent/internal/apps`): el flujo de cada ventana se pide a KWin
  con `kwin.PointerMetadata`. `kdeCapture.Cursor()` lee el cursor de los
  metadatos de PipeWire y `serveWindow` manda `CURSOR_SHAPE` cuando cambia su
  `Serial`. `sendCursor` evita repetir la misma imagen cuando varias ventanas
  la dan.
- **Ratón al pasar por encima:** KWin solo da la forma del cursor real del
  host, y el ratón del host antes solo se movía al pulsar, arrastrar o usar
  la rueda. `APPS_HELLO` versión 2 lleva un byte de flags; con
  `AppsHover` (`AppsSettings.hover`, activado por defecto),
  `hoverPointer` mueve el ratón del host al pasar por encima, pero solo si
  la ventana es la del último `APPS_FOCUS` y está activa en el host.
- **Cliente** (`RemoteApps.cursor`, `RemoteAppWindows.awtCursor`): la imagen
  se convierte en un cursor propio de AWT del tamaño que pide el sistema y se
  pone con `pointerHoverIcon` en el lienzo de cada ventana y de sus menús.
- Tests: `TestCursorShapeOnceAcrossWindows`,
  `TestHoverFollowsOnlyWhenAskedAndFocused`,
  `RemoteAppsTest.keeps_the_pointer_image_the_agent_sends`.

## Lo comprobado y lo que no

- Con `titan-appsprobe` en este PC, KWin sí manda el cursor por el flujo de
  una ventana: llegó un `CURSOR_SHAPE` de 32×32 con el punto activo en 4,4 (la
  flecha) al hacer clic en una KCalc. **No** se comprobó que llegue una forma
  distinta (texto, manita), ni que llegue al pasar por encima sin clic.
- No se vio el cursor en Windows. En la prueba del usuario no cambió.

## Hipótesis por mirar, de más a menos probable

1. **El ratón del host no se mueve al pasar por encima.** `hoverPointer`
   exige que la ventana sea la del último `APPS_FOCUS` y que KWin la dé por
   activa (`Window.Active`). Si el cliente no manda `APPS_FOCUS` al entrar o el
   indicador de activa no se actualiza, no hay movimiento y la forma no
   cambia. Mirar con `TITAN_AGENT_DEBUG=1` en el agente del host.
2. **KWin no manda la imagen nueva.** Puede que el metadato del cursor de un
   flujo de ventana dé la posición pero no la imagen cuando cambia la forma,
   o solo al entrar. Mirar si salen líneas `apps: cursor …` distintas en el
   registro del agente al pasar por texto y enlaces.
3. **El cliente no la aplica.** `pointerHoverIcon` con un `PointerIcon`
   nuevo puede no tomar efecto hasta el siguiente movimiento o al entrar en
   el componente; o `Toolkit.createCustomCursor` falla en Windows y cae en el
   cursor por defecto (`awtCursor` se traga el error).
4. **La sesión guardada antes de la canary.55** no tiene el campo `hover` y
   toma el valor por defecto (activado); comprobarlo en el editor de la
   sesión.

Para mirar 1 y 2 sin Windows: el modo `--apps` con `titan-appsprobe`, que
habría que ampliar para mandar `APPS_FOCUS` y movimientos sin clic.

## Criterios de finalización

- Desde Windows, en Konsole y en Obsidian, el cursor cambia a cursor de texto
  sobre el texto y a manita sobre un enlace, sin hacer clic.
- Con el ajuste de pasar por encima desactivado, el ratón del host no se
  mueve sin clic.
- Probado por el usuario desde la canary de Windows.

## Causa

La tercera hipótesis. El agente mandaba bien cada forma (comprobado al pasar
por encima sin clic y al cambiar entre ventanas) y el cliente la recibía, pero
`Modifier.pointerHoverIcon` no la ponía: `AwtCursor.equals` de Compose compara
solo `Cursor.getType()`, que es el mismo para todos los cursores propios. El
primero se aplicaba (era la flecha) y los siguientes contaban como «el mismo».

## Verificación

Banco de pruebas nuevo, sin tocar el escritorio real: un KWin anidado
(`kwin_wayland --virtual --no-lockscreen`) hace de host con su propio puntero, y
`titan-appsprobe -display <socket>` sirve sus ventanas desde el propio proceso
(`-listen` las sirve a un cliente por TCP en loopback). El guion del probe tiene
pasos nuevos: `move` (sin clic), `down` y `up`. Sin `--no-lockscreen` el KWin
anidado se bloquea solo a los pocos minutos y no entrega la entrada.

- KWin anidado como host y otro como cliente: con la versión anterior, el
  cliente recibe la forma de texto y su cursor sigue en flecha. Con el
  arreglo, flecha → texto → flecha → texto en Konsole, y flecha → texto →
  manita → texto en una nota de Obsidian, todo sin clic.
- Windows 11 (máquina virtual, pantalla al 150 %), leyendo el cursor real del
  sistema: texto, manita en el enlace y flecha en la barra lateral.
- El ajuste de pasar por encima desactivado lo cubre
  `TestHoverFollowsOnlyWhenAskedAndFocused`.

## Cómo probarlo

**Dónde:** la canary de escritorio en Windows, la primera que se publique con
este cambio en `main`. Destino: `<host-kde>`, un PC con KDE Plasma 6 en
Wayland y una sesión gráfica abierta. La canary instala en el destino su
propio agente canary.

**Preparación:** en el host, Konsole y Obsidian abiertos, con una nota de
Obsidian que tenga un enlace. En la canary, la sesión de tipo «apps» con los dos
publicados.

**Pasos:**

1. En la ventana de Obsidian de Windows, pasar el ratón por el texto de la
   nota, sin hacer clic.
2. Pasarlo por el enlace, y luego por la lista de ficheros.
3. Pasar a la ventana de Konsole (un clic para activarla) y mover el ratón por
   la terminal y por su barra de menús.

**Qué debe pasar:** cursor de texto sobre el texto y la terminal, manita sobre
el enlace, flecha en lo demás. Solo cambia sobre la ventana activa.

**Qué enviar si falla:** el paso, una captura de la ventana en Windows y otra
en el host, y la versión de la canary (Ajustes → Acerca de).

## Resultado

El cursor lo pone `ShownPointer` (en [[RemoteAppWindows]]) sobre el componente
de AWT, sin `pointerHoverIcon`. De paso, dos ventanas que se abrían a la vez
podían cortar la conexión al empezar (el agente creaba sus flujos de PipeWire
en otro orden que sus números); ahora se crean de uno en uno.
