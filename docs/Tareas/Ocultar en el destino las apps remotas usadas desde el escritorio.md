---
Nombre: 'Ocultar en el destino las apps remotas usadas desde el escritorio'
Estado: 'Por probar'
Estado desde: 2026-12-16
Resumen: 'Que usar una app remota desde la app de escritorio no la ponga en primer plano en el monitor del destino, y poder elegir si se ve allí o no, desde el cliente y delante del destino. Hecho y probado en el banco; falta la prueba del usuario.'
Decisiones: 'Selector por app, oculta por defecto, y atajo global en el destino: [[ADR-0037 Ocultar en el destino las aplicaciones remotas del escritorio]].'
Bloqueada: []
Prueba: 'Usar una app remota desde el escritorio sin que salga en el monitor del destino, y traerla con Ctrl+Alt+Mayús+H delante de él'
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-16T18:23:54+01:00
Última modificación: 2026-12-16T22:42:35+01:00
---

# Ocultar en el destino las apps remotas usadas desde el escritorio

Parte de [[Aplicaciones remotas del host como apps del cliente]].

## Objetivo

Que la pantalla invisible que usa el móvil esté también en la app de escritorio,
sin perder el modo espejo.

## Criterios de finalización

- Se elige por app si se ve en el monitor del destino, y se cambia al momento.
- Se puede cambiar delante del destino, sin tocar el cliente.
- Las ventanas vuelven a su sitio y a su tamaño al acabar la sesión.
- Ninguna ventana que la sesión no publica acaba en la pantalla invisible.

## Cómo probarlo

- **Dónde:** app de escritorio y agente de la canary desde el commit `11f1feb`, contra
  un destino con KDE Plasma en Wayland.
- **Preparación:** una sesión de aplicaciones remotas con dos apps publicadas y
  abiertas en el destino.

1. Conectar y mirar el monitor del destino: las dos apps desaparecen de él.
2. Usarlas desde el cliente: nada pasa a primer plano en el destino.
3. Poner una en «visible» en la pestaña, y volver con Ctrl+Alt+Mayús+H en su
   ventana.
4. Delante del destino, pulsar Ctrl+Alt+Mayús+H dos veces.
5. Abrir una ventana nueva y un diálogo de una app oculta.
6. Cerrar la pestaña.

**Qué debe pasar:** las ventanas van y vuelven con su sitio y su tamaño, y al
cerrar quedan todas en el monitor. En el paso 5, la ventana nueva como mucho se
ve un instante.
**Si falla:** versión de la app, qué monitores y escalas tiene el destino, y
dónde quedó la ventana.

## Verificación

2026-12-16, en KWin 6.8 anidado, con la app de escritorio de Linux como cliente:

- Ocultar, mostrar y volver a ocultar con el selector, con el atajo del cliente y
  con la tecla del destino; sitio y tamaño idénticos a los de partida.
- Al cerrar el cliente y al matar el agente, las ventanas vuelven a su sitio.
- Tras un corte, lo que se trajo con la tecla del destino sigue en el monitor.
- Una ventana mayor que la pantalla invisible la hace crecer.
- Ordenador y móvil a la vez sobre la misma ventana: el móvil se la lleva y la
  devuelve.
- Sin probar: cliente en Windows, un escritorio Plasma completo con varios
  monitores, diálogos, y el destello de una ventana nueva en un monitor real.

## Resultado

<Se rellena al completar.>
