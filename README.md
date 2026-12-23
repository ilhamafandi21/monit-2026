# SSH Monitor

A lightweight Go web app for organizing SSH servers into workspaces and running their saved commands.

## Requirements

- Docker Desktop with Docker Compose, or Go 1.22+ and PostgreSQL 17+
- OpenSSH client and `sshpass` available to the app
- Server host keys already trusted in `known_hosts`

## Run with Docker Compose

1. Copy the example environment file and edit it:

   ```powershell
   Copy-Item .env.example .env
   ```

2. Set a strong `POSTGRES_PASSWORD` and set `SSH_DIR` to the directory containing your `known_hosts` file. Keep `.env` private; it is excluded from Git.

   On first launch, the app adds an administrator to the existing PostgreSQL database without deleting existing tables or data. Set `ADMIN_INITIAL_USERNAME` and `ADMIN_INITIAL_PASSWORD` in `.env` to choose the first login. If no initial password is set, the app generates a five-character password and prints it once in the app logs (`docker compose logs app`). Passwords are limited to five characters and have no complexity requirements.

3. Start the app and database:

   ```powershell
   docker compose up -d --build
   ```

4. Open [http://127.0.0.1:8080](http://127.0.0.1:8080).

Sign in with the initial administrator account. Administrators can create users, assign Monitoring SSH, URL Checker, and DBeaver Connection access, and manage administrator accounts. User passwords are stored as salted PBKDF2 hashes. Login sessions use an HTTP-only cookie and expire after 12 hours.

Each user's workspaces, SSH connections and history, saved URL list and history, and Oracle connections and queries are isolated by owner. Existing module configuration is assigned to the first administrator during the additive migration. Administrators can edit a user's password in **Manajemen User**; newly set passwords may contain any characters and are limited to five characters.

The app listens on host loopback only. To use a different local port, set `APP_PORT` in `.env`. Rebuild after changing the application source:

```powershell
docker compose up -d --build app
```

## Workspaces

- The workspace menu is below the SSH Monitor header. Select a workspace to open its connections, input form, run output, and history.
- Select **+ Workspace**, enter a title, and the new empty workspace opens. Add SSH connections there with **Create**.
- Use **Edit** on a workspace to change its title.
- Workspace buttons wrap onto additional rows when they run out of horizontal space.
- Each workspace has its own **Run** button. It runs every connection saved in that workspace; while it runs, the button changes to **Cancel**.
- Use the **X** button on a workspace to delete it. Confirming deletes that workspace's connections and check history permanently. The default workspace can also be deleted.
- **Run All** runs every workspace. It changes to **Cancel All** while the operation is active.
- The **Run** button in the connection panel runs only the selected connections in the open workspace. It also changes to **Cancel** while running.
- Run output shows the run date and time beside its heading and each server result. Use the refresh icon on an output card to run that server again and add a new history entry.
- Connections, saved commands, and run history are isolated by workspace. The selected workspace is remembered in this browser.
- Existing connections and history are assigned to **Default workspace** automatically during the database migration.

## URL Checker

- Open **URL Checker** from the module menu.
- Enter one HTTP or HTTPS URL per line. Choose **Load** to restore the saved list; **Simpan URL** is under the three-dot menu.
- Choose **Jalankan pemeriksaan** to check up to 100 URLs concurrently (10 at a time). Each request has a 10-second timeout.
- The latest run time appears beside the module title. URL history is paginated in groups of 15 and can be deleted by age or entirely.

## DBeaver Connection

- Add Oracle, PostgreSQL, or MySQL connections with their host, port, database or service name, username, and password.
- Passwords use the same encrypted credential store as SSH passwords. Edit a connection and leave its password blank to keep the saved password.
- Each saved connection has one or more named SQL editors. Add, rename, save, run, or delete individual queries without changing other queries on that connection.
- Queries have a 30-second timeout; displayed results are capped at 200 rows, 50 columns, and 1 MiB. The application container must be able to reach each target database.

## Connections and SSH commands

To add a server, enter its IPv4 address, SSH username, password, port, and command, then choose **Tambah server**. **Test Connection** checks SSH access using the current host, username, password, and port without creating a saved connection.

Use the clone icon on a connection to prefill the new-connection form with its host, username, port, and command. The password field is cleared so you can enter the credentials for the new connection.

The connection edit panel contains all fields: IP address, username, password, SSH port, and command. Opening the editor loads the saved password into its password field; use the eye icon to show or hide it. Clear the field to keep the current password unchanged. Use **Batal** to close the add or edit form without saving its changes.

SSH passwords are encrypted before being stored in PostgreSQL. The encryption key is generated automatically and stored in the persistent `app_data` Docker volume. Preserve this volume together with `postgres_data` when backing up or moving the installation. Losing the key makes saved passwords unreadable.

OpenSSH enforces strict host-key checking. Add and verify server host keys in the mounted `known_hosts` file before connecting. Each connection command is sent to its configured SSH server as entered. Commands have a 15-second timeout; up to five connections run concurrently per workspace run.

Run output and errors are stored in PostgreSQL history, displayed 15 rows per page. Use the previous and next controls to browse additional entries. The history toolbar can delete entries from the last hour, today (Asia/Bangkok), the last 3 or 7 days, or the entire active workspace history. Protect the database volume and its backups accordingly.

## Stop and data

Stop containers while preserving data:

```powershell
docker compose down
```

Delete both persistent Docker volumes and all stored connections, passwords, workspace data, and history:

```powershell
docker compose down -v
```

## Run without Docker

Configure `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, `DB_PASSWORD`, and `DB_SSLMODE`, then run:

```powershell
go run ./cmd/monitor
```

The default address is `http://127.0.0.1:8080`. Set `SSHMONITOR_ADDR` to override it. PostgreSQL must be available, and both `ssh` and `sshpass` must be in `PATH`.

## Project layout

- `cmd/monitor`: application entry point
- `internal/app`: HTTP API, workspace handling, and embedded web UI
- `internal/sshcheck`: SSH validation and command execution
- `internal/storage`: PostgreSQL persistence and schema migration
- `Dockerfile`: multi-stage image build and non-root runtime

