---
Nombre: 'Tamaño de una ventana remota abierta en dos equipos'
Estado: 'Por probar'
Estado desde: 2026-12-30
Resumen: 'Con la misma ventana remota abierta en dos equipos, el que la tenía maximizada volvía a imponer su tamaño cada vez que el otro lo cambiaba, y en el de pantalla más pequeña la ventana salía cortada. Ahora manda el tamaño el equipo que se está usando, y ninguna ventana se abre mayor que el área libre de su pantalla. Hecho; falta la prueba del usuario con dos equipos.'
Decisiones: 'El tamaño es del equipo donde el usuario entra en la ventana, hace clic, usa la rueda o teclea. El foco solo no basta: cada equipo tiene el suyo, y la ventana sigue enfocada cuando el usuario se levanta.'
Bloqueada: []
Prueba: 'Abrir la misma app remota en dos equipos, maximizada en el de pantalla grande, y usarla desde el pequeño sin que salga cortada'
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-30T22:20:21+01:00
Última modificación: 2026-12-30T22:32:49+01:00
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

## Cómo probarlo

- **Dónde:** canary desde el commit `30b2985`, actualizada en los dos equipos
  cliente (un cliente sin actualizar sigue imponiendo su tamaño). El destino,
  KDE Plasma en Wayland, no necesita nada nuevo.
- **Preparación:** una sesión de aplicaciones remotas con la misma app
  publicada, abierta en un equipo de pantalla grande y en otro de pantalla
  más pequeña.
- **Pasos:**
  1. Maximizar la ventana en el equipo grande y dejarla así.
  2. En el pequeño, entrar en la ventana, hacer clic y escribir.
  3. Volver al grande y hacer clic en su ventana.
  4. Con una app que dibuja su propia barra, maximizar desde esa barra.
- **Qué debe pasar:** en el paso 2 la ventana toma el tamaño del equipo pequeño
  y se queda así; en el 3, el del grande; en el 4 llena la pantalla del cliente.
- **Qué enviar si falla:** en qué paso, una captura de cada equipo y la versión
  de la canary de los dos.

## Resultado

`SizeClaim` (en `ui`, solo escritorio) decide cuándo una ventana pide su
tamaño; [[RemoteAppWindows]] lo usa.
