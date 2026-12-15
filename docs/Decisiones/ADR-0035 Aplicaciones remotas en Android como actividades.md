---
Nombre: 'Aplicaciones remotas en Android como actividades'
Número: 35
Estado: 'Aceptada'
Resumen: 'El cliente de Android de las aplicaciones remotas (ADR-0034) enseña cada ventana del host en una actividad propia en modo documento, con su entrada en recientes, y cada app publicada puede tener un acceso directo en el launcher. El usuario eligió el 2026-12-15 esta forma y que la ventana del host se ajuste siempre al tamaño del móvil. La conexión sigue siendo la de la pestaña de titan-ssh: las actividades solo la miran, y si ya no existe la vuelven a abrir. El agente y el protocolo no cambian.'
Decisión: 'Una actividad en modo documento por ventana, que usa la conexión de la pestaña; accesos directos anclados por app publicada; toque directo sobre la ventana, no touchpad; y la ventana del host redimensionada al tamaño del móvil en dp.'
Consecuencias: 'Las apps del host se manejan como apps de Android. A cambio, la ventana del host queda con el tamaño del móvil (es la misma instancia), y la visibilidad de la app pasa a contarse por todas sus actividades, no solo por la principal. Nueva dependencia solo en Android: AndroidSVG, porque los iconos de Breeze son SVG.'
Reemplaza: []
Reemplazada por: []
Fecha de creación: 2026-12-15T23:50:00+01:00
Última modificación: 2026-12-15T23:50:00+01:00
---

# ADR-0035 · Aplicaciones remotas en Android como actividades

Tarea: [[Aplicaciones remotas en Android]]. Parte de
[[ADR-0034 Aplicaciones remotas en modo espejo]], que dejó Android para otra
decisión.

## Contexto

En el escritorio, cada ventana remota es una ventana nativa y se abren todas
solas. En un móvil no hay ventanas sueltas: lo equivalente a «una app» es una
entrada en recientes y un icono en el launcher. Además, las sesiones viven en
la interfaz de `MainActivity`, y una ventana del host pensada para un monitor no
se lee en una pantalla de 400 dp de ancho.

## Decisión

1. **Una actividad por ventana** (`RemoteAppActivity`, modo documento): tiene su
   tarea en recientes, con el título de la ventana y el icono de la app. Las
   ventanas no se abren solas: se abren desde la pestaña, desde el acceso directo
   o al lanzar la app. Los diálogos se ven encima de su ventana, en la misma
   actividad.
2. **La conexión es la de la pestaña.** La actividad la encuentra en
   `RemoteAppsHub`. Si ya no está (Android mató el proceso, o se cerró
   titan-ssh desde recientes), la actividad pide a `MainActivity` que abra otra
   vez la sesión y la app. El acceso directo usa el mismo camino.
3. **Primer plano por proceso.** La app está visible mientras lo esté cualquiera
   de sus actividades; si no, al pasar a una app remota las pestañas se pausarían
   al minuto ([[ADR-0023 Conexiones en segundo plano según lo que pueda perder cada pestaña]]).
4. **Tamaño del móvil siempre.** Un píxel del host por dp: la ventana se pide
   con el ancho y el alto de la pantalla en dp al abrirla, al girar, al salir o
   esconderse el teclado y al volver a ella. Si quien está en el host la cambia
   mientras tanto, el móvil la muestra encajada y no se lo discute.
5. **Toque directo:** tocar es clic, deslizar es rueda, mantener es clic
   derecho, mantener y mover es arrastrar, y dos dedos hacen zoom y desplazan.
   Un menú que se sale de la ventana se ve alejando la vista hasta que cabe.
6. **Misma protección** que el resto de la app: `FLAG_SECURE` según el ajuste
   de capturas, actividades no exportadas.

## Alternativas consideradas

- **Las ventanas dentro de la pestaña, con un selector**: más sencillo, pero no
  parecen apps. El usuario la descartó.
- **Conservar el tamaño del host y hacer zoom**: no altera el host, pero obliga
  a desplazarse para todo. El usuario la descartó.
- **Mover las sesiones a un servicio** para no depender de `MainActivity`:
  cambia la vida de todas las pestañas. No hace falta para esto.
- **Touchpad, como el escritorio remoto**: con la ventana al tamaño del móvil,
  apuntar con el dedo es directo y más rápido.

## Consecuencias

- Positivas: las apps del host se usan como apps del móvil; el agente no cambia.
- Negativas / compromisos: la ventana del host se queda con el tamaño del móvil;
  la imagen se amplía (un píxel del host ocupa varios del móvil), así que el
  texto se ve menos nítido que el de una app nativa.
