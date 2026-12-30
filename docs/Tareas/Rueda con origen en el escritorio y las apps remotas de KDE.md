---
Nombre: 'Rueda con origen en el escritorio y las apps remotas de KDE'
Estado: 'Por probar'
Estado desde: 2026-12-17
Resumen: 'Desde el cliente de Windows, la rueda del ratón no hace nada en el escritorio remoto ni en las apps remotas de un destino KDE Wayland cuando la app que la recibe está hecha con GPUI (titan-agent, Zed). Causa: el agente inyecta la rueda por fake_input (directo o a través del portal) y KWin la entrega como wl_pointer.axis sin axis_source ni axis_value120; GPUI da por hecho que el origen es una rueda mientras nadie diga otra cosa, y en ese caso descarta axis y espera las muescas. Konsole, Firefox y las ventanas Qt sí se desplazan. Arreglo: el agente gira la rueda por el servidor EIS de KWin (protocolo de libei), con muescas de verdad, y si no lo hay sigue por la vía anterior.'
Decisiones: 'El agente habla con el EIS de KWin por D-Bus (connectToEIS) y no por ConnectToEIS del portal: una sesión del portal conectada a EIS deja de aceptar las llamadas Notify, y las apps remotas no tienen sesión del portal. Solo va por ahí la rueda; puntero, botones y teclado no cambian. El cliente EI es propio, en Go, para no depender de libei en el destino.'
Bloqueada: []
Prueba: 'Girar la rueda en titan-agent, Konsole y Firefox desde la app de Windows, en el escritorio remoto y en las apps remotas, y deslizar en titan-agent abierto como app remota en el móvil'
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-16T23:00:00+01:00
Última modificación: 2026-12-21T15:00:00+01:00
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

- **titan-agent en marcha** (su kit de demo, en un KWin anidado): con el puntero
  sobre la lista, ignora las muescas de `fake_input` y se desplaza con las de
  libei.

El protocolo permite omitir `axis_source`, así que GPUI también tiene parte del
fallo.

**Sin explicar:** el usuario cree que por RDP (Remmina) también le fallaba la
rueda, y que no llegaban mayúsculas ni acentos. El servidor RDP de KDE (KRDP) no
usa el código de este proyecto y ya manda la rueda por libei, así que esta causa
no lo explica.

## Cambio

- `agent/internal/ei`: cliente mínimo del protocolo EI, solo para la rueda.
- `kwin.OpenWheel`: pide la conexión a KWin y da `Scroll` en 1/120 de muesca.
- `inject.Portal.Wheel`: si está puesto, la rueda va por él; si falla, por
  `SmoothScroll` como antes. Lo ponen `screen_portal.go` e `input_portal.go` en
  KDE, y `apps.NewKDE`.
- `titan-appsprobe`: paso `scroll`.

## Uso de titan-agent desde el móvil

Añadido el 2026-12-21. Esta tarea responde al supuesto F3 de «titan-agent:
ADR-0026 Frontera con titan-ssh en el uso desde el móvil» (deslizar llega como
rueda en la posición del dedo) y es una **comprobación previa** de «titan-agent:
Tareas/Fase 4 - Interfaz adaptable para usarla desde el móvil». Paraguas:
[[titan-agent desde el móvil con las aplicaciones remotas]].

En el móvil, deslizar en una app remota se manda como rueda (`Scroll`), que el
agente gira por la misma vía de libei, así que el arreglo vale también ahí. Para
la prueba, el agente canary del equipo tiene que estar actualizado a un commit
posterior a `269c06a` (la canary lo actualiza al conectar). El resultado se
apunta aquí y se avisa a titan-agent.


- La rueda desplaza una app GPUI, Konsole y Firefox, en el escritorio remoto y
  en las apps remotas.
- Una muesca mueve lo mismo que una de la rueda física, y el scroll con dos
  dedos desde Android sigue igual de fluido.
- GNOME, wlroots, X11 y Windows no cambian.

## Cómo probarlo

- **Dónde:** app de escritorio en Windows y agente de la canary desde el commit
  `269c06a`, contra un destino con KDE Plasma en Wayland. El cambio está en el
  agente: el destino tiene que haberlo actualizado.
- **Preparación:** titan-agent, Konsole y Firefox abiertos en el destino, con
  contenido que no quepa en la ventana.

1. En una sesión de escritorio remoto, gira la rueda sobre cada una, arriba y
   abajo. Debe desplazarse en el sentido del giro y lo mismo por muesca que con
   un ratón conectado al destino.
2. Repítelo con las tres como apps remotas.
3. Desde Android, desplaza con dos dedos en el escritorio remoto y en el mouse
   pad. Debe ir tan fluido como antes.
4. Desde Android, abre titan-agent como app remota y desliza en vertical sobre
   la lista de sesiones y sobre la conversación. Debe desplazarse siguiendo al
   dedo.

**Si falla**, apunta en qué app, en qué tipo de sesión y la versión del agente.

## Verificación

- `go vet` y `go test -race ./...` del agente en verde, con tests del cliente EI
  (muescas, pausa del dispositivo, ping, servidor sin dispositivo o roto).
- Apps remotas de punta a punta en un KWin anidado (6.8.1), con la sonda contra
  titan-agent: dos muescas arriba y dos cuartos de muesca abajo lo desplazan;
  con la misma sonda sin la vía nueva no se mueve.
- Con libei, KWin entrega `axis_value120` 120 y `axis` 15 por muesca, como una
  rueda física, y Qt recibe 120 de ángulo (antes 180 en las apps remotas).
- Falta: escritorio remoto y mouse pad con el portal en un KDE real, Konsole y
  Firefox por la vía nueva, los dos dedos desde Android y la prueba del usuario.

## Resultado
