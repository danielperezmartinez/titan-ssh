---
Nombre: 'Modo aislado de las aplicaciones remotas'
Estado: 'Planificando'
Estado desde: 2026-12-16
Resumen: 'Idea: abrir una app remota en una pantalla invisible del agente, sin mostrarla en el escritorio del host ni compartir su puntero. Sería una opción por app junto al modo espejo.'
Decisiones: ''
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-16T08:22:13+01:00
Última modificación: 2026-12-16T08:22:13+01:00
---

# Modo aislado de las aplicaciones remotas

Parte de [[Aplicaciones remotas del host como apps del cliente]].

El usuario decidió el 2026-12-13 empezar por el modo espejo y dejar este para
después como opción por app. Necesita su propia ADR
([[ADR-0034 Aplicaciones remotas en modo espejo]] §5).

Idea sin priorizar: antes de empezar, concretarla con el usuario.

## Por decidir

- Qué compositor la aloja: uno propio del agente o un KWin virtual anidado, que
  ya se usa como banco de pruebas.
- Las apps de instancia única (como Obsidian) abren su ventana en la que ya
  está en marcha, no en la pantalla aislada.
- Valdría también para hosts sin sesión gráfica abierta.
