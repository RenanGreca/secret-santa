# Secret Santa distributor service made in Go

## Usage
Set `SECRET_SANTA_KEY` to a private key required to create or replace the player list. List creation is disabled if the key is not set. Optionally set `SECRET_SANTA_URL` to the public base URL of the service (for example, `https://santa.example.com`). If it is not set, links use the host and scheme of the request.

Build the Docker image:
```sh
docker build --tag 'secret-santa' .
```

Run the app:
```sh
docker compose up -d
```

Open the site at `http://localhost:6134/`, enter the creation key and one player per line, and submit the form. The site displays a private link for each player. Share each link only with its matching player. Submitting another list replaces the current assignments.

The assignments are stored in `data/friends.json`. Docker Compose mounts a named volume there, so the current list survives container restarts and recreation. The player-facing page can still be customized in `templates/template.html`.


