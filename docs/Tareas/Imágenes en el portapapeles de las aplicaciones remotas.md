---
Nombre: 'Imágenes en el portapapeles de las aplicaciones remotas'
Estado: 'En curso'
Estado desde: 2026-12-17
Resumen: 'Copiar una imagen en el cliente (una captura en Windows, por ejemplo) y pegarla en una app remota, y al revés.'
Decisiones: '[[ADR-0038 Portapapeles con imágenes y modo por sesión]]'
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-17T17:35:00+01:00
Última modificación: 2026-12-17T17:35:00+01:00
---

# Imágenes en el portapapeles de las aplicaciones remotas

## Objetivo

Que Ctrl+V en una ventana remota pegue una imagen copiada en el cliente, y que
una imagen copiada en la app remota quede en el portapapeles del cliente, en
Windows, Linux y Android. Amplía
[[Portapapeles de texto en las aplicaciones remotas]].


## Criterios de finalización

- Una captura copiada en Windows se pega en una app del destino (KDE Wayland), y al revés.
- Lo mismo en la app de escritorio de Linux y en Android.
- Mover el ratón y escribir sigue fluido mientras viaja una imagen grande.
- Con una app o un agente anteriores, el texto sigue funcionando como antes.
- Comprobado si Claude Code, en una terminal publicada, pega la imagen con Ctrl+V.

## Verificación

<Se rellena al completar.>

## Resultado

<Se rellena al completar.>
