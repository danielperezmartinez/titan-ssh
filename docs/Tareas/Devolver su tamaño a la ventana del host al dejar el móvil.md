---
Nombre: 'Devolver su tamaño a la ventana del host al dejar el móvil'
Estado: 'Planificando'
Estado desde: 2026-12-16
Resumen: 'Idea: al cerrar o dejar una app remota en Android, devolver a la ventana del host el tamaño que tenía. Hoy se queda con el tamaño del móvil.'
Decisiones: ''
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-16T08:22:13+01:00
Última modificación: 2026-12-16T08:22:13+01:00
---

# Devolver su tamaño a la ventana del host al dejar el móvil

Parte de [[Aplicaciones remotas del host como apps del cliente]].

Limitación aceptada en
[[ADR-0035 Aplicaciones remotas en Android como actividades]].

Idea sin priorizar: antes de empezar, concretarla con el usuario.

## Por decidir

- Cuándo: al cerrar la pantalla, al pasar a segundo plano o al desconectar.
- Quién recuerda el tamaño y la posición: el agente es el único que puede
  restaurarlos si el móvil se queda sin red.
- Qué pasa si alguien la cambió en el host mientras tanto, o estaba
  maximizada.
