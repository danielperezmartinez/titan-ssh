---
Nombre: 'Sacar arrastrando en Android, X11 y Windows'
Estado: 'Pendiente'
Estado desde: 2026-12-18
Resumen: 'Sacar arrastrando de una ventana remota en Android (arrastre global a otra app) y desde destinos X11 y Windows; hoy solo funciona desde KDE hacia el cliente de escritorio.'
Decisiones: '[[ADR-0039 Arrastrar y soltar entre el cliente y el destino]]'
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-18T16:30:00+01:00
Última modificación: 2026-12-18T16:30:00+01:00
---

# Sacar arrastrando en Android, X11 y Windows

## Objetivo

Parte de [[Arrastrar y soltar entre el cliente y el destino]]. Completa [[Sacar arrastrando de las ventanas remotas al cliente]], que lo hace en KDE con el cliente de escritorio.

## Criterios de finalización

- Android: al salir del borde de la ventana remota con el dedo, arrastre
  global (`startDragAndDrop` con `DRAG_FLAG_GLOBAL`) con URI de contenido de
  un proveedor propio.
- X11: ventana XDND propia bajo el puntero que recibe la oferta.
- Windows: `IDropTarget` en una ventana del ayudante.
- Probado en el emulador, un contenedor X11 y la VM de Windows.

## Verificación

<Se rellena al completar.>

## Resultado

<Se rellena al completar.>
