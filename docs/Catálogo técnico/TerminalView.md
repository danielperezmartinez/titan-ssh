---
Nombre: "TerminalView"
Tipo: "Componente UI"
Área: "Terminal"
Feature: "Terminal"
Estado: "Vigente"
Ámbito: "Feature"
Fuente: "shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/ui/TerminalView.kt"
Entrada pública: "io.github.danielperezmartinez.titanssh.ui"
Resumen: "Composable que pinta un TerminalSnapshot con JetBrains Mono sobre un Canvas (TerminalCanvas): cada glifo en la posición exacta de su celda, capa de fondos, cursor de bloque y caché por fila, leyendo el snapshot solo en la fase de dibujo para no recomponer con cada salida. Mide la celda mono tras precargar la fuente, deriva columnas/filas del tamaño del panel y redimensiona el PTY cuando el tamaño se estabiliza (150 ms), colocando mientras tanto las filas donde las dejará el resize para que el contenido siga al teclado sin saltos. Permite desplazarse por el scrollback arrastrando o con la rueda (escribir vuelve abajo), y captura entrada por eventos de teclado (onPreviewKeyEvent: teclados físicos y escritorio) traducida con TerminalKeys hacia SessionTab.sendBytes. En Android añade la barra de teclas del usuario (KeyBarRow con la lista que recibe de SessionsArea; su [*] abre el editor de la barra), con Ctrl/Alt/Mayús pegajosos que se aplican también a lo que se escribe con el teclado, y un campo oculto que levanta el teclado software; además, mantener pulsado selecciona la palabra bajo el dedo (se amplía arrastrando, con dos asas y desplazando el scrollback en los bordes) y abre la barra flotante del sistema (LocalTextToolbar) con Copiar, Pegar y Seleccionar todo, que sigue a la selección mientras llega salida. La selección (TerminalSelection) se pinta como capa encima del Canvas, fuera de la caché por fila, y el pintado y el toque comparten la geometría de TerminalCanvas; el texto lo saca TerminalText. La franja de estado muestra la fase (con la conexión viva, como la barra de calidad ConnectionQualityBar: verde, lenta o sin respuesta según SessionTab.quality, que solo se mide mientras la franja está en pantalla), el nivel de resiliencia efectivo y, debajo, el aviso del nivel 3 (motivo de la degradación o aviso de systemd con la acción activar linger), que se puede cerrar con [x]. Mientras la pestaña reconecta, o si está caída o fallida, la franja ofrece reconectar (SessionTab.reconnectNow). Si recibe scripts (los bajo demanda de la sesión y la biblioteca, ADR-0013), la franja muestra [>] scripts mientras la pestaña está conectada y abre un menú que los envía con SessionTab.runScript. Si la sesión tiene túneles activados, la franja muestra [=] túneles activos/total (en color de aviso si alguno falla o si alguno activo está abierto a la red, que se indica) y abre un panel con el estado de cada uno y el motivo del fallo. Dark-first, sin chrome de Material. HostKeyPromptBar y SoftKeyboardCapture son internal para que los reutilice MousepadView. Pegar (Ctrl+Mayús+V o Mayús+Insert en escritorio; la tecla Pegar de la barra y el menú flotante en Android) escribe el texto copiado o, si lo copiado es una imagen, la sube al destino y escribe su ruta (TerminalPaste); el aviso de esa subida se pinta en una línea encima de la terminal, fuera de la franja de estado. Ctrl+V solo sigue enviando ^V."
Última modificación: 2026-12-18T15:00:00+01:00
---

# TerminalView

Después de descubrir esta pieza en el catálogo, consulta como fuente de verdad
[TerminalView.kt](../../shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/ui/TerminalView.kt).

Colaboradores:

- Pinta el `TerminalSnapshot` de [[TerminalEmulator]] con la paleta `AnsiPalette`.
- Convierte teclado y barra de teclas en bytes con [[TerminalKeys]] y [[KeyBar]]
  y los envía a la pestaña de [[SessionManager]] (`SessionTab.sendBytes`).
- La barra la pinta [[KeyBarView]], la misma que usa [[MousepadView]].
- Construida con [[Tema y tokens visuales]] / [[Componentes UI compartidos]] y
  regida por [[Vocabulario ASCII ampliado y disciplina de color]].

Nota: la entrada por teclado software en Android (campo ancla) es compile-verified
y necesita comprobación en dispositivo; ver
[[Terminal multipestaña con sesiones simultáneas]].

**Regla de la franja de estado**: solo el estado de la conexión, el nivel de
resiliencia, `reconectar` y `[>] scripts`; no se le añade nada más. Ver
[[Franja de estado del terminal solo para el estado y los scripts]]; los túneles
y el aviso del nivel 3 se quedan tras
[[Revisar el contenido de la franja de estado del terminal]]. El estado de una
conexión viva se pinta con la
[[Barra de calidad de la conexión en la franja de estado]], que comparten las
franjas de [[SftpView]] y [[MousepadView]].

El pintado celda a celda sobre Canvas ([TerminalCanvas.kt](../../shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/ui/TerminalCanvas.kt)),
el redimensionado con espera y el scroll llegan con
[[Terminal fluida con ajuste de líneas y sin rastro de la automatización]].

La selección táctil, el menú de Copiar/Pegar y la geometría compartida
([TerminalSelection.kt](../../shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/ui/TerminalSelection.kt))
llegan con [[Seleccionar, copiar y pegar en la terminal de Android]]. Solo en
Android; en escritorio el clic sigue enfocando el panel.
