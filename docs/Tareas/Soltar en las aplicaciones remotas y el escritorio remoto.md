---
Nombre: 'Soltar en las aplicaciones remotas y el escritorio remoto'
Estado: 'En curso'
Estado desde: 2026-12-18
Resumen: 'Soltar texto, imágenes y archivos del cliente (escritorio o Android) sobre una ventana de app remota o el escritorio remoto: el agente los sube por trozos a una carpeta privada del destino y los suelta allí con un arrastre real (KDE y wlroots en Wayland, X11, Windows), o los deja en Descargas donde no se puede (GNOME).'
Decisiones: '[[ADR-0039 Arrastrar y soltar entre el cliente y el destino]]. Límite de 1 GiB por soltado y respaldo en Descargas, elegidos por el usuario el 2026-12-18.'
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-18T13:00:00+01:00
Última modificación: 2026-12-18T13:00:00+01:00
---

# Soltar en las aplicaciones remotas y el escritorio remoto

## Objetivo

Arrastrar desde el Explorador, Dolphin o un navegador del cliente a una app
remota (el chat de una app, una carpeta de Dolphin) y que esta lo reciba como
si se hubiera soltado allí. Parte de
[[Arrastrar y soltar entre el cliente y el destino]].

## Criterios de finalización

- Protocolo: tramas `APPS_DROP*` (tipos 60–67), apps versión 7, bit 2 de
  `SCREEN_HELLO`/`APPS_HELLO`/`APPS_READY`, con tests en Go y en Kotlin.
- Agente: subida por trozos a la carpeta de soltados, limpieza de 24 h, límite
  de 1 GiB, inyección en KDE Wayland (apps y escritorio), wlroots, X11 y
  Windows, y respaldo en Descargas.
- Cliente de escritorio: soltar sobre una ventana de app remota y sobre el
  escritorio remoto, con progreso, cancelar y avisos.
- Android: soltar desde otra app en pantalla partida sobre una app remota y
  sobre el escritorio remoto.
- Probado de verdad: KWin anidado (apps y escritorio), contenedor X11, VM de
  Windows, emulador de Android.

## Verificación

- 2026-12-18, prueba de viabilidad en KWin 6 anidado: el agente suelta un
  archivo y un texto sobre una app GTK 4 con una superficie `layer-shell`
  transparente, `fake_input` y `start_drag`; sobre el escritorio vacío acaba
  en «rechazado».

## Resultado

<Se rellena al completar.>
