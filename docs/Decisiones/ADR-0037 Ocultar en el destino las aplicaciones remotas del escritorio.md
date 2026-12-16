---
Nombre: 'Ocultar en el destino las aplicaciones remotas del escritorio'
Número: 37
Estado: 'Aceptada'
Resumen: 'La app de escritorio puede tener las ventanas de cada app publicada fuera de los monitores del destino, en la pantalla invisible que ya usaba el móvil (ADR-0036), o verlas en los dos sitios como hasta ahora (espejo). Se elige por app y viene oculta. Se cambia al momento desde el cliente, con un selector o con Ctrl+Alt+Mayús+H en la ventana, y delante del destino con el mismo atajo, que KDE registra como global. Aceptada por el usuario el 2026-12-16.'
Decisión: 'Que el agente mantenga en una pantalla invisible las ventanas de las apps que el cliente de escritorio marque, con un ajuste por app que viene activado, y que un atajo global de KDE las traiga a los monitores y las vuelva a ocultar.'
Consecuencias: 'Usar una app desde otro ordenador ya no la pone en primer plano en el destino. El puntero y el foco del teclado del destino siguen siendo uno solo. El protocolo pasa a la versión 5. Cambia el punto de ADR-0034 por el que en escritorio siempre se comparten las ventanas a la vista.'
Reemplaza: []
Reemplazada por: []
Fecha de creación: 2026-12-16T18:23:54+01:00
Última modificación: 2026-12-16T18:23:54+01:00
---

# ADR-0037 · Ocultar en el destino las aplicaciones remotas del escritorio

Tarea: [[Ocultar en el destino las apps remotas usadas desde el escritorio]].
Amplía [[ADR-0034 Aplicaciones remotas en modo espejo]] y
[[ADR-0036 Portapapeles y pantalla propia en las aplicaciones remotas]].

## Contexto

- En modo espejo, cada clic desde el cliente activa la ventana en el destino y
  la pone encima de lo que haya en su monitor.
- En el móvil la ventana se va a una pantalla invisible, y el usuario lo
  prefiere. Pero no quiere perder el poder ver la app en los dos sitios, y
  quiere poder cambiarlo sentado delante del destino.

## Decisión

1. **Por app y guardado en la sesión** (`PublishedApp.hidden`), oculta por
   defecto. El móvil no lo usa: sigue llevando siempre la ventana a una pantalla
   con su tamaño.
2. **El agente aplica la regla**, no el cliente ventana a ventana: `APPS_HIDE`
   lleva la lista de apps ocultas y el tamaño de la mayor pantalla del cliente.
   Así las ventanas que se abren después también se ocultan sin esperar a la red.
3. **Una pantalla invisible para todas**, a la escala del monitor en el que
   estaban, que crece si una ventana lo necesita. Las ventanas conservan su
   tamaño.
4. **Delante del destino**, un atajo global de KDE (KGlobalAccel,
   Ctrl+Alt+Mayús+H, que se puede cambiar en las preferencias del sistema) trae
   todas las ocultas al monitor, y otra pulsación las oculta. El agente avisa al
   cliente (`APPS_SHOWN`), y la elección se mantiene si hay un corte de red.
5. **Desde el cliente**, un selector por app en la pestaña y el mismo atajo en
   la ventana remota, que cambia solo su app.
6. **Vuelven solas** a su sitio al cerrar la sesión o si el agente muere.
7. **Ninguna ventana ajena se queda allí.** KWin lleva las ventanas a donde
   estaban la última vez que hubo esas mismas pantallas, y abre las nuevas en la
   pantalla activa. El agente deshace lo primero y devuelve al monitor las
   ventanas de apps que la sesión no publica.

## Alternativas consideradas

- **Minimizar la ventana en el destino**: se sigue viendo en la barra de tareas
  y cualquier clic la restaura.
- **No activar la ventana en el destino**: el puntero y el teclado solo llegan a
  la ventana activa.
- **Un ajuste por sesión**: más sencillo, pero obliga a tratar igual a todas.
- **[[Modo aislado de las aplicaciones remotas]]**: daría puntero y foco propios,
  pero no comparte la instancia abierta en el destino.

## Consecuencias

- Positivas: usar una app desde otro ordenador no tapa el monitor del destino, y
  quien se sienta allí la recupera con una tecla.
- Negativas / compromisos: un solo puntero y un solo foco, así que dos personas a
  la vez se estorban; el puntero del destino puede entrar en la pantalla
  invisible; una ventana nueva puede verse un instante en el monitor. Con un
  agente anterior a la versión 5 no hay selector y todo sigue en espejo.
