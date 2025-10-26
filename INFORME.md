# Estructura de Avance Proyecto: Copic

## Portada

**Nombre del Proyecto:** Sistema de Gestión de Combustible Distribuido (Copic)

**Integrantes:**
*   *[Nombre de los integrantes]*

---

## Introducción

El proyecto consiste en el desarrollo de un sistema distribuido para la gestión de precios y transacciones de combustible en una red jerárquizada. La solución busca centralizar la administración de precios base desde una oficina central (Headquarters), permitir la gestión de márgenes de ganancia a nivel regional en centros de distribución, y reflejar los precios finales en surtidores de combustible individuales que simulan ventas de forma autónoma.

Los elementos clave a considerar son la resiliencia del sistema ante fallos de red, la consistencia de datos mediante replicación y sincronización, y la comunicación en tiempo real entre los distintos niveles de la arquitectura. El sistema está compuesto por tres componentes principales: la oficina central, los centros de distribución y los surtidores, cada uno con responsabilidades definidas y capacidad de operar de forma independiente en caso de desconexión.

---

## Diseño de la Arquitectura

A continuación se detallan los elementos que componen la solución, su rol dentro de la arquitectura y los mecanismos de comunicación que los interconectan.

### 1. Componentes de la Solución

La arquitectura se divide en tres capas o niveles jerárquicos:

#### a. Headquarters (Oficina Central)

Es el nivel más alto y el núcleo central del sistema.
*   **Descripción:** Es una aplicación de servidor desarrollada en Go que expone una interfaz web. Su función principal es permitir a los administradores de la compañía establecer los precios base para los diferentes tipos de combustible (93, 95, 97, Diesel, Kerosene).
*   **Rol e Impacto:** Actúa como la única fuente de verdad para los precios base. Centraliza la lógica de negocio principal y la auditoría de cambios de precios. Además, consolida los datos de transacciones de todos los centros de distribución para generar reportes y analíticas a nivel global. Su disponibilidad es crucial para la gestión de precios, pero su desconexión no detiene la operación de los niveles inferiores.
*   **Ficheros Clave:** `cmd/headquarters/main.go`, `internal/headquarters/`, `web/templates/`.

#### b. Distribution Center (Centro de Distribución)

Este componente actúa como un intermediario regional.
*   **Descripción:** Es una aplicación de Go con una interfaz de línea de comandos (TUI). Recibe las actualizaciones de precios base desde el Headquarters y permite a un operador local configurar un margen de ganancia (`profit margin`). Calcula el precio final y lo propaga a los surtidores que tiene asociados.
*   **Rol e Impacto:** Desempeña un rol dual de cliente (hacia el Headquarters) y servidor (hacia los surtidores). Permite una gestión de precios descentralizada a nivel regional. Almacena localmente las transacciones de sus surtidores en una base de datos SQLite replicada, asegurando que no se pierda información de ventas incluso si la conexión con el Headquarters se interrumpe.
*   **Ficheros Clave:** `cmd/distribution/main.go`, `internal/headquarters/database.go`.

#### c. Pump (Surtidor)

Representa el dispositivo final en la jerarquía, en contacto con el "cliente".
*   **Descripción:** Es una aplicación de Go con una interfaz de línea de comandos (TUI) que simula ser un surtidor de combustible. Recibe los precios finales desde su centro de distribución asignado y simula transacciones de venta de manera autónoma.
*   **Rol e Impacto:** Es el punto final de la cadena de precios. Su rol es operar continuamente, simulando ventas y reportándolas al centro de distribución. Está diseñado para ser altamente resiliente; si pierde la conexión, continúa operando con los últimos precios conocidos y encola las transacciones en memoria para enviarlas una vez que se restablece la comunicación.
*   **Ficheros Clave:** `cmd/pump/main.go`, `examples/tcp_example.go`.

### 2. Elementos de Comunicación

La comunicación entre los distintos componentes es un pilar fundamental de la arquitectura y se basa en un protocolo personalizado.

*   **Protocolo:** Se utiliza un protocolo binario personalizado sobre TCP para toda la comunicación entre los niveles. TCP garantiza una entrega de mensajes fiable, ordenada y con control de errores.
*   **Mecanismo:** La comunicación sigue un modelo cliente-servidor.
    *   **Headquarters ↔ Distribution Center:** El centro de distribución actúa como cliente TCP, conectándose al Headquarters (servidor) para recibir actualizaciones de precios y sincronizar datos.
    *   **Distribution Center ↔ Pump:** El surtidor actúa como cliente TCP, conectándose a su centro de distribución asignado (servidor) para registrarse, recibir precios y enviar datos de transacciones.
*   **Fiabilidad:** El sistema implementa mecanismos de *heartbeat* para detectar desconexiones y políticas de reintentos y colas para manejar la sincronización de datos (precios, transacciones) cuando un componente vuelve a estar en línea.
*   **Ficheros Clave:** `internal/tcp/`.

### 3. Diagrama de la Arquitectura Física

El siguiente diagrama, extraído de la documentación de diseño, ilustra las conexiones y componentes del sistema.

```mermaid
graph TB
    subgraph "Nivel 3 - Headquarters"
        HQ[Servidor Web Central]
        HQWeb[Interfaz Web]
        HQDB[(Base de Datos Consolidada)]
    end
    
    subgraph "Nivel 2 - Centros de Distribución"
        DC1[Centro de Distribución 1]
        DC2[Centro de Distribución 2]
        DCN[...]
    end
    
    subgraph "Nivel 1 - Surtidores"
        subgraph "Red de Surtidores 1"
            P1[Surtidor 1.1]
            P2[Surtidor 1.2]
        end
        subgraph "Red de Surtidores 2"
            P3[Surtidor 2.1]
            P4[Surtidor 2.2]
        end
    end
    
    HQ -- "Actualización de Precios (TCP)" --> DC1
    HQ -- "Actualización de Precios (TCP)" --> DC2
    HQ -- "Actualización de Precios (TCP)" --> DCN
    
    DC1 -- "Sincronización de Datos" --> HQDB
    DC2 -- "Sincronización de Datos" --> HQDB
    DCN -- "Sincronización de Datos" --> HQDB
    
    DC1 -- "Precios Finales (TCP)" --> P1
    DC1 -- "Precios Finales (TCP)" --> P2
    
    DC2 -- "Precios Finales (TCP)" --> P3
    DC2 -- "Precios Finales (TCP)" --> P4

    HQWeb --- HQ
```
