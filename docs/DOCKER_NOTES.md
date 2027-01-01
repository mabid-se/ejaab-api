# Docker and WSL: short notes

What they are, why we use them, and when Docker must run. To install them, see `DOCKER_SETUP.md`.

## What is Docker?

- It runs a program in a closed box, called a **container**.
- The box holds everything the program needs, so it works the same on every computer.

## Why do we use it?

- The image-checking model (M3-06) runs in Python, not Go. With Docker, nobody has to install Python and its tools.
- The model runs on our own machine, so users' photos never go to another company.
- The live server will also use Docker later.

## What is `D:\Docker`?

- It's where Docker stores its downloads and containers.
- It's on `D:` to save space on `C:`.
- It can grow by several GB. Don't delete or edit the files inside. Clean up from Docker Desktop instead.

## What is WSL, and why is it needed?

- WSL is a small Linux system inside Windows.
- Our containers are made for Linux, so Docker needs WSL to run them on Windows.
- Docker starts it by itself, so there is no need to open it.

## When should Docker be running?

| Work | Docker |
|---|---|
| Building or testing M3-06 | On |
| Testing image checks with the real model (M6-06, M3-07) | On |
| Normal work with `go run .` | Off is fine |
| Computer feels slow and Docker isn't needed | Quit it |

- It doesn't start with Windows. Open Docker Desktop after a restart when it's needed.
- To quit: right-click the whale icon near the clock, then **Quit Docker Desktop**. Closing the window may leave it running.
- If the model is off, the API still works. Once M3-07 and M6-06 are built, new photos on live profiles and chat images then wait for a moderator.

## Useful commands

| Command | Use |
|---|---|
| `docker run hello-world` | Test that Docker works |
| `docker ps` | See what is running |
| `docker compose up -d --build` | Start our containers (in `ejaab-api`) |
| `docker compose down` | Stop our containers |
| `wsl --status` | Check WSL |
