---
Nombre: 'Publicar a mano una app remota'
Estado: 'Pendiente'
Estado desde: 2026-12-16
Resumen: 'Publicar en una sesión de aplicaciones remotas una app que no sale en el catálogo del host. Hoy solo se eligen las del catálogo (ficheros .desktop).'
Decisiones: ''
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-16T08:22:13+01:00
Última modificación: 2026-12-16T08:22:13+01:00
---

# Publicar a mano una app remota

Parte de [[Aplicaciones remotas del host como apps del cliente]].

## Objetivo

Que se pueda publicar un programa sin `.desktop`, o una ventana ya abierta de una
app que el catálogo no reconoce.

## Por decidir

- Qué se pide: un comando, un identificador de ventana, o elegir entre las
  ventanas abiertas del host.
- Seguridad: hoy el agente solo lanza lo que dice el `.desktop` del host, nunca
  a través de un shell. Un comando del cliente cambia esa regla; hay que valorarlo
  antes de implementarlo.

## Criterios de finalización

- Una app que no está en el catálogo se publica, se ve y se abre desde
  escritorio y desde Android.

## Verificación

<Se rellena al completar.>

## Resultado

<Se rellena al completar.>
