---
Nombre: 'titan-agent desde el móvil con las aplicaciones remotas'
Estado: 'Pendiente'
Estado desde: 2026-12-21
Resumen: 'Tarea paraguas: lo que titan-ssh tiene que cumplir para que la app de PC titan-agent (la app hermana en Rust y GPUI, no el agente de titan-ssh) se use desde el móvil abriendo su ventana como aplicación remota. Recoge los supuestos F1–F16 de la ADR-0026 de titan-agent, dice qué tarea responde a cada uno y tiene las comprobaciones que no necesitan tarea propia (tamaño y densidad, toque como clic, paso del monitor al móvil). Incluye cómo probar titan-agent de punta a punta sin móvil con titan-appsprobe.'
Decisiones: 'Principio acordado con el usuario el 2026-12-21 (titan-agent: ADR-0026 Frontera con titan-ssh en el uso desde el móvil, en Propuesta): titan-agent nunca sabe que está en un móvil y solo reacciona al ancho de su ventana y a la entrada que recibe; lo que necesite el móvil lo cumple titan-ssh o una función genérica de titan-agent. En titan-ssh no se añade nada específico de titan-agent: cada supuesto se resuelve para cualquier app remota.'
Bloqueada:
  - '[[Rueda con origen en el escritorio y las apps remotas de KDE]]'
  - '[[Teclado del móvil en las aplicaciones remotas]]'
  - '[[Atrás y controles de la ventana en las aplicaciones remotas de Android]]'
  - '[[Portapapeles de texto en las aplicaciones remotas]]'
  - '[[Imágenes en el portapapeles de las aplicaciones remotas]]'
  - '[[Diálogos, carpetas y enlaces que abre una aplicación remota]]'
  - '[[Consumo de datos y fluidez de las aplicaciones remotas en el móvil]]'
  - '[[Plugin de notificaciones de titan-agent]]'
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-21T15:00:00+01:00
Última modificación: 2026-12-21T15:00:00+01:00
---

# titan-agent desde el móvil con las aplicaciones remotas

Parte de [[Aplicaciones remotas en Android]] y de
[[Aplicaciones remotas del host como apps del cliente]].

**Ojo con el nombre.** Aquí «titan-agent» es la **app hermana** de PC (Rust y
GPUI, con su daemon `titan-agentd`), que tiene su propio repositorio y su propia
bóveda. No es el agente de titan-ssh en el destino, cuyo binario también se llama
`titan-agent`; en esta nota a ese se le llama «el agente».

## Objetivo

titan-agent deja de tener un plugin de Android que repita su interfaz: desde el
móvil se usa su propia ventana, abierta con las aplicaciones remotas
(titan-agent: ADR-0023 Rust con GPUI y móvil por las apps remotas de titan-ssh).
titan-agent adapta su ventana a pantallas estrechas en «titan-agent:
Tareas/Fase 4 - Interfaz adaptable para usarla desde el móvil», y lo que da por
hecho de titan-ssh está en «titan-agent: ADR-0026 Frontera con titan-ssh en el
uso desde el móvil» (supuestos F1–F16, en Propuesta).

Esta tarea es el lado de titan-ssh: que cada supuesto se cumpla para cualquier app
remota, con titan-agent como caso de prueba. Las referencias a la bóveda de
titan-agent van como texto, porque los wikilinks no cruzan bóvedas.

## Supuestos y quién responde

