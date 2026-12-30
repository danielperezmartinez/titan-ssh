---
Nombre: 'Nitidez y escalado HiDPI en las aplicaciones remotas'
Estado: 'En curso'
Estado desde: 2026-12-16
Resumen: 'Que las apps remotas se vean nítidas en pantallas con escalado. En Android la ventana se dibuja a la densidad del móvil en una pantalla invisible del destino; en escritorio se pinta a un píxel por píxel, también con destinos con escalado. Hecho y probado en el banco; falta subirlo y la prueba del usuario.'
Decisiones: '[[ADR-0036 Portapapeles y pantalla propia en las aplicaciones remotas]]'
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-16T08:22:13+01:00
Última modificación: 2026-12-21T15:00:00+01:00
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

## Decidido

En [[ADR-0036 Portapapeles y pantalla propia en las aplicaciones remotas]]: en el
móvil, una pantalla invisible del destino con su tamaño y densidad; en
escritorio, como estaba, corrigiendo los destinos con escalado.

Las líneas finas venían de las uniones entre mosaicos al ampliar. Ahora se
solapan un píxel.

## Uso con titan-agent desde el móvil

Añadido el 2026-12-21. titan-agent da por hecho lo que hace esta tarea: que su
ventana tiene en el móvil unos 450 px lógicos de ancho a la densidad del móvil
(supuesto F1) y que pasa del monitor al móvil y vuelve como un simple cambio de
tamaño (F13), en «titan-agent: ADR-0026 Frontera con titan-ssh en el uso desde el
móvil». Las comprobaciones con titan-agent están en
[[titan-agent desde el móvil con las aplicaciones remotas]].


- Sin líneas visibles entre mosaicos al ampliar.
- Comparación de capturas antes y después en Android y en un escritorio con
  escalado.

## Cómo probarlo

- **Dónde:** app y agente de la canary con este cambio, contra un destino con
  KDE Plasma en Wayland.
- **Preparación:** una sesión de aplicaciones remotas con una app publicada y
  abierta en el destino.

1. Abrir su ventana en el móvil y mirar el texto y los iconos.
2. Sacar el teclado, girar el móvil, abrir un menú y hacer zoom.
3. Salir al inicio del móvil y mirar el monitor del destino a los 5 segundos.
4. Repetir 1 por datos móviles y fijarse en la fluidez.

**Qué debe pasar:** texto tan nítido como el de una app del móvil, sin líneas
entre trozos. La ventana no está en el monitor mientras se usa, y vuelve a su
sitio y a su tamaño al salir.
**Si falla:** captura del móvil, versión de la app y escala del destino.

## Verificación

2026-12-16, contra KWin 6.8 anidado:

- Android (emulador, densidad 3): ventana de 448×878 dp dibujada a 3 píxeles por
  dp y pintada píxel a píxel; teclado en pantalla, giro, menú y vuelta a su
  sitio al salir, comprobados con capturas.
- El destino recupera la ventana también si el agente muere de golpe.
- Escritorio en Linux con el destino al 150 %: texto nítido, clics y menús en su
  sitio.
- Sin probar: el zoom con dos dedos en el emulador, un móvil real y el gasto de
  ancho de banda.

## Resultado

<Se rellena al completar.>
