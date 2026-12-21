---
Nombre: 'Inyectar soltados en wlroots, X11 y Windows'
Estado: 'Pendiente'
Estado desde: 2026-12-18
Resumen: 'Soltar del cliente en un destino wlroots, X11 o Windows como en KDE (hoy esos destinos guardan lo soltado en Descargas), y probar en Android el soltado sobre ventanas de apps remotas y el escritorio remoto.'
Decisiones: '[[ADR-0039 Arrastrar y soltar entre el cliente y el destino]]'
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-18T16:30:00+01:00
Última modificación: 2026-12-18T16:30:00+01:00
---

# Inyectar soltados en wlroots, X11 y Windows

## Objetivo

Parte de [[Arrastrar y soltar entre el cliente y el destino]]. El protocolo, la subida por trozos y el respaldo ya están (ver [[Soltar en las aplicaciones remotas y el escritorio remoto]]); falta inyectar el arrastre en el resto de destinos según la tabla de [[ADR-0039 Arrastrar y soltar entre el cliente y el destino]].

## Criterios de finalización

- wlroots (escritorio remoto): `wayland.Drop` con el puntero virtual
  (`zwlr_virtual_pointer_v1`, movimiento absoluto en coordenadas del
  escritorio) y las salidas de la conexión del capturador.
- X11 (escritorio remoto): fuente XDND propia.
- Windows (ayudante de escritorio): `DoDragDrop` con `SHCreateDataObject` y un
  `IDropSource` en Go; probado en la VM de Windows.
- Android: soltar desde otra app sobre una ventana de app remota y sobre la
  vista del escritorio remoto, probado en el emulador con el banco de apps
  remotas.
- Escritorio remoto en KDE probado de extremo a extremo.

## Verificación

<Se rellena al completar.>

## Resultado

<Se rellena al completar.>
