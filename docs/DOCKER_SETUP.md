# Docker setup

Docker runs a program in a closed box, called a container, that works the same on every computer. The live server will use it, and the image model already runs in it.

It is free for us: only companies with more than 250 people or $10 million a year pay.

*Checked against Docker's and Microsoft's documentation on 2026-12-28. Button names may change.*

## 1. Turn on virtualization

Docker needs this setting of the computer itself.

1. Open the **Task Manager** (Ctrl+Shift+Esc), then **Performance > CPU**.
2. If it says **Virtualization: Enabled**, go to section 2.
3. If your drive is encrypted with BitLocker, save your recovery key first. Windows may ask for it afterwards.
4. Open [Microsoft's page](https://support.microsoft.com/en-us/windows/enable-virtualization-on-windows-c5578302-6e43-4b4b-a449-8ced115f58e1) on your phone. It has a link for each computer brand.
5. In Windows, open **Settings > System > Recovery**. Next to **Advanced startup**, click **Restart now**.
6. Choose **Troubleshoot > Advanced options > UEFI Firmware Settings > Restart**.
7. Find the setting and turn it on. On Intel it is called **Virtualization Technology** or **VT-x**, on AMD **SVM**. Change nothing else.
8. Save and restart. Check step 1 again.

## 2. Install WSL

WSL is a small Linux inside Windows, which Docker uses.

1. Right-click **Start** and open **Terminal (Admin)**.
2. Run `wsl --install` and restart the computer.
3. If a Linux window opens, choose a user name and password.
4. Run `wsl --update`.

## 3. Install Docker Desktop

1. Download it from [Docker's page](https://docs.docker.com/desktop/setup/install/windows-install/): the **x86_64** version.
2. Run it. Keep **per-user** and **WSL 2**.
3. Start Docker Desktop and accept the terms. You can skip the login.
4. Open a new terminal and run:

```
docker run hello-world
```

It must print "Hello from Docker!".

## 4. Run the API in Docker

This starts two containers: the API and the image model, which says whether a picture is explicit.

1. Stop the API if it runs with `go run .`, because both use port 8080.
2. In `ejaab-api`, run:

```
docker compose up -d --build
curl.exe http://localhost:8080/health
curl.exe http://localhost:8000/health
```

Both must answer `ok`. The model needs about 10 seconds to start. The first time takes a few minutes and downloads about 700 MB. It uses your real `.env`, so it is connected to `ejaab-dev`.

3. Look at the log with `docker compose logs`, and stop it with `docker compose down`.

The log says that the location file can't be read. That is normal: the container can't see your `C:` drive.

You don't need Docker for daily work: `go run .` is still the easiest way.

## 5. Only the image model

1. Add this line to `.env`: `IMAGE_MODEL_URL=http://localhost:8000`
2. Run `docker compose up -d image-model`, and then `go run .` as always.
3. To try the model with a harmless JPEG:

```
curl.exe --data-binary "@C:\path\to\picture.jpg" http://localhost:8000/check
```

It answers a number from 0 (normal) to 1 (explicit), such as `{"nsfw": 0.0004}`. The picture stays on your computer and is not saved.

## Problems

| What you see | Cause and fix |
|---|---|
| Docker or WSL says virtualization is off | Do section 1 again, and check in the Task Manager |
| "port is already allocated" | The API still runs with `go run .`. Stop it |
| `docker` is not recognized | Close all windows of VS Code, or of the app your terminal is in, and open it again |
| The computer becomes slow | Close Docker Desktop when you don't use it |
| Something else in section 4 | Give the log to Claude. First remove passwords, keys and email addresses |

## Sources

- [Docker Desktop on Windows](https://docs.docker.com/desktop/setup/install/windows-install/)
- [WSL](https://learn.microsoft.com/en-us/windows/wsl/install)
