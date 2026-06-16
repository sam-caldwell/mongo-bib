mongo-bib
=========

A simple, fully local (Docker) bibliography backed by MongoDB, with GitHub
authentication.

## Getting Started

`make deps` - prefetch the base Docker images (MongoDB, mongo-express)
`make clean` - resets the environment: stops/removes the local containers and volumes (wiping the MongoDB data + schema) and clears build/
`make lint` - lints all code (db, api, ui, loader)
`make test` - runs all unit tests (`make test-integration` for the integration suites)
`make build` - builds the API and UI Docker images (MongoDB is a stock image; its schema is applied at startup)
`make start` - starts the full local stack (MongoDB + schema init, API, UI) in Docker
`make stop` - stops the local containers
`make release` - bumps the patch version, tags the repo and pushes the tagged release to github.


## Architecture

1. This is a simple CRUD app with a MongoDB database, a SpecifyJS SPA, and a Go API.
2. The entire stack runs locally in Docker (`make start` / docker compose): MongoDB, API, and UI are all containers. There is no cloud component.
3. The SPA is built with the SpecifyJS framework and served from its own container.
4. The API is written in golang 1.26+ as a simple restful API.
5. Authentication uses github OIDC, allowing users to register to view content but only user sam-caldwell is able to write new content.

## UI

1. The UI is built using `npm @asymmetric-effort/specifyjs`
2. The UI has a simple form to create a new publication record
3. The UI has a simple paginated list of publications in tabular format.
3.a. each record has a link by title to the publication detail page.
3.b. each record has a delete button the user can click to delete a given record
4. The UI has a simple search feature which will allow a user to search by title, publication, author, keyword.
5. When a user clicks the link for an item and the publication detail page displays, the user can use this form to edit/update given fields.
6. The UI should use specifyjs hash routing features.
7. Form controls should use SpecifyJS form controls.

## API

1. The API is built using OpenAPI and runs in a local Docker container.
2. The API is versioned with the `/api/v1` base URL.
3. The API organizes around the data object (e.g., `/api/v1/authors`)
4. Record data is always submitted to the API using the HTTP body; no record information should be used in query strings.
5. No informaiton should ever be in the query string.

## DB Schema

1. The schema must follow BibTeX standards to support various publication types
2. The schema should be normalized, indexed consistent with best practices.
3. The schema should have appropriate filters, unique indexes and other controls to guarantee data quality.

## Loader Utility

1. This project should have a golang loader utility which can convert records from the legacy bibliography project to mongo-bib