| F | Supuesto de titan-agent | En titan-ssh |
| --- | --- | --- |
| F1 | ventana de unos 450 px lógicos de ancho, con 44 px cómodos al dedo y texto de 12 px legible | esta tarea («Comprobaciones») |
| F2 | un toque es un clic izquierdo en ese punto, sin «pasar por encima» antes | esta tarea («Comprobaciones») |
| F3 | deslizar es rueda en la posición del dedo | [[Rueda con origen en el escritorio y las apps remotas de KDE]] |
| F4 | sin pulsación larga, clic derecho, arrastrar ni pasar el ratón | de titan-agent; titan-ssh no cambia nada |
| F5 | atrás de Android llega como Esc | [[Atrás y controles de la ventana en las aplicaciones remotas de Android]] |
| F6 | el teclado se abre y se cierra según el foco del campo | [[Teclado del móvil en las aplicaciones remotas]] |
| F7 | texto compuesto como texto; Enter, Retroceso, flechas y Ctrl+tecla como teclas | [[Teclado del móvil en las aplicaciones remotas]] |
| F8 | con el teclado abierto, la ventana encoge al alto visible | [[Teclado del móvil en las aplicaciones remotas]] |
| F9 | portapapeles en los dos sentidos, texto e imágenes | [[Portapapeles de texto en las aplicaciones remotas]] y [[Imágenes en el portapapeles de las aplicaciones remotas]] |
| F10 | los diálogos del sistema se ven en el móvil, o hay otra vía (fotos del móvil a una carpeta del equipo) | [[Diálogos, carpetas y enlaces que abre una aplicación remota]] |
| F11 | titan-ssh decide si un enlace se abre en el móvil | [[Diálogos, carpetas y enlaces que abre una aplicación remota]] |
| F12 | la decoración la pone el sistema; falta decidir qué se ve en el móvil | [[Atrás y controles de la ventana en las aplicaciones remotas de Android]] |
| F13 | la ventana pasa del monitor al móvil y vuelve; titan-agent solo ve un cambio de tamaño | esta tarea («Comprobaciones»), sobre [[Nitidez y escalado HiDPI en las aplicaciones remotas]], [[Devolver su tamaño a la ventana del host al dejar el móvil]] y [[Tamaño de una ventana remota abierta en dos equipos]] |
| F14 | repintar 10 veces por segundo no es un problema de datos | [[Consumo de datos y fluidez de las aplicaciones remotas en el móvil]] |
| F15 | aviso de «te necesita» sin la ventana abierta; al tocarlo se abre titan-agent como aplicación remota | [[Plugin de notificaciones de titan-agent]] |
| F16 | abrir una sesión concreta desde fuera | de titan-agent, todavía sin tarea allí; lo usaría [[Plugin de notificaciones de titan-agent]] |

## Comprobación previa de la Fase 4 de titan-agent

Antes de diseñar su ventana estrecha, titan-agent necesita saber si hoy, desde el
móvil, se puede deslizar, escribir y usarla con fluidez. Esas comprobaciones son
de titan-ssh:

- [ ] **Deslizar desplaza** (punto 3, F3): [[Rueda con origen en el escritorio y las apps remotas de KDE]].
- [ ] **Escribir con acentos** en el campo de titan-agent (punto 6, F7):
  [[Teclado del móvil en las aplicaciones remotas]], sección «Comprobación previa».
- [ ] **Fluidez y datos**, por Wi-Fi y con datos móviles (punto 13, F14):
  [[Consumo de datos y fluidez de las aplicaciones remotas en el móvil]].

El resultado de cada una se apunta en su tarea y se avisa a titan-agent.

## Comprobaciones

Lo que debería cumplirse ya, por lo hecho en las aplicaciones remotas de Android,
y no necesita tarea propia salvo que falle.

- **F1, escala y densidad.** La ventana va a una pantalla invisible del destino
  con el tamaño del móvil en dp y su densidad
  ([[ADR-0036 Portapapeles y pantalla propia en las aplicaciones remotas]]), así
  que titan-agent ve unos 450 px lógicos de ancho. Falta ver con titan-agent en
  un móvil real que una zona de 44 px se toca sin fallar y que el texto de 12 px
  se lee sin zoom.
- **F2, toque como clic.** El toque manda la posición y luego pulsar y soltar el
  botón izquierdo en ese punto (`RemoteAppScreen`, [[ADR-0035 Aplicaciones remotas en Android como actividades]]
  punto 5). Falta comprobar que GPUI no necesita un movimiento previo, con algo de
  tiempo, para dar el clic al elemento correcto: que el primer toque sobre un
  botón de titan-agent lo pulse. Mantener sigue siendo clic derecho y mantener y
  mover, arrastrar; titan-agent no los usa (F4) y no molestan.
- **F13, monitor y móvil.** Al abrir la ventana en el móvil pasa a la pantalla
  invisible y, a los 5 segundos de dejarla, vuelve a su sitio y a su tamaño en
  el monitor. Falta comprobar con titan-agent que cambia de disposición en vivo
  en los dos sentidos sin perder lo que se estaba escribiendo.

## Probar titan-agent de punta a punta sin móvil

Pregunta de titan-agent (2026-12-21): ¿puede su sesión manejar el agente de
titan-ssh desde un script (toques, rueda, teclado sobre una ventana) para probar
su ventana sin un móvil?

**Sí, ya se puede**, con `titan-appsprobe` (`agent/cmd/titan-appsprobe`), el
cliente de desarrollo del protocolo de las aplicaciones remotas. No se publica: se
compila desde este repositorio con Go. Habla el mismo protocolo que la app de
Android, así que lo que haga llega a titan-agent igual que desde el móvil.

