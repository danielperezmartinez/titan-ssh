---
Nombre: 'Ventanas de apps remotas sin el marco del cliente'
Estado: 'Pendiente'
Estado desde: 2026-12-15
Resumen: 'En las aplicaciones remotas, cada ventana lleva encima el marco del sistema del cliente (título, minimizar, maximizar, cerrar) aunque la app ya dibuje su propia barra, como Obsidian. Para esas apps, quitar el marco del cliente y que la ventana se mueva y se redimensione desde la barra de la propia app.'
Decisiones: 'El 2026-12-15, en la primera prueba desde Windows, el usuario lo pide y lo deja para una sesión nueva. Idea suya: detectar si la app ya tiene una barra propia que imita a la del sistema y entonces no mostrar la del cliente.'
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-15T23:05:20+01:00
Última modificación: 2026-12-15T23:05:20+01:00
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

## Criterios de finalización

- Obsidian se ve desde Windows sin el marco de Windows encima, con su propia
  barra, y se puede mover, redimensionar, minimizar, maximizar y cerrar desde
  ella.
- Konsole (decorada por KWin) sigue con el marco del cliente, como hoy.
- Probado por el usuario desde la canary de Windows.

## Verificación

<Se rellena al completar: pruebas, build, comprobación real.>

## Cómo probarlo

<Solo al pasar a `Por probar`.>

## Resultado

<Se rellena al completar: qué se hizo finalmente.>
