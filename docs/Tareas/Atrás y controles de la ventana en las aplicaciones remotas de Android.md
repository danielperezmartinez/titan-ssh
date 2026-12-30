---
Nombre: 'Atrás y controles de la ventana en las aplicaciones remotas de Android'
Estado: 'Pendiente'
Estado desde: 2026-12-21
Resumen: 'Decidir qué hace el botón o gesto atrás de Android en una app remota y qué controles de la ventana (título, cerrar, maximizar) se ven en el móvil. titan-agent da por hecho que atrás llega como Esc, con lo que vuelve un paso; hoy atrás deja la app remota y en el móvil no se ve ningún control de la ventana.'
Decisiones: ''
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-21T15:00:00+01:00
Última modificación: 2026-12-21T15:00:00+01:00
---

# Atrás y controles de la ventana en las aplicaciones remotas de Android

Parte de [[titan-agent desde el móvil con las aplicaciones remotas]]. Responde a
los supuestos F5 y F12 de «titan-agent: ADR-0026 Frontera con titan-ssh en el
uso desde el móvil».

## Objetivo

Que atrás haga en una app remota lo que espera quien la usa en un móvil, y que se
pueda cerrar o dejar la ventana sin depender de controles que no se ven.

## Punto de partida

- **Atrás.** `RemoteAppActivity` lleva la tarea al fondo
  (`moveTaskToBack`): deja la app remota donde está, como al salir de cualquier
  app. No llega nada al destino.
- **Esc** ya está en la barra de teclas (`esc`, grupo de control).
- **Controles.** La ventana llena la pantalla sin marco: el de KWin se recorta
  (`client_geometry`) y el móvil no pone uno propio; el título y el icono salen
  solo en recientes. Si la app pide minimizarse, la pantalla se va al fondo.
  titan-agent no dibuja controles propios: título, cerrar y maximizar son del
  sistema (F12).
- titan-agent usa Esc para volver un paso: cerrar menú → cancelar editor →
  detalle → conversación → pestaña.

## Por decidir (con el usuario)

- **Qué hace atrás (F5).** Opciones:
  - siempre Esc, y para salir el gesto de inicio o recientes;
  - Esc, y salir con una pulsación larga de atrás o con atrás dos veces seguidas
    sin cambios en la ventana;
  - un ajuste por app publicada («Atrás envía Esc»), activado en las que lo
    usan para volver (titan-agent) y no en las demás.
  Con el gesto atrás predictivo de Android 14+, hay que ver cómo se anima si
  atrás no sale de la actividad.
- **Qué controles se ven (F12).** Ninguno (como ahora), una barra mínima que
  aparece al tocar un borde, o cerrar en un menú de la barra de teclas. Cerrar
  la ventana en el móvil cierra la del host: debe pedir confirmación o estar a
  mano solo de forma deliberada.

## Criterios de finalización

- Decisión del usuario apuntada en `Decisiones`.
- En titan-agent, atrás desde un menú abierto lo cierra, y desde una conversación
  vuelve a la lista, sin salir de la ventana; se sigue pudiendo dejar la app
  remota de una forma evidente.
- Lo decidido para los controles de la ventana funciona con titan-agent y con
  una app con barra propia (Obsidian).
- Probado en el emulador y por el usuario.

## Verificación

<Se rellena al completar.>

## Resultado

<Se rellena al completar.>
