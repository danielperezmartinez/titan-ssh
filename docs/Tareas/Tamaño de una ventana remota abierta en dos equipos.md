---
Nombre: 'Tamaño de una ventana remota abierta en dos equipos'
Estado: 'En curso'
Estado desde: 2026-12-30
Resumen: 'Con la misma ventana remota abierta en dos equipos, el que la tenía maximizada volvía a imponer su tamaño cada vez que el otro lo cambiaba, y en el de pantalla más pequeña la ventana salía cortada. Ahora manda el tamaño el equipo que se está usando, y ninguna ventana se abre mayor que el área libre de su pantalla. En la rama apps-size-owner, sin subir.'
Decisiones: 'El tamaño es del equipo donde el usuario entra en la ventana, hace clic, usa la rueda o teclea. El foco solo no basta: cada equipo tiene el suyo, y la ventana sigue enfocada cuando el usuario se levanta.'
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-30T22:20:21+01:00
Última modificación: 2026-12-30T22:20:21+01:00
---

# Tamaño de una ventana remota abierta en dos equipos

Relacionada con [[Aplicaciones remotas del host como apps del cliente]] y
[[Ventanas de apps remotas sin el marco del cliente]].

## Objetivo

Poder dejar una app remota abierta en un equipo y seguir usándola en otro con
la pantalla más pequeña, sin que se vea cortada.

Lo observado el 2026-12-30, con la ventana maximizada en un cliente Windows y
abierta también en un portátil Linux con qtile en X11: al cambiar el tamaño en
el destino, el portátil pedía el suyo a los 0,5 s y, 0,2 s después, la ventana
volvía al tamaño de una maximizada a 1080p. Al cerrar la conexión de Windows,
el tamaño del portátil se mantuvo.

## Criterios de finalización

- Con la ventana en dos equipos, toma el tamaño del que se está usando, y al
  volver al otro, el de ese.
- Una ventana remota mayor que la pantalla del cliente se abre dentro de ella.
- Maximizar desde la barra de la propia app sigue llenando la pantalla del
  cliente.

## Verificación

El 2026-12-30 pasan los 615 tests de escritorio (6 nuevos, de `SizeClaim`) y
compila la app de escritorio. Falta probarlo con dos equipos reales.

## Resultado

`SizeClaim` (en `ui`, solo escritorio) decide cuándo una ventana pide su
tamaño; [[RemoteAppWindows]] lo usa.
