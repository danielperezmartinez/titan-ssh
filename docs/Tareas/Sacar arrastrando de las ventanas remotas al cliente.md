---
Nombre: 'Sacar arrastrando de las ventanas remotas al cliente'
Estado: 'Por probar'
Estado desde: 2026-12-18
Resumen: 'Arrastrar un archivo, imagen o texto desde una ventana de app remota y soltarlo fuera, en el cliente: el agente captura el arrastre del destino bajo su puntero y el cliente empieza uno local que trae el contenido por trozos al soltar. Primero KDE; X11 y Windows después.'
Decisiones: 'Primero KDE con el cliente de escritorio. Android, X11 y Windows pasan a [[Sacar arrastrando en Android, X11 y Windows]].'
Bloqueada: []
Prueba: 'Arrastrar un archivo de Dolphin remoto al escritorio o al explorador del cliente'
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-18T13:00:00+01:00
Última modificación: 2026-12-21T16:00:00+01:00
---

# Sacar arrastrando de las ventanas remotas al cliente

## Objetivo

Sacar un archivo de Dolphin remoto al escritorio del cliente, o una imagen de
una app remota a una app local, arrastrando. Parte de
[[Arrastrar y soltar entre el cliente y el destino]]. Reutiliza las tramas y
los trozos de [[Soltar en las aplicaciones remotas y el escritorio remoto]].

## Criterios de finalización

- KDE Wayland: el agente captura el arrastre que sale de la ventana y lo
  cancela en el destino; el cliente de escritorio empieza un arrastre local y
  entrega archivos (carpeta temporal), imagen o texto.
- Android, X11 y Windows: en [[Sacar arrastrando en Android, X11 y Windows]].

## Verificación

- 2026-12-18, prueba de viabilidad en KWin 6 anidado: con un arrastre en
  marcha en una app GTK 4, una superficie `layer-shell` del agente bajo el
  puntero recibe la oferta, lee `text/uri-list` y el texto sin soltar y lo
  cancela; la app de origen ve el arrastre cancelado.
- 2026-12-18, `titan-appsprobe` con el paso `dragout`: un archivo y una
  carpeta con subcarpetas arrastrados desde Dolphin llegan enteros por trozos;
  Dolphin queda como estaba, sin menú ni cambios.
- 2026-12-18, de extremo a extremo con la interfaz real (dos KWin anidados):
  arrastrar un archivo desde la ventana remota de Dolphin hasta una app GTK 4
  del cliente la hace recibir `/tmp/titan-ssh-dragged/drag…/desde-cliente.txt`
  con su contenido; con una carpeta, la carpeta entera.
- Encontrado y corregido en la prueba: el evento `selection` del dispositivo
  de datos bloqueaba el bucle de eventos de Wayland (el agente se quedaba sin
  respuesta del compositor cuando el destino tenía algo copiado), y el punto
  del cliente ya estaba fuera de la ventana (ahora se acota a ella).
- Tests: `drop` (ofertas, trozos, cancelar), protocolo en Go y Kotlin,
  `RemoteDrop.dragOut`/`read`.

## Cómo probarlo

**Dónde:** la canary desde el commit `6794f6b` de `main` (o posterior); cliente de escritorio (Linux o Windows) y
destino KDE Plasma 6 en Wayland con el agente de la rama. Sesión de
aplicaciones remotas con Dolphin y el portapapeles en automático o manual.

1. En la ventana remota de Dolphin, pulsar un archivo que no esté
   seleccionado y, sin soltar, sacar el puntero de la ventana hacia el
   escritorio o el explorador del cliente.
2. Soltarlo allí.
   - Debe aparecer el archivo (en el escritorio de Linux, una copia de
     `/tmp/titan-ssh-dragged/…`); en Dolphin remoto no debe moverse nada ni
     salir ningún menú.
3. Repetir con una carpeta y con un texto seleccionado en un editor remoto.

Si falla: `TITAN_AGENT_DEBUG=1` en el agente (líneas «drag out»), una
captura y el sistema del cliente.

## Resultado

Tramas `APPS_DRAG_OUT` y `APPS_DRAG_OFFER`; `wayland.Catch` en el agente y
`drop.Offers` para servir las piezas; en el cliente `RemoteDrop.dragOut` y
`DesktopDragOut` (arrastre AWT con lista de archivos, lista de URI y texto).
