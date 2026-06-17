# mongo-bib

A simple, fully local (Docker) bibliography backed by MongoDB, with GitHub
authentication.

## Getting Started

`make deps` - prefetch the base Docker images (MongoDB, mongo-express)
`make clean` - reset the environment: stops/removes the local containers and volumes (wiping the MongoDB data + schema) and clears build/
`make lint` - lints all code (db, api, ui, loader)
`make test` - runs all unit tests (`make test-integration` for the integration suites)
`make build` - builds the API and UI Docker images (MongoDB is a stock image; its schema is applied at startup)
`make start` - starts the full local stack (MongoDB + schema init, API, UI) in Docker
`make stop` - stops the local containers
`make release` - bumps the patch version, tags the repo and pushes the tagged release to github.
`make load` - load data into the database from the original dataset.
