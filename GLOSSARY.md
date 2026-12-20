# portui

A port-first view of the machine: every listening port, the process that owns it, and a one-keystroke way to stop that process.

## Language

**Listener**:
A TCP socket in the listening state, identified by its port and its **Bind Address**, and owned by exactly one **Owner Process**.
_Avoid_: Port entry, connection, socket

**Bind Address**:
The local host part a **Listener** accepts connections on, such as `127.0.0.1`, `::` or `0.0.0.0`; a wildcard means every interface.
_Avoid_: Local address, host, interface

**Owner Process**:
The process that holds a **Listener**, identified by its PID plus its start time: a reused PID is a different Owner Process. One Owner Process may hold many Listeners.
_Avoid_: Service, app, server

**Project**:
The name of the last folder of an **Owner Process**'s working directory: what the user would call "the app this server belongs to". Absent when the working directory is the filesystem root, the user's home folder, or unreadable.
_Avoid_: Cwd, workdir, dir

**Kill Impact**:
The set of **Listeners** that will disappear when an **Owner Process** is killed, i.e. every Listener that process holds, not just the selected one.
_Avoid_: Blast radius, affected ports

**Protected Process**:
An **Owner Process** portui refuses to kill, with no override: one of portui's own ancestors (up to and including PID 1, matched by PID plus start time), Docker's port forwarders (`com.docker.backend`, `docker-proxy`, `rootlesskit`, matched on the scanned name), or the Windows system process (PID 4).
_Avoid_: System process, critical process