- **Cómo se lanza:** contra un KWin anidado
  (`titan-appsprobe -display <socket> -apps <app-id> -script '…'`, sin tocar el
  escritorio real; así se probó la rueda contra el kit de demo de titan-agent), o
  contra un destino real con cualquier orden que llegue a `titan-agent --apps`
  (`titan-appsprobe -apps <app-id> -script '…' -- ssh <destino> <ruta-del-agente> --apps`).
  El modo `--apps` solo está en el agente canary.
- **Pasos del guion** (separados por `;`): `screen:<app>,<w>,<h>,<escala>` pone
  la ventana en la pantalla invisible con el tamaño y la densidad de un móvil
  (escala en 120 avos: 360 es densidad 3), `click:<app>,<x>,<y>` es un toque,
  `scroll:<app>,<x>,<y>,<120 avos de muesca>` es deslizar, `text:<s>` es texto
  compuesto (acentos, emojis), `key:<código>` y `chord:<código>,<modificadores>`
  son teclas (Esc, Enter, Ctrl+Enter), `copy:<s>` y `copyimg:<PNG>` ponen algo
  en el portapapeles del «móvil», `resize`, `launch`, `focus`, `close`,
  `wait:<duración>` y `snap`, que guarda cada ventana en PNG para mirarla o
  compararla.
- **Lo que falta** para que sea cómodo como prueba automática de titan-agent:
  esperar a que la ventana deje de cambiar en vez de `wait` fijo, comprobar el
  contenido del portapapeles que llega al «móvil», y abrir o cerrar el teclado
  según el foco (F6), que aún no existe. Si titan-agent lo necesita, se apunta
  como mejora de la sonda en esta tarea.

### Usado por titan-agent, 2026-12-21

titan-agent probó su ventana estrecha (rama `feat/ventana-estrecha`) de punta a
punta con la sonda en un KWin anidado
(`kwin_wayland --virtual --no-lockscreen --xwayland` dentro de
`dbus-run-session`, con su propio `XDG_RUNTIME_DIR` y el `pipewire-0` de la
sesión enlazado dentro), con titan-agent lanzado desde su kit de demo en ese KWin
y publicado por su app-id (`io.github.danielperezmartinez.titanagent`, o
`….canary`), que no necesita estar en el catálogo.

Funcionó: el paso de ancha a estrecha en vivo, toques en pestañas y filas,
`scroll` (-480), `text:Árbol ñandú ¿qué tal? €`, Enter como salto de línea, Esc
cierra el editor y conserva el borrador, y Ctrl+Enter (`chord:1,2`) envía.

Trampas de la sonda, a tener en cuenta en cada guion:

- `screen:` como primer paso deja la sonda parada sin error, porque aún no ha
  llegado la ventana: antes, `wait:2s`.
- Sin `focus:@last` (después de `screen:`) llegan los toques, pero no `text:`,
  `key:` ni `chord:`.
- Al acabar la sonda, la ventana vuelve a su sitio y a su tamaño: cada guion
  empieza con su propio `screen:`.
- Con `screen:@last,450,900,360` el fotograma va en píxeles físicos (1350×2784,
  con 84 px de barra de título): las coordenadas de `click` son las lógicas × 3,
  más la barra.
- Lanzar la app con el paso `launch` la abre en el escritorio real, no en el
  anidado (el agente usa `systemd-run --user`): se lanza a mano dentro.
- Del lado de titan-agent: su `demo.sh` saca la carpeta de la demo de
  `XDG_RUNTIME_DIR`; con el del KWin anidado hay que pasarle también
  `TITAN_DEMO_DIR` con la carpeta real de la demo.

Mejoras posibles de la sonda: esperar a la primera ventana antes de `screen:`,
y enfocar la ventana al hacer `screen:`.
- El banco de pruebas está descrito en
  [[Forma del cursor en las aplicaciones remotas]] («Verificación») y en
  [[Ventanas de apps remotas sin el marco del cliente]].

## Criterios de finalización

- Cada supuesto F1–F15 que corresponde a titan-ssh se cumple, o tiene una
  alternativa acordada con el usuario, y está comprobado con titan-agent.
- Las tres comprobaciones previas de la Fase 4 están hechas y comunicadas a
  titan-agent.
- El usuario usa titan-agent desde su móvil: elige una sesión, la lee, escribe y
  responde a una petición.

## Verificación

<Se rellena al completar.>

## Resultado

<Se rellena al completar.>
