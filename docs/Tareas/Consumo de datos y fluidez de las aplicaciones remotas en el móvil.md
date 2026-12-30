---
Nombre: 'Consumo de datos y fluidez de las aplicaciones remotas en el móvil'
Estado: 'Pendiente'
Estado desde: 2026-12-21
Resumen: 'Medir cuántos datos gasta y cómo de fluida va una app remota en el móvil, por Wi-Fi y con datos móviles, sobre todo con apps que repintan a menudo: titan-agent repinta 10 veces por segundo mientras una sesión trabaja. Si gasta o se atasca, limitar lo que se envía. Es una comprobación previa de la Fase 4 de titan-agent.'
Decisiones: ''
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-21T15:00:00+01:00
Última modificación: 2026-12-21T15:00:00+01:00
---

# Consumo de datos y fluidez de las aplicaciones remotas en el móvil

Parte de [[titan-agent desde el móvil con las aplicaciones remotas]]. Responde al
supuesto F14 de «titan-agent: ADR-0026 Frontera con titan-ssh en el uso desde el
móvil»: titan-agent da por hecho que su animación de estado no es un problema de
datos porque titan-ssh limita lo que envía.

## Objetivo

Saber cuánto gasta una app remota en el móvil y que se mueva con fluidez, y
limitarlo si hace falta.

## Punto de partida

- El agente captura cada ventana como mucho cada 33 ms (unos 30 por segundo) y
  cada 100 ms en reposo, solo manda los trozos que cambian y espera el acuse del
  cliente por ventana antes de seguir (`agent/internal/apps/serve.go`). La
  calidad es JPEG 75 por defecto o sin pérdida, según la sesión.
- Desde [[ADR-0036 Portapapeles y pantalla propia en las aplicaciones remotas]]
  la ventana va a la densidad del móvil: con densidad 3, unas 9 veces más píxeles
  que antes. La ADR apunta que no se ha medido cuánto pesa en una red lenta, y
  [[Nitidez y escalado HiDPI en las aplicaciones remotas]] deja sin probar el
  gasto de ancho de banda.
- titan-agent repinta 10 veces por segundo una zona pequeña (el indicador de que
  una sesión trabaja) y, a la vez, el texto que llega de la sesión.

## Comprobación previa de la Fase 4 de titan-agent

Con titan-agent abierto en el móvil y una sesión trabajando unos minutos:

1. Por Wi-Fi y con datos móviles, medir los datos (contador de Android por app, o
   bytes del canal en el agente) con la ventana quieta, con una sesión trabajando
   y desplazándose por la conversación.
2. Apuntar si deslizar y escribir van fluidos o a tirones en cada caso.

Se apunta aquí el resultado y se avisa a titan-agent.

## Posibles límites, si hacen falta

- Bajar la frecuencia de captura de una ventana cuando lo único que cambia es una
  zona pequeña y repetitiva, o con datos móviles.
- Calidad por tipo de red (más compresión con datos).
- No mandar nada mientras la pantalla del móvil está apagada o la app remota no
  está delante.

## Criterios de finalización

- Medidas por Wi-Fi y con datos apuntadas en `Verificación`, con titan-agent
  trabajando y en reposo.
- Si el gasto o los tirones no son razonables, un límite aplicado y medido otra
  vez, sin que se note al usar la ventana.
- La comprobación previa comunicada a titan-agent.

## Verificación

<Se rellena al completar.>

## Resultado

<Se rellena al completar.>
