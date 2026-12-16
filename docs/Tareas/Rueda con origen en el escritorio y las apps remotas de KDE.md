---
Nombre: 'Rueda con origen en el escritorio y las apps remotas de KDE'
Estado: 'Pendiente'
Estado desde: 2026-12-16
Resumen: 'Desde el cliente de Windows, la rueda del ratón no hace nada en el escritorio remoto ni en las apps remotas de un destino KDE Wayland cuando la app que la recibe está hecha con GPUI (titan-agent, Zed). Causa: el agente inyecta la rueda por fake_input (directo o a través del portal) y KWin la entrega como wl_pointer.axis sin axis_source ni axis_value120; GPUI da por hecho que el origen es una rueda mientras nadie diga otra cosa, y en ese caso descarta axis y espera las muescas. Konsole, Firefox y las ventanas Qt sí se desplazan. Propuesta: mandar la rueda por libei (EIS de KWin), con muescas de verdad.'
Decisiones: ''
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-16T23:00:00+01:00
Última modificación: 2026-12-16T23:00:00+01:00
---

# Rueda con origen en el escritorio y las apps remotas de KDE

Continúa [[Scroll del escritorio remoto en KDE]].

## Objetivo

El usuario ve que la rueda no funciona desde la app de Windows contra un
destino KDE Plasma Wayland, ni en el escritorio remoto ni en las apps remotas.
Debe funcionar en cualquier app del destino, como con un ratón físico.

## Diagnóstico

Comprobado el 2026-12-16:

- **Cliente Windows, bien.** Con el runtime y las librerías de la canary.59 en
  Windows 11, AWT y Compose reciben la rueda, también en fracciones de muesca.
- **Agente y KWin, bien con Qt y Firefox.** Con el agente canary.58 por el
  portal, Konsole y una ventana QML se desplazan. Por `fake_input` directo, en
  un KWin anidado, también Firefox. Un intento con Firefox por el portal no se
  movió, pero no es concluyente (estaba arrancando); hay que repetirlo.
- **Lo que recibe la app** (`WAYLAND_DEBUG`): `axis_relative_direction`,
  `axis(…, 15.0)` y `frame`, sin `axis_source` ni `axis_value120`.
- **GPUI** (`gpui_linux/src/linux/wayland/client.rs`): `axis_source` empieza
  valiendo `Wheel`, y con ese valor el evento `axis` se ignora, a la espera de
  `axis_discrete` o `axis_value120`, que aquí no llegan.

La causa en GPUI sale de leer su código y de los eventos capturados. Falta
verlo en una app GPUI en marcha y confirmar con el usuario que es en ella donde
le falla. El protocolo permite omitir `axis_source`, así que GPUI también tiene
parte del fallo.

## Propuesta

Inyectar la rueda por libei: `ConnectToEIS` del portal RemoteDesktop (versión 2)
en el escritorio remoto, y `org.kde.KWin.EIS.RemoteDesktop` en las apps
remotas. Por confirmar con una prueba que KWin entrega entonces `axis_source` y
`axis_value120`. Si EIS no está, queda la vía actual.

## Criterios de finalización

- La rueda desplaza una app GPUI, Konsole y Firefox, en el escritorio remoto y
  en las apps remotas.
- Una muesca mueve lo mismo que una de la rueda física, y el scroll con dos
  dedos desde Android sigue igual de fluido.
- GNOME, wlroots, X11 y Windows no cambian.

## Verificación

## Resultado
