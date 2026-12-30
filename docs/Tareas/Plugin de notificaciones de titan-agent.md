---
Nombre: 'Plugin de notificaciones de titan-agent'
Estado: 'Planificando'
Estado desde: 2026-12-21
Resumen: 'Plugin pequeño de titan-ssh que avisa en el móvil cuando una sesión de titan-agent (la app hermana de PC) necesita al usuario, sin tener su ventana abierta. Solo notifica: al tocar el aviso se abre titan-agent como aplicación remota, y para ver y responder se usa su ventana. Viene de la bóveda de titan-agent, que lo pasa a titan-ssh.'
Decisiones: 'El usuario quiere conservar las notificaciones de titan-agent en el móvil en un plugin pequeño, y solo eso (2026-12-17, titan-agent: ADR-0023 Rust con GPUI y móvil por las apps remotas de titan-ssh). Es trabajo de titan-ssh según titan-agent: ADR-0026 Frontera con titan-ssh en el uso desde el móvil (supuesto F15), y la tarea pasa a esta bóveda el 2026-12-21.'
Bloqueada:
  - '[[Sistema de plugins]]'
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-21T15:00:00+01:00
Última modificación: 2026-12-21T15:00:00+01:00
---

# Plugin de notificaciones de titan-agent

Parte de [[titan-agent desde el móvil con las aplicaciones remotas]]. Responde al
supuesto F15 de «titan-agent: ADR-0026 Frontera con titan-ssh en el uso desde el
móvil». Sustituye a la tarea «titan-agent: Tareas/Plugin de titan-ssh para las
notificaciones», que se archiva allí.

Aquí «titan-agent» es la app hermana de PC (con su daemon `titan-agentd`), no el
agente de titan-ssh en el destino.

## Objetivo

Recibir en el móvil los avisos de titan-agent sin tener su ventana abierta. Es lo
único que no dan las aplicaciones remotas.

Fuera de alcance: mostrar sesiones, responder desde el plugin o lanzar agentes.

## Por decidir

- **Qué avisa.** Propuesta: cuando una sesión pasa a «te necesita»; quizá
  también al terminar o fallar.
- **Cómo llega al móvil** con titan-ssh en segundo plano, sin un servidor de
  terceros y sin gastar batería. Es lo que más condiciona el diseño. Sin
  servidor de push (coste cero), el aviso solo llega mientras la app tenga una
  conexión con el destino, como en [[Plugin de CLIs de agentes de IA]]; ver
  [[Conexiones en segundo plano según lo que pueda perder cada pestaña]] y
  [[Medir el consumo de batería en segundo plano]].
- **De dónde sale el aviso:** del protocolo local del daemon de titan-agent
  («titan-agent: ADR-0007 Protocolo local de titan-agentd en NDJSON versionado»),
  leído en el destino por el agente de titan-ssh, o de otra vía que titan-agent
  exponga (F15 pone en titan-agent «exponer el aviso»).
- **Qué texto enseña**, que se vería en la pantalla bloqueada.
- **Al tocarlo:** abrir titan-agent como aplicación remota, por el mismo camino
  que el acceso directo del launcher ([[Aplicaciones remotas en Android]]), que
  funciona aunque titan-ssh esté cerrado. Abrir una sesión concreta depende del
  supuesto F16: una vía genérica de titan-agent para abrir una sesión desde fuera,
  que es trabajo de titan-agent y todavía no tiene tarea allí.
- **Relación con [[Plugin de CLIs de agentes de IA]]:** los dos pasan eventos del
  destino a avisos del móvil a través del agente; conviene que compartan el
  camino.

## Criterios de finalización

- Decisión apuntada (en una ADR si cambia el protocolo del agente).
- Un aviso real de titan-agent llega al móvil con titan-ssh en segundo plano, y
  al tocarlo se abre titan-agent como aplicación remota.
- Activar y desactivar el plugin no deja nada en el destino que el usuario no
  haya puesto.

## Verificación

<Se rellena al completar.>

## Resultado

<Se rellena al completar.>
