---
Nombre: 'Nitidez y escalado HiDPI en las aplicaciones remotas'
Estado: 'Pendiente'
Estado desde: 2026-12-16
Resumen: 'Que las apps remotas se vean nítidas en pantallas con escalado. En Android la ventana del host tiene un píxel por dp y se amplía: el texto pierde nitidez y se distinguen líneas finas. En escritorio, HiDPI está sin resolver.'
Decisiones: ''
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-16T08:22:13+01:00
Última modificación: 2026-12-16T08:22:13+01:00
---

# Nitidez y escalado HiDPI en las aplicaciones remotas

Parte de [[Aplicaciones remotas del host como apps del cliente]].

## Objetivo

Texto nítido en el móvil y en monitores con escalado, sin que la app se vea
diminuta.

## Punto de partida

- Android pide la ventana en dp (`phoneWindowSize`, en `RemoteAppPane.kt`) y la
  amplía unas tres veces en el móvil de pruebas.
- Las líneas finas se ven en las capturas del emulador al ampliar (2026-12-16).
  Se sospecha de las uniones entre mosaicos; sin comprobar.
- El escritorio pinta la ventana a escala 1.

## Por investigar

- Si KWin deja pedir el stream de una ventana a más escala que la de su
  pantalla, y si las apps se redibujan o solo se amplían.
- Alternativa sencilla: pedir una ventana mayor y dejar que el usuario elija el
  tamaño, a cambio de controles más pequeños.
- El coste en ancho de banda, que crece con los píxeles.

## Criterios de finalización

- Sin líneas visibles entre mosaicos al ampliar.
- Comparación de capturas antes y después en Android y en un escritorio con
  escalado.

## Verificación

<Se rellena al completar.>

## Resultado

<Se rellena al completar.>
