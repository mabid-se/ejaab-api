# M3-06: Image model container

Status: approved

## Goal

The API can ask our own server whether a picture is explicit. No picture leaves our servers (DEC-153, DEC-155, DEC-163).

## Non-goals

- Using the answer: M3-07 for photos and M6-06 for chat images.
- Recognising faces, or checking that two pictures show the same person.
- Renting or setting up the live server: M8.

## Acceptance criteria

- **AC-1:** Given the owner runs `docker compose up -d --build`, then the API and the model both start, and the API can reach the model.
- **AC-2:** Given the API sends a JPEG, then it gets one number from 0 (normal) to 1 (explicit).
- **AC-3:** Given the model is off, slow or gives a strange answer, then the API gets an error within 10 seconds, and never a "clean" result.
- **AC-4:** Given `IMAGE_MODEL_URL` is not set, then the server still starts and everything else works.
- **AC-5:** Given the container has been built, then it needs no internet to work.
- **AC-6:** Given someone on the internet, then they can't reach the model. Only this computer and the API can.

## Affected modules

- New folder `image-model/` with a `Dockerfile` and one short Python file. The model runs only in Python, so this is the one part that isn't Go.
- New folder `internal/imagemodel` with one function, `config`, `.env.example`, `docker-compose.yml`, `docs/DOCKER_SETUP.md`.

New dependencies, only inside this container: Python with **`transformers`**, **`torch`** (the version for normal processors) and **`pillow`**. No new Go dependency. There are ready-made containers from strangers, but we would have to trust their code with users' photos.

The model file is about 340 MB. The container will probably be 1 to 2 GB, and needs about 1 GB of memory. The build measures both and writes them here.

## API contract

Not applicable: no public endpoint. Inside: `POST /check` with a JPEG answers `{ "nsfw": 0.02 }`, and `GET /health` answers `ok`.

## Data and transaction behaviour

- The model is Falconsai/nsfw_image_detection (Apache-2.0), at the fixed version `96cb0d0342c7afb80cab76ecc58b265fa44da256`. Only `model.safetensors` is loaded, because the other formats can run hidden code.
- It is downloaded while building, not while running. The container saves no picture.

## Authorization behaviour

No login. The port is open only to this computer (`127.0.0.1`), so `go run .` can use it too.

## Error behaviour

Every problem is one Go error. The caller decides what to do.

## Observability behaviour

Log the duration and the cause of a failure. Never log the picture, its address or the number.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-2 to AC-4 | A fake model server | `internal/imagemodel` |
| AC-1, AC-2, AC-5, AC-6 | The real container with a few harmless pictures | By hand, on this computer |

**Needs first:** Docker on the owner's computer (`docs/DOCKER_SETUP.md`). It was not installed on 2026-12-29.

Decided by the owner on 2026-12-29: Python, `transformers`, `torch` and `pillow` are approved, only inside this container.
