---
Nombre: 'Portapapeles de texto en las aplicaciones remotas'
Estado: 'Pendiente'
Estado desde: 2026-12-16
Resumen: 'Copiar texto en una app remota y pegarlo en el cliente, y al revés. Hoy el portapapeles no se comparte: lo copiado se queda en el host, y en Android la tecla Pegar solo teclea allí el texto del móvil. Es un criterio de finalización de la tarea principal. Es lo siguiente que se propone hacer.'
Decisiones: ''
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-16T08:22:13+01:00
Última modificación: 2026-12-16T08:22:13+01:00
---

# Portapapeles de texto en las aplicaciones remotas

Parte de [[Aplicaciones remotas del host como apps del cliente]].

## Objetivo

Que Ctrl+C en una ventana remota deje el texto en el portapapeles del cliente,
y que Ctrl+V pegue en ella lo copiado en el cliente, en escritorio y en Android.

## Punto de partida

- El agente y las tramas `APPS_*` no tienen nada de portapapeles: hará falta
  ampliar el protocolo y decidir cómo conviven versiones distintas de app y
  agente.
- En KWin, los candidatos son `ext-data-control-v1` y
  `wlr-data-control-unstable-v1`. Sin comprobar todavía en Plasma 6.8.
- En Android, `KeyBarAction.Paste` teclea el texto (`MousepadTyping.pasted`);
  sirve de alternativa si el host no deja escribir en su portapapeles.
- [[ADR-0034 Aplicaciones remotas en modo espejo]] deja fuera lo que no sea
  texto.

## Por decidir

- Seguridad: cuándo se envía el portapapeles del cliente al host (solo al pegar
  o en cada cambio). Puede llevar contraseñas; respetar las marcas de contenido
  sensible de los gestores de contraseñas. Límite de tamaño.
- Android solo deja leer el portapapeles con la app delante.
- Si conviene compartirlo también con el escritorio remoto.

## Criterios de finalización

- Copiar y pegar texto con acentos y varias líneas en los dos sentidos, desde
  Windows y desde Android, contra KDE Wayland.
- Sin bucles entre los dos portapapeles, y nada de su contenido en los logs.

## Verificación

<Se rellena al completar.>

## Resultado

<Se rellena al completar.>
