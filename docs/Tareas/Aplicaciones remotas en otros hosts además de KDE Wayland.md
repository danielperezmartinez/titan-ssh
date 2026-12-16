---
Nombre: 'Aplicaciones remotas en otros hosts además de KDE Wayland'
Estado: 'Planificando'
Estado desde: 2026-12-16
Resumen: 'Idea: llevar el modo espejo a hosts wlroots, GNOME, X11 y Windows. Hoy solo funciona con KDE Plasma en Wayland.'
Decisiones: ''
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-16T08:22:13+01:00
Última modificación: 2026-12-16T08:22:13+01:00
---

# Aplicaciones remotas en otros hosts además de KDE Wayland

Parte de [[Aplicaciones remotas del host como apps del cliente]].

Fuera de [[ADR-0034 Aplicaciones remotas en modo espejo]] (§5); cada host será
un backend del agente, con su ADR o su subtarea.

Idea sin priorizar: antes de empezar, concretarla con el usuario.

## Vías apuntadas en la ADR

- wlroots: `ext-foreign-toplevel-list` y `ext-image-copy-capture`.
- X11: Composite.
- GNOME y Windows: sin vía estudiada.

## Por decidir

- Qué host va primero, según los que use el usuario.
