---
Nombre: 'Forma del cursor en las aplicaciones remotas'
Estado: 'Pendiente'
Estado desde: 2026-12-15
Resumen: 'En las aplicaciones remotas, el cursor de las ventanas del cliente debería tomar la forma que tiene en el host (cursor de texto, manita…). Está implementado desde la canary 1.6.1-canary.55, pero en la prueba del usuario desde Windows el cursor sigue sin cambiar. Falta averiguar en qué punto se pierde.'
Decisiones: 'El 2026-12-15 el usuario prueba la canary.55 y el cursor no cambia; decide dejarlo para una sesión nueva. El ajuste de sesión «Mover el ratón del destino al pasar por encima» (activado por defecto, solo sobre la ventana activa) existe para que la forma cambie sin hacer clic.'
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-15T23:05:20+01:00
Última modificación: 2026-12-15T23:05:20+01:00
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

## Verificación

<Se rellena al completar: pruebas, build, comprobación real.>

## Cómo probarlo

<Solo al pasar a `Por probar`.>

## Resultado

<Se rellena al completar: qué se hizo finalmente.>
