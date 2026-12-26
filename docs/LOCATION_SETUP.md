# Location file setup

The API uses this file to turn an internet address into a country and city. It is free, needs no account, and stays on our server, so no address is sent to another company.

Without it everything works, but events are saved without a location.

*Checked against DB-IP's website on 2026-12-27. Button names may change.*

## 1. Download the file

1. Open [IP to City Lite](https://db-ip.com/db/download/ip-to-city-lite).
2. Accept the licence terms.
3. Download the **MMDB** version, not the CSV. It is about 60 MB.

## 2. Unpack it

1. Create the folder `C:\ejaab-data`. Keep the file outside the project, so it never gets into Git.
2. Open **Git Bash** (it comes with Git) and run this, with the name of your file:

```
gunzip ~/Downloads/dbip-city-lite-2026-12.mmdb.gz
```

3. Move the unpacked file (about 120 MB) to `C:\ejaab-data` and rename it `dbip-city-lite.mmdb`.

## 3. Fill in `.env`

```
LOCATION_FILE=C:/ejaab-data/dbip-city-lite.mmdb
```

Then restart the API. The log must not say anything about a location file.

## 4. Test it

1. Log in to the app.
2. Open the table `activity_events` in Neon. There is a new row, `logged_in` or `signed_up`.

On your own computer the country and city stay empty, because `127.0.0.1` and home network addresses have no place. They are filled in only when people reach the API over the internet.

## Good to know

- DB-IP makes a new file every month. An old one still works, but slowly gets less exact. To update: stop the API, replace the file, start the API.
- The licence (CC BY 4.0) needs a link on every page that shows this data: `<a href='https://db-ip.com'>IP Geolocation by DB-IP</a>`. That is for the dashboards in the admin app.

## Problems

| What you see in the log | Cause and fix |
|---|---|
| `LOCATION_FILE is not set` | Do step 3 and restart the API |
| `the location file can't be read` | The path is wrong, or the file is still packed (`.gz`). Do step 2 again |
