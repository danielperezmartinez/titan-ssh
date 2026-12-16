---
Nombre: 'Devolver su tamaño a la ventana del host al dejar el móvil'
Estado: 'En curso'
Estado desde: 2026-12-16
Resumen: 'Al dejar una app remota en Android, la ventana del host vuelve al sitio y al tamaño que tenía. Resuelto con la pantalla invisible de la tarea de nitidez; falta subirlo y la prueba del usuario, que es la misma.'
Decisiones: '[[ADR-0036 Portapapeles y pantalla propia en las aplicaciones remotas]]'
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-16T08:22:13+01:00
Última modificación: 2026-12-16T11:00:00+01:00
---

# Devolver su tamaño a la ventana del host al dejar el móvil

Parte de [[Aplicaciones remotas del host como apps del cliente]].

Limitación aceptada en
[[ADR-0035 Aplicaciones remotas en Android como actividades]].

## Solución

La ventana ya no cambia de tamaño en el monitor: se va a una pantalla invisible
y KWin la devuelve cuando esa pantalla desaparece
([[ADR-0036 Portapapeles y pantalla propia en las aplicaciones remotas]]).

- **Cuándo:** a los 5 segundos de dejar su pantalla en el móvil, al cerrarla o
  al desconectar.
- **Si se pierde la red o el agente muere,** la devuelve KWin.

## Verificación

Comprobado el 2026-12-16 en el banco de pruebas: al salir del móvil y al matar
el agente. La prueba del usuario es el paso 3 de
[[Nitidez y escalado HiDPI en las aplicaciones remotas]].
