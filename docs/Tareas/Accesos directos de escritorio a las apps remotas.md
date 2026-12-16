---
Nombre: 'Accesos directos de escritorio a las apps remotas'
Estado: 'Planificando'
Estado desde: 2026-12-16
Resumen: 'Idea: accesos directos a las apps publicadas en el menú Inicio de Windows y como .desktop en Linux, como los que ya hay en el inicio de Android.'
Decisiones: ''
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-16T08:22:13+01:00
Última modificación: 2026-12-16T08:22:13+01:00
---

# Accesos directos de escritorio a las apps remotas

Parte de [[Aplicaciones remotas del host como apps del cliente]].

[[ADR-0034 Aplicaciones remotas en modo espejo]] §4 los deja para después.

Idea sin priorizar: antes de empezar, concretarla con el usuario.

## Punto de partida

- El camino común ya existe: `RemoteAppsHub.requests` y `openAppWindow`, que usa
  Android ([[RemoteAppScreen]]).

## Por decidir

- Cómo llega la petición a la app si ya está abierta (instancia única) y cómo se
  crean y borran los accesos con el MSI, winget, deb, rpm y tar.gz.
