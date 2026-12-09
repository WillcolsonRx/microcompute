# MicroCompute GitHub Release Preparation (Draft — Not Published)

## Repository Description
> Your devices. One compute pool. A lightweight, hardware-aware Go CLI that decides whether a workload should run locally or offload to one of your trusted devices over SSH/SFTP.

## Suggested GitHub Topics
`distributed-computing` `remote-execution` `compute-offloading` `golang` `self-hosted` `homelab` `edge-computing` `tailscale` `performance` `task-scheduler`

## Launch Announcement Draft
Introducing **MicroCompute** (`v0.1.0`) — a single-binary (~7.2 MB) Go CLI for personal compute pooling over standard SSH and SFTP.

Unlike static remote runners, MicroCompute profiles CPU, free RAM, GPU presence, SSH RTT, and SFTP throughput before deciding whether offloading actually beats local execution (accounting for connection setup + input upload + queue delay + execution + output download). When transfer overhead outweighs compute gains, it keeps the job local and explains why.

Built with MIT/BSD open-source foundations (`rileyhilliard/rr` SSH/quoting primitives, `gopsutil/v4`, `pkg/sftp`) — zero daemons, zero Docker/Kubernetes dependencies, and strict `known_hosts` verification by default.
