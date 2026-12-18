---
Nombre: 'Sacar arrastrando de las ventanas remotas al cliente'
Estado: 'Pendiente'
Estado desde: 2026-12-18
Resumen: 'Arrastrar un archivo, imagen o texto desde una ventana de app remota y soltarlo fuera, en el cliente: el agente captura el arrastre del destino bajo su puntero y el cliente empieza uno local que trae el contenido por trozos al soltar. Primero KDE; X11 y Windows después.'
Decisiones: '[[ADR-0039 Arrastrar y soltar entre el cliente y el destino]]'
Bloqueada:
  - "[[Soltar en las aplicaciones remotas y el escritorio remoto]]"
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-18T13:00:00+01:00
Última modificación: 2026-12-18T13:00:00+01:00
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
- Android: arrastre global a otra app en pantalla partida.
- X11 y Windows si da tiempo; si no, se anota lo que falta.

## Verificación

- 2026-12-18, prueba de viabilidad en KWin 6 anidado: con un arrastre en
  marcha en una app GTK 4, una superficie `layer-shell` del agente bajo el
  puntero recibe la oferta, lee `text/uri-list` y el texto sin soltar y lo
  cancela; la app de origen ve el arrastre cancelado.

## Resultado

<Se rellena al completar.>
