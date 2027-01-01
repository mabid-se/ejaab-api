# M3-06 Image model container: notes

Spec: `docs/specs/M3-06-image-model-container.spec.md`.

## Questions and answers while building (2027-01-02)

- **Q1 How should M3-06 start?** The workflow says to stop, because the branch was `Docs-Docker-Notes` and not `main`, and `docs/DOCKER_SETUP.md` had an uncommitted change of its formatting only.
  - A (recommended): start from `Docs-Docker-Notes` and undo the formatting change. The Docker notes join this run's pull request.
  - B: start from `Docs-Docker-Notes` and commit the formatting change.
  - C: start from `main` and undo the formatting change. The Docker notes need their own pull request.
  - **Owner: A.**

## Decided without asking

- The model uses port 8000, open only to this computer.
- A check stops after 9 seconds, so the caller has an answer within the 10 seconds of AC-3.
- The model checks one picture at a time, to save memory.

## Found while building

- The container is bigger than expected: 2.6 GB on the disk, not 1 to 2 GB. The download is 0.7 GB.
- A missing number in the model's answer would count as 0 in Go, which means "normal". A test now covers this.
